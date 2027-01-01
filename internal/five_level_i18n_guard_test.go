package internal_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/umbramux/umbramux/i18n"
	"github.com/umbramux/umbramux/internal/version"
	"github.com/umbramux/umbramux/locales"
	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/webui"
)

func TestFiveLevelLocaleGuardDriftShieldHiddenHebrewAndOnDemandDownload(t *testing.T) {
	mf := version.GetManifest()
	if mf.Master != contract.Master {
		t.Fatalf("expected Master %s, got %q", contract.Master, mf.Master)
	}

	h1 := contract.SourceTextHash("  Proxy   Manager\n\tCore ")
	h2 := contract.SourceTextHash("Proxy Manager Core")
	if len(h1) != 8 || h1 != h2 {
		t.Fatalf("SourceTextHash must produce deterministic 8-hex digest with collapsed whitespace: %q vs %q", h1, h2)
	}
	if h1 == contract.SourceTextHash("Proxy Manager Core v2") {
		t.Fatalf("distinct source texts must produce distinct FNV-1a digests")
	}

	enPack, ok := locales.LoadBuiltin("en-US")
	if !ok {
		t.Fatalf("failed to load builtin en-US pack")
	}
	zhPack, ok := locales.LoadBuiltin("zh-TW")
	if !ok {
		t.Fatalf("failed to load builtin zh-TW pack")
	}
	activeScopes := contract.ActiveScopeVersions()
	if len(activeScopes) < 18 {
		t.Fatalf("expected >=18 active scope versions, got %d", len(activeScopes))
	}
	for sc, wantVer := range activeScopes {
		if zhPack.ScopeVersions[sc] != wantVer {
			t.Fatalf("zh-TW.json scope_versions[%q]=%d, want %d", sc, zhPack.ScopeVersions[sc], wantVer)
		}
	}
	for k, baseEntry := range enPack.CLI {
		zhEntry, exists := zhPack.CLI[k]
		if !exists || strings.TrimSpace(zhEntry.Text) == "" {
			t.Fatalf("zh-TW.json missing CLI key %q", k)
		}
		wantHash := contract.SourceTextHash(baseEntry.Text)
		if zhEntry.Hash != wantHash {
			t.Fatalf("zh-TW.json CLI key %q hash=%q, want %q (base=%q)", k, zhEntry.Hash, wantHash, baseEntry.Text)
		}
		if !contract.PlaceholdersMatch(baseEntry.Text, zhEntry.Text) {
			t.Fatalf("zh-TW.json CLI key %q placeholder mismatch", k)
		}
	}
	for k, baseEntry := range enPack.UI {
		zhEntry, exists := zhPack.UI[k]
		if !exists || strings.TrimSpace(zhEntry.Text) == "" {
			t.Fatalf("zh-TW.json missing UI key %q", k)
		}
		wantHash := contract.SourceTextHash(baseEntry.Text)
		if zhEntry.Hash != wantHash {
			t.Fatalf("zh-TW.json UI key %q hash=%q, want %q (base=%q)", k, zhEntry.Hash, wantHash, baseEntry.Text)
		}
		if !contract.PlaceholdersMatch(baseEntry.Text, zhEntry.Text) {
			t.Fatalf("zh-TW.json UI key %q placeholder mismatch", k)
		}
	}

	_, corruptSt := contract.ValidateLocalePackBytes([]byte("{broken"), "corrupt.json", "ltr", "en-US")
	if corruptSt.Loaded || corruptSt.Status != "invalid" {
		t.Fatalf("Level 1 must reject corrupt JSON: %+v", corruptSt)
	}
	oversized := bytes.Repeat([]byte(" "), (2<<20)+16)
	_, overSt := contract.ValidateLocalePackBytes(oversized, "huge.json", "ltr", "en-US")
	if overSt.Loaded || overSt.Status != "invalid" {
		t.Fatalf("Level 1 must reject >2 MiB packs: %+v", overSt)
	}

	cliBrokenJSON := `{
		"meta": {"code": "de-DE", "name": "Deutsch", "dir": "ltr", "fallback": "en-US", "pack_version": "0.6.3"},
		"cli": 12345,
		"ui": {"nav.overview": "Übersicht"},
		"phrases": {"Overview": "Übersicht"}
	}`
	docCLIBroken, stCLIBroken := contract.ValidateLocalePackBytes([]byte(cliBrokenJSON), "de-DE.json", "ltr", "en-US")
	if !stCLIBroken.Loaded || len(docCLIBroken.UI) != 1 || len(docCLIBroken.Phrases) != 1 {
		t.Fatalf("Level 2 must preserve valid webui surface when cli surface is broken: doc=%+v st=%+v", docCLIBroken, stCLIBroken)
	}
	if !containsString(stCLIBroken.TrippedSurfaces, "cli") || containsString(stCLIBroken.TrippedSurfaces, "webui") {
		t.Fatalf("Level 2 expected only cli tripped surface, got %v", stCLIBroken.TrippedSurfaces)
	}

	uiBrokenJSON := `{
		"meta": {"code": "fr-FR", "name": "Français", "dir": "ltr", "fallback": "en-US", "pack_version": "0.6.3"},
		"cli": {"m_10": "10. Aperçu du système"},
		"ui": 99999
	}`
	docUIBroken, stUIBroken := contract.ValidateLocalePackBytes([]byte(uiBrokenJSON), "fr-FR.json", "ltr", "en-US")
	if !stUIBroken.Loaded || docUIBroken.CLI["m_10"].Text != "10. Aperçu du système" {
		t.Fatalf("Level 2 must preserve valid cli surface when ui surface is broken: doc=%+v st=%+v", docUIBroken, stUIBroken)
	}
	if !containsString(stUIBroken.TrippedSurfaces, "webui") || containsString(stUIBroken.TrippedSurfaces, "cli") {
		t.Fatalf("Level 2 expected only webui tripped surface, got %v", stUIBroken.TrippedSurfaces)
	}

	tmpDir := t.TempDir()
	locDir := contract.NewLayout(tmpDir).LocalesDir()
	if err := os.MkdirAll(locDir, 0o755); err != nil {
		t.Fatal(err)
	}
	validM10Hash := contract.SourceTextHash(enPack.CLI["m_10"].Text)
	validM51Hash := contract.SourceTextHash(enPack.CLI["m_51"].Text)
	scopedAndDrifted := `{
		"meta": {
			"code": "ja-JP",
			"name": "日本語（日本）",
			"dir": "ltr",
			"fallback": "en-US",
			"pack_version": "0.6.3",
			"scope_versions": {
				"cli_1x": 1,
				"cli_5x": 99,
				"cli_6x": 1
			}
		},
		"cli": {
			"m_10": {"t": "10. システム概要スキャン", "h": "` + validM10Hash + `"},
			"m_50": {"t": "50. 古いプロキシビルダー", "h": "` + contract.SourceTextHash(enPack.CLI["m_50"].Text) + `"},
			"m_51": {"t": "51. 古いノード削除", "h": "` + validM51Hash + `"},
			"m_60": {"t": "60. 間違った意味の古いラベル", "h": "00000000"},
			"m_61": {"t": "61. 正常なランタイムビルド", "h": "` + contract.SourceTextHash(enPack.CLI["m_61"].Text) + `"}
		},
		"regex": [
			["[broken-regex", "x"],
			["^(\\d+) nodes$", "$1 ノード"]
		]
	}`
	if err := os.WriteFile(filepath.Join(locDir, "ja-JP.json"), []byte(scopedAndDrifted), 0o644); err != nil {
		t.Fatal(err)
	}

	if got := i18n.TWithDataDir("ja-JP", "m_10", tmpDir); got != "10. システム概要スキャン" {
		t.Fatalf("Level 3/5 healthy key m_10 should translate, got %q", got)
	}
	if got := i18n.TWithDataDir("ja-JP", "m_50", tmpDir); got != enPack.CLI["m_50"].Text {
		t.Fatalf("Level 3 tripped scope cli_5x must fall back m_50 to en-US, got %q", got)
	}
	if got := i18n.TWithDataDir("ja-JP", "m_51", tmpDir); got != enPack.CLI["m_51"].Text {
		t.Fatalf("Level 3 tripped scope cli_5x must fall back m_51 to en-US, got %q", got)
	}
	if got := i18n.TWithDataDir("ja-JP", "m_60", tmpDir); got != enPack.CLI["m_60"].Text {
		t.Fatalf("Level 5 semantic drift hash mismatch on m_60 must block stale label and fall back to en-US, got %q", got)
	}
	if got := i18n.TWithDataDir("ja-JP", "m_61", tmpDir); got != "61. 正常なランタイムビルド" {
		t.Fatalf("Level 5 healthy neighbor key m_61 in same scope must remain translated, got %q", got)
	}

	gst := i18n.GuardStatus("ja-JP", tmpDir)
	if !gst.Loaded || !containsString(gst.TrippedScopes, "cli_5x") || gst.DriftBlockedKeys != 1 {
		t.Fatalf("unexpected GuardStatus diagnostics: %+v", gst)
	}
	cov := i18n.Coverage("ja-JP", tmpDir)
	if cov.MatchedKeys != 2 || cov.DriftBlockedKeys != 1 || !containsString(cov.TrippedScopes, "cli_5x") {
		t.Fatalf("unexpected Coverage diagnostics: %+v", cov)
	}

	st := newTestStack(t)
	st.srv.SetUIHandler(webui.EmbeddedHandler())
	ts := httptest.NewServer(st.srv.Handler())
	defer ts.Close()
	tok := st.cfg.GetAPIToken()

	doAPI := func(method, path string, body any, authed bool) (*http.Response, []byte) {
		t.Helper()
		var rdr io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rdr = bytes.NewReader(b)
		}
		req, _ := http.NewRequest(method, ts.URL+"/api/v1"+path, rdr)
		if authed {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return resp, b
	}

	unauthResp, _ := doAPI(http.MethodPost, "/languages/download", map[string]string{"code": "ja-JP"}, false)
	if unauthResp.StatusCode != http.StatusUnauthorized && unauthResp.StatusCode != http.StatusNotFound {
		t.Fatalf("unauthenticated POST /languages/download must be blocked, got %d", unauthResp.StatusCode)
	}

	ssrfResp, ssrfBody := doAPI(http.MethodPost, "/languages/download", map[string]string{
		"code":       "ja-JP",
		"source_url": "http://127.0.0.1:8080/umbramux-locale-ja-JP.json",
	}, true)
	if ssrfResp.StatusCode != http.StatusBadRequest || !strings.Contains(string(ssrfBody), "INVALID_SOURCE_URL") {
		t.Fatalf("POST /languages/download must block private/loopback SSRF URL, got %d %s", ssrfResp.StatusCode, string(ssrfBody))
	}

	mockLocaleServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/umbramux-locale-ko-KR.json":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"meta": {"code": "ko-KR", "name": "한국어（대한민국）", "dir": "ltr", "fallback": "en-US", "pack_version": "0.6.3", "scope_versions": {"cli_1x": 1}},
				"cli": {"m_10": {"t": "10. 시스템 상태 개요", "h": "` + validM10Hash + `"}},
				"ui": {"nav.overview": "개요"}
			}`))
		case "/umbramux-locale-tr-TR.json":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte("{corrupt-json-payload"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockLocaleServer.Close()
	st.srv.SetLocaleDownloaderForTest(mockLocaleServer.Client(), mockLocaleServer.URL)

	okDLResp, okDLBody := doAPI(http.MethodPost, "/languages/download", map[string]string{"code": "ko-KR"}, true)
	if okDLResp.StatusCode != http.StatusOK || !strings.Contains(string(okDLBody), `"code":"ko-KR"`) || !strings.Contains(string(okDLBody), `"guard_status"`) {
		t.Fatalf("expected successful download for ko-KR, got %d: %s", okDLResp.StatusCode, string(okDLBody))
	}
	if got := i18n.TWithDataDir("ko-KR", "m_10", st.cfg.DataDir); got != "10. 시스템 상태 개요" {
		t.Fatalf("downloaded ko-KR pack should take effect immediately, got %q", got)
	}

	badDLResp, badDLBody := doAPI(http.MethodPost, "/languages/download", map[string]string{"code": "tr-TR"}, true)
	if badDLResp.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(string(badDLBody), "INVALID_LOCALE_PACK") {
		t.Fatalf("expected 422 INVALID_LOCALE_PACK for corrupt download, got %d: %s", badDLResp.StatusCode, string(badDLBody))
	}
	if _, statErr := os.Stat(filepath.Join(contract.NewLayout(st.cfg.DataDir).LocalesDir(), "tr-TR.json")); !os.IsNotExist(statErr) {
		t.Fatalf("rejected corrupt locale download must never leave a file on disk")
	}

	langResp, langBody := doAPI(http.MethodGet, "/languages", nil, true)
	if langResp.StatusCode != http.StatusOK || !strings.Contains(string(langBody), `"active_scopes"`) || !strings.Contains(string(langBody), `"tab_proxy"`) {
		t.Fatalf("GET /languages must expose active_scopes: %d %s", langResp.StatusCode, string(langBody))
	}

	repoRoot := filepath.Clean("..")
	hboGuidePath := filepath.Join(repoRoot, "docs", "i18n", "README.hbo.md")
	hboRaw, err := os.ReadFile(hboGuidePath)
	if err != nil {
		t.Fatalf("hidden docs/i18n/README.hbo.md must exist on disk: %v", err)
	}
	hboText := string(hboRaw)
	if !strings.Contains(hboText, `dir="rtl"`) || !strings.Contains(hboText, "Umbramux") || !strings.Contains(hboText, "הערת תחזוקה") {
		t.Fatalf("hidden docs/i18n/README.hbo.md missing RTL or Hebrew content")
	}

	readmeBytes, err := os.ReadFile(filepath.Join(repoRoot, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(readmeBytes), "README.hbo.md") {
		t.Fatalf("root README.md must NEVER link to hidden README.hbo.md")
	}
	i18nEntries, err := os.ReadDir(filepath.Join(repoRoot, "docs", "i18n"))
	if err != nil {
		t.Fatal(err)
	}
	publicCount := 0
	for _, entry := range i18nEntries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") || entry.Name() == "README.hbo.md" {
			continue
		}
		publicCount++
		raw, rErr := os.ReadFile(filepath.Join(repoRoot, "docs", "i18n", entry.Name()))
		if rErr != nil {
			t.Fatal(rErr)
		}
		if strings.Contains(string(raw), "README.hbo.md") {
			t.Fatalf("public guide %s must NEVER link to hidden README.hbo.md", entry.Name())
		}
	}
	if publicCount != 17 {
		t.Fatalf("expected 17 public non-English README guides alongside hidden README.hbo.md, got %d", publicCount)
	}

	pkgScript, err := os.ReadFile(filepath.Join(repoRoot, "scripts", "package.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(pkgScript), "umbramux-locales-all.tar.gz") || !strings.Contains(string(pkgScript), "umbramux-locale-") {
		t.Fatalf("scripts/package.sh must emit umbramux-locale-*.json and umbramux-locales-all.tar.gz")
	}
	installScript, err := os.ReadFile(filepath.Join(repoRoot, "install.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(installScript), "UMBRAMUX_LOCALE_BUNDLE") || !strings.Contains(string(installScript), "fetch_external_locale_pack") {
		t.Fatalf("install.sh must support UMBRAMUX_LOCALE_BUNDLE and on-demand fetch_external_locale_pack")
	}

	uiH := webui.Handler()
	for _, tc := range []struct {
		path string
		want []string
	}{
		{"/i18n.js", []string{"sourceTextHash", "ACTIVE_SCOPE_VERSIONS", "setActiveScopes", "trippedSurfaces", "trippedScopes", "driftBlockedKeys"}},
		{"/app-core.js", []string{"data-i18n-scope", "setActiveScopes", "tab_proxy", "tab_apps"}},
		{"/tab-settings.js", []string{"5-Level Locale Guard", "Download External Pack"}},
		{"/tab-settings-locale.js", []string{"downloadExternalLocalePack"}},
		{"/console.html", []string{`data-i18n-scope="console"`}},
	} {
		rr := httptest.NewRecorder()
		uiH.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rr.Code != http.StatusOK {
			t.Fatalf("GET %s -> %d", tc.path, rr.Code)
		}
		for _, tok := range tc.want {
			if !strings.Contains(rr.Body.String(), tok) {
				t.Fatalf("Web UI asset %s missing token %q", tc.path, tok)
			}
		}
	}
}

func containsString(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}
