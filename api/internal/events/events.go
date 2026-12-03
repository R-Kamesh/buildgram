// Package events implements the transactional outbox and the Redis Streams consumer.
//
// Flow: a handler writes its change AND an outbox row in one Postgres transaction (Emit). The relay
// copies unpublished rows to the Redis stream and marks them published. Workers read the stream in a
// consumer group, handle each event and acknowledge it. Delivery is at-least-once (a crash after XADD but
// before marking the row published re-sends it), so every handler is idempotent.
package events

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"time"

	"github.com/R-Kamesh/buildgram/api/internal/metrics"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

const (
	Stream = "bg:events"
	Group  = "workers"

	TopicPostCreated  = "post.created"
	TopicPostDeleted  = "post.deleted"
	TopicMediaUpload  = "media.uploaded"
	TopicNotification = "notification.created"
)

// Emit stores an event in the outbox as part of the caller's transaction.
func Emit(ctx context.Context, tx pgx.Tx, topic string, payload any) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO outbox (topic, payload) VALUES ($1, $2)`, topic, b)
	return err
}

// Relay moves outbox rows to the stream. Several relays can run at once: SKIP LOCKED gives each a
// disjoint batch.
type Relay struct {
	DB    *pgxpool.Pool
	Redis *redis.Client
	Every time.Duration
}

func (r *Relay) Run(ctx context.Context) {
	t := time.NewTicker(r.Every)
	defer t.Stop()
	for {
		n, err := r.RelayOnce(ctx)
		if err != nil && ctx.Err() == nil {
			slog.Error("outbox relay", "err", err)
		}
		if n > 0 {
			continue // drain backlog without waiting
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (r *Relay) RelayOnce(ctx context.Context) (int, error) {
	n := 0
	err := pgx.BeginFunc(ctx, r.DB, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, topic, payload FROM outbox WHERE published_at IS NULL
			ORDER BY id LIMIT 200 FOR UPDATE SKIP LOCKED`)
		if err != nil {
			return err
		}
		type row struct {
			id      int64
			topic   string
			payload []byte
		}
		var batch []row
		for rows.Next() {
			var x row
			if err := rows.Scan(&x.id, &x.topic, &x.payload); err != nil {
				return err
			}
			batch = append(batch, x)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if len(batch) == 0 {
			return nil
		}
		pipe := r.Redis.Pipeline()
		ids := make([]int64, 0, len(batch))
		for _, x := range batch {
			pipe.XAdd(ctx, &redis.XAddArgs{Stream: Stream, MaxLen: 100_000, Approx: true,
				Values: map[string]any{"topic": x.topic, "payload": string(x.payload), "outbox_id": x.id}})
			ids = append(ids, x.id)
		}
		if _, err := pipe.Exec(ctx); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE outbox SET published_at = now() WHERE id = ANY($1)`, ids); err != nil {
			return err
		}
		n = len(batch)
		metrics.EventsRelayed.Add(float64(n))
		return nil
	})
	return n, err
}

type Handler func(ctx context.Context, payload json.RawMessage) error

// Consumer reads the stream in a consumer group and dispatches by topic.
type Consumer struct {
	Redis    *redis.Client
	Name     string
	Handlers map[string]Handler
	// Events left unacknowledged this long (their consumer died) are claimed and retried.
	ReclaimAfter time.Duration
}

func ConsumerName() string {
	host, _ := os.Hostname()
	return host + "-" + strconv.Itoa(os.Getpid())
}

func EnsureGroup(ctx context.Context, rdb *redis.Client) error {
	err := rdb.XGroupCreateMkStream(ctx, Stream, Group, "0").Err()
	if err != nil && err.Error() != "BUSYGROUP Consumer Group name already exists" {
		return err
	}
	return nil
}

func (c *Consumer) Run(ctx context.Context) {
	if err := EnsureGroup(ctx, c.Redis); err != nil {
		slog.Error("create consumer group", "err", err)
	}
	lastReclaim := time.Time{}
	for ctx.Err() == nil {
		if time.Since(lastReclaim) > c.ReclaimAfter/2 {
			c.reclaim(ctx)
			lastReclaim = time.Now()
		}
		streams, err := c.Redis.XReadGroup(ctx, &redis.XReadGroupArgs{
			Group: Group, Consumer: c.Name, Streams: []string{Stream, ">"}, Count: 50, Block: 2 * time.Second,
		}).Result()
		if err != nil {
			if errors.Is(err, redis.Nil) || ctx.Err() != nil {
				continue
			}
			slog.Error("xreadgroup", "err", err)
			time.Sleep(time.Second)
			continue
		}
		for _, s := range streams {
			for _, m := range s.Messages {
				c.handle(ctx, m)
			}
		}
	}
}

// ProcessPending handles everything currently in the stream once (used by tests to run the pipeline
// deterministically).
func (c *Consumer) ProcessPending(ctx context.Context) error {
	if err := EnsureGroup(ctx, c.Redis); err != nil {
		return err
	}
	for {
		streams, err := c.Redis.XReadGroup(ctx, &redis.XReadGroupArgs{
			Group: Group, Consumer: c.Name, Streams: []string{Stream, ">"}, Count: 100, Block: -1,
		}).Result()
		if errors.Is(err, redis.Nil) {
			return nil
		}
		if err != nil {
			return err
		}
		n := 0
		for _, s := range streams {
			for _, m := range s.Messages {
				c.handle(ctx, m)
				n++
			}
		}
		if n == 0 {
			return nil
		}
	}
}

func (c *Consumer) reclaim(ctx context.Context) {
	msgs, _, err := c.Redis.XAutoClaim(ctx, &redis.XAutoClaimArgs{
		Stream: Stream, Group: Group, Consumer: c.Name, MinIdle: c.ReclaimAfter, Start: "0-0", Count: 50,
	}).Result()
	if err != nil {
		return
	}
	for _, m := range msgs {
		c.handle(ctx, m)
	}
}

func (c *Consumer) handle(ctx context.Context, m redis.XMessage) {
	topic, _ := m.Values["topic"].(string)
	payload, _ := m.Values["payload"].(string)
	h, ok := c.Handlers[topic]
	if !ok {
		c.Redis.XAck(ctx, Stream, Group, m.ID)
		return
	}
	hctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	err := h(hctx, json.RawMessage(payload))
	cancel()
	if err != nil {
		// Not acknowledged: it stays pending and is retried by reclaim after ReclaimAfter.
		metrics.EventsHandled.WithLabelValues(topic, "error").Inc()
		slog.Error("event handler failed", "topic", topic, "id", m.ID, "err", err)
		return
	}
	metrics.EventsHandled.WithLabelValues(topic, "ok").Inc()
	c.Redis.XAck(ctx, Stream, Group, m.ID)
}

func (c *Consumer) String() string { return fmt.Sprintf("consumer(%s)", c.Name) }
