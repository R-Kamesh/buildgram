package app

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/R-Kamesh/buildgram/api/internal/events"
	"github.com/R-Kamesh/buildgram/api/internal/httpx"
	"github.com/jackc/pgx/v5"
)

// keyCursor is a keyset position "<unix micros>_<id>". Postgres stores microseconds, so the
// round trip is exact and (created_at, id) comparisons never skip or repeat a row.
type keyCursor struct {
	At time.Time
	ID int64
}

func (k keyCursor) String() string { return fmt.Sprintf("%d_%d", k.At.UnixMicro(), k.ID) }

// parseKeyCursor returns nil for an empty cursor (first page).
func parseKeyCursor(s string) (*keyCursor, error) {
	if s == "" {
		return nil, nil
	}
	us, id, ok := strings.Cut(s, "_")
	if !ok {
		return nil, httpx.BadRequest("Invalid cursor.")
	}
	u, err1 := strconv.ParseInt(us, 10, 64)
	i, err2 := strconv.ParseInt(id, 10, 64)
	if err1 != nil || err2 != nil {
		return nil, httpx.BadRequest("Invalid cursor.")
	}
	return &keyCursor{At: time.UnixMicro(u).UTC(), ID: i}, nil
}

// keysetArgs gives (time, id) bounds for "(created_at, id) < ($n, $n+1)"; the first page uses +infinity.
func keysetArgs(k *keyCursor) (time.Time, int64) {
	if k == nil {
		return time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC), 1<<63 - 1
	}
	return k.At, k.ID
}

// notifyTx records a notification and queues its live push, in the caller's transaction.
// Self-actions are ignored, and a repeat of the same action within an hour is not notified twice.
func notifyTx(ctx context.Context, tx pgx.Tx, userID, actorID int64, kind string, postID *int64) error {
	if userID == actorID {
		return nil
	}
	var id int64
	err := tx.QueryRow(ctx, `
		INSERT INTO notifications (user_id, actor_id, kind, post_id)
		SELECT $1, $2, $3, $4
		WHERE NOT EXISTS (
			SELECT 1 FROM notifications
			WHERE user_id = $1 AND actor_id = $2 AND kind = $3 AND post_id IS NOT DISTINCT FROM $4
			  AND kind <> 'comment' AND created_at > now() - interval '1 hour')
		RETURNING id`, userID, actorID, kind, postID).Scan(&id)
	if isNoRows(err) {
		return nil
	}
	if err != nil {
		return err
	}
	return events.Emit(ctx, tx, events.TopicNotification, map[string]int64{"userId": userID, "id": id})
}
