package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"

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
	events, err := store.New(cfg.EventStorePath, cfg.EventRingSize)
	if err != nil {
		log.Fatalf("events store: %v", err)
	}
	defer events.Close()

	app := appruntime.NewApp(cfg, events, cfg.AdminToken)
	srv := server.New(cfg, app)

	go func() {
		ch := make(chan os.Signal, 1)
		signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
		<-ch
		log.Printf("shutting down...")
		_ = srv.Close()
	}()

	log.Printf("sub2api-guard-bridge")
	log.Printf("listen=%s upstream=%s max_inflight=%d queue_wait_ms=%d", cfg.ListenAddr, cfg.UpstreamBaseURL, cfg.MaxInflight, cfg.QueueWaitMS)
	log.Printf("admin UI: http://127.0.0.1%s/admin", cfg.ListenAddr)
	log.Printf("records: mode=%s path=%s", cfg.RecordMode, cfg.EventStorePath)
	if err := srv.ListenAndServe(); err != nil {
		log.Printf("server stopped: %v", err)
	}
}