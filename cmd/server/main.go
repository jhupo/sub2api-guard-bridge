package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"sub2api-guard-bridge/internal/config"
	appruntime "sub2api-guard-bridge/internal/runtime"
	"sub2api-guard-bridge/internal/server"
	"sub2api-guard-bridge/internal/store"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	events, err := store.New(cfg.EventStorePath, cfg.EventRingSize, cfg.EventStoreMaxBytes, cfg.EventStoreMaxFiles)
	if err != nil {
		log.Fatalf("events store: %v", err)
	}
	defer events.Close()

	app := appruntime.NewApp(cfg, events, cfg.AdminToken)
	srv := server.New(cfg, app)

	log.Printf("sub2api-guard-bridge")
	log.Printf("listen=%s upstream=%s max_inflight=%d queue_wait_ms=%d", cfg.ListenAddr, cfg.UpstreamBaseURL, cfg.MaxInflight, cfg.QueueWaitMS)
	log.Printf("admin UI: http://127.0.0.1%s/admin", cfg.ListenAddr)
	log.Printf("records: mode=%s path=%s max_bytes=%d max_files=%d", cfg.RecordMode, cfg.EventStorePath, cfg.EventStoreMaxBytes, cfg.EventStoreMaxFiles)
	errCh := make(chan error, 1)
	go func() { errCh <- srv.ListenAndServe() }()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigCh)
	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server: %v", err)
		}
	case <-sigCh:
		log.Printf("shutting down...")
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			_ = srv.Close()
			log.Printf("forced shutdown: %v", err)
		}
		if err := <-errCh; err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("server stopped: %v", err)
		}
	}
}
