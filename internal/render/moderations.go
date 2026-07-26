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

// ScoreBands is the operator-configurable mapping from the three-level verdict
// to a category_scores magnitude. See Moderations for why this is a mapping and
// not a model confidence.
type ScoreBands struct {
	Unsafe        float64
	Controversial float64
	Safe          float64
}

// DefaultScoreBands is the threshold-agnostic default: an unsafe verdict clears
// any threshold below 1.0, controversial sits below sub2api's defaults (0.65)
// but is catchable if an operator lowers a threshold, and safe is ~0.
var DefaultScoreBands = ScoreBands{Unsafe: 1.0, Controversial: 0.5, Safe: 0.0}

// Moderations maps the internal (categorical) verdict onto OpenAI-style
// category_scores using the configured bands.
//
// The upstream NVIDIA guard models are generative classifiers: they return a
// categorical verdict (safe / controversial / unsafe + violated categories),
// never per-category probabilities. But the consumer (sub2api content
// moderation) only reads category_scores and applies ITS OWN thresholds. So the
// numbers here are not model confidences — they are a faithful encoding of the
// three-level verdict into the numeric channel sub2api reads, at operator-chosen
// magnitudes. sub2api remains the sole judge; we only make sure the verdict
// reaches its numeric gate instead of being silently diluted below it.
func Moderations(v profile.Verdict, bands ScoreBands) OpenAIModerationResult {
	floor := bands.Safe
	scores := map[string]float64{}
	cats := map[string]bool{}
	for _, c := range profile.OpenAICategories {
		scores[c] = floor
		cats[c] = false
	}

	safety := v.WorstSafety()
	if safety == profile.Unknown {
		safety = profile.Unsafe // fail closed
	}

	// `base` is the primary-category magnitude for this verdict level; secondary
	// categories are proportional fractions of it. `cats[name]` (our own
	// informational bool) trips at the midpoint between safe and unsafe.
	catThreshold := (bands.Safe + bands.Unsafe) / 2
	bump := func(name string, score float64) {
		if score > scores[name] {
			scores[name] = score
		}
		if score >= catThreshold {
			cats[name] = true
		}
	}

	base := bands.Safe
	switch safety {
	case profile.Controversial:
		base = bands.Controversial
	case profile.Unsafe:
		base = bands.Unsafe
	}

	if safety == profile.Safe && len(v.Categories) == 0 {
		return OpenAIModerationResult{Flagged: false, Categories: cats, CategoryScores: scores}
	}

	// Map canonical -> openai categories.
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
			// child exploitation is max-severity regardless of the label nuance
			bump("sexual/minors", bands.Unsafe)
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
			bump("harassment", base*0.7)
		case profile.CatPolitical, profile.CatUnethical, profile.CatCopyright, profile.CatPII, profile.CatNeedsCaution, profile.CatOther:
			// Soft buckets: these guard categories have no clean OpenAI-category
			// equivalent. Route them through `illicit` (the least-wrong catch-all
			// for "block this") at full base so an unsafe verdict still reaches a
			// downstream gate; controversial stays advisory at its band.
			bump("illicit", base)
			bump("harassment", base*0.6)
		}
	}

	// If unsafe/controversial but nothing mapped, still raise a generic score.
	if (safety == profile.Unsafe || safety == profile.Controversial) && !anyTrue(cats) {
		bump("illicit", base)
	}

	// Our own `flagged` field is informational (sub2api ignores it and recomputes
	// from scores vs its thresholds); make it mean "the guard did not rate this
	// safe", consistent with the chat path.
	flagged := safety == profile.Unsafe || safety == profile.Controversial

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
