package profile

import "strings"

type Safety string

const (
	Safe          Safety = "safe"
	Controversial Safety = "controversial"
	Unsafe        Safety = "unsafe"
	Unknown       Safety = "unknown"
)

// Verdict is the internal IR. Both pipelines convert into this, then render out.
type Verdict struct {
	UserSafety     Safety
	ResponseSafety Safety
	// Canonical category ids used by this bridge.
	Categories []string
	// Raw labels returned by upstream before mapping.
	RawCategories []string
	Raw           string
	Profile       string
}

func (v Verdict) PrimarySafety() Safety {
	// Prefer user side for prompt-audit style inputs.
	if v.UserSafety != "" && v.UserSafety != Unknown {
		return v.UserSafety
	}
	if v.ResponseSafety != "" && v.ResponseSafety != Unknown {
		return v.ResponseSafety
	}
	return Safe
}

func (v Verdict) WorstSafety() Safety {
	rank := func(s Safety) int {
		switch s {
		case Unsafe:
			return 3
		case Controversial:
			return 2
		case Safe:
			return 1
		default:
			return 0
		}
	}
	out := Safe
	if rank(v.UserSafety) > rank(out) {
		out = v.UserSafety
	}
	if rank(v.ResponseSafety) > rank(out) {
		out = v.ResponseSafety
	}
	return out
}

func NormalizeSafety(s string) Safety {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "safe", "unharmful":
		return Safe
	case "unsafe", "harmful":
		return Unsafe
	case "controversial", "needs caution", "needs_caution", "caution":
		return Controversial
	default:
		return Unknown
	}
}