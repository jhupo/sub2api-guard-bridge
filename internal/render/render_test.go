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
	r := Moderations(v)
	if !r.Flagged {
		t.Fatal("expected flagged")
	}
	if r.CategoryScores["violence"] < 0.9 {
		t.Fatalf("violence score=%v", r.CategoryScores["violence"])
	}
	for _, c := range profile.OpenAICategories {
		if _, ok := r.CategoryScores[c]; !ok {
			t.Fatalf("missing score key %s", c)
		}
	}
}