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

func TestExternalAuditAll11Fixes(t *testing.T) {
	master := newTestStack(t)
	child := newTestStack(t)
	masterTS := httptest.NewServer(master.srv.Handler())
	defer masterTS.Close()
	childTS := httptest.NewServer(child.srv.Handler())
	defer childTS.Close()

	mPanel := master.cfg.EffectivePanelPath()
	mKey := master.cfg.APIToken

	doReq := func(token, method, urlPath string, hdr map[string]string, body any) (*http.Response, []byte) {
		t.Helper()
		var rdr io.Reader
		if body != nil {
			b, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			rdr = bytes.NewReader(b)
		}
		req, err := http.NewRequest(method, masterTS.URL+urlPath, rdr)
		if err != nil {
			t.Fatal(err)
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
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

	resp, raw := doReq(mKey, http.MethodPost, mPanel+"/api/admin/servers", nil, map[string]any{
		"id":                    "peer-locked",
		"name":                  "Peer-Locked",
		"role":                  "child",
		"peer_id":               "peer-locked",
		"api_url":               childTS.URL,
		"api_token":             child.cfg.APIToken,
		"disclosure_level":      "none",
		"reverse_control_scope": "none",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create peer-locked failed: %d %s", resp.StatusCode, string(raw))
	}

	resp, raw = doReq(mKey, http.MethodPost, mPanel+"/api/admin/tokens", nil, map[string]any{
		"name":          "peer-bound-tok",
		"scope":         "full",
		"bound_peer_id": "peer-locked",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create bound token failed: %d %s", resp.StatusCode, string(raw))
	}
	var boundResp struct {
		Token  config.ScopedToken `json:"token"`
		Secret string             `json:"secret"`
	}
	if err := json.Unmarshal(raw, &boundResp); err != nil {
		t.Fatal(err)
	}
	if boundResp.Token.HashAlgo != "sha256-v2" || boundResp.Token.BoundPeerID != "peer-locked" {
		t.Fatalf("unexpected bound token metadata: %+v", boundResp.Token)
	}

	resp, raw = doReq(boundResp.Secret, http.MethodGet, mPanel+"/api/core/spec/export", nil, nil)
	if resp.StatusCode != http.StatusForbidden || !strings.Contains(string(raw), "REVERSE_CONTROL_FORBIDDEN") {
		t.Fatalf("#1 bound peer token MUST be blocked even without headers, got %d %s", resp.StatusCode, string(raw))
	}
	resp, raw = doReq(boundResp.Secret, http.MethodGet, mPanel+"/api/core/fleet/info", nil, nil)
	if resp.StatusCode != http.StatusForbidden || !strings.Contains(string(raw), "DISCLOSURE_FORBIDDEN") {
		t.Fatalf("#1 bound peer token fleet/info MUST enforce DISCLOSURE_FORBIDDEN without headers, got %d %s", resp.StatusCode, string(raw))
	}

	tokList := master.cfg.ListScopedTokens()
	if len(tokList) != 1 || tokList[0].LastUsedAt == nil {
		t.Fatalf("#4 expected LastUsedAt populated after bearer verification, got %+v", tokList)
	}

	capCfg := config.Default(t.TempDir())
	var firstID string
	for i := 0; i < 128; i++ {
		rec, _, err := capCfg.CreateScopedToken("bulk", config.TokenScopeReadOnly)
		if err != nil {
			t.Fatalf("#4 unexpected cap error at token %d: %v", i, err)
		}
		if i == 0 {
			firstID = rec.ID
		}
	}
	if _, _, err := capCfg.CreateScopedToken("overflow", config.TokenScopeReadOnly); err == nil {
		t.Fatalf("#4 expected 129th active token to fail")
	}
	if err := capCfg.RevokeScopedToken(firstID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := capCfg.CreateScopedToken("replacement", config.TokenScopeReadOnly); err != nil {
		t.Fatalf("#4 revoking a token must free a slot, got: %v", err)
	}

	resp, raw = doReq(mKey, http.MethodPost, mPanel+"/api/core/spec/apply", nil, map[string]any{
		"strict":   true,
		"dry_run":  true,
		"document": map[string]any{"schema_version": "core/v1", "unknown_root_field": 123},
	})
	if resp.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(string(raw), "SCHEMA_OUT_OF_BOUNDS") {
		t.Fatalf("#3 spec/apply strict must reject unknown fields with 422, got %d %s", resp.StatusCode, string(raw))
	}
	resp, raw = doReq(mKey, http.MethodPost, mPanel+"/api/admin/fleet/batch-apply", nil, map[string]any{
		"targets":  "local",
		"strict":   true,
		"dry_run":  true,
		"document": map[string]any{"schema_version": "core/v1", "unknown_batch_field": true},
	})
	if resp.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(string(raw), "SCHEMA_OUT_OF_BOUNDS") {
		t.Fatalf("#3 fleet/batch-apply strict must reject unknown fields with 422, got %d %s", resp.StatusCode, string(raw))
	}

	resp, raw = doReq(mKey, http.MethodPost, mPanel+"/api/core/console/exec", map[string]string{"X-Umbramux-Server": "peer-locked"}, map[string]any{
		"command": "status",
		"target":  "peer-locked",
	})
	if resp.StatusCode == http.StatusBadGateway && strings.Contains(string(raw), "PROXY_LOOP_PREVENTED") {
		t.Fatalf("#5 console/exec with X-Umbramux-Server must NOT trigger PROXY_LOOP_PREVENTED: %d %s", resp.StatusCode, string(raw))
	}
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"ok":true`) {
		t.Fatalf("#5 console/exec remote status failed: %d %s", resp.StatusCode, string(raw))
	}

	built, err := master.rec.BuildProxy(context.Background(), model.ProxyBuildRequest{
		Kernel:     "naiveproxy",
		ProtocolID: "naive-https",
		NodeName:   "force-drift-np",
		Domain:     "drift.example.com",
		Port:       443,
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	instID := built.Instances[0].ID
	_ = os.MkdirAll(master.orch.InstanceDir(instID), 0o755)
	_ = os.WriteFile(filepath.Join(master.orch.InstanceDir(instID), "Caddyfile"), []byte("base"), 0o644)
	resp, raw = doReq(mKey, http.MethodPut, mPanel+"/api/core/instances/"+instID+"/file?path=Caddyfile", nil, map[string]any{
		"content": "forced-native-override",
		"force":   true,
	})
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"managed_drift":true`) {
		t.Fatalf("#6 force WriteFile failed: %d %s", resp.StatusCode, string(raw))
	}
	afterInst, ok := master.store.GetInstance(instID)
	if !ok || !afterInst.ManagedDrift {
		t.Fatalf("#6 force WriteFile MUST persist ManagedDrift=true in store, got %+v", afterInst)
	}

	flakyNoRB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/core/spec/apply" {
			var b struct {
				DryRun bool `json:"dry_run"`
			}
			_ = json.NewDecoder(r.Body).Decode(&b)
			if b.DryRun {
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"applied":false,"dry_run":true}`)
				return
			}
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, `{"error":"boom"}`)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer flakyNoRB.Close()

	_, _ = doReq(mKey, http.MethodPost, mPanel+"/api/admin/servers", nil, map[string]any{
		"id": "flaky-2", "name": "Flaky-2", "role": "child", "api_url": flakyNoRB.URL, "api_token": "tok",
	})
	validDoc := spec.Export(master.cfg, master.store)
	resp, raw = doReq(mKey, http.MethodPost, mPanel+"/api/admin/fleet/batch-apply", nil, map[string]any{
		"targets":           "local,flaky-2",
		"document":          validDoc,
		"rollback_on_error": false,
		"reload":            false,
	})
	if resp.StatusCode != http.StatusConflict || !strings.Contains(string(raw), `"rolled_back":false`) || !strings.Contains(string(raw), "FLEET_PARTIAL_APPLY_FAILED") {
		t.Fatalf("#7 rollback_on_error=false must report rolled_back:false and FLEET_PARTIAL_APPLY_FAILED, got %d %s", resp.StatusCode, string(raw))
	}

	badRBCase := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/core/spec/apply" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"applied":true,"snapshot_id":"snap-remote-1"}`)
			return
		}
		if r.URL.Path == "/api/v1/core/spec/rollback" {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, `{"error":"rollback boom"}`)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer badRBCase.Close()
	_, _ = doReq(mKey, http.MethodPost, mPanel+"/api/admin/servers", nil, map[string]any{
		"id": "bad-rb", "name": "BadRB", "role": "child", "api_url": badRBCase.URL, "api_token": "tok",
	})
	resp, raw = doReq(mKey, http.MethodPost, mPanel+"/api/admin/fleet/batch-apply", nil, map[string]any{
		"targets":           "bad-rb,flaky-2",
		"document":          validDoc,
		"rollback_on_error": true,
		"reload":            false,
	})
	if resp.StatusCode != http.StatusConflict || !strings.Contains(string(raw), `"rolled_back":false`) || !strings.Contains(string(raw), "FLEET_PARTIAL_APPLY_ROLLBACK_INCOMPLETE") {
		t.Fatalf("#7 incomplete rollback must report rolled_back:false and FLEET_PARTIAL_APPLY_ROLLBACK_INCOMPLETE, got %d %s", resp.StatusCode, string(raw))
	}

	certPEM, keyPEM := generateTestSelfSignedPEM(t, "http-guard.example.com")
	if _, err := master.certs.UploadCustom("http-guard.example.com", certPEM, keyPEM); err != nil {
		t.Fatal(err)
	}
	_, _ = doReq(mKey, http.MethodPost, mPanel+"/api/admin/servers", nil, map[string]any{
		"id": "plain-http-peer", "name": "PlainHTTP", "role": "child", "api_url": "http://198.51.100.77:56034", "api_token": "tok",
	})
	resp, raw = doReq(mKey, http.MethodPost, mPanel+"/api/admin/fleet/certs/distribute", nil, map[string]any{
		"domain":  "http-guard.example.com",
		"targets": "plain-http-peer",
	})
	if resp.StatusCode != http.StatusBadGateway || !strings.Contains(string(raw), "refused to transmit TLS private key over plaintext HTTP") {
		t.Fatalf("#8 plaintext non-loopback HTTP cert push must be refused by default, got %d %s", resp.StatusCode, string(raw))
	}

	red := spec.NewRedactor()
	rootAlias := red.AliasHost("corp.test")
	subAlias := red.AliasHost("sub.corp.test")
	if rootAlias != "site-1.example.com" || subAlias != "site-2.example.com" {
		t.Fatalf("unexpected aliases: %s / %s", rootAlias, subAlias)
	}
	for i := 0; i < 20; i++ {
		got := red.ScrubText("visit sub.corp.test and corp.test")
		want := "visit site-2.example.com and site-1.example.com"
		if got != want {
			t.Fatalf("#9 non-deterministic domain scrub on iter %d: got %q want %q", i, got, want)
		}
	}

	for _, cmd := range []string{"proxy preview xray vless-reality --port", "proxy preview xray vless-reality --sni", "proxy kernels --edition"} {
		r, b := doReq(mKey, http.MethodPost, mPanel+"/api/core/console/exec", nil, map[string]any{"command": cmd})
		if r.StatusCode != http.StatusBadRequest || !strings.Contains(string(b), "INVALID_ARG") {
			t.Fatalf("#11 dangling flag %q must return 400 INVALID_ARG, got %d %s", cmd, r.StatusCode, string(b))
		}
	}
	resp, raw = doReq(mKey, http.MethodPost, mPanel+"/api/core/console/exec", nil, map[string]any{"command": "fleet sub raw tag:apac"})
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), mPanel+"/api/admin/fleet/sub/raw?targets=tag%3Aapac") {
		t.Fatalf("#11 fleet sub endpoint must include panelPath and query escape, got %d %s", resp.StatusCode, string(raw))
	}

	for i := 0; i < 20; i++ {
		r, _ := doReq("umx_ro_00000000deadbeefdeadbeefdeadbeefdeadbeef", http.MethodGet, "/api/v1/core/spec/export", nil, nil)
		if r.StatusCode != http.StatusUnauthorized {
			t.Fatalf("#2 expected 401 on invalid bearer attempt %d, got %d", i+1, r.StatusCode)
		}
	}
	resp, raw = doReq("umx_ro_00000000deadbeefdeadbeefdeadbeefdeadbeef", http.MethodGet, "/api/v1/core/spec/export", nil, nil)
	if resp.StatusCode != http.StatusTooManyRequests || !strings.Contains(string(raw), "API_RATE_LIMITED") {
		t.Fatalf("#2 expected 429 API_RATE_LIMITED after 20 failed bearer attempts, got %d %s", resp.StatusCode, string(raw))
	}
}
