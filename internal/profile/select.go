package profile

import "strings"

// SelectByModel picks a parser/prompt profile from the model id supplied by sub2api.
// fallback is used when model name is unknown.
func SelectByModel(model, fallback string) string {
	m := strings.ToLower(strings.TrimSpace(model))
	switch {
	case m == "":
		return fallback
	case strings.Contains(m, "content-safety"), strings.Contains(m, "content_safety"):
		return "content_safety_35"
	case strings.Contains(m, "safety-guard"), strings.Contains(m, "safety_guard"):
		return "safety_guard_v3"
	case strings.Contains(m, "nemoguard") && strings.Contains(m, "content"):
		return "content_safety_35"
	case strings.Contains(m, "nemoguard"):
		return "safety_guard_v3"
	default:
		return fallback
	}
}