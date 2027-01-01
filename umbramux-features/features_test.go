package features_test

import (
	"context"
	"encoding/json"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/docker"
	"github.com/umbramux/umbramux/umbramux-core/engine"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-features/security"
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
			if val == "github.com/umbramux/umbramux/webui" || val == "github.com/umbramux/umbramux/cli" {
				t.Errorf("modular boundary violation: %s imports UI shell %s", path, val)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk umbramux-features: %v", err)
	}
}

func TestEndToEndCoreToFeaturesRPCSubprocess(t *testing.T) {
	dataDir := t.TempDir()
	eng, err := engine.Open(dataDir)
	if err != nil {
		t.Fatalf("engine.Open failed: %v", err)
	}

	srv := eng.NewAPIServer()
	h := srv.Handler()

	reqBefore := httptest.NewRequest(http.MethodGet, "/api/v1/security/rprx-score?offline=true", nil)
	reqBefore.Header.Set("Authorization", "Bearer "+eng.Cfg.APIToken)
	wBefore := httptest.NewRecorder()
	h.ServeHTTP(wBefore, reqBefore)
	if wBefore.Code != http.StatusNotImplemented {
		t.Fatalf("expected 501 before umbramux-features installed, got %d: %s", wBefore.Code, wBefore.Body.String())
	}

	stageDir := filepath.Join(t.TempDir(), "stage-features")
	if err := os.MkdirAll(stageDir, 0o755); err != nil {
		t.Fatal(err)
	}
	binPath := filepath.Join(stageDir, contract.PlatformBinName(contract.BinFeatures))
	buildCmd := exec.Command("go", "build", "-o", binPath, "./cmd/umbramux-features")
	if out, bErr := buildCmd.CombinedOutput(); bErr != nil {
		t.Fatalf("build umbramux-features failed: %v\n%s", bErr, string(out))
	}

	cm, err := eng.Loader.InstallPackage(contract.CompUmbramuxFeatures, stageDir, contract.ComponentManifest{
		Kind:        contract.KindFeaturePack,
		Entrypoints: []string{contract.BinFeatures},
	})
	if err != nil {
		t.Fatalf("InstallPackage umbramux-features failed: %v", err)
	}
	if cm.Version != contract.Master || cm.BuildDate != contract.BuildDate || cm.FileHashes[contract.BinFeatures] == "" {
		t.Fatalf("unexpected installed umbramux-features manifest: %+v", cm)
	}
	if !eng.Loader.IsInstalled(contract.CompUmbramuxFeatures) {
		t.Fatalf("expected Loader.IsInstalled(umbramux-features) == true")
	}

	for _, tc := range []struct {
		path    string
		contain string
	}{
		{"/api/v1/security/rprx-score?offline=true", `"total_score"`},
		{"/api/v1/security/bbr", `"current_congestion"`},
		{"/api/v1/security/doctor", `"issues"`},
		{"/api/v1/diagnostics/disclaimer", `"disclaimer"`},
		{"/api/v1/probe/catalog", `"netflix"`},
	} {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		req.Header.Set("Authorization", "Bearer "+eng.Cfg.APIToken)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), tc.contain) {
			t.Fatalf("GET %s via RPCFeatureBridge failed: code=%d body=%s", tc.path, w.Code, w.Body.String())
		}
	}

	time.Sleep(15 * time.Millisecond)
	hardenReq := httptest.NewRequest(http.MethodPost, "/api/v1/security/harden/panel-localhost", nil)
	hardenReq.Header.Set("Authorization", "Bearer "+eng.Cfg.APIToken)
	hw := httptest.NewRecorder()
	h.ServeHTTP(hw, hardenReq)
	if hw.Code != http.StatusOK {
		t.Fatalf("POST harden/panel-localhost via RPC failed: code=%d body=%s", hw.Code, hw.Body.String())
	}
	var panelCfg map[string]any
	cfgReq := httptest.NewRequest(http.MethodGet, "/api/v1/panel-config", nil)
	cfgReq.Header.Set("Authorization", "Bearer "+eng.Cfg.APIToken)
	cw := httptest.NewRecorder()
	h.ServeHTTP(cw, cfgReq)
	if err := json.Unmarshal(cw.Body.Bytes(), &panelCfg); err != nil {
		t.Fatal(err)
	}
	if panelCfg["panel_mode"] != config.PanelModeLocalhostOnly {
		t.Fatalf("expected umbramux-core to reload panel_mode=%s after umbramux-features hardening, got %+v", config.PanelModeLocalhostOnly, panelCfg)
	}

	if err := eng.Loader.UninstallPackage(contract.CompUmbramuxFeatures); err != nil {
		t.Fatalf("UninstallPackage failed: %v", err)
	}
	reqAfter := httptest.NewRequest(http.MethodGet, "/api/v1/security/rprx-score?offline=true", nil)
	reqAfter.Header.Set("Authorization", "Bearer "+eng.Cfg.APIToken)
	wAfter := httptest.NewRecorder()
	h.ServeHTTP(wAfter, reqAfter)
	if wAfter.Code != http.StatusNotImplemented {
		t.Fatalf("expected 501 after uninstalling umbramux-features, got %d", wAfter.Code)
	}
	coreReq := httptest.NewRequest(http.MethodGet, "/api/v1/ports", nil)
	coreReq.Header.Set("Authorization", "Bearer "+eng.Cfg.APIToken)
	coreW := httptest.NewRecorder()
	h.ServeHTTP(coreW, coreReq)
	if coreW.Code != http.StatusOK {
		t.Fatalf("core /api/v1/ports expected 200 after uninstalling umbramux-features, got %d", coreW.Code)
	}
}

func TestStep8FeaturesRPRXHardeningAndSNISafety(t *testing.T) {
	dataDir := t.TempDir()
	eng, err := engine.Open(dataDir)
	if err != nil {
		t.Fatalf("engine.Open: %v", err)
	}
	eval := security.NewEvaluator(eng.Cfg, eng.Store, eng.Orch, eng.Escape, nil)

	xInst, err := eng.Orch.CreateInstance(docker.CreateInstanceRequest{Name: "xray-stats-keep", ModuleID: "xray"})
	if err != nil {
		t.Fatal(err)
	}
	xrayCfg := `{
  "inbounds": [{"tag":"api-in","listen":"127.0.0.1","port":10085,"protocol":"dokodemo-door","settings":{"address":"127.0.0.1"}}],
  "outbounds": [{"tag":"direct","protocol":"freedom"},{"tag":"block","protocol":"blackhole"}],
  "routing": {"rules":[{"type":"field","inboundTag":["api-in"],"outboundTag":"api"}]}
}`
	if _, err := eng.Escape.WriteFile(xInst.ID, "config.json", xrayCfg, "seed", true); err != nil {
		t.Fatal(err)
	}

	hInst, err := eng.Orch.CreateInstance(docker.CreateInstanceRequest{Name: "hy2-acl-merge", ModuleID: "hysteria2"})
	if err != nil {
		t.Fatal(err)
	}
	hy2Cfg := "listen: :443\nacl:\n  inline:\n    - reject(10.0.0.0/8)\n"
	if _, err := eng.Escape.WriteFile(hInst.ID, "config.yaml", hy2Cfg, "seed", true); err != nil {
		t.Fatal(err)
	}

	mInst, err := eng.Orch.CreateInstance(docker.CreateInstanceRequest{Name: "mihomo-cn", ModuleID: "mihomo"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := eng.Escape.WriteFile(mInst.ID, "config.yaml", "mixed-port: 7890\nrules:\n  - MATCH,DIRECT\n", "seed", true); err != nil {
		t.Fatal(err)
	}

	updated, err := eval.HardenBanCN()
	if err != nil || len(updated) != 3 {
		t.Fatalf("expected HardenBanCN to update all 3 instances, updated=%v err=%v", updated, err)
	}

	afterXray, _ := eng.Escape.ReadFile(xInst.ID, "config.json")
	var parsedX map[string]any
	if err := json.Unmarshal([]byte(afterXray), &parsedX); err != nil {
		t.Fatal(err)
	}
	rules := parsedX["routing"].(map[string]any)["rules"].([]any)
	firstRule := rules[0].(map[string]any)
	if firstRule["outboundTag"] != "api" {
		t.Fatalf("expected api-in -> api to stay at index 0 before private block rule, got rules=%+v", rules)
	}

	afterHy2, _ := eng.Escape.ReadFile(hInst.ID, "config.yaml")
	if strings.Count(afterHy2, "acl:") != 1 || !strings.Contains(afterHy2, "reject(geoip:cn)") {
		t.Fatalf("expected single merged acl: block with reject(geoip:cn), got:\n%s", afterHy2)
	}

	afterMihomo, _ := eng.Escape.ReadFile(mInst.ID, "config.yaml")
	if !strings.Contains(afterMihomo, "GEOIP,CN,REJECT") {
		t.Fatalf("expected Mihomo config to contain GEOIP,CN,REJECT:\n%s", afterMihomo)
	}

	rep := eval.EvaluateRPRX(context.Background(), true)
	for _, it := range rep.Items {
		if it.ID == "no_ban_cn" && it.Triggered {
			t.Fatalf("expected no_ban_cn to be compliant after HardenBanCN, got %+v", it)
		}
	}

	_ = model.StatusRunning
	sniRes := security.ProbeSNI(context.Background(), "https://invalid.local:443/some/path")
	if sniRes.Domain != "invalid.local" {
		t.Fatalf("expected ProbeSNI to strip scheme/port/path to invalid.local, got %q", sniRes.Domain)
	}
}
