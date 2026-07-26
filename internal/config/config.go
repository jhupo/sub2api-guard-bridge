package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	ListenAddr string

	UpstreamBaseURL string
	// Keep this BELOW sub2api node timeout (default 3000ms).
	UpstreamTimeout time.Duration

	DefaultPromptProfile     string
	DefaultModerationProfile string
	FailMode                 string

	MaxInflight int
	QueueWaitMS int

	RecordMode         string
	RecordPreviewRunes int
	EventStorePath     string
	EventRingSize      int
	EventStoreMaxBytes int64
	EventStoreMaxFiles int

	AdminToken string
}

func Load() (Config, error) {
	cfg := Config{
		ListenAddr:      env("LISTEN_ADDR", ":8000"),
		UpstreamBaseURL: env("UPSTREAM_BASE_URL", "https://integrate.api.nvidia.com/v1"),
		// sub2api prompt-audit default timeout is 3000ms; leave headroom for network/serialize.
		UpstreamTimeout:          envDurationMS("UPSTREAM_TIMEOUT_MS", 2500),
		DefaultPromptProfile:     strings.ToLower(env("PROMPT_PROFILE", "safety_guard_v3")),
		DefaultModerationProfile: strings.ToLower(env("MODERATION_PROFILE", "content_safety_35")),
		FailMode:                 strings.ToLower(env("FAIL_MODE", "reject")),
		MaxInflight:              envInt("MAX_INFLIGHT", 512),
		QueueWaitMS:              envInt("QUEUE_WAIT_MS", 0),
		RecordMode:               strings.ToLower(env("RECORD_MODE", "all")),
		RecordPreviewRunes:       envInt("RECORD_PREVIEW_RUNES", 120),
		EventStorePath:           env("EVENT_STORE_PATH", "./data/events.jsonl"),
		EventRingSize:            envInt("EVENT_RING_SIZE", 5000),
		EventStoreMaxBytes:       envInt64("EVENT_STORE_MAX_BYTES", 100*1024*1024),
		EventStoreMaxFiles:       envInt("EVENT_STORE_MAX_FILES", 5),
		AdminToken:               env("ADMIN_TOKEN", ""),
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c Config) Validate() error {
	if strings.TrimSpace(c.UpstreamBaseURL) == "" {
		return fmt.Errorf("UPSTREAM_BASE_URL is required")
	}
	u, err := url.Parse(c.UpstreamBaseURL)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return fmt.Errorf("UPSTREAM_BASE_URL must be an http(s) URL")
	}
	if c.UpstreamTimeout < 100*time.Millisecond || c.UpstreamTimeout > 30*time.Second {
		return fmt.Errorf("UPSTREAM_TIMEOUT_MS must be between 100 and 30000")
	}
	switch c.FailMode {
	case "reject", "safe":
	default:
		return fmt.Errorf("FAIL_MODE must be reject|safe")
	}
	for _, p := range []string{c.DefaultPromptProfile, c.DefaultModerationProfile} {
		switch p {
		case "safety_guard_v3", "content_safety_35", "auto":
		default:
			return fmt.Errorf("unsupported profile %q", p)
		}
	}
	switch c.RecordMode {
	case "all", "hits", "off":
	default:
		return fmt.Errorf("RECORD_MODE must be all|hits|off")
	}
	if c.MaxInflight <= 0 || c.MaxInflight > 100000 {
		return fmt.Errorf("MAX_INFLIGHT must be between 1 and 100000")
	}
	if c.QueueWaitMS < 0 || c.QueueWaitMS > 30000 {
		return fmt.Errorf("QUEUE_WAIT_MS must be between 0 and 30000")
	}
	if c.RecordPreviewRunes < 0 || c.RecordPreviewRunes > 2000 {
		return fmt.Errorf("RECORD_PREVIEW_RUNES must be between 0 and 2000")
	}
	if c.EventRingSize <= 0 {
		return fmt.Errorf("EVENT_RING_SIZE must be > 0")
	}
	if c.EventStoreMaxBytes <= 0 {
		return fmt.Errorf("EVENT_STORE_MAX_BYTES must be > 0")
	}
	if c.EventStoreMaxFiles <= 0 || c.EventStoreMaxFiles > 100 {
		return fmt.Errorf("EVENT_STORE_MAX_FILES must be between 1 and 100")
	}
	if len(strings.TrimSpace(c.AdminToken)) < 16 {
		return fmt.Errorf("ADMIN_TOKEN must contain at least 16 characters")
	}
	return nil
}

func env(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}
func envInt(k string, def int) int {
	v := strings.TrimSpace(os.Getenv(k))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}
func envInt64(k string, def int64) int64 {
	v := strings.TrimSpace(os.Getenv(k))
	if v == "" {
		return def
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return def
	}
	return n
}
func envDurationMS(k string, defMS int) time.Duration {
	return time.Duration(envInt(k, defMS)) * time.Millisecond
}
