package app

import (
	"context"
	"errors"
	"net/http"
	"net/mail"
	"regexp"
	"strings"
	"time"

	"github.com/R-Kamesh/buildgram/api/internal/auth"
	"github.com/R-Kamesh/buildgram/api/internal/httpx"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	refreshCookie = "bg_rt"
	cookiePath    = "/api/v1/auth"
	// Two tabs refreshing at the same moment both send the same token. The loser of that race
	// gets an access token instead of tripping reuse detection, as long as it is this quick.
	reuseGraceDefault = 15 * time.Second
)

// reuseGrace is a variable so tests can shorten it.
var reuseGrace = reuseGraceDefault

var usernameRe = regexp.MustCompile(`^[a-zA-Z0-9_.]{3,30}$`)

type authResponse struct {
	AccessToken string    `json:"accessToken"`
	ExpiresAt   time.Time `json:"expiresAt"`
	User        *UserView `json:"user"`
}

var errBadCredentials = httpx.Err(http.StatusUnauthorized, "BAD_CREDENTIALS", "Wrong username or password.")
var errSessionEnded = httpx.Err(http.StatusUnauthorized, "SESSION_ENDED", "Your session ended. Sign in again.")

func (a *App) register(c *gin.Context) {
	var in struct {
		Username    string `json:"username"`
		Email       string `json:"email"`
		Password    string `json:"password"`
		DisplayName string `json:"displayName"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		httpx.Fail(c, httpx.BadRequest("Send username, email and password."))
		return
	}
	in.Username = strings.TrimSpace(in.Username)
	in.Email = strings.TrimSpace(in.Email)
	in.DisplayName = strings.TrimSpace(in.DisplayName)
	switch {
	case !usernameRe.MatchString(in.Username):
		httpx.Fail(c, httpx.BadRequest("Usernames are 3–30 letters, numbers, dots or underscores."))
		return
	case len(in.Email) > 254 || !validEmail(in.Email):
		httpx.Fail(c, httpx.BadRequest("Enter a valid email address."))
		return
	case len(in.Password) < 8 || len(in.Password) > 72:
		httpx.Fail(c, httpx.BadRequest("Passwords are 8–72 characters."))
		return
	case len([]rune(in.DisplayName)) > 50:
		httpx.Fail(c, httpx.BadRequest("Display names are at most 50 characters."))
		return
	}
	if in.DisplayName == "" {
		in.DisplayName = in.Username
	}
	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	var id int64
	err = a.DB.QueryRow(c, `INSERT INTO users (username, email, password_hash, display_name)
		VALUES ($1, $2, $3, $4) RETURNING id`, in.Username, strings.ToLower(in.Email), hash, in.DisplayName).Scan(&id)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		if strings.Contains(pgErr.ConstraintName, "email") {
			httpx.Fail(c, httpx.Err(http.StatusConflict, "EMAIL_TAKEN", "That email already has an account."))
		} else {
			httpx.Fail(c, httpx.Err(http.StatusConflict, "USERNAME_TAKEN", "That username is taken."))
		}
		return
	}
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	a.startSession(c, id, uuid.New(), http.StatusCreated)
}

func validEmail(s string) bool {
	addr, err := mail.ParseAddress(s)
	return err == nil && addr.Address == s && strings.Contains(s[strings.LastIndex(s, "@"):], ".")
}

func (a *App) login(c *gin.Context) {
	var in struct {
		Login    string `json:"login"` // username or email
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&in); err != nil || in.Login == "" || in.Password == "" {
		httpx.Fail(c, httpx.BadRequest("Send your username (or email) and password."))
		return
	}
	var id int64
	var hash string
	err := a.DB.QueryRow(c, `SELECT id, password_hash FROM users
		WHERE lower(username) = lower($1) OR lower(email) = lower($1) LIMIT 1`, strings.TrimSpace(in.Login)).Scan(&id, &hash)
	if err != nil && !isNoRows(err) {
		httpx.Fail(c, err)
		return
	}
	// CheckPassword compares against a dummy hash when the user is missing, so both paths take as long.
	if !auth.CheckPassword(hash, in.Password) || err != nil {
		httpx.Fail(c, errBadCredentials)
		return
	}
	a.startSession(c, id, uuid.New(), http.StatusOK)
}

// startSession stores a new refresh token in family and responds with an access token.
func (a *App) startSession(c *gin.Context, userID int64, family uuid.UUID, status int) {
	if err := a.newRefresh(c, a.DB, userID, family); err != nil {
		httpx.Fail(c, err)
		return
	}
	a.respondAuth(c, userID, status)
}

type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func (a *App) newRefresh(c *gin.Context, db execer, userID int64, family uuid.UUID) error {
	token, hash, err := auth.NewRefreshToken()
	if err != nil {
		return err
	}
	expires := time.Now().Add(a.Cfg.RefreshTTL)
	if _, err := db.Exec(c, `INSERT INTO sessions (id, family_id, user_id, token_hash, expires_at)
		VALUES ($1, $2, $3, $4, $5)`, uuid.New(), family, userID, hash, expires); err != nil {
		return err
	}
	a.setRefreshCookie(c, token, int(a.Cfg.RefreshTTL.Seconds()))
	return nil
}

func (a *App) respondAuth(c *gin.Context, userID int64, status int) {
	access, exp, err := a.Signer.Issue(userID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	u, err := a.loadUser(c, userID, "u.id = $1", userID)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(status, authResponse{AccessToken: access, ExpiresAt: exp, User: u})
}

func (a *App) setRefreshCookie(c *gin.Context, value string, maxAge int) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name: refreshCookie, Value: value, Path: cookiePath, MaxAge: maxAge,
		HttpOnly: true, Secure: a.Cfg.CookieSecure, SameSite: http.SameSiteLaxMode,
	})
}

// refresh rotates the refresh token. Each token works once: presenting a used one again (outside the
// short grace window) means it was copied, so the whole family is revoked and everyone is signed out.
func (a *App) refresh(c *gin.Context) {
	token, err := c.Cookie(refreshCookie)
	if err != nil || token == "" {
		c.Status(http.StatusNoContent) // never signed in: nothing to restore, and not an error
		return
	}
	tx, err := a.DB.Begin(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	defer tx.Rollback(c)

	var (
		sessID, family         uuid.UUID
		userID                 int64
		used, inGrace, invalid bool
	)
	// Time comparisons happen in SQL so the database clock is the only clock involved.
	err = tx.QueryRow(c, `SELECT id, family_id, user_id,
			used_at IS NOT NULL,
			used_at IS NOT NULL AND now() - used_at <= make_interval(secs => $2),
			revoked_at IS NOT NULL OR expires_at <= now()
		FROM sessions WHERE token_hash = $1 FOR UPDATE`, auth.HashToken(token), reuseGrace.Seconds()).
		Scan(&sessID, &family, &userID, &used, &inGrace, &invalid)
	if isNoRows(err) {
		a.setRefreshCookie(c, "", -1)
		httpx.Fail(c, errSessionEnded)
		return
	}
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	switch {
	case invalid:
		a.setRefreshCookie(c, "", -1)
		httpx.Fail(c, errSessionEnded)
		return
	case inGrace:
		// A concurrent refresh already rotated this token; the browser has the new cookie.
		_ = tx.Commit(c)
		a.respondAuth(c, userID, http.StatusOK)
		return
	case used:
		if _, err := tx.Exec(c, `UPDATE sessions SET revoked_at = now() WHERE family_id = $1 AND revoked_at IS NULL`, family); err != nil {
			httpx.Fail(c, err)
			return
		}
		if err := tx.Commit(c); err != nil {
			httpx.Fail(c, err)
			return
		}
		a.setRefreshCookie(c, "", -1)
		httpx.Fail(c, httpx.Err(http.StatusUnauthorized, "TOKEN_REUSED", "This sign-in was used somewhere else, so it was ended. Sign in again."))
		return
	}
	if _, err := tx.Exec(c, `UPDATE sessions SET used_at = now() WHERE id = $1`, sessID); err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := a.newRefresh(c, tx, userID, family); err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := tx.Commit(c); err != nil {
		httpx.Fail(c, err)
		return
	}
	a.respondAuth(c, userID, http.StatusOK)
}

func (a *App) logout(c *gin.Context) {
	if token, err := c.Cookie(refreshCookie); err == nil && token != "" {
		_, err := a.DB.Exec(c, `UPDATE sessions SET revoked_at = now()
			WHERE family_id = (SELECT family_id FROM sessions WHERE token_hash = $1) AND revoked_at IS NULL`, auth.HashToken(token))
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			httpx.Fail(c, err)
			return
		}
	}
	a.setRefreshCookie(c, "", -1)
	c.Status(http.StatusNoContent)
}
