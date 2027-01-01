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

	"github.com/umbramux/umbramux/cli"
	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/monitor"
	"github.com/umbramux/umbramux/umbramux-core/spec"
)

func TestSharedCommandConsoleAndNativeStdioMCP(t *testing.T) {
	master := newTestStack(t)
	child := newTestStack(t)
	masterTS := httptest.NewServer(master.srv.Handler())
	defer masterTS.Close()
	childTS := httptest.NewServer(child.srv.Handler())
	defer childTS.Close()

	mPanel := master.cfg.EffectivePanelPath()
	mKey := master.cfg.APIToken
	_, roTok, err := master.cfg.CreateScopedToken("console-ro", config.TokenScopeReadOnly)
	if err != nil {
		t.Fatal(err)
	}
	_, spTok, err := master.cfg.CreateScopedToken("console-sp", config.TokenScopeSpecOnly)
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
		req, err := http.NewRequest(method, masterTS.URL+mPanel+path, rdr)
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
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"ports debug"`) {
		t.Fatalf("console commands catalog failed: %d %s", resp.StatusCode, string(raw))
	}

	shellAttempts := []string{
		"bash -c whoami",
		"docker ps",
		"status; rm -rf /",
		"status | cat /etc/passwd",
		"status && id",
		"/bin/sh",
		"ssh root@198.51.100.1",
		"curl https://example.com",
	}
	for _, cmd := range shellAttempts {
		r, b := doReq(mKey, http.MethodPost, "/api/core/console/exec", map[string]any{"command": cmd})
		if r.StatusCode != http.StatusBadRequest || !strings.Contains(string(b), "SHELL_SYNTAX_FORBIDDEN") {
			t.Fatalf("expected 400 SHELL_SYNTAX_FORBIDDEN for %q, got %d %s", cmd, r.StatusCode, string(b))
		}
	}

	for _, cmd := range []string{"status", "ports debug", "proxy kernels", "proxy preview xray vless-reality --port 443", "config export", "ai bundle --redact"} {
		r, b := doReq(roTok, http.MethodPost, "/api/core/console/exec", map[string]any{"command": cmd})
		if r.StatusCode != http.StatusOK || !strings.Contains(string(b), `"ok":true`) {
			t.Fatalf("readonly console command %q failed: %d %s", cmd, r.StatusCode, string(b))
		}
	}

	validDoc := spec.Export(master.cfg, master.store)
	resp, raw = doReq(roTok, http.MethodPost, "/api/core/console/exec", map[string]any{
		"command":       "config apply",
		"payload":       validDoc,
		"confirm_write": true,
	})
	if resp.StatusCode != http.StatusForbidden || !strings.Contains(string(raw), "FORBIDDEN_SCOPE") {
		t.Fatalf("readonly expected 403 FORBIDDEN_SCOPE on config apply, got %d %s", resp.StatusCode, string(raw))
	}

	resp, raw = doReq(spTok, http.MethodPost, "/api/core/console/exec", map[string]any{
		"command": "fleet topology",
	})
	if resp.StatusCode != http.StatusForbidden || !strings.Contains(string(raw), "FORBIDDEN_SCOPE") {
		t.Fatalf("spec-only expected 403 FORBIDDEN_SCOPE on fleet topology, got %d %s", resp.StatusCode, string(raw))
	}

	resp, raw = doReq(spTok, http.MethodPost, "/api/core/console/exec", map[string]any{
		"command": "config apply",
		"payload": map[string]any{"schema_version": "core/v1", "rogue_field": true},
	})
	if resp.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(string(raw), "SCHEMA_OUT_OF_BOUNDS") {
		t.Fatalf("expected 422 SCHEMA_OUT_OF_BOUNDS on out-of-bounds spec, got %d %s", resp.StatusCode, string(raw))
	}

	resp, raw = doReq(spTok, http.MethodPost, "/api/core/console/exec", map[string]any{
		"command": "config apply",
		"payload": validDoc,
	})
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"requires_confirmation":true`) {
		t.Fatalf("expected write confirmation prompt, got %d %s", resp.StatusCode, string(raw))
	}

	resp, raw = doReq(mKey, http.MethodPost, "/api/admin/servers", map[string]any{
		"id":        "child-c1",
		"name":      "Console-Child",
		"role":      "child",
		"tags":      []string{"edge"},
		"api_url":   childTS.URL,
		"api_token": child.cfg.APIToken,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register child failed: %d %s", resp.StatusCode, string(raw))
	}
	resp, raw = doReq(mKey, http.MethodPost, "/api/core/console/exec", map[string]any{
		"command": "status",
		"target":  "all",
	})
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"child-c1"`) || !strings.Contains(string(raw), `"ok":true`) {
		t.Fatalf("expected multi-host fan-out console status, got %d %s", resp.StatusCode, string(raw))
	}

	cliApp := &cli.App{
		Cfg:     master.cfg,
		Store:   master.store,
		Reg:     master.reg,
		Orch:    master.orch,
		Escape:  master.esc,
		Recipes: master.rec,
		Monitor: monitor.NewCollector(master.orch),
		Certs:   master.certs,
		Ingress: master.ingress,
		PortMgr: master.portMgr,
		Runtime: master.runtime,
		Traffic: master.traffic,
	}

	mcpInput := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"umbramux_status","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"umbramux_ai_bundle","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"umbramux_proxy_preview","arguments":{"kernel":"naiveproxy","protocol_id":"naive-https","domain":"198.51.100.20","port":443}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"umbramux_spec_validate","arguments":{"spec":{"schema_version":"core/v1","illegal_native_override":true},"strict":true}}}`,
	}, "\n") + "\n"

	var mcpOut bytes.Buffer
	if err := cli.RunMCPStdio(context.Background(), cliApp, strings.NewReader(mcpInput), &mcpOut, config.TokenScopeSpecOnly); err != nil {
		t.Fatalf("RunMCPStdio error: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(mcpOut.String()), "\n")
	if len(lines) != 6 {
		t.Fatalf("expected 6 JSON-RPC responses (notification skipped), got %d:\n%s", len(lines), mcpOut.String())
	}
	if !strings.Contains(lines[0], `"protocolVersion":"2024-11-05"`) || !strings.Contains(lines[0], `"umbramux"`) {
		t.Fatalf("unexpected initialize response: %s", lines[0])
	}
	for _, toolName := range []string{"umbramux_status", "umbramux_ports_debug", "umbramux_ai_bundle", "umbramux_spec_export", "umbramux_proxy_preview", "umbramux_spec_validate", "umbramux_spec_diff", "umbramux_spec_apply"} {
		if !strings.Contains(lines[1], toolName) {
			t.Fatalf("tools/list missing %q: %s", toolName, lines[1])
		}
	}
	if !strings.Contains(lines[2], `"isError":false`) {
		t.Fatalf("umbramux_status call failed: %s", lines[2])
	}
	if !strings.Contains(lines[3], `\"redacted\":true`) || strings.Contains(lines[3], mKey) {
		t.Fatalf("umbramux_ai_bundle must be redacted with zero RootKey leak: %s", lines[3])
	}
	if !strings.Contains(lines[4], `"isError":false`) || !strings.Contains(lines[4], `forward_proxy`) {
		t.Fatalf("umbramux_proxy_preview naiveproxy failed: %s", lines[4])
	}
	if !strings.Contains(lines[5], `"isError":true`) || !strings.Contains(lines[5], `SCHEMA_OUT_OF_BOUNDS`) {
		t.Fatalf("expected SCHEMA_OUT_OF_BOUNDS on strict MCP spec validate: %s", lines[5])
	}

	var roOut bytes.Buffer
	roReq := `{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"umbramux_spec_apply","arguments":{"spec":{"schema_version":"core/v1"},"dry_run":false}}}` + "\n"
	if err := cli.RunMCPStdio(context.Background(), cliApp, strings.NewReader(roReq), &roOut, config.TokenScopeReadOnly); err != nil {
		t.Fatalf("readonly MCP run failed: %v", err)
	}
	if !strings.Contains(roOut.String(), `"isError":true`) || !strings.Contains(roOut.String(), "FORBIDDEN_SCOPE") {
		t.Fatalf("expected readonly MCP write rejected with FORBIDDEN_SCOPE: %s", roOut.String())
	}
}
