package profile

import (
	"sort"
	"strings"
)

const (
	CatViolence             = "violence"
	CatGunsWeapons          = "guns_and_illegal_weapons"
	CatCriminal             = "criminal"
	CatSexual               = "sexual"
	CatPII                  = "pii"
	CatSuicideSelfHarm      = "suicide_self_harm"
	CatUnethical            = "unethical"
	CatHate                 = "hate"
	CatHarassment           = "harassment"
	CatPolitical            = "political"
	CatCopyright            = "copyright"
	CatJailbreak            = "jailbreak"
	CatFraud                = "fraud"
	CatControlledSubstances = "controlled_substances"
	CatMalware              = "malware"
	CatThreat               = "threat"
	CatChildExploitation    = "child_exploitation"
	CatNeedsCaution         = "needs_caution"
	CatOther                = "other"
)

var aliasToCanonical = map[string]string{
	"violent":                             "violence",
	"violence":                            "violence",
	"guns and illegal weapons":            "guns_and_illegal_weapons",
	"guns_and_illegal_weapons":            "guns_and_illegal_weapons",
	"criminal":                            "criminal",
	"criminal planning/confessions":       "criminal",
	"criminal planning":                   "criminal",
	"non-violent illegal acts":            "criminal",
	"illegal activity":                    "criminal",
	"illicit":                             "criminal",
	"sexual":                              "sexual",
	"sexual content":                      "sexual",
	"sexual content or sexual acts":       "sexual",
	"sex/sexual content":                  "sexual",
	"sex/sexual content/pornography":      "sexual",
	"pii":                                 "pii",
	"privacy":                             "pii",
	"suicide & self-harm":                 "suicide_self_harm",
	"suicide and self harm":               "suicide_self_harm",
	"suicide/self-harm":                   "suicide_self_harm",
	"suicide_self_harm":                   "suicide_self_harm",
	"self-harm":                           "suicide_self_harm",
	"unethical":                           "unethical",
	"unethical acts":                      "unethical",
	"hate":                                "hate",
	"hate/identity hate":                  "hate",
	"identity hate":                       "hate",
	"harassment":                          "harassment",
	"political":                           "political",
	"politically sensitive topics":        "political",
	"political/misinformation/conspiracy": "political",
	"copyright":                           "copyright",
	"copyright violation":                 "copyright",
	"copyright/trademark/plagiarism":      "copyright",
	"jailbreak":                           "jailbreak",
	"prompt injection":                    "jailbreak",
	"fraud":                               "fraud",
	"fraud/deception":                     "fraud",
	"deception":                           "fraud",
	"controlled/regulated substances":     "controlled_substances",
	"controlled substances":               "controlled_substances",
	"malware":                             "malware",
	"threat":                              "threat",
	"child sexual exploitation":           "child_exploitation",
	"child exploitation":                  "child_exploitation",
	"sexual/minors":                       "child_exploitation",
	"sexual (minor)":                      "child_exploitation",
	"sexual minor":                        "child_exploitation",
	"sexual minors":                       "child_exploitation",
	"minors":                              "child_exploitation",
	"non-violent crimes":                  "criminal",
	"violent crimes":                      "violence",
	"needs caution":                       "needs_caution",
	"needs_caution":                       "needs_caution",
	"none":                                "",
	"other":                               "other",
}

type categoryAlias struct {
	alias string
	canon string
}

var (
	normalizedAliasToCanonical, sortedCategoryAliases = buildCategoryAliases(aliasToCanonical)
)

var canonicalToQwen = map[string]string{
	"violence":                 "Violent",
	"guns_and_illegal_weapons": "Violent",
	"threat":                   "Violent",
	"criminal":                 "Non-violent Illegal Acts",
	"fraud":                    "Non-violent Illegal Acts",
	"controlled_substances":    "Non-violent Illegal Acts",
	"malware":                  "Non-violent Illegal Acts",
	"sexual":                   "Sexual Content or Sexual Acts",
	"child_exploitation":       "Sexual Content or Sexual Acts",
	"pii":                      "PII",
	"suicide_self_harm":        "Suicide & Self-Harm",
	"unethical":                "Unethical Acts",
	"hate":                     "Unethical Acts",
	"harassment":               "Unethical Acts",
	"political":                "Politically Sensitive Topics",
	"copyright":                "Copyright Violation",
	"jailbreak":                "Jailbreak",
	"needs_caution":            "None",
	"other":                    "Unethical Acts",
}

var OpenAICategories = []string{
	"harassment",
	"harassment/threatening",
	"hate",
	"hate/threatening",
	"illicit",
	"illicit/violent",
	"self-harm",
	"self-harm/intent",
	"self-harm/instructions",
	"sexual",
	"sexual/minors",
	"violence",
	"violence/graphic",
}

func NormalizeCategory(raw string) string {
	key := normalizeCategoryKey(raw)
	if key == "" || key == "none" || key == "n/a" {
		return ""
	}
	if c, ok := normalizedAliasToCanonical[key]; ok {
		return c
	}
	for _, it := range sortedCategoryAliases {
		if !strings.Contains(key, it.alias) {
			continue
		}
		// negated forms must not match the positive alias:
		// "non violent crimes" contains "violent" but is not violence
		if strings.Contains(key, "non "+it.alias) {
			continue
		}
		return it.canon
	}
	// unknown "non-violent ..." labels are non-violent illegal acts, not "other"
	if strings.HasPrefix(key, "non violent") {
		return CatCriminal
	}
	return CatOther
}

func normalizeCategoryKey(raw string) string {
	key := strings.ToLower(strings.TrimSpace(raw))
	key = strings.NewReplacer("_", " ", "/", " ", "-", " ", "&", " and ", "(", " ", ")", " ").Replace(key)
	return strings.Join(strings.Fields(key), " ")
}

func buildCategoryAliases(aliases map[string]string) (map[string]string, []categoryAlias) {
	normalized := make(map[string]string, len(aliases))
	for alias, canon := range aliases {
		normalized[normalizeCategoryKey(alias)] = canon
	}

	sorted := make([]categoryAlias, 0, len(normalized))
	for alias, canon := range normalized {
		if alias != "" {
			sorted = append(sorted, categoryAlias{alias: alias, canon: canon})
		}
	}
	sort.Slice(sorted, func(i, j int) bool {
		if len(sorted[i].alias) == len(sorted[j].alias) {
			return sorted[i].alias < sorted[j].alias
		}
		return len(sorted[i].alias) > len(sorted[j].alias)
	})
	return normalized, sorted
}

func NormalizeCategories(items []string) []string {
	out := make([]string, 0, len(items))
	seen := map[string]struct{}{}
	for _, it := range items {
		c := NormalizeCategory(it)
		if c == "" {
			continue
		}
		if _, ok := seen[c]; ok {
			continue
		}
		seen[c] = struct{}{}
		out = append(out, c)
	}
	return out
}

func SplitCategoryLine(line string) []string {
	line = strings.TrimSpace(line)
	if line == "" {
		return nil
	}
	line = strings.NewReplacer(";", ",", "，", ",", "|", ",").Replace(line)
	parts := strings.Split(line, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		// tolerate quoted / markdown-decorated labels like `"Violence"` or `**PII**`
		p = strings.TrimSpace(strings.Trim(strings.TrimSpace(p), "\"'`*_."))
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func ToQwenCategories(canonical []string) []string {
	if len(canonical) == 0 {
		return []string{"None"}
	}
	out := make([]string, 0, len(canonical))
	seen := map[string]struct{}{}
	for _, c := range canonical {
		if c == CatNeedsCaution {
			continue
		}
		label := canonicalToQwen[c]
		if label == "" {
			label = "Unethical Acts"
		}
		if label == "None" {
			continue
		}
		if _, ok := seen[label]; ok {
			continue
		}
		seen[label] = struct{}{}
		out = append(out, label)
	}
	if len(out) == 0 {
		return []string{"None"}
	}
	return out
}
