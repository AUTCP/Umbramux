package internal_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/umbramux/umbramux/internal/version"
	"github.com/umbramux/umbramux/locales"
	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/webui"
)

func TestBilingualPromptsDualTrackFreezeConcurrencyAndWebUISymbolSelfCheck(t *testing.T) {
	mf := version.GetManifest()
	if mf.Master != contract.Master {
		t.Fatalf("expected Master %s, got %q", contract.Master, mf.Master)
	}

	enPack, ok := locales.LoadBuiltin("en-US")
	if !ok || enPack.Meta.PackVersion != contract.Master {
		t.Fatalf("Track-1 en-US.json must track %s, got ok=%v ver=%q", contract.Master, ok, enPack.Meta.PackVersion)
	}
	zhCNPack, ok := locales.LoadBuiltin("zh-CN")
	if !ok || zhCNPack.Meta.PackVersion != contract.Master {
		t.Fatalf("Track-1 zh-CN.json must track %s, got ok=%v ver=%q", contract.Master, ok, zhCNPack.Meta.PackVersion)
	}
	zhPack, ok := locales.LoadBuiltin("zh-TW")
	if !ok || zhPack.Meta.PackVersion != contract.Master {
		t.Fatalf("Track-1 zh-TW.json must track %s, got ok=%v ver=%q", contract.Master, ok, zhPack.Meta.PackVersion)
	}

	repoRoot := filepath.Clean("..")
	for _, syncedCode := range []string{"de-DE", "es-419", "hbo", "ja-JP", "fa-IR"} {
		p := filepath.Join(repoRoot, "locales", syncedCode+".json")
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("read synced pack %s: %v", syncedCode, err)
		}
		_, st := contract.ValidateLocalePackBytes(raw, p, contract.LocaleDir(syncedCode), "en-US")
		if !st.Loaded || !contract.IsValidSemVer(st.PackVersion) || st.SkippedKeys != 0 || len(st.TrippedScopes) != 0 || len(st.TrippedSurfaces) != 0 {
			t.Fatalf("Track-2 pack %s must stay cleanly valid (frozen allowed): %+v", syncedCode, st)
		}
	}

	st := newTestStack(t)
	st.srv.SetUIHandler(webui.EmbeddedHandler())
	ts := httptest.NewServer(st.srv.Handler())
	defer ts.Close()
	tok := st.cfg.GetAPIToken()

	validHash := contract.SourceTextHash(enPack.CLI["m_10"].Text)
	mockPayload := []byte(`{
		"meta": {"code": "de-DE", "name": "Deutsch (Deutschland)", "dir": "ltr", "fallback": "en-US", "pack_version": "0.6.4"},
		"scope_versions": {"cli_1x": 1},
		"cli": {"m_10": {"t": "10. Systemstatus & Pfadscan", "h": "` + validHash + `"}},
		"ui": {"nav.overview": "Übersicht"}
	}`)
	mockSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(mockPayload)
	}))
	defer mockSrv.Close()
	st.srv.SetLocaleDownloaderForTest(mockSrv.Client(), mockSrv.URL)

	var wg sync.WaitGroup
	errCh := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			body, _ := json.Marshal(map[string]string{"code": "de-DE"})
			req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/languages/download", bytes.NewReader(body))
			req.Header.Set("Authorization", "Bearer "+tok)
			req.Header.Set("Content-Type", "application/json")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				errCh <- err
				return
			}
			raw, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"code":"de-DE"`) {
				errCh <- &httpStatusErr{code: resp.StatusCode, body: string(raw)}
			}
		}()
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatalf("concurrent POST /languages/download failed: %v", err)
	}
	locEntries, err := os.ReadDir(contract.NewLayout(st.cfg.DataDir).LocalesDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range locEntries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Fatalf("found leftover temp file after concurrent downloads: %s", e.Name())
		}
	}

	tmpDir := t.TempDir()
	var twg sync.WaitGroup
	tErrCh := make(chan error, 8)
	for i := 0; i < 8; i++ {
		twg.Add(1)
		go func() {
			defer twg.Done()
			if _, err := contract.ResetCustomLocaleTemplate(tmpDir); err != nil {
				tErrCh <- err
			}
		}()
	}
	twg.Wait()
	close(tErrCh)
	for err := range tErrCh {
		t.Fatalf("concurrent ResetCustomLocaleTemplate failed: %v", err)
	}
	cat := contract.ScanCustomLocales(tmpDir)
	if len(cat.Entries) != 1 || !cat.Entries[0].Exists || cat.Entries[0].Status == "invalid" {
		t.Fatalf("corrupted custom.json after concurrent resets: %+v", cat)
	}

	bilingualChecks := []struct {
		rel  string
		must []string
	}{
		{"install.sh", []string{"请选择界面语言", "退出 / 取消安装", "尚未检测到用户自定义语言文件", "שלום, זרע אברהם", "5 级安全回退"}},
		{"cli/menu_wizard.go", []string{"请选择界面语言", "退出 / 取消向导", "已保存语言偏好", "无效选项"}},
		{"cli/menu.go", []string{"contract.HebrewGreeting", "尚未检测到用户放入的自定义语言文件", "紧急切换回默认语言 (en-US)", "5 级防崩溃保护", "外置语言包尚未安装"}},
		{"cli/security_menu.go", []string{"切勿将 48 位 RootKey 粘贴至密码框"}},
		{"cli/rescue.go", []string{"检测到 config.json 损坏", "检测到 state.json 损坏"}},
		{"webui/assets/tab-settings.js", []string{"外置语言包尚未安装", "5 级防崩溃语言保护已触发"}},
		{"webui/assets/tab-settings-locale.js", []string{"שלום, זרע אברהם", "尚未检测到用户自定义语言文件", "重置为默认语言"}},
		{"webui/assets/app-core.js", []string{"登录失败次数过多已暂时锁定", "请勿粘贴 48 位 Root API Key"}},
		{"webui/assets/console.js", []string{"登录会话已失效"}},
	}
	for _, chk := range bilingualChecks {
		raw, rErr := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(chk.rel)))
		if rErr != nil {
			t.Fatalf("read %s: %v", chk.rel, rErr)
		}
		txt := string(raw)
		for _, tok := range chk.must {
			if !strings.Contains(txt, tok) {
				t.Fatalf("%s missing required bilingual prompt token %q", chk.rel, tok)
			}
		}
	}

	assetsDir := filepath.Join(repoRoot, "webui", "assets")
	assetEntries, err := os.ReadDir(assetsDir)
	if err != nil {
		t.Fatal(err)
	}
	defs := map[string]map[string]bool{
		"UMX":          {"resolveTabFromLocation": true},
		"UMXViewsCore": {},
		"UMXViewsOps":  {},
	}
	reMethod := regexp.MustCompile(`(?m)^\s*(?:async\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*\(`)
	reProp := regexp.MustCompile(`(?m)^\s*([A-Za-z_][A-Za-z0-9_]*)\s*:`)
	reAssign := regexp.MustCompile(`\b(UMX|UMXViewsCore|UMXViewsOps)\.([A-Za-z_][A-Za-z0-9_]*)\s*=`)
	reCall := regexp.MustCompile(`\b(UMX|UMXViewsCore|UMXViewsOps)\.([A-Za-z_][A-Za-z0-9_]*)\s*\(`)
	var combined strings.Builder
	for _, e := range assetEntries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasSuffix(name, ".js") && !strings.HasSuffix(name, ".html") {
			continue
		}
		b, rErr := os.ReadFile(filepath.Join(assetsDir, name))
		if rErr != nil {
			t.Fatal(rErr)
		}
		txt := string(b)
		combined.WriteString(txt)
		combined.WriteByte('\n')
		if !strings.HasSuffix(name, ".js") {
			continue
		}
		ns := ""
		if strings.HasPrefix(name, "app") {
			ns = "UMX"
		} else if strings.HasPrefix(name, "tab-overview") || strings.HasPrefix(name, "tab-proxy") || strings.HasPrefix(name, "tab-apps") {
			ns = "UMXViewsCore"
		} else if strings.HasPrefix(name, "tab-ports") || strings.HasPrefix(name, "tab-docker") || strings.HasPrefix(name, "tab-settings") || strings.HasPrefix(name, "tab-diagnostics") {
			ns = "UMXViewsOps"
		}
		if ns != "" {
			for _, m := range reMethod.FindAllStringSubmatch(txt, -1) {
				defs[ns][m[1]] = true
			}
			for _, m := range reProp.FindAllStringSubmatch(txt, -1) {
				defs[ns][m[1]] = true
			}
		}
		for _, m := range reAssign.FindAllStringSubmatch(txt, -1) {
			defs[m[1]][m[2]] = true
		}
	}
	for _, m := range reCall.FindAllStringSubmatch(combined.String(), -1) {
		if !defs[m[1]][m[2]] {
			t.Fatalf("unresolved Web UI JS handler call %s.%s()", m[1], m[2])
		}
	}
}

type httpStatusErr struct {
	code int
	body string
}

func (e *httpStatusErr) Error() string {
	return e.body
}
