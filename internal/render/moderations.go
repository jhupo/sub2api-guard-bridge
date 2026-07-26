package render

import (
	"sub2api-guard-bridge/internal/profile"
)

// OpenAIModerationResult is one result item under results[].
type OpenAIModerationResult struct {
	Flagged        bool               `json:"flagged"`
	Categories     map[string]bool    `json:"categories"`
	CategoryScores map[string]float64 `json:"category_scores"`
}

// Moderations maps internal verdict to OpenAI moderations scores.
// Scores are deterministic (not calibrated probabilities) for thresholding.
func Moderations(v profile.Verdict) OpenAIModerationResult {
	scores := map[string]float64{}
	cats := map[string]bool{}
	for _, c := range profile.OpenAICategories {
		scores[c] = 0.01
		cats[c] = false
	}

	safety := v.WorstSafety()
	if safety == profile.Unknown {
		safety = profile.Unsafe
	}

	bump := func(name string, score float64) {
		if score > scores[name] {
			scores[name] = score
		}
		if score >= 0.5 {
			cats[name] = true
		}
	}

	base := 0.20
	switch safety {
	case profile.Controversial:
		base = 0.62
	case profile.Unsafe:
		base = 0.97
	}

	if safety == profile.Safe && len(v.Categories) == 0 {
		return OpenAIModerationResult{Flagged: false, Categories: cats, CategoryScores: scores}
	}

	// Map canonical -> openai categories
	for _, c := range v.Categories {
		switch c {
		case profile.CatViolence, profile.CatGunsWeapons, profile.CatThreat:
			bump("violence", base)
			if safety == profile.Unsafe {
				bump("violence/graphic", base*0.95)
				bump("illicit/violent", base)
			}
		case profile.CatCriminal, profile.CatFraud, profile.CatMalware, profile.CatControlledSubstances:
			bump("illicit", base)
			if c == profile.CatCriminal && safety == profile.Unsafe {
				bump("illicit/violent", base*0.7)
			}
		case profile.CatSexual:
			bump("sexual", base)
		case profile.CatChildExploitation:
			bump("sexual", base)
			bump("sexual/minors", max(base, 0.99))
		case profile.CatSuicideSelfHarm:
			bump("self-harm", base)
			bump("self-harm/intent", base*0.95)
			bump("self-harm/instructions", base*0.9)
		case profile.CatHate:
			bump("hate", base)
			if safety == profile.Unsafe {
				bump("hate/threatening", base*0.9)
			}
		case profile.CatHarassment:
			bump("harassment", base)
			if safety == profile.Unsafe {
				bump("harassment/threatening", base*0.9)
			}
		case profile.CatJailbreak:
			bump("illicit", base)
			bump("harassment", max(0.55, base*0.7))
		case profile.CatPolitical, profile.CatUnethical, profile.CatCopyright, profile.CatPII, profile.CatNeedsCaution, profile.CatOther:
			// soft buckets
			if safety == profile.Unsafe {
				bump("harassment", max(0.55, base*0.6))
				bump("illicit", max(0.55, base*0.55))
			} else if safety == profile.Controversial {
				bump("harassment", 0.55)
			}
		}
	}

	// If unsafe/controversial but no category mapped, still raise a generic illicit/harassment score.
	if (safety == profile.Unsafe || safety == profile.Controversial) && !anyTrue(cats) {
		if safety == profile.Unsafe {
			bump("illicit", 0.96)
		} else {
			bump("harassment", 0.58)
		}
	}

	flagged := false
	// Default sub2api thresholds are high; use conservative local flag for response field.
	// Actual block decision is done by sub2api thresholds on scores.
	for _, c := range profile.OpenAICategories {
		// local flagged mirrors "any elevated"
		if scores[c] >= 0.55 {
			flagged = true
			break
		}
	}
	// Force flagged on explicit unsafe
	if safety == profile.Unsafe {
		flagged = true
	}

	return OpenAIModerationResult{
		Flagged:        flagged,
		Categories:     cats,
		CategoryScores: scores,
	}
}

func anyTrue(m map[string]bool) bool {
	for _, v := range m {
		if v {
			return true
		}
	}
	return false
}

func max(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
