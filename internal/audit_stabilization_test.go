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
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/spec"
	"github.com/umbramux/umbramux/umbramux-core/traffic"
)

func TestStage2AuditFixesAndHardening(t *testing.T) {
	master := newTestStack(t)
	child := newTestStack(t)
	masterTS := httptest.NewServer(master.srv.Handler())
	defer masterTS.Close()
	childTS := httptest.NewServer(child.srv.Handler())
	defer childTS.Close()

	mPanel := master.cfg.EffectivePanelPath()
	mKey := master.cfg.APIToken
	_, roTok, err := master.cfg.CreateScopedToken("audit-ro", config.TokenScopeReadOnly)
	if err != nil {
		t.Fatal(err)
	}
	_, spTok, err := master.cfg.CreateScopedToken("audit-sp", config.TokenScopeSpecOnly)
	if err != nil {
		t.Fatal(err)
	}

	doReq := func(token, method, path string, hdr map[string]string, body any) (*http.Response, []byte) {
		t.Helper()
		var rdr io.Reader
		if body != nil {
			b, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			rdr = bytes.NewReader(b)
		}
		req, err := http.NewRequest(method, masterTS.URL+mPanel+path, rdr)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return resp, raw
	}

	resp, raw := doReq(mKey, http.MethodPost, "/api/admin/servers", nil, map[string]any{
		"id":        "child-z",
		"name":      "Child-Z",
		"role":      "child",
		"tags":      []string{"zeta", "alpha"},
		"api_url":   childTS.URL,
		"api_token": child.cfg.APIToken,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register child failed: %d %s", resp.StatusCode, string(raw))
	}

	for _, tok := range []string{roTok, spTok} {
		r, b := doReq(tok, http.MethodGet, "/api/core/spec/export", map[string]string{"X-Umbramux-Server": "child-z"}, nil)
		if r.StatusCode != http.StatusForbidden || !strings.Contains(string(b), "FORBIDDEN_SCOPE") {
			t.Fatalf("scoped token MUST NOT forward via X-Umbramux-Server, got %d %s", r.StatusCode, string(b))
		}
	}

	resp, raw = doReq(roTok, http.MethodGet, "/api/core/fleet/info", nil, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"summary"`) || strings.Contains(string(raw), `"peers"`) {
		t.Fatalf("unidentified scoped token fleet/info must clamp to summary, got %d %s", resp.StatusCode, string(raw))
	}

	resp, raw = doReq(mKey, http.MethodGet, "/api/admin/servers/topology", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("topology failed: %d %s", resp.StatusCode, string(raw))
	}
	var topo struct {
		Tags []string `json:"tags"`
	}
	if err := json.Unmarshal(raw, &topo); err != nil {
		t.Fatal(err)
	}
	if !sort.StringsAreSorted(topo.Tags) || len(topo.Tags) != 2 || topo.Tags[0] != "alpha" {
		t.Fatalf("expected sorted topology tags [alpha zeta], got %v", topo.Tags)
	}

	resp, raw = doReq(roTok, http.MethodPost, "/api/core/console/exec", nil, map[string]any{
		"command": "proxy preview xray vless-reality --port abc",
	})
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(raw), "INVALID_ARG") {
		t.Fatalf("expected 400 INVALID_ARG for non-numeric --port, got %d %s", resp.StatusCode, string(raw))
	}

	ctx := context.Background()
	built, err := master.rec.BuildProxy(ctx, model.ProxyBuildRequest{
		Kernel:     "naiveproxy",
		ProtocolID: "naive-https",
		NodeName:   "snap-order-np",
		Domain:     "snap.example.com",
		Port:       443,
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	instID := built.Instances[0].ID
	if err := os.MkdirAll(master.orch.InstanceDir(instID), 0o755); err != nil {
		t.Fatal(err)
	}
	cfgFile := filepath.Join(master.orch.InstanceDir(instID), "Caddyfile")
	if err := os.WriteFile(cfgFile, []byte("old-v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := master.esc.CreateSnapshot(instID, "older-snap"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgFile, []byte("new-v2"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := master.esc.CreateSnapshot(instID, "newer-snap"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgFile, []byte("drifted-v3"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _ = master.esc.SetMode(instID, model.ModeUnlocked)
	_, restoredSnap, err := master.esc.RestoreManaged(instID, "")
	if err != nil {
		t.Fatal(err)
	}
	if restoredSnap.Note != "newer-snap" {
		t.Fatalf("expected RestoreManaged to pick newest snapshot 'newer-snap', got %q", restoredSnap.Note)
	}
	gotContent, _ := os.ReadFile(cfgFile)
	if string(gotContent) != "new-v2" {
		t.Fatalf("expected restored content 'new-v2', got %q", string(gotContent))
	}

	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = master.rec.ProxyBuilderCatalogForEdition("full")
			_, _ = master.rec.PreviewProxyBuild(model.ProxyBuildRequest{
				Kernel:     "xray",
				ProtocolID: "vless-reality",
				Domain:     "198.51.100.10",
				Port:       443,
			})
		}()
	}
	wg.Wait()

	sameTime := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	repo := traffic.NewStoreIdentityRepository(master.store)
	master.traffic.SetRepository(repo)
	for _, id := range []string{"id-b", "id-a", "id-c"} {
		_, err := repo.Upsert(model.Identity{
			ID:         id,
			InstanceID: instID,
			Name:       "SameName",
			Email:      id + "@example.com",
			Protocol:   "vless",
			Enabled:    true,
			CreatedAt:  sameTime,
			UpdatedAt:  sameTime,
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	pageDesc := repo.Query(traffic.IdentityQuery{SortBy: "name", SortDesc: true})
	if len(pageDesc.Items) != 3 || pageDesc.Items[0].ID != "id-a" || pageDesc.Items[1].ID != "id-b" || pageDesc.Items[2].ID != "id-c" {
		t.Fatalf("expected deterministic tie-breaker [id-a id-b id-c] on equal SortDesc, got %+v", pageDesc.Items)
	}

	past := time.Now().UTC().Add(-2 * time.Hour)
	expIdent, err := master.traffic.CreateIdentity(ctx, traffic.CreateIdentityRequest{
		InstanceID: instID,
		Name:       "exp-user",
		ExpiryAt:   &past,
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = master.store.UpsertIdentity(model.Identity{
		ID: expIdent.ID, InstanceID: instID, Name: "exp-user", Email: expIdent.Email,
		Protocol: expIdent.Protocol, Credential: expIdent.Credential,
		Enabled: true, Expired: false, ExpiryAt: &past, ExceedAction: "disable", Revision: expIdent.Revision,
		CreatedAt: sameTime, UpdatedAt: sameTime,
	})
	beforeRev := repo.Stats().MaxRevision
	_ = master.traffic.PollTraffic(ctx)
	feed := master.traffic.DeltaChangesSince(beforeRev, 10)
	foundExp := false
	for _, it := range feed.Items {
		if it.ID == expIdent.ID && !it.Enabled && it.Expired {
			foundExp = true
		}
	}
	if !foundExp {
		t.Fatalf("expected PollTraffic expiry disable to increment Revision and appear in delta feed (before=%d, feed=%+v)", beforeRev, feed)
	}

	_ = master.cfg.Update(func(c *config.Config) error {
		c.ProbeAPIKeys = map[string]string{"globalping": "secret-probe-token-999"}
		return nil
	})
	if inst, ok := master.store.GetInstance(instID); ok {
		inst.FallbackTarget = "https://FallBack.Internal.Test:8443/p-hid99"
		inst.ProxyConfig = &model.ProxyBuildRequest{
			Kernel:     "naiveproxy",
			ProtocolID: "naive-https",
			Domain:     "fallback.internal.test",
			Port:       443,
			Params: map[string]any{
				"nested": map[string]any{"host": "nested.internal.test", "probe_key": "secret-probe-token-999"},
			},
		}
		_ = master.store.UpsertInstance(inst)
	}
	bundle := spec.BuildAIBundle(master.cfg, master.store, master.portMgr, nil, true)
	bundleJSON, _ := json.Marshal(bundle)
	bs := string(bundleJSON)
	for _, leak := range []string{"secret-probe-token-999", "fallback.internal.test", "FallBack.Internal.Test", "nested.internal.test", "/p-hid99"} {
		if strings.Contains(bs, leak) {
			t.Fatalf("ai bundle leaked %q: %s", leak, bs)
		}
	}
	if !strings.Contains(spec.AIGuideText, "SHELL_SYNTAX_FORBIDDEN") || !strings.Contains(spec.AIGuideText, "umbramux mcp") {
		t.Fatalf("spec.AIGuideText drifted from AI_GUIDE.md")
	}

	diagJS, err := os.ReadFile(filepath.Join("..", "webui", "assets", "tab-diagnostics.js"))
	if err != nil {
		t.Fatal(err)
	}
	ds := string(diagJS)
	if strings.Contains(ds, "{ wide: true }") || strings.Contains(ds, "t.prefix") {
		t.Fatalf("tab-diagnostics.js still contains modal signature or t.prefix bug")
	}
	if !strings.Contains(ds, "t.mask") {
		t.Fatalf("tab-diagnostics.js must display t.mask for scoped tokens")
	}
}
