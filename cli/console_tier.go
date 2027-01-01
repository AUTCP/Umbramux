package cli

import (
	"bufio"
	"fmt"
	"log"
	"strings"

	"github.com/umbramux/umbramux/i18n"
	"github.com/umbramux/umbramux/umbramux-core/config"
)

func runConsoleTierCmd(app *App, args []string) {
	jsonMode := hasJSONFlag(args)
	clean := stripJSONFlag(args)
	app.Cfg.ReloadIfChanged()

	if len(clean) == 0 || clean[0] == "status" || clean[0] == "show" {
		emitConsoleTierStatus(app, jsonMode)
		return
	}
	sub := strings.ToLower(clean[0])
	rest := clean[1:]
	if sub == "tier" {
		if len(rest) == 0 || strings.EqualFold(rest[0], "show") || strings.EqualFold(rest[0], "status") {
			emitConsoleTierStatus(app, jsonMode)
			return
		}
		sub = strings.ToLower(rest[0])
		rest = rest[1:]
	}

	switch sub {
	case "lock":
		target := config.ConsoleTierStandard
		for _, a := range rest {
			if a == "--readonly" || a == "readonly" {
				target = config.ConsoleTierReadOnly
			}
		}
		if err := app.Cfg.Update(func(c *config.Config) error {
			c.ConsolePrivilegeTier = target
			return nil
		}); err != nil {
			if jsonMode {
				emitJSONErr(1, "SAVE_FAILED", err.Error(), nil)
			}
			log.Fatalf("save console tier failed: %v", err)
		}
		emitConsoleTierStatus(app, jsonMode)

	case "set", "unlock":
		if len(rest) < 1 {
			msg := "usage: umbramux console tier set <readonly|standard|container_exec|host_root> [--confirm]"
			if jsonMode {
				emitJSONErr(1, "MISSING_ARG", msg, nil)
			}
			log.Fatal(msg)
		}
		rawTier := strings.ToLower(strings.TrimSpace(rest[0]))
		valid := map[string]bool{
			config.ConsoleTierReadOnly:      true,
			"read":                          true,
			"0":                             true,
			config.ConsoleTierStandard:      true,
			"1":                             true,
			config.ConsoleTierContainerExec: true,
			"docker":                        true,
			"container":                     true,
			"2":                             true,
			config.ConsoleTierHostRoot:      true,
			"root":                          true,
			"host":                          true,
			"3":                             true,
		}
		if !valid[rawTier] {
			msg := fmt.Sprintf("invalid tier %q (use readonly|standard|container_exec|host_root)", rest[0])
			if jsonMode {
				emitJSONErr(1, "INVALID_TIER", msg, nil)
			}
			log.Fatal(msg)
		}
		target := config.NormalizeConsoleTier(rawTier)
		confirmed := false
		for _, a := range rest[1:] {
			if a == "--confirm" || a == "--i-understand-risk" || a == "-y" {
				confirmed = true
			}
		}
		if target == config.ConsoleTierHostRoot && !confirmed {
			msg := "Tier 3 (host_root) grants full host VPS command execution from the Control Console; re-run with `--confirm`: umbramux console tier set host_root --confirm"
			if jsonMode {
				emitJSONErr(2, "CONFIRMATION_REQUIRED", msg, nil)
			}
			log.Fatal(msg)
		}
		if err := app.Cfg.Update(func(c *config.Config) error {
			c.ConsolePrivilegeTier = target
			return nil
		}); err != nil {
			if jsonMode {
				emitJSONErr(1, "SAVE_FAILED", err.Error(), nil)
			}
			log.Fatalf("save console tier failed: %v", err)
		}
		emitConsoleTierStatus(app, jsonMode)

	default:
		msg := fmt.Sprintf("unknown console subcommand %q (use tier show|set <tier>|lock)", sub)
		if jsonMode {
			emitJSONErr(1, "UNKNOWN_SUBCOMMAND", msg, nil)
		}
		log.Fatal(msg)
	}
}

func emitConsoleTierStatus(app *App, jsonMode bool) {
	active := app.Cfg.GetConsolePrivilegeTier()
	payload := map[string]any{
		"console_privilege_tier": active,
		"tier_level":             config.ConsoleTierLevel(active),
		"cli_unlock_docker":      "umbramux console tier set container_exec",
		"cli_unlock_host":        "umbramux console tier set host_root --confirm",
		"cli_lock":               "umbramux console tier lock",
	}
	if jsonMode {
		emitJSONOK(payload)
		return
	}
	fmt.Printf("Control Console Privilege Tier: %s (Level %d)\n", active, config.ConsoleTierLevel(active))
	fmt.Println("  Tier 0 (readonly)       : Read-only diagnostics & inspection")
	fmt.Println("  Tier 1 (standard)       : Default — Full Umbramux UI & container lifecycle")
	fmt.Println("  Tier 2 (container_exec) : Unlocks `container exec <name> -- <cmd>`")
	fmt.Println("  Tier 3 (host_root)      : Unlocks `host exec -- <cmd>` (Full VPS host control)")
}

func (a *App) menuConsolePrivilegeTier(r *bufio.Reader) {
	for {
		a.Cfg.ReloadIfChanged()
		lang := a.Cfg.GetCLILanguage()
		active := a.Cfg.GetConsolePrivilegeTier()
		lvl := config.ConsoleTierLevel(active)

		fmt.Println("\n==================================================================")
		fmt.Println("  " + i18n.Pick(lang,
			"Control Console Privilege Tier Lock [33]",
			"指令台權限分級與安全鎖定中心 [33]"))
		fmt.Println("------------------------------------------------------------------")
		fmt.Printf("  %s: %s (Tier %d)\n",
			i18n.Pick(lang, "Active Privilege Tier", "目前生效權限等級"),
			active, lvl)
		fmt.Println("  " + i18n.Pick(lang,
			"Anti-Escalation: Web UI / API can NEVER self-elevate this tier.",
			"防越權機制：Web UI 與 API 嚴格禁止自行提權，僅能透過本機終端機修改。"))
		fmt.Println("------------------------------------------------------------------")
		fmt.Println("  0. " + i18n.Pick(lang,
			"Tier 0 — readonly (Read-only diagnostics, zero mutations)",
			"Tier 0 — readonly（唯讀診斷檔，禁止任何寫入與控制）"))
		fmt.Println("  1. " + i18n.Pick(lang,
			"Tier 1 — standard [Default] (Full UI control, no container/host exec)",
			"Tier 1 — standard [預設]（完整面板控制，鎖定容器內指令與宿主機權限）"))
		fmt.Println("  2. " + i18n.Pick(lang,
			"Tier 2 — container_exec (Unlock `container exec <name> -- <cmd>`)",
			"Tier 2 — container_exec（解鎖 Docker 容器內指令執行）"))
		fmt.Println("  3. " + i18n.Pick(lang,
			"Tier 3 — host_root [HIGH RISK] (Unlock `host exec -- <cmd>` full VPS control)",
			"Tier 3 — host_root [高風險]（解鎖宿主機最高權限，可控制整台 VPS）"))
		fmt.Println("  l. " + i18n.Pick(lang,
			"Quick Lock -> Reset immediately to Tier 1 (standard)",
			"一鍵鎖定 -> 立即回復預設 Tier 1 (standard)"))
		fmt.Println("  00. " + i18n.Pick(lang, "Back to Main Menu", "返回主選單"))
		fmt.Println("==================================================================")

		sel := strings.ToLower(strings.TrimSpace(prompt(r, i18n.Pick(lang, "Select tier [0/1/2/3/l/00]: ", "請選擇權限等級 [0/1/2/3/l/00]："))))
		var target string
		switch sel {
		case "00", "q", "back", "":
			return
		case "0":
			target = config.ConsoleTierReadOnly
		case "1", "l":
			target = config.ConsoleTierStandard
		case "2":
			target = config.ConsoleTierContainerExec
		case "3":
			fmt.Println("\n  [WARNING] " + i18n.Pick(lang,
				"Tier 3 (host_root) allows full admin sessions in the Web Control Console to execute arbitrary host OS commands.",
				"Tier 3 (host_root) 將允許 Web 指令台中的完整管理員會話直接執行宿主機系統指令。"))
			confirm := strings.TrimSpace(prompt(r, i18n.Pick(lang,
				"Type UNLOCK-HOST-ROOT to confirm (anything else cancels): ",
				"請輸入 UNLOCK-HOST-ROOT 以確認解鎖（其他任意鍵取消）：")))
			if confirm != "UNLOCK-HOST-ROOT" {
				fmt.Println("  " + i18n.Pick(lang, "Cancelled. Privilege tier unchanged.", "已取消，權限等級未變更。"))
				continue
			}
			target = config.ConsoleTierHostRoot
		default:
			fmt.Println("  " + i18n.Pick(lang, "Invalid choice.", "無效選項。"))
			continue
		}

		if err := a.Cfg.Update(func(c *config.Config) error {
			c.ConsolePrivilegeTier = target
			return nil
		}); err != nil {
			fmt.Printf("  Error saving config: %v\n", err)
			continue
		}
		fmt.Printf("  ✓ %s: %s (Tier %d). %s\n",
			i18n.Pick(lang, "Console privilege tier updated to", "指令台權限等級已更新為"),
			target, config.ConsoleTierLevel(target),
			i18n.Pick(lang, "Active immediately (no daemon restart needed).", "已即時生效（無需重啟守護進程）。"))
	}
}
