package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/escapehatch"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/spec"
)

type mcpRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type mcpResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *mcpError       `json:"error,omitempty"`
}

type mcpError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type mcpToolDef struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

func runMCPCmd(app *App, args []string) {
	fs := flag.NewFlagSet("mcp", flag.ExitOnError)
	scope := fs.String("scope", config.TokenScopeSpecOnly, "MCP permission scope (readonly|spec-only|full)")
	_ = fs.Parse(args)
	normScope, ok := config.NormalizeTokenScope(*scope)
	if !ok {
		fmt.Fprintf(os.Stderr, "invalid --scope %q (use readonly|spec-only|full)\n", *scope)
		os.Exit(1)
	}
	if err := RunMCPStdio(context.Background(), app, os.Stdin, os.Stdout, normScope); err != nil {
		fmt.Fprintf(os.Stderr, "mcp error: %v\n", err)
		os.Exit(1)
	}
}

func mcpToolDefinitions() []mcpToolDef {
	return []mcpToolDef{
		{
			Name:        "umbramux_status",
			Description: "[READ] Collect host status, component version, proxy/runtime editions, and workload counts.",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			Name:        "umbramux_ports_debug",
			Description: "[READ] Inspect host L4 port policies, takeover modes, domain locks, and port conflict reports.",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			Name:        "umbramux_ai_bundle",
			Description: "[READ] Generate a deterministically redacted AI diagnostic bundle (RFC 5737/2606 aliases, zero secrets).",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			Name:        "umbramux_spec_export",
			Description: "[READ] Export the current zero-secret core/v1 declarative specification.",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		},
		{
			Name:        "umbramux_proxy_preview",
			Description: "[DRY-RUN] Preview schema-validated proxy configuration across all 13 kernels without writing disk.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"kernel":      map[string]any{"type": "string", "description": "e.g. xray, sing-box, hysteria2, wireguard, naiveproxy"},
					"protocol_id": map[string]any{"type": "string", "description": "e.g. vless-reality, naive-https, hy2-udp"},
					"domain":      map[string]any{"type": "string", "description": "Domain or RFC 5737 IP"},
					"port":        map[string]any{"type": "integer", "description": "Listening port (1-65535)"},
					"params":      map[string]any{"type": "object", "description": "Optional adapter-specific protocol params"},
				},
				"required": []string{"kernel", "protocol_id"},
			},
		},
		{
			Name:        "umbramux_spec_validate",
			Description: "[DRY-RUN] Strictly validate a core/v1 JSON spec against schema and ProxyKernelAdapter rules (rejects SCHEMA_OUT_OF_BOUNDS).",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"spec":   map[string]any{"type": "object", "description": "core/v1 declarative document"},
					"strict": map[string]any{"type": "boolean", "description": "Strict unknown-field rejection (default true)"},
				},
				"required": []string{"spec"},
			},
		},
		{
			Name:        "umbramux_spec_diff",
			Description: "[DRY-RUN] Compute structural diff between a candidate core/v1 spec and live host state.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"spec": map[string]any{"type": "object", "description": "core/v1 declarative document"},
				},
				"required": []string{"spec"},
			},
		},
		{
			Name:        "umbramux_spec_apply",
			Description: "[WRITE] Validate, snapshot, and apply a core/v1 declarative spec (defaults to dry_run=true; enforces SCHEMA_OUT_OF_BOUNDS and active MCP scope).",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"spec":    map[string]any{"type": "object", "description": "core/v1 declarative document"},
					"dry_run": map[string]any{"type": "boolean", "description": "Dry run without mutating disk (default true)"},
					"note":    map[string]any{"type": "string", "description": "Optional snapshot note"},
				},
				"required": []string{"spec"},
			},
		},
	}
}

func RunMCPStdio(ctx context.Context, app *App, r io.Reader, w io.Writer, scope string) error {
	if scope == "" {
		scope = config.TokenScopeSpecOnly
	}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	enc := json.NewEncoder(w)

	for sc.Scan() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var req mcpRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			_ = enc.Encode(mcpResponse{
				JSONRPC: "2.0",
				Error:   &mcpError{Code: -32700, Message: "parse error: " + err.Error()},
			})
			continue
		}
		isNotification := len(req.ID) == 0 || string(req.ID) == "null"
		resp := handleMCPRequest(ctx, app, req, scope)
		if isNotification {
			continue
		}
		resp.JSONRPC = "2.0"
		resp.ID = req.ID
		if err := enc.Encode(resp); err != nil {
			return err
		}
	}
	return sc.Err()
}

func mcpToolResult(payload any, isError bool) map[string]any {
	raw, _ := json.Marshal(payload)
	return map[string]any{
		"content": []map[string]any{
			{"type": "text", "text": string(raw)},
		},
		"isError": isError,
	}
}

func handleMCPRequest(ctx context.Context, app *App, req mcpRequest, scope string) mcpResponse {
	switch req.Method {
	case "initialize":
		return mcpResponse{
			Result: map[string]any{
				"protocolVersion": "2024-11-05",
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"serverInfo": map[string]any{
					"name":    "umbramux",
					"version": config.Version,
				},
			},
		}
	case "notifications/initialized":
		return mcpResponse{Result: map[string]any{}}
	case "ping":
		return mcpResponse{Result: map[string]any{}}
	case "tools/list":
		return mcpResponse{Result: map[string]any{"tools": mcpToolDefinitions()}}
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return mcpResponse{Error: &mcpError{Code: -32602, Message: "invalid params: " + err.Error()}}
		}
		res, isErr := dispatchMCPTool(ctx, app, p.Name, p.Arguments, scope)
		return mcpResponse{Result: mcpToolResult(res, isErr)}
	default:
		return mcpResponse{Error: &mcpError{Code: -32601, Message: "method not found: " + req.Method}}
	}
}

func dispatchMCPTool(ctx context.Context, app *App, name string, argsRaw json.RawMessage, scope string) (any, bool) {
	switch name {
	case "umbramux_status":
		m := app.Monitor.Collect(ctx)
		return map[string]any{
			"ok":              true,
			"version":         contract.Master,
			"build_date":      contract.BuildDate,
			"proxy_edition":   app.Cfg.GetProxyEdition(),
			"runtime_edition": app.Cfg.GetRuntimeEdition(),
			"cpu_cores":       m.NumCPU,
			"docker_ok":       m.DockerOK,
			"instances":       len(app.Store.ListInstances()),
			"nodes":           len(app.Store.ListNodes()),
		}, false

	case "umbramux_ports_debug":
		return map[string]any{"ok": true, "data": app.PortMgr.DebugReport()}, false

	case "umbramux_ai_bundle":
		return spec.BuildAIBundle(app.Cfg, app.Store, app.PortMgr, app.Monitor, true), false

	case "umbramux_spec_export":
		return spec.Export(app.Cfg, app.Store), false

	case "umbramux_proxy_preview":
		var in struct {
			Kernel     string         `json:"kernel"`
			ProtocolID string         `json:"protocol_id"`
			Domain     string         `json:"domain"`
			Port       int            `json:"port"`
			Params     map[string]any `json:"params"`
		}
		if err := json.Unmarshal(argsRaw, &in); err != nil {
			return map[string]any{"ok": false, "error_code": "INVALID_ARGS", "error": err.Error()}, true
		}
		if in.Domain == "" {
			in.Domain = "198.51.100.10"
		}
		if in.Port == 0 {
			in.Port = 443
		}
		prev, err := app.Recipes.PreviewProxyBuild(model.ProxyBuildRequest{
			Kernel:     in.Kernel,
			ProtocolID: in.ProtocolID,
			Domain:     in.Domain,
			Port:       in.Port,
			Params:     in.Params,
		})
		if err != nil {
			return map[string]any{"ok": false, "error_code": "PREVIEW_FAILED", "error": err.Error()}, true
		}
		return map[string]any{"ok": true, "data": prev}, false

	case "umbramux_spec_validate":
		var in struct {
			Spec   json.RawMessage `json:"spec"`
			Strict *bool           `json:"strict"`
		}
		if err := json.Unmarshal(argsRaw, &in); err != nil || len(in.Spec) == 0 {
			return map[string]any{"ok": false, "error_code": "INVALID_ARGS", "error": "spec object is required"}, true
		}
		strict := true
		if in.Strict != nil {
			strict = *in.Strict
		}
		var doc spec.Document
		if strict {
			d, err := spec.DecodeStrictDocument(in.Spec)
			if err != nil {
				return map[string]any{
					"ok":         false,
					"error_code": "SCHEMA_OUT_OF_BOUNDS",
					"error":      err.Error(),
					"warning":    escapehatch.MandatoryOutOfBoundsWarning,
				}, true
			}
			doc = d
		} else {
			d, err := spec.Parse(in.Spec)
			if err != nil {
				return map[string]any{"ok": false, "error_code": "INVALID_SPEC", "error": err.Error()}, true
			}
			doc = d
		}
		rep := spec.ValidateWithOptions(doc, spec.ValidateOptions{Strict: strict})
		if !rep.Valid {
			return map[string]any{
				"ok":         false,
				"error_code": "SCHEMA_OUT_OF_BOUNDS",
				"error":      strings.Join(rep.Errors, "; "),
				"warning":    escapehatch.MandatoryOutOfBoundsWarning,
				"report":     rep,
			}, true
		}
		return map[string]any{"ok": true, "report": rep}, false

	case "umbramux_spec_diff":
		var in struct {
			Spec json.RawMessage `json:"spec"`
		}
		if err := json.Unmarshal(argsRaw, &in); err != nil || len(in.Spec) == 0 {
			return map[string]any{"ok": false, "error_code": "INVALID_ARGS", "error": "spec object is required"}, true
		}
		doc, err := spec.Parse(in.Spec)
		if err != nil {
			return map[string]any{"ok": false, "error_code": "INVALID_SPEC", "error": err.Error()}, true
		}
		return map[string]any{"ok": true, "diff": spec.Diff(spec.Export(app.Cfg, app.Store), doc, false, false)}, false

	case "umbramux_spec_apply":
		var in struct {
			Spec   json.RawMessage `json:"spec"`
			DryRun *bool           `json:"dry_run"`
			Note   string          `json:"note"`
		}
		if err := json.Unmarshal(argsRaw, &in); err != nil || len(in.Spec) == 0 {
			return map[string]any{"ok": false, "error_code": "INVALID_ARGS", "error": "spec object is required"}, true
		}
		dryRun := true
		if in.DryRun != nil {
			dryRun = *in.DryRun
		}
		if !dryRun && scope == config.TokenScopeReadOnly {
			return map[string]any{
				"ok":         false,
				"error_code": "FORBIDDEN_SCOPE",
				"error":      "MCP server is running in readonly scope; writes require --scope spec-only or full",
			}, true
		}
		doc, dErr := spec.DecodeStrictDocument(in.Spec)
		if dErr != nil {
			return map[string]any{
				"ok":         false,
				"error_code": "SCHEMA_OUT_OF_BOUNDS",
				"error":      dErr.Error(),
				"warning":    escapehatch.MandatoryOutOfBoundsWarning,
			}, true
		}
		valRep := spec.ValidateWithOptions(doc, spec.ValidateOptions{Strict: true})
		if !valRep.Valid {
			return map[string]any{
				"ok":         false,
				"error_code": "SCHEMA_OUT_OF_BOUNDS",
				"error":      strings.Join(valRep.Errors, "; "),
				"warning":    escapehatch.MandatoryOutOfBoundsWarning,
				"report":     valRep,
			}, true
		}
		note := strings.TrimSpace(in.Note)
		if note == "" {
			note = "mcp-spec-apply"
		}
		rep, err := spec.Apply(ctx, app.Cfg, app.Store, app.PortMgr, doc, spec.ApplyOptions{
			DryRun:       dryRun,
			Strict:       true,
			Orchestrator: app.Orch,
			Note:         note,
			Reload:       !dryRun,
		})
		if err != nil {
			return map[string]any{"ok": false, "error_code": "APPLY_FAILED", "error": err.Error(), "report": rep}, true
		}
		return map[string]any{"ok": true, "report": rep}, false

	default:
		return map[string]any{"ok": false, "error_code": "UNKNOWN_TOOL", "error": "unknown MCP tool: " + name}, true
	}
}
