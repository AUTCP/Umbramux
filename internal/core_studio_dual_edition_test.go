package internal_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/umbramux/umbramux/i18n"
	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/docker"
	"github.com/umbramux/umbramux/umbramux-core/exporter"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/webui"
)

func TestCoreStudioFiveStandardKernelsNaiveProxyAndDualEditions(t *testing.T) {
	st := newTestStack(t)
	ts := httptest.NewServer(st.srv.Handler())
	defer ts.Close()

	panelPath := st.cfg.EffectivePanelPath()
	apiKey := st.cfg.APIToken
	doAPI := func(method, rel string, body any) (*http.Response, []byte) {
		t.Helper()
		var rdr io.Reader
		if body != nil {
			b, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			rdr = bytes.NewReader(b)
		}
		req, err := http.NewRequest(method, ts.URL+panelPath+"/api/core"+rel, rdr)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+apiKey)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return resp, raw
	}

	resp, raw := doAPI(http.MethodGet, "/proxy/kernels", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /proxy/kernels -> %d: %s", resp.StatusCode, string(raw))
	}
	var stdKernels []model.ProxyKernelSpec
	if err := json.Unmarshal(raw, &stdKernels); err != nil {
		t.Fatalf("decode /proxy/kernels: %v", err)
	}
	if len(stdKernels) != 5 {
		t.Fatalf("Proxy Standard must expose strictly 5 primary kernels, got %d: %+v", len(stdKernels), stdKernels)
	}
	wantOrder := []string{"xray", "sing-box", "hysteria2", "wireguard", "naiveproxy"}
	for i, wantID := range wantOrder {
		if stdKernels[i].ID != wantID {
			t.Fatalf("standard kernel[%d] = %q, want %q", i, stdKernels[i].ID, wantID)
		}
		if stdKernels[i].Edition != config.EditionStandard || !stdKernels[i].Primary {
			t.Fatalf("standard kernel %q must be standard & primary: %+v", wantID, stdKernels[i])
		}
		for _, p := range stdKernels[i].Protocols {
			if len(p.Fields) == 0 {
				t.Fatalf("kernel %q protocol %q must expose schema-driven fields", wantID, p.ID)
			}
		}
	}
	for _, k := range stdKernels {
		if k.ID == "tuic" || k.ID == "shadowsocks-rust" {
			t.Fatalf("Proxy Standard catalog must NOT expose %q", k.ID)
		}
	}

	supPxResp, supPxRaw := doAPI(http.MethodGet, "/runtime/supplement?domain=proxy", nil)
	if supPxResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /runtime/supplement?domain=proxy -> %d: %s", supPxResp.StatusCode, string(supPxRaw))
	}
	var supPx docker.SupplementStatusReport
	if err := json.Unmarshal(supPxRaw, &supPx); err != nil {
		t.Fatal(err)
	}
	if supPx.ProxyEdition != config.EditionStandard || supPx.RuntimeEdition != config.EditionStandard {
		t.Fatalf("expected both proxy/runtime editions standard initially: %+v", supPx)
	}
	if supPx.ProxyStandardTotal != 5 {
		t.Fatalf("expected 5 standard proxy modules, got %d", supPx.ProxyStandardTotal)
	}
	for _, m := range supPx.Modules {
		if m.Domain != docker.SupplementDomainProxy {
			t.Fatalf("domain=proxy supplement leaked non-proxy module %q (%s)", m.ID, m.Category)
		}
	}

	supRtResp, supRtRaw := doAPI(http.MethodGet, "/runtime/supplement?domain=runtime", nil)
	if supRtResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /runtime/supplement?domain=runtime -> %d: %s", supRtResp.StatusCode, string(supRtRaw))
	}
	var supRt docker.SupplementStatusReport
	if err := json.Unmarshal(supRtRaw, &supRt); err != nil {
		t.Fatal(err)
	}
	for _, m := range supRt.Modules {
		if m.Domain != docker.SupplementDomainRuntime {
			t.Fatalf("domain=runtime supplement leaked proxy module %q (%s)", m.ID, m.Category)
		}
	}

	upPxResp, upPxRaw := doAPI(http.MethodPost, "/runtime/supplement/pull", map[string]any{
		"domain":          "proxy",
		"module_ids":      []string{},
		"upgrade_to_full": true,
	})
	if upPxResp.StatusCode != http.StatusOK {
		t.Fatalf("upgrade proxy edition -> %d: %s", upPxResp.StatusCode, string(upPxRaw))
	}
	if st.cfg.GetProxyEdition() != config.EditionFull || st.cfg.GetRuntimeEdition() != config.EditionStandard {
		t.Fatalf("upgrading proxy domain must not alter runtime edition: proxy=%q runtime=%q", st.cfg.GetProxyEdition(), st.cfg.GetRuntimeEdition())
	}

	fullKResp, fullKRaw := doAPI(http.MethodGet, "/proxy/kernels", nil)
	if fullKResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /proxy/kernels (Proxy Full) -> %d: %s", fullKResp.StatusCode, string(fullKRaw))
	}
	var fullKernels []model.ProxyKernelSpec
	if err := json.Unmarshal(fullKRaw, &fullKernels); err != nil {
		t.Fatal(err)
	}
	if len(fullKernels) != 13 {
		t.Fatalf("Proxy Full expected 13 studio kernels (5 standard + 8 secondary/legacy), got %d", len(fullKernels))
	}

	downPxResp, downPxRaw := doAPI(http.MethodPost, "/runtime/supplement/pull", map[string]any{
		"domain":                "proxy",
		"module_ids":            []string{},
		"downgrade_to_standard": true,
	})
	if downPxResp.StatusCode != http.StatusOK || st.cfg.GetProxyEdition() != config.EditionStandard {
		t.Fatalf("downgrade proxy failed: %d %s (proxy=%q)", downPxResp.StatusCode, string(downPxRaw), st.cfg.GetProxyEdition())
	}

	upRtResp, upRtRaw := doAPI(http.MethodPost, "/runtime/supplement/pull", map[string]any{
		"domain":          "runtime",
		"module_ids":      []string{},
		"upgrade_to_full": true,
	})
	if upRtResp.StatusCode != http.StatusOK {
		t.Fatalf("upgrade runtime edition -> %d: %s", upRtResp.StatusCode, string(upRtRaw))
	}
	if st.cfg.GetRuntimeEdition() != config.EditionFull || st.cfg.GetProxyEdition() != config.EditionStandard {
		t.Fatalf("upgrading runtime domain must not alter proxy edition: proxy=%q runtime=%q", st.cfg.GetProxyEdition(), st.cfg.GetRuntimeEdition())
	}

	prevCases := []struct {
		name      string
		req       model.ProxyBuildRequest
		wantFile  string
		wantTok   []string
		wantShare string
	}{
		{
			name: "xray-xhttp",
			req: model.ProxyBuildRequest{
				Kernel:     "xray",
				ProtocolID: "vless-reality",
				Domain:     "198.51.100.20",
				Port:       443,
				Params: map[string]any{
					"network":    "xhttp",
					"xhttp_mode": "packet-up",
					"path":       "/edge-xhttp",
					"sni":        "www.microsoft.com",
				},
			},
			wantFile:  "config.json",
			wantTok:   []string{`"xhttpSettings"`, `"/edge-xhttp"`, `"packet-up"`, `"realitySettings"`},
			wantShare: "vless://",
		},
		{
			name: "singbox-anytls",
			req: model.ProxyBuildRequest{
				Kernel:     "sing-box",
				ProtocolID: "anytls",
				Domain:     "edge.example.com",
				Port:       443,
				Params: map[string]any{
					"sni":            "edge.example.com",
					"padding_scheme": "strict",
				},
			},
			wantFile:  "config.json",
			wantTok:   []string{`"type": "anytls"`, `"padding_scheme"`, `"stop=8"`},
			wantShare: "anytls://",
		},
		{
			name: "hysteria2-bandwidth-file-masq",
			req: model.ProxyBuildRequest{
				Kernel:     "hysteria2",
				ProtocolID: "hysteria2",
				Domain:     "198.51.100.21",
				Port:       443,
				Params: map[string]any{
					"up_mbps":                 200,
					"down_mbps":               500,
					"ignore_client_bandwidth": true,
					"masquerade_type":         "file",
				},
			},
			wantFile:  "config.yaml",
			wantTok:   []string{"up: 200 mbps", "down: 500 mbps", "ignoreClientBandwidth: true", "type: file"},
			wantShare: "hy2://",
		},
		{
			name: "wireguard-advanced",
			req: model.ProxyBuildRequest{
				Kernel:     "wireguard",
				ProtocolID: "wireguard",
				Domain:     "198.51.100.22",
				Port:       51820,
				Params: map[string]any{
					"wireguard_peers": 5,
					"internal_subnet": "10.22.0.0",
					"mtu":             1380,
				},
			},
			wantFile: ".env",
			wantTok:  []string{"PEERS=5", "INTERNAL_SUBNET=10.22.0.0", "WG_MTU=1380"},
		},
		{
			name: "naiveproxy-caddyfile",
			req: model.ProxyBuildRequest{
				Kernel:     "naiveproxy",
				ProtocolID: "naive-https",
				Domain:     "naive.example.com",
				Port:       443,
				Params: map[string]any{
					"sni":              "naive.example.com",
					"username":         "alice",
					"custom_password":  "SecretPass123",
					"probe_resistance": "hidden.invalid",
					"camouflage_mode":  "reverse_proxy",
					"camouflage_site":  "https://example.com",
				},
			},
			wantFile:  "Caddyfile",
			wantTok:   []string{"order forward_proxy before file_server", "basic_auth alice SecretPass123", "probe_resistance hidden.invalid", "reverse_proxy https://example.com"},
			wantShare: "naive+https://alice:SecretPass123@naive.example.com:443?padding=1",
		},
	}

	for _, tc := range prevCases {
		pResp, pRaw := doAPI(http.MethodPost, "/proxy/preview", tc.req)
		if pResp.StatusCode != http.StatusOK {
			t.Fatalf("preview %s -> %d: %s", tc.name, pResp.StatusCode, string(pRaw))
		}
		var prev model.ProxyPreviewResult
		if err := json.Unmarshal(pRaw, &prev); err != nil {
			t.Fatalf("decode preview %s: %v", tc.name, err)
		}
		if prev.ConfigFile != tc.wantFile {
			t.Fatalf("preview %s file=%q want %q", tc.name, prev.ConfigFile, tc.wantFile)
		}
		for _, tok := range tc.wantTok {
			if !strings.Contains(prev.ConfigContent, tok) {
				t.Fatalf("preview %s missing %q in:\n%s", tc.name, tok, prev.ConfigContent)
			}
		}
		if tc.wantShare != "" && !strings.HasPrefix(prev.ShareURI, tc.wantShare) {
			t.Fatalf("preview %s share_uri=%q want prefix %q", tc.name, prev.ShareURI, tc.wantShare)
		}
	}

	ctx := context.Background()
	naiveRes, err := st.rec.BuildProxy(ctx, model.ProxyBuildRequest{
		Kernel:     "naiveproxy",
		ProtocolID: "naive-https",
		NodeName:   "naive-edge",
		Domain:     "naive.example.com",
		Port:       443,
		Params: map[string]any{
			"sni":              "naive.example.com",
			"username":         "bob\n}exec",
			"custom_password":  "SafePass{99}",
			"probe_resistance": "vault.invalid",
			"camouflage_mode":  "file_server",
		},
	}, false)
	if err != nil {
		t.Fatalf("BuildProxy naiveproxy failed: %v", err)
	}
	if len(naiveRes.Instances) != 1 || len(naiveRes.Nodes) != 1 {
		t.Fatalf("unexpected naiveproxy build result: %+v", naiveRes)
	}
	caddyBytes, err := os.ReadFile(filepath.Join(st.orch.InstanceDir(naiveRes.Instances[0].ID), "Caddyfile"))
	if err != nil {
		t.Fatalf("read generated Caddyfile: %v", err)
	}
	caddyStr := string(caddyBytes)
	if !strings.Contains(caddyStr, "forward_proxy") || !strings.Contains(caddyStr, "probe_resistance vault.invalid") {
		t.Fatalf("invalid generated Caddyfile:\n%s", caddyStr)
	}
	if strings.Contains(caddyStr, "bob\n") || strings.Contains(caddyStr, "SafePass{99}") {
		t.Fatalf("Caddyfile sanitizer failed to strip injection chars:\n%s", caddyStr)
	}
	naiveLink, err := exporter.ShareLink(naiveRes.Nodes[0])
	if err != nil || !strings.HasPrefix(naiveLink, "naive+https://") {
		t.Fatalf("naiveproxy ShareLink failed: link=%q err=%v", naiveLink, err)
	}

	xhttpRes, err := st.rec.BuildProxy(ctx, model.ProxyBuildRequest{
		Kernel:     "xray",
		ProtocolID: "vless-reality",
		NodeName:   "xray-xhttp-node",
		Domain:     "198.51.100.30",
		Port:       8443,
		Params: map[string]any{
			"network":    "xhttp",
			"xhttp_mode": "stream-up",
			"path":       "/split-edge",
			"sni":        "www.microsoft.com",
		},
	}, false)
	if err != nil {
		t.Fatalf("BuildProxy xray xhttp failed: %v", err)
	}
	xhttpLink, err := exporter.ShareLink(xhttpRes.Nodes[0])
	if err != nil || !strings.Contains(xhttpLink, "type=xhttp") || !strings.Contains(xhttpLink, "mode=stream-up") {
		t.Fatalf("xray xhttp ShareLink missing xhttp params: %q err=%v", xhttpLink, err)
	}

	anyRes, err := st.rec.BuildProxy(ctx, model.ProxyBuildRequest{
		Kernel:     "sing-box",
		ProtocolID: "anytls",
		NodeName:   "sb-anytls-node",
		Domain:     "any.example.com",
		Port:       9443,
		Params: map[string]any{
			"sni":            "any.example.com",
			"padding_scheme": "default",
		},
	}, false)
	if err != nil {
		t.Fatalf("BuildProxy sing-box anytls failed: %v", err)
	}
	anyLink, err := exporter.ShareLink(anyRes.Nodes[0])
	if err != nil || !strings.HasPrefix(anyLink, "anytls://") {
		t.Fatalf("sing-box anytls ShareLink failed: %q err=%v", anyLink, err)
	}

	uiH := webui.EmbeddedHandler()
	for _, asset := range []string{"/", "/tab-overview.js", "/tab-proxy.js", "/tab-proxy-studio.js", "/tab-apps.js", "/tab-apps-composer.js", "/tab-settings.js"} {
		rr := httptest.NewRecorder()
		uiH.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, asset, nil))
		if rr.Code != http.StatusOK {
			t.Fatalf("GET %s -> %d", asset, rr.Code)
		}
		if strings.Contains(strings.ToLower(rr.Body.String()), "passwall") {
			t.Fatalf("active Web UI asset %s must not contain PassWall branding", asset)
		}
	}
}

func TestExposureRiskAttributionAndTrack2EnglishFallback(t *testing.T) {
	st := newTestStack(t)
	ts := httptest.NewServer(st.srv.Handler())
	defer ts.Close()

	panelPath := st.cfg.EffectivePanelPath()
	apiKey := st.cfg.APIToken

	for _, ep := range []string{"/security/exposure-score?offline=true", "/security/rprx-score?offline=true"} {
		for _, fullURL := range []string{ts.URL + panelPath + "/api" + ep, ts.URL + "/api/v1" + ep} {
			req, _ := http.NewRequest(http.MethodGet, fullURL, nil)
			req.Header.Set("Authorization", "Bearer "+apiKey)
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatalf("GET %s failed: %v", fullURL, err)
			}
			raw, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("GET %s -> %d: %s", fullURL, resp.StatusCode, string(raw))
			}
			var rep struct {
				TotalScore  int    `json:"total_score"`
				MaxPossible int    `json:"max_possible"`
				Attribution string `json:"attribution"`
			}
			if err := json.Unmarshal(raw, &rep); err != nil {
				t.Fatalf("decode %s: %v", fullURL, err)
			}
			if rep.MaxPossible != 200 || !strings.Contains(rep.Attribution, "RPRX") || !strings.Contains(rep.Attribution, "XTLS") {
				t.Fatalf("unexpected exposure report on %s: %+v", fullURL, rep)
			}
		}
	}

	uiH := webui.EmbeddedHandler()
	for _, asset := range []string{"/tab-overview.js", "/tab-settings.js"} {
		rr := httptest.NewRecorder()
		uiH.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, asset, nil))
		body := rr.Body.String()
		for _, stale := range []string{"RPRX Exposure Score", "RPRX Security &amp; BBR", "RPRX 6-Dimension Exposure"} {
			if strings.Contains(body, stale) {
				t.Fatalf("asset %s still contains stale direct-named heading %q", asset, stale)
			}
		}
		if !strings.Contains(body, "Scoring methodology inspired by RPRX &amp; the XTLS community.") {
			t.Fatalf("asset %s missing inspiration attribution line", asset)
		}
	}

	if got := i18n.T("en-US", "m_81"); strings.Contains(got, "RPRX") || !strings.Contains(got, "Exposure Risk Score") {
		t.Fatalf("unexpected en-US m_81: %q", got)
	}
	if got := i18n.T("zh-TW", "m_81"); strings.Contains(got, "RPRX") || !strings.Contains(got, "暴露風險") {
		t.Fatalf("unexpected zh-TW m_81: %q", got)
	}

	tmpDir := t.TempDir()
	locDir := filepath.Join(tmpDir, "locales")
	if err := os.MkdirAll(locDir, 0o755); err != nil {
		t.Fatal(err)
	}
	oldTrack2 := `{
  "meta": {"code": "ja-JP", "name": "Japanese", "dir": "ltr", "fallback": "en-US", "pack_version": "0.6.4"},
  "scope_versions": {"cli_8x": 1},
  "cli": {
    "m_81": {"t": "81. RPRX 6次元リスクスコア", "h": "78824dfc"},
    "m_82": {"t": "82. RPRX 強化ツールボックス", "h": "1ff8ffdd"}
  }
}`
	if err := os.WriteFile(filepath.Join(locDir, "ja-JP.json"), []byte(oldTrack2), 0o644); err != nil {
		t.Fatal(err)
	}
	tr := i18n.NewTranslator("ja-JP", tmpDir)
	m81, drift81 := tr.TWithGuard("m_81")
	m82, drift82 := tr.TWithGuard("m_82")
	if !drift81 || !drift82 {
		t.Fatalf("expected stale Track 2 m_81/m_82 to trigger src_hash drift guard, got drift81=%v drift82=%v", drift81, drift82)
	}
	if m81 != "81. 6-Dimension Exposure Risk Score Assessment" || m82 != "82. Exposure Risk Hardening Toolbox & REALITY SNI Probe" {
		t.Fatalf("expected direct English fallback for untouched Track 2 pack, got m_81=%q m_82=%q", m81, m82)
	}
}
