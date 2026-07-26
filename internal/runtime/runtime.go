package runtime

import (
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"sub2api-guard-bridge/internal/concurrency"
	"sub2api-guard-bridge/internal/config"
	"sub2api-guard-bridge/internal/metrics"
	"sub2api-guard-bridge/internal/render"
	"sub2api-guard-bridge/internal/stats"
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
	RecordMode               string `json:"record_mode"`
	RecordPreviewRunes       int    `json:"record_preview_runes"`

	// Moderation score bands (see render.ScoreBands); hot-reloadable.
	ModerationScoreUnsafe        float64 `json:"moderation_score_unsafe"`
	ModerationScoreControversial float64 `json:"moderation_score_controversial"`
	ModerationScoreSafe          float64 `json:"moderation_score_safe"`
}

type App struct {
	mu  sync.RWMutex
	cfg ConfigView

	Limiter    *concurrency.Limiter
	Metrics    *metrics.Metrics
	Stats      *stats.Collector
	Sessions   *Sessions
	Events     *store.Store
	AdminToken string
	Version    string
	StartedAt  time.Time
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
		RecordMode:               c.RecordMode,
		RecordPreviewRunes:       c.RecordPreviewRunes,

		ModerationScoreUnsafe:        c.ModerationScoreUnsafe,
		ModerationScoreControversial: c.ModerationScoreControversial,
		ModerationScoreSafe:          c.ModerationScoreSafe,
	}
	return &App{
		cfg:        view,
		Limiter:    concurrency.NewLimiter(c.MaxInflight),
		Metrics:    metrics.New(),
		Stats:      stats.New(),
		Sessions:   NewSessions(adminSessionTTL),
		Events:     events,
		AdminToken: adminToken,
		StartedAt:  time.Now(),
	}
}

func (a *App) View() ConfigView {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.cfg
}

func (a *App) Update(v ConfigView) (ConfigView, error) {
	v.UpstreamBaseURL = strings.TrimSpace(v.UpstreamBaseURL)
	v.DefaultPromptProfile = strings.ToLower(strings.TrimSpace(v.DefaultPromptProfile))
	v.DefaultModerationProfile = strings.ToLower(strings.TrimSpace(v.DefaultModerationProfile))
	v.FailMode = strings.ToLower(strings.TrimSpace(v.FailMode))
	v.RecordMode = strings.ToLower(strings.TrimSpace(v.RecordMode))
	if err := v.Validate(); err != nil {
		return ConfigView{}, err
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	a.cfg = v
	a.Limiter.SetMax(v.MaxInflight)
	return a.cfg, nil
}

func (v ConfigView) Validate() error {
	u, err := url.Parse(v.UpstreamBaseURL)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return fmt.Errorf("upstream_base_url must be an http(s) URL")
	}
	if v.UpstreamTimeoutMS < 100 || v.UpstreamTimeoutMS > 30000 {
		return fmt.Errorf("upstream_timeout_ms must be between 100 and 30000")
	}
	if v.MaxInflight < 1 || v.MaxInflight > 100000 {
		return fmt.Errorf("max_inflight must be between 1 and 100000")
	}
	if v.QueueWaitMS < 0 || v.QueueWaitMS > 30000 {
		return fmt.Errorf("queue_wait_ms must be between 0 and 30000")
	}
	for _, name := range []string{v.DefaultPromptProfile, v.DefaultModerationProfile} {
		switch name {
		case "safety_guard_v3", "content_safety_35", "auto":
		default:
			return fmt.Errorf("unsupported profile %q", name)
		}
	}
	if v.FailMode != "reject" && v.FailMode != "safe" {
		return fmt.Errorf("fail_mode must be reject or safe")
	}
	if v.RecordMode != "all" && v.RecordMode != "hits" && v.RecordMode != "off" {
		return fmt.Errorf("record_mode must be all, hits, or off")
	}
	if v.RecordPreviewRunes < 0 || v.RecordPreviewRunes > 2000 {
		return fmt.Errorf("record_preview_runes must be between 0 and 2000")
	}
	if err := config.ValidateScoreBands(v.ModerationScoreSafe, v.ModerationScoreControversial, v.ModerationScoreUnsafe); err != nil {
		return err
	}
	return nil
}

// ScoreBands returns the configured moderation score bands.
func (a *App) ScoreBands() render.ScoreBands {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return render.ScoreBands{
		Unsafe:        a.cfg.ModerationScoreUnsafe,
		Controversial: a.cfg.ModerationScoreControversial,
		Safe:          a.cfg.ModerationScoreSafe,
	}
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
