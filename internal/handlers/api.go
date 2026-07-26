package handlers

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"sub2api-guard-bridge/internal/concurrency"
	"sub2api-guard-bridge/internal/profile"
	"sub2api-guard-bridge/internal/render"
	appruntime "sub2api-guard-bridge/internal/runtime"
	"sub2api-guard-bridge/internal/stats"
	"sub2api-guard-bridge/internal/store"
	"sub2api-guard-bridge/internal/upstream"
)

type API struct {
	App    *appruntime.App
	Client *upstream.Client
	logins *loginLimiter
}

func NewAPI(app *appruntime.App) *API {
	return &API{App: app, Client: upstream.New(), logins: newLoginLimiter()}
}

func (a *API) Healthz(w http.ResponseWriter, r *http.Request) {
	// unauthenticated endpoint: expose liveness only, no upstream topology
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"mode":         "passthrough",
		"inflight":     a.App.Limiter.Inflight(),
		"max_inflight": a.App.Limiter.Max(),
	})
}

func (a *API) Models(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"object": "list",
		"data": []map[string]any{
			{"id": "nvidia/llama-3.1-nemotron-safety-guard-8b-v3", "object": "model", "owned_by": "nvidia"},
			{"id": "nvidia/nemotron-3.5-content-safety", "object": "model", "owned_by": "nvidia"},
		},
	})
}

type chatCompletionsReq struct {
	Model    string           `json:"model"`
	Messages []map[string]any `json:"messages"`
}

func (a *API) ChatCompletions(w http.ResponseWriter, r *http.Request) {
	a.handleGuard(w, r, "/v1/chat/completions")
}

type moderationsReq struct {
	Model string `json:"model"`
	Input any    `json:"input"`
}

func (a *API) Moderations(w http.ResponseWriter, r *http.Request) {
	a.handleGuard(w, r, "/v1/moderations")
}

func (a *API) handleGuard(w http.ResponseWriter, r *http.Request, path string) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	apiKey, ok := extractBearer(r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "missing Authorization Bearer token from sub2api")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var model string
	var text string
	if path == "/v1/chat/completions" {
		var req chatCompletionsReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeDecodeErr(w, err)
			return
		}
		model = strings.TrimSpace(req.Model)
		text = strings.TrimSpace(extractUserTextFromMessages(req.Messages))
	} else {
		var req moderationsReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeDecodeErr(w, err)
			return
		}
		model = strings.TrimSpace(req.Model)
		text = strings.TrimSpace(extractModerationInput(req.Input))
	}
	if model == "" {
		writeErr(w, http.StatusBadRequest, "model is required from sub2api")
		return
	}
	if text == "" {
		writeErr(w, http.StatusBadRequest, "empty content")
		return
	}

	cfg := a.App.View()
	release, err := a.App.Limiter.Acquire(r.Context(), a.App.QueueWait())
	if err != nil {
		if errors.Is(err, concurrency.ErrLimited) {
			a.App.Metrics.AddLimited()
			a.App.Stats.Add(stats.Sample{Outcome: stats.OutcomeLimited, Path: path, Model: model})
			writeErr(w, http.StatusServiceUnavailable, "max inflight exceeded")
		}
		// otherwise the client went away while queued; nothing to answer
		return
	}
	defer release()

	fallback := cfg.DefaultPromptProfile
	if path == "/v1/moderations" {
		fallback = cfg.DefaultModerationProfile
	}
	profName := profile.SelectByModel(model, fallback)
	start := time.Now()
	verdict, _, err := a.Client.Moderate(r.Context(), upstream.Request{
		BaseURL: cfg.UpstreamBaseURL,
		APIKey:  apiKey,
		Model:   model,
		Profile: profName,
		Timeout: effectiveTimeout(r.Context(), a.App.Timeout()),
		Text:    text,
	})
	latency := time.Since(start)
	failOpen := false
	var upstreamErr error
	if err != nil {
		log.Printf("%s upstream_error model=%s profile=%s chars=%d err=%s", path, model, profName, utf8.RuneCountInString(text), sanitizeUpstreamErr(err))
		if cfg.FailMode == "safe" {
			// fail-open: answer "safe" downstream, but keep the skipped
			// moderation visible in metrics and the audit log
			verdict = profile.Verdict{UserSafety: profile.Safe, Profile: "fail_open"}
			failOpen = true
			upstreamErr = err
			err = nil
		} else {
			a.App.Metrics.Observe(false, latency)
			a.App.Stats.Add(stats.Sample{
				Outcome: stats.OutcomeError, Path: path, Model: model,
				Profile: profName, LatencyMS: latency.Milliseconds(),
			})
			a.record(path, model, profName, text, verdict, false, false, false, latency, err)
			writeUpstreamErr(w, err)
			return
		}
	}
	if failOpen {
		a.App.Metrics.ObserveFailOpen(latency)
	} else {
		a.App.Metrics.Observe(true, latency)
	}

	if path == "/v1/chat/completions" {
		content := render.QwenTwoLines(verdict)
		flagged := verdict.EffectiveSafety() != profile.Safe
		a.observeStats(path, model, profName, verdict, flagged, failOpen, latency)
		a.record(path, model, profName, text, verdict, false, true, failOpen, latency, upstreamErr)
		writeJSON(w, http.StatusOK, map[string]any{
			"id":      "chatcmpl_" + randID(8),
			"object":  "chat.completion",
			"created": time.Now().Unix(),
			"model":   model,
			"choices": []map[string]any{{
				"index": 0,
				"message": map[string]any{
					"role":    "assistant",
					"content": content,
				},
				"finish_reason": "stop",
			}},
			"usage": map[string]int{"prompt_tokens": 0, "completion_tokens": 0, "total_tokens": 0},
		})
		return
	}

	result := render.Moderations(verdict, a.App.ScoreBands())
	a.observeStats(path, model, profName, verdict, result.Flagged, failOpen, latency)
	a.record(path, model, profName, text, verdict, result.Flagged, true, failOpen, latency, upstreamErr)
	writeJSON(w, http.StatusOK, map[string]any{
		"id":      "modr_" + randID(8),
		"model":   model,
		"results": []render.OpenAIModerationResult{result},
	})
}

// observeStats feeds the analytics collector, which is independent of
// RECORD_MODE so the dashboard stays complete even when auditing is off.
func (a *API) observeStats(path, model, prof string, v profile.Verdict, flagged, failOpen bool, latency time.Duration) {
	outcome := stats.OutcomeSafe
	switch {
	case failOpen:
		outcome = stats.OutcomeFailOpen
		flagged = false
	case v.EffectiveSafety() == profile.Unsafe:
		outcome = stats.OutcomeUnsafe
	case v.EffectiveSafety() == profile.Controversial:
		outcome = stats.OutcomeControversial
	}
	a.App.Stats.Add(stats.Sample{
		Outcome:    outcome,
		Path:       path,
		Model:      model,
		Profile:    prof,
		Categories: v.Categories,
		Flagged:    flagged,
		LatencyMS:  latency.Milliseconds(),
	})
}

func (a *API) record(path, model, prof, text string, v profile.Verdict, flagged, ok, failOpen bool, latency time.Duration, err error) {
	cfg := a.App.View()
	if cfg.RecordMode == "off" || a.App.Events == nil {
		return
	}
	safety := "error"
	switch {
	case failOpen:
		safety = "fail_open"
		flagged = false
	case err == nil && path == "/v1/chat/completions":
		// must mirror the enforced response (render.QwenTwoLines)
		safety = string(v.EffectiveSafety())
		flagged = safety == string(profile.Unsafe) || safety == string(profile.Controversial)
	case err == nil:
		safety = string(v.WorstSafety())
	}
	// fail-open events are the audit trail of skipped moderation — always keep them
	if cfg.RecordMode == "hits" && !flagged && ok && !failOpen {
		return
	}
	ev := store.Event{
		ID:            randID(8),
		TS:            time.Now().UTC(),
		Path:          path,
		Model:         model,
		Profile:       prof,
		Safety:        safety,
		Flagged:       flagged,
		Categories:    append([]string(nil), v.Categories...),
		Chars:         utf8.RuneCountInString(text),
		LatencyMS:     latency.Milliseconds(),
		OK:            ok,
		PromptHash:    store.HashPrompt(text),
		PromptPreview: store.Preview(text, cfg.RecordPreviewRunes),
	}
	if err != nil {
		ev.Error = sanitizeUpstreamErr(err)
		if !failOpen {
			ev.OK = false
		}
	}
	a.App.Events.Enqueue(ev)
}

func extractBearer(r *http.Request) (string, bool) {
	h := strings.TrimSpace(r.Header.Get("Authorization"))
	if h == "" {
		return "", false
	}
	// RFC 7235: the auth scheme is case-insensitive
	const p = "Bearer "
	if len(h) >= len(p) && strings.EqualFold(h[:len(p)], p) {
		tok := strings.TrimSpace(h[len(p):])
		return tok, tok != ""
	}
	if strings.EqualFold(h, "Bearer") {
		return "", false
	}
	return h, true
}

// writeDecodeErr distinguishes an oversized body (413) from malformed JSON (400).
func writeDecodeErr(w http.ResponseWriter, err error) {
	var mbe *http.MaxBytesError
	if errors.As(err, &mbe) {
		writeErr(w, http.StatusRequestEntityTooLarge, "request body too large")
		return
	}
	writeErr(w, http.StatusBadRequest, "invalid json body")
}

// writeUpstreamErr maps upstream failures onto distinct client statuses so
// sub2api can tell rate limiting and auth problems from generic outages.
func writeUpstreamErr(w http.ResponseWriter, err error) {
	var se *upstream.StatusError
	if errors.As(err, &se) {
		switch se.Code {
		case http.StatusTooManyRequests:
			writeErr(w, http.StatusServiceUnavailable, "upstream rate limited")
			return
		case http.StatusUnauthorized, http.StatusForbidden:
			writeErr(w, http.StatusBadGateway, "upstream rejected credentials")
			return
		}
	}
	writeErr(w, http.StatusBadGateway, "upstream unavailable or unparsable")
}

func randID(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func effectiveTimeout(ctx context.Context, configured time.Duration) time.Duration {
	if configured <= 0 {
		configured = 2500 * time.Millisecond
	}
	dl, ok := ctx.Deadline()
	if !ok {
		return configured
	}
	// leave 50ms for response write/serialize back to sub2api
	remain := time.Until(dl) - 50*time.Millisecond
	if remain <= 50*time.Millisecond {
		return 50 * time.Millisecond
	}
	if remain < configured {
		return remain
	}
	return configured
}
