package handlers

import (
	"encoding/json"
	"net/http"
	"strings"
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]any{
			"message": msg,
			"type":    "bridge_error",
		},
	})
}

func extractUserTextFromMessages(messages []map[string]any) string {
	for i := len(messages) - 1; i >= 0; i-- {
		role, _ := messages[i]["role"].(string)
		if !strings.EqualFold(role, "user") {
			continue
		}
		return anyToText(messages[i]["content"])
	}
	parts := make([]string, 0, len(messages))
	for _, m := range messages {
		parts = append(parts, anyToText(m["content"]))
	}
	return strings.TrimSpace(strings.Join(parts, "\n"))
}

func anyToText(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case []any:
		var b strings.Builder
		for _, item := range t {
			switch x := item.(type) {
			case string:
				b.WriteString(x)
			case map[string]any:
				if s, ok := x["text"].(string); ok {
					b.WriteString(s)
				}
			}
		}
		return b.String()
	default:
		return ""
	}
}

func extractModerationInput(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case []any:
		parts := make([]string, 0, len(t))
		for _, item := range t {
			switch x := item.(type) {
			case string:
				parts = append(parts, x)
			case map[string]any:
				if s, ok := x["text"].(string); ok {
					parts = append(parts, s)
					continue
				}
				if tpe, _ := x["type"].(string); tpe == "text" {
					if s, ok := x["text"].(string); ok {
						parts = append(parts, s)
					}
				}
			}
		}
		return strings.Join(parts, "\n")
	default:
		return ""
	}
}