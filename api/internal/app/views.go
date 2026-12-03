package app

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// JSON shapes returned by the API.

type MediaView struct {
	ID       string            `json:"id"`
	Status   string            `json:"status"`
	Width    int               `json:"width,omitempty"`
	Height   int               `json:"height,omitempty"`
	Blurhash string            `json:"blurhash,omitempty"`
	URLs     map[string]string `json:"urls,omitempty"`
	Error    string            `json:"error,omitempty"`
}

type UserMini struct {
	ID             int64  `json:"id"`
	Username       string `json:"username"`
	DisplayName    string `json:"displayName"`
	AvatarURL      string `json:"avatarUrl,omitempty"`
	AvatarBlurhash string `json:"avatarBlurhash,omitempty"`
}

type UserView struct {
	UserMini
	Bio            string    `json:"bio"`
	FollowersCount int       `json:"followersCount"`
	FollowingCount int       `json:"followingCount"`
	PostsCount     int       `json:"postsCount"`
	IsFollowing    bool      `json:"isFollowing"`
	FollowsYou     bool      `json:"followsYou"`
	IsMe           bool      `json:"isMe"`
	CreatedAt      time.Time `json:"createdAt"`
}

type PostView struct {
	ID           int64     `json:"id"`
	Author       UserMini  `json:"author"`
	Media        MediaView `json:"media"`
	Caption      string    `json:"caption"`
	LikeCount    int       `json:"likeCount"`
	CommentCount int       `json:"commentCount"`
	LikedByMe    bool      `json:"likedByMe"`
	CreatedAt    time.Time `json:"createdAt"`
}

type CommentView struct {
	ID        int64     `json:"id"`
	PostID    int64     `json:"postId"`
	Author    UserMini  `json:"author"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
}

type NotificationView struct {
	ID        int64     `json:"id"`
	Kind      string    `json:"kind"`
	Actor     UserMini  `json:"actor"`
	PostID    *int64    `json:"postId,omitempty"`
	PostThumb string    `json:"postThumb,omitempty"`
	Read      bool      `json:"read"`
	CreatedAt time.Time `json:"createdAt"`
}

type Page[T any] struct {
	Items      []T    `json:"items"`
	NextCursor string `json:"nextCursor,omitempty"`
}

func mediaURLs(id uuid.UUID) map[string]string {
	s := id.String()
	return map[string]string{"sm": "/media/" + s + "/sm", "md": "/media/" + s + "/md", "lg": "/media/" + s + "/lg"}
}

func avatarURL(id *uuid.UUID) string {
	if id == nil {
		return ""
	}
	return "/media/" + id.String() + "/sm"
}

func strOr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// The SELECT list and scan for a user's public "mini" card, with its avatar.
const userMiniCols = `u.id, u.username, u.display_name, u.avatar_media_id, av.blurhash`
const userMiniJoin = `LEFT JOIN media av ON av.id = u.avatar_media_id`

func scanUserMini(dst *UserMini, avatarID **uuid.UUID, blur **string) []any {
	return []any{&dst.ID, &dst.Username, &dst.DisplayName, avatarID, blur}
}

func finishMini(u *UserMini, avatarID *uuid.UUID, blur *string) {
	u.AvatarURL = avatarURL(avatarID)
	u.AvatarBlurhash = strOr(blur)
}

// hydratePosts loads full post views for ids, keeping the given order and skipping deleted posts.
func (a *App) hydratePosts(ctx context.Context, viewer int64, ids []int64) ([]PostView, error) {
	return hydrateWith(ctx, a.DB, viewer, ids)
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func hydrateWith(ctx context.Context, db querier, viewer int64, ids []int64) ([]PostView, error) {
	if len(ids) == 0 {
		return []PostView{}, nil
	}
	rows, err := db.Query(ctx, `
		SELECT p.id, p.caption, p.like_count, p.comment_count, p.created_at,
		       `+userMiniCols+`,
		       m.id, m.width, m.height, m.blurhash,
		       EXISTS (SELECT 1 FROM likes l WHERE l.post_id = p.id AND l.user_id = $2)
		FROM posts p
		JOIN users u ON u.id = p.author_id
		JOIN media m ON m.id = p.media_id
		`+userMiniJoin+`
		WHERE p.id = ANY($1)`, ids, viewer)
	if err != nil {
		return nil, err
	}
	byID := map[int64]PostView{}
	for rows.Next() {
		var p PostView
		var avatarID *uuid.UUID
		var avBlur, mBlur *string
		var mID uuid.UUID
		var w, h *int
		scan := []any{&p.ID, &p.Caption, &p.LikeCount, &p.CommentCount, &p.CreatedAt}
		scan = append(scan, scanUserMini(&p.Author, &avatarID, &avBlur)...)
		scan = append(scan, &mID, &w, &h, &mBlur, &p.LikedByMe)
		if err := rows.Scan(scan...); err != nil {
			rows.Close()
			return nil, err
		}
		finishMini(&p.Author, avatarID, avBlur)
		p.Media = MediaView{ID: mID.String(), Status: "ready", Blurhash: strOr(mBlur), URLs: mediaURLs(mID)}
		if w != nil && h != nil {
			p.Media.Width, p.Media.Height = *w, *h
		}
		byID[p.ID] = p
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]PostView, 0, len(ids))
	for _, id := range ids {
		if p, ok := byID[id]; ok {
			out = append(out, p)
		}
	}
	return out, nil
}

func (a *App) loadUser(ctx context.Context, viewer int64, where string, arg any) (*UserView, error) {
	var u UserView
	var avatarID *uuid.UUID
	var blur *string
	scan := scanUserMini(&u.UserMini, &avatarID, &blur)
	scan = append(scan, &u.Bio, &u.FollowersCount, &u.FollowingCount, &u.PostsCount, &u.CreatedAt, &u.IsFollowing, &u.FollowsYou)
	err := a.DB.QueryRow(ctx, `
		SELECT `+userMiniCols+`, u.bio, u.followers_count, u.following_count, u.posts_count, u.created_at,
		       EXISTS (SELECT 1 FROM follows WHERE follower_id = $2 AND followee_id = u.id),
		       EXISTS (SELECT 1 FROM follows WHERE follower_id = u.id AND followee_id = $2)
		FROM users u `+userMiniJoin+` WHERE `+where, arg, viewer).Scan(scan...)
	if err != nil {
		return nil, err
	}
	finishMini(&u.UserMini, avatarID, blur)
	u.IsMe = viewer != 0 && viewer == u.ID
	return &u, nil
}

func collectMinis(rows pgx.Rows, extra ...any) ([]UserMini, error) {
	var out []UserMini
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
	}
	if out == nil {
		out = []UserMini{}
	}
	return out, rows.Err()
}
