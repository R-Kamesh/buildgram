package app

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/R-Kamesh/buildgram/api/internal/events"
	"github.com/R-Kamesh/buildgram/api/internal/httpx"
	"github.com/R-Kamesh/buildgram/api/internal/media"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

var allowedFormats = map[string]string{"jpeg": "image/jpeg", "png": "image/png", "gif": "image/gif", "webp": "image/webp"}

// uploadMedia stores the original and queues processing. The client polls GET /media/:id (or waits
// for the "media.ready" socket event) before creating the post.
func (a *App) uploadMedia(c *gin.Context) {
	me := httpx.UserID(c)
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, a.Cfg.MaxUploadBytes+1<<20)
	file, _, err := c.Request.FormFile("file")
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			httpx.Fail(c, tooLarge(a.Cfg.MaxUploadBytes))
			return
		}
		httpx.Fail(c, httpx.BadRequest("Attach an image as the \"file\" field."))
		return
	}
	defer file.Close()
	b, err := io.ReadAll(io.LimitReader(file, a.Cfg.MaxUploadBytes+1))
	if err != nil {
		httpx.Fail(c, httpx.BadRequest("Could not read the upload."))
		return
	}
	if int64(len(b)) > a.Cfg.MaxUploadBytes {
		httpx.Fail(c, tooLarge(a.Cfg.MaxUploadBytes))
		return
	}
	format, w, h, err := media.Sniff(b)
	ct, ok := allowedFormats[format]
	if err != nil || !ok {
		msg := "Upload a JPEG, PNG, GIF or WebP image."
		if err != nil && !errors.Is(err, media.ErrUnsupported) {
			msg = err.Error()
		}
		httpx.Fail(c, httpx.Err(http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA", msg))
		return
	}

	id := uuid.New()
	tx, err := a.DB.Begin(c)
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	defer tx.Rollback(c)
	if _, err := tx.Exec(c, `INSERT INTO media (id, owner_id, status, width, height) VALUES ($1, $2, 'processing', $3, $4)`, id, me, w, h); err != nil {
		httpx.Fail(c, err)
		return
	}
	if _, err := tx.Exec(c, `INSERT INTO media_blobs (media_id, variant, content_type, bytes) VALUES ($1, 'original', $2, $3)`, id, ct, b); err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := events.Emit(c, tx, events.TopicMediaUpload, map[string]string{"mediaId": id.String()}); err != nil {
		httpx.Fail(c, err)
		return
	}
	if err := tx.Commit(c); err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusAccepted, MediaView{ID: id.String(), Status: "processing", Width: w, Height: h})
}

func tooLarge(max int64) error {
	return httpx.Err(http.StatusRequestEntityTooLarge, "TOO_LARGE", "Images can be at most "+itoa(max>>20)+" MB.")
}

func (a *App) mediaStatus(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		httpx.Fail(c, httpx.ErrNotFound)
		return
	}
	v, err := a.mediaView(c, id, httpx.UserID(c))
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.JSON(http.StatusOK, v)
}

func (a *App) mediaView(ctx context.Context, id uuid.UUID, owner int64) (*MediaView, error) {
	var v MediaView
	var w, h *int
	var blur, errMsg *string
	err := a.DB.QueryRow(ctx, `SELECT status, width, height, blurhash, error FROM media WHERE id = $1 AND owner_id = $2`, id, owner).
		Scan(&v.Status, &w, &h, &blur, &errMsg)
	if isNoRows(err) {
		return nil, httpx.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	v.ID = id.String()
	if w != nil && h != nil {
		v.Width, v.Height = *w, *h
	}
	v.Blurhash, v.Error = strOr(blur), strOr(errMsg)
	if v.Status == "ready" {
		v.URLs = mediaURLs(id)
	}
	return &v, nil
}

func (a *App) readyMedia(c *gin.Context, owner int64, raw string) (uuid.UUID, error) {
	return a.readyMediaTx(c, a.DB, owner, raw)
}

// readyMediaTx checks that the media exists, belongs to owner, and has finished processing.
func (a *App) readyMediaTx(ctx context.Context, db querier, owner int64, raw string) (uuid.UUID, error) {
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, httpx.BadRequest("Invalid mediaId.")
	}
	var status string
	err = db.QueryRow(ctx, `SELECT status FROM media WHERE id = $1 AND owner_id = $2`, id, owner).Scan(&status)
	if isNoRows(err) {
		return uuid.Nil, httpx.Err(http.StatusNotFound, "MEDIA_NOT_FOUND", "Upload the image first.")
	}
	if err != nil {
		return uuid.Nil, err
	}
	switch status {
	case "ready":
		return id, nil
	case "processing":
		return uuid.Nil, httpx.Err(http.StatusConflict, "MEDIA_PROCESSING", "The image is still processing.")
	default:
		return uuid.Nil, httpx.Err(http.StatusUnprocessableEntity, "MEDIA_FAILED", "That image could not be processed. Try another.")
	}
}

// serveMedia streams a processed variant. Variants never change once written, so they are cached
// for a year and revalidated with a strong ETag.
func (a *App) serveMedia(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	variant := c.Param("variant")
	if err != nil || (variant != "sm" && variant != "md" && variant != "lg") {
		httpx.Fail(c, httpx.ErrNotFound)
		return
	}
	etag := `"` + id.String() + "-" + variant + `"`
	if c.GetHeader("If-None-Match") == etag {
		c.Status(http.StatusNotModified)
		return
	}
	var ct string
	var b []byte
	err = a.DB.QueryRow(c, `SELECT content_type, bytes FROM media_blobs WHERE media_id = $1 AND variant = $2`, id, variant).Scan(&ct, &b)
	if isNoRows(err) {
		httpx.Fail(c, httpx.ErrNotFound)
		return
	}
	if err != nil {
		httpx.Fail(c, err)
		return
	}
	c.Header("Cache-Control", "public, max-age=31536000, immutable")
	c.Header("ETag", etag)
	c.Data(http.StatusOK, ct, b)
}

// processMedia is the media.uploaded handler. Redelivery is safe: finished media is skipped.
func (a *App) processMedia(ctx context.Context, id uuid.UUID) error {
	var status string
	var owner int64
	var orig []byte
	err := a.DB.QueryRow(ctx, `
		SELECT m.status, m.owner_id, b.bytes FROM media m
		JOIN media_blobs b ON b.media_id = m.id AND b.variant = 'original'
		WHERE m.id = $1`, id).Scan(&status, &owner, &orig)
	if isNoRows(err) || (err == nil && status != "processing") {
		return nil // deleted, or already handled
	}
	if err != nil {
		return err
	}
	if _, err := a.DB.Exec(ctx, `UPDATE media SET attempts = attempts + 1 WHERE id = $1`, id); err != nil {
		return err
	}

	start := time.Now()
	res, perr := media.Process(orig)
	observeMedia(time.Since(start))
	if perr != nil {
		// Bad input never gets better on retry: fail it for good.
		if _, err := a.DB.Exec(ctx, `UPDATE media SET status = 'failed', error = $2 WHERE id = $1`, id, perr.Error()); err != nil {
			return err
		}
		v, _ := a.mediaView(ctx, id, owner)
		return a.publish(ctx, owner, "media.failed", v)
	}

	tx, err := a.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	for name, data := range res.Variants {
		if _, err := tx.Exec(ctx, `INSERT INTO media_blobs (media_id, variant, content_type, bytes) VALUES ($1, $2, 'image/jpeg', $3)
			ON CONFLICT (media_id, variant) DO UPDATE SET bytes = EXCLUDED.bytes`, id, name, data); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM media_blobs WHERE media_id = $1 AND variant = 'original'`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE media SET status = 'ready', width = $2, height = $3, blurhash = $4, ready_at = now(), error = NULL
		WHERE id = $1`, id, res.Width, res.Height, res.Blurhash); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	v, err := a.mediaView(ctx, id, owner)
	if err != nil {
		return err
	}
	return a.publish(ctx, owner, "media.ready", v)
}
