package internal_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/umbramux/umbramux/cli"
	"github.com/umbramux/umbramux/i18n"
	"github.com/umbramux/umbramux/internal/version"
	"github.com/umbramux/umbramux/umbramux-core/api"
	"github.com/umbramux/umbramux/umbramux-core/certs"
	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/docker"
	"github.com/umbramux/umbramux/umbramux-core/escapehatch"
	"github.com/umbramux/umbramux/umbramux-core/exporter"
	"github.com/umbramux/umbramux/umbramux-core/ingress"
	"github.com/umbramux/umbramux/umbramux-core/legacy"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/monitor"
	"github.com/umbramux/umbramux/umbramux-core/netutil"
	"github.com/umbramux/umbramux/umbramux-core/portmgr"
	"github.com/umbramux/umbramux/umbramux-core/qrcode"
	"github.com/umbramux/umbramux/umbramux-core/recipes"
	"github.com/umbramux/umbramux/umbramux-core/registry"
	umbramuxruntime "github.com/umbramux/umbramux/umbramux-core/runtime"
	"github.com/umbramux/umbramux/umbramux-core/store"
	"github.com/umbramux/umbramux/umbramux-core/traffic"
	"github.com/umbramux/umbramux/umbramux-features/probe"
	featurecompat "github.com/umbramux/umbramux/umbramux-features/router"
	"github.com/umbramux/umbramux/umbramux-features/security"
	"github.com/umbramux/umbramux/webui"
)

type mockRunner struct {
	calls []string
}

func (m *mockRunner) Run(_ context.Context, _ string, name string, args ...string) (string, error) {
	cmd := name + " " + strings.Join(args, " ")
	m.calls = append(m.calls, cmd)
	if len(args) > 0 && args[0] == "info" {
		return "27.3.1", nil
	}
	if len(args) > 0 && args[0] == "ps" {
		return "abc123\tumbramux-sb-main\tghcr.io/sagernet/sing-box:latest\trunning\tUp 5 minutes\n", nil
	}
	if len(args) > 0 && args[0] == "stats" {
		return "umbramux-sb-main\t0.42%\t12.5MiB / 1GiB\t1.2MB / 3.4MB\n", nil
	}
	return "ok: " + cmd, nil
}

func (m *mockRunner) Stream(_ context.Context, _ string, stdout, _ io.Writer, name string, args ...string) error {
	_, _ = io.WriteString(stdout, "mock-log-line\n")
	return nil
}

type testStack struct {
	cfg      *config.Config
	store    *store.Store
	reg      *registry.Registry
	orch     *docker.Orchestrator
	esc      *escapehatch.Manager
	rec      *recipes.Engine
	certs    *certs.Manager
	ingress  *ingress.Manager
	portMgr  *portmgr.Manager
	runtime  *umbramuxruntime.Manager
	security *security.Evaluator
	traffic  *traffic.Manager
	srv      *api.Server
	runner   *mockRunner
}

func newTestStack(t *testing.T) *testStack {
	t.Helper()
	dir := t.TempDir()
	cfg, err := config.Load(dir)
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	st, err := store.Open(dir)
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	reg := registry.New()
	runner := &mockRunner{}
	orch := docker.NewOrchestrator(cfg, st, reg, runner)
	esc := escapehatch.NewManager(st, reg, orch)
	rec := recipes.NewEngine(st, orch)
	mon := monitor.NewCollector(orch)
	cm := certs.NewManager(cfg, st, runner)
	ing := ingress.NewManager(cfg, st, orch, esc)
	pm := portmgr.NewManager(cfg, st, orch, esc)
	rec.SetPortManager(pm)
	rt := umbramuxruntime.NewManager(cfg, st, orch, cm)
	tm := traffic.NewManager(cfg, st, orch, esc)
	rt.SetTrafficManager(tm)
	sec := security.NewEvaluator(cfg, st, orch, esc, nil)
	srv := api.NewServer(cfg, st, reg, orch, esc, rec, mon, cm, ing, pm, rt)
	srv.SetFeatureRouter(featurecompat.NewInProcessRouter(cfg, st, orch, sec))
	srv.SetTrafficManager(tm)
	srv.SetUIHandler(webui.Handler())
	return &testStack{
		cfg: cfg, store: st, reg: reg, orch: orch, esc: esc, rec: rec,
		certs: cm, ingress: ing, portMgr: pm, runtime: rt, security: sec, traffic: tm, srv: srv, runner: runner,
	}
}

func TestRegistryAndDockerOrchestration(t *testing.T) {
	ts := newTestStack(t)
	reg, orch, esc, runner := ts.reg, ts.orch, ts.esc, ts.runner

	all := reg.List("")
	if len(all) < 25 {
		t.Fatalf("expected >=25 registered modules, got %d", len(all))
	}

	inst, err := orch.CreateInstance(docker.CreateInstanceRequest{
		Name:      "sb-main",
		ModuleID:  "sing-box",
		PinnedTag: "v1.10.7",
	})
	if err != nil {
		t.Fatalf("CreateInstance: %v", err)
	}
	if inst.ManagementMode != model.ModeManaged {
		t.Fatalf("expected managed mode, got %s", inst.ManagementMode)
	}
	if inst.CreatedAt.IsZero() || inst.UpdatedAt.IsZero() {
		t.Fatalf("expected non-zero timestamps on newly created instance")
	}

	ctx := context.Background()
	if _, err := orch.Start(ctx, inst.ID); err != nil {
		t.Fatalf("Start: %v", err)
	}
	containers, err := orch.ListContainers(ctx, true)
	if err != nil || len(containers) != 1 || containers[0].CPUPercent != "0.42%" {
		t.Fatalf("expected docker stats enrichment, got %+v (err=%v)", containers, err)
	}
	valRes, err := orch.Validate(ctx, inst.ID)
	if err != nil || !valRes.Valid {
		t.Fatalf("Validate failed: %v %+v", err, valRes)
	}

	if _, err := esc.WriteFile(inst.ID, "config.json", "{}", "test", false); err == nil {
		t.Fatalf("expected managed-mode write error")
	}
	if _, err := esc.SetMode(inst.ID, model.ModeUnlocked); err != nil {
		t.Fatalf("SetMode unlock: %v", err)
	}
	diff, err := esc.WriteFile(inst.ID, "config.json", "{\"log\":{\"level\":\"debug\"}}\n", "debug tweak", false)
	if err != nil {
		t.Fatalf("WriteFile unlocked: %v", err)
	}
	if !strings.Contains(diff, "+{\"log\":{\"level\":\"debug\"}}") {
		t.Fatalf("unexpected diff:\n%s", diff)
	}

	snaps := orch.CollectInstanceFiles(inst.ID)
	if !strings.Contains(snaps["config.json"], "debug") {
		t.Fatalf("expected updated config on disk")
	}
	if err := esc.ResetDefault(inst.ID); err != nil {
		t.Fatalf("ResetDefault: %v", err)
	}
	restored, err := esc.ReadFile(inst.ID, "config.json")
	if err != nil || !strings.Contains(restored, "vless-in") {
		t.Fatalf("expected default config after ResetDefault, got: %s", restored)
	}
	if len(runner.calls) == 0 {
		t.Fatalf("expected docker commands to be invoked")
	}
}

func TestRecipesAndExporters(t *testing.T) {
	ts := newTestStack(t)
	rec := ts.rec
	ctx := context.Background()

	res, err := rec.Apply(ctx, model.RecipeDeployRequest{
		RecipeID: "vvr",
		Domain:   "node.example.com",
		Port:     443,
	}, true)
	if err != nil {
		t.Fatalf("Apply vvr: %v", err)
	}
	if len(res.Instances) != 1 || len(res.Nodes) != 1 {
		t.Fatalf("unexpected vvr result: %+v", res)
	}
	if res.Instances[0].Status != model.StatusRunning {
		t.Fatalf("expected refreshed instance status=running after autoStart, got %s", res.Instances[0].Status)
	}
	link, err := exporter.ShareLink(res.Nodes[0])
	if err != nil || !strings.HasPrefix(link, "vless://") || !strings.Contains(link, "security=reality") {
		t.Fatalf("invalid vless reality link: %s (err=%v)", link, err)
	}

	_, clashYAML, err := exporter.RenderSubscription("clash", res.Nodes)
	if err != nil || !strings.Contains(clashYAML, "reality-opts:") {
		t.Fatalf("invalid clash yaml: %v\n%s", err, clashYAML)
	}
	_, sbJSON, err := exporter.RenderSubscription("sing-box", res.Nodes)
	if err != nil || !strings.Contains(sbJSON, "\"public_key\"") {
		t.Fatalf("invalid sing-box sub: %v\n%s", err, sbJSON)
	}
}

func TestLegacyAnalyzeConvertAndImport(t *testing.T) {
	legacyCfg := `{
  "inbounds": [
    {
      "tag": "old-vless",
      "port": 443,
      "protocol": "vless",
      "settings": {
        "clients": [{"id": "11111111-1111-1111-1111-111111111111", "flow": "xtls-rprx-direct"}]
      },
      "streamSettings": {
        "network": "tcp",
        "security": "xtls"
      }
    },
    {
      "tag": "old-vmess",
      "port": 10086,
      "protocol": "vmess",
      "settings": {
        "clients": [{"id": "22222222-2222-2222-2222-222222222222", "alterId": 64}]
      },
      "streamSettings": {
        "network": "mkcp"
      }
    }
  ]
}`
	warns, err := legacy.AnalyzeConfig("sing-box", legacyCfg)
	if err != nil {
		t.Fatalf("AnalyzeConfig: %v", err)
	}
	if len(warns) < 4 {
		t.Fatalf("expected >=4 deprecation warnings, got %d: %+v", len(warns), warns)
	}

	rep, err := legacy.Convert("xray", "sing-box", legacyCfg)
	if err != nil {
		t.Fatalf("Convert xray->sing-box: %v", err)
	}
	if !strings.Contains(rep.Converted, "xtls-rprx-vision") {
		t.Fatalf("expected auto-upgraded vision flow in sing-box output:\n%s", rep.Converted)
	}

	xuiDump := `[{"remark":"3x-node","port":8443,"protocol":"vless","settings":"{\"clients\":[{\"id\":\"33333333-3333-3333-3333-333333333333\"}]}","streamSettings":"{\"network\":\"ws\",\"security\":\"tls\",\"wsSettings\":{\"path\":\"/ws\"}}"}]`
	imp, err := legacy.ImportLegacyInbounds("3x-ui", xuiDump, "198.51.100.10")
	if err != nil {
		t.Fatalf("ImportLegacyInbounds: %v", err)
	}
	if len(imp.Nodes) != 1 || imp.Nodes[0].Path != "/ws" {
		t.Fatalf("unexpected imported nodes: %+v", imp.Nodes)
	}
}

func TestHTTPAPIEndToEnd(t *testing.T) {
	st := newTestStack(t)
	cfg, srv := st.cfg, st.srv
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/healthz")
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("/healthz failed: %v %v", err, resp)
	}

	resp, _ = http.Get(ts.URL + "/api/v1/modules")
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected stealth 404 without Authorization header, got %d", resp.StatusCode)
	}
	badReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/modules", nil)
	badReq.Header.Set("Authorization", "Bearer invalid-key")
	badResp, _ := http.DefaultClient.Do(badReq)
	if badResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 with invalid bearer key, got %d", badResp.StatusCode)
	}
	badResp.Body.Close()

	payload := []byte(`{"recipe_id":"hy2","domain":"hy2.example.com","port":443,"auto_start":false}`)
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/recipes/deploy", bytes.NewReader(payload))
	req.Header.Set("Authorization", "Bearer "+cfg.APIToken)
	req.Header.Set("Content-Type", "application/json")
	resp, err = http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("recipe deploy failed: %v status=%d", err, resp.StatusCode)
	}
	var deployOut map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&deployOut)
	if deployOut["recipe_id"] != "hy2" {
		t.Fatalf("unexpected deploy payload: %+v", deployOut)
	}

	resp, err = http.Get(ts.URL + cfg.EffectiveSubPath() + "/" + cfg.SubToken + "/clash")
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("subscription fetch failed: %v status=%v", err, resp)
	}
	subBody, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(subBody), "type: hysteria2") {
		t.Fatalf("expected hysteria2 proxy in clash sub, got:\n%s", string(subBody))
	}

	nodesRaw, _ := json.Marshal(deployOut["nodes"])
	var deployedNodes []model.ProxyNode
	_ = json.Unmarshal(nodesRaw, &deployedNodes)
	if len(deployedNodes) == 0 {
		t.Fatalf("expected deployed node for hy2")
	}
	qrReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/nodes/"+deployedNodes[0].ID+"/qr.svg", nil)
	qrReq.Header.Set("Authorization", "Bearer "+cfg.APIToken)
	resp, err = http.DefaultClient.Do(qrReq)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("qr.svg endpoint failed: %v", err)
	}
	svgBody, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(svgBody), "<svg ") {
		t.Fatalf("expected valid SVG payload, got: %s", string(svgBody))
	}
}

func TestQRCodeAndSelfSignedCert(t *testing.T) {
	uri := "vless://499cf4dd-c358-40ca-9193-207401d71fa3@198.51.100.153:443?encryption=none&flow=xtls-rprx-vision&fp=chrome&pbk=hYK3aRG668fqriNN_xElyNNJLmkfh7hNo7lh4dcCaSg&security=reality&sid=3608accb&sni=www.microsoft.com&type=tcp#UMX-VVR-test"
	qr, err := qrcode.Encode(uri)
	if err != nil {
		t.Fatalf("qrcode.Encode: %v", err)
	}
	if qr.Version < 7 || qr.Size != qr.Version*4+17 {
		t.Fatalf("unexpected QR version/size: v%d size=%d", qr.Version, qr.Size)
	}
	term := qr.ToTerminal()
	if !strings.Contains(term, "█") || !strings.Contains(term, "\n") {
		t.Fatalf("unexpected terminal QR output")
	}
	svg := qr.ToSVG(4)
	if !strings.HasPrefix(svg, "<svg ") || !strings.HasSuffix(svg, "</svg>") {
		t.Fatalf("invalid SVG output")
	}

	certDir := t.TempDir()
	certPath, keyPath, created, notAfter, err := netutil.EnsureSelfSignedCert(certDir, "198.51.100.153")
	if err != nil || !created || certPath == "" || keyPath == "" || notAfter.IsZero() {
		t.Fatalf("EnsureSelfSignedCert failed: created=%v err=%v", created, err)
	}

	_, _, created2, _, err := netutil.EnsureSelfSignedCert(certDir, "198.51.100.153")
	if err != nil || created2 {
		t.Fatalf("expected second EnsureSelfSignedCert to reuse cert, created2=%v err=%v", created2, err)
	}
}

func TestStepBCertsSNIWebrootRuntimeAndSQLite(t *testing.T) {
	st := newTestStack(t)
	ctx := context.Background()

	tmpCertDir := t.TempDir()
	certFile, keyFile, _, _, err := netutil.EnsureSelfSignedCert(tmpCertDir, "edge.example.com")
	if err != nil {
		t.Fatalf("seed self-signed cert: %v", err)
	}
	certPEM, _ := os.ReadFile(certFile)
	keyPEM, _ := os.ReadFile(keyFile)
	uploaded, err := st.certs.UploadCustom("edge.example.com", string(certPEM), string(keyPEM))
	if err != nil || uploaded.Provider != "custom" || uploaded.NotAfter.IsZero() {
		t.Fatalf("UploadCustom failed: %+v err=%v", uploaded, err)
	}
	if _, err := st.certs.UploadCustom("bad.example.com", "invalid", "invalid"); err == nil {
		t.Fatalf("expected invalid PEM rejection")
	}

	acmeCert, _, err := st.certs.IssueACME(ctx, certs.ACMERequest{
		Domain:    "acme.example.com",
		Email:     "ops@example.com",
		Challenge: "webroot",
	})
	if err != nil || acmeCert.Provider != "acme" || !acmeCert.AutoRenew {
		t.Fatalf("IssueACME failed: %+v err=%v", acmeCert, err)
	}
	statuses := st.certs.ListWithStatus()
	if len(statuses) != 2 || statuses[0].DaysLeft <= 0 {
		t.Fatalf("unexpected cert statuses: %+v", statuses)
	}

	_, err = st.orch.CreateInstance(docker.CreateInstanceRequest{Name: "xray-node", ModuleID: "xray"})
	if err != nil {
		t.Fatalf("create xray-node: %v", err)
	}
	_ = st.store.UpsertSNIRoute(model.SNIRoute{
		ID: "sni-1", Domain: "proxy.example.com", Port: 443, TargetType: "instance", Target: "xray-node", Enabled: true,
	})
	_ = st.store.UpsertSNIRoute(model.SNIRoute{
		ID: "sni-2", Domain: "sock.example.com", Port: 443, TargetType: "unix_socket", Target: "vless.sock", Enabled: true,
	})
	syncRes, err := st.ingress.SyncNginxRouter(ctx, "", true)
	if err != nil || !syncRes.Validation.Valid || !syncRes.Reloaded {
		t.Fatalf("SyncNginxRouter failed: %+v err=%v", syncRes, err)
	}
	if !strings.Contains(syncRes.Config, "proxy.example.com umbramux-xray-node:8443;") ||
		!strings.Contains(syncRes.Config, "sock.example.com unix:/run/umbramux/vless.sock;") {
		t.Fatalf("unexpected rendered SNI nginx.conf:\n%s", syncRes.Config)
	}
	if _, err := st.ingress.ApplyTemplate("corporate-cloud", "Acme Cloud"); err != nil {
		t.Fatalf("ApplyTemplate: %v", err)
	}
	if err := st.ingress.WriteWebrootFile("../escape.txt", []byte("nope")); err == nil {
		t.Fatalf("expected webroot path-traversal error")
	}

	pyInst, err := st.orch.CreateInstance(docker.CreateInstanceRequest{Name: "py-worker", ModuleID: "python"})
	if err != nil {
		t.Fatalf("create python instance: %v", err)
	}
	buildRes, err := st.runtime.BuildInstance(ctx, pyInst.ID)
	if err != nil || !buildRes.Success {
		t.Fatalf("BuildInstance failed: %+v err=%v", buildRes, err)
	}
	if err := umbramuxruntime.ValidateCron("*/5 0-23 * * 1-5"); err != nil {
		t.Fatalf("ValidateCron valid expr failed: %v", err)
	}
	if err := umbramuxruntime.ValidateCron("99 * * * *"); err == nil {
		t.Fatalf("expected invalid cron expression to fail")
	}
	if !umbramuxruntime.MatchesCron("*/15 12 * * *", time.Date(2026, 12, 15, 12, 30, 0, 0, time.UTC)) {
		t.Fatalf("expected cron match for 12:30")
	}
	job, err := st.runtime.AddCronJob(pyInst.ID, model.CronJob{
		Name: "tick", Schedule: "@hourly", Command: []string{"python", "main.py"}, Enabled: true,
	})
	if err != nil {
		t.Fatalf("AddCronJob: %v", err)
	}
	runRes, err := st.runtime.RunCronNow(ctx, pyInst.ID, job.ID)
	if err != nil || !runRes.Success {
		t.Fatalf("RunCronNow failed: %+v err=%v", runRes, err)
	}
	envUpdated, err := st.esc.SetEnv(pyInst.ID, map[string]string{"APP_ENV": "prod", "PORT": "8000"})
	if err != nil || envUpdated["APP_ENV"] != "prod" {
		t.Fatalf("SetEnv failed: %+v err=%v", envUpdated, err)
	}
	envRead, err := st.esc.GetEnv(pyInst.ID)
	if err != nil || envRead["PORT"] != "8000" {
		t.Fatalf("GetEnv failed: %+v err=%v", envRead, err)
	}

	fakeDB := filepath.Join(t.TempDir(), "x-ui.db")
	_ = os.WriteFile(fakeDB, []byte("SQLite format 3\x00"), 0o600)
	sqlRunner := &sqliteMockRunner{}
	impRes, err := legacy.ImportSQLiteDB(ctx, sqlRunner, "docker", fakeDB, "10.0.0.1")
	if err != nil || len(impRes.Nodes) != 1 || impRes.Nodes[0].Port != 2096 {
		t.Fatalf("ImportSQLiteDB failed: %+v err=%v", impRes, err)
	}
}

type sqliteMockRunner struct{}

func (sqliteMockRunner) Run(_ context.Context, _ string, _ string, _ ...string) (string, error) {
	return `[{"id":1,"remark":"3x-sqlite","port":2096,"protocol":"vless","settings":"{\"clients\":[{\"id\":\"44444444-4444-4444-4444-444444444444\"}]}","stream_settings":"{\"network\":\"ws\",\"security\":\"tls\",\"wsSettings\":{\"path\":\"/xui\"}}"}]`, nil
}

func (sqliteMockRunner) Stream(_ context.Context, _ string, _, _ io.Writer, _ string, _ ...string) error {
	return nil
}

func TestEditionRPRXScoringProbeAndBackup(t *testing.T) {
	st := newTestStack(t)
	ctx := context.Background()

	stdMods := st.reg.ListByEdition("", config.EditionStandard)
	if len(stdMods) != 13 {
		t.Fatalf("expected exactly 13 standard modules in v0.5.8, got %d: %+v", len(stdMods), stdMods)
	}
	xraySpec, ok := st.reg.Get("xray")
	if !ok || xraySpec.DefaultTag != "latest" {
		t.Fatalf("expected modern xray default tag latest in v0.2.5, got %+v", xraySpec)
	}
	sbSpec, ok := st.reg.Get("sing-box")
	if !ok || sbSpec.DefaultTag != "v1.10.7" {
		t.Fatalf("expected pinned sing-box tag v1.10.7, got %+v", sbSpec)
	}

	st.cfg.PanelMode = config.PanelModeRandomHighPort
	st.cfg.PanelTLSTier = config.TLSTierNone
	st.cfg.ListenAddr = "0.0.0.0:20530"

	decoyCfg := `{"inbounds":[{"tag":"cn-block-decoy","port":8443,"protocol":"vless"}],"outbounds":[{"protocol":"freedom"}]}`
	_, err := st.orch.CreateInstance(docker.CreateInstanceRequest{
		Name: "xray-raw", ModuleID: "xray", Files: map[string]string{"config.json": decoyCfg},
	})
	if err != nil {
		t.Fatalf("CreateInstance xray-raw: %v", err)
	}
	_ = st.store.UpsertNode(model.ProxyNode{ID: "n1", Tag: "n1", Protocol: "vless", Address: "198.51.100.10", Port: 8443, Security: "reality", SNI: "www.bing.com"})
	_ = st.store.UpsertNode(model.ProxyNode{ID: "n2", Tag: "n2", Protocol: "vless", Address: "198.51.100.10", Port: 9443, Security: "reality", SNI: "www.bing.com"})

	rep := st.security.EvaluateRPRX(ctx, true)

	if rep.TotalScore != 110 {
		t.Fatalf("expected exact RPRX score 110, got %d (items=%+v)", rep.TotalScore, rep.Items)
	}

	if err := st.security.HardenPanelLocalhost(); err != nil {
		t.Fatalf("HardenPanelLocalhost: %v", err)
	}
	updated, err := st.security.HardenBanCN()
	if err != nil || len(updated) != 1 {
		t.Fatalf("HardenBanCN failed: updated=%v err=%v", updated, err)
	}
	repAfter := st.security.EvaluateRPRX(ctx, true)
	if repAfter.TotalScore != 20 || repAfter.Level != "low" {
		t.Fatalf("expected RPRX score 20 (low) after hardening, got %d (%s): %+v", repAfter.TotalScore, repAfter.Level, repAfter.Items)
	}

	if _, err := probe.RunRiskyChinaPing(ctx, st.runner, false); err == nil {
		t.Fatalf("expected RunRiskyChinaPing to refuse when confirmed=false")
	}

	archive := filepath.Join(t.TempDir(), "backup.tar.gz")
	exported, err := security.ExportBackup(st.cfg.DataDir, archive)
	if err != nil || exported < 2 {
		t.Fatalf("ExportBackup failed: count=%d err=%v", exported, err)
	}
	restoreDir := t.TempDir()
	restored, err := security.RestoreBackup(archive, restoreDir)
	if err != nil || restored != exported {
		t.Fatalf("RestoreBackup mismatch: exported=%d restored=%d err=%v", exported, restored, err)
	}
}

func TestSelfAudit2AdversarialDefaultsAndEdgeCases(t *testing.T) {
	ctx := context.Background()

	fresh := newTestStack(t)
	if !fresh.cfg.UsesTLS() || fresh.cfg.PanelTLSTier != config.TLSTierSelfSigned {
		t.Fatalf("fresh install must default to self-signed HTTPS, got mode=%s tls=%s", fresh.cfg.PanelMode, fresh.cfg.PanelTLSTier)
	}
	if _, err := fresh.rec.Apply(ctx, model.RecipeDeployRequest{RecipeID: "vvr", Domain: "198.51.100.153", Port: 443}, false); err != nil {
		t.Fatalf("Apply default vvr: %v", err)
	}
	if _, err := fresh.rec.Apply(ctx, model.RecipeDeployRequest{RecipeID: "hy2", Domain: "198.51.100.153", Port: 443}, false); err != nil {
		t.Fatalf("Apply default hy2: %v", err)
	}
	vvtRes, err := fresh.rec.Apply(ctx, model.RecipeDeployRequest{RecipeID: "vvt", Domain: "edge.example.com", Port: 443}, false)
	if err != nil {
		t.Fatalf("Apply default vvt: %v", err)
	}
	for _, n := range vvtRes.Nodes {
		if n.Port != 443 {
			t.Fatalf("expected all VVT nodes behind Nginx on port 443, got %s port=%d", n.Tag, n.Port)
		}
	}
	repSelfVVT := fresh.security.EvaluateRPRX(ctx, true)
	if repSelfVVT.TotalScore != 10 {
		t.Fatalf("expected +10 RPRX penalty for self-signed VVT fallback, got %d: %+v", repSelfVVT.TotalScore, repSelfVVT.Items)
	}

	cPath, kPath, _, _, err := netutil.EnsureSelfSignedCert(fresh.cfg.CertsDir(), "edge.example.com")
	if err != nil {
		t.Fatalf("EnsureSelfSignedCert edge.example.com: %v", err)
	}
	cRaw, _ := os.ReadFile(cPath)
	kRaw, _ := os.ReadFile(kPath)
	if _, err := fresh.certs.UploadCustom("edge.example.com", string(cRaw), string(kRaw)); err != nil {
		t.Fatalf("UploadCustom edge.example.com: %v", err)
	}
	repFresh := fresh.security.EvaluateRPRX(ctx, true)
	if repFresh.TotalScore != 0 {
		t.Fatalf("expected ZERO avoidable RPRX points once VVT has non-self-signed cert, got %d: %+v", repFresh.TotalScore, repFresh.Items)
	}

	cleanEval := security.NewEvaluator(fresh.cfg, fresh.store, fresh.orch, fresh.esc, func(_ context.Context, ip string) (*security.IPGeoInfo, error) {
		return &security.IPGeoInfo{IP: ip, CountryCode: "US", ASN: "AS15169", Org: "Google LLC", ISP: "Google"}, nil
	})
	repClean := cleanEval.EvaluateRPRXWithInputs(ctx, "9.9.9.9",
		&security.IPGeoInfo{IP: "9.9.9.9", CountryCode: "CH", ASN: "AS204731", Org: "Bit7 Cloud AG", ISP: "Bit7"},
		[]string{"8.8.8.8"}, false)
	if repClean.TotalScore != 0 {
		t.Fatalf("expected 0 for AS204731/Bit7 + non-CN SSH, got %d: %+v", repClean.TotalScore, repClean.Items)
	}

	hotEval := security.NewEvaluator(fresh.cfg, fresh.store, fresh.orch, fresh.esc, func(_ context.Context, ip string) (*security.IPGeoInfo, error) {
		return &security.IPGeoInfo{IP: ip, CountryCode: "CN", ASN: "AS4134", Org: "ChinaNet", ISP: "China Telecom"}, nil
	})
	repHot := hotEval.EvaluateRPRXWithInputs(ctx, "198.51.100.153",
		&security.IPGeoInfo{IP: "198.51.100.153", CountryCode: "US", ASN: "AS20473", Org: "The Constant Company, LLC", ISP: "Vultr"},
		[]string{"114.114.114.114"}, false)
	if repHot.TotalScore != 80 || repHot.Level != "high" {
		t.Fatalf("expected 80 (50 hot_dc + 30 cn_ssh, level=high), got %d (%s): %+v", repHot.TotalScore, repHot.Level, repHot.Items)
	}

	failGeoEval := security.NewEvaluator(fresh.cfg, fresh.store, fresh.orch, fresh.esc, func(_ context.Context, _ string) (*security.IPGeoInfo, error) {
		return nil, io.EOF
	})
	repFailGeo := failGeoEval.EvaluateRPRXWithInputs(ctx, "9.9.9.9", nil, []string{"198.51.100.10"}, false)
	if !repFailGeo.Items[3].Indeterminate {
		t.Fatalf("expected Dim 4 Indeterminate=true when all GeoIP lookups fail, got %+v", repFailGeo.Items[3])
	}

	st2 := newTestStack(t)
	customXray := `{"inbounds":[{"port":8443,"protocol":"vless"}],"outbounds":[{"protocol":"freedom","tag":"direct"},{"protocol":"blackhole","tag":"blocked"}]}`
	_, err = st2.orch.CreateInstance(docker.CreateInstanceRequest{
		Name: "xray-custom-bh", ModuleID: "xray", Files: map[string]string{"config.json": customXray},
	})
	if err != nil {
		t.Fatalf("create xray-custom-bh: %v", err)
	}
	if _, err := st2.security.HardenBanCN(); err != nil {
		t.Fatalf("HardenBanCN custom blackhole: %v", err)
	}
	cfgAfter, _ := st2.esc.ReadFile("xray-custom-bh", "config.json")
	if !strings.Contains(cfgAfter, `"outboundTag": "blocked"`) {
		t.Fatalf("expected HardenBanCN to reuse existing blackhole tag 'blocked', got:\n%s", cfgAfter)
	}

	_ = st2.security.HardenPanelLocalhost()
	if _, _, err := st2.security.HardenPanelSelfSignedHTTPS("203.0.113.10"); err != nil {
		t.Fatalf("HardenPanelSelfSignedHTTPS: %v", err)
	}
	if !strings.HasPrefix(st2.cfg.ListenAddr, "0.0.0.0:") || !strings.HasPrefix(st2.cfg.SubBaseURL, "https://203.0.113.10:") {
		t.Fatalf("unexpected panel addr/sub_base after HardenPanelSelfSignedHTTPS: %s / %s", st2.cfg.ListenAddr, st2.cfg.SubBaseURL)
	}

	st2.runner.calls = nil
	_ = probe.RunSpeedtest(ctx, st2.runner, "docker")
	if len(st2.runner.calls) == 0 || (!strings.Contains(st2.runner.calls[0], "speedtest") || strings.Contains(st2.runner.calls[0], "gists/speedtest-cli --simple")) {
		t.Fatalf("unexpected speedtest command invoked: %v", st2.runner.calls)
	}

	errRunner := &failingRunner{}
	pingRes, err := probe.RunRiskyChinaPing(ctx, errRunner, true)
	if err != nil || pingRes.Status != "unreachable" {
		t.Fatalf("expected unreachable status on failed ping, got status=%q err=%v", pingRes.Status, err)
	}
}

type failingRunner struct{}

func (failingRunner) Run(_ context.Context, _ string, _ string, _ ...string) (string, error) {
	return "", io.EOF
}

func (failingRunner) Stream(_ context.Context, _ string, _, _ io.Writer, _ string, _ ...string) error {
	return io.EOF
}

func TestSuperPortManagerAndActiveProbeWidget(t *testing.T) {
	st := newTestStack(t)
	ctx := context.Background()

	xrayInst, err := st.orch.CreateInstance(docker.CreateInstanceRequest{
		Name: "xray-443", ModuleID: "xray",
		Ports: []model.PortMapping{{HostPort: 443, ContainerPort: 8443, Protocol: "tcp"}},
	})
	if err != nil {
		t.Fatalf("create xray-443: %v", err)
	}
	origXrayCfg, _ := st.esc.ReadFile(xrayInst.ID, "config.json")

	if _, err := st.portMgr.SetPortMode(443, "tcp", model.PortModeScopedDomain, "", "drop", "", true); err != nil {
		t.Fatalf("SetPortMode 443/tcp: %v", err)
	}
	if _, err := st.portMgr.AddRule(443, "tcp", model.PortRule{
		Name: "bad-cidr", Enabled: true, SourceCIDRs: []string{"not-a-cidr"}, TargetType: "drop",
	}); err == nil {
		t.Fatalf("expected invalid CIDR rejection")
	}
	if _, err := st.portMgr.AddRule(443, "tcp", model.PortRule{
		Name: "xray-sni", Enabled: true, SNI: "node.example.com", TargetType: "instance", Target: xrayInst.ID,
	}); err != nil {
		t.Fatalf("AddRule xray-sni: %v", err)
	}
	st.cfg.PanelTLSDomain = "panel.example.com"
	if _, err := st.portMgr.AddRule(443, "tcp", model.PortRule{
		Name: "panel-443", Enabled: true, SNI: "panel.example.com", TargetType: "panel_backend",
	}); err != nil {
		t.Fatalf("AddRule panel-443: %v", err)
	}

	if _, err := st.portMgr.Apply(ctx, false, false); err == nil {
		t.Fatalf("expected conflict error when autoArbitrate=false")
	}
	applyRes, err := st.portMgr.Apply(ctx, true, true)
	if err != nil || !applyRes.Validation.Valid || len(applyRes.Demoted) != 1 {
		t.Fatalf("Apply with arbitration failed: %+v err=%v", applyRes, err)
	}
	if applyRes.Reloaded {
		t.Fatalf("expected Reloaded=false when neither embedded OuterRouter nor remote portd is active")
	}
	if !strings.Contains(applyRes.Config, "node.example.com umbramux-xray-443:8443;") ||
		!strings.Contains(applyRes.Config, "panel.example.com 127.0.0.1:8449;") ||
		!strings.Contains(applyRes.Config, "default umbramux_drop_blackhole;") {
		t.Fatalf("rendered Super Port Manager nginx.conf missing expected routes:\n%s", applyRes.Config)
	}
	afterXrayCfg, _ := st.esc.ReadFile(xrayInst.ID, "config.json")
	if afterXrayCfg != origXrayCfg {
		t.Fatalf("Super Port Manager MUST NOT modify proxy kernel internal config.json!")
	}

	now := time.Now().UTC().Format(time.RFC3339)
	streamLogs := strings.Join([]string{
		now + "|::ffff:203.0.113.10|443|TCP|-|-|400|128|0|0.120|umbramux_drop_blackhole",
		now + "|203.0.113.10|443|TCP|random-spoof.invalid|-|200|200|0|0.150|umbramux_drop_blackhole",
		now + "|203.0.113.10|443|TCP|-|-|400|64|0|0.080|umbramux_drop_blackhole",
		now + "|203.0.113.10|443|TCP|-|-|400|64|0|0.090|umbramux_drop_blackhole",
		now + "|203.0.113.10|443|TCP|-|-|400|64|0|0.070|umbramux_drop_blackhole",
		now + "|198.51.100.20|443|TCP|node.example.com|h2|200|50000|120000|12.400|umbramux-xray-443:8443",
	}, "\n") + "\n"
	httpLogs := strings.Join([]string{
		now + "|203.0.113.10|80|198.51.100.153|GET|/xui/login|404|0|zgrab/0.x",
		now + "|198.51.100.99|80|198.51.100.153|GET|/.env|444|0|CensysInspect/1.1",
	}, "\n") + "\n"
	_ = os.WriteFile(filepath.Join(st.cfg.LogsDir(), "port-gateway-stream.log"), []byte(streamLogs), 0o644)
	_ = os.WriteFile(filepath.Join(st.cfg.LogsDir(), "port-gateway-http.log"), []byte(httpLogs), 0o644)

	assess := st.portMgr.AssessActiveProbes(24)
	if !assess.LogsAvailable || assess.TotalConnections != 8 || assess.UniqueSuspects != 2 {
		t.Fatalf("unexpected probe assessment totals: %+v", assess)
	}
	if assess.BySignature["bare_ip_sni"] < 4 || assess.BySignature["protocol_probe"] < 4 ||
		assess.BySignature["burst_replay"] < 1 || assess.BySignature["panel_scan"] < 2 || assess.BySignature["scanner_ua"] < 2 {
		t.Fatalf("missing expected probe signatures: %+v", assess.BySignature)
	}
	if assess.ThreatLevel != "under_probe" && assess.ThreatLevel != "probed" {
		t.Fatalf("expected high threat level under active probe burst, got %s (%d)", assess.ThreatLevel, assess.IntensityScore)
	}

	for _, s := range assess.TopSuspects {
		if s.IP == "198.51.100.20" {
			t.Fatalf("legitimate known-SNI client falsely flagged as suspect!")
		}
	}
	widget := assess.RenderWidget()
	if !strings.Contains(widget, "Active Probe Watch Assessment Widget") || !strings.Contains(widget, "203.0.113.10") {
		t.Fatalf("unexpected widget output:\n%s", widget)
	}

	ts := httptest.NewServer(st.srv.Handler())
	defer ts.Close()
	wReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/ports/active-probes?format=widget", nil)
	wReq.Header.Set("Authorization", "Bearer "+st.cfg.APIToken)
	resp, err := http.DefaultClient.Do(wReq)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /ports/active-probes widget failed: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(body), "203.0.113.10") {
		t.Fatalf("API widget missing suspect IP: %s", string(body))
	}
}

func TestVVRCustomUUIDHy2SNISyncObfsCertShareDoctorAndI18n(t *testing.T) {
	st := newTestStack(t)
	ctx := context.Background()

	customUID := "11111111-2222-4333-8444-555555555555"
	if _, err := st.rec.Apply(ctx, model.RecipeDeployRequest{
		RecipeID: "vvr", Domain: "192.0.2.63", CustomUUID: "not-a-uuid",
	}, false); err == nil {
		t.Fatalf("expected invalid custom UUID rejection")
	}
	vvrRes, err := st.rec.Apply(ctx, model.RecipeDeployRequest{
		RecipeID: "vvr", Domain: "192.0.2.63", SNI: "www.apple.com", CustomUUID: customUID, Port: 443,
	}, false)
	if err != nil || len(vvrRes.Nodes) != 1 || vvrRes.Nodes[0].UUID != customUID || vvrRes.Nodes[0].SNI != "www.apple.com" {
		t.Fatalf("unexpected custom-UUID VVR deploy result: %+v err=%v", vvrRes, err)
	}

	hy2Res, err := st.rec.Apply(ctx, model.RecipeDeployRequest{
		RecipeID:       "hy2",
		Domain:         "192.0.2.63",
		SNI:            "www.apple.com",
		Port:           443,
		CustomPassword: "MyStrongPassword123",
		EnableObfs:     true,
		ObfsPassword:   "MyObfsSecret456",
	}, false)
	if err != nil || len(hy2Res.Nodes) != 1 {
		t.Fatalf("Apply paired hy2 failed: %+v err=%v", hy2Res, err)
	}
	hy2Node := hy2Res.Nodes[0]
	if hy2Node.Address != "192.0.2.63" || hy2Node.SNI != "www.apple.com" {
		t.Fatalf("expected Address=192.0.2.63 and synced SNI=www.apple.com, got addr=%s sni=%s", hy2Node.Address, hy2Node.SNI)
	}
	if hy2Node.Extra["obfs"] != "salamander" || hy2Node.Extra["obfs-password"] != "MyObfsSecret456" {
		t.Fatalf("expected Salamander obfs metadata in ProxyNode.Extra, got %+v", hy2Node.Extra)
	}
	hy2Cfg, err := st.esc.ReadFile(hy2Res.Instances[0].ID, "config.yaml")
	if err != nil || !strings.Contains(hy2Cfg, "type: salamander") || !strings.Contains(hy2Cfg, "MyObfsSecret456") || !strings.Contains(hy2Cfg, "/etc/umbramux/certs/www.apple.com/fullchain.pem") {
		t.Fatalf("unexpected Hysteria 2 config.yaml:\n%s", hy2Cfg)
	}

	hy2Link, err := exporter.ShareLink(hy2Node)
	if err != nil || !strings.Contains(hy2Link, "sni=www.apple.com") || !strings.Contains(hy2Link, "obfs=salamander") || !strings.Contains(hy2Link, "obfs-password=MyObfsSecret456") {
		t.Fatalf("hy2 share link missing SNI or obfs params: %s (err=%v)", hy2Link, err)
	}
	_, clashOut, _ := exporter.RenderSubscription("clash", []model.ProxyNode{hy2Node})
	if !strings.Contains(clashOut, "obfs: salamander") || !strings.Contains(clashOut, "obfs-password: \"MyObfsSecret456\"") {
		t.Fatalf("Clash YAML missing Salamander obfs:\n%s", clashOut)
	}
	_, sbOut, _ := exporter.RenderSubscription("sing-box", []model.ProxyNode{hy2Node})
	if !strings.Contains(sbOut, "\"salamander\"") || !strings.Contains(sbOut, "\"MyObfsSecret456\"") {
		t.Fatalf("Sing-box JSON missing Salamander obfs:\n%s", sbOut)
	}

	_, err = st.rec.Apply(ctx, model.RecipeDeployRequest{RecipeID: "vvt", Domain: "edge.example.com", Port: 443}, false)
	if err != nil {
		t.Fatalf("Apply vvt: %v", err)
	}
	if _, dupErr := st.rec.Apply(ctx, model.RecipeDeployRequest{
		RecipeID: "hy2", Domain: "edge.example.com", SNI: "edge.example.com", SharedCertHost: "edge.example.com", Port: 443,
	}, false); dupErr == nil {
		t.Fatalf("expected second Hysteria 2 on occupied UDP 443 to be rejected cleanly")
	}
	hy2Shared, err := st.rec.Apply(ctx, model.RecipeDeployRequest{
		RecipeID: "hy2", Domain: "edge.example.com", SNI: "edge.example.com", SharedCertHost: "edge.example.com", Port: 8443,
	}, false)
	if err != nil {
		t.Fatalf("Apply shared-cert hy2: %v", err)
	}
	reused := false
	for _, sg := range hy2Shared.Stages {
		if sg.Stage == "tls-cert" && strings.Contains(sg.Message, "Reusing shared X.509 cert/key") {
			reused = true
		}
	}
	if !reused {
		t.Fatalf("expected Hysteria 2 to reuse VVT's Cert Center X.509 cert, stages=%+v", hy2Shared.Stages)
	}

	st.cfg.ConfigVersion = "0.1.0"
	st.cfg.PanelMode = "broken_mode"
	st.cfg.Initialized = true
	_ = st.store.UpsertNode(model.ProxyNode{ID: "node-orphan", InstanceID: "ghost-inst", Protocol: "vless", Address: "198.51.100.10", Port: 443})
	docBefore := security.DiagnoseConfig(st.cfg, st.store, true)
	if docBefore.Healthy || len(docBefore.Issues) < 3 {
		t.Fatalf("expected Doctor to flag >=3 issues, got %+v", docBefore)
	}
	docAfter, actions, err := security.RepairConfig(st.cfg, st.store, true)
	if err != nil || !docAfter.Healthy || len(actions) < 3 {
		t.Fatalf("expected RepairConfig to restore healthy state, after=%+v actions=%v err=%v", docAfter, actions, err)
	}

	for _, key := range []string{"sec_1x", "sec_2x", "sec_3x", "sec_4x", "sec_5x", "sec_6x", "sec_7x", "sec_8x", "sec_9x", "m_82", "m_90", "m_91", "m_00"} {
		en := i18n.T("en", key)
		if en == "" || en == key {
			t.Fatalf("i18n key %q missing English translation: en=%q", key, en)
		}
	}
	enWidget := st.portMgr.AssessActiveProbes(24).RenderWidgetLang("en")
	if !strings.Contains(enWidget, "Active Probe Watch Assessment Widget") {
		t.Fatalf("expected clean English probe widget:\n%s", enWidget)
	}

	bbr := security.GetBBRStatus()
	if bbr.OS == "" || bbr.SysctlConfigPath == "" {
		t.Fatalf("unexpected BBR status: %+v", bbr)
	}

	ts := httptest.NewServer(st.srv.Handler())
	defer ts.Close()
	dReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/diagnostics/disclaimer", nil)
	dReq.Header.Set("Authorization", "Bearer "+st.cfg.APIToken)
	dResp, err := http.DefaultClient.Do(dReq)
	if err != nil || dResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /diagnostics/disclaimer failed: %v", err)
	}
	dBody, _ := io.ReadAll(dResp.Body)
	dResp.Body.Close()
	if !strings.Contains(string(dBody), "disclaimer") || !strings.Contains(string(dBody), "speedtest_warning") {
		t.Fatalf("unexpected disclaimer payload: %s", string(dBody))
	}

	ntReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/diagnostics/nexttrace", bytes.NewReader([]byte(`{"confirm_risk":false}`)))
	ntReq.Header.Set("Authorization", "Bearer "+st.cfg.APIToken)
	ntResp, err := http.DefaultClient.Do(ntReq)
	if err != nil || ntResp.StatusCode != http.StatusPreconditionRequired {
		t.Fatalf("expected 428 PreconditionRequired for unconfirmed NextTrace, got %v %v", ntResp, err)
	}
	ntResp.Body.Close()
}

func TestStandardEditionVPNsAndCoreBugfixes(t *testing.T) {
	st := newTestStack(t)
	ctx := context.Background()

	for _, id := range []string{"xray", "sing-box", "hysteria2", "naiveproxy", "wireguard", "nginx", "caddy", "camouflage-static", "python", "nodejs", "golang", "bash", "redis"} {
		spec, ok := st.reg.Get(id)
		if !ok || spec.Edition != config.EditionStandard {
			t.Fatalf("expected %q in standard edition, got ok=%v edition=%q", id, ok, spec.Edition)
		}
	}
	for _, id := range []string{"rust", "cpp", "mariadb", "mysql", "postgres", "openvpn", "xray-prepqc"} {
		spec, ok := st.reg.Get(id)
		if !ok || spec.Edition != config.EditionFull {
			t.Fatalf("expected %q in full edition, got ok=%v edition=%q", id, ok, spec.Edition)
		}
	}
	ovpnSpec, ok := st.reg.Get("openvpn")
	if !ok || ovpnSpec.Edition != config.EditionFull {
		t.Fatalf("expected openvpn in full edition, got %+v", ovpnSpec)
	}
	preSpec, ok := st.reg.Get("xray-prepqc")
	if !ok || preSpec.Edition != config.EditionFull || preSpec.DefaultTag != "26.3.27" {
		t.Fatalf("expected xray-prepqc (26.3.27) in full edition, got %+v", preSpec)
	}

	wgInst, err := st.orch.CreateInstance(docker.CreateInstanceRequest{Name: "wg-main", ModuleID: "wireguard"})
	if err != nil {
		t.Fatalf("CreateInstance wireguard: %v", err)
	}
	wgCompose, _ := st.esc.ReadFile(wgInst.ID, "docker-compose.yml")
	if !strings.Contains(wgCompose, "NET_ADMIN") || !strings.Contains(wgCompose, "SYS_MODULE") ||
		!strings.Contains(wgCompose, "net.ipv4.ip_forward=1") || !strings.Contains(wgCompose, "./config:/config") {
		t.Fatalf("wireguard compose missing VPN capabilities/sysctls/mounts:\n%s", wgCompose)
	}
	ovpnInst, err := st.orch.CreateInstance(docker.CreateInstanceRequest{Name: "ovpn-main", ModuleID: "openvpn"})
	if err != nil {
		t.Fatalf("CreateInstance openvpn: %v", err)
	}
	ovpnCompose, _ := st.esc.ReadFile(ovpnInst.ID, "docker-compose.yml")
	if !strings.Contains(ovpnCompose, "NET_ADMIN") || !strings.Contains(ovpnCompose, "/dev/net/tun:/dev/net/tun") ||
		!strings.Contains(ovpnCompose, "./openvpn:/etc/openvpn") {
		t.Fatalf("openvpn compose missing NET_ADMIN/tun/mounts:\n%s", ovpnCompose)
	}

	if _, err := st.orch.CreateInstance(docker.CreateInstanceRequest{Name: "naive-main", ModuleID: "naiveproxy"}); err != nil {
		t.Fatalf("CreateInstance naiveproxy: %v", err)
	}
	rep := st.security.EvaluateRPRX(ctx, true)
	for _, it := range rep.Items {
		if it.ID == "no_ban_cn" && it.Triggered {
			t.Fatalf("pure VPN / forward-proxy cores MUST NOT trigger false +40 no_ban_cn penalty: %+v", it)
		}
	}

	vvtRes, err := st.rec.Apply(ctx, model.RecipeDeployRequest{RecipeID: "vvt", Domain: "vvt.example.com", Port: 443}, false)
	if err != nil || len(vvtRes.Instances) != 1 || vvtRes.Instances[0].ModuleID != "xray" {
		t.Fatalf("Apply vvt failed: %+v err=%v", vvtRes, err)
	}
	if vvtRes.Instances[0].FallbackTarget != "umbramux-mid-nginx:80" || len(vvtRes.Nodes) != 1 || vvtRes.Nodes[0].Flow != "xtls-rprx-vision" {
		t.Fatalf("expected genuine Xray VLESS+Vision+TLS+Fallback VVT, got inst=%+v nodes=%+v", vvtRes.Instances[0], vvtRes.Nodes)
	}
	midInst, hasMid := st.store.GetInstance(portmgr.MidNginxInstanceID)
	if !hasMid || len(midInst.Ports) != 0 {
		t.Fatalf("expected decoupled internal-only mid-nginx (0 public host ports), got exists=%v ports=%+v", hasMid, midInst.Ports)
	}

	st.runner.calls = nil
	if _, err := st.orch.Validate(ctx, midInst.ID); err != nil {
		t.Fatalf("Validate mid-nginx: %v", err)
	}
	if len(st.runner.calls) == 0 || !strings.Contains(st.runner.calls[0], ":/etc/umbramux/certs:ro") {
		t.Fatalf("expected Validate() to mount /etc/umbramux/certs:ro, got: %v", st.runner.calls)
	}

	rustInst, err := st.orch.CreateInstance(docker.CreateInstanceRequest{Name: "rust-app", ModuleID: "rust"})
	if err != nil {
		t.Fatalf("CreateInstance rust: %v", err)
	}
	rustCompose, _ := st.esc.ReadFile(rustInst.ID, "docker-compose.yml")
	if !strings.Contains(rustCompose, "cargo run --release") {
		t.Fatalf("expected rust compose to include cargo run --release:\n%s", rustCompose)
	}
}

func TestHysteria2AutoGeoIPWorkingDirURIAndLanguageSlot(t *testing.T) {
	st := newTestStack(t)
	ctx := context.Background()

	hy2Res, err := st.rec.Apply(ctx, model.RecipeDeployRequest{
		RecipeID: "hy2", Domain: "203.0.113.201", SNI: "www.microsoft.com", Port: 443,
	}, false)
	if err != nil || len(hy2Res.Instances) != 1 || len(hy2Res.Nodes) != 1 {
		t.Fatalf("Apply hy2 failed: %+v err=%v", hy2Res, err)
	}
	hy2Cfg, _ := st.esc.ReadFile(hy2Res.Instances[0].ID, "config.yaml")
	if strings.Contains(hy2Cfg, "/tmp/geoip.dat") || strings.Contains(hy2Cfg, "/tmp/geosite.dat") {
		t.Fatalf("Hysteria 2 config.yaml must NOT hardcode nonexistent /tmp/geo*.dat paths:\n%s", hy2Cfg)
	}
	if !strings.Contains(hy2Cfg, "- reject(geoip:cn)") || !strings.Contains(hy2Cfg, "- direct(all)") {
		t.Fatalf("Hysteria 2 config.yaml missing expected ACL inline rules:\n%s", hy2Cfg)
	}

	hy2Compose, _ := st.esc.ReadFile(hy2Res.Instances[0].ID, "docker-compose.yml")
	if !strings.Contains(hy2Compose, `working_dir: "/var/lib/hysteria"`) || !strings.Contains(hy2Compose, "./data:/var/lib/hysteria") {
		t.Fatalf("Hysteria 2 compose missing working_dir or persistent data mount:\n%s", hy2Compose)
	}

	hy2Link, err := exporter.ShareLink(hy2Res.Nodes[0])
	if err != nil || !strings.Contains(hy2Link, "@203.0.113.201:443/?") {
		t.Fatalf("expected official hy2:// URI with '/?' separator, got: %s (err=%v)", hy2Link, err)
	}

	bareHy2, err := st.orch.CreateInstance(docker.CreateInstanceRequest{
		Name: "hy2-bare", ModuleID: "hysteria2",
		Files: map[string]string{"config.yaml": "listen: :443\nauth:\n  type: password\n  password: test\n"},
	})
	if err != nil {
		t.Fatalf("CreateInstance hy2-bare: %v", err)
	}
	if _, err := st.security.HardenBanCN(); err != nil {
		t.Fatalf("HardenBanCN hy2-bare: %v", err)
	}
	bareAfter, _ := st.esc.ReadFile(bareHy2.ID, "config.yaml")
	if strings.Contains(bareAfter, "/tmp/geoip.dat") || !strings.Contains(bareAfter, "- direct(all)") {
		t.Fatalf("HardenBanCN injected broken Hysteria 2 ACL:\n%s", bareAfter)
	}

	for _, key := range []string{"m_13", "press_enter_stay"} {
		en := i18n.T("en", key)
		if en == "" || en == key {
			t.Fatalf("i18n key %q missing English translation: en=%q", key, en)
		}
	}
}

func TestDockerManagerV2PortManagerV2HoppingBlueprintsAndVersioning(t *testing.T) {
	st := newTestStack(t)
	ctx := context.Background()

	mf := version.GetManifest()
	if mf.Master != config.Version || len(mf.Components) != 3 {
		t.Fatalf("unexpected 3-block version manifest: %+v", mf)
	}
	if len(mf.BuildDate) != 8 || strings.ContainsAny(mf.BuildDate, "-/. ") {
		t.Fatalf("BuildDate must be 8 digits YYYYMMDD with no separators, got %q", mf.BuildDate)
	}
	if strings.Contains(mf.Master, mf.BuildDate) {
		t.Fatalf("operational SemVer Master must NEVER include date suffix, got %q", mf.Master)
	}
	if !strings.Contains(version.FormatTable("zh-TW"), "umbramux-core") || !strings.Contains(version.FormatTable("en"), "umbramux-features") {
		t.Fatalf("version table missing expected 3-block component entries")
	}

	appInst, err := st.orch.CreateCustomImage(docker.CustomImageRequest{
		Name:         "my-alist",
		Image:        "ghcr.io/alist-org/alist:v3.40.0",
		Description:  "Personal cloud drive",
		InternalPort: 5244,
		Env:          map[string]string{"TZ": "UTC"},
	})
	if err != nil {
		t.Fatalf("CreateCustomImage: %v", err)
	}
	if appInst.UISchema != model.UISchemaDockerRaw || appInst.SourceType != model.SourceTypeCustomImage || len(appInst.Ports) != 0 {
		t.Fatalf("custom image must be docker_raw with 0 direct host ports by default, got: %+v", appInst)
	}

	if _, err := st.orch.PinTag(appInst.ID, "latest"); err != nil {
		t.Fatalf("PinTag on custom image failed: %v", err)
	}
	valRes, err := st.orch.Validate(ctx, appInst.ID)
	if err != nil || !valRes.Valid || !strings.Contains(valRes.Command, "compose") {
		t.Fatalf("Validate on custom image failed: %+v err=%v", valRes, err)
	}
	if err := st.esc.ResetDefault(appInst.ID); err != nil {
		t.Fatalf("ResetDefault on custom image failed: %v", err)
	}

	gotInst, _ := st.store.GetInstance(appInst.ID)
	gotInst.Env["MUTATED"] = "bad"
	gotInstAgain, _ := st.store.GetInstance(appInst.ID)
	if _, leaked := gotInstAgain.Env["MUTATED"]; leaked {
		t.Fatalf("store GetInstance returned shallow map reference; mutation leaked into store!")
	}

	userCompose := "services:\n  blog:\n    image: ghost:5-alpine\n    restart: unless-stopped\n"
	compInst, err := st.orch.CreateCustomCompose(docker.CustomComposeRequest{
		Name:         "my-blog",
		ComposeYAML:  userCompose,
		InternalPort: 2368,
	})
	if err != nil {
		t.Fatalf("CreateCustomCompose: %v", err)
	}
	if compInst.UISchema != model.UISchemaDockerRaw || compInst.ManagementMode != model.ModeUnlocked {
		t.Fatalf("expected custom_compose unlocked docker_raw, got %+v", compInst)
	}
	savedYAML, _ := st.esc.ReadFile(compInst.ID, "docker-compose.yml")
	overrideYAML, err := st.esc.ReadFile(compInst.ID, "docker-compose.override.yml")
	if err != nil || !strings.Contains(savedYAML, "ghost:5-alpine") || !strings.Contains(overrideYAML, "name: umbramux-net") {
		t.Fatalf("custom compose files unexpected: yml=%q override=%q err=%v", savedYAML, overrideYAML, err)
	}
	if err := st.esc.ResetDefault(compInst.ID); err == nil {
		t.Fatalf("expected ResetDefault on custom_compose to guide snapshot rollback instead of crashing")
	}

	targets := st.orch.InternalTargets()
	foundAlist, foundBlog := false, false
	for _, tgt := range targets {
		if tgt.InstanceID == "my-alist" && tgt.Address == "umbramux-my-alist:5244" {
			foundAlist = true
		}
		if tgt.InstanceID == "my-blog" && tgt.Address == "my-blog:2368" {
			foundBlog = true
		}
	}
	if !foundAlist || !foundBlog {
		t.Fatalf("InternalTargets missing custom apps: %+v", targets)
	}

	if _, err := st.portMgr.SetPortMode(443, "tcp", model.PortModeFullTakeover, "", "camouflage_static", "", true); err != nil {
		t.Fatalf("SetPortMode 443: %v", err)
	}

	if _, err := st.portMgr.AddRule(443, "tcp", model.PortRule{Name: "bad-https", Enabled: true, TargetType: "https_proxy", Target: "my-alist"}); err == nil {
		t.Fatalf("expected https_proxy without SNI/HTTPHost to be rejected")
	}
	pol, err := st.portMgr.AddRule(443, "tcp", model.PortRule{
		ID: "r-alist", Name: "alist-drive", Enabled: true, Priority: 20,
		SNI: "drive.example.com", HTTPHost: "drive.example.com", TargetType: "https_proxy", Target: "my-alist",
	})
	if err != nil {
		t.Fatalf("AddRule r-alist: %v", err)
	}
	pol, err = st.portMgr.AddRule(443, "tcp", model.PortRule{
		ID: "r-blog", Name: "ghost-blog", Enabled: true, Priority: 30,
		SNI: "blog.example.com", HTTPHost: "blog.example.com", TargetType: "https_proxy", Target: "my-blog",
	})
	if err != nil {
		t.Fatalf("AddRule r-blog: %v", err)
	}

	pol, err = st.portMgr.ReorderRules(443, "tcp", []string{"r-blog", "r-alist"})
	if err != nil || len(pol.Rules) < 2 || pol.Rules[0].ID != "r-blog" || pol.Rules[0].Priority >= pol.Rules[1].Priority {
		t.Fatalf("ReorderRules failed: %+v err=%v", pol.Rules, err)
	}

	if _, err := st.portMgr.SetPortCustomSnippet(443, "tcp", "proxy_timeout 600s;"); err != nil {
		t.Fatalf("SetPortCustomSnippet: %v", err)
	}
	if _, err := st.portMgr.SetGatewayConfig(model.PortGatewayConfig{
		Mode:                "hybrid",
		GlobalStreamSnippet: "# custom-stream-directive",
		GlobalHTTPSnippet:   "gzip on;",
	}); err != nil {
		t.Fatalf("SetGatewayConfig hybrid: %v", err)
	}

	previewCfg, _ := st.portMgr.PreviewConfig()
	if !strings.Contains(previewCfg, "resolver 127.0.0.11 valid=10s ipv6=off;") ||
		!strings.Contains(previewCfg, "drive.example.com 127.0.0.1:8449;") ||
		!strings.Contains(previewCfg, "blog.example.com 127.0.0.1:8449;") ||
		!strings.Contains(previewCfg, "server_name drive.example.com;") ||
		!strings.Contains(previewCfg, `set $umbramux_upstream "http://umbramux-my-alist:5244";`) ||
		!strings.Contains(previewCfg, "server_name blog.example.com;") ||
		!strings.Contains(previewCfg, `set $umbramux_upstream "http://my-blog:2368";`) ||
		!strings.Contains(previewCfg, "proxy_pass $umbramux_upstream;") ||
		!strings.Contains(previewCfg, "proxy_timeout 600s;") ||
		!strings.Contains(previewCfg, "gzip on;") ||
		!strings.Contains(previewCfg, "# custom-stream-directive") {
		t.Fatalf("Super Port Manager v2 compiled config missing expected L4/L7 or hybrid sections:\n%s", previewCfg)
	}

	if strings.Index(previewCfg, "blog.example.com 127.0.0.1:8449;") > strings.Index(previewCfg, "drive.example.com 127.0.0.1:8449;") {
		t.Fatalf("expected reordered r-blog rule to appear before r-alist in stream map:\n%s", previewCfg)
	}

	rawCustom := "worker_processes 1;\nevents {}\nhttp { server { listen 80; return 200 'expert'; } }\n"
	if _, err := st.portMgr.SetGatewayConfig(model.PortGatewayConfig{Mode: "raw_override", RawConfig: rawCustom}); err != nil {
		t.Fatalf("SetGatewayConfig raw_override: %v", err)
	}
	rawPreview, _ := st.portMgr.PreviewConfig()
	if !strings.Contains(rawPreview, "return 200 'expert';") {
		t.Fatalf("raw_override preview mismatch:\n%s", rawPreview)
	}

	_, _ = st.portMgr.SetGatewayConfig(model.PortGatewayConfig{Mode: "managed"})

	if _, err := st.portMgr.AddPortHopping(model.PortHoppingRule{Protocol: "tcp", StartPort: 1, EndPort: 100, TargetPort: 443, Enabled: true}); err == nil {
		t.Fatalf("safety guard MUST reject TCP hopping range covering SSH port 22")
	}
	if _, err := st.portMgr.AddPortHopping(model.PortHoppingRule{Protocol: "udp", StartPort: 20000, EndPort: 50000, TargetPort: 30000, Enabled: true}); err == nil {
		t.Fatalf("safety guard MUST reject target port inside hopping range")
	}
	hop1, err := st.portMgr.AddPortHopping(model.PortHoppingRule{Protocol: "udp", StartPort: 20000, EndPort: 30000, TargetPort: 443, Enabled: true})
	if err != nil {
		t.Fatalf("AddPortHopping valid: %v", err)
	}
	if _, err := st.portMgr.AddPortHopping(model.PortHoppingRule{Protocol: "udp", StartPort: 25000, EndPort: 35000, TargetPort: 443, Enabled: true}); err == nil {
		t.Fatalf("expected overlapping UDP port hopping range to be rejected")
	}
	hopApply, err := st.portMgr.ApplyPortHopping(ctx)
	if err != nil || hopApply.AppliedRules != 1 || hopApply.RestoreScript == "" {
		t.Fatalf("ApplyPortHopping failed: %+v err=%v", hopApply, err)
	}
	if _, statErr := os.Stat(hopApply.RestoreScript); statErr != nil {
		t.Fatalf("expected port-hopping-restore.sh written on disk: %v", statErr)
	}
	_ = st.portMgr.DeletePortHopping(ctx, hop1.ID, false)

	if len(st.rec.Catalog()) < 7 {
		t.Fatalf("expected 7 blueprints in catalog, got %d", len(st.rec.Catalog()))
	}
	dualRes, err := st.rec.Apply(ctx, model.RecipeDeployRequest{
		RecipeID: "vvr-hy2-hop", Domain: "203.0.113.201", SNI: "www.apple.com", HopStartPort: 30000, HopEndPort: 40000,
	}, false)
	if err != nil || len(dualRes.Instances) != 2 || len(dualRes.Nodes) != 2 || len(dualRes.HoppingRules) != 1 {
		t.Fatalf("vvr-hy2-hop blueprint failed: inst=%d nodes=%d hops=%d err=%v", len(dualRes.Instances), len(dualRes.Nodes), len(dualRes.HoppingRules), err)
	}
	if dualRes.Nodes[1].Extra["mport"] != "30000-40000" {
		t.Fatalf("expected Hysteria 2 mport=30000-40000, got %+v", dualRes.Nodes[1].Extra)
	}

	hybRes, err := st.rec.Apply(ctx, model.RecipeDeployRequest{
		RecipeID: "hybrid-443", Domain: "203.0.113.201", SNI: "www.microsoft.com",
		AppDomain: "portal.example.com", AppInstanceID: "my-alist", AppPort: 5244,
	}, false)
	if err != nil || len(hybRes.Instances) != 1 || len(hybRes.Instances[0].Ports) != 0 || len(hybRes.PortRules) != 2 {
		t.Fatalf("hybrid-443 blueprint failed: %+v err=%v", hybRes, err)
	}

	wgRes, err := st.rec.Apply(ctx, model.RecipeDeployRequest{RecipeID: "wireguard-vpn", Domain: "203.0.113.201"}, false)
	if err != nil || len(wgRes.Instances) != 1 || wgRes.Instances[0].ModuleID != "wireguard" {
		t.Fatalf("wireguard-vpn blueprint failed: %+v err=%v", wgRes, err)
	}

	ts := httptest.NewServer(st.srv.Handler())
	defer ts.Close()
	for _, ep := range []string{"/api/v1/version", "/api/v1/templates", "/api/v1/docker/targets", "/api/v1/ports/preview", "/api/v1/ports/hopping"} {
		epReq, _ := http.NewRequest(http.MethodGet, ts.URL+ep, nil)
		epReq.Header.Set("Authorization", "Bearer "+st.cfg.APIToken)
		resp, err := http.DefaultClient.Do(epReq)
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s failed: resp=%v err=%v", ep, resp, err)
		}
		resp.Body.Close()
	}
}

func TestRescueRawLayerAuditFixesAndConsolidatedCLI(t *testing.T) {
	st := newTestStack(t)
	ctx := context.Background()

	mf := version.GetManifest()
	if mf.Master != config.Version {
		t.Fatalf("expected Master version %q, got %q", config.Version, mf.Master)
	}

	brokenDir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(brokenDir, "stacks", "xray-1"), 0o755)
	_ = os.MkdirAll(filepath.Join(brokenDir, "certs", "example.com"), 0o755)
	_ = os.WriteFile(filepath.Join(brokenDir, "stacks", "xray-1", "docker-compose.yml"), []byte("services:\n  xray:\n    image: ghcr.io/xtls/xray-core:latest\n"), 0o644)
	_ = os.WriteFile(filepath.Join(brokenDir, "config.json"), []byte("{broken json"), 0o600)
	_ = os.WriteFile(filepath.Join(brokenDir, "state.json"), []byte("not-valid-json"), 0o600)

	rep := security.ScanDiskLayout(brokenDir)
	if !rep.ConfigExists || rep.ConfigValidJSON || rep.ConfigError == "" {
		t.Fatalf("expected ScanDiskLayout to detect corrupted config.json, got %+v", rep)
	}
	if !rep.StateExists || rep.StateValidJSON || rep.StateError == "" {
		t.Fatalf("expected ScanDiskLayout to detect corrupted state.json, got %+v", rep)
	}
	if len(rep.Stacks) != 1 || rep.Stacks[0].ID != "xray-1" || len(rep.CertDomains) != 1 {
		t.Fatalf("expected ScanDiskLayout to discover stacks & certs even when JSON is broken: %+v", rep)
	}
	guideZH := cli.RenderRescueGuide(brokenDir, "zh-TW")
	guideEN := cli.RenderRescueGuide(brokenDir, "en")
	if !strings.Contains(guideZH, "CORRUPTED") || !strings.Contains(guideEN, "DETECTED corrupted config.json") {
		t.Fatalf("rescue guide missing corruption warning:\nZH=%s\nEN=%s", guideZH, guideEN)
	}
	cheatZH := cli.RenderCommandCheatsheet("zh-TW")
	cheatEN := cli.RenderCommandCheatsheet("en")
	if !strings.Contains(cheatZH, "umbramux rescue") || !strings.Contains(cheatEN, "umbramux raw") {
		t.Fatalf("command cheatsheet missing consolidated domains")
	}

	if _, err := cli.ResetCorruptedFile(brokenDir, "../passwd"); err == nil {
		t.Fatalf("ResetCorruptedFile must reject arbitrary filenames")
	}
	quarantined, err := cli.ResetCorruptedFile(brokenDir, "config")
	if err != nil || !strings.Contains(quarantined, ".corrupted.") {
		t.Fatalf("ResetCorruptedFile config failed: dst=%q err=%v", quarantined, err)
	}
	if _, err := os.Stat(filepath.Join(brokenDir, "stacks", "xray-1", "docker-compose.yml")); err != nil {
		t.Fatalf("ResetCorruptedFile must preserve stacks/: %v", err)
	}
	if _, err := os.Stat(filepath.Join(brokenDir, "certs", "example.com")); err != nil {
		t.Fatalf("ResetCorruptedFile must preserve certs/: %v", err)
	}

	resolvedPath, resolvedID, hint, err := cli.ResolveRawTargetFile(brokenDir, "xray-1", "")
	if err != nil || resolvedID != "xray-1" || !strings.HasSuffix(filepath.ToSlash(resolvedPath), "/stacks/xray-1/docker-compose.yml") || !strings.Contains(hint, "docker compose") {
		t.Fatalf("ResolveRawTargetFile auto-detect failed: path=%q id=%q hint=%q err=%v", resolvedPath, resolvedID, hint, err)
	}
	bakPath, err := cli.BackupFileBeforeEdit(resolvedPath)
	if err != nil || bakPath == "" {
		t.Fatalf("BackupFileBeforeEdit failed: bak=%q err=%v", bakPath, err)
	}
	for _, bad := range [][2]string{
		{"../etc", "passwd"},
		{"..", "config.json"},
		{"xray-1", "../../config.json"},
		{"xray-1", "../other/file.yml"},
	} {
		if _, _, _, tErr := cli.ResolveRawTargetFile(brokenDir, bad[0], bad[1]); tErr == nil {
			t.Fatalf("ResolveRawTargetFile MUST reject path traversal target=%q file=%q", bad[0], bad[1])
		}
	}

	ts := httptest.NewServer(st.srv.Handler())
	defer ts.Close()
	rReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/rescue/paths", nil)
	rReq.Header.Set("Authorization", "Bearer "+st.cfg.APIToken)
	resp, err := http.DefaultClient.Do(rReq)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/rescue/paths failed: resp=%v err=%v", resp, err)
	}
	var apiRescue security.DiskRescueReport
	_ = json.NewDecoder(resp.Body).Decode(&apiRescue)
	resp.Body.Close()
	if !apiRescue.ConfigValidJSON || !apiRescue.StateValidJSON {
		t.Fatalf("expected valid config/state JSON from /api/v1/rescue/paths, got %+v", apiRescue)
	}

	dualRes, err := st.rec.Apply(ctx, model.RecipeDeployRequest{
		RecipeID: "vvr-hy2-hop", Domain: "203.0.113.201", SNI: "www.apple.com", HopStartPort: 30000, HopEndPort: 40000,
	}, false)
	if err != nil || len(dualRes.Nodes) != 2 {
		t.Fatalf("vvr-hy2-hop failed: %+v err=%v", dualRes, err)
	}
	hy2Node := dualRes.Nodes[1]
	hy2Link, err := exporter.ShareLink(hy2Node)
	if err != nil || !strings.Contains(hy2Link, "mport=30000-40000") {
		t.Fatalf("hy2:// ShareLink missing mport=30000-40000: %s (err=%v)", hy2Link, err)
	}
	_, clashYAML, err := exporter.RenderSubscription("clash", []model.ProxyNode{hy2Node})
	if err != nil || !strings.Contains(clashYAML, "ports: 30000-40000") {
		t.Fatalf("Clash YAML missing Hysteria 2 ports hopping range:\n%s (err=%v)", clashYAML, err)
	}
	_, sbJSON, err := exporter.RenderSubscription("sing-box", []model.ProxyNode{hy2Node})
	if err != nil || !strings.Contains(sbJSON, `"30000:40000"`) || !strings.Contains(sbJSON, `"hop_interval": "30s"`) {
		t.Fatalf("Sing-box JSON missing server_ports/hop_interval:\n%s (err=%v)", sbJSON, err)
	}

	hopApply, err := st.portMgr.ApplyPortHopping(ctx)
	if err != nil || hopApply.AppliedRules < 1 {
		t.Fatalf("ApplyPortHopping failed: %+v err=%v", hopApply, err)
	}
	nftRaw, err := os.ReadFile(filepath.Join(st.cfg.DataDir, "port-hopping.nft"))
	if err != nil || !strings.Contains(string(nftRaw), "fib daddr type local") {
		t.Fatalf("port-hopping.nft MUST match 'fib daddr type local' to avoid hijacking container outbound packets:\n%s (err=%v)", string(nftRaw), err)
	}

	compApp, err := st.orch.CreateCustomCompose(docker.CustomComposeRequest{
		Name:         "my-ghost",
		ComposeYAML:  "services:\n  blog:\n    image: ghost:5-alpine\n",
		InternalPort: 2368,
	})
	if err != nil {
		t.Fatalf("CreateCustomCompose my-ghost: %v", err)
	}
	ovGhost, _ := st.esc.ReadFile(compApp.ID, "docker-compose.override.yml")
	if !strings.Contains(ovGhost, "blog:") || !strings.Contains(ovGhost, "- my-ghost") {
		t.Fatalf("custom compose override missing DNS network alias for primary service:\n%s", ovGhost)
	}
	compHostNet, err := st.orch.CreateCustomCompose(docker.CustomComposeRequest{
		Name:        "hostnet-app",
		ComposeYAML: "services:\n  netapp:\n    image: alpine\n    network_mode: host\n",
	})
	if err != nil {
		t.Fatalf("CreateCustomCompose hostnet-app: %v", err)
	}
	ovHost, _ := st.esc.ReadFile(compHostNet.ID, "docker-compose.override.yml")
	if strings.Contains(ovHost, "aliases:") {
		t.Fatalf("custom compose with network_mode: host must NOT attach service-level networks/aliases:\n%s", ovHost)
	}

	if _, err := st.portMgr.AddRule(443, "tcp", model.PortRule{
		Name: "inj-sni", Enabled: true, SNI: "evil.com; return 200;", TargetType: "instance", Target: "xray-1:8443",
	}); err == nil {
		t.Fatalf("PortMgr.AddRule MUST reject Nginx directive injection in SNI")
	}
	if _, err := st.portMgr.AddRule(443, "tcp", model.PortRule{
		Name: "inj-path", Enabled: true, HTTPPath: "/a\nlocation /b", TargetType: "internal_http", Target: "127.0.0.1:8080",
	}); err == nil {
		t.Fatalf("PortMgr.AddRule MUST reject newline injection in HTTPPath")
	}
	if _, err := st.portMgr.SetPortMode(443, "tcp", model.PortModeFullTakeover, "", "camouflage_static", "", true); err != nil {
		t.Fatalf("SetPortMode 443: %v", err)
	}
	if _, err := st.portMgr.AddRule(443, "tcp", model.PortRule{
		Name: "host-proxy", Enabled: true, SNI: "local.example.com", TargetType: "https_proxy", Target: "host.docker.internal:3000",
	}); err != nil {
		t.Fatalf("AddRule host.docker.internal: %v", err)
	}
	prevCfg, _ := st.portMgr.PreviewConfig()
	if strings.Contains(prevCfg, "umbramux-host.docker.internal") || !strings.Contains(prevCfg, `set $umbramux_upstream "http://host.docker.internal:3000";`) {
		t.Fatalf("https_proxy mangled host.docker.internal upstream:\n%s", prevCfg)
	}

	for _, p := range st.portMgr.EnsureDefaultPolicies() {
		_, _ = st.portMgr.SetPortMode(p.Port, p.Protocol, model.PortModeBypass, "", "", "", false)
	}
	_, _ = st.portMgr.SetGatewayConfig(model.PortGatewayConfig{
		Mode: "raw_override", RawConfig: "events {}\nhttp { server { listen 80; return 200 'ok'; } }\n",
	})
	if _, err := st.portMgr.Apply(ctx, false, false); err == nil || !strings.Contains(err.Error(), "raw_override") {
		t.Fatalf("expected raw_override + all-bypass Apply() to return clear error, got: %v", err)
	}
	_, _ = st.portMgr.SetGatewayConfig(model.PortGatewayConfig{Mode: "managed"})

	if _, err := st.orch.CreateCustomImage(docker.CustomImageRequest{
		Name: "bad-port-app", Image: "nginx:alpine",
		PublishPorts: []model.PortMapping{{HostPort: 0, ContainerPort: 80, Protocol: "tcp"}},
	}); err == nil {
		t.Fatalf("CreateCustomImage MUST reject invalid PublishPorts 0:80")
	}
	envApp, err := st.orch.CreateCustomImage(docker.CustomImageRequest{
		Name: "env-safe-app", Image: "nginx:alpine",
		Env: map[string]string{"GOOD": "val\nEVIL=injected", "BAD=KEY": "1"},
	})
	if err != nil {
		t.Fatalf("CreateCustomImage env-safe-app: %v", err)
	}
	envContent, _ := st.esc.ReadFile(envApp.ID, ".env")
	if strings.Contains(envContent, "\nEVIL=injected") {
		t.Fatalf(".env newline injection was not sanitized:\n%s", envContent)
	}

	archivePath := filepath.Join(t.TempDir(), "umbramux-v028-backup.tar.gz")
	nFiles, err := security.ExportBackup(st.cfg.DataDir, archivePath)
	if err != nil || nFiles == 0 {
		t.Fatalf("ExportBackup failed: n=%d err=%v", nFiles, err)
	}
	restoreDir := t.TempDir()
	if _, err := security.RestoreBackup(archivePath, restoreDir); err != nil {
		t.Fatalf("RestoreBackup failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(restoreDir, "port-hopping-restore.sh")); err != nil {
		t.Fatalf("ExportBackup missing port-hopping-restore.sh: %v", err)
	}
	if _, err := os.Stat(filepath.Join(restoreDir, "port-hopping.nft")); err != nil {
		t.Fatalf("ExportBackup missing port-hopping.nft: %v", err)
	}

	_, _ = st.rec.Apply(ctx, model.RecipeDeployRequest{RecipeID: "wireguard-vpn", Domain: "203.0.113.201"}, false)
	rprxRep := st.security.EvaluateRPRX(ctx, true)
	if rprxRep.TotalScore != 0 {
		t.Fatalf("expected RPRX offline score 0 with custom apps + hardened blueprints, got %d: %+v", rprxRep.TotalScore, rprxRep)
	}

	for _, key := range []string{"sec_exp", "m_c", "m_p", "m_e"} {
		en := i18n.T("en", key)
		if en == "" || en == key {
			t.Fatalf("i18n key %q missing English translation: en=%q", key, en)
		}
	}
}

func TestRound2LogicalArchitectureAndLifecycleInvariants(t *testing.T) {
	st := newTestStack(t)
	ctx := context.Background()

	if _, err := st.portMgr.SetPortMode(443, "tcp", model.PortModeFullTakeover, "", "camouflage_static", "", true); err != nil {
		t.Fatalf("SetPortMode 443: %v", err)
	}
	if _, err := st.portMgr.AddRule(443, "tcp", model.PortRule{
		ID: "pr-panel-443", Name: "panel-443", Enabled: true, SNI: "panel.example.com", CertDomain: "panel.example.com", TargetType: "panel_backend",
	}); err != nil {
		t.Fatalf("AddRule panel-443: %v", err)
	}
	applyRes, err := st.portMgr.Apply(ctx, true, false)
	if err != nil {
		t.Fatalf("PortMgr.Apply: %v", err)
	}
	if strings.Count(applyRes.Config, "resolver 127.0.0.11 valid=10s ipv6=off;") < 2 {
		t.Fatalf("expected Docker DNS resolver in BOTH stream{} and http{} blocks:\n%s", applyRes.Config)
	}
	if !strings.Contains(applyRes.Config, "default 127.0.0.1:8448;") || !strings.Contains(applyRes.Config, "listen 127.0.0.1:8448 ssl;") {
		t.Fatalf("Port 443 camouflage fallback MUST route to HTTPS 127.0.0.1:8448 (not plain HTTP 8080):\n%s", applyRes.Config)
	}
	if !strings.Contains(applyRes.Config, "proxy_pass http://unix:/run/umbramux/panel.sock:;") {
		t.Fatalf("panel_backend MUST proxy via shared Unix socket /run/umbramux/panel.sock:\n%s", applyRes.Config)
	}
	if _, err := os.Stat(filepath.Join(st.cfg.CertsDir(), "camouflage-fallback", "fullchain.pem")); err != nil {
		t.Fatalf("Apply() must auto-provision camouflage-fallback HTTPS cert on disk: %v", err)
	}

	lockedXray, err := st.orch.CreateInstance(docker.CreateInstanceRequest{
		Name: "unlocked-xray", ModuleID: "xray",
		Ports: []model.PortMapping{{HostPort: 443, ContainerPort: 8443, Protocol: "tcp"}},
	})
	if err != nil {
		t.Fatalf("CreateInstance unlocked-xray: %v", err)
	}
	if _, err := st.esc.SetMode(lockedXray.ID, model.ModeUnlocked); err != nil {
		t.Fatalf("SetMode unlocked: %v", err)
	}
	if _, err := st.portMgr.Apply(ctx, true, false); err == nil || !strings.Contains(err.Error(), "unlocked") {
		t.Fatalf("expected auto-arbitrate to refuse demoting an unlocked instance cleanly, got: %v", err)
	}

	stillHas443, _ := st.store.GetInstance(lockedXray.ID)
	if len(stillHas443.Ports) != 1 || stillHas443.Ports[0].HostPort != 443 {
		t.Fatalf("state.json was corrupted after refused demoteHostPort: %+v", stillHas443.Ports)
	}
	_ = st.orch.Remove(ctx, lockedXray.ID, true)

	hybRes, err := st.rec.Apply(ctx, model.RecipeDeployRequest{
		RecipeID: "hybrid-443", Domain: "203.0.113.201", SNI: "www.microsoft.com",
	}, false)
	if err != nil || len(hybRes.Instances) != 1 {
		t.Fatalf("hybrid-443 deploy failed: %v", err)
	}
	hybXrayID := hybRes.Instances[0].ID
	hopRes, err := st.rec.Apply(ctx, model.RecipeDeployRequest{
		RecipeID: "vvr-hy2-hop", Domain: "203.0.113.201", SNI: "www.apple.com", HopStartPort: 31000, HopEndPort: 32000,
	}, false)
	if err != nil || len(hopRes.Instances) != 2 {
		t.Fatalf("vvr-hy2-hop deploy failed: %v", err)
	}
	hy2InstID := hopRes.Instances[1].ID

	if err := st.orch.Remove(ctx, hybXrayID, true); err != nil {
		t.Fatalf("Remove hybrid xray: %v", err)
	}
	if err := st.orch.Remove(ctx, hy2InstID, true); err != nil {
		t.Fatalf("Remove hy2: %v", err)
	}
	for _, n := range st.store.ListNodes() {
		if n.InstanceID == hybXrayID || n.InstanceID == hy2InstID {
			t.Fatalf("orphaned ProxyNode left behind after Orchestrator.Remove: %+v", n)
		}
	}
	if pol443, ok := st.store.GetPortPolicy(443, "tcp"); ok {
		for _, r := range pol443.Rules {
			if strings.Contains(r.Target, hybXrayID) {
				t.Fatalf("orphaned PortRule left behind after Orchestrator.Remove: %+v", r)
			}
		}
	}
	for _, h := range st.store.ListPortHopping() {
		if h.InstanceID == hy2InstID {
			t.Fatalf("orphaned PortHoppingRule left behind after Orchestrator.Remove: %+v", h)
		}
	}

	_ = st.store.UpsertPortHopping(model.PortHoppingRule{
		ID: "hop-orphan", Protocol: "udp", StartPort: 40000, EndPort: 41000, TargetPort: 443, InstanceID: "ghost-hy2", Enabled: true,
	})
	docRep := security.DiagnoseConfig(st.cfg, st.store, true)
	foundOrphanHop := false
	for _, is := range docRep.Issues {
		if is.Code == "orphaned_port_hopping" {
			foundOrphanHop = true
		}
	}
	if !foundOrphanHop {
		t.Fatalf("expected Doctor to detect orphaned_port_hopping, got %+v", docRep.Issues)
	}
	afterFix, _, err := security.RepairConfig(st.cfg, st.store, true)
	if err != nil || !afterFix.Healthy {
		t.Fatalf("expected RepairConfig to prune orphaned hopping rule cleanly: %+v err=%v", afterFix, err)
	}

	vvt1, err := st.rec.Apply(ctx, model.RecipeDeployRequest{RecipeID: "vvt", Domain: "vvt2.example.com", Port: 443}, false)
	if err != nil || len(vvt1.Nodes) != 1 || vvt1.Nodes[0].Flow != "xtls-rprx-vision" {
		t.Fatalf("first VVT deploy: %+v err=%v", vvt1, err)
	}

	if _, dupErr := st.rec.Apply(ctx, model.RecipeDeployRequest{RecipeID: "vvt", Domain: "vvt2.example.com", Port: 443}, false); dupErr == nil {
		t.Fatalf("expected 1-domain lock rejection on duplicate VVT domain")
	}

	if err := st.orch.Remove(ctx, vvt1.Instances[0].ID, true); err != nil {
		t.Fatalf("remove first VVT: %v", err)
	}
	vvt2, err := st.rec.Apply(ctx, model.RecipeDeployRequest{RecipeID: "vvt", Domain: "vvt2.example.com", Port: 443}, false)
	if err != nil || len(vvt2.Nodes) != 1 {
		t.Fatalf("second VVT deploy: %+v err=%v", vvt2, err)
	}
	if vvt2.Nodes[0].Extra["insecure"] != "1" {
		t.Fatalf("second VVT deploy with existing self-signed cert MUST still mark insecure=1, got %+v", vvt2.Nodes[0].Extra)
	}
	vmessNode := model.ProxyNode{
		ID: "vmess-ws-test", Tag: "VMess-WS-Test", Protocol: "vmess", Address: "vvt2.example.com", Port: 443,
		UUID: "11111111-2222-4333-8444-555555555555", Network: "ws", Security: "tls", SNI: "vvt2.example.com",
		Host: "vvt2.example.com", Path: "/ws-test", Extra: map[string]string{"insecure": "1"},
	}
	_, vvtClash, _ := exporter.RenderSubscription("clash", []model.ProxyNode{vmessNode})
	if !strings.Contains(vvtClash, "tls: true") || !strings.Contains(vvtClash, "network: ws") || !strings.Contains(vvtClash, "servername: vvt2.example.com") || !strings.Contains(vvtClash, "skip-cert-verify: true") {
		t.Fatalf("Clash YAML missing VMess TLS/WS fields:\n%s", vvtClash)
	}
	_, vvtSB, _ := exporter.RenderSubscription("sing-box", []model.ProxyNode{vmessNode})
	if !strings.Contains(vvtSB, `"type": "ws"`) || !strings.Contains(vvtSB, `"server_name": "vvt2.example.com"`) || !strings.Contains(vvtSB, `"insecure": true`) {
		t.Fatalf("Sing-box JSON missing VMess TLS/WS fields:\n%s", vvtSB)
	}

	trojanNode := model.ProxyNode{
		Tag: "trojan-test", Protocol: "trojan", Address: "198.51.100.10", Port: 443, Password: "pw", SNI: "t.example.com",
		Extra: map[string]string{"mport": "20000-30000"},
	}
	_, trSB, _ := exporter.RenderSubscription("sing-box", []model.ProxyNode{trojanNode})
	if strings.Contains(trSB, "server_ports") {
		t.Fatalf("Trojan outbound must NOT include Hysteria2-only server_ports:\n%s", trSB)
	}

	ccInst, err := st.orch.CreateCustomCompose(docker.CustomComposeRequest{
		Name: "compose-log-test", ComposeYAML: "services:\n  web:\n    image: nginx:alpine\n",
	})
	if err != nil {
		t.Fatalf("CreateCustomCompose: %v", err)
	}
	st.runner.calls = nil
	_, _ = st.orch.Logs(ctx, ccInst.ID, 50, "")
	if len(st.runner.calls) == 0 || !strings.Contains(st.runner.calls[0], "compose -p umbramux-compose-log-test logs") {
		t.Fatalf("expected custom_compose Logs() to invoke docker compose logs, got: %v", st.runner.calls)
	}

	_ = st.store.UpsertNode(model.ProxyNode{
		ID: "node-bare-tls", Tag: "Bare-IP-VVT", Protocol: "vless", Address: "203.0.113.201", Port: 443, Security: "tls", SNI: "203.0.113.201",
	})
	rprxAfter := st.security.EvaluateRPRX(ctx, true)
	flaggedBareTLS := false
	for _, it := range rprxAfter.Items {
		if it.ID == "camouflage_port_flaw" && it.Triggered {
			flaggedBareTLS = true
		}
	}
	if !flaggedBareTLS {
		t.Fatalf("expected RPRX to flag bare-IP SNI on TCP TLS node, got: %+v", rprxAfter.Items)
	}
}

func TestEmbeddedWebUIMultiVPSAndIdentityMonthlyQuota(t *testing.T) {
	local := newTestStack(t)
	ctx := context.Background()

	mf := version.GetManifest()
	if mf.Master != version.Master {
		t.Fatalf("expected Master version %s, got %q", version.Master, mf.Master)
	}
	foundUI := false
	for _, c := range mf.Components {
		if c.ID == "umbramux-ui" && c.Version == mf.Master && c.RepoPath == "/" {
			foundUI = true
		}
	}
	if !foundUI {
		t.Fatalf("expected umbramux-ui root component at unified version %s in manifest: %+v", mf.Master, mf.Components)
	}

	local.cfg.SetPassword("StrongPass!2026")
	_ = local.cfg.Save()

	ts := httptest.NewServer(local.srv.Handler())
	defer ts.Close()

	panelPath := local.cfg.EffectivePanelPath()
	for _, asset := range []struct {
		path    string
		contain string
	}{
		{panelPath + "/", "Umbramux"},
		{panelPath + "/styles.css", "prefers-color-scheme: dark"},
		{panelPath + "/app-core.js", "jsArg("},
		{panelPath + "/app.js", "UMX.jsArg("},
		{panelPath + "/tab-overview.js", "UMXViewsCore"},
		{panelPath + "/tab-settings.js", `p.category !== "cn_risky"`},
		{panelPath + "/tab-diagnostics.js", "confirm_risk: !!includeCN"},
		{panelPath + "/locales/zh-TW.json", "系統總覽"},
	} {
		resp, err := http.Get(ts.URL + asset.path)
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s failed: resp=%v err=%v", asset.path, resp, err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if !strings.Contains(string(body), asset.contain) {
			t.Fatalf("GET %s missing expected content %q", asset.path, asset.contain)
		}
	}

	badResp, err := http.Post(ts.URL+panelPath+"/api/auth/login", "application/json",
		strings.NewReader(`{"username":"`+local.cfg.Username+`","password":"wrong"}`))
	if err != nil || badResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for wrong password, got %v err=%v", badResp, err)
	}
	badResp.Body.Close()

	loginResp, err := http.Post(ts.URL+panelPath+"/api/auth/login", "application/json",
		strings.NewReader(`{"username":"`+local.cfg.Username+`","password":"StrongPass!2026"}`))
	if err != nil || loginResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for valid password login, got %v err=%v", loginResp, err)
	}
	cookies := loginResp.Cookies()
	var loginPayload map[string]any
	_ = json.NewDecoder(loginResp.Body).Decode(&loginPayload)
	loginResp.Body.Close()
	if _, leaked := loginPayload["token"]; leaked {
		t.Fatalf("login response must never return plaintext root token: %+v", loginPayload)
	}
	var sessionCookie *http.Cookie
	for _, c := range cookies {
		if c.Name == "sid" && c.HttpOnly {
			sessionCookie = c
		}
	}
	if sessionCookie == nil {
		t.Fatalf("expected HttpOnly sid cookie on login, got %+v", cookies)
	}
	meReq, _ := http.NewRequest(http.MethodGet, ts.URL+panelPath+"/api/auth/me", nil)
	meReq.AddCookie(sessionCookie)
	meResp, err := http.DefaultClient.Do(meReq)
	if err != nil || meResp.StatusCode != http.StatusOK {
		t.Fatalf("cookie auth on panel /api/auth/me failed: resp=%v err=%v", meResp, err)
	}
	meResp.Body.Close()

	extApp, err := local.orch.CreateCustomImage(docker.CustomImageRequest{
		Name: "ext-alist", Image: "ghcr.io/alist-org/alist:latest", InternalPort: 5244,
	})
	if err != nil {
		t.Fatalf("CreateCustomImage ext-alist: %v", err)
	}
	if traffic.IsBuiltinProxy(extApp) {
		t.Fatalf("external custom Docker app MUST NOT be treated as built-in proxy")
	}

	rejectReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/identities",
		strings.NewReader(`{"instance_id":"`+extApp.ID+`","name":"should-fail","quota_gb":10}`))
	rejectReq.Header.Set("Authorization", "Bearer "+local.cfg.APIToken)
	rejectResp, err := http.DefaultClient.Do(rejectReq)
	if err != nil || rejectResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 rejecting identity on external Docker app, got %v err=%v", rejectResp, err)
	}
	rejectResp.Body.Close()

	bp, err := local.rec.Apply(ctx, model.RecipeDeployRequest{
		RecipeID: "vvr-hy2-hop", Domain: "203.0.113.201", SNI: "www.apple.com", HopStartPort: 30000, HopEndPort: 40000,
	}, false)
	if err != nil || len(bp.Instances) != 2 {
		t.Fatalf("vvr-hy2-hop deploy failed: %+v err=%v", bp, err)
	}
	xrayInst := bp.Instances[0]
	hy2Inst := bp.Instances[1]
	if !traffic.IsBuiltinProxy(xrayInst) || !traffic.IsBuiltinProxy(hy2Inst) {
		t.Fatalf("expected built-in Xray & Hysteria2 instances to qualify for Identity management")
	}

	alice, err := local.traffic.CreateIdentity(ctx, traffic.CreateIdentityRequest{
		InstanceID:   xrayInst.ID,
		Name:         "Alice",
		QuotaGB:      10,
		ResetDay:     15,
		ExceedAction: "disable",
	})
	if err != nil || alice.ID == "" || !alice.Enabled || alice.QuotaBytes != 10*1024*1024*1024 {
		t.Fatalf("CreateIdentity Alice failed: %+v err=%v", alice, err)
	}
	xrayCfgRaw, _ := local.esc.ReadFile(xrayInst.ID, "config.json")
	baseXrayUUID := bp.Nodes[0].UUID
	if !strings.Contains(xrayCfgRaw, `"StatsService"`) || !strings.Contains(xrayCfgRaw, alice.Credential) || !strings.Contains(xrayCfgRaw, alice.Email) {
		t.Fatalf("Xray config.json missing StatsService or synced Alice identity:\n%s", xrayCfgRaw)
	}
	if !strings.Contains(xrayCfgRaw, baseXrayUUID) {
		t.Fatalf("adding Alice MUST preserve base blueprint UUID %q so owner's existing connection isn't cut off:\n%s", baseXrayUUID, xrayCfgRaw)
	}
	aliceLink, err := local.traffic.IdentityShareLink(alice.ID)
	if err != nil || !strings.HasPrefix(aliceLink, "vless://"+alice.Credential+"@203.0.113.201:443") {
		t.Fatalf("unexpected Alice vless share link: %q err=%v", aliceLink, err)
	}

	qrReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/identities/"+alice.ID+"/qr", nil)
	qrReq.Header.Set("Authorization", "Bearer "+local.cfg.APIToken)
	qrResp, err := http.DefaultClient.Do(qrReq)
	if err != nil || qrResp.StatusCode != http.StatusOK {
		t.Fatalf("GET identity QR failed: resp=%v err=%v", qrResp, err)
	}
	var qrPayload struct {
		ID  string `json:"id"`
		SVG string `json:"svg"`
		URI string `json:"uri"`
	}
	_ = json.NewDecoder(qrResp.Body).Decode(&qrPayload)
	qrResp.Body.Close()
	if !strings.Contains(qrPayload.SVG, "<svg") || !strings.HasPrefix(qrPayload.URI, "vless://") {
		t.Fatalf("expected SVG QR code + vless URI for identity, got: %+v", qrPayload)
	}

	updatedAlice, autoDisabled, err := local.traffic.RecordUsage(ctx, alice.ID, 4*1024*1024*1024, 7*1024*1024*1024)
	if err != nil || !autoDisabled || !updatedAlice.OverQuota || updatedAlice.Enabled {
		t.Fatalf("expected Alice to be auto-disabled on over-quota, got %+v autoDisabled=%v err=%v", updatedAlice, autoDisabled, err)
	}
	xrayCfgAfterDisable, _ := local.esc.ReadFile(xrayInst.ID, "config.json")
	if strings.Contains(xrayCfgAfterDisable, alice.Credential) {
		t.Fatalf("disabled over-quota Alice credential should be removed from Xray clients")
	}

	nextMonth := time.Now().UTC().AddDate(0, 1, 0)
	resetTime := time.Date(nextMonth.Year(), nextMonth.Month(), 16, 12, 0, 0, 0, time.UTC)
	resetIDs := local.traffic.ProcessMonthlyResets(ctx, resetTime)
	if len(resetIDs) != 1 || resetIDs[0] != alice.ID {
		t.Fatalf("expected ProcessMonthlyResets to reset Alice, got %+v", resetIDs)
	}
	if again := local.traffic.ProcessMonthlyResets(ctx, resetTime); len(again) != 0 {
		t.Fatalf("expected second ProcessMonthlyResets on same month to be idempotent, got %+v", again)
	}
	aliceAfterReset, _ := local.store.GetIdentity(alice.ID)
	if !aliceAfterReset.Enabled || aliceAfterReset.OverQuota || aliceAfterReset.UpBytes != 0 || aliceAfterReset.DownBytes != 0 || len(aliceAfterReset.History) != 1 || aliceAfterReset.LastResetMonth != resetTime.Format("2006-01") {
		t.Fatalf("expected Alice re-enabled with 0 usage, LastResetMonth=%s & 1 archived month, got %+v", resetTime.Format("2006-01"), aliceAfterReset)
	}

	if err := local.traffic.DeleteIdentity(ctx, alice.ID); err != nil {
		t.Fatalf("DeleteIdentity Alice: %v", err)
	}
	xrayCfgAfterDel, _ := local.esc.ReadFile(xrayInst.ID, "config.json")
	if strings.Contains(xrayCfgAfterDel, alice.Credential) {
		t.Fatalf("deleting last identity Alice MUST revoke her UUID from Xray config.json:\n%s", xrayCfgAfterDel)
	}
	if !strings.Contains(xrayCfgAfterDel, baseXrayUUID) {
		t.Fatalf("deleting last identity should retain base blueprint UUID %q:\n%s", baseXrayUUID, xrayCfgAfterDel)
	}

	alice2, err := local.traffic.CreateIdentity(ctx, traffic.CreateIdentityRequest{
		InstanceID: xrayInst.ID, Name: "Alice2", QuotaGB: 5, ResetDay: 1,
	})
	if err != nil {
		t.Fatalf("CreateIdentity Alice2: %v", err)
	}

	bob, err := local.traffic.CreateIdentity(ctx, traffic.CreateIdentityRequest{
		InstanceID: hy2Inst.ID,
		Name:       "Bob:Mobile",
		QuotaGB:    50,
		ResetDay:   1,
	})
	if err != nil {
		t.Fatalf("CreateIdentity Bob on Hysteria 2 failed: %v", err)
	}
	bob2, err := local.traffic.CreateIdentity(ctx, traffic.CreateIdentityRequest{
		InstanceID: hy2Inst.ID,
		Name:       "Bob Mobile",
		QuotaGB:    50,
		ResetDay:   1,
	})
	if err != nil {
		t.Fatalf("CreateIdentity Bob2 on Hysteria 2 failed: %v", err)
	}
	hy2CfgRaw, _ := local.esc.ReadFile(hy2Inst.ID, "config.yaml")
	if !strings.Contains(hy2CfgRaw, "type: userpass") || !strings.Contains(hy2CfgRaw, bob.Credential) || !strings.Contains(hy2CfgRaw, bob2.Credential) {
		t.Fatalf("Hysteria 2 config.yaml missing both disambiguated userpass entries:\n%s", hy2CfgRaw)
	}
	bobLink, err := local.traffic.IdentityShareLink(bob.ID)
	bob2Link, err2 := local.traffic.IdentityShareLink(bob2.ID)
	if err != nil || err2 != nil || !strings.HasPrefix(bobLink, "hy2://Bob_Mobile:") || !strings.HasPrefix(bob2Link, "hy2://Bob_Mobile_") || bobLink == bob2Link {
		t.Fatalf("expected earliest user Bob to keep stable Bob_Mobile and second user Bob2 disambiguated: bob=%q (%v) bob2=%q (%v)", bobLink, err, bob2Link, err2)
	}

	_ = local.traffic.DeleteIdentity(ctx, bob.ID)
	_ = local.traffic.DeleteIdentity(ctx, bob2.ID)
	hy2CfgRestored, _ := local.esc.ReadFile(hy2Inst.ID, "config.yaml")
	if !strings.Contains(hy2CfgRestored, "type: password") || strings.Contains(hy2CfgRestored, bob.Credential) {
		t.Fatalf("deleting all Hysteria 2 identities MUST restore base password auth and revoke deleted credentials:\n%s", hy2CfgRestored)
	}

	if err := local.orch.Remove(ctx, xrayInst.ID, false); err != nil {
		t.Fatalf("Remove xrayInst: %v", err)
	}
	if _, exists := local.store.GetIdentity(alice2.ID); exists {
		t.Fatalf("expected Alice2 identity to be cascade-deleted when parent Xray instance removed")
	}

	_ = local.store.UpsertIdentity(model.Identity{ID: "id-orphan", InstanceID: "ghost-inst", Name: "Ghost", Email: "g@ghost.umb", Enabled: true})
	docRep := security.DiagnoseConfig(local.cfg, local.store, true)
	foundOrphanID := false
	for _, is := range docRep.Issues {
		if is.Code == "orphaned_identities" {
			foundOrphanID = true
		}
	}
	if !foundOrphanID {
		t.Fatalf("Doctor must detect orphaned_identities, got %+v", docRep.Issues)
	}
	_, _, _ = security.RepairConfig(local.cfg, local.store, true)
	if _, still := local.store.GetIdentity("id-orphan"); still {
		t.Fatalf("Doctor RepairConfig must prune orphaned identities")
	}

	badCfgReq, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/v1/panel-config", strings.NewReader(`{"panel_mode":"bogus_mode"}`))
	badCfgReq.Header.Set("Authorization", "Bearer "+local.cfg.APIToken)
	badCfgResp, err := http.DefaultClient.Do(badCfgReq)
	if err != nil || badCfgResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid panel_mode, got %v err=%v", badCfgResp, err)
	}
	badCfgResp.Body.Close()

	remote := newTestStack(t)
	remoteInst, err := remote.orch.CreateInstance(docker.CreateInstanceRequest{
		Name: "remote-xray-99", ModuleID: "xray", PinnedTag: "latest",
	})
	if err != nil {
		t.Fatalf("remote CreateInstance: %v", err)
	}
	_ = remote.store.UpsertNode(model.ProxyNode{
		ID: "node-rem-1", InstanceID: remoteInst.ID, Tag: "Tokyo-Node-1", Protocol: "vless",
		Address: "198.51.100.77", Port: 443, UUID: config.RandomUUID(), Security: "reality", SNI: "www.microsoft.com",
	})
	remoteTS := httptest.NewServer(remote.srv.Handler())
	defer remoteTS.Close()

	badTokBody, _ := json.Marshal(map[string]any{
		"name":                 "Tokyo-Remote",
		"host":                 "198.51.100.77",
		"api_url":              remoteTS.URL + "/api/v1/",
		"api_token":            "wrong-remote-token",
		"insecure_skip_verify": true,
	})
	addSrvReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/servers", bytes.NewReader(badTokBody))
	addSrvReq.Header.Set("Authorization", "Bearer "+local.cfg.APIToken)
	addSrvResp, err := http.DefaultClient.Do(addSrvReq)
	if err != nil || addSrvResp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /api/v1/servers failed: resp=%v err=%v", addSrvResp, err)
	}
	var addedSrv model.ServerNode
	_ = json.NewDecoder(addSrvResp.Body).Decode(&addedSrv)
	addSrvResp.Body.Close()
	if addedSrv.ID == "" || addedSrv.APIToken != "" || !addedSrv.HasToken || addedSrv.APIURL != remoteTS.URL {
		t.Fatalf("expected token redaction, has_token=true, and normalized api_url=%q, got %+v", remoteTS.URL, addedSrv)
	}

	badPingReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/servers/"+addedSrv.ID+"/ping", nil)
	badPingReq.Header.Set("Authorization", "Bearer "+local.cfg.APIToken)
	badPingResp, _ := http.DefaultClient.Do(badPingReq)
	var badPing map[string]any
	_ = json.NewDecoder(badPingResp.Body).Decode(&badPing)
	badPingResp.Body.Close()
	if badPing["healthy"] != false || badPing["auth_ok"] != false {
		t.Fatalf("expected ping with wrong remote token to report healthy=false auth_ok=false, got %+v", badPing)
	}

	badProxyReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/instances", nil)
	badProxyReq.Header.Set("Authorization", "Bearer "+local.cfg.APIToken)
	badProxyReq.Header.Set("X-Umbramux-Server", addedSrv.ID)
	badProxyResp, err := http.DefaultClient.Do(badProxyReq)
	if err != nil || badProxyResp.StatusCode != http.StatusBadGateway || badProxyResp.Header.Get("X-Umbramux-Remote-Error") != "auth" {
		t.Fatalf("expected 502 + X-Umbramux-Remote-Error=auth on remote bad token (never 401), got status=%v hdr=%q err=%v", badProxyResp.StatusCode, badProxyResp.Header.Get("X-Umbramux-Remote-Error"), err)
	}
	badProxyResp.Body.Close()

	fixTokBody, _ := json.Marshal(map[string]any{
		"id":                   addedSrv.ID,
		"name":                 "Tokyo-Remote",
		"api_url":              remoteTS.URL,
		"api_token":            remote.cfg.APIToken,
		"insecure_skip_verify": true,
	})
	fixReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/servers", bytes.NewReader(fixTokBody))
	fixReq.Header.Set("Authorization", "Bearer "+local.cfg.APIToken)
	fixResp, _ := http.DefaultClient.Do(fixReq)
	fixResp.Body.Close()

	pingReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/servers/"+addedSrv.ID+"/ping", nil)
	pingReq.Header.Set("Authorization", "Bearer "+local.cfg.APIToken)
	pingResp, err := http.DefaultClient.Do(pingReq)
	if err != nil || pingResp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/v1/servers/{id}/ping failed: resp=%v err=%v", pingResp, err)
	}
	var pingRes map[string]any
	_ = json.NewDecoder(pingResp.Body).Decode(&pingRes)
	pingResp.Body.Close()
	if pingRes["healthy"] != true || pingRes["auth_ok"] != true || pingRes["version"] != version.Master {
		t.Fatalf("expected healthy=true auth_ok=true v%s from ping, got %+v", version.Master, pingRes)
	}

	proxyReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/instances", nil)
	proxyReq.Header.Set("Authorization", "Bearer "+local.cfg.APIToken)
	proxyReq.Header.Set("X-Umbramux-Server", addedSrv.ID)
	proxyResp, err := http.DefaultClient.Do(proxyReq)
	if err != nil || proxyResp.StatusCode != http.StatusOK {
		t.Fatalf("Multi-VPS proxied GET /api/v1/instances failed: resp=%v err=%v", proxyResp, err)
	}
	var proxiedInstances []model.Instance
	_ = json.NewDecoder(proxyResp.Body).Decode(&proxiedInstances)
	proxyResp.Body.Close()
	if len(proxiedInstances) != 1 || proxiedInstances[0].ID != remoteInst.ID {
		t.Fatalf("expected remote instance %q via X-Umbramux-Server proxy, got %+v", remoteInst.ID, proxiedInstances)
	}

	subResp, err := http.Get(ts.URL + local.cfg.EffectiveSubPath() + "/" + local.cfg.SubToken + "/raw?server=" + addedSrv.ID)
	if err != nil || subResp.StatusCode != http.StatusOK {
		t.Fatalf("local GET sub/raw?server=... failed: resp=%v err=%v", subResp, err)
	}
	subRaw, _ := io.ReadAll(subResp.Body)
	subResp.Body.Close()
	if strings.Contains(string(subRaw), "Tokyo-Node-1") {
		t.Fatalf("security regression: unprivileged sub_token MUST NOT leak remote VPS nodes via ?server=, got: %s", string(subRaw))
	}

	authSubReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/sub/raw", nil)
	authSubReq.Header.Set("Authorization", "Bearer "+local.cfg.APIToken)
	authSubReq.Header.Set("X-Umbramux-Server", addedSrv.ID)
	authSubResp, err := http.DefaultClient.Do(authSubReq)
	if err != nil || authSubResp.StatusCode != http.StatusOK {
		t.Fatalf("authenticated Multi-VPS GET /api/v1/sub/raw failed: resp=%v err=%v", authSubResp, err)
	}
	authSubRaw, _ := io.ReadAll(authSubResp.Body)
	authSubResp.Body.Close()
	if !strings.Contains(string(authSubRaw), "Tokyo-Node-1") {
		t.Fatalf("expected remote Tokyo-Node-1 in authenticated Multi-VPS subscription, got: %s", string(authSubRaw))
	}

	delLocalReq, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/v1/servers/local", nil)
	delLocalReq.Header.Set("Authorization", "Bearer "+local.cfg.APIToken)
	delLocalResp, _ := http.DefaultClient.Do(delLocalReq)
	if delLocalResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 forbidding deletion of local server, got %d", delLocalResp.StatusCode)
	}
	delLocalResp.Body.Close()

	delRemReq, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/v1/servers/"+addedSrv.ID, nil)
	delRemReq.Header.Set("Authorization", "Bearer "+local.cfg.APIToken)
	delRemResp, _ := http.DefaultClient.Do(delRemReq)
	if delRemResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 deleting remote server, got %d", delRemResp.StatusCode)
	}
	delRemResp.Body.Close()

	bkReq, _ := http.NewRequest(http.MethodGet, ts.URL+panelPath+"/api/admin/backup/export", nil)
	bkReq.AddCookie(sessionCookie)
	bkResp, err := http.DefaultClient.Do(bkReq)
	if err != nil || bkResp.StatusCode != http.StatusOK || !strings.Contains(bkResp.Header.Get("Content-Type"), "gzip") {
		t.Fatalf("GET backup/export failed: resp=%v err=%v", bkResp, err)
	}
	bkBytes, _ := io.ReadAll(bkResp.Body)
	bkResp.Body.Close()
	if len(bkBytes) < 32 {
		t.Fatalf("expected non-empty gzip backup tarball, got %d bytes", len(bkBytes))
	}
}

func buildTestTLSClientHello(sni string, alpn []string, padBytes int) []byte {
	var exts []byte
	if sni != "" {

		nameLen := len(sni)
		listLen := 1 + 2 + nameLen
		ext := make([]byte, 4+2+listLen)
		binary.BigEndian.PutUint16(ext[0:2], 0x0000)
		binary.BigEndian.PutUint16(ext[2:4], uint16(2+listLen))
		binary.BigEndian.PutUint16(ext[4:6], uint16(listLen))
		ext[6] = 0x00
		binary.BigEndian.PutUint16(ext[7:9], uint16(nameLen))
		copy(ext[9:], sni)
		exts = append(exts, ext...)
	}
	if len(alpn) > 0 {

		var plist []byte
		for _, proto := range alpn {
			plist = append(plist, byte(len(proto)))
			plist = append(plist, []byte(proto)...)
		}
		ext := make([]byte, 4+2+len(plist))
		binary.BigEndian.PutUint16(ext[0:2], 0x0010)
		binary.BigEndian.PutUint16(ext[2:4], uint16(2+len(plist)))
		binary.BigEndian.PutUint16(ext[4:6], uint16(len(plist)))
		copy(ext[6:], plist)
		exts = append(exts, ext...)
	}
	if padBytes > 0 {

		pad := make([]byte, 4+padBytes)
		binary.BigEndian.PutUint16(pad[0:2], 0x0015)
		binary.BigEndian.PutUint16(pad[2:4], uint16(padBytes))

		exts = append(pad, exts...)
	}

	var body []byte
	body = append(body, 0x03, 0x03)
	body = append(body, make([]byte, 32)...)
	body = append(body, 0x00)
	body = append(body, 0x00, 0x02, 0x13, 0x01)
	body = append(body, 0x01, 0x00)
	extLenBuf := make([]byte, 2)
	binary.BigEndian.PutUint16(extLenBuf, uint16(len(exts)))
	body = append(body, extLenBuf...)
	body = append(body, exts...)

	hs := make([]byte, 4+len(body))
	hs[0] = 0x01
	hs[1] = byte(len(body) >> 16)
	hs[2] = byte(len(body) >> 8)
	hs[3] = byte(len(body))
	copy(hs[4:], body)

	rec := make([]byte, 5+len(hs))
	rec[0] = 0x16
	rec[1] = 0x03
	rec[2] = 0x01
	binary.BigEndian.PutUint16(rec[3:5], uint16(len(hs)))
	copy(rec[5:], hs)
	return rec
}

func TestHostOuterPortManagerDomainLockMidNginxAndGenuineVVT(t *testing.T) {
	st := newTestStack(t)
	ctx := context.Background()

	mf := version.GetManifest()
	if mf.Master != version.Master || len(mf.Components) != 3 {
		t.Fatalf("expected Master %s with 3 modular blocks, got %+v", version.Master, mf)
	}
	wantBlocks := map[string]string{
		"umbramux-ui":       "/",
		"umbramux-core":     "umbramux-core/",
		"umbramux-features": "umbramux-features/",
	}
	for _, c := range mf.Components {
		if wantPath, ok := wantBlocks[c.ID]; !ok || c.Version != version.Master || c.RepoPath != wantPath {
			t.Fatalf("component %s unexpected version/path: %+v", c.ID, c)
		}
	}
	rm := version.DefaultReleaseManifest("linux/amd64")
	if rm.Version != version.Master || len(rm.Components) != 3 || rm.BuildDate != version.BuildDate {
		t.Fatalf("unexpected DefaultReleaseManifest: %+v", rm)
	}

	stPeer, err := store.Open(st.cfg.DataDir)
	if err != nil {
		t.Fatalf("open peer store: %v", err)
	}
	syncInst, err := st.orch.CreateInstance(docker.CreateInstanceRequest{Name: "sync-check", ModuleID: "redis"})
	if err != nil {
		t.Fatalf("create sync-check: %v", err)
	}
	if _, ok := stPeer.GetInstance(syncInst.ID); !ok {
		t.Fatalf("peer store MUST immediately see instance created by another process")
	}
	if err := stPeer.DeleteInstance(syncInst.ID); err != nil {
		t.Fatalf("peer delete sync-check: %v", err)
	}
	if _, ok := st.store.GetInstance(syncInst.ID); ok {
		t.Fatalf("primary store MUST immediately observe external deletion and never resurrect deleted instance")
	}

	startMockBackend := func(reply string) (net.Listener, chan []byte) {
		ln, lErr := net.Listen("tcp", "127.0.0.1:0")
		if lErr != nil {
			t.Fatalf("listen mock backend: %v", lErr)
		}
		gotCh := make(chan []byte, 4)
		go func() {
			for {
				c, aErr := ln.Accept()
				if aErr != nil {
					return
				}
				go func(conn net.Conn) {
					defer conn.Close()
					_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
					buf := make([]byte, 8192)
					n, _ := conn.Read(buf)

					total := append([]byte(nil), buf[:n]...)
					for len(total) >= 5 && total[0] == 0x16 {
						want := 5 + int(binary.BigEndian.Uint16(total[3:5]))
						if len(total) >= want {
							break
						}
						m, rErr := conn.Read(buf)
						if m > 0 {
							total = append(total, buf[:m]...)
						}
						if rErr != nil {
							break
						}
					}
					gotCh <- total
					_, _ = conn.Write([]byte(reply))
				}(c)
			}
		}()
		return ln, gotCh
	}

	lnA, chA := startMockBackend("BACKEND-ALPHA")
	defer lnA.Close()
	lnB, chB := startMockBackend("BACKEND-BETA")
	defer lnB.Close()

	probeLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("pick ephemeral port: %v", err)
	}
	outerPort := probeLn.Addr().(*net.TCPAddr).Port
	_ = probeLn.Close()

	_, _ = st.portMgr.SetPortMode(80, "tcp", model.PortModeBypass, "", "drop", "", false)
	if _, err := st.portMgr.SetPortMode(outerPort, "tcp", model.PortModeScopedDomain, "", "drop", "", true); err != nil {
		t.Fatalf("SetPortMode outerPort: %v", err)
	}
	if _, err := st.portMgr.AddRule(outerPort, "tcp", model.PortRule{
		Name: "route-alpha", Enabled: true, SNI: "alpha.test", TargetType: "instance", Target: lnA.Addr().String(),
	}); err != nil {
		t.Fatalf("AddRule alpha: %v", err)
	}
	if _, err := st.portMgr.AddRule(outerPort, "tcp", model.PortRule{
		Name: "route-beta", Enabled: true, SNI: "beta.test", TargetType: "instance", Target: lnB.Addr().String(),
	}); err != nil {
		t.Fatalf("AddRule beta: %v", err)
	}

	if _, dupErr := st.portMgr.AddRule(outerPort, "tcp", model.PortRule{
		Name: "dup-alpha", Enabled: true, SNI: "ALPHA.TEST", TargetType: "instance", Target: lnB.Addr().String(),
	}); dupErr == nil || !strings.Contains(dupErr.Error(), "domain lock conflict") {
		t.Fatalf("expected strict 1-domain-1-backend lock rejection, got: %v", dupErr)
	}

	if err := st.portMgr.StartOuterRouter(ctx, "127.0.0.1"); err != nil {
		t.Fatalf("StartOuterRouter: %v", err)
	}
	defer st.portMgr.StopOuterRouter()

	helloA := buildTestTLSClientHello("alpha.test", []string{"h2", "http/1.1"}, 0)
	cA, err := net.DialTimeout("tcp", lnAddr(outerPort), 2*time.Second)
	if err != nil {
		t.Fatalf("dial outerPort for alpha: %v", err)
	}
	_, _ = cA.Write(helloA)
	respA := make([]byte, 64)
	_ = cA.SetReadDeadline(time.Now().Add(2 * time.Second))
	nA, _ := cA.Read(respA)
	_ = cA.Close()
	if string(respA[:nA]) != "BACKEND-ALPHA" {
		t.Fatalf("expected alpha.test -> BACKEND-ALPHA, got %q", string(respA[:nA]))
	}
	if got := <-chA; !bytes.Equal(got, helloA) {
		t.Fatalf("alpha.test passthrough bytes mutated! want %d bytes, got %d", len(helloA), len(got))
	}

	helloB := buildTestTLSClientHello("beta.test", []string{"h2"}, 2100)
	cB, err := net.DialTimeout("tcp", lnAddr(outerPort), 2*time.Second)
	if err != nil {
		t.Fatalf("dial outerPort for beta: %v", err)
	}
	_, _ = cB.Write(helloB[:1200])
	time.Sleep(25 * time.Millisecond)
	_, _ = cB.Write(helloB[1200:])
	respB := make([]byte, 64)
	_ = cB.SetReadDeadline(time.Now().Add(2 * time.Second))
	nB, _ := cB.Read(respB)
	_ = cB.Close()
	if string(respB[:nB]) != "BACKEND-BETA" {
		t.Fatalf("expected fragmented PQ beta.test -> BACKEND-BETA, got %q", string(respB[:nB]))
	}
	if got := <-chB; !bytes.Equal(got, helloB) {
		t.Fatalf("beta.test fragmented passthrough bytes mutated! want %d bytes, got %d", len(helloB), len(got))
	}

	helloEvil := buildTestTLSClientHello("evil.test", nil, 0)
	cEvil, err := net.DialTimeout("tcp", lnAddr(outerPort), 2*time.Second)
	if err != nil {
		t.Fatalf("dial outerPort for evil: %v", err)
	}
	_, _ = cEvil.Write(helloEvil)
	_ = cEvil.SetReadDeadline(time.Now().Add(2 * time.Second))
	tmp := make([]byte, 16)
	nEvil, rErr := cEvil.Read(tmp)
	_ = cEvil.Close()
	if nEvil != 0 || rErr == nil {
		t.Fatalf("expected evil.test to be dropped immediately, got n=%d err=%v", nEvil, rErr)
	}

	if _, err := st.portMgr.AddRule(outerPort, "tcp", model.PortRule{
		Name: "bare-ip-panel", Enabled: true, SNI: "192.0.2.196", TargetType: "instance", Target: lnA.Addr().String(),
	}); err != nil {
		t.Fatalf("AddRule bare-ip-panel: %v", err)
	}
	_ = st.portMgr.SyncOuterRouter(ctx)
	helloBareIP := buildTestTLSClientHello("", []string{"h2", "http/1.1"}, 0)
	cBare, err := net.DialTimeout("tcp", lnAddr(outerPort), 2*time.Second)
	if err != nil {
		t.Fatalf("dial outerPort for bare-IP: %v", err)
	}
	_, _ = cBare.Write(helloBareIP)
	respBare := make([]byte, 64)
	_ = cBare.SetReadDeadline(time.Now().Add(2 * time.Second))
	nBare, _ := cBare.Read(respBare)
	_ = cBare.Close()
	if string(respBare[:nBare]) != "BACKEND-ALPHA" {
		t.Fatalf("expected RFC 6066 empty-SNI bare-IP TLS -> BACKEND-ALPHA, got %q", string(respBare[:nBare]))
	}
	<-chA
	time.Sleep(60 * time.Millisecond)
	logBytes, err := os.ReadFile(filepath.Join(st.cfg.LogsDir(), "port-gateway-stream.log"))
	if err != nil || !strings.Contains(string(logBytes), "|alpha.test|") || !strings.Contains(string(logBytes), "|beta.test|") || !strings.Contains(string(logBytes), "|evil.test|-|444|") {
		t.Fatalf("expected host outer router stream log with alpha.test, beta.test, and evil.test 444, got:\n%s (err=%v)", string(logBytes), err)
	}
	st.portMgr.StopOuterRouter()

	_, _ = st.orch.CreateInstance(docker.CreateInstanceRequest{
		Name: "clash-a", ModuleID: "redis", Ports: []model.PortMapping{{HostPort: 9999, ContainerPort: 6379, Protocol: "tcp"}},
	})
	_, _ = st.orch.CreateInstance(docker.CreateInstanceRequest{
		Name: "clash-b", ModuleID: "redis", Ports: []model.PortMapping{{HostPort: 9999, ContainerPort: 6379, Protocol: "tcp"}},
	})
	dbg := st.portMgr.DebugReport()
	foundBypassClash := false
	for _, c := range dbg.Conflicts {
		if c.Kind == "bypass_multi_owner" && c.Port == 9999 {
			foundBypassClash = true
		}
	}
	if dbg.Healthy || !foundBypassClash {
		t.Fatalf("expected full-mode DebugReport to catch bypass multi-container collision on 9999/tcp: %+v", dbg.Conflicts)
	}
	_ = st.orch.Remove(ctx, "clash-a", true)
	_ = st.orch.Remove(ctx, "clash-b", true)

	vvrRes, err := st.rec.Apply(ctx, model.RecipeDeployRequest{RecipeID: "vvr", Domain: "203.0.113.201", SNI: "www.microsoft.com", Port: 443}, false)
	if err != nil || len(vvrRes.Instances) != 1 {
		t.Fatalf("Apply vvr: %v", err)
	}
	vvtRes, err := st.rec.Apply(ctx, model.RecipeDeployRequest{RecipeID: "vvt", Domain: "vvt.example.com", Port: 443}, false)
	if err != nil || len(vvtRes.Instances) != 1 {
		t.Fatalf("Apply vvt alongside vvr: %v", err)
	}
	vvtInst := vvtRes.Instances[0]
	vvtCfg, _ := st.esc.ReadFile(vvtInst.ID, "config.json")
	if !strings.Contains(vvtCfg, `"flow": "xtls-rprx-vision"`) || !strings.Contains(vvtCfg, `"umbramux-mid-nginx:80"`) {
		t.Fatalf("VVT config.json MUST be genuine Xray VLESS+Vision+TLS with fallback -> umbramux-mid-nginx:80:\n%s", vvtCfg)
	}

	if lock1, ok := st.portMgr.CheckDomainLock(443, "tcp", "www.microsoft.com", ""); !ok || lock1.Target != vvrRes.Instances[0].ID {
		t.Fatalf("expected VVR SNI auto-locked on 443/tcp, got ok=%v lock=%+v", ok, lock1)
	}
	if lock2, ok := st.portMgr.CheckDomainLock(443, "tcp", "vvt.example.com", ""); !ok || lock2.Target != vvtInst.ID {
		t.Fatalf("expected VVT SNI locked on 443/tcp, got ok=%v lock=%+v", ok, lock2)
	}

	certsList := st.certs.ListWithStatus()
	foundTLSBind := false
	for _, cs := range certsList {
		if strings.EqualFold(cs.Domain, "vvt.example.com") {
			for _, b := range cs.BoundTo {
				if b == "proxy:"+vvtInst.ID {
					foundTLSBind = true
				}
			}
		}
	}
	if !foundTLSBind {
		t.Fatalf("expected TLS Manager CertStatus.BoundTo to include proxy:%s, got %+v", vvtInst.ID, certsList)
	}

	if _, err := st.portMgr.AddMidNginxRoute(ctx, model.MidNginxRoute{
		Domain: "vvt.example.com", TargetType: "external_site", Target: "https://example.com", Enabled: true,
	}, true, false); err == nil {
		t.Fatalf("mid-nginx MUST reject domain already locked by VVT proxy on 443/tcp")
	}
	midRoute, err := st.portMgr.AddMidNginxRoute(ctx, model.MidNginxRoute{
		Domain: "app.example.com", TargetType: "external_site", Target: "https://discord.com", EnableWS: true, Enabled: true,
	}, true, false)
	if err != nil {
		t.Fatalf("AddMidNginxRoute app.example.com: %v", err)
	}
	midCfg := st.portMgr.RenderMidNginxConfig()
	if !strings.Contains(midCfg, "server_name app.example.com;") || !strings.Contains(midCfg, "proxy_ssl_server_name on;") {
		t.Fatalf("mid-nginx config missing external HTTPS site / SNI directives:\n%s", midCfg)
	}

	st.runner.calls = nil
	if err := st.orch.Remove(ctx, vvtInst.ID, true); err != nil {
		t.Fatalf("Remove vvtInst: %v", err)
	}
	usedForceRm := false
	for _, call := range st.runner.calls {
		if strings.Contains(call, "rm -f umbramux-"+vvtInst.ID) {
			usedForceRm = true
		}
	}
	if !usedForceRm {
		t.Fatalf("expected Orchestrator.Remove to guarantee cleanup via docker rm -f fallback, calls=%v", st.runner.calls)
	}
	if _, stillMid := st.store.GetInstance(portmgr.MidNginxInstanceID); !stillMid {
		t.Fatalf("deleting proxy node MUST NOT delete independent mid-nginx!")
	}
	if _, stillRoute := st.store.GetMidNginxRoute(midRoute.ID); !stillRoute {
		t.Fatalf("deleting proxy node MUST NOT delete user's mid-nginx web route!")
	}

	if _, err := st.orch.RemoveContainer(ctx, "--all", true); err == nil {
		t.Fatalf("expected flag injection guard on RemoveContainer(--all)")
	}
	if _, err := st.orch.RemoveImage(ctx, "-f", true); err == nil {
		t.Fatalf("expected flag injection guard on RemoveImage(-f)")
	}
	st.runner.calls = nil
	_, _ = st.orch.ContainerAction(ctx, "umbramux-zombie", "stop")
	_, _ = st.orch.RemoveContainer(ctx, "umbramux-zombie", true)
	_, _ = st.orch.RemoveImage(ctx, "nginx:alpine", true)
	joined := strings.Join(st.runner.calls, "\n")
	if !strings.Contains(joined, "stop umbramux-zombie") || !strings.Contains(joined, "rm -f umbramux-zombie") || !strings.Contains(joined, "rmi -f nginx:alpine") {
		t.Fatalf("unexpected direct docker control calls:\n%s", joined)
	}

	freshSt := newTestStack(t)
	freshPols := freshSt.portMgr.EnsureDefaultPolicies()
	for _, fp := range freshPols {
		if fp.Port == 80 && fp.Protocol == "tcp" && fp.Mode != model.PortModeDirect {
			t.Fatalf("fresh VPS 80/tcp MUST default to direct, got %s", fp.Mode)
		}
	}

	vvrRun, err := freshSt.rec.Apply(ctx, model.RecipeDeployRequest{RecipeID: "vvr", Domain: "203.0.113.201", SNI: "www.apple.com", Port: 443}, true)
	if err != nil || len(vvrRun.Instances) != 1 {
		t.Fatalf("fresh vvr autoStart: %v", err)
	}
	freshSt.runner.calls = nil
	vvtRun, err := freshSt.rec.Apply(ctx, model.RecipeDeployRequest{RecipeID: "vvt", Domain: "edge.example.com", Port: 443}, true)
	if err != nil || len(vvtRun.Instances) != 1 {
		t.Fatalf("fresh vvt alongside running vvr: %v", err)
	}
	restartedVVR := false
	for _, call := range freshSt.runner.calls {
		if strings.Contains(call, "compose -p umbramux-"+vvrRun.Instances[0].ID+" up -d") {
			restartedVVR = true
		}
	}
	if !restartedVVR {
		t.Fatalf("expected atomic EnsureManagedPortRule to recreate running demoted VVR container so host 443 is freed before outer router binds! calls:\n%s", strings.Join(freshSt.runner.calls, "\n"))
	}

	if _, err := os.Stat(filepath.Join(freshSt.cfg.WebrootDir(), "index.html")); err != nil {
		t.Fatalf("expected default webroot index.html seeded for VVT fallback: %v", err)
	}

	if _, err := freshSt.portMgr.AddMidNginxRoute(ctx, model.MidNginxRoute{
		Domain: "bad.example.com", TargetType: "webroot", Target: "../../etc", Enabled: true,
	}, true, false); err == nil {
		t.Fatalf("expected mid-nginx webroot to reject '..' path traversal")
	}
	extApp, err := freshSt.orch.CreateCustomImage(docker.CustomImageRequest{
		Name: "ext-blog", Image: "nginx:alpine", InternalPort: 80,
	})
	if err != nil {
		t.Fatalf("create ext-blog: %v", err)
	}
	if _, err := freshSt.portMgr.AddMidNginxRoute(ctx, model.MidNginxRoute{
		Domain: "blog.example.com", TargetType: "instance", Target: extApp.ID + ":80", Enabled: true,
	}, true, false); err != nil {
		t.Fatalf("bind blog.example.com: %v", err)
	}
	if _, locked := freshSt.portMgr.CheckDomainLock(443, "tcp", "blog.example.com", ""); !locked {
		t.Fatalf("expected blog.example.com locked on 443/tcp")
	}
	if err := freshSt.orch.Remove(ctx, extApp.ID, true); err != nil {
		t.Fatalf("remove ext-blog: %v", err)
	}
	if _, stillLocked := freshSt.portMgr.CheckDomainLock(443, "tcp", "blog.example.com", ""); stillLocked {
		t.Fatalf("deleting ext-blog MUST cascade-release its outer 443/tcp mid_nginx domain lock!")
	}

	syncCfg := &config.Config{PanelMode: config.PanelModePort443Sync, PanelTLSTier: config.TLSTierSelfSigned}
	if !syncCfg.UsesTLS() {
		t.Fatalf("port_443_sync MUST serve native Go HTTPS (UsesTLS() == true) so Host OuterRouter L4 passthrough works without mid-nginx")
	}
	freshSt.runner.calls = nil
	_, _, _ = freshSt.certs.IssueACME(ctx, certs.ACMERequest{Domain: "pp.spst.uk", Challenge: "standalone"})
	acmeCalls := strings.Join(freshSt.runner.calls, "\n")
	if !strings.Contains(acmeCalls, "--keylength ec-384") || strings.Contains(acmeCalls, "--keylength ec-256") {
		t.Fatalf("expected acme.sh to use --keylength ec-384 (ec-256 deprecated), got:\n%s", acmeCalls)
	}
}

func lnAddr(port int) string {
	return (&net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port}).String()
}
