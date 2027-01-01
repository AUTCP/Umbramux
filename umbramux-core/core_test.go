package umbramuxcore_test

import (
	"context"
	"encoding/json"
	"go/parser"
	"go/token"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/backup"
	"github.com/umbramux/umbramux/umbramux-core/engine"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/portd"
	"github.com/umbramux/umbramux/umbramux-core/portmgr"
)

func TestZeroForbiddenImports(t *testing.T) {
	fset := token.NewFileSet()
	err := filepath.Walk(".", func(path string, info os.FileInfo, wErr error) error {
		if wErr != nil || info.IsDir() || !strings.HasSuffix(path, ".go") {
			return wErr
		}
		f, pErr := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if pErr != nil {
			return pErr
		}
		for _, imp := range f.Imports {
			val := strings.Trim(imp.Path.Value, `"`)
			if strings.HasPrefix(val, "github.com/umbramux/umbramux/internal/") {
				t.Errorf("modular boundary violation: %s imports legacy %s", path, val)
			}
			if strings.HasPrefix(val, "github.com/umbramux/umbramux/umbramux-features") {
				t.Errorf("modular boundary violation: %s imports optional %s", path, val)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk umbramux-core: %v", err)
	}

	mplDirs := []string{
		"../pkg/contract",
		"../cli",
		"../cmd/um-ui",
		"../cmd/umbramux",
		"../webui",
		"../locales",
		"../i18n",
		"../notices",
	}
	for _, dir := range mplDirs {
		if _, statErr := os.Stat(dir); statErr != nil {
			continue
		}
		wErr := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() || !strings.HasSuffix(path, ".go") {
				return err
			}
			f, pErr := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
			if pErr != nil {
				return pErr
			}
			for _, imp := range f.Imports {
				val := strings.Trim(imp.Path.Value, `"`)
				if strings.HasPrefix(val, "github.com/umbramux/umbramux/umbramux-features") {
					t.Errorf("MPL-2.0 license boundary violation: %s imports GPL-3.0 %s", path, val)
				}
			}
			return nil
		})
		if wErr != nil {
			t.Fatalf("walk %s: %v", dir, wErr)
		}
	}
}

func TestStandaloneCoreWithoutUIOrFeatures(t *testing.T) {
	dataDir := t.TempDir()
	eng, err := engine.Open(dataDir)
	if err != nil {
		t.Fatalf("engine.Open failed: %v", err)
	}
	srv := eng.NewAPIServer()
	srv.SetUIHandler(engine.HeadlessLandingHandler(eng.Cfg.BasePath))
	h := srv.Handler()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /healthz expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var hz map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &hz); err != nil {
		t.Fatal(err)
	}
	if hz["status"] != "ok" || len(hz) != 1 {
		t.Fatalf("unexpected /healthz minimal payload: %+v", hz)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusNotFound || strings.Contains(strings.ToLower(rec.Body.String()), "umb") || strings.Contains(rec.Body.String(), "Service Operational") {
		t.Fatalf("expected zero-fingerprint 404 mimic decoy at root, got %d: %s", rec.Code, rec.Body.String())
	}

	for _, ep := range []string{
		"/api/v1/version",
		"/api/v1/components",
		"/api/v1/rescue/paths",
		"/api/v1/modules",
		"/api/v1/ports",
		"/api/v1/ports/debug",
		"/api/v1/ports/outer-status",
		"/api/v1/diagnostics/keys",
	} {
		req := httptest.NewRequest(http.MethodGet, ep, nil)
		req.Header.Set("Authorization", "Bearer "+eng.Cfg.APIToken)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("core endpoint %s expected 200, got %d: %s", ep, w.Code, w.Body.String())
		}
	}

	for _, ep := range []string{
		"/api/v1/security/rprx-score",
		"/api/v1/diagnostics/ip-quality",
		"/api/v1/probe/catalog",
	} {
		req := httptest.NewRequest(http.MethodGet, ep, nil)
		req.Header.Set("Authorization", "Bearer "+eng.Cfg.APIToken)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != http.StatusNotImplemented {
			t.Errorf("optional feature endpoint %s expected 501 when absent, got %d: %s", ep, w.Code, w.Body.String())
		}
		if !strings.Contains(w.Body.String(), `"installed":false`) {
			t.Errorf("expected installed=false JSON payload for %s, got: %s", ep, w.Body.String())
		}
	}
}

func TestExternalHotSwappableUIAssets(t *testing.T) {
	dataDir := t.TempDir()
	eng, err := engine.Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	if h, dir := eng.ExternalUIHandler(""); h != nil || dir != "" {
		t.Fatalf("expected nil ExternalUIHandler before install, got %q", dir)
	}

	uiSrc := filepath.Join(t.TempDir(), "umbramux-ui-src")
	if err := os.MkdirAll(filepath.Join(uiSrc, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(uiSrc, contract.BinUI), []byte("cli-bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(uiSrc, "assets", "index.html"), []byte("<!doctype html><h1>Umbramux EXTERNAL</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(uiSrc, "assets", "app.js"), []byte("console.log('umbramux-ui');"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := eng.Loader.InstallPackage(contract.CompUmbramuxUI, uiSrc, contract.ComponentManifest{
		Kind:        contract.KindUIProduct,
		Entrypoints: []string{contract.BinUI, "assets/index.html"},
	}); err != nil {
		t.Fatalf("InstallPackage Umbramux failed: %v", err)
	}

	uiHandler, resolved := eng.ExternalUIHandler("")
	if uiHandler == nil || resolved == "" {
		t.Fatalf("expected ExternalUIHandler to resolve installed Umbramux assets")
	}

	srv := eng.NewAPIServer()
	srv.SetUIHandler(uiHandler)
	h := srv.Handler()

	panelPath := eng.Cfg.EffectivePanelPath()
	for _, p := range []string{panelPath + "/", panelPath + "/ports", panelPath + "/docker"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, p, nil))
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Umbramux EXTERNAL") {
			t.Fatalf("GET %s expected external index.html, got %d: %s", p, w.Code, w.Body.String())
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, panelPath+"/app.js", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "umbramux-ui") || w.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("GET %s/app.js unexpected response: code=%d cc=%q body=%s", panelPath, w.Code, w.Header().Get("Cache-Control"), w.Body.String())
	}
}

func TestPortdStandaloneIPCHotReload(t *testing.T) {
	dataDir := t.TempDir()

	probeLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	testPort := probeLn.Addr().(*net.TCPAddr).Port
	_ = probeLn.Close()

	portdEng, err := engine.Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := portdEng.PortMgr.StartOuterRouter(ctx, "127.0.0.1"); err != nil {
		t.Fatalf("portd StartOuterRouter failed: %v", err)
	}
	defer portdEng.PortMgr.StopOuterRouter()

	ipcSrv := portd.NewServer(portdEng.PortMgr, portdEng.Cfg.GetAPIToken())
	ipcSrv.SetConfig(portdEng.Cfg)
	ln, err := ipcSrv.Listen("tcp://127.0.0.1:0")
	if err != nil {
		t.Fatalf("portd Listen IPC failed: %v", err)
	}
	go func() { _ = ipcSrv.Serve() }()
	defer func() {
		_ = ipcSrv.Shutdown(context.Background())
		_ = ln.Close()
	}()

	coreEng, err := engine.Open(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	if !coreEng.AttachRemotePortd(ctx, "tcp://"+ln.Addr().String()) {
		t.Fatalf("coreEng failed to attach to standalone umbramux-portd at %s", ln.Addr().String())
	}

	if _, err := coreEng.PortMgr.SetPortMode(testPort, "tcp", model.PortModeFullTakeover, "", "drop", "", false); err != nil {
		t.Fatalf("SetPortMode failed: %v", err)
	}
	if err := coreEng.PortMgr.SyncOuterRouter(ctx); err != nil {
		t.Fatalf("IPC SyncOuterRouter failed: %v", err)
	}

	st := coreEng.PortMgr.OuterStatus()
	if !st.Running || st.Engine != "host-go-l4" {
		t.Fatalf("unexpected remote portd status: %+v", st)
	}
	found := false
	for _, l := range st.Listeners {
		if l.Port == testPort && l.Protocol == "tcp" && l.Active {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected standalone umbramux-portd to bind testPort=%d after IPC sync, got listeners: %+v", testPort, st.Listeners)
	}

	time.Sleep(15 * time.Millisecond)
	coreEng.Cfg.SetAPIKey("rotated-secret-token-v042-step31")
	if err := coreEng.Cfg.Save(); err != nil {
		t.Fatalf("save rotated token failed: %v", err)
	}
	if err := coreEng.PortMgr.SyncOuterRouter(ctx); err != nil {
		t.Fatalf("IPC SyncOuterRouter failed after live APIToken rotation: %v", err)
	}
	if !portdEng.Cfg.VerifyToken("rotated-secret-token-v042-step31") {
		t.Fatalf("expected standalone umbramux-portd to reload and verify rotated API key hash")
	}
}

type countingRemotePortd struct {
	statusCalls atomic.Int32
	syncCalls   atomic.Int32
}

func (c *countingRemotePortd) Ping(context.Context) error { return nil }
func (c *countingRemotePortd) Sync(context.Context) error {
	c.syncCalls.Add(1)
	return nil
}
func (c *countingRemotePortd) Status(context.Context) (portmgr.OuterRouterStatus, error) {
	c.statusCalls.Add(1)
	return portmgr.OuterRouterStatus{
		Running: true,
		Engine:  "host-go-l4",
		Listeners: []portmgr.OuterListenerStatus{
			{Port: 14443, Protocol: "tcp", Active: true},
		},
	}, nil
}

func TestPortMgrSingleIPCSnapshotNoNPlusOne(t *testing.T) {
	eng, err := engine.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for p := 14443; p < 14449; p++ {
		if _, err := eng.PortMgr.SetPortMode(p, "tcp", model.PortModeFullTakeover, "", "drop", "", false); err != nil {
			t.Fatal(err)
		}
	}
	counter := &countingRemotePortd{}
	eng.PortMgr.SetRemotePortd(counter)

	_ = eng.PortMgr.Matrix()
	if got := counter.statusCalls.Load(); got != 1 {
		t.Fatalf("Matrix() caused N+1 IPC calls: got %d, want 1", got)
	}

	counter.statusCalls.Store(0)
	_ = eng.PortMgr.DebugReport()
	if got := counter.statusCalls.Load(); got != 1 {
		t.Fatalf("DebugReport() caused N+1 IPC calls: got %d, want 1", got)
	}
}

func TestCoreBackupAndRestoreRoundtrip(t *testing.T) {
	srcDir := t.TempDir()
	if _, err := engine.Open(srcDir); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "core-backup.tar.gz")
	n, err := backup.ExportBackup(srcDir, archive)
	if err != nil || n < 2 {
		t.Fatalf("ExportBackup failed: n=%d err=%v", n, err)
	}
	dstDir := t.TempDir()
	restored, err := backup.RestoreBackup(archive, dstDir)
	if err != nil || restored != n {
		t.Fatalf("RestoreBackup mismatch: restored=%d want=%d err=%v", restored, n, err)
	}
	scan := backup.ScanDiskLayout(dstDir)
	if !scan.ConfigValidJSON || !scan.StateValidJSON {
		t.Fatalf("restored disk layout invalid: %+v", scan)
	}
}

func TestNoticesDevStatusAndAnnouncementOptInCaching(t *testing.T) {
	eng, err := engine.Open(t.TempDir())
	if err != nil {
		t.Fatalf("engine.Open failed: %v", err)
	}
	srv := eng.NewAPIServer()
	var upstreamHits atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := upstreamHits.Add(1)
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		if n == 1 {
			_, _ = w.Write([]byte("# Advisory v1\nInitial notice."))
			return
		}
		_, _ = w.Write([]byte("# Advisory v2\nUpdated notice."))
	}))
	defer upstream.Close()
	srv.SetAnnouncementClientForTest(upstream.Client(), upstream.URL+"/notices/announcement.md")
	h := srv.Handler()

	doReq := func(method, path, body string) *httptest.ResponseRecorder {
		var req *http.Request
		if body != "" {
			req = httptest.NewRequest(method, path, strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
		} else {
			req = httptest.NewRequest(method, path, nil)
		}
		req.Header.Set("Authorization", "Bearer "+eng.Cfg.APIToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	panelPath := eng.Cfg.EffectivePanelPath()

	rec := doReq(http.MethodGet, panelPath+"/api/core/notices/dev-status", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET dev-status expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var devResp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &devResp); err != nil {
		t.Fatal(err)
	}
	if devResp["file"] != "notices/dev-status.md" || devResp["source"] != "embedded" {
		t.Fatalf("unexpected dev-status metadata: %+v", devResp)
	}

	rec = doReq(http.MethodGet, panelPath+"/api/core/notices/announcement", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET announcement (disabled) expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if upstreamHits.Load() != 0 {
		t.Fatalf("disabled announcements must not hit upstream, got %d hits", upstreamHits.Load())
	}

	rec = doReq(http.MethodPost, panelPath+"/api/core/notices/announcement/settings", `{"enabled":true}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST announcement/settings enable expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var annResp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &annResp); err != nil {
		t.Fatal(err)
	}
	if annResp["enabled"] != true || !strings.Contains(annResp["markdown"].(string), "Advisory v1") {
		t.Fatalf("expected enabled announcement v1, got: %+v", annResp)
	}
	if upstreamHits.Load() != 1 {
		t.Fatalf("expected 1 upstream hit after enable, got %d", upstreamHits.Load())
	}

	rec = doReq(http.MethodGet, panelPath+"/api/core/notices/announcement", "")
	if rec.Code != http.StatusOK || upstreamHits.Load() != 1 {
		t.Fatalf("expected cached announcement without extra upstream hit: code=%d hits=%d", rec.Code, upstreamHits.Load())
	}

	rec = doReq(http.MethodGet, panelPath+"/api/core/notices/announcement?force=1", "")
	if rec.Code != http.StatusOK || upstreamHits.Load() != 2 || !strings.Contains(rec.Body.String(), "Advisory v2") {
		t.Fatalf("expected forced refresh to fetch v2: code=%d hits=%d body=%s", rec.Code, upstreamHits.Load(), rec.Body.String())
	}

	rec = doReq(http.MethodPost, panelPath+"/api/core/notices/announcement/settings", `{"enabled":false}`)
	if rec.Code != http.StatusOK || upstreamHits.Load() != 2 {
		t.Fatalf("disabling announcements must not hit upstream: code=%d hits=%d", rec.Code, upstreamHits.Load())
	}
}

func TestPlus2RandomAlphaNumPathAndTemplates(t *testing.T) {
	eng, err := engine.Open(t.TempDir())
	if err != nil {
		t.Fatalf("engine.Open failed: %v", err)
	}
	for _, pair := range []struct {
		name   string
		val    string
		prefix string
	}{
		{"PanelPath", eng.Cfg.EffectivePanelPath(), "/p-"},
		{"SubPath", eng.Cfg.EffectiveSubPath(), "/s-"},
	} {
		if !strings.HasPrefix(pair.val, pair.prefix) {
			t.Fatalf("%s=%q missing prefix %q", pair.name, pair.val, pair.prefix)
		}
		suffix := strings.TrimPrefix(pair.val, pair.prefix)
		if len(suffix) != 10 {
			t.Fatalf("%s suffix=%q expected length 10, got %d", pair.name, suffix, len(suffix))
		}
		for _, ch := range suffix {
			if !((ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9')) {
				t.Fatalf("%s suffix=%q contains non-alphanumeric char %q", pair.name, suffix, ch)
			}
		}
	}

	tpls := eng.Recipes.ProxyTemplates()
	seen := map[string]bool{}
	for _, spec := range tpls {
		seen[spec.ID] = true
	}
	for _, want := range []string{"vvr", "vvt", "hy2", "hy2-hop", "wireguard-vpn", "naiveproxy", "anytls"} {
		if !seen[want] {
			t.Fatalf("ProxyTemplates() missing %q (got %v)", want, seen)
		}
	}
}
