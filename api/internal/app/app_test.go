package app

// Integration tests: they run the real router against PostgreSQL and Redis.
//
//	TEST_DATABASE_URL (default postgres://buildgram:buildgram@127.0.0.1:5432/buildgram_test)
//	TEST_REDIS_URL    (default redis://127.0.0.1:6379/15)

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/R-Kamesh/buildgram/api/internal/config"
	"github.com/R-Kamesh/buildgram/api/internal/db"
	"github.com/R-Kamesh/buildgram/api/internal/events"
	"github.com/redis/go-redis/v9"
)

type env struct {
	t   *testing.T
	a   *App
	srv *httptest.Server
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func setup(t *testing.T, tweak func(*config.Config)) *env {
	t.Helper()
	ctx := context.Background()
	cfg := &config.Config{
		Env: "test", JWTSecret: []byte("test-secret-test-secret-test-secret!"),
		AccessTTL: 15 * time.Minute, RefreshTTL: 24 * time.Hour,
		CelebThreshold: 1000, TimelineCap: 800, MaxUploadBytes: 8 << 20,
	}
	if tweak != nil {
		tweak(cfg)
	}
	pool, err := db.Connect(ctx, envOr("TEST_DATABASE_URL", "postgres://buildgram:buildgram@127.0.0.1:5432/buildgram_test?sslmode=disable"))
	if err != nil {
		t.Skipf("postgres not available: %v", err)
	}
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `TRUNCATE users, sessions, follows, media, media_blobs, posts, likes, comments,
		notifications, outbox, idempotency_keys RESTART IDENTITY CASCADE`); err != nil {
		t.Fatal(err)
	}
	opt, err := redis.ParseURL(envOr("TEST_REDIS_URL", "redis://127.0.0.1:6379/15"))
	if err != nil {
		t.Fatal(err)
	}
	rdb := redis.NewClient(opt)
	if err := rdb.FlushDB(ctx).Err(); err != nil {
		t.Skipf("redis not available: %v", err)
	}
	a := New(cfg, pool, rdb)
	srv := httptest.NewServer(a.Router())
	t.Cleanup(func() {
		srv.Close()
		rdb.Close()
		pool.Close()
	})
	return &env{t: t, a: a, srv: srv}
}

// drain runs the outbox relay and the stream consumer until both are idle.
func (e *env) drain() {
	e.t.Helper()
	ctx := context.Background()
	relay := &events.Relay{DB: e.a.DB, Redis: e.a.Redis}
	cons := &events.Consumer{Redis: e.a.Redis, Name: "test", Handlers: e.a.Handlers(), ReclaimAfter: time.Minute}
	for i := 0; i < 10; i++ {
		n, err := relay.RelayOnce(ctx)
		if err != nil {
			e.t.Fatal(err)
		}
		if err := cons.ProcessPending(ctx); err != nil {
			e.t.Fatal(err)
		}
		if n == 0 {
			return
		}
	}
}

type client struct {
	e     *env
	http  *http.Client
	token string
	id    int64
	name  string
}

func (e *env) client() *client {
	jar, _ := cookiejar.New(nil)
	return &client{e: e, http: &http.Client{Jar: jar}}
}

func (c *client) do(method, path string, body any, headers ...string) (int, map[string]any) {
	c.e.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.e.srv.URL+path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	return c.send(req)
}

func (c *client) send(req *http.Request) (int, map[string]any) {
	res, err := c.http.Do(req)
	if err != nil {
		c.e.t.Fatal(err)
	}
	defer res.Body.Close()
	out := map[string]any{}
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func (e *env) register(name string) *client {
	e.t.Helper()
	c := e.client()
	st, out := c.do("POST", "/api/v1/auth/register", map[string]string{"username": name, "email": name + "@test.io", "password": "password123"})
	if st != http.StatusCreated {
		e.t.Fatalf("register %s: %d %v", name, st, out)
	}
	c.token = out["accessToken"].(string)
	c.id = int64(out["user"].(map[string]any)["id"].(float64))
	c.name = name
	return c
}

func errCode(out map[string]any) string {
	if e, ok := out["error"].(map[string]any); ok {
		return e["code"].(string)
	}
	return ""
}

func testPNG(w, h int, tint uint8) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), tint, 255})
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

// post uploads an image, processes it, and publishes a post; it returns the post id.
func (c *client) post(caption string) int64 {
	c.e.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", "x.png")
	_, _ = fw.Write(testPNG(64, 48, uint8(len(caption))))
	_ = mw.Close()
	req, _ := http.NewRequest("POST", c.e.srv.URL+"/api/v1/media", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+c.token)
	st, m := c.send(req)
	if st != http.StatusAccepted {
		c.e.t.Fatalf("upload: %d %v", st, m)
	}
	c.e.drain()
	st, p := c.do("POST", "/api/v1/posts", map[string]string{"mediaId": m["id"].(string), "caption": caption})
	if st != http.StatusCreated {
		c.e.t.Fatalf("create post: %d %v", st, p)
	}
	c.e.drain()
	return int64(p["id"].(float64))
}

func feedIDs(c *client, limit int) []int64 {
	var ids []int64
	cursor := ""
	for page := 0; page < 50; page++ {
		_, out := c.do("GET", fmt.Sprintf("/api/v1/feed?limit=%d&cursor=%s", limit, cursor), nil)
		for _, it := range out["items"].([]any) {
			ids = append(ids, int64(it.(map[string]any)["id"].(float64)))
		}
		next, _ := out["nextCursor"].(string)
		if next == "" {
			return ids
		}
		cursor = next
	}
	return ids
}

func TestRefreshRotationAndReuseDetection(t *testing.T) {
	e := setup(t, nil)
	reuseGrace = 0
	t.Cleanup(func() { reuseGrace = reuseGraceDefault })

	c := e.register("alice")
	u, _ := http.NewRequest("GET", e.srv.URL+"/api/v1/auth/refresh", nil)
	stolen := c.http.Jar.Cookies(u.URL) // the first refresh token, as a thief might copy it

	st, out := c.do("POST", "/api/v1/auth/refresh", nil)
	if st != 200 || out["accessToken"] == nil {
		t.Fatalf("refresh: %d %v", st, out)
	}
	// The rotated token works...
	if st, _ := c.do("POST", "/api/v1/auth/refresh", nil); st != 200 {
		t.Fatalf("second refresh: %d", st)
	}
	// ...but replaying the old one is detected and ends every session in the family.
	thief := e.client()
	thief.http.Jar.SetCookies(u.URL, stolen)
	if st, out := thief.do("POST", "/api/v1/auth/refresh", nil); st != 401 || errCode(out) != "TOKEN_REUSED" {
		t.Fatalf("replay: want 401 TOKEN_REUSED, got %d %v", st, out)
	}
	if st, _ := c.do("POST", "/api/v1/auth/refresh", nil); st != 401 {
		t.Fatalf("legitimate session should be revoked after reuse, got %d", st)
	}
}

func TestRefreshGraceForConcurrentTabs(t *testing.T) {
	e := setup(t, nil)
	c := e.register("tabs")
	u, _ := http.NewRequest("GET", e.srv.URL+"/api/v1/auth/refresh", nil)
	old := c.http.Jar.Cookies(u.URL)
	if st, _ := c.do("POST", "/api/v1/auth/refresh", nil); st != 200 {
		t.Fatal("first refresh failed")
	}
	other := e.client() // a second tab that raced with the old cookie
	other.http.Jar.SetCookies(u.URL, old)
	if st, out := other.do("POST", "/api/v1/auth/refresh", nil); st != 200 {
		t.Fatalf("refresh inside grace window should succeed, got %d %v", st, out)
	}
}

func TestLoginErrorsAreUniform(t *testing.T) {
	e := setup(t, nil)
	e.register("bob")
	c := e.client()
	_, a := c.do("POST", "/api/v1/auth/login", map[string]string{"login": "bob", "password": "wrong-password"})
	_, b := c.do("POST", "/api/v1/auth/login", map[string]string{"login": "nobody", "password": "wrong-password"})
	if errCode(a) != "BAD_CREDENTIALS" || errCode(b) != "BAD_CREDENTIALS" {
		t.Fatalf("want identical errors, got %v / %v", a, b)
	}
}

func TestHybridFeedPushAndCelebrityPull(t *testing.T) {
	e := setup(t, func(c *config.Config) { c.CelebThreshold = 2 })
	reader := e.register("reader")
	friend := e.register("friend")
	star := e.register("star")
	for _, fan := range []*client{reader, e.register("fan1"), e.register("fan2")} {
		if st, _ := fan.do("POST", "/api/v1/users/star/follow", nil); st != 200 {
			t.Fatal("follow star")
		}
	}
	reader.do("POST", "/api/v1/users/friend/follow", nil)
	_ = feedIDs(reader, 10) // build the timeline so fan-out has something to push into

	var want []int64
	for i := 0; i < 7; i++ {
		if i%2 == 0 {
			want = append(want, friend.post(fmt.Sprintf("friend %d", i)))
		} else {
			want = append(want, star.post(fmt.Sprintf("star %d", i)))
		}
		time.Sleep(3 * time.Millisecond)
	}
	// Friend posts were pushed into Redis; the celebrity's were not.
	tl, _ := e.a.Redis.ZRange(context.Background(), "tl:"+fmt.Sprint(reader.id), 0, -1).Result()
	if len(tl) != 1+4 { // marker + 4 friend posts
		t.Fatalf("timeline should hold only pushed posts, got %v", tl)
	}
	// The feed merges both, newest first, across pages, with no duplicates.
	got := feedIDs(reader, 2)
	if len(got) != len(want) {
		t.Fatalf("feed: want %d posts, got %v", len(want), got)
	}
	for i := range got {
		if got[i] != want[len(want)-1-i] {
			t.Fatalf("feed order: want %v reversed, got %v", want, got)
		}
	}
	// Deleting a post removes it from followers' feeds.
	if st, _ := friend.do("DELETE", fmt.Sprintf("/api/v1/posts/%d", want[0]), nil); st != 204 {
		t.Fatal("delete")
	}
	e.drain()
	if got := feedIDs(reader, 10); len(got) != len(want)-1 {
		t.Fatalf("after delete: %v", got)
	}
}

func TestFeedRebuildAfterRedisLoss(t *testing.T) {
	e := setup(t, nil)
	reader := e.register("reader2")
	author := e.register("writer")
	reader.do("POST", "/api/v1/users/writer/follow", nil)
	p := author.post("hello")
	e.a.Redis.FlushDB(context.Background()) // Redis holds only derived data
	if got := feedIDs(reader, 10); len(got) != 1 || got[0] != p {
		t.Fatalf("rebuild from Postgres: got %v", got)
	}
}

func TestCreatePostIsIdempotent(t *testing.T) {
	e := setup(t, nil)
	c := e.register("idem")
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", "x.png")
	_, _ = fw.Write(testPNG(40, 40, 9))
	_ = mw.Close()
	req, _ := http.NewRequest("POST", e.srv.URL+"/api/v1/media", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+c.token)
	_, m := c.send(req)
	e.drain()

	in := map[string]string{"mediaId": m["id"].(string), "caption": "once"}
	var wg sync.WaitGroup
	ids := make([]float64, 5)
	for i := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, out := c.do("POST", "/api/v1/posts", in, "Idempotency-Key", "same-key")
			ids[i], _ = out["id"].(float64)
		}()
	}
	wg.Wait()
	for _, id := range ids {
		if id == 0 || id != ids[0] {
			t.Fatalf("all retries should return the same post, got %v", ids)
		}
	}
	_, me := c.do("GET", "/api/v1/me", nil)
	if me["postsCount"].(float64) != 1 {
		t.Fatalf("postsCount = %v", me["postsCount"])
	}
	st, out := c.do("POST", "/api/v1/posts", map[string]string{"mediaId": m["id"].(string), "caption": "different"}, "Idempotency-Key", "same-key")
	if st != 422 || errCode(out) != "IDEMPOTENCY_MISMATCH" {
		t.Fatalf("reused key with a different body: %d %v", st, out)
	}
}

func TestConcurrentLikesKeepCountExact(t *testing.T) {
	e := setup(t, nil)
	author := e.register("author")
	pid := author.post("like me")
	likers := make([]*client, 12)
	for i := range likers {
		likers[i] = e.register(fmt.Sprintf("liker%d", i))
	}
	var wg sync.WaitGroup
	for _, l := range likers {
		for k := 0; k < 4; k++ { // double taps, like/unlike/like/unlike...
			wg.Add(1)
			go func() {
				defer wg.Done()
				method := "POST"
				if k%2 == 1 {
					method = "DELETE"
				}
				l.do(method, fmt.Sprintf("/api/v1/posts/%d/like", pid), nil)
			}()
		}
	}
	wg.Wait()
	var counted, rows int
	_ = e.a.DB.QueryRow(context.Background(), `SELECT like_count, (SELECT count(*) FROM likes WHERE post_id = $1) FROM posts WHERE id = $1`, pid).Scan(&counted, &rows)
	if counted != rows {
		t.Fatalf("like_count %d != likes rows %d", counted, rows)
	}
}

func TestMediaPipelineProducesVariants(t *testing.T) {
	e := setup(t, nil)
	c := e.register("photo")
	pid := c.post("variants")
	_, p := c.do("GET", fmt.Sprintf("/api/v1/posts/%d", pid), nil)
	m := p["media"].(map[string]any)
	if m["blurhash"] == "" || m["width"].(float64) != 64 {
		t.Fatalf("media metadata: %v", m)
	}
	for _, v := range []string{"sm", "md", "lg"} {
		res, err := http.Get(e.srv.URL + m["urls"].(map[string]any)[v].(string))
		if err != nil || res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/jpeg" || res.Header.Get("ETag") == "" {
			t.Fatalf("variant %s: %v %v", v, err, res)
		}
		res.Body.Close()
	}
}

func TestUploadRejectsNonImages(t *testing.T) {
	e := setup(t, nil)
	c := e.register("bad")
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", "x.png")
	_, _ = fw.Write([]byte("<?php echo 'not an image'; ?>"))
	_ = mw.Close()
	req, _ := http.NewRequest("POST", e.srv.URL+"/api/v1/media", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+c.token)
	if st, out := c.send(req); st != http.StatusUnsupportedMediaType {
		t.Fatalf("want 415, got %d %v", st, out)
	}
}

func TestNotificationsAndAuthorization(t *testing.T) {
	e := setup(t, nil)
	owner := e.register("owner")
	other := e.register("other")
	pid := owner.post("mine")
	other.do("POST", "/api/v1/users/owner/follow", nil)
	other.do("POST", fmt.Sprintf("/api/v1/posts/%d/like", pid), nil)
	other.do("POST", fmt.Sprintf("/api/v1/posts/%d/like", pid), nil) // repeat: no second notification
	other.do("POST", fmt.Sprintf("/api/v1/posts/%d/comments", pid), map[string]string{"body": "nice"})
	_, out := owner.do("GET", "/api/v1/notifications/unread-count", nil)
	if out["count"].(float64) != 3 {
		t.Fatalf("unread = %v", out["count"])
	}
	if st, _ := other.do("DELETE", fmt.Sprintf("/api/v1/posts/%d", pid), nil); st != 403 {
		t.Fatalf("deleting someone else's post: %d", st)
	}
	if st, _ := e.client().do("GET", "/api/v1/feed", nil); st != 401 {
		t.Fatalf("anonymous feed: %d", st)
	}
}

func TestRateLimitOnLogin(t *testing.T) {
	e := setup(t, func(c *config.Config) { c.RateLimitEnabled = true })
	c := e.client()
	var last int
	for i := 0; i < 21; i++ {
		last, _ = c.do("POST", "/api/v1/auth/login", map[string]string{"login": "x", "password": "y"})
	}
	if last != 429 {
		t.Fatalf("21st login attempt: want 429, got %d", last)
	}
}

func TestMain(m *testing.M) {
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	os.Exit(m.Run())
}
