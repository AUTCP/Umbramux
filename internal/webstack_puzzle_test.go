package internal_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/recipes"
	"github.com/umbramux/umbramux/webui"
)

func TestWebStackPuzzleComposerAnd443Integration(t *testing.T) {
	st := newTestStack(t)
	_ = context.Background()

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

	resp, body := doAuthJSON(http.MethodGet, "/api/v1/webstacks/catalog", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /webstacks/catalog returned %d: %s", resp.StatusCode, string(body))
	}
	var cat model.WebStackCatalog
	if err := json.Unmarshal(body, &cat); err != nil {
		t.Fatalf("decode catalog: %v", err)
	}
	if len(cat.IngressPieces) < 5 || len(cat.RuntimePieces) < 7 || len(cat.AddonPieces) < 4 || len(cat.Presets) < 4 {
		t.Fatalf("incomplete puzzle catalog: ingress=%d runtime=%d addon=%d presets=%d", len(cat.IngressPieces), len(cat.RuntimePieces), len(cat.AddonPieces), len(cat.Presets))
	}

	resp, body = doAuthJSON(http.MethodPost, "/api/v1/webstacks/preview", map[string]any{
		"stack_name":    "dev-portal",
		"ingress":       "nginx",
		"runtimes":      []string{"python", "golang", "cpp"},
		"addons":        []string{"redis", "postgres"},
		"route_mode":    "hybrid",
		"domain":        "portal.example.com",
		"bind_port_443": true,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /webstacks/preview returned %d: %s", resp.StatusCode, string(body))
	}
	var prev model.WebStackPreviewResult
	if err := json.Unmarshal(body, &prev); err != nil {
		t.Fatalf("decode preview: %v", err)
	}
	if len(prev.Routes) != 2 || !strings.Contains(prev.IngressConfig, "umbramux-dev-portal-python:8000") || !strings.Contains(prev.IngressConfig, "umbramux-dev-portal-golang:8080") {
		t.Fatalf("expected Nginx preview wired to Python:8000 & Go:8080, got routes=%+v cfg=%s", prev.Routes, prev.IngressConfig)
	}
	if prev.EnvSummary["REDIS_URL"] == "" || prev.EnvSummary["DATABASE_URL"] == "" {
		t.Fatalf("expected REDIS_URL & DATABASE_URL in preview env summary, got: %+v", prev.EnvSummary)
	}
	if !strings.Contains(prev.ComposeYAML, "umbramux-dev-portal-cpp") || !strings.Contains(prev.ComposeYAML, "umbramux-net") {
		t.Fatalf("expected cpp & umbramux-net in compose preview: %s", prev.ComposeYAML)
	}

	resp, body = doAuthJSON(http.MethodPost, "/api/v1/webstacks/build", map[string]any{
		"stack_name":    "dev-portal",
		"ingress":       "nginx",
		"runtimes":      []string{"python", "golang"},
		"addons":        []string{"redis", "postgres"},
		"route_mode":    "hybrid",
		"domain":        "portal.example.com",
		"bind_port_443": true,
		"auto_start":    false,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /webstacks/build returned %d: %s", resp.StatusCode, string(body))
	}
	var built recipes.WebStackBuildResult
	if err := json.Unmarshal(body, &built); err != nil {
		t.Fatalf("decode build result: %v", err)
	}
	if len(built.Instances) != 5 || built.IngressID != "dev-portal-nginx" || built.BoundDomain != "portal.example.com" {
		t.Fatalf("unexpected build result: inst=%d ingress=%q dom=%q", len(built.Instances), built.IngressID, built.BoundDomain)
	}

	pgInst, ok := st.store.GetInstance("dev-portal-postgres")
	if !ok || len(pgInst.Ports) != 0 || pgInst.Env["POSTGRES_PASSWORD"] == "" || pgInst.Env["POSTGRES_PASSWORD"] == "change-me" {
		t.Fatalf("postgres addon must be umbramux-net internal with random password, got: %+v", pgInst)
	}
	pyInst, ok := st.store.GetInstance("dev-portal-python")
	if !ok || !strings.Contains(pyInst.Env["DATABASE_URL"], pgInst.Env["POSTGRES_PASSWORD"]) || pyInst.Env["REDIS_URL"] != "redis://umbramux-dev-portal-redis:6379/0" {
		t.Fatalf("python runtime did not receive injected DB env vars: %+v", pyInst.Env)
	}

	ngCfg, err := os.ReadFile(filepath.Join(st.orch.InstanceDir("dev-portal-nginx"), "nginx.conf"))
	if err != nil || !strings.Contains(string(ngCfg), "location /api/python/") || !strings.Contains(string(ngCfg), "location /api/golang/") {
		t.Fatalf("expected wired nginx.conf on disk, err=%v content=%s", err, string(ngCfg))
	}
	if _, err := os.Stat(filepath.Join(st.orch.InstanceDir("dev-portal-nginx"), "stack-compose.yml")); err != nil {
		t.Fatalf("expected stack-compose.yml reference saved: %v", err)
	}

	topo443, err := st.portMgr.PortTopology(443, "tcp", st.cfg.ListenAddr)
	if err != nil {
		t.Fatalf("PortTopology 443/tcp: %v", err)
	}
	foundOn443 := false
	for _, b := range topo443.Branches {
		if b.SNI == "portal.example.com" && strings.Contains(b.MidTarget, "dev-portal-nginx:80") {
			foundOn443 = true
		}
	}
	if !foundOn443 {
		t.Fatalf("expected puzzle stack domain portal.example.com wired on 443/tcp mind-map, got: %+v", topo443.Branches)
	}

	resp, body = doAuthJSON(http.MethodGet, "/api/v1/webstacks", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /webstacks returned %d", resp.StatusCode)
	}
	var groups []model.WebStackGroupSummary
	if err := json.Unmarshal(body, &groups); err != nil || len(groups) != 1 || groups[0].TotalCount != 5 || groups[0].BoundDomain != "portal.example.com" {
		t.Fatalf("unexpected grouped webstacks: %+v (err=%v)", groups, err)
	}

	resp, body = doAuthJSON(http.MethodDelete, "/api/v1/webstacks/dev-portal?purge=true", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE /webstacks/dev-portal returned %d: %s", resp.StatusCode, string(body))
	}
	if left := st.rec.ListWebStacks(); len(left) != 0 {
		t.Fatalf("expected 0 webstacks after delete, got %d", len(left))
	}

	for _, mr := range st.portMgr.ListMidNginxRoutes() {
		if mr.Domain == "portal.example.com" {
			t.Fatalf("expected mid-nginx route portal.example.com cleaned up on webstack removal")
		}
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
			path: "/tab-apps-composer.js",
			want: []string{
				"/webstacks/preview",
				"/webstacks/build",
				"ws-puzzle-board",
				"ws-wiring-bar",
				"selectWebIngress",
				"toggleWebRuntime",
				"toggleWebAddon",
				"applyWebStackPreset",
				"previewWebStack",
				"buildWebStack",
				"deleteWebStack",
			},
		},
		{
			path: "/tab-apps.js",
			want: []string{"/webstacks/catalog", "ws-stack-card"},
		},
		{
			path: "/styles-views.css",
			want: []string{".ws-puzzle-board", ".ws-piece", ".ws-wiring-bar", ".ws-stack-card"},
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
