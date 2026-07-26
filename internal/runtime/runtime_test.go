package runtime

import (
	"testing"

	"sub2api-guard-bridge/internal/concurrency"
)

func TestUpdateRejectsInvalidConfigWithoutMutation(t *testing.T) {
	initial := validConfigView()
	app := &App{cfg: initial, Limiter: concurrency.NewLimiter(initial.MaxInflight)}
	invalid := initial
	invalid.UpstreamTimeoutMS = 30001

	if _, err := app.Update(invalid); err == nil {
		t.Fatal("expected invalid timeout to be rejected")
	}
	if got := app.View(); got != initial {
		t.Fatalf("config mutated after rejected update: %#v", got)
	}
}

func TestUpdateAppliesValidatedConfigAndLimiter(t *testing.T) {
	initial := validConfigView()
	app := &App{cfg: initial, Limiter: concurrency.NewLimiter(initial.MaxInflight)}
	updated := initial
	updated.UpstreamBaseURL = " https://example.com/v1 "
	updated.DefaultPromptProfile = "AUTO"
	updated.MaxInflight = 12

	got, err := app.Update(updated)
	if err != nil {
		t.Fatal(err)
	}
	if got.UpstreamBaseURL != "https://example.com/v1" || got.DefaultPromptProfile != "auto" {
		t.Fatalf("config was not normalized: %#v", got)
	}
	if app.Limiter.Max() != 12 {
		t.Fatalf("limiter max = %d, want 12", app.Limiter.Max())
	}
}

func validConfigView() ConfigView {
	return ConfigView{
		UpstreamBaseURL:          "https://integrate.api.nvidia.com/v1",
		UpstreamTimeoutMS:        2500,
		MaxInflight:              512,
		QueueWaitMS:              0,
		DefaultPromptProfile:     "safety_guard_v3",
		DefaultModerationProfile: "content_safety_35",
		FailMode:                 "reject",
		RecordMode:               "all",
		RecordPreviewRunes:       120,

		ModerationScoreUnsafe:        1.0,
		ModerationScoreControversial: 0.5,
		ModerationScoreSafe:          0.0,
	}
}
