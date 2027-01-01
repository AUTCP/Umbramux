package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/umbramux/umbramux/i18n"
	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/qrcode"
	"github.com/umbramux/umbramux/umbramux-core/recipes"
	"github.com/umbramux/umbramux/umbramux-core/totp"
)

type installSummaryHandoff struct {
	Password string `json:"password,omitempty"`
	RootKey  string `json:"root_key,omitempty"`
}

func (a *App) installSummaryHandoffPath() string {
	return filepath.Join(a.Cfg.SocketsDir(), ".install_summary")
}

func (a *App) writeInstallSummaryHandoff(password, rootKey string) {
	if os.Getenv("UMBRAMUX_SUMMARY_HANDOFF") != "1" {
		return
	}
	if password == "" && rootKey == "" {
		return
	}
	_ = os.MkdirAll(a.Cfg.SocketsDir(), 0o755)
	raw, err := json.Marshal(installSummaryHandoff{
		Password: password,
		RootKey:  rootKey,
	})
	if err != nil {
		return
	}
	_ = os.WriteFile(a.installSummaryHandoffPath(), raw, 0o600)
}

func (a *App) consumeInstallSummaryHandoff() (password, rootKey string) {
	p := a.installSummaryHandoffPath()
	raw, err := os.ReadFile(p)
	_ = os.Remove(p)
	if err != nil {
		return "", ""
	}
	var h installSummaryHandoff
	if json.Unmarshal(raw, &h) != nil {
		return "", ""
	}
	return strings.TrimSpace(h.Password), strings.TrimSpace(h.RootKey)
}

func (a *App) EffectiveWebUIURL() string {
	snap := a.Cfg.Snapshot()
	panelPath := snap.EffectivePanelPath()
	if snap.PanelMode == config.PanelModeHeadlessCLI {
		return "disabled (headless_cli)"
	}
	if snap.PanelMode == config.PanelModePort443Sync && strings.TrimSpace(snap.PanelTLSDomain) != "" {
		return "https://" + strings.TrimSpace(snap.PanelTLSDomain) + panelPath + "/"
	}
	return strings.TrimRight(snap.SubBaseURL, "/") + panelPath + "/"
}

func (a *App) RenderCompactLoginCard(plainPassword, plainRootKey string) string {
	snap := a.Cfg.Snapshot()
	lang := snap.GetCLILanguage()
	webURL := a.EffectiveWebUIURL()
	subURL := fmt.Sprintf("%s%s/%s/clash", strings.TrimRight(snap.SubBaseURL, "/"), snap.EffectiveSubPath(), snap.SubToken)
	totpStatus := i18n.Pick(lang,
		"Disabled (enable: umbramux sys setting 2fa enable)",
		"未啟用（啟用指令：umbramux sys setting 2fa enable）")
	if snap.TOTPEnabled && strings.TrimSpace(snap.TOTPSecret) != "" {
		totpStatus = fmt.Sprintf(i18n.Pick(lang,
			"Enabled (%d recovery codes left)",
			"已啟用（剩餘 %d 組復原碼）"), len(snap.TOTPRecoveryHashes))
	}

	var b strings.Builder
	b.WriteString("\n┌──────────────────────────────────────────────────────────────\n")
	b.WriteString("│  " + i18n.Pick(lang, "[Quick Login Card]", "[極簡登入資訊卡片]") + "\n")
	b.WriteString("├──────────────────────────────────────────────────────────────\n")
	b.WriteString(fmt.Sprintf("│  Web UI   : %s\n", webURL))
	b.WriteString(fmt.Sprintf("│  Username : %s\n", snap.Username))
	if plainPassword != "" {
		b.WriteString(fmt.Sprintf("│  Password : %s\n", plainPassword))
	} else {
		b.WriteString("│  Password : " + i18n.Pick(lang,
			"(hashed; reset via: umbramux sys setting password)",
			"（雜湊保存；重置指令：umbramux sys setting password）") + "\n")
	}
	b.WriteString(fmt.Sprintf("│  2FA Auth : %s\n", totpStatus))
	if plainRootKey != "" {
		b.WriteString(fmt.Sprintf("│  RootKey  : %s  (%s)\n", plainRootKey, i18n.Pick(lang, "SHOWN ONCE", "僅顯示一次")))
	} else {
		b.WriteString(fmt.Sprintf("│  RootKey  : %s  (%s)\n", snap.GetAPIKeyMask(), i18n.Pick(lang,
			"API only; rotate: umbramux sys setting token",
			"僅供 API；輪換指令：umbramux sys setting token")))
	}
	b.WriteString(fmt.Sprintf("│  Sub URL  : %s\n", subURL))
	b.WriteString("├──────────────────────────────────────────────────────────────\n")
	b.WriteString("│  ⚠️ " + i18n.Pick(lang,
		"Use Password above for Web UI login; NEVER paste the 48-char RootKey into Password! / 请使用上方 Password 登录 Web UI，切勿将 48 位 RootKey 粘贴至密码框！",
		"請使用上方 Password 登入 Web UI；切勿將 48 碼 RootKey 貼入密碼欄！") + "\n")
	b.WriteString("└──────────────────────────────────────────────────────────────\n")
	return b.String()
}

func (a *App) unlockLoginViaIPC() (bool, error) {
	if runtime.GOOS == "windows" {
		return false, fmt.Errorf("local unix core.sock IPC unavailable on Windows")
	}
	sockPath := contract.NewLayout(a.Cfg.DataDir).CoreSocketPath()
	if _, err := os.Stat(sockPath); err != nil {
		return false, err
	}
	ipcSecret, err := config.LoadOrCreateIPCSecret(a.Cfg.DataDir)
	if err != nil || strings.TrimSpace(ipcSecret) == "" {
		return false, fmt.Errorf("load .ipc_secret: %w", err)
	}
	client := contract.NewIPCClient(sockPath, 3*time.Second, ipcSecret)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var resp map[string]any
	if err := client.PostJSON(ctx, "/api/v1/admin/unlock-login", nil, &resp); err != nil {
		return false, err
	}
	return true, nil
}

func (a *App) menuQuickCredentials(r *bufio.Reader) {
	for {
		a.Cfg.ReloadIfChanged()
		snap := a.Cfg.Snapshot()
		totpBadge := "OFF"
		if snap.TOTPEnabled && strings.TrimSpace(snap.TOTPSecret) != "" {
			totpBadge = fmt.Sprintf("ON (%d recovery left)", len(snap.TOTPRecoveryHashes))
		}

		fmt.Println("\n==================================================================")
		fmt.Println("  " + "Account Security, Granular Reset & 2FA Center [31]")
		fmt.Println("------------------------------------------------------------------")
		fmt.Printf("  %s: %-18s | 2FA: %s\n", "Username", snap.Username, totpBadge)
		fmt.Printf("  RootKey : %-18s | SubToken: %s\n", snap.GetAPIKeyMask(), config.MaskSecret(snap.SubToken))
		fmt.Println("------------------------------------------------------------------")
		fmt.Println("  1. " + "Account & Web Password (Set Custom Password / Random Reset / Login Card)")
		fmt.Println("  2. " + "API Key & Subscription Token (Single-Item Rotation)")
		fmt.Println("  3. " + "Two-Factor Auth 2FA (Google Authenticator / TOTP / Recovery)")
		fmt.Println("  4. " + "Login Safety & Emergency Reset (Unlock 429 / Full Rotate)")
		fmt.Println("  5. " + "Key Generator (UUID / X25519 / ShortID / Password, display only)")
		fmt.Println("  0. " + "Back to Main Menu")

		switch strings.ToLower(prompt(r, "Select group [1-5 / 0 Back]: ")) {
		case "0", "00", "q", "":
			return
		case "1", "01":
			a.menuCredAccountSubmenu(r)
		case "2", "02":
			a.menuCredTokenSubmenu(r)
		case "3", "03":
			a.menuCred2FASubmenu(r)
		case "4", "04":
			a.menuCredRecoverySubmenu(r)
		case "5", "05":
			priv, pub, _ := recipes.GenerateX25519KeyPair()
			fmt.Println("\n------------------------------------------------------------------")
			fmt.Printf("  UUID       : %s\n", config.RandomUUID())
			fmt.Printf("  PrivateKey : %s\n", priv)
			fmt.Printf("  PublicKey  : %s\n", pub)
			fmt.Printf("  ShortID    : %s\n", config.RandomHex(4))
			fmt.Printf("  Password   : %s\n", config.RandomHex(12))
			fmt.Println("------------------------------------------------------------------")
			a.pauseSubmenu(r)
		default:
			fmt.Println("Invalid selection.")
		}
	}
}

func (a *App) menuCredAccountSubmenu(r *bufio.Reader) {
	for {
		a.Cfg.ReloadIfChanged()
		snap := a.Cfg.Snapshot()
		fmt.Println("\n------------------------------------------------------------------")
		fmt.Println("  " + "[31 -> 1] Account & Web Password")
		fmt.Printf("  %s: %s\n", "Current Username", snap.Username)
		fmt.Println("------------------------------------------------------------------")
		fmt.Println("  1. " + "Set Custom Web UI Password (manual input, min 6 chars; clears 429 lockout)")
		fmt.Println("  2. " + "Reset Web UI Password to Random (auto-generate 16-char; clears 429 lockout)")
		fmt.Println("  3. " + "Change / Reset Admin Username (custom or blank = random)")
		fmt.Println("  4. " + "Show Compact Login Card (same as 'umbramux info')")
		fmt.Println("  0. " + "Back to [31]")

		switch strings.ToLower(prompt(r, "Select [1-4 / 0 Back]: ")) {
		case "0", "00", "q", "":
			return
		case "1", "01":
			inPass := prompt(r, "Enter custom Web UI password (min 6 chars; blank = cancel): ")
			if inPass == "" {
				fmt.Println("  Cancelled.")
				a.pauseSubmenu(r)
				continue
			}
			if len(inPass) < 6 {
				fmt.Println("  ⚠️ " + "Password must be at least 6 characters; cancelled.")
				a.pauseSubmenu(r)
				continue
			}
			if err := a.Cfg.Update(func(c *config.Config) error {
				c.SetPassword(inPass)
				return nil
			}); err != nil {
				fmt.Println("Update failed: ", err)
			} else {
				_, _ = a.unlockLoginViaIPC()
				fmt.Println("  ✓ " + "Custom Web UI password saved (Root API Key & 2FA untouched; login lockout cleared)!")
				fmt.Print(a.RenderCompactLoginCard(inPass, ""))
			}
			a.pauseSubmenu(r)
		case "2", "02":
			inPass := config.RandomHex(8)
			if err := a.Cfg.Update(func(c *config.Config) error {
				c.SetPassword(inPass)
				return nil
			}); err != nil {
				fmt.Println("Update failed: ", err)
			} else {
				_, _ = a.unlockLoginViaIPC()
				fmt.Println("  ✓ " + "Web login password reset to random (Root API Key & 2FA untouched; login lockout cleared)!")
				fmt.Print(a.RenderCompactLoginCard(inPass, ""))
			}
			a.pauseSubmenu(r)
		case "3", "03":
			inUser := prompt(r, "New username (3-32 chars [a-zA-Z0-9._-]; blank = random): ")
			if inUser == "" {
				inUser = "admin_" + config.RandomHex(3)
			}
			cleanUser, err := config.ValidateUsername(inUser)
			if err != nil {
				fmt.Println("  ⚠️", err)
				a.pauseSubmenu(r)
				continue
			}
			if err := a.Cfg.Update(func(c *config.Config) error {
				c.Username = cleanUser
				return nil
			}); err != nil {
				fmt.Println("Update failed: ", err)
			} else {
				_, _ = a.unlockLoginViaIPC()
				fmt.Printf("  ✓ %s: %s\n", "Username updated to", cleanUser)
			}
			a.pauseSubmenu(r)
		case "4", "04":
			fmt.Print(a.RenderCompactLoginCard("", ""))
			a.pauseSubmenu(r)
		default:
			fmt.Println("Invalid selection.")
		}
	}
}

func (a *App) menuCredTokenSubmenu(r *bufio.Reader) {
	for {
		a.Cfg.ReloadIfChanged()
		snap := a.Cfg.Snapshot()
		fmt.Println("\n------------------------------------------------------------------")
		fmt.Println("  " + "[31 -> 2] API Key & Subscription Token (Single-Item)")
		fmt.Printf("  RootKey: %s | SubToken: %s\n", snap.GetAPIKeyMask(), config.MaskSecret(snap.SubToken))
		fmt.Println("------------------------------------------------------------------")
		fmt.Println("  1. " + "Rotate Root API Key ONLY (shown ONCE; password & sub untouched)")
		fmt.Println("  2. " + "Rotate Subscription Token ONLY (panel & API untouched)")
		fmt.Println("  0. " + "Back to [31]")

		switch strings.ToLower(prompt(r, "Select [1-2 / 0 Back]: ")) {
		case "0", "00", "q", "":
			return
		case "1", "01":
			if !strings.EqualFold(prompt(r, "Rotate Root API Key? Existing API/Multi-VPS bindings will need the new key [y/N]: "), "y") {
				continue
			}
			plainKey, err := a.Cfg.RotateAPIKey()
			if err != nil {
				fmt.Println("Rotation failed: ", err)
			} else {
				fmt.Printf("\n  ✓ %s\n", "Root API Key rotated (hash-only on disk):")
				fmt.Printf("  RootKey : %s\n", plainKey)
				fmt.Println("  ⚠️ " + "Shown ONCE only. For Multi-VPS/API only — NEVER paste into Web UI password!")
			}
			a.pauseSubmenu(r)
		case "2", "02":
			tok, err := a.Cfg.RotateSubToken()
			if err != nil {
				fmt.Println("Rotation failed: ", err)
			} else {
				snapAfter := a.Cfg.Snapshot()
				fmt.Printf("  ✓ %s: %s\n  URL: %s%s/%s/clash\n",
					"Rotated sub_token", tok,
					strings.TrimRight(snapAfter.SubBaseURL, "/"), snapAfter.EffectiveSubPath(), tok)
			}
			a.pauseSubmenu(r)
		default:
			fmt.Println("Invalid selection.")
		}
	}
}

func (a *App) menuCred2FASubmenu(r *bufio.Reader) {
	for {
		a.Cfg.ReloadIfChanged()
		snap := a.Cfg.Snapshot()
		enabled := snap.TOTPEnabled && strings.TrimSpace(snap.TOTPSecret) != ""
		fmt.Println("\n------------------------------------------------------------------")
		fmt.Println("  " + "[31 -> 3] Two-Factor Auth 2FA (Google Authenticator / TOTP)")
		if enabled {
			fmt.Printf("  %s: %s | %s: %d\n",
				"Status", "ENABLED (RFC 6238 / 6-digit / 30s)",
				"Recovery left", len(snap.TOTPRecoveryHashes))
		} else {
			fmt.Printf("  %s: %s\n", "Status", "DISABLED")
		}
		fmt.Println("------------------------------------------------------------------")
		fmt.Println("  1. " + "Enable / Re-bind 2FA (Terminal QR + 6-digit verify + 8 recovery codes)")
		fmt.Println("  2. " + "Disable 2FA (SSH root emergency unlock)")
		fmt.Println("  3. " + "Regenerate 8 One-Time Recovery Codes")
		fmt.Println("  4. " + "Inspect 2FA Status")
		fmt.Println("  0. " + "Back to [31]")

		switch strings.ToLower(prompt(r, "Select [1-4 / 0 Back]: ")) {
		case "0", "00", "q", "":
			return
		case "1", "01":
			a.interactiveEnable2FA(r)
			a.pauseSubmenu(r)
		case "2", "02":
			if !enabled {
				fmt.Println("  ℹ " + "2FA is already disabled.")
				a.pauseSubmenu(r)
				continue
			}
			if !strings.EqualFold(prompt(r, "Confirm disabling 2FA right now? [y/N]: "), "y") {
				continue
			}
			if err := a.Cfg.DisableTOTP(); err != nil {
				fmt.Println("Disable failed: ", err)
			} else {
				_, _ = a.unlockLoginViaIPC()
				fmt.Println("  ✓ " + "2FA disabled. You can now log in with username and password.")
			}
			a.pauseSubmenu(r)
		case "3", "03":
			if !enabled {
				fmt.Println("  ⚠️ " + "Enable 2FA first before regenerating recovery codes.")
				a.pauseSubmenu(r)
				continue
			}
			codes, err := a.Cfg.RegenerateTOTPRecoveryCodes(totp.DefaultRecoveryCount)
			if err != nil {
				fmt.Println("Regeneration failed: ", err)
			} else {
				a.printRecoveryCodesBox(codes)
			}
			a.pauseSubmenu(r)
		case "4", "04":
			fmt.Printf("  Username          : %s\n", snap.Username)
			fmt.Printf("  2FA Enabled       : %v\n", enabled)
			fmt.Printf("  Recovery Remaining: %d\n", len(snap.TOTPRecoveryHashes))
			fmt.Printf("  Algorithm         : RFC 6238 TOTP (HMAC-SHA1 / 6 digits / 30s)\n")
			a.pauseSubmenu(r)
		default:
			fmt.Println("Invalid selection.")
		}
	}
}

func (a *App) interactiveEnable2FA(r *bufio.Reader) {
	if r == nil {
		r = bufio.NewReader(os.Stdin)
	}
	secret, err := totp.GenerateSecret()
	if err != nil {
		fmt.Println("Secret generation failed: ", err)
		return
	}
	snap := a.Cfg.Snapshot()
	uri := totp.BuildOTPAuthURI("Umbramux", snap.Username, secret)

	fmt.Println("\n==================================================================")
	fmt.Println("  " + "2FA Binding — Scan QR Code with Google Authenticator")
	fmt.Println("==================================================================")
	if qr, qErr := qrcode.Encode(uri); qErr == nil {
		fmt.Print(qr.ToTerminal())
	}
	fmt.Printf("  Base32 Secret : %s\n", secret)
	fmt.Printf("  Account       : Umbramux:%s\n", snap.Username)
	fmt.Printf("  otpauth URI   : %s\n", uri)
	fmt.Println("------------------------------------------------------------------")

	verified := false
	for attempt := 1; attempt <= 3; attempt++ {
		code := prompt(r, fmt.Sprintf("Enter 6-digit code from app (attempt %d/3, blank to cancel): ", attempt))
		if code == "" {
			fmt.Println("  ℹ " + "2FA setup cancelled; config unchanged.")
			return
		}
		if _, ok := totp.VerifyCode(secret, code, time.Now().UTC(), totp.DefaultSkew, 0); ok {
			verified = true
			break
		}
		fmt.Println("  ⚠️ " + "Invalid 6-digit code. Check server/phone clock sync and retry.")
	}
	if !verified {
		fmt.Println("  ✗ " + "3 failed attempts; aborted without modifying config.")
		return
	}
	codes, err := a.Cfg.EnableTOTP(secret, totp.DefaultRecoveryCount)
	if err != nil {
		fmt.Println("Failed to persist 2FA config: ", err)
		return
	}
	_, _ = a.unlockLoginViaIPC()
	fmt.Println("\n  ✓ " + "2FA is now ENABLED! Next Web UI login will require a 6-digit TOTP code.")
	a.printRecoveryCodesBox(codes)
}

func (a *App) printRecoveryCodesBox(codes []string) {
	fmt.Println("\n┌──────────────────────────────────────────────────────────────")
	fmt.Println("│  ⚠️ " + "8 One-Time Emergency Recovery Codes (SHOWN ONCE ONLY!)")
	fmt.Println("├──────────────────────────────────────────────────────────────")
	for i := 0; i < len(codes); i += 2 {
		left := codes[i]
		right := ""
		if i+1 < len(codes) {
			right = codes[i+1]
		}
		fmt.Printf("│    %d. %-14s   %s\n", i+1, left, func() string {
			if right == "" {
				return ""
			}
			return fmt.Sprintf("%d. %s", i+2, right)
		}())
	}
	fmt.Println("└──────────────────────────────────────────────────────────────")
}

func (a *App) menuCredRecoverySubmenu(r *bufio.Reader) {
	for {
		fmt.Println("\n------------------------------------------------------------------")
		fmt.Println("  " + "[31 -> 4] Login Safety & Emergency Reset")
		fmt.Println("------------------------------------------------------------------")
		fmt.Println("  1. " + "Unlock Web UI Failed-Login Rate Limiter (429) Now")
		fmt.Println("  2. " + "Rotate ALL Credentials (Username + Password + RootKey + Unlock)")
		fmt.Println("  0. " + "Back to [31]")

		switch strings.ToLower(prompt(r, "Select [1-2 / 0 Back]: ")) {
		case "0", "00", "q", "":
			return
		case "1", "01":
			if ok, err := a.unlockLoginViaIPC(); ok {
				fmt.Println("  ✓ " + "Cleared all Web UI login lockouts immediately via local core.sock!")
			} else {
				fmt.Printf("  ℹ %s (%v)\n",
					"Could not reach live core.sock (password reset auto-clears lockout, or restart daemon via [91])",
					err)
			}
			a.pauseSubmenu(r)
		case "2", "02":
			if !strings.EqualFold(prompt(r, "Confirm rotating Username, Password AND Root API Key? [y/N]: "), "y") {
				continue
			}
			disable2FA := false
			if a.Cfg.IsTOTPEnabled() {
				disable2FA = strings.EqualFold(prompt(r, "2FA is currently enabled. Also disable 2FA? [y/N]: "), "y")
			}
			newUser := "admin_" + config.RandomHex(3)
			newPass := config.RandomHex(10)
			newToken := config.RandomHex(24)
			if err := a.Cfg.Update(func(c *config.Config) error {
				c.Username = newUser
				c.SetPassword(newPass)
				c.SetAPIKey(newToken)
				if disable2FA {
					c.TOTPEnabled = false
					c.TOTPSecret = ""
					c.TOTPRecoverySalt = ""
					c.TOTPRecoveryHashes = nil
				}
				return nil
			}); err != nil {
				fmt.Println("Reset failed: ", err)
			} else {
				_, _ = a.unlockLoginViaIPC()
				fmt.Println("  ✓ " + "All credentials rotated & login lockout cleared!")
				fmt.Print(a.RenderCompactLoginCard(newPass, newToken))
			}
			a.pauseSubmenu(r)
		default:
			fmt.Println("Invalid selection.")
		}
	}
}

func run2FACmd(app *App, args []string) {
	sub := "status"
	if len(args) > 0 {
		sub = strings.ToLower(strings.TrimSpace(args[0]))
	}
	switch sub {
	case "status":
		snap := app.Cfg.Snapshot()
		printJSON(map[string]any{
			"username":                snap.Username,
			"totp_enabled":            snap.TOTPEnabled && strings.TrimSpace(snap.TOTPSecret) != "",
			"totp_recovery_remaining": len(snap.TOTPRecoveryHashes),
			"algorithm":               "RFC6238-SHA1-6digits-30s",
		})
	case "enable":
		force := false
		for _, a := range args[1:] {
			if a == "--force" {
				force = true
			}
		}
		if force {
			secret, err := totp.GenerateSecret()
			must(err)
			codes, err := app.Cfg.EnableTOTP(secret, totp.DefaultRecoveryCount)
			must(err)
			_, _ = app.unlockLoginViaIPC()
			snap := app.Cfg.Snapshot()
			uri := totp.BuildOTPAuthURI("Umbramux", snap.Username, secret)
			if qr, qErr := qrcode.Encode(uri); qErr == nil {
				fmt.Print(qr.ToTerminal())
			}
			printJSON(map[string]any{
				"enabled":        true,
				"secret":         secret,
				"otpauth_uri":    uri,
				"recovery_codes": codes,
				"show_once":      true,
			})
			return
		}
		app.interactiveEnable2FA(bufio.NewReader(os.Stdin))
	case "disable":
		must(app.Cfg.DisableTOTP())
		_, _ = app.unlockLoginViaIPC()
		snap := app.Cfg.Snapshot()
		fmt.Println("2FA disabled for user:", snap.Username)
	case "recovery", "recovery-codes":
		codes, err := app.Cfg.RegenerateTOTPRecoveryCodes(totp.DefaultRecoveryCount)
		must(err)
		app.printRecoveryCodesBox(codes)
	default:
		fmt.Fprintln(os.Stderr, "usage: umbramux sys setting 2fa <status|enable|disable|recovery> [--force]")
		os.Exit(1)
	}
}
