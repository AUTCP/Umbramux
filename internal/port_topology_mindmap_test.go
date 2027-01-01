package internal_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/portmgr"
	"github.com/umbramux/umbramux/webui"
)

func TestPortTopologyTwoLayerMindMapAndRuleEdit(t *testing.T) {
	st := newTestStack(t)
	ctx := context.Background()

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

	resp, body := doAuthJSON(http.MethodGet, "/api/v1/ports/topology", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /ports/topology returned %d: %s", resp.StatusCode, string(body))
	}
	var initOv portmgr.ActivePortsOverview
	if err := json.Unmarshal(body, &initOv); err != nil {
		t.Fatalf("decode initial topology overview: %v", err)
	}
	foundPanel := false
	for _, p := range initOv.Ports {
		if p.IsPanelPort && p.Used {
			foundPanel = true
		}
	}
	if !foundPanel {
		t.Fatalf("expected panel port discovered as Used=true in Layer 1 overview, got: %+v", initOv.Ports)
	}

	if _, err := st.rec.Apply(ctx, model.RecipeDeployRequest{
		RecipeID: "vvr",
		NodeName: "topo-vvr",
		Domain:   "203.0.113.201",
		Port:     443,
		SNI:      "www.microsoft.com",
	}, false); err != nil {
		t.Fatalf("deploy vvr: %v", err)
	}
	if _, err := st.rec.Apply(ctx, model.RecipeDeployRequest{
		RecipeID: "vvt",
		NodeName: "topo-vvt",
		Domain:   "vvt.example.com",
		Port:     443,
		SNI:      "vvt.example.com",
	}, false); err != nil {
		t.Fatalf("deploy vvt: %v", err)
	}
	if _, err := st.portMgr.AddMidNginxRoute(ctx, model.MidNginxRoute{
		Domain:     "blog.example.com",
		HTTPPath:   "/",
		TargetType: "internal_http",
		Target:     "http://umbramux-my-blog:8080",
		EnableWS:   true,
		Enabled:    true,
	}, true, false); err != nil {
		t.Fatalf("add mid-nginx route: %v", err)
	}
	if _, err := st.rec.Apply(ctx, model.RecipeDeployRequest{
		RecipeID:     "hy2-hop",
		NodeName:     "topo-hy2",
		Domain:       "203.0.113.201",
		Port:         443,
		SNI:          "www.bing.com",
		HopStartPort: 21000,
		HopEndPort:   31000,
	}, false); err != nil {
		t.Fatalf("deploy hy2-hop: %v", err)
	}
	if _, err := st.rec.Apply(ctx, model.RecipeDeployRequest{
		RecipeID: "wireguard-vpn",
		NodeName: "topo-wg",
		Domain:   "203.0.113.201",
		Port:     51820,
	}, false); err != nil {
		t.Fatalf("deploy wireguard: %v", err)
	}

	resp, body = doAuthJSON(http.MethodGet, "/api/v1/ports/topology", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /ports/topology after deploy returned %d", resp.StatusCode)
	}
	var ov portmgr.ActivePortsOverview
	if err := json.Unmarshal(body, &ov); err != nil {
		t.Fatalf("decode topology overview: %v", err)
	}
	var p443tcp, p443udp, p51820udp *portmgr.ActivePortSummary
	for i := range ov.Ports {
		p := &ov.Ports[i]
		if p.Port == 443 && p.Protocol == "tcp" {
			p443tcp = p
		} else if p.Port == 443 && p.Protocol == "udp" {
			p443udp = p
		} else if p.Port == 51820 && p.Protocol == "udp" {
			p51820udp = p
		}
	}
	if p443tcp == nil || !p443tcp.Used || p443tcp.Mode != model.PortModeMux || p443tcp.RuleCount < 3 || p443tcp.MidRouteCount != 1 {
		t.Fatalf("unexpected 443/tcp Layer 1 summary: %+v", p443tcp)
	}
	if p443udp == nil || !p443udp.Used || p443udp.HoppingCount != 1 || len(p443udp.HoppingRanges) != 1 || p443udp.HoppingRanges[0] != "21000-31000" {
		t.Fatalf("unexpected 443/udp Layer 1 summary: %+v", p443udp)
	}
	if p51820udp == nil || !p51820udp.Used || p51820udp.HasPolicy || len(p51820udp.Owners) != 1 || p51820udp.Owners[0] != "topo-wg" {
		t.Fatalf("expected WireGuard 51820/udp discovered without PortPolicy, got: %+v", p51820udp)
	}

	resp, body = doAuthJSON(http.MethodGet, "/api/v1/ports/443/tcp/topology", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /ports/443/tcp/topology returned %d: %s", resp.StatusCode, string(body))
	}
	var d443 portmgr.PortTopologyDetail
	if err := json.Unmarshal(body, &d443); err != nil {
		t.Fatalf("decode 443/tcp topology: %v", err)
	}
	var sawReality, sawVVT, sawMidBlog bool
	var blogRuleID string
	for _, b := range d443.Branches {
		if b.SNI == "www.microsoft.com" && b.TLSStage == "reality_passthrough" && b.TargetCategory == "proxy" {
			sawReality = true
		}
		if b.SNI == "vvt.example.com" && (b.TLSStage == "self_signed" || b.TLSStage == "ca_cert") && strings.Contains(b.FallbackTarget, "mid-nginx") {
			sawVVT = true
		}
		if b.SNI == "blog.example.com" && b.TargetCategory == "mid_nginx" && b.MidRouteID != "" && strings.Contains(b.MidTarget, "umbramux-my-blog:8080") {
			sawMidBlog = true
			blogRuleID = b.ID
		}
	}
	if !sawReality || !sawVVT || !sawMidBlog {
		t.Fatalf("443/tcp Layer 2 missing expected mind-map branches (reality=%v vvt=%v midBlog=%v): %+v", sawReality, sawVVT, sawMidBlog, d443.Branches)
	}
	if d443.Fallback.Action == "" || d443.Fallback.Action == "direct_none" {
		t.Fatalf("expected mux fallback branch on 443/tcp, got: %+v", d443.Fallback)
	}

	resp, body = doAuthJSON(http.MethodGet, "/api/v1/ports/443/udp/topology", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /ports/443/udp/topology failed: %d", resp.StatusCode)
	}
	var d443u portmgr.PortTopologyDetail
	_ = json.Unmarshal(body, &d443u)
	if len(d443u.HoppingRules) != 1 || len(d443u.Branches) != 1 || d443u.Branches[0].Kind != "direct_owner" {
		t.Fatalf("unexpected 443/udp Layer 2 topology: %+v", d443u)
	}

	resp, body = doAuthJSON(http.MethodGet, "/api/v1/ports/51820/udp/topology", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /ports/51820/udp/topology failed: %d", resp.StatusCode)
	}
	var d51820 portmgr.PortTopologyDetail
	_ = json.Unmarshal(body, &d51820)
	if len(d51820.Branches) != 1 || d51820.Branches[0].Target != "topo-wg" {
		t.Fatalf("unexpected 51820/udp Layer 2 topology: %+v", d51820)
	}

	resp, body = doAuthJSON(http.MethodPut, "/api/v1/ports/443/tcp/rules/"+blogRuleID, map[string]any{
		"name":        "blog-updated",
		"enabled":     true,
		"priority":    15,
		"sni":         "blog.example.com",
		"http_host":   "blog.example.com",
		"target_type": "mid_nginx",
		"target":      "mid-nginx",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT rule in-place edit failed (%d): %s", resp.StatusCode, string(body))
	}

	resp, _ = doAuthJSON(http.MethodPut, "/api/v1/ports/443/tcp/rules/"+blogRuleID, map[string]any{
		"name":        "blog-hijack",
		"enabled":     true,
		"priority":    15,
		"sni":         "www.microsoft.com",
		"http_host":   "www.microsoft.com",
		"target_type": "mid_nginx",
		"target":      "mid-nginx",
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on 1-domain lock conflict during PUT rule edit, got %d", resp.StatusCode)
	}

	resp, _ = doAuthJSON(http.MethodPut, "/api/v1/ports/443/tcp/rules/pr-nonexistent", map[string]any{
		"name":        "ghost",
		"enabled":     true,
		"sni":         "ghost.example.com",
		"target_type": "drop",
	})
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 on updating missing rule ID, got %d", resp.StatusCode)
	}

	uiHandler := webui.Handler()
	for _, tc := range []struct {
		path string
		want []string
	}{
		{
			path: "/",
			want: []string{"v" + contract.Master},
		},
		{
			path: "/tab-ports.js",
			want: []string{
				"/ports/topology",
				"renderPortLayer1",
				"renderPortLayer2",
				"selectPortTopology",
				"backToActivePorts",
				"pm-port-grid",
				"pm-mindmap-canvas",
			},
		},
		{
			path: "/tab-ports-actions.js",
			want: []string{
				"openEditRuleModal",
				"submitEditRule",
				"openDirectOwnerDrawer",
				"openBranchTLSDrawer",
				"openBranchTargetDrawer",
				"openPortHoppingQuickDrawer",
			},
		},
		{
			path: "/styles-views.css",
			want: []string{
				".pm-port-grid",
				".pm-port-card",
				".pm-mindmap-canvas",
				".pm-mm-root",
				".pm-mm-row",
				".pm-mm-node",
			},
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
	}
}
