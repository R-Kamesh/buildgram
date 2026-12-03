// Command server runs the BuildGram API, its background workers, and (in production) the web app.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/R-Kamesh/buildgram/api/internal/app"
	"github.com/R-Kamesh/buildgram/api/internal/config"
	"github.com/R-Kamesh/buildgram/api/internal/db"
	"github.com/R-Kamesh/buildgram/api/internal/events"
	"github.com/redis/go-redis/v9"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		return err
	}
	opt, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		return err
	}
	rdb := redis.NewClient(opt)
	defer rdb.Close()
	if err := rdb.Ping(ctx).Err(); err != nil {
		return err
	}

	a := app.New(cfg, pool, rdb)
	var wg sync.WaitGroup
	bg := func(f func(context.Context)) {
		wg.Add(1)
		go func() { defer wg.Done(); f(ctx) }()
	}
	bg(a.Hub.Run)
	if cfg.WorkerEnabled {
		if err := events.EnsureGroup(ctx, rdb); err != nil {
			return err
		}
		relay := &events.Relay{DB: pool, Redis: rdb, Every: 250 * time.Millisecond}
		consumer := &events.Consumer{Redis: rdb, Name: events.ConsumerName(), Handlers: a.Handlers(), ReclaimAfter: time.Minute}
		bg(relay.Run)
		bg(consumer.Run)
	}

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           a.Router(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		slog.Info("listening", "addr", srv.Addr, "env", cfg.Env, "worker", cfg.WorkerEnabled)
		errCh <- srv.ListenAndServe()
	}()
	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
	}
	slog.Info("shutting down")
	shutCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutCtx)
	stop()
	wg.Wait()
	return nil
}
