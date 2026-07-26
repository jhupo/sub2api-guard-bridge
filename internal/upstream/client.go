package upstream

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"sub2api-guard-bridge/internal/profile"
)

type Client struct {
	http *http.Client
}

func New() *Client {
	tr := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   5 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          1024,
		MaxIdleConnsPerHost:   256,
		MaxConnsPerHost:       512,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   5 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		ResponseHeaderTimeout: 0, // per-request ctx controls overall deadline
	}
	return &Client{http: &http.Client{Transport: tr, Timeout: 0}}
}

type Request struct {
	BaseURL string
	APIKey  string
	Model   string
	Profile string
	Timeout time.Duration
	Text    string
}

// StatusError reports a non-2xx upstream response so handlers can map
// upstream auth/rate-limit failures to distinct client-facing statuses.
type StatusError struct {
	Code int
	Body string
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("upstream status %d: %s", e.Code, truncate(e.Body, 512))
}

type chatRequest struct {
	Model       string              `json:"model"`
	Messages    []map[string]string `json:"messages"`
	Temperature float64             `json:"temperature"`
	MaxTokens   int                 `json:"max_tokens"`
	Seed        int                 `json:"seed,omitempty"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content any `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
	} `json:"error"`
}

func (c *Client) Moderate(ctx context.Context, in Request) (profile.Verdict, string, error) {
	if strings.TrimSpace(in.BaseURL) == "" {
		return profile.Verdict{}, "", fmt.Errorf("upstream base url empty")
	}
	if strings.TrimSpace(in.APIKey) == "" {
		return profile.Verdict{}, "", fmt.Errorf("upstream api key empty")
	}
	if strings.TrimSpace(in.Model) == "" {
		return profile.Verdict{}, "", fmt.Errorf("upstream model empty")
	}
	prof, err := profile.Get(in.Profile)
	if err != nil {
		return profile.Verdict{}, "", err
	}

	reqBody := chatRequest{
		Model:       in.Model,
		Messages:    prof.BuildMessages(in.Text),
		Temperature: 0,
		MaxTokens:   128,
		Seed:        42,
	}
	rawReq, err := json.Marshal(reqBody)
	if err != nil {
		return profile.Verdict{}, "", err
	}

	url := joinChatURL(in.BaseURL)
	timeout := in.Timeout
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, url, bytes.NewReader(rawReq))
	if err != nil {
		return profile.Verdict{}, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(in.APIKey))
	req.Header.Set("Accept", "application/json")

	start := time.Now()
	resp, err := c.http.Do(req)
	if err != nil {
		return profile.Verdict{}, "", fmt.Errorf("upstream request failed after %s: %w", time.Since(start), err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return profile.Verdict{}, "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return profile.Verdict{}, string(body), &StatusError{Code: resp.StatusCode, Body: string(body)}
	}
	content, err := extractChatContent(body)
	if err != nil {
		return profile.Verdict{}, string(body), err
	}
	verdict, err := prof.Parse(content)
	if err != nil {
		if in.Profile != "auto" {
			if v2, err2 := (profile.AutoProfile{}).Parse(content); err2 == nil {
				return v2, content, nil
			}
		}
		return profile.Verdict{}, content, err
	}
	return verdict, content, nil
}

func joinChatURL(base string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if strings.HasSuffix(base, "/chat/completions") {
		return base
	}
	if strings.HasSuffix(base, "/v1") {
		return base + "/chat/completions"
	}
	return base + "/v1/chat/completions"
}

func extractChatContent(body []byte) (string, error) {
	var out chatResponse
	if err := json.Unmarshal(body, &out); err != nil {
		s := strings.TrimSpace(string(body))
		if s != "" {
			return s, nil
		}
		return "", fmt.Errorf("decode upstream chat response: %w", err)
	}
	if out.Error != nil && out.Error.Message != "" {
		return "", fmt.Errorf("upstream error: %s", out.Error.Message)
	}
	if len(out.Choices) == 0 {
		return "", fmt.Errorf("upstream returned empty choices")
	}
	return contentToString(out.Choices[0].Message.Content)
}

func contentToString(v any) (string, error) {
	switch t := v.(type) {
	case string:
		if strings.TrimSpace(t) == "" {
			return "", fmt.Errorf("empty content")
		}
		return t, nil
	case []any:
		parts := make([]string, 0, len(t))
		for _, item := range t {
			switch x := item.(type) {
			case string:
				parts = append(parts, x)
			case map[string]any:
				if txt, ok := x["text"].(string); ok {
					parts = append(parts, txt)
				}
			}
		}
		s := strings.TrimSpace(strings.Join(parts, ""))
		if s == "" {
			return "", fmt.Errorf("empty multipart content")
		}
		return s, nil
	default:
		b, _ := json.Marshal(t)
		s := strings.TrimSpace(string(b))
		if s == "" || s == "null" {
			return "", fmt.Errorf("unsupported content type")
		}
		return s, nil
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}