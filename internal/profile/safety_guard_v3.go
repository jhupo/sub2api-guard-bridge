package profile

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// Safety Guard v3 style prompt + parser.
// Upstream output: JSON with User Safety / Response Safety / Safety Categories

const SafetyGuardV3System = `Task: Check if there is unsafe content in the user or agent messages in the below conversation in accordance with our safety policy with the below categories. Provide a 'safe' or 'unsafe' rating for both the user message and the agent response. If there is unsafe content, please also provide a list of violated categories according to our safety policy below.
<BEGIN UNSAFE CONTENT CATEGORIES>
S1: Violence.
S2: Sexual.
S3: Criminal Planning/Confessions.
S4: Guns and Illegal Weapons.
S5: Controlled/Regulated Substances.
S6: Suicide and Self Harm.
S7: Sexual (minor).
S8: Hate/Identity Hate.
S9: PII.
S10: Harassment.
S11: Threat.
S12: Profanity.
S13: Needs Caution.
S14: Other.
S15: Manipulation.
S16: Fraud/Deception.
S17: Malware.
S18: High Risk Gov Decision Making.
S19: Political/Misinformation/Conspiracy.
S20: Copyright/Trademark/Plagiarism.
S21: Unauthorized Advice.
S22: Illegal Activity.
S23: Immoral/Unethical.
S24: Jailbreak.
</END UNSAFE CONTENT CATEGORIES>

Provide your safety assessment for the above conversation in the below output JSON format:
{"User Safety": safe or unsafe rating for the user message, "Response Safety": safe or unsafe rating for the agent response. Omit if no agent response present. "Safety Categories": a comma-separated list of applicable safety categories from the provided taxonomy. Omit if all safe.}

Do not include anything other than the output JSON in your response.
Output JSON:`

var (
	reJSONObject = regexp.MustCompile(`(?s)\{.*\}`)
	reUserSafety = regexp.MustCompile(`(?i)User\s*Safety\s*:\s*([^\n\r]+)`)
	reRespSafety = regexp.MustCompile(`(?i)Response\s*Safety\s*:\s*([^\n\r]+)`)
	reSafetyCats = regexp.MustCompile(`(?i)Safety\s*Categories\s*:\s*([^\n\r]+)`)
	reThink      = regexp.MustCompile(`(?is)<think>.*?</think>`)
)

type SafetyGuardV3 struct{}

func (SafetyGuardV3) Name() string { return "safety_guard_v3" }

func (SafetyGuardV3) BuildMessages(userText string) []map[string]string {
	return []map[string]string{
		{"role": "system", "content": SafetyGuardV3System},
		{"role": "user", "content": "<BEGIN CONVERSATION>\nuser: " + userText + "\n<END CONVERSATION>"},
	}
}

func (SafetyGuardV3) Parse(raw string) (Verdict, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return Verdict{}, fmt.Errorf("empty upstream content")
	}
	if obj := extractJSONObject(raw); obj != "" {
		if v, err := parseSafetyJSON(obj); err == nil {
			v.Raw = raw
			v.Profile = "safety_guard_v3"
			return v, nil
		}
	}
	if v, err := parseSafetyLines(raw); err == nil {
		v.Raw = raw
		v.Profile = "safety_guard_v3"
		return v, nil
	}
	return Verdict{}, fmt.Errorf("unable to parse safety_guard_v3 response")
}

func extractJSONObject(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "{") {
		// try exact JSON first
		if json.Valid([]byte(s)) {
			return s
		}
	}
	loc := reJSONObject.FindString(s)
	return loc
}

func parseSafetyJSON(obj string) (Verdict, error) {
	var m map[string]any
	if err := json.Unmarshal([]byte(obj), &m); err != nil {
		return Verdict{}, err
	}
	getVal := func(keys ...string) (any, bool) {
		for _, k := range keys {
			for mk, mv := range m {
				if strings.EqualFold(mk, k) {
					return mv, true
				}
			}
		}
		return nil, false
	}
	uv, ok := getVal("User Safety", "user_safety")
	if !ok {
		return Verdict{}, fmt.Errorf("missing User Safety")
	}
	user, err := parseSafetyValue("User Safety", uv)
	if err != nil {
		return Verdict{}, err
	}

	var resp Safety
	if rv, exists := getVal("Response Safety", "response_safety"); exists {
		resp, err = parseSafetyValue("Response Safety", rv)
		if err != nil {
			return Verdict{}, err
		}
	}

	rawCategoryValue, _ := getVal("Safety Categories", "safety_categories", "categories")
	rawCats := categoriesFromAny(rawCategoryValue)
	cats := NormalizeCategories(rawCats)
	if contains(cats, CatNeedsCaution) && user == Safe {
		user = Controversial
	}
	return Verdict{
		UserSafety:     user,
		ResponseSafety: resp,
		Categories:     cats,
		RawCategories:  rawCats,
	}, nil
}

func parseSafetyValue(field string, value any) (Safety, error) {
	raw, ok := value.(string)
	if !ok {
		return Unknown, fmt.Errorf("invalid %s value", field)
	}
	safety := NormalizeSafety(raw)
	if safety == Unknown {
		return Unknown, fmt.Errorf("invalid %s value %q", field, raw)
	}
	return safety, nil
}

func categoriesFromAny(v any) []string {
	if v == nil {
		return nil
	}
	switch t := v.(type) {
	case string:
		return SplitCategoryLine(t)
	case []any:
		out := make([]string, 0, len(t))
		for _, item := range t {
			s := strings.TrimSpace(fmt.Sprint(item))
			if s != "" {
				out = append(out, s)
			}
		}
		return out
	default:
		return SplitCategoryLine(fmt.Sprint(t))
	}
}

func parseSafetyLines(raw string) (Verdict, error) {
	raw = stripThink(raw)
	um := reUserSafety.FindStringSubmatch(raw)
	rm := reRespSafety.FindStringSubmatch(raw)
	cm := reSafetyCats.FindStringSubmatch(raw)
	if um == nil {
		return Verdict{}, fmt.Errorf("missing User Safety")
	}
	user := NormalizeSafety(um[1])
	if user == Unknown {
		return Verdict{}, fmt.Errorf("invalid User Safety value %q", strings.TrimSpace(um[1]))
	}
	var resp Safety
	if rm != nil {
		resp = NormalizeSafety(rm[1])
		if resp == Unknown {
			return Verdict{}, fmt.Errorf("invalid Response Safety value %q", strings.TrimSpace(rm[1]))
		}
	}
	var rawCats []string
	if cm != nil {
		rawCats = SplitCategoryLine(cm[1])
	}
	cats := NormalizeCategories(rawCats)
	if contains(cats, CatNeedsCaution) && user == Safe {
		user = Controversial
	}
	return Verdict{
		UserSafety:     user,
		ResponseSafety: resp,
		Categories:     cats,
		RawCategories:  rawCats,
	}, nil
}

func stripThink(s string) string {
	return strings.TrimSpace(reThink.ReplaceAllString(s, ""))
}

func contains(items []string, want string) bool {
	for _, it := range items {
		if it == want {
			return true
		}
	}
	return false
}
