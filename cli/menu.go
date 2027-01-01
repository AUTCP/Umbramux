package cli

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/umbramux/umbramux/i18n"
	"github.com/umbramux/umbramux/internal/version"
	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/certs"
	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/docker"
	"github.com/umbramux/umbramux/umbramux-core/escapehatch"
	"github.com/umbramux/umbramux/umbramux-core/ingress"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/monitor"
	"github.com/umbramux/umbramux/umbramux-core/portmgr"
	"github.com/umbramux/umbramux/umbramux-core/api"
	"github.com/umbramux/umbramux/umbramux-core/recipes"
	"github.com/umbramux/umbramux/umbramux-core/registry"
	umbramuxruntime "github.com/umbramux/umbramux/umbramux-core/runtime"
	"github.com/umbramux/umbramux/umbramux-core/store"
	"github.com/umbramux/umbramux/umbramux-core/traffic"
)

type App struct {
	Cfg      *config.Config
	Store    *store.Store
	Reg      *registry.Registry
	Orch     *docker.Orchestrator
	Escape   *escapehatch.Manager
	Recipes  *recipes.Engine
	Monitor  *monitor.Collector
	Certs    *certs.Manager
	Ingress  *ingress.Manager
	PortMgr  *portmgr.Manager
	Runtime  *umbramuxruntime.Manager
	Features api.FeatureRouter
	Traffic  *traffic.Manager
}

func (a *App) L(zhTW, en string) string {
	return en
}

func (a *App) RunMenu() {

	sigCh := make(chan os.Signal, 1)
	doneCh := make(chan struct{})
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	defer func() {
		signal.Stop(sigCh)
		close(doneCh)
	}()
	go func() {
		select {
		case <-sigCh:
			fmt.Println()
			a.printQuickCommandBar("Exited Console via Ctrl+C")
			os.Exit(0)
		case <-doneCh:
		}
	}()

	reader := bufio.NewReader(os.Stdin)
	if !a.Cfg.Initialized {
		ans := prompt(reader, "First-time setup is not complete yet. Launch Setup Wizard now? [Y/n]: ")
		if strings.EqualFold(ans, "n") {
			_ = a.Cfg.Update(func(c *config.Config) error {
				c.Initialized = true
				c.ConfigVersion = config.Version
				return nil
			})
		} else {
			a.RunWizardWithLang(reader, "")
		}
	}

	for {
		a.printBanner()
		lang := a.Cfg.GetCLILanguage()
		tr := i18n.NewTranslator(lang, a.Cfg.DataDir)
		fmt.Println("  " + tr.T("sec_1x"))
		fmt.Println("  " + tr.T("m_10"))
		fmt.Println("  " + tr.T("m_11"))
		fmt.Println("  " + tr.T("m_12"))
		fmt.Println("  " + tr.T("m_13"))
		fmt.Println("  " + i18n.Pick(lang,
			"14. Announcements & Current Release Dev Status (On-Demand)",
			"14. 官方公告與本版本開發狀態（主動查詢）"))
		fmt.Println()
		fmt.Println("  " + tr.T("sec_2x"))
		fmt.Println("  " + tr.T("m_20"))
		fmt.Println("  " + tr.T("m_21"))
		fmt.Println("  " + tr.T("m_22"))
		fmt.Println("  " + tr.T("m_23"))
		fmt.Println("  " + i18n.Pick(lang,
			"24. Kernel Manager (Install / Uninstall & 8-Kernel Level-2 Submenu)",
			"24. 內核管理（安裝 / 卸載與二級 8 內核子選單）"))
		fmt.Println("  " + i18n.Pick(lang,
			"25. App Store Templates & Compose Security Scanner",
			"25. 應用商店範本與 Compose 安全掃描"))
		fmt.Println()
		fmt.Println("  " + tr.T("sec_3x"))
		fmt.Println("  " + tr.T("m_30"))
		fmt.Println("  " + tr.T("m_31"))
		fmt.Println("  " + tr.T("m_32"))
		fmt.Println("  " + i18n.Pick(lang,
			"33. Control Console Privilege Tier (Lock / Unlock Docker & Host Control)",
			"33. 指令台權限分級鎖定（解鎖／鎖定 Docker 與宿主機最高權限）"))
		fmt.Println()
		fmt.Println("  " + tr.T("sec_4x"))
		fmt.Println("  " + tr.T("m_40"))
		fmt.Println("  " + tr.T("m_41"))
		fmt.Println("  " + tr.T("m_42"))
		fmt.Println("  " + tr.T("m_43"))
		fmt.Println("  " + tr.T("m_44"))
		fmt.Println("  " + tr.T("m_45"))
		fmt.Println()
		fmt.Println("  " + tr.T("sec_5x"))
		fmt.Println("  " + tr.T("m_50"))
		fmt.Println("  " + tr.T("m_51"))
		fmt.Println("  " + tr.T("m_52"))
		fmt.Println("  " + tr.T("m_53"))
		fmt.Println("  " + i18n.Pick(lang,
			"54. Dual-Mode Proxy Configurator (Preset / Full Custom + Preview)",
			"54. 雙模式代理建置器（快速預設 / 全自訂與乾跑預覽）"))
		fmt.Println("  " + i18n.Pick(lang,
			"55. Proxy-Native TLS & Built-in Camouflage (/srv/webroot)",
			"55. 代理原生 TLS 與內建偽裝站 (/srv/webroot)"))
		fmt.Println()
		fmt.Println("  " + tr.T("sec_6x"))
		fmt.Println("  " + tr.T("m_60"))
		fmt.Println("  " + tr.T("m_61"))
		fmt.Println()
		fmt.Println("  " + tr.T("sec_7x"))
		fmt.Println("  " + tr.T("m_70"))
		fmt.Println("  " + tr.T("m_71"))
		fmt.Println()
		fmt.Println("  " + tr.T("sec_8x"))
		fmt.Println("  " + tr.T("m_80"))
		fmt.Println("  " + tr.T("m_81"))
		fmt.Println("  " + tr.T("m_82"))
		fmt.Println("  " + tr.T("m_83"))
		fmt.Println()
		fmt.Println("  " + tr.T("sec_9x"))
		fmt.Println("  " + tr.T("m_90"))
		fmt.Println("  " + tr.T("m_91"))
		fmt.Println()
		fmt.Println("  " + tr.T("sec_exp"))
		fmt.Println("  " + tr.T("m_c"))
		fmt.Println("  " + tr.T("m_p"))
		fmt.Println("  " + tr.T("m_e"))
		fmt.Println("  --------------------------------------------------------------")
		fmt.Println("  " + tr.T("m_00"))
		fmt.Println("  " + i18n.Pick(lang,
			"Quick Cmd: um-ui / umbramux | umbramux info | umbramux qr | umbramux rescue",
			"快捷指令：um-ui / umbramux | umbramux info | umbramux qr | umbramux rescue"))
		fmt.Println("==================================================================")

		choice := strings.ToLower(prompt(reader, tr.T("prompt_choice")))
		didLoop := false
		switch choice {
		case "00", "0", "q", "exit":
			a.printQuickCommandBar("Bye! Re-open the console anytime")
			return

		case "10":
			a.menuSystemOverview()
		case "11":
			a.menuConfigDoctor(reader)
		case "12":
			a.RunWizardWithLang(reader, "")
		case "13":
			a.menuSwitchLanguage(reader)
			didLoop = true
		case "14":
			a.menuNoticesAndDevStatus(reader)
			didLoop = true

		case "20":
			a.menuBrowseAndInstall(reader)
		case "21":
			a.menuKernelVersions(reader)
		case "22":
			a.menuManageInstance(reader)
			didLoop = true
		case "23":
			a.menuDockerManager(reader)
			didLoop = true
		case "24":
			a.menuKernelLifecycleAndLegacy(reader)
		case "25":
			a.menuAppStoreQuick(reader)

		case "30":
			a.menuPanelModeAndTLS(reader)
			didLoop = true
		case "31":
			a.menuQuickCredentials(reader)
			didLoop = true
		case "32":
			a.menuCerts(reader)
			didLoop = true
		case "33":
			a.menuConsolePrivilegeTier(reader)
			didLoop = true

		case "40":
			a.menuPortMatrix()
		case "41":
			a.menuSetPortMode(reader)
		case "42":
			a.menuPortRulesAndApply(reader)
			didLoop = true
		case "43":
			a.menuActiveProbeWidget(reader)
		case "44":
			a.menuWebroot(reader)
		case "45":
			a.menuPortHopping(reader)
			didLoop = true

		case "50":
			a.menuQuickProvisionNode(reader)
		case "51":
			a.menuCleanupNodes(reader)
		case "52":
			a.menuExport(reader)
			didLoop = true
		case "53":
			a.menuLegacyMigration(reader)
			didLoop = true
		case "54":
			a.menuDualModeProxyBuilder(reader)
		case "55":
			a.menuProxyTLSAndCamouflage(reader)

		case "60":
			a.menuEscapeHatch(reader)
			didLoop = true
		case "61":
			a.menuRuntime(reader)
			didLoop = true

		case "70":
			a.menuLogsAndTelemetry(reader)
		case "71":
			a.menuBackupRestore(reader)

		case "80":
			a.menuVPSDiagnostics(reader)
			didLoop = true
		case "81":
			a.menuRPRXScore()
		case "82":
			a.menuRPRXHardening(reader)
			didLoop = true
		case "83":
			a.menuBBRTuning(reader)

		case "90":
			a.menuRestartContainers(reader)
			didLoop = true
		case "91":
			a.menuRestartDaemon()

		case "c", "cmd", "help":
			fmt.Print(RenderCommandCheatsheet(a.Cfg.GetCLILanguage()))
		case "p", "path", "paths", "rescue":
			fmt.Print(RenderRescueGuide(a.Cfg.DataDir, a.Cfg.GetCLILanguage()))
		case "e", "raw", "edit", "expert":
			a.menuExpertRawMode(reader)
			didLoop = true
		case "aether-poem", "umbramux aether-poem", "um-ui aether-poem":
			fmt.Print(ingress.RenderAetherPoemTerminal())
		default:
			fmt.Println(i18n.TWithDataDir(a.Cfg.GetCLILanguage(), "invalid_choice", a.Cfg.DataDir))
		}
		if !didLoop {
			fmt.Println()
			prompt(reader, i18n.TWithDataDir(a.Cfg.GetCLILanguage(), "press_enter", a.Cfg.DataDir))
		}
	}
}

func (a *App) printQuickCommandBar(title string) {
	lang := a.Cfg.GetCLILanguage()
	fmt.Println("==================================================================")
	fmt.Println("  " + title)
	fmt.Println("------------------------------------------------------------------")
	fmt.Println("  " + i18n.Pick(lang,
		"Re-open Control Deck : um-ui  or  umbramux",
		"重新開啟控制台       ：um-ui  或  umbramux"))
	fmt.Println("  " + i18n.Pick(lang,
		"Useful CLI Shortcuts : umbramux info | umbramux status | umbramux qr | umbramux doctor | umbramux rescue",
		"常用 CLI 快捷指令    ：umbramux info | umbramux status | umbramux qr | umbramux doctor | umbramux rescue"))
	fmt.Println("==================================================================")
}

func (a *App) pauseSubmenu(r *bufio.Reader) {
	fmt.Println()
	prompt(r, i18n.TWithDataDir(a.Cfg.GetCLILanguage(), "press_enter_stay", a.Cfg.DataDir))
}

func (a *App) menuCustomLanguageLibrary(r *bufio.Reader, targetMode string) (string, bool) {
	for {
		curLang := a.Cfg.GetCLILanguage()
		cat := contract.ScanCustomLocales(a.Cfg.DataDir)
		fmt.Println("\n------------------------------------------------------------------")
		fmt.Printf("  %s (max %d | A-Z)\n",
			i18n.Pick(curLang, "Custom Language Library [Level 2]", "自訂語言庫 [二級選單]"),
			cat.MaxItems)
		fmt.Println("------------------------------------------------------------------")
		fmt.Printf("  %s : %s\n", i18n.Pick(curLang, "Template File", "系統範本路徑 "), filepath.ToSlash(cat.TemplatePath))
		fmt.Printf("  %s : %s\n", i18n.Pick(curLang, "Custom Folder", "自訂語言目錄 "), filepath.ToSlash(cat.CustomDir))

		if !cat.HasUserFiles {
			fmt.Println("")
			fmt.Println("  " + i18n.Pick(curLang,
				"[Notice / 提示] No user custom locale files detected yet. / 尚未检测到用户放入的自定义语言文件。",
				"[提示] 目前尚未偵測到使用者放入的自訂語言檔案。"))
			fmt.Println("  " + i18n.Pick(curLang,
				"How to add custom languages / 如何添加自定义语言：",
				"如何新增自訂語言："))
			fmt.Println("    1) " + i18n.Pick(curLang,
				"Press 'E' to generate/reset the en-US reference template at custom.json / 按 'E' 生成或重置英文参考模板 custom.json",
				"按 'E' 產生／重設英文基準參考範本 custom.json，或"))
			fmt.Println("    2) " + i18n.Pick(curLang,
				"Drop translated .json pack(s) into "+filepath.ToSlash(cat.CustomDir)+"/ (A-Z, max 98) / 将翻译好的 .json 语言包放入该目录（按 A-Z 排序，最多 98 份）",
				"將翻譯好的 .json 語言包放進 "+filepath.ToSlash(cat.CustomDir)+"/（自動依 A-Z 排序，最多 98 份）。"))
			fmt.Println("    3) " + i18n.Pick(curLang,
				"Set \"meta.name\" (and \"_umbramux_custom_locale\": true or omit it), then press 'R' to rescan. / 在 JSON 内设置 meta.name 后按 'R' 重新扫描。",
				"在 JSON 內設定 \"meta.name\"（並將 \"_umbramux_custom_locale\" 設為 true 或省略），再按 'R' 重新掃描。"))
		}

		fmt.Println("")
		for _, entry := range cat.Entries {
			tag := entry.Status
			if entry.Loaded {
				tag = fmt.Sprintf("loaded, %d keys, %s", entry.KeyCount, entry.Dir)
			} else if entry.Error != "" {
				tag = fmt.Sprintf("invalid: %s", entry.Error)
			}
			fmt.Printf("  %02d. %-42s [%s]\n", entry.Index, entry.DisplayName, tag)
		}
		if cat.OverflowCount > 0 {
			fmt.Printf("  ⚠️  %s\n", i18n.Pick(curLang,
				fmt.Sprintf("Overflow: %d additional .json file(s) exceeded the %d-item cap and were skipped.", cat.OverflowCount, cat.MaxItems),
				fmt.Sprintf("超出上限：目錄內另有 %d 份 .json 超過 %d 項上限，已自動略過。", cat.OverflowCount, cat.MaxItems)))
		}
		fmt.Println("  --------------------------------------------------------------")
		fmt.Println("   E. " + i18n.Pick(curLang, "Export / Reset System Reference Template (custom.json)", "匯出／重設系統英文參考範本 (custom.json)"))
		fmt.Println("   R. " + i18n.Pick(curLang, "Rescan Custom Language Folder", "重新掃描自訂語言資料夾"))
		fmt.Println("   D. " + i18n.Pick(curLang,
			"Switch Back to Default Language (en-US) & Standard Menu / 紧急切换回默认语言 (en-US)",
			"緊急切回預設語言 (en-US) 並返回標準語系選單"))
		fmt.Println("   0. " + i18n.Pick(curLang,
			"Back to Level 1 Language Menu / 返回第一层语言菜单",
			"返回第一層語言選單"))

		raw := strings.TrimSpace(prompt(r, i18n.Pick(curLang,
			"Select / 请选择 [01-99 / E Template / R Rescan / D Default en-US / 0 Back]: ",
			"請選擇 [01-99 / E 範本 / R 重掃 / D 切回預設英文 / 0 返回]: ")))
		low := strings.ToLower(raw)
		switch low {
		case "0", "00", "q", "":
			return "", false
		case "d", "default", "reset-en":
			_ = a.Cfg.Update(func(c *config.Config) error {
				c.Language = "en"
				c.UILanguage = ""
				c.CLILanguage = ""
				return nil
			})
			fmt.Println(i18n.Pick(curLang,
				"✓ Reset to default language: English (en-US). Returning to standard language menu.",
				"✓ 已強制切回預設語言：English (en-US)，正返回標準語言選單。"))
			return "en", true
		case "e", "export", "template":
			p, err := contract.ResetCustomLocaleTemplate(a.Cfg.DataDir)
			if err != nil {
				fmt.Printf("  ✗ %v\n", err)
			} else {
				fmt.Printf("  ✓ %s: %s\n",
					i18n.Pick(curLang, "Wrote en-US reference template", "已寫入英文參考範本"),
					filepath.ToSlash(p))
			}
			continue
		case "r", "rescan", "reload":
			fmt.Println("  ✓ " + i18n.Pick(curLang, "Rescanned custom locale folder.", "已重新掃描自訂語言資料夾。"))
			continue
		}

		var chosen *contract.CustomLocaleEntry
		if num, err := strconv.Atoi(low); err == nil && num >= 1 && num <= len(cat.Entries) {
			c := cat.Entries[num-1]
			chosen = &c
		} else {
			for i := range cat.Entries {
				if strings.EqualFold(cat.Entries[i].ID, raw) || strings.EqualFold(cat.Entries[i].Slug, raw) {
					c := cat.Entries[i]
					chosen = &c
					break
				}
			}
		}
		if chosen == nil {
			fmt.Println("  " + i18n.Pick(curLang, "Invalid selection. Enter a listed number (01-99), D for default en-US, or 0 to go back.", "無效選擇，請輸入列表編號 (01-99)、按 D 切回預設英文或按 0 返回。"))
			continue
		}
		if !chosen.Exists {
			fmt.Println("  " + i18n.Pick(curLang,
				"File does not exist yet. Press 'E' to create the system reference template first.",
				"該檔案尚未建立，請先按 'E' 建立系統英文參考範本。"))
			continue
		}
		if !chosen.Loaded {
			fmt.Printf("  %s [%s]\n",
				i18n.Pick(curLang, "Pack is currently not active", "此語言包目前尚未啟用"),
				chosen.Status)
			if chosen.Error != "" {
				fmt.Printf("  Error: %s\n", chosen.Error)
			} else {
				fmt.Println("  " + i18n.Pick(curLang,
					"Tip: Edit the JSON file, set \"_umbramux_custom_locale\": true (or omit it), add your translated keys, then press 'R'.",
					"提示：請編輯該 JSON 檔，將 \"_umbramux_custom_locale\" 設為 true（或移除該欄）並填入翻譯詞條，再按 'R' 重掃。"))
			}
			continue
		}

		if targetMode == "pick_only" {
			return chosen.ID, true
		}
		_ = a.Cfg.Update(func(c *config.Config) error {
			switch targetMode {
			case "ui":
				c.UILanguage = chosen.ID
			case "cli":
				c.CLILanguage = chosen.ID
			default:
				c.Language = chosen.ID
				c.UILanguage = ""
				c.CLILanguage = ""
			}
			return nil
		})
		fmt.Printf("  ✓ %s: %s (%s, %d keys, fallback=%s)\n",
			i18n.Pick(curLang, "Activated custom language", "已套用自訂語言"),
			chosen.DisplayName, chosen.ID, chosen.KeyCount, chosen.Fallback)
		return chosen.ID, true
	}
}

func (a *App) menuSwitchLanguage(r *bufio.Reader) {
	for {
		curLang := a.Cfg.GetCLILanguage()
		curCanonical := i18n.CanonicalCode(curLang)
		uiCanonical := i18n.CanonicalCode(a.Cfg.GetUILanguage())
		customCat := contract.ScanCustomLocales(a.Cfg.DataDir)
		fmt.Println("\n------------------------------------------------------------------")
		fmt.Printf("  %s (CLI: %s | Web UI: %s)\n",
			i18n.Pick(curLang, "Switch Interface Language [Level 1]", "切換介面語言與外置語言包 [第一層]"),
			curCanonical, uiCanonical)
		fmt.Println("------------------------------------------------------------------")
		fmt.Println("  [Locale Engine / 多语言运行机制]")
		fmt.Println("  1) Missing-Pack Fallback / 无语言缺包退格: missing or corrupt packs fall back safely without crashing.")
		fmt.Println("  2) 5-Level Guard / 5 级防崩溃退格: file -> surface -> 18 scopes -> per-key -> FNV-1a src_hash drift isolation.")
		fmt.Println("  3) Chinese Fallback / 中文专属退格链: zh-TW -> zh-CN (Built-in) -> en-US (ms-MY -> id-ID -> en-US).")
		fmt.Println("  4) Version Tags / 版本标签体系: Root Language (en-US); Plugin Follow · Latest (zh-CN/zh-TW); Stagnate · compatible (Track 2 external packs).")
		fmt.Println("------------------------------------------------------------------")
		for _, lang := range contract.AnnotatedLocales(a.Cfg.DataDir) {
			cur := ""
			if !lang.EasterEgg && !lang.CustomMenu && strings.EqualFold(lang.Code, curCanonical) {
				cur = "  [✓]"
			}
			if lang.CustomMenu {
				countTag := fmt.Sprintf("files=%d/%d", customCat.TotalFilesFound, customCat.MaxItems-1)
				if strings.HasPrefix(curCanonical, "custom") {
					cur = "  [✓ " + curCanonical + "]"
				}
				fmt.Printf("  %2d. %s (%s)%s\n", lang.Index, lang.Name, countTag, cur)
				continue
			}
			displayLabel := lang.Name
			if lang.StatusLabel != "" {
				displayLabel += " " + lang.StatusLabel
			}
			fmt.Printf("  %2d. %s%s\n", lang.Index, displayLabel, cur)
		}
		fmt.Printf("   U. %s (Web UI: %s | SSH CLI: %s)\n",
			i18n.Pick(curLang, "Set Web UI & SSH CLI Languages Separately", "分別設定 Web UI 與 SSH CLI 語系"),
			uiCanonical, curCanonical)
		fmt.Println("   0. " + i18n.Pick(curLang, "Back to Main Menu", "返回主選單"))

		raw := strings.TrimSpace(prompt(r, i18n.Pick(curLang,
			"Select [1-19 Languages / 20 Custom Library / U Split / 0 Back]: ",
			"請選擇 [1-19 語言 / 20 自訂語言庫 / U 分離設定 / 0 返回]: ")))
		low := strings.ToLower(raw)

		if low == "0" || low == "00" || low == "q" || low == "" {
			return
		}
		if low == "19" || i18n.IsHiddenHebrewTrigger(raw) {
			_ = a.Cfg.Update(func(c *config.Config) error {
				c.Language = "hbo"
				c.UILanguage = ""
				c.CLILanguage = ""
				return nil
			})
			_, hboSt := contract.LoadExternalLocalePack(a.Cfg.DataDir, "hbo")
			fmt.Printf("  %s\n", contract.HebrewGreeting)
			fmt.Printf("  ✓ Selected Biblical Hebrew (hbo) [RTL] %s.\n", contract.FormatExternalStatusTag(hboSt, contract.Master))
			if !hboSt.Loaded {
				fmt.Printf("  ℹ Place external pack at %s to activate full translations (safe fallback -> en-US).\n",
					filepath.ToSlash(filepath.Join(a.Cfg.LocalesDir(), "hbo.json")))
			}
			a.pauseSubmenu(r)
			continue
		}
		if low == "20" || low == "c" || low == "custom" {
			a.menuCustomLanguageLibrary(r, "both")
			continue
		}
		if low == "u" || low == "split" {
			uiRaw := strings.TrimSpace(prompt(r, i18n.Pick(curLang,
				"  Web UI language [1-19 / 20=Custom Library / clear=sync default]: ",
				"  Web UI 面板語言 [1-19 / 20=自訂語言庫 / clear=跟隨預設]: ")))
			cliRaw := strings.TrimSpace(prompt(r, i18n.Pick(curLang,
				"  SSH CLI language [1-19 / 20=Custom Library / clear=sync default]: ",
				"  SSH 終端控制台語言 [1-19 / 20=自訂語言庫 / clear=跟隨預設]: ")))
			resolveSplit := func(input string) (string, bool) {
				inLow := strings.ToLower(strings.TrimSpace(input))
				if inLow == "" {
					return "", false
				}
				if inLow == "clear" || inLow == "default" {
					return "", true
				}
				if inLow == "20" || inLow == "c" || inLow == "custom" {
					picked, ok := a.menuCustomLanguageLibrary(r, "pick_only")
					return picked, ok
				}
				if inLow == "19" || i18n.IsHiddenHebrewTrigger(input) {
					fmt.Printf("  %s\n", contract.HebrewGreeting)
					return "hbo", true
				}
				if num, err := strconv.Atoi(inLow); err == nil && num >= 1 && num <= 18 {
					std := i18n.StandardLanguages()
					code := std[num-1].Code
					if code == "en-US" {
						return "en", true
					}
					return code, true
				}
				canon := i18n.CanonicalCode(input)
				if canon == "en-US" {
					return "en", true
				}
				return canon, true
			}
			uiVal, uiSet := resolveSplit(uiRaw)
			cliVal, cliSet := resolveSplit(cliRaw)
			_ = a.Cfg.Update(func(c *config.Config) error {
				if uiSet {
					c.UILanguage = uiVal
				}
				if cliSet {
					c.CLILanguage = cliVal
				}
				return nil
			})
			fmt.Printf("  ✓ %s (Web UI: %s | SSH CLI: %s)\n",
				i18n.Pick(a.Cfg.GetCLILanguage(), "Updated split locales", "已更新分離語系設定"),
				i18n.CanonicalCode(a.Cfg.GetUILanguage()),
				i18n.CanonicalCode(a.Cfg.GetCLILanguage()))
			a.pauseSubmenu(r)
			continue
		}

		stdSlots := i18n.StandardLanguages()
		var picked *contract.LocaleSlot
		if num, err := strconv.Atoi(low); err == nil && num >= 1 && num <= len(stdSlots) {
			s := stdSlots[num-1]
			picked = &s
		} else {
			for i := range stdSlots {
				if strings.EqualFold(stdSlots[i].Code, raw) || (stdSlots[i].Alias != "" && strings.EqualFold(stdSlots[i].Alias, raw)) {
					s := stdSlots[i]
					picked = &s
					break
				}
			}
		}
		if picked == nil {
			fmt.Println(i18n.Pick(curLang, "Invalid choice; language unchanged.", "無效選擇，維持原語言不變。"))
			a.pauseSubmenu(r)
			continue
		}

		saveCode := picked.Code
		if saveCode == "en-US" {
			saveCode = "en"
		}
		_ = a.Cfg.Update(func(c *config.Config) error {
			c.Language = saveCode
			c.UILanguage = ""
			c.CLILanguage = ""
			return nil
		})
		cleanPickedName := strings.TrimSpace(strings.TrimSuffix(picked.Name, "(External pack)"))
		if picked.Builtin {
			fmt.Printf("  ✓ %s: %s (%s)\n",
				i18n.Pick(saveCode, "Interface language updated", "已切換介面語言"),
				cleanPickedName, picked.Code)
		} else {
			extSt := i18n.GuardStatus(picked.Code, a.Cfg.DataDir)
			if extSt.Loaded {
				fmt.Printf("  ✓ %s: %s (%s, %d keys loaded)\n",
					i18n.Pick(saveCode, "Interface language updated", "已切換介面語言"),
					cleanPickedName, picked.Code, extSt.KeyCount)
				if len(extSt.TrippedSurfaces) > 0 || len(extSt.TrippedScopes) > 0 || extSt.DriftBlockedKeys > 0 {
					fmt.Printf("  ℹ 5-Level Guard / 5 级防崩溃保护: tripped_surfaces=%v tripped_scopes=%v drift_blocked=%d (affected items safely fall back / 异常项已自动安全回退)\n",
						extSt.TrippedSurfaces, extSt.TrippedScopes, extSt.DriftBlockedKeys)
				}
			} else {
				fbChain := strings.Join(i18n.FallbackChain(picked.Code), " -> ")
				targetPath := filepath.ToSlash(filepath.Join(a.Cfg.LocalesDir(), picked.Code+".json"))
				fmt.Printf("  ✓ %s: %s (%s) — %s %s\n",
					i18n.Pick(saveCode, "Saved locale preference", "已儲存語言偏好"),
					cleanPickedName, picked.Code,
					i18n.Pick(saveCode, "external pack not installed yet; safe fallback active / 外置语言包尚未安装，已启用安全回退链:", "尚未偵測到外置語言包，已啟用安全詞條回退鏈："),
					fbChain)
				fmt.Printf("  ℹ %s: %s\n",
					i18n.Pick(saveCode, "Place or download pack via Web UI Settings -> Download External Pack / 请放置或于 Web UI 设置中按需下载语言包至", "可放置或於 Web UI 按需下載語言包至"),
					targetPath)
			}
		}
		a.pauseSubmenu(r)
	}
}

func (a *App) printBanner() {
	lang := a.Cfg.GetCLILanguage()
	dockerOK := a.Orch.CheckDocker(context.Background())
	dockerBadge := "OFFLINE"
	if dockerOK {
		dockerBadge = "ONLINE"
	}
	running := 0
	allInsts := a.Store.ListInstances()
	for _, inst := range allInsts {
		if inst.Status == model.StatusRunning {
			running++
		}
	}
	pEd := a.Cfg.GetProxyEdition()
	rEd := a.Cfg.GetRuntimeEdition()
	edLabel := i18n.Pick(lang, "Standard", "標準版")
	switch {
	case pEd == config.EditionFull && rEd == config.EditionFull:
		edLabel = i18n.Pick(lang, "Full (Proxy+App)", "全內核 (代理+應用)")
	case pEd == config.EditionFull:
		edLabel = i18n.Pick(lang, "Proxy:Full / App:Std", "代理:全核 / 應用:標準")
	case rEd == config.EditionFull:
		edLabel = i18n.Pick(lang, "Proxy:Std / App:Full", "代理:標準 / 應用:全核")
	}
	panelDesc := fmt.Sprintf("%s/%s", a.Cfg.PanelMode, a.Cfg.PanelTLSTier)
	fmt.Println("==================================================================")
	fmt.Printf("  Umbramux %s [%s] | %s | Docker: %s\n", version.DisplayVersion(), i18n.CanonicalCode(lang), edLabel, dockerBadge)
	fmt.Printf("  %s %-26s | %s %d/%d | %s %d\n",
		i18n.Pick(lang, "Panel:", "面板:"), panelDesc,
		i18n.Pick(lang, "Instances:", "實例:"), running, len(allInsts),
		i18n.Pick(lang, "Nodes:", "節點:"), len(a.Store.ListNodes()))

	var doc featureDoctorReport
	if _, err := a.callFeature(context.Background(), "GET", "security/doctor", nil, nil, &doc); err == nil && !doc.Healthy {
		fmt.Printf("  ⚠️ %s (%d) -> %s\n",
			i18n.Pick(lang, "Config/Env alerts", "設定/環境告警"), len(doc.Issues),
			i18n.Pick(lang, "open [11] Config Health Doctor to inspect/fix", "請進入 [11] 設定體檢查看與修復"))
	}
	fmt.Println("==================================================================")
}

func prompt(r *bufio.Reader, label string) string {
	fmt.Print(label)
	line, _ := r.ReadString('\n')
	return strings.TrimSpace(line)
}

func (a *App) printCmdResult(out string, err error) {
	if err != nil {
		fmt.Println("Failed: ", err)
		return
	}
	if strings.TrimSpace(out) != "" {
		fmt.Println(strings.TrimSpace(out))
	} else {
		fmt.Println("✓ Completed successfully.")
	}
}
