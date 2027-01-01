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

	"github.com/umbramux/umbramux/locales"
	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/appstore"
	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/docker"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/webui"
)

func TestAuditRemediationArchiveSplitAndTokenTools(t *testing.T) {
	catJSON := `{"schema":"umbramux-catalog/v1","apps":[
		{"id":"bad-js","name":"Bad JS","homepage":"javascript:alert(1)","compose_url":"https://example.com/a.yml"},
		{"id":"bad-data","name":"Bad Data","homepage":"data:text/html,<script>alert(1)</script>","compose_url":"https://example.com/b.yml"},
		{"id":"good-app","name":"Good App","homepage":"https://example.com/repo","compose_url":"https://example.com/c.yml"}
	]}`
	entries, err := appstore.ParseCatalogJSON([]byte(catJSON), config.AppStoreSource{ID: "src1", Name: "Source 1", Format: "umbramux"})
	if err != nil {
		t.Fatalf("ParseCatalogJSON failed: %v", err)
	}
	byID := map[string]appstore.CatalogAppEntry{}
	for _, e := range entries {
		byID[e.ID] = e
	}
	if byID["bad-js"].Homepage != "" {
		t.Fatalf("expected javascript: homepage stripped, got %q", byID["bad-js"].Homepage)
	}
	if byID["bad-data"].Homepage != "" {
		t.Fatalf("expected data: homepage stripped, got %q", byID["bad-data"].Homepage)
	}
	if byID["good-app"].Homepage != "https://example.com/repo" {
		t.Fatalf("expected https homepage preserved, got %q", byID["good-app"].Homepage)
	}

	mfBad, _ := appstore.ParseComposeAppManifest("services:\n  web:\n    image: nginx:alpine\n", "demo", "src1", "javascript:alert(1)")
	if mfBad.Homepage != "" {
		t.Fatalf("ParseComposeAppManifest must strip javascript: homepage, got %q", mfBad.Homepage)
	}
	mfGood, _ := appstore.ParseComposeAppManifest("services:\n  web:\n    image: nginx:alpine\n", "demo", "src1", "https://example.com/demo")
	if mfGood.Homepage != "https://example.com/demo" {
		t.Fatalf("ParseComposeAppManifest must preserve https homepage, got %q", mfGood.Homepage)
	}

	st := newTestStack(t)
	st.srv.SetUIHandler(webui.EmbeddedHandler())
	ts := httptest.NewServer(st.srv.Handler())
	defer ts.Close()
	tok := st.cfg.GetAPIToken()

	customPath := filepath.Join(st.cfg.LocalesDir(), "custom.json")
	_ = os.MkdirAll(filepath.Dir(customPath), 0o755)
	customDoc := `{"_umbramux_custom_locale":true,"meta":{"code":"custom","name":"My Custom","dir":"ltr","fallback":"zh-TW"},"messages":{"Overview":"CUSTOM-OVERVIEW"}}`
	if err := os.WriteFile(customPath, []byte(customDoc), 0o644); err != nil {
		t.Fatalf("write custom.json: %v", err)
	}

	doAPI := func(method, path string, body any, extraHeaders map[string]string) (*http.Response, []byte) {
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
		for k, v := range extraHeaders {
			req.Header.Set(k, v)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s %s failed: %v", method, path, err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return resp, raw
	}

	_ = st.cfg.Update(func(c *config.Config) error {
		c.Language = "en"
		c.UILanguage = "en"
		return nil
	})
	resp, raw := doAPI(http.MethodGet, "/languages", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /languages (en) -> %d %s", resp.StatusCode, string(raw))
	}
	var langResp struct {
		UILanguage     string                      `json:"ui_language"`
		LocalesDir     string                      `json:"locales_dir"`
		CustomLocale   contract.CustomLocaleStatus `json:"custom_locale"`
		CustomMessages map[string]string           `json:"custom_messages"`
	}
	if err := json.Unmarshal(raw, &langResp); err != nil {
		t.Fatalf("unmarshal /languages: %v", err)
	}
	if len(langResp.CustomMessages) != 0 {
		t.Fatalf("custom_messages must stay empty when ui_language=%q, got %+v", langResp.UILanguage, langResp.CustomMessages)
	}
	if !langResp.CustomLocale.Loaded {
		t.Fatalf("custom_locale status should still report loaded metadata: %+v", langResp.CustomLocale)
	}

	_ = st.cfg.Update(func(c *config.Config) error {
		c.UILanguage = "custom"
		return nil
	})
	resp2, raw2 := doAPI(http.MethodGet, "/languages", nil, nil)
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("GET /languages (custom) -> %d %s", resp2.StatusCode, string(raw2))
	}
	langResp.CustomMessages = nil
	if err := json.Unmarshal(raw2, &langResp); err != nil {
		t.Fatalf("unmarshal /languages (custom): %v", err)
	}
	if langResp.CustomMessages["Overview"] != "CUSTOM-OVERVIEW" {
		t.Fatalf("expected custom_messages populated when ui_language=custom, got %+v", langResp.CustomMessages)
	}

	_ = st.store.UpsertServer(model.ServerNode{
		ID:       "remote-unreach",
		Name:     "Remote Unreachable",
		APIURL:   "https://198.51.100.250:59999",
		APIToken: "dummy-key",
	})
	mvResp, mvRaw := doAPI(http.MethodGet, "/languages", nil, map[string]string{"X-Umbramux-Server": "remote-unreach"})
	var mvParsed struct {
		LocalesDir string `json:"locales_dir"`
	}
	_ = json.Unmarshal(mvRaw, &mvParsed)
	if mvResp.StatusCode != http.StatusOK || filepath.Clean(mvParsed.LocalesDir) != filepath.Clean(st.cfg.LocalesDir()) {
		t.Fatalf("GET /languages must stay local even with X-Umbramux-Server header: status=%d got=%q want=%q", mvResp.StatusCode, mvParsed.LocalesDir, st.cfg.LocalesDir())
	}
	mvDLResp, mvDLRaw := doAPI(http.MethodPost, "/languages/download", map[string]string{"code": "custom:demo"}, map[string]string{"X-Umbramux-Server": "remote-unreach"})
	if mvDLResp.StatusCode != http.StatusBadRequest || !strings.Contains(string(mvDLRaw), "INVALID_LOCALE") {
		t.Fatalf("POST /languages/download must stay local even with X-Umbramux-Server header: status=%d body=%s", mvDLResp.StatusCode, string(mvDLRaw))
	}

	notFoundSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer notFoundSrv.Close()
	st.srv.SetLocaleDownloaderForTest(notFoundSrv.Client(), notFoundSrv.URL)
	nfResp, nfRaw := doAPI(http.MethodPost, "/languages/download", map[string]string{"code": "ja-JP"}, nil)
	if nfResp.StatusCode != http.StatusBadGateway || !strings.Contains(string(nfRaw), "UMBRAMUX_LOCALE_BUNDLE") {
		t.Fatalf("expected 404 locale download hint mentioning UMBRAMUX_LOCALE_BUNDLE, got status=%d body=%s", nfResp.StatusCode, string(nfRaw))
	}

	ptyMgr := docker.NewShellSessionManager(st.orch)
	ptyMgr.CloseAll()
	ptyMgr.CloseAll()

	uiH := webui.EmbeddedHandler()
	for _, tc := range []struct {
		path string
		want []string
	}{
		{"/", []string{"tab-settings.js", "tab-settings-locale.js", "v" + contract.Master}},
		{"/app-core.js", []string{"safeExternalURL", "isCustomTarget"}},
		{"/i18n.js", []string{"packFallback", "fallbackChain(normLoc, packFallback)"}},
		{"/tab-apps-store.js", []string{"UMX.safeExternalURL(app.homepage)", "UMX.safeExternalURL(res.web_ui_url)"}},
		{"/tab-apps.js", []string{"UMX.safeExternalURL("}},
		{"/tab-docker.js", []string{"UMX.safeExternalURL("}},
		{"/tab-settings.js", []string{"<span>5-Level Locale Guard</span>", "<span>All scopes healthy</span>"}},
		{"/tab-settings-locale.js", []string{"downloadExternalLocalePack", "Click Save Panel Config to apply"}},
	} {
		rr := httptest.NewRecorder()
		uiH.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rr.Code != http.StatusOK {
			t.Fatalf("GET %s -> %d", tc.path, rr.Code)
		}
		body := rr.Body.String()
		for _, tok := range tc.want {
			if !strings.Contains(body, tok) {
				t.Fatalf("Web UI asset %s missing token %q", tc.path, tok)
			}
		}
		if tc.path == "/app-core.js" {
			ensureIdx := strings.Index(body, "window.UMX_I18N.ensureLocale(")
			extIdx := strings.Index(body, "window.UMX_I18N.setExternalPack(")
			if ensureIdx < 0 || extIdx < 0 || ensureIdx > extIdx {
				t.Fatalf("app-core.js must call ensureLocale before setExternalPack (ensureIdx=%d extIdx=%d)", ensureIdx, extIdx)
			}
		}
	}

	zhPack, ok := locales.LoadBuiltin("zh-TW")
	if !ok {
		t.Fatal("failed to load built-in zh-TW pack")
	}
	for _, phrase := range []string{"5-Level Locale Guard", "All scopes healthy", "Guarded"} {
		if _, exists := zhPack.Phrases[phrase]; !exists {
			t.Fatalf("zh-TW.json missing Track-1 phrase %q", phrase)
		}
	}

	repoRoot := filepath.Clean("..")
	for _, jsRel := range []string{"webui/assets/tab-settings.js", "webui/assets/tab-settings-locale.js"} {
		rawJS, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(jsRel)))
		if err != nil {
			t.Fatalf("read %s: %v", jsRel, err)
		}
		lines := strings.Count(string(rawJS), "\n") + 1
		if lines >= 800 {
			t.Fatalf("%s must stay below 800 lines, got %d", jsRel, lines)
		}
	}

	for _, evacuated := range []string{"AGENTS.md", "SECURITY.md", "docs/REDESIGN_PLAN.md", "docs/archive"} {
		if _, err := os.Stat(filepath.Join(repoRoot, filepath.FromSlash(evacuated))); err == nil {
			t.Fatalf("internal working/history artifact %s must stay outside the public repository", evacuated)
		}
	}

	rawRule, err := os.ReadFile(filepath.Join(repoRoot, ".cursorignore"))
	if err != nil || len(rawRule) == 0 {
		t.Fatalf("missing or empty .cursorignore: %v", err)
	}
	low := strings.ToLower(string(rawRule))
	if strings.Contains(low, "hbo") || strings.Contains(low, "hebrew") {
		t.Fatalf(".cursorignore must never mention unlisted hidden locale codes")
	}

	for _, toolRel := range []string{"scripts/i18n-patch/main.go", "scripts/bump-version/main.go"} {
		if info, err := os.Stat(filepath.Join(repoRoot, filepath.FromSlash(toolRel))); err != nil || info.Size() == 0 {
			t.Fatalf("missing developer helper tool %s: %v", toolRel, err)
		}
	}
}
