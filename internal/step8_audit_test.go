package internal_test

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/binary"
	"encoding/pem"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/umbramux/umbramux/umbramux-core/backup"
	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/docker"
	"github.com/umbramux/umbramux/umbramux-core/exporter"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/netutil"
	"github.com/umbramux/umbramux/umbramux-core/portmgr"
	"github.com/umbramux/umbramux/umbramux-core/traffic"
)

func TestStep8DockerExternalUMBNetAndWeb2RedisInternal(t *testing.T) {
	st := newTestStack(t)
	ctx := context.Background()

	inst, err := st.orch.CreateInstance(docker.CreateInstanceRequest{
		Name: "xray-net-check", ModuleID: "xray",
	})
	if err != nil {
		t.Fatalf("CreateInstance: %v", err)
	}
	yml, err := st.esc.ReadFile(inst.ID, "docker-compose.yml")
	if err != nil {
		t.Fatalf("ReadFile docker-compose.yml: %v", err)
	}
	if !strings.Contains(yml, "external: true") || strings.Contains(yml, "driver: bridge") {
		t.Fatalf("instance docker-compose.yml must join shared external umbramux-net:\n%s", yml)
	}

	if _, err := st.orch.Start(ctx, inst.ID); err != nil {
		t.Fatalf("Start: %v", err)
	}
	ensuredNet := false
	for _, call := range st.runner.calls {
		if strings.Contains(call, "network inspect umbramux-net") {
			ensuredNet = true
			break
		}
	}
	if !ensuredNet {
		t.Fatalf("expected Start() to call EnsureUMBNetwork (network inspect umbramux-net), calls=%v", st.runner.calls)
	}

	webRes, err := st.rec.Apply(ctx, model.RecipeDeployRequest{
		RecipeID: "web2", Domain: "site.example.com", Port: 80,
	}, false)
	if err != nil {
		t.Fatalf("Apply web2: %v", err)
	}
	foundRedis := false
	for _, wi := range webRes.Instances {
		if wi.ModuleID == "redis" {
			foundRedis = true
			if len(wi.Ports) != 0 {
				t.Fatalf("web2 Redis must NOT bind public host ports, got %+v", wi.Ports)
			}
		}
	}
	if !foundRedis {
		t.Fatalf("expected Redis instance in web2 recipe")
	}
}

func TestStep8ConfigLegacyStoreAtomicNetutilAndBackup(t *testing.T) {

	legacyDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(legacyDir, "config.json"), []byte(`{"listen_addr":"127.0.0.1:20530","api_token":"legacy-tok"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	loadedCfg, err := config.Load(legacyDir)
	if err != nil {
		t.Fatalf("config.Load legacy: %v", err)
	}
	if loadedCfg.PanelMode != config.PanelModeLocalhostOnly || loadedCfg.PanelTLSTier != config.TLSTierNone {
		t.Fatalf("expected legacy 127.0.0.1 config to normalize to localhost_only/none, got mode=%s tls=%s", loadedCfg.PanelMode, loadedCfg.PanelTLSTier)
	}
	if config.SplitListenPort("[::]:20530") != "20530" || config.SplitListenPort("0.0.0.0:443") != "443" {
		t.Fatalf("SplitListenPort failed on IPv6/IPv4 addresses")
	}

	st := newTestStack(t)
	inst, err := st.orch.CreateInstance(docker.CreateInstanceRequest{Name: "ephemeral-inst", ModuleID: "xray"})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.store.DeleteInstance(inst.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.store.UpdateInstanceStatus(inst.ID, model.StatusRunning); err == nil {
		t.Fatalf("expected UpdateInstanceStatus to fail for deleted instance instead of resurrecting it")
	}
	if _, exists := st.store.GetInstance(inst.ID); exists {
		t.Fatalf("deleted instance was resurrected!")
	}
	ports := st.store.AllocateLoopbackPorts(3)
	if len(ports) != 3 || ports[0] == ports[1] || ports[1] == ports[2] || ports[0] == ports[2] {
		t.Fatalf("expected 3 distinct loopback ports, got %v", ports)
	}

	if got := netutil.SanitizeHostDir("Edge.Example.COM"); got != "edge.example.com" {
		t.Fatalf("expected lowercase SanitizeHostDir, got %q", got)
	}
	cPath, _, _, _, err := netutil.EnsureSelfSignedCert(st.cfg.CertsDir(), "panel-203.0.113.201")
	if err != nil {
		t.Fatalf("EnsureSelfSignedCert panel-IP: %v", err)
	}
	pemBytes, err := os.ReadFile(cPath)
	if err != nil {
		t.Fatal(err)
	}
	blk, _ := pem.Decode(pemBytes)
	cert, err := x509.ParseCertificate(blk.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	hasIPSAN := false
	for _, ip := range cert.IPAddresses {
		if ip.Equal(net.ParseIP("203.0.113.201")) {
			hasIPSAN = true
		}
	}
	if !hasIPSAN {
		t.Fatalf("expected panel-203.0.113.201 cert to carry IP SAN 203.0.113.201, got IPs=%v DNS=%v", cert.IPAddresses, cert.DNSNames)
	}

	acmeDir := filepath.Join(st.cfg.DataDir, "acme")
	_ = os.MkdirAll(acmeDir, 0o755)
	_ = os.WriteFile(filepath.Join(acmeDir, "account.conf"), []byte("ACCOUNT_EMAIL=test@example.com\n"), 0o600)
	archive := filepath.Join(t.TempDir(), "step8-backup.tar.gz")
	if n, err := backup.ExportBackup(st.cfg.DataDir, archive); err != nil || n < 3 {
		t.Fatalf("ExportBackup failed: n=%d err=%v", n, err)
	}
	restoreDir := t.TempDir()
	if _, err := backup.RestoreBackup(archive, restoreDir); err != nil {
		t.Fatalf("RestoreBackup failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(restoreDir, "acme", "account.conf")); err != nil {
		t.Fatalf("expected acme/account.conf to be preserved in backup restore: %v", err)
	}
}

func TestStep8OuterRouterFragmentedTLSHTTPPathAndWildcardLock(t *testing.T) {

	fullRec := buildTestTLSClientHello("pqc.example.com", []string{"h2"}, 0)

	hsPayload := fullRec[5:]
	part1 := hsPayload[:18]
	part2 := hsPayload[18:]
	var frag bytes.Buffer
	for _, chunk := range [][]byte{part1, part2} {
		hdr := []byte{0x16, 0x03, 0x01, 0, 0}
		binary.BigEndian.PutUint16(hdr[3:5], uint16(len(chunk)))
		frag.Write(hdr)
		frag.Write(chunk)
	}
	sni, _, isTLS := portmgr.ParseTLSClientHello(frag.Bytes())
	if !isTLS || sni != "pqc.example.com" {
		t.Fatalf("expected fragmented TLS ClientHello SNI=pqc.example.com, got isTLS=%v sni=%q", isTLS, sni)
	}

	httpReq := []byte("GET /ws/tunnel?x=1 HTTP/1.1\r\nHost: app.example.com:443\r\n\r\n")
	host, path := portmgr.ParseHTTPRequestInfo(httpReq)
	if host != "app.example.com" || path != "/ws/tunnel" {
		t.Fatalf("expected host=app.example.com path=/ws/tunnel, got host=%q path=%q", host, path)
	}

	st := newTestStack(t)
	if _, err := st.portMgr.AddRule(443, "tcp", model.PortRule{
		Name: "wild", Enabled: true, SNI: "*.example.com", TargetType: "mid_nginx",
	}); err != nil {
		t.Fatalf("AddRule wildcard: %v", err)
	}
	if _, err := st.portMgr.AddRule(443, "tcp", model.PortRule{
		Name: "sub", Enabled: true, SNI: "api.example.com", TargetType: "mid_nginx",
	}); err == nil {
		t.Fatalf("expected specific domain overlapping *.example.com to be rejected by domain lock")
	}
}

func TestStep8RecipesExporterTrafficAndAPIMethodHardening(t *testing.T) {
	st := newTestStack(t)
	ctx := context.Background()

	if _, err := st.rec.Apply(ctx, model.RecipeDeployRequest{
		RecipeID: "vvr", Domain: "198.51.100.10", SNI: "www.microsoft.com", Port: 443,
	}, false); err != nil {
		t.Fatalf("first VVR: %v", err)
	}
	beforeCount := len(st.store.ListInstances())
	if _, err := st.rec.Apply(ctx, model.RecipeDeployRequest{
		RecipeID: "vvr", Domain: "198.51.100.10", SNI: "www.microsoft.com", Port: 443,
	}, false); err == nil {
		t.Fatalf("expected duplicate VVR SNI on port 443 to be rejected")
	}
	if len(st.store.ListInstances()) != beforeCount {
		t.Fatalf("failed duplicate VVR leaked an orphan instance: before=%d after=%d", beforeCount, len(st.store.ListInstances()))
	}

	hy2Node := model.ProxyNode{
		ID: "n-hy2", Tag: "HY2-Hop", Protocol: "hysteria2", Address: "198.51.100.10", Port: 443,
		Password: "alice:p@ss/word#1", SNI: "www.bing.com",
		Extra: map[string]string{"mport": "20000-50000"},
	}
	vvrNode := model.ProxyNode{
		ID: "n-vvr", Tag: "VVR-1", Protocol: "vless", Address: "198.51.100.10", Port: 443,
		UUID: "11111111-2222-4333-8444-555555555555", Security: "reality", SNI: "www.microsoft.com",
		PublicKey: "PUBKEY123", ShortID: "abcd1234", Fingerprint: "chrome", Flow: "xtls-rprx-vision",
	}
	link, err := exporter.ShareLink(hy2Node)
	if err != nil || !strings.Contains(link, "alice:p%40ss%2Fword%231@198.51.100.10:443") {
		t.Fatalf("expected URL-escaped userpass password in hy2:// link, got %q err=%v", link, err)
	}
	_, sbJSON, err := exporter.RenderSubscription("sing-box", []model.ProxyNode{hy2Node})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(sbJSON, `"server_port"`) || !strings.Contains(sbJSON, `"server_ports"`) {
		t.Fatalf("Sing-box Hy2 with mport must emit server_ports without server_port:\n%s", sbJSON)
	}
	_, clashYAML, err := exporter.RenderSubscription("clash", []model.ProxyNode{vvrNode})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(clashYAML, "client-fingerprint: chrome") {
		t.Fatalf("Clash REALITY must emit client-fingerprint:\n%s", clashYAML)
	}

	vvrInst := st.store.ListInstances()[0]
	past := time.Now().UTC().Add(-24 * time.Hour)
	expIdent, err := st.traffic.CreateIdentity(ctx, traffic.CreateIdentityRequest{
		InstanceID: vvrInst.ID, Name: "expired-user", QuotaGB: 10, ResetDay: 1, ExpiryAt: &past,
	})
	if err != nil {
		t.Fatalf("CreateIdentity: %v", err)
	}
	if expIdent.Enabled || !expIdent.Expired {
		t.Fatalf("expected newly created already-expired identity to be disabled immediately: %+v", expIdent)
	}
	if _, err := st.traffic.ResetTraffic(ctx, expIdent.ID, ""); err != nil {
		t.Fatalf("ResetTraffic: %v", err)
	}
	reloaded, _ := st.store.GetIdentity(expIdent.ID)
	if reloaded.Enabled {
		t.Fatalf("expired identity MUST NOT be re-enabled on traffic reset: %+v", reloaded)
	}

	if _, err := st.esc.SetMode(vvrInst.ID, model.ModeUnlocked); err != nil {
		t.Fatal(err)
	}
	if _, err := st.traffic.CreateIdentity(ctx, traffic.CreateIdentityRequest{
		InstanceID: vvrInst.ID, Name: "blocked-by-unlock",
	}); err == nil {
		t.Fatalf("expected CreateIdentity to reject ModeUnlocked instance")
	}

	ts := httptest.NewServer(st.srv.Handler())
	defer ts.Close()
	req405, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/instances/"+vvrInst.ID+"/reset-default", nil)
	req405.Header.Set("Authorization", "Bearer "+st.cfg.APIToken)
	resp405, err := http.DefaultClient.Do(req405)
	if err != nil {
		t.Fatal(err)
	}
	resp405.Body.Close()
	if resp405.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 Method Not Allowed for GET reset-default, got %d", resp405.StatusCode)
	}

	time.Sleep(15 * time.Millisecond)
	cliCfg, err := config.Load(st.cfg.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	cliCfg.SetAPIKey("rotated-cli-token-step8")
	if err := cliCfg.Save(); err != nil {
		t.Fatal(err)
	}
	meReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/auth/me", nil)
	meReq.Header.Set("Authorization", "Bearer rotated-cli-token-step8")
	lResp, err := http.DefaultClient.Do(meReq)
	if err != nil {
		t.Fatal(err)
	}
	defer lResp.Body.Close()
	if lResp.StatusCode != http.StatusOK {
		t.Fatalf("expected /api/v1/auth/me to reload rotated disk key hash and return 200, got %d", lResp.StatusCode)
	}
}
