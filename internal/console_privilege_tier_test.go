package internal_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/model"
)

func TestConsolePrivilegeTierAndAntiEscalation(t *testing.T) {
	st := newTestStack(t)
	ts := httptest.NewServer(st.srv.Handler())
	defer ts.Close()

	panel := st.cfg.EffectivePanelPath()
	rootKey := st.cfg.APIToken
	_, roTok, err := st.cfg.CreateScopedToken("t093-ro", config.TokenScopeReadOnly)
	if err != nil {
		t.Fatal(err)
	}
	_, spTok, err := st.cfg.CreateScopedToken("t093-sp", config.TokenScopeSpecOnly)
	if err != nil {
		t.Fatal(err)
	}

	doReq := func(token, method, path string, body any) (*http.Response, []byte) {
		t.Helper()
		var rdr io.Reader
		if body != nil {
			b, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			rdr = bytes.NewReader(b)
		}
		req, err := http.NewRequest(method, ts.URL+panel+path, rdr)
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

	resp, raw := doReq(roTok, http.MethodGet, "/api/core/console/commands", nil)
	if resp.StatusCode != http.StatusOK ||
		!strings.Contains(string(raw), `"privilege_tier":"standard"`) ||
		!strings.Contains(string(raw), `"container exec"`) ||
		!strings.Contains(string(raw), `"host exec"`) {
		t.Fatalf("expected commands catalog with privilege_tier=standard, got %d %s", resp.StatusCode, string(raw))
	}

	for _, cmd := range []string{"hardware", "tier", "modules ls", "webstacks ls", "container sandboxes"} {
		r, b := doReq(roTok, http.MethodPost, "/api/core/console/exec", map[string]any{"command": cmd})
		if r.StatusCode != http.StatusOK || !strings.Contains(string(b), `"ok":true`) {
			t.Fatalf("expected expanded read command %q to succeed, got %d %s", cmd, r.StatusCode, string(b))
		}
	}

	for _, attempt := range []string{"tier set host_root", "tier unlock container_exec", "console tier set host_root"} {
		r, b := doReq(rootKey, http.MethodPost, "/api/core/console/exec", map[string]any{"command": attempt})
		if r.StatusCode != http.StatusForbidden || !strings.Contains(string(b), "CONSOLE_TIER_CLI_ONLY") {
			t.Fatalf("expected 403 CONSOLE_TIER_CLI_ONLY for %q, got %d %s", attempt, r.StatusCode, string(b))
		}
	}

	r, b := doReq(rootKey, http.MethodPost, "/api/core/console/exec", map[string]any{"command": "container exec demo -- uname -a", "confirm_write": true})
	if r.StatusCode != http.StatusForbidden || !strings.Contains(string(b), "CONSOLE_TIER_LOCKED") || !strings.Contains(string(b), "container_exec") {
		t.Fatalf("expected 403 CONSOLE_TIER_LOCKED for Tier 2 at default tier, got %d %s", r.StatusCode, string(b))
	}

	r, b = doReq(rootKey, http.MethodPost, "/api/core/console/exec", map[string]any{"command": "host exec -- echo blocked", "confirm_write": true})
	if r.StatusCode != http.StatusForbidden || !strings.Contains(string(b), "CONSOLE_TIER_LOCKED") || !strings.Contains(string(b), "host_root") {
		t.Fatalf("expected 403 CONSOLE_TIER_LOCKED for Tier 3 at default tier, got %d %s", r.StatusCode, string(b))
	}

	if err := st.cfg.Update(func(c *config.Config) error {
		c.ConsolePrivilegeTier = config.ConsoleTierReadOnly
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	r, b = doReq(rootKey, http.MethodPost, "/api/core/console/exec", map[string]any{"command": "container restart demo", "confirm_write": true})
	if r.StatusCode != http.StatusForbidden || !strings.Contains(string(b), "CONSOLE_TIER_LOCKED") {
		t.Fatalf("expected Tier 0 readonly to lock Tier 1 container writes, got %d %s", r.StatusCode, string(b))
	}

	if err := st.cfg.Update(func(c *config.Config) error {
		c.ConsolePrivilegeTier = config.ConsoleTierHostRoot
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	for _, tok := range []string{roTok, spTok} {
		r, b = doReq(tok, http.MethodPost, "/api/core/console/exec", map[string]any{"command": "host exec -- echo pwn", "confirm_write": true})
		if r.StatusCode != http.StatusForbidden || !strings.Contains(string(b), "FORBIDDEN_SCOPE") {
			t.Fatalf("scoped token must never execute host exec even when Tier 3 unlocked: got %d %s", r.StatusCode, string(b))
		}
		r, b = doReq(tok, http.MethodPost, "/api/core/console/exec", map[string]any{"command": "container exec demo -- id", "confirm_write": true})
		if r.StatusCode != http.StatusForbidden || !strings.Contains(string(b), "FORBIDDEN_SCOPE") {
			t.Fatalf("scoped token must never execute container exec even when Tier 3 unlocked: got %d %s", r.StatusCode, string(b))
		}
	}

	r, b = doReq(rootKey, http.MethodPost, "/api/core/console/exec", map[string]any{"command": "host exec -- echo umbramux-tier3-ok"})
	if r.StatusCode != http.StatusOK || !strings.Contains(string(b), `"requires_confirmation":true`) {
		t.Fatalf("expected Tier 3 host exec to require confirmation first, got %d %s", r.StatusCode, string(b))
	}

	r, b = doReq(rootKey, http.MethodPost, "/api/core/console/exec", map[string]any{"command": "host exec -- echo umbramux-tier3-ok", "confirm_write": true})
	if r.StatusCode != http.StatusOK || !strings.Contains(string(b), `"ok":true`) || !strings.Contains(string(b), "umbramux-tier3-ok") {
		t.Fatalf("expected confirmed Tier 3 host exec to succeed, got %d %s", r.StatusCode, string(b))
	}
}

func TestAIKickoffThreeLevelRedactionAndManual(t *testing.T) {
	st := newTestStack(t)
	if err := st.store.UpsertNode(model.ProxyNode{
		ID:         "node-vless-1",
		InstanceID: "inst-xray-1",
		Tag:        "tokyo-reality",
		Protocol:   "vless",
		Address:    "203.0.113.88",
		Port:       443,
		UUID:       "11111111-2222-3333-4444-555555555555",
		Password:   "super-secret-pass",
		Security:   "reality",
		SNI:        "example.org",
		PublicKey:  "pub-key-xyz",
		ShortID:    "abcd1234",
	}); err != nil {
		t.Fatal(err)
	}

	ts := httptest.NewServer(st.srv.Handler())
	defer ts.Close()

	panel := st.cfg.EffectivePanelPath()
	rootKey := st.cfg.APIToken
	_, roTok, err := st.cfg.CreateScopedToken("t093-kick-ro", config.TokenScopeReadOnly)
	if err != nil {
		t.Fatal(err)
	}
	_, spTok, err := st.cfg.CreateScopedToken("t093-kick-sp", config.TokenScopeSpecOnly)
	if err != nil {
		t.Fatal(err)
	}

	getKickoff := func(token, query string) (int, map[string]any, string) {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, ts.URL+panel+"/api/core/ai/kickoff"+query, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		return resp.StatusCode, m, string(raw)
	}

	code, mFull, rawFull := getKickoff(roTok, "?redaction=full&locale=zh-TW&target=local&tab=proxy")
	if code != http.StatusOK {
		t.Fatalf("expected readonly token to fetch full-redacted kickoff, got %d %s", code, rawFull)
	}
	promptFull, _ := mFull["prompt"].(string)
	if len(promptFull) < 10000 {
		t.Fatalf("expected comprehensive kickoff prompt >= 10000 chars, got %d", len(promptFull))
	}
	for _, must := range []string{
		config.RepoURL(config.EffectiveDefaultRepoSlug()),
		"zh-TW",
		"Live Block A",
		"Live Block B",
		"vless",
		"<REDACTED_IP_OR_HOST>",
		"<REDACTED_UUID>",
		"<REDACTED_PASSWORD>",
		"container exec",
		"host exec",
	} {
		if !strings.Contains(promptFull, must) {
			t.Fatalf("full-redacted kickoff prompt missing %q", must)
		}
	}
	for _, forbid := range []string{"203.0.113.88", "11111111-2222-3333-4444-555555555555", "super-secret-pass", "pub-key-xyz", "admin_account"} {
		if strings.Contains(promptFull, forbid) {
			t.Fatalf("full-redacted kickoff prompt leaked %q", forbid)
		}
	}

	for _, tok := range []string{roTok, spTok} {
		for _, lvl := range []string{"partial", "none"} {
			c, _, body := getKickoff(tok, "?redaction="+lvl)
			if c != http.StatusForbidden || !strings.Contains(body, "FORBIDDEN_SCOPE") {
				t.Fatalf("scoped token must be forbidden for redaction=%s, got %d %s", lvl, c, body)
			}
		}
	}

	code, mPart, rawPart := getKickoff(rootKey, "?redaction=partial&locale=en-US")
	if code != http.StatusOK {
		t.Fatalf("expected root key partial kickoff 200, got %d %s", code, rawPart)
	}
	promptPart, _ := mPart["prompt"].(string)
	if !strings.Contains(promptPart, "203.0.113.88") || !strings.Contains(promptPart, "example.org") {
		t.Fatalf("partial kickoff must preserve node IP and SNI")
	}
	for _, forbid := range []string{"11111111-2222-3333-4444-555555555555", "super-secret-pass", "pub-key-xyz", "admin_account"} {
		if strings.Contains(promptPart, forbid) {
			t.Fatalf("partial kickoff leaked secret %q", forbid)
		}
	}

	code, mNone, rawNone := getKickoff(rootKey, "?redaction=none&locale=en-US")
	if code != http.StatusOK {
		t.Fatalf("expected root key unredacted kickoff 200, got %d %s", code, rawNone)
	}
	promptNone, _ := mNone["prompt"].(string)
	for _, must := range []string{"203.0.113.88", "11111111-2222-3333-4444-555555555555", "super-secret-pass", "pub-key-xyz", "admin_account", st.cfg.Username} {
		if !strings.Contains(promptNone, must) {
			t.Fatalf("unredacted kickoff missing %q", must)
		}
	}

	execCmd := func(token, cmd, redLvl string) (int, map[string]any, string) {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"command": cmd, "redaction_level": redLvl})
		req, err := http.NewRequest(http.MethodPost, ts.URL+panel+"/api/core/console/exec", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		return resp.StatusCode, m, string(raw)
	}

	c1, m1, raw1 := execCmd(rootKey, "nodes ls", "full")
	if c1 != http.StatusOK || m1["redaction_applied"] != true || !strings.Contains(raw1, "[Redaction: Level 1 (full)]") || strings.Contains(raw1, "203.0.113.88") || strings.Contains(raw1, "super-secret-pass") {
		t.Fatalf("nodes ls (full) must redact IP & secrets with footer notice, got %d %s", c1, raw1)
	}
	c2, m2, raw2 := execCmd(rootKey, "nodes ls", "partial")
	if c2 != http.StatusOK || m2["redaction_applied"] != true || !strings.Contains(raw2, "[Redaction: Level 2 (partial)]") || !strings.Contains(raw2, "203.0.113.88") || strings.Contains(raw2, "super-secret-pass") {
		t.Fatalf("nodes ls (partial) must keep IP, redact secrets, and include footer notice, got %d %s", c2, raw2)
	}
	c3, m3, raw3 := execCmd(rootKey, "nodes ls", "none")
	if c3 != http.StatusOK || m3["redaction_applied"] == true || !strings.Contains(raw3, "[Redaction: Level 3 (none)]") || !strings.Contains(raw3, "203.0.113.88") || !strings.Contains(raw3, "super-secret-pass") {
		t.Fatalf("nodes ls (none) must expose raw config with Level 3 notice, got %d %s", c3, raw3)
	}
	cRO, mRO, rawRO := execCmd(roTok, "nodes ls", "none")
	if cRO != http.StatusOK || mRO["redaction_level"] != "full" || strings.Contains(rawRO, "203.0.113.88") {
		t.Fatalf("readonly token requesting nodes ls with redaction=none must be clamped to full, got %d %s", cRO, rawRO)
	}
	cCfg, mCfg, rawCfg := execCmd(rootKey, "config export", "partial")
	if cCfg != http.StatusOK || mCfg["redaction_applied"] != true || !strings.Contains(rawCfg, "[Redaction: Level 2 (partial)]") || !strings.Contains(rawCfg, "/p-\\u003cREDACTED\\u003e") {
		t.Fatalf("config export (partial) must mask panel path and annotate redaction level, got %d %s", cCfg, rawCfg)
	}
}

func TestRepoSlugInjectionPropagation(t *testing.T) {
	orig := config.DefaultRepoSlug
	config.DefaultRepoSlug = "example-org/Umbramux"
	defer func() { config.DefaultRepoSlug = orig }()

	if got := config.EffectiveDefaultRepoSlug(); got != "example-org/Umbramux" {
		t.Fatalf("EffectiveDefaultRepoSlug = %q, want example-org/Umbramux", got)
	}
	wantURL := config.RepoURL("example-org/Umbramux")

	st := newTestStack(t)
	if st.cfg.RepoSlug != "example-org/Umbramux" {
		t.Fatalf("stack RepoSlug = %q, want example-org/Umbramux", st.cfg.RepoSlug)
	}
	ts := httptest.NewServer(st.srv.Handler())
	defer ts.Close()
	panel := st.cfg.EffectivePanelPath()
	rootKey := st.cfg.APIToken

	getJSON := func(path string) map[string]any {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, ts.URL+panel+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+rootKey)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s status = %d body=%s", path, resp.StatusCode, string(raw))
		}
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}

	lang := getJSON("/api/admin/languages")
	if lang["repo_slug"] != "example-org/Umbramux" || lang["repo_url"] != wantURL {
		t.Fatalf("/api/admin/languages repo mismatch: %v %v", lang["repo_slug"], lang["repo_url"])
	}
	pcfg := getJSON("/api/admin/panel-config")
	if pcfg["repo_slug"] != "example-org/Umbramux" || pcfg["repo_url"] != wantURL {
		t.Fatalf("/api/admin/panel-config repo mismatch: %v %v", pcfg["repo_slug"], pcfg["repo_url"])
	}
	kick := getJSON("/api/core/ai/kickoff?redaction=full")
	prompt, _ := kick["prompt"].(string)
	if !strings.Contains(prompt, wantURL) {
		t.Fatalf("kickoff prompt missing injected repo URL %q", wantURL)
	}

	t.Setenv("UMBRAMUX_REPO", "example-org/Umbramux-env")
	envCfg, err := config.Load(t.TempDir() + "/env-config.json")
	if err != nil {
		t.Fatal(err)
	}
	if envCfg.RepoSlug != "example-org/Umbramux-env" {
		t.Fatalf("UMBRAMUX_REPO override = %q, want example-org/Umbramux-env", envCfg.RepoSlug)
	}
}
