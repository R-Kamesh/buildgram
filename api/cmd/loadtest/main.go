// Command loadtest drives a running BuildGram server with a realistic read-heavy mix and reports
// per-endpoint latency percentiles. With -fanout it also benchmarks feed fan-out directly.
//
//	go run ./cmd/loadtest -base http://localhost:8090 -c 50 -d 30s
//	go run ./cmd/loadtest -fanout 10000
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"math/rand/v2"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/R-Kamesh/buildgram/api/internal/config"
	"github.com/R-Kamesh/buildgram/api/internal/db"
	"github.com/R-Kamesh/buildgram/api/internal/feed"
	"github.com/redis/go-redis/v9"
)

var users = []string{"demo", "mira.lens", "kai.tides", "noor.after.dark", "theo.grain", "ira.rings", "luca.dunes",
	"arjun.peaks", "yuki.candy", "omar.metro", "elena.forms", "felix.tide", "priya.bloom", "zara.sky"}

type sample struct {
	route string
	dur   time.Duration
	ok    bool
}

func main() {
	base := flag.String("base", "http://localhost:8090", "server URL")
	conc := flag.Int("c", 50, "concurrent virtual users")
	dur := flag.Duration("d", 30*time.Second, "test duration")
	password := flag.String("password", "buildgram-demo", "password of the seeded accounts")
	fanout := flag.Int("fanout", 0, "benchmark fan-out to N synthetic followers instead (needs DATABASE_URL/REDIS_URL)")
	flag.Parse()
	if *fanout > 0 {
		benchFanout(*fanout)
		return
	}

	client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{MaxIdleConnsPerHost: *conc * 2}}
	tokens := make([]string, len(users))
	for i, u := range users {
		b, _ := json.Marshal(map[string]string{"login": u, "password": *password})
		res, err := client.Post(*base+"/api/v1/auth/login", "application/json", bytes.NewReader(b))
		if err != nil {
			log.Fatal(err)
		}
		var out struct{ AccessToken string }
		_ = json.NewDecoder(res.Body).Decode(&out)
		res.Body.Close()
		if out.AccessToken == "" {
			log.Fatalf("login %s failed (%d): is the server seeded and RATE_LIMIT=false?", u, res.StatusCode)
		}
		tokens[i] = out.AccessToken
	}
	var postIDs []int64
	{
		res, err := client.Get(*base + "/api/v1/explore?limit=60")
		if err != nil {
			log.Fatal(err)
		}
		var page struct{ Items []struct{ ID int64 } }
		_ = json.NewDecoder(res.Body).Decode(&page)
		res.Body.Close()
		for _, p := range page.Items {
			postIDs = append(postIDs, p.ID)
		}
	}

	samples := make(chan sample, 4096)
	var total atomic.Int64
	ctx, cancel := context.WithTimeout(context.Background(), *dur)
	defer cancel()
	var wg sync.WaitGroup
	for w := 0; w < *conc; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := rand.New(rand.NewPCG(uint64(w), 99))
			for ctx.Err() == nil {
				tok := tokens[r.IntN(len(tokens))]
				pid := postIDs[r.IntN(len(postIDs))]
				var route, method, path string
				switch x := r.IntN(100); {
				case x < 60:
					route, method, path = "GET /feed", "GET", "/api/v1/feed?limit=12"
				case x < 80:
					route, method, path = "GET /explore", "GET", "/api/v1/explore?limit=24"
				case x < 92:
					route, method, path = "GET /posts/:id", "GET", fmt.Sprintf("/api/v1/posts/%d", pid)
				default:
					route, path = "POST|DELETE /posts/:id/like", fmt.Sprintf("/api/v1/posts/%d/like", pid)
					method = "POST"
					if r.IntN(2) == 0 {
						method = "DELETE"
					}
				}
				req, _ := http.NewRequestWithContext(ctx, method, *base+path, nil)
				req.Header.Set("Authorization", "Bearer "+tok)
				start := time.Now()
				res, err := client.Do(req)
				d := time.Since(start)
				ok := err == nil && res.StatusCode < 400
				if res != nil {
					_, _ = io.Copy(io.Discard, res.Body)
					res.Body.Close()
				}
				if ctx.Err() != nil {
					return
				}
				total.Add(1)
				samples <- sample{route, d, ok}
			}
		}()
	}
	by := map[string][]time.Duration{}
	errs := map[string]int{}
	done := make(chan struct{})
	go func() {
		for s := range samples {
			by[s.route] = append(by[s.route], s.dur)
			if !s.ok {
				errs[s.route]++
			}
		}
		close(done)
	}()
	wg.Wait()
	close(samples)
	<-done

	var all []time.Duration
	routes := make([]string, 0, len(by))
	for r, ds := range by {
		routes = append(routes, r)
		all = append(all, ds...)
	}
	sort.Strings(routes)
	fmt.Printf("\n%d virtual users for %s against %s\n\n", *conc, *dur, *base)
	fmt.Printf("%-28s %8s %8s %8s %8s %7s\n", "route", "requests", "p50", "p95", "p99", "errors")
	fmt.Println(strings.Repeat("-", 72))
	for _, r := range routes {
		printRow(r, by[r], errs[r])
	}
	fmt.Println(strings.Repeat("-", 72))
	nerr := 0
	for _, n := range errs {
		nerr += n
	}
	printRow("all", all, nerr)
	fmt.Printf("\nthroughput: %.0f req/s\n", float64(total.Load())/dur.Seconds())
}

func pct(ds []time.Duration, p float64) time.Duration {
	if len(ds) == 0 {
		return 0
	}
	return ds[int(float64(len(ds)-1)*p)]
}

func printRow(name string, ds []time.Duration, errs int) {
	sort.Slice(ds, func(i, j int) bool { return ds[i] < ds[j] })
	ms := func(d time.Duration) string { return fmt.Sprintf("%.1fms", float64(d.Microseconds())/1000) }
	fmt.Printf("%-28s %8d %8s %8s %8s %6.2f%%\n", name, len(ds), ms(pct(ds, .5)), ms(pct(ds, .95)), ms(pct(ds, .99)),
		100*float64(errs)/float64(max(1, len(ds))))
}

// benchFanout creates an author with n followers whose timelines are warm, then times one fan-out.
func benchFanout(n int) {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()
	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()
	opt, _ := redis.ParseURL(cfg.RedisURL)
	rdb := redis.NewClient(opt)
	defer rdb.Close()

	tag := fmt.Sprintf("bench%d", time.Now().Unix()%100000)
	var author int64
	if err := pool.QueryRow(ctx, `INSERT INTO users (username, email, password_hash, display_name)
		VALUES ($1, $1 || '@bench.local', 'x', 'Bench author') RETURNING id`, tag).Scan(&author); err != nil {
		log.Fatal(err)
	}
	log.Printf("creating %d followers…", n)
	if _, err := pool.Exec(ctx, `
		WITH f AS (
			INSERT INTO users (username, email, password_hash, display_name)
			SELECT $1 || '_' || g, $1 || '_' || g || '@bench.local', 'x', 'Follower'
			FROM generate_series(1, $2) g RETURNING id)
		INSERT INTO follows (follower_id, followee_id) SELECT id, $3 FROM f`, tag, n, author); err != nil {
		log.Fatal(err)
	}
	_, _ = pool.Exec(ctx, `UPDATE users SET followers_count = $2 WHERE id = $1`, author, n)

	// Warm timelines (fan-out only writes to timelines that exist).
	rows, _ := pool.Query(ctx, `SELECT follower_id FROM follows WHERE followee_id = $1`, author)
	pipe := rdb.Pipeline()
	var ids []int64
	for rows.Next() {
		var id int64
		_ = rows.Scan(&id)
		ids = append(ids, id)
		pipe.ZAdd(ctx, fmt.Sprintf("tl:%d", id), redis.Z{Score: 0, Member: "m"})
	}
	rows.Close()
	if _, err := pipe.Exec(ctx); err != nil {
		log.Fatal(err)
	}

	svc := &feed.Service{DB: pool, Redis: rdb, CelebThreshold: n + 1, Cap: cfg.TimelineCap}
	var runs []time.Duration
	for i := 0; i < 5; i++ {
		start := time.Now()
		writes, err := svc.FanOut(ctx, author, int64(1_000_000_000+i), time.Now())
		if err != nil {
			log.Fatal(err)
		}
		runs = append(runs, time.Since(start))
		if i == 0 {
			log.Printf("one post -> %d timelines", writes)
		}
	}
	sort.Slice(runs, func(i, j int) bool { return runs[i] < runs[j] })
	fmt.Printf("fan-out to %d followers: median %s, best %s, worst %s (5 runs)\n", n, runs[2].Round(time.Millisecond), runs[0].Round(time.Millisecond), runs[4].Round(time.Millisecond))
	fmt.Printf("throughput: %.0f timeline writes/s\n", float64(n)/runs[2].Seconds())

	// Clean up.
	pipe = rdb.Pipeline()
	for _, id := range ids {
		pipe.Del(ctx, fmt.Sprintf("tl:%d", id))
	}
	_, _ = pipe.Exec(ctx)
	_, _ = pool.Exec(ctx, `DELETE FROM users WHERE username LIKE $1 || '%'`, tag)
	_ = os.Stdout.Sync()
}
