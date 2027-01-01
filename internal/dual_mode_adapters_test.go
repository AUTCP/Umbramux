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

	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/webui"
)

func TestDualModeNaiveProxyLegacyAdaptersAndEditRoundTrip(t *testing.T) {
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

	previewCases := []struct {
		kernel   string
		proto    string
		params   map[string]any
		wantFile string
		wantSub  string
	}{
		{"mihomo", "mihomo-mixed", map[string]any{"custom_password": "sec\n}bad", "routing_mode": "global"}, "config.yaml", "mode: global"},
		{"tuic", "tuic", map[string]any{"sni": "tuic.example.com"}, "config.json", "congestion_control"},
		{"openvpn", "openvpn", map[string]any{"transport": "tcp", "client_name": "alice;rm"}, ".env", "VPN_PROTOCOL=tcp"},
		{"shadowsocks-rust", "shadowsocks-2022", map[string]any{"method": "2022-blake3-aes-128-gcm"}, "config.json", "2022-blake3-aes-128-gcm"},
		{"xray-prepqc", "vless-reality", map[string]any{"sni": "www.microsoft.com"}, "config.json", "realitySettings"},
		{"xray-1x", "vless-xtls", map[string]any{"sni": "legacy.example.com"}, "config.json", "xtls-rprx-direct"},
		{"v2ray-v4", "vmess-ws", map[string]any{"path": "/v4", "alter_id": 4}, "config.json", `"alterId": 4`},
		{"v2ray-v5", "vmess-ws", map[string]any{"path": "/v5"}, "config.json", "/v5"},
	}
	for _, tc := range previewCases {
		resp, raw := doAPI(http.MethodPost, "/proxy/preview", map[string]any{
			"kernel":      tc.kernel,
			"protocol_id": tc.proto,
			"domain":      "198.51.100.50",
			"params":      tc.params,
		})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("preview %s failed: %d %s", tc.kernel, resp.StatusCode, string(raw))
		}
		var prev model.ProxyPreviewResult
		if err := json.Unmarshal(raw, &prev); err != nil {
			t.Fatal(err)
		}
		if prev.ConfigFile != tc.wantFile || !strings.Contains(prev.ConfigContent, tc.wantSub) {
			t.Fatalf("preview %s mismatch: file=%q content=%s", tc.kernel, prev.ConfigFile, prev.ConfigContent)
		}
		if strings.Contains(prev.ConfigContent, "sec\n") || strings.Contains(prev.ConfigContent, "alice;rm") {
			t.Fatalf("preview %s failed injection sanitization: %s", tc.kernel, prev.ConfigContent)
		}
	}

	npResp, npRaw := doAPI(http.MethodPost, "/proxy/preview", map[string]any{
		"kernel":      "naiveproxy",
		"protocol_id": "naive-https",
		"domain":      "naive.example.com",
		"port":        443,
		"params": map[string]any{
			"sni":       "naive.example.com",
			"enable_h3": false,
			"padding":   true,
			"username":  "bob",
		},
	})
	if npResp.StatusCode != http.StatusOK {
		t.Fatalf("naiveproxy preview failed: %d %s", npResp.StatusCode, string(npRaw))
	}
	var npPrev model.ProxyPreviewResult
	if err := json.Unmarshal(npRaw, &npPrev); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(npPrev.ConfigContent, "protocols h1 h2") || !strings.Contains(npPrev.ClientJSON, `"padding": true`) || !strings.HasPrefix(npPrev.ShareURI, "naive+https://") {
		t.Fatalf("naiveproxy deepened preview incomplete: %+v", npPrev)
	}

	ctx := context.Background()
	built, err := st.rec.BuildProxy(ctx, model.ProxyBuildRequest{
		Kernel:     "naiveproxy",
		ProtocolID: "naive-https",
		NodeName:   "naive-roundtrip",
		Domain:     "rt.example.com",
		Port:       443,
		Params: map[string]any{
			"sni":             "rt.example.com",
			"username":        "rtuser",
			"custom_password": "InitialPassValue",
			"camouflage_mode": "reverse_proxy",
			"camouflage_site": "https://example.com",
			"hide_ip":         true,
			"hide_via":        false,
			"padding":         true,
		},
	}, false)
	if err != nil || len(built.Instances) != 1 {
		t.Fatalf("BuildProxy naiveproxy failed: %v", err)
	}
	instID := built.Instances[0].ID

	getResp, getRaw := doAPI(http.MethodGet, "/proxy/instances/"+instID+"/config", nil)
	if getResp.StatusCode != http.StatusOK {
		t.Fatalf("GET instance proxy config -> %d: %s", getResp.StatusCode, string(getRaw))
	}
	var fetched model.ProxyBuildRequest
	if err := json.Unmarshal(getRaw, &fetched); err != nil {
		t.Fatal(err)
	}
	if fetched.Kernel != "naiveproxy" || fetched.Params["camouflage_mode"] != "reverse_proxy" {
		t.Fatalf("round-trip GET lost params: %+v", fetched)
	}

	putResp, putRaw := doAPI(http.MethodPut, "/proxy/instances/"+instID+"/config", map[string]any{
		"kernel":      "naiveproxy",
		"protocol_id": "naive-https",
		"domain":      "rt.example.com",
		"port":        8443,
		"auto_reload": false,
		"params": map[string]any{
			"sni":             "rt2.example.com",
			"camouflage_mode": "file_server",
			"padding":         false,
		},
	})
	if putResp.StatusCode != http.StatusOK {
		t.Fatalf("PUT instance proxy config -> %d: %s", putResp.StatusCode, string(putRaw))
	}
	get2Resp, get2Raw := doAPI(http.MethodGet, "/proxy/instances/"+instID+"/config", nil)
	if get2Resp.StatusCode != http.StatusOK {
		t.Fatalf("second GET instance proxy config -> %d", get2Resp.StatusCode)
	}
	var updated model.ProxyBuildRequest
	if err := json.Unmarshal(get2Raw, &updated); err != nil {
		t.Fatal(err)
	}
	if updated.Port != 8443 || updated.Params["sni"] != "rt2.example.com" || updated.Params["custom_password"] != "InitialPassValue" || updated.Params["username"] != "rtuser" {
		t.Fatalf("round-trip PUT lost preserved secrets or updated fields: %+v", updated)
	}

	uiH := webui.EmbeddedHandler()
	rr := httptest.NewRecorder()
	uiH.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/tab-proxy-studio.js", nil))
	body := rr.Body.String()
	for _, tok := range []string{"Mode A: Preset Mode", "Mode B: Full Custom Mode", "naive-preset", "openEditProxyModal", "client_json"} {
		if !strings.Contains(body, tok) {
			t.Fatalf("tab-proxy-studio.js missing token %q", tok)
		}
	}
}
