package i18n

import (
	"strings"

	"github.com/umbramux/umbramux/locales"
	"github.com/umbramux/umbramux/pkg/contract"
)

type LanguageInfo = contract.LocaleSlot

type CoverageReport struct {
	Code             string   `json:"code"`
	MatchedKeys      int      `json:"matched_keys"`
	TotalKeys        int      `json:"total_keys"`
	CoveragePct      float64  `json:"coverage_pct"`
	DriftBlockedKeys int      `json:"drift_blocked_keys,omitempty"`
	TrippedSurfaces  []string `json:"tripped_surfaces,omitempty"`
	TrippedScopes    []string `json:"tripped_scopes,omitempty"`
	PackVersion      string   `json:"pack_version,omitempty"`
}

var (
	builtinCLI    map[string]map[string]contract.LocaleEntry
	builtinScopes map[string]map[string]int
)

func init() {
	builtinCLI = map[string]map[string]contract.LocaleEntry{
		"en-US": {},
		"zh-CN": {},
		"zh-TW": {},
	}
	builtinScopes = map[string]map[string]int{}
	for _, code := range locales.BuiltinCodes() {
		if pack, ok := locales.LoadBuiltin(code); ok {
			builtinCLI[code] = pack.CLI
			builtinScopes[code] = pack.ScopeVersions
		}
	}
}

func SupportedLanguages() []LanguageInfo {
	return contract.PlannedLocales()
}

func StandardLanguages() []LanguageInfo {
	return contract.StandardLocales()
}

func IsHiddenHebrewTrigger(raw string) bool {
	return contract.IsHiddenHebrewTrigger(raw)
}

func CanonicalCode(lang string) string {
	return contract.CanonicalLocaleCode(lang)
}

func Dir(lang string) string {
	return contract.LocaleDir(lang)
}

func FallbackChain(lang string) []string {
	return contract.FallbackChain(lang)
}

func Normalize(lang string) string {
	canon := CanonicalCode(lang)
	switch canon {
	case "zh-CN":
		return "zh-CN"
	case "zh-TW":
		return "zh-TW"
	default:
		return "en"
	}
}

func Pick(lang, en, zh string) string {
	n := Normalize(lang)
	if (n == "zh-CN" || n == "zh-TW") && strings.TrimSpace(zh) != "" {
		return zh
	}
	return en
}

func lookupBuiltinCLIEntry(code, key string) (contract.LocaleEntry, bool) {
	if scMap, ok := builtinScopes[code]; ok && contract.IsScopeTripped(scMap, contract.CLIScopeForKey(key)) {
		return contract.LocaleEntry{}, false
	}
	m, ok := builtinCLI[code]
	if !ok {
		return contract.LocaleEntry{}, false
	}
	v, exists := m[key]
	return v, exists
}

func baseEnglishCLI(key string) string {
	if e, ok := builtinCLI["en-US"][key]; ok {
		return e.Text
	}
	return ""
}

func T(lang, key string) string {
	canon := CanonicalCode(lang)
	base := baseEnglishCLI(key)
	chain := FallbackChain(canon)
	val, _ := contract.ResolveGuardedEntry(chain, key, func(code string) (contract.LocaleEntry, bool) {
		return lookupBuiltinCLIEntry(code, key)
	}, base)
	return val
}

func TWithCustom(lang, key string, custom map[string]string) string {
	base := baseEnglishCLI(key)
	if custom != nil {
		if v, ok := custom[key]; ok && strings.TrimSpace(v) != "" {
			if base == "" || contract.PlaceholdersMatch(base, v) {
				return v
			}
		}
	}
	return T(lang, key)
}

func TWithDataDir(lang, key, dataDir string) string {
	val, _ := ResolveCLIWithGuard(lang, key, dataDir)
	return val
}

type Translator struct {
	chain    []string
	extPacks map[string]contract.LocalePackDocument
}

func NewTranslator(lang, dataDir string) *Translator {
	canon := CanonicalCode(lang)
	tr := &Translator{
		extPacks: map[string]contract.LocalePackDocument{},
	}
	if _, isCustom := contract.ParseCustomLocaleCode(canon); isCustom {
		doc, st := contract.LoadExternalLocalePack(dataDir, canon)
		if st.Loaded {
			tr.extPacks[canon] = doc
			tr.chain = contract.CustomFallbackChainFor(canon, st.Fallback)
			if dataDir != "" {
				for _, fb := range tr.chain[1:] {
					if fbDoc, fbSt := contract.LoadExternalLocalePack(dataDir, fb); fbSt.Loaded {
						tr.extPacks[fb] = fbDoc
					}
				}
			}
		} else {
			tr.chain = []string{"en-US"}
		}
		return tr
	}
	tr.chain = FallbackChain(canon)
	if dataDir != "" {
		for _, code := range tr.chain {
			if doc, st := contract.LoadExternalLocalePack(dataDir, code); st.Loaded {
				tr.extPacks[code] = doc
			}
		}
	}
	return tr
}

func (tr *Translator) TWithGuard(key string) (string, bool) {
	base := baseEnglishCLI(key)
	keyScope := contract.CLIScopeForKey(key)
	return contract.ResolveGuardedEntry(tr.chain, key, func(code string) (contract.LocaleEntry, bool) {
		if doc, ok := tr.extPacks[code]; ok {
			if !contract.IsScopeTripped(doc.ScopeVersions, keyScope) {
				if e, exists := doc.CLI[key]; exists && strings.TrimSpace(e.Text) != "" {
					return e, true
				}
			}
			if e, exists := doc.Messages[key]; exists && strings.TrimSpace(e.Text) != "" {
				return e, true
			}
		}
		return lookupBuiltinCLIEntry(code, key)
	}, base)
}

func (tr *Translator) T(key string) string {
	val, _ := tr.TWithGuard(key)
	return val
}

func ResolveCLIWithGuard(lang, key, dataDir string) (string, bool) {
	return NewTranslator(lang, dataDir).TWithGuard(key)
}

func GuardStatus(lang, dataDir string) contract.CustomLocaleStatus {
	canon := CanonicalCode(lang)
	doc, st := contract.LoadExternalLocalePack(dataDir, canon)
	if !st.Loaded {
		return st
	}
	baseMap := builtinCLI["en-US"]
	driftCount := 0
	for k, baseEntry := range baseMap {
		if e, ok := doc.CLI[k]; ok && strings.TrimSpace(e.Hash) != "" {
			if !strings.EqualFold(strings.TrimSpace(e.Hash), contract.SourceTextHash(baseEntry.Text)) {
				driftCount++
			}
		}
	}
	st.DriftBlockedKeys = driftCount
	return st
}

func Coverage(lang, dataDir string) CoverageReport {
	canon := CanonicalCode(lang)
	baseMap := builtinCLI["en-US"]
	total := len(baseMap)
	rep := CoverageReport{
		Code:      canon,
		TotalKeys: total,
	}
	if total == 0 {
		return rep
	}
	if canon == "en-US" {
		if p, ok := locales.LoadBuiltin("en-US"); ok {
			rep.PackVersion = p.Meta.PackVersion
		}
		rep.MatchedKeys = total
		rep.CoveragePct = 100
		return rep
	}

	var extDoc contract.LocalePackDocument
	var extLoaded bool
	if dataDir != "" {
		var st contract.CustomLocaleStatus
		extDoc, st = contract.LoadExternalLocalePack(dataDir, canon)
		extLoaded = st.Loaded
		rep.TrippedSurfaces = st.TrippedSurfaces
		rep.TrippedScopes = st.TrippedScopes
		if st.PackVersion != "" {
			rep.PackVersion = st.PackVersion
		}
	}
	if rep.PackVersion == "" {
		if p, ok := locales.LoadBuiltin(canon); ok {
			rep.PackVersion = p.Meta.PackVersion
		}
	}

	matched := 0
	driftBlocked := 0
	for k, baseEntry := range baseMap {
		keyScope := contract.CLIScopeForKey(k)
		var cand contract.LocaleEntry
		found := false
		if extLoaded {
			if !contract.IsScopeTripped(extDoc.ScopeVersions, keyScope) {
				if e, ok := extDoc.CLI[k]; ok && strings.TrimSpace(e.Text) != "" {
					cand = e
					found = true
				}
			}
			if !found {
				if e, ok := extDoc.Messages[k]; ok && strings.TrimSpace(e.Text) != "" {
					cand = e
					found = true
				}
			}
		}
		if !found {
			if e, ok := lookupBuiltinCLIEntry(canon, k); ok {
				cand = e
				found = true
			}
		}
		if !found {
			continue
		}
		if strings.TrimSpace(cand.Hash) != "" && !strings.EqualFold(strings.TrimSpace(cand.Hash), contract.SourceTextHash(baseEntry.Text)) {
			driftBlocked++
			continue
		}
		if contract.PlaceholdersMatch(baseEntry.Text, cand.Text) {
			matched++
		}
	}
	rep.MatchedKeys = matched
	rep.DriftBlockedKeys = driftBlocked
	rep.CoveragePct = float64(matched) * 100.0 / float64(total)
	return rep
}
