package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"

	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/docker"
	"github.com/umbramux/umbramux/umbramux-core/exporter"
	"github.com/umbramux/umbramux/umbramux-core/legacy"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/netutil"
	"github.com/umbramux/umbramux/umbramux-core/qrcode"
	"github.com/umbramux/umbramux/umbramux-core/recipes"
)

func (a *App) menuBrowseAndInstall(r *bufio.Reader) {
	fmt.Printf("%s: %s (%s)\n",
		"Active edition", a.Cfg.Edition,
		"enter 'all' for full catalog, blank for current edition")
	scope := prompt(r, "Scope (blank=current edition / all=full catalog): ")
	ed := a.Cfg.Edition
	if strings.EqualFold(scope, "all") {
		ed = "full"
	}
	specs := a.Reg.ListByEdition("", ed)
	for _, s := range specs {
		fmt.Printf("  [%-7s|%-8s|~%4dMB] %-18s %s:%s\n", s.Category, s.Edition, s.ApproxSizeMB, s.ID, s.DefaultImage, s.DefaultTag)
	}
	modID := prompt(r, "\nModule ID to instantiate (blank to return): ")
	if modID == "" {
		return
	}
	name := prompt(r, "Instance name (blank to auto-generate): ")
	tag := prompt(r, "Pinned version tag (blank for recommended stable): ")
	inst, err := a.Orch.CreateInstance(docker.CreateInstanceRequest{
		Name:      name,
		ModuleID:  modID,
		PinnedTag: tag,
	})
	if err != nil {
		fmt.Println("Create failed: ", err)
		return
	}
	fmt.Printf("✓ Created slot %s (%s:%s)\n", inst.ID, inst.Image, inst.PinnedTag)
	if strings.EqualFold(prompt(r, "Start this Docker container now? [y/N]: "), "y") {
		out, err := a.Orch.Start(context.Background(), inst.ID)
		a.printCmdResult(out, err)
	}
}

func (a *App) menuKernelVersions(r *bufio.Reader) {
	modID := prompt(r, "Module ID to inspect versions (default xray; e.g. sing-box / hysteria2 / naiveproxy / wireguard / openvpn / xray-prepqc): ")
	if modID == "" {
		modID = "xray"
	}
	spec, ok := a.Reg.Get(modID)
	if !ok {
		fmt.Println("Unknown module: ", modID)
		return
	}
	fmt.Printf("%s: %s (%s) | %s: %s\n",
		"Module", spec.Name, spec.DefaultImage,
		"Default pinned tag", spec.DefaultTag)
	tags, _ := a.Reg.FetchUpstreamTags(context.Background(), modID)
	for i, t := range tags {
		note := spec.VersionNotes[t]
		if note != "" {
			note = " — " + note
		}
		fmt.Printf("  %02d. %s%s\n", i+1, t, note)
	}
	instID := prompt(r, "\nExisting instance ID to re-pin (blank to return): ")
	if instID == "" {
		return
	}
	newTag := prompt(r, "Target tag to pin (e.g. 26.3.27 or latest): ")
	if newTag == "" {
		return
	}
	inst, err := a.Orch.PinTag(instID, newTag)
	if err != nil {
		fmt.Println("Pin failed: ", err)
		return
	}
	fmt.Printf("✓ Pinned %s -> %s:%s (restart via [90] to apply)\n", inst.ID, inst.Image, inst.PinnedTag)
}

func (a *App) menuManageInstance(r *bufio.Reader) {
	ctx := context.Background()
	for {
		fmt.Println("\n------------------------------------------------------------------")
		fmt.Println("  " + "Instance Slot Lifecycle Manager [22]")
		fmt.Println("------------------------------------------------------------------")
		insts := a.Store.ListInstances()
		if len(insts) == 0 {
			fmt.Println("  " + "(No instances yet; create one via [20] or [50])")
		} else {
			for _, inst := range insts {
				fmt.Printf("  - %-18s module=%-12s %s:%s [%s]\n", inst.ID, inst.ModuleID, inst.Image, inst.PinnedTag, inst.Status)
			}
		}
		fmt.Println("------------------------------------------------------------------")
		fmt.Println("  1. " + "Start instance")
		fmt.Println("  2. " + "Stop instance")
		fmt.Println("  3. " + "Restart instance")
		fmt.Println("  4. " + "Hot reload config")
		fmt.Println("  5. " + "Native config syntax validate")
		fmt.Println("  6. " + "Pin Docker image tag")
		fmt.Println("  7. " + "Remove instance")
		fmt.Println("  0. " + "Back to Main Menu")

		act := strings.ToLower(prompt(r, "Select action [1-7 / 0 Back]: "))
		if act == "0" || act == "00" || act == "q" || act == "" {
			return
		}
		id := prompt(r, "Target Instance ID (blank to cancel): ")
		if id == "" {
			continue
		}
		switch act {
		case "1", "01", "start":
			out, err := a.Orch.Start(ctx, id)
			a.printCmdResult(out, err)
		case "2", "02", "stop":
			out, err := a.Orch.Stop(ctx, id)
			a.printCmdResult(out, err)
		case "3", "03", "restart":
			out, err := a.Orch.Restart(ctx, id)
			a.printCmdResult(out, err)
		case "4", "04", "reload":
			out, err := a.Orch.Reload(ctx, id)
			a.printCmdResult(out, err)
		case "5", "05", "validate":
			res, err := a.Orch.Validate(ctx, id)
			if err != nil {
				fmt.Println("Validation error: ", err)
			} else {
				fmt.Printf("Valid=%v | Cmd=%s\n%s\n", res.Valid, res.Command, res.Output)
			}
		case "6", "06", "pin":
			tag := prompt(r, "New image tag: ")
			inst, err := a.Orch.PinTag(id, tag)
			if err != nil {
				fmt.Println("Pin failed: ", err)
			} else {
				fmt.Printf("✓ Pinned %s -> %s:%s\n", inst.ID, inst.Image, inst.PinnedTag)
			}
		case "7", "07", "rm":
			purge := strings.EqualFold(prompt(r, "Also purge config directory from disk? [y/N]: "), "y")
			if err := a.Orch.Remove(ctx, id, purge); err != nil {
				fmt.Println("Remove failed: ", err)
			} else {
				fmt.Println("✓ Removed instance: ", id)
			}
		default:
			fmt.Println("Invalid selection.")
		}
		a.pauseSubmenu(r)
	}
}

func (a *App) menuQuickProvisionNode(r *bufio.Reader) {
	fmt.Println("Quick Proxy Node Provisioning (7 single-protocol templates + Core Studio multi-core builder; dual conflict overwrite):")
	fmt.Println("  " + "7 Single-Protocol Proxy Templates:")
	fmt.Println("    1. " + "VVR (Xray VLESS + Vision + REALITY, TCP 443, no domain required)")
	fmt.Println("    2. " + "VVT (Xray VLESS + Vision + TLS + independent mid-nginx fallback, domain recommended)")
	fmt.Println("    3. " + "Hysteria 2 — Standard UDP 443 (custom SNI & optional Salamander obfuscation)")
	fmt.Println("    4. " + "Hysteria 2 — UDP Port Hopping (UDP 443 + Kernel NAT 20000-50000)")
	fmt.Println("    5. " + "WireGuard Native VPN (L3 VPN · UDP 51820, auto-generates 3 peers & QR codes)")
	fmt.Println("    6. " + "NaiveProxy (Caddy HTTP/2 + HTTP/3 ForwardProxy, TCP/UDP 443, domain + ACME recommended)")
	fmt.Println("    7. " + "AnyTLS (Sing-box 1.12+ Padded TLS, TCP 443, resists TLS-in-TLS length fingerprinting)")
	fmt.Println("    8. " + "Core Studio — Multi-Core Proxy Builder (5 Standard kernels: Xray / Sing-box / Hysteria 2 / WireGuard / NaiveProxy)")
	fmt.Println("    0. " + "Cancel / Back")

	tcpChoice := prompt(r, "Select option [1-8, default 1 / 0 cancel]: ")
	if tcpChoice == "0" || tcpChoice == "00" || strings.EqualFold(tcpChoice, "q") {
		return
	}
	if tcpChoice == "8" || tcpChoice == "08" {
		a.menuCoreStudioBuilder(r)
		return
	}
	recipeID := "vvr"
	switch tcpChoice {
	case "2", "02":
		recipeID = "vvt"
	case "3", "03":
		recipeID = "hy2"
	case "4", "04":
		recipeID = "hy2-hop"
	case "5", "05":
		recipeID = "wireguard-vpn"
	case "6", "06":
		recipeID = "naiveproxy"
	case "7", "07":
		recipeID = "anytls"
	default:
		recipeID = "vvr"
	}

	ctx := context.Background()

	if recipeID == "naiveproxy" {
		domain := prompt(r, "NaiveProxy official domain (strongly recommended for ACME; blank falls back to self-signed): ")
		if d := strings.TrimSpace(domain); d != "" && net.ParseIP(d) == nil {
			hasACME := false
			for _, st := range a.Certs.ListWithStatus() {
				if strings.EqualFold(st.Domain, d) && (st.Provider == "acme" || st.Provider == "custom") && !st.Expired {
					hasACME = true
					break
				}
			}
			if !hasACME {
				if !strings.EqualFold(prompt(r, fmt.Sprintf("No CA cert found in Cert Center for %s yet. Issue online ACME / Let's Encrypt cert now? [Y/n]: ", d)), "n") {
					_, _ = a.promptOnlineACME(r, d)
				}
			}
		}
		port, _ := strconv.Atoi(prompt(r, "NaiveProxy listen port (default 443): "))
		if port <= 0 {
			port = 443
		}
		customPass := prompt(r, "Proxy password (blank = auto-generate strong password): ")
		autoStart := !strings.EqualFold(prompt(r, "Start NaiveProxy container now? [Y/n]: "), "n")
		res, err := a.applyRecipeInteractive(ctx, r, model.RecipeDeployRequest{
			RecipeID:       "naiveproxy",
			Domain:         domain,
			Port:           port,
			SNI:            domain,
			CustomPassword: customPass,
		}, autoStart)
		if err != nil {
			fmt.Println("Deployment failed: ", err)
			return
		}
		a.printDeployOutput(res)
		return
	}

	if recipeID == "anytls" {
		domain := prompt(r, "Domain or server IP (blank = auto-detect public IP): ")
		defaultSNI := "www.bing.com"
		if d := strings.TrimSpace(domain); d != "" && net.ParseIP(d) == nil {
			defaultSNI = d
		}
		sni := prompt(r, fmt.Sprintf("AnyTLS TLS SNI hostname (blank = %s): ", defaultSNI))
		if sni == "" {
			sni = defaultSNI
		}
		port, _ := strconv.Atoi(prompt(r, "AnyTLS TCP listen port (default 443): "))
		if port <= 0 {
			port = 443
		}
		customPass := prompt(r, "AnyTLS password (blank = auto-generate strong password): ")
		autoStart := !strings.EqualFold(prompt(r, "Start AnyTLS (Sing-box) container now? [Y/n]: "), "n")
		res, err := a.applyRecipeInteractive(ctx, r, model.RecipeDeployRequest{
			RecipeID:       "anytls",
			Domain:         domain,
			Port:           port,
			SNI:            sni,
			CustomPassword: customPass,
		}, autoStart)
		if err != nil {
			fmt.Println("Deployment failed: ", err)
			return
		}
		a.printDeployOutput(res)
		return
	}

	if recipeID == "wireguard-vpn" {
		domain := prompt(r, "Server public IP or domain (blank = auto-detect): ")
		port, _ := strconv.Atoi(prompt(r, "WireGuard UDP port (default 51820): "))
		autoStart := !strings.EqualFold(prompt(r, "Start WireGuard container now? [Y/n]: "), "n")
		res, err := a.applyRecipeInteractive(ctx, r, model.RecipeDeployRequest{
			RecipeID: "wireguard-vpn",
			Domain:   domain,
			Port:     port,
		}, autoStart)
		if err != nil {
			fmt.Println("Deployment failed: ", err)
			return
		}
		a.printDeployOutput(res)
		return
	}

	if recipeID == "hy2" || recipeID == "hy2-hop" {
		domain := prompt(r, "Domain or server IP (blank = auto-detect public IP): ")
		defaultSNI := "www.bing.com"
		if d := strings.TrimSpace(domain); d != "" && net.ParseIP(d) == nil {
			defaultSNI = d
		}
		sni := prompt(r, fmt.Sprintf("Hysteria 2 TLS SNI hostname (blank = %s, avoids bare IP): ", defaultSNI))
		if sni == "" {
			sni = defaultSNI
		}
		customPass := prompt(r, "Auth password (blank = auto-generate strong password): ")
		enableObfs := strings.EqualFold(prompt(r, "Enable Salamander obfuscation password (obfs)? [y/N]: "), "y")
		obfsPass := ""
		if enableObfs {
			obfsPass = prompt(r, "Obfuscation password (blank = auto-generate): ")
		}
		hopStart, hopEnd := 0, 0
		if recipeID == "hy2-hop" {
			hopStart, _ = strconv.Atoi(prompt(r, "UDP hopping start port (default 20000): "))
			hopEnd, _ = strconv.Atoi(prompt(r, "UDP hopping end port (default 50000): "))
		}
		autoStart := !strings.EqualFold(prompt(r, "Start container immediately via Docker Compose? [Y/n]: "), "n")

		res, err := a.applyRecipeInteractive(ctx, r, model.RecipeDeployRequest{
			RecipeID:       recipeID,
			Domain:         domain,
			Port:           443,
			SNI:            sni,
			CustomPassword: customPass,
			EnableObfs:     enableObfs,
			ObfsPassword:   obfsPass,
			HopStartPort:   hopStart,
			HopEndPort:     hopEnd,
		}, autoStart)
		if err != nil {
			fmt.Println("Deployment failed: ", err)
			return
		}
		a.printDeployOutput(res)
		return
	}

	domainPrompt := "Domain or server IP (blank = auto-detect public IP): "
	if recipeID == "vvt" {
		domainPrompt = "VVT official domain (strongly recommended for ACME; blank falls back to self-signed which is NOT suitable for VVT): "
	}
	domain := prompt(r, domainPrompt)
	if recipeID == "vvt" {
		if d := strings.TrimSpace(domain); d == "" || net.ParseIP(d) != nil {
			fmt.Println("  ⚠️ " + "Warning: Without a real domain, VVT falls back to a self-signed cert — NOT suitable for VVT (active probers detect it immediately + MITM risk). Use [1] VVR REALITY if you have no domain.")
		} else {
			hasACME := false
			for _, st := range a.Certs.ListWithStatus() {
				if strings.EqualFold(st.Domain, d) && (st.Provider == "acme" || st.Provider == "custom") && !st.Expired {
					hasACME = true
					break
				}
			}
			if !hasACME {
				if !strings.EqualFold(prompt(r, fmt.Sprintf("No CA cert found in Cert Center for %s yet. Issue online ACME / Let's Encrypt cert now? [Y/n]: ", d)), "n") {
					_, _ = a.promptOnlineACME(r, d)
				}
			}
		}
	}

	sni := ""
	customUUID := ""
	if recipeID == "vvr" {
		sni = prompt(r, "REALITY target SNI hostname (blank = www.microsoft.com): ")
		if sni == "" {
			sni = "www.microsoft.com"
		}
		customUUID = a.promptOptionalUUID(r)
	} else if recipeID == "vvt" {
		customUUID = a.promptOptionalUUID(r)
	}

	autoStart := !strings.EqualFold(prompt(r, "Start container immediately via Docker Compose? [Y/n]: "), "n")

	res, err := a.applyRecipeInteractive(ctx, r, model.RecipeDeployRequest{
		RecipeID:       recipeID,
		Domain:         domain,
		Port:           443,
		SNI:            sni,
		CamouflageSite: sni,
		CustomUUID:     customUUID,
	}, autoStart)
	if err != nil {
		fmt.Println("Deployment failed: ", err)
		return
	}
	a.printDeployOutput(res)

	if recipeID == "vvr" || recipeID == "vvt" {
		fmt.Println()
		if strings.EqualFold(prompt(r, "✓ VLESS is ready! Attach a companion UDP 443 Hysteria 2 node (zero conflict with TCP 443)? [y/N]: "), "y") {
			vlessSNI := sni
			sharedCertHost := ""
			if len(res.Nodes) > 0 {
				if res.Nodes[0].SNI != "" {
					vlessSNI = res.Nodes[0].SNI
				}
				if recipeID == "vvt" {
					sharedCertHost = res.Nodes[0].Address
				}
			}
			a.provisionPairedHysteria2(r, domain, vlessSNI, sharedCertHost, autoStart)
		}
	}
}

func (a *App) promptConflictOverwrite(r *bufio.Reader, rep model.DeployConflictReport) (owDocker, owPort, proceed bool) {
	fmt.Println("\n  ⚠️ " + "Port or Docker container conflict detected:")
	for _, dc := range rep.DockerConflicts {
		fmt.Printf("    [Docker] %s (%s): %s\n", dc.InstanceID, dc.ModuleID, dc.Detail)
	}
	for _, pc := range rep.PortConflicts {
		fmt.Printf("    [Port  ] %d/%s (%s): %s\n", pc.Port, pc.Protocol, pc.Reason, pc.Detail)
	}
	owDocker = strings.EqualFold(prompt(r, "  Option 1 — Overwrite & remove conflicting Docker container(s)? [y/N]: "), "y")
	owPort = strings.EqualFold(prompt(r, "  Option 2 — Overwrite existing port/SNI/hopping rule(s)? [y/N]: "), "y")
	return owDocker, owPort, owDocker || owPort
}

func (a *App) applyRecipeInteractive(ctx context.Context, r *bufio.Reader, req model.RecipeDeployRequest, autoStart bool) (recipes.DeployResult, error) {
	res, err := a.Recipes.Apply(ctx, req, autoStart)
	var ce *recipes.DeployConflictError
	if errors.As(err, &ce) {
		owDocker, owPort, proceed := a.promptConflictOverwrite(r, ce.Report)
		if !proceed {
			return res, fmt.Errorf("cancelled due to conflict")
		}
		req.OverwriteDocker = owDocker
		req.OverwritePort = owPort
		return a.Recipes.Apply(ctx, req, autoStart)
	}
	return res, err
}

func (a *App) menuCoreStudioBuilder(r *bufio.Reader) {
	kernels := a.Recipes.ProxyBuilderCatalogForEdition(a.Cfg.GetProxyEdition())
	fmt.Println("\n" + "=== Core Studio — Multi-Core Proxy Builder (3 Steps) ===")
	fmt.Println("Step 1: Select Proxy Kernel:")
	for i, k := range kernels {
		fmt.Printf("  %d. %-16s %s (%s)\n", i+1, k.ID, k.Name, k.Edition)
	}
	kIdx, _ := strconv.Atoi(prompt(r, "Kernel number [1]: "))
	if kIdx < 1 || kIdx > len(kernels) {
		kIdx = 1
	}
	k := kernels[kIdx-1]

	fmt.Println("\n" + "Step 2: Select Protocol:")
	for i, p := range k.Protocols {
		fmt.Printf("  %d. %-18s [%s :%d] %s\n", i+1, p.ID, strings.ToUpper(p.Transport), p.DefaultPort, p.Name)
	}
	pIdx, _ := strconv.Atoi(prompt(r, "Protocol number [1]: "))
	if pIdx < 1 || pIdx > len(k.Protocols) {
		pIdx = 1
	}
	p := k.Protocols[pIdx-1]

	fmt.Println("\n" + "Step 3: Configure Parameters (blank = secure auto-gen):")
	nodeName := prompt(r, "Node/instance name (blank = auto): ")
	domain := prompt(r, "Server domain or public IP (blank = auto-detect): ")
	portStr := prompt(r, fmt.Sprintf("External listen port [default %d]: ", p.DefaultPort))
	port, _ := strconv.Atoi(portStr)
	sni := ""
	if p.SupportsSNI {
		defSNI := ""
		if p.Security == "reality" {
			defSNI = "www.microsoft.com"
		}
		sni = prompt(r, fmt.Sprintf("SNI hostname [default %s]: ", defSNI))
		if sni == "" {
			sni = defSNI
		}
	}
	customUUID := ""
	if p.SupportsUUID {
		customUUID = a.promptOptionalUUID(r)
	}
	customPass := ""
	if p.SupportsPassword {
		customPass = prompt(r, "Custom password/key (blank = auto-generate): ")
	}
	enableHop := false
	hopStart, hopEnd := 0, 0
	if p.SupportsHopping {
		enableHop = strings.EqualFold(prompt(r, "Enable UDP port hopping (20000-50000)? [y/N]: "), "y")
		if enableHop {
			hopStart, _ = strconv.Atoi(prompt(r, "Hop start [20000]: "))
			hopEnd, _ = strconv.Atoi(prompt(r, "Hop end [50000]: "))
		}
	}
	autoStart := !strings.EqualFold(prompt(r, "Start container and bind ports now? [Y/n]: "), "n")

	req := model.ProxyBuildRequest{
		Kernel:         k.ID,
		ProtocolID:     p.ID,
		NodeName:       nodeName,
		Domain:         domain,
		Port:           port,
		SNI:            sni,
		CustomUUID:     customUUID,
		CustomPassword: customPass,
		EnableHopping:  enableHop,
		HopStartPort:   hopStart,
		HopEndPort:     hopEnd,
	}
	ctx := context.Background()
	res, err := a.Recipes.BuildProxy(ctx, req, autoStart)
	var ce *recipes.DeployConflictError
	if errors.As(err, &ce) {
		owDocker, owPort, proceed := a.promptConflictOverwrite(r, ce.Report)
		if !proceed {
			fmt.Println("Cancelled.")
			return
		}
		req.OverwriteDocker = owDocker
		req.OverwritePort = owPort
		res, err = a.Recipes.BuildProxy(ctx, req, autoStart)
	}
	if err != nil {
		fmt.Println("Build failed: ", err)
		return
	}
	a.printDeployOutput(res)
}

func (a *App) promptOptionalUUID(r *bufio.Reader) string {
	for {
		val := prompt(r, "Custom User ID / UUID (blank = auto-generate UUIDv4): ")
		if val == "" || config.IsValidUUID(val) {
			return val
		}
		fmt.Println("  ⚠️ " + "Invalid UUID format (expected xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx). Try again or leave blank.")
	}
}

func (a *App) provisionPairedHysteria2(r *bufio.Reader, serverDomain, vlessSNI, sharedCertHost string, autoStart bool) {
	fmt.Println("\n------------------------------------------------------------------")
	fmt.Println("  " + "Companion UDP 443 Hysteria 2 Provisioning")
	fmt.Println("------------------------------------------------------------------")

	hy2SNI := "www.bing.com"
	if vlessSNI != "" && net.ParseIP(vlessSNI) == nil {
		syncAns := prompt(r, fmt.Sprintf("Sync Hysteria 2 SNI with VLESS [%s]? [Y/n]: ", vlessSNI))
		if !strings.EqualFold(syncAns, "n") {
			hy2SNI = vlessSNI
		} else {
			hy2SNI = prompt(r, "Enter custom Hysteria 2 SNI hostname (blank = www.bing.com): ")
			if hy2SNI == "" {
				hy2SNI = "www.bing.com"
			}
		}
	} else {
		hy2SNI = prompt(r, "Enter Hysteria 2 SNI hostname (blank = www.bing.com): ")
		if hy2SNI == "" {
			hy2SNI = "www.bing.com"
		}
	}

	if sharedCertHost != "" {
		fmt.Printf("  ℹ %s (%s)\n",
			"Will directly share the exact X.509 cert/key pair from Cert Center",
			sharedCertHost)
	} else {
		fmt.Printf("  ℹ %s (%s)\n",
			"Note: VVR REALITY uses raw X25519 keys (no X.509 cert); Hysteria 2 will reuse any matching Cert Center X.509 cert or create a shared SNI-matched self-signed ECDSA cert",
			hy2SNI)
	}

	customPass := prompt(r, "Hysteria 2 auth password (blank = auto-generate strong password): ")
	enableObfs := strings.EqualFold(prompt(r, "Enable Salamander obfuscation password (obfs)? [y/N]: "), "y")
	obfsPass := ""
	if enableObfs {
		obfsPass = prompt(r, "Salamander obfuscation password (blank = auto-generate): ")
	}

	hy2Res, hErr := a.applyRecipeInteractive(context.Background(), r, model.RecipeDeployRequest{
		RecipeID:       "hy2",
		Domain:         serverDomain,
		Port:           443,
		SNI:            hy2SNI,
		SharedCertHost: sharedCertHost,
		CustomPassword: customPass,
		EnableObfs:     enableObfs,
		ObfsPassword:   obfsPass,
	}, autoStart)
	if hErr != nil {
		fmt.Println("Companion Hysteria 2 deployment failed: ", hErr)
		return
	}
	a.printDeployOutput(hy2Res)
}

func (a *App) printDeployOutput(res recipes.DeployResult) {
	for _, st := range res.Stages {
		fmt.Printf("  [%s] %s: %s\n", st.Status, st.Stage, st.Message)
	}
	for _, n := range res.Nodes {
		if link, err := exporter.ShareLink(n); err == nil {
			fmt.Printf("\n  %s (%s):\n  %s\n", "Share Link", n.Tag, link)
			if qr, qErr := qrcode.Encode(link); qErr == nil {
				fmt.Print(qr.ToTerminal())
			}
		}
	}
}

func (a *App) menuCleanupNodes(r *bufio.Reader) {
	nodes := a.Store.ListNodes()
	fmt.Printf("Currently %d node record(s) and %d Docker instance(s):\n", len(nodes), len(a.Store.ListInstances()))
	for _, n := range nodes {
		fmt.Printf("  - Node %-14s [%s] %s:%d sni=%s (instance=%s)\n", n.ID, n.Protocol, n.Address, n.Port, n.SNI, n.InstanceID)
	}
	id := prompt(r, "Enter Node ID or Instance ID to remove (blank to return): ")
	if id == "" {
		return
	}
	if strings.HasPrefix(id, "node-") {
		_ = a.Store.DeleteNode(id)
		fmt.Println("✓ Deleted node record: ", id)
		return
	}
	if err := a.Orch.Remove(context.Background(), id, true); err != nil {
		fmt.Println("Removal failed: ", err)
	} else {
		for _, n := range nodes {
			if n.InstanceID == id {
				_ = a.Store.DeleteNode(n.ID)
			}
		}
		fmt.Println("✓ Removed instance and associated nodes: ", id)
	}
}

func (a *App) menuExport(r *bufio.Reader) {
	for {
		nodes := a.Store.ListNodes()
		if len(nodes) == 0 {
			fmt.Println("No nodes found yet. Provision one via [50] first.")
			a.pauseSubmenu(r)
			return
		}
		fmt.Println("\n------------------------------------------------------------------")
		fmt.Println("  " + "Share Links, QR Codes & Subscriptions [52]")
		fmt.Println("------------------------------------------------------------------")
		for i, n := range nodes {
			if l, err := exporter.ShareLink(n); err == nil {
				fmt.Printf("  %d) [%s] (%s)\n     %s\n", i+1, n.Tag, n.ID, l)
			}
		}
		fmt.Println("\n" + "Multi-Client Subscription URLs (isolated sub path & token):")
		subBase := strings.TrimRight(a.Cfg.SubBaseURL, "/")
		for _, f := range []string{"v2rayn", "clash", "sing-box", "shadowrocket"} {
			fmt.Printf("  - %-12s %s%s/%s/%s\n", f, subBase, a.Cfg.EffectiveSubPath(), a.Cfg.SubToken, f)
		}
		sel := strings.ToLower(prompt(r, "\nEnter node number for QR Code (0 or blank to return to main menu): "))
		if sel == "" || sel == "0" || sel == "00" || sel == "q" {
			return
		}
		if idx, err := strconv.Atoi(sel); err == nil && idx >= 1 && idx <= len(nodes) {
			if l, err := exporter.ShareLink(nodes[idx-1]); err == nil {
				if qr, qErr := qrcode.Encode(l); qErr == nil {
					fmt.Printf("\nQR Code [%s]:\n%s", nodes[idx-1].Tag, qr.ToTerminal())
				}
			}
			a.pauseSubmenu(r)
		} else {
			fmt.Println("Invalid node number.")
		}
	}
}

func (a *App) menuLegacyMigration(r *bufio.Reader) {
	for {
		fmt.Println("\n------------------------------------------------------------------")
		fmt.Println("  " + "Legacy Migration & Cross-Core Converter [53]")
		fmt.Println("------------------------------------------------------------------")
		fmt.Println("  1. " + "Direct import from 3x-ui / x-ui / v2-ui SQLite DB (.db)")
		fmt.Println("  2. " + "Cross-core config converter (v2ray-v4 <-> xray <-> sing-box)")
		fmt.Println("  0. " + "Back to Main Menu")
		switch strings.ToLower(prompt(r, "Select [1-2 / 0 Back]: ")) {
		case "0", "00", "q", "":
			return
		case "1", "01":
			dbPath := prompt(r, "SQLite DB path (default /etc/x-ui/x-ui.db): ")
			if dbPath == "" {
				dbPath = "/etc/x-ui/x-ui.db"
			}
			res, err := legacy.ImportSQLiteDB(context.Background(), a.Orch.Runner(), a.Cfg.GetDockerBin(), dbPath, netutil.DetectPublicIP(context.Background()))
			if err != nil {
				fmt.Println("Import failed: ", err)
			} else {
				fmt.Printf("Parsed %d node(s) and %d deprecation warning(s).\n", len(res.Nodes), len(res.Deprecations))
				if strings.EqualFold(prompt(r, "Save imported nodes into Umbramux store? [y/N]: "), "y") {
					for _, n := range res.Nodes {
						_ = a.Store.UpsertNode(n)
					}
					fmt.Println("✓ " + "Saved to node inventory.")
				}
			}
			a.pauseSubmenu(r)
		case "2", "02":
			from := prompt(r, "Source core (v2ray-v4 / xray / sing-box): ")
			to := prompt(r, "Target core (v2ray-v4 / xray / sing-box): ")
			path := prompt(r, "Source JSON file path: ")
			raw, err := os.ReadFile(path)
			if err != nil {
				fmt.Println("Read failed: ", err)
			} else if rep, err := legacy.Convert(from, to, string(raw)); err != nil {
				fmt.Println("Conversion failed: ", err)
			} else {
				fmt.Println(rep.Converted)
			}
			a.pauseSubmenu(r)
		default:
			fmt.Println("Invalid selection.")
		}
	}
}

func (a *App) menuEscapeHatch(r *bufio.Reader) {
	for {
		fmt.Println("\n------------------------------------------------------------------")
		fmt.Println("  " + "Expert Escape Hatch [60] (Files / .env / Lock / Snapshots / Rollback)")
		fmt.Println("------------------------------------------------------------------")
		for _, inst := range a.Store.ListInstances() {
			fmt.Printf("  - %-18s mode=%-8s [%s]\n", inst.ID, inst.ManagementMode, inst.Status)
		}
		fmt.Println("------------------------------------------------------------------")
		fmt.Println("  1. " + "List instance files")
		fmt.Println("  2. " + "Inspect .env variables")
		fmt.Println("  3. " + "Unlock for manual code takeover")
		fmt.Println("  4. " + "Lock back to auto-managed mode")
		fmt.Println("  5. " + "Create config snapshot")
		fmt.Println("  6. " + "List historical snapshots")
		fmt.Println("  7. " + "Rollback to snapshot")
		fmt.Println("  8. " + "Reset to official defaults")
		fmt.Println("  0. " + "Back to Main Menu")

		act := strings.ToLower(prompt(r, "Select [1-8 / 0 Back]: "))
		if act == "0" || act == "00" || act == "q" || act == "" {
			return
		}
		if act == "7" || act == "07" || act == "rollback" {
			snapID := prompt(r, "Snapshot ID (blank to cancel): ")
			if snapID != "" {
				snap, err := a.Escape.Rollback(snapID)
				if err != nil {
					fmt.Println("Rollback failed: ", err)
				} else {
					fmt.Println("✓ Rolled back to snapshot: ", snap.ID)
				}
				a.pauseSubmenu(r)
			}
			continue
		}
		id := prompt(r, "Instance ID (blank to cancel): ")
		if id == "" {
			continue
		}
		switch act {
		case "1", "01", "files":
			nodes, err := a.Escape.ListFiles(id)
			if err != nil {
				fmt.Println("Error: ", err)
			} else {
				for _, n := range nodes {
					fmt.Printf("  %s (%d bytes)\n", n.Path, n.Size)
				}
			}
		case "2", "02", "env":
			env, err := a.Escape.GetEnv(id)
			if err != nil {
				fmt.Println("Error: ", err)
			} else {
				for k, v := range env {
					fmt.Printf("  %s=%s\n", k, v)
				}
			}
		case "3", "03", "unlock":
			_, err := a.Escape.SetMode(id, model.ModeUnlocked)
			a.printCmdResult("Switched to manual unlocked mode", err)
		case "4", "04", "lock":
			_, err := a.Escape.SetMode(id, model.ModeManaged)
			a.printCmdResult("Switched back to auto-managed mode", err)
		case "5", "05", "snapshot":
			note := prompt(r, "Snapshot note: ")
			snap, err := a.Escape.CreateSnapshot(id, note)
			if err != nil {
				fmt.Println("Error: ", err)
			} else {
				fmt.Printf("✓ Created snapshot %s (%d files)\n", snap.ID, len(snap.Files))
			}
		case "6", "06", "snapshots":
			for _, snap := range a.Store.ListSnapshots(id) {
				fmt.Printf("  %s  %s  (%s)\n", snap.ID, snap.CreatedAt.Format("2006-01-02 15:04:05"), snap.Note)
			}
		case "8", "08", "reset":
			a.printCmdResult("Reset to official defaults", a.Escape.ResetDefault(id))
		default:
			fmt.Println("Invalid selection.")
		}
		a.pauseSubmenu(r)
	}
}

func (a *App) menuRuntime(r *bufio.Reader) {
	for {
		fmt.Println("\n------------------------------------------------------------------")
		fmt.Println("  " + "Language Runtime Build & Cron Scheduler [61]")
		fmt.Println("------------------------------------------------------------------")
		fmt.Println("  1. " + "One-click container build")
		fmt.Println("  2. " + "List instance Cron jobs")
		fmt.Println("  3. " + "Add Cron scheduled job")
		fmt.Println("  4. " + "Run Cron job immediately")
		fmt.Println("  5. " + "Delete Cron job")
		fmt.Println("  0. " + "Back to Main Menu")

		act := strings.ToLower(prompt(r, "Select [1-5 / 0 Back]: "))
		if act == "0" || act == "00" || act == "q" || act == "" {
			return
		}
		id := prompt(r, "Instance ID (blank to cancel): ")
		if id == "" {
			continue
		}
		switch act {
		case "1", "01", "build":
			res, err := a.Runtime.BuildInstance(context.Background(), id)
			if err != nil {
				fmt.Println("Build error: ", err)
			} else {
				fmt.Printf("Build Success=%v (%dms)\n%s\n", res.Success, res.DurationMs, res.Output)
			}
		case "2", "02", "cron-list":
			inst, ok := a.Store.GetInstance(id)
			if !ok {
				fmt.Println("Instance not found: ", id)
			} else if len(inst.CronJobs) == 0 {
				fmt.Println("  " + "(No Cron jobs configured for this instance)")
			} else {
				for _, j := range inst.CronJobs {
					fmt.Printf("  - %-14s schedule=%-15s enabled=%v cmd=%v last=%s\n", j.ID, j.Schedule, j.Enabled, j.Command, j.LastStatus)
				}
			}
		case "3", "03", "cron-add":
			sched := prompt(r, "Cron schedule (e.g. */5 * * * * or @daily): ")
			cmdLine := prompt(r, "Command inside container: ")
			job, err := a.Runtime.AddCronJob(id, model.CronJob{Schedule: sched, Command: strings.Fields(cmdLine), Enabled: true})
			if err != nil {
				fmt.Println("Failed: ", err)
			} else {
				fmt.Printf("✓ Added Cron job %s (%s)\n", job.ID, job.Schedule)
			}
		case "4", "04", "cron-run":
			jid := prompt(r, "Cron Job ID: ")
			res, err := a.Runtime.RunCronNow(context.Background(), id, jid)
			if err != nil {
				fmt.Println("Execution failed: ", err)
			} else {
				fmt.Printf("Ran=%v Output:\n%s\n", res.Success, res.Output)
			}
		case "5", "05", "cron-rm":
			jid := prompt(r, "Cron Job ID: ")
			if err := a.Runtime.DeleteCronJob(id, jid); err != nil {
				fmt.Println("Delete failed: ", err)
			} else {
				fmt.Println("✓ Deleted Cron job: ", jid)
			}
		default:
			fmt.Println("Invalid selection.")
		}
		a.pauseSubmenu(r)
	}
}
