package internal_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/umbramux/umbramux/i18n"
	"github.com/umbramux/umbramux/internal/version"
	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/spec"
	"github.com/umbramux/umbramux/webui"
)

func TestTwoTierLocaleRegistryEasterEggsAndCustomLibrary(t *testing.T) {
	mf := version.GetManifest()
	if mf.Master != contract.Master {
		t.Fatalf("expected Master %s, got %q", contract.Master, mf.Master)
	}

	std := contract.StandardLocales()
	if len(std) != 18 {
		t.Fatalf("expected 18 standard locales, got %d", len(std))
	}
	pub := contract.PlannedLocales()
	if len(pub) != 20 {
		t.Fatalf("expected 20 Level-1 slots (18 standard + 19 hbo + 20 custom), got %d", len(pub))
	}
	if pub[18].Index != 19 || pub[18].Code != "hbo" || pub[18].Dir != "rtl" || pub[18].EasterEgg || pub[18].Hidden {
		t.Fatalf("slot 19 must be Biblical Hebrew (hbo) RTL: %+v", pub[18])
	}
	if pub[19].Index != 20 || pub[19].Code != "custom" || !pub[19].CustomMenu {
		t.Fatalf("slot 20 must be Custom Language Library: %+v", pub[19])
	}
	for _, s := range pub {
		if s.Code == "aether" || s.EasterEgg {
			t.Fatalf("fake Aether language slot must NEVER appear in PlannedLocales(): %+v", s)
		}
	}

	all := contract.AllLocaleSlots()
	if len(all) != 20 {
		t.Fatalf("expected 20 entries in AllLocaleSlots() with no duplicate hbo slot, got %d", len(all))
	}
	if contract.HebrewGreeting != "שלום, זרע אברהם" {
		t.Fatalf("unexpected HebrewGreeting: %q", contract.HebrewGreeting)
	}

	if got := strings.Join(contract.FallbackChain("ms-MY"), "->"); got != "ms-MY->id-ID->en-US" {
		t.Fatalf("expected ms-MY->id-ID->en-US, got %s", got)
	}
	if got := strings.Join(contract.FallbackChain("zh-CN"), "->"); got != "zh-CN->en-US" {
		t.Fatalf("expected zh-CN->en-US, got %s", got)
	}
	if got := strings.Join(contract.FallbackChain("zh-TW"), "->"); got != "zh-TW->zh-CN->en-US" {
		t.Fatalf("expected zh-TW->zh-CN->en-US, got %s", got)
	}
	if got := strings.Join(contract.FallbackChain("hbo"), "->"); got != "hbo->en-US" {
		t.Fatalf("expected hbo->en-US, got %s", got)
	}
	if contract.LocaleDir("hbo") != "rtl" || contract.LocaleDir("fa-IR") != "rtl" || contract.LocaleDir("ar-SA") != "rtl" || contract.LocaleDir("th-TH") != "ltr" {
		t.Fatalf("unexpected LocaleDir mapping")
	}

	for _, trig := range []string{"עברית", "עִברִית", "עִבְרִית", "Hebrew", "hebrew", "hbo", "HBO", "he", "he-IL"} {
		if !contract.IsHiddenHebrewTrigger(trig) || contract.CanonicalLocaleCode(trig) != "hbo" {
			t.Fatalf("Hebrew trigger %q failed to resolve to hbo", trig)
		}
	}
	if contract.CanonicalLocaleCode("aether") != "en-US" {
		t.Fatalf("unrecognized locale aether must safely fall back to en-US")
	}

	dir := t.TempDir()
	emptyCat := contract.ScanCustomLocales(dir)
	if emptyCat.HasUserFiles || len(emptyCat.Entries) != 1 || emptyCat.Entries[0].Status != "missing" {
		t.Fatalf("expected missing template before init: %+v", emptyCat)
	}
	tplPath, err := contract.EnsureCustomLocalePlaceholder(dir)
	if err != nil {
		t.Fatalf("EnsureCustomLocalePlaceholder: %v", err)
	}
	afterTpl := contract.ScanCustomLocales(dir)
	if afterTpl.HasUserFiles || !afterTpl.Entries[0].Exists || afterTpl.Entries[0].Loaded || afterTpl.Entries[0].Index != 1 {
		t.Fatalf("expected unloaded en-US reference template at slot 01: %+v", afterTpl)
	}
	rawTpl, _ := os.ReadFile(tplPath)
	if !strings.Contains(string(rawTpl), "Custom Template (en-US Reference)") || !strings.Contains(string(rawTpl), "Proxy Manager") {
		t.Fatalf("custom.json should contain en-US reference template content")
	}

	customDir := contract.NewLayout(dir).CustomLocalesDir()
	_ = os.WriteFile(filepath.Join(customDir, "zeta.json"), []byte(`{"meta":{"code":"custom:zeta","name":"Zeta RTL","dir":"rtl","fallback":"en-US"},"cli":{"m_10":"10. Zeta Overview"},"ui":{"nav.overview":"Zeta"}}`), 0o644)
	_ = os.WriteFile(filepath.Join(customDir, "alpha.json"), []byte(`{"meta":{"code":"custom:alpha","name":"Alpha Lang","dir":"ltr","fallback":"en-US"},"cli":{"m_10":"10. Alpha Overview"},"ui":{"nav.overview":"Alpha"}}`), 0o644)
	_ = os.WriteFile(filepath.Join(customDir, "broken.json"), []byte(`{corrupt`), 0o644)

	cat := contract.ScanCustomLocales(dir)
	if !cat.HasUserFiles || len(cat.Entries) != 4 || cat.TotalFilesFound != 3 || cat.OverflowCount != 0 {
		t.Fatalf("unexpected custom catalog: %+v", cat)
	}
	if cat.Entries[0].Index != 1 || !cat.Entries[0].IsTemplate ||
		cat.Entries[1].Index != 2 || cat.Entries[1].ID != "custom:alpha" || !cat.Entries[1].Loaded ||
		cat.Entries[2].Index != 3 || cat.Entries[2].ID != "custom:broken" || cat.Entries[2].Status != "invalid" ||
		cat.Entries[3].Index != 4 || cat.Entries[3].ID != "custom:zeta" || cat.Entries[3].Dir != "rtl" {
		t.Fatalf("custom catalog A-Z ordering or statuses wrong: %+v", cat.Entries)
	}
	if got := i18n.TWithDataDir("custom:alpha", "m_10", dir); got != "10. Alpha Overview" {
		t.Fatalf("expected custom:alpha m_10 override, got %q", got)
	}
	if got := i18n.TWithDataDir("custom:alpha", "m_11", dir); !strings.Contains(got, "Config Health Doctor") {
		t.Fatalf("expected missing key m_11 in custom:alpha to fall back per-key to en-US, got %q", got)
	}

	overflowDir := t.TempDir()
	overflowCustom := contract.NewLayout(overflowDir).CustomLocalesDir()
	_ = os.MkdirAll(overflowCustom, 0o755)
	for i := 1; i <= 105; i++ {
		fn := fmt.Sprintf("lang-%03d.json", i)
		_ = os.WriteFile(filepath.Join(overflowCustom, fn), []byte(`{"meta":{"name":"Pack"},"messages":{"m_10":"OK"}}`), 0o644)
	}
	ovCat := contract.ScanCustomLocales(overflowDir)
	if len(ovCat.Entries) != 99 || ovCat.TotalFilesFound != 105 || ovCat.OverflowCount != 7 {
		t.Fatalf("expected 99-item cap with 7 overflow, got len=%d total=%d overflow=%d", len(ovCat.Entries), ovCat.TotalFilesFound, ovCat.OverflowCount)
	}

	st := newTestStack(t)
	st.srv.SetUIHandler(webui.EmbeddedHandler())
	ts := httptest.NewServer(st.srv.Handler())
	defer ts.Close()
	tok := st.cfg.GetAPIToken()

	doAPI := func(method, path string, body any) (*http.Response, []byte) {
		t.Helper()
		var rdr io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rdr = bytes.NewReader(b)
		}
		req, _ := http.NewRequest(method, ts.URL+"/api/v1"+path, rdr)
		req.Header.Set("Authorization", "Bearer "+tok)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		data, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return resp, data
	}

	badSlugResp, _ := doAPI(http.MethodPut, "/panel-config", map[string]string{"ui_language": "custom:../etc/passwd"})
	if badSlugResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for path-traversal custom locale slug, got %d", badSlugResp.StatusCode)
	}

	doc := spec.Export(st.cfg, st.store)
	doc.Panel.UILanguage = "custom:../etc/passwd"
	if vRep := spec.Validate(doc); vRep.Valid {
		t.Fatalf("spec.Validate must reject invalid custom locale slug")
	}

	stCustomDir := contract.NewLayout(st.cfg.DataDir).CustomLocalesDir()
	_ = os.MkdirAll(stCustomDir, 0o755)
	_ = os.WriteFile(filepath.Join(stCustomDir, "zeta.json"), []byte(`{"meta":{"code":"custom:zeta","name":"Zeta RTL","dir":"rtl","fallback":"en-US"},"ui":{"nav.overview":"Zeta"}}`), 0o644)

	okPut, putData := doAPI(http.MethodPut, "/panel-config", map[string]string{"ui_language": "custom:zeta"})
	if okPut.StatusCode != http.StatusOK || !strings.Contains(string(putData), `"dir":"rtl"`) {
		t.Fatalf("expected custom:zeta RTL activation, got %d: %s", okPut.StatusCode, string(putData))
	}
	langResp, langBody := doAPI(http.MethodGet, "/languages", nil)
	if langResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /languages failed: %d", langResp.StatusCode)
	}
	if !strings.Contains(string(langBody), "Albert Michelson") || !strings.Contains(string(langBody), `"custom_catalog"`) || !strings.Contains(string(langBody), `"code":"hbo"`) || !strings.Contains(string(langBody), contract.HebrewGreeting) || strings.Contains(string(langBody), `"code":"aether"`) {
		t.Fatalf("unexpected GET /languages payload: %s", string(langBody))
	}

	tplResp, tplBody := doAPI(http.MethodGet, "/languages/template", nil)
	if tplResp.StatusCode != http.StatusOK || !strings.Contains(string(tplBody), "Custom Template (en-US Reference)") {
		t.Fatalf("GET /languages/template failed: %d %s", tplResp.StatusCode, string(tplBody))
	}

	unauthHealth, err := http.Get(ts.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	hb, _ := io.ReadAll(unauthHealth.Body)
	unauthHealth.Body.Close()
	if strings.Contains(strings.ToLower(string(hb)), "aether") || strings.Contains(string(hb), "hbo") {
		t.Fatalf("/healthz must not leak easter egg metadata: %s", string(hb))
	}

	repoRoot := filepath.Clean("..")
	readmeRaw, err := os.ReadFile(filepath.Join(repoRoot, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	readmeStr := string(readmeRaw)
	if strings.Contains(readmeStr, "README.hbo.md") || strings.Contains(readmeStr, "עברית") {
		t.Fatalf("public README.md must never expose hidden Biblical Hebrew")
	}
	for _, code := range []string{"zh-CN", "zh-TW", "ru-RU", "fa-IR", "ar-SA", "tr-TR", "ja-JP", "ko-KR", "vi-VN", "th-TH", "id-ID", "ms-MY", "hi-IN", "es-419", "pt-BR", "de-DE", "fr-FR"} {
		rel := "docs/i18n/README." + code + ".md"
		if !strings.Contains(readmeStr, rel) {
			t.Fatalf("README.md missing link to %s", rel)
		}
		if fi, statErr := os.Stat(filepath.Join(repoRoot, filepath.FromSlash(rel))); statErr != nil || fi.Size() < 400 {
			t.Fatalf("missing or empty %s: %v", rel, statErr)
		}
	}

	uiH := webui.Handler()
	for _, tc := range []struct {
		path string
		want []string
	}{
		{"/", []string{"v" + contract.Master}},
		{"/styles.css", []string{`html[lang="th-TH"]`, `html[lang="hi-IN"]`}},
		{"/i18n.js", []string{"isHiddenHebrewTrigger", "ms-MY", "id-ID"}},
		{"/tab-settings-locale.js", []string{"handleLocaleSelectChange", "openAetherEasterEggModal", "openCustomLocaleLibraryModal", "resetLocaleToDefault", "Download en-US Reference Template", "שלום, זרע אברהם"}},
		{"/tab-ports.js", []string{"Demo Only", "high-stealth deployments"}},
	} {
		rr := httptest.NewRecorder()
		uiH.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rr.Code != http.StatusOK {
			t.Fatalf("GET %s -> %d", tc.path, rr.Code)
		}
		for _, tok := range tc.want {
			if !strings.Contains(rr.Body.String(), tok) {
				t.Fatalf("Web UI asset %s missing v%s token %q", tc.path, contract.Master, tok)
			}
		}
	}
}
