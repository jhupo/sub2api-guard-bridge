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
		AdminToken:               "a-unique-admin-token",
	}
}
