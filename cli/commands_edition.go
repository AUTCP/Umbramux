package cli

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/umbramux/umbramux/umbramux-core/appstore"
	"github.com/umbramux/umbramux/umbramux-core/docker"
	"github.com/umbramux/umbramux/umbramux-core/model"
)

func runKernelCmd(app *App, args []string) {
	jsonMode := hasJSONFlag(args)
	clean := stripJSONFlag(args)
	if len(clean) == 0 || clean[0] == "ls" || clean[0] == "list" {
		domain := ""
		if len(clean) > 1 {
			fs := flag.NewFlagSet("kernel ls", flag.ContinueOnError)
			dom := fs.String("domain", "", "Filter by proxy or runtime")
			_ = fs.Parse(clean[1:])
			domain = *dom
		}
		rep := app.Orch.SupplementStatusByDomain(context.Background(), domain)
		if jsonMode {
			emitJSONOK(rep)
			return
		}
		fmt.Printf("Proxy Edition: %s | Runtime Edition: %s | Cached: %d/%d\n",
			rep.ProxyEdition, rep.RuntimeEdition, rep.TotalCachedCount, rep.TotalModuleCount)
		for _, m := range rep.Modules {
			st := "missing"
			if m.Cached {
				st = "cached"
				if m.CachedSize != "" {
					st += " (" + m.CachedSize + ")"
				}
			}
			fmt.Printf("  [%-7s|%-8s] %-18s %-18s run=%d\n", m.Domain, m.Edition, m.ID, st, m.RunningCount)
		}
		return
	}

	sub := clean[0]
	switch sub {
	case "install", "pull":
		fs := flag.NewFlagSet("kernel install", flag.ContinueOnError)
		dom := fs.String("domain", "", "Domain: proxy or runtime")
		upgrade := fs.Bool("upgrade-full", false, "Unlock Full edition for domain")
		if err := fs.Parse(clean[1:]); err != nil {
			if jsonMode {
				emitJSONErr(1, "INVALID_ARGS", err.Error(), nil)
			}
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		mods := fs.Args()
		if len(mods) == 0 && !*upgrade {
			msg := "usage: umbramux kernel install <module-id> [--domain proxy|runtime] [--json]"
			if jsonMode {
				emitJSONErr(1, "MISSING_ARG", msg, nil)
			}
			fmt.Fprintln(os.Stderr, msg)
			os.Exit(1)
		}
		rep, err := app.Orch.SupplementModules(context.Background(), docker.SupplementPullRequest{
			Domain:        *dom,
			ModuleIDs:     mods,
			UpgradeToFull: *upgrade,
		})
		if err != nil {
			if jsonMode {
				emitJSONErr(2, "PULL_FAILED", err.Error(), nil)
			}
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		if jsonMode {
			if rep.FailedCount > 0 && rep.PulledCount == 0 {
				emitJSONErr(2, "PULL_FAILED", "one or more kernel images failed to pull", rep)
			}
			emitJSONOK(rep)
			return
		}
		printJSON(rep)
		if rep.FailedCount > 0 && rep.PulledCount == 0 {
			os.Exit(2)
		}

	case "uninstall", "rm", "remove":
		fs := flag.NewFlagSet("kernel uninstall", flag.ContinueOnError)
		dom := fs.String("domain", "", "Domain: proxy or runtime")
		force := fs.Bool("force", false, "Force remove cached images used by running instances")
		if err := fs.Parse(clean[1:]); err != nil {
			if jsonMode {
				emitJSONErr(1, "INVALID_ARGS", err.Error(), nil)
			}
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		mods := fs.Args()
		if len(mods) == 0 {
			msg := "usage: umbramux kernel uninstall <module-id> [--force] [--json]"
			if jsonMode {
				emitJSONErr(1, "MISSING_ARG", msg, nil)
			}
			fmt.Fprintln(os.Stderr, msg)
			os.Exit(1)
		}
		rep, err := app.Orch.RemoveSupplementModules(context.Background(), docker.SupplementRemoveRequest{
			Domain:    *dom,
			ModuleIDs: mods,
			Force:     *force,
		})
		if err != nil {
			if jsonMode {
				emitJSONErr(2, "REMOVE_FAILED", err.Error(), nil)
			}
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		if jsonMode {
			if rep.RemovedCount == 0 && rep.BlockedCount > 0 {
				emitJSONErr(2, "MODULE_IN_USE", "stop running instances or re-run with --force", rep)
			}
			if rep.FailedCount > 0 && rep.RemovedCount == 0 {
				emitJSONErr(2, "REMOVE_FAILED", "failed to remove cached image", rep)
			}
			emitJSONOK(rep)
			return
		}
		printJSON(rep)
		if rep.RemovedCount == 0 && (rep.BlockedCount > 0 || rep.FailedCount > 0) {
			os.Exit(2)
		}

	default:
		msg := "usage: umbramux kernel <ls|install|uninstall> [module-id] [--force] [--json]"
		if jsonMode {
			emitJSONErr(1, "UNKNOWN_SUBCOMMAND", msg, nil)
		}
		fmt.Fprintln(os.Stderr, msg)
		os.Exit(1)
	}
}

func runProxyCmd(app *App, args []string) {
	jsonMode := hasJSONFlag(args)
	clean := stripJSONFlag(args)
	if len(clean) == 0 || clean[0] == "kernels" || clean[0] == "ls" {
		ed := app.Cfg.GetProxyEdition()
		if len(clean) > 1 {
			fs := flag.NewFlagSet("proxy kernels", flag.ContinueOnError)
			edFlag := fs.String("edition", ed, "Catalog edition: standard or full")
			_ = fs.Parse(clean[1:])
			ed = *edFlag
		}
		cat := app.Recipes.ProxyBuilderCatalogForEdition(ed)
		if jsonMode {
			emitJSONOK(cat)
			return
		}
		fmt.Printf("Proxy Kernel Adapters (%s, %d total):\n", ed, len(cat))
		for _, k := range cat {
			fmt.Printf("  [%-8s] %-18s %s (%d protocols)\n", k.Edition, k.ID, k.Name, len(k.Protocols))
		}
		return
	}

	switch clean[0] {
	case "preview":
		fs := flag.NewFlagSet("proxy preview", flag.ContinueOnError)
		kernel := fs.String("kernel", "", "Proxy kernel ID (e.g. xray, sing-box, naiveproxy)")
		proto := fs.String("protocol", "", "Protocol ID")
		domain := fs.String("domain", "198.51.100.10", "Server domain or test IP")
		port := fs.Int("port", 0, "External port (0 = protocol default)")
		sni := fs.String("sni", "", "TLS/REALITY SNI")
		network := fs.String("network", "", "Transport network")
		if err := fs.Parse(clean[1:]); err != nil {
			if jsonMode {
				emitJSONErr(1, "INVALID_ARGS", err.Error(), nil)
			}
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if strings.TrimSpace(*kernel) == "" {
			msg := "usage: umbramux proxy preview --kernel <id> [--protocol <id>] [--domain <host>] [--port <n>] [--sni <s>] [--json]"
			if jsonMode {
				emitJSONErr(1, "MISSING_ARG", msg, nil)
			}
			fmt.Fprintln(os.Stderr, msg)
			os.Exit(1)
		}
		req := model.ProxyBuildRequest{
			Kernel:     strings.TrimSpace(*kernel),
			ProtocolID: strings.TrimSpace(*proto),
			Domain:     strings.TrimSpace(*domain),
			Port:       *port,
			SNI:        strings.TrimSpace(*sni),
			Network:    strings.TrimSpace(*network),
			Params:     map[string]any{},
		}
		if req.SNI != "" {
			req.Params["sni"] = req.SNI
		}
		if req.Network != "" {
			req.Params["network"] = req.Network
		}
		prev, err := app.Recipes.PreviewProxyBuild(req)
		if err != nil {
			if jsonMode {
				emitJSONErr(2, "PREVIEW_FAILED", err.Error(), nil)
			}
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		if jsonMode {
			emitJSONOK(prev)
			return
		}
		fmt.Printf("=== %s (%s) ===\n%s\n", prev.ConfigFile, prev.Kernel, prev.ConfigContent)
		if prev.ShareURI != "" {
			fmt.Printf("Share URI: %s\n", prev.ShareURI)
		}

	default:
		msg := "usage: umbramux proxy <kernels|preview> [flags] [--json]"
		if jsonMode {
			emitJSONErr(1, "UNKNOWN_SUBCOMMAND", msg, nil)
		}
		fmt.Fprintln(os.Stderr, msg)
		os.Exit(1)
	}
}

func runAppStoreCmd(app *App, args []string) {
	jsonMode := hasJSONFlag(args)
	clean := stripJSONFlag(args)
	if len(clean) == 0 || clean[0] == "templates" || clean[0] == "ls" || clean[0] == "list" {
		tpls := appstore.BuiltinTemplates()
		if jsonMode {
			emitJSONOK(tpls)
			return
		}
		for _, t := range tpls {
			fmt.Printf("  %-18s %-20s %s\n", t.ID, t.Name, t.Summary)
		}
		return
	}
	switch clean[0] {
	case "scan":
		scanArgs := append([]string(nil), clean[1:]...)
		if jsonMode {
			scanArgs = append(scanArgs, "--json")
		}
		runComposeScanCmd(scanArgs)
	case "deploy":
		if len(clean) < 2 {
			msg := "usage: umbramux app store deploy <compose-file.yml> [name] [--json]"
			if jsonMode {
				emitJSONErr(1, "MISSING_ARG", msg, nil)
			}
			fmt.Fprintln(os.Stderr, msg)
			os.Exit(1)
		}
		raw, err := os.ReadFile(clean[1])
		if err != nil {
			if jsonMode {
				emitJSONErr(2, "READ_FAILED", err.Error(), nil)
			}
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		name := filepath.Base(filepath.Dir(clean[1]))
		if len(clean) >= 3 && strings.TrimSpace(clean[2]) != "" {
			name = strings.TrimSpace(clean[2])
		}
		mf, rep := appstore.ParseComposeAppManifest(string(raw), name, "cli-store", "")
		if !rep.Valid || rep.HasCritical {
			if jsonMode {
				emitJSONErr(2, "COMPOSE_SCAN_BLOCKED", "fix critical security findings before deploying", map[string]any{"manifest": mf, "report": rep})
			}
			fmt.Fprintln(os.Stderr, "blocked by compose security scanner")
			os.Exit(2)
		}
		inst, err := app.Orch.CreateCustomCompose(docker.CustomComposeRequest{
			Name:        name,
			ComposeYAML: string(raw),
		})
		if err != nil {
			if jsonMode {
				emitJSONErr(2, "DEPLOY_FAILED", err.Error(), nil)
			}
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		if jsonMode {
			emitJSONOK(map[string]any{"instance": inst, "manifest": mf, "report": rep})
			return
		}
		printJSON(inst)
	default:
		msg := "usage: umbramux app store <templates|scan|deploy> [args] [--json]"
		if jsonMode {
			emitJSONErr(1, "UNKNOWN_SUBCOMMAND", msg, nil)
		}
		fmt.Fprintln(os.Stderr, msg)
		os.Exit(1)
	}
}
