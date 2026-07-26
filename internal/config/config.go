package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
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

	// Moderation score bands: the category_scores magnitude emitted for each
	// verdict level (the upstream guard is categorical; sub2api thresholds the
	// numbers). Operator-tunable so we never hardcode a judgment.
	ModerationScoreUnsafe        float64
	ModerationScoreControversial float64
	ModerationScoreSafe          float64

	AdminToken string
}

func Load() (Config, error) {
	var envErrs []error
	cfg := Config{
		ListenAddr:      env("LISTEN_ADDR", ":18000"),
		UpstreamBaseURL: env("UPSTREAM_BASE_URL", "https://integrate.api.nvidia.com/v1"),
		// sub2api prompt-audit default timeout is 3000ms; leave headroom for network/serialize.
		UpstreamTimeout:          envDurationMS("UPSTREAM_TIMEOUT_MS", 2500, &envErrs),
		DefaultPromptProfile:     strings.ToLower(env("PROMPT_PROFILE", "safety_guard_v3")),
		DefaultModerationProfile: strings.ToLower(env("MODERATION_PROFILE", "content_safety_35")),
		FailMode:                 strings.ToLower(env("FAIL_MODE", "safe")),
		MaxInflight:              envInt("MAX_INFLIGHT", 512, &envErrs),
		QueueWaitMS:              envInt("QUEUE_WAIT_MS", 0, &envErrs),
		RecordMode:               strings.ToLower(env("RECORD_MODE", "all")),
		RecordPreviewRunes:       envInt("RECORD_PREVIEW_RUNES", 120, &envErrs),
		EventStorePath:           env("EVENT_STORE_PATH", "./data/events.jsonl"),
		EventRingSize:            envInt("EVENT_RING_SIZE", 5000, &envErrs),
		EventStoreMaxBytes:       envInt64("EVENT_STORE_MAX_BYTES", 100*1024*1024, &envErrs),
		EventStoreMaxFiles:       envInt("EVENT_STORE_MAX_FILES", 5, &envErrs),
		ModerationScoreUnsafe:        envFloat("MODERATION_SCORE_UNSAFE", 1.0, &envErrs),
		ModerationScoreControversial: envFloat("MODERATION_SCORE_CONTROVERSIAL", 0.5, &envErrs),
		ModerationScoreSafe:          envFloat("MODERATION_SCORE_SAFE", 0.0, &envErrs),
		AdminToken:                   env("ADMIN_TOKEN", ""),
	}
	if len(envErrs) > 0 {
		return Config{}, errors.Join(envErrs...)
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
	// the ring is pre-allocated at startup; cap it so a fat-fingered env value
	// cannot OOM the process before it serves a single request
	if c.EventRingSize <= 0 || c.EventRingSize > 200000 {
		return fmt.Errorf("EVENT_RING_SIZE must be between 1 and 200000")
	}
	if c.EventStoreMaxBytes <= 0 {
		return fmt.Errorf("EVENT_STORE_MAX_BYTES must be > 0")
	}
	if c.EventStoreMaxFiles <= 0 || c.EventStoreMaxFiles > 100 {
		return fmt.Errorf("EVENT_STORE_MAX_FILES must be between 1 and 100")
	}
	if utf8.RuneCountInString(strings.TrimSpace(c.AdminToken)) < 16 {
		return fmt.Errorf("ADMIN_TOKEN must contain at least 16 characters")
	}
	if err := ValidateScoreBands(c.ModerationScoreSafe, c.ModerationScoreControversial, c.ModerationScoreUnsafe); err != nil {
		return err
	}
	return nil
}

// ValidateScoreBands enforces 0 <= safe <= controversial <= unsafe <= 1 so the
// three verdict levels stay monotonically ordered and in range.
func ValidateScoreBands(safe, controversial, unsafe float64) error {
	for _, s := range []float64{safe, controversial, unsafe} {
		if s < 0 || s > 1 {
			return fmt.Errorf("moderation score bands must be between 0 and 1")
		}
	}
	if !(safe <= controversial && controversial <= unsafe) {
		return fmt.Errorf("moderation score bands must satisfy safe <= controversial <= unsafe")
	}
	return nil
}

func env(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

// Numeric parsers record malformed values instead of silently falling back to
// defaults: a typo in MAX_INFLIGHT must fail startup, not weaken the limiter.
func envInt(k string, def int, errs *[]error) int {
	v := strings.TrimSpace(os.Getenv(k))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		*errs = append(*errs, fmt.Errorf("%s: invalid integer %q", k, v))
		return def
	}
	return n
}
func envInt64(k string, def int64, errs *[]error) int64 {
	v := strings.TrimSpace(os.Getenv(k))
	if v == "" {
		return def
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		*errs = append(*errs, fmt.Errorf("%s: invalid integer %q", k, v))
		return def
	}
	return n
}
func envDurationMS(k string, defMS int, errs *[]error) time.Duration {
	return time.Duration(envInt(k, defMS, errs)) * time.Millisecond
}
func envFloat(k string, def float64, errs *[]error) float64 {
	v := strings.TrimSpace(os.Getenv(k))
	if v == "" {
		return def
	}
	n, err := strconv.ParseFloat(v, 64)
	if err != nil {
		*errs = append(*errs, fmt.Errorf("%s: invalid number %q", k, v))
		return def
	}
	return n
}
