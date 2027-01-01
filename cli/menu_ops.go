package cli

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/umbramux/umbramux/umbramux-core/docker"
	"github.com/umbramux/umbramux/umbramux-core/model"
)

func (a *App) menuDockerManager(r *bufio.Reader) {
	ctx := context.Background()
	for {
		fmt.Println("\n==================================================================")
		fmt.Println("  " + "Docker Manager v2 [23] (Managed + Custom 3rd-Party Apps + Host)")
		fmt.Println("==================================================================")
		fmt.Println("  1. " + "List ALL Containers (Umbramux Managed vs External Host Containers)")
		fmt.Println("  2. " + "List umbramux-net Internal Service Targets (for Super Port Manager)")
		fmt.Println("  3. " + "Deploy Custom 3rd-Party Docker Image (internal umbramux-net by default)")
		fmt.Println("  4. " + "Import 3rd-Party docker-compose.yml Project (bridges umbramux-net)")
		fmt.Println("  5. " + "Docker Images (List / Pull / Remove / Prune Dangling)")
		fmt.Println("  6. " + "Inspect Docker Networks, Volumes & Disk Usage (system df)")
		fmt.Println("  7. " + "Run One-Shot Debug Command in Container (docker exec)")
		fmt.Println("  8. " + "Create Blank Linux Sandbox Container (Debian / Ubuntu / Alpine)")
		fmt.Println("  9. " + "Enter Zero-sshd Interactive Container Shell (docker exec -it)")
		fmt.Println("  0. " + "Back to Main Menu")
		fmt.Println("------------------------------------------------------------------")

		switch strings.ToLower(prompt(r, "Select [1-9 / 0 Back to Main Menu]: ")) {
		case "0", "00", "q", "":
			return

		case "1", "01":
			list, err := a.Orch.ListContainers(ctx, true)
			if err != nil {
				fmt.Println("Failed to list containers: ", err)
			} else if len(list) == 0 {
				fmt.Println("  (No Docker containers found)")
			} else {
				for _, c := range list {
					own := "EXT "
					if c.Managed {
						own = "UMX "
					}
					fmt.Printf("  [%s] %-22s %-10s %-28s CPU=%-6s MEM=%s\n", own, c.Name, c.State, c.Image, c.CPUPercent, c.MemUsage)
					if c.Ports != "" || c.Networks != "" {
						fmt.Printf("        net=%s | ports=%s\n", c.Networks, c.Ports)
					}
				}
			}
			a.pauseSubmenu(r)

		case "2", "02":
			targets := a.Orch.InternalTargets()
			if len(targets) == 0 {
				fmt.Println("  (No internal umbramux-net targets yet)")
			} else {
				fmt.Printf("  %-18s %-14s %-12s %-26s %s\n", "INSTANCE", "UI_SCHEMA", "CATEGORY", "INTERNAL_ADDR", "STATUS")
				for _, t := range targets {
					fmt.Printf("  %-18s %-14s %-12s %-26s %s\n", t.InstanceID, t.UISchema, t.Category, t.Address, t.Status)
				}
			}
			a.pauseSubmenu(r)

		case "3", "03":
			fmt.Println("  ℹ " + "Note: Custom images default to internal umbramux-net only (zero public ports) and expose cleanly via Super Port Manager [42]; UI schema = docker_raw.")
			img := prompt(r, "Docker image (e.g. ghcr.io/alist-org/alist:latest or nginx:alpine, blank=cancel): ")
			if img == "" {
				continue
			}
			name := prompt(r, "Instance name (blank=auto): ")
			iport, _ := strconv.Atoi(prompt(r, "Container internal port (for Port Manager routing, default 80): "))
			if iport <= 0 {
				iport = 80
			}
			desc := prompt(r, "Short description (optional): ")
			cmdRaw := prompt(r, "Custom startup command (blank=image default): ")
			var pubPorts []model.PortMapping
			if strings.EqualFold(prompt(r, "Directly publish a public host port? (default N, recommended to route via [42]) [y/N]: "), "y") {
				hp, _ := strconv.Atoi(prompt(r, "Host port: "))
				if hp > 0 && hp <= 65535 {
					pubPorts = append(pubPorts, model.PortMapping{HostPort: hp, ContainerPort: iport, Protocol: "tcp"})
				}
			}
			inst, err := a.Orch.CreateCustomImage(docker.CustomImageRequest{
				Name:         name,
				Image:        img,
				Description:  desc,
				Command:      strings.Fields(cmdRaw),
				InternalPort: iport,
				PublishPorts: pubPorts,
			})
			if err != nil {
				fmt.Println("Create failed: ", err)
			} else {
				fmt.Printf("✓ Created custom container slot %s (%s:%s | internal target: umbramux-%s:%d | UISchema=%s)\n",
					inst.ID, inst.Image, inst.PinnedTag, inst.ID, inst.InternalPort, inst.UISchema)
				if strings.EqualFold(prompt(r, "Start this container now? [y/N]: "), "y") {
					out, sErr := a.Orch.Start(ctx, inst.ID)
					a.printCmdResult(out, sErr)
				}
			}
			a.pauseSubmenu(r)

		case "4", "04":
			name := prompt(r, "Custom Compose project name (e.g. my-blog, blank=cancel): ")
			if name == "" {
				continue
			}
			ymlPath := prompt(r, "Path to docker-compose.yml file on this server: ")
			raw, err := os.ReadFile(ymlPath)
			if err != nil {
				fmt.Println("Failed to read YAML file: ", err)
				a.pauseSubmenu(r)
				continue
			}
			iport, _ := strconv.Atoi(prompt(r, "Primary internal service port (default 80): "))
			attach := !strings.EqualFold(prompt(r, "Auto-bridge onto shared umbramux-net via docker-compose.override.yml? [Y/n]: "), "n")
			inst, err := a.Orch.CreateCustomCompose(docker.CustomComposeRequest{
				Name:         name,
				ComposeYAML:  string(raw),
				InternalPort: iport,
				AttachUMBNet: &attach,
			})
			if err != nil {
				fmt.Println("Import failed: ", err)
			} else {
				fmt.Printf("✓ Hosted third-party Compose project %s (original YAML untouched; editable via Escape Hatch [60])\n", inst.ID)
				if strings.EqualFold(prompt(r, "Start this Compose stack now? [y/N]: "), "y") {
					out, sErr := a.Orch.Start(ctx, inst.ID)
					a.printCmdResult(out, sErr)
				}
			}
			a.pauseSubmenu(r)

		case "5", "05":
			fmt.Println("  1. " + "List local images")
			fmt.Println("  2. " + "Pull image (docker pull)")
			fmt.Println("  3. " + "Remove image (docker rmi)")
			fmt.Println("  4. " + "Prune dangling images to free disk")
			fmt.Println("  0. " + "Cancel")
			switch strings.ToLower(prompt(r, "Select [1-4 / 0 cancel]: ")) {
			case "1", "01":
				imgs, err := a.Orch.ListImages(ctx)
				if err != nil {
					fmt.Println("Error: ", err)
				} else {
					for _, im := range imgs {
						fmt.Printf("  %-14s %-36s %-14s %-10s %s\n", im.ID, im.Repository, im.Tag, im.Size, im.Created)
					}
				}
			case "2", "02":
				ref := prompt(r, "Image ref (e.g. nginx:alpine): ")
				if ref != "" {
					out, err := a.Orch.PullImage(ctx, ref)
					a.printCmdResult(out, err)
				}
			case "3", "03":
				ref := prompt(r, "Image ID or ref to remove: ")
				if ref != "" {
					force := strings.EqualFold(prompt(r, "Force remove (-f)? [y/N]: "), "y")
					out, err := a.Orch.RemoveImage(ctx, ref, force)
					a.printCmdResult(out, err)
				}
			case "4", "04":
				out, err := a.Orch.PruneImages(ctx)
				a.printCmdResult(out, err)
			default:
				continue
			}
			a.pauseSubmenu(r)

		case "6", "06":
			if nets, err := a.Orch.ListNetworks(ctx); err == nil {
				fmt.Println("-- Docker Networks:")
				for _, n := range nets {
					fmt.Printf("  %-14s %-22s driver=%-10s scope=%s\n", n.ID, n.Name, n.Driver, n.Scope)
				}
			}
			if vols, err := a.Orch.ListVolumes(ctx); err == nil {
				fmt.Println("-- Docker Volumes:")
				for _, v := range vols {
					fmt.Printf("  %-26s driver=%s\n", v.Name, v.Driver)
				}
			}
			if df, err := a.Orch.DiskUsage(ctx); err == nil {
				fmt.Println("-- Disk Usage (docker system df):")
				fmt.Println(df)
			}
			a.pauseSubmenu(r)

		case "7", "07":
			cname := prompt(r, "Target container or instance ID (blank=cancel): ")
			if cname == "" {
				continue
			}
			cmdRaw := prompt(r, "Command to execute (e.g. ls -la /etc): ")
			if cmdRaw != "" {
				out, err := a.Orch.ExecOnce(ctx, cname, strings.Fields(cmdRaw))
				a.printCmdResult(out, err)
				a.pauseSubmenu(r)
			}

		case "8", "08":
			fmt.Println("  " + "Available Blank Linux Sandbox Distros (zero-sshd, persistent /workspace & /root):")
			for i, d := range a.Orch.SandboxCatalog() {
				fmt.Printf("    %d. %-26s (%s:%s · %s · ~%dMB)\n", i+1, d.Name, d.Image, d.Tag, d.PkgManager, d.ApproxSizeMB)
			}
			distro := "debian"
			switch strings.ToLower(prompt(r, "Select distro [1 Debian / 2 Ubuntu / 3 Alpine, default 1]: ")) {
			case "2", "02", "ubuntu":
				distro = "ubuntu"
			case "3", "03", "alpine":
				distro = "alpine"
			}
			name := prompt(r, "Sandbox name (blank=auto): ")
			iport, _ := strconv.Atoi(prompt(r, "Internal service port (for 443 binding, default 8080): "))
			pkgsRaw := prompt(r, "Starter packages on first boot (optional, e.g. curl ca-certificates): ")
			var pkgs []string
			for _, p := range strings.FieldsFunc(pkgsRaw, func(rn rune) bool { return rn == ',' || rn == ' ' || rn == '\t' }) {
				if p != "" {
					pkgs = append(pkgs, p)
				}
			}
			inst, err := a.Orch.CreateLinuxSandbox(docker.SandboxRequest{
				Name:         name,
				Distro:       distro,
				InternalPort: iport,
				InitPackages: pkgs,
			})
			if err != nil {
				fmt.Println("Create sandbox failed: ", err)
			} else {
				fmt.Printf("✓ Created blank Linux sandbox %s (%s:%s | internal: umbramux-%s:%d)\n  Zero-sshd shell: umbramux app shell %s\n",
					inst.ID, inst.Image, inst.PinnedTag, inst.ID, inst.InternalPort, inst.ID)
				if strings.EqualFold(prompt(r, "Start sandbox now? [Y/n]: "), "n") {

				} else {
					out, sErr := a.Orch.Start(ctx, inst.ID)
					a.printCmdResult(out, sErr)
				}
			}
			a.pauseSubmenu(r)

		case "9", "09":
			cnameRaw := prompt(r, "Target container or instance ID (blank=cancel): ")
			if cnameRaw == "" {
				continue
			}
			cname, _, err := a.Orch.ResolveContainerTarget(cnameRaw)
			if err != nil {
				fmt.Println("Invalid target: ", err)
				a.pauseSubmenu(r)
				continue
			}
			execArgs := docker.BuildInteractiveShellArgs(cname, "")
			dockerBin := a.Cfg.GetDockerBin()
			fmt.Printf("  ▸ %s %s %s\n", "Launching zero-sshd shell:", dockerBin, strings.Join(execArgs, " "))
			cmd := exec.Command(dockerBin, execArgs...)
			cmd.Stdin = os.Stdin
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
			if err := cmd.Run(); err != nil {
				fmt.Println("Container shell exited:", err)
			}
			a.pauseSubmenu(r)

		default:
			fmt.Println("Invalid selection.")
		}
	}
}

func (a *App) menuPortHopping(r *bufio.Reader) {
	ctx := context.Background()
	for {
		fmt.Println("\n==================================================================")
		fmt.Println("  " + "Kernel NAT Port Hopping Manager [45] (Isolated nftables / iptables)")
		fmt.Println("==================================================================")
		rules := a.PortMgr.ListPortHopping()
		if len(rules) == 0 {
			fmt.Println("  " + "(No port hopping rules yet; press 1 to add e.g. UDP 20000-50000 -> 443)")
		} else {
			for _, h := range rules {
				fmt.Printf("  - %-12s [%s] %d-%d -> %d  iface=%-8s applied=%v (%s)\n",
					h.ID, strings.ToUpper(h.Protocol), h.StartPort, h.EndPort, h.TargetPort, h.Interface, h.Applied, h.Backend)
			}
		}
		fmt.Println("------------------------------------------------------------------")
		fmt.Println("  1. " + "Add port hopping range rule (e.g. UDP 20000-50000 -> 443)")
		fmt.Println("  2. " + "Apply all active rules to Linux Kernel NAT (& write boot restore script)")
		fmt.Println("  3. " + "Delete port hopping rule & sync Kernel NAT")
		fmt.Println("  0. " + "Back to Main Menu")

		switch strings.ToLower(prompt(r, "Select [1-3 / 0 Back to Main Menu]: ")) {
		case "0", "00", "q", "":
			return
		case "1", "01":
			proto := prompt(r, "Protocol (udp / tcp, default udp): ")
			if proto == "" {
				proto = "udp"
			}
			sp, _ := strconv.Atoi(prompt(r, "Start port (default 20000): "))
			if sp <= 0 {
				sp = 20000
			}
			ep, _ := strconv.Atoi(prompt(r, "End port (default 50000): "))
			if ep <= 0 {
				ep = 50000
			}
			tp, _ := strconv.Atoi(prompt(r, "Target port (default 443): "))
			if tp <= 0 {
				tp = 443
			}
			iface := prompt(r, "Ingress NIC (e.g. enp1s0 / eth0, blank=all): ")
			name := prompt(r, "Rule label (optional): ")
			rule, err := a.PortMgr.AddPortHopping(model.PortHoppingRule{
				Name: name, Enabled: true, Protocol: proto,
				StartPort: sp, EndPort: ep, TargetPort: tp, Interface: iface,
			})
			if err != nil {
				fmt.Println("Add failed: ", err)
			} else {
				fmt.Printf("✓ Added hopping rule %s (%s %d-%d -> %d)\n",
					rule.ID, rule.Protocol, rule.StartPort, rule.EndPort, rule.TargetPort)
				if !strings.EqualFold(prompt(r, "Apply to Kernel NAT now? [Y/n]: "), "n") {
					res, aErr := a.PortMgr.ApplyPortHopping(ctx)
					if aErr != nil {
						fmt.Println("Apply failed: ", aErr)
					} else {
						fmt.Printf("✓ Applied %[1]d rule(s) via %[2]s! Restore script: %[3]s\n",
							res.AppliedRules, res.Backend, res.RestoreScript)
					}
				}
			}
			a.pauseSubmenu(r)

		case "2", "02":
			res, err := a.PortMgr.ApplyPortHopping(ctx)
			if err != nil {
				fmt.Println("Apply failed: ", err)
			} else {
				fmt.Printf("✓ Applied %[1]d hopping rule(s) via %[2]s! Restore script: %[3]s\n",
					res.AppliedRules, res.Backend, res.RestoreScript)
			}
			a.pauseSubmenu(r)

		case "3", "03":
			id := prompt(r, "Hopping Rule ID to delete (blank=cancel): ")
			if id == "" {
				continue
			}
			syncK := !strings.EqualFold(prompt(r, "Immediately re-sync Kernel NAT? [Y/n]: "), "n")
			if err := a.PortMgr.DeletePortHopping(ctx, id, syncK); err != nil {
				fmt.Println("Delete failed: ", err)
			} else {
				fmt.Println("✓ Removed hopping rule: ", id)
			}
			a.pauseSubmenu(r)

		default:
			fmt.Println("Invalid selection.")
		}
	}
}
