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
	"sub2api-guard-bridge/internal/store"
	"sub2api-guard-bridge/internal/upstream"
)

type API struct {
	App    *appruntime.App
	Client *upstream.Client
}

func NewAPI(app *appruntime.App) *API {
	return &API{App: app, Client: upstream.New()}
}

func (a *API) Healthz(w http.ResponseWriter, r *http.Request) {
	cfg := a.App.View()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":            true,
		"mode":          "passthrough",
		"upstream_base": cfg.UpstreamBaseURL,
		"inflight":      a.App.Limiter.Inflight(),
		"max_inflight":  a.App.Limiter.Max(),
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
			writeErr(w, http.StatusBadRequest, "invalid json body")
			return
		}
		model = strings.TrimSpace(req.Model)
		text = strings.TrimSpace(extractUserTextFromMessages(req.Messages))
	} else {
		var req moderationsReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid json body")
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
		a.App.Metrics.AddLimited()
		if errors.Is(err, concurrency.ErrLimited) {
			writeErr(w, http.StatusServiceUnavailable, "max inflight exceeded")
			return
		}
		writeErr(w, http.StatusGatewayTimeout, "queue wait timeout")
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
	okCall := err == nil
	if err != nil {
		log.Printf("%s upstream_error model=%s profile=%s chars=%d err=%v", path, model, profName, utf8.RuneCountInString(text), err)
		if cfg.FailMode == "safe" {
			verdict = profile.Verdict{UserSafety: profile.Safe, Profile: "fail_safe"}
			okCall = true
			err = nil
		} else {
			a.App.Metrics.Observe(false, latency)
			a.record(path, model, profName, text, verdict, false, false, latency, err)
			writeErr(w, http.StatusBadGateway, "upstream unavailable or unparsable")
			return
		}
	}
	a.App.Metrics.Observe(okCall, latency)

	if path == "/v1/chat/completions" {
		content := render.QwenTwoLines(verdict)
		a.record(path, model, profName, text, verdict, false, true, latency, nil)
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

	result := render.Moderations(verdict)
	a.record(path, model, profName, text, verdict, result.Flagged, true, latency, nil)
	writeJSON(w, http.StatusOK, map[string]any{
		"id":      "modr_" + randID(8),
		"model":   model,
		"results": []render.OpenAIModerationResult{result},
	})
}

func (a *API) record(path, model, prof, text string, v profile.Verdict, flagged, ok bool, latency time.Duration, err error) {
	cfg := a.App.View()
	if cfg.RecordMode == "off" || a.App.Events == nil {
		return
	}
	safety := "error"
	if err == nil {
		safety = string(v.WorstSafety())
	}
	if err == nil && path == "/v1/chat/completions" {
		safety = string(v.PrimarySafety())
		flagged = safety == string(profile.Unsafe) || safety == string(profile.Controversial)
	}
	if cfg.RecordMode == "hits" && !flagged && ok {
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
		ev.Error = store.Preview(err.Error(), 512)
		ev.OK = false
	}
	a.App.Events.Enqueue(ev)
}

func extractBearer(r *http.Request) (string, bool) {
	h := strings.TrimSpace(r.Header.Get("Authorization"))
	if h == "" {
		return "", false
	}
	const p = "Bearer "
	if strings.HasPrefix(h, p) {
		tok := strings.TrimSpace(strings.TrimPrefix(h, p))
		return tok, tok != ""
	}
	return h, true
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
