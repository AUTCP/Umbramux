package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/escapehatch"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/spec"
)

type ctxKeyTokenScope struct{}
type ctxKeyBoundPeerID struct{}

func tokenScopeFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(ctxKeyTokenScope{}).(string); ok && v != "" {
		return v
	}
	return config.TokenScopeFull
}

func boundPeerIDFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(ctxKeyBoundPeerID{}).(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

type ConsoleCommandSpec struct {
	Category      string `json:"category,omitempty"`
	Command       string `json:"command"`
	Usage         string `json:"usage"`
	Risk          string `json:"risk"`
	RequiredScope string `json:"required_scope"`
	RequiredTier  string `json:"required_tier,omitempty"`
	NeedsPayload  bool   `json:"needs_payload,omitempty"`
	Summary       string `json:"summary"`
}

type ConsoleExecRequest struct {
	Command        string          `json:"command"`
	Target         string          `json:"target,omitempty"`
	Payload        json.RawMessage `json:"payload,omitempty"`
	ConfirmWrite   bool            `json:"confirm_write,omitempty"`
	RedactionLevel string          `json:"redaction_level,omitempty"`
}

type ConsoleExecEnvelope struct {
	OK                   bool   `json:"ok"`
	Target               string `json:"target"`
	Risk                 string `json:"risk"`
	Command              string `json:"command"`
	ActiveTier           string `json:"active_tier,omitempty"`
	RequiredTier         string `json:"required_tier,omitempty"`
	RequiresConfirmation bool   `json:"requires_confirmation,omitempty"`
	RedactionApplied     bool   `json:"redaction_applied,omitempty"`
	RedactionLevel       string `json:"redaction_level,omitempty"`
	RedactionNotice      string `json:"redaction_notice,omitempty"`
	Data                 any    `json:"data,omitempty"`
	ErrorCode            string `json:"error_code,omitempty"`
	Error                string `json:"error,omitempty"`
	Hint                 string `json:"hint,omitempty"`
}

var blockedShellExecutables = map[string]bool{
	"sh": true, "bash": true, "zsh": true, "ash": true, "dash": true, "ksh": true,
	"cmd": true, "cmd.exe": true, "powershell": true, "pwsh": true,
	"ssh": true, "scp": true, "sftp": true, "docker": true, "podman": true,
	"sudo": true, "su": true, "rm": true, "mv": true, "cp": true, "dd": true,
	"mkfs": true, "chmod": true, "chown": true, "kill": true, "pkill": true,
	"curl": true, "wget": true, "nc": true, "ncat": true, "socat": true,
	"python": true, "python3": true, "perl": true, "ruby": true, "node": true,
	"eval": true, "exec": true, "cat": true, "ls": true, "pwd": true, "id": true,
	"whoami": true, "uname": true, "env": true, "printenv": true, "export": true,
	"vi": true, "vim": true, "nano": true, "sed": true, "awk": true, "grep": true,
	"systemctl": true, "service": true, "iptables": true, "nft": true, "reboot": true,
}

func consoleCommandCatalog() []ConsoleCommandSpec {
	return []ConsoleCommandSpec{
		{Category: "system", Command: "status", Usage: "status", Risk: "READ", RequiredScope: config.TokenScopeReadOnly, RequiredTier: config.ConsoleTierReadOnly, Summary: "Host metrics, version, edition & active privilege tier"},
		{Category: "system", Command: "hardware", Usage: "hardware", Risk: "READ", RequiredScope: config.TokenScopeReadOnly, RequiredTier: config.ConsoleTierReadOnly, Summary: "Full host CPU, RAM, disk, network & OS hardware telemetry"},
		{Category: "system", Command: "version", Usage: "version", Risk: "READ", RequiredScope: config.TokenScopeReadOnly, RequiredTier: config.ConsoleTierReadOnly, Summary: "Component manifest and build date"},
		{Category: "system", Command: "tier", Usage: "tier", Risk: "READ", RequiredScope: config.TokenScopeReadOnly, RequiredTier: config.ConsoleTierReadOnly, Summary: "Show active console privilege tier and SSH CLI unlock commands"},
		{Category: "system", Command: "modules ls", Usage: "modules ls [category]", Risk: "READ", RequiredScope: config.TokenScopeReadOnly, RequiredTier: config.ConsoleTierReadOnly, Summary: "List registered proxy, app, and runtime modules"},
		{Category: "ports", Command: "ports debug", Usage: "ports debug", Risk: "READ", RequiredScope: config.TokenScopeReadOnly, RequiredTier: config.ConsoleTierReadOnly, Summary: "Port topology conflict and takeover diagnostics"},
		{Category: "ports", Command: "ports topology", Usage: "ports topology", Risk: "READ", RequiredScope: config.TokenScopeReadOnly, RequiredTier: config.ConsoleTierReadOnly, Summary: "Active outer/inner port overview"},
		{Category: "proxy", Command: "proxy kernels", Usage: "proxy kernels [--edition full|standard]", Risk: "READ", RequiredScope: config.TokenScopeReadOnly, RequiredTier: config.ConsoleTierReadOnly, Summary: "List supported proxy kernels and protocols"},
		{Category: "proxy", Command: "proxy preview", Usage: "proxy preview <kernel> <protocol> [--port 443] [--domain 198.51.100.10] [--sni host]", Risk: "DRY-RUN", RequiredScope: config.TokenScopeReadOnly, RequiredTier: config.ConsoleTierReadOnly, Summary: "Dry-run proxy config preview without writing disk"},
		{Category: "proxy", Command: "nodes ls", Usage: "nodes ls", Risk: "READ", RequiredScope: config.TokenScopeReadOnly, RequiredTier: config.ConsoleTierReadOnly, Summary: "List exported proxy nodes"},
		{Category: "ports", Command: "certs ls", Usage: "certs ls", Risk: "READ", RequiredScope: config.TokenScopeReadOnly, RequiredTier: config.ConsoleTierReadOnly, Summary: "List shared TLS certificates and expiry status"},
		{Category: "ports", Command: "webstacks ls", Usage: "webstacks ls", Risk: "READ", RequiredScope: config.TokenScopeReadOnly, RequiredTier: config.ConsoleTierReadOnly, Summary: "List configured webstacks and domain site groups"},
		{Category: "apps", Command: "instances ls", Usage: "instances ls", Risk: "READ", RequiredScope: config.TokenScopeReadOnly, RequiredTier: config.ConsoleTierReadOnly, Summary: "List managed and unmanaged workload instances"},
		{Category: "apps", Command: "instances start", Usage: "instances start|stop|restart|reload <id>", Risk: "WRITE", RequiredScope: config.TokenScopeFull, RequiredTier: config.ConsoleTierStandard, Summary: "Control managed instance lifecycle (start/stop/restart/reload)"},
		{Category: "apps", Command: "instances validate", Usage: "instances validate <id>", Risk: "READ", RequiredScope: config.TokenScopeReadOnly, RequiredTier: config.ConsoleTierReadOnly, Summary: "Validate instance compose and runtime configuration"},
		{Category: "apps", Command: "instances logs", Usage: "instances logs <id> [--tail 80]", Risk: "READ", RequiredScope: config.TokenScopeReadOnly, RequiredTier: config.ConsoleTierReadOnly, Summary: "Inspect recent logs for a managed instance"},
		{Category: "docker", Command: "container ls", Usage: "container ls", Risk: "READ", RequiredScope: config.TokenScopeReadOnly, RequiredTier: config.ConsoleTierReadOnly, Summary: "List all Docker containers with live status and resource usage"},
		{Category: "docker", Command: "container images", Usage: "container images", Risk: "READ", RequiredScope: config.TokenScopeReadOnly, RequiredTier: config.ConsoleTierReadOnly, Summary: "List local Docker images"},
		{Category: "docker", Command: "container networks", Usage: "container networks", Risk: "READ", RequiredScope: config.TokenScopeReadOnly, RequiredTier: config.ConsoleTierReadOnly, Summary: "List Docker networks"},
		{Category: "docker", Command: "container volumes", Usage: "container volumes", Risk: "READ", RequiredScope: config.TokenScopeReadOnly, RequiredTier: config.ConsoleTierReadOnly, Summary: "List Docker volumes"},
		{Category: "docker", Command: "container df", Usage: "container df", Risk: "READ", RequiredScope: config.TokenScopeReadOnly, RequiredTier: config.ConsoleTierReadOnly, Summary: "Inspect Docker disk usage (system df)"},
		{Category: "docker", Command: "container sandboxes", Usage: "container sandboxes", Risk: "READ", RequiredScope: config.TokenScopeReadOnly, RequiredTier: config.ConsoleTierReadOnly, Summary: "List available blank Linux sandbox distros"},
		{Category: "docker", Command: "container logs", Usage: "container logs <name> [--tail 80]", Risk: "READ", RequiredScope: config.TokenScopeReadOnly, RequiredTier: config.ConsoleTierReadOnly, Summary: "Tail logs for any Docker container"},
		{Category: "docker", Command: "container restart", Usage: "container start|stop|restart <name>", Risk: "WRITE", RequiredScope: config.TokenScopeFull, RequiredTier: config.ConsoleTierStandard, Summary: "Start, stop, or restart a Docker container"},
		{Category: "docker", Command: "container pull", Usage: "container pull <image>", Risk: "WRITE", RequiredScope: config.TokenScopeFull, RequiredTier: config.ConsoleTierStandard, Summary: "Pull a Docker image onto this host"},
		{Category: "docker", Command: "container prune", Usage: "container prune", Risk: "WRITE", RequiredScope: config.TokenScopeFull, RequiredTier: config.ConsoleTierStandard, Summary: "Prune unused Docker images"},
		{Category: "privileged", Command: "container exec", Usage: "container exec <name> -- <cmd>", Risk: "PRIVILEGED", RequiredScope: config.TokenScopeFull, RequiredTier: config.ConsoleTierContainerExec, Summary: "Run shell command inside a Docker container (requires Tier 2 CLI unlock)"},
		{Category: "privileged", Command: "host exec", Usage: "host exec -- <cmd>", Risk: "ROOT", RequiredScope: config.TokenScopeFull, RequiredTier: config.ConsoleTierHostRoot, Summary: "Execute host VPS command for full system control (requires Tier 3 CLI unlock)"},
		{Category: "config", Command: "config export", Usage: "config export", Risk: "READ", RequiredScope: config.TokenScopeReadOnly, RequiredTier: config.ConsoleTierReadOnly, Summary: "Export zero-secret core/v1 declarative spec"},
		{Category: "config", Command: "config check", Usage: "config check [--strict]", Risk: "DRY-RUN", RequiredScope: config.TokenScopeReadOnly, RequiredTier: config.ConsoleTierReadOnly, NeedsPayload: true, Summary: "Validate a core/v1 JSON spec payload against schema"},
		{Category: "config", Command: "config diff", Usage: "config diff", Risk: "DRY-RUN", RequiredScope: config.TokenScopeReadOnly, RequiredTier: config.ConsoleTierReadOnly, NeedsPayload: true, Summary: "Preview diff between candidate core/v1 spec and live state"},
		{Category: "config", Command: "config apply", Usage: "config apply [--dry-run] [--strict]", Risk: "WRITE", RequiredScope: config.TokenScopeSpecOnly, RequiredTier: config.ConsoleTierStandard, NeedsPayload: true, Summary: "Apply schema-validated core/v1 spec with auto-snapshot"},
		{Category: "ai", Command: "ai bundle --redact", Usage: "ai bundle --redact", Risk: "READ", RequiredScope: config.TokenScopeReadOnly, RequiredTier: config.ConsoleTierReadOnly, Summary: "Export deterministically redacted AI diagnostic bundle"},
		{Category: "ai", Command: "ai guide", Usage: "ai guide", Risk: "READ", RequiredScope: config.TokenScopeReadOnly, RequiredTier: config.ConsoleTierReadOnly, Summary: "Show concise AI control manual (AI_GUIDE.md)"},
		{Category: "fleet", Command: "fleet topology", Usage: "fleet topology", Risk: "READ", RequiredScope: config.TokenScopeFull, RequiredTier: config.ConsoleTierReadOnly, Summary: "Inspect multi-layer Multi-VPS topology graph"},
		{Category: "fleet", Command: "fleet sub", Usage: "fleet sub [v2rayn|clash|sing-box|shadowrocket|raw] [targets]", Risk: "READ", RequiredScope: config.TokenScopeFull, RequiredTier: config.ConsoleTierReadOnly, Summary: "Aggregate unified multi-VPS subscription"},
		{Category: "system", Command: "help", Usage: "help", Risk: "READ", RequiredScope: config.TokenScopeReadOnly, RequiredTier: config.ConsoleTierReadOnly, Summary: "List all standardized Umbramux console commands"},
	}
}

func validateNoShellSyntax(raw string) ([]string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, fmt.Errorf("command is required")
	}
	for _, bad := range []string{";", "&&", "||", "|", "`", "$(", "${", ">", "<", "\n", "\r", "&"} {
		if strings.Contains(trimmed, bad) {
			return nil, fmt.Errorf("shell operator %q is forbidden in standardized control console", bad)
		}
	}
	tokens := strings.Fields(trimmed)
	if len(tokens) == 0 {
		return nil, fmt.Errorf("command is required")
	}
	if strings.EqualFold(tokens[0], "umbramux") {
		tokens = tokens[1:]
		if len(tokens) == 0 {
			return nil, fmt.Errorf("missing umbramux subcommand")
		}
	}
	first := strings.ToLower(tokens[0])
	if strings.HasPrefix(first, "/") || strings.HasPrefix(first, "./") || strings.HasPrefix(first, "../") || strings.Contains(first, `\`) {
		return nil, fmt.Errorf("executable paths (%q) are forbidden in standardized control console", tokens[0])
	}
	if blockedShellExecutables[first] {
		return nil, fmt.Errorf("shell or host binary %q is forbidden; use standardized Umbramux commands only", tokens[0])
	}
	return tokens, nil
}

func classifyConsoleCommand(tokens []string) (risk string, requiredScope string, requiredTier string, localOnly bool, err error) {
	c0 := strings.ToLower(tokens[0])
	c1 := ""
	if len(tokens) > 1 {
		c1 = strings.ToLower(tokens[1])
	}
	switch c0 {
	case "help", "commands", "status", "version", "hardware", "tier", "privilege":
		return "READ", config.TokenScopeReadOnly, config.ConsoleTierReadOnly, false, nil
	case "host":
		if c1 == "" || c1 == "info" || c1 == "status" {
			return "READ", config.TokenScopeReadOnly, config.ConsoleTierReadOnly, false, nil
		}
		return "", "", "", false, fmt.Errorf("unsupported host subcommand %q (use info|exec -- <cmd>)", c1)
	case "modules", "webstacks", "sites":
		if c1 == "" || c1 == "ls" || c1 == "list" {
			return "READ", config.TokenScopeReadOnly, config.ConsoleTierReadOnly, false, nil
		}
		return "", "", "", false, fmt.Errorf("unsupported %s subcommand %q (use ls)", c0, c1)
	case "ports":
		if c1 == "" || c1 == "debug" || c1 == "topology" || c1 == "ls" {
			return "READ", config.TokenScopeReadOnly, config.ConsoleTierReadOnly, false, nil
		}
		return "", "", "", false, fmt.Errorf("unsupported ports subcommand %q (use debug|topology|ls)", c1)
	case "proxy":
		if c1 == "kernels" || c1 == "ls" {
			return "READ", config.TokenScopeReadOnly, config.ConsoleTierReadOnly, false, nil
		}
		if c1 == "preview" {
			return "DRY-RUN", config.TokenScopeReadOnly, config.ConsoleTierReadOnly, false, nil
		}
		return "", "", "", false, fmt.Errorf("unsupported proxy subcommand %q (use kernels|preview)", c1)
	case "config", "spec":
		switch c1 {
		case "export", "schema", "history":
			return "READ", config.TokenScopeReadOnly, config.ConsoleTierReadOnly, false, nil
		case "check", "validate", "diff":
			return "DRY-RUN", config.TokenScopeReadOnly, config.ConsoleTierReadOnly, false, nil
		case "apply":
			for _, t := range tokens[2:] {
				if t == "--dry-run" || t == "--dry-run=true" {
					return "DRY-RUN", config.TokenScopeReadOnly, config.ConsoleTierReadOnly, false, nil
				}
			}
			return "WRITE", config.TokenScopeSpecOnly, config.ConsoleTierStandard, false, nil
		default:
			return "", "", "", false, fmt.Errorf("unsupported config subcommand %q (use export|check|diff|apply|history)", c1)
		}
	case "ai":
		if c1 == "bundle" || c1 == "guide" {
			return "READ", config.TokenScopeReadOnly, config.ConsoleTierReadOnly, false, nil
		}
		return "", "", "", false, fmt.Errorf("unsupported ai subcommand %q (use bundle|guide)", c1)
	case "instances":
		switch c1 {
		case "", "ls", "list", "validate", "logs":
			return "READ", config.TokenScopeReadOnly, config.ConsoleTierReadOnly, false, nil
		case "start", "stop", "restart", "reload":
			return "WRITE", config.TokenScopeFull, config.ConsoleTierStandard, false, nil
		default:
			return "", "", "", false, fmt.Errorf("unsupported instances subcommand %q (use ls|start|stop|restart|reload|validate|logs)", c1)
		}
	case "container":
		switch c1 {
		case "", "ls", "ps", "list", "images", "networks", "volumes", "df", "logs", "sandboxes":
			return "READ", config.TokenScopeReadOnly, config.ConsoleTierReadOnly, false, nil
		case "start", "stop", "restart", "pull", "prune":
			return "WRITE", config.TokenScopeFull, config.ConsoleTierStandard, false, nil
		default:
			return "", "", "", false, fmt.Errorf("unsupported container subcommand %q (use ls|images|networks|volumes|df|logs|sandboxes|start|stop|restart|pull|prune|exec)", c1)
		}
	case "nodes", "certs":
		if c1 == "" || c1 == "ls" || c1 == "list" {
			return "READ", config.TokenScopeReadOnly, config.ConsoleTierReadOnly, false, nil
		}
		return "", "", "", false, fmt.Errorf("unsupported %s subcommand %q (use ls)", c0, c1)
	case "fleet":
		if c1 == "topology" || c1 == "sub" || c1 == "ls" {
			return "READ", config.TokenScopeFull, config.ConsoleTierReadOnly, true, nil
		}
		return "", "", "", false, fmt.Errorf("unsupported fleet subcommand %q (use topology|sub)", c1)
	default:
		return "", "", "", false, fmt.Errorf("unknown standardized command %q (run `help` to list supported commands)", c0)
	}
}

func (s *Server) handleConsoleCommands(w http.ResponseWriter, r *http.Request) {
	s.cfg.ReloadIfChanged()
	activeTier := s.cfg.GetConsolePrivilegeTier()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":             true,
		"privilege_tier": activeTier,
		"tier_level":     config.ConsoleTierLevel(activeTier),
		"tiers":          consoleTierCatalog(),
		"commands":       consoleCommandCatalog(),
		"notice":         "Tiered Umbramux Control Console. Tier 2 (container exec) and Tier 3 (host exec) remain locked until explicitly unlocked from the local server SSH/TTY CLI.",
	})
}

func (s *Server) handleConsoleExec(w http.ResponseWriter, r *http.Request) {
	var req ConsoleExecRequest
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, ConsoleExecEnvelope{
			OK:        false,
			Target:    "local",
			Risk:      "BLOCKED",
			ErrorCode: "INVALID_JSON",
			Error:     err.Error(),
		})
		return
	}
	target := strings.TrimSpace(req.Target)
	if target == "" {
		target = strings.TrimSpace(r.Header.Get("X-Umbramux-Server"))
	}
	if target == "" {
		target = "local"
	}

	s.cfg.ReloadIfChanged()
	activeTier := s.cfg.GetConsolePrivilegeTier()
	callerScope := tokenScopeFromContext(r.Context())

	var tokens []string
	var risk, reqScope, reqTier string
	var localOnly bool

	privSpec, privErr := parsePrivilegedExecCommand(req.Command)
	if privErr != nil {
		writeJSON(w, http.StatusBadRequest, ConsoleExecEnvelope{
			OK:         false,
			Target:     target,
			Risk:       "BLOCKED",
			Command:    req.Command,
			ActiveTier: activeTier,
			ErrorCode:  "INVALID_ARG",
			Error:      privErr.Error(),
		})
		return
	}
	if privSpec != nil {
		reqTier = config.ConsoleTierContainerExec
		risk = "PRIVILEGED"
		reqScope = config.TokenScopeFull
		unlockHint := "Unlock Tier 2 on the VPS terminal first: `umbramux console tier set container_exec` (or `um-ui -> 33`)."
		if privSpec.Kind == "host_exec" {
			reqTier = config.ConsoleTierHostRoot
			risk = "ROOT"
			unlockHint = "Unlock Tier 3 on the VPS terminal first: `umbramux console tier set host_root --confirm` (or `um-ui -> 33`)."
		}
		if tokenScopeRank(callerScope) < tokenScopeRank(config.TokenScopeFull) {
			writeJSON(w, http.StatusForbidden, ConsoleExecEnvelope{
				OK:           false,
				Target:       target,
				Risk:         risk,
				Command:      req.Command,
				ActiveTier:   activeTier,
				RequiredTier: reqTier,
				ErrorCode:    "FORBIDDEN_SCOPE",
				Error:        fmt.Sprintf("token scope %q cannot execute %s command (requires full admin scope)", callerScope, risk),
				Hint:         "Privileged container/host execution requires a full administrator session or RootKey.",
			})
			return
		}
		if target == "local" {
			if config.ConsoleTierLevel(activeTier) < config.ConsoleTierLevel(reqTier) {
				writeJSON(w, http.StatusForbidden, ConsoleExecEnvelope{
					OK:           false,
					Target:       target,
					Risk:         risk,
					Command:      req.Command,
					ActiveTier:   activeTier,
					RequiredTier: reqTier,
					ErrorCode:    "CONSOLE_TIER_LOCKED",
					Error:        fmt.Sprintf("console privilege tier %q cannot execute %s command (requires %s)", activeTier, risk, reqTier),
					Hint:         unlockHint,
				})
				return
			}
			code, env := s.execConsolePrivileged(r.Context(), privSpec, req, activeTier)
			writeJSON(w, code, env)
			return
		}
	} else {
		var shErr error
		tokens, shErr = validateNoShellSyntax(req.Command)
		if shErr != nil {
			writeJSON(w, http.StatusBadRequest, ConsoleExecEnvelope{
				OK:         false,
				Target:     target,
				Risk:       "BLOCKED",
				Command:    req.Command,
				ActiveTier: activeTier,
				ErrorCode:  "SHELL_SYNTAX_FORBIDDEN",
				Error:      shErr.Error(),
				Hint:       "Use standardized Umbramux commands (e.g. status, hardware, container ls, ports debug). For unlocked container/host shells use `container exec <name> -- <cmd>` (Tier 2) or `host exec -- <cmd>` (Tier 3).",
			})
			return
		}

		if isTierMutationAttempt(tokens) {
			writeJSON(w, http.StatusForbidden, ConsoleExecEnvelope{
				OK:         false,
				Target:     target,
				Risk:       "BLOCKED",
				Command:    req.Command,
				ActiveTier: activeTier,
				ErrorCode:  "CONSOLE_TIER_CLI_ONLY",
				Error:      "changing console privilege tier from Web/API is strictly forbidden to prevent privilege escalation",
				Hint:       "Run `umbramux console tier set <readonly|standard|container_exec|host_root>` or `um-ui -> 33` directly on the server SSH/TTY terminal.",
			})
			return
		}

		var clsErr error
		risk, reqScope, reqTier, localOnly, clsErr = classifyConsoleCommand(tokens)
		if clsErr != nil {
			writeJSON(w, http.StatusBadRequest, ConsoleExecEnvelope{
				OK:         false,
				Target:     target,
				Risk:       "BLOCKED",
				Command:    req.Command,
				ActiveTier: activeTier,
				ErrorCode:  "UNKNOWN_COMMAND",
				Error:      clsErr.Error(),
				Hint:       "Run `help` to list all standardized Umbramux commands.",
			})
			return
		}

		if tokenScopeRank(callerScope) < tokenScopeRank(reqScope) {
			writeJSON(w, http.StatusForbidden, ConsoleExecEnvelope{
				OK:           false,
				Target:       target,
				Risk:         risk,
				Command:      req.Command,
				ActiveTier:   activeTier,
				RequiredTier: reqTier,
				ErrorCode:    "FORBIDDEN_SCOPE",
				Error:        fmt.Sprintf("token scope %q cannot execute %s command %q (requires %s)", callerScope, risk, req.Command, reqScope),
				Hint:         "Use a token with sufficient least-privilege scope or switch to a READ / DRY-RUN command.",
			})
			return
		}

		if target == "local" && config.ConsoleTierLevel(activeTier) < config.ConsoleTierLevel(reqTier) {
			writeJSON(w, http.StatusForbidden, ConsoleExecEnvelope{
				OK:           false,
				Target:       target,
				Risk:         risk,
				Command:      req.Command,
				ActiveTier:   activeTier,
				RequiredTier: reqTier,
				ErrorCode:    "CONSOLE_TIER_LOCKED",
				Error:        fmt.Sprintf("console privilege tier %q cannot execute %s command %q (requires %s)", activeTier, risk, req.Command, reqTier),
				Hint:         fmt.Sprintf("Unlock on the VPS terminal first: `umbramux console tier set %s` (or `um-ui -> 33`).", reqTier),
			})
			return
		}
	}

	if target != "local" && !localOnly {
		if tokenScopeRank(callerScope) < tokenScopeRank(config.TokenScopeFull) {
			writeJSON(w, http.StatusForbidden, ConsoleExecEnvelope{
				OK:        false,
				Target:    target,
				Risk:      risk,
				Command:   req.Command,
				ErrorCode: "FORBIDDEN_SCOPE",
				Error:     "multi-VPS target fan-out requires full administrative scope",
				Hint:      "Execute against target=local or authenticate with an admin session.",
			})
			return
		}
		if r.Header.Get("X-Umbramux-Proxied") == "1" {
			writeJSON(w, http.StatusBadGateway, ConsoleExecEnvelope{
				OK:        false,
				Target:    target,
				Risk:      risk,
				Command:   req.Command,
				ErrorCode: "PROXY_LOOP_PREVENTED",
				Error:     "multi-VPS proxy loop prevented",
			})
			return
		}
		targets := s.resolveFleetTargets(target)
		if len(targets) == 0 {
			writeJSON(w, http.StatusNotFound, ConsoleExecEnvelope{
				OK:        false,
				Target:    target,
				Risk:      risk,
				Command:   req.Command,
				ErrorCode: "TARGET_NOT_FOUND",
				Error:     fmt.Sprintf("no servers matched target %q", target),
			})
			return
		}
		if len(targets) == 1 && !targets[0].IsLocal {
			code, raw, err := s.callRemoteJSON(r.Context(), targets[0], http.MethodPost, "/api/v1/core/console/exec", ConsoleExecRequest{
				Command:        req.Command,
				Target:         "local",
				Payload:        req.Payload,
				ConfirmWrite:   req.ConfirmWrite,
				RedactionLevel: req.RedactionLevel,
			}, 30*time.Second)
			if err != nil {
				writeJSON(w, http.StatusBadGateway, ConsoleExecEnvelope{
					OK:        false,
					Target:    targets[0].ID,
					Risk:      risk,
					Command:   req.Command,
					ErrorCode: "REMOTE_UNREACHABLE",
					Error:     err.Error(),
				})
				return
			}
			var remoteEnv ConsoleExecEnvelope
			if json.Unmarshal(raw, &remoteEnv) == nil && (remoteEnv.Command != "" || remoteEnv.ErrorCode != "") {
				remoteEnv.Target = targets[0].ID
				writeJSON(w, code, remoteEnv)
				return
			}
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(code)
			_, _ = w.Write(raw)
			return
		}

		results := make([]map[string]any, 0, len(targets))
		allOK := true
		for _, srv := range targets {
			if srv.IsLocal {
				var env ConsoleExecEnvelope
				if privSpec != nil {
					if config.ConsoleTierLevel(activeTier) < config.ConsoleTierLevel(reqTier) {
						env = ConsoleExecEnvelope{OK: false, Target: "local", Risk: risk, Command: req.Command, ActiveTier: activeTier, RequiredTier: reqTier, ErrorCode: "CONSOLE_TIER_LOCKED", Error: fmt.Sprintf("console privilege tier %q cannot execute %s command (requires %s)", activeTier, risk, reqTier)}
					} else {
						_, env = s.execConsolePrivileged(r.Context(), privSpec, req, activeTier)
					}
				} else if config.ConsoleTierLevel(activeTier) < config.ConsoleTierLevel(reqTier) {
					env = ConsoleExecEnvelope{OK: false, Target: "local", Risk: risk, Command: req.Command, ActiveTier: activeTier, RequiredTier: reqTier, ErrorCode: "CONSOLE_TIER_LOCKED", Error: fmt.Sprintf("console privilege tier %q cannot execute %s command (requires %s)", activeTier, risk, reqTier)}
				} else {
					_, env = s.execConsoleLocal(r.Context(), tokens, risk, req)
				}
				if !env.OK {
					allOK = false
				}
				results = append(results, map[string]any{
					"server_id":   srv.ID,
					"server_name": srv.Name,
					"ok":          env.OK,
					"data":        env.Data,
					"error_code":  env.ErrorCode,
					"error":       env.Error,
				})
				continue
			}
			code, raw, err := s.callRemoteJSON(r.Context(), srv, http.MethodPost, "/api/v1/core/console/exec", ConsoleExecRequest{
				Command:        req.Command,
				Target:         "local",
				Payload:        req.Payload,
				ConfirmWrite:   req.ConfirmWrite,
				RedactionLevel: req.RedactionLevel,
			}, 30*time.Second)
			if err != nil {
				allOK = false
				results = append(results, map[string]any{
					"server_id":   srv.ID,
					"server_name": srv.Name,
					"ok":          false,
					"error_code":  "REMOTE_UNREACHABLE",
					"error":       err.Error(),
				})
				continue
			}
			var remoteEnv ConsoleExecEnvelope
			_ = json.Unmarshal(raw, &remoteEnv)
			okFlag := code >= 200 && code < 300 && remoteEnv.OK
			if !okFlag {
				allOK = false
			}
			results = append(results, map[string]any{
				"server_id":   srv.ID,
				"server_name": srv.Name,
				"ok":          okFlag,
				"data":        remoteEnv.Data,
				"error_code":  remoteEnv.ErrorCode,
				"error":       remoteEnv.Error,
			})
		}
		writeJSON(w, http.StatusOK, ConsoleExecEnvelope{
			OK:      allOK,
			Target:  target,
			Risk:    risk,
			Command: req.Command,
			Data:    map[string]any{"fleet_results": results},
		})
		return
	}

	code, env := s.execConsoleLocal(r.Context(), tokens, risk, req)
	env.Target = target
	writeJSON(w, code, env)
}

func (s *Server) execConsoleLocal(ctx context.Context, tokens []string, risk string, req ConsoleExecRequest) (int, ConsoleExecEnvelope) {
	c0 := strings.ToLower(tokens[0])
	c1 := ""
	if len(tokens) > 1 {
		c1 = strings.ToLower(tokens[1])
	}
	baseEnv := ConsoleExecEnvelope{
		OK:         true,
		Target:     "local",
		Risk:       risk,
		Command:    req.Command,
		ActiveTier: s.cfg.GetConsolePrivilegeTier(),
	}

	if code, extEnv, handled := s.execConsoleExtended(ctx, tokens, baseEnv, req); handled {
		return code, extEnv
	}

	switch c0 {
	case "help", "commands":
		baseEnv.Data = consoleCommandCatalog()
		return http.StatusOK, baseEnv

	case "version":
		baseEnv.Data = contract.GetManifest()
		return http.StatusOK, baseEnv

	case "status":
		snap := s.cfg.Snapshot()
		data := map[string]any{
			"version":         config.Version,
			"build_date":      contract.BuildDate,
			"proxy_edition":   s.cfg.GetProxyEdition(),
			"runtime_edition": s.cfg.GetRuntimeEdition(),
			"privilege_tier":  s.cfg.GetConsolePrivilegeTier(),
			"node_role":       snap.NodeRole,
			"node_id":         s.localPeerID(),
			"instances":       len(s.store.ListInstances()),
			"nodes":           len(s.store.ListNodes()),
		}
		if s.monitor != nil {
			m := s.monitor.Collect(ctx)
			data["cpu_cores"] = m.NumCPU
			data["cpu_percent"] = m.CPUPercent
			data["mem_used_bytes"] = m.MemUsedBytes
			data["mem_total_bytes"] = m.MemTotalBytes
			data["docker_ok"] = m.DockerOK
		}
		baseEnv.Data = data
		return http.StatusOK, baseEnv

	case "ports":
		if s.portMgr == nil {
			baseEnv.Data = map[string]any{"notice": "port manager not initialized"}
			return http.StatusOK, baseEnv
		}
		switch c1 {
		case "topology":
			baseEnv.Data = s.portMgr.ActivePortsOverview(s.cfg.Snapshot().ListenAddr)
		case "ls":
			baseEnv.Data = s.portMgr.Matrix()
		default:
			baseEnv.Data = s.portMgr.DebugReport()
		}
		return http.StatusOK, baseEnv

	case "proxy":
		if s.recipes == nil {
			baseEnv.OK = false
			baseEnv.ErrorCode = "RECIPES_UNAVAILABLE"
			baseEnv.Error = "proxy recipe catalog is not initialized"
			return http.StatusServiceUnavailable, baseEnv
		}
		if c1 == "kernels" || c1 == "ls" {
			ed := s.cfg.GetProxyEdition()
			for i := 2; i < len(tokens); i++ {
				if tokens[i] == "--edition" {
					if i+1 >= len(tokens) {
						baseEnv.OK = false
						baseEnv.ErrorCode = "INVALID_ARG"
						baseEnv.Error = "flag --edition requires a value (standard|full)"
						return http.StatusBadRequest, baseEnv
					}
					ed = tokens[i+1]
					i++
				}
			}
			baseEnv.Data = s.recipes.ProxyBuilderCatalogForEdition(ed)
			return http.StatusOK, baseEnv
		}
		if len(tokens) < 4 {
			baseEnv.OK = false
			baseEnv.ErrorCode = "MISSING_ARG"
			baseEnv.Error = "usage: proxy preview <kernel> <protocol> [--port 443] [--domain 198.51.100.10] [--sni host]"
			return http.StatusBadRequest, baseEnv
		}
		pReq := model.ProxyBuildRequest{
			Kernel:     tokens[2],
			ProtocolID: tokens[3],
			Domain:     "198.51.100.10",
			Port:       443,
			Params:     map[string]any{},
		}
		for i := 4; i < len(tokens); i++ {
			switch tokens[i] {
			case "--port":
				if i+1 >= len(tokens) {
					baseEnv.OK = false
					baseEnv.ErrorCode = "INVALID_ARG"
					baseEnv.Error = "flag --port requires a value (1-65535)"
					return http.StatusBadRequest, baseEnv
				}
				p, err := strconv.Atoi(tokens[i+1])
				if err != nil || p < 1 || p > 65535 {
					baseEnv.OK = false
					baseEnv.ErrorCode = "INVALID_ARG"
					baseEnv.Error = fmt.Sprintf("invalid --port value %q (must be 1-65535)", tokens[i+1])
					return http.StatusBadRequest, baseEnv
				}
				pReq.Port = p
				i++
			case "--domain":
				if i+1 >= len(tokens) {
					baseEnv.OK = false
					baseEnv.ErrorCode = "INVALID_ARG"
					baseEnv.Error = "flag --domain requires a value"
					return http.StatusBadRequest, baseEnv
				}
				pReq.Domain = tokens[i+1]
				i++
			case "--sni":
				if i+1 >= len(tokens) {
					baseEnv.OK = false
					baseEnv.ErrorCode = "INVALID_ARG"
					baseEnv.Error = "flag --sni requires a value"
					return http.StatusBadRequest, baseEnv
				}
				pReq.Params["sni"] = tokens[i+1]
				i++
			case "--name":
				if i+1 >= len(tokens) {
					baseEnv.OK = false
					baseEnv.ErrorCode = "INVALID_ARG"
					baseEnv.Error = "flag --name requires a value"
					return http.StatusBadRequest, baseEnv
				}
				pReq.NodeName = tokens[i+1]
				i++
			}
		}
		prev, err := s.recipes.PreviewProxyBuild(pReq)
		if err != nil {
			baseEnv.OK = false
			baseEnv.ErrorCode = "PREVIEW_FAILED"
			baseEnv.Error = err.Error()
			return http.StatusBadRequest, baseEnv
		}
		baseEnv.Data = prev
		return http.StatusOK, baseEnv

	case "ai":
		if c1 == "guide" {
			baseEnv.Data = map[string]any{"guide": spec.AIGuideText}
			return http.StatusOK, baseEnv
		}
		effLvl := effectiveExecRedactionLevel(ctx, req.RedactionLevel)
		bundle := spec.BuildAIBundle(s.cfg, s.store, s.portMgr, s.monitor, effLvl == RedactionFull)
		if effLvl == RedactionPartial {
			if bundle.Spec.Panel != nil {
				bundle.Spec.Panel.PanelPath = "/p-<REDACTED>"
				bundle.Spec.Panel.SubPath = "/s-<REDACTED>"
				bundle.Spec.Panel.SubBaseURL = "<REDACTED_SUB_BASE_URL>"
			}
			if bundle.Spec.Cluster != nil {
				bundle.Spec.Cluster.MasterEndpoint = "<REDACTED_MASTER_ENDPOINT>"
			}
		}
		applyRedactionAnnotation(&baseEnv, effLvl, "AI diagnostic bundle")
		baseEnv.Data = bundle
		return http.StatusOK, baseEnv

	case "instances":
		insts := s.store.ListInstances()
		out := make([]map[string]any, 0, len(insts))
		for _, it := range insts {
			out = append(out, map[string]any{
				"id":              it.ID,
				"module_id":       it.ModuleID,
				"category":        it.Category,
				"status":          it.Status,
				"management_mode": it.ManagementMode,
				"managed_drift":   it.ManagedDrift,
				"ports":           it.Ports,
			})
		}
		baseEnv.Data = out
		return http.StatusOK, baseEnv

	case "nodes":
		effLvl := effectiveExecRedactionLevel(ctx, req.RedactionLevel)
		applyRedactionAnnotation(&baseEnv, effLvl, "proxy node list")
		baseEnv.Data = redactProxyNodes(s.store.ListNodes(), effLvl)
		return http.StatusOK, baseEnv

	case "certs":
		effLvl := effectiveExecRedactionLevel(ctx, req.RedactionLevel)
		if s.certs == nil {
			applyRedactionAnnotation(&baseEnv, effLvl, "TLS certificate inventory")
			baseEnv.Data = []any{}
			return http.StatusOK, baseEnv
		}
		certs := s.certs.ListWithStatus()
		if effLvl == RedactionFull {
			redactedCerts := make([]map[string]any, 0, len(certs))
			for _, c := range certs {
				redactedCerts = append(redactedCerts, map[string]any{
					"id":            c.ID,
					"domain":        "<REDACTED_DOMAIN>",
					"provider":      c.Provider,
					"expired":       c.Expired,
					"expiring_soon": c.ExpiringSoon,
					"days_left":     c.DaysLeft,
				})
			}
			baseEnv.Data = redactedCerts
		} else {
			baseEnv.Data = certs
		}
		applyRedactionAnnotation(&baseEnv, effLvl, "TLS certificate inventory")
		return http.StatusOK, baseEnv

	case "fleet":
		if c1 == "sub" {
			fmtName := "v2rayn"
			sel := "all"
			if len(tokens) > 2 {
				fmtName = tokens[2]
			}
			if len(tokens) > 3 {
				sel = tokens[3]
			}
			targets := s.resolveFleetTargets(sel)
			snap := s.cfg.Snapshot()
			panelPath := (&snap).EffectivePanelPath()
			baseEnv.Hint = "Use Manage VPS -> Fleet Subscriptions or GET this endpoint to download aggregated client configs."
			baseEnv.Data = map[string]any{
				"format":   fmtName,
				"targets":  len(targets),
				"endpoint": fmt.Sprintf("%s/api/admin/fleet/sub/%s?targets=%s", panelPath, url.PathEscape(fmtName), url.QueryEscape(sel)),
			}
			return http.StatusOK, baseEnv
		}
		servers := sanitizeServers(s.store.ListServers())
		baseEnv.Data = servers
		return http.StatusOK, baseEnv

	case "config", "spec":
		switch c1 {
		case "export":
			effLvl := effectiveExecRedactionLevel(ctx, req.RedactionLevel)
			var doc spec.Document
			if effLvl == RedactionFull {
				doc = spec.BuildAIBundle(s.cfg, s.store, s.portMgr, s.monitor, true).Spec
			} else {
				doc = spec.Export(s.cfg, s.store)
				if effLvl == RedactionPartial {
					if doc.Panel != nil {
						doc.Panel.PanelPath = "/p-<REDACTED>"
						doc.Panel.SubPath = "/s-<REDACTED>"
						doc.Panel.SubBaseURL = "<REDACTED_SUB_BASE_URL>"
					}
					if doc.Cluster != nil {
						doc.Cluster.MasterEndpoint = "<REDACTED_MASTER_ENDPOINT>"
					}
				}
			}
			applyRedactionAnnotation(&baseEnv, effLvl, "core/v1 declarative config")
			baseEnv.Data = doc
			return http.StatusOK, baseEnv
		case "schema":
			baseEnv.Data = spec.JSONSchema()
			return http.StatusOK, baseEnv
		case "history":
			list, err := spec.ListSnapshots(s.cfg.DataDir)
			if err != nil {
				baseEnv.OK = false
				baseEnv.ErrorCode = "HISTORY_FAILED"
				baseEnv.Error = err.Error()
				return http.StatusInternalServerError, baseEnv
			}
			baseEnv.Data = list
			return http.StatusOK, baseEnv
		case "check", "validate":
			if len(bytesTrimSpace(req.Payload)) == 0 {
				baseEnv.OK = false
				baseEnv.ErrorCode = "MISSING_PAYLOAD"
				baseEnv.Error = "config check requires a core/v1 JSON payload"
				return http.StatusBadRequest, baseEnv
			}
			doc, dErr := spec.DecodeStrictDocument(req.Payload)
			if dErr != nil {
				baseEnv.OK = false
				baseEnv.ErrorCode = "SCHEMA_OUT_OF_BOUNDS"
				baseEnv.Error = dErr.Error()
				baseEnv.Hint = escapehatch.MandatoryOutOfBoundsWarning
				return http.StatusUnprocessableEntity, baseEnv
			}
			rep := spec.ValidateWithOptions(doc, spec.ValidateOptions{Strict: true})
			baseEnv.Data = rep
			if !rep.Valid {
				baseEnv.OK = false
				baseEnv.ErrorCode = "SCHEMA_OUT_OF_BOUNDS"
				baseEnv.Error = strings.Join(rep.Errors, "; ")
				baseEnv.Hint = escapehatch.MandatoryOutOfBoundsWarning
				return http.StatusUnprocessableEntity, baseEnv
			}
			return http.StatusOK, baseEnv
		case "diff":
			if len(bytesTrimSpace(req.Payload)) == 0 {
				baseEnv.OK = false
				baseEnv.ErrorCode = "MISSING_PAYLOAD"
				baseEnv.Error = "config diff requires a core/v1 JSON payload"
				return http.StatusBadRequest, baseEnv
			}
			doc, err := spec.Parse(req.Payload)
			if err != nil {
				baseEnv.OK = false
				baseEnv.ErrorCode = "INVALID_SPEC"
				baseEnv.Error = err.Error()
				return http.StatusBadRequest, baseEnv
			}
			baseEnv.Data = spec.Diff(spec.Export(s.cfg, s.store), doc, false, false)
			return http.StatusOK, baseEnv
		case "apply":
			if len(bytesTrimSpace(req.Payload)) == 0 {
				baseEnv.OK = false
				baseEnv.ErrorCode = "MISSING_PAYLOAD"
				baseEnv.Error = "config apply requires a core/v1 JSON payload"
				return http.StatusBadRequest, baseEnv
			}
			dryRun := false
			for _, t := range tokens[2:] {
				if t == "--dry-run" || t == "--dry-run=true" {
					dryRun = true
				}
			}
			doc, dErr := spec.DecodeStrictDocument(req.Payload)
			if dErr != nil {
				baseEnv.OK = false
				baseEnv.ErrorCode = "SCHEMA_OUT_OF_BOUNDS"
				baseEnv.Error = dErr.Error()
				baseEnv.Hint = escapehatch.MandatoryOutOfBoundsWarning
				return http.StatusUnprocessableEntity, baseEnv
			}
			valRep := spec.ValidateWithOptions(doc, spec.ValidateOptions{Strict: true})
			if !valRep.Valid {
				baseEnv.OK = false
				baseEnv.ErrorCode = "SCHEMA_OUT_OF_BOUNDS"
				baseEnv.Error = strings.Join(valRep.Errors, "; ")
				baseEnv.Hint = escapehatch.MandatoryOutOfBoundsWarning
				baseEnv.Data = valRep
				return http.StatusUnprocessableEntity, baseEnv
			}
			diffRep := spec.Diff(spec.Export(s.cfg, s.store), doc, false, false)
			if !dryRun && !req.ConfirmWrite {
				baseEnv.OK = false
				baseEnv.RequiresConfirmation = true
				baseEnv.ErrorCode = "CONFIRMATION_REQUIRED"
				baseEnv.Hint = "Review diff and resubmit with confirm_write: true to apply with automatic snapshot."
				baseEnv.Data = map[string]any{"validation": valRep, "diff": diffRep}
				return http.StatusOK, baseEnv
			}
			rep, err := spec.Apply(ctx, s.cfg, s.store, s.portMgr, doc, spec.ApplyOptions{
				DryRun:       dryRun,
				Strict:       true,
				Orchestrator: s.orch,
				Note:         "console-exec-apply",
				Reload:       !dryRun,
			})
			baseEnv.Data = rep
			if err != nil {
				baseEnv.OK = false
				baseEnv.ErrorCode = "APPLY_FAILED"
				baseEnv.Error = err.Error()
				return http.StatusUnprocessableEntity, baseEnv
			}
			return http.StatusOK, baseEnv
		}
	}

	baseEnv.OK = false
	baseEnv.ErrorCode = "UNKNOWN_COMMAND"
	baseEnv.Error = fmt.Sprintf("unhandled command %q", req.Command)
	return http.StatusBadRequest, baseEnv
}

func bytesTrimSpace(in []byte) []byte {
	return []byte(strings.TrimSpace(string(in)))
}
