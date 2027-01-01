package cli

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/umbramux/umbramux/i18n"
	"github.com/umbramux/umbramux/umbramux-core/backup"
	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/netutil"
)

func (a *App) menuPortMatrix() {
	entries := a.PortMgr.Matrix()
	fmt.Println("======================== Super Port Matrix v3 ===============================")
	fmt.Printf("  %-6s %-4s %-10s %-5s %-24s %-16s %s\n", "PORT", "PROT", "MODE", "RULES", "DEFAULT", "OWNERS", "CONFLICTS")
	fmt.Println("-----------------------------------------------------------------------------")
	for _, e := range entries {
		confStr := "none"
		if len(e.Conflicts) > 0 {
			confStr = fmt.Sprintf("⚠️ %d (%s)", len(e.Conflicts), e.Conflicts[0].InstanceID)
		}
		defStr := e.DefaultAction
		if e.DefaultTarget != "" {
			defStr += " -> " + e.DefaultTarget
		}
		owners := strings.Join(e.ActualOwners, ",")
		if owners == "" {
			owners = "-"
		}
		fmt.Printf("  %-6d %-4s %-10s %-5d %-24s %-16s %s\n",
			e.Port, strings.ToUpper(e.Protocol), e.Mode, e.RuleCount, defStr, owners, confStr)
	}
	fmt.Println("=============================================================================")
}

func (a *App) menuSetPortMode(r *bufio.Reader) {
	a.menuPortMatrix()
	portStr := prompt(r, "Target port number (e.g. 443 / 80 / 8443; enter 'd' to delete a port policy): ")
	if strings.EqualFold(portStr, "d") {
		p, _ := strconv.Atoi(prompt(r, "Port number to delete: "))
		pr := prompt(r, "Protocol (tcp / udp, default tcp): ")
		if pr == "" {
			pr = "tcp"
		}
		if err := a.Store.DeletePortPolicy(p, pr); err != nil {
			fmt.Println("Delete failed: ", err)
		} else {
			_ = a.PortMgr.SyncOuterRouter(context.Background())
			fmt.Printf("✓ Deleted policy %d/%s and synced outer router.\n", p, pr)
		}
		return
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		fmt.Println("Invalid port number.")
		return
	}
	proto := prompt(r, "Protocol (tcp / udp, default tcp): ")
	if proto == "" {
		proto = "tcp"
	}
	fmt.Println("  1. " + "Mode 1: Direct Passthrough (direct) — Single container binds port directly")
	fmt.Println("  2. " + "Mode 2: Rule Multiplex (mux) — 1-to-1 domain SNI/Host routing with independent fallback")
	fmt.Println("  3. " + "Mode 3: Expert Raw (raw) — Inject raw Nginx directives for this port")
	var mode model.PortTakeoverMode
	switch prompt(r, "Select mode [1-3]: ") {
	case "1", "01":
		mode = model.PortModeDirect
	case "2", "02":
		mode = model.PortModeMux
	case "3", "03":
		mode = model.PortModeRaw
	default:
		fmt.Println("Invalid selection.")
		return
	}
	bypassInst := ""
	defAct := ""
	defTarget := ""
	if mode == model.PortModeDirect {
		bypassInst = prompt(r, "Direct instance ID (optional): ")
	} else {
		defAct = prompt(r, "Unmatched fallback (default_backend / mid_nginx / external_site / drop, blank=mid_nginx): ")
		if defAct == "default_backend" || defAct == "external_site" || defAct == "internal_http" {
			defTarget = prompt(r, "Fallback target instance ID or host:port: ")
		}
	}
	pol, err := a.PortMgr.SetPortMode(port, proto, mode, bypassInst, defAct, defTarget, true)
	if err != nil {
		fmt.Println("Update failed: ", err)
		return
	}
	if mode == model.PortModeRaw {
		snip := prompt(r, "Custom Nginx snippet for this port (blank to configure later in [42] -> 4): ")
		if snip != "" {
			pol, _ = a.PortMgr.SetPortCustomSnippet(port, proto, snip)
		}
	}
	fmt.Printf("✓ Updated %d/%s -> %s (default: %s). Preview & apply via [42].\n",
		pol.Port, pol.Protocol, pol.Mode, pol.DefaultAction)
}

func (a *App) menuPortRulesAndApply(r *bufio.Reader) {
	for {
		gw := a.PortMgr.GetGatewayConfig()
		fmt.Println("\n------------------------------------------------------------------")
		fmt.Printf("  %s [42] | %s: %s\n",
			"Host Outer Port Manager v3 Rules & Expert Config",
			"Gateway Config Mode", gw.Mode)
		fmt.Println("------------------------------------------------------------------")
		fmt.Println("  1. " + "Add routing rule (L4 proxy / 443 L7 https_proxy web app / panel / socket / drop)")
		fmt.Println("  2. " + "Reorder rule execution priority")
		fmt.Println("  3. " + "Delete routing rule")
		fmt.Println("  4. " + "Expert Config Mode (managed / hybrid snippets / raw_override nginx.conf)")
		fmt.Println("  5. " + "Preview compiled nginx.conf before applying")
		fmt.Println("  6. " + "Apply, auto-arbitrate port conflicts, run nginx -t & hot-reload")
		fmt.Println("  7. " + "Show current Super Port Matrix")
		fmt.Println("  0. " + "Back to Main Menu")

		switch strings.ToLower(prompt(r, "Select [1-7 / 0 Back]: ")) {
		case "0", "00", "q", "":
			return
		case "1", "01":
			if targets := a.Orch.InternalTargets(); len(targets) > 0 {
				fmt.Println("  " + "Available umbramux-net internal targets:")
				for _, t := range targets {
					fmt.Printf("    - %-18s -> %s [%s]\n", t.InstanceID, t.Address, t.UISchema)
				}
			}
			port, _ := strconv.Atoi(prompt(r, "Port (default 443): "))
			if port <= 0 {
				port = 443
			}
			proto := prompt(r, "Protocol (tcp / udp, default tcp): ")
			if proto == "" {
				proto = "tcp"
			}
			name := prompt(r, "Rule name: ")
			prio, _ := strconv.Atoi(prompt(r, "Priority number (lower runs first, blank=append): "))
			sni := prompt(r, "Match — TLS SNI / domain (supports *.single & **.multi wildcards): ")
			path := prompt(r, "Match — HTTP path prefix (optional, e.g. /ws or /api): ")
			allowRaw := prompt(r, "Match — Allowed source CIDRs (optional, comma-separated): ")
			tType := prompt(r, "Target type (instance / mid_nginx / https_proxy / panel_backend / unix_socket / internal_http / external_site / drop): ")
			target := prompt(r, "Target value (e.g. xray-main or my-blog:8080; optional for drop/panel_backend): ")
			var cidrs []string
			for _, c := range strings.Split(allowRaw, ",") {
				if s := strings.TrimSpace(c); s != "" {
					cidrs = append(cidrs, s)
				}
			}
			pol, err := a.PortMgr.AddRule(port, proto, model.PortRule{
				Name: name, Enabled: true, Priority: prio, SNI: sni, HTTPHost: sni, HTTPPath: path,
				SourceCIDRs: cidrs, TargetType: tType, Target: target,
			})
			if err != nil {
				fmt.Println("Add rule failed: ", err)
			} else {
				fmt.Printf("✓ Added ordered rule to %d/%s (%d rules total)\n", pol.Port, pol.Protocol, len(pol.Rules))
			}
			a.pauseSubmenu(r)
		case "2", "02":
			port, _ := strconv.Atoi(prompt(r, "Port (default 443): "))
			if port <= 0 {
				port = 443
			}
			proto := prompt(r, "Protocol (tcp/udp, default tcp): ")
			if proto == "" {
				proto = "tcp"
			}
			pol, ok := a.Store.GetPortPolicy(port, proto)
			if !ok || len(pol.Rules) == 0 {
				fmt.Println("No rules found on that port.")
			} else {
				for _, ru := range pol.Rules {
					fmt.Printf("  prio=%-4d id=%-14s sni=%-22s type=%-14s target=%s\n", ru.Priority, ru.ID, ru.SNI, ru.TargetType, ru.Target)
				}
				orderRaw := prompt(r, "Enter rule IDs in desired priority order (comma-separated): ")
				if orderRaw != "" {
					var ids []string
					for _, s := range strings.Split(orderRaw, ",") {
						if t := strings.TrimSpace(s); t != "" {
							ids = append(ids, t)
						}
					}
					if _, err := a.PortMgr.ReorderRules(port, proto, ids); err != nil {
						fmt.Println("Reorder failed: ", err)
					} else {
						fmt.Println("✓ " + "Rule priority order updated!")
					}
				}
			}
			a.pauseSubmenu(r)
		case "3", "03":
			port, _ := strconv.Atoi(prompt(r, "Port: "))
			proto := prompt(r, "Protocol (tcp/udp): ")
			rid := prompt(r, "Rule ID: ")
			if _, err := a.PortMgr.DeleteRule(port, proto, rid); err != nil {
				fmt.Println("Delete failed: ", err)
			} else {
				_ = a.PortMgr.SyncOuterRouter(context.Background())
				fmt.Println("✓ Deleted rule and synced outer router: ", rid)
			}
			a.pauseSubmenu(r)
		case "4", "04":
			fmt.Println("  1. " + "managed      — Purely compiled from ordered rules [Default]")
			fmt.Println("  2. " + "hybrid       — Ordered rules + custom stream/http snippets")
			fmt.Println("  3. " + "raw_override — Full expert nginx.conf file override (still validated via nginx -t)")
			fmt.Println("  0. " + "Cancel")
			switch strings.ToLower(prompt(r, "Select mode [1-3 / 0 cancel]: ")) {
			case "1", "01":
				gw.Mode = "managed"
				_, _ = a.PortMgr.SetGatewayConfig(gw)
				fmt.Println("✓ " + "Switched back to managed mode.")
			case "2", "02":
				gw.Mode = "hybrid"
				ss := prompt(r, "Global stream{} snippet (blank to keep): ")
				hs := prompt(r, "Global http{} snippet (blank to keep): ")
				if ss != "" {
					gw.GlobalStreamSnippet = ss
				}
				if hs != "" {
					gw.GlobalHTTPSnippet = hs
				}
				if _, err := a.PortMgr.SetGatewayConfig(gw); err != nil {
					fmt.Println("Failed: ", err)
				} else {
					fmt.Println("✓ " + "Enabled hybrid expert snippet mode.")
				}
			case "3", "03":
				fp := prompt(r, "Path to full custom nginx.conf file: ")
				raw, err := os.ReadFile(fp)
				if err != nil {
					fmt.Println("Read failed: ", err)
				} else {
					gw.Mode = "raw_override"
					gw.RawConfig = string(raw)
					if _, sErr := a.PortMgr.SetGatewayConfig(gw); sErr != nil {
						fmt.Println("Save failed: ", sErr)
					} else {
						fmt.Println("✓ " + "Loaded raw_override config; press 6 to validate via nginx -t & apply.")
					}
				}
			}
			a.pauseSubmenu(r)
		case "5", "05":
			cfgText, bindings := a.PortMgr.PreviewConfig()
			fmt.Printf("Bindings: %+v\n------------------------------------------------------------------\n%s\n", bindings, cfgText)
			a.pauseSubmenu(r)
		case "6", "06":
			arb := !strings.EqualFold(prompt(r, "Auto-arbitrate host port conflicts by moving conflicting containers to internal Docker forwarding (kernel configs untouched)? [Y/n]: "), "n")
			res, err := a.PortMgr.Apply(context.Background(), arb, true)
			if err != nil {
				fmt.Println("Apply failed: ", err)
			} else {
				fmt.Printf("✓ Applied! Engine=%s | Managed ports=%d | Arbitrated=%v | Valid=%v | Reloaded=%v\n", res.Engine, len(res.ManagedPorts), res.Demoted, res.Validation.Valid, res.Reloaded)
			}
			a.pauseSubmenu(r)
		case "7", "07":
			a.menuPortMatrix()
			a.pauseSubmenu(r)
		default:
			fmt.Println("Invalid selection.")
		}
	}
}

func (a *App) menuActiveProbeWidget(r *bufio.Reader) {
	hrsStr := prompt(r, "Observation window in hours (default 24): ")
	hrs, _ := strconv.Atoi(hrsStr)
	if hrs <= 0 {
		hrs = 24
	}
	assess := a.PortMgr.AssessActiveProbes(hrs)
	fmt.Print(assess.RenderWidgetLang(a.Cfg.GetCLILanguage()))
}

func (a *App) menuWebroot(r *bufio.Reader) {
	for _, t := range a.Ingress.Templates() {
		fmt.Printf("  - %-16s %s\n", t.ID, t.Name)
	}
	tid := prompt(r, "Template ID to apply (blank to return): ")
	if tid == "" {
		return
	}
	title := prompt(r, "Site title (blank for default): ")
	out, err := a.Ingress.ApplyTemplate(tid, title)
	if err != nil {
		fmt.Println("Apply failed: ", err)
		return
	}
	fmt.Println("✓ Camouflage homepage written to: ", out)
}

func (a *App) menuLogsAndTelemetry(r *bufio.Reader) {
	m := a.Monitor.Collect(context.Background())
	fmt.Printf("Host: %s | IP: %s | CPU: %.2f%% | RAM: %d/%dMB | Disk: %.2f/%.2fGB | Rx/Tx: %d/%d B/s\n",
		m.Hostname, m.PublicIP, m.CPUPercent,
		m.MemUsedBytes/1024/1024, m.MemTotalBytes/1024/1024,
		float64(m.DiskUsed)/1024/1024/1024, float64(m.DiskTotal)/1024/1024/1024,
		m.NetRxBytesSec, m.NetTxBytesSec)
	for _, c := range m.Containers {
		fmt.Printf("  - %-22s [%s] CPU=%s MEM=%s NET=%s\n", c.Name, c.State, c.CPUPercent, c.MemUsage, c.NetIO)
	}
	id := prompt(r, "\nInspect container logs (instance/container name, blank to return): ")
	if id == "" {
		return
	}
	filter := prompt(r, "Keyword filter (optional): ")
	out, err := a.Orch.Logs(context.Background(), id, 100, filter)
	if err != nil {
		fmt.Println("Failed to read logs: ", err)
		return
	}
	fmt.Println(out)
}

func (a *App) menuBackupRestore(r *bufio.Reader) {
	act := prompt(r, "Action (export / restore): ")
	switch act {
	case "export":
		defPath := filepath.Join(a.Cfg.DataDir, fmt.Sprintf("umbramux-backup-%s.tar.gz", time.Now().Format("20060102-150405")))
		out := prompt(r, fmt.Sprintf("Output archive path (default %s): ", defPath))
		if out == "" {
			out = defPath
		}
		n, err := backup.ExportBackup(a.Cfg.DataDir, out)
		if err != nil {
			fmt.Println("Backup failed: ", err)
			return
		}
		fmt.Printf("✓ Exported %d file(s) to %s\n", n, out)
	case "restore":
		in := prompt(r, "Archive path (.tar.gz): ")
		n, err := backup.RestoreBackup(in, a.Cfg.DataDir)
		if err != nil {
			fmt.Println("Restore failed: ", err)
			return
		}
		fmt.Printf("✓ Restored %d file(s) into %s (restart daemon via [91])\n", n, a.Cfg.DataDir)
	}
}

func (a *App) menuRPRXScore() {
	fmt.Println("Running 6-Dimension Exposure Risk Score Evaluation...")
	var rep featureRiskReport
	if _, err := a.callFeature(context.Background(), "GET", "security/rprx-score", nil, nil, &rep); err != nil {
		fmt.Println("Unavailable: ", err)
		return
	}
	isEN := i18n.Normalize(a.Cfg.GetCLILanguage()) == "en"

	levelLabel := rep.LevelLabel
	threshNote := rep.ThresholdNote
	if isEN {
		levelMap := map[string]string{
			"low":      "Low Risk (Green - Safe Baseline)",
			"moderate": "Moderate Risk (Yellow - Watch Sensitive Periods)",
			"high":     "High Risk (Orange - Hardening Recommended)",
			"critical": "Critical Risk (Red - High Block Probability)",
		}
		if v, ok := levelMap[rep.Level]; ok {
			levelLabel = v
		}
		threshNote = "Normal dynamic block threshold is ~80-100 pts; during sensitive periods it can drop to 40-50 pts. Aim for <=30 pts via [82]."
	}

	fmt.Println("------------------------------------------------------------------")
	fmt.Printf("  %s: %d / %d  [%s]\n", "Exposure Total Risk Score", rep.TotalScore, rep.MaxPossible, levelLabel)
	fmt.Println("  Inspiration: Scoring methodology inspired by RPRX & the XTLS community.")
	if rep.Geo != nil {
		fmt.Printf("  %s: %s | ASN: %s %s (%s)\n", "Public IP", rep.PublicIP, rep.Geo.ASN, rep.Geo.Org, rep.Geo.CountryCode)
	}
	fmt.Printf("  %s: %s\n", "Note", threshNote)
	fmt.Println("------------------------------------------------------------------")
	itemNamesEN := map[string]string{
		"hot_dc":                "Hot Proxy Datacenter ASN",
		"plaintext_panel":       "Plaintext HTTP Panel Exposure",
		"no_ban_cn":             "Server-Side CN/Private Blocking",
		"cn_ssh_login":          "Direct Mainland China SSH Login",
		"camouflage_port_flaw":  "Port 443 & SNI Camouflage Quality",
		"fingerprint_transport": "Client uTLS Fingerprint & Transport",
	}
	for i, it := range rep.Items {
		mark := "OK "
		if it.Triggered {
			mark = fmt.Sprintf("+%-2d", it.Score)
		} else if it.Indeterminate {
			mark = " ? "
		}
		name := it.Name
		detail := it.Detail
		remed := it.Remediation
		if isEN {
			if enName, ok := itemNamesEN[it.ID]; ok {
				name = enName
			}
			if !it.Triggered && !it.Indeterminate {
				detail = "Compliant (0 risk points)"
			} else if it.Indeterminate {
				detail = "Indeterminate (offline or GeoIP lookup unavailable)"
			} else {
				detail = rprxTriggeredDetailEN(it.ID, it.Score, rep.Geo)
				remed = rprxRemediationEN(it.ID)
			}
		}
		fmt.Printf("  %d) [%s/%2d] %-35s | %s\n", i+1, mark, it.MaxPoints, name, detail)
		if it.Triggered && remed != "" {
			fmt.Printf("     ↳ %s: %s\n", "Advice", remed)
		}
	}
}

func rprxTriggeredDetailEN(id string, score int, geo *featureIPGeoInfo) string {
	switch id {
	case "hot_dc":
		if geo != nil {
			return fmt.Sprintf("High-scrutiny proxy datacenter detected (%s %s)", geo.ASN, geo.Org)
		}
		return "High-scrutiny proxy datacenter ASN detected"
	case "plaintext_panel":
		return "External panel is exposed over plaintext HTTP"
	case "no_ban_cn":
		return "One or more proxy instances lack China/private outbound blocking rules"
	case "cn_ssh_login":
		return "Recent direct SSH login(s) detected from Mainland China IP"
	case "camouflage_port_flaw":
		return fmt.Sprintf("Non-443 port or weak/bare-IP SNI camouflage detected (+%d)", score)
	case "fingerprint_transport":
		return "Missing browser uTLS fingerprint or legacy insecure transport parameter"
	default:
		return fmt.Sprintf("Risk factor triggered (+%d)", score)
	}
}

func rprxRemediationEN(id string) string {
	switch id {
	case "hot_dc":
		return "Datacenter ASN cannot be changed in software; keep all other 5 dimensions at 0 via [82]."
	case "plaintext_panel":
		return "Run [82] -> 1 (localhost 127.0.0.1) or 2 (enable self-signed HTTPS)."
	case "no_ban_cn":
		return "Run [82] -> 3 to inject CN + private IP outbound block rules into all proxy instances."
	case "cn_ssh_login":
		return "Always connect to SSH via an encrypted proxy node or bastion host, not direct Mainland IP."
	case "camouflage_port_flaw":
		return "Use port 443 and pick a nearby TLS 1.3 + H2 SNI verified via [82] -> 4."
	case "fingerprint_transport":
		return "Set a modern uTLS fingerprint (e.g. chrome) and migrate away from legacy XTLS/AlterID."
	default:
		return "Review hardening toolbox in [82]."
	}
}

func (a *App) menuRPRXHardening(r *bufio.Reader) {
	for {
		fmt.Println("\n------------------------------------------------------------------")
		fmt.Println("  " + "Exposure Risk Hardening Toolbox [82]")
		fmt.Println("  " + "Scoring methodology inspired by RPRX & the XTLS community.")
		fmt.Println("------------------------------------------------------------------")
		fmt.Println("  1. " + "Lock panel strictly to localhost 127.0.0.1 (eliminates +50 plaintext panel risk)")
		fmt.Println("  2. " + "Enable self-signed HTTPS on random high port (eliminates +50 plaintext panel risk)")
		fmt.Println("  3. " + "Inject CN + private IP outbound block rules into all proxy instances (eliminates +40 risk)")
		fmt.Println("  4. " + "Probe candidate REALITY SNI domain (verifies TLS 1.3 + H2 + RTT)")
		fmt.Println("  0. " + "Back to Main Menu")

		switch strings.ToLower(prompt(r, "Select [1-4 / 0 Back]: ")) {
		case "0", "00", "q", "":
			return
		case "1", "01":
			if _, err := a.callFeature(context.Background(), "POST", "security/harden/panel-localhost", nil, nil, nil); err != nil {
				fmt.Println("Failed: ", err)
			} else {
				fmt.Println("✓ " + "Switched panel to 127.0.0.1 localhost mode. Restart via [91] to apply.")
			}
			a.pauseSubmenu(r)
		case "2", "02":
			var resp struct {
				CertPath string `json:"cert_path"`
			}
			if _, err := a.callFeature(context.Background(), "POST", "security/harden/panel-https", nil, nil, &resp); err != nil {
				fmt.Println("Failed: ", err)
			} else {
				fmt.Println("✓ " + "Configured self-signed HTTPS cert for panel: " + resp.CertPath)
			}
			a.pauseSubmenu(r)
		case "3", "03":
			var resp struct {
				UpdatedInstances []string `json:"updated_instances"`
			}
			if _, err := a.callFeature(context.Background(), "POST", "security/harden/ban-cn", nil, nil, &resp); err != nil {
				fmt.Println("Failed: ", err)
			} else if len(resp.UpdatedInstances) == 0 {
				fmt.Println("All active proxy instances already block CN/private traffic.")
			} else {
				fmt.Println("✓ " + "Injected CN block rules (restart via [90] to apply): " + strings.Join(resp.UpdatedInstances, ", "))
			}
			a.pauseSubmenu(r)
		case "4", "04":
			dom := prompt(r, "Enter candidate REALITY SNI domain (e.g. www.microsoft.com or dl.google.com): ")
			var res featureSNIProbeResult
			if _, err := a.callFeature(context.Background(), "GET", "security/probe-sni", map[string]string{"domain": dom}, nil, &res); err != nil {
				fmt.Println("Failed: ", err)
			} else {
				fmt.Printf("  Domain=%s | Reachable=%v | TLS1.3=%v | ALPN=%s | RTT=%dms | Suitable=%v\n  %s\n",
					res.Domain, res.Reachable, res.TLS13, res.ALPN, res.RTTMs, res.Suitable, res.Message)
			}
			a.pauseSubmenu(r)
		default:
			fmt.Println("Invalid selection.")
		}
	}
}

func (a *App) menuBBRTuning(r *bufio.Reader) {
	var st featureBBRStatus
	if _, err := a.callFeature(context.Background(), "GET", "security/bbr", nil, nil, &st); err != nil {
		fmt.Println("Unavailable: ", err)
		return
	}
	fmt.Println("------------------------------------------------------------------")
	fmt.Printf("  OS / Kernel   : %s / %s\n", st.OS, st.Kernel)
	fmt.Printf("  TCP Congestion: %s (BBR=%v)\n", st.CurrentCongestion, st.BBREnabled)
	fmt.Printf("  Default Qdisc : %s\n", st.DefaultQdisc)
	if len(st.AvailableCongestions) > 0 {
		fmt.Printf("  Available CC  : %s\n", strings.Join(st.AvailableCongestions, ", "))
	}
	fmt.Printf("  Sysctl File   : %s\n", st.SysctlConfigPath)
	fmt.Println("------------------------------------------------------------------")
	if st.BBREnabled && strings.EqualFold(st.DefaultQdisc, "fq") {
		fmt.Println("  ✓ " + "TCP BBR and fq qdisc are already active!")
		if !strings.EqualFold(prompt(r, "Re-apply optimized BBR + socket buffer sysctl profile anyway? [y/N]: "), "y") {
			return
		}
	} else {
		if strings.EqualFold(prompt(r, "Enable TCP BBR + fq + network buffer optimization now? [Y/n]: "), "n") {
			return
		}
	}
	var res featureBBRApplyResult
	if _, err := a.callFeature(context.Background(), "POST", "security/bbr/enable", nil, nil, &res); err != nil {
		fmt.Println("Failed to enable BBR: ", err)
		return
	}
	fmt.Printf("  ✓ %s (CC=%s, qdisc=%s, file=%s)\n",
		"TCP BBR tuning applied!",
		res.After.CurrentCongestion, res.After.DefaultQdisc, res.ConfigPath)
}

func (a *App) menuVPSDiagnostics(r *bufio.Reader) {
	ctx := context.Background()

	for {
		var disc featureDisclaimerResp
		_, _ = a.callFeature(ctx, "GET", "diagnostics/disclaimer", nil, nil, &disc)
		fmt.Println("\n==================================================================")
		fmt.Println("  " + "VPS Diagnostics & Network Quality Hub [80] (Free Auxiliary Helper)")
		fmt.Println("==================================================================")
		if disc.Disclaimer != "" {
			fmt.Println("  " + disc.Disclaimer)
		}
		fmt.Println("------------------------------------------------------------------")
		fmt.Println("  1. " + "IP Quality & BGP Report (RDAP Native/Broadcast + RIPE BGP + Free Risk + 24h Cache)")
		fmt.Println("  2. " + "Streaming & AI Unlocks (10 platforms w/ regions, Reddit login-wall, Prime Video)")
		fmt.Println("  3. " + "External Global Ping / TCPing / MTR (Free Globalping -> Check-Host fallback, overseas)")
		fmt.Println("  4. " + "International Speedtest (Cloudflare / Ookla / iperf3 · ⚠️ Traffic & Ceiling Warning)")
		fmt.Println("  5. " + "Local Direct Wall-Check Guide (Cross-Platform wall-check / local-probe module)")
		fmt.Println("  6. " + "[⚠️ POTENTIALLY UNSAFE] China Direct Probes (Globalping CN / NextTrace / Active Ping)")
		fmt.Println("  7. " + "One-Click Safe Overseas Check (runs 1+2+3 only; zero speedtest burn, zero CN probes)")
		fmt.Println("  8. " + "Optional Free Upstream API Keys (ipapi_is / abuseipdb / globalping / ipinfo)")
		fmt.Println("  0. " + "Back to Main Menu")
		fmt.Println("------------------------------------------------------------------")

		switch strings.ToLower(prompt(r, "Select [1-8 / 0 Back to Main Menu]: ")) {
		case "0", "00", "q", "":
			return

		case "1", "01":
			refresh := strings.EqualFold(prompt(r, "Bypass 24h local cache and force refresh? [y/N]: "), "y")
			a.runAndPrintIPQuality(ctx, refresh)
			a.pauseSubmenu(r)

		case "2", "02":
			raw := prompt(r, "Target IDs (comma-separated, blank for all 10: netflix,disney,youtube,primevideo,openai,claude,gemini,reddit,tiktok,spotify): ")
			var ids []string
			for _, p := range strings.Split(raw, ",") {
				if s := strings.TrimSpace(p); s != "" {
					ids = append(ids, s)
				}
			}
			a.runAndPrintUnlocks(ctx, ids)
			a.pauseSubmenu(r)

		case "3", "03":
			fmt.Println("  1. " + "Global 8-Region ICMP Ping (TW / HK / JP / SG / KR / US / DE / GB)")
			fmt.Println("  2. " + "Global Multi-Point TCP Port Probe (default 443)")
			fmt.Println("  3. " + "Global Multi-Point MTR Route Trace")
			fmt.Println("  0. " + "Cancel")
			kind := "ping"
			port := 0
			sub := strings.ToLower(prompt(r, "Select external probe type [1-3, default 1 / 0 cancel]: "))
			if sub == "0" || sub == "00" || sub == "q" {
				continue
			}
			switch sub {
			case "2", "02":
				kind = "tcp"
				port, _ = strconv.Atoi(prompt(r, "Target TCP port (default 443): "))
				if port <= 0 {
					port = 443
				}
			case "3", "03":
				kind = "mtr"
			}
			a.runAndPrintExternalProbe(ctx, kind, port, false, false)
			a.pauseSubmenu(r)

		case "4", "04":
			if disc.SpeedtestWarning != "" {
				fmt.Println("\n  " + disc.SpeedtestWarning)
			}
			if !strings.EqualFold(prompt(r, "Acknowledge bandwidth ceiling & traffic usage and proceed? [y/N]: "), "y") {
				fmt.Println("Speedtest cancelled.")
				continue
			}
			fmt.Println("  1. " + "Cloudflare Single + Multi-Thread Overseas Speedtest (pure Go, ~90MB)")
			fmt.Println("  2. " + "Ookla Speedtest International (ephemeral Docker container, high data usage)")
			fmt.Println("  3. " + "Ephemeral iperf3 Client (connect to your own relay server)")
			fmt.Println("  0. " + "Cancel")
			sub := strings.ToLower(prompt(r, "Select speedtest engine [1-3, default 1 / 0 cancel]: "))
			if sub == "0" || sub == "00" || sub == "q" {
				continue
			}
			switch sub {
			case "2", "02":
				fmt.Println("Running external Speedtest benchmark (~20-40s)...")
				var st featureSpeedtestResult
				if _, err := a.callFeature(ctx, "POST", "probe/speedtest", nil, nil, &st); err != nil {
					fmt.Println("Failed: ", err)
				} else {
					fmt.Printf("Tool=%s Success=%v\n%s\n", st.Tool, st.Success, st.Output)
				}
			case "3", "03":
				host := prompt(r, "Target iperf3 server host (IP or domain): ")
				port, _ := strconv.Atoi(prompt(r, "Port (default 5201): "))
				rev := strings.EqualFold(prompt(r, "Use reverse download mode (-R)? [y/N]: "), "y")
				var st featureSpeedtestResult
				if _, err := a.callFeature(ctx, "POST", "diagnostics/iperf3", nil, map[string]any{"host": host, "port": port, "duration": 5, "reverse": rev}, &st); err != nil {
					fmt.Println("Failed: ", err)
				} else {
					fmt.Printf("Tool=%s Success=%v\n%s\n", st.Tool, st.Success, st.Output)
				}
			default:
				fmt.Println("Running Cloudflare single-thread + multi-thread international speedtest...")
				var cf featureCloudflareSpeedResult
				if _, err := a.callFeature(ctx, "POST", "diagnostics/cf-speedtest", nil, nil, &cf); err != nil {
					fmt.Println("Speedtest failed: ", err)
				} else if !cf.Success {
					fmt.Println("Speedtest failed (free endpoint may be temporarily unavailable): ", cf.Error)
				} else {
					fmt.Printf("  RTT: %dms | %s: %.2f Mbps | %s: %.2f Mbps | %s: %.2f Mbps | %s: %.2f MB\n",
						cf.LatencyMs,
						"Single Down", cf.SingleDownMbps,
						"Multi Down", cf.MultiDownMbps,
						"Single Up", cf.SingleUpMbps,
						"Data Used", cf.TotalTransferMB)
				}
			}
			a.pauseSubmenu(r)

		case "5", "05":
			ip := netutil.DetectPublicIP(ctx)
			if ip == "" {
				ip = "<YOUR_VPS_IP>"
			}
			fmt.Println("\n------------------------------------------------------------------")
			fmt.Println("  " + "Standalone Local Direct Wall-Check Module (solves browser ICMP/TCPing limitation)")
			fmt.Println("------------------------------------------------------------------")
			fmt.Println("  " + "1) On your local PC (Windows / macOS / Linux, with proxy & TUN temporarily OFF), run:")
			fmt.Printf("     umbramux wall-check %s --port 443\n", ip)
			fmt.Println("  " + "   -> Runs direct local ICMP + TCP 443 probes cross-verified against free global probes: Healthy / Port Blocked / IP Blocked / Host Down.")
			fmt.Println("  " + "2) For Web UI integration, launch the loopback-only local bridge on your PC:")
			fmt.Println("     umbramux local-probe --listen 127.0.0.1:20539")
			fmt.Println("------------------------------------------------------------------")
			a.pauseSubmenu(r)

		case "6", "06":
			fmt.Println("\n==================================================================")
			fmt.Println("  ⚠️ " + "HIGH OPSEC WARNING: CHINA-DIRECT PROBES (POTENTIALLY UNSAFE!)")
			fmt.Println("==================================================================")
			fmt.Println("  " + "• Running traceroutes (NextTrace) or active ICMP pings from an overseas VPS toward China generates non-standard probe traffic against CN backbones and increases GFW correlation risk.")
			fmt.Println("  " + "• Free community probes inside Mainland China (Globalping CN) are sparse and may fail or drop packets at any time.")
			fmt.Println("  " + "• Recommended ONLY when vetting a brand-new VPS; skip on active stealth production nodes!")
			fmt.Println("------------------------------------------------------------------")
			if !strings.EqualFold(prompt(r, "Do you still want to run China-direct related tests (potentially unsafe)? [y/N]: "), "y") {
				fmt.Println("✓ Safely skipped China-related probes.")
				continue
			}
			fmt.Println("  1. " + "Globalping CN/HK Community External Ping (inbound, availability not guaranteed)")
			fmt.Println("  2. " + "CN 3-Carrier Return Route (nexttrace / traceroute + ASN: CN2 GIA / 9929 / CMI)")
			fmt.Println("  3. " + "Active VPS Ping to Mainland China Unicast Nodes (CT / CU / CM)")
			fmt.Println("  0. " + "Cancel")
			switch strings.ToLower(prompt(r, "Select probe [1-3 / 0 cancel]: ")) {
			case "0", "00", "q", "":
				continue
			case "1", "01":
				a.runAndPrintExternalProbe(ctx, "ping", 0, true, true)
			case "2", "02":
				fmt.Println("Running CN 3-carrier return route traceroute (~10-25s)...")
				var nt featureNextTraceReport
				if _, err := a.callFeature(ctx, "POST", "diagnostics/nexttrace", nil, map[string]any{"confirm_risk": true}, &nt); err != nil {
					fmt.Println("Failed: ", err)
				} else {
					if nt.VerdictLabel != "" {
						fmt.Printf("  [%s] %s (tool=%s)\n", strings.ToUpper(nt.Verdict), nt.VerdictLabel, nt.Tool)
					}
					for _, rt := range nt.Routes {
						extra := ""
						if rt.AvgRTTMs > 0 {
							extra += fmt.Sprintf(" rtt=%.1fms", rt.AvgRTTMs)
						}
						if len(rt.DetectedASNs) > 0 {
							extra += " asns=" + strings.Join(rt.DetectedASNs, ",")
						}
						if rt.Error != "" {
							extra += " err=" + rt.Error
						}
						fmt.Printf("  - %-24s (%s) -> %s [ok=%v hops=%d%s]\n", rt.Carrier, rt.ReferenceIP, rt.BackboneClass, rt.Success, rt.HopCount, extra)
					}
				}
			case "3", "03":
				var res featureUnlockResult
				if _, err := a.callFeature(ctx, "POST", "probe/cn-ping", nil, map[string]any{"confirm_risk": true}, &res); err != nil {
					fmt.Println("Error: ", err)
				} else {
					fmt.Printf("  %s -> [%s] %s\n", res.Name, res.Status, res.Note)
				}
			}
			a.pauseSubmenu(r)

		case "7", "07":
			fmt.Println("\n[1/3] " + "Running IP Quality & BGP check...")
			a.runAndPrintIPQuality(ctx, false)
			fmt.Println("\n[2/3] " + "Running 10-platform Streaming & AI unlock check...")
			a.runAndPrintUnlocks(ctx, nil)
			fmt.Println("\n[3/3] " + "Running Global External Ping check...")
			a.runAndPrintExternalProbe(ctx, "ping", 0, false, false)
			a.pauseSubmenu(r)

		case "8", "08":
			fmt.Println("Optional Free Upstream API Keys (leave blank for anonymous free mode):")
			curKeys := a.Cfg.GetProbeAPIKeys()
			for _, k := range []string{"ipapi_is", "abuseipdb", "globalping", "ipinfo"} {
				status := "not set"
				if strings.TrimSpace(curKeys[k]) != "" {
					status = "configured"
				}
				fmt.Printf("  - %-12s [%s]\n", k, status)
			}
			keyName := strings.TrimSpace(prompt(r, "Key name to set (ipapi_is / abuseipdb / globalping / ipinfo, blank to cancel): "))
			if keyName == "" {
				continue
			}
			val := strings.TrimSpace(prompt(r, "Enter API key (type 'clear' to remove): "))
			_ = a.Cfg.Update(func(c *config.Config) error {
				if c.ProbeAPIKeys == nil {
					c.ProbeAPIKeys = map[string]string{}
				}
				if strings.EqualFold(val, "clear") {
					delete(c.ProbeAPIKeys, keyName)
				} else if val != "" {
					c.ProbeAPIKeys[keyName] = val
				}
				return nil
			})
			fmt.Println("✓ " + "Updated optional free API keys.")
			a.pauseSubmenu(r)

		default:
			fmt.Println("Invalid selection.")
		}
	}
}

func (a *App) runAndPrintIPQuality(ctx context.Context, forceRefresh bool) {
	q := map[string]string{}
	if forceRefresh {
		q["refresh"] = "true"
	}
	var rep featureIPQualityReport
	if _, err := a.callFeature(ctx, "GET", "diagnostics/ip-quality", q, nil, &rep); err != nil {
		fmt.Println("Unavailable: ", err)
		return
	}
	fmt.Println("------------------------------------------------------------------")
	fmt.Printf("  IP: %s | %s: %s (%s=%s, %s=%s %s)\n",
		rep.IP,
		"Origin", rep.IPOriginType,
		"RDAP", rep.RegisteredCountry,
		"GeoIP", rep.UsageCountry, rep.UsageCity)
	fmt.Printf("  ASN: %s (%s) | %s: %s (company=%s, asn=%s, DC=%v)\n",
		rep.ASN, rep.Organization,
		"ISP Class", rep.ISPClassification, rep.CompanyType, rep.ASNType, rep.IsDatacenter)
	fmt.Printf("  BGP: prefix=%s origins=%v visible=%v | %s: %d/100 [%s] | Cache=%v\n",
		rep.BGP.Prefix, rep.BGP.OriginASN, rep.BGP.Visible,
		"Risk Estimate", rep.RiskScore, rep.RiskLevel, rep.Cached)
	fmt.Println("  " + "Free Upstream Provider Status (fault-isolated):")
	for _, p := range rep.Providers {
		mark := "OK  "
		if !p.OK {
			mark = "FAIL"
		}
		fmt.Printf("    [%s] %-14s %s\n", mark, p.Provider, p.Detail)
	}
	fmt.Println("------------------------------------------------------------------")
}

func (a *App) runAndPrintUnlocks(ctx context.Context, ids []string) {
	fmt.Println("Probing international streaming & AI endpoints concurrently...")
	var results []featureUnlockResult
	if _, err := a.callFeature(ctx, "POST", "probe/unlock", nil, map[string]any{"targets": ids}, &results); err != nil {
		fmt.Println("Unavailable: ", err)
		return
	}
	for _, res := range results {
		reg := res.Region
		if reg == "" {
			reg = "-"
		}
		fmt.Printf("  - %-18s [%-21s] %-6s %4dms | %s\n", res.Name, res.Status, reg, res.LatencyMs, res.Note)
	}
}

func (a *App) runAndPrintExternalProbe(ctx context.Context, kind string, port int, includeCN, confirmRisk bool) {
	fmt.Println("Querying free external probes (Globalping -> Check-Host auto-fallback)...")
	var rep featureExternalProbeReport
	_, err := a.callFeature(ctx, "POST", "diagnostics/external", nil, map[string]any{
		"type":          kind,
		"port":          port,
		"include_china": includeCN,
		"confirm_risk":  confirmRisk,
	}, &rep)
	if rep.Warning != "" {
		fmt.Println("  " + rep.Warning)
	}
	if err != nil {
		msg := rep.Error
		if msg == "" {
			msg = err.Error()
		}
		fmt.Println("  " + "External probe unavailable: " + msg)
		return
	}
	if rep.VerdictLabel != "" {
		fmt.Printf("  [%s] %s\n", strings.ToUpper(rep.Verdict), rep.VerdictLabel)
	}
	fmt.Printf("  Provider: %s (Fallback=%v) | Target: %s | Reachable: %d/%d | AvgRTT: %.1fms | Fastest: %s\n",
		rep.Provider, rep.FallbackUsed, rep.Target, rep.ReachableNodes, rep.TotalNodes, rep.AvgRTTMs, rep.FastestNode)
	for _, n := range rep.Nodes {
		st := "FAIL"
		if n.Reachable {
			st = "OK  "
		}
		fmt.Printf("    [%s] %-3s %-16s avg=%6.2fms loss=%5.1f%% (%s)\n", st, n.Country, n.City, n.AvgRTTMs, n.LossPct, n.Network)
	}
}

func (a *App) menuRestartContainers(r *bufio.Reader) {
	for {
		fmt.Println("\n------------------------------------------------------------------")
		fmt.Println("  " + "Quick Restart Docker Containers [90]")
		fmt.Println("------------------------------------------------------------------")
		fmt.Println("  1. " + "Restart ALL enabled Docker container instances")
		fmt.Println("  2. " + "Restart a specific container instance")
		fmt.Println("  0. " + "Back to Main Menu")

		switch strings.ToLower(prompt(r, "Select [1-2 / 0 Back]: ")) {
		case "0", "00", "q", "":
			return
		case "1", "01":
			for k, v := range a.Orch.RestartAll(context.Background()) {
				fmt.Printf("  - %s: %s\n", k, v)
			}
			a.pauseSubmenu(r)
		case "2", "02":
			for _, inst := range a.Store.ListInstances() {
				fmt.Printf("  - %-18s (%s:%s) [%s]\n", inst.ID, inst.Image, inst.PinnedTag, inst.Status)
			}
			id := prompt(r, "Instance ID (blank to cancel): ")
			if id == "" {
				continue
			}
			out, err := a.Orch.Restart(context.Background(), id)
			a.printCmdResult(out, err)
			a.pauseSubmenu(r)
		default:
			fmt.Println("Invalid selection.")
		}
	}
}

func (a *App) menuRestartDaemon() {

	hasPortd := false
	hasCore := false
	if _, err := os.Stat("/etc/systemd/system/umbramux-portd.service"); err == nil {
		hasPortd = true
	}
	if _, err := os.Stat("/etc/systemd/system/umbramux-core.service"); err == nil {
		hasCore = true
	}
	if hasPortd || hasCore {
		var combined strings.Builder
		var firstErr error
		if hasPortd {
			out, err := exec.Command("systemctl", "restart", "umbramux-portd").CombinedOutput()
			if len(out) > 0 {
				combined.Write(out)
			}
			if err != nil {
				firstErr = fmt.Errorf("restart umbramux-portd: %w", err)
			}
			time.Sleep(300 * time.Millisecond)
		}
		if hasCore {
			out, err := exec.Command("systemctl", "restart", "umbramux-core").CombinedOutput()
			if len(out) > 0 {
				combined.Write(out)
			}
			if err != nil && firstErr == nil {
				firstErr = fmt.Errorf("restart umbramux-core: %w", err)
			}
		}
		a.printCmdResult(combined.String(), firstErr)
		return
	}
	out, err := exec.Command("systemctl", "restart", "umbramux").CombinedOutput()
	a.printCmdResult(string(out), err)
}
