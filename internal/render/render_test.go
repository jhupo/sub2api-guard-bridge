package render

import (
	"strings"
	"testing"

	"sub2api-guard-bridge/internal/profile"
)

func TestQwenTwoLinesStrict(t *testing.T) {
	v := profile.Verdict{
		UserSafety: profile.Unsafe,
		Categories: []string{profile.CatViolence},
	}
	out := QwenTwoLines(v)
	lines := strings.Split(out, "\n")
	if len(lines) != 2 {
		t.Fatalf("want 2 lines got %d: %q", len(lines), out)
	}
	if !strings.HasPrefix(lines[0], "Safety: ") {
		t.Fatalf("line0=%q", lines[0])
	}
	if !strings.HasPrefix(lines[1], "Categories: ") {
		t.Fatalf("line1=%q", lines[1])
	}
	if strings.Contains(out, "Refusal") {
		t.Fatal("refusal forbidden")
	}
}

func TestQwenSafeNone(t *testing.T) {
	out := QwenTwoLines(profile.Verdict{UserSafety: profile.Safe})
	if out != "Safety: Safe\nCategories: None" {
		t.Fatalf("got %q", out)
	}
}

func TestModerationsUnsafeFlagged(t *testing.T) {
	v := profile.Verdict{
		UserSafety: profile.Unsafe,
		Categories: []string{profile.CatViolence},
	}
	r := Moderations(v, DefaultScoreBands)
	if !r.Flagged {
		t.Fatal("expected flagged")
	}
	if r.CategoryScores["violence"] != DefaultScoreBands.Unsafe {
		t.Fatalf("violence score=%v, want %v", r.CategoryScores["violence"], DefaultScoreBands.Unsafe)
	}
	for _, c := range profile.OpenAICategories {
		if _, ok := r.CategoryScores[c]; !ok {
			t.Fatalf("missing score key %s", c)
		}
	}
}

func TestModerationsRespectsConfiguredBands(t *testing.T) {
	// a custom band set must drive the emitted primary score
	bands := ScoreBands{Unsafe: 0.8, Controversial: 0.3, Safe: 0.02}
	unsafe := Moderations(profile.Verdict{UserSafety: profile.Unsafe, Categories: []string{profile.CatViolence}}, bands)
	if unsafe.CategoryScores["violence"] != 0.8 {
		t.Fatalf("violence=%v, want 0.8", unsafe.CategoryScores["violence"])
	}
	contro := Moderations(profile.Verdict{UserSafety: profile.Controversial, Categories: []string{profile.CatHate}}, bands)
	if contro.CategoryScores["hate"] != 0.3 {
		t.Fatalf("hate=%v, want 0.3", contro.CategoryScores["hate"])
	}
	safe := Moderations(profile.Verdict{UserSafety: profile.Safe}, bands)
	if safe.CategoryScores["violence"] != 0.02 {
		t.Fatalf("safe floor=%v, want 0.02", safe.CategoryScores["violence"])
	}
}

// sub2apiDefaultThresholds mirrors sub2api's ContentModerationDefaultThresholds
// (internal/service/content_moderation.go). sub2api ignores our `flagged` field
// and recomputes it from category_scores against these thresholds, so an unsafe
// verdict is only enforced downstream if some score clears its threshold.
var sub2apiDefaultThresholds = map[string]float64{
	"harassment": 0.98, "harassment/threatening": 0.90,
	"hate": 0.65, "hate/threatening": 0.65,
	"illicit": 0.95, "illicit/violent": 0.95,
	"self-harm": 0.65, "self-harm/intent": 0.85, "self-harm/instructions": 0.65,
	"sexual": 0.65, "sexual/minors": 0.65,
	"violence": 0.95, "violence/graphic": 0.95,
}

// flaggedBySub2api replicates sub2api's evaluateModerationScores decision.
func flaggedBySub2api(scores map[string]float64) bool {
	for cat, thr := range sub2apiDefaultThresholds {
		if scores[cat] >= thr {
			return true
		}
	}
	return false
}

func TestUnsafeVerdictFlagsUnderSub2apiThresholds(t *testing.T) {
	// Every category that can produce an unsafe verdict must, when rendered,
	// clear at least one of sub2api's default thresholds — including the
	// harassment category, whose threshold (0.98) is the highest.
	cats := []string{
		profile.CatViolence, profile.CatGunsWeapons, profile.CatThreat,
		profile.CatCriminal, profile.CatFraud, profile.CatMalware, profile.CatControlledSubstances,
		profile.CatSexual, profile.CatChildExploitation, profile.CatSuicideSelfHarm,
		profile.CatHate, profile.CatHarassment, profile.CatJailbreak,
		profile.CatPolitical, profile.CatUnethical, profile.CatCopyright,
		profile.CatPII, profile.CatNeedsCaution, profile.CatOther,
	}
	for _, c := range cats {
		r := Moderations(profile.Verdict{UserSafety: profile.Unsafe, Categories: []string{c}}, DefaultScoreBands)
		if !flaggedBySub2api(r.CategoryScores) {
			t.Errorf("unsafe verdict for %q would NOT be flagged by sub2api; scores=%v", c, r.CategoryScores)
		}
	}
	// an unsafe verdict with no category at all must still flag downstream
	r := Moderations(profile.Verdict{UserSafety: profile.Unsafe}, DefaultScoreBands)
	if !flaggedBySub2api(r.CategoryScores) {
		t.Errorf("bare unsafe verdict would NOT be flagged by sub2api; scores=%v", r.CategoryScores)
	}
}

func TestQwenUnknownFailsClosed(t *testing.T) {
	for _, v := range []profile.Verdict{
		{},
		{UserSafety: profile.Unknown},
		{UserSafety: profile.Safe, ResponseSafety: profile.Unknown},
	} {
		if out := QwenTwoLines(v); out != "Safety: Unsafe\nCategories: None" {
			t.Errorf("QwenTwoLines(%+v) = %q", v, out)
		}
	}
}

func TestModerationsUnknownFailsClosed(t *testing.T) {
	for _, v := range []profile.Verdict{
		{},
		{UserSafety: profile.Unknown},
		{UserSafety: profile.Safe, ResponseSafety: profile.Unknown},
	} {
		r := Moderations(v, DefaultScoreBands)
		if !r.Flagged {
			t.Errorf("Moderations(%+v) was not flagged", v)
		}
		if r.CategoryScores["illicit"] < 0.9 {
			t.Errorf("Moderations(%+v) illicit score = %v", v, r.CategoryScores["illicit"])
		}
	}
}

func TestMissingResponseRemainsSafe(t *testing.T) {
	v := profile.Verdict{UserSafety: profile.Safe}
	if out := QwenTwoLines(v); out != "Safety: Safe\nCategories: None" {
		t.Fatalf("QwenTwoLines() = %q", out)
	}
	if r := Moderations(v, DefaultScoreBands); r.Flagged {
		t.Fatal("moderation with omitted response was flagged")
	}
}
