// Package httpx holds the JSON error format and small request helpers shared by all handlers.
package httpx

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// APIError is the single error shape every endpoint returns: {"error": {"code": "...", "message": "..."}}.
type APIError struct {
	Status  int    `json:"-"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *APIError) Error() string { return e.Message }

func Err(status int, code, msg string) *APIError {
	return &APIError{Status: status, Code: code, Message: msg}
}

var (
	ErrUnauthorized = Err(http.StatusUnauthorized, "UNAUTHORIZED", "Sign in to continue.")
	ErrNotFound     = Err(http.StatusNotFound, "NOT_FOUND", "Not found.")
)

func BadRequest(msg string) *APIError { return Err(http.StatusBadRequest, "BAD_REQUEST", msg) }

// Fail writes err as JSON. Unknown errors become a 500 without leaking internals.
func Fail(c *gin.Context, err error) {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		c.AbortWithStatusJSON(apiErr.Status, gin.H{"error": apiErr})
		return
	}
	_ = c.Error(err) // logged by the access-log middleware
	c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": APIError{Code: "INTERNAL", Message: "Something went wrong. Try again."}})
}

func ParseID(c *gin.Context, name string) (int64, error) {
	id, err := strconv.ParseInt(c.Param(name), 10, 64)
	if err != nil || id <= 0 {
		return 0, BadRequest("Invalid " + name + ".")
	}
	return id, nil
}

// Limit reads ?limit= clamped to [1, max].
func Limit(c *gin.Context, def, max int) int {
	n, err := strconv.Atoi(c.Query("limit"))
	if err != nil || n <= 0 {
		return def
	}
	if n > max {
		return max
	}
	return n
}

// ClientIP returns the address the platform's proxy saw. Proxies append the real client to
// X-Forwarded-For, so the LAST entry is trustworthy; earlier entries can be forged by the client.
func ClientIP(c *gin.Context) string {
	if xff := c.GetHeader("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		if ip := strings.TrimSpace(parts[len(parts)-1]); ip != "" {
			return ip
		}
	}
	return c.RemoteIP()
}

const userKey = "uid"

func SetUserID(c *gin.Context, id int64) { c.Set(userKey, id) }

// UserID is the signed-in user's id, or 0 for anonymous requests.
func UserID(c *gin.Context) int64 {
	if v, ok := c.Get(userKey); ok {
		return v.(int64)
	}
	return 0
}
