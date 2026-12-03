// Package ratelimit is a Redis fixed-window limiter shared by every API instance.
package ratelimit

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/R-Kamesh/buildgram/api/internal/httpx"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

// INCR and set the expiry atomically, so a crash can never leave a counter without a TTL.
var script = redis.NewScript(`
local n = redis.call('INCR', KEYS[1])
if n == 1 then redis.call('PEXPIRE', KEYS[1], ARGV[1]) end
return {n, redis.call('PTTL', KEYS[1])}
`)

type Limiter struct {
	rdb     *redis.Client
	enabled bool
}

func New(rdb *redis.Client, enabled bool) *Limiter { return &Limiter{rdb: rdb, enabled: enabled} }

// Allow reports whether one more hit fits in the window, and the time until the window resets.
func (l *Limiter) Allow(ctx context.Context, key string, max int, window time.Duration) (bool, time.Duration, error) {
	res, err := script.Run(ctx, l.rdb, []string{"rl:" + key}, window.Milliseconds()).Int64Slice()
	if err != nil {
		return true, 0, err // fail open: Redis trouble must not take the API down
	}
	return res[0] <= int64(max), time.Duration(res[1]) * time.Millisecond, nil
}

// Middleware limits by signed-in user, falling back to client IP.
func (l *Limiter) Middleware(name string, max int, window time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !l.enabled {
			c.Next()
			return
		}
		who := httpx.ClientIP(c)
		if uid := httpx.UserID(c); uid != 0 {
			who = "u" + strconv.FormatInt(uid, 10)
		}
		ok, reset, _ := l.Allow(c.Request.Context(), fmt.Sprintf("%s:%s", name, who), max, window)
		if !ok {
			c.Header("Retry-After", strconv.Itoa(int(reset.Seconds())+1))
			httpx.Fail(c, httpx.Err(http.StatusTooManyRequests, "RATE_LIMITED", "Too many requests. Wait a moment and try again."))
			return
		}
		c.Next()
	}
}
