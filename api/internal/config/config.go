// Package config reads all settings from environment variables, with safe local defaults.
package config

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Env              string // "development" | "production" | "test"
	Port             string
	DatabaseURL      string
	RedisURL         string
	JWTSecret        []byte
	AccessTTL        time.Duration
	RefreshTTL       time.Duration
	CookieSecure     bool
	CelebThreshold   int // authors with more followers than this are pulled at read time instead of fanned out
	TimelineCap      int // max post ids kept per Redis timeline
	MaxUploadBytes   int64
	StaticDir        string // built web app; served at / when set
	MetricsToken     string // when set, /metrics requires "Authorization: Bearer <token>"
	RateLimitEnabled bool
	WorkerEnabled    bool
}

func env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if v, err := strconv.Atoi(env(key, "")); err == nil {
		return v
	}
	return def
}

func envBool(key string, def bool) bool {
	if v, err := strconv.ParseBool(env(key, "")); err == nil {
		return v
	}
	return def
}

func Load() (*Config, error) {
	c := &Config{
		Env:              env("APP_ENV", "development"),
		Port:             env("PORT", "8080"),
		DatabaseURL:      env("DATABASE_URL", "postgres://buildgram:buildgram@127.0.0.1:5432/buildgram?sslmode=disable"),
		RedisURL:         env("REDIS_URL", "redis://127.0.0.1:6379/0"),
		JWTSecret:        []byte(env("JWT_SECRET", "")),
		AccessTTL:        time.Duration(envInt("ACCESS_TTL_MIN", 15)) * time.Minute,
		RefreshTTL:       time.Duration(envInt("REFRESH_TTL_DAYS", 30)) * 24 * time.Hour,
		CelebThreshold:   envInt("CELEB_THRESHOLD", 1000),
		TimelineCap:      envInt("TIMELINE_CAP", 800),
		MaxUploadBytes:   int64(envInt("MAX_UPLOAD_MB", 8)) << 20,
		StaticDir:        env("STATIC_DIR", ""),
		MetricsToken:     env("METRICS_TOKEN", ""),
		RateLimitEnabled: envBool("RATE_LIMIT", true),
		WorkerEnabled:    envBool("WORKER", true),
	}
	c.CookieSecure = envBool("COOKIE_SECURE", c.Env == "production")
	if len(c.JWTSecret) == 0 {
		if c.Env == "production" {
			return nil, errors.New("JWT_SECRET is required in production")
		}
		c.JWTSecret = []byte("dev-only-secret-change-me-dev-only-secret")
	}
	if c.Env == "production" && len(c.JWTSecret) < 32 {
		return nil, errors.New("JWT_SECRET must be at least 32 characters")
	}
	return c, nil
}
