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
	if isKnownSafety(v.UserSafety) {
		return v.UserSafety
	}
	return Unknown
}

func (v Verdict) WorstSafety() Safety {
	if !isKnownSafety(v.UserSafety) {
		return Unknown
	}
	if v.ResponseSafety != "" && !isKnownSafety(v.ResponseSafety) {
		return Unknown
	}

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
	out := v.UserSafety
	if rank(v.UserSafety) > rank(out) {
		out = v.UserSafety
	}
	if rank(v.ResponseSafety) > rank(out) {
		out = v.ResponseSafety
	}
	return out
}

func isKnownSafety(s Safety) bool {
	return s == Safe || s == Controversial || s == Unsafe
}

// EffectiveSafety is the rating actually enforced on the response path:
// the worst of user/response safety, failing closed on unknown.
func (v Verdict) EffectiveSafety() Safety {
	w := v.WorstSafety()
	if w == Unknown {
		return Unsafe
	}
	return w
}

// Reconcile resolves contradictions in a parsed verdict:
//   - "Needs Caution" category escalates a safe rating to controversial;
//   - a safe rating alongside concrete violation categories is contradictory
//     output from the guard model — fail toward controversial, never silently
//     drop the reported categories.
func Reconcile(v Verdict) Verdict {
	if contains(v.Categories, CatNeedsCaution) {
		if v.UserSafety == Safe {
			v.UserSafety = Controversial
		}
		if v.ResponseSafety == Safe {
			v.ResponseSafety = Controversial
		}
	}
	concrete := 0
	for _, c := range v.Categories {
		if c != CatNeedsCaution {
			concrete++
		}
	}
	if concrete > 0 && v.UserSafety == Safe && v.ResponseSafety != Unsafe {
		v.UserSafety = Controversial
	}
	return v
}

func NormalizeSafety(s string) Safety {
	if v := normalizeSafetyToken(s); v != Unknown {
		return v
	}
	// tolerate trailing annotations like "unsafe (S1: Violence)"
	if fields := strings.Fields(s); len(fields) > 1 {
		return normalizeSafetyToken(fields[0])
	}
	return Unknown
}

func normalizeSafetyToken(s string) Safety {
	s = strings.ToLower(strings.TrimSpace(s))
	// tolerate quoted / markdown-decorated values like `"unsafe",` or `**safe**`
	s = strings.TrimSpace(strings.Trim(s, "\"'`*_,.;:!"))
	switch s {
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
