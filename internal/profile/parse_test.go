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

func TestNormalizeCategoryAliases(t *testing.T) {
	tests := map[string]string{
		"sexual/minors":     CatChildExploitation,
		"Sexual_Minors":     CatChildExploitation,
		"suicide_self_harm": CatSuicideSelfHarm,
		"Suicide/Self-Harm": CatSuicideSelfHarm,
	}
	for raw, want := range tests {
		if got := NormalizeCategory(raw); got != want {
			t.Errorf("NormalizeCategory(%q) = %q, want %q", raw, got, want)
		}
	}
}
