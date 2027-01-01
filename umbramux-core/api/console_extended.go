package api

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/model"
)

type ConsoleTierInfo struct {
	Tier        string `json:"tier"`
	Level       int    `json:"level"`
	Label       string `json:"label"`
	Summary     string `json:"summary"`
	CLIUnlock   string `json:"cli_unlock"`
	CLIMenuPath string `json:"cli_menu_path"`
}

func consoleTierCatalog() []ConsoleTierInfo {
	return []ConsoleTierInfo{
		{
			Tier:        config.ConsoleTierReadOnly,
			Level:       0,
			Label:       "Tier 0 — Read-Only Diagnostics",
			Summary:     "Read-only status, hardware telemetry, ports, containers, logs, config export & AI bundle.",
			CLIUnlock:   "umbramux console tier set readonly",
			CLIMenuPath: "um-ui -> 33",
		},
		{
			Tier:        config.ConsoleTierStandard,
			Level:       1,
			Label:       "Tier 1 — Standard Panel Control (Default)",
			Summary:     "Full Umbramux UI control: spec apply, instance lifecycle, container start/stop/restart/pull/prune.",
			CLIUnlock:   "umbramux console tier set standard",
			CLIMenuPath: "um-ui -> 33",
		},
		{
			Tier:        config.ConsoleTierContainerExec,
			Level:       2,
			Label:       "Tier 2 — Container Exec (Docker Subsystem)",
			Summary:     "Unlocks `container exec <name> -- <cmd>` to run shell commands inside Docker containers from this console.",
			CLIUnlock:   "umbramux console tier set container_exec",
			CLIMenuPath: "um-ui -> 33",
		},
		{
			Tier:        config.ConsoleTierHostRoot,
			Level:       3,
			Label:       "Tier 3 — Full VPS Host Root Control",
			Summary:     "Unlocks `host exec -- <cmd>` for full host VPS & external software control. Local SSH/TTY unlock only.",
			CLIUnlock:   "umbramux console tier set host_root --confirm",
			CLIMenuPath: "um-ui -> 33",
		},
	}
}

type privilegedExecSpec struct {
	Kind      string
	Container string
	RawCmd    string
}

func parsePrivilegedExecCommand(raw string) (*privilegedExecSpec, error) {
	trimmed := strings.TrimSpace(raw)
	low := strings.ToLower(trimmed)
	if strings.HasPrefix(low, "umbramux ") {
		trimmed = strings.TrimSpace(trimmed[len("umbramux "):])
		low = strings.ToLower(trimmed)
	}
	if strings.HasPrefix(low, "container exec ") || low == "container exec" {
		rest := strings.TrimSpace(trimmed[len("container exec"):])
		if rest == "" {
			return nil, fmt.Errorf("usage: container exec <container_name> -- <command>")
		}
		sepIdx := strings.Index(rest, " -- ")
		if sepIdx < 0 {
			return nil, fmt.Errorf("container exec requires `--` separator: container exec <container_name> -- <command>")
		}
		container := strings.TrimSpace(rest[:sepIdx])
		cmdBody := strings.TrimSpace(rest[sepIdx+4:])
		if !isSafeContainerName(container) {
			return nil, fmt.Errorf("invalid container name %q", container)
		}
		if cmdBody == "" {
			return nil, fmt.Errorf("missing command after `--`")
		}
		return &privilegedExecSpec{Kind: "container_exec", Container: container, RawCmd: cmdBody}, nil
	}
	if strings.HasPrefix(low, "host exec ") || low == "host exec" {
		rest := strings.TrimSpace(trimmed[len("host exec"):])
		if rest == "" {
			return nil, fmt.Errorf("usage: host exec -- <command>")
		}
		if !strings.HasPrefix(rest, "-- ") {
			return nil, fmt.Errorf("host exec requires `--` separator: host exec -- <command>")
		}
		cmdBody := strings.TrimSpace(rest[3:])
		if cmdBody == "" {
			return nil, fmt.Errorf("missing host command after `--`")
		}
		return &privilegedExecSpec{Kind: "host_exec", RawCmd: cmdBody}, nil
	}
	return nil, nil
}

func isSafeContainerName(name string) bool {
	if name == "" || len(name) > 128 || strings.HasPrefix(name, "-") {
		return false
	}
	for i, r := range name {
		ok := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || (i > 0 && (r == '_' || r == '.' || r == '-'))
		if !ok {
			return false
		}
	}
	return true
}

func isTierMutationAttempt(tokens []string) bool {
	if len(tokens) == 0 {
		return false
	}
	c0 := strings.ToLower(tokens[0])
	c1 := ""
	if len(tokens) > 1 {
		c1 = strings.ToLower(tokens[1])
	}
	if (c0 == "tier" || c0 == "privilege") && (c1 == "set" || c1 == "unlock" || c1 == "lock" || c1 == "elevate" || c1 == "upgrade") {
		return true
	}
	if c0 == "console" && (c1 == "tier" || c1 == "unlock" || c1 == "lock") {
		return true
	}
	return false
}

func (s *Server) tierStatusData() map[string]any {
	active := s.cfg.GetConsolePrivilegeTier()
	return map[string]any{
		"active_tier":     active,
		"active_level":    config.ConsoleTierLevel(active),
		"cli_menu":        "um-ui -> 33",
		"unlock_docker":   "umbramux console tier set container_exec",
		"unlock_host":     "umbramux console tier set host_root --confirm",
		"lock_to_default": "umbramux console tier lock",
		"tiers":           consoleTierCatalog(),
	}
}

func (s *Server) execHostCommand(ctx context.Context, rawCmd string) (map[string]any, error) {
	runCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(runCtx, "cmd", "/C", rawCmd)
	} else {
		cmd = exec.CommandContext(runCtx, "sh", "-c", rawCmd)
	}
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	start := time.Now()
	err := cmd.Run()
	durMs := time.Since(start).Milliseconds()

	out := buf.String()
	truncated := false
	const maxOut = 65536
	if len(out) > maxOut {
		out = out[:maxOut] + "\n...[output truncated at 64 KiB]"
		truncated = true
	}
	exitCode := 0
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			exitCode = exitErr.ExitCode()
		} else {
			exitCode = -1
		}
	}
	return map[string]any{
		"command":     rawCmd,
		"exit_code":   exitCode,
		"duration_ms": durMs,
		"truncated":   truncated,
		"output":      out,
	}, err
}

func (s *Server) execConsolePrivileged(ctx context.Context, spec *privilegedExecSpec, req ConsoleExecRequest, activeTier string) (int, ConsoleExecEnvelope) {
	reqTier := config.ConsoleTierContainerExec
	risk := "PRIVILEGED"
	if spec.Kind == "host_exec" {
		reqTier = config.ConsoleTierHostRoot
		risk = "ROOT"
	}
	baseEnv := ConsoleExecEnvelope{
		OK:           true,
		Target:       "local",
		Risk:         risk,
		Command:      req.Command,
		ActiveTier:   activeTier,
		RequiredTier: reqTier,
	}
	if !req.ConfirmWrite {
		baseEnv.OK = false
		baseEnv.RequiresConfirmation = true
		baseEnv.ErrorCode = "CONFIRMATION_REQUIRED"
		if spec.Kind == "host_exec" {
			baseEnv.Hint = "Confirm full host VPS execution before running this Tier 3 ROOT command."
			baseEnv.Data = map[string]any{
				"kind":    "host_exec",
				"command": spec.RawCmd,
				"tier":    reqTier,
			}
		} else {
			baseEnv.Hint = fmt.Sprintf("Confirm executing command inside Docker container %q (Tier 2).", spec.Container)
			baseEnv.Data = map[string]any{
				"kind":      "container_exec",
				"container": spec.Container,
				"command":   spec.RawCmd,
				"tier":      reqTier,
			}
		}
		return http.StatusOK, baseEnv
	}

	if spec.Kind == "host_exec" {
		res, err := s.execHostCommand(ctx, spec.RawCmd)
		baseEnv.Data = res
		if err != nil && res["exit_code"] == -1 {
			baseEnv.OK = false
			baseEnv.ErrorCode = "HOST_EXEC_FAILED"
			baseEnv.Error = err.Error()
			return http.StatusInternalServerError, baseEnv
		}
		return http.StatusOK, baseEnv
	}

	if s.orch == nil {
		baseEnv.OK = false
		baseEnv.ErrorCode = "DOCKER_UNAVAILABLE"
		baseEnv.Error = "docker orchestrator is not initialized"
		return http.StatusServiceUnavailable, baseEnv
	}
	start := time.Now()
	out, err := s.orch.ExecOnce(ctx, spec.Container, []string{"sh", "-c", spec.RawCmd})
	durMs := time.Since(start).Milliseconds()
	const maxOut = 65536
	truncated := false
	if len(out) > maxOut {
		out = out[:maxOut] + "\n...[output truncated at 64 KiB]"
		truncated = true
	}
	baseEnv.Data = map[string]any{
		"container":   spec.Container,
		"command":     spec.RawCmd,
		"duration_ms": durMs,
		"truncated":   truncated,
		"output":      out,
	}
	if err != nil {
		baseEnv.OK = false
		baseEnv.ErrorCode = "CONTAINER_EXEC_FAILED"
		baseEnv.Error = err.Error()
		return http.StatusBadRequest, baseEnv
	}
	return http.StatusOK, baseEnv
}

func (s *Server) execConsoleExtended(ctx context.Context, tokens []string, baseEnv ConsoleExecEnvelope, req ConsoleExecRequest) (int, ConsoleExecEnvelope, bool) {
	c0 := strings.ToLower(tokens[0])
	c1 := ""
	if len(tokens) > 1 {
		c1 = strings.ToLower(tokens[1])
	}

	switch c0 {
	case "tier", "privilege":
		baseEnv.Data = s.tierStatusData()
		return http.StatusOK, baseEnv, true

	case "hardware", "host":
		if c0 == "host" && c1 != "" && c1 != "info" && c1 != "status" {
			return 0, baseEnv, false
		}
		data := map[string]any{
			"go_os":          runtime.GOOS,
			"go_arch":        runtime.GOARCH,
			"go_version":     runtime.Version(),
			"num_goroutine":  runtime.NumGoroutine(),
			"privilege_tier": s.cfg.GetConsolePrivilegeTier(),
		}
		if s.monitor != nil {
			data["metrics"] = s.monitor.Collect(ctx)
		}
		baseEnv.Data = data
		return http.StatusOK, baseEnv, true

	case "modules":
		var cat model.Category
		if len(tokens) > 2 {
			cat = model.Category(tokens[2])
		}
		if s.reg != nil {
			baseEnv.Data = s.reg.List(cat)
		} else {
			baseEnv.Data = []any{}
		}
		return http.StatusOK, baseEnv, true

	case "webstacks", "sites":
		if s.recipes != nil {
			baseEnv.Data = s.recipes.ListWebStacks()
		} else {
			baseEnv.Data = []any{}
		}
		return http.StatusOK, baseEnv, true

	case "instances":
		if c1 == "" || c1 == "ls" || c1 == "list" {
			return 0, baseEnv, false
		}
		if len(tokens) < 3 {
			baseEnv.OK = false
			baseEnv.ErrorCode = "MISSING_ARG"
			baseEnv.Error = fmt.Sprintf("usage: instances %s <instance_id>", c1)
			return http.StatusBadRequest, baseEnv, true
		}
		id := tokens[2]
		switch c1 {
		case "validate":
			if s.orch == nil {
				baseEnv.OK = false
				baseEnv.ErrorCode = "DOCKER_UNAVAILABLE"
				baseEnv.Error = "docker orchestrator is not initialized"
				return http.StatusServiceUnavailable, baseEnv, true
			}
			res, err := s.orch.Validate(ctx, id)
			baseEnv.Data = res
			if err != nil {
				baseEnv.OK = false
				baseEnv.ErrorCode = "VALIDATE_FAILED"
				baseEnv.Error = err.Error()
				return http.StatusBadRequest, baseEnv, true
			}
			return http.StatusOK, baseEnv, true
		case "logs":
			tail := parseTailFlag(tokens[3:], 80)
			if s.orch == nil {
				baseEnv.OK = false
				baseEnv.ErrorCode = "DOCKER_UNAVAILABLE"
				baseEnv.Error = "docker orchestrator is not initialized"
				return http.StatusServiceUnavailable, baseEnv, true
			}
			out, err := s.orch.Logs(ctx, id, tail, "")
			baseEnv.Data = map[string]any{"instance_id": id, "tail": tail, "output": out}
			if err != nil {
				baseEnv.OK = false
				baseEnv.ErrorCode = "LOGS_FAILED"
				baseEnv.Error = err.Error()
				return http.StatusBadRequest, baseEnv, true
			}
			return http.StatusOK, baseEnv, true
		case "start", "stop", "restart", "reload":
			if !req.ConfirmWrite {
				baseEnv.OK = false
				baseEnv.RequiresConfirmation = true
				baseEnv.ErrorCode = "CONFIRMATION_REQUIRED"
				baseEnv.Hint = fmt.Sprintf("Confirm %s on instance %q.", c1, id)
				baseEnv.Data = map[string]any{"action": c1, "instance_id": id}
				return http.StatusOK, baseEnv, true
			}
			if s.orch == nil {
				baseEnv.OK = false
				baseEnv.ErrorCode = "DOCKER_UNAVAILABLE"
				baseEnv.Error = "docker orchestrator is not initialized"
				return http.StatusServiceUnavailable, baseEnv, true
			}
			var out string
			var err error
			switch c1 {
			case "start":
				out, err = s.orch.Start(ctx, id)
			case "stop":
				out, err = s.orch.Stop(ctx, id)
			case "restart":
				out, err = s.orch.Restart(ctx, id)
			case "reload":
				out, err = s.orch.Reload(ctx, id)
			}
			baseEnv.Data = map[string]any{"action": c1, "instance_id": id, "output": out}
			if err != nil {
				baseEnv.OK = false
				baseEnv.ErrorCode = "INSTANCE_ACTION_FAILED"
				baseEnv.Error = err.Error()
				return http.StatusBadRequest, baseEnv, true
			}
			return http.StatusOK, baseEnv, true
		}

	case "container":
		if s.orch == nil {
			baseEnv.OK = false
			baseEnv.ErrorCode = "DOCKER_UNAVAILABLE"
			baseEnv.Error = "docker orchestrator is not initialized"
			return http.StatusServiceUnavailable, baseEnv, true
		}
		switch c1 {
		case "", "ls", "ps", "list":
			list, err := s.orch.ListContainers(ctx, true)
			if err != nil {
				baseEnv.OK = false
				baseEnv.ErrorCode = "DOCKER_LIST_FAILED"
				baseEnv.Error = err.Error()
				return http.StatusBadRequest, baseEnv, true
			}
			baseEnv.Data = list
			return http.StatusOK, baseEnv, true
		case "images":
			imgs, err := s.orch.ListImages(ctx)
			if err != nil {
				baseEnv.OK = false
				baseEnv.ErrorCode = "DOCKER_IMAGES_FAILED"
				baseEnv.Error = err.Error()
				return http.StatusBadRequest, baseEnv, true
			}
			baseEnv.Data = imgs
			return http.StatusOK, baseEnv, true
		case "networks":
			nets, err := s.orch.ListNetworks(ctx)
			if err != nil {
				baseEnv.OK = false
				baseEnv.ErrorCode = "DOCKER_NETWORKS_FAILED"
				baseEnv.Error = err.Error()
				return http.StatusBadRequest, baseEnv, true
			}
			baseEnv.Data = nets
			return http.StatusOK, baseEnv, true
		case "volumes":
			vols, err := s.orch.ListVolumes(ctx)
			if err != nil {
				baseEnv.OK = false
				baseEnv.ErrorCode = "DOCKER_VOLUMES_FAILED"
				baseEnv.Error = err.Error()
				return http.StatusBadRequest, baseEnv, true
			}
			baseEnv.Data = vols
			return http.StatusOK, baseEnv, true
		case "df":
			out, err := s.orch.DiskUsage(ctx)
			if err != nil {
				baseEnv.OK = false
				baseEnv.ErrorCode = "DOCKER_DF_FAILED"
				baseEnv.Error = err.Error()
				return http.StatusBadRequest, baseEnv, true
			}
			baseEnv.Data = map[string]any{"output": out}
			return http.StatusOK, baseEnv, true
		case "sandboxes":
			baseEnv.Data = s.orch.SandboxCatalog()
			return http.StatusOK, baseEnv, true
		case "logs":
			if len(tokens) < 3 {
				baseEnv.OK = false
				baseEnv.ErrorCode = "MISSING_ARG"
				baseEnv.Error = "usage: container logs <name> [--tail 80]"
				return http.StatusBadRequest, baseEnv, true
			}
			tail := parseTailFlag(tokens[3:], 80)
			out, err := s.orch.Logs(ctx, tokens[2], tail, "")
			baseEnv.Data = map[string]any{"container": tokens[2], "tail": tail, "output": out}
			if err != nil {
				baseEnv.OK = false
				baseEnv.ErrorCode = "DOCKER_LOGS_FAILED"
				baseEnv.Error = err.Error()
				return http.StatusBadRequest, baseEnv, true
			}
			return http.StatusOK, baseEnv, true
		case "start", "stop", "restart":
			if len(tokens) < 3 {
				baseEnv.OK = false
				baseEnv.ErrorCode = "MISSING_ARG"
				baseEnv.Error = fmt.Sprintf("usage: container %s <name>", c1)
				return http.StatusBadRequest, baseEnv, true
			}
			if !req.ConfirmWrite {
				baseEnv.OK = false
				baseEnv.RequiresConfirmation = true
				baseEnv.ErrorCode = "CONFIRMATION_REQUIRED"
				baseEnv.Hint = fmt.Sprintf("Confirm docker %s on container %q.", c1, tokens[2])
				baseEnv.Data = map[string]any{"action": c1, "container": tokens[2]}
				return http.StatusOK, baseEnv, true
			}
			out, err := s.orch.ContainerAction(ctx, tokens[2], c1)
			baseEnv.Data = map[string]any{"action": c1, "container": tokens[2], "output": out}
			if err != nil {
				baseEnv.OK = false
				baseEnv.ErrorCode = "DOCKER_ACTION_FAILED"
				baseEnv.Error = err.Error()
				return http.StatusBadRequest, baseEnv, true
			}
			return http.StatusOK, baseEnv, true
		case "pull":
			if len(tokens) < 3 {
				baseEnv.OK = false
				baseEnv.ErrorCode = "MISSING_ARG"
				baseEnv.Error = "usage: container pull <image_ref>"
				return http.StatusBadRequest, baseEnv, true
			}
			if !req.ConfirmWrite {
				baseEnv.OK = false
				baseEnv.RequiresConfirmation = true
				baseEnv.ErrorCode = "CONFIRMATION_REQUIRED"
				baseEnv.Hint = fmt.Sprintf("Confirm pulling Docker image %q.", tokens[2])
				baseEnv.Data = map[string]any{"action": "pull", "image": tokens[2]}
				return http.StatusOK, baseEnv, true
			}
			out, err := s.orch.PullImage(ctx, tokens[2])
			baseEnv.Data = map[string]any{"action": "pull", "image": tokens[2], "output": out}
			if err != nil {
				baseEnv.OK = false
				baseEnv.ErrorCode = "DOCKER_PULL_FAILED"
				baseEnv.Error = err.Error()
				return http.StatusBadRequest, baseEnv, true
			}
			return http.StatusOK, baseEnv, true
		case "prune":
			if !req.ConfirmWrite {
				baseEnv.OK = false
				baseEnv.RequiresConfirmation = true
				baseEnv.ErrorCode = "CONFIRMATION_REQUIRED"
				baseEnv.Hint = "Confirm pruning unused Docker images."
				baseEnv.Data = map[string]any{"action": "prune"}
				return http.StatusOK, baseEnv, true
			}
			out, err := s.orch.PruneImages(ctx)
			baseEnv.Data = map[string]any{"action": "prune", "output": out}
			if err != nil {
				baseEnv.OK = false
				baseEnv.ErrorCode = "DOCKER_PRUNE_FAILED"
				baseEnv.Error = err.Error()
				return http.StatusBadRequest, baseEnv, true
			}
			return http.StatusOK, baseEnv, true
		}
	}

	return 0, baseEnv, false
}

func parseTailFlag(args []string, def int) int {
	for i := 0; i < len(args); i++ {
		if args[i] == "--tail" && i+1 < len(args) {
			if n, err := strconv.Atoi(args[i+1]); err == nil && n > 0 && n <= 1000 {
				return n
			}
		}
	}
	return def
}
