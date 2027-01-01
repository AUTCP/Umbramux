package webui_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/webui"
)

func TestEmbeddedAndExportedWebUI(t *testing.T) {

	emb := webui.EmbeddedHandler()
	for _, p := range []string{"/", "/ports", "/docker"} {
		w := httptest.NewRecorder()
		emb.ServeHTTP(w, httptest.NewRequest(http.MethodGet, p, nil))
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Umbramux") {
			t.Fatalf("embedded GET %s failed: code=%d", p, w.Code)
		}
	}
	for _, asset := range []string{
		"/favicon.svg",
		"/styles.css",
		"/styles-views.css",
		"/styles-themes.css",
		"/styles-console.css",
		"/i18n.js",
		"/app-core.js",
		"/theme-engine.js",
		"/app.js",
		"/tab-overview.js",
		"/tab-proxy.js",
		"/tab-proxy-studio.js",
		"/tab-apps.js",
		"/tab-apps-store.js",
		"/tab-apps-composer.js",
		"/tab-ports.js",
		"/tab-ports-actions.js",
		"/tab-docker.js",
		"/tab-settings.js",
		"/tab-settings-locale.js",
		"/tab-diagnostics.js",
		"/app-vps-topology.js",
		"/app-vps-console.js",
		"/console.html",
		"/console.js",
		"/locales/en-US.json",
		"/locales/zh-TW.json",
	} {
		w := httptest.NewRecorder()
		emb.ServeHTTP(w, httptest.NewRequest(http.MethodGet, asset, nil))
		if w.Code != http.StatusOK || w.Body.Len() < 100 {
			t.Fatalf("embedded asset %s missing or empty: code=%d len=%d", asset, w.Code, w.Body.Len())
		}
	}

	dst := filepath.Join(t.TempDir(), "exported-assets")
	n, err := webui.ExportAssets(dst)
	if err != nil || n < 24 {
		t.Fatalf("ExportAssets expected >=24 files, got n=%d err=%v", n, err)
	}

	if err := os.WriteFile(filepath.Join(dst, "index.html"), []byte("<!doctype html><title>HOT-SWAPPED-UMBRAMUX-UI</title>"), 0o644); err != nil {
		t.Fatal(err)
	}
	ext := webui.Handler(dst)
	w := httptest.NewRecorder()
	ext.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "HOT-SWAPPED-UMBRAMUX-UI") {
		t.Fatalf("expected external hot-swapped index.html, got code=%d body=%s", w.Code, w.Body.String())
	}

	root := t.TempDir()
	h, src := webui.HandlerForDataDir(root)
	if src != "embedded" || h == nil {
		t.Fatalf("expected embedded fallback on empty dataDir, got src=%q", src)
	}
	assetsDir := contract.NewLayout(root).WebUIAssetsDir()
	if _, err := webui.ExportAssets(assetsDir); err != nil {
		t.Fatal(err)
	}
	h2, src2 := webui.HandlerForDataDir(root)
	if filepath.Clean(src2) != filepath.Clean(assetsDir) || h2 == nil {
		t.Fatalf("expected HandlerForDataDir to pick %s, got %q", assetsDir, src2)
	}
}

func TestStandaloneControlConsoleDecoupled(t *testing.T) {
	emb := webui.EmbeddedHandler()
	get := func(path string) string {
		t.Helper()
		w := httptest.NewRecorder()
		emb.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusOK {
			t.Fatalf("GET %s failed: %d", path, w.Code)
		}
		return w.Body.String()
	}

	idx := get("/")
	if !strings.Contains(idx, `id="console-open-btn"`) || !strings.Contains(idx, `data-i18n="topbar.console"`) {
		t.Fatalf("index.html missing standalone topbar console button")
	}
	topo := get("/app-vps-topology.js")
	if strings.Contains(topo, "Command Console (AI)") || strings.Contains(topo, "renderVPSConsoleTab") {
		t.Fatalf("app-vps-topology.js must not embed console tab inside Manage VPS")
	}
	cons := get("/app-vps-console.js")
	if !strings.Contains(cons, "openControlConsole()") ||
		!strings.Contains(cons, "openControlConsoleWindow()") ||
		!strings.Contains(cons, "mountStandaloneControlConsole(") ||
		!strings.Contains(cons, "copyAIKickoffPrompt()") ||
		!strings.Contains(cons, "copyAIResultRelay()") ||
		!strings.Contains(cons, "extractAICommandsFromPaste()") ||
		!strings.Contains(cons, "setConsoleRedaction(") ||
		!strings.Contains(cons, "console-redact-group") ||
		!strings.Contains(cons, "/ai/kickoff?") ||
		!strings.Contains(cons, "console-usage-guide") ||
		!strings.Contains(cons, "_consoleTurnHistory") ||
		!strings.Contains(cons, "Previous Turn (Input Command + Response)") ||
		!strings.Contains(cons, "Latest Turn (Input Command + Response)") ||
		!strings.Contains(cons, "redaction_notice") {
		t.Fatalf("app-vps-console.js missing standalone console, pop-out window, 3-block 2-turn relay, redaction footer, or usage guide handlers")
	}
	popout := get("/control-console.html")
	if !strings.Contains(popout, `id="control-console-root"`) || !strings.Contains(popout, `mountStandaloneControlConsole`) {
		t.Fatalf("control-console.html missing standalone control console mount")
	}
	appJS := get("/app.js")
	if !strings.Contains(appJS, `console-open-btn`) || !strings.Contains(appJS, `openControlConsole()`) || strings.Contains(appJS, `openVPSManager("console")`) {
		t.Fatalf("app.js must bind console-open-btn and Ctrl+K to openControlConsole()")
	}
}

func TestPreLoginLocaleIsolation(t *testing.T) {
	emb := webui.EmbeddedHandler()
	get := func(path string) string {
		t.Helper()
		w := httptest.NewRecorder()
		emb.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusOK {
			t.Fatalf("GET %s failed: %d", path, w.Code)
		}
		return w.Body.String()
	}

	coreJS := get("/app-core.js")
	for _, want := range []string{
		`const PRE_LOGIN_LANG_COOKIE = "umx_login_lang"`,
		`KNOWN_19_LOCALES`,
		`isCustomLocaleCode`,
		`matchKnown19Locale`,
		`mapToPreLoginLocale`,
		`readPreLoginLangCookie`,
		`resolvePreLoginLocale`,
		`restorePreLoginLocale()`,
		`persistPreLoginCookie: true`,
		`persistPreLoginCookie: false`,
	} {
		if !strings.Contains(coreJS, want) {
			t.Fatalf("app-core.js missing pre-login locale isolation guard: %s", want)
		}
	}
	if strings.Contains(coreJS, `const saved = readCookie("umx_ui_lang")`) {
		t.Fatalf("app-core.js pre-login locale must not read authenticated panel umx_ui_lang cookie")
	}

	appJS := get("/app.js")
	if !strings.Contains(appJS, `UMX.resolvePreLoginLocale`) || !strings.Contains(appJS, `isPreLogin: true, persistPreLoginCookie: false`) {
		t.Fatalf("app.js boot must apply pre-login locale in isolated non-persisting mode")
	}
}
