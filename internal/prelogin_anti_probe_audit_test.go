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

	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/webui"
)

func TestPreLoginAntiProbeAndLanguageFingerprintAudit(t *testing.T) {
	st := newTestStack(t)

	assetsDir := contract.NewLayout(st.cfg.DataDir).WebUIAssetsDir()
	if _, err := webui.ExportAssets(assetsDir); err != nil {
		t.Fatalf("ExportAssets failed: %v", err)
	}
	for _, fake := range []string{"zh-CN.json", "ru-RU.json", "fa-IR.json", "hbo.json", "custom.json"} {
		if err := os.WriteFile(filepath.Join(assetsDir, "locales", fake), []byte(`{"meta":{"code":"leaked"}}`), 0o644); err != nil {
			t.Fatalf("write fake locale %s: %v", fake, err)
		}
	}
	st.srv.SetUIHandler(webui.StaticDirHandler(assetsDir))

	ts := httptest.NewServer(st.srv.Handler())
	defer ts.Close()
	panel := st.cfg.EffectivePanelPath()

	doUnauth := func(method, relPath string, body any) (*http.Response, string) {
		t.Helper()
		var rdr io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rdr = bytes.NewReader(b)
		}
		req, err := http.NewRequest(method, ts.URL+panel+relPath, rdr)
		if err != nil {
			t.Fatal(err)
		}
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return resp, string(raw)
	}

	var baselineHTML string
	for _, serverLang := range []string{"en-US", "zh-TW", "fa-IR", "ru-RU", "hbo", "custom:secret-pack"} {
		st.cfg.UILanguage = serverLang
		if err := st.cfg.Save(); err != nil {
			t.Fatalf("Save ui_language=%q: %v", serverLang, err)
		}
		resp, html := doUnauth(http.MethodGet, "/", nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET / under ui_language=%q failed: %d", serverLang, resp.StatusCode)
		}
		if !strings.Contains(html, `<html lang="en" dir="ltr">`) {
			t.Fatalf("pre-login HTML must stay static <html lang=\"en\" dir=\"ltr\"> under ui_language=%q", serverLang)
		}
		if strings.Contains(html, "secret-pack") || strings.Contains(html, "fa-IR") || strings.Contains(html, "ru-RU") {
			t.Fatalf("pre-login HTML leaked server ui_language %q", serverLang)
		}
		if baselineHTML == "" {
			baselineHTML = html
		} else if html != baselineHTML {
			t.Fatalf("pre-login HTML differed when server ui_language changed to %q", serverLang)
		}
	}

	for _, allowed := range []string{"/locales/en-US.json", "/locales/zh-CN.json", "/locales/zh-TW.json"} {
		resp, body := doUnauth(http.MethodGet, allowed, nil)
		if resp.StatusCode != http.StatusOK || len(body) < 100 {
			t.Fatalf("expected built-in %s to return 200, got %d", allowed, resp.StatusCode)
		}
	}
	for _, blocked := range []string{
		"/locales",
		"/locales/",
		"/locales/en.json",
		"/locales/zh.json",
		"/locales/ru-RU.json",
		"/locales/fa-IR.json",
		"/locales/ar-SA.json",
		"/locales/ja-JP.json",
		"/locales/hbo.json",
		"/locales/custom.json",
		"/locales/custom/secret-pack.json",
		"/locales/unknown-XX.json",
	} {
		resp, body := doUnauth(http.MethodGet, blocked, nil)
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("anti-probe violation: unauthenticated GET %s returned %d (want 404), body=%q", blocked, resp.StatusCode, body)
		}
		if strings.Contains(body, "leaked") {
			t.Fatalf("anti-probe violation: disk locale %s leaked", blocked)
		}
	}

	for _, apiPath := range []string{"/api/admin/languages", "/api/admin/panel-config", "/api/auth/me"} {
		resp, body := doUnauth(http.MethodGet, apiPath, nil)
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("expected 401 on unauthenticated GET %s, got %d: %s", apiPath, resp.StatusCode, body)
		}
		if strings.Contains(body, "secret-pack") || strings.Contains(body, "ui_language") {
			t.Fatalf("unauthenticated %s leaked language metadata: %s", apiPath, body)
		}
	}

	resp, body := doUnauth(http.MethodPost, "/api/auth/login", map[string]string{
		"username": "wrong_user",
		"password": "wrong_password",
	})
	if resp.StatusCode != http.StatusUnauthorized || !strings.Contains(body, `"error_code":"INVALID_CREDENTIALS"`) || !strings.Contains(body, `"invalid username or password"`) {
		t.Fatalf("unexpected unauthenticated login error payload: %d %s", resp.StatusCode, body)
	}

	resp, coreJS := doUnauth(http.MethodGet, "/app-core.js", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /app-core.js failed: %d", resp.StatusCode)
	}
	for _, leak := range []string{"18+2 language packs", "1. English (United States)", "3. 繁體中文（台灣）"} {
		if strings.Contains(coreJS, leak) {
			t.Fatalf("pre-login app-core.js still exposes internal fingerprint string: %q", leak)
		}
	}
}

func TestStackedBilingualLayout(t *testing.T) {
	uiH := webui.Handler()
	fetchAsset := func(path string) string {
		t.Helper()
		rr := httptest.NewRecorder()
		uiH.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
		if rr.Code != http.StatusOK {
			t.Fatalf("GET %s -> %d", path, rr.Code)
		}
		return rr.Body.String()
	}

	css := fetchAsset("/styles.css")
	for _, tok := range []string{".bilingual-stack", ".bilingual-en", ".bilingual-sub", ".bilingual-title", ".bilingual-compact", ".locale-guide-item"} {
		if !strings.Contains(css, tok) {
			t.Fatalf("styles.css missing stacked bilingual class %q", tok)
		}
	}

	coreJS := fetchAsset("/app-core.js")
	for _, tok := range []string{"resolveBilingualSub(", "bilingualTitle(", "bilingualHTML(", "title.__bilingual"} {
		if !strings.Contains(coreJS, tok) {
			t.Fatalf("app-core.js missing stacked bilingual helper %q", tok)
		}
	}
	for _, legacy := range []string{
		"Language & Theme / 语言与外观",
		"Pre-login display settings / 登录页显示设置",
		"System / 跟隨系統",
		"Browser Language Detected / 偵測到瀏覽器語言",
		"Don't Ask Again / 不再提示",
	} {
		if strings.Contains(coreJS, legacy) {
			t.Fatalf("app-core.js still contains legacy inline-slash bilingual text: %q", legacy)
		}
	}

	localeJS := fetchAsset("/tab-settings-locale.js")
	for _, tok := range []string{"UMX.bilingualTitle(", "UMX.bilingualHTML(", "locale-guide-item"} {
		if !strings.Contains(localeJS, tok) {
			t.Fatalf("tab-settings-locale.js missing stacked bilingual markup %q", tok)
		}
	}
	for _, legacy := range []string{
		"Language & Appearance / 語言與外觀中心",
		"Quick English Channel / 快速英语通道",
		"Locale Engine &amp; Dual-Track Guide / 多语言运行与回退机制说明",
	} {
		if strings.Contains(localeJS, legacy) {
			t.Fatalf("tab-settings-locale.js still contains legacy inline-slash bilingual text: %q", legacy)
		}
	}

	themeJS := fetchAsset("/theme-engine.js")
	for _, legacy := range []string{
		"Language & Appearance / 語言與外觀中心",
		"Color Temperature / 色溫調節",
		"SSH Rescue / 顯卡崩潰救援",
	} {
		if strings.Contains(themeJS, legacy) {
			t.Fatalf("theme-engine.js still contains legacy inline-slash bilingual text: %q", legacy)
		}
	}

	for _, tc := range []struct {
		path string
		key  string
		want string
	}{
		{"/locales/zh-TW.json", "Language & Appearance", "語言與外觀中心"},
		{"/locales/zh-CN.json", "Language & Appearance", "语言与外观中心"},
		{"/locales/zh-TW.json", "Quick English Channel", "快速英語通道"},
		{"/locales/zh-CN.json", "Quick English Channel", "快速英语通道"},
		{"/locales/zh-TW.json", "Locale Engine & Dual-Track Guide", "多語言運行與回退機制說明"},
		{"/locales/zh-CN.json", "Locale Engine & Dual-Track Guide", "多语言运行与回退机制说明"},
	} {
		raw := fetchAsset(tc.path)
		var pack struct {
			Phrases map[string]struct {
				Text string `json:"t"`
			} `json:"phrases"`
		}
		if err := json.Unmarshal([]byte(raw), &pack); err != nil {
			t.Fatalf("unmarshal %s: %v", tc.path, err)
		}
		got := pack.Phrases[tc.key].Text
		if got != tc.want {
			t.Fatalf("%s phrase[%q] = %q, want %q", tc.path, tc.key, got, tc.want)
		}
	}
}
