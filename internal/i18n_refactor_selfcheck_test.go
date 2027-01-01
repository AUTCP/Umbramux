package internal_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/umbramux/umbramux/i18n"
	"github.com/umbramux/umbramux/locales"
	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/webui"
)

func TestExternalizedLocalesPerKeyFallbackAndSplitAssets(t *testing.T) {
	enPack, ok := locales.LoadBuiltin("en-US")
	if !ok {
		t.Fatalf("failed to load builtin en-US pack from locales/")
	}
	zhPack, ok := locales.LoadBuiltin("zh-TW")
	if !ok {
		t.Fatalf("failed to load builtin zh-TW pack from locales/")
	}
	if len(enPack.CLI) < 40 || len(zhPack.CLI) != len(enPack.CLI) {
		t.Fatalf("CLI key count mismatch: en=%d zh-TW=%d", len(enPack.CLI), len(zhPack.CLI))
	}
	if len(enPack.UI) < 35 || len(zhPack.UI) != len(enPack.UI) {
		t.Fatalf("UI key count mismatch: en=%d zh-TW=%d", len(enPack.UI), len(zhPack.UI))
	}
	if len(zhPack.Phrases) < 700 || len(zhPack.Prefixes) < 70 || len(zhPack.Regex) < 15 {
		t.Fatalf("unexpected zh-TW phrase rules: phrases=%d prefixes=%d regex=%d", len(zhPack.Phrases), len(zhPack.Prefixes), len(zhPack.Regex))
	}
	for k, baseVal := range enPack.CLI {
		zhVal, exists := zhPack.CLI[k]
		if !exists || strings.TrimSpace(zhVal.Text) == "" {
			t.Fatalf("zh-TW missing CLI key %q", k)
		}
		if !contract.PlaceholdersMatch(baseVal.Text, zhVal.Text) {
			t.Fatalf("CLI placeholder mismatch on %q: en=%q zh=%q", k, baseVal.Text, zhVal.Text)
		}
	}
	for k, baseVal := range enPack.UI {
		zhVal, exists := zhPack.UI[k]
		if !exists || strings.TrimSpace(zhVal.Text) == "" {
			t.Fatalf("zh-TW missing UI key %q", k)
		}
		if !contract.PlaceholdersMatch(baseVal.Text, zhVal.Text) {
			t.Fatalf("UI placeholder mismatch on %q: en=%q zh=%q", k, baseVal.Text, zhVal.Text)
		}
	}
	for _, pair := range zhPack.Regex {
		if _, err := regexp.Compile(pair[0]); err != nil {
			t.Fatalf("invalid regex in zh-TW.json %q: %v", pair[0], err)
		}
	}

	if !contract.PlaceholdersMatch("Hello %s (%d)", "你好 %s (%d)") {
		t.Fatalf("expected matching printf placeholders")
	}
	if contract.PlaceholdersMatch("Hello %s (%d)", "你好 %s") {
		t.Fatalf("expected mismatched printf placeholders to fail")
	}
	if !contract.PlaceholdersMatch("Rate 100%% for {user}", "比例 100%% 給 {user}") {
		t.Fatalf("expected escaped percent and brace placeholder to match")
	}
	if contract.PlaceholdersMatch("Hello {user}", "你好 {other}") {
		t.Fatalf("expected mismatched brace placeholder to fail")
	}

	tmpDir := t.TempDir()
	locDir := contract.NewLayout(tmpDir).LocalesDir()
	if err := os.MkdirAll(locDir, 0o755); err != nil {
		t.Fatal(err)
	}
	partialZHCN := `{
		"meta": {
			"code": "zh-CN",
			"name": "简体中文（中国）",
			"dir": "ltr",
			"fallback": "zh-TW",
			"pack_version": "0.5.0"
		},
		"cli": {
			"sec_1x": "-- [1x] 系统总览、配置体检与初始化向导 ------------------------",
			"m_10": "10. 系统状态总览与宿主机残留路径扫描",
			"m_12": "",
			"m_13": "非法占位符 %s %d"
		},
		"regex": [
			["[unclosed", "bad"],
			["^(\\d+) active$", "$1 个运行中"]
		]
	}`
	if err := os.WriteFile(filepath.Join(locDir, "zh-CN.json"), []byte(partialZHCN), 0o644); err != nil {
		t.Fatal(err)
	}

	doc, st := contract.LoadExternalLocalePack(tmpDir, "zh-CN")
	if !st.Loaded || st.Status != "loaded" {
		t.Fatalf("partial older-version zh-CN pack must load cleanly without full fallback: %+v", st)
	}
	if st.PackVersion != "0.5.0" {
		t.Fatalf("expected preserved older pack_version 0.5.0, got %q", st.PackVersion)
	}
	if st.SkippedKeys < 2 {
		t.Fatalf("expected skipped empty key and invalid regex, got %+v", st)
	}
	if len(doc.Regex) != 1 {
		t.Fatalf("expected 1 surviving valid regex rule, got %d", len(doc.Regex))
	}

	zhCNPack, ok := locales.LoadBuiltin("zh-CN")
	if !ok {
		t.Fatalf("failed to load builtin zh-CN pack")
	}
	if got := i18n.TWithDataDir("zh-CN", "sec_1x", tmpDir); !strings.Contains(got, "系统总览") {
		t.Fatalf("expected zh-CN override for sec_1x, got %q", got)
	}
	if got := i18n.TWithDataDir("zh-CN", "m_11", tmpDir); got != zhCNPack.CLI["m_11"].Text {
		t.Fatalf("missing key m_11 in partial zh-CN must fall back per-key to built-in zh-CN (%q), got %q", zhCNPack.CLI["m_11"].Text, got)
	}
	if got := i18n.TWithDataDir("zh-CN", "m_12", tmpDir); got != zhCNPack.CLI["m_12"].Text {
		t.Fatalf("empty key m_12 in partial zh-CN must fall back per-key to built-in zh-CN (%q), got %q", zhCNPack.CLI["m_12"].Text, got)
	}
	if got := i18n.TWithDataDir("zh-CN", "m_13", tmpDir); got != enPack.CLI["m_13"].Text {
		t.Fatalf("placeholder-mismatched key m_13 in partial zh-CN must fall back per-key to en-US (%q), got %q", enPack.CLI["m_13"].Text, got)
	}

	cov := i18n.Coverage("zh-CN", tmpDir)
	if cov.MatchedKeys != len(enPack.CLI)-1 || cov.TotalKeys != len(enPack.CLI) || cov.PackVersion != "0.5.0" {
		t.Fatalf("unexpected zh-CN coverage report: %+v", cov)
	}

	if err := os.WriteFile(filepath.Join(locDir, "ja-JP.json"), []byte("{corrupt json"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, badSt := contract.LoadExternalLocalePack(tmpDir, "ja-JP")
	if badSt.Loaded || badSt.Status != "invalid" {
		t.Fatalf("corrupt ja-JP.json must be marked invalid: %+v", badSt)
	}
	if got := i18n.TWithDataDir("ja-JP", "m_10", tmpDir); got != enPack.CLI["m_10"].Text {
		t.Fatalf("corrupt ja-JP.json must fall back safely to en-US, got %q", got)
	}

	stack := newTestStack(t)
	stack.srv.SetUIHandler(webui.EmbeddedHandler())
	stack.cfg.UILanguage = "zh-CN"
	if err := stack.cfg.Save(); err != nil {
		t.Fatal(err)
	}
	stackLocDir := stack.cfg.LocalesDir()
	_ = os.MkdirAll(stackLocDir, 0o755)
	_ = os.WriteFile(filepath.Join(stackLocDir, "zh-CN.json"), []byte(partialZHCN), 0o644)

	ts := httptest.NewServer(stack.srv.Handler())
	defer ts.Close()
	snap := stack.cfg.Snapshot()
	panelPath := snap.EffectivePanelPath()

	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/languages", nil)
	req.Header.Set("Authorization", "Bearer "+stack.cfg.GetAPIToken())
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/languages failed: resp=%v err=%v", resp, err)
	}
	var langPayload map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&langPayload)
	resp.Body.Close()
	if langPayload["external_pack"] == nil || langPayload["external_status"] == nil {
		t.Fatalf("expected external_pack and external_status in /api/v1/languages: %+v", langPayload)
	}

	htmlResp, err := http.Get(ts.URL + panelPath + "/")
	if err != nil || htmlResp.StatusCode != http.StatusOK {
		t.Fatalf("GET panel index.html failed: resp=%v err=%v", htmlResp, err)
	}
	indexHTMLBytes, _ := io.ReadAll(htmlResp.Body)
	htmlResp.Body.Close()
	indexHTML := string(indexHTMLBytes)

	if strings.Contains(indexHTML, "views-core.js") || strings.Contains(indexHTML, "views-ops.js") {
		t.Fatalf("index.html must not reference removed monolith views-core.js / views-ops.js")
	}

	reAsset := regexp.MustCompile(`(?:src|href)="\./([^"]+\.(?:js|css))"`)
	matches := reAsset.FindAllStringSubmatch(indexHTML, -1)
	if len(matches) < 14 {
		t.Fatalf("expected >=14 modular JS/CSS assets in index.html, got %d", len(matches))
	}
	for _, m := range matches {
		assetPath := m[1]
		r, err := http.Get(ts.URL + panelPath + "/" + assetPath)
		if err != nil || r.StatusCode != http.StatusOK {
			t.Fatalf("modular asset %s failed: resp=%v err=%v", assetPath, r, err)
		}
		b, _ := io.ReadAll(r.Body)
		r.Body.Close()
		if len(b) < 100 {
			t.Fatalf("modular asset %s unexpectedly short (%d bytes)", assetPath, len(b))
		}
	}

	for _, locFile := range []string{"locales/en-US.json", "locales/zh-TW.json"} {
		r, err := http.Get(ts.URL + panelPath + "/" + locFile)
		if err != nil || r.StatusCode != http.StatusOK {
			t.Fatalf("panel locale %s failed: resp=%v err=%v", locFile, r, err)
		}
		b, _ := io.ReadAll(r.Body)
		r.Body.Close()
		var parsed map[string]any
		if err := json.Unmarshal(b, &parsed); err != nil {
			t.Fatalf("panel locale %s invalid JSON: %v", locFile, err)
		}
	}

	repoRoot := filepath.Clean("..")
	readmeBytes, err := os.ReadFile(filepath.Join(repoRoot, "README.md"))
	if err != nil {
		t.Fatalf("read README.md: %v", err)
	}
	readme := string(readmeBytes)
	for _, code := range []string{"zh-CN", "zh-TW", "ja-JP", "ko-KR", "ru-RU", "es-419", "ms-MY", "fa-IR", "ar-SA"} {
		rel := "docs/i18n/README." + code + ".md"
		if !strings.Contains(readme, rel) {
			t.Fatalf("README.md missing link to %s", rel)
		}
		info, err := os.Stat(filepath.Join(repoRoot, filepath.FromSlash(rel)))
		if err != nil || info.Size() < 400 {
			t.Fatalf("missing or empty %s: err=%v", rel, err)
		}
	}
}
