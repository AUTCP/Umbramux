package cli

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/umbramux/umbramux/i18n"
	"github.com/umbramux/umbramux/internal/version"
	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/certs"
	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/netutil"
)

func (a *App) RunWizard(r *bufio.Reader) {
	a.RunWizardWithLang(r, "")
}

func (a *App) RunWizardWithLang(r *bufio.Reader, preselectedLang string) {
	if r == nil {
		r = bufio.NewReader(os.Stdin)
	}
	if strings.TrimSpace(preselectedLang) != "" {
		canonPre := i18n.CanonicalCode(preselectedLang)
		if canonPre == "en-US" {
			canonPre = "en"
		}
		_ = a.Cfg.Update(func(c *config.Config) error {
			c.Language = canonPre
			return nil
		})
	}

	lang := a.Cfg.GetCLILanguage()
	fmt.Println("\n==================================================================")
	fmt.Printf("  Umbramux %s %s\n", version.DisplayVersion(), i18n.Pick(lang, "Setup Wizard", "初始化精靈"))
	fmt.Println("==================================================================")

	if strings.TrimSpace(preselectedLang) == "" {
		selectedLang := "en"
		for {
			fmt.Println("\n[1/5] Select Interface Language / 请选择界面语言:")
			for _, item := range contract.AnnotatedLocales(a.Cfg.DataDir) {
				displayLabel := item.Name
				if item.StatusLabel != "" {
					displayLabel += " " + item.StatusLabel
				}
				fmt.Printf("  %2d. %s\n", item.Index, displayLabel)
			}
			fmt.Println("   0. Exit / Cancel Setup Wizard (退出 / 取消向导)")
			rawChoice := strings.TrimSpace(prompt(r, "Select / 请选择 [1-19 / 20 Custom / 0 Exit, default 1]: "))
			lowChoice := strings.ToLower(rawChoice)
			if lowChoice == "0" || lowChoice == "00" || lowChoice == "q" {
				fmt.Println("Setup Wizard cancelled. / 已取消初始化向导。")
				return
			}
			if lowChoice == "19" || i18n.IsHiddenHebrewTrigger(rawChoice) {
				selectedLang = "hbo"
				fmt.Printf("  %s\n", contract.HebrewGreeting)
				fmt.Println("  ✓ Selected Biblical Hebrew (hbo) [RTL].")
				break
			}
			if lowChoice == "20" || lowChoice == "c" || lowChoice == "custom" {
				if pickedID, ok := a.menuCustomLanguageLibrary(r, "pick_only"); ok && pickedID != "" {
					selectedLang = pickedID
					break
				}
				continue
			}
			if lowChoice == "" || lowChoice == "1" || lowChoice == "01" || lowChoice == "en" || lowChoice == "en-us" {
				selectedLang = "en"
				break
			}
			stdSlots := i18n.StandardLanguages()
			if num, err := strconv.Atoi(lowChoice); err == nil && num >= 1 && num <= len(stdSlots) {
				code := stdSlots[num-1].Code
				if code == "en-US" {
					selectedLang = "en"
				} else {
					selectedLang = code
				}
				if !stdSlots[num-1].Builtin {
					fb := strings.Join(i18n.FallbackChain(code), " -> ")
					fmt.Printf("  ℹ Saved %s (%s); fallback chain: %s\n", stdSlots[num-1].Name, code, fb)
					fmt.Printf("    已保存语言偏好 %s（若外置包尚未下载，将自动沿回退链 %s 安全显示）。\n", code, fb)
				}
				break
			}
			fmt.Println("  Invalid option. Please select 1-19, 20, or 0 to exit. / 无效选项，请选择 1-19、20 或 0 退出。")
		}
		_ = a.Cfg.Update(func(c *config.Config) error {
			c.Language = selectedLang
			return nil
		})
		lang = selectedLang
	} else {
		fmt.Printf("\n[1/5] %s: %s\n",
			i18n.Pick(lang, "Using language selected during installation", "沿用安裝階段所選介面語言"),
			i18n.CanonicalCode(lang))
	}

	fmt.Println("\n[2/5] " + i18n.Pick(lang,
		"Scanning Host Environment, BBR & Legacy Core Paths...",
		"掃描宿主機環境、TCP BBR 與舊版內核殘留路徑..."))
	var audit featureHostAuditReport
	_, _ = a.callFeature(context.Background(), "GET", "security/host-audit", nil, nil, &audit)
	fmt.Printf("  OS: %s/%s | %s: %s (BBR=%v)\n",
		audit.OS, audit.Arch, i18n.Pick(lang, "TCP Congestion", "TCP 壅塞控制"), audit.TCPCongest, audit.BBREnabled)
	if audit.HasConflicts {
		fmt.Println("  ⚠️ " + i18n.Pick(lang,
			"Detected existing host binaries or panels at standard official paths:",
			"偵測到宿主機已有其他代理內核或面板執行檔："))
		for _, f := range audit.Findings {
			fmt.Printf("     - %s (%s)\n", f.Path, f.Description)
		}
		fmt.Println("  " + i18n.Pick(lang, "Coexistence Options:", "共存處理選項："))
		fmt.Println("    1. " + i18n.Pick(lang,
			"Keep host binaries untouched; isolate Umbramux in Docker slots (Recommended)",
			"保留宿主機原程式不動，Umbramux 全部隔離在 Docker 槽位（推薦）"))
		fmt.Println("    2. " + i18n.Pick(lang,
			"Import 3x-ui SQLite database later via menu [53]",
			"稍後透過選單 [53] 匯入 3x-ui SQLite 資料庫"))
		fmt.Println("    3. " + i18n.Pick(lang,
			"Register custom upstream core image or download URL",
			"自訂上游內核 Docker 映像或下載網址"))
		if c := prompt(r, i18n.Pick(lang, "  Select [1-3, default 1]: ", "  請選擇 [1-3，預設 1]: ")); c == "3" || c == "03" {
			mod := prompt(r, i18n.Pick(lang, "  Module ID (e.g. xray): ", "  模組代號 (例如 xray): "))
			img := prompt(r, i18n.Pick(lang, "  Custom image or download URL: ", "  自訂映像或下載網址: "))
			if mod != "" && img != "" {
				if a.Cfg.CustomCoreURLs == nil {
					a.Cfg.CustomCoreURLs = map[string]string{}
				}
				a.Cfg.CustomCoreURLs[mod] = img
			}
		}
	} else {
		fmt.Println("  ✓ " + i18n.Pick(lang,
			"No conflicting host kernels or legacy panels detected.",
			"未偵測到衝突的宿主機內核或舊版面板。"))
	}

	fmt.Println("\n[3/5] " + i18n.Pick(lang,
		"Select Independent Proxy & App/Runtime Editions (Lazy-Pull on demand):",
		"分別選擇「代理內核」與「應用執行環境」版本規模（皆為按需拉取 Lazy-Pull）："))
	fmt.Println("  " + i18n.Pick(lang,
		"[3a] Proxy Kernels Edition (Tab 02):",
		"[3a] 代理內核版本（對應 02 代理管理）："))
	fmt.Println("    1. " + i18n.Pick(lang,
		"Proxy Standard — 5 Modern Primary Cores: Xray (latest PQC) + Sing-box + Hysteria 2 + WireGuard + NaiveProxy (no legacy bloat)",
		"代理標準版 — 5 大現代主力核心：Xray (最新 PQC) + Sing-box + Hysteria 2 + WireGuard + NaiveProxy（不含舊版冗餘核心）"))
	fmt.Println("    2. " + i18n.Pick(lang,
		"Proxy Full — Unlocks standalone/legacy proxy cores (TUIC v5 / Shadowsocks-Rust / Mihomo / OpenVPN / Legacy Xray & V2Ray)",
		"代理全內核版 — 額外解鎖獨立與舊版代理核心（TUIC v5 / Shadowsocks-Rust / Mihomo / OpenVPN / 舊版 Xray 與 V2Ray）"))
	switch prompt(r, i18n.Pick(lang, "Select Proxy Edition [1-2, default 1]: ", "請選擇代理內核版本 [1-2，預設 1]: ")) {
	case "2", "02", "full":
		a.Cfg.ProxyEdition = config.EditionFull
	default:
		a.Cfg.ProxyEdition = config.EditionStandard
	}

	fmt.Println("  " + i18n.Pick(lang,
		"[3b] App & Runtime Edition (Tab 03):",
		"[3b] 應用與執行環境版本（對應 03 應用與執行中心）："))
	fmt.Println("    1. " + i18n.Pick(lang,
		"App & Runtime Standard — Lean baseline: Nginx / Caddy + Python / Node.js / Go / Bash + Redis / Cron",
		"應用標準版 — 輕量基線：Nginx / Caddy + Python / Node.js / Go / Bash + Redis / Cron"))
	fmt.Println("    2. " + i18n.Pick(lang,
		"App & Runtime Full — Adds heavy compilers (C++ / Rust / PHP) + full DBs (MariaDB / PostgreSQL / MySQL / WordPress) + HAProxy / Apache",
		"應用全內核版 — 額外解鎖重型編譯器（C++ / Rust / PHP）+ 完整資料庫（MariaDB / PostgreSQL / MySQL / WordPress）+ HAProxy / Apache"))
	switch prompt(r, i18n.Pick(lang, "Select App & Runtime Edition [1-2, default 1]: ", "請選擇應用執行環境版本 [1-2，預設 1]: ")) {
	case "2", "02", "full":
		a.Cfg.RuntimeEdition = config.EditionFull
	default:
		a.Cfg.RuntimeEdition = config.EditionStandard
	}
	a.Cfg.SyncAggregateEdition()

	fmt.Println("\n[4/5] " + i18n.Pick(lang,
		"Panel Access Mode & HTTPS Encryption (avoids +50 plaintext panel GFW penalty):",
		"面板安全存取模式與 HTTPS 憑證加密（避免明文面板 +50 防封風險罰分）："))
	a.configurePanelModeInteractive(r)
	a.tryAllowPanelUFW()
	fmt.Println("\n  " + i18n.Pick(lang,
		"[4b] Root Path Anti-Fingerprint Decoy & Strict TLS SNI:",
		"[4b] 根路徑反指紋偽裝模式與嚴格 SNI 過濾："))
	a.configureDecoyInteractive(r, true)

	fmt.Println("\n[5/5] " + i18n.Pick(lang,
		"Web UI Login Password:",
		"Web UI 登入密碼設定："))
	wasInitialized := a.Cfg.Initialized
	newPass := ""
	if !wasInitialized {
		if strings.EqualFold(prompt(r, i18n.Pick(lang,
			"Auto-generate a strong random Web UI password? [Y/n] (n = set custom password): ",
			"是否自動生成高強度隨機密碼？[Y/n]（輸入 n 可手動自訂密碼）: ")), "n") {
			for {
				inPass := prompt(r, i18n.Pick(lang,
					"  Enter custom Web UI password (min 6 chars; blank = auto-generate): ",
					"  請輸入自訂 Web UI 密碼（至少 6 字元；留空則改為自動生成）: "))
				if inPass == "" {
					newPass = config.RandomHex(8)
					break
				}
				if len(inPass) < 6 {
					fmt.Println("  ⚠️ " + i18n.Pick(lang,
						"Password must be at least 6 characters. Please try again.",
						"密碼長度至少需 6 個字元，請重新輸入。"))
					continue
				}
				newPass = inPass
				break
			}
		} else {
			newPass = config.RandomHex(8)
		}
	} else if strings.EqualFold(prompt(r, i18n.Pick(lang,
		"System already initialized. Change or rotate the Web UI login password? [y/N]: ",
		"系統已完成過初始化，是否要修改或輪換 Web UI 登入密碼？[y/N]: ")), "y") {
		if strings.EqualFold(prompt(r, i18n.Pick(lang,
			"Auto-generate a strong random password? [Y/n] (n = set custom password): ",
			"是否自動生成隨機密碼？[Y/n]（輸入 n 可手動自訂密碼）: ")), "n") {
			for {
				inPass := prompt(r, i18n.Pick(lang,
					"  Enter custom Web UI password (min 6 chars; blank = auto-generate): ",
					"  請輸入自訂 Web UI 密碼（至少 6 字元；留空則改為自動生成）: "))
				if inPass == "" {
					newPass = config.RandomHex(8)
					break
				}
				if len(inPass) < 6 {
					fmt.Println("  ⚠️ " + i18n.Pick(lang,
						"Password must be at least 6 characters. Please try again.",
						"密碼長度至少需 6 個字元，請重新輸入。"))
					continue
				}
				newPass = inPass
				break
			}
		} else {
			newPass = config.RandomHex(8)
		}
	}
	oneTimeKey := a.Cfg.ConsumeOneTimeAPIKey()
	if oneTimeKey == "" && !wasInitialized {
		if rotKey, rErr := a.Cfg.RotateAPIKey(); rErr == nil {
			oneTimeKey = rotKey
		}
	}
	langSel := a.Cfg.GetLanguage()
	proxyEdSel := a.Cfg.GetProxyEdition()
	runtimeEdSel := a.Cfg.GetRuntimeEdition()
	customURLs := a.Cfg.CustomCoreURLs
	pmode := a.Cfg.PanelMode
	tlsTier := a.Cfg.PanelTLSTier
	tlsDom := a.Cfg.PanelTLSDomain
	tlsCert := a.Cfg.PanelTLSCert
	tlsKey := a.Cfg.PanelTLSKey
	listenAddr := a.Cfg.ListenAddr
	subBase := a.Cfg.SubBaseURL
	decoyMode := a.Cfg.DecoyMode
	decoyMimic := a.Cfg.DecoyMimicProfile
	decoyProxyMode := a.Cfg.DecoyProxyMode
	decoyProxyTarget := a.Cfg.DecoyProxyTarget
	strictSNI := a.Cfg.StrictSNI
	_ = a.Cfg.Update(func(c *config.Config) error {
		c.Language = langSel
		c.ProxyEdition = proxyEdSel
		c.RuntimeEdition = runtimeEdSel
		c.SyncAggregateEdition()
		c.CustomCoreURLs = customURLs
		c.PanelMode = pmode
		c.PanelTLSTier = tlsTier
		c.PanelTLSDomain = tlsDom
		c.PanelTLSCert = tlsCert
		c.PanelTLSKey = tlsKey
		c.ListenAddr = listenAddr
		c.SubBaseURL = subBase
		c.DecoyMode = decoyMode
		c.DecoyMimicProfile = decoyMimic
		c.DecoyProxyMode = decoyProxyMode
		c.DecoyProxyTarget = decoyProxyTarget
		c.StrictSNI = strictSNI
		c.Initialized = true
		c.ConfigVersion = config.Version
		if newPass != "" {
			c.SetPassword(newPass)
		}
		return nil
	})
	a.writeInstallSummaryHandoff(newPass, oneTimeKey)
	fmt.Println("\n✓ " + i18n.Pick(lang, "Base configuration saved to: ", "基礎設定已儲存至：") + filepath.Join(a.Cfg.DataDir, "config.json"))
	fmt.Print(a.RenderCompactLoginCard(newPass, oneTimeKey))
}

func (a *App) printSelfSignedSecurityRisks() {
	lang := a.Cfg.GetCLILanguage()
	fmt.Println("  ⚠️ " + i18n.Pick(lang, "[Self-Signed Certificate Security Risk Notice]", "[自簽憑證安全風險警示]"))
	fmt.Println("     • " + i18n.Pick(lang,
		"MITM Risk: Without a public CA chain, browsers/clients must bypass verification (insecure=1), leaving connections unable to detect interception.",
		"中間人風險：缺少公開 CA 信任鏈，瀏覽器／客戶端須略過憑證校驗 (insecure=1)，無法偵測連線劫持。"))
	fmt.Println("     • " + i18n.Pick(lang,
		"NOT suitable for VVT / 443 Camouflage: Active probers immediately detect self-signed certs during TLS handshake; always use [1] ACME domain certs for VVT.",
		"絕不適合 VVT / 443 偽裝站：主動探測器會在 TLS 握手立即識別自簽憑證；VVT 請務必改用 [1] 線上 ACME 域名憑證。"))
	fmt.Println("     • " + i18n.Pick(lang,
		"Intended Use: Only as a no-domain fallback for random high-port panel encryption or temporary Hysteria 2 use instead of plaintext HTTP (+50 penalty).",
		"適用情境：僅作為無域名高埠面板或臨時 Hysteria 2 的加密過渡方案，避免明文 HTTP (+50 罰分)。"))
}

func (a *App) promptOnlineACME(r *bufio.Reader, domain string) (model.Certificate, bool) {
	lang := a.Cfg.GetCLILanguage()
	domain = strings.TrimSpace(domain)
	if domain == "" {
		domain = prompt(r, i18n.Pick(lang,
			"  Domain or Public IP (e.g. node.example.com or 203.0.113.10): ",
			"  域名或公網 IP（例如 node.example.com 或 203.0.113.10）: "))
	}
	if domain == "" {
		return model.Certificate{}, false
	}
	isIP := net.ParseIP(domain) != nil
	var altDomains []string
	if isIP {
		fmt.Println("  ℹ " + i18n.Pick(lang,
			"Public IP detected: Let's Encrypt shortlived IP certificate (~6 days, auto-renews every 3 days via HTTP-01 port 80).",
			"偵測到公網 IP：將自動套用 Let's Encrypt shortlived IP 憑證（效期約 6 天，透過 HTTP-01 80 埠自動續簽）。"))
		altRaw := prompt(r, i18n.Pick(lang,
			"  Additional public IPv4/IPv6 SAN (comma-separated, optional): ",
			"  額外公網 IPv4/IPv6 SAN（逗號分隔，可留空）: "))
		for _, s := range strings.Split(altRaw, ",") {
			if t := strings.TrimSpace(s); t != "" {
				altDomains = append(altDomains, t)
			}
		}
	} else {
		altRaw := prompt(r, "  Alt / wildcard SAN domains (comma-separated, e.g. *.example.com, optional): ")
		for _, s := range strings.Split(altRaw, ",") {
			if t := strings.TrimSpace(s); t != "" {
				altDomains = append(altDomains, t)
			}
		}
	}
	email := prompt(r, "  ACME contact email (for Let's Encrypt alerts, optional): ")
	fmt.Println("  " + "Challenge Mode:")
	fmt.Println("    1. " + "standalone (temporary port 80 listener — easiest on fresh VPS)")
	fmt.Println("    2. " + "webroot    (via existing Nginx port 80 webroot)")
	if !isIP {
		fmt.Println("    3. " + "dns        (DNS API challenge e.g. dns_cf, required for wildcards, no port 80 needed)")
	}
	chal := "standalone"
	dnsProv := ""
	envMap := map[string]string{}
	chalPrompt := "  Select challenge [1-3, default 1]: "
	if isIP {
		chalPrompt = "  Select HTTP-01 challenge [1-2, default 1]: "
	}
	switch prompt(r, chalPrompt) {
	case "2", "02", "webroot":
		chal = "webroot"
	case "3", "03", "dns":
		if !isIP {
			chal = "dns"
			dnsProv = prompt(r, "  DNS provider code (e.g. dns_cf / dns_dp / dns_ali): ")
			envKV := prompt(r, "  Env KEY=VAL pairs (space-separated, e.g. CF_Token=xxx): ")
			for _, tok := range strings.Fields(envKV) {
				if k, v, ok := strings.Cut(tok, "="); ok && k != "" {
					envMap[k] = v
				}
			}
		}
	}
	fmt.Println("  " + i18n.Pick(lang,
		"Issuing online Let's Encrypt certificate via containerized acme.sh...",
		"正在透過容器化 acme.sh 向 Let's Encrypt 線上申請憑證..."))
	cert, _, err := a.Certs.IssueACME(context.Background(), certs.ACMERequest{
		Domain:      domain,
		AltDomains:  altDomains,
		Email:       email,
		Challenge:   chal,
		DNSProvider: dnsProv,
		Env:         envMap,
	})
	if err != nil {
		fmt.Println("  ⚠️ "+"Online ACME issuance failed: ", err)
		if isIP {
			fmt.Println("  " + i18n.Pick(lang,
				"Tip: Ensure TCP port 80 is open on firewall/security group and not occupied by another process; retry anytime in [32] -> 1.",
				"提示：請確認防火牆／雲端安全組已放行 TCP 80 埠且未被其他程式佔用；稍後可隨時在 [32] -> 1 重試。"))
		} else {
			fmt.Println("  " + "Tip: Ensure DNS A record points to this VPS and port 80 is reachable; retry anytime in [32] -> 1.")
		}
		return model.Certificate{}, false
	}
	if ok, _, _ := netutil.CertMatchesHost(cert.Domain, cert.SANs, a.Cfg.Snapshot().PanelTLSDomain); ok {
		_ = a.Cfg.Update(func(c *config.Config) error {
			c.PanelTLSCert = cert.CertPath
			c.PanelTLSKey = cert.KeyPath
			return nil
		})
	}
	fmt.Printf("  ✓ %s %s (%s: %s)\n",
		"Issued CA certificate and saved to shared Cert Center:",
		cert.Domain, "expires", cert.NotAfter.Format("2006-01-02"))
	return cert, true
}

func (a *App) configurePanelModeInteractive(r *bufio.Reader) {
	lang := a.Cfg.GetCLILanguage()
	fmt.Println("  " + i18n.Pick(lang, "[Step A: Choose UI Panel Access Mode]", "[步驟 A：選擇 Web UI 面板存取模式]"))
	fmt.Println("  1. " + i18n.Pick(lang,
		"External Panel — Random High Port (HTTPS mandatory, no plaintext HTTP) [Recommended]",
		"外部面板 — 隨機高埠（強制 HTTPS，禁止明文 HTTP）[推薦]"))
	fmt.Println("  2. " + i18n.Pick(lang,
		"(In Development) External Panel — Shared Port 443 (via Super Port Manager HTTPS; ⚠️ may conflict with existing 443 services during setup)",
		"（研發中功能）外部面板 — 共用 443 埠（透過表層端口管理器分流；⚠️ 安裝期可能與既有 443 服務衝突）"))
	fmt.Println("  3. " + i18n.Pick(lang,
		"Internal Only  — Localhost 127.0.0.1 (via SSH tunnel or proxy node; no panel cert required)",
		"僅限本機 — Localhost 127.0.0.1（透過 SSH 隧道或代理存取，免面板憑證）"))
	fmt.Println("  4. " + i18n.Pick(lang,
		"Internal CLI   — Disable External Panel (Note: only disables external panel listener; Cron/ACME & proxy nodes stay active)",
		"純終端模式 — 停用外部面板監聽（註：不影響 Cron、ACME 與代理節點運作）"))

	ip := netutil.DetectPublicIP(context.Background())
	if ip == "" {
		ip = "127.0.0.1"
	}

	switch prompt(r, i18n.Pick(lang, "Select panel mode [1-4, default 1]: ", "請選擇面板模式 [1-4，預設 1]: ")) {
	case "2", "02":
		fmt.Println("\n  ⚠️ " + i18n.Pick(lang,
			"Warning: Port 443 sync shares TCP 443 via Super Port Manager; existing 443 services may conflict until arbitrated.",
			"提醒：共用 443 埠由表層端口管理器分流，既有 443 服務在仲裁前可能衝突。"))
		fmt.Println("  " + i18n.Pick(lang, "[Step B: External Port 443 HTTPS Certificate Tier (No Plaintext HTTP)]", "[步驟 B：外部 443 埠 HTTPS 憑證層級（禁止明文 HTTP）]"))
		fmt.Println("    1. " + i18n.Pick(lang, "Official Domain Cert — Online ACME / Let's Encrypt [Recommended — required for VVT / 443 sharing]", "正式域名憑證 — 線上 ACME / Let's Encrypt [推薦 — VVT 與 443 共用必選]"))
		fmt.Println("    2. " + i18n.Pick(lang, "Self-Signed ECDSA Cert — Auto-generated (⚠️ NOT suitable for VVT / 443 camouflage! MITM & probe risk)", "自簽 ECDSA 憑證 — 自動產生（⚠️ 絕不適合 VVT / 443 偽裝站！具 MITM 與探測風險）"))
		fmt.Println("    3. " + i18n.Pick(lang, "Official IP Certificate — CA-signed IP-SAN cert (upload via [32]; transitional self-signed IP-SAN)", "正式 IP 憑證 — CA 簽發 IP-SAN 憑證（至 [32] 上傳；上傳前以自簽過渡）"))
		a.Cfg.PanelMode = config.PanelModePort443Sync
		a.Cfg.PanelTLSCert = ""
		a.Cfg.PanelTLSKey = ""
		var panelRule model.PortRule
		switch prompt(r, i18n.Pick(lang, "  Select certificate tier [1-3, default 1]: ", "  請選擇憑證層級 [1-3，預設 1]: ")) {
		case "2", "02":
			a.printSelfSignedSecurityRisks()
			fmt.Println("  ⚠️ " + "Note: Bare IP HTTPS requests carry no TLS SNI; use option [1] with a dedicated domain when sharing port 443 with proxy nodes.")
			a.Cfg.PanelTLSTier = config.TLSTierSelfSigned
			a.Cfg.PanelTLSDomain = ip
			a.Cfg.SubBaseURL = "https://" + ip
			certPath, keyPath, _, _, err := netutil.EnsureSelfSignedCert(a.Cfg.CertsDir(), "panel-"+ip)
			if err == nil {
				a.Cfg.PanelTLSCert = certPath
				a.Cfg.PanelTLSKey = keyPath
			}
			panelRule = model.PortRule{
				ID: "pr-panel-443", Name: "panel-https-443", Enabled: true, Priority: 5,
				SNI: ip, HTTPHost: ip, CertDomain: "panel-" + ip, TargetType: "panel_backend",
			}
		case "3", "03":
			fmt.Println("  ⚠️ " + "Note: Bare IP TLS carries no SNI; when sharing 443 with proxies, prefer [1] dedicated domain or High-Port IP Cert.")
			a.Cfg.PanelTLSTier = config.TLSTierIPCert
			a.Cfg.PanelTLSDomain = ip
			a.Cfg.SubBaseURL = "https://" + ip
			if !strings.EqualFold(prompt(r, i18n.Pick(lang,
				"  Issue official Let's Encrypt IP certificate online right now via acme.sh (requires port 80)? [Y/n]: ",
				"  是否立即透過 acme.sh 向 Let's Encrypt 線上申請正式 IP 憑證（需放行 80 埠）？[Y/n]: ")), "n") {
				if c, ok := a.promptOnlineACME(r, ip); ok {
					a.Cfg.PanelTLSCert = c.CertPath
					a.Cfg.PanelTLSKey = c.KeyPath
				} else {
					fmt.Println("  ℹ " + i18n.Pick(lang,
						"Falling back to temporary self-signed IP-SAN until CA IP cert is issued ([32] -> 1) or uploaded ([32] -> 2).",
						"已暫以自簽 IP-SAN 過渡保護，稍後可至 [32] -> 1 重新線上申請或 [32] -> 2 手動上傳。"))
				}
			} else {
				fmt.Println("  ℹ " + i18n.Pick(lang,
					"Note: Issue online in [32] -> 1 or upload your CA-signed IP cert in [32] -> 2; self-signed IP-SAN protects until ready.",
					"提示：稍後可於 [32] -> 1 線上申請或 [32] -> 2 上傳 CA 簽發的 IP 憑證；就緒前將以自簽 IP-SAN 過渡保護。"))
			}
			panelRule = model.PortRule{
				ID: "pr-panel-443", Name: "panel-https-443", Enabled: true, Priority: 5,
				SNI: ip, HTTPHost: ip, CertDomain: ip, TargetType: "panel_backend",
			}
		default:
			a.Cfg.PanelTLSTier = config.TLSTierDomainACME
			dom := prompt(r, "  Enter dedicated panel domain (e.g. panel.example.com, blank falls back to self-signed): ")
			if dom == "" {
				fmt.Println("  ⚠️ " + "No domain entered; temporarily using self-signed fallback (issue ACME later in [32] -> 1).")
				a.printSelfSignedSecurityRisks()
				a.Cfg.PanelTLSTier = config.TLSTierSelfSigned
				a.Cfg.PanelTLSDomain = ip
				a.Cfg.SubBaseURL = "https://" + ip
				certPath, keyPath, _, _, err := netutil.EnsureSelfSignedCert(a.Cfg.CertsDir(), "panel-"+ip)
				if err == nil {
					a.Cfg.PanelTLSCert = certPath
					a.Cfg.PanelTLSKey = keyPath
				}
				panelRule = model.PortRule{
					ID: "pr-panel-443", Name: "panel-https-443", Enabled: true, Priority: 5,
					SNI: ip, HTTPHost: ip, CertDomain: "panel-" + ip, TargetType: "panel_backend",
				}
			} else {
				a.Cfg.PanelTLSDomain = dom
				a.Cfg.SubBaseURL = "https://" + dom
				if strings.EqualFold(prompt(r, "  Issue Let's Encrypt certificate online right now via acme.sh? [y/N]: "), "y") {
					if c, ok := a.promptOnlineACME(r, dom); ok {
						a.Cfg.PanelTLSCert = c.CertPath
						a.Cfg.PanelTLSKey = c.KeyPath
					}
				}
				panelRule = model.PortRule{
					ID: "pr-panel-443", Name: "panel-https-443", Enabled: true, Priority: 5,
					SNI: dom, HTTPHost: dom, CertDomain: dom, TargetType: "panel_backend",
				}
			}
		}
		if _, err := a.PortMgr.EnsureManagedPortRule(context.Background(), 443, "tcp", panelRule, true); err != nil {
			fmt.Println("  ⚠️ "+"Failed to register 443 panel routing rule (inspect via [42]): ", err)
		}

	case "3", "03":
		fmt.Println("  ✓ " + "Internal localhost access (127.0.0.1): no external panel cert needed (VVT/Web2 nodes can still issue certs independently).")
		a.Cfg.PanelMode = config.PanelModeLocalhostOnly
		port := config.SplitListenPort(a.Cfg.ListenAddr)
		if port == "" {
			port = strconv.Itoa(config.RandomHighPort())
		}
		a.Cfg.ListenAddr = "127.0.0.1:" + port
		a.Cfg.PanelTLSTier = config.TLSTierNone
		a.Cfg.PanelTLSDomain = ""
		a.Cfg.PanelTLSCert = ""
		a.Cfg.PanelTLSKey = ""

	case "4", "04":
		fmt.Println("  ✓ " + "External panel listener disabled (Note: only disables external panel connections; Cron, ACME & proxy nodes stay fully operational).")
		a.Cfg.PanelMode = config.PanelModeHeadlessCLI
		a.Cfg.PanelTLSTier = config.TLSTierNone
		a.Cfg.PanelTLSDomain = ""
		a.Cfg.PanelTLSCert = ""
		a.Cfg.PanelTLSKey = ""

	default:
		a.Cfg.PanelMode = config.PanelModeRandomHighPort
		a.Cfg.PanelTLSCert = ""
		a.Cfg.PanelTLSKey = ""
		port := config.RandomHighPort()
		customPort := prompt(r, fmt.Sprintf(i18n.Pick(lang, "  Random high port (blank for %d): ", "  隨機高埠（留空預設 %d）: "), port))
		if p, err := strconv.Atoi(customPort); err == nil && p >= 1024 && p <= 65535 {
			port = p
		}
		a.Cfg.ListenAddr = fmt.Sprintf("0.0.0.0:%d", port)
		fmt.Println("\n  " + i18n.Pick(lang, "[Step B: Mandatory HTTPS on High Port (No Plaintext HTTP)]", "[步驟 B：高埠強制 HTTPS 憑證（禁止明文 HTTP）]"))
		fmt.Println("    1. " + i18n.Pick(lang, "Official Domain Cert — Online ACME / Let's Encrypt [Recommended — shareable w/ VVT & H2]", "正式域名憑證 — 線上 ACME / Let's Encrypt [推薦 — 可與 VVT/H2 共用]"))
		fmt.Println("    2. " + i18n.Pick(lang, "Self-Signed ECDSA Cert — Auto-generated (⚠️ NOT suitable for VVT! MITM & probe exposure risks)", "自簽 ECDSA 憑證 — 自動產生（⚠️ 絕不適合 VVT！具 MITM 與探測風險）"))
		fmt.Println("    3. " + i18n.Pick(lang,
			"Official IP Certificate — Online Let's Encrypt IP Cert (shortlived, no domain needed) or Upload Custom IP Cert",
			"正式 IP 憑證 — 線上申請 Let's Encrypt IP 憑證（免域名）或手動上傳 CA 簽發 IP 憑證"))
		switch prompt(r, i18n.Pick(lang, "  Select TLS tier [1-3, default 1]: ", "  請選擇 TLS 憑證層級 [1-3，預設 1]: ")) {
		case "2", "02":
			a.printSelfSignedSecurityRisks()
			a.Cfg.PanelTLSTier = config.TLSTierSelfSigned
			a.Cfg.PanelTLSDomain = ip
			a.Cfg.SubBaseURL = fmt.Sprintf("https://%s:%d", ip, port)
			certPath, keyPath, _, _, err := netutil.EnsureSelfSignedCert(a.Cfg.CertsDir(), "panel-"+ip)
			if err == nil {
				a.Cfg.PanelTLSCert = certPath
				a.Cfg.PanelTLSKey = keyPath
			}
		case "3", "03":
			a.Cfg.PanelTLSTier = config.TLSTierIPCert
			a.Cfg.PanelTLSDomain = ip
			a.Cfg.SubBaseURL = fmt.Sprintf("https://%s:%d", ip, port)
			if !strings.EqualFold(prompt(r, i18n.Pick(lang,
				"  Issue official Let's Encrypt IP certificate online right now via acme.sh (requires port 80)? [Y/n]: ",
				"  是否立即透過 acme.sh 向 Let's Encrypt 線上申請正式 IP 憑證（需放行 80 埠）？[Y/n]: ")), "n") {
				if c, ok := a.promptOnlineACME(r, ip); ok {
					a.Cfg.PanelTLSCert = c.CertPath
					a.Cfg.PanelTLSKey = c.KeyPath
				} else {
					fmt.Println("  ℹ " + i18n.Pick(lang,
						"Falling back to temporary self-signed IP-SAN until CA IP cert is issued ([32] -> 1) or uploaded ([32] -> 2).",
						"已暫以自簽 IP-SAN 過渡保護，稍後可至 [32] -> 1 重新線上申請或 [32] -> 2 手動上傳。"))
				}
			} else {
				fmt.Println("  ℹ " + i18n.Pick(lang,
					"Note: Issue online in [32] -> 1 or upload your CA-signed IP cert in [32] -> 2; self-signed IP-SAN protects until ready.",
					"提示：稍後可於 [32] -> 1 線上申請或 [32] -> 2 上傳 CA 簽發的 IP 憑證；就緒前將以自簽 IP-SAN 過渡保護。"))
			}
		default:
			dom := prompt(r, "  Panel HTTPS domain (e.g. panel.example.com; leave blank to fall back to [2] self-signed): ")
			if dom == "" {
				fmt.Println("  ℹ " + "No domain entered; using [2] self-signed ECDSA cert for high port (issue ACME anytime in [32] -> 1).")
				a.printSelfSignedSecurityRisks()
				a.Cfg.PanelTLSTier = config.TLSTierSelfSigned
				a.Cfg.PanelTLSDomain = ip
				a.Cfg.SubBaseURL = fmt.Sprintf("https://%s:%d", ip, port)
				certPath, keyPath, _, _, err := netutil.EnsureSelfSignedCert(a.Cfg.CertsDir(), "panel-"+ip)
				if err == nil {
					a.Cfg.PanelTLSCert = certPath
					a.Cfg.PanelTLSKey = keyPath
				}
			} else {
				a.Cfg.PanelTLSTier = config.TLSTierDomainACME
				a.Cfg.PanelTLSDomain = dom
				a.Cfg.SubBaseURL = fmt.Sprintf("https://%s:%d", dom, port)
				if strings.EqualFold(prompt(r, "  Issue Let's Encrypt certificate online right now via acme.sh? [y/N]: "), "y") {
					if c, ok := a.promptOnlineACME(r, dom); ok {
						a.Cfg.PanelTLSCert = c.CertPath
						a.Cfg.PanelTLSKey = c.KeyPath
					}
				}
			}
		}
	}
	a.Cfg.ConfigVersion = config.Version
	_ = a.Cfg.Save()

	if a.Cfg.PanelMode != config.PanelModePort443Sync {
		a.cleanupPanel443Rule()
	}
}

func (a *App) cleanupPanel443Rule() {
	if pol, ok := a.Store.GetPortPolicy(443, "tcp"); ok {
		hadPanelRule := false
		for _, ru := range pol.Rules {
			if ru.ID == "pr-panel-443" {
				hadPanelRule = true
				break
			}
		}
		if hadPanelRule {
			if updated, err := a.PortMgr.DeleteRule(443, "tcp", "pr-panel-443"); err == nil {
				if len(updated.Rules) == 0 && !model.IsDirectPortMode(updated.Mode) {
					_, _ = a.PortMgr.SetPortMode(443, "tcp", model.PortModeDirect, "", updated.DefaultAction, updated.DefaultTarget, updated.ProbeMonitoring)
				}
				_ = a.PortMgr.SyncOuterRouter(context.Background())
			}
		}
	}
}

func (a *App) tryAllowPanelUFW() {
	if os.Getenv("UMBRAMUX_INSTALLER_HANDLES_UFW") == "1" {
		return
	}
	if _, err := exec.LookPath("ufw"); err != nil {
		return
	}
	stOut, err := exec.Command("ufw", "status").CombinedOutput()
	if err != nil || !strings.Contains(string(stOut), "Status: active") {
		return
	}
	var ports []string
	switch a.Cfg.PanelMode {
	case config.PanelModePort443Sync:
		ports = []string{"443/tcp", "443/udp", "80/tcp"}
	case config.PanelModeRandomHighPort:
		if p := config.SplitListenPort(a.Cfg.ListenAddr); p != "" {
			ports = append(ports, p+"/tcp")
		}
		ports = append(ports, "443/tcp", "443/udp", "80/tcp")
	default:
		return
	}
	for _, p := range ports {
		_, _ = exec.Command("ufw", "allow", p).CombinedOutput()
	}
	fmt.Printf("  ✓ %s %s\n", "Detected active UFW firewall; opened ports:", strings.Join(ports, ", "))
}

func (a *App) menuSystemOverview() {
	ctx := context.Background()
	m := a.Monitor.Collect(ctx)
	var audit featureHostAuditReport
	_, _ = a.callFeature(ctx, "GET", "security/host-audit", nil, nil, &audit)
	var bbr featureBBRStatus
	_, _ = a.callFeature(ctx, "GET", "security/bbr", nil, nil, &bbr)
	fmt.Println("==================================================================")
	fmt.Printf("  %s: %s (%s/%s) | Kernel: %s\n", "Host", m.Hostname, m.OS, m.Arch, bbr.Kernel)
	fmt.Printf("  %s: %s | CPU: %.2f%% | RAM: %d/%d MB | Disk: %.2f/%.2f GB\n",
		"Public IP", m.PublicIP, m.CPUPercent,
		m.MemUsedBytes/1024/1024, m.MemTotalBytes/1024/1024,
		float64(m.DiskUsed)/1024/1024/1024, float64(m.DiskTotal)/1024/1024/1024)
	fmt.Printf("  TCP: %s (qdisc=%s, BBR=%v) | Port 443=%v | Port 80=%v\n",
		bbr.CurrentCongestion, bbr.DefaultQdisc, bbr.BBREnabled, m.Port443InUse, m.Port80InUse)
	fmt.Println("------------------------------------------------------------------")
	if audit.HasConflicts {
		fmt.Println("  ⚠️ " + "Detected existing binaries at standard host paths:")
		for _, f := range audit.Findings {
			fmt.Printf("     ! %s — %s\n", f.Path, f.Description)
		}
	} else {
		fmt.Println("  ✓ " + "Host official path scan: clean (no conflicting binaries).")
	}
	fmt.Println("  " + "Tip: VPS Diagnostics Hub is at [80], Exposure Risk Score at [81], and TCP BBR Tuning at [83].")
	fmt.Println("==================================================================")
	fmt.Print(version.FormatTable(a.Cfg.GetCLILanguage()))
}

func (a *App) menuConfigDoctor(r *bufio.Reader) {
	var rep featureDoctorReport
	if _, err := a.callFeature(context.Background(), "GET", "security/doctor", nil, nil, &rep); err != nil {
		fmt.Println("Unavailable: ", err)
		return
	}
	fmt.Printf("Umbramux Doctor | Binary: v%s | Config: %s | Docker: %v\n", rep.BinaryVersion, rep.ConfigVersion, rep.DockerOK)
	fmt.Println("------------------------------------------------------------------")
	if rep.Healthy {
		fmt.Println("  ✓ " + "All configuration schemas, TLS certs, and runtime checks passed!")
		return
	}
	for i, is := range rep.Issues {
		fmt.Printf("  %d) [%s] %s (%s)\n", i+1, strings.ToUpper(is.Severity), is.Message, is.Code)
		fmt.Printf("     ↳ %s: %s\n", "Suggested fix", is.FixHint)
	}
	fmt.Println("------------------------------------------------------------------")
	fmt.Printf("  %s: %s\n", "Best fix command", rep.BestFixCommand)
	if strings.EqualFold(prompt(r, "Run safe auto-repair now? [Y/n]: "), "n") {
		return
	}
	var fixResp featureDoctorFixResp
	if _, err := a.callFeature(context.Background(), "POST", "security/doctor/fix", nil, nil, &fixResp); err != nil {
		fmt.Println("Auto-repair failed: ", err)
		return
	}
	if len(fixResp.Actions) == 0 {
		fmt.Println("No auto-fixable config changes were needed (if Docker is offline, start Docker first).")
	} else {
		fmt.Println("✓ " + "Applied auto-repairs:")
		for _, act := range fixResp.Actions {
			fmt.Println("  - " + act)
		}
	}
	if fixResp.Report.Healthy {
		fmt.Println("✓ " + "System health is now clean!")
	}
}

func (a *App) menuPanelModeAndTLS(r *bufio.Reader) {
	for {
		fmt.Println("\n------------------------------------------------------------------")
		fmt.Println("  " + "Panel Access Mode, Stealth Paths & HTTPS Settings [30]")
		fmt.Println("------------------------------------------------------------------")
		fmt.Printf("  %s: %s | %s: %s (%s: %s) | TLS: %s\n",
			"Mode", a.Cfg.PanelMode,
			"Listen", a.Cfg.ListenAddr,
			"Effective", a.Cfg.EffectiveListenAddr(),
			a.Cfg.PanelTLSTier)
		panelURL := strings.TrimRight(a.Cfg.SubBaseURL, "/") + a.Cfg.EffectivePanelPath() + "/"
		if a.Cfg.PanelMode == config.PanelModeHeadlessCLI {
			panelURL = "disabled (headless_cli)"
		}
		fmt.Printf("  %s: %s | Sub: %s%s/<sub_token>/<fmt>\n",
			"Panel URL", panelURL,
			strings.TrimRight(a.Cfg.SubBaseURL, "/"), a.Cfg.EffectiveSubPath())
		fmt.Printf("  %s: %s (UI:%s CLI:%s) | Role: %s (%s) | Decoy: %s (StrictSNI=%v) | Hosts: %s | RootKey: %s (%s)\n",
			"Language", a.Cfg.GetLanguage(), a.Cfg.GetUILanguage(), a.Cfg.GetCLILanguage(), a.Cfg.NodeRole, a.Cfg.NodeID, a.Cfg.DecoyMode, a.Cfg.StrictSNI,
			strings.Join(a.Cfg.AllowedHosts, ","), a.Cfg.GetAPIKeyMask(),
			"shown once on rotation in [31]")
		curTheme := config.LoadUITheme(a.Cfg.DataDir)
		fmt.Printf("  %s: %s (gpu=%s, temp=%d, wallpaper=%v)\n",
			"Web UI Theme", curTheme.Preset, curTheme.AetherGPU, curTheme.ColorTemp, curTheme.HasWallpaper)
		fmt.Println("------------------------------------------------------------------")
		fmt.Println("  1. " + i18n.Pick(a.Cfg.GetCLILanguage(), "Modify Panel Access Mode & HTTPS Tier (Online ACME / Self-Signed / IP Cert / Local)", "修改面板存取模式與 HTTPS 憑證層級 (ACME / 自簽 / IP 憑證 / 本機)"))
		fmt.Println("  2. " + i18n.Pick(a.Cfg.GetCLILanguage(), "Switch Interface Language (en-US / zh-TW / Split UI-CLI / Custom Pack)", "切換介面語言 (en-US / zh-TW / UI 與 CLI 分開設定 / 自訂語言包)"))
		fmt.Println("  3. " + i18n.Pick(a.Cfg.GetCLILanguage(), "Modify Stealth Entry Paths (panel_path / sub_path), Anti-Fingerprint Decoy & Strict SNI", "修改二級隱蔽路徑 (panel_path / sub_path)、反指紋偽裝與嚴格 SNI"))
		fmt.Println("  4. " + i18n.Pick(a.Cfg.GetCLILanguage(), "Modify Node Role (standalone/master/agent), Master Endpoint & Allowed Hosts", "修改節點角色 (standalone/master/agent)、主控位址與 Host 白名單"))
		fmt.Println("  5. " + i18n.Pick(a.Cfg.GetCLILanguage(), "Web UI Appearance & Emergency GPU Safe Reset (Reset Theme / Disable GPU FX)", "Web UI 外觀主題與顯卡安全緊急重置（停用高 GPU 特效 / 恢復預設）"))
		fmt.Println("  0. " + i18n.Pick(a.Cfg.GetCLILanguage(), "Back to Main Menu", "返回主選單"))

		switch strings.ToLower(prompt(r, "Select [1-5 / 0 Back]: ")) {
		case "0", "00", "q", "":
			return
		case "1", "01":
			a.configurePanelModeInteractive(r)
			a.tryAllowPanelUFW()
			if !strings.EqualFold(prompt(r, "Restart daemon services (umbramux-portd / umbramux-core) right now to apply? [Y/n]: "), "n") {
				a.menuRestartDaemon()
				if a.Cfg.SubBaseURL != "" && a.Cfg.PanelMode != config.PanelModeHeadlessCLI {
					fmt.Printf("  ✓ %s %s%s/\n", "Daemon restarted; panel ready at:", strings.TrimRight(a.Cfg.SubBaseURL, "/"), a.Cfg.EffectivePanelPath())
				}
			} else {
				fmt.Println("✓ Saved. Restart via [91] or systemctl restart umbramux-portd umbramux-core later.")
			}
			a.pauseSubmenu(r)
		case "2", "02":
			a.menuSwitchLanguage(r)
		case "3", "03":
			pp := prompt(r, "New panel_path (current "+a.Cfg.EffectivePanelPath()+", blank unchanged): ")
			sp := prompt(r, "New sub_path (current "+a.Cfg.EffectiveSubPath()+", blank unchanged): ")
			a.configureDecoyInteractive(r, false)
			dm := a.Cfg.DecoyMode
			dmp := a.Cfg.DecoyMimicProfile
			dpm := a.Cfg.DecoyProxyMode
			dpt := a.Cfg.DecoyProxyTarget
			ssni := a.Cfg.StrictSNI
			err := a.Cfg.Update(func(c *config.Config) error {
				if pp != "" {
					clean := config.SanitizePathPrefix(pp)
					if clean == "" {
						return fmt.Errorf("invalid panel_path")
					}
					c.PanelPath = clean
				}
				if sp != "" {
					clean := config.SanitizePathPrefix(sp)
					if clean == "" {
						return fmt.Errorf("invalid sub_path")
					}
					c.SubPath = clean
				}
				if c.EffectivePanelPath() == c.EffectiveSubPath() {
					return fmt.Errorf("panel_path and sub_path must differ")
				}
				c.DecoyMode = dm
				c.DecoyMimicProfile = dmp
				c.DecoyProxyMode = dpm
				c.DecoyProxyTarget = dpt
				c.StrictSNI = ssni
				return nil
			})
			if err != nil {
				fmt.Println("Update failed: ", err)
			} else {
				if _, hasMid := a.Store.GetInstance("mid-nginx"); hasMid {
					_, _ = a.PortMgr.ApplyMidNginx(context.Background(), true)
				}
				fmt.Printf("  ✓ Panel: %s%s/ | Sub: %s%s/ | Decoy: %s | StrictSNI: %v\n",
					strings.TrimRight(a.Cfg.SubBaseURL, "/"), a.Cfg.EffectivePanelPath(),
					strings.TrimRight(a.Cfg.SubBaseURL, "/"), a.Cfg.EffectiveSubPath(),
					a.Cfg.DecoyMode, a.Cfg.StrictSNI)
			}
			a.pauseSubmenu(r)
		case "4", "04":
			roleIn := prompt(r, "Node role (standalone / master / agent, current "+a.Cfg.NodeRole+", blank unchanged): ")
			epIn := prompt(r, "Master endpoint (current "+a.Cfg.MasterEndpoint+", 'clear' to empty, blank unchanged): ")
			hostsIn := prompt(r, "Allowed Host allowlist (comma-separated, 'clear' to empty, blank unchanged): ")
			err := a.Cfg.Update(func(c *config.Config) error {
				if roleIn != "" {
					nr, ok := config.NormalizeNodeRole(roleIn)
					if !ok {
						return fmt.Errorf("invalid node_role %q", roleIn)
					}
					c.NodeRole = nr
				}
				if strings.EqualFold(epIn, "clear") {
					c.MasterEndpoint = ""
				} else if epIn != "" {
					c.MasterEndpoint = strings.TrimRight(strings.TrimSpace(epIn), "/")
				}
				if strings.EqualFold(hostsIn, "clear") {
					c.AllowedHosts = nil
				} else if hostsIn != "" {
					var clean []string
					for _, h := range strings.Split(hostsIn, ",") {
						if t := strings.ToLower(strings.TrimSpace(h)); t != "" {
							clean = append(clean, t)
						}
					}
					c.AllowedHosts = clean
				}
				return nil
			})
			if err != nil {
				fmt.Println("Update failed: ", err)
			} else {
				fmt.Printf("  ✓ Role=%s | Master=%s | AllowedHosts=%v\n", a.Cfg.NodeRole, a.Cfg.MasterEndpoint, a.Cfg.AllowedHosts)
			}
			a.pauseSubmenu(r)
		case "5", "05":
			a.menuWebUIThemeRescue(r)
		default:
			fmt.Println("Invalid selection.")
		}
	}
}

func (a *App) menuWebUIThemeRescue(r *bufio.Reader) {
	for {
		curLang := a.Cfg.GetCLILanguage()
		th := config.LoadUITheme(a.Cfg.DataDir)
		fmt.Println("\n------------------------------------------------------------------")
		fmt.Println("  " + i18n.Pick(curLang, "Web UI Appearance & Emergency GPU Safe Reset", "Web UI 外觀主題與顯卡安全緊急重置"))
		fmt.Println("------------------------------------------------------------------")
		fmt.Printf("  Current Preset : %s | Aether GPU: %s | Color Temp: %d | Wallpaper: %v\n",
			th.Preset, th.AetherGPU, th.ColorTemp, th.HasWallpaper)
		fmt.Println("------------------------------------------------------------------")
		fmt.Println("  1. " + i18n.Pick(curLang, "Emergency Safe Reset -> System Default (Disables High-GPU FX & Custom Colors) / 紧急恢复默认系统主题", "緊急安全重置 → 跟隨系統預設（立即停用高 GPU 特效與自訂樣式）"))
		fmt.Println("  2. Pure Black (OLED #000000)")
		fmt.Println("  3. Dark (Charcoal)")
		fmt.Println("  4. Light (White)")
		fmt.Println("  5. Bauhaus (Light SVG Geometric)")
		fmt.Println("  6. Aether (Low GPU Static Mode — Safe)")
		fmt.Println("  7. " + i18n.Pick(curLang, "Full Reset + Delete Uploaded Wallpaper / 完整重置并删除上传壁纸", "完整重置並刪除已上傳背景圖片"))
		fmt.Println("  0. " + i18n.Pick(curLang, "Back", "返回"))

		sel := strings.ToLower(prompt(r, "Select [1-7 / 0 Back]: "))
		switch sel {
		case "0", "00", "q", "":
			return
		case "1", "01":
			saved, err := config.ResetUITheme(a.Cfg.DataDir, false)
			if err != nil {
				fmt.Println("Reset failed:", err)
			} else {
				fmt.Printf("  ✓ Reset Web UI theme to %s (gpu=%s). Refresh browser to apply immediately.\n", saved.Preset, saved.AetherGPU)
			}
			a.pauseSubmenu(r)
		case "2", "02", "3", "03", "4", "04", "5", "05", "6", "06":
			presetMap := map[string]string{
				"2": "pure_black", "02": "pure_black",
				"3": "dark", "03": "dark",
				"4": "light", "04": "light",
				"5": "bauhaus", "05": "bauhaus",
				"6": "aether", "06": "aether",
			}
			th.Preset = presetMap[sel]
			th.AetherGPU = "low"
			saved, err := config.SaveUITheme(a.Cfg.DataDir, th)
			if err != nil {
				fmt.Println("Update failed:", err)
			} else {
				fmt.Printf("  ✓ Updated Web UI theme to %s (gpu=%s). Refresh browser to apply.\n", saved.Preset, saved.AetherGPU)
			}
			a.pauseSubmenu(r)
		case "7", "07":
			saved, err := config.ResetUITheme(a.Cfg.DataDir, true)
			if err != nil {
				fmt.Println("Reset failed:", err)
			} else {
				fmt.Printf("  ✓ Reset Web UI theme to %s and removed uploaded wallpaper.\n", saved.Preset)
			}
			a.pauseSubmenu(r)
		}
	}
}

func (a *App) configureDecoyInteractive(r *bufio.Reader, isWizard bool) {
	lang := a.Cfg.GetCLILanguage()
	curMode := config.CanonicalDecoyMode(a.Cfg.DecoyMode)
	curMimic := a.Cfg.DecoyMimicProfile
	if !config.IsValidDecoyMimicProfile(curMimic) {
		curMimic = config.DecoyMimicMixed
	}
	curProxyMode := a.Cfg.DecoyProxyMode
	if !config.IsValidDecoyProxyMode(curProxyMode) {
		curProxyMode = config.DecoyProxyLive
	}
	curProxyTarget := strings.TrimSpace(a.Cfg.DecoyProxyTarget)

	fmt.Println("    1. " + i18n.Pick(lang,
		"Standard Server Mimicry (Nginx / Caddy / Go — Recommended, zero static fingerprint)",
		"模仿標準伺服器回應（Nginx / Caddy / Go — 推薦，無固定頁面指紋）"))
	fmt.Println("    2. " + i18n.Pick(lang,
		"Direct Connection Drop (Silent close, no HTTP response)",
		"直接斷開連線（靜默關閉，不回傳任何內容）"))
	fmt.Println("    3. " + i18n.Pick(lang,
		"Reverse Proxy Target Website (Live / Local Snapshot / Hybrid)",
		"反向代理目標網站（即時轉發 / 本地快照 / 混合模式）"))
	fmt.Println("    4. " + i18n.Pick(lang,
		"Custom HTML Decoy (Not Finished / In Development — falls back to 404)",
		"自訂 HTML 偽裝頁（未完成 / 研發中 — 目前回退至標準 404）"))

	defaultHint := "1"
	if !isWizard {
		switch curMode {
		case config.DecoyModeClose:
			defaultHint = "2"
		case config.DecoyModeProxy:
			defaultHint = "3"
		case config.DecoyModeCustomHTML:
			defaultHint = "4"
		}
	}
	sel := strings.ToLower(strings.TrimSpace(prompt(r, i18n.Pick(lang,
		fmt.Sprintf("  Select Decoy Mode [1-4, Enter = %s]: ", defaultHint),
		fmt.Sprintf("  請選擇偽裝模式 [1-4，直接 Enter 維持 %s]: ", defaultHint)))))

	mode := curMode
	if sel == "" {
		if isWizard {
			mode = config.DecoyModeMimic
		}
	} else {
		switch sel {
		case "1", "01", "mimic", "404":
			mode = config.DecoyModeMimic
		case "2", "02", "close":
			mode = config.DecoyModeClose
		case "3", "03", "proxy":
			mode = config.DecoyModeProxy
		case "4", "04", "custom_html", "html":
			mode = config.DecoyModeCustomHTML
		}
	}
	a.Cfg.DecoyMode = mode

	switch mode {
	case config.DecoyModeMimic:
		fmt.Println("    " + i18n.Pick(lang, "Mimicry Profile (Sub-option):", "模仿伺服器指紋（二級選項）："))
		fmt.Println("      1. " + i18n.Pick(lang, "Controlled Random Mix (Nginx / Caddy / Go — Default)", "適當隨機混用（推薦：Nginx / Caddy / Go）"))
		fmt.Println("      2. Nginx 404")
		fmt.Println("      3. Caddy 404")
		fmt.Println("      4. Go Plain-Text 404")
		mSel := strings.ToLower(strings.TrimSpace(prompt(r, i18n.Pick(lang,
			fmt.Sprintf("    Select Mimicry Profile [1-4, Enter = %s]: ", curMimic),
			fmt.Sprintf("    請選擇模仿對象 [1-4，直接 Enter 維持 %s]: ", curMimic)))))
		switch mSel {
		case "1", "01", "mixed":
			a.Cfg.DecoyMimicProfile = config.DecoyMimicMixed
		case "2", "02", "nginx":
			a.Cfg.DecoyMimicProfile = config.DecoyMimicNginx
		case "3", "03", "caddy":
			a.Cfg.DecoyMimicProfile = config.DecoyMimicCaddy
		case "4", "04", "go":
			a.Cfg.DecoyMimicProfile = config.DecoyMimicGo
		default:
			a.Cfg.DecoyMimicProfile = curMimic
		}
	case config.DecoyModeProxy:
		fmt.Println("    " + i18n.Pick(lang, "Reverse Proxy Behavior (Sub-option):", "反向代理模式（二級選項）："))
		fmt.Println("      1. " + i18n.Pick(lang, "Live Transparent Forwarding (Real-Time)", "即時轉發（透明即時反代）"))
		fmt.Println("      2. " + i18n.Pick(lang, "Local Static Snapshot (Capture once, no auto-update)", "抓取並儲存本地快照（不自動更新）"))
		fmt.Println("      3. " + i18n.Pick(lang, "Hybrid (Local root snapshot + live subpaths)", "混合模式（首頁本地快照 + 子路徑即時轉發）"))
		pSel := strings.ToLower(strings.TrimSpace(prompt(r, i18n.Pick(lang,
			fmt.Sprintf("    Select Proxy Mode [1-3, Enter = %s]: ", curProxyMode),
			fmt.Sprintf("    請選擇反代模式 [1-3，直接 Enter 維持 %s]: ", curProxyMode)))))
		switch pSel {
		case "1", "01", "live":
			a.Cfg.DecoyProxyMode = config.DecoyProxyLive
		case "2", "02", "snapshot":
			a.Cfg.DecoyProxyMode = config.DecoyProxySnapshot
		case "3", "03", "hybrid":
			a.Cfg.DecoyProxyMode = config.DecoyProxyHybrid
		default:
			a.Cfg.DecoyProxyMode = curProxyMode
		}
		targetIn := strings.TrimSpace(prompt(r, i18n.Pick(lang,
			fmt.Sprintf("    Target URL (https://..., current %q, blank unchanged): ", curProxyTarget),
			fmt.Sprintf("    反代目標網址 (https://...，目前 %q，留空不變): ", curProxyTarget))))
		if targetIn != "" {
			if strings.HasPrefix(strings.ToLower(targetIn), "http://") || strings.HasPrefix(strings.ToLower(targetIn), "https://") {
				a.Cfg.DecoyProxyTarget = targetIn
			} else {
				fmt.Println("    ⚠️ " + i18n.Pick(lang,
					"Target URL must start with http:// or https://; keeping previous value (or falling back to 404).",
					"目標網址必須以 http:// 或 https:// 開頭，已保留原值（未設定時將自動回退至標準 404）。"))
			}
		}
	case config.DecoyModeCustomHTML:
		fmt.Println("    ℹ " + i18n.Pick(lang,
			"Custom HTML is not finished yet (interface placeholder only); currently falls back to standard 404.",
			"自訂 HTML 目前僅保留介面（研發中），將自動回退至標準 404。"))
	}

	hasDomain := false
	cand := strings.TrimSpace(a.Cfg.PanelTLSDomain)
	if cand != "" && net.ParseIP(cand) == nil && !strings.EqualFold(cand, "localhost") {
		hasDomain = true
	}
	for _, h := range a.Cfg.AllowedHosts {
		t := strings.TrimSpace(h)
		if t != "" && net.ParseIP(t) == nil && !strings.EqualFold(t, "localhost") {
			hasDomain = true
			break
		}
	}
	if hasDomain {
		defPrompt := "[y/N]"
		if a.Cfg.StrictSNI {
			defPrompt = "[Y/n]"
		}
		ans := strings.ToLower(strings.TrimSpace(prompt(r, i18n.Pick(lang,
			fmt.Sprintf("  Enable Strict TLS SNI Filter (reject raw IP / wrong SNI at TLS handshake)? %s: ", defPrompt),
			fmt.Sprintf("  是否啟用嚴格 SNI 過濾（直接掃 IP 或錯誤 SNI 於 TLS 握手直接拒絕）？%s: ", defPrompt)))))
		if ans == "y" || ans == "yes" {
			a.Cfg.StrictSNI = true
		} else if ans == "n" || ans == "no" {
			a.Cfg.StrictSNI = false
		}
	} else {
		a.Cfg.StrictSNI = false
		fmt.Println("  ℹ " + i18n.Pick(lang,
			"Strict TLS SNI Filter is available once a domain is bound (not used for raw IP access).",
			"嚴格 SNI 過濾僅於綁定網域後生效（純 IP 存取模式自動保持關閉）。"))
	}
}

func (a *App) menuCerts(r *bufio.Reader) {
	for {
		fmt.Println("\n------------------------------------------------------------------")
		fmt.Println("  " + "Shared Certificate Center [32] (/opt/umbramux/certs/<domain>)")
		fmt.Println("------------------------------------------------------------------")
		list := a.Certs.ListWithStatus()
		if len(list) == 0 {
			fmt.Println("  " + "(No certificates registered yet)")
		} else {
			for _, st := range list {
				extra := ""
				if st.IsWildcard {
					extra += " [WILDCARD]"
				}
				if len(st.SANs) > 1 {
					extra += " SANs=" + strings.Join(st.SANs, ",")
				}
				if len(st.BoundTo) > 0 {
					extra += " bound=" + strings.Join(st.BoundTo, ",")
				}
				fmt.Printf("  - %-26s provider=%-11s days_left=%d auto_renew=%v%s\n", st.Domain, st.Provider, st.DaysLeft, st.AutoRenew, extra)
			}
		}
		fmt.Println("------------------------------------------------------------------")
		fmt.Println("  1. " + "Issue Official Domain or Public IP Cert Online (ACME / Let's Encrypt — Multi-SAN, Wildcard & IP shortlived)")
		fmt.Println("  2. " + "Import Custom Domain Cert or Official IP Cert (fullchain.pem & privkey.pem paths)")
		fmt.Println("  3. " + "Generate Self-Signed ECDSA Cert (⚠️ NOT suitable for VVT! MITM & active-probe risks)")
		fmt.Println("  4. " + "Check & Auto-Renew Expiring ACME Certificates")
		fmt.Println("  5. " + "View Certificate Sharing Architecture (VLESS / Hysteria 2 / VVT / Panel)")
		fmt.Println("  6. " + "Test Multi-Domain / Wildcard Certificate Resolution (ResolveForHost)")
		fmt.Println("  0. " + "Back to Main Menu")

		switch strings.ToLower(prompt(r, "Select [1-6 / 0 Back]: ")) {
		case "0", "00", "q", "":
			return
		case "1", "01", "acme":
			a.promptOnlineACME(r, "")
			a.pauseSubmenu(r)
		case "2", "02", "upload":
			dom := prompt(r, "Domain or Public IP for this cert (e.g. node.example.com or 203.0.113.201): ")
			certFile := prompt(r, "Certificate file path (fullchain.pem): ")
			keyFile := prompt(r, "Private key file path (privkey.pem): ")
			cRaw, err1 := os.ReadFile(certFile)
			kRaw, err2 := os.ReadFile(keyFile)
			if err1 != nil || err2 != nil {
				fmt.Printf("Failed to read PEM files: cert=%v, key=%v\n", err1, err2)
			} else if cert, err := a.Certs.UploadCustom(dom, string(cRaw), string(kRaw)); err != nil {
				fmt.Println("Validation/import failed: ", err)
			} else {
				if ok, _, _ := netutil.CertMatchesHost(cert.Domain, cert.SANs, a.Cfg.Snapshot().PanelTLSDomain); ok {
					_ = a.Cfg.Update(func(c *config.Config) error {
						c.PanelTLSCert = cert.CertPath
						c.PanelTLSKey = cert.KeyPath
						return nil
					})
				}
				fmt.Printf("✓ Imported! %s expires: %s (ready for sharing)\n", cert.Domain, cert.NotAfter.Format("2006-01-02"))
			}
			a.pauseSubmenu(r)
		case "3", "03", "self":
			a.printSelfSignedSecurityRisks()
			host := prompt(r, "Target hostname or SNI for self-signed cert (blank to cancel): ")
			if host != "" {
				cPath, kPath, _, notAfter, err := netutil.EnsureSelfSignedCert(a.Cfg.CertsDir(), host)
				if err != nil {
					fmt.Println("Generation failed: ", err)
				} else {
					_ = a.Store.UpsertCertificate(model.Certificate{
						ID: "cert-" + config.RandomHex(4), Domain: host, Provider: "self-signed",
						CertPath: cPath, KeyPath: kPath, NotAfter: notAfter, AutoRenew: false,
					})
					fmt.Printf("✓ Generated self-signed ECDSA cert: %s (fallback only, NOT for VVT)\n", cPath)
				}
			}
			a.pauseSubmenu(r)
		case "4", "04", "renew":
			rep := a.Certs.RenewDue(context.Background(), 30)
			fmt.Printf("Checked=%d, Renewed=%v, Failed=%v\n", rep.Checked, rep.Renewed, rep.Failed)
			a.pauseSubmenu(r)
		case "5", "05":
			fmt.Println("\n------------------------------------------------------------------")
			fmt.Println("  " + "Umbramux Certificate Center & Cross-Protocol Sharing:")
			fmt.Println("  • " + "Shared Vault: All certs live in /opt/umbramux/certs/<domain>/{fullchain.pem, privkey.pem} and are mounted read-only at /etc/umbramux/certs in containers.")
			fmt.Println("  • " + "100% Shareable: One ACME domain cert serves Port 443 Nginx, VVT (VLESS+TLS), Hysteria 2 (UDP 443), NaiveProxy & Panel HTTPS simultaneously with zero insecure=1!")
			fmt.Println("  • " + "Why VVR REALITY cannot share a cert with Hysteria 2: REALITY uses raw X25519 keys with no server X.509 cert (it proxies Microsoft/Apple's live cert), whereas Hysteria 2 QUIC requires an X.509 cert/key pair (shared ACME domain cert if available, else SNI-matched self-signed fallback).")
			fmt.Println("------------------------------------------------------------------")
			a.pauseSubmenu(r)
		case "6", "06", "resolve":
			host := prompt(r, "Hostname to test (e.g. api.v2.example.com): ")
			if host != "" {
				res, _ := a.Certs.ResolveForHost(host)
				printJSON(res)
			}
			a.pauseSubmenu(r)
		default:
			fmt.Println("Invalid selection.")
		}
	}
}
