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

	"github.com/umbramux/umbramux/internal/version"
	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/docker"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/webui"
)

func TestMilestoneFiveWorkload443CoexistenceSecurityAndI18nAudit(t *testing.T) {
	mf := version.GetManifest()
	if mf.Master != contract.Master || len(mf.Components) != 3 {
		t.Fatalf("expected v%s unified 3-block manifest, got %+v", contract.Master, mf)
	}

	st := newTestStack(t)
	ctx := context.Background()
	ts := httptest.NewServer(st.srv.Handler())
	defer ts.Close()
	token := st.cfg.GetAPIToken()

	doReq := func(method, path string, body any, authed bool) (*http.Response, []byte) {
		t.Helper()
		var rdr io.Reader
		if body != nil {
			raw, _ := json.Marshal(body)
			rdr = bytes.NewReader(raw)
		}
		req, _ := http.NewRequest(method, ts.URL+"/api/v1"+path, rdr)
		if authed {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		data, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return resp, data
	}

	snap := st.cfg.Snapshot()
	panelPath := snap.EffectivePanelPath()
	for _, ep := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/runtime/supplement"},
		{http.MethodGet, "/runtime/settings"},
		{http.MethodGet, "/appstore/sources"},
		{http.MethodGet, "/appstore/templates"},
		{http.MethodGet, "/appstore/catalog"},
		{http.MethodPost, "/appstore/scan-compose"},
		{http.MethodPost, "/docker/shell/sessions"},
	} {
		resp, _ := doReq(ep.method, ep.path, map[string]any{}, false)
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("stealth decoy %s /api/v1%s without Authorization expected 404, got %d", ep.method, ep.path, resp.StatusCode)
		}
		badReq, _ := http.NewRequest(ep.method, ts.URL+"/api/v1"+ep.path, nil)
		badReq.Header.Set("Authorization", "Bearer invalid-token-000")
		badResp, err := http.DefaultClient.Do(badReq)
		if err != nil {
			t.Fatalf("bad token %s %s: %v", ep.method, ep.path, err)
		}
		badResp.Body.Close()
		if badResp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("invalid bearer %s /api/v1%s expected 401, got %d", ep.method, ep.path, badResp.StatusCode)
		}
		panelReq, _ := http.NewRequest(ep.method, ts.URL+panelPath+"/api"+ep.path, nil)
		panelResp, err := http.DefaultClient.Do(panelReq)
		if err != nil {
			t.Fatalf("unauthed panel %s %s: %v", ep.method, ep.path, err)
		}
		panelResp.Body.Close()
		if panelResp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("unauthenticated panel %s %s expected 401, got %d", ep.method, ep.path, panelResp.StatusCode)
		}
	}

	resp, _ := doReq(http.MethodPost, "/appstore/disclaimer/accept", map[string]any{"accept": true}, true)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("accept disclaimer -> %d", resp.StatusCode)
	}

	safeYAML := "services:\n  web:\n    image: nginx:1.27-alpine\n"
	for _, badPath := range []string{"//evil.com/phish", "/../etc/passwd", "/a\"onclick=1", "/foo bar"} {
		resp, _ = doReq(http.MethodPost, "/appstore/deploy", map[string]any{
			"compose_yaml": safeYAML,
			"web_ui_path":  badPath,
		}, true)
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("expected 400 for malicious web_ui_path %q, got %d", badPath, resp.StatusCode)
		}
	}
	for _, badDom := range []string{"bad domain.com", "evil.com;proxy_pass", "localhost", "a..example.com"} {
		resp, _ = doReq(http.MethodPost, "/appstore/templates/deploy", map[string]any{
			"template_id":   "openspeedtest",
			"domain":        badDom,
			"bind_port_443": true,
		}, true)
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("expected 400 for invalid domain %q, got %d", badDom, resp.StatusCode)
		}
	}

	if _, err := st.rec.Apply(ctx, model.RecipeDeployRequest{
		RecipeID: "vvr",
		NodeName: "edge-vvr",
		Domain:   "203.0.113.20",
		Port:     443,
		SNI:      "www.microsoft.com",
	}, true); err != nil {
		t.Fatalf("deploy workload 1 (vvr): %v", err)
	}

	if _, err := st.rec.BuildWebStack(ctx, model.WebStackBuildRequest{
		StackName:   "portal",
		Ingress:     "caddy",
		Runtimes:    []string{"nodejs"},
		Addons:      []string{"redis"},
		Domain:      "portal.example.com",
		BindPort443: true,
	}, true); err != nil {
		t.Fatalf("deploy workload 2 (webstack): %v", err)
	}

	resp, data := doReq(http.MethodPost, "/appstore/templates/deploy", map[string]any{
		"template_id":   "filebrowser",
		"instance_name": "files-app",
		"host_port":     0,
		"domain":        "files.example.com",
		"bind_port_443": true,
		"auto_start":    true,
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("deploy workload 3 (builtin template): %d %s", resp.StatusCode, string(data))
	}

	extCompose := `
services:
  db:
    image: mariadb:11.4
    networks:
      - ext_net
  web:
    image: ghost:5-alpine
    ports:
      - "2368:2368"
    volumes:
      - /DATA/AppData/$AppID/content:/var/lib/ghost/content
    networks:
      - ext_net
networks:
  ext_net:
    driver: bridge
x-casaos:
  main: web
  port_map: "2368"
`
	resp, data = doReq(http.MethodPost, "/appstore/deploy", map[string]any{
		"compose_yaml":  extCompose,
		"app_id":        "ghost",
		"source_id":     "community",
		"instance_name": "blog-app",
		"domain":        "blog.example.com",
		"bind_port_443": true,
		"auto_start":    true,
	}, true)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("deploy workload 4 (thirdparty multi-service): %d %s", resp.StatusCode, string(data))
	}

	sbInst, err := st.orch.CreateLinuxSandbox(docker.SandboxRequest{
		Name:         "dev-box",
		Distro:       "debian",
		InternalPort: 8080,
		AutoStart:    false,
	})
	if err != nil {
		t.Fatalf("deploy workload 5 (sandbox): %v", err)
	}
	if _, err := st.portMgr.AddMidNginxRoute(ctx, model.MidNginxRoute{
		Domain:     "sandbox.example.com",
		CertDomain: "sandbox.example.com",
		HTTPPath:   "/",
		TargetType: "instance",
		Target:     sbInst.ID + ":8080",
		EnableWS:   true,
		Enabled:    true,
	}, true, true); err != nil {
		t.Fatalf("bind workload 5 sandbox on 443: %v", err)
	}

	if err := st.orch.Remove(ctx, "blog-app", true); err != nil {
		t.Fatalf("remove workload 4: %v", err)
	}
	if err := st.orch.Remove(ctx, "files-app", true); err != nil {
		t.Fatalf("remove workload 3: %v", err)
	}

	midDomains := map[string]bool{}
	for _, mr := range st.portMgr.ListMidNginxRoutes() {
		midDomains[mr.Domain] = true
	}
	if midDomains["blog.example.com"] || midDomains["files.example.com"] {
		t.Fatalf("deleted app domains must not remain in mid-nginx routes: %+v", midDomains)
	}
	if !midDomains["portal.example.com"] || !midDomains["sandbox.example.com"] {
		t.Fatalf("remaining webstack & sandbox routes must survive deletion: %+v", midDomains)
	}
	pol443, ok := st.store.GetPortPolicy(443, "tcp")
	if !ok {
		t.Fatalf("expected 443/tcp policy intact")
	}
	hasProxySNI := false
	for _, r := range pol443.Rules {
		if r.SNI == "www.microsoft.com" {
			hasProxySNI = true
		}
	}
	if !hasProxySNI {
		t.Fatalf("proxy SNI rule www.microsoft.com must remain intact after app deletions")
	}

	uiHandler := webui.Handler()
	for _, tc := range []struct {
		path string
		want []string
	}{
		{"/", []string{"v" + contract.Master}},
		{"/app-core.js", []string{"translateText", "ensureLocale"}},
		{"/app.js", []string{contract.Master, "ensureLocale"}},
		{"/i18n.js", []string{
			"translateText",
			"placeholdersMatch",
			"ensureLocale",
			"input[placeholder]",
		}},
		{"/locales/zh-TW.json", []string{
			"Core Studio — Multi-Core Proxy Builder",
			"Outer Port Manager v3 (Host Go)",
			"Kernel & Component Supplement Assistant",
			"Compose Static Security & Permission Scanner",
			"Multi-VPS Server Manager",
			"Two-Factor Auth 2FA (TOTP)",
		}},
	} {
		rr := httptest.NewRecorder()
		uiHandler.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rr.Code != http.StatusOK {
			t.Fatalf("GET %s -> %d", tc.path, rr.Code)
		}
		for _, tok := range tc.want {
			if !strings.Contains(rr.Body.String(), tok) {
				t.Fatalf("Web UI asset %s missing token %q", tc.path, tok)
			}
		}
	}
}
