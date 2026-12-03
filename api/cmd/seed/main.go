// Command seed fills an empty database with demo people, generated artwork, follows, likes and comments.
//
//	go run ./cmd/seed            # refuses if already seeded
//	go run ./cmd/seed -reset     # wipes all app data first
package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"image/jpeg"
	"log"
	"math/rand/v2"
	"os"
	"runtime"
	"sort"
	"sync"
	"time"

	"github.com/R-Kamesh/buildgram/api/internal/auth"
	"github.com/R-Kamesh/buildgram/api/internal/config"
	"github.com/R-Kamesh/buildgram/api/internal/db"
	"github.com/R-Kamesh/buildgram/api/internal/media"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

type persona struct {
	user, name, bio string
	style, palette  string
	posts           int
}

var people = []persona{
	{"demo", "Demo Account", "A shared account for trying BuildGram. Post, like and comment freely.", "blobs", "dawn", 2},
	{"studio.atlas", "Atlas Studio", "Poster studio. Shapes, colour, rhythm. New print every few days.", "bauhaus", "bauhaus", 9},
	{"mira.lens", "Mira Okafor", "Chasing first and last light across ridgelines.", "landscape", "dusk", 6},
	{"kai.tides", "Kai Nakamura", "Long exposures of a restless sea.", "waves", "ocean", 5},
	{"noor.after.dark", "Noor Haddad", "Cities after midnight. Windows tell stories.", "city", "neon", 5},
	{"theo.grain", "Theo Lindqvist", "Out-of-focus on purpose.", "blobs", "mono", 4},
	{"ira.rings", "Ira Banerjee", "Patterns in wood, water and sound.", "rings", "forest", 4},
	{"luca.dunes", "Luca Ferreira", "Sand, wind, and too much sunscreen.", "landscape", "desert", 5},
	{"arjun.peaks", "Arjun Mehta", "Weekend climber, weekday engineer.", "landscape", "alpine", 4},
	{"yuki.candy", "Yuki Tanaka", "Colour first, questions later.", "blobs", "candy", 4},
	{"omar.metro", "Omar Siddiqui", "Night shifts and skyline walks.", "city", "dusk", 3},
	{"elena.forms", "Elena Petrova", "Grids, circles, and the space between.", "bauhaus", "candy", 4},
	{"felix.tide", "Felix Hartmann", "Cold water, warm coffee.", "waves", "alpine", 3},
	{"priya.bloom", "Priya Raman", "Soft light, slow mornings.", "blobs", "dawn", 4},
	{"max.contour", "Max Okonkwo", "Topography nerd.", "rings", "mono", 3},
	{"zara.sky", "Zara Ahmed", "Looking up, mostly.", "landscape", "dawn", 4},
	{"ben.static", "Ben Carter", "Signals and noise.", "rings", "neon", 3},
	{"lin.harbour", "Lin Zhou", "Harbour mornings.", "waves", "dawn", 3},
}

var captions = map[string][]string{
	"landscape": {"Golden hour never gets old #sunset #mountains", "Woke up at 4am for this. Worth it. #sunrise", "Layers on layers #landscape #hiking", "The quiet before the light #dawn", "Ridgelines for days #mountains #travel", "Haze, heat and a very patient tripod #landscape"},
	"waves":     {"Slow shutter, fast heartbeat #ocean #longexposure", "Every wave is a rough draft #sea", "Tide's coming in #waves #coast", "Blue on blue on blue #ocean", "The sea doesn't do straight lines #seascape"},
	"blobs":     {"Defocused on purpose #bokeh #abstract", "Colour study no. 12 #abstract #colour", "Soft edges only #minimal", "What the light looks like when you stop trying to see it #bokeh", "Morning in three colours #abstract"},
	"bauhaus":   {"New print: Quarter Turns #poster #bauhaus", "Grid study, round 4 #design #geometry", "Form follows fun #bauhaus #print", "Circles are just squares that relaxed #design", "Limited run, 50 copies #poster #art"},
	"city":      {"3am and the city is still talking #nightcity", "Counting windows on the walk home #citylights #urban", "Skyline after rain #night #city", "Every lit window is somebody's story #nightphotography", "The tower that never sleeps #urban"},
	"rings":     {"Growth rings #pattern #nature", "Sound, visualised #abstract", "Contours of a hill I keep climbing #topography", "Ripples #pattern #minimal", "Concentric thoughts #art"},
}

var comments = []string{"This is stunning", "The colours here!", "Wow", "Need this as a print", "How long did this take?", "Love the composition", "Saving this one", "Incredible light", "This is my new wallpaper", "So calm", "Beautiful work", "The texture is perfect", "Okay this is art", "Where is this?", "Obsessed with this palette", "Clean.", "That gradient though", "More of these please"}

func main() {
	reset := flag.Bool("reset", false, "delete all app data first")
	flag.Parse()
	password := os.Getenv("SEED_PASSWORD")
	if password == "" {
		password = "buildgram-demo"
	}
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
	if err := db.Migrate(ctx, pool); err != nil {
		log.Fatal(err)
	}

	if *reset {
		if _, err := pool.Exec(ctx, `TRUNCATE users, sessions, follows, media, media_blobs, posts, likes, comments,
			notifications, outbox, idempotency_keys RESTART IDENTITY CASCADE`); err != nil {
			log.Fatal(err)
		}
		if opt, err := redis.ParseURL(cfg.RedisURL); err == nil {
			rdb := redis.NewClient(opt)
			iter := rdb.Scan(ctx, 0, "tl:*", 500).Iterator()
			for iter.Next(ctx) {
				rdb.Del(ctx, iter.Val())
			}
			rdb.Close()
		}
		log.Println("reset: all app data deleted")
	} else {
		var n int
		_ = pool.QueryRow(ctx, `SELECT count(*) FROM users WHERE username = 'demo'`).Scan(&n)
		if n > 0 {
			log.Println("already seeded (pass -reset to start over)")
			return
		}
	}

	start := time.Now()
	hash, err := auth.HashPassword(password)
	if err != nil {
		log.Fatal(err)
	}
	r := rand.New(rand.NewPCG(42, 2024))

	// 1. Render all images in parallel (the slow part).
	type job struct {
		owner      int // persona index
		avatar     bool
		style, pal string
		w, h       int
		seed       uint64
	}
	var jobs []job
	for i, p := range people {
		jobs = append(jobs, job{owner: i, avatar: true, pal: p.palette, seed: r.Uint64()})
		for k := 0; k < p.posts; k++ {
			h := 1080
			if r.IntN(3) == 0 {
				h = 1350 // some portrait 4:5 posts
			}
			jobs = append(jobs, job{owner: i, style: p.style, pal: p.palette, w: 1080, h: h, seed: r.Uint64()})
		}
	}
	results := make([]*media.Result, len(jobs))
	var wg sync.WaitGroup
	sem := make(chan struct{}, runtime.NumCPU())
	for i, j := range jobs {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer func() { <-sem; wg.Done() }()
			jr := rand.New(rand.NewPCG(j.seed, 7))
			pal := palettes[j.pal]
			img := avatar(pal, jr)
			if !j.avatar {
				img = painters[j.style](j.w, j.h, pal, jr)
			}
			var buf bytes.Buffer
			if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 94}); err != nil {
				log.Fatal(err)
			}
			res, err := media.Process(buf.Bytes())
			if err != nil {
				log.Fatal(err)
			}
			results[i] = res
		}()
	}
	wg.Wait()
	log.Printf("rendered %d images in %s", len(jobs), time.Since(start).Round(time.Millisecond))

	// 2. Write everything in one transaction.
	tx, err := pool.Begin(ctx)
	if err != nil {
		log.Fatal(err)
	}
	defer tx.Rollback(ctx)
	now := time.Now()
	ids := make([]int64, len(people))
	joined := make([]time.Time, len(people))
	for i, p := range people {
		joined[i] = now.Add(-time.Duration(30+r.IntN(60)) * 24 * time.Hour)
		err := tx.QueryRow(ctx, `INSERT INTO users (username, email, password_hash, display_name, bio, created_at)
			VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
			p.user, p.user+"@demo.buildgram.app", hash, p.name, p.bio, joined[i]).Scan(&ids[i])
		if err != nil {
			log.Fatal(err)
		}
	}

	type post struct {
		id     int64
		author int
		at     time.Time
	}
	var posts []post
	caps := map[string]int{}
	for i, j := range jobs {
		mid := uuid.New()
		res := results[i]
		owner := ids[j.owner]
		if _, err := tx.Exec(ctx, `INSERT INTO media (id, owner_id, status, width, height, blurhash, ready_at)
			VALUES ($1, $2, 'ready', $3, $4, $5, now())`, mid, owner, res.Width, res.Height, res.Blurhash); err != nil {
			log.Fatal(err)
		}
		for name, b := range res.Variants {
			if _, err := tx.Exec(ctx, `INSERT INTO media_blobs (media_id, variant, content_type, bytes) VALUES ($1, $2, 'image/jpeg', $3)`, mid, name, b); err != nil {
				log.Fatal(err)
			}
		}
		if j.avatar {
			if _, err := tx.Exec(ctx, `UPDATE users SET avatar_media_id = $1 WHERE id = $2`, mid, owner); err != nil {
				log.Fatal(err)
			}
			continue
		}
		pool := captions[j.style]
		caption := pool[caps[people[j.owner].user]%len(pool)]
		caps[people[j.owner].user]++
		at := now.Add(-time.Duration(r.IntN(21*24*60)) * time.Minute)
		var pid int64
		if err := tx.QueryRow(ctx, `INSERT INTO posts (author_id, media_id, caption, created_at) VALUES ($1, $2, $3, $4) RETURNING id`,
			owner, mid, caption, at).Scan(&pid); err != nil {
			log.Fatal(err)
		}
		posts = append(posts, post{pid, j.owner, at})
	}

	// Follow graph: everyone follows the studio (the "celebrity"); others follow each other sparsely.
	follows := map[[2]int]bool{}
	for a := range people {
		for b := range people {
			if a == b {
				continue
			}
			p := 0.3
			switch {
			case people[b].user == "studio.atlas":
				p = 1
			case people[a].user == "demo":
				p = 0.6
			case people[b].user == "demo":
				p = 0.35
			}
			if r.Float64() < p {
				follows[[2]int{a, b}] = true
				at := maxTime(joined[a], joined[b]).Add(time.Duration(r.IntN(20*24)) * time.Hour)
				if at.After(now) {
					at = now.Add(-time.Hour)
				}
				if _, err := tx.Exec(ctx, `INSERT INTO follows (follower_id, followee_id, created_at) VALUES ($1, $2, $3)`, ids[a], ids[b], at); err != nil {
					log.Fatal(err)
				}
			}
		}
	}

	// Engagement: followers are likelier to like and comment; newer posts have had less time.
	nLikes, nComments := 0, 0
	for _, p := range posts {
		for u := range people {
			if u == p.author {
				continue
			}
			chance := 0.12
			if follows[[2]int{u, p.author}] {
				chance = 0.55
			}
			if r.Float64() < chance {
				at := randAfter(r, p.at, now)
				if _, err := tx.Exec(ctx, `INSERT INTO likes (user_id, post_id, created_at) VALUES ($1, $2, $3)`, ids[u], p.id, at); err != nil {
					log.Fatal(err)
				}
				nLikes++
				if people[p.author].user == "demo" {
					notif(ctx, tx, ids[p.author], ids[u], "like", &p.id, at)
				}
			}
			if r.Float64() < chance*0.22 {
				at := randAfter(r, p.at, now)
				if _, err := tx.Exec(ctx, `INSERT INTO comments (post_id, author_id, body, created_at) VALUES ($1, $2, $3, $4)`,
					p.id, ids[u], comments[r.IntN(len(comments))], at); err != nil {
					log.Fatal(err)
				}
				nComments++
				if people[p.author].user == "demo" {
					notif(ctx, tx, ids[p.author], ids[u], "comment", &p.id, at)
				}
			}
		}
	}
	for k := range follows {
		if people[k[1]].user == "demo" {
			notif(ctx, tx, ids[k[1]], ids[k[0]], "follow", nil, now.Add(-time.Duration(r.IntN(72))*time.Hour))
		}
	}

	flushNotifs(ctx, tx)

	// Denormalised counters, computed once from the source rows.
	for _, q := range []string{
		`UPDATE users u SET followers_count = (SELECT count(*) FROM follows WHERE followee_id = u.id),
		                    following_count = (SELECT count(*) FROM follows WHERE follower_id = u.id),
		                    posts_count     = (SELECT count(*) FROM posts WHERE author_id = u.id)`,
		`UPDATE posts p SET like_count = (SELECT count(*) FROM likes WHERE post_id = p.id),
		                    comment_count = (SELECT count(*) FROM comments WHERE post_id = p.id)`,
	} {
		if _, err := tx.Exec(ctx, q); err != nil {
			log.Fatal(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		log.Fatal(err)
	}
	sort.Slice(posts, func(i, j int) bool { return posts[i].at.After(posts[j].at) })
	fmt.Printf("seeded %d users, %d posts, %d follows, %d likes, %d comments in %s\n",
		len(people), len(posts), len(follows), nLikes, nComments, time.Since(start).Round(time.Millisecond))
	fmt.Printf("demo login: demo / %s\n", password)
	analyze(ctx, pool)
}

type pendingNotif struct {
	user, actor int64
	kind        string
	post        *int64
	at          time.Time
}

var pending []pendingNotif

// notif queues a notification; flushNotifs inserts them oldest first so ids follow time, like real traffic.
func notif(_ context.Context, _ pgx.Tx, user, actor int64, kind string, post *int64, at time.Time) {
	pending = append(pending, pendingNotif{user, actor, kind, post, at})
}

func flushNotifs(ctx context.Context, tx pgx.Tx) {
	sort.Slice(pending, func(i, j int) bool { return pending[i].at.Before(pending[j].at) })
	for _, n := range pending {
		insertNotif(ctx, tx, n.user, n.actor, n.kind, n.post, n.at)
	}
}

func insertNotif(ctx context.Context, tx pgx.Tx, user, actor int64, kind string, post *int64, at time.Time) {
	if _, err := tx.Exec(ctx, `INSERT INTO notifications (user_id, actor_id, kind, post_id, created_at, read_at)
		VALUES ($1, $2, $3, $4, $5, CASE WHEN $5 < now() - interval '2 days' THEN $5 END)`, user, actor, kind, post, at); err != nil {
		log.Fatal(err)
	}
}

func randAfter(r *rand.Rand, t, now time.Time) time.Time {
	span := now.Sub(t)
	if span <= time.Minute {
		return now
	}
	return t.Add(time.Duration(r.Int64N(int64(span))))
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func analyze(ctx context.Context, pool *pgxpool.Pool) { _, _ = pool.Exec(ctx, `ANALYZE`) }
