package cli

import (
	"bufio"
	"context"
	"fmt"
	"strings"

	"github.com/umbramux/umbramux/umbramux-core/appstore"
	"github.com/umbramux/umbramux/umbramux-core/docker"
	"github.com/umbramux/umbramux/umbramux-core/model"
)

func (a *App) menuKernelLifecycleAndLegacy(r *bufio.Reader) {
	ctx := context.Background()
	rep := a.Orch.SupplementStatusByDomain(ctx, "proxy")
	fmt.Printf("\n=== Proxy Kernel Manager (Edition: %s | Cache: %d/%d) ===\n", rep.ProxyEdition, rep.TotalCachedCount, rep.TotalModuleCount)
	fmt.Println("  Primary Standard Kernels (5):")
	for _, m := range rep.Modules {
		if m.Edition != "standard" {
			continue
		}
		fmt.Printf("    %-18s cached=%-5t run=%d  %s\n", m.ID, m.Cached, m.RunningCount, m.ResolvedImage)
	}
	fmt.Println("  Level-2 More & Legacy Kernels (8):")
	for _, m := range rep.Modules {
		if m.Edition == "standard" {
			continue
		}
		fmt.Printf("    %-18s cached=%-5t run=%d  %s\n", m.ID, m.Cached, m.RunningCount, m.ResolvedImage)
	}
	fmt.Println("  Actions: [i] Install/Pull  [u] Uninstall Cached Image  [e] Toggle Proxy Edition  [b] Back")
	act := strings.ToLower(prompt(r, "Choice: "))
	switch act {
	case "i":
		modID := prompt(r, "Module ID to install: ")
		if modID == "" {
			return
		}
		res, err := a.Orch.SupplementModules(ctx, docker.SupplementPullRequest{Domain: "proxy", ModuleIDs: []string{modID}})
		if err != nil {
			fmt.Println("Pull failed:", err)
			return
		}
		fmt.Printf("Pulled=%d Failed=%d\n", res.PulledCount, res.FailedCount)
	case "u":
		modID := prompt(r, "Module ID to uninstall cache: ")
		if modID == "" {
			return
		}
		res, err := a.Orch.RemoveSupplementModules(ctx, docker.SupplementRemoveRequest{Domain: "proxy", ModuleIDs: []string{modID}})
		if err != nil {
			fmt.Println("Uninstall failed:", err)
			return
		}
		if res.BlockedCount > 0 && res.RemovedCount == 0 {
			ans := strings.ToLower(prompt(r, "Module is in use by running container(s). Force remove cache? [y/N]: "))
			if ans == "y" {
				res, err = a.Orch.RemoveSupplementModules(ctx, docker.SupplementRemoveRequest{Domain: "proxy", ModuleIDs: []string{modID}, Force: true})
				if err != nil {
					fmt.Println("Force uninstall failed:", err)
					return
				}
			}
		}
		fmt.Printf("Removed=%d Blocked=%d Failed=%d\n", res.RemovedCount, res.BlockedCount, res.FailedCount)
	case "e":
		toFull := a.Cfg.GetProxyEdition() != "full"
		if _, err := a.Orch.SupplementModules(ctx, docker.SupplementPullRequest{Domain: "proxy", UpgradeToFull: toFull, DowngradeToStandard: !toFull}); err != nil {
			fmt.Println("Update edition failed:", err)
			return
		}
		fmt.Printf("Proxy Edition updated -> %s\n", a.Cfg.GetProxyEdition())
	}
}

func (a *App) menuDualModeProxyBuilder(r *bufio.Reader) {
	fmt.Println("\n=== Dual-Mode Proxy Configurator ===")
	fmt.Println("  [1] Mode A: Preset Mode (VVR / VVT / Hysteria 2 / Hy2-Hop / WireGuard / NaiveProxy)")
	fmt.Println("  [2] Mode B: Full Custom Mode (13 Kernel Adapters + Dry-Run Preview)")
	mode := prompt(r, "Select mode [1/2]: ")
	if mode == "1" {
		a.menuQuickProvisionNode(r)
		return
	}
	if mode != "2" {
		return
	}
	cat := a.Recipes.ProxyBuilderCatalogForEdition("full")
	for i, k := range cat {
		fmt.Printf("  %02d. [%-8s] %-16s %s\n", i+1, k.Edition, k.ID, k.Name)
	}
	kID := prompt(r, "Kernel ID (e.g. xray, sing-box, naiveproxy, mihomo): ")
	if kID == "" {
		return
	}
	pID := prompt(r, "Protocol ID (blank for default): ")
	dom := prompt(r, "Domain or Public IP (blank for auto/test): ")
	sni := prompt(r, "SNI Hostname (optional): ")
	portStr := prompt(r, "Port (blank for protocol default): ")
	port := 0
	if portStr != "" {
		_, _ = fmt.Sscanf(portStr, "%d", &port)
	}
	req := model.ProxyBuildRequest{
		Kernel:     kID,
		ProtocolID: pID,
		Domain:     dom,
		Port:       port,
		SNI:        sni,
		Params:     map[string]any{},
	}
	if sni != "" {
		req.Params["sni"] = sni
	}
	prev, err := a.Recipes.PreviewProxyBuild(req)
	if err != nil {
		fmt.Println("Preview failed:", err)
		return
	}
	fmt.Printf("\n--- Dry-Run Preview (%s) ---\n%s\n", prev.ConfigFile, prev.ConfigContent)
	if prev.ShareURI != "" {
		fmt.Println("Share URI:", prev.ShareURI)
	}
	if strings.EqualFold(prompt(r, "Build and deploy this proxy instance now? [y/N]: "), "y") {
		res, err := a.Recipes.BuildProxy(context.Background(), req, true)
		if err != nil {
			fmt.Println("Build failed:", err)
			return
		}
		fmt.Printf("✓ Built %d instance(s), %d node(s)\n", len(res.Instances), len(res.Nodes))
	}
}

func (a *App) menuProxyTLSAndCamouflage(r *bufio.Reader) {
	fmt.Println("\n=== Proxy-Native TLS & Built-in Camouflage (/srv/webroot) ===")
	certs := a.Certs.ListWithStatus()
	fmt.Printf("Shared Certificates (%d):\n", len(certs))
	for _, c := range certs {
		fmt.Printf("  %-28s provider=%-12s days_left=%d\n", c.Domain, c.Provider, c.DaysLeft)
	}
	tpls := a.Ingress.Templates()
	fmt.Printf("\nBuilt-in Camouflage Templates (%d):\n", len(tpls))
	for _, t := range tpls {
		tag := ""
		if t.ID == "aether-1887" {
			tag = " [Demo Only]"
		}
		fmt.Printf("  %-18s %s%s\n", t.ID, t.Name, tag)
	}
	tid := prompt(r, "Apply camouflage template ID to /srv/webroot (blank to return): ")
	if tid == "" {
		return
	}
	path, err := a.Ingress.ApplyTemplate(tid, "")
	if err != nil {
		fmt.Println("Apply failed:", err)
		return
	}
	fmt.Println("✓ Applied camouflage template to:", path)
}

func (a *App) menuAppStoreQuick(r *bufio.Reader) {
	fmt.Println("\n=== App Store Templates & Security Scanner ===")
	for _, t := range appstore.BuiltinTemplates() {
		fmt.Printf("  %-18s %-20s %s\n", t.ID, t.Name, t.Summary)
	}
	prompt(r, "Press Enter to return (CLI: umbramux app store <templates|scan|deploy> --json)")
}
