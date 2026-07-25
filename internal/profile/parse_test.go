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