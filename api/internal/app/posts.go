package app

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/R-Kamesh/buildgram/api/internal/events"
	"github.com/R-Kamesh/buildgram/api/internal/feed"
	"github.com/R-Kamesh/buildgram/api/internal/httpx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var errPostNotFound = httpx.Err(http.StatusNotFound, "POST_NOT_FOUND", "That post doesn't exist or was deleted.")

// respondPostPage reads (id, created_at) rows, fetched with limit+1, and writes a keyset page.
func (a *App) respondPostPage(c *gin.Context, rows pgx.Rows, limit int) {
	var ids []int64
	var keys []keyCursor
	for rows.Next() {
		var k keyCursor
		if err := rows.Scan(&k.ID, &k.At); err != nil {
			rows.Close()
			httpx.Fail(c, err)
			return
		}
		ids = append(ids, k.ID)
		keys = append(keys, k)
	}
	if err := rows.Err(); err != nil {
		httpx.Fail(c, err)
		return
	}
	var next string
	if len(ids) > limit {
		ids = ids[:limit]
		next = keys[limit-1].String()
	}
	posts, err := a.hydratePosts(c, httpx.UserID(c), ids)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, Page[PostView]{Items: posts, NextCursor: next})
}

func (a *App) getPost(c *gin.Context) {
	id, err := httpx.ParseID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	posts, err := a.hydratePosts(c, httpx.UserID(c), []int64{id})
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if len(posts) == 0 {
		httpx.Fail(c, errPostNotFound)
		return
	}
	c.JSON(http.StatusOK, posts[0])
}

// feed is the signed-in user's home timeline (hybrid push/pull, see package feed).
func (a *App) feed(c *gin.Context) {
	cur, err := feed.ParseCursor(c.Query("cursor"))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("Invalid cursor."))
		return
	}
	limit := httpx.Limit(c, 12, 50)
	me := httpx.UserID(c)
	entries, next, err := a.Feed.Page(c, me, cur, limit)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	ids := make([]int64, len(entries))
	for i, e := range entries {
		ids[i] = e.PostID
	}
	posts, err := a.hydratePosts(c, me, ids)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	page := Page[PostView]{Items: posts}
	if next != nil {
		page.NextCursor = next.String()
	}
	c.JSON(http.StatusOK, page)
}

// explore ranks recent posts by engagement with time decay (a Hacker News style "gravity" score).
// Scores move as people interact, so it pages by offset rather than by key.
func (a *App) explore(c *gin.Context) {
	limit := httpx.Limit(c, 24, 60)
	offset, _ := strconv.Atoi(c.Query("cursor"))
	if offset < 0 || offset > 2000 {
		offset = 0
	}
	rows, err := a.DB.Query(c, `
		SELECT id FROM posts
		WHERE created_at > now() - interval '30 days'
		ORDER BY (like_count + 2 * comment_count + 1)
		         / power(extract(epoch FROM now() - created_at) / 3600 + 2, 1.5) DESC, id DESC
		OFFSET $1 LIMIT $2`, offset, limit+1)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var next string
	if len(ids) > limit {
		ids = ids[:limit]
		next = strconv.Itoa(offset + limit)
	}
	posts, err := a.hydratePosts(c, httpx.UserID(c), ids)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, Page[PostView]{Items: posts, NextCursor: next})
}

// createPost publishes an uploaded image. With an Idempotency-Key header, a retried request (say,
// after a dropped connection) returns the original response instead of posting twice.
func (a *App) createPost(c *gin.Context) {
	me := httpx.UserID(c)
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, 16<<10))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("Could not read the request."))
		return
	}
	var in struct {
		MediaID string `json:"mediaId"`
		Caption string `json:"caption"`
	}
	if err := json.Unmarshal(body, &in); err != nil {
		httpx.Fail(c, httpx.BadRequest("Send mediaId and caption."))
		return
	}
	in.Caption = strings.TrimSpace(in.Caption)
	if len([]rune(in.Caption)) > 2200 {
		httpx.Fail(c, httpx.BadRequest("Captions are at most 2,200 characters."))
		return
	}
	key := c.GetHeader("Idempotency-Key")
	if len(key) > 100 {
		httpx.Fail(c, httpx.BadRequest("Idempotency-Key is too long."))
		return
	}
	sum := sha256.Sum256(body)

	tx, err := a.DB.Begin(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	defer tx.Rollback(c)

	if key != "" {
		// Serialise requests that share a key, then replay a finished one.
		if _, err := tx.Exec(c, `SELECT pg_advisory_xact_lock(hashtextextended($1, $2))`, key, me); err != nil {
			httpx.Fail(c, err)
			return
		}
		var sha []byte
		var status int
		var resp json.RawMessage
		err := tx.QueryRow(c, `SELECT request_sha, status, response FROM idempotency_keys WHERE user_id = $1 AND key = $2`, me, key).
			Scan(&sha, &status, &resp)
		if err == nil {
			if string(sha) != string(sum[:]) {
				httpx.Fail(c, httpx.Err(http.StatusUnprocessableEntity, "IDEMPOTENCY_MISMATCH", "This Idempotency-Key was used for a different request."))
				return
			}
			c.Header("Idempotent-Replayed", "true")
			c.Data(status, "application/json; charset=utf-8", resp)
			return
		}
		if !isNoRows(err) {
			httpx.Fail(c, err)
			return
		}
	}

	mediaID, err := a.readyMediaTx(c, tx, me, in.MediaID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var postID int64
	var at time.Time
	err = tx.QueryRow(c, `INSERT INTO posts (author_id, media_id, caption) VALUES ($1, $2, $3) RETURNING id, created_at`,
		me, mediaID, in.Caption).Scan(&postID, &at)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		httpx.Fail(c, httpx.Err(http.StatusConflict, "MEDIA_IN_USE", "That image is already posted."))
		return
	}
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if _, err := tx.Exec(c, `UPDATE users SET posts_count = posts_count + 1 WHERE id = $1`, me); err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := events.Emit(c, tx, events.TopicPostCreated, postEvent{PostID: postID, AuthorID: me, AtMS: at.UnixMilli()}); err != nil {
		httpx.Fail(c, err)
		return
	}
	posts, err := hydrateWith(c, tx, me, []int64{postID})
	if err != nil || len(posts) == 0 {
		httpx.Fail(c, errors.Join(err, errors.New("created post not visible in its transaction")))
		return
	}
	resp, _ := json.Marshal(posts[0])
	if key != "" {
		if _, err := tx.Exec(c, `INSERT INTO idempotency_keys (user_id, key, request_sha, status, response) VALUES ($1, $2, $3, $4, $5)`,
			me, key, sum[:], http.StatusCreated, resp); err != nil {
			httpx.Fail(c, err)
			return
		}
	}
	if err := tx.Commit(c); err != nil {
		httpx.Fail(c, err)
		return
	}
	c.Data(http.StatusCreated, "application/json; charset=utf-8", resp)
}

type postEvent struct {
	PostID   int64 `json:"postId"`
	AuthorID int64 `json:"authorId"`
	AtMS     int64 `json:"atMs"`
}

func (a *App) deletePost(c *gin.Context) {
	id, err := httpx.ParseID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	me := httpx.UserID(c)
	tx, err := a.DB.Begin(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	defer tx.Rollback(c)
	var author int64
	var mediaID uuid.UUID
	err = tx.QueryRow(c, `DELETE FROM posts WHERE id = $1 RETURNING author_id, media_id`, id).Scan(&author, &mediaID)
	if isNoRows(err) {
		httpx.Fail(c, errPostNotFound)
		return
	}
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if author != me {
		httpx.Fail(c, httpx.Err(http.StatusForbidden, "FORBIDDEN", "You can only delete your own posts."))
		return // rollback restores the post
	}
	if _, err := tx.Exec(c, `UPDATE users SET posts_count = posts_count - 1 WHERE id = $1`, me); err != nil {
		httpx.Fail(c, err)
		return
	}
	if _, err := tx.Exec(c, `DELETE FROM media WHERE id = $1 AND NOT EXISTS (SELECT 1 FROM users WHERE avatar_media_id = $1)`, mediaID); err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := events.Emit(c, tx, events.TopicPostDeleted, postEvent{PostID: id, AuthorID: me}); err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := tx.Commit(c); err != nil {
		httpx.Fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

type likeState struct {
	Liked     bool `json:"liked"`
	LikeCount int  `json:"likeCount"`
}

func (a *App) like(c *gin.Context)   { a.setLike(c, true) }
func (a *App) unlike(c *gin.Context) { a.setLike(c, false) }

// setLike is idempotent both ways; the counter only moves when the likes row actually changes, so
// concurrent double-taps can never push like_count out of step with the likes table.
func (a *App) setLike(c *gin.Context, on bool) {
	id, err := httpx.ParseID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	me := httpx.UserID(c)
	tx, err := a.DB.Begin(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	defer tx.Rollback(c)
	var author int64
	if err := tx.QueryRow(c, `SELECT author_id FROM posts WHERE id = $1`, id).Scan(&author); isNoRows(err) {
		httpx.Fail(c, errPostNotFound)
		return
	} else if err != nil {
		httpx.Fail(c, err)
		return
	}
	var sql, bump string
	if on {
		sql, bump = `INSERT INTO likes (post_id, user_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, "+ 1"
	} else {
		sql, bump = `DELETE FROM likes WHERE post_id = $1 AND user_id = $2`, "- 1"
	}
	tag, err := tx.Exec(c, sql, id, me)
	if isFKViolation(err) {
		httpx.Fail(c, errPostNotFound)
		return
	}
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var st likeState
	st.Liked = on
	if tag.RowsAffected() == 1 {
		err = tx.QueryRow(c, `UPDATE posts SET like_count = like_count `+bump+` WHERE id = $1 RETURNING like_count`, id).Scan(&st.LikeCount)
		if err == nil && on {
			err = notifyTx(c, tx, author, me, "like", &id)
		}
	} else {
		err = tx.QueryRow(c, `SELECT like_count FROM posts WHERE id = $1`, id).Scan(&st.LikeCount)
	}
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := tx.Commit(c); err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, st)
}

func isFKViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503"
}

// --- comments (oldest first, like a conversation) ---

func (a *App) listComments(c *gin.Context) {
	id, err := httpx.ParseID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	cur, err := parseKeyCursor(c.Query("cursor"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	at, after := time.Time{}, int64(0)
	if cur != nil {
		at, after = cur.At, cur.ID
	}
	limit := httpx.Limit(c, 30, 100)
	rows, err := a.DB.Query(c, `
		SELECT c.id, c.post_id, c.body, c.created_at, `+userMiniCols+`
		FROM comments c JOIN users u ON u.id = c.author_id `+userMiniJoin+`
		WHERE c.post_id = $1 AND (c.created_at, c.id) > ($2, $3)
		ORDER BY c.created_at, c.id LIMIT $4`, id, at, after, limit+1)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	items, err := scanComments(rows)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	page := Page[CommentView]{Items: items}
	if len(items) > limit {
		page.Items = items[:limit]
		last := items[limit-1]
		page.NextCursor = keyCursor{At: last.CreatedAt, ID: last.ID}.String()
	}
	c.JSON(http.StatusOK, page)
}

func scanComments(rows pgx.Rows) ([]CommentView, error) {
	out := []CommentView{}
	for rows.Next() {
		var cm CommentView
		var aid *uuid.UUID
		var blur *string
		scan := []any{&cm.ID, &cm.PostID, &cm.Body, &cm.CreatedAt}
		scan = append(scan, scanUserMini(&cm.Author, &aid, &blur)...)
		if err := rows.Scan(scan...); err != nil {
			rows.Close()
			return nil, err
		}
		finishMini(&cm.Author, aid, blur)
		out = append(out, cm)
	}
	return out, rows.Err()
}

func (a *App) addComment(c *gin.Context) {
	id, err := httpx.ParseID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var in struct {
		Body string `json:"body"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		httpx.Fail(c, httpx.BadRequest("Send a comment body."))
		return
	}
	in.Body = strings.TrimSpace(in.Body)
	if n := len([]rune(in.Body)); n == 0 || n > 1000 {
		httpx.Fail(c, httpx.BadRequest("Comments are 1–1,000 characters."))
		return
	}
	me := httpx.UserID(c)
	tx, err := a.DB.Begin(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	defer tx.Rollback(c)
	var author int64
	err = tx.QueryRow(c, `UPDATE posts SET comment_count = comment_count + 1 WHERE id = $1 RETURNING author_id`, id).Scan(&author)
	if isNoRows(err) {
		httpx.Fail(c, errPostNotFound)
		return
	}
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var cid int64
	if err := tx.QueryRow(c, `INSERT INTO comments (post_id, author_id, body) VALUES ($1, $2, $3) RETURNING id`, id, me, in.Body).Scan(&cid); err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := notifyTx(c, tx, author, me, "comment", &id); err != nil {
		httpx.Fail(c, err)
		return
	}
	rows, err := tx.Query(c, `
		SELECT c.id, c.post_id, c.body, c.created_at, `+userMiniCols+`
		FROM comments c JOIN users u ON u.id = c.author_id `+userMiniJoin+` WHERE c.id = $1`, cid)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	items, err := scanComments(rows)
	if err != nil || len(items) != 1 {
		httpx.Fail(c, errors.Join(err, errors.New("comment not readable")))
		return
	}
	if err := tx.Commit(c); err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusCreated, items[0])
}

// deleteComment is allowed for the comment's author and for the post's author.
func (a *App) deleteComment(c *gin.Context) {
	id, err := httpx.ParseID(c, "id")
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	me := httpx.UserID(c)
	tx, err := a.DB.Begin(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	defer tx.Rollback(c)
	var postID int64
	err = tx.QueryRow(c, `
		DELETE FROM comments c USING posts p
		WHERE c.id = $1 AND p.id = c.post_id AND (c.author_id = $2 OR p.author_id = $2)
		RETURNING c.post_id`, id, me).Scan(&postID)
	if isNoRows(err) {
		httpx.Fail(c, httpx.Err(http.StatusNotFound, "COMMENT_NOT_FOUND", "That comment doesn't exist or isn't yours to delete."))
		return
	}
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if _, err := tx.Exec(c, `UPDATE posts SET comment_count = comment_count - 1 WHERE id = $1`, postID); err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := tx.Commit(c); err != nil {
		httpx.Fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
