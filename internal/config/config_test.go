package config

import (
	"testing"
	"time"
)

func TestValidateRejectsWeakAdminToken(t *testing.T) {
	cfg := validConfig()
	cfg.AdminToken = "short"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected weak admin token to be rejected")
	}
}

func TestValidateRejectsTimeoutBeyondServerLimit(t *testing.T) {
	cfg := validConfig()
	cfg.UpstreamTimeout = 31 * time.Second
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected timeout above 30 seconds to be rejected")
	}
}

func TestLoadRejectsMalformedNumericEnv(t *testing.T) {
	t.Setenv("ADMIN_TOKEN", "a-unique-admin-token")
	t.Setenv("MAX_INFLIGHT", "lots")
	if _, err := Load(); err == nil {
		t.Fatal("expected malformed MAX_INFLIGHT to fail startup")
	}
}

func TestValidateRejectsOversizedRing(t *testing.T) {
	cfg := validConfig()
	cfg.EventRingSize = 200001
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected oversized ring to be rejected")
	}
}

func TestValidateRejectsBadScoreBands(t *testing.T) {
	cases := []struct{ safe, controversial, unsafe float64 }{
		{0.0, 0.5, 1.5},  // unsafe > 1
		{-0.1, 0.5, 1.0}, // safe < 0
		{0.6, 0.5, 1.0},  // safe > controversial (not monotonic)
		{0.0, 0.9, 0.5},  // controversial > unsafe
	}
	for _, c := range cases {
		cfg := validConfig()
		cfg.ModerationScoreSafe = c.safe
		cfg.ModerationScoreControversial = c.controversial
		cfg.ModerationScoreUnsafe = c.unsafe
		if err := cfg.Validate(); err == nil {
			t.Errorf("expected bands (%v,%v,%v) to be rejected", c.safe, c.controversial, c.unsafe)
		}
	}
}

func validConfig() Config {
	return Config{
		UpstreamBaseURL:          "https://integrate.api.nvidia.com/v1",
		UpstreamTimeout:          2500 * time.Millisecond,
		DefaultPromptProfile:     "safety_guard_v3",
		DefaultModerationProfile: "content_safety_35",
		FailMode:                 "reject",
		MaxInflight:              512,
		QueueWaitMS:              0,
		RecordMode:               "all",
		RecordPreviewRunes:       120,
		EventRingSize:            5000,
		EventStoreMaxBytes:       100 * 1024 * 1024,
		EventStoreMaxFiles:       5,
		ModerationScoreUnsafe:        1.0,
		ModerationScoreControversial: 0.5,
		ModerationScoreSafe:          0.0,
		AdminToken:                   "a-unique-admin-token",
	}
}
