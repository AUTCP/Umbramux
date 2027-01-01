package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/appstore"
	"github.com/umbramux/umbramux/umbramux-core/ingress"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/spec"
)

func ExecuteZeroDep(dataDir string, args []string) bool {
	if len(args) == 0 {
		return false
	}
	switch args[0] {
	case "version", "-v", "--version":
		if hasJSONFlag(args[1:]) {
			emitJSONOK(contract.GetManifest())
			return true
		}
		lang := "zh-TW"
		if len(args) > 1 && strings.EqualFold(args[1], "--en") {
			lang = "en"
		}
		fmt.Print(contract.FormatTable(lang))
		return true
	case "verify", "components":
		rep := contract.VerifyAll(contract.NewLayout(dataDir))
		printJSON(rep)
		if !rep.Healthy {
			os.Exit(2)
		}
		return true
	case "help", "-h", "--help":
		lang := detectZeroDepLang(dataDir)
		for _, a := range args[1:] {
			if strings.EqualFold(a, "--en") {
				lang = "en"
			} else if strings.EqualFold(a, "--zh") {
				lang = "zh-TW"
			}
		}
		fmt.Print(RenderCommandCheatsheet(lang))
		return true
	case "rescue", "paths":
		runRescueCmd(dataDir, args[1:])
		return true
	case "raw":
		runRawCmd(dataDir, args[1:])
		return true
	case "wall-check":
		runWallCheckCmd(dataDir, args[1:])
		return true
	case "local-probe":
		runLocalProbeCmd(dataDir, args[1:])
		return true
	case "Aether-Poem", "aether-poem":
		fmt.Print(ingress.RenderAetherPoemTerminal())
		return true
	case "ai":
		cleanAI := stripJSONFlag(args[1:])
		if len(cleanAI) > 0 && cleanAI[0] == "guide" {
			if hasJSONFlag(args[1:]) {
				emitJSONOK(map[string]any{"guide": spec.AIGuideText})
			} else {
				fmt.Print(spec.AIGuideText)
			}
			return true
		}
	case "diag":
		if len(args) > 1 && args[1] == "wall-check" {
			runWallCheckCmd(dataDir, args[2:])
			return true
		}
		if len(args) > 1 && args[1] == "local-probe" {
			runLocalProbeCmd(dataDir, args[2:])
			return true
		}
	case "app":
		if len(args) > 1 && args[1] == "store" {
			cleanStore := stripJSONFlag(args[2:])
			if len(cleanStore) == 0 || cleanStore[0] == "templates" || cleanStore[0] == "ls" || cleanStore[0] == "list" {
				if hasJSONFlag(args[2:]) {
					emitJSONOK(appstore.BuiltinTemplates())
				} else {
					printJSON(appstore.BuiltinTemplates())
				}
				return true
			}
			if cleanStore[0] == "scan" {
				scanArgs := append([]string(nil), cleanStore[1:]...)
				if hasJSONFlag(args[2:]) {
					scanArgs = append(scanArgs, "--json")
				}
				runComposeScanCmd(scanArgs)
				return true
			}
		}
		if len(args) > 1 && args[1] == "templates" {
			if hasJSONFlag(args[2:]) {
				emitJSONOK(appstore.BuiltinTemplates())
			} else {
				printJSON(appstore.BuiltinTemplates())
			}
			return true
		}
		if len(args) > 1 && args[1] == "scan" {
			runComposeScanCmd(args[2:])
			return true
		}
	}
	return false
}

func runComposeScanCmd(args []string) {
	jsonMode := hasJSONFlag(args)
	clean := stripJSONFlag(args)
	if len(clean) < 1 || strings.TrimSpace(clean[0]) == "" {
		msg := "usage: umbramux app scan <docker-compose.yml> [--json]"
		if jsonMode {
			emitJSONErr(1, "MISSING_ARG", msg, nil)
		}
		log.Fatal(msg)
	}
	raw, err := os.ReadFile(clean[0])
	if err != nil {
		if jsonMode {
			emitJSONErr(2, "READ_FAILED", err.Error(), nil)
		}
		must(err)
	}
	mf, rep := appstore.ParseComposeAppManifest(string(raw), filepath.Base(filepath.Dir(clean[0])), "local-file", "")
	mf.ComposeYAML = ""
	payload := map[string]any{
		"file":     clean[0],
		"manifest": mf,
		"report":   rep,
	}
	if jsonMode {
		if !rep.Valid || rep.HasCritical {
			emitJSONErr(2, "COMPOSE_SCAN_BLOCKED", "resolve critical security findings before deploying", payload)
		}
		emitJSONOK(payload)
		return
	}
	printJSON(payload)
	if !rep.Valid || rep.HasCritical {
		os.Exit(2)
	}
}

func DispatchCommand(app *App, args []string, serveFn func([]string)) {
	if len(args) == 0 || args[0] == "menu" {
		app.RunMenu()
		return
	}
	switch args[0] {

	case "app":
		if len(args) > 1 && args[1] == "store" {
			runAppStoreCmd(app, args[2:])
			return
		}
		runAppCmd(app, args[1:])
	case "kernel":
		runKernelCmd(app, args[1:])
	case "proxy":
		runProxyCmd(app, args[1:])
	case "port":
		runPortCmd(app, args[1:])
	case "node":
		runNodeCmd(app, args[1:])
	case "site", "webstack":
		runWebStackCmd(app, args[1:])
	case "cert":
		runCertCmd(app, args[1:])
	case "diag":
		runDiagCmd(app, args[1:])
	case "sys":
		runSysCmd(app, args[1:], serveFn)

	case "info":
		fmt.Print(app.RenderCompactLoginCard("", ""))
	case "dev-status", "devstatus":
		printDevStatusTerminal(app.Cfg.GetCLILanguage())
	case "announcement", "announcements":
		runNoticesCmd(app, append([]string{"announcement"}, args[1:]...))
	case "notices", "notice":
		runNoticesCmd(app, args[1:])
	case "status":
		st := app.Monitor.Collect(context.Background())
		if hasJSONFlag(args[1:]) {
			emitJSONOK(st)
			return
		}
		printJSON(st)
	case "doctor":
		runDoctorCmd(app, args[1:])
	case "qr":
		runExportCmd(app, append([]string{"qr"}, args[1:]...))

	case "serve":
		if serveFn != nil {
			serveFn(args[1:])
		} else {
			fmt.Fprintln(os.Stderr, "hint: run `umbramux serve` or `umbramux-core serve` to start the core daemon")
			os.Exit(1)
		}
	case "wizard":
		fs := flag.NewFlagSet("wizard", flag.ExitOnError)
		lang := fs.String("lang", "", "Preselect interface language (en or zh-TW)")
		_ = fs.Parse(args[1:])
		app.RunWizardWithLang(nil, *lang)
	case "bbr":
		runBBRCmd(app, args[1:])
	case "score":
		q := map[string]string{}
		if len(args) > 1 && args[1] == "--offline" {
			q["offline"] = "true"
		}
		_, _ = app.printFeatureJSON(context.Background(), "GET", "security/rprx-score", q, nil)
	case "sni-probe":
		requireArg(args, 2, "umbramux diag sni <domain>")
		_, _ = app.printFeatureJSON(context.Background(), "GET", "security/probe-sni", map[string]string{"domain": args[1]}, nil)
	case "probe":
		runProbeCmd(app, args[1:])
	case "harden":
		runHardenCmd(app, args[1:])
	case "backup":
		runBackupCmd(app, args[1:])
	case "modules":
		var cat model.Category
		if len(args) > 1 {
			cat = model.Category(args[1])
		}
		printJSON(app.Reg.List(cat))
	case "stack":
		runStackCmd(app, args[1:])
	case "docker":
		runDockerCmd(app, args[1:])
	case "recipe", "template":
		runRecipeCmd(app, args[1:])
	case "escape":
		runEscapeCmd(app, args[1:])
	case "legacy":
		runLegacyCmd(app, args[1:])
	case "sni":
		runSNICmd(app, args[1:])
	case "webroot":
		runWebrootCmd(app, args[1:])
	case "runtime":
		runRuntimeCmd(app, args[1:])
	case "export":
		runExportCmd(app, args[1:])
	case "setting":
		runSettingCmd(app, args[1:])
	case "config", "spec":
		runConfigSpecCmd(app, args[1:])
	case "ai":
		runAICmd(app, args[1:])
	case "token":
		runTokenCmd(app, args[1:])
	case "fleet":
		runFleetCmd(app, args[1:])
	case "mcp":
		runMCPCmd(app, args[1:])
	case "console":
		runConsoleTierCmd(app, args[1:])
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n", args[0])
		fmt.Print(RenderCommandCheatsheet("zh-TW"))
		os.Exit(1)
	}
}

func detectZeroDepLang(dataDir string) string {
	dir := strings.TrimSpace(dataDir)
	if dir == "" {
		dir = contract.NewLayout("").RootDir
	}
	raw, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if err != nil {
		return "zh-TW"
	}
	var snippet struct {
		Language    string `json:"language"`
		CLILanguage string `json:"cli_language"`
	}
	if json.Unmarshal(raw, &snippet) == nil {
		eff := strings.TrimSpace(snippet.CLILanguage)
		if eff == "" {
			eff = strings.TrimSpace(snippet.Language)
		}
		if strings.EqualFold(eff, "en") || strings.EqualFold(eff, "en-us") {
			return "en"
		}
	}
	return "zh-TW"
}

func runRescueCmd(dataDir string, args []string) {
	lang := detectZeroDepLang(dataDir)
	asJSON := false
	for _, a := range args {
		if a == "--json" {
			asJSON = true
		}
		if strings.EqualFold(a, "--en") {
			lang = "en"
		} else if strings.EqualFold(a, "--zh") {
			lang = "zh-TW"
		}
	}
	if asJSON {
		printJSON(ScanDiskLayout(dataDir))
		return
	}
	fmt.Print(RenderRescueGuide(dataDir, lang))
}

func runRawCmd(dataDir string, args []string) {
	if len(args) == 0 || args[0] == "paths" || args[0] == "rescue" {
		runRescueCmd(dataDir, args[minInt(1, len(args)):])
		return
	}
	switch args[0] {
	case "cheatsheet", "help":
		lang := detectZeroDepLang(dataDir)
		if len(args) > 1 && strings.EqualFold(args[1], "--en") {
			lang = "en"
		} else if len(args) > 1 && strings.EqualFold(args[1], "--zh") {
			lang = "zh-TW"
		}
		fmt.Print(RenderCommandCheatsheet(lang))
	case "edit":
		requireArg(args, 2, "umbramux raw edit <config|state|port|hopping|stack-id> [filename]")
		rel := ""
		if len(args) >= 3 {
			rel = args[2]
		}
		absPath, _, hint, err := ResolveRawTargetFile(dataDir, args[1], rel)
		must(err)
		if bak, bErr := BackupFileBeforeEdit(absPath); bErr == nil && bak != "" {
			fmt.Println("Backup saved:", bak)
		}
		if err := OpenInEditor(absPath); err != nil {
			fmt.Fprintln(os.Stderr, "WARN:", err)
		}
		fmt.Printf("\nEdited: %s\nNext manual validate/restart command:\n  %s\n", absPath, hint)
	case "docker", "compose":
		requireArg(args, 3, "umbramux raw docker <stack-id> <docker-compose-args...>")
		must(RunRawCompose(dataDir, args[1], args[2:]))
	case "reset-config":
		requireArg(args, 2, "umbramux raw reset-config <config|state>")
		dst, err := ResetCorruptedFile(dataDir, args[1])
		must(err)
		fmt.Printf("Quarantined corrupted file to: %s\nRestart daemon or reopen 'um-ui' to regenerate clean defaults.\n", dst)
	default:
		log.Fatalf("unknown raw subcommand %q (use paths|edit|docker|reset-config|cheatsheet)", args[0])
	}
}

func runAppCmd(app *App, args []string) {
	if len(args) == 0 || args[0] == "ls" || args[0] == "list" {
		runStackCmd(app, []string{"list"})
		return
	}
	switch args[0] {
	case "add", "start", "stop", "restart", "reload", "validate", "pin", "rm", "logs":
		runStackCmd(app, args)
	case "containers", "targets", "add-image", "add-compose", "sandbox", "sandboxes", "shell", "sh", "images", "pull", "rmi", "prune", "networks", "volumes", "df", "exec":
		runDockerCmd(app, args)
	case "build", "cron-list", "cron-add", "cron-run", "cron-rm":
		runRuntimeCmd(app, args)
	case "templates":
		if hasJSONFlag(args[1:]) {
			emitJSONOK(appstore.BuiltinTemplates())
		} else {
			printJSON(appstore.BuiltinTemplates())
		}
	case "scan":
		runComposeScanCmd(args[1:])
	case "files", "env", "unlock", "lock", "snapshot", "snapshots", "rollback", "reset":
		runEscapeCmd(app, args)
	default:
		log.Fatalf("unknown app subcommand %q (run 'umbramux help' for streamlined commands)", args[0])
	}
}

func runNodeCmd(app *App, args []string) {
	if len(args) == 0 || args[0] == "list" || args[0] == "ls" {
		printJSON(app.Store.ListNodes())
		return
	}
	switch args[0] {
	case "blueprints", "templates":
		runRecipeCmd(app, append([]string{"list"}, args[1:]...))
	case "kernels", "build":
		runRecipeCmd(app, args)
	case "deploy":
		runRecipeCmd(app, args)
	case "rm", "del":
		requireArg(args, 2, "umbramux node rm <node-id>")
		must(app.Store.DeleteNode(args[1]))
		fmt.Println("deleted node:", args[1])
	case "links", "qr", "sub":
		runExportCmd(app, args)
	case "analyze", "convert", "import", "import-db":
		runLegacyCmd(app, args)
	default:
		log.Fatalf("unknown node subcommand %q (use list|templates|blueprints|kernels|build|deploy|rm|links|qr|sub|analyze|convert|import|import-db)", args[0])
	}
}

func runDiagCmd(app *App, args []string) {
	if len(args) == 0 || args[0] == "score" {
		q := map[string]string{}
		if len(args) > 1 && args[1] == "--offline" {
			q["offline"] = "true"
		}
		_, _ = app.printFeatureJSON(context.Background(), "GET", "security/rprx-score", q, nil)
		return
	}
	switch args[0] {
	case "harden":
		runHardenCmd(app, args[1:])
	case "sni":
		requireArg(args, 2, "umbramux diag sni <domain>")
		_, _ = app.printFeatureJSON(context.Background(), "GET", "security/probe-sni", map[string]string{"domain": args[1]}, nil)
	case "bbr":
		runBBRCmd(app, args[1:])
	case "ip":
		runProbeCmd(app, append([]string{"ip-quality"}, args[1:]...))
	case "ip-quality", "unlock", "external", "cf-speedtest", "speedtest", "iperf3", "nexttrace", "cn-ping":
		runProbeCmd(app, args)
	default:
		log.Fatalf("unknown diag subcommand %q (use score|harden|sni|bbr|ip|unlock|external|cf-speedtest|speedtest|iperf3|nexttrace|cn-ping|wall-check|local-probe)", args[0])
	}
}

func runSysCmd(app *App, args []string, serveFn func([]string)) {
	if len(args) == 0 || args[0] == "status" {
		printJSON(app.Monitor.Collect(context.Background()))
		return
	}
	switch args[0] {
	case "version":
		if len(args) > 1 && args[1] == "--json" {
			printJSON(contract.GetManifest())
			return
		}
		fmt.Print(contract.FormatTable(app.Cfg.GetCLILanguage()))
	case "verify", "components":
		rep := contract.VerifyAll(contract.NewLayout(app.Cfg.DataDir))
		printJSON(rep)
		if !rep.Healthy {
			os.Exit(2)
		}
	case "doctor":
		runDoctorCmd(app, args[1:])
	case "modules":
		var cat model.Category
		if len(args) > 1 {
			cat = model.Category(args[1])
		}
		printJSON(app.Reg.List(cat))
	case "setting":
		runSettingCmd(app, args[1:])
	case "lang":
		runSettingCmd(app, args)
	case "backup":
		runBackupCmd(app, args[1:])
	case "wizard":
		fs := flag.NewFlagSet("sys wizard", flag.ExitOnError)
		lang := fs.String("lang", "", "Preselect interface language (en or zh-TW)")
		_ = fs.Parse(args[1:])
		app.RunWizardWithLang(nil, *lang)
	case "serve":
		if serveFn != nil {
			serveFn(args[1:])
		} else {
			fmt.Fprintln(os.Stderr, "hint: run `umbramux serve` or `umbramux-core serve` to start the core daemon")
			os.Exit(1)
		}
	default:
		log.Fatalf("unknown sys subcommand %q (use status|version|verify|doctor|modules|setting|lang|backup|wizard|serve)", args[0])
	}
}

type kvFlagMap map[string]string

func (m *kvFlagMap) String() string { return fmt.Sprintf("%v", map[string]string(*m)) }
func (m *kvFlagMap) Set(v string) error {
	k, val, ok := strings.Cut(v, "=")
	if !ok || strings.TrimSpace(k) == "" {
		return fmt.Errorf("expected KEY=VAL, got %q", v)
	}
	if *m == nil {
		*m = kvFlagMap{}
	}
	(*m)[strings.TrimSpace(k)] = val
	return nil
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func requireArg(args []string, min int, usage string) {
	if len(args) < min {
		log.Fatalf("usage: %s", usage)
	}
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func printJSON(v any) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}
