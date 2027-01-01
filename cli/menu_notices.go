package cli

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/umbramux/umbramux/i18n"
	"github.com/umbramux/umbramux/notices"
	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/appstore"
	"github.com/umbramux/umbramux/umbramux-core/config"
)

type cliAnnouncementCache struct {
	Markdown  string `json:"markdown"`
	SourceURL string `json:"source_url"`
	FetchedAt string `json:"fetched_at"`
}

func printDevStatusTerminal(lang string) {
	fmt.Println("\n==================================================================")
	fmt.Printf("  %s (v%s · %s)\n",
		i18n.Pick(lang, "Current Release Dev Status", "本版本開發狀態"),
		config.Version, contract.BuildDate)
	fmt.Println("  Source: notices/dev-status.md")
	fmt.Println("------------------------------------------------------------------")
	md := strings.TrimSpace(notices.EmbeddedDevStatus())
	if md == "" {
		fmt.Println("  " + i18n.Pick(lang,
			"No development status notes have been written for this release yet.",
			"目前尚未填寫本版本的開發狀態說明。"))
	} else {
		fmt.Println(md)
	}
	fmt.Println("==================================================================")
}

func resolveCLIAnnouncementURL(cfg *config.Config) string {
	if envURL := strings.TrimSpace(os.Getenv("UMBRAMUX_ANNOUNCEMENT_URL")); envURL != "" {
		return envURL
	}
	repoSlug := config.EffectiveDefaultRepoSlug()
	if cfg != nil {
		repoSlug = cfg.EffectiveRepoSlug()
	}
	return config.RepoURL(repoSlug) + "/raw/main/notices/announcement.md"
}

func sanitizeCLIText(raw string) string {
	var b strings.Builder
	b.Grow(len(raw))
	for _, r := range raw {
		if r == '\n' || r == '\t' {
			b.WriteRune(r)
			continue
		}
		if r == '\r' || r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func validateCLIAnnouncementHost(rawURL string) error {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return fmt.Errorf("invalid announcement URL")
	}
	host := strings.ToLower(strings.TrimSpace(u.Hostname()))
	if host != "github.com" && host != "raw.githubusercontent.com" {
		return fmt.Errorf("announcement host must be github.com or raw.githubusercontent.com")
	}
	if !strings.HasSuffix(u.Path, "/notices/announcement.md") || strings.Contains(u.Path, "..") {
		return fmt.Errorf("announcement path must end with /notices/announcement.md")
	}
	return nil
}

func readCLIAnnouncementCache(_ *config.Config) *cliAnnouncementCache {
	return nil
}

func fetchAnnouncementOnceTerminal(ctx context.Context, cfg *config.Config) (cliAnnouncementCache, error) {
	srcURL := resolveCLIAnnouncementURL(cfg)
	if _, err := appstore.ValidateSourceURL(srcURL); err != nil {
		return cliAnnouncementCache{}, err
	}
	if err := validateCLIAnnouncementHost(srcURL); err != nil {
		return cliAnnouncementCache{}, err
	}
	client := appstore.NewSafeHTTPClient(15 * time.Second)
	baseCheck := client.CheckRedirect
	client.CheckRedirect = func(r *http.Request, via []*http.Request) error {
		if baseCheck != nil {
			if err := baseCheck(r, via); err != nil {
				return err
			}
		}
		if err := validateCLIAnnouncementHost(r.URL.String()); err != nil {
			return fmt.Errorf("announcement redirect blocked: %w", err)
		}
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srcURL, nil)
	if err != nil {
		return cliAnnouncementCache{}, err
	}
	req.Header.Set("User-Agent", "Umbramux/"+config.Version)
	req.Header.Set("Accept", "text/plain, text/markdown;q=0.9, */*;q=0.5")
	resp, err := client.Do(req)
	if err != nil {
		return cliAnnouncementCache{}, err
	}
	defer resp.Body.Close()
	md := ""
	if resp.StatusCode != http.StatusNotFound {
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return cliAnnouncementCache{}, fmt.Errorf("HTTP %d from %s", resp.StatusCode, srcURL)
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, 32<<10+1))
		if err != nil {
			return cliAnnouncementCache{}, err
		}
		if len(data) > 32<<10 {
			return cliAnnouncementCache{}, fmt.Errorf("announcement exceeds 32 KiB safety limit")
		}
		if !utf8.Valid(data) {
			return cliAnnouncementCache{}, fmt.Errorf("announcement payload must be valid UTF-8 text")
		}
		md = sanitizeCLIText(string(data))
	}
	entry := cliAnnouncementCache{
		Markdown:  md,
		SourceURL: srcURL,
		FetchedAt: time.Now().UTC().Format(time.RFC3339),
	}
	return entry, nil
}

func (a *App) printAnnouncementTerminal(lang string, forceFetch bool) {
	a.Cfg.ReloadIfChanged()
	snap := a.Cfg.Snapshot()
	fmt.Println("\n==================================================================")
	fmt.Println("  " + i18n.Pick(lang, "Official Announcements", "官方公告"))
	statusStr := i18n.Pick(lang, "OFF (Not receiving updates)", "關閉（不接收更新）")
	if snap.AnnouncementsEnabled {
		statusStr = i18n.Pick(lang, "ON (Receives updates)", "開啟（接收公告更新）")
	}
	fmt.Printf("  %s: %s\n", i18n.Pick(lang, "Preference", "接收設定"), statusStr)
	fmt.Println("------------------------------------------------------------------")

	var entry *cliAnnouncementCache
	if forceFetch || snap.AnnouncementsEnabled {
		fetched, err := fetchAnnouncementOnceTerminal(context.Background(), a.Cfg)
		if err != nil {
			fmt.Printf("  ⚠️ %s: %v\n", i18n.Pick(lang, "Failed to fetch announcement", "抓取公告失敗"), err)
			entry = readCLIAnnouncementCache(a.Cfg)
		} else {
			entry = &fetched
		}
	} else {
		entry = readCLIAnnouncementCache(a.Cfg)
		if entry == nil {
			fmt.Println("  " + i18n.Pick(lang,
				"Announcements are disabled. Enable them or run a manual check to fetch from the official repo.",
				"目前設定為不接收公告。可在此切換為接收，或執行手動檢查以向官方倉庫抓取最新公告。"))
			fmt.Println("==================================================================")
			return
		}
	}

	if entry.FetchedAt != "" {
		fmt.Printf("  %s: %s\n\n", i18n.Pick(lang, "Fetched At", "更新時間"), entry.FetchedAt)
	}
	md := strings.TrimSpace(entry.Markdown)
	if md == "" {
		fmt.Println("  " + i18n.Pick(lang,
			"There are currently no announcements in the official repository.",
			"目前官方倉庫尚無公告內容。"))
	} else {
		fmt.Println(md)
	}
	fmt.Println("==================================================================")
}

func (a *App) menuNoticesAndDevStatus(r *bufio.Reader) {
	for {
		a.Cfg.ReloadIfChanged()
		lang := a.Cfg.GetCLILanguage()
		snap := a.Cfg.Snapshot()
		badge := i18n.Pick(lang, "OFF", "關閉")
		if snap.AnnouncementsEnabled {
			badge = i18n.Pick(lang, "ON", "開啟")
		}
		pLvl := snap.AnnouncementPopupLevel
		if pLvl < 1 || pLvl > 4 {
			pLvl = 3
		}
		cdHrs := snap.AnnouncementCooldownHours
		if cdHrs < 12 || cdHrs > 168 {
			cdHrs = 24
		}
		fmt.Println("\n==================================================================")
		fmt.Println("  " + i18n.Pick(lang,
			"Announcements & Current Release Dev Status [14]",
			"公告與本版本開發狀態 [14]"))
		fmt.Printf("  Version: v%s (%s) | %s: %s | Popup: L%d | Cooldown: %dh\n",
			config.Version, contract.BuildDate,
			i18n.Pick(lang, "Announcements", "接收公告"), badge, pLvl, cdHrs)
		fmt.Println("------------------------------------------------------------------")
		fmt.Println("  1. " + i18n.Pick(lang,
			"View Current Release Dev Status (notices/dev-status.md)",
			"檢視本版本開發狀態 (notices/dev-status.md)"))
		fmt.Println("  2. " + i18n.Pick(lang,
			"Fetch & View Official Announcements (on-demand check)",
			"手動抓取並檢視官方公告（單次請求，無背景常駐）"))
		fmt.Println("  3. " + i18n.Pick(lang,
			"Layer 1: Toggle Official Announcements (Receive / Do Not Receive)",
			"第一層：切換官方公告接收開關（接收 / 不接收）"))
		fmt.Println("  4. " + i18n.Pick(lang,
			"Layer 2: Set Auto-Popup Level (1=Off, 2=Emergency, 3=Default, 4=All)",
			"第二層：設定主動彈窗等級（1=不彈, 2=僅緊急, 3=標準預設, 4=全部）"))
		fmt.Println("  5. " + i18n.Pick(lang,
			"Layer 2: Set Popup Cooldown Hours (12 / 24 / 48 / 72 / 168)",
			"第二層：設定再次彈窗冷卻小時數（12 / 24 / 48 / 72 / 168）"))
		fmt.Println("  0. " + i18n.Pick(lang, "Back to Main Menu", "返回主選單"))

		switch strings.ToLower(prompt(r, i18n.Pick(lang, "Select [1-5 / 0 Back]: ", "請選擇 [1-5 / 0 返回]: "))) {
		case "0", "00", "q", "":
			return
		case "1", "01":
			printDevStatusTerminal(lang)
			a.pauseSubmenu(r)
		case "2", "02":
			a.printAnnouncementTerminal(lang, true)
			a.pauseSubmenu(r)
		case "3", "03":
			next := !snap.AnnouncementsEnabled
			if err := a.Cfg.Update(func(c *config.Config) error {
				c.AnnouncementsEnabled = next
				return nil
			}); err != nil {
				fmt.Println("  ⚠️ Update failed:", err)
			} else if next {
				fmt.Println("  ✓ " + i18n.Pick(lang,
					"Official announcements enabled (random 3–4h check; encrypted local unread vault).",
					"已開啟接收官方公告（3～4 小時隨機檢查；本機加密保留最多 3 條未讀）。"))
			} else {
				fmt.Println("  ✓ " + i18n.Pick(lang,
					"Official announcements disabled (Layer 2 locked; no automatic requests).",
					"已關閉接收官方公告（第二層鎖定，不發送背景請求）。"))
			}
			a.pauseSubmenu(r)
		case "4", "04":
			if !snap.AnnouncementsEnabled {
				fmt.Println("  " + i18n.Pick(lang, "Enable Layer 1 announcements first.", "請先開啟第一層接收開關，再調整第二層設定。"))
				a.pauseSubmenu(r)
				continue
			}
			rawLvl := strings.TrimSpace(prompt(r, i18n.Pick(lang, "Popup level [1-4, default 3]: ", "輸入主動彈窗等級 [1-4，預設 3]: ")))
			nextLvl := 3
			switch rawLvl {
			case "1":
				nextLvl = 1
			case "2":
				nextLvl = 2
			case "4":
				nextLvl = 4
			}
			if err := a.Cfg.Update(func(c *config.Config) error {
				c.AnnouncementPopupLevel = nextLvl
				return nil
			}); err != nil {
				fmt.Println("  ⚠️ Update failed:", err)
			} else {
				fmt.Printf("  ✓ Popup level set to L%d\n", nextLvl)
			}
			a.pauseSubmenu(r)
		case "5", "05":
			if !snap.AnnouncementsEnabled {
				fmt.Println("  " + i18n.Pick(lang, "Enable Layer 1 announcements first.", "請先開啟第一層接收開關，再調整第二層設定。"))
				a.pauseSubmenu(r)
				continue
			}
			rawCD := strings.TrimSpace(prompt(r, i18n.Pick(lang, "Cooldown hours [12/24/48/72/168, default 24]: ", "輸入冷卻小時數 [12/24/48/72/168，預設 24]: ")))
			nextCD := 24
			switch rawCD {
			case "12":
				nextCD = 12
			case "48":
				nextCD = 48
			case "72":
				nextCD = 72
			case "168":
				nextCD = 168
			}
			if err := a.Cfg.Update(func(c *config.Config) error {
				c.AnnouncementCooldownHours = nextCD
				return nil
			}); err != nil {
				fmt.Println("  ⚠️ Update failed:", err)
			} else {
				fmt.Printf("  ✓ Cooldown set to %dh (independent Security & General timers)\n", nextCD)
			}
			a.pauseSubmenu(r)
		default:
			fmt.Println("Invalid selection.")
		}
	}
}

func runNoticesCmd(app *App, args []string) {
	lang := app.Cfg.GetCLILanguage()
	sub := "dev-status"
	force := false
	for _, a := range args {
		switch strings.ToLower(strings.TrimSpace(a)) {
		case "dev-status", "devstatus", "status":
			sub = "dev-status"
		case "announcement", "announcements", "ann":
			sub = "announcement"
		case "enable", "on":
			sub = "enable"
		case "disable", "off":
			sub = "disable"
		case "--fetch", "-f", "--force":
			force = true
		}
	}
	switch sub {
	case "enable":
		if err := app.Cfg.Update(func(c *config.Config) error {
			c.AnnouncementsEnabled = true
			return nil
		}); err != nil {
			must(err)
		}
		fmt.Println("✓ " + i18n.Pick(lang, "Announcements enabled.", "已開啟接收官方公告。"))
	case "disable":
		if err := app.Cfg.Update(func(c *config.Config) error {
			c.AnnouncementsEnabled = false
			return nil
		}); err != nil {
			must(err)
		}
		fmt.Println("✓ " + i18n.Pick(lang, "Announcements disabled.", "已關閉接收官方公告。"))
	case "announcement":
		app.printAnnouncementTerminal(lang, force)
	default:
		printDevStatusTerminal(lang)
	}
}
