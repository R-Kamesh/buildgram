package app

import (
	"context"
	"net/http"
	"strconv"

	"github.com/R-Kamesh/buildgram/api/internal/httpx"
	"github.com/R-Kamesh/buildgram/api/internal/notify"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

const notificationSelect = `
	SELECT n.id, n.kind, n.post_id, n.read_at IS NOT NULL, n.created_at, pm.media_id, ` + userMiniCols + `
	FROM notifications n
	JOIN users u ON u.id = n.actor_id ` + userMiniJoin + `
	LEFT JOIN posts pm ON pm.id = n.post_id`

func scanNotifications(rows interface {
	Next() bool
	Scan(...any) error
	Close()
	Err() error
}) ([]NotificationView, error) {
	out := []NotificationView{}
	for rows.Next() {
		var n NotificationView
		var thumb, avatarID *uuid.UUID
		var blur *string
		scan := []any{&n.ID, &n.Kind, &n.PostID, &n.Read, &n.CreatedAt, &thumb}
		scan = append(scan, scanUserMini(&n.Actor, &avatarID, &blur)...)
		if err := rows.Scan(scan...); err != nil {
			rows.Close()
			return nil, err
		}
		finishMini(&n.Actor, avatarID, blur)
		if thumb != nil {
			n.PostThumb = "/media/" + thumb.String() + "/sm"
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (a *App) notifications(c *gin.Context) {
	me := httpx.UserID(c)
	before, _ := strconv.ParseInt(c.Query("cursor"), 10, 64)
	if before <= 0 {
		before = 1<<63 - 1
	}
	limit := httpx.Limit(c, 30, 100)
	rows, err := a.DB.Query(c, notificationSelect+` WHERE n.user_id = $1 AND n.id < $2 ORDER BY n.id DESC LIMIT $3`, me, before, limit+1)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	items, err := scanNotifications(rows)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	page := Page[NotificationView]{Items: items}
	if len(items) > limit {
		page.Items = items[:limit]
		page.NextCursor = itoa(items[limit-1].ID)
	}
	c.JSON(http.StatusOK, page)
}

func (a *App) unreadCount(c *gin.Context) {
	var n int
	if err := a.DB.QueryRow(c, `SELECT count(*) FROM notifications WHERE user_id = $1 AND read_at IS NULL`, httpx.UserID(c)).Scan(&n); err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"count": n})
}

// markRead marks everything up to and including upTo (or everything) as read.
func (a *App) markRead(c *gin.Context) {
	var in struct {
		UpTo int64 `json:"upTo"`
	}
	_ = c.ShouldBindJSON(&in)
	if in.UpTo <= 0 {
		in.UpTo = 1<<63 - 1
	}
	if _, err := a.DB.Exec(c, `UPDATE notifications SET read_at = now() WHERE user_id = $1 AND id <= $2 AND read_at IS NULL`,
		httpx.UserID(c), in.UpTo); err != nil {
		httpx.Fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// deliverNotification is the notification.created handler: it pushes the full view to the user's sockets.
func (a *App) deliverNotification(ctx context.Context, userID, id int64) error {
	rows, err := a.DB.Query(ctx, notificationSelect+` WHERE n.id = $1`, id)
	if err != nil {
		return err
	}
	items, err := scanNotifications(rows)
	if err != nil || len(items) == 0 {
		return err // deleted since (e.g. the post went away): nothing to send
	}
	return a.publish(ctx, userID, "notification", items[0])
}

func (a *App) publish(ctx context.Context, userID int64, typ string, data any) error {
	return notify.Publish(ctx, a.Redis, userID, typ, data)
}

func (a *App) websocket(c *gin.Context) {
	var origins []string
	if a.Cfg.Env == "development" {
		origins = []string{"localhost:*", "127.0.0.1:*"}
	}
	a.Hub.Serve(c.Writer, c.Request, a.Signer.Verify, origins)
}
