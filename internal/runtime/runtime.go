package runtime

import (
	"sync"
	"time"

	"sub2api-guard-bridge/internal/concurrency"
	"sub2api-guard-bridge/internal/config"
	"sub2api-guard-bridge/internal/metrics"
	"sub2api-guard-bridge/internal/store"
)

type ConfigView struct {
	UpstreamBaseURL          string `json:"upstream_base_url"`
	UpstreamTimeoutMS        int    `json:"upstream_timeout_ms"`
	MaxInflight              int    `json:"max_inflight"`
	QueueWaitMS              int    `json:"queue_wait_ms"`
	DefaultPromptProfile     string `json:"default_prompt_profile"`
	DefaultModerationProfile string `json:"default_moderation_profile"`
	FailMode                 string `json:"fail_mode"`
	LogPrompt                bool   `json:"log_prompt"`
	RecordMode               string `json:"record_mode"`
	RecordPreviewRunes       int    `json:"record_preview_runes"`
}

type App struct {
	mu sync.RWMutex
	cfg ConfigView

	Limiter    *concurrency.Limiter
	Metrics    *metrics.Metrics
	Events     *store.Store
	AdminToken string
}

func NewApp(c config.Config, events *store.Store, adminToken string) *App {
	view := ConfigView{
		UpstreamBaseURL:          c.UpstreamBaseURL,
		UpstreamTimeoutMS:        int(c.UpstreamTimeout / time.Millisecond),
		MaxInflight:              c.MaxInflight,
		QueueWaitMS:              c.QueueWaitMS,
		DefaultPromptProfile:     c.DefaultPromptProfile,
		DefaultModerationProfile: c.DefaultModerationProfile,
		FailMode:                 c.FailMode,
		LogPrompt:                c.LogPrompt,
		RecordMode:               c.RecordMode,
		RecordPreviewRunes:       c.RecordPreviewRunes,
	}
	return &App{
		cfg:        view,
		Limiter:    concurrency.NewLimiter(c.MaxInflight),
		Metrics:    metrics.New(),
		Events:     events,
		AdminToken: adminToken,
	}
}

func (a *App) View() ConfigView {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.cfg
}

func (a *App) Update(v ConfigView) ConfigView {
	a.mu.Lock()
	defer a.mu.Unlock()
	if v.UpstreamBaseURL != "" {
		a.cfg.UpstreamBaseURL = v.UpstreamBaseURL
	}
	if v.UpstreamTimeoutMS > 0 {
		a.cfg.UpstreamTimeoutMS = v.UpstreamTimeoutMS
	}
	if v.QueueWaitMS >= 0 {
		a.cfg.QueueWaitMS = v.QueueWaitMS
	}
	if v.DefaultPromptProfile != "" {
		a.cfg.DefaultPromptProfile = v.DefaultPromptProfile
	}
	if v.DefaultModerationProfile != "" {
		a.cfg.DefaultModerationProfile = v.DefaultModerationProfile
	}
	if v.FailMode == "reject" || v.FailMode == "safe" {
		a.cfg.FailMode = v.FailMode
	}
	a.cfg.LogPrompt = v.LogPrompt
	if v.RecordMode == "all" || v.RecordMode == "hits" || v.RecordMode == "off" {
		a.cfg.RecordMode = v.RecordMode
	}
	if v.RecordPreviewRunes >= 0 {
		a.cfg.RecordPreviewRunes = v.RecordPreviewRunes
	}
	if v.MaxInflight > 0 {
		a.cfg.MaxInflight = v.MaxInflight
		a.Limiter.SetMax(v.MaxInflight)
	}
	return a.cfg
}

func (a *App) Timeout() time.Duration {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return time.Duration(a.cfg.UpstreamTimeoutMS) * time.Millisecond
}

func (a *App) QueueWait() time.Duration {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return time.Duration(a.cfg.QueueWaitMS) * time.Millisecond
}