package app

import (
	"context"
	"encoding/json"
	"time"

	"github.com/R-Kamesh/buildgram/api/internal/events"
	"github.com/R-Kamesh/buildgram/api/internal/metrics"
	"github.com/google/uuid"
)

func observeMedia(d time.Duration) { metrics.MediaProcessing.Observe(d.Seconds()) }

// Handlers maps outbox topics to their background work. Every handler is idempotent because the
// stream delivers at least once.
func (a *App) Handlers() map[string]events.Handler {
	return map[string]events.Handler{
		events.TopicPostCreated: func(ctx context.Context, raw json.RawMessage) error {
			var e postEvent
			if err := json.Unmarshal(raw, &e); err != nil {
				return nil // malformed: drop rather than retry forever
			}
			_, err := a.Feed.FanOut(ctx, e.AuthorID, e.PostID, time.UnixMilli(e.AtMS))
			return err
		},
		events.TopicPostDeleted: func(ctx context.Context, raw json.RawMessage) error {
			var e postEvent
			if err := json.Unmarshal(raw, &e); err != nil {
				return nil
			}
			return a.Feed.Remove(ctx, e.AuthorID, e.PostID)
		},
		events.TopicMediaUpload: func(ctx context.Context, raw json.RawMessage) error {
			var e struct {
				MediaID string `json:"mediaId"`
			}
			if err := json.Unmarshal(raw, &e); err != nil {
				return nil
			}
			id, err := uuid.Parse(e.MediaID)
			if err != nil {
				return nil
			}
			return a.processMedia(ctx, id)
		},
		events.TopicNotification: func(ctx context.Context, raw json.RawMessage) error {
			var e struct {
				UserID int64 `json:"userId"`
				ID     int64 `json:"id"`
			}
			if err := json.Unmarshal(raw, &e); err != nil {
				return nil
			}
			return a.deliverNotification(ctx, e.UserID, e.ID)
		},
	}
}
