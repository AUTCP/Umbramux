package contract

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
)

var customLocaleWriteMu sync.Mutex

const MaxCustomLocaleEntries = 99

type LocaleSlot struct {
	Index      int    `json:"index"`
	Code       string `json:"code"`
	Alias      string `json:"alias,omitempty"`
	Name       string `json:"name"`
	Dir        string `json:"dir"`
	Builtin    bool   `json:"builtin"`
	Supported  bool   `json:"supported"`
	Fallback   string `json:"fallback"`
	Hidden     bool   `json:"hidden,omitempty"`
	EasterEgg   bool   `json:"easter_egg,omitempty"`
	CustomMenu  bool   `json:"custom_menu,omitempty"`
	PackVersion string `json:"pack_version,omitempty"`
	Installed   bool   `json:"installed,omitempty"`
	Outdated    bool   `json:"outdated,omitempty"`
	StatusLabel string `json:"status_label,omitempty"`
}

type LocaleEntry struct {
	Text string `json:"t"`
	Hash string `json:"h,omitempty"`
}

func (e *LocaleEntry) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed == "null" {
		*e = LocaleEntry{}
		return nil
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		e.Text = s
		e.Hash = ""
		return nil
	}
	var obj struct {
		T    string `json:"t"`
		Text string `json:"text"`
		H    string `json:"h"`
		Hash string `json:"hash"`
	}
	if err := json.Unmarshal(data, &obj); err != nil {
		return err
	}
	e.Text = obj.T
	if e.Text == "" {
		e.Text = obj.Text
	}
	e.Hash = strings.ToLower(strings.TrimSpace(obj.H))
	if e.Hash == "" {
		e.Hash = strings.ToLower(strings.TrimSpace(obj.Hash))
	}
	return nil
}

func (e LocaleEntry) MarshalJSON() ([]byte, error) {
	if strings.TrimSpace(e.Hash) == "" {
		return json.Marshal(e.Text)
	}
	type hashedEntry struct {
		T string `json:"t"`
		H string `json:"h"`
	}
	return json.Marshal(hashedEntry{T: e.Text, H: strings.ToLower(strings.TrimSpace(e.Hash))})
}

type CustomLocaleStatus struct {
	Path             string         `json:"path"`
	Exists           bool           `json:"exists"`
	Loaded           bool           `json:"loaded"`
	Status           string         `json:"status"`
	Name             string         `json:"name,omitempty"`
	Dir              string         `json:"dir"`
	Fallback         string         `json:"fallback,omitempty"`
	PackVersion      string         `json:"pack_version,omitempty"`
	KeyCount         int            `json:"key_count"`
	SkippedKeys      int            `json:"skipped_keys,omitempty"`
	DriftBlockedKeys int            `json:"drift_blocked_keys,omitempty"`
	TrippedSurfaces  []string       `json:"tripped_surfaces,omitempty"`
	TrippedScopes    []string       `json:"tripped_scopes,omitempty"`
	ScopeVersions    map[string]int `json:"scope_versions,omitempty"`
	Error            string         `json:"error,omitempty"`
}

type CustomLocaleEntry struct {
	Index            int      `json:"index"`
	ID               string   `json:"id"`
	Slug             string   `json:"slug,omitempty"`
	FileName         string   `json:"file_name"`
	Path             string   `json:"path"`
	IsTemplate       bool     `json:"is_template"`
	Exists           bool     `json:"exists"`
	Loaded           bool     `json:"loaded"`
	Status           string   `json:"status"`
	Name             string   `json:"name"`
	DisplayName      string   `json:"display_name"`
	Dir              string   `json:"dir"`
	Fallback         string   `json:"fallback"`
	PackVersion      string   `json:"pack_version,omitempty"`
	KeyCount         int      `json:"key_count"`
	SkippedKeys      int      `json:"skipped_keys,omitempty"`
	TrippedSurfaces  []string `json:"tripped_surfaces,omitempty"`
	TrippedScopes    []string `json:"tripped_scopes,omitempty"`
	Error            string   `json:"error,omitempty"`
}

type CustomLocaleCatalog struct {
	TemplatePath    string              `json:"template_path"`
	CustomDir       string              `json:"custom_dir"`
	HasUserFiles    bool                `json:"has_user_files"`
	TotalFilesFound int                 `json:"total_files_found"`
	OverflowCount   int                 `json:"overflow_count"`
	MaxItems        int                 `json:"max_items"`
	Entries         []CustomLocaleEntry `json:"entries"`
}

type LocalePackMeta struct {
	Code          string         `json:"code"`
	Name          string         `json:"name"`
	Dir           string         `json:"dir"`
	Fallback      string         `json:"fallback"`
	PackVersion   string         `json:"pack_version,omitempty"`
	ScopeVersions map[string]int `json:"scope_versions,omitempty"`
}

type LocalePackDocument struct {
	Enabled       *bool                  `json:"_umbramux_custom_locale,omitempty"`
	Meta          LocalePackMeta         `json:"meta"`
	ScopeVersions map[string]int         `json:"scope_versions,omitempty"`
	Messages      map[string]LocaleEntry `json:"messages,omitempty"`
	CLI           map[string]LocaleEntry `json:"cli,omitempty"`
	UI            map[string]LocaleEntry `json:"ui,omitempty"`
	Phrases       map[string]LocaleEntry `json:"phrases,omitempty"`
	Prefixes      [][2]string            `json:"prefixes,omitempty"`
	Regex         [][2]string            `json:"regex,omitempty"`
}

var (
	rePrintfPlaceholder = regexp.MustCompile(`%(?:%|(?:\[\d+\])?[+#\- 0]*(?:\d+|\*)?(?:\.(?:\d+|\*))?[vTtbcdoOqxXUeEfFgGsp])`)
	reBracePlaceholder  = regexp.MustCompile(`\{[a-zA-Z0-9_.-]+\}`)
	reDollarPlaceholder = regexp.MustCompile(`\$\d+`)
	reCustomSlug        = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`)
	reMultiSpace        = regexp.MustCompile(`\s+`)
)

func ActiveScopeVersions() map[string]int {
	return map[string]int{
		"cli_1x":       1,
		"cli_2x":       1,
		"cli_3x":       1,
		"cli_4x":       1,
		"cli_5x":       1,
		"cli_6x":       1,
		"cli_7x":       1,
		"cli_8x":       1,
		"cli_9x":       1,
		"cli_core":     1,
		"ui_chrome":    1,
		"tab_overview": 1,
		"tab_proxy":    1,
		"tab_apps":     1,
		"tab_ports":    1,
		"tab_docker":   1,
		"tab_settings": 1,
		"console":      1,
	}
}

func CLIScopeForKey(key string) string {
	k := strings.TrimSpace(key)
	if strings.HasPrefix(k, "sec_") && len(k) == 6 && k[4] >= '1' && k[4] <= '9' && k[5] == 'x' {
		return "cli_" + k[4:6]
	}
	if strings.HasPrefix(k, "m_") && len(k) == 4 && k[2] >= '1' && k[2] <= '9' && k[3] >= '0' && k[3] <= '9' {
		return "cli_" + string(k[2]) + "x"
	}
	return "cli_core"
}

func UIScopeForKey(_ string) string {
	return "ui_chrome"
}

func SourceTextHash(s string) string {
	collapsed := strings.TrimSpace(reMultiSpace.ReplaceAllString(s, " "))
	h := fnv.New32a()
	_, _ = h.Write([]byte(collapsed))
	return fmt.Sprintf("%08x", h.Sum32())
}

func EntryMatchesSource(entry LocaleEntry, baseTemplate string) bool {
	if strings.TrimSpace(entry.Text) == "" {
		return false
	}
	if strings.TrimSpace(baseTemplate) == "" {
		return true
	}
	if strings.TrimSpace(entry.Hash) != "" && !strings.EqualFold(strings.TrimSpace(entry.Hash), SourceTextHash(baseTemplate)) {
		return false
	}
	return PlaceholdersMatch(baseTemplate, entry.Text)
}

func extractPlaceholderSignature(s string) []string {
	var out []string
	for _, m := range rePrintfPlaceholder.FindAllString(s, -1) {
		if m == "%%" {
			continue
		}
		out = append(out, m)
	}
	for _, m := range reBracePlaceholder.FindAllString(s, -1) {
		out = append(out, m)
	}
	for _, m := range reDollarPlaceholder.FindAllString(s, -1) {
		out = append(out, m)
	}
	sort.Strings(out)
	return out
}

func PlaceholdersMatch(base, candidate string) bool {
	if strings.TrimSpace(base) == "" {
		return true
	}
	a := extractPlaceholderSignature(base)
	b := extractPlaceholderSignature(candidate)
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func ResolvePerKey(chain []string, key string, lookup func(code string) (string, bool), baseTemplate string) string {
	for _, code := range chain {
		val, ok := lookup(code)
		if !ok || strings.TrimSpace(val) == "" {
			continue
		}
		if baseTemplate != "" && !PlaceholdersMatch(baseTemplate, val) {
			continue
		}
		return val
	}
	if baseTemplate != "" {
		return baseTemplate
	}
	return key
}

func ResolveGuardedEntry(chain []string, key string, lookup func(code string) (LocaleEntry, bool), baseTemplate string) (string, bool) {
	driftBlocked := false
	expectedHash := ""
	if strings.TrimSpace(baseTemplate) != "" {
		expectedHash = SourceTextHash(baseTemplate)
	}
	for _, code := range chain {
		entry, ok := lookup(code)
		if !ok || strings.TrimSpace(entry.Text) == "" {
			continue
		}
		if expectedHash != "" && strings.TrimSpace(entry.Hash) != "" && !strings.EqualFold(strings.TrimSpace(entry.Hash), expectedHash) {
			driftBlocked = true
			continue
		}
		if baseTemplate != "" && !PlaceholdersMatch(baseTemplate, entry.Text) {
			continue
		}
		return entry.Text, driftBlocked
	}
	if baseTemplate != "" {
		return baseTemplate, driftBlocked
	}
	return key, driftBlocked
}

func IsScopeTripped(docScopeVersions map[string]int, scope string) bool {
	if len(docScopeVersions) == 0 || strings.TrimSpace(scope) == "" {
		return false
	}
	declared, exists := docScopeVersions[scope]
	if !exists {
		return false
	}
	active, ok := ActiveScopeVersions()[scope]
	if !ok {
		return false
	}
	return declared != active
}

func stripHebrewNiqqud(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r >= 0x0591 && r <= 0x05C7 {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

const HebrewGreeting = "שלום, זרע אברהם"

func IsHiddenHebrewTrigger(raw string) bool {
	cleaned := strings.ToLower(strings.TrimSpace(stripHebrewNiqqud(raw)))
	switch cleaned {
	case "עברית", "hbo", "he", "he-il", "hebrew", "ancient-hebrew", "biblical-hebrew":
		return true
	default:
		return false
	}
}

func IsValidCustomSlug(slug string) bool {
	if slug == "" || strings.Contains(slug, "..") || strings.ContainsAny(slug, `/\`) {
		return false
	}
	return reCustomSlug.MatchString(slug)
}

func ParseCustomLocaleCode(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	low := strings.ToLower(trimmed)
	if low == "custom" {
		return "", true
	}
	if strings.HasPrefix(low, "custom:") {
		slug := strings.TrimSpace(trimmed[len("custom:"):])
		if IsValidCustomSlug(slug) {
			return slug, true
		}
	}
	return "", false
}

func StandardLocales() []LocaleSlot {
	return []LocaleSlot{
		{Index: 1, Code: "en-US", Alias: "en", Name: "English (United States)", Dir: "ltr", Builtin: true, Supported: true, Fallback: "en-US"},
		{Index: 2, Code: "zh-CN", Alias: "zh-CN", Name: "简体中文（中国）", Dir: "ltr", Builtin: true, Supported: true, Fallback: "en-US"},
		{Index: 3, Code: "zh-TW", Alias: "zh-TW", Name: "繁體中文（台灣）", Dir: "ltr", Builtin: true, Supported: true, Fallback: "zh-CN"},
		{Index: 4, Code: "ru-RU", Name: "Русский (Россия) (External pack)", Dir: "ltr", Builtin: false, Supported: false, Fallback: "en-US"},
		{Index: 5, Code: "fa-IR", Name: "فارسی (ایران) [RTL] (External pack)", Dir: "rtl", Builtin: false, Supported: false, Fallback: "en-US"},
		{Index: 6, Code: "ar-SA", Name: "العربية (السعودية) [RTL] (External pack)", Dir: "rtl", Builtin: false, Supported: false, Fallback: "en-US"},
		{Index: 7, Code: "tr-TR", Name: "Türkçe (Türkiye) (External pack)", Dir: "ltr", Builtin: false, Supported: false, Fallback: "en-US"},
		{Index: 8, Code: "ja-JP", Name: "日本語（日本） (External pack)", Dir: "ltr", Builtin: false, Supported: false, Fallback: "en-US"},
		{Index: 9, Code: "ko-KR", Name: "한국어（대한민국） (External pack)", Dir: "ltr", Builtin: false, Supported: false, Fallback: "en-US"},
		{Index: 10, Code: "vi-VN", Name: "Tiếng Việt (Việt Nam) (External pack)", Dir: "ltr", Builtin: false, Supported: false, Fallback: "en-US"},
		{Index: 11, Code: "th-TH", Name: "ภาษาไทย (ประเทศไทย) (External pack)", Dir: "ltr", Builtin: false, Supported: false, Fallback: "en-US"},
		{Index: 12, Code: "id-ID", Name: "Bahasa Indonesia (Indonesia) (External pack)", Dir: "ltr", Builtin: false, Supported: false, Fallback: "en-US"},
		{Index: 13, Code: "ms-MY", Name: "Bahasa Melayu (Malaysia) (External pack)", Dir: "ltr", Builtin: false, Supported: false, Fallback: "id-ID"},
		{Index: 14, Code: "hi-IN", Name: "हिन्दी (भारत) (External pack)", Dir: "ltr", Builtin: false, Supported: false, Fallback: "en-US"},
		{Index: 15, Code: "es-419", Name: "Español (Latinoamérica) (External pack)", Dir: "ltr", Builtin: false, Supported: false, Fallback: "en-US"},
		{Index: 16, Code: "pt-BR", Name: "Português (Brasil) (External pack)", Dir: "ltr", Builtin: false, Supported: false, Fallback: "en-US"},
		{Index: 17, Code: "de-DE", Name: "Deutsch (Deutschland) (External pack)", Dir: "ltr", Builtin: false, Supported: false, Fallback: "en-US"},
		{Index: 18, Code: "fr-FR", Name: "Français (France) (External pack)", Dir: "ltr", Builtin: false, Supported: false, Fallback: "en-US"},
	}
}

func PlannedLocales() []LocaleSlot {
	out := StandardLocales()
	out = append(out,
		LocaleSlot{Index: 19, Code: "hbo", Alias: "he", Name: "עברית מקראית (Biblical Hebrew) [RTL] (External pack)", Dir: "rtl", Builtin: false, Supported: false, Fallback: "en-US"},
		LocaleSlot{Index: 20, Code: "custom", Name: "Custom Language Library (custom.json / custom/*.json)", Dir: "ltr", Builtin: false, Supported: true, Fallback: "en-US", CustomMenu: true},
	)
	return out
}

func AllLocaleSlots() []LocaleSlot {
	return PlannedLocales()
}

func FormatExternalStatusTag(st CustomLocaleStatus, masterVersion string) string {
	mv := strings.TrimPrefix(strings.TrimSpace(masterVersion), "v")
	if mv == "" {
		mv = Master
	}
	if st.Status == "invalid" {
		return "(Plugin · Invalid)"
	}
	if !st.Loaded {
		return "(Plugin · Not installed)"
	}
	pv := strings.TrimPrefix(strings.TrimSpace(st.PackVersion), "v")
	if pv == "" {
		return "(Stagnate · compatible)"
	}
	if pv == mv {
		return fmt.Sprintf("(Renew : v%s · Plugin · Latest)", pv)
	}
	return fmt.Sprintf("(Renew : v%s · Stagnate · compatible)", pv)
}

func AnnotatedLocales(dataDir string) []LocaleSlot {
	slots := PlannedLocales()
	mv := strings.TrimPrefix(strings.TrimSpace(Master), "v")
	for i := range slots {
		if slots[i].EasterEgg || slots[i].CustomMenu {
			continue
		}
		slots[i].Name = strings.TrimSpace(strings.TrimSuffix(slots[i].Name, "(External pack)"))
		if slots[i].Builtin {
			slots[i].Installed = true
			slots[i].PackVersion = mv
			slots[i].Outdated = false
			if slots[i].Code == "en-US" {
				slots[i].StatusLabel = fmt.Sprintf("(Renew : v%s · Root Language)", mv)
			} else {
				slots[i].StatusLabel = fmt.Sprintf("(Renew : v%s · Plugin Follow · Latest)", mv)
			}
			continue
		}
		_, st := LoadExternalLocalePack(dataDir, slots[i].Code)
		if st.Loaded {
			slots[i].Installed = true
			slots[i].Supported = true
			pv := strings.TrimPrefix(strings.TrimSpace(st.PackVersion), "v")
			slots[i].PackVersion = pv
			slots[i].Outdated = pv != "" && pv != mv
			slots[i].StatusLabel = FormatExternalStatusTag(st, mv)
		} else {
			slots[i].Installed = false
			slots[i].Outdated = false
			slots[i].StatusLabel = FormatExternalStatusTag(st, mv)
		}
	}
	return slots
}

func CanonicalLocaleCode(raw string) string {
	if IsHiddenHebrewTrigger(raw) {
		return "hbo"
	}
	if slug, ok := ParseCustomLocaleCode(raw); ok {
		if slug == "" {
			return "custom"
		}
		return "custom:" + slug
	}
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "en", "en-us", "en-gb", "english":
		return "en-US"
	case "zh", "zh-cn", "zh-hans", "cn":
		return "zh-CN"
	case "zh-tw", "zh-hant", "tw":
		return "zh-TW"
	case "ru", "ru-ru":
		return "ru-RU"
	case "fa", "fa-ir":
		return "fa-IR"
	case "ar", "ar-sa":
		return "ar-SA"
	case "tr", "tr-tr":
		return "tr-TR"
	case "ja", "ja-jp":
		return "ja-JP"
	case "ko", "ko-kr":
		return "ko-KR"
	case "vi", "vi-vn":
		return "vi-VN"
	case "th", "th-th":
		return "th-TH"
	case "id", "id-id":
		return "id-ID"
	case "ms", "ms-my":
		return "ms-MY"
	case "hi", "hi-in":
		return "hi-IN"
	case "es", "es-419":
		return "es-419"
	case "pt", "pt-br":
		return "pt-BR"
	case "de", "de-de":
		return "de-DE"
	case "fr", "fr-fr":
		return "fr-FR"
	default:
		return "en-US"
	}
}

func LocaleDir(lang string) string {
	switch CanonicalLocaleCode(lang) {
	case "fa-IR", "ar-SA", "hbo":
		return "rtl"
	default:
		return "ltr"
	}
}

func FallbackChain(lang string) []string {
	code := CanonicalLocaleCode(lang)
	switch {
	case code == "en-US":
		return []string{"en-US"}
	case code == "zh-CN":
		return []string{"zh-CN", "en-US"}
	case code == "zh-TW":
		return []string{"zh-TW", "zh-CN", "en-US"}
	case code == "ms-MY":
		return []string{"ms-MY", "id-ID", "en-US"}
	case code == "hbo":
		return []string{"hbo", "en-US"}
	case code == "custom" || strings.HasPrefix(code, "custom:"):
		return []string{code, "en-US"}
	default:
		return []string{code, "en-US"}
	}
}

func CustomFallbackChain(metaFallback string) []string {
	return CustomFallbackChainFor("custom", metaFallback)
}

func CustomFallbackChainFor(customCode, metaFallback string) []string {
	canonCustom := CanonicalLocaleCode(customCode)
	if canonCustom != "custom" && !strings.HasPrefix(canonCustom, "custom:") {
		canonCustom = "custom"
	}
	fb := CanonicalLocaleCode(metaFallback)
	seen := map[string]bool{canonCustom: true}
	chain := []string{canonCustom}
	appendUnique := func(c string) {
		if c != "" && !seen[c] {
			seen[c] = true
			chain = append(chain, c)
		}
	}
	if strings.TrimSpace(metaFallback) != "" && fb != canonCustom && !strings.HasPrefix(fb, "custom") {
		for _, c := range FallbackChain(fb) {
			appendUnique(c)
		}
	}
	appendUnique("en-US")
	return chain
}

func DefaultCustomTemplateDocument() LocalePackDocument {
	disabled := false
	mk := func(s string) LocaleEntry {
		return LocaleEntry{Text: s, Hash: SourceTextHash(s)}
	}
	return LocalePackDocument{
		Enabled: &disabled,
		Meta: LocalePackMeta{
			Code:        "custom",
			Name:        "Custom Template (en-US Reference)",
			Dir:         "ltr",
			Fallback:    "en-US",
			PackVersion: Master,
		},
		ScopeVersions: ActiveScopeVersions(),
		CLI: map[string]LocaleEntry{
			"sec_1x":        mk("-- [1x] System Overview, Config Doctor & Setup Wizard --------"),
			"m_10":          mk("10. System Status Overview & Host Legacy Path Scan"),
			"m_13":          mk("13. Switch Interface Language (en-US / zh-TW / Custom Pack)"),
			"m_00":          mk("00. Exit Console (Enter 00 / 0 / q)"),
			"prompt_choice": mk("Enter option [10-91 / c,p,e / 00]: "),
		},
		UI: map[string]LocaleEntry{
			"brand.sub":       mk("Modular Proxy, Port & Container Control Deck"),
			"nav.overview":    mk("Overview"),
			"nav.proxy":       mk("Proxy Manager"),
			"nav.sites":       mk("App & Runtime Center"),
			"nav.ports":       mk("Ports & TLS"),
			"nav.docker":      mk("Docker & Sandbox"),
			"nav.settings":    mk("Settings & Diagnostics"),
			"topbar.refresh":  mk("Refresh"),
			"topbar.sign_out": mk("Sign Out"),
		},
		Phrases: map[string]LocaleEntry{
			"Overview":             {Text: "Overview"},
			"Proxy Manager":        {Text: "Proxy Manager"},
			"App & Runtime Center": {Text: "App & Runtime Center"},
			"Ports & TLS":          {Text: "Ports & TLS"},
			"Docker & Sandbox":     {Text: "Docker & Sandbox"},
		},
		Messages: map[string]LocaleEntry{},
	}
}

func EnsureCustomLocalePlaceholder(dataDir string) (string, error) {
	layout := NewLayout(dataDir)
	if err := os.MkdirAll(layout.CustomLocalesDir(), 0o755); err != nil {
		return "", err
	}
	dst := layout.CustomLocalePath()
	if _, err := os.Stat(dst); err == nil {
		return dst, nil
	}
	raw, err := json.MarshalIndent(DefaultCustomTemplateDocument(), "", "  ")
	if err != nil {
		return "", err
	}
	raw = append(raw, '\n')
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		if os.IsExist(err) {
			return dst, nil
		}
		return "", err
	}
	_, wErr := f.Write(raw)
	cErr := f.Close()
	if wErr != nil {
		return "", wErr
	}
	if cErr != nil {
		return "", cErr
	}
	return dst, nil
}

func ResetCustomLocaleTemplate(dataDir string) (string, error) {
	customLocaleWriteMu.Lock()
	defer customLocaleWriteMu.Unlock()
	layout := NewLayout(dataDir)
	if err := os.MkdirAll(layout.CustomLocalesDir(), 0o755); err != nil {
		return "", err
	}
	dst := layout.CustomLocalePath()
	raw, err := json.MarshalIndent(DefaultCustomTemplateDocument(), "", "  ")
	if err != nil {
		return "", err
	}
	raw = append(raw, '\n')
	tmpFile, err := os.CreateTemp(filepath.Dir(dst), "custom.*.tmp")
	if err != nil {
		return "", err
	}
	tmpPath := tmpFile.Name()
	if _, err := tmpFile.Write(raw); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
		return "", err
	}
	if err := tmpFile.Chmod(0o644); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
		return "", err
	}
	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	if err := os.Rename(tmpPath, dst); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	return dst, nil
}

func InspectCustomLocale(dataDir string) CustomLocaleStatus {
	_, st := LoadCustomLocaleMessages(dataDir)
	return st
}

func ValidateLocalePackBytes(raw []byte, pathLabel, defaultDir, defaultFB string) (LocalePackDocument, CustomLocaleStatus) {
	st := CustomLocaleStatus{
		Path:     pathLabel,
		Exists:   true,
		Status:   "not_loaded",
		Dir:      defaultDir,
		Fallback: defaultFB,
	}
	if len(raw) > 2<<20 {
		st.Status = "invalid"
		st.Error = "locale pack file exceeds 2 MiB safety limit"
		return LocalePackDocument{}, st
	}
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "{}" {
		return LocalePackDocument{}, st
	}

	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(raw, &envelope); err != nil {
		st.Status = "invalid"
		st.Error = err.Error()
		return LocalePackDocument{}, st
	}

	var doc LocalePackDocument
	if b, ok := envelope["_umbramux_custom_locale"]; ok {
		var en bool
		if err := json.Unmarshal(b, &en); err == nil {
			doc.Enabled = &en
		}
	}
	if b, ok := envelope["meta"]; ok {
		_ = json.Unmarshal(b, &doc.Meta)
	}
	mergedSV := map[string]int{}
	for sc, ver := range doc.Meta.ScopeVersions {
		mergedSV[sc] = ver
	}
	if b, ok := envelope["scope_versions"]; ok {
		var sv map[string]int
		if err := json.Unmarshal(b, &sv); err == nil {
			for sc, ver := range sv {
				mergedSV[sc] = ver
			}
		}
	}
	if len(mergedSV) > 0 {
		doc.ScopeVersions = mergedSV
		st.ScopeVersions = mergedSV
	}

	if strings.EqualFold(strings.TrimSpace(doc.Meta.Dir), "rtl") {
		st.Dir = "rtl"
	} else if strings.EqualFold(strings.TrimSpace(doc.Meta.Dir), "ltr") {
		st.Dir = "ltr"
	}
	if fb := strings.TrimSpace(doc.Meta.Fallback); fb != "" {
		st.Fallback = CanonicalLocaleCode(fb)
	}
	st.Name = strings.TrimSpace(doc.Meta.Name)
	st.PackVersion = strings.TrimSpace(doc.Meta.PackVersion)

	trippedScopeSet := map[string]bool{}
	for sc, ver := range doc.ScopeVersions {
		if activeVer, exists := ActiveScopeVersions()[sc]; exists && ver != activeVer {
			trippedScopeSet[sc] = true
		}
	}
	if len(trippedScopeSet) > 0 {
		for sc := range trippedScopeSet {
			st.TrippedScopes = append(st.TrippedScopes, sc)
		}
		sort.Strings(st.TrippedScopes)
	}

	parseEntryMap := func(field string, surfaceName string, scopeOf func(string) string) map[string]LocaleEntry {
		b, ok := envelope[field]
		if !ok || strings.TrimSpace(string(b)) == "null" {
			return nil
		}
		var rawMap map[string]json.RawMessage
		if err := json.Unmarshal(b, &rawMap); err != nil {
			st.TrippedSurfaces = appendUniqueStr(st.TrippedSurfaces, surfaceName)
			return nil
		}
		out := make(map[string]LocaleEntry, len(rawMap))
		for k, vRaw := range rawMap {
			if strings.TrimSpace(k) == "" {
				st.SkippedKeys++
				continue
			}
			if scopeOf != nil && trippedScopeSet[scopeOf(k)] {
				st.SkippedKeys++
				continue
			}
			var ent LocaleEntry
			if err := json.Unmarshal(vRaw, &ent); err != nil || strings.TrimSpace(ent.Text) == "" {
				st.SkippedKeys++
				continue
			}
			out[k] = ent
		}
		return out
	}

	doc.CLI = parseEntryMap("cli", "cli", CLIScopeForKey)
	doc.UI = parseEntryMap("ui", "webui", UIScopeForKey)
	doc.Phrases = parseEntryMap("phrases", "webui", nil)
	doc.Messages = parseEntryMap("messages", "messages", nil)

	if b, ok := envelope["prefixes"]; ok && strings.TrimSpace(string(b)) != "null" {
		var rawPrefixes [][2]string
		if err := json.Unmarshal(b, &rawPrefixes); err != nil {
			st.TrippedSurfaces = appendUniqueStr(st.TrippedSurfaces, "webui_prefixes")
		} else {
			for _, pair := range rawPrefixes {
				if pair[0] != "" && strings.TrimSpace(pair[1]) != "" {
					doc.Prefixes = append(doc.Prefixes, pair)
				} else {
					st.SkippedKeys++
				}
			}
		}
	}

	if b, ok := envelope["regex"]; ok && strings.TrimSpace(string(b)) != "null" {
		var rawRegex [][2]string
		if err := json.Unmarshal(b, &rawRegex); err != nil {
			st.TrippedSurfaces = appendUniqueStr(st.TrippedSurfaces, "webui_regex")
		} else {
			for _, pair := range rawRegex {
				if pair[0] == "" || strings.TrimSpace(pair[1]) == "" {
					st.SkippedKeys++
					continue
				}
				if _, rErr := regexp.Compile(pair[0]); rErr != nil {
					st.SkippedKeys++
					continue
				}
				doc.Regex = append(doc.Regex, pair)
			}
		}
	}

	totalKeys := len(doc.Messages) + len(doc.CLI) + len(doc.UI) + len(doc.Phrases) + len(doc.Prefixes) + len(doc.Regex)
	st.KeyCount = totalKeys
	enabled := doc.Enabled == nil || *doc.Enabled
	if enabled && totalKeys > 0 {
		st.Loaded = true
		st.Status = "loaded"
		return doc, st
	}
	return LocalePackDocument{}, st
}

func appendUniqueStr(list []string, item string) []string {
	for _, x := range list {
		if x == item {
			return list
		}
	}
	return append(list, item)
}

func loadPackFromPath(p, defaultDir, defaultFB string) (LocalePackDocument, CustomLocaleStatus) {
	st := CustomLocaleStatus{
		Path:     p,
		Status:   "not_loaded",
		Dir:      defaultDir,
		Fallback: defaultFB,
	}
	info, err := os.Stat(p)
	if err != nil {
		return LocalePackDocument{}, st
	}
	st.Exists = true
	if info.Size() > 2<<20 {
		st.Status = "invalid"
		st.Error = "locale pack file exceeds 2 MiB safety limit"
		return LocalePackDocument{}, st
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		st.Status = "invalid"
		st.Error = err.Error()
		return LocalePackDocument{}, st
	}
	return ValidateLocalePackBytes(raw, p, defaultDir, defaultFB)
}

func LoadExternalLocalePack(dataDir, code string) (LocalePackDocument, CustomLocaleStatus) {
	canon := CanonicalLocaleCode(code)
	layout := NewLayout(dataDir)
	if slug, ok := ParseCustomLocaleCode(canon); ok {
		if slug == "" {
			return loadPackFromPath(layout.CustomLocalePath(), "ltr", "en-US")
		}
		p := filepath.Join(layout.CustomLocalesDir(), slug+".json")
		return loadPackFromPath(p, "ltr", "en-US")
	}
	p := filepath.Join(layout.LocalesDir(), canon+".json")
	defaultFB := "en-US"
	if canon == "zh-TW" {
		defaultFB = "zh-CN"
	} else if canon == "ms-MY" {
		defaultFB = "id-ID"
	}
	return loadPackFromPath(p, LocaleDir(canon), defaultFB)
}

func ScanCustomLocales(dataDir string) CustomLocaleCatalog {
	layout := NewLayout(dataDir)
	tplPath := layout.CustomLocalePath()
	customDir := layout.CustomLocalesDir()
	cat := CustomLocaleCatalog{
		TemplatePath: tplPath,
		CustomDir:    customDir,
		MaxItems:     MaxCustomLocaleEntries,
	}

	_, tplSt := loadPackFromPath(tplPath, "ltr", "en-US")
	tplName := tplSt.Name
	if tplName == "" {
		tplName = "Custom Template (en-US Reference)"
	}
	tplEntry := CustomLocaleEntry{
		Index:           1,
		ID:              "custom",
		FileName:        "custom.json",
		Path:            tplPath,
		IsTemplate:      true,
		Exists:          tplSt.Exists,
		Loaded:          tplSt.Loaded,
		Status:          tplSt.Status,
		Name:            tplName,
		DisplayName:     "[Template] " + tplName,
		Dir:             tplSt.Dir,
		Fallback:        tplSt.Fallback,
		PackVersion:     tplSt.PackVersion,
		KeyCount:        tplSt.KeyCount,
		SkippedKeys:     tplSt.SkippedKeys,
		TrippedSurfaces: tplSt.TrippedSurfaces,
		TrippedScopes:   tplSt.TrippedScopes,
		Error:           tplSt.Error,
	}
	if !tplSt.Exists {
		tplEntry.Status = "missing"
	} else if tplSt.Loaded {
		cat.HasUserFiles = true
	}
	cat.Entries = append(cat.Entries, tplEntry)

	dirEntries, err := os.ReadDir(customDir)
	if err != nil {
		return cat
	}
	var jsonNames []string
	for _, de := range dirEntries {
		if de.IsDir() {
			continue
		}
		name := de.Name()
		if !strings.HasSuffix(strings.ToLower(name), ".json") {
			continue
		}
		slug := strings.TrimSuffix(name, filepath.Ext(name))
		if !IsValidCustomSlug(slug) {
			continue
		}
		jsonNames = append(jsonNames, name)
	}
	sort.Slice(jsonNames, func(i, j int) bool {
		li := strings.ToLower(jsonNames[i])
		lj := strings.ToLower(jsonNames[j])
		if li != lj {
			return li < lj
		}
		return jsonNames[i] < jsonNames[j]
	})

	cat.TotalFilesFound = len(jsonNames)
	if len(jsonNames) > 0 {
		cat.HasUserFiles = true
	}
	maxUserSlots := MaxCustomLocaleEntries - 1
	if len(jsonNames) > maxUserSlots {
		cat.OverflowCount = len(jsonNames) - maxUserSlots
		jsonNames = jsonNames[:maxUserSlots]
	}

	for idx, fn := range jsonNames {
		slug := strings.TrimSuffix(fn, filepath.Ext(fn))
		fullPath := filepath.Join(customDir, fn)
		_, st := loadPackFromPath(fullPath, "ltr", "en-US")
		displayTitle := st.Name
		if displayTitle == "" {
			displayTitle = slug
		}
		cat.Entries = append(cat.Entries, CustomLocaleEntry{
			Index:           idx + 2,
			ID:              "custom:" + slug,
			Slug:            slug,
			FileName:        fn,
			Path:            fullPath,
			IsTemplate:      false,
			Exists:          st.Exists,
			Loaded:          st.Loaded,
			Status:          st.Status,
			Name:            displayTitle,
			DisplayName:     "[Custom] " + displayTitle,
			Dir:             st.Dir,
			Fallback:        st.Fallback,
			PackVersion:     st.PackVersion,
			KeyCount:        st.KeyCount,
			SkippedKeys:     st.SkippedKeys,
			TrippedSurfaces: st.TrippedSurfaces,
			TrippedScopes:   st.TrippedScopes,
			Error:           st.Error,
		})
	}
	return cat
}

func LoadCustomLocaleMessages(dataDir string) (map[string]string, CustomLocaleStatus) {
	return LoadCustomLocaleMessagesByCode(dataDir, "custom")
}

func LoadCustomLocaleMessagesByCode(dataDir, code string) (map[string]string, CustomLocaleStatus) {
	doc, st := LoadExternalLocalePack(dataDir, code)
	if !st.Loaded {
		return nil, st
	}
	merged := make(map[string]string, st.KeyCount)
	for k, v := range doc.CLI {
		merged[k] = v.Text
	}
	for k, v := range doc.UI {
		merged[k] = v.Text
	}
	for k, v := range doc.Phrases {
		merged[k] = v.Text
	}
	for k, v := range doc.Messages {
		merged[k] = v.Text
	}
	if len(merged) == 0 {
		st.Loaded = false
		st.Status = "not_loaded"
		return nil, st
	}
	return merged, st
}
