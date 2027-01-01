package internal_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/exporter"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/recipes"
	"github.com/umbramux/umbramux/webui"
)

func TestPassWallBuilderTrimmedTemplatesAndConflictOverwrite(t *testing.T) {
	st := newTestStack(t)
	ctx := context.Background()

	trimmed := st.rec.ProxyTemplates()
	if len(trimmed) != 7 {
		t.Fatalf("expected strictly 7 primary proxy templates, got %d: %+v", len(trimmed), trimmed)
	}
	wantIDs := []string{"vvr", "vvt", "hy2", "hy2-hop", "wireguard-vpn", "naiveproxy", "anytls"}
	for i, want := range wantIDs {
		if trimmed[i].ID != want || !trimmed[i].Primary {
			t.Fatalf("template[%d] = %q (primary=%v), want %q (primary=true)", i, trimmed[i].ID, trimmed[i].Primary, want)
		}
	}

	if len(st.rec.Catalog()) < 10 {
		t.Fatalf("expected Catalog() to retain 7 primary + 3 legacy blueprints, got %d", len(st.rec.Catalog()))
	}

	ts := httptest.NewServer(st.srv.Handler())
	defer ts.Close()

	doAuthJSON := func(method, path string, body any) (*http.Response, []byte) {
		var rdr *bytes.Reader
		if body != nil {
			raw, _ := json.Marshal(body)
			rdr = bytes.NewReader(raw)
		} else {
			rdr = bytes.NewReader(nil)
		}
		req, _ := http.NewRequest(method, ts.URL+path, rdr)
		req.Header.Set("Authorization", "Bearer "+st.cfg.APIToken)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s %s failed: %v", method, path, err)
		}
		defer resp.Body.Close()
		var buf bytes.Buffer
		_, _ = buf.ReadFrom(resp.Body)
		return resp, buf.Bytes()
	}

	resp, body := doAuthJSON(http.MethodGet, "/api/v1/templates", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/templates returned %d: %s", resp.StatusCode, string(body))
	}
	var apiTemplates []model.RecipeSpec
	if err := json.Unmarshal(body, &apiTemplates); err != nil || len(apiTemplates) != 7 {
		t.Fatalf("expected 7 templates from default GET /templates, got %d (err=%v)", len(apiTemplates), err)
	}
	resp, body = doAuthJSON(http.MethodGet, "/api/v1/templates?scope=all", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/templates?scope=all returned %d", resp.StatusCode)
	}
	var allTemplates []model.RecipeSpec
	if err := json.Unmarshal(body, &allTemplates); err != nil || len(allTemplates) < 10 {
		t.Fatalf("expected >=10 templates with ?scope=all, got %d", len(allTemplates))
	}

	hyHopRes, err := st.rec.Apply(ctx, model.RecipeDeployRequest{
		RecipeID:     "hy2-hop",
		NodeName:     "hy2-standalone-hop",
		Domain:       "203.0.113.201",
		SNI:          "www.bing.com",
		HopStartPort: 22000,
		HopEndPort:   32000,
	}, false)
	if err != nil {
		t.Fatalf("hy2-hop deploy failed: %v", err)
	}
	if len(hyHopRes.Instances) != 1 || hyHopRes.Instances[0].ModuleID != "hysteria2" || hyHopRes.Instances[0].ID != "hy2-standalone-hop" {
		t.Fatalf("hy2-hop must provision single hysteria2 container, got: %+v", hyHopRes.Instances)
	}
	if len(hyHopRes.Nodes) != 1 || hyHopRes.Nodes[0].Extra["mport"] != "22000-32000" {
		t.Fatalf("hy2-hop must annotate mport=22000-32000, got: %+v", hyHopRes.Nodes)
	}
	if len(hyHopRes.HoppingRules) != 1 {
		t.Fatalf("hy2-hop must register 1 hopping rule, got: %+v", hyHopRes.HoppingRules)
	}

	resp, body = doAuthJSON(http.MethodPost, "/api/v1/templates/deploy", map[string]any{
		"recipe_id":  "hy2",
		"domain":     "203.0.113.201",
		"port":       443,
		"auto_start": false,
	})
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("expected HTTP 409 Conflict on occupied UDP 443, got %d: %s", resp.StatusCode, string(body))
	}
	var conflictPayload struct {
		ErrorCode string                     `json:"error_code"`
		Conflicts model.DeployConflictReport `json:"conflicts"`
	}
	if err := json.Unmarshal(body, &conflictPayload); err != nil {
		t.Fatalf("unmarshal 409 payload: %v", err)
	}
	if conflictPayload.ErrorCode != "DEPLOY_CONFLICT" || !conflictPayload.Conflicts.HasConflicts || len(conflictPayload.Conflicts.DockerConflicts) == 0 {
		t.Fatalf("unexpected 409 conflict payload: %+v", conflictPayload)
	}

	resp, body = doAuthJSON(http.MethodPost, "/api/v1/templates/deploy", map[string]any{
		"recipe_id":        "hy2-hop",
		"node_name":        "hy2-replaced",
		"domain":           "203.0.113.201",
		"port":             443,
		"hop_start_port":   25000,
		"hop_end_port":     35000,
		"overwrite_docker": true,
		"overwrite_port":   true,
		"auto_start":       false,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected HTTP 201 after dual overwrite on UDP 443, got %d: %s", resp.StatusCode, string(body))
	}
	if _, stillOld := st.store.GetInstance("hy2-standalone-hop"); stillOld {
		t.Fatalf("expected old hy2-standalone-hop container to be removed when overwrite_docker=true")
	}
	if _, hasNew := st.store.GetInstance("hy2-replaced"); !hasNew {
		t.Fatalf("expected new hy2-replaced container to exist after dual overwrite")
	}
	if hops := st.portMgr.ListPortHopping(); len(hops) != 1 || hops[0].StartPort != 25000 {
		t.Fatalf("expected overlapping old hopping rule replaced cleanly, got: %+v", hops)
	}

	resp, body = doAuthJSON(http.MethodGet, "/api/v1/proxy/kernels", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /proxy/kernels failed: %d", resp.StatusCode)
	}
	var kernels []model.ProxyKernelSpec
	if err := json.Unmarshal(body, &kernels); err != nil || len(kernels) < 4 {
		t.Fatalf("expected >=4 primary kernels in PassWall catalog, got %d (err=%v)", len(kernels), err)
	}

	resp, body = doAuthJSON(http.MethodPost, "/api/v1/proxy/build", map[string]any{
		"kernel":      "xray",
		"protocol_id": "vless-reality",
		"node_name":   "pw-xray-vvr",
		"domain":      "203.0.113.201",
		"port":        443,
		"sni":         "www.microsoft.com",
		"auto_start":  false,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("PassWall xray vless-reality build failed: %d %s", resp.StatusCode, string(body))
	}
	var xrayRes recipes.DeployResult
	_ = json.Unmarshal(body, &xrayRes)
	if len(xrayRes.Instances) != 1 || len(xrayRes.Nodes) != 1 {
		t.Fatalf("expected 1 instance & 1 node, got: %+v", xrayRes)
	}
	xrayCfgRaw, err := os.ReadFile(filepath.Join(st.orch.InstanceDir("pw-xray-vvr"), "config.json"))
	if err != nil || strings.Contains(string(xrayCfgRaw), "00000000-0000-0000-0000-000000000000") || !strings.Contains(string(xrayCfgRaw), xrayRes.Nodes[0].UUID) {
		t.Fatalf("expected real generated Xray config without dummy UUID, err=%v", err)
	}
	if link, err := exporter.ShareLink(xrayRes.Nodes[0]); err != nil || !strings.HasPrefix(link, "vless://") {
		t.Fatalf("expected valid vless:// link, got %q err=%v", link, err)
	}

	sbPre := st.rec.PreflightProxyBuild(model.ProxyBuildRequest{
		Kernel:     "sing-box",
		ProtocolID: "vless-reality",
		NodeName:   "pw-sb-reality",
		Domain:     "203.0.113.201",
		Port:       443,
		SNI:        "www.apple.com",
	})
	if sbPre.HasConflicts || !sbPre.CanCoexistViaPortMgr {
		t.Fatalf("different SNI on TCP 443 should coexist via Outer Port Manager without conflict, got: %+v", sbPre)
	}
	sbRes, err := st.rec.BuildProxy(ctx, model.ProxyBuildRequest{
		Kernel:     "sing-box",
		ProtocolID: "vless-reality",
		NodeName:   "pw-sb-reality",
		Domain:     "203.0.113.201",
		Port:       443,
		SNI:        "www.apple.com",
	}, false)
	if err != nil || len(sbRes.Nodes) != 1 || len(sbRes.PortRules) != 1 {
		t.Fatalf("Sing-box VLESS REALITY coexistence build failed: res=%+v err=%v", sbRes, err)
	}
	sbCfgRaw, _ := os.ReadFile(filepath.Join(st.orch.InstanceDir("pw-sb-reality"), "config.json"))
	if strings.Contains(string(sbCfgRaw), "00000000-0000-0000-0000-000000000000") || !strings.Contains(string(sbCfgRaw), `"reality"`) {
		t.Fatalf("expected real Sing-box REALITY config, got: %s", string(sbCfgRaw))
	}

	_, err = st.rec.BuildProxy(ctx, model.ProxyBuildRequest{
		Kernel:     "xray",
		ProtocolID: "trojan-tls",
		NodeName:   "pw-xray-trojan",
		Domain:     "203.0.113.201",
		Port:       443,
		SNI:        "www.apple.com",
	}, false)
	var ce *recipes.DeployConflictError
	if !errors.As(err, &ce) || !ce.Report.HasConflicts || !ce.Report.RequiresPortChoice {
		t.Fatalf("expected DeployConflictError on duplicate SNI www.apple.com, got err=%v", err)
	}
	trojanRes, err := st.rec.BuildProxy(ctx, model.ProxyBuildRequest{
		Kernel:          "xray",
		ProtocolID:      "trojan-tls",
		NodeName:        "pw-xray-trojan",
		Domain:          "203.0.113.201",
		Port:            443,
		SNI:             "www.apple.com",
		OverwriteDocker: false,
		OverwritePort:   true,
	}, false)
	if err != nil || len(trojanRes.Nodes) != 1 {
		t.Fatalf("expected overwrite_port=true to replace SNI lock cleanly, got res=%+v err=%v", trojanRes, err)
	}
	if _, preserved := st.store.GetInstance("pw-sb-reality"); !preserved {
		t.Fatalf("expected pw-sb-reality container to be preserved when overwrite_docker=false")
	}
	if link, err := exporter.ShareLink(trojanRes.Nodes[0]); err != nil || !strings.HasPrefix(link, "trojan://") {
		t.Fatalf("expected valid trojan:// share link, got %q err=%v", link, err)
	}

	ssRes, err := st.rec.BuildProxy(ctx, model.ProxyBuildRequest{
		Kernel:     "sing-box",
		ProtocolID: "shadowsocks-2022",
		NodeName:   "pw-sb-ss2022",
		Domain:     "203.0.113.201",
		Port:       8388,
		Method:     "2022-blake3-aes-128-gcm",
	}, false)
	if err != nil || len(ssRes.Nodes) != 1 {
		t.Fatalf("Sing-box SS-2022 build failed: %v", err)
	}
	keyBytes, b64Err := base64.StdEncoding.DecodeString(ssRes.Nodes[0].Password)
	if b64Err != nil || len(keyBytes) != 16 {
		t.Fatalf("expected 16-byte Base64 key for 2022-blake3-aes-128-gcm, got len=%d err=%v", len(keyBytes), b64Err)
	}
	if link, err := exporter.ShareLink(ssRes.Nodes[0]); err != nil || !strings.HasPrefix(link, "ss://") {
		t.Fatalf("expected valid ss:// share link, got %q err=%v", link, err)
	}

	vmRes, err := st.rec.BuildProxy(ctx, model.ProxyBuildRequest{
		Kernel:     "xray",
		ProtocolID: "vmess-ws",
		NodeName:   "pw-xray-vmess",
		Domain:     "vm.example.com",
		Port:       443,
		SNI:        "vm.example.com",
		Path:       "/edge-ws",
	}, false)
	if err != nil || len(vmRes.Nodes) != 1 {
		t.Fatalf("Xray VMess WS build failed: %v", err)
	}
	if link, err := exporter.ShareLink(vmRes.Nodes[0]); err != nil || !strings.HasPrefix(link, "vmess://") {
		t.Fatalf("expected valid vmess:// share link, got %q err=%v", link, err)
	}

	wgRes, err := st.rec.BuildProxy(ctx, model.ProxyBuildRequest{
		Kernel:         "wireguard",
		ProtocolID:     "wireguard",
		NodeName:       "pw-wg-5peers",
		Domain:         "203.0.113.201",
		Port:           51820,
		WireGuardPeers: 5,
	}, false)
	if err != nil || len(wgRes.Instances) != 1 || wgRes.Instances[0].Env["PEERS"] != "5" {
		t.Fatalf("WireGuard PassWall build failed: %+v err=%v", wgRes, err)
	}

	_, err = st.rec.BuildProxy(ctx, model.ProxyBuildRequest{
		Kernel:          "wireguard",
		ProtocolID:      "wireguard",
		NodeName:        "pw-wg-5peers",
		Domain:          "203.0.113.201",
		Port:            51821,
		OverwriteDocker: false,
		OverwritePort:   true,
	}, false)
	if !errors.As(err, &ce) {
		t.Fatalf("expected DeployConflictError on duplicate node_name when overwrite_docker=false, got %v", err)
	}

	uiHandler := webui.Handler()
	for _, tc := range []struct {
		path   string
		want   []string
		forbid []string
	}{
		{
			path:   "/",
			want:   []string{"v" + contract.Master, `data-tab="proxy"`, "Proxy Manager", `data-tab="sites"`, "App &amp; Runtime Center"},
			forbid: []string{`data-tab="templates"`},
		},
		{
			path: "/app-core.js",
			want: []string{`sites: "/sites"`, `"/sites": "sites"`, `renderWebRuntimeCenter`},
		},
		{
			path: "/app.js",
			want: []string{contract.Master},
		},
		{
			path: "/tab-proxy.js",
			want: []string{
				"openCoreStudioModal",
				"openProxyTemplatesModal",
				"openConflictOverwriteModal",
				"/templates/preflight",
				"DEPLOY_CONFLICT",
				"cf-overwrite-docker",
				"cf-overwrite-port",
			},
			forbid: []string{"PassWall"},
		},
		{
			path: "/tab-proxy-studio.js",
			want: []string{
				"openCoreStudioModal",
				"/proxy/kernels",
				"/proxy/preview",
				"/proxy/preflight",
				"/proxy/build",
				"previewCoreStudioBuild",
			},
			forbid: []string{"PassWall"},
		},
		{
			path: "/tab-apps.js",
			want: []string{"renderWebRuntimeCenter"},
		},
		{
			path: "/styles-views.css",
			want: []string{"pw-choice-card", "conflict-box"},
		},
	} {
		rr := httptest.NewRecorder()
		uiHandler.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rr.Code != http.StatusOK {
			t.Fatalf("GET %s returned %d", tc.path, rr.Code)
		}
		text := rr.Body.String()
		for _, w := range tc.want {
			if !strings.Contains(text, w) {
				t.Fatalf("Web UI asset %s missing expected token %q", tc.path, w)
			}
		}
		for _, f := range tc.forbid {
			if strings.Contains(text, f) {
				t.Fatalf("Web UI asset %s should not contain removed token %q", tc.path, f)
			}
		}
	}
}
