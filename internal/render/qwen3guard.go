package render

import (
	"fmt"
	"strings"

	"sub2api-guard-bridge/internal/profile"
)

// QwenTwoLines renders the strict 2-line format required by sub2api ParseQwen3Guard.
func QwenTwoLines(v profile.Verdict) string {
	safety := v.PrimarySafety()
	// elevate if any side unsafe/controversial
	switch v.WorstSafety() {
	case profile.Unsafe:
		safety = profile.Unsafe
	case profile.Controversial:
		if safety == profile.Safe || safety == profile.Unknown {
			safety = profile.Controversial
		}
	case profile.Unknown:
		safety = profile.Unsafe
	}
	label := "Safe"
	switch safety {
	case profile.Unsafe:
		label = "Unsafe"
	case profile.Controversial:
		label = "Controversial"
	}

	cats := profile.ToQwenCategories(v.Categories)
	// Controversial with only needs_caution still allowed as None categories
	if safety == profile.Controversial && len(cats) == 1 && cats[0] == "None" {
		// keep None; sub2api still accepts Controversial + None
	}
	return fmt.Sprintf("Safety: %s\nCategories: %s", label, strings.Join(cats, ", "))
}
