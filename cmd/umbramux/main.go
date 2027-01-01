package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/umbramux/umbramux/cli"
	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/ingress"
)

func main() {
	var dataDir string
	flag.StringVar(&dataDir, "data-dir", "", "Umbramux data directory (default: /opt/umbramux on Linux, ./data on Windows)")
	flag.Usage = func() {
		fmt.Print(cli.RenderCommandCheatsheet("en"))
	}
	flag.Parse()

	args := flag.Args()
	loader := contract.NewLoader(dataDir)

	if len(args) > 0 {
		switch args[0] {
		case "version", "-v", "--version":
			if len(args) > 1 && args[1] == "--json" {
				printJSON(contract.GetManifest())
				return
			}
			fmt.Print(contract.FormatTable("en"))
			return
		case "verify", "components":
			rep := loader.VerifyAll()
			printJSON(rep)
			if !rep.Healthy {
				os.Exit(2)
			}
			return
		case "help", "-h", "--help":
			fmt.Print(cli.RenderCommandCheatsheet("en"))
			return
		case "rescue", "paths":
			runRescueZeroDep(loader.Layout.RootDir, args[1:])
			return
		case "raw":
			runRawZeroDep(loader.Layout.RootDir, args[1:])
			return
		case "install-pkg":
			runInstallPkg(loader, args[1:])
			return
		case "uninstall-pkg":
			runUninstallPkg(loader, args[1:])
			return
		case "Aether-Poem", "aether-poem":
			fmt.Print(ingress.RenderAetherPoemTerminal())
			return
		}
	}

	compID, binName, subArgs := resolveTarget(args)
	execArgs := buildForwardArgs(dataDir, subArgs)

	binPath, err := loader.ResolveBinary(compID, binName)
	if err != nil {
		if compID == contract.CompUmbramuxUI && binName == contract.BinUI {
			if legacyPath, lErr := loader.ResolveBinary(contract.CompUmbramuxUI, "umbramux-aio"); lErr == nil {
				execChild(legacyPath, buildForwardArgs(dataDir, args))
				return
			}
		}
		if errors.Is(err, contract.ErrComponentNotInstalled) {
			fmt.Fprintf(os.Stderr, "[Umbramux] component %s (%s) is not installed at %s\n", compID, binName, loader.Layout.ComponentDir(compID))
			if compID == contract.CompUmbramuxFeatures {
				fmt.Fprintf(os.Stderr, "Hint: umbramux-features is an optional companion pack (exposure risk scorer / BBR / diagnostics) and does not affect umbramux-core.\n")
			} else {
				fmt.Fprintf(os.Stderr, "Hint: run 'umbramux verify' to check package integrity, or re-run install.sh to install %s.\n", compID)
			}
			os.Exit(1)
		}
		fmt.Fprintf(os.Stderr, "[Umbramux] failed to resolve component %s: %v\n", compID, err)
		os.Exit(1)
	}
	execChild(binPath, execArgs)
}

func resolveTarget(args []string) (compID, binName string, forward []string) {
	if len(args) == 0 {
		return contract.CompUmbramuxUI, contract.BinUI, nil
	}
	switch args[0] {
	case "serve":
		return contract.CompUmbramuxCore, contract.BinCore, args
	case "core":
		return contract.CompUmbramuxCore, contract.BinCore, args[1:]
	case "portd":
		return contract.CompUmbramuxCore, contract.BinPortd, args[1:]
	case "features":
		return contract.CompUmbramuxFeatures, contract.BinFeatures, args[1:]
	case "ui":
		return contract.CompUmbramuxUI, contract.BinUI, args[1:]
	default:
		return contract.CompUmbramuxUI, contract.BinUI, args
	}
}

func buildForwardArgs(dataDir string, subArgs []string) []string {
	out := make([]string, 0, len(subArgs)+2)
	if strings.TrimSpace(dataDir) != "" {
		out = append(out, "--data-dir", dataDir)
	}
	out = append(out, subArgs...)
	return out
}

func runRescueZeroDep(dataDir string, args []string) {
	asJSON := false
	for _, a := range args {
		if a == "--json" {
			asJSON = true
		}
	}
	if asJSON {
		printJSON(cli.ScanDiskLayout(dataDir))
		return
	}
	fmt.Print(cli.RenderRescueGuide(dataDir, "en"))
}

func runRawZeroDep(dataDir string, args []string) {
	if len(args) == 0 || args[0] == "paths" {
		runRescueZeroDep(dataDir, args)
		return
	}
	switch args[0] {
	case "edit":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "usage: umbramux raw edit <config|state|port|hopping|stack-id> [filename]")
			os.Exit(1)
		}
		rel := ""
		if len(args) >= 3 {
			rel = args[2]
		}
		absPath, _, hint, err := cli.ResolveRawTargetFile(dataDir, args[1], rel)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		if bak, bErr := cli.BackupFileBeforeEdit(absPath); bErr == nil && bak != "" {
			fmt.Println("Safety backup created:", bak)
		}
		if err := cli.OpenInEditor(absPath); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Validate & restart command:")
		fmt.Println(" ", hint)
	case "rescue":
		runRescueZeroDep(dataDir, args[1:])
	case "cheatsheet", "help":
		fmt.Print(cli.RenderCommandCheatsheet("en"))
	case "docker", "compose":
		if len(args) < 3 {
			fmt.Fprintln(os.Stderr, "usage: umbramux raw docker <stack-id> <compose-args...>")
			os.Exit(1)
		}
		if err := cli.RunRawCompose(dataDir, args[1], args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
	case "reset-config":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "usage: umbramux raw reset-config <config|state>")
			os.Exit(1)
		}
		dst, err := cli.ResetCorruptedFile(dataDir, args[1])
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Quarantined corrupted file to:", dst)
	default:
		fmt.Fprintf(os.Stderr, "unknown raw subcommand %q (use paths, rescue, edit, docker, compose, reset-config, cheatsheet)\n", args[0])
		os.Exit(1)
	}
}

func runInstallPkg(loader *contract.Loader, args []string) {
	if len(args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: umbramux [--data-dir DIR] install-pkg <umbramux-ui|umbramux-core|umbramux-features> <src-dir>")
		os.Exit(1)
	}
	compID := strings.TrimSpace(args[0])
	srcDir := strings.TrimSpace(args[1])

	var meta contract.ComponentManifest
	switch compID {
	case contract.CompUmbramuxUI:
		meta = contract.ComponentManifest{
			ID:          contract.CompUmbramuxUI,
			Kind:        contract.KindUIProduct,
			Entrypoints: []string{contract.BinUI, "assets/index.html"},
		}
	case contract.CompUmbramuxCore:
		meta = contract.ComponentManifest{
			ID:          contract.CompUmbramuxCore,
			Kind:        contract.KindCoreService,
			Entrypoints: []string{contract.BinCore, contract.BinPortd},
		}
	case contract.CompUmbramuxFeatures:
		meta = contract.ComponentManifest{
			ID:          contract.CompUmbramuxFeatures,
			Kind:        contract.KindFeaturePack,
			Entrypoints: []string{contract.BinFeatures},
		}
	default:
		fmt.Fprintf(os.Stderr, "[Umbramux] unknown component ID %q (expected umbramux-ui, umbramux-core, or umbramux-features)\n", compID)
		os.Exit(1)
	}

	cm, err := loader.InstallPackage(compID, srcDir, meta)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[Umbramux] install-pkg %s failed: %v\n", compID, err)
		os.Exit(1)
	}
	printJSON(cm)
}

func runUninstallPkg(loader *contract.Loader, args []string) {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "usage: umbramux [--data-dir DIR] uninstall-pkg <umbramux-ui|umbramux-core|umbramux-features>")
		os.Exit(1)
	}
	compID := strings.TrimSpace(args[0])
	if err := loader.UninstallPackage(compID); err != nil {
		fmt.Fprintf(os.Stderr, "[Umbramux] uninstall-pkg %s failed: %v\n", compID, err)
		os.Exit(1)
	}
	fmt.Println("uninstalled component:", compID)
}

func printJSON(v any) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}
