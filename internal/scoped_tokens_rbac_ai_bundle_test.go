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

	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/spec"
)

func TestScopedTokensRBACAndRedactedAIBundle(t *testing.T) {
	st := newTestStack(t)
	ts := httptest.NewServer(st.srv.Handler())
	defer ts.Close()

	if err := st.cfg.Update(func(c *config.Config) error {
		c.PanelPath = "/p-leaktest99"
		c.SubPath = "/s-subleak88"
		c.PanelTLSDomain = "live-edge.internal.test"
		c.SubBaseURL = "https://live-edge.internal.test:8443/s-subleak88"
		c.AllowedHosts = []string{"live-edge.internal.test", "198.18.42.99"}
		c.MasterEndpoint = "https://ctrl.internal.test:8443/p-master77"
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	panelPath := st.cfg.EffectivePanelPath()
	rootKey := st.cfg.APIToken

	doWithToken := func(token, method, urlPath string, body any) (*http.Response, []byte) {
		t.Helper()
		var rdr io.Reader
		if body != nil {
			b, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			rdr = bytes.NewReader(b)
		}
		req, err := http.NewRequest(method, ts.URL+urlPath, rdr)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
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

	resp, raw := doWithToken(rootKey, http.MethodPost, panelPath+"/api/admin/tokens", map[string]any{
		"name":  "diag-ro",
		"scope": "readonly",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create readonly token status=%d body=%s", resp.StatusCode, string(raw))
	}
	var roResp struct {
		Token struct {
			ID    string `json:"id"`
			Scope string `json:"scope"`
		} `json:"token"`
		Secret   string `json:"secret"`
		ShowOnce bool   `json:"show_once"`
	}
	if err := json.Unmarshal(raw, &roResp); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(roResp.Secret, "umx_ro_") || !roResp.ShowOnce {
		t.Fatalf("unexpected readonly token response: %+v", roResp)
	}

	resp, raw = doWithToken(rootKey, http.MethodPost, panelPath+"/api/admin/tokens", map[string]any{
		"name":  "deploy-spec",
		"scope": "spec-only",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create spec-only token status=%d body=%s", resp.StatusCode, string(raw))
	}
	var spResp struct {
		Token struct {
			ID    string `json:"id"`
			Scope string `json:"scope"`
		} `json:"token"`
		Secret string `json:"secret"`
	}
	if err := json.Unmarshal(raw, &spResp); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(spResp.Secret, "umx_sp_") {
		t.Fatalf("expected umx_sp_ prefix, got %q", spResp.Secret)
	}

	resp, raw = doWithToken(rootKey, http.MethodGet, panelPath+"/api/admin/tokens", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list tokens status=%d body=%s", resp.StatusCode, string(raw))
	}
	if strings.Contains(string(raw), roResp.Secret) || strings.Contains(string(raw), spResp.Secret) || strings.Contains(string(raw), `"hash"`) {
		t.Fatalf("token listing leaked secret or hash: %s", string(raw))
	}

	roAllowed := []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodGet, panelPath + "/api/core/spec/export", nil},
		{http.MethodGet, panelPath + "/api/core/ai/bundle?redact=1", nil},
		{http.MethodGet, panelPath + "/api/core/ai/guide", nil},
		{http.MethodGet, "/api/v1/core/spec/export", nil},
		{http.MethodPost, panelPath + "/api/core/proxy/preview", map[string]any{"kernel": "xray", "protocol_id": "vless-reality", "domain": "198.51.100.10", "port": 443}},
	}
	for _, tc := range roAllowed {
		r, b := doWithToken(roResp.Secret, tc.method, tc.path, tc.body)
		if r.StatusCode != http.StatusOK {
			t.Fatalf("readonly expected 200 on %s %s, got %d body=%s", tc.method, tc.path, r.StatusCode, string(b))
		}
	}

	resp, raw = doWithToken(roResp.Secret, http.MethodGet, panelPath+"/api/core/ai/bundle?redact=0", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("readonly ai bundle status=%d", resp.StatusCode)
	}
	var forcedBundle spec.AIBundle
	if err := json.Unmarshal(raw, &forcedBundle); err != nil {
		t.Fatal(err)
	}
	if !forcedBundle.Redacted {
		t.Fatalf("expected scoped token to enforce redacted=true even when redact=0 is passed")
	}

	roForbidden := []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodPost, panelPath + "/api/core/spec/apply", map[string]any{"dry_run": true, "document": map[string]any{"schema_version": "core/v1"}}},
		{http.MethodPost, panelPath + "/api/core/proxy/build", map[string]any{"kernel": "xray", "protocol_id": "vless-reality"}},
		{http.MethodGet, panelPath + "/api/admin/tokens", nil},
		{http.MethodPost, panelPath + "/api/admin/tokens", map[string]any{"name": "x", "scope": "full"}},
		{http.MethodPost, panelPath + "/api/admin/rotate-api-key", map[string]any{}},
		{http.MethodPut, panelPath + "/api/core/instances/demo/mode", map[string]any{"mode": "unlocked"}},
		{http.MethodPut, panelPath + "/api/core/instances/demo/file", map[string]any{"content": "{}"}},
		{http.MethodGet, panelPath + "/api/admin/servers", nil},
		{http.MethodGet, panelPath + "/api/admin/backup/export", nil},
		{http.MethodGet, "/api/v1/admin/tokens", nil},
	}
	for _, tc := range roForbidden {
		r, b := doWithToken(roResp.Secret, tc.method, tc.path, tc.body)
		if r.StatusCode != http.StatusForbidden || !strings.Contains(string(b), "FORBIDDEN_SCOPE") {
			t.Fatalf("readonly expected 403 FORBIDDEN_SCOPE on %s %s, got %d body=%s", tc.method, tc.path, r.StatusCode, string(b))
		}
	}

	resp, raw = doWithToken(spResp.Secret, http.MethodPost, panelPath+"/api/core/spec/apply", map[string]any{
		"dry_run":  true,
		"document": spec.Export(st.cfg, st.store),
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("spec-only expected 200 on spec/apply dry_run, got %d body=%s", resp.StatusCode, string(raw))
	}

	spForbidden := []struct {
		method string
		path   string
		body   any
	}{
		{http.MethodGet, panelPath + "/api/admin/tokens", nil},
		{http.MethodPost, panelPath + "/api/admin/tokens", map[string]any{"name": "esc", "scope": "full"}},
		{http.MethodPost, panelPath + "/api/admin/rotate-api-key", map[string]any{}},
		{http.MethodPost, panelPath + "/api/admin/change-password", map[string]any{}},
		{http.MethodPut, panelPath + "/api/core/instances/demo/mode", map[string]any{"mode": "unlocked"}},
		{http.MethodPut, panelPath + "/api/core/instances/demo/file", map[string]any{"content": "{}"}},
		{http.MethodPut, panelPath + "/api/core/instances/demo/env", map[string]any{"env": map[string]string{}}},
		{http.MethodGet, panelPath + "/api/admin/servers", nil},
		{http.MethodGet, panelPath + "/api/admin/backup/export", nil},
		{http.MethodGet, panelPath + "/api/admin/rescue/paths", nil},
		{http.MethodGet, "/api/v1/admin/tokens", nil},
	}
	for _, tc := range spForbidden {
		r, b := doWithToken(spResp.Secret, tc.method, tc.path, tc.body)
		if r.StatusCode != http.StatusForbidden || !strings.Contains(string(b), "FORBIDDEN_SCOPE") {
			t.Fatalf("spec-only expected 403 FORBIDDEN_SCOPE on %s %s, got %d body=%s", tc.method, tc.path, r.StatusCode, string(b))
		}
	}

	resp, raw = doWithToken(rootKey, http.MethodDelete, panelPath+"/api/admin/tokens/"+roResp.Token.ID, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("revoke readonly token failed: %d body=%s", resp.StatusCode, string(raw))
	}
	resp, _ = doWithToken(roResp.Secret, http.MethodGet, panelPath+"/api/core/spec/export", nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("revoked token expected 401, got %d", resp.StatusCode)
	}

	ctx := context.Background()
	_, err := st.rec.BuildProxy(ctx, model.ProxyBuildRequest{
		Kernel:     "xray",
		ProtocolID: "vless-reality",
		NodeName:   "redact-xray",
		Domain:     "live-edge.internal.test",
		Port:       443,
		Params: map[string]any{
			"sni":  "live-edge.internal.test",
			"uuid": "11111111-2222-3333-4444-555555555555",
		},
	}, false)
	if err != nil {
		t.Fatalf("BuildProxy failed: %v", err)
	}
	_ = st.store.UpsertPortPolicy(model.PortPolicy{
		Port:     443,
		Protocol: "tcp",
		Mode:     model.PortModeMux,
		Rules: []model.PortRule{
			{ID: "r1", Name: "sni-rule", SNI: "live-edge.internal.test", TargetType: "upstream", Target: "127.0.0.1:10443", Enabled: true},
		},
	})

	resp, raw = doWithToken(rootKey, http.MethodGet, panelPath+"/api/core/ai/bundle?redact=1", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("ai bundle failed: %d body=%s", resp.StatusCode, string(raw))
	}
	bundleStr := string(raw)
	forbiddenLeaks := []string{
		"198.18.42.99",
		"live-edge.internal.test",
		"ctrl.internal.test",
		"/p-leaktest99",
		"/s-subleak88",
		"/p-master77",
		"11111111-2222-3333-4444-555555555555",
		rootKey,
		st.cfg.SubToken,
		st.cfg.PasswordHash,
	}
	for _, needle := range forbiddenLeaks {
		if needle != "" && strings.Contains(bundleStr, needle) {
			t.Fatalf("REDACTED AI BUNDLE LEAK DETECTED: found %q in output", needle)
		}
	}
	if !strings.Contains(bundleStr, "198.51.100.") || !strings.Contains(bundleStr, "site-1.example.com") {
		t.Fatalf("expected deterministic RFC 5737 / RFC 2606 aliases in redacted bundle: %s", bundleStr)
	}

	red := spec.NewRedactor()
	a1 := red.AliasIP("198.18.42.99")
	a2 := red.AliasIP("198.18.42.99")
	if a1 != "198.51.100.1" || a1 != a2 {
		t.Fatalf("expected deterministic IPv4 alias 198.51.100.1, got %q / %q", a1, a2)
	}
	h1 := red.AliasHost("alpha.internal.test")
	h2 := red.AliasHost("alpha.internal.test")
	if h1 != "site-1.example.com" || h1 != h2 {
		t.Fatalf("expected deterministic host alias site-1.example.com, got %q / %q", h1, h2)
	}

	guideRaw, err := os.ReadFile(filepath.Join("..", "AI_GUIDE.md"))
	if err != nil {
		t.Fatalf("AI_GUIDE.md missing: %v", err)
	}
	guideText := string(guideRaw)
	for _, req := range []string{"SCHEMA_OUT_OF_BOUNDS", "FORBIDDEN_SCOPE", "umbramux ai bundle --redact", "readonly", "spec-only"} {
		if !strings.Contains(guideText, req) {
			t.Fatalf("AI_GUIDE.md missing required topic %q", req)
		}
	}
}
