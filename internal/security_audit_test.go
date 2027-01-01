package internal_test

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/umbramux/umbramux/cli"
	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/ingress"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/netutil"
	"github.com/umbramux/umbramux/umbramux-core/runtime"
	"github.com/umbramux/umbramux/umbramux-core/spec"
	"github.com/umbramux/umbramux/umbramux-features/security"
)

func TestConfigUpdateDeadlockRollbackAndLegacyMigration(t *testing.T) {
	st := newTestStack(t)

	origRegion := st.cfg.NodeRegion
	err := st.cfg.Update(func(c *config.Config) error {
		c.NodeRegion = "should-rollback"
		return errors.New("abort")
	})
	if err == nil {
		t.Fatalf("expected Update error")
	}
	if st.cfg.Snapshot().NodeRegion != origRegion {
		t.Fatalf("expected Update rollback to preserve NodeRegion=%q, got %q", origRegion, st.cfg.Snapshot().NodeRegion)
	}

	ts := httptest.NewServer(st.srv.Handler())
	defer ts.Close()
	client := &http.Client{Timeout: 5 * time.Second}

	body := `{"panel_mode":"localhost_only","node_role":"master","node_region":"Tokyo","master_endpoint":"https://m.example.com:54321"}`
	req, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/v1/panel-config", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+st.cfg.APIToken)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("PUT /panel-config failed (possible deadlock): %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(resp.Body)
		t.Fatalf("PUT /panel-config expected 200, got %d: %s", resp.StatusCode, string(raw))
	}

	getReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/panel-config", nil)
	getReq.Header.Set("Authorization", "Bearer "+st.cfg.APIToken)
	getResp, err := client.Do(getReq)
	if err != nil {
		t.Fatalf("GET /panel-config failed: %v", err)
	}
	defer getResp.Body.Close()
	var pcfg map[string]any
	if err := json.NewDecoder(getResp.Body).Decode(&pcfg); err != nil {
		t.Fatalf("decode panel-config: %v", err)
	}
	if pcfg["node_role"] != config.RoleMaster || pcfg["node_region"] != "Tokyo" || pcfg["sub_token"] == "" || pcfg["sub_base"] == "" {
		t.Fatalf("unexpected GET /panel-config payload: %+v", pcfg)
	}

	migDir := t.TempDir()
	legacyJSON := `{"listen_addr":"127.0.0.1:20530","api_token":"legacy-plain-secret-123456","panel_mode":"localhost_only","panel_tls_tier":"none"}`
	if err := os.WriteFile(filepath.Join(migDir, "config.json"), []byte(legacyJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded, err := config.Load(migDir)
	if err != nil {
		t.Fatalf("config.Load legacy: %v", err)
	}
	if !loaded.VerifyToken("legacy-plain-secret-123456") {
		t.Fatalf("expected migrated config to verify legacy token")
	}
	onDisk, err := os.ReadFile(filepath.Join(migDir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(onDisk), "legacy-plain-secret-123456") {
		t.Fatalf("plaintext api_token must be stripped from disk after migration: %s", string(onDisk))
	}
	if !strings.Contains(string(onDisk), `"api_key_hash"`) || !strings.Contains(string(onDisk), `"panel_path"`) {
		t.Fatalf("expected migrated hash & stealth paths persisted on disk: %s", string(onDisk))
	}
}

func TestAuthSecurityCSPHostGuardAndSessionLifecycle(t *testing.T) {
	st := newTestStack(t)
	if err := st.cfg.Update(func(c *config.Config) error {
		c.Username = "auditor"
		c.SetPassword("InitialPass123!")
		c.AllowedHosts = []string{"panel.valid.test"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	ts := httptest.NewServer(st.srv.Handler())
	defer ts.Close()
	panelPath := st.cfg.EffectivePanelPath()

	forgedReq, _ := http.NewRequest(http.MethodGet, ts.URL+panelPath+"/", nil)
	forgedReq.Host = "localhost"
	forgedReq.Header.Set("X-Forwarded-For", "203.0.113.10")
	forgedResp, err := http.DefaultClient.Do(forgedReq)
	if err != nil {
		t.Fatal(err)
	}
	forgedResp.Body.Close()
	if forgedResp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for forged Host: localhost with X-Forwarded-For, got %d", forgedResp.StatusCode)
	}

	uiReq, _ := http.NewRequest(http.MethodGet, ts.URL+panelPath+"/", nil)
	uiReq.Host = "panel.valid.test"
	uiResp, err := http.DefaultClient.Do(uiReq)
	if err != nil {
		t.Fatal(err)
	}
	uiResp.Body.Close()
	csp := uiResp.Header.Get("Content-Security-Policy")
	if !strings.Contains(csp, "script-src 'self' 'unsafe-inline'") || !strings.Contains(csp, "object-src 'none'") {
		t.Fatalf("unexpected panel CSP header: %q", csp)
	}

	login := func(pass string) *http.Cookie {
		req, _ := http.NewRequest(http.MethodPost, ts.URL+panelPath+"/api/auth/login", strings.NewReader(`{"username":"auditor","password":"`+pass+`"}`))
		req.Host = "panel.valid.test"
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("login err: %v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200 login, got %d", resp.StatusCode)
		}
		for _, ck := range resp.Cookies() {
			if ck.Name == "sid" {
				return ck
			}
		}
		t.Fatalf("missing sid cookie")
		return nil
	}

	sessA := login("InitialPass123!")
	sessB := login("InitialPass123!")

	for _, ep := range []struct {
		path string
		body string
	}{
		{"/api/admin/rotate-api-key", `{"password":"WrongPass999"}`},
		{"/api/admin/change-password", `{"current_password":"WrongPass999","new_password":"NewValidPass123"}`},
	} {
		req, _ := http.NewRequest(http.MethodPost, ts.URL+panelPath+ep.path, strings.NewReader(ep.body))
		req.Host = "panel.valid.test"
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(sessA)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("expected 403 on wrong password for %s, got %d", ep.path, resp.StatusCode)
		}
	}

	nestReq, _ := http.NewRequest(http.MethodPost, ts.URL+panelPath+"/api/core/admin/rotate-api-key", strings.NewReader(`{}`))
	nestReq.Host = "panel.valid.test"
	nestReq.AddCookie(sessA)
	nestResp, err := http.DefaultClient.Do(nestReq)
	if err != nil {
		t.Fatal(err)
	}
	nestResp.Body.Close()
	if nestResp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for nested /api/core/admin/* route, got %d", nestResp.StatusCode)
	}

	cpReq, _ := http.NewRequest(http.MethodPost, ts.URL+panelPath+"/api/admin/change-password", strings.NewReader(`{"current_password":"InitialPass123!","new_password":"RotatedPass456!"}`))
	cpReq.Host = "panel.valid.test"
	cpReq.Header.Set("Content-Type", "application/json")
	cpReq.AddCookie(sessA)
	cpResp, err := http.DefaultClient.Do(cpReq)
	if err != nil {
		t.Fatal(err)
	}
	cpResp.Body.Close()
	if cpResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 change-password, got %d", cpResp.StatusCode)
	}

	checkMe := func(path string, ck *http.Cookie) int {
		req, _ := http.NewRequest(http.MethodGet, ts.URL+path+"/api/auth/me", nil)
		req.Host = "panel.valid.test"
		req.AddCookie(ck)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if code := checkMe(panelPath, sessA); code != http.StatusOK {
		t.Fatalf("expected active session A to remain valid after change-password, got %d", code)
	}
	if code := checkMe(panelPath, sessB); code != http.StatusUnauthorized {
		t.Fatalf("expected sibling session B to be revoked after change-password, got %d", code)
	}

	newPath := "/p-renamed-v045"
	polReq, _ := http.NewRequest(http.MethodPut, ts.URL+panelPath+"/api/admin/security-policy", strings.NewReader(`{"panel_path":"`+newPath+`"}`))
	polReq.Host = "panel.valid.test"
	polReq.Header.Set("Content-Type", "application/json")
	polReq.AddCookie(sessA)
	polResp, err := http.DefaultClient.Do(polReq)
	if err != nil {
		t.Fatal(err)
	}
	defer polResp.Body.Close()
	if polResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 security-policy rename, got %d", polResp.StatusCode)
	}
	var newSessCookie *http.Cookie
	for _, ck := range polResp.Cookies() {
		if ck.Name == "sid" && ck.Path == newPath+"/" && ck.Value != "" {
			newSessCookie = ck
		}
	}
	if newSessCookie == nil {
		t.Fatalf("expected re-issued sid cookie on %s/, got cookies=%+v", newPath+"/", polResp.Cookies())
	}
	if code := checkMe(newPath, newSessCookie); code != http.StatusOK {
		t.Fatalf("expected active session to stay valid on renamed panel_path %s, got %d", newPath, code)
	}
}

func TestPortMgrRawMidNginxCertCronAndContractSafety(t *testing.T) {
	st := newTestStack(t)

	if _, err := st.portMgr.SetPortMode(8443, "tcp", model.PortModeRaw, "", "drop", "", false); err != nil {
		t.Fatalf("SetPortMode raw: %v", err)
	}
	if _, err := st.portMgr.SetPortCustomSnippet(8443, "tcp", "proxy_timeout 30s;"); err != nil {
		t.Fatalf("SetPortCustomSnippet: %v", err)
	}
	foundOverride := false
	for _, e := range st.portMgr.Matrix() {
		if e.Port == 8443 && e.Protocol == "tcp" && e.ListenerKind == "nginx_override" {
			foundOverride = true
		}
	}
	if !foundOverride {
		t.Fatalf("expected 8443/tcp in PortModeRaw+snippet to report ListenerKind=nginx_override, got %+v", st.portMgr.Matrix())
	}

	if err := st.cfg.Update(func(c *config.Config) error {
		c.PanelMode = config.PanelModeLocalhostOnly
		c.PanelPath = "/p-secret-local"
		c.SubPath = "/s-secret-local"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	midConf := st.portMgr.RenderMidNginxConfig()
	if strings.Contains(midConf, "/p-secret-local") || strings.Contains(midConf, "/s-secret-local") {
		t.Fatalf("mid-nginx port 80 leaked panel/sub stealth path in localhost_only mode:\n%s", midConf)
	}

	if _, err := st.certs.UploadCustom("..", "cert", "key"); err == nil {
		t.Fatalf("expected UploadCustom to reject path traversal domain '..'")
	}
	if _, err := st.certs.UploadCustom("**.example.com", "cert", "key"); err == nil {
		t.Fatalf("expected UploadCustom to reject deep wildcard '**.example.com'")
	}
	certPath, _, _, _, err := netutil.EnsureSelfSignedCert(st.cfg.CertsDir(), "clean.example.com")
	if err != nil {
		t.Fatalf("EnsureSelfSignedCert: %v", err)
	}
	certRaw, err := os.ReadFile(certPath)
	if err != nil {
		t.Fatal(err)
	}
	block, _ := pem.Decode(certRaw)
	if block == nil {
		t.Fatalf("failed to decode self-signed PEM")
	}
	parsedCert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	for _, org := range parsedCert.Subject.Organization {
		if strings.Contains(strings.ToLower(org), "umb") || strings.Contains(strings.ToLower(org), "umd") {
			t.Fatalf("self-signed X.509 Organization leaked brand fingerprint: %q", org)
		}
	}

	if err := runtime.ValidateCron("0,garbage * * * *"); err == nil {
		t.Fatalf("expected ValidateCron to reject '0,garbage * * * *'")
	}
	if err := runtime.ValidateCron("0,30 * * * *"); err != nil {
		t.Fatalf("expected ValidateCron to accept '0,30 * * * *', got %v", err)
	}

	loader := contract.NewLoader(t.TempDir())
	if err := loader.UninstallPackage("../escape"); err == nil {
		t.Fatalf("expected UninstallPackage to reject traversal ID")
	}
	if _, err := loader.InstallPackage("../escape", t.TempDir(), contract.ComponentManifest{}); err == nil {
		t.Fatalf("expected InstallPackage to reject traversal ID")
	}
}

func TestSpecValidationInjectionIdempotencyAndDoctor(t *testing.T) {
	st := newTestStack(t)
	ctx := context.Background()

	badDoc := spec.Document{
		SchemaVersion: spec.SchemaVersion,
		Ports: []spec.PortSpec{
			{
				Port: 443, Protocol: "tcp", Mode: model.PortModeMux, DefaultAction: "drop",
				Rules: []model.PortRule{
					{ID: "r-inj", Name: "r-inj", Enabled: true, SNI: "evil.com; return 200;", TargetType: "instance", Target: "x"},
				},
			},
		},
		Domains: []spec.DomainRouteSpec{
			{Domain: "**.example.com", TargetType: "internal_http", Target: "app:80", Enabled: true},
		},
		PortHopping: []spec.HopSpec{
			{Name: "bad-hop", Protocol: "udp", StartPort: 50000, EndPort: 40000, TargetPort: 443, Enabled: true},
		},
		Identities: []spec.IdentityPolicySpec{
			{InstanceID: "x", Name: "alice", QuotaGB: -5, ResetDay: 1, Enabled: true},
		},
	}
	valRep := spec.ValidateWithOptions(badDoc, spec.ValidateOptions{})
	if valRep.Valid || len(valRep.Errors) < 4 {
		t.Fatalf("expected >=4 validation errors for injection/deep-wildcard/hopping/quota, got %+v", valRep)
	}

	cleanDoc := spec.Document{
		SchemaVersion: spec.SchemaVersion,
		Ports: []spec.PortSpec{
			{
				Port: 443, Protocol: "tcp", Mode: model.PortModeMux, DefaultAction: "drop", ProbeMonitoring: true,
				Rules: []model.PortRule{
					{ID: "r-site", Name: "r-site", Enabled: true, Priority: 10, SNI: "site.example.com", TargetType: "mid_nginx"},
				},
			},
		},
		Domains: []spec.DomainRouteSpec{
			{Domain: "site.example.com", HTTPPath: "/", TargetType: "internal_http", Target: "web:8080", EnableWS: true, Enabled: true},
		},
	}
	if _, err := spec.Apply(ctx, st.cfg, st.store, st.portMgr, cleanDoc, spec.ApplyOptions{Reload: false}); err != nil {
		t.Fatalf("first spec.Apply failed: %v", err)
	}
	diff2 := spec.Diff(spec.Export(st.cfg, st.store), cleanDoc, false, false)
	if diff2.HasChanges {
		b, _ := json.MarshalIndent(diff2, "", "  ")
		t.Fatalf("expected zero phantom diff after idempotent spec.Apply, got:\n%s", string(b))
	}

	_ = st.cfg.Update(func(c *config.Config) error {
		c.PanelPath = "/p-same"
		c.SubPath = "/p-same"
		c.DecoyMode = "broken"
		c.NodeRole = "invalid_role"
		return nil
	})
	_ = st.store.UpsertPortPolicy(model.PortPolicy{Port: 8443, Protocol: "tcp", Mode: model.PortModeMux, DefaultAction: "default_backend", DefaultTarget: ""})

	docBefore := security.DiagnoseConfig(st.cfg, st.store, true)
	foundCodes := map[string]bool{}
	for _, iss := range docBefore.Issues {
		foundCodes[iss.Code] = true
	}
	for _, want := range []string{"panel_sub_path_collision", "invalid_decoy_mode", "invalid_node_role", "empty_default_backend_target"} {
		if !foundCodes[want] {
			t.Fatalf("expected Doctor to flag %q, got issues=%+v", want, docBefore.Issues)
		}
	}
	docAfter, actions, err := security.RepairConfig(st.cfg, st.store, true)
	if err != nil || len(actions) < 3 {
		t.Fatalf("expected RepairConfig to heal >=3 auto-fixable issues, after=%+v actions=%v err=%v", docAfter, actions, err)
	}
	if len(docAfter.Issues) != 1 || docAfter.Issues[0].Code != "empty_default_backend_target" {
		t.Fatalf("expected only non-auto-fixable empty_default_backend_target to remain, got %+v", docAfter.Issues)
	}
	_ = st.store.UpsertPortPolicy(model.PortPolicy{Port: 8443, Protocol: "tcp", Mode: model.PortModeMux, DefaultAction: "drop"})
	if finalDoc := security.DiagnoseConfig(st.cfg, st.store, true); !finalDoc.Healthy {
		t.Fatalf("expected healthy Doctor report after resolving empty_default_backend_target, got %+v", finalDoc)
	}
}

func TestTwoLayerCoreDocsLayout(t *testing.T) {
	required := []string{
		filepath.Join("..", "umbramux-core", "README.md"),
		filepath.Join("..", "umbramux-core", "docs", "spec-v1.md"),
		filepath.Join("..", "umbramux-core", "docs", "ports-and-tls.md"),
		filepath.Join("..", "umbramux-core", "docs", "security-and-ipc.md"),
		filepath.Join("..", "README.md"),
	}
	for _, p := range required {
		raw, err := os.ReadFile(p)
		if err != nil || len(bytes.TrimSpace(raw)) == 0 {
			t.Fatalf("expected non-empty doc at %s: err=%v", p, err)
		}
	}

	if _, err := os.Stat(filepath.Join("..", "umbramux-core", "CHANGELOG.md")); err == nil {
		t.Fatalf("CHANGELOG.md must stay outside umbramux-core/ until umbramux-core is branched into its own repo")
	}
}

func TestAetherPoemEasterEggAndTemplate(t *testing.T) {
	st := newTestStack(t)
	if err := st.cfg.Update(func(c *config.Config) error {
		c.Username = "poet"
		c.SetPassword("AetherPass1887!")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(st.srv.Handler())
	defer ts.Close()
	panelPath := st.cfg.EffectivePanelPath()

	unauthResp, err := http.Get(ts.URL + panelPath + "/Aether-Poem")
	if err != nil {
		t.Fatal(err)
	}
	unauthResp.Body.Close()
	if unauthResp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected stealth 404 for unauthenticated /Aether-Poem, got %d", unauthResp.StatusCode)
	}

	loginResp, err := http.Post(ts.URL+panelPath+"/api/auth/login", "application/json", strings.NewReader(`{"username":"poet","password":"AetherPass1887!"}`))
	if err != nil || loginResp.StatusCode != http.StatusOK {
		t.Fatalf("login failed: resp=%v err=%v", loginResp, err)
	}
	var sid *http.Cookie
	for _, ck := range loginResp.Cookies() {
		if ck.Name == "sid" {
			sid = ck
		}
	}
	loginResp.Body.Close()
	if sid == nil {
		t.Fatalf("missing sid cookie")
	}

	req, _ := http.NewRequest(http.MethodGet, ts.URL+panelPath+"/Aether-Poem", nil)
	req.AddCookie(sid)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	bodyBytes, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	body := string(bodyBytes)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for unlocked /Aether-Poem, got %d", resp.StatusCode)
	}
	if !strings.Contains(body, "On Vacuum, Light, and the Missing Medium") || !strings.Contains(body, `id="aether-modal"`) || !strings.Contains(body, "Float32Array") {
		t.Fatalf("unexpected /Aether-Poem HTML payload")
	}
	low := strings.ToLower(body)
	for _, banned := range []string{"umbramux", "um-ui", "xray", "sing-box", "vless"} {
		if strings.Contains(low, banned) {
			t.Fatalf("/Aether-Poem leaked brand string %q", banned)
		}
	}

	foundTpl := false
	for _, tpl := range st.ingress.Templates() {
		if tpl.ID == "aether-1887" && strings.Contains(tpl.Name, "recognizable fingerprint") {
			foundTpl = true
		}
	}
	if !foundTpl {
		t.Fatalf("expected aether-1887 camouflage template with fingerprint warning in catalog: %+v", st.ingress.Templates())
	}
	writtenPath, err := st.ingress.ApplyTemplate("aether-1887", "")
	if err != nil {
		t.Fatalf("ApplyTemplate aether-1887: %v", err)
	}
	tplRaw, err := os.ReadFile(writtenPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(tplRaw), `id="aether-modal"`) || !strings.Contains(string(tplRaw), "Michelson") {
		t.Fatalf("public aether-1887 camouflage template must omit unlock modal and keep essay")
	}

	if !strings.Contains(ingress.RenderAetherPoemTerminal(), "Albert Michelson") {
		t.Fatalf("unexpected terminal Aether-Poem output")
	}
	if !cli.ExecuteZeroDep(st.cfg.DataDir, []string{"Aether-Poem"}) {
		t.Fatalf("expected ExecuteZeroDep to handle Aether-Poem")
	}
}
