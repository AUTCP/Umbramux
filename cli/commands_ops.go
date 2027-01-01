package cli

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/umbramux/umbramux/i18n"
	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/backup"
	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/netutil"
	"github.com/umbramux/umbramux/umbramux-core/spec"
)

func runSettingCmd(app *App, args []string) {
	if len(args) == 0 || args[0] == "show" {
		snap := app.Cfg.Snapshot()
		panelPath := snap.EffectivePanelPath()
		webUIURL := strings.TrimRight(snap.SubBaseURL, "/") + panelPath + "/"
		if snap.PanelMode == config.PanelModeHeadlessCLI {
			webUIURL = "disabled (headless_cli)"
		} else if snap.PanelMode == config.PanelModePort443Sync && snap.PanelTLSDomain != "" {
			webUIURL = "https://" + snap.PanelTLSDomain + panelPath + "/"
		}
		uiLang := snap.GetUILanguage()
		printJSON(map[string]any{
			"version":                 config.Version,
			"build_date":              contract.BuildDate,
			"language":                snap.Language,
			"ui_language":             uiLang,
			"cli_language":            snap.GetCLILanguage(),
			"dir":                     contract.LocaleDir(uiLang),
			"custom_locale":           contract.InspectCustomLocale(snap.DataDir),
			"edition":                 snap.Edition,
			"proxy_edition":           app.Cfg.GetProxyEdition(),
			"runtime_edition":         app.Cfg.GetRuntimeEdition(),
			"node_role":               snap.NodeRole,
			"node_id":                 snap.NodeID,
			"node_region":             snap.NodeRegion,
			"master_endpoint":         snap.MasterEndpoint,
			"panel_mode":              snap.PanelMode,
			"panel_tls_tier":          snap.PanelTLSTier,
			"panel_path":              panelPath,
			"sub_path":                snap.EffectiveSubPath(),
			"sub_token":               snap.SubToken,
			"decoy_mode":              snap.DecoyMode,
			"allowed_hosts":           snap.AllowedHosts,
			"effective_listen":        app.Cfg.EffectiveListenAddr(),
			"uses_tls":                app.Cfg.UsesTLS(),
			"web_ui_url":              webUIURL,
			"username":                snap.Username,
			"totp_enabled":            snap.TOTPEnabled && strings.TrimSpace(snap.TOTPSecret) != "",
			"totp_recovery_remaining": len(snap.TOTPRecoveryHashes),
			"data_dir":                snap.DataDir,
			"listen_addr":             snap.ListenAddr,
			"base_path":               snap.BasePath,
			"api_key_mask":            snap.GetAPIKeyMask(),
			"sub_base":                snap.SubBaseURL,
			"repo_slug":               app.Cfg.EffectiveRepoSlug(),
			"repo_url":                config.RepoURL(app.Cfg.EffectiveRepoSlug()),
			"default_repo_slug":       config.EffectiveDefaultRepoSlug(),
		})
		return
	}
	switch args[0] {
	case "summary":
		consume := false
		for _, a := range args[1:] {
			if a == "--consume-handoff" {
				consume = true
			}
		}
		var pass, rootKey string
		if consume {
			pass, rootKey = app.consumeInstallSummaryHandoff()
		}
		fmt.Print(app.RenderCompactLoginCard(pass, rootKey))
	case "repo":
		if len(args) < 2 || strings.EqualFold(strings.TrimSpace(args[1]), "show") {
			slug := app.Cfg.EffectiveRepoSlug()
			printJSON(map[string]any{
				"repo_slug":         slug,
				"repo_url":          config.RepoURL(slug),
				"default_repo_slug": config.EffectiveDefaultRepoSlug(),
			})
			return
		}
		raw := strings.TrimSpace(args[1])
		var nextSlug string
		if strings.EqualFold(raw, "reset") || strings.EqualFold(raw, "default") {
			nextSlug = config.EffectiveDefaultRepoSlug()
		} else {
			var err error
			nextSlug, err = config.ValidateRepoSlug(raw)
			must(err)
		}
		must(app.Cfg.Update(func(c *config.Config) error {
			c.RepoSlug = nextSlug
			return nil
		}))
		fmt.Printf("updated repo_slug: %s (%s)\n", nextSlug, config.RepoURL(nextSlug))
	case "port":
		requireArg(args, 2, "umbramux sys setting port <listen-addr>")
		must(app.Cfg.Update(func(c *config.Config) error {
			c.ListenAddr = args[1]
			return nil
		}))
		fmt.Println("updated listen_addr:", app.Cfg.ListenAddr)
	case "username":
		newUser := ""
		if len(args) >= 2 {
			newUser = args[1]
		} else {
			newUser = "admin_" + config.RandomHex(3)
		}
		cleanUser, err := config.ValidateUsername(newUser)
		must(err)
		must(app.Cfg.Update(func(c *config.Config) error {
			c.Username = cleanUser
			return nil
		}))
		_, _ = app.unlockLoginViaIPC()
		fmt.Println("updated username:", app.Cfg.Username)
	case "token":
		var newKey string
		if len(args) >= 2 {
			newKey = args[1]
			must(app.Cfg.Update(func(c *config.Config) error {
				c.SetAPIKey(newKey)
				return nil
			}))
		} else {
			var err error
			newKey, err = app.Cfg.RotateAPIKey()
			must(err)
		}
		fmt.Println("root_api_key (shown ONCE only):", newKey)
	case "password":
		newPass := ""
		generated := false
		if len(args) >= 2 {
			newPass = args[1]
			if len(newPass) < 6 {
				log.Fatal("password must be at least 6 characters")
			}
		} else {
			newPass = config.RandomHex(8)
			generated = true
		}
		must(app.Cfg.Update(func(c *config.Config) error {
			c.SetPassword(newPass)
			return nil
		}))
		_, _ = app.unlockLoginViaIPC()
		if generated {
			fmt.Printf("updated password for user %s: %s\n", app.Cfg.Username, newPass)
		} else {
			fmt.Println("updated password for user:", app.Cfg.Username)
		}
	case "2fa":
		run2FACmd(app, args[1:])
	case "unlock-login":
		if ok, err := app.unlockLoginViaIPC(); ok {
			fmt.Println("unlocked: cleared all Web UI login failure lockouts via core.sock")
		} else {
			fmt.Printf("note: could not reach running core.sock (%v); any password/2FA reset also auto-clears lockouts on next login\n", err)
		}
	case "bootstrap-credentials":
		newPass := config.RandomHex(8)
		oneTimeKey := app.Cfg.ConsumeOneTimeAPIKey()
		if oneTimeKey == "" {
			var err error
			oneTimeKey, err = app.Cfg.RotateAPIKey()
			must(err)
		}
		must(app.Cfg.Update(func(c *config.Config) error {
			if strings.TrimSpace(c.Username) == "" {
				c.Username = "admin_" + config.RandomHex(3)
			}
			c.SetPassword(newPass)
			c.Initialized = true
			c.ConfigVersion = config.Version
			return nil
		}))
		app.writeInstallSummaryHandoff(newPass, oneTimeKey)
		fmt.Print(app.RenderCompactLoginCard(newPass, oneTimeKey))
	case "panel-path":
		requireArg(args, 2, "umbramux sys setting panel-path </p-custom>")
		clean := config.SanitizePathPrefix(args[1])
		if clean == "" {
			log.Fatalf("invalid panel-path %q", args[1])
		}
		must(app.Cfg.Update(func(c *config.Config) error {
			if clean == c.EffectiveSubPath() {
				return fmt.Errorf("panel-path cannot match sub-path")
			}
			c.PanelPath = clean
			return nil
		}))
		if _, hasMid := app.Store.GetInstance("mid-nginx"); hasMid {
			_, _ = app.PortMgr.ApplyMidNginx(context.Background(), true)
		}
		fmt.Println("updated panel_path:", app.Cfg.PanelPath)
	case "sub-path":
		requireArg(args, 2, "umbramux sys setting sub-path </s-custom>")
		clean := config.SanitizePathPrefix(args[1])
		if clean == "" {
			log.Fatalf("invalid sub-path %q", args[1])
		}
		must(app.Cfg.Update(func(c *config.Config) error {
			if clean == c.EffectivePanelPath() {
				return fmt.Errorf("sub-path cannot match panel-path")
			}
			c.SubPath = clean
			return nil
		}))
		if _, hasMid := app.Store.GetInstance("mid-nginx"); hasMid {
			_, _ = app.PortMgr.ApplyMidNginx(context.Background(), true)
		}
		fmt.Println("updated sub_path:", app.Cfg.SubPath)
	case "sub-token":
		tok, err := app.Cfg.RotateSubToken()
		must(err)
		fmt.Println("updated sub_token:", tok)
	case "decoy-mode":
		requireArg(args, 2, "umbramux sys setting decoy-mode <close|mimic|proxy|custom_html>")
		dm := strings.ToLower(strings.TrimSpace(args[1]))
		if !config.IsValidDecoyMode(dm) {
			log.Fatalf("invalid decoy-mode %q (use close, mimic, proxy, or custom_html)", args[1])
		}
		must(app.Cfg.Update(func(c *config.Config) error {
			c.DecoyMode = dm
			return nil
		}))
		fmt.Println("updated decoy_mode:", app.Cfg.DecoyMode)
	case "allowed-hosts":
		requireArg(args, 2, "umbramux sys setting allowed-hosts <h1,h2|clear>")
		must(app.Cfg.Update(func(c *config.Config) error {
			if strings.EqualFold(args[1], "clear") {
				c.AllowedHosts = nil
				return nil
			}
			var hosts []string
			for _, h := range strings.Split(args[1], ",") {
				if t := strings.ToLower(strings.TrimSpace(h)); t != "" {
					hosts = append(hosts, t)
				}
			}
			c.AllowedHosts = hosts
			return nil
		}))
		fmt.Println("updated allowed_hosts:", app.Cfg.AllowedHosts)
	case "role":
		requireArg(args, 2, "umbramux sys setting role <standalone|master|agent> [master-endpoint]")
		role, ok := config.NormalizeNodeRole(args[1])
		if !ok {
			log.Fatalf("invalid role %q (use standalone, master, or agent)", args[1])
		}
		must(app.Cfg.Update(func(c *config.Config) error {
			c.NodeRole = role
			if len(args) >= 3 {
				c.MasterEndpoint = strings.TrimRight(strings.TrimSpace(args[2]), "/")
			}
			return nil
		}))
		fmt.Printf("updated node_role=%s master_endpoint=%s\n", app.Cfg.NodeRole, app.Cfg.MasterEndpoint)
	case "suburl":
		requireArg(args, 2, "umbramux sys setting suburl <https://your-host:port>")
		must(app.Cfg.Update(func(c *config.Config) error {
			c.SubBaseURL = strings.TrimRight(args[1], "/")
			return nil
		}))
		fmt.Println("updated sub_base:", app.Cfg.SubBaseURL)
	case "lang":
		requireArg(args, 2, "umbramux sys setting lang <en|zh-TW>")
		must(app.Cfg.Update(func(c *config.Config) error {
			c.Language = i18n.Normalize(args[1])
			return nil
		}))
		fmt.Println("updated language:", app.Cfg.GetLanguage())
	case "ui-lang":
		requireArg(args, 2, "umbramux sys setting ui-lang <en|zh-TW|clear>")
		must(app.Cfg.Update(func(c *config.Config) error {
			if strings.EqualFold(args[1], "clear") || strings.EqualFold(args[1], "default") {
				c.UILanguage = ""
			} else {
				c.UILanguage = i18n.Normalize(args[1])
			}
			return nil
		}))
		fmt.Println("updated ui_language:", app.Cfg.GetUILanguage())
	case "cli-lang":
		requireArg(args, 2, "umbramux sys setting cli-lang <en|zh-TW|clear>")
		must(app.Cfg.Update(func(c *config.Config) error {
			if strings.EqualFold(args[1], "clear") || strings.EqualFold(args[1], "default") {
				c.CLILanguage = ""
			} else {
				c.CLILanguage = i18n.Normalize(args[1])
			}
			return nil
		}))
		fmt.Println("updated cli_language:", app.Cfg.GetCLILanguage())
	case "theme":
		sub := "show"
		if len(args) >= 2 {
			sub = strings.ToLower(strings.TrimSpace(args[1]))
		}
		switch sub {
		case "show", "status":
			printJSON(config.LoadUITheme(app.Cfg.DataDir))
		case "reset", "safe":
			purge := false
			for _, f := range args[2:] {
				if f == "--purge-wallpaper" {
					purge = true
				}
			}
			saved, err := config.ResetUITheme(app.Cfg.DataDir, purge)
			must(err)
			printJSON(saved)
		case "system", "pure_black", "pure-black", "dark", "light", "bauhaus", "aether", "aether-low":
			th := config.LoadUITheme(app.Cfg.DataDir)
			normPreset := strings.ReplaceAll(sub, "-", "_")
			if normPreset == "aether_low" {
				normPreset = "aether"
			}
			th.Preset = normPreset
			th.AetherGPU = "low"
			saved, err := config.SaveUITheme(app.Cfg.DataDir, th)
			must(err)
			printJSON(saved)
		default:
			log.Fatalf("unknown theme action %q (use show|reset [--purge-wallpaper]|system|pure-black|dark|light|bauhaus|aether)", sub)
		}
	case "detect-ip":
		ip := netutil.DetectPublicIP(context.Background())
		if ip == "" {
			log.Fatal("failed to detect public IP")
		}
		must(app.Cfg.Update(func(c *config.Config) error {
			port := config.SplitListenPort(c.ListenAddr)
			if port == "" {
				port = "20530"
			}
			scheme := "http"
			if c.UsesTLS() {
				scheme = "https"
			}
			c.SubBaseURL = fmt.Sprintf("%s://%s:%s", scheme, ip, port)
			return nil
		}))
		fmt.Println("detected public IP and updated sub_base:", app.Cfg.SubBaseURL)
	default:
		log.Fatalf("unknown setting subcommand %q", args[0])
	}
}

func runPortCmd(app *App, args []string) {
	if len(args) == 0 || args[0] == "matrix" {
		printJSON(app.PortMgr.Matrix())
		return
	}
	switch args[0] {
	case "debug":
		printJSON(app.PortMgr.DebugReport())
	case "promote":
		requireArg(args, 3, "umbramux port promote <port> <tcp|udp>")
		p, err := strconv.Atoi(args[1])
		must(err)
		res, err := app.PortMgr.PromoteBypassToManaged(context.Background(), p, args[2], true)
		printJSON(res)
		must(err)
	case "mode":
		requireArg(args, 4, "umbramux port mode <port> <tcp|udp> <direct|mux|raw> [fallback|direct-inst] [fallback-target]")
		p, err := strconv.Atoi(args[1])
		must(err)
		extra := ""
		if len(args) >= 5 {
			extra = args[4]
		}
		defTarget := ""
		if len(args) >= 6 {
			defTarget = args[5]
		}
		mode, _, err := model.NormalizePortMode(model.PortTakeoverMode(args[3]))
		must(err)
		bypass, defAct := "", ""
		if model.IsDirectPortMode(mode) {
			bypass = extra
		} else {
			defAct = extra
		}
		pol, err := app.PortMgr.SetPortMode(p, args[2], mode, bypass, defAct, defTarget, true)
		must(err)
		printJSON(pol)
	case "rule-add":
		fs := flag.NewFlagSet("port rule-add", flag.ExitOnError)
		name := fs.String("name", "", "Rule name")
		prio := fs.Int("priority", 0, "Execution priority (lower runs first)")
		sni := fs.String("sni", "", "TLS SNI match")
		host := fs.String("host", "", "HTTP Host header match")
		certDom := fs.String("cert-domain", "", "Certificate Center domain name")
		path := fs.String("path", "", "HTTP path prefix")
		allow := fs.String("allow", "", "Comma-separated source CIDRs")
		deny := fs.String("deny", "", "Comma-separated deny CIDRs")
		tType := fs.String("target-type", "instance", "Target type")
		target := fs.String("target", "", "Target value")
		requireArg(args, 3, "umbramux port rule-add <port> <tcp|udp> --sni ... --target-type ... --target ...")
		p, err := strconv.Atoi(args[1])
		must(err)
		proto := args[2]
		_ = fs.Parse(args[3:])
		var allowList, denyList []string
		for _, s := range strings.Split(*allow, ",") {
			if v := strings.TrimSpace(s); v != "" {
				allowList = append(allowList, v)
			}
		}
		for _, s := range strings.Split(*deny, ",") {
			if v := strings.TrimSpace(s); v != "" {
				denyList = append(denyList, v)
			}
		}
		pol, err := app.PortMgr.AddRule(p, proto, model.PortRule{
			Name: *name, Enabled: true, Priority: *prio, SNI: *sni, HTTPHost: *host, CertDomain: *certDom, HTTPPath: *path,
			SourceCIDRs: allowList, DenyCIDRs: denyList, TargetType: *tType, Target: *target,
		})
		must(err)
		printJSON(pol)
	case "rule-rm":
		requireArg(args, 4, "umbramux port rule-rm <port> <tcp|udp> <rule-id>")
		p, err := strconv.Atoi(args[1])
		must(err)
		proto := strings.ToLower(strings.TrimSpace(args[2]))
		pol, err := app.PortMgr.DeleteRule(p, proto, args[3])
		must(err)
		ctx := context.Background()
		_ = app.PortMgr.SyncOuterRouter(ctx)
		if p == 443 && proto == "tcp" {
			if _, hasMid := app.Store.GetInstance("mid-nginx"); hasMid {
				_, _ = app.PortMgr.ApplyMidNginx(ctx, true)
			}
		}
		printJSON(pol)
	case "del":
		requireArg(args, 3, "umbramux port del <port> <tcp|udp>")
		p, err := strconv.Atoi(args[1])
		must(err)
		proto := strings.ToLower(strings.TrimSpace(args[2]))
		must(app.PortMgr.DeletePortPolicy(context.Background(), p, proto))
		fmt.Printf("deleted port policy %d/%s\n", p, proto)
	case "reorder":
		requireArg(args, 4, "umbramux port reorder <port> <tcp|udp> <id1,id2,...>")
		p, err := strconv.Atoi(args[1])
		must(err)
		pol, err := app.PortMgr.ReorderRules(p, args[2], strings.Split(args[3], ","))
		must(err)
		printJSON(pol)
	case "preview":
		cfgText, bindings := app.PortMgr.PreviewConfig()
		fmt.Printf("# Bindings: %+v\n\n%s", bindings, cfgText)
	case "gateway":
		if len(args) == 1 {
			printJSON(app.PortMgr.GetGatewayConfig())
			return
		}
		fs := flag.NewFlagSet("port gateway", flag.ExitOnError)
		mode := fs.String("mode", "managed", "Gateway config mode (managed|hybrid|raw_override)")
		rawFile := fs.String("raw-file", "", "Path to raw nginx.conf when mode=raw_override")
		streamSnip := fs.String("stream-snippet", "", "Global stream snippet for hybrid mode")
		httpSnip := fs.String("http-snippet", "", "Global http snippet for hybrid mode")
		_ = fs.Parse(args[1:])
		gw := app.PortMgr.GetGatewayConfig()
		gw.Mode = *mode
		if *streamSnip != "" {
			gw.GlobalStreamSnippet = *streamSnip
		}
		if *httpSnip != "" {
			gw.GlobalHTTPSnippet = *httpSnip
		}
		if *rawFile != "" {
			rawBytes, rErr := os.ReadFile(*rawFile)
			must(rErr)
			gw.RawConfig = string(rawBytes)
		}
		saved, err := app.PortMgr.SetGatewayConfig(gw)
		must(err)
		printJSON(saved)
	case "hop-list":
		printJSON(app.PortMgr.ListPortHopping())
	case "hop-add":
		requireArg(args, 4, "umbramux port hop-add <start-port> <end-port> <target-port> [--proto udp] [--iface eth0] [--name ...]")
		sp, err := strconv.Atoi(args[1])
		must(err)
		ep, err := strconv.Atoi(args[2])
		must(err)
		tp, err := strconv.Atoi(args[3])
		must(err)
		fs := flag.NewFlagSet("port hop-add", flag.ExitOnError)
		proto := fs.String("proto", "udp", "Protocol (udp|tcp)")
		iface := fs.String("iface", "", "Optional ingress NIC")
		name := fs.String("name", "", "Rule name")
		_ = fs.Parse(args[4:])
		rule, err := app.PortMgr.AddPortHopping(model.PortHoppingRule{
			Name: *name, Enabled: true, Protocol: *proto, StartPort: sp, EndPort: ep, TargetPort: tp, Interface: *iface,
		})
		must(err)
		printJSON(rule)
	case "hop-rm":
		requireArg(args, 2, "umbramux port hop-rm <hop-id> [--sync]")
		syncK := len(args) > 2 && args[2] == "--sync"
		must(app.PortMgr.DeletePortHopping(context.Background(), args[1], syncK))
		fmt.Println("deleted hopping rule:", args[1])
	case "hop-apply":
		res, err := app.PortMgr.ApplyPortHopping(context.Background())
		printJSON(res)
		must(err)
	case "apply":
		arb, reload := false, false
		for _, a := range args[1:] {
			if a == "--arbitrate" {
				arb = true
			}
			if a == "--reload" {
				reload = true
			}
		}
		res, err := app.PortMgr.Apply(context.Background(), arb, reload)
		printJSON(res)
		must(err)
	case "probes":
		hrs := 24
		asJSON := false
		for i := 1; i < len(args); i++ {
			if args[i] == "--json" {
				asJSON = true
			}
			if args[i] == "--hours" && i+1 < len(args) {
				if v, err := strconv.Atoi(args[i+1]); err == nil && v > 0 {
					hrs = v
				}
			}
		}
		assess := app.PortMgr.AssessActiveProbes(hrs)
		if asJSON {
			printJSON(assess)
		} else {
			fmt.Print(assess.RenderWidgetLang(app.Cfg.GetCLILanguage()))
		}
	case "webroot":
		runWebrootCmd(app, args[1:])
	case "sni":
		runSNICmd(app, args[1:])
	default:
		log.Fatalf("unknown port subcommand %q (use matrix|debug|promote|mode|del|rule-add|rule-rm|reorder|preview|gateway|hop-list|hop-add|hop-rm|hop-apply|apply|probes|webroot|sni)", args[0])
	}
}

func runConfigSpecCmd(app *App, args []string) {
	if len(args) == 0 || args[0] == "export" {
		printJSON(spec.Export(app.Cfg, app.Store))
		return
	}
	switch args[0] {
	case "schema":
		printJSON(spec.JSONSchema())
	case "check", "validate":
		requireArg(args, 2, "umbramux config check <spec.json> [--strict]")
		filePath := ""
		strict := false
		for _, a := range args[1:] {
			if a == "--strict" {
				strict = true
			} else if !strings.HasPrefix(a, "-") && filePath == "" {
				filePath = a
			}
		}
		if filePath == "" {
			log.Fatal("usage: umbramux config check <spec.json> [--strict]")
		}
		doc, err := spec.LoadFile(filePath)
		must(err)
		rep := spec.ValidateWithOptions(doc, spec.ValidateOptions{Strict: strict})
		printJSON(rep)
		if !rep.Valid {
			os.Exit(1)
		}
	case "diff":
		requireArg(args, 2, "umbramux config diff <spec.json>")
		doc, err := spec.LoadFile(args[1])
		must(err)
		printJSON(spec.Diff(spec.Export(app.Cfg, app.Store), doc, false, false))
	case "history":
		list, err := spec.ListSnapshots(app.Cfg.DataDir)
		must(err)
		printJSON(list)
	case "rollback":
		requireArg(args, 2, "umbramux config rollback <snapshot-id>")
		sum, err := spec.Rollback(context.Background(), app.Cfg, app.Store, app.PortMgr, args[1], true)
		must(err)
		printJSON(sum)
	case "apply":
		requireArg(args, 2, "umbramux config apply <spec.json> [--dry-run] [--strict] [--prune-ports] [--prune-domains] [--prune-hopping] [--reconcile-workloads]")
		var flagArgs []string
		filePath := ""
		for _, a := range args[1:] {
			if strings.HasPrefix(a, "-") {
				flagArgs = append(flagArgs, a)
			} else if filePath == "" {
				filePath = a
			}
		}
		if filePath == "" {
			log.Fatal("usage: umbramux config apply <spec.json> [--dry-run] [--strict] [--prune-ports] [--prune-domains] [--prune-hopping] [--reconcile-workloads]")
		}
		fs := flag.NewFlagSet("config apply", flag.ExitOnError)
		dryRun := fs.Bool("dry-run", false, "Validate and diff only")
		strict := fs.Bool("strict", false, "Treat warnings as errors")
		prunePorts := fs.Bool("prune-ports", false, "Delete unlisted port policies")
		pruneDomains := fs.Bool("prune-domains", false, "Delete unlisted domain routes")
		pruneHopping := fs.Bool("prune-hopping", false, "Delete unlisted port hopping rules")
		reconcileWL := fs.Bool("reconcile-workloads", false, "Reconcile declared workloads")
		_ = fs.Parse(flagArgs)
		doc, err := spec.LoadFile(filePath)
		must(err)
		rep, err := spec.Apply(context.Background(), app.Cfg, app.Store, app.PortMgr, doc, spec.ApplyOptions{
			DryRun:             *dryRun,
			Strict:             *strict,
			PrunePorts:         *prunePorts,
			PruneDomains:       *pruneDomains,
			PruneHopping:       *pruneHopping,
			ReconcileWorkloads: *reconcileWL,
			Reload:             !*dryRun,
			Orchestrator:       app.Orch,
		})
		printJSON(rep)
		must(err)
	default:
		log.Fatalf("unknown config subcommand %q (use schema|export|check|diff|apply|history|rollback)", args[0])
	}
}

func runProbeCmd(app *App, args []string) {
	ctx := context.Background()
	if len(args) == 0 || args[0] == "unlock" {
		var ids []string
		if len(args) >= 2 {
			ids = strings.Split(args[1], ",")
		}
		_, _ = app.printFeatureJSON(ctx, http.MethodPost, "probe/unlock", nil, map[string]any{"targets": ids})
		return
	}
	switch args[0] {
	case "ip-quality":
		fs := flag.NewFlagSet("probe ip-quality", flag.ExitOnError)
		ip := fs.String("ip", "", "Target IP (blank = auto-detect public IP)")
		refresh := fs.Bool("refresh", false, "Bypass 24h local cache")
		_ = fs.Parse(args[1:])
		q := map[string]string{"ip": *ip}
		if *refresh {
			q["refresh"] = "true"
		}
		_, _ = app.printFeatureJSON(ctx, http.MethodGet, "diagnostics/ip-quality", q, nil)
	case "external":
		fs := flag.NewFlagSet("probe external", flag.ExitOnError)
		target := fs.String("target", "", "Target IP/host")
		port := fs.Int("port", 443, "Port for TCP probe")
		includeCN := fs.Bool("cn", false, "Use Mainland China / HK community probes (requires --confirm-risk)")
		confirm := fs.Bool("confirm-risk", false, "Acknowledge OPSEC risk for CN probes")
		kind := "ping"
		parseFrom := args[1:]
		if len(parseFrom) > 0 && !strings.HasPrefix(parseFrom[0], "-") {
			kind = parseFrom[0]
			parseFrom = parseFrom[1:]
		}
		_ = fs.Parse(parseFrom)
		_, err := app.printFeatureJSON(ctx, http.MethodPost, "diagnostics/external", nil, map[string]any{
			"target":        *target,
			"type":          kind,
			"port":          *port,
			"include_china": *includeCN,
			"confirm_risk":  *confirm,
		})
		if err != nil {
			os.Exit(2)
		}
	case "cf-speedtest":
		_, _ = app.printFeatureJSON(ctx, http.MethodPost, "diagnostics/cf-speedtest", nil, nil)
	case "speedtest":
		_, _ = app.printFeatureJSON(ctx, http.MethodPost, "probe/speedtest", nil, nil)
	case "iperf3":
		requireArg(args, 2, "umbramux diag iperf3 <server-host> [--port 5201] [--duration 5] [--reverse]")
		fs := flag.NewFlagSet("probe iperf3", flag.ExitOnError)
		port := fs.Int("port", 5201, "iperf3 server port")
		dur := fs.Int("duration", 5, "Duration in seconds (max 30)")
		rev := fs.Bool("reverse", false, "Reverse download mode (-R)")
		_ = fs.Parse(args[2:])
		_, _ = app.printFeatureJSON(ctx, http.MethodPost, "diagnostics/iperf3", nil, map[string]any{
			"host":     args[1],
			"port":     *port,
			"duration": *dur,
			"reverse":  *rev,
		})
	case "nexttrace":
		confirm := len(args) >= 2 && args[1] == "--confirm-risk"
		_, err := app.printFeatureJSON(ctx, http.MethodPost, "diagnostics/nexttrace", nil, map[string]any{"confirm_risk": confirm})
		if err != nil {
			os.Exit(2)
		}
	case "cn-ping":
		confirm := len(args) >= 2 && args[1] == "--confirm-risk"
		_, err := app.printFeatureJSON(ctx, http.MethodPost, "probe/cn-ping", nil, map[string]any{"confirm_risk": confirm})
		if err != nil {
			os.Exit(2)
		}
	default:
		log.Fatalf("unknown probe subcommand %q", args[0])
	}
}

func runWallCheckCmd(dataDir string, args []string) {
	if len(args) < 1 {
		log.Fatal("usage: umbramux diag wall-check <target-ip> [--port 443] [--lang zh-TW|en]")
	}
	if err := execFeaturesSubcmd(dataDir, append([]string{"wall-check"}, args...)); err != nil {
		log.Fatal(err)
	}
}

func runLocalProbeCmd(dataDir string, args []string) {
	if err := execFeaturesSubcmd(dataDir, append([]string{"local-probe"}, args...)); err != nil {
		log.Fatal(err)
	}
}

func runDoctorCmd(app *App, args []string) {
	ctx := context.Background()
	fix := false
	for _, a := range args {
		if a == "--fix" {
			fix = true
		}
	}
	if fix {
		var resp featureDoctorFixResp
		_, err := app.callFeature(ctx, http.MethodPost, "security/doctor/fix", nil, nil, &resp)
		printJSON(resp)
		if err != nil {
			log.Fatal(err)
		}
		if !resp.Report.Healthy {
			os.Exit(2)
		}
		return
	}
	var rep featureDoctorReport
	_, err := app.callFeature(ctx, http.MethodGet, "security/doctor", nil, nil, &rep)
	printJSON(rep)
	if err != nil {
		log.Fatal(err)
	}
	if !rep.Healthy {
		os.Exit(2)
	}
}

func runBBRCmd(app *App, args []string) {
	ctx := context.Background()
	if len(args) > 0 && args[0] == "enable" {
		_, err := app.printFeatureJSON(ctx, http.MethodPost, "security/bbr/enable", nil, nil)
		if err != nil {
			log.Fatal(err)
		}
		return
	}
	_, _ = app.printFeatureJSON(ctx, http.MethodGet, "security/bbr", nil, nil)
}

func runHardenCmd(app *App, args []string) {
	ctx := context.Background()
	if len(args) == 0 {
		log.Fatal("usage: umbramux diag harden <panel-localhost|panel-https|ban-cn>")
	}
	switch args[0] {
	case "panel-localhost":
		var resp struct {
			ListenAddr string `json:"listen_addr"`
		}
		_, err := app.callFeature(ctx, http.MethodPost, "security/harden/panel-localhost", nil, nil, &resp)
		must(err)
		addr := resp.ListenAddr
		if addr == "" {
			addr = app.Cfg.ListenAddr
		}
		fmt.Println("panel locked to 127.0.0.1:", addr)
	case "panel-https":
		var resp struct {
			CertPath string `json:"cert_path"`
		}
		_, err := app.callFeature(ctx, http.MethodPost, "security/harden/panel-https", nil, nil, &resp)
		must(err)
		fmt.Println("panel enabled self-signed HTTPS:", resp.CertPath)
	case "ban-cn":
		_, err := app.printFeatureJSON(ctx, http.MethodPost, "security/harden/ban-cn", nil, nil)
		must(err)
	default:
		log.Fatalf("unknown harden subcommand %q", args[0])
	}
}

func runBackupCmd(app *App, args []string) {
	if len(args) < 2 {
		log.Fatal("usage: umbramux sys backup <export|restore> <archive.tar.gz>")
	}
	switch args[0] {
	case "export":
		n, err := backup.ExportBackup(app.Cfg.DataDir, args[1])
		must(err)
		fmt.Printf("exported %d files to %s\n", n, args[1])
	case "restore":
		n, err := backup.RestoreBackup(args[1], app.Cfg.DataDir)
		must(err)
		fmt.Printf("restored %d files into %s\n", n, app.Cfg.DataDir)
	default:
		log.Fatalf("unknown backup subcommand %q", args[0])
	}
}
