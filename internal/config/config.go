package config

import (
	"fmt"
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
	LogPrompt                bool

	MaxInflight int
	QueueWaitMS int

	RecordMode         string
	RecordPreviewRunes int
	EventStorePath     string
	EventRingSize      int

	AdminToken string
}

func Load() (Config, error) {
	cfg := Config{
		ListenAddr:               env("LISTEN_ADDR", ":8000"),
		UpstreamBaseURL:          env("UPSTREAM_BASE_URL", "https://integrate.api.nvidia.com/v1"),
		// sub2api prompt-audit default timeout is 3000ms; leave headroom for network/serialize.
		UpstreamTimeout:          envDurationMS("UPSTREAM_TIMEOUT_MS", 2500),
		DefaultPromptProfile:     strings.ToLower(env("PROMPT_PROFILE", "safety_guard_v3")),
		DefaultModerationProfile: strings.ToLower(env("MODERATION_PROFILE", "content_safety_35")),
		FailMode:                 strings.ToLower(env("FAIL_MODE", "reject")),
		LogPrompt:                envBool("LOG_PROMPT", false),
		MaxInflight:              envInt("MAX_INFLIGHT", 512),
		QueueWaitMS:              envInt("QUEUE_WAIT_MS", 0),
		RecordMode:               strings.ToLower(env("RECORD_MODE", "all")),
		RecordPreviewRunes:       envInt("RECORD_PREVIEW_RUNES", 120),
		EventStorePath:           env("EVENT_STORE_PATH", "./data/events.jsonl"),
		EventRingSize:            envInt("EVENT_RING_SIZE", 5000),
		AdminToken:               env("ADMIN_TOKEN", "admin-change-me"),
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
	if c.UpstreamTimeout < 100*time.Millisecond {
		return fmt.Errorf("UPSTREAM_TIMEOUT_MS too small")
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
	if c.MaxInflight <= 0 {
		return fmt.Errorf("MAX_INFLIGHT must be > 0")
	}
	if strings.TrimSpace(c.AdminToken) == "" {
		return fmt.Errorf("ADMIN_TOKEN is required")
	}
	return nil
}

func env(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}
func envBool(k string, def bool) bool {
	v := strings.TrimSpace(os.Getenv(k))
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return def
	}
	return b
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
func envDurationMS(k string, defMS int) time.Duration {
	return time.Duration(envInt(k, defMS)) * time.Millisecond
}