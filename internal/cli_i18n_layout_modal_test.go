package internal_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/umbramux/umbramux/i18n"
	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/webui"
)

func TestCLITranslatorRenewTagsLayoutModalAndVersionEgg(t *testing.T) {
	dataDir := t.TempDir()
	locDir := contract.NewLayout(dataDir).LocalesDir()
	if err := os.MkdirAll(locDir, 0o755); err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Clean("..")
	for _, code := range []string{"zh-CN", "ja-JP", "ru-RU", "hbo"} {
		raw, err := os.ReadFile(filepath.Join(repoRoot, "locales", code+".json"))
		if err != nil {
			t.Fatalf("read %s.json: %v", code, err)
		}
		if err := os.WriteFile(filepath.Join(locDir, code+".json"), raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	enM10 := i18n.T("en-US", "m_10")
	twM10 := i18n.T("zh-TW", "m_10")
	for _, code := range []string{"zh-CN", "ja-JP", "ru-RU", "hbo"} {
		tr := i18n.NewTranslator(code, dataDir)
		got := tr.T("m_10")
		if got == "" || got == enM10 {
			t.Fatalf("NewTranslator(%s) must resolve external CLI m_10, got %q", code, got)
		}
		if code == "zh-CN" && got == twM10 {
			t.Fatalf("NewTranslator(zh-CN) must use Simplified Chinese pack when installed, not fallback zh-TW: %q", got)
		}
	}

	menuRaw, err := os.ReadFile(filepath.Join(repoRoot, "cli", "menu.go"))
	if err != nil {
		t.Fatal(err)
	}
	menuStr := string(menuRaw)
	if strings.Contains(menuStr, "i18n.T(") {
		t.Fatalf("cli/menu.go must not call builtin-only i18n.T(); use i18n.NewTranslator / i18n.TWithDataDir")
	}
	if !strings.Contains(menuStr, "i18n.NewTranslator(") || !strings.Contains(menuStr, "Locale Engine / 多语言运行机制") {
		t.Fatalf("cli/menu.go missing NewTranslator or 4-point bilingual locale guide")
	}

	latestTag := contract.FormatExternalStatusTag(contract.CustomLocaleStatus{Loaded: true, PackVersion: contract.Master}, contract.Master)
	if latestTag != "(Renew : v"+contract.Master+" · Plugin · Latest)" {
		t.Fatalf("unexpected matching external tag: %q", latestTag)
	}
	compatTag := contract.FormatExternalStatusTag(contract.CustomLocaleStatus{Loaded: true, PackVersion: "0.6.4"}, contract.Master)
	if compatTag != "(Renew : v0.6.4 · Stagnate · compatible)" {
		t.Fatalf("unexpected compatible external tag: %q", compatTag)
	}

	uiH := webui.EmbeddedHandler()
	indexRR := httptest.NewRecorder()
	uiH.ServeHTTP(indexRR, httptest.NewRequest(http.MethodGet, "/", nil))
	if indexRR.Code != http.StatusOK {
		t.Fatalf("GET / -> %d", indexRR.Code)
	}
	indexHTML := indexRR.Body.String()
	for _, must := range []string{
		`id="login-lang-btn"`,
		`id="lang-toggle-btn"`,
		`>EN / 中</button>`,
		`sidebar-brand-foot`,
		`version-egg-trigger`,
		`https://github.com/AUTCP/Umbramux`,
		"v" + contract.Master,
	} {
		if !strings.Contains(indexHTML, must) {
			t.Fatalf("index.html missing element %q", must)
		}
	}
	for _, forbid := range []string{
		`id="theme-toggle-btn"`,
		`id="login-theme-btn"`,
		`>3-Block<`,
	} {
		if strings.Contains(indexHTML, forbid) {
			t.Fatalf("index.html must remove storefront/legacy element %q", forbid)
		}
	}
	footIdx := strings.Index(indexHTML, `class="sidebar-foot"`)
	verIdx := strings.Index(indexHTML, `id="sidebar-version"`)
	if footIdx < 0 || verIdx < footIdx {
		t.Fatalf("sidebar-version must reside inside bottom-left sidebar-foot (foot=%d ver=%d)", footIdx, verIdx)
	}

	for _, tc := range []struct {
		path string
		want []string
	}{
		{"/app-core.js", []string{
			"readCookie",
			"writeCookie",
			"detectBrowserLocale",
			"openLanguageSwitcherModal",
			"handleVersionEggTap",
			"maybePromptBrowserLanguage",
			"setTheme",
			"/Aether-Poem",
		}},
		{"/app.js", []string{"openLanguageSwitcherModal", "handleVersionEggTap"}},
		{"/tab-settings.js", []string{"Appearance Studio", "renderLocaleMechanismGuideHTML", `dir="ltr"`}},
		{"/tab-settings-locale.js", []string{
			"renderLocaleMechanismGuideHTML",
			"openLanguageHubModal",
			"quickSwitchEnglish",
			"applyLanguageHubSelection",
			"Quick English (en-US)",
			"Missing-Pack Fallback",
			"5-Level Guard",
			"Chinese Fallback Chain",
			"Dual-Track System",
		}},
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
	}
}
