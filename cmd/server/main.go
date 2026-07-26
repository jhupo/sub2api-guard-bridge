package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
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

// version is stamped at build time via -ldflags "-X main.version=…".
var version = "dev"

func main() {
	// run() owns all defers; log.Fatalf here would skip the audit-log drain.
	if err := run(); err != nil {
		log.Printf("fatal: %v", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	events, err := store.New(cfg.EventStorePath, cfg.EventRingSize, cfg.EventStoreMaxBytes, cfg.EventStoreMaxFiles)
	if err != nil {
		return fmt.Errorf("events store: %w", err)
	}
	// Drains buffered audit events on every exit path, including server errors.
	defer events.Close()

	app := appruntime.NewApp(cfg, events, cfg.AdminToken)
	app.Version = version
	srv := server.New(cfg, app)

	log.Printf("sub2api-guard-bridge %s", version)
	log.Printf("listen=%s upstream=%s max_inflight=%d queue_wait_ms=%d", cfg.ListenAddr, cfg.UpstreamBaseURL, cfg.MaxInflight, cfg.QueueWaitMS)
	log.Printf("admin UI: %s", adminURL(cfg.ListenAddr))
	log.Printf("records: mode=%s path=%s max_bytes=%d max_files=%d", cfg.RecordMode, cfg.EventStorePath, cfg.EventStoreMaxBytes, cfg.EventStoreMaxFiles)
	errCh := make(chan error, 1)
	go func() { errCh <- srv.ListenAndServe() }()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigCh)
	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("server: %w", err)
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
	return nil
}

func adminURL(listenAddr string) string {
	host, port, err := net.SplitHostPort(listenAddr)
	if err != nil {
		return "http://127.0.0.1" + listenAddr + "/admin"
	}
	switch host {
	case "", "0.0.0.0", "::":
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port) + "/admin"
}
