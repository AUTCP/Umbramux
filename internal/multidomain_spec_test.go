package internal_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/umbramux/umbramux/umbramux-core/certs"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/netutil"
	"github.com/umbramux/umbramux/umbramux-core/spec"
)

func generateTestSANPEM(t *testing.T, cn string, dnsNames []string) (string, string) {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := x509.Certificate{
		SerialNumber:          big.NewInt(42),
		Subject:               pkix.Name{CommonName: cn},
		DNSNames:              dnsNames,
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(90 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatal(err)
	}
	kDer, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kDer})
	return string(certPEM), string(keyPEM)
}

func TestMultiDomainWildcardCertsAndSubdomainSpecificity(t *testing.T) {
	st := newTestStack(t)
	ctx := context.Background()

	if !netutil.CertPatternCoversHost("*.example.com", "app.example.com") {
		t.Fatalf("*.example.com must cover 2nd-level app.example.com")
	}
	if netutil.CertPatternCoversHost("*.example.com", "example.com") {
		t.Fatalf("*.example.com must NOT cover apex example.com")
	}
	if netutil.CertPatternCoversHost("*.example.com", "api.v2.example.com") {
		t.Fatalf("*.example.com must NOT cover 3rd-level api.v2.example.com")
	}
	if !netutil.CertPatternCoversHost("*.v2.example.com", "api.v2.example.com") {
		t.Fatalf("*.v2.example.com must cover 3rd-level api.v2.example.com")
	}

	if _, _, err := st.certs.IssueACME(ctx, certs.ACMERequest{
		Domain:     "example.com",
		AltDomains: []string{"*.example.com"},
		Challenge:  "webroot",
	}); err == nil {
		t.Fatalf("wildcard ACME with webroot challenge must be rejected")
	}

	_, _, err := st.certs.IssueACME(ctx, certs.ACMERequest{
		Domain:      "example.com",
		AltDomains:  []string{"*.example.com", "*.v2.example.com"},
		Challenge:   "dns",
		DNSProvider: "dns_cf",
		Env:         map[string]string{"CF_Token": "dummy"},
	})
	if err != nil {
		t.Fatalf("wildcard ACME DNS issuance failed: %v", err)
	}
	acmeCmds := strings.Join(st.runner.calls, "\n")
	if !strings.Contains(acmeCmds, "-d example.com -d *.example.com -d *.v2.example.com") {
		t.Fatalf("expected multi-SAN -d flags in acme.sh call:\n%s", acmeCmds)
	}

	cPEM, kPEM := generateTestSANPEM(t, "example.com", []string{"example.com", "*.example.com", "*.v2.example.com"})
	uploaded, err := st.certs.UploadCustom("example.com", cPEM, kPEM)
	if err != nil {
		t.Fatalf("UploadCustom multi-SAN: %v", err)
	}
	if !uploaded.IsWildcard || len(uploaded.SANs) != 3 {
		t.Fatalf("expected wildcard cert with 3 SANs, got %+v", uploaded)
	}

	for _, host := range []string{"example.com", "panel.example.com", "app.example.com", "api.v2.example.com"} {
		res, ok := st.certs.ResolveForHost(host)
		if !ok || !res.CATrusted || res.CertSubdir != "example.com" {
			t.Fatalf("ResolveForHost(%q) failed: ok=%v res=%+v", host, ok, res)
		}
	}
	if _, ok := st.certs.ResolveForHost("deep.sub.v2.example.com"); ok {
		t.Fatalf("deep.sub.v2.example.com must NOT match *.v2.example.com")
	}

	vvtRes, err := st.rec.Apply(ctx, model.RecipeDeployRequest{
		RecipeID: "vvt", Domain: "edge.example.com", Port: 443,
	}, false)
	if err != nil || len(vvtRes.Nodes) != 1 {
		t.Fatalf("vvt deploy on 2nd-level subdomain failed: %+v err=%v", vvtRes, err)
	}
	if vvtRes.Nodes[0].Extra != nil && vvtRes.Nodes[0].Extra["insecure"] == "1" {
		t.Fatalf("vvt on edge.example.com covered by *.example.com CA cert must not set insecure=1")
	}

	if _, err := st.portMgr.AddMidNginxRoute(ctx, model.MidNginxRoute{
		Domain: "api.v2.example.com", TargetType: "webroot", Enabled: true,
	}, true, false); err != nil {
		t.Fatalf("AddMidNginxRoute 3rd-level subdomain failed: %v", err)
	}
	midConf := st.portMgr.RenderMidNginxConfig()
	if !strings.Contains(midConf, "ssl_certificate /etc/umbramux/certs/example.com/fullchain.pem;") {
		t.Fatalf("mid-nginx must bind resolved wildcard CA cert subdir for api.v2.example.com:\n%s", midConf)
	}

	if _, err := st.portMgr.AddRule(443, "tcp", model.PortRule{
		Name: "l2-wild", Enabled: true, Priority: 5, SNI: "*.other.org", TargetType: "mid_nginx", Target: "mid-nginx",
	}); err != nil {
		t.Fatalf("add *.other.org rule: %v", err)
	}
	if _, err := st.portMgr.AddRule(443, "tcp", model.PortRule{
		Name: "l3-exact", Enabled: true, Priority: 50, SNI: "api.v2.other.org", TargetType: "instance", Target: "svc-l3",
	}); err != nil {
		t.Fatalf("3rd-level api.v2.other.org must coexist with 2nd-level *.other.org: %v", err)
	}

	l2Ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l2Ln.Close()
	l3Ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l3Ln.Close()
	serveBanner := func(ln net.Listener, banner string) {
		for {
			c, aErr := ln.Accept()
			if aErr != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				buf := make([]byte, 512)
				_, _ = conn.Read(buf)
				_, _ = conn.Write([]byte(banner))
			}(c)
		}
	}
	go serveBanner(l2Ln, "L2-WILD-BACKEND")
	go serveBanner(l3Ln, "L3-EXACT-BACKEND")

	muxSt := newTestStack(t)
	probeLn, _ := net.Listen("tcp", "127.0.0.1:0")
	muxPort := probeLn.Addr().(*net.TCPAddr).Port
	_ = probeLn.Close()
	_, err = muxSt.portMgr.SetPortMode(muxPort, "tcp", model.PortModeMux, "", "drop", "", false)
	if err != nil {
		t.Fatal(err)
	}
	_, err = muxSt.portMgr.AddRule(muxPort, "tcp", model.PortRule{
		Name: "wild-l2", Enabled: true, Priority: 1, SNI: "*.multi.test", TargetType: "instance", Target: l2Ln.Addr().String(),
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = muxSt.portMgr.AddRule(muxPort, "tcp", model.PortRule{
		Name: "exact-l3", Enabled: true, Priority: 99, SNI: "api.v2.multi.test", TargetType: "instance", Target: l3Ln.Addr().String(),
	})
	if err != nil {
		t.Fatal(err)
	}

	rCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	if err := muxSt.portMgr.StartOuterRouter(rCtx, "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	defer muxSt.portMgr.StopOuterRouter()

	probeSNI := func(sni string) string {
		c, dErr := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", stringFromInt(muxPort)), 2*time.Second)
		if dErr != nil {
			t.Fatalf("dial %s: %v", sni, dErr)
		}
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(2 * time.Second))
		_, _ = c.Write(buildTestTLSClientHello(sni, nil, 0))
		buf := make([]byte, 64)
		n, _ := c.Read(buf)
		return string(buf[:n])
	}
	if got := probeSNI("app.multi.test"); got != "L2-WILD-BACKEND" {
		t.Fatalf("2nd-level app.multi.test expected L2-WILD-BACKEND, got %q", got)
	}
	if got := probeSNI("api.v2.multi.test"); got != "L3-EXACT-BACKEND" {
		t.Fatalf("3rd-level api.v2.multi.test expected L3-EXACT-BACKEND, got %q", got)
	}
}

func TestDeclarativeCoreSpecEngineAndAPI(t *testing.T) {
	st := newTestStack(t)
	ctx := context.Background()

	for _, tpl := range []string{"core-spec-single-domain.json", "core-spec-multi-domain.json"} {
		doc, err := spec.LoadFile(filepath.Join("..", "templates", "standard", tpl))
		if err != nil {
			t.Fatalf("LoadFile %s: %v", tpl, err)
		}
		val := spec.Validate(doc)
		if !val.Valid {
			t.Fatalf("template %s failed spec validation: %+v", tpl, val)
		}
	}

	badDoc := spec.Document{
		SchemaVersion: "bad/v0",
		Panel: &spec.PanelSpec{
			PanelPath: "/api/hack",
			SubPath:   "/s-ok",
			DecoyMode: "invalid",
		},
		Ports: []spec.PortSpec{
			{
				Port:          443,
				Protocol:      "tcp",
				Mode:          model.PortModeMux,
				DefaultAction: "default_backend",
				Rules: []model.PortRule{
					{Name: "a", Enabled: true, SNI: "dup.example.com", TargetType: "instance", Target: "x"},
					{Name: "b", Enabled: true, SNI: "dup.example.com", TargetType: "instance", Target: "y"},
				},
			},
		},
	}
	badVal := spec.Validate(badDoc)
	if badVal.Valid || len(badVal.Errors) < 4 {
		t.Fatalf("expected multiple validation errors for invalid spec, got %+v", badVal)
	}

	desired := spec.Document{
		SchemaVersion: spec.SchemaVersion,
		Panel: &spec.PanelSpec{
			PanelPath:    "/p-declarative",
			SubPath:      "/s-declarative",
			DecoyMode:    "404",
			AllowedHosts: []string{"ops.example.com"},
		},
		Ports: []spec.PortSpec{
			{
				Port:            8443,
				Protocol:        "tcp",
				Mode:            model.PortModeMux,
				DefaultAction:   "drop",
				ProbeMonitoring: true,
				Rules: []model.PortRule{
					{ID: "r1", Name: "r1", Enabled: true, Priority: 10, SNI: "edge.example.com", TargetType: "instance", Target: "svc-edge"},
				},
			},
		},
		Domains: []spec.DomainRouteSpec{
			{
				ID:         "d1",
				Domain:     "api.v2.example.com",
				CertDomain: "*.v2.example.com",
				HTTPPath:   "/",
				TargetType: "webroot",
				Enabled:    true,
			},
		},
	}

	dryRep, err := spec.Apply(ctx, st.cfg, st.store, st.portMgr, desired, spec.ApplyOptions{DryRun: true})
	if err != nil || dryRep.Applied || !dryRep.Diff.HasChanges {
		t.Fatalf("dry-run apply unexpected: rep=%+v err=%v", dryRep, err)
	}
	if st.cfg.EffectivePanelPath() == "/p-declarative" {
		t.Fatalf("dry-run must not mutate config")
	}

	applyRep, err := spec.Apply(ctx, st.cfg, st.store, st.portMgr, desired, spec.ApplyOptions{Reload: false})
	if err != nil || !applyRep.Applied {
		t.Fatalf("live spec apply failed: rep=%+v err=%v", applyRep, err)
	}
	if st.cfg.EffectivePanelPath() != "/p-declarative" || st.cfg.EffectiveSubPath() != "/s-declarative" || st.cfg.DecoyMode != "404" {
		t.Fatalf("panel settings not applied: %+v", st.cfg.Snapshot())
	}

	exported := spec.Export(st.cfg, st.store)
	expBytes, _ := json.Marshal(exported)
	if strings.Contains(string(expBytes), st.cfg.APIKeyHash) || strings.Contains(string(expBytes), st.cfg.PasswordHash) || strings.Contains(string(expBytes), st.cfg.SubToken) {
		t.Fatalf("spec.Export must never leak secrets/hashes: %s", string(expBytes))
	}

	ts := httptest.NewServer(st.srv.Handler())
	defer ts.Close()

	expReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/spec/export", nil)
	expReq.Header.Set("Authorization", "Bearer "+st.cfg.APIToken)
	expResp, err := http.DefaultClient.Do(expReq)
	if err != nil || expResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/spec/export failed: resp=%v err=%v", expResp, err)
	}
	expResp.Body.Close()

	valReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/v1/spec/validate", bytes.NewReader(expBytes))
	valReq.Header.Set("Authorization", "Bearer "+st.cfg.APIToken)
	valResp, err := http.DefaultClient.Do(valReq)
	if err != nil || valResp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/v1/spec/validate failed: resp=%v err=%v", valResp, err)
	}
	var valOut spec.ValidationReport
	_ = json.NewDecoder(valResp.Body).Decode(&valOut)
	valResp.Body.Close()
	if !valOut.Valid {
		t.Fatalf("exported spec must validate cleanly: %+v", valOut)
	}

	resReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/certs/resolve?host=api.v2.example.com", nil)
	resReq.Header.Set("Authorization", "Bearer "+st.cfg.APIToken)
	resResp, err := http.DefaultClient.Do(resReq)
	if err != nil || resResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/certs/resolve failed: resp=%v err=%v", resResp, err)
	}
	resResp.Body.Close()
}
