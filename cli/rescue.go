package cli

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/backup"
	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/model"
)

type StackDiskEntry = backup.StackDiskEntry
type DiskRescueReport = backup.DiskRescueReport

func ScanDiskLayout(dataDir string) DiskRescueReport {
	return backup.ScanDiskLayout(dataDir)
}

func RenderRescueGuide(dataDir, _ string) string {
	rep := ScanDiskLayout(dataDir)

	var b strings.Builder
	b.WriteString("\n==================================================================\n")
	b.WriteString("  Umbramux On-Disk File Path Map & Zero-Dependency Rescue Guide\n")
	b.WriteString("==================================================================\n")
	b.WriteString(fmt.Sprintf("  Data Root   : %s\n", filepath.ToSlash(rep.DataDir)))
	b.WriteString(fmt.Sprintf("  config.json : %s  [%s]\n", filepath.ToSlash(rep.ConfigPath), formatJSONHealth(rep.ConfigExists, rep.ConfigValidJSON, rep.ConfigError)))
	b.WriteString(fmt.Sprintf("  state.json  : %s  [%s]\n", filepath.ToSlash(rep.StatePath), formatJSONHealth(rep.StateExists, rep.StateValidJSON, rep.StateError)))
	b.WriteString(fmt.Sprintf("  Cert Vault  : %s (%d dirs)\n", filepath.ToSlash(rep.CertsDir), len(rep.CertDomains)))
	b.WriteString(fmt.Sprintf("  Webroot     : %s\n", filepath.ToSlash(rep.WebrootDir)))
	b.WriteString(fmt.Sprintf("  Probe Logs  : %s\n", filepath.ToSlash(rep.LogsDir)))
	b.WriteString(fmt.Sprintf("  Unix Socks  : %s\n", filepath.ToSlash(rep.SocketsDir)))
	b.WriteString(fmt.Sprintf("  Locales     : %s (custom.json: %s)\n", filepath.ToSlash(rep.LocalesDir), rep.CustomLocale.Status))
	b.WriteString(fmt.Sprintf("  NAT Hop Sh  : %s (exists=%v)\n", filepath.ToSlash(rep.HoppingScriptPath), rep.HoppingScriptExists))
	layout := contract.NewLayout(rep.DataDir)
	b.WriteString(fmt.Sprintf("  Components  : %s\n", filepath.ToSlash(layout.ComponentsDir())))
	b.WriteString(fmt.Sprintf("  manifest    : %s\n", filepath.ToSlash(layout.ManifestPath())))
	b.WriteString("  systemd     : /etc/systemd/system/umbramux-core.service | umbramux-portd.service\n")

	if rep.ConfigExists && !rep.ConfigValidJSON {
		b.WriteString("\n  [WARN] DETECTED corrupted config.json! / 检测到 config.json 损坏！ Rescue now: umbramux raw reset-config config\n")
	}
	if rep.StateExists && !rep.StateValidJSON {
		b.WriteString("\n  [WARN] DETECTED corrupted state.json! / 检测到 state.json 损坏！ Rescue now: umbramux raw reset-config state\n")
	}

	b.WriteString("\n------------------------------------------------------------------\n")
	b.WriteString("  Discovered Container Workspaces (stacks/<id>/):\n")
	b.WriteString("------------------------------------------------------------------\n")
	if len(rep.Stacks) == 0 {
		b.WriteString("  (No container workspace directories under stacks/ yet)\n")
	} else {
		for _, st := range rep.Stacks {
			b.WriteString(fmt.Sprintf("  > [%s] %s\n", st.ID, filepath.ToSlash(st.Dir)))
			if len(st.Files) > 0 {
				b.WriteString(fmt.Sprintf("      Files: %s\n", strings.Join(st.Files, ", ")))
			}
			b.WriteString(fmt.Sprintf("      Recreate: %s\n", st.RestartCmd))
		}
	}

	b.WriteString("\n------------------------------------------------------------------\n")
	b.WriteString("  Pure Native Recovery & Restart Commands (work even if Umbramux is broken):\n")
	b.WriteString("------------------------------------------------------------------\n")
	b.WriteString("  1. Edit any underlying file directly (auto .bak + restart hint):\n")
	b.WriteString("       umbramux raw edit <stack-id|port|config> [filename]\n")
	b.WriteString("       nano " + filepath.ToSlash(filepath.Join(rep.DataDir, "stacks", "<id>", "docker-compose.yml")) + "\n")
	b.WriteString("  2. Pass arbitrary native docker compose commands into any stack:\n")
	b.WriteString("       umbramux raw docker <stack-id> up -d --force-recreate\n")
	b.WriteString("  3. Manually test & hot-reload Mid-Layer / Expert Nginx:\n")
	b.WriteString("       docker exec umbramux-mid-nginx nginx -t && docker exec umbramux-mid-nginx nginx -s reload\n")
	b.WriteString("       (Expert nginx-override mode: docker exec umbramux-port-gateway nginx -t && docker exec umbramux-port-gateway nginx -s reload)\n")
	b.WriteString("  4. Emergency flush Kernel NAT port-hopping rules:\n")
	b.WriteString("       nft flush table inet umbramux_port_hop   (or: iptables -t nat -F UMBRAMUX_PORT_HOP)\n")
	b.WriteString("  5. Restart background daemons & inspect crash logs:\n")
	b.WriteString("       systemctl restart umbramux-core umbramux-portd && journalctl -u umbramux-core -n 50 --no-pager\n")
	b.WriteString("==================================================================\n")
	return b.String()
}

func formatJSONHealth(exists, valid bool, errMsg string) string {
	if !exists {
		return "missing"
	}
	if valid {
		return "OK"
	}
	return "CORRUPTED: " + errMsg
}

func RenderCommandCheatsheet(_ string) string {
	var b strings.Builder
	b.WriteString("\n==================================================================\n")
	b.WriteString(fmt.Sprintf("  Umbramux %s - Streamlined 10-Domain CLI Cheatsheet (umbramux / um-ui)\n", contract.DisplayVersion()))
	b.WriteString("==================================================================\n")
	b.WriteString("  [7 Daily Ultra-Short Shortcuts]\n")
	b.WriteString("    um-ui                       Launch 9-category interactive UI console (c/p/e expert keys)\n")
	b.WriteString("    umbramux info               Show compact login card (Web UI URL / username / 2FA / key mask)\n")
	b.WriteString("    umbramux status             Show host telemetry, ports & Docker containers\n")
	b.WriteString("    umbramux qr                 Show share links & terminal QR codes\n")
	b.WriteString("    umbramux version [--json]   Show unified version, build date & 3-block component table\n")
	b.WriteString("    umbramux verify             Verify manifest.json & 3 component packages SHA-256 integrity\n")
	b.WriteString("    umbramux doctor [--fix]     Diagnose config/upgrade mismatches & auto-fix\n")
	b.WriteString("\n  [Consolidated Core Domains]\n")
	b.WriteString("    1. umbramux app    <ls|add|add-image|add-compose|templates|scan|sandbox|sandboxes|shell|exec|containers|start|stop|restart|reload|validate|pin|rm|logs|images|pull|rmi|prune|targets|networks|volumes|df|files|env|unlock|lock|snapshot|rollback|build|cron-*>\n")
	b.WriteString("                  -> Unified manager for containers, blank Linux sandboxes, zero-sshd shell, 3rd-party Docker & escape hatch\n")
	b.WriteString("    2. umbramux port   <matrix|debug|promote|mode|del|rule-add|rule-rm|reorder|preview|gateway|sni|hop-list|hop-add|hop-rm|hop-apply|apply|probes|webroot>\n")
	b.WriteString("                  -> Host Outer Port Manager v3 (direct/mux/raw / 1-to-1 domain locks / NAT hop / probes)\n")
	b.WriteString("    3. umbramux node   <list|templates|blueprints|kernels|build|deploy|rm|links|qr|sub|analyze|convert|import|import-db>\n")
	b.WriteString("                  -> Core Studio multi-core proxy builder (kernels/build), 5 single-protocol templates, share links & migration\n")
	b.WriteString("    4. umbramux site   <catalog|list|preview|build|supplement|delete>  (alias: umbramux webstack)\n")
	b.WriteString("                  -> 03 App & Runtime Center (templates, puzzle stacks, kernel supplement & internal DBs)\n")
	b.WriteString("    5. umbramux cert   <list|acme|upload|resolve|renew>\n")
	b.WriteString("                  -> Shared Certificate Center (multi-SAN/wildcard ACME / upload / resolve / renew)\n")
	b.WriteString("    6. umbramux config <schema|export|check|diff|apply|history|rollback>\n")
	b.WriteString("                  -> Declarative core/v1 spec engine (schema / check / diff / transactional apply / rollback)\n")
	b.WriteString("    7. umbramux diag   <score|harden|sni|bbr|ip|unlock|external|cf-speedtest|speedtest|iperf3|nexttrace|cn-ping|wall-check|local-probe>\n")
	b.WriteString("                  -> Exposure risk score/harden (inspired by RPRX & XTLS community), TCP BBR, VPS diagnostics & local direct wall-check\n")
	b.WriteString("    8. umbramux sys    <status|version|verify|doctor|modules|lang|setting <show|summary|username|password|token|sub-token|2fa|unlock-login|lang|ui-lang|cli-lang|port|panel-path|sub-path|suburl|detect-ip|role|decoy-mode|allowed-hosts>|backup|wizard|serve>\n")
	b.WriteString("                  -> System settings, granular resets, 2FA (TOTP), 429 unlock, stealth paths & backup\n")
	b.WriteString("    9. umbramux rescue (alias: umbramux paths)\n")
	b.WriteString("                  -> [Zero-Dep Rescue] Full on-disk path map & native manual recovery commands\n")
	b.WriteString("   10. umbramux raw    <paths|rescue|edit <target> [file]|docker <id> <args...>|reset-config <config|state>|cheatsheet>\n")
	b.WriteString("                  -> [Expert Raw Layer] Backup + nano/vi edit underlying files & passthrough docker compose\n")
	b.WriteString("------------------------------------------------------------------\n")
	b.WriteString("  Note: Core CLI is 'umbramux'; interactive UI console entry is 'um-ui'.\n")
	b.WriteString("==================================================================\n")
	return b.String()
}

func ResolveRawTargetFile(dataDir, target, relFile string) (absPath, stackID, restartHint string, err error) {
	if strings.TrimSpace(dataDir) == "" {
		dataDir = config.DefaultDataDir()
	}
	absData, err := filepath.Abs(dataDir)
	if err != nil {
		return "", "", "", err
	}
	target = strings.TrimSpace(target)
	relFile = strings.TrimSpace(relFile)
	if target == "" {
		return "", "", "", fmt.Errorf("target is required (e.g. config, state, port, or <instance-id>)")
	}

	switch strings.ToLower(target) {
	case "config", "config.json":
		return filepath.Join(absData, "config.json"), "", "systemctl restart umbramux-portd umbramux-core", nil
	case "state", "state.json":
		return filepath.Join(absData, "state.json"), "", "systemctl restart umbramux-portd umbramux-core", nil
	case "hopping", "nat":
		p := filepath.Join(absData, "port-hopping-restore.sh")
		return p, "", "bash " + filepath.ToSlash(p), nil
	case "port", "gateway", "nginx", "port-gateway", "mid-nginx":
		if strings.EqualFold(target, "mid-nginx") {
			target = "mid-nginx"
		} else if _, sErr := os.Stat(filepath.Join(absData, "stacks", "port-gateway")); sErr == nil {
			target = "port-gateway"
		} else if _, sErr := os.Stat(filepath.Join(absData, "stacks", "mid-nginx")); sErr == nil {
			target = "mid-nginx"
		} else {
			target = "port-gateway"
		}
		if relFile == "" {
			relFile = "nginx.conf"
		}
	}

	if strings.ContainsAny(target, `/\`) || target == "." || target == ".." {
		return "", "", "", fmt.Errorf("invalid target stack ID %q", target)
	}
	stackDir := filepath.Join(absData, "stacks", target)
	if info, sErr := os.Stat(stackDir); sErr != nil || !info.IsDir() {
		return "", "", "", fmt.Errorf("stack directory %s not found on disk (run 'umbramux rescue' to list all stacks)", filepath.ToSlash(stackDir))
	}

	if relFile == "" {
		for _, cand := range []string{"docker-compose.yml", "compose.yaml", "compose.yml", "config.json", "config.yaml", "nginx.conf", ".env"} {
			if _, sErr := os.Stat(filepath.Join(stackDir, cand)); sErr == nil {
				relFile = cand
				break
			}
		}
		if relFile == "" {
			relFile = "docker-compose.yml"
		}
	}
	cleanRel := filepath.Clean(filepath.FromSlash(relFile))
	if filepath.IsAbs(cleanRel) || strings.HasPrefix(cleanRel, "..") {
		return "", "", "", fmt.Errorf("invalid relative file path %q (cannot escape stack workspace)", relFile)
	}
	full := filepath.Join(stackDir, cleanRel)
	if !strings.HasPrefix(full, stackDir+string(os.PathSeparator)) {
		return "", "", "", fmt.Errorf("file path escapes stack directory: %q", relFile)
	}

	hint := fmt.Sprintf("cd %s && docker compose -p umbramux-%s up -d --force-recreate", filepath.ToSlash(stackDir), target)
	if (target == "port-gateway" || target == "mid-nginx") && strings.HasSuffix(cleanRel, "nginx.conf") {
		hint = fmt.Sprintf("docker exec umbramux-%s nginx -t && docker exec umbramux-%s nginx -s reload", target, target)
	}
	return full, target, hint, nil
}

func BackupFileBeforeEdit(absPath string) (string, error) {
	raw, err := os.ReadFile(absPath)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	bak := fmt.Sprintf("%s.bak.%s", absPath, time.Now().UTC().Format("20060102-150405"))
	if err := os.WriteFile(bak, raw, 0o600); err != nil {
		return "", err
	}
	return bak, nil
}

func ResetCorruptedFile(dataDir, which string) (string, error) {
	if strings.TrimSpace(dataDir) == "" {
		dataDir = config.DefaultDataDir()
	}
	var targetName string
	switch strings.ToLower(strings.TrimSpace(which)) {
	case "config", "config.json":
		targetName = "config.json"
	case "state", "state.json":
		targetName = "state.json"
	default:
		return "", fmt.Errorf("reset-config only accepts 'config' or 'state', got %q", which)
	}
	src := filepath.Join(dataDir, targetName)
	if _, err := os.Stat(src); err != nil {
		return "", fmt.Errorf("%s does not exist (%v)", src, err)
	}
	dst := fmt.Sprintf("%s.corrupted.%s", src, time.Now().UTC().Format("20060102-150405"))
	if err := os.Rename(src, dst); err != nil {
		return "", err
	}
	return dst, nil
}

func OpenInEditor(absPath string) error {
	candidates := []string{os.Getenv("VISUAL"), os.Getenv("EDITOR"), "nano", "vim", "vi"}
	editorBin := ""
	var editorArgs []string
	for _, c := range candidates {
		fields := strings.Fields(strings.TrimSpace(c))
		if len(fields) == 0 {
			continue
		}
		if lp, err := exec.LookPath(fields[0]); err == nil {
			editorBin = lp
			editorArgs = append(fields[1:], absPath)
			break
		}
	}
	if editorBin == "" {
		return fmt.Errorf("no terminal editor (nano/vim/vi) found in PATH; edit manually at: %s", filepath.ToSlash(absPath))
	}
	cmd := exec.Command(editorBin, editorArgs...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func RunRawCompose(dataDir, stackID string, composeArgs []string) error {
	if strings.TrimSpace(dataDir) == "" {
		dataDir = config.DefaultDataDir()
	}
	stackID = strings.TrimSpace(stackID)
	if stackID == "" || strings.ContainsAny(stackID, `/\`) || stackID == "." || stackID == ".." {
		return fmt.Errorf("invalid stack ID %q", stackID)
	}
	if len(composeArgs) == 0 {
		return fmt.Errorf("provide docker compose arguments (e.g. ps, config, up -d --force-recreate, logs --tail 100)")
	}
	stackDir := filepath.Join(dataDir, "stacks", stackID)
	if info, err := os.Stat(stackDir); err != nil || !info.IsDir() {
		return fmt.Errorf("stack directory %s not found on disk", filepath.ToSlash(stackDir))
	}
	dockerBin := os.Getenv("UMBRAMUX_DOCKER_BIN")
	if dockerBin == "" {
		dockerBin = "docker"
	}
	fullArgs := append([]string{"compose", "-p", "umbramux-" + stackID}, composeArgs...)
	cmd := exec.Command(dockerBin, fullArgs...)
	cmd.Dir = stackDir
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func (a *App) menuExpertRawMode(r *bufio.Reader) {
	for {
		fmt.Println("\n==================================================================")
		fmt.Println("  " + "Expert Raw & Low-Level Mode [e] (Direct File Edit / Native Docker)")
		fmt.Println("==================================================================")
		fmt.Println("  1. " + "Edit underlying file directly in nano/vi (auto .bak + restart guide)")
		fmt.Println("  2. " + "Pass native docker compose command directly into stack workspace")
		fmt.Println("  3. " + "Show full on-disk file path map & native rescue guide (same as p)")
		fmt.Println("  4. " + "Show streamlined 10-domain CLI cheatsheet (same as c)")
		fmt.Println("  5. " + "Emergency quarantine corrupted config.json or state.json (keeps stacks)")
		fmt.Println("  0. " + "Back to Main Menu")
		fmt.Println("------------------------------------------------------------------")

		switch strings.ToLower(prompt(r, "Select [1-5 / 0 Back to Main Menu]: ")) {
		case "0", "00", "q", "":
			return
		case "1", "01":
			rep := ScanDiskLayout(a.Cfg.DataDir)
			fmt.Println("  " + "Available targets: config | state | port | hopping | or stack ID:")
			for _, st := range rep.Stacks {
				fmt.Printf("    - %-18s (%s)\n", st.ID, strings.Join(st.Files, ", "))
			}
			tgt := prompt(r, "Target name (blank=cancel): ")
			if tgt == "" {
				continue
			}
			rel := prompt(r, "Filename (blank=auto primary file, e.g. docker-compose.yml / nginx.conf): ")
			absPath, stackID, hint, err := ResolveRawTargetFile(a.Cfg.DataDir, tgt, rel)
			if err != nil {
				fmt.Println("Resolve failed: ", err)
				a.pauseSubmenu(r)
				continue
			}
			if bak, bErr := BackupFileBeforeEdit(absPath); bErr == nil && bak != "" {
				fmt.Println("  ✓ " + "Created safety backup: " + filepath.ToSlash(bak))
			}
			if stackID != "" {
				if inst, ok := a.Store.GetInstance(stackID); ok && inst.ManagementMode == model.ModeManaged {
					if !strings.EqualFold(prompt(r, "Unlock this instance (manual takeover) so auto-sync won't overwrite your edits? [Y/n]: "), "n") {
						_, _ = a.Escape.SetMode(stackID, model.ModeUnlocked)
					}
				}
			}
			if err := OpenInEditor(absPath); err != nil {
				fmt.Println("  ⚠️ ", err)
			}
			fmt.Println("\n------------------------------------------------------------------")
			fmt.Println("  " + "Finished editing file: " + filepath.ToSlash(absPath))
			fmt.Println("  " + "Manual validate / restart command:")
			fmt.Println("    " + hint)
			fmt.Println("------------------------------------------------------------------")
			a.pauseSubmenu(r)

		case "2", "02":
			rep := ScanDiskLayout(a.Cfg.DataDir)
			for _, st := range rep.Stacks {
				fmt.Printf("    - %s (%s)\n", st.ID, filepath.ToSlash(st.Dir))
			}
			sid := prompt(r, "Target stack ID (blank=cancel): ")
			if sid == "" {
				continue
			}
			rawArgs := prompt(r, "Native docker compose args (e.g. ps / config / up -d --force-recreate / logs --tail 50): ")
			if rawArgs != "" {
				if err := RunRawCompose(a.Cfg.DataDir, sid, strings.Fields(rawArgs)); err != nil {
					fmt.Println("Command exited with error: ", err)
				}
				a.pauseSubmenu(r)
			}

		case "3", "03":
			fmt.Print(RenderRescueGuide(a.Cfg.DataDir, a.Cfg.GetCLILanguage()))
			a.pauseSubmenu(r)

		case "4", "04":
			fmt.Print(RenderCommandCheatsheet(a.Cfg.GetCLILanguage()))
			a.pauseSubmenu(r)

		case "5", "05":
			which := prompt(r, "File to quarantine & reset (config / state, blank=cancel): ")
			if which == "" {
				continue
			}
			if !strings.EqualFold(prompt(r, "Confirm renaming file to .corrupted (all stacks & certs preserved)? [y/N]: "), "y") {
				continue
			}
			dst, err := ResetCorruptedFile(a.Cfg.DataDir, which)
			if err != nil {
				fmt.Println("Failed: ", err)
			} else {
				fmt.Println("  ✓ " + "Safely quarantined to: " + filepath.ToSlash(dst))
				fmt.Println("  " + "Run 'systemctl restart umbramux-portd umbramux-core' or reopen 'um-ui' to regenerate clean defaults.")
			}
			a.pauseSubmenu(r)

		default:
			fmt.Println("Invalid selection.")
		}
	}
}
