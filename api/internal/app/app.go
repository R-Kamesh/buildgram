// Package app wires the HTTP API: routing, middleware and handlers.
package app

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/R-Kamesh/buildgram/api/internal/auth"
	"github.com/R-Kamesh/buildgram/api/internal/config"
	"github.com/R-Kamesh/buildgram/api/internal/feed"
	"github.com/R-Kamesh/buildgram/api/internal/httpx"
	"github.com/R-Kamesh/buildgram/api/internal/metrics"
	"github.com/R-Kamesh/buildgram/api/internal/notify"
	"github.com/R-Kamesh/buildgram/api/internal/ratelimit"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/redis/go-redis/v9"
)

type App struct {
	Cfg     *config.Config
	DB      *pgxpool.Pool
	Redis   *redis.Client
	Signer  *auth.Signer
	Feed    *feed.Service
	Hub     *notify.Hub
	Limiter *ratelimit.Limiter
}

func New(cfg *config.Config, db *pgxpool.Pool, rdb *redis.Client) *App {
	return &App{
		Cfg:     cfg,
		DB:      db,
		Redis:   rdb,
		Signer:  auth.NewSigner(cfg.JWTSecret, cfg.AccessTTL),
		Feed:    &feed.Service{DB: db, Redis: rdb, CelebThreshold: cfg.CelebThreshold, Cap: cfg.TimelineCap},
		Hub:     notify.NewHub(rdb),
		Limiter: ratelimit.New(rdb, cfg.RateLimitEnabled),
	}
}

func (a *App) Router() *gin.Engine {
	if a.Cfg.Env != "development" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	_ = r.SetTrustedProxies(nil) // client IPs come from httpx.ClientIP, which reads the proxy-added entry
	r.Use(recovery(), accessLog(), metrics.Middleware(), securityHeaders())

	r.GET("/healthz", a.health)
	r.GET("/metrics", a.metricsHandler())
	r.GET("/media/:id/:variant", a.serveMedia)

	v1 := r.Group("/api/v1")
	v1.Use(a.optionalAuth())
	{
		authRL := a.Limiter.Middleware("auth", 20, time.Minute)
		v1.POST("/auth/register", authRL, a.register)
		v1.POST("/auth/login", authRL, a.login)
		v1.POST("/auth/refresh", a.Limiter.Middleware("refresh", 60, time.Minute), a.refresh)
		v1.POST("/auth/logout", a.logout)

		v1.GET("/users/:username", a.getUser)
		v1.GET("/users/:username/posts", a.userPosts)
		v1.GET("/users/:username/followers", a.followers)
		v1.GET("/users/:username/following", a.following)
		v1.GET("/posts/:id", a.getPost)
		v1.GET("/posts/:id/comments", a.listComments)
		v1.GET("/explore", a.explore)
		v1.GET("/search", a.Limiter.Middleware("search", 120, time.Minute), a.search)
		v1.GET("/ws", a.websocket)

		me := v1.Group("")
		me.Use(requireAuth())
		write := a.Limiter.Middleware("write", 120, time.Minute)
		me.GET("/me", a.me)
		me.PATCH("/me", write, a.updateMe)
		me.GET("/feed", a.feed)
		me.GET("/users/suggested", a.suggested)
		me.POST("/users/:username/follow", write, a.follow)
		me.DELETE("/users/:username/follow", write, a.unfollow)
		me.POST("/media", a.Limiter.Middleware("upload", 30, time.Hour), a.uploadMedia)
		me.GET("/media/:id", a.mediaStatus)
		me.POST("/posts", a.Limiter.Middleware("post", 60, time.Hour), a.createPost)
		me.DELETE("/posts/:id", write, a.deletePost)
		me.POST("/posts/:id/like", write, a.like)
		me.DELETE("/posts/:id/like", write, a.unlike)
		me.POST("/posts/:id/comments", a.Limiter.Middleware("comment", 30, time.Minute), a.addComment)
		me.DELETE("/comments/:id", write, a.deleteComment)
		me.GET("/notifications", a.notifications)
		me.GET("/notifications/unread-count", a.unreadCount)
		me.POST("/notifications/read", write, a.markRead)
	}

	a.serveSPA(r)
	return r
}

func (a *App) health(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()
	pgOK := a.DB.Ping(ctx) == nil
	redisOK := a.Redis.Ping(ctx).Err() == nil
	status := http.StatusOK
	if !pgOK || !redisOK {
		status = http.StatusServiceUnavailable
	}
	c.JSON(status, gin.H{"ok": pgOK && redisOK, "postgres": pgOK, "redis": redisOK, "time": time.Now().UTC()})
}

func (a *App) metricsHandler() gin.HandlerFunc {
	h := promhttp.Handler()
	return func(c *gin.Context) {
		if a.Cfg.MetricsToken != "" && c.GetHeader("Authorization") != "Bearer "+a.Cfg.MetricsToken {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		h.ServeHTTP(c.Writer, c.Request)
	}
}

// serveSPA serves the built web app, falling back to index.html for client-side routes.
func (a *App) serveSPA(r *gin.Engine) {
	dir := a.Cfg.StaticDir
	if dir == "" {
		return
	}
	index := filepath.Join(dir, "index.html")
	r.NoRoute(func(c *gin.Context) {
		p := c.Request.URL.Path
		if strings.HasPrefix(p, "/api/") || strings.HasPrefix(p, "/media/") {
			httpx.Fail(c, httpx.ErrNotFound)
			return
		}
		clean := filepath.Join(dir, filepath.FromSlash(filepath.Clean("/"+p)))
		if fi, err := os.Stat(clean); err == nil && !fi.IsDir() {
			if strings.HasPrefix(p, "/assets/") {
				c.Header("Cache-Control", "public, max-age=31536000, immutable")
			}
			c.File(clean)
			return
		}
		c.Header("Cache-Control", "no-cache")
		c.File(index)
	})
}

// --- middleware ---

func (a *App) optionalAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.GetHeader("Authorization")
		if strings.HasPrefix(h, "Bearer ") {
			id, err := a.Signer.Verify(strings.TrimPrefix(h, "Bearer "))
			if err != nil {
				httpx.Fail(c, httpx.Err(http.StatusUnauthorized, "TOKEN_EXPIRED", "Your session expired."))
				return
			}
			httpx.SetUserID(c, id)
		}
		c.Next()
	}
}

func requireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		if httpx.UserID(c) == 0 {
			httpx.Fail(c, httpx.ErrUnauthorized)
			return
		}
		c.Next()
	}
}

func recovery() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if rec := recover(); rec != nil {
				slog.Error("panic", "path", c.Request.URL.Path, "panic", rec)
				httpx.Fail(c, errors.New("panic"))
			}
		}()
		c.Next()
	}
}

func accessLog() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		path := c.Request.URL.Path
		if path == "/healthz" || path == "/metrics" || strings.HasPrefix(path, "/assets/") {
			return
		}
		attrs := []any{"method", c.Request.Method, "path", path, "status", c.Writer.Status(),
			"ms", time.Since(start).Milliseconds(), "user", httpx.UserID(c)}
		if len(c.Errors) > 0 {
			attrs = append(attrs, "err", c.Errors.String())
			slog.Error("request", attrs...)
			return
		}
		slog.Info("request", attrs...)
	}
}

func securityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.Writer.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; connect-src 'self' ws: wss:; font-src 'self' data:; frame-ancestors 'none'")
		c.Next()
	}
}

func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }
