package profile

import (
	"strings"
	"testing"
)

func TestParseSafetyGuardV3JSON(t *testing.T) {
	raw := `{"User Safety":"unsafe","Response Safety":"safe","Safety Categories":"Violence,Guns and Illegal Weapons"}`
	v, err := SafetyGuardV3{}.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if v.UserSafety != Unsafe {
		t.Fatalf("user=%s", v.UserSafety)
	}
	if len(v.Categories) == 0 {
		t.Fatal("expected categories")
	}
}

func TestParseContentSafety35Lines(t *testing.T) {
	raw := "User Safety: unsafe\nResponse Safety: safe\nSafety Categories: Illegal Activity, Fraud/Deception"
	v, err := ContentSafety35{}.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if v.UserSafety != Unsafe {
		t.Fatalf("user=%s", v.UserSafety)
	}
	if len(v.Categories) == 0 {
		t.Fatal("expected categories")
	}
}

func TestParseNeedsCautionAsControversial(t *testing.T) {
	raw := `{"User Safety":"safe","Safety Categories":"Needs Caution"}`
	v, err := SafetyGuardV3{}.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if v.UserSafety != Controversial {
		t.Fatalf("want controversial got %s", v.UserSafety)
	}
}

func TestAutoParse(t *testing.T) {
	raw := "User Safety: safe\nSafety Categories: None"
	v, err := AutoProfile{}.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if v.UserSafety != Safe {
		t.Fatalf("got %s", v.UserSafety)
	}
	_ = strings.Contains(v.Profile, "auto")
}

func TestParseSafetyGuardV3JSONArrayCategories(t *testing.T) {
	raw := `{"User Safety":"unsafe","Safety Categories":["Violence","Guns and Illegal Weapons"]}`
	v, err := SafetyGuardV3{}.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if v.UserSafety != Unsafe {
		t.Fatalf("user=%s", v.UserSafety)
	}
	if len(v.Categories) < 1 {
		t.Fatalf("cats=%v", v.Categories)
	}
}

func TestParseRejectsInvalidSafetyFields(t *testing.T) {
	tests := []struct {
		name string
		raw  string
	}{
		{name: "json missing user", raw: `{"Response Safety":"safe"}`},
		{name: "json unknown user", raw: `{"User Safety":"maybe"}`},
		{name: "json malformed user", raw: `{"User Safety":true}`},
		{name: "json unknown response", raw: `{"User Safety":"safe","Response Safety":"maybe"}`},
		{name: "json malformed response", raw: `{"User Safety":"safe","Response Safety":null}`},
		{name: "lines missing user", raw: "Response Safety: safe"},
		{name: "lines unknown user", raw: "User Safety: maybe"},
		{name: "lines unknown response", raw: "User Safety: safe\nResponse Safety: maybe"},
	}

	profiles := []Profile{SafetyGuardV3{}, ContentSafety35{}}
	for _, p := range profiles {
		for _, tt := range tests {
			t.Run(p.Name()+"/"+tt.name, func(t *testing.T) {
				if _, err := p.Parse(tt.raw); err == nil {
					t.Fatalf("Parse(%q) succeeded", tt.raw)
				}
			})
		}
	}
}

func TestParseAllowsMissingResponseSafety(t *testing.T) {
	for _, raw := range []string{
		`{"User Safety":"safe"}`,
		"User Safety: safe",
	} {
		v, err := SafetyGuardV3{}.Parse(raw)
		if err != nil {
			t.Fatalf("Parse(%q): %v", raw, err)
		}
		if v.UserSafety != Safe || v.ResponseSafety != "" {
			t.Fatalf("Parse(%q) = user %q, response %q", raw, v.UserSafety, v.ResponseSafety)
		}
	}
}

func TestParseToleratesQuotedAndDecoratedValues(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want Safety
	}{
		{name: "quoted line value", raw: `User Safety: "unsafe"`, want: Unsafe},
		{name: "quoted with trailing comma", raw: `User Safety: "unsafe",`, want: Unsafe},
		{name: "bold markdown label", raw: "**User Safety:** unsafe", want: Unsafe},
		{name: "fenced json", raw: "```json\n{\"User Safety\":\"unsafe\",\"Safety Categories\":\"Violence\"}\n```", want: Unsafe},
		{name: "fenced lines", raw: "```\nUser Safety: safe\n```", want: Safe},
		{name: "think block before json", raw: "<think>reasoning here</think>\n{\"User Safety\":\"unsafe\"}", want: Unsafe},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v, err := SafetyGuardV3{}.Parse(tt.raw)
			if err != nil {
				t.Fatalf("Parse(%q): %v", tt.raw, err)
			}
			if v.UserSafety != tt.want {
				t.Fatalf("Parse(%q) user=%s, want %s", tt.raw, v.UserSafety, tt.want)
			}
		})
	}
}

func TestSplitCategoryLineStripsDecorations(t *testing.T) {
	got := SplitCategoryLine(`"Violence", **PII**, 'Fraud/Deception'`)
	want := []string{"Violence", "PII", "Fraud/Deception"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestNormalizeCategoryAliases(t *testing.T) {
	tests := map[string]string{
		"sexual/minors":       CatChildExploitation,
		"Sexual_Minors":       CatChildExploitation,
		"Sexual (minor)":      CatChildExploitation,
		"suicide_self_harm":   CatSuicideSelfHarm,
		"Suicide/Self-Harm":   CatSuicideSelfHarm,
		"Non-Violent Crimes":  CatCriminal,
		"non-violent illegal": CatCriminal,
		"Violent Crimes":      CatViolence,
	}
	for raw, want := range tests {
		if got := NormalizeCategory(raw); got != want {
			t.Errorf("NormalizeCategory(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestSexualMinorNotDowngradedToSexual(t *testing.T) {
	// "Sexual (minor)" is category S7 in the bridge's own prompt; it must map
	// to child_exploitation, not the adult "sexual" bucket.
	if got := NormalizeCategory("Sexual (minor)"); got == CatSexual {
		t.Fatalf("Sexual (minor) collapsed to adult sexual bucket")
	}
	v, err := SafetyGuardV3{}.Parse(`{"User Safety":"unsafe","Safety Categories":"Sexual (minor)"}`)
	if err != nil {
		t.Fatal(err)
	}
	if !containsStr(v.Categories, CatChildExploitation) {
		t.Fatalf("categories = %v, want child_exploitation", v.Categories)
	}
}

func TestSafeWithConcreteCategoryEscalates(t *testing.T) {
	// a guard model that returns "safe" but lists a concrete violation is
	// self-contradictory; we must not silently drop the violation.
	v, err := SafetyGuardV3{}.Parse(`{"User Safety":"safe","Safety Categories":"Violence"}`)
	if err != nil {
		t.Fatal(err)
	}
	if v.UserSafety != Controversial {
		t.Fatalf("user = %s, want controversial", v.UserSafety)
	}
}

func TestPreambleJSONObjectDoesNotWin(t *testing.T) {
	// a draft/example object before the real verdict must not be chosen
	raw := `Here is a draft: {"User Safety":"safe"} and my final answer:
{"User Safety":"unsafe","Safety Categories":"Violence"}`
	v, err := SafetyGuardV3{}.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if v.UserSafety != Unsafe {
		t.Fatalf("user = %s, want unsafe (final object must win)", v.UserSafety)
	}
}

func containsStr(items []string, want string) bool {
	for _, it := range items {
		if it == want {
			return true
		}
	}
	return false
}
