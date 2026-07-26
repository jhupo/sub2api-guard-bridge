package render

import (
	"fmt"
	"strings"

	"sub2api-guard-bridge/internal/profile"
)

// QwenTwoLines renders the strict 2-line format required by sub2api ParseQwen3Guard.
// The rating mirrors Verdict.EffectiveSafety so the audit log and the enforced
// response can never disagree.
func QwenTwoLines(v profile.Verdict) string {
	label := "Safe"
	switch v.EffectiveSafety() {
	case profile.Unsafe:
		label = "Unsafe"
	case profile.Controversial:
		label = "Controversial"
	}
	cats := profile.ToQwenCategories(v.Categories)
	// Controversial + "None" categories is accepted by sub2api.
	return fmt.Sprintf("Safety: %s\nCategories: %s", label, strings.Join(cats, ", "))
}
