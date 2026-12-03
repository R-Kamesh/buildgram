package app

import (
	"net/http"
	"strings"

	"github.com/R-Kamesh/buildgram/api/internal/httpx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const byUsername = "lower(u.username) = lower($1)"

func (a *App) getUser(c *gin.Context) {
	u, err := a.loadUser(c, httpx.UserID(c), byUsername, c.Param("username"))
	if isNoRows(err) {
		httpx.Fail(c, httpx.Err(http.StatusNotFound, "USER_NOT_FOUND", "That account doesn't exist."))
		return
	}
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, u)
}

func (a *App) me(c *gin.Context) {
	u, err := a.loadUser(c, httpx.UserID(c), "u.id = $1", httpx.UserID(c))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, u)
}

func (a *App) userID(c *gin.Context) (int64, error) {
	var id int64
	err := a.DB.QueryRow(c, `SELECT id FROM users WHERE lower(username) = lower($1)`, c.Param("username")).Scan(&id)
	if isNoRows(err) {
		return 0, httpx.Err(http.StatusNotFound, "USER_NOT_FOUND", "That account doesn't exist.")
	}
	return id, err
}

// userPosts is the profile grid, newest first.
func (a *App) userPosts(c *gin.Context) {
	uid, err := a.userID(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	cur, err := parseKeyCursor(c.Query("cursor"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	limit := httpx.Limit(c, 24, 60)
	at, id := keysetArgs(cur)
	rows, err := a.DB.Query(c, `SELECT id, created_at FROM posts
		WHERE author_id = $1 AND (created_at, id) < ($2, $3)
		ORDER BY created_at DESC, id DESC LIMIT $4`, uid, at, id, limit+1)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	a.respondPostPage(c, rows, limit)
}

func (a *App) followers(c *gin.Context) { a.followList(c, true) }
func (a *App) following(c *gin.Context) { a.followList(c, false) }

func (a *App) followList(c *gin.Context, followers bool) {
	uid, err := a.userID(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	cur, err := parseKeyCursor(c.Query("cursor"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	limit := httpx.Limit(c, 30, 100)
	at, id := keysetArgs(cur)
	// For followers we list follower_id where followee = uid; for following the reverse.
	mine, other := "followee_id", "follower_id"
	if !followers {
		mine, other = other, mine
	}
	rows, err := a.DB.Query(c, `
		SELECT `+userMiniCols+`, f.created_at
		FROM follows f JOIN users u ON u.id = f.`+other+` `+userMiniJoin+`
		WHERE f.`+mine+` = $1 AND (f.created_at, f.`+other+`) < ($2, $3)
		ORDER BY f.created_at DESC, f.`+other+` DESC LIMIT $4`, uid, at, id, limit+1)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var times []keyCursor
	var t keyCursor
	users, err := collectMinisWith(rows, func(u UserMini) { times = append(times, keyCursor{At: t.At, ID: u.ID}) }, &t.At)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	page := Page[UserMini]{Items: users}
	if len(users) > limit {
		page.Items = users[:limit]
		page.NextCursor = times[limit-1].String()
	}
	c.JSON(http.StatusOK, page)
}

// collectMinisWith is collectMinis with a per-row callback, for reading extra columns.
func collectMinisWith(rows interface {
	Next() bool
	Scan(...any) error
	Close()
	Err() error
}, each func(UserMini), extra ...any) ([]UserMini, error) {
	out := []UserMini{}
	for rows.Next() {
		var u UserMini
		var avatarID *uuid.UUID
		var blur *string
		if err := rows.Scan(append(scanUserMini(&u, &avatarID, &blur), extra...)...); err != nil {
			rows.Close()
			return nil, err
		}
		finishMini(&u, avatarID, blur)
		out = append(out, u)
		each(u)
	}
	return out, rows.Err()
}

func (a *App) updateMe(c *gin.Context) {
	var in struct {
		DisplayName   *string `json:"displayName"`
		Bio           *string `json:"bio"`
		AvatarMediaID *string `json:"avatarMediaId"` // "" clears the avatar
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		httpx.Fail(c, httpx.BadRequest("Invalid profile update."))
		return
	}
	me := httpx.UserID(c)
	if in.DisplayName != nil {
		v := strings.TrimSpace(*in.DisplayName)
		if v == "" || len([]rune(v)) > 50 {
			httpx.Fail(c, httpx.BadRequest("Display names are 1–50 characters."))
			return
		}
		in.DisplayName = &v
	}
	if in.Bio != nil {
		v := strings.TrimSpace(*in.Bio)
		if len([]rune(v)) > 160 {
			httpx.Fail(c, httpx.BadRequest("Bios are at most 160 characters."))
			return
		}
		in.Bio = &v
	}
	var avatar *uuid.UUID
	clearAvatar := false
	if in.AvatarMediaID != nil {
		if *in.AvatarMediaID == "" {
			clearAvatar = true
		} else {
			id, err := a.readyMedia(c, me, *in.AvatarMediaID)
			if err != nil {
				httpx.Fail(c, err)
				return
			}
			avatar = &id
		}
	}
	_, err := a.DB.Exec(c, `UPDATE users SET
		display_name = COALESCE($2, display_name),
		bio = COALESCE($3, bio),
		avatar_media_id = CASE WHEN $5 THEN NULL ELSE COALESCE($4, avatar_media_id) END
		WHERE id = $1`, me, in.DisplayName, in.Bio, avatar, clearAvatar)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	a.me(c)
}

// suggested ranks people the viewer doesn't follow: followed by people they follow first, then popular.
func (a *App) suggested(c *gin.Context) {
	me := httpx.UserID(c)
	rows, err := a.DB.Query(c, `
		SELECT `+userMiniCols+`
		FROM users u `+userMiniJoin+`
		LEFT JOIN LATERAL (
			SELECT count(*) AS mutual FROM follows f1
			JOIN follows f2 ON f2.follower_id = f1.followee_id AND f2.followee_id = u.id
			WHERE f1.follower_id = $1) m ON true
		WHERE u.id <> $1
		  AND NOT EXISTS (SELECT 1 FROM follows WHERE follower_id = $1 AND followee_id = u.id)
		ORDER BY m.mutual DESC, u.followers_count DESC, u.id
		LIMIT $2`, me, httpx.Limit(c, 8, 30))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	users, err := collectMinis(rows)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": users})
}

func (a *App) follow(c *gin.Context) {
	me := httpx.UserID(c)
	target, err := a.userID(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if target == me {
		httpx.Fail(c, httpx.BadRequest("You can't follow yourself."))
		return
	}
	tx, err := a.DB.Begin(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	defer tx.Rollback(c)
	tag, err := tx.Exec(c, `INSERT INTO follows (follower_id, followee_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, me, target)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if tag.RowsAffected() == 1 {
		if _, err := tx.Exec(c, `UPDATE users SET following_count = following_count + 1 WHERE id = $1`, me); err != nil {
			httpx.Fail(c, err)
			return
		}
		if _, err := tx.Exec(c, `UPDATE users SET followers_count = followers_count + 1 WHERE id = $1`, target); err != nil {
			httpx.Fail(c, err)
			return
		}
		if err := notifyTx(c, tx, target, me, "follow", nil); err != nil {
			httpx.Fail(c, err)
			return
		}
	}
	if err := tx.Commit(c); err != nil {
		httpx.Fail(c, err)
		return
	}
	// The new followee's older posts belong in my timeline: drop it so the next read rebuilds it.
	_ = a.Feed.Invalidate(c, me)
	a.getUser(c)
}

func (a *App) unfollow(c *gin.Context) {
	me := httpx.UserID(c)
	target, err := a.userID(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	tx, err := a.DB.Begin(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	defer tx.Rollback(c)
	tag, err := tx.Exec(c, `DELETE FROM follows WHERE follower_id = $1 AND followee_id = $2`, me, target)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	if tag.RowsAffected() == 1 {
		if _, err := tx.Exec(c, `UPDATE users SET following_count = following_count - 1 WHERE id = $1`, me); err != nil {
			httpx.Fail(c, err)
			return
		}
		if _, err := tx.Exec(c, `UPDATE users SET followers_count = followers_count - 1 WHERE id = $1`, target); err != nil {
			httpx.Fail(c, err)
			return
		}
	}
	if err := tx.Commit(c); err != nil {
		httpx.Fail(c, err)
		return
	}
	_ = a.Feed.Invalidate(c, me)
	a.getUser(c)
}

// search matches people by fuzzy username/name and posts by caption words.
func (a *App) search(c *gin.Context) {
	q := strings.TrimSpace(c.Query("q"))
	if len([]rune(q)) < 2 {
		c.JSON(http.StatusOK, gin.H{"users": []UserMini{}, "posts": []PostView{}})
		return
	}
	if len(q) > 64 {
		q = q[:64]
	}
	uq := strings.TrimPrefix(q, "@")
	rows, err := a.DB.Query(c, `
		SELECT `+userMiniCols+`
		FROM users u `+userMiniJoin+`
		WHERE lower(u.username) LIKE lower($1) || '%' OR lower(u.username) % lower($1) OR lower(u.display_name) % lower($1)
		   OR lower(u.display_name) LIKE '%' || lower($1) || '%'
		ORDER BY (lower(u.username) LIKE lower($1) || '%') DESC,
		         greatest(similarity(lower(u.username), lower($1)), similarity(lower(u.display_name), lower($1))) DESC,
		         u.followers_count DESC
		LIMIT 10`, uq)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	users, err := collectMinis(rows)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var ids []int64
	prow, err := a.DB.Query(c, `
		SELECT id FROM posts WHERE search @@ plainto_tsquery('simple', $1)
		ORDER BY ts_rank(search, plainto_tsquery('simple', $1)) DESC, created_at DESC LIMIT 24`, strings.TrimPrefix(q, "#"))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	for prow.Next() {
		var id int64
		if err := prow.Scan(&id); err != nil {
			prow.Close()
			httpx.Fail(c, err)
			return
		}
		ids = append(ids, id)
	}
	if err := prow.Err(); err != nil {
		httpx.Fail(c, err)
		return
	}
	posts, err := a.hydratePosts(c, httpx.UserID(c), ids)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"users": users, "posts": posts})
}
