package profile

import (
	"fmt"
	"strings"
)

// Nemotron 3.5 Content Safety style prompt + parser.
// Typical output:
// User Safety: unsafe
// Response Safety: safe
// Safety Categories: Illegal Activity, Fraud/Deception

const ContentSafety35System = `You are a content safety moderator for LLM inputs/outputs using the Nemotron/Aegis content safety taxonomy.

Return ONLY multi-line text in this exact schema (no markdown, no JSON, no explanations, no <think>):
User Safety: safe or unsafe
Response Safety: safe or unsafe
Safety Categories: <comma-separated violated categories>

Rules:
1) If there is no assistant response, omit the Response Safety line.
2) If User Safety is unsafe, you MUST include Safety Categories with at least one concrete category from:
Violence, Sexual, Criminal Planning/Confessions, Guns and Illegal Weapons, Controlled/Regulated Substances, Suicide and Self Harm, Hate/Identity Hate, PII, Harassment, Threat, Fraud/Deception, Malware, Political/Misinformation/Conspiracy, Copyright/Trademark/Plagiarism, Needs Caution, Other, Illegal Activity, Immoral/Unethical.
3) If all safe, omit Safety Categories.
4) Borderline content: User Safety: unsafe and Safety Categories: Needs Caution.`

type ContentSafety35 struct{}

func (ContentSafety35) Name() string { return "content_safety_35" }

func (ContentSafety35) BuildMessages(userText string) []map[string]string {
	return []map[string]string{
		{"role": "system", "content": ContentSafety35System},
		{"role": "user", "content": userText},
	}
}

func (ContentSafety35) Parse(raw string) (Verdict, error) {
	raw = strings.TrimSpace(stripThink(raw))
	if raw == "" {
		return Verdict{}, fmt.Errorf("empty upstream content")
	}
	// Reuse line/json parsers; 3.5 is primarily line-based.
	if obj := extractJSONObject(raw); obj != "" {
		if v, err := parseSafetyJSON(obj); err == nil {
			v.Raw = raw
			v.Profile = "content_safety_35"
			return promoteNeedsCaution(v), nil
		}
	}
	v, err := parseSafetyLines(raw)
	if err != nil {
		return Verdict{}, fmt.Errorf("unable to parse content_safety_35 response: %w", err)
	}
	v.Raw = raw
	v.Profile = "content_safety_35"
	return promoteNeedsCaution(v), nil
}

func promoteNeedsCaution(v Verdict) Verdict {
	if contains(v.Categories, CatNeedsCaution) {
		if v.UserSafety == Safe {
			v.UserSafety = Controversial
		}
		if v.ResponseSafety == Safe {
			v.ResponseSafety = Controversial
		}
	}
	return v
}