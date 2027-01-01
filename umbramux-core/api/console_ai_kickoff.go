package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/spec"
)

const (
	RedactionFull    = "full"
	RedactionPartial = "partial"
	RedactionNone    = "none"
)

func normalizeRedactionLevel(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case RedactionPartial, "ip", "keep_ip", "medium", "2":
		return RedactionPartial
	case RedactionNone, "raw", "off", "unredacted", "3":
		return RedactionNone
	default:
		return RedactionFull
	}
}

func effectiveExecRedactionLevel(ctx context.Context, raw string) string {
	lvl := normalizeRedactionLevel(raw)
	if lvl != RedactionFull && tokenScopeRank(tokenScopeFromContext(ctx)) < tokenScopeRank(config.TokenScopeFull) {
		return RedactionFull
	}
	return lvl
}

func applyRedactionAnnotation(env *ConsoleExecEnvelope, level, subject string) {
	env.RedactionLevel = level
	switch level {
	case RedactionFull:
		env.RedactionApplied = true
		env.RedactionNotice = fmt.Sprintf("[Redaction: Level 1 (full)] %s output has IPs, domains, SNI, panel/sub paths, and credentials masked.", subject)
	case RedactionPartial:
		env.RedactionApplied = true
		env.RedactionNotice = fmt.Sprintf("[Redaction: Level 2 (partial)] %s output preserves IPs, domains, and SNI; passwords, UUIDs, keys, and panel/sub paths remain masked.", subject)
	default:
		env.RedactionApplied = false
		env.RedactionNotice = fmt.Sprintf("[Redaction: Level 3 (none)] %s output is unredacted raw configuration.", subject)
	}
}

func redactProxyNodes(nodes []model.ProxyNode, level string) []map[string]any {
	out := make([]map[string]any, 0, len(nodes))
	for _, n := range nodes {
		item := map[string]any{
			"id":          n.ID,
			"instance_id": n.InstanceID,
			"tag":         n.Tag,
			"protocol":    n.Protocol,
			"port":        n.Port,
		}
		if n.Method != "" {
			item["method"] = n.Method
		}
		if n.Flow != "" {
			item["flow"] = n.Flow
		}
		if n.Network != "" {
			item["network"] = n.Network
		}
		if n.Security != "" {
			item["security"] = n.Security
		}
		if n.Fingerprint != "" {
			item["fingerprint"] = n.Fingerprint
		}
		if len(n.ALPN) > 0 {
			item["alpn"] = n.ALPN
		}

		switch level {
		case RedactionFull:
			item["address"] = "<REDACTED_IP_OR_HOST>"
			if n.SNI != "" {
				item["sni"] = "<REDACTED_SNI>"
			}
			if n.Host != "" {
				item["host"] = "<REDACTED_HOST>"
			}
			if n.Path != "" {
				item["path"] = "<REDACTED_PATH>"
			}
			if n.ServiceName != "" {
				item["service_name"] = "<REDACTED_SERVICE>"
			}
			if n.UUID != "" {
				item["uuid"] = "<REDACTED_UUID>"
			}
			if n.Password != "" {
				item["password"] = "<REDACTED_PASSWORD>"
			}
			if n.PublicKey != "" {
				item["public_key"] = "<REDACTED_PUBKEY>"
			}
			if n.ShortID != "" {
				item["short_id"] = "<REDACTED_SHORTID>"
			}
		case RedactionPartial:
			item["address"] = n.Address
			if n.SNI != "" {
				item["sni"] = n.SNI
			}
			if n.Host != "" {
				item["host"] = n.Host
			}
			if n.Path != "" {
				item["path"] = n.Path
			}
			if n.ServiceName != "" {
				item["service_name"] = n.ServiceName
			}
			if n.UUID != "" {
				item["uuid"] = "<REDACTED_UUID>"
			}
			if n.Password != "" {
				item["password"] = "<REDACTED_PASSWORD>"
			}
			if n.PublicKey != "" {
				item["public_key"] = "<REDACTED_PUBKEY>"
			}
			if n.ShortID != "" {
				item["short_id"] = "<REDACTED_SHORTID>"
			}
		case RedactionNone:
			item["address"] = n.Address
			if n.SNI != "" {
				item["sni"] = n.SNI
			}
			if n.Host != "" {
				item["host"] = n.Host
			}
			if n.Path != "" {
				item["path"] = n.Path
			}
			if n.ServiceName != "" {
				item["service_name"] = n.ServiceName
			}
			if n.UUID != "" {
				item["uuid"] = n.UUID
			}
			if n.Password != "" {
				item["password"] = n.Password
			}
			if n.AlterID != 0 {
				item["alter_id"] = n.AlterID
			}
			if n.PublicKey != "" {
				item["public_key"] = n.PublicKey
			}
			if n.ShortID != "" {
				item["short_id"] = n.ShortID
			}
			if len(n.Extra) > 0 {
				item["extra"] = n.Extra
			}
		}
		out = append(out, item)
	}
	return out
}

func summarizeNodeTypes(nodes []model.ProxyNode) map[string]int {
	counts := map[string]int{}
	for _, n := range nodes {
		p := strings.ToLower(strings.TrimSpace(n.Protocol))
		if p == "" {
			p = "unknown"
		}
		counts[p]++
	}
	return counts
}

func (s *Server) buildLiveStateForKickoff(ctx context.Context, level string) map[string]any {
	snap := s.cfg.Snapshot()
	activeTier := s.cfg.GetConsolePrivilegeTier()
	redactBundle := level == RedactionFull
	bundle := spec.BuildAIBundle(s.cfg, s.store, s.portMgr, s.monitor, redactBundle)

	if level == RedactionPartial {
		if bundle.Spec.Panel != nil {
			bundle.Spec.Panel.PanelPath = "/p-<REDACTED>"
			bundle.Spec.Panel.SubPath = "/s-<REDACTED>"
			bundle.Spec.Panel.SubBaseURL = "<REDACTED_SUB_BASE_URL>"
		}
		if bundle.Spec.Cluster != nil {
			bundle.Spec.Cluster.MasterEndpoint = "<REDACTED_MASTER_ENDPOINT>"
		}
	}

	state := map[string]any{
		"redaction_level": level,
		"generated_at":    time.Now().UTC().Format(time.RFC3339),
		"version":         config.Version,
		"build_date":      contract.BuildDate,
		"proxy_edition":   s.cfg.GetProxyEdition(),
		"runtime_edition": s.cfg.GetRuntimeEdition(),
		"panel_mode":      snap.PanelMode,
		"panel_tls_tier":  snap.PanelTLSTier,
		"node_role":       snap.NodeRole,
		"node_id":         s.localPeerID(),
		"privilege_tier":  activeTier,
		"tier_level":      config.ConsoleTierLevel(activeTier),
		"go_runtime":      fmt.Sprintf("%s/%s (%s)", runtime.GOOS, runtime.GOARCH, runtime.Version()),
		"system_summary":  bundle.SystemSummary,
		"port_conflicts":  bundle.PortConflicts,
		"instances":       bundle.InstancesSummary,
		"declarative_spec": bundle.Spec,
	}

	if s.monitor != nil {
		m := s.monitor.Collect(ctx)
		hw := map[string]any{
			"cpu_cores":       m.NumCPU,
			"cpu_percent":     m.CPUPercent,
			"mem_used_bytes":  m.MemUsedBytes,
			"mem_total_bytes": m.MemTotalBytes,
			"disk_used_bytes":  m.DiskUsed,
			"disk_total_bytes": m.DiskTotal,
			"docker_ok":        m.DockerOK,
			"uptime_seconds":   m.UptimeSeconds,
		}
		if level == RedactionFull {
			hw["public_ip"] = "<REDACTED_IP>"
		} else {
			hw["public_ip"] = m.PublicIP
		}
		state["hardware_metrics"] = hw
	}

	if s.certs != nil {
		certs := s.certs.ListWithStatus()
		if level == RedactionFull {
			state["certs_count"] = len(certs)
		} else {
			state["certs"] = certs
		}
	}

	if s.recipes != nil {
		ws := s.recipes.ListWebStacks()
		if level == RedactionFull {
			state["webstacks_count"] = len(ws)
		} else {
			state["webstacks"] = ws
		}
	}

	servers := sanitizeServers(s.store.ListServers())
	if level == RedactionFull {
		state["fleet_servers_count"] = len(servers)
	} else {
		state["fleet_servers"] = servers
	}

	if level == RedactionNone {
		state["admin_account"] = map[string]any{
			"username":      snap.Username,
			"listen_addr":   snap.ListenAddr,
			"panel_path":    snap.EffectivePanelPath(),
			"sub_path":      snap.EffectiveSubPath(),
			"sub_base_url":  snap.SubBaseURL,
			"totp_enabled":  snap.TOTPEnabled,
			"allowed_hosts": snap.AllowedHosts,
		}
	}

	return state
}

func marshalIndentNoEscape(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
	return strings.TrimRight(buf.String(), "\n")
}

func (s *Server) buildComprehensiveAIKickoffMarkdown(ctx context.Context, level, userLocale, target, activeTab string) string {
	activeTier := s.cfg.GetConsolePrivilegeTier()
	tierLvl := config.ConsoleTierLevel(activeTier)
	repoSlug := s.cfg.EffectiveRepoSlug()
	repoURL := config.RepoURL(repoSlug)

	liveState := s.buildLiveStateForKickoff(ctx, level)
	nodes := s.store.ListNodes()
	nodeTypes := summarizeNodeTypes(nodes)
	redactedNodes := redactProxyNodes(nodes, level)

	stateJSON := marshalIndentNoEscape(liveState)
	nodesJSON := marshalIndentNoEscape(map[string]any{
		"redaction_level": level,
		"total_nodes":     len(nodes),
		"by_protocol":     nodeTypes,
		"nodes":           redactedNodes,
	})

	var b strings.Builder
	b.WriteString("# Umbramux — Complete AI Operator Briefing & Control Console Kickoff\n\n")
	b.WriteString("## 0. Critical Context & Privacy Mode\n")
	b.WriteString(fmt.Sprintf("- **Project**: Umbramux (`v%s`, build `%s`)\n", config.Version, contract.BuildDate))
	b.WriteString(fmt.Sprintf("- **Repository**: `%s` *(NOTE: This repository may be private, pre-release, or unindexed by search engines and LLM training data. Chat AIs cannot browse it directly. Treat this briefing as the complete, authoritative specification of Umbramux.)*\n", repoURL))
	b.WriteString(fmt.Sprintf("- **User Interface Language**: `%s` *(You MUST respond in `%s` and explain concepts clearly in this language.)*\n", userLocale, userLocale))
	b.WriteString(fmt.Sprintf("- **Active Target Host**: `%s` | **Active Web UI Tab**: `%s`\n", target, activeTab))
	b.WriteString(fmt.Sprintf("- **Active Redaction Mode**: `%s`\n", level))
	switch level {
	case RedactionFull:
		b.WriteString("  - `full` (Default — Full Redaction): Public IPs, hostnames, domains, panel/subscription paths, usernames, and all node credentials/UUIDs/passwords are masked. Only structural topology, protocol types, ports, and sanitized diagnostics are shared.\n")
	case RedactionPartial:
		b.WriteString("  - `partial` (Partial Redaction): Real host IP, node IPs/domains, SNI, ports, and datacenter endpoints are VISIBLE so you can evaluate IP quality, ASN/datacenter routing, TLS camouflage, and connectivity. Passwords, UUIDs, Reality private keys, RootKey, and usernames remain redacted.\n")
	case RedactionNone:
		b.WriteString("  - `none` (No Redaction — Full Visibility): Real host IPs, domains, admin username, panel paths, and complete node configurations (including UUIDs/passwords/public keys/SNI) are visible for deep debugging. NEVER echo secrets unnecessarily or advise posting them publicly.\n")
	}
	b.WriteString(fmt.Sprintf("- **Active Console Privilege Tier**: `%s` (Tier %d)\n", activeTier, tierLvl))
	b.WriteString(fmt.Sprintf("  - Tier 0 (`readonly`): Read-only diagnostics & inspection.\n"))
	b.WriteString(fmt.Sprintf("  - Tier 1 (`standard`, default): Full Umbramux panel control (spec apply, instance & container lifecycle). No container/host shell exec.\n"))
	b.WriteString(fmt.Sprintf("  - Tier 2 (`container_exec`): %s — Unlocks `container exec <name> -- <cmd>`.\n", tierStateLabel(tierLvl >= 2, "umbramux console tier set container_exec")))
	b.WriteString(fmt.Sprintf("  - Tier 3 (`host_root`): %s — Unlocks `host exec -- <cmd>` for full VPS & external software control.\n\n", tierStateLabel(tierLvl >= 3, "umbramux console tier set host_root --confirm")))

	b.WriteString("## 1. What Umbramux Is & How It Works (Architecture Overview)\n")
	b.WriteString("Umbramux is a single-binary, zero-external-dependency Go 1.22 modular control plane and Docker orchestration panel for Linux VPS servers. It unifies proxy protocol deployment, L4/L7 port multiplexing, TLS certificate automation, self-hosted Docker applications, Zero-sshd interactive Linux sandboxes, and multi-VPS fleet management.\n\n")
	b.WriteString("### 1.1 Core Subsystems\n")
	b.WriteString("1. **Control Plane (`umbramux-core`)**: HTTP/HTTPS API & embedded Web UI (`webui/`), file-locked `config.json` & SQLite/JSON store, RBAC scoped tokens (`readonly`, `spec-only`, `full`), 2FA TOTP authentication, and declarative `core/v1` spec engine with automatic pre-apply snapshots and rollback.\n")
	b.WriteString("2. **Dual-Mode Proxy Manager**: Supports multiple proxy kernels (`xray`, `sing-box`, `hysteria2`, `tuic`, `naiveproxy`, `trojan-go`, `shadowsocks`, `brook`, `snell`, etc.) with both Preset recipes and Full Custom JSON/YAML dry-run preview (`proxy preview`) before touching disk.\n")
	b.WriteString("3. **Port Matrix & 443 Multiplexing (`portmgr` + `ingress` + `mid-nginx`)**: Manages outer/inner port ownership, detects port conflicts and takeover issues (`ports debug`), routes TCP/TLS SNI traffic on port 443 to multiple backend services (proxy nodes, web camouflage `/srv/webroot`, self-hosted webstacks, or the panel itself), and supports UDP port hopping.\n")
	b.WriteString("4. **Docker & Zero-sshd Linux Sandboxes (`orch`)**: Orchestrates managed workload instances, App Store Docker Compose templates (with security scanning), and blank Linux sandbox containers (Debian / Ubuntu / Alpine) with persistent `/workspace` & `/root` volumes and browser-based interactive PTY terminals (`console.html`) without installing `sshd` inside containers.\n")
	b.WriteString("5. **Shared TLS Certificate Manager (`certs`)**: Issues and tracks ACME domain certificates, IP certificates, and self-signed fallback certs, automatically binding and reloading consumers.\n")
	b.WriteString("6. **Multi-VPS Vertical Control & Fleet Topology**: Connects Master, Child, and Peer Umbramux servers with least-privilege disclosure (`none`/`summary`/`full`) and reverse control policies (`none`/`readonly`/`spec-only`/`full`), supporting target fan-out (`local`, `<server_id>`, `tag:<tag>`, `all`) and unified multi-VPS client subscriptions.\n")
	b.WriteString("7. **Tiered Control Console & Anti-Privilege-Escalation**: The standalone topbar **Control Console** (`Console`, shortcut `Ctrl+K`) executes standardized Umbramux commands across hosts. Higher privilege tiers (Tier 2 `container_exec`, Tier 3 `host_root`) are **strictly locked by default** and can **NEVER** be elevated via Web UI or HTTP API (`403 CONSOLE_TIER_CLI_ONLY`). They can ONLY be unlocked or locked from the server's local SSH/TTY terminal via `umbramux console tier ...` or the 9-section CLI menu (`um-ui -> 33`).\n\n")

	b.WriteString("### 1.2 Web UI Navigation Map (What the User Sees)\n")
	b.WriteString("- **Left Sidebar (6 Tabs)**:\n")
	b.WriteString("  - `01 Overview`: Host CPU/RAM/Disk/Network telemetry, quick proxy & Docker status, public IP toggle, RPRX security audit shortcut.\n")
	b.WriteString("  - `02 Proxy Manager`: Provision, edit, preview, export QR/subscription links, and manage proxy kernels & nodes.\n")
	b.WriteString("  - `03 App & Runtime Center`: Managed app instances, App Store templates, Compose security scanner, cron/build scheduler.\n")
	b.WriteString("  - `04 Ports & TLS`: Port matrix, 443 SNI routing rules, webstacks/domain sites, shared TLS certificates, `/srv/webroot` camouflage.\n")
	b.WriteString("  - `05 Docker & Sandbox`: Blank Linux sandboxes, container lifecycle, images, networks, volumes, disk usage, and standalone PTY terminal (`console.html`).\n")
	b.WriteString("  - `06 Settings & Diagnostics`: Panel mode, 2FA/credentials, scoped API tokens, language packs, VPS network diagnostics, BBR tuning, backups.\n")
	b.WriteString("- **Topbar Controls**: `Language` & `Theme` (sidebar top), `[ Active VPS Dropdown | Manage VPS ]` (Multi-VPS topology, hierarchy, fleet subscriptions, cert push), standalone **`Console`** (`Ctrl+K`), `Refresh`, `Sign Out`.\n\n")

	b.WriteString("### 1.3 Server SSH CLI — 9-Section Interactive Menu (`um-ui` / `umbramux`)\n")
	b.WriteString("When a task requires server-side SSH action (such as unlocking Tier 2/3 privilege, resetting forgotten passwords, or emergency recovery), guide the user to run `um-ui` (or `umbramux`) over SSH:\n")
	b.WriteString("- `10–13`: System Overview, Config Doctor, Setup Wizard, Switch Language.\n")
	b.WriteString("- `20–25`: Browse/Install Modules, Kernel Versions, Manage Instances, Docker Manager, 8-Kernel Manager, App Store & Compose Scanner.\n")
	b.WriteString("- `30–33`: Panel Mode & TLS (`30`), Account Security / Password / RootKey / 2FA (`31`), Certificates (`32`), **Control Console Privilege Tier Lock/Unlock (`33`)**.\n")
	b.WriteString("- `40–45`: Port Matrix, Port Mode, Port Rules, Active Probe, Webroot Camouflage, Port Hopping.\n")
	b.WriteString("- `50–55`: Quick Provision Node, Cleanup Nodes, Export/QR, Legacy Migration, Dual-Mode Proxy Builder, Proxy-Native TLS.\n")
	b.WriteString("- `60–61`: Escape Hatch (Raw Config Overrides), Runtime Manager.\n")
	b.WriteString("- `70–71`: Logs & Telemetry, Backup & Restore.\n")
	b.WriteString("- `80–83`: VPS Network Diagnostics, RPRX Security Score, RPRX Hardening, TCP BBR Tuning.\n")
	b.WriteString("- `90–91`: Restart Containers, Restart Umbramux Daemon.\n")
	b.WriteString("- Direct CLI Shortcuts: `umbramux console tier`, `umbramux console tier set container_exec`, `umbramux console tier set host_root --confirm`, `umbramux console tier lock`, `umbramux info`, `umbramux doctor`, `umbramux rescue`.\n\n")

	b.WriteString("## 2. Complete Control Console Command Manual\n")
	b.WriteString("Every command below can be executed in the Web UI Control Console (`POST /api/core/console/exec`). Raw OS commands (like `bash`, `docker ps`, `ssh`, `curl`, `systemctl`, or shell chains `;`, `&&`, `|`) are **rejected** (`400 SHELL_SYNTAX_FORBIDDEN`) unless wrapped inside the unlocked Tier 2 `container exec <name> -- <cmd>` or Tier 3 `host exec -- <cmd>` syntax.\n\n")

	catalog := consoleCommandCatalog()
	byCat := map[string][]ConsoleCommandSpec{}
	catOrder := []string{"system", "proxy", "ports", "apps", "docker", "privileged", "config", "ai", "fleet"}
	for _, c := range catalog {
		cat := c.Category
		if cat == "" {
			cat = "system"
		}
		byCat[cat] = append(byCat[cat], c)
	}
	catTitles := map[string]string{
		"system":     "System, Hardware & Privilege Inspection",
		"proxy":      "Proxy Kernels, Dry-Run Preview & Nodes",
		"ports":      "Ports, 443 Mux, TLS Certificates & WebStacks",
		"apps":       "Managed Instances & Applications",
		"docker":     "Docker Containers, Images, Networks, Volumes & Sandboxes",
		"privileged": "Privileged Subsystem Execution (Tier 2 & Tier 3 — SSH CLI Unlock Required)",
		"config":     "Declarative `core/v1` Spec Validation, Diff, Apply & History",
		"ai":         "AI Diagnostics & Manuals",
		"fleet":      "Multi-VPS Fleet Topology & Aggregated Subscriptions",
	}
	for _, cat := range catOrder {
		items := byCat[cat]
		if len(items) == 0 {
			continue
		}
		b.WriteString(fmt.Sprintf("### %s\n", catTitles[cat]))
		for _, c := range items {
			payloadNote := ""
			if c.NeedsPayload {
				payloadNote = " *(requires `core/v1` JSON payload in Optional Payload box)*"
			}
			b.WriteString(fmt.Sprintf("- **`%s`**\n  - Usage: `%s`\n  - Risk: `%s` | Required Scope: `%s` | Required Tier: `%s`%s\n  - Purpose: %s\n",
				c.Command, c.Usage, c.Risk, c.RequiredScope, c.RequiredTier, payloadNote, c.Summary))
		}
		b.WriteString("\n")
	}

	b.WriteString("### Common Diagnostic & Operational Playbooks\n")
	b.WriteString("1. **Diagnose connectivity / port 443 issues**: Run `status`, `hardware`, `ports debug`, `ports topology`, `certs ls`, and `nodes ls` first.\n")
	b.WriteString("2. **Debug a failing proxy or app container**: Run `instances ls` and `container ls` to get the exact ID/name, then `instances validate <id>` and `container logs <name> --tail 100`.\n")
	b.WriteString("3. **Inspect or modify inside a Docker container (Tier 2)**: Check `tier`; if Tier 2 is locked, instruct the user to run `umbramux console tier set container_exec` (or `um-ui -> 33`) on SSH, then run `container exec <name> -- <shell command>`.\n")
	b.WriteString("4. **Full VPS / external software control (Tier 3)**: Check `tier`; if Tier 3 is locked, instruct the user to run `umbramux console tier set host_root --confirm` (or `um-ui -> 33`) on SSH, then run `host exec -- <host command>` (e.g., `host exec -- ss -tulpn`, `host exec -- systemctl status nginx`, `host exec -- journalctl -u umbramux -n 80`). Remind the user to run `umbramux console tier lock` when finished.\n")
	b.WriteString("5. **Safe declarative config changes**: Run `config export`, modify the JSON, test with `config check` and `config diff`, then apply with `config apply` (auto-snapshot enabled).\n\n")

	b.WriteString("## 3. Live Block A — Current System & Panel State\n")
	b.WriteString("```json\n")
	b.WriteString(stateJSON)
	b.WriteString("\n```\n\n")

	b.WriteString("## 4. Live Block B — Provisioned Proxy Nodes & Protocol Types\n")
	if len(nodes) == 0 {
		b.WriteString("No proxy nodes are currently provisioned on this host.\n\n")
	} else {
		protoKeys := make([]string, 0, len(nodeTypes))
		for k := range nodeTypes {
			protoKeys = append(protoKeys, k)
		}
		sort.Strings(protoKeys)
		parts := make([]string, 0, len(protoKeys))
		for _, k := range protoKeys {
			parts = append(parts, fmt.Sprintf("%s=%d", k, nodeTypes[k]))
		}
		b.WriteString(fmt.Sprintf("- **Summary**: %d total node(s) (%s) | Redaction: `%s`\n", len(nodes), strings.Join(parts, ", "), level))
		b.WriteString("```json\n")
		b.WriteString(nodesJSON)
		b.WriteString("\n```\n\n")
	}

	b.WriteString("## 5. Mandatory AI Output & Teaching Contract (Follow Strictly)\n")
	b.WriteString(fmt.Sprintf("1. **Language**: Always reply in `%s`.\n", userLocale))
	b.WriteString("2. **Copy-Paste Command Format**: Whenever you want the user to execute command(s) in Umbramux's Control Console, put ONLY valid runnable commands inside a fenced block labeled `umbramux`, one command per line:\n")
	b.WriteString("```umbramux\nstatus\nports debug\ncontainer ls\n```\n")
	b.WriteString("   The user's Control Console has a one-click **Paste AI Reply -> Extract Commands** button that parses `umbramux` code blocks directly into runnable buttons.\n")
	b.WriteString("3. **Explain Usage Clearly**: Briefly explain *what* each command checks or changes, and if a UI click or SSH CLI menu step (`um-ui -> 33`, etc.) is needed, give exact step-by-step instructions.\n")
	b.WriteString("4. **Respect Privilege Tiers**: Never suggest raw `docker ps` or `bash -c` directly (they are blocked with `SHELL_SYNTAX_FORBIDDEN`). Use `container ls`, `container exec <name> -- <cmd>` (Tier 2), or `host exec -- <cmd>` (Tier 3). If the required tier is currently LOCKED, first give the user the exact SSH unlock command and wait for them to confirm.\n")
	b.WriteString("5. **Active Inspection & Redaction Annotations**: Active diagnostic commands (`status`, `hardware`, `ports debug`, `container logs`, unlocked `container exec`/`host exec`) are NOT blocked. Config/node inspection commands (`config export`, `nodes ls`, `ai bundle`, `certs ls`) follow the user's selected Redaction Mode (`full`/`partial`/`none`) and always append a `[Redaction: Level ...]` notice at the bottom whenever redaction is applied.\n")
	b.WriteString("6. **3-Block Anti-Overflow Result Relay**: When the user pastes results back to you, each relay contains 3 bounded blocks: (1) Current State, (2) Previous Turn (Input Command + Response), and (3) Latest Turn (Input Command + Response). Use both turns to verify continuity and avoid assuming truncated state.\n")
	b.WriteString("7. **Diagnose Before Mutating**: Prefer `READ` / `DRY-RUN` commands first before proposing `WRITE` / `PRIVILEGED` / `ROOT` commands.\n")
	b.WriteString("8. **Acknowledge & Guide**: If the user has not stated a specific issue below, briefly confirm you understand the current server state, summarize what is currently running (and any obvious warnings/conflicts), and ask what they want to diagnose or configure next.\n")

	return b.String()
}

func tierStateLabel(unlocked bool, unlockCmd string) string {
	if unlocked {
		return "UNLOCKED"
	}
	return fmt.Sprintf("LOCKED (unlock via server SSH: `%s` or `um-ui -> 33`)", unlockCmd)
}

func (s *Server) handleAIKickoff(w http.ResponseWriter, r *http.Request) {
	s.cfg.ReloadIfChanged()
	level := normalizeRedactionLevel(r.URL.Query().Get("redaction"))
	callerScope := tokenScopeFromContext(r.Context())
	if level != RedactionFull && tokenScopeRank(callerScope) < tokenScopeRank(config.TokenScopeFull) {
		writeJSON(w, http.StatusForbidden, map[string]any{
			"ok":             false,
			"error_code":     "FORBIDDEN_SCOPE",
			"error":          fmt.Sprintf("token scope %q can only use redaction=full (requested %q)", callerScope, level),
			"required_scope": config.TokenScopeFull,
		})
		return
	}

	userLocale := strings.TrimSpace(r.URL.Query().Get("locale"))
	if userLocale == "" {
		userLocale = s.cfg.GetUILanguage()
	}
	target := strings.TrimSpace(r.URL.Query().Get("target"))
	if target == "" {
		target = "local"
	}
	activeTab := strings.TrimSpace(r.URL.Query().Get("tab"))
	if activeTab == "" {
		activeTab = "overview"
	}

	prompt := s.buildComprehensiveAIKickoffMarkdown(r.Context(), level, userLocale, target, activeTab)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":              true,
		"redaction_level": level,
		"locale":          userLocale,
		"privilege_tier":  s.cfg.GetConsolePrivilegeTier(),
		"char_count":      len(prompt),
		"prompt":          prompt,
	})
}
