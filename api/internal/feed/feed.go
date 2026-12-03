// Package feed builds home timelines with a hybrid fan-out.
//
//   - Push (fan-out on write): when a normal account posts, a worker adds the post id to every
//     follower's Redis timeline (a sorted set scored by time). Reading is then one ZREVRANGE.
//   - Pull (fan-out on read): accounts with more than CelebThreshold followers are skipped at write
//     time (one post would cost millions of writes). Their recent posts are fetched from Postgres at
//     read time and merged in.
//
// Redis holds only rebuildable data. If a timeline key is missing (new user, eviction, flushed
// Redis), it is rebuilt from Postgres on the next read.
package feed

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/R-Kamesh/buildgram/api/internal/metrics"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

type Service struct {
	DB             *pgxpool.Pool
	Redis          *redis.Client
	CelebThreshold int
	Cap            int
}

func tlKey(userID int64) string { return "tl:" + strconv.FormatInt(userID, 10) }

// The marker member keeps an "existing but empty" timeline distinguishable from a missing one.
const marker = "m"

// Entry is a post reference ordered by (created_at, id), newest first.
type Entry struct {
	PostID int64
	AtMS   int64
}

// Cursor encodes the last entry of a page: "<ms>_<id>". The next page has strictly older entries.
type Cursor struct {
	AtMS   int64
	PostID int64
}

func (c Cursor) String() string { return fmt.Sprintf("%d_%d", c.AtMS, c.PostID) }

func ParseCursor(s string) (*Cursor, error) {
	if s == "" {
		return nil, nil
	}
	a, b, ok := strings.Cut(s, "_")
	if !ok {
		return nil, errors.New("bad cursor")
	}
	ms, err1 := strconv.ParseInt(a, 10, 64)
	id, err2 := strconv.ParseInt(b, 10, 64)
	if err1 != nil || err2 != nil {
		return nil, errors.New("bad cursor")
	}
	return &Cursor{AtMS: ms, PostID: id}, nil
}

func before(e Entry, c *Cursor) bool {
	return c == nil || e.AtMS < c.AtMS || (e.AtMS == c.AtMS && e.PostID < c.PostID)
}

func newer(a, b Entry) bool { return a.AtMS > b.AtMS || (a.AtMS == b.AtMS && a.PostID > b.PostID) }

// FanOut pushes one new post into the timelines of the author and (unless the author is a celebrity)
// every follower. Idempotent: ZADD of the same member is a no-op, so redelivered events are harmless.
func (s *Service) FanOut(ctx context.Context, authorID, postID int64, at time.Time) (int, error) {
	var followers int
	if err := s.DB.QueryRow(ctx, `SELECT followers_count FROM users WHERE id = $1`, authorID).Scan(&followers); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, nil
		}
		return 0, err
	}
	z := redis.Z{Score: float64(at.UnixMilli()), Member: strconv.FormatInt(postID, 10)}
	writes := 0
	if err := s.addIfExists(ctx, []int64{authorID}, z); err != nil {
		return 0, err
	}
	writes++
	if followers > s.CelebThreshold {
		metrics.FanoutPosts.WithLabelValues("skipped_celebrity").Inc()
		return writes, nil
	}

	// Page through followers by id so a large follower list never sits in memory at once.
	var last int64
	for {
		rows, err := s.DB.Query(ctx, `SELECT follower_id FROM follows WHERE followee_id = $1 AND follower_id > $2
			ORDER BY follower_id LIMIT 1000`, authorID, last)
		if err != nil {
			return writes, err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
		if err != nil {
			return writes, err
		}
		if len(ids) == 0 {
			break
		}
		if err := s.addIfExists(ctx, ids, z); err != nil {
			return writes, err
		}
		writes += len(ids)
		last = ids[len(ids)-1]
	}
	metrics.FanoutPosts.WithLabelValues("push").Inc()
	metrics.FanoutWrites.Add(float64(writes))
	return writes, nil
}

// Only timelines that already exist are updated: a missing one will be rebuilt from Postgres (which
// already has the post), and adding to it now would make a partial timeline look complete.
var addIfExists = redis.NewScript(`
local cap = tonumber(ARGV[3])
for i, key in ipairs(KEYS) do
  if redis.call('EXISTS', key) == 1 then
    redis.call('ZADD', key, ARGV[1], ARGV[2])
    local n = redis.call('ZCARD', key)
    if n > cap + 1 then redis.call('ZREMRANGEBYRANK', key, 1, n - cap - 1) end
  end
end
return 1
`)

func (s *Service) addIfExists(ctx context.Context, userIDs []int64, z redis.Z) error {
	err := s.addIfExistsOnce(ctx, userIDs, z)
	// Pipelined scripts go out as EVALSHA, which cannot fall back to EVAL. After a Redis restart the
	// script cache is empty: load it and retry (ZADD is idempotent, so the retry is safe).
	if err != nil && redis.HasErrorPrefix(err, "NOSCRIPT") {
		if err := addIfExists.Load(ctx, s.Redis).Err(); err != nil {
			return err
		}
		err = s.addIfExistsOnce(ctx, userIDs, z)
	}
	return err
}

func (s *Service) addIfExistsOnce(ctx context.Context, userIDs []int64, z redis.Z) error {
	pipe := s.Redis.Pipeline()
	for start := 0; start < len(userIDs); start += 200 {
		end := min(start+200, len(userIDs))
		keys := make([]string, 0, end-start)
		for _, id := range userIDs[start:end] {
			keys = append(keys, tlKey(id))
		}
		addIfExists.EvalSha(ctx, pipe, keys, z.Score, z.Member, s.Cap)
	}
	_, err := pipe.Exec(ctx)
	return err
}

// Invalidate drops a timeline; the next read rebuilds it. Used after follow/unfollow.
func (s *Service) Invalidate(ctx context.Context, userID int64) error {
	return s.Redis.Del(ctx, tlKey(userID)).Err()
}

// Remove deletes a post from the timelines of the author's followers (best effort; reads also skip
// ids whose post no longer exists).
func (s *Service) Remove(ctx context.Context, authorID, postID int64) error {
	member := strconv.FormatInt(postID, 10)
	if err := s.Redis.ZRem(ctx, tlKey(authorID), member).Err(); err != nil {
		return err
	}
	var last int64
	for {
		rows, err := s.DB.Query(ctx, `SELECT follower_id FROM follows WHERE followee_id = $1 AND follower_id > $2
			ORDER BY follower_id LIMIT 1000`, authorID, last)
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			return nil
		}
		pipe := s.Redis.Pipeline()
		for _, id := range ids {
			pipe.ZRem(ctx, tlKey(id), member)
		}
		if _, err := pipe.Exec(ctx); err != nil {
			return err
		}
		last = ids[len(ids)-1]
	}
}

// Page returns up to limit post ids for userID's home feed, newest first, strictly older than cursor.
func (s *Service) Page(ctx context.Context, userID int64, cur *Cursor, limit int) ([]Entry, *Cursor, error) {
	pushed, err := s.readTimeline(ctx, userID, cur, limit+1)
	if err != nil {
		return nil, nil, err
	}
	pulled, err := s.celebrityPosts(ctx, userID, cur, limit+1)
	if err != nil {
		return nil, nil, err
	}

	// Merge two newest-first lists, dropping duplicates (a post can be in both if the author crossed
	// the threshold after fan-out).
	out := make([]Entry, 0, limit+1)
	seen := map[int64]bool{}
	i, j := 0, 0
	for len(out) < limit+1 && (i < len(pushed) || j < len(pulled)) {
		var e Entry
		if j >= len(pulled) || (i < len(pushed) && newer(pushed[i], pulled[j])) {
			e = pushed[i]
			i++
		} else {
			e = pulled[j]
			j++
		}
		if !seen[e.PostID] {
			seen[e.PostID] = true
			out = append(out, e)
		}
	}

	var next *Cursor
	if len(out) > limit {
		out = out[:limit]
		last := out[len(out)-1]
		next = &Cursor{AtMS: last.AtMS, PostID: last.PostID}
	}
	return out, next, nil
}

func (s *Service) readTimeline(ctx context.Context, userID int64, cur *Cursor, n int) ([]Entry, error) {
	key := tlKey(userID)
	exists, err := s.Redis.Exists(ctx, key).Result()
	if err != nil {
		return nil, err
	}
	if exists == 0 {
		metrics.FeedReads.WithLabelValues("rebuild").Inc()
		if err := s.Rebuild(ctx, userID); err != nil {
			return nil, err
		}
	} else {
		metrics.FeedReads.WithLabelValues("hit").Inc()
	}

	max := "+inf"
	if cur != nil {
		max = strconv.FormatInt(cur.AtMS, 10)
	}
	var out []Entry
	offset := int64(0)
	// Entries with the same millisecond as the cursor may need skipping, so read a little extra.
	for len(out) < n {
		zs, err := s.Redis.ZRevRangeByScoreWithScores(ctx, key, &redis.ZRangeBy{
			Max: max, Min: "-inf", Offset: offset, Count: int64(n + 10),
		}).Result()
		if err != nil {
			return nil, err
		}
		if len(zs) == 0 {
			break
		}
		for _, z := range zs {
			m := z.Member.(string)
			if m == marker {
				continue
			}
			id, err := strconv.ParseInt(m, 10, 64)
			if err != nil {
				continue
			}
			e := Entry{PostID: id, AtMS: int64(z.Score)}
			if before(e, cur) {
				out = append(out, e)
			}
		}
		offset += int64(len(zs))
	}
	// Sorted sets order equal scores by member as strings; re-sort by (time, numeric id).
	sortEntries(out)
	if len(out) > n {
		out = out[:n]
	}
	return out, nil
}

// Rebuild loads the newest posts of the user and everyone they follow (except celebrities, which are
// pulled at read time) into a fresh Redis timeline.
func (s *Service) Rebuild(ctx context.Context, userID int64) error {
	rows, err := s.DB.Query(ctx, `
		SELECT p.id, p.created_at FROM posts p
		WHERE p.author_id = $1
		   OR p.author_id IN (SELECT f.followee_id FROM follows f JOIN users u ON u.id = f.followee_id
		                      WHERE f.follower_id = $1 AND u.followers_count <= $2)
		ORDER BY p.created_at DESC, p.id DESC
		LIMIT $3`, userID, s.CelebThreshold, s.Cap)
	if err != nil {
		return err
	}
	zs := []redis.Z{{Score: 0, Member: marker}}
	for rows.Next() {
		var id int64
		var at time.Time
		if err := rows.Scan(&id, &at); err != nil {
			rows.Close()
			return err
		}
		zs = append(zs, redis.Z{Score: float64(at.UnixMilli()), Member: strconv.FormatInt(id, 10)})
	}
	if err := rows.Err(); err != nil {
		return err
	}
	key := tlKey(userID)
	pipe := s.Redis.TxPipeline()
	pipe.Del(ctx, key)
	pipe.ZAdd(ctx, key, zs...)
	pipe.Expire(ctx, key, 7*24*time.Hour) // idle users' timelines age out; rebuilt on return
	_, err = pipe.Exec(ctx)
	return err
}

func (s *Service) celebrityPosts(ctx context.Context, userID int64, cur *Cursor, n int) ([]Entry, error) {
	q := `SELECT p.id, floor(extract(epoch FROM p.created_at) * 1000)::bigint AS ms
		FROM follows f
		JOIN users u ON u.id = f.followee_id AND u.followers_count > $2
		JOIN LATERAL (
			SELECT id, created_at FROM posts
			WHERE author_id = f.followee_id
			  AND ($3::bigint IS NULL OR floor(extract(epoch FROM created_at) * 1000)::bigint < $3
			       OR (floor(extract(epoch FROM created_at) * 1000)::bigint = $3 AND id < $4))
			ORDER BY created_at DESC, id DESC LIMIT $5
		) p ON true
		WHERE f.follower_id = $1
		ORDER BY p.created_at DESC, p.id DESC LIMIT $5`
	var atMS, pid *int64
	if cur != nil {
		atMS, pid = &cur.AtMS, &cur.PostID
	}
	rows, err := s.DB.Query(ctx, q, userID, s.CelebThreshold, atMS, pid, n)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Entry, error) {
		var e Entry
		err := r.Scan(&e.PostID, &e.AtMS)
		return e, err
	})
}

func sortEntries(es []Entry) {
	// insertion sort: lists are short and almost sorted already
	for i := 1; i < len(es); i++ {
		for j := i; j > 0 && newer(es[j], es[j-1]); j-- {
			es[j], es[j-1] = es[j-1], es[j]
		}
	}
}
