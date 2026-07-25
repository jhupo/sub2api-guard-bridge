package profile

import (
	"fmt"
	"strings"
)

type Profile interface {
	Name() string
	BuildMessages(userText string) []map[string]string
	Parse(raw string) (Verdict, error)
}

func Get(name string) (Profile, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "safety_guard_v3":
		return SafetyGuardV3{}, nil
	case "content_safety_35":
		return ContentSafety35{}, nil
	case "auto":
		return AutoProfile{}, nil
	default:
		return nil, fmt.Errorf("unknown profile %q", name)
	}
}

// AutoProfile builds a generic prompt and tries parsers in order.
type AutoProfile struct{}

func (AutoProfile) Name() string { return "auto" }

func (AutoProfile) BuildMessages(userText string) []map[string]string {
	// Prefer safety-guard style instruction; parsers accept both JSON and lines.
	return SafetyGuardV3{}.BuildMessages(userText)
}

func (AutoProfile) Parse(raw string) (Verdict, error) {
	parsers := []Profile{SafetyGuardV3{}, ContentSafety35{}}
	var errs []string
	for _, p := range parsers {
		v, err := p.Parse(raw)
		if err == nil {
			v.Profile = "auto:" + p.Name()
			return v, nil
		}
		errs = append(errs, p.Name()+": "+err.Error())
	}
	return Verdict{}, fmt.Errorf("auto parse failed: %s", strings.Join(errs, "; "))
}