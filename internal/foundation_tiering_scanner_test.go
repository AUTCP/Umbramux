package internal_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/umbramux/umbramux/umbramux-core/appstore"
	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/docker"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/registry"
	"github.com/umbramux/umbramux/umbramux-core/store"
)

type cacheMockRunner struct {
	pulled []string
	images string
}

func (r *cacheMockRunner) Run(_ context.Context, _ string, name string, args ...string) (string, error) {
	if len(args) > 0 && args[0] == "images" {
		return r.images, nil
	}
	if len(args) >= 2 && args[0] == "pull" {
		r.pulled = append(r.pulled, args[1])
		return "Downloaded newer image for " + args[1], nil
	}
	return "ok", nil
}

func (r *cacheMockRunner) Stream(_ context.Context, _ string, stdout, _ io.Writer, _ string, _ ...string) error {
	_, _ = io.WriteString(stdout, "ok\n")
	return nil
}

func TestEditionReTieringMariaDBAndSandboxPresets(t *testing.T) {
	st := newTestStack(t)

	stdMods := st.reg.ListByEdition("", config.EditionStandard)
	for _, m := range stdMods {
		if m.ApproxSizeMB > 240 {
			t.Fatalf("standard edition module %q exceeds 240MB cap: %dMB", m.ID, m.ApproxSizeMB)
		}
	}

	wsCat := st.rec.WebStackCatalog()
	pieceEd := map[string]string{}
	for _, p := range wsCat.IngressPieces {
		pieceEd[p.ID] = p.Edition
	}
	for _, p := range wsCat.RuntimePieces {
		pieceEd[p.ID] = p.Edition
	}
	for _, p := range wsCat.AddonPieces {
		pieceEd[p.ID] = p.Edition
	}
	for _, id := range []string{"nginx", "caddy", "python", "nodejs", "golang", "bash", "redis", "cron"} {
		if pieceEd[id] != config.EditionStandard {
			t.Fatalf("webstack piece %q expected standard edition, got %q", id, pieceEd[id])
		}
	}
	for _, id := range []string{"rust", "cpp", "php", "postgres", "mariadb", "mysql"} {
		if pieceEd[id] != config.EditionFull {
			t.Fatalf("webstack piece %q expected full edition, got %q", id, pieceEd[id])
		}
	}

	prev, err := st.rec.PreviewWebStack(model.WebStackBuildRequest{
		StackName: "cms-maria",
		Ingress:   "caddy",
		Runtimes:  []string{"nodejs"},
		Addons:    []string{"mariadb"},
	})
	if err != nil {
		t.Fatalf("PreviewWebStack with mariadb: %v", err)
	}
	if prev.EnvSummary["MARIADB_HOST"] != "umbramux-cms-maria-mariadb" || !strings.Contains(prev.EnvSummary["MARIADB_DSN"], ":3306)/app") {
		t.Fatalf("unexpected mariadb env summary: %+v", prev.EnvSummary)
	}
	if !strings.Contains(prev.ComposeYAML, "image: mariadb:11.4") {
		t.Fatalf("expected mariadb:11.4 in compose preview:\n%s", prev.ComposeYAML)
	}

	built, err := st.rec.BuildWebStack(context.Background(), model.WebStackBuildRequest{
		StackName: "cms-maria",
		Ingress:   "caddy",
		Runtimes:  []string{"nodejs"},
		Addons:    []string{"mariadb"},
	}, false)
	if err != nil {
		t.Fatalf("BuildWebStack with mariadb: %v", err)
	}
	if len(built.Instances) != 3 {
		t.Fatalf("expected 3 instances in mariadb stack, got %d", len(built.Instances))
	}
	mariaInst, ok := st.store.GetInstance("cms-maria-mariadb")
	if !ok || mariaInst.Env["MARIADB_DATABASE"] != "app" || mariaInst.Env["MARIADB_ROOT_PASSWORD"] == "" {
		t.Fatalf("unexpected mariadb instance env: ok=%v inst=%+v", ok, mariaInst)
	}

	for _, distro := range st.orch.SandboxCatalog() {
		foundBuild := false
		foundDB := false
		for _, p := range distro.PackagePresets {
			if p.ID == "build-essential" && p.Edition == config.EditionFull && len(p.Packages) >= 3 {
				foundBuild = true
			}
			if p.ID == "db-clients" && p.Edition == config.EditionFull && len(p.Packages) >= 3 {
				foundDB = true
			}
		}
		if !foundBuild || !foundDB {
			t.Fatalf("distro %q missing full sandbox presets: %+v", distro.ID, distro.PackagePresets)
		}
	}
}

func TestSupplementEngineMirrorAndCustomCoreURLs(t *testing.T) {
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
	runner := &cacheMockRunner{
		images: "img1\tnginx\t1.27-alpine\t45MB\t2 days ago\nimg2\tghcr.io/xtls/xray-core\tlatest\t35MB\t1 day ago\n",
	}
	orch := docker.NewOrchestrator(cfg, st, reg, runner)

	if err := cfg.Update(func(c *config.Config) error {
		c.ImageRegistryMirror = "mirror.example.com"
		c.CustomCoreURLs = map[string]string{
			"sing-box": "registry.example.net/custom/sing-box:v1.11.0",
			"xray":     "https://downloads.example.com/xray-release.tar.gz",
		}
		return nil
	}); err != nil {
		t.Fatalf("cfg.Update: %v", err)
	}

	refNG, srcNG, ovNG := orch.ResolveImageRef("nginx", "nginx", "1.27-alpine")
	if !ovNG || srcNG != "registry_mirror" || refNG != "mirror.example.com/library/nginx:1.27-alpine" {
		t.Fatalf("expected mirror rewrite for docker hub official image, got ref=%q src=%q ov=%v", refNG, srcNG, ovNG)
	}
	refSB, srcSB, ovSB := orch.ResolveImageRef("sing-box", "ghcr.io/sagernet/sing-box", "v1.10.7")
	if !ovSB || srcSB != "custom_override" || refSB != "registry.example.net/custom/sing-box:v1.11.0" {
		t.Fatalf("expected custom image override for sing-box, got ref=%q src=%q ov=%v", refSB, srcSB, ovSB)
	}
	refXR, srcXR, ovXR := orch.ResolveImageRef("xray", "ghcr.io/xtls/xray-core", "latest")
	if ovXR || srcXR != "default" || refXR != "ghcr.io/xtls/xray-core:latest" {
		t.Fatalf("https download URL must not replace docker image ref, got ref=%q src=%q ov=%v", refXR, srcXR, ovXR)
	}

	sbInst, err := orch.CreateInstance(docker.CreateInstanceRequest{Name: "sb-override", ModuleID: "sing-box"})
	if err != nil {
		t.Fatalf("CreateInstance sing-box: %v", err)
	}
	specSB, _ := reg.Get("sing-box")
	comp := orch.RenderInstanceCompose(sbInst, specSB)
	if !strings.Contains(comp, "image: registry.example.net/custom/sing-box:v1.11.0") {
		t.Fatalf("expected custom override image in rendered compose:\n%s", comp)
	}

	status := orch.SupplementStatus(context.Background())
	if !status.DockerOK || status.CurrentEdition != config.EditionStandard {
		t.Fatalf("unexpected supplement status header: %+v", status)
	}
	if status.StandardCached != 3 || status.TotalCachedCount != 3 {
		t.Fatalf("expected 3 cached standard modules (nginx, camouflage-static, xray), got std=%d total=%d", status.StandardCached, status.TotalCachedCount)
	}

	pullRep, err := orch.SupplementModules(context.Background(), docker.SupplementPullRequest{
		ModuleIDs:     []string{"mariadb", "sing-box"},
		UpgradeToFull: false,
	})
	if err != nil {
		t.Fatalf("SupplementModules selective pull: %v", err)
	}
	if pullRep.Edition != config.EditionStandard || pullRep.UpgradedToFull || pullRep.PulledCount != 2 || pullRep.FailedCount != 0 {
		t.Fatalf("unexpected selective pull report: %+v", pullRep)
	}
	if len(runner.pulled) != 2 || runner.pulled[0] != "mirror.example.com/library/mariadb:11.4" || runner.pulled[1] != "registry.example.net/custom/sing-box:v1.11.0" {
		t.Fatalf("unexpected pulled refs: %+v", runner.pulled)
	}

	upRep, err := orch.SupplementModules(context.Background(), docker.SupplementPullRequest{
		UpgradeToFull: true,
	})
	if err != nil {
		t.Fatalf("SupplementModules upgrade only: %v", err)
	}
	if !upRep.UpgradedToFull || upRep.Edition != config.EditionFull || cfg.Snapshot().Edition != config.EditionFull {
		t.Fatalf("expected edition upgrade to full, got %+v", upRep)
	}
}

func TestComposeSecurityScannerAndSourceURLValidation(t *testing.T) {
	benign := `
name: filebrowser
services:
  filebrowser:
    image: filebrowser/filebrowser:v2.31.2
    environment:
      - PUID=1000
      - FB_BASEURL=${BASE_URL:-/files}
    volumes:
      - ./data:/srv
x-casaos:
  title:
    en_us: FileBrowser
`
	lowRep := appstore.ScanComposeYAML(benign)
	if !lowRep.Valid || lowRep.RiskLevel != "low" || lowRep.RequiresExplicitAck || !lowRep.HasCasaOSMeta {
		t.Fatalf("expected benign low-risk CasaOS compose, got %+v", lowRep)
	}
	if len(lowRep.Services) != 1 || lowRep.Services[0] != "filebrowser" {
		t.Fatalf("unexpected services: %+v", lowRep.Services)
	}
	foundEnv := false
	for _, k := range lowRep.EnvVars {
		if k == "BASE_URL" {
			foundEnv = true
		}
	}
	if !foundEnv {
		t.Fatalf("expected BASE_URL extracted from env_vars: %+v", lowRep.EnvVars)
	}

	critical := `
services:
  danger:
    image: example/tool:latest
    privileged: true
    network_mode: host
    pid: host
    security_opt:
    - seccomp:unconfined
    cap_add:
      - SYS_ADMIN
    ports:
      - "443:443/tcp"
    volumes:
    - /var/run/docker.sock:/var/run/docker.sock
    - /opt/umbramux/config.json:/stolen.json
    - source: /etc/passwd
      target: /mnt/passwd
`
	critRep := appstore.ScanComposeYAML(critical)
	if !critRep.Valid || critRep.RiskLevel != "critical" || !critRep.HasCritical || !critRep.RequiresExplicitAck {
		t.Fatalf("expected critical risk report, got %+v", critRep)
	}
	codes := map[string]bool{}
	for _, f := range critRep.Findings {
		codes[f.Code] = true
	}
	for _, wantCode := range []string{
		"PRIVILEGED_MODE",
		"HOST_NETWORK_MODE",
		"HOST_NAMESPACE_SHARE",
		"SECURITY_OPT_DISABLED",
		"DANGEROUS_CAPABILITY",
		"PORT_CONFLICT_443_80",
		"DOCKER_SOCK_MOUNT",
		"UMBRAMUX_DATA_MOUNT",
		"SENSITIVE_HOST_MOUNT",
		"UNPINNED_LATEST_IMAGE",
	} {
		if !codes[wantCode] {
			t.Fatalf("missing expected finding code %q in %+v", wantCode, critRep.Findings)
		}
	}

	for _, bad := range []string{
		"http://example.com/store.json",
		"file:///etc/passwd",
		"https://127.0.0.1/store.json",
		"https://169.254.169.254/latest/meta-data",
		"https://192.168.1.10/store.json",
		"https://localhost/store.json",
		"https://user:pass@example.com/store.json",
	} {
		if _, err := appstore.ValidateSourceURL(bad); err == nil {
			t.Fatalf("expected ValidateSourceURL to reject %q", bad)
		}
	}
	if got, err := appstore.ValidateSourceURL("https://github.com/IceWhaleTech/CasaOS-AppStore"); err != nil || got == "" {
		t.Fatalf("expected valid https github URL, got %q err=%v", got, err)
	}
}

func TestRuntimeAndAppStoreAPIEndpoints(t *testing.T) {
	st := newTestStack(t)
	ts := httptest.NewServer(st.srv.Handler())
	defer ts.Close()
	token := st.cfg.GetAPIToken()

	doReq := func(method, path string, body any) (*http.Response, []byte) {
		t.Helper()
		var rdr io.Reader
		if body != nil {
			raw, _ := json.Marshal(body)
			rdr = bytes.NewReader(raw)
		}
		req, err := http.NewRequest(method, ts.URL+"/api/v1"+path, rdr)
		if err != nil {
			t.Fatalf("NewRequest: %v", err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("Do %s %s: %v", method, path, err)
		}
		data, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return resp, data
	}

	resp, data := doReq(http.MethodGet, "/runtime/supplement", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /runtime/supplement -> %d: %s", resp.StatusCode, string(data))
	}
	var sup docker.SupplementStatusReport
	if err := json.Unmarshal(data, &sup); err != nil {
		t.Fatalf("decode supplement: %v", err)
	}
	if sup.TotalModuleCount < 31 || sup.CurrentEdition != config.EditionStandard {
		t.Fatalf("unexpected supplement report: total=%d edition=%q", sup.TotalModuleCount, sup.CurrentEdition)
	}

	resp, data = doReq(http.MethodGet, "/appstore/sources", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /appstore/sources -> %d: %s", resp.StatusCode, string(data))
	}
	var srcResp struct {
		SchemaVersion      string                  `json:"schema_version"`
		DisclaimerAccepted bool                    `json:"disclaimer_accepted"`
		StrictScanMode     bool                    `json:"strict_scan_mode"`
		Sources            []config.AppStoreSource `json:"sources"`
	}
	_ = json.Unmarshal(data, &srcResp)
	if srcResp.SchemaVersion != appstore.SchemaVersion || srcResp.DisclaimerAccepted || !srcResp.StrictScanMode || len(srcResp.Sources) < 3 {
		t.Fatalf("unexpected initial /appstore/sources: %+v", srcResp)
	}
	for _, src := range srcResp.Sources {
		if src.Enabled {
			t.Fatalf("all preset sources must be disabled by default: %+v", src)
		}
	}

	srcResp.Sources[0].Enabled = true
	resp, data = doReq(http.MethodPut, "/appstore/sources", map[string]any{"sources": srcResp.Sources})
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(data), "disclaimer") {
		t.Fatalf("expected 400 disclaimer gate before enabling source, got %d: %s", resp.StatusCode, string(data))
	}

	resp, data = doReq(http.MethodPost, "/appstore/disclaimer/accept", map[string]any{"accept": true})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /appstore/disclaimer/accept -> %d: %s", resp.StatusCode, string(data))
	}

	customSources := append(srcResp.Sources, config.AppStoreSource{
		ID:      "my-team-store",
		Name:    "Team Store",
		URL:     "https://apps.example.org/store.json",
		Format:  appstore.FormatUmbramuxV1,
		Enabled: true,
	})
	resp, data = doReq(http.MethodPut, "/appstore/sources", map[string]any{"sources": customSources})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /appstore/sources after disclaimer accept -> %d: %s", resp.StatusCode, string(data))
	}

	resp, data = doReq(http.MethodPost, "/appstore/disclaimer/accept", map[string]any{"accept": false})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("revoke disclaimer -> %d: %s", resp.StatusCode, string(data))
	}
	var revResp struct {
		DisclaimerAccepted bool                    `json:"disclaimer_accepted"`
		Sources            []config.AppStoreSource `json:"sources"`
	}
	_ = json.Unmarshal(data, &revResp)
	if revResp.DisclaimerAccepted {
		t.Fatalf("expected disclaimer_accepted=false after revoke")
	}
	for _, s := range revResp.Sources {
		if s.Enabled {
			t.Fatalf("revoking disclaimer must auto-disable all sources: %+v", s)
		}
	}

	resp, data = doReq(http.MethodPut, "/runtime/settings", map[string]any{
		"edition":               "full",
		"image_registry_mirror": "https://mirror.example.com/",
		"custom_core_urls": map[string]string{
			"mariadb": "registry.example.com/db/mariadb:11.4",
		},
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /runtime/settings -> %d: %s", resp.StatusCode, string(data))
	}
	if st.cfg.Snapshot().ImageRegistryMirror != "mirror.example.com" || st.cfg.Snapshot().Edition != config.EditionFull {
		t.Fatalf("runtime settings not persisted: %+v", st.cfg.Snapshot())
	}

	resp, data = doReq(http.MethodPost, "/appstore/scan-compose", map[string]any{
		"compose_yaml": "services:\n  web:\n    image: nginx:1.27-alpine\n    privileged: true\n",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /appstore/scan-compose -> %d: %s", resp.StatusCode, string(data))
	}
	var scanResp struct {
		StrictScanMode bool                       `json:"strict_scan_mode"`
		Report         appstore.ComposeRiskReport `json:"report"`
	}
	_ = json.Unmarshal(data, &scanResp)
	if !scanResp.StrictScanMode || !scanResp.Report.HasCritical || !scanResp.Report.StrictScanBlocked {
		t.Fatalf("expected strict_scan_blocked on privileged compose: %+v", scanResp)
	}
}
