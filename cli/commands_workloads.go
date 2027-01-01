package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/umbramux/umbramux/umbramux-core/certs"
	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/docker"
	"github.com/umbramux/umbramux/umbramux-core/exporter"
	"github.com/umbramux/umbramux/umbramux-core/legacy"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/qrcode"
	"github.com/umbramux/umbramux/umbramux-core/recipes"
)

func runStackCmd(app *App, args []string) {
	if len(args) == 0 {
		fmt.Println("Usage: umbramux app <ls|add|start|stop|restart|reload|validate|pin|rm|logs> [args...]")
		os.Exit(1)
	}
	ctx := context.Background()
	switch args[0] {
	case "list", "ls":
		printJSON(app.Store.ListInstances())
	case "add":
		if len(args) < 2 {
			log.Fatal("usage: umbramux app add <module-id> [instance-name] [tag]")
		}
		req := docker.CreateInstanceRequest{ModuleID: args[1]}
		if len(args) >= 3 {
			req.Name = args[2]
		}
		if len(args) >= 4 {
			req.PinnedTag = args[3]
		}
		inst, err := app.Orch.CreateInstance(req)
		must(err)
		printJSON(inst)
	case "start":
		requireArg(args, 2, "umbramux app start <instance-id>")
		out, err := app.Orch.Start(ctx, args[1])
		must(err)
		fmt.Println(out)
	case "stop":
		requireArg(args, 2, "umbramux app stop <instance-id>")
		out, err := app.Orch.Stop(ctx, args[1])
		must(err)
		fmt.Println(out)
	case "restart":
		requireArg(args, 2, "umbramux app restart <instance-id>")
		out, err := app.Orch.Restart(ctx, args[1])
		must(err)
		fmt.Println(out)
	case "reload":
		requireArg(args, 2, "umbramux app reload <instance-id>")
		out, err := app.Orch.Reload(ctx, args[1])
		must(err)
		fmt.Println(out)
	case "validate":
		requireArg(args, 2, "umbramux app validate <instance-id>")
		res, err := app.Orch.Validate(ctx, args[1])
		must(err)
		printJSON(res)
		if !res.Valid {
			os.Exit(2)
		}
	case "pin":
		requireArg(args, 3, "umbramux app pin <instance-id> <tag>")
		inst, err := app.Orch.PinTag(args[1], args[2])
		must(err)
		printJSON(inst)
	case "rm":
		requireArg(args, 2, "umbramux app rm <instance-id> [--purge]")
		purge := len(args) > 2 && args[2] == "--purge"
		must(app.Orch.Remove(ctx, args[1], purge))
		fmt.Println("removed:", args[1])
	case "logs":
		requireArg(args, 2, "umbramux app logs <instance-id> [tail] [filter]")
		tail := 100
		filter := ""
		if len(args) >= 3 {
			if n, err := strconv.Atoi(args[2]); err == nil {
				tail = n
			} else {
				filter = args[2]
			}
		}
		if len(args) >= 4 {
			filter = args[3]
		}
		out, err := app.Orch.Logs(ctx, args[1], tail, filter)
		must(err)
		fmt.Println(out)
	default:
		log.Fatalf("unknown stack subcommand %q", args[0])
	}
}

func runRecipeCmd(app *App, args []string) {
	if len(args) == 0 || args[0] == "list" {
		if len(args) > 1 && (args[1] == "--all" || args[1] == "all") {
			printJSON(app.Recipes.Catalog())
			return
		}
		printJSON(app.Recipes.ProxyTemplates())
		return
	}
	if args[0] == "kernels" {
		ed := app.Cfg.GetProxyEdition()
		if len(args) > 1 && (args[1] == "--all" || args[1] == "all" || args[1] == "full") {
			ed = "full"
		}
		printJSON(app.Recipes.ProxyBuilderCatalogForEdition(ed))
		return
	}
	if args[0] == "build" {
		fs := flag.NewFlagSet("node build", flag.ExitOnError)
		kernel := fs.String("kernel", "xray", "Proxy kernel (standard: xray|sing-box|hysteria2|wireguard|naiveproxy; full adds tuic|shadowsocks-rust)")
		protoID := fs.String("protocol", "vless-reality", "Protocol ID for selected kernel")
		nodeName := fs.String("name", "", "Optional custom instance/node name")
		pinnedTag := fs.String("tag", "", "Optional Docker image tag override")
		domain := fs.String("domain", "", "Domain or public server IP (blank = auto-detect)")
		port := fs.Int("port", 0, "External listen port (0 = protocol default)")
		network := fs.String("network", "", "Transport network (tcp|xhttp|ws|httpupgrade|grpc)")
		wsPath := fs.String("path", "", "WebSocket path or gRPC serviceName")
		sni := fs.String("sni", "", "TLS / REALITY SNI hostname")
		fp := fs.String("fp", "chrome", "uTLS browser fingerprint for REALITY")
		customUUID := fs.String("uuid", "", "Custom UUID (blank = auto-generate)")
		customPass := fs.String("password", "", "Custom password/key (blank = auto-generate)")
		method := fs.String("method", "", "Shadowsocks encryption method")
		enableObfs := fs.Bool("obfs", false, "Enable Hysteria 2 Salamander obfuscation")
		obfsPass := fs.String("obfs-password", "", "Custom Salamander obfuscation password")
		enableHop := fs.Bool("hop", false, "Enable Kernel NAT UDP port hopping (Hysteria 2)")
		hopStart := fs.Int("hop-start", 0, "UDP hopping start port (default 20000)")
		hopEnd := fs.Int("hop-end", 0, "UDP hopping end port (default 50000)")
		sharedCert := fs.String("shared-cert", "", "Reuse existing Cert Center hostname cert/key")
		blockCN := fs.Bool("block-cn", true, "Block Mainland CN & private IPs by default")
		peers := fs.Int("peers", 3, "WireGuard peer count")
		overwriteDocker := fs.Bool("overwrite-docker", false, "Replace conflicting existing Docker container(s)")
		overwritePort := fs.Bool("overwrite-port", false, "Overwrite conflicting port / SNI / hopping rule(s)")
		start := fs.Bool("start", false, "Immediately start container and apply port rules")
		_ = fs.Parse(args[1:])

		res, err := app.Recipes.BuildProxy(context.Background(), model.ProxyBuildRequest{
			Kernel:          *kernel,
			ProtocolID:      *protoID,
			NodeName:        *nodeName,
			PinnedTag:       *pinnedTag,
			Domain:          *domain,
			Port:            *port,
			Network:         *network,
			Path:            *wsPath,
			SNI:             *sni,
			Fingerprint:     *fp,
			CustomUUID:      *customUUID,
			CustomPassword:  *customPass,
			Method:          *method,
			EnableObfs:      *enableObfs,
			ObfsPassword:    *obfsPass,
			EnableHopping:   *enableHop,
			HopStartPort:    *hopStart,
			HopEndPort:      *hopEnd,
			SharedCertHost:  *sharedCert,
			BlockCN:         blockCN,
			WireGuardPeers:  *peers,
			OverwriteDocker: *overwriteDocker,
			OverwritePort:   *overwritePort,
		}, *start)
		if err != nil {
			var ce *recipes.DeployConflictError
			if errors.As(err, &ce) {
				printJSON(map[string]any{"error": ce.Error(), "error_code": "DEPLOY_CONFLICT", "conflicts": ce.Report, "hint": "re-run with --overwrite-docker and/or --overwrite-port, or pick another port/SNI"})
				os.Exit(2)
			}
			must(err)
		}
		printJSON(res)
		for _, n := range res.Nodes {
			if link, lErr := exporter.ShareLink(n); lErr == nil {
				fmt.Printf("\nShare Link [%s]:\n%s\n", n.Tag, link)
				if qr, qErr := qrcode.Encode(link); qErr == nil {
					fmt.Print(qr.ToTerminal())
				}
			}
		}
		return
	}
	if args[0] == "deploy" {
		fs := flag.NewFlagSet("recipe deploy", flag.ExitOnError)
		nodeName := fs.String("name", "", "Optional custom instance/node name")
		pinnedTag := fs.String("tag", "", "Optional Docker image tag override")
		domain := fs.String("domain", "", "Domain or server IP")
		port := fs.Int("port", 0, "External port")
		camo := fs.String("camouflage", "", "Camouflage SNI or proxy URL")
		sni := fs.String("sni", "", "Explicit TLS/REALITY SNI hostname")
		customUUID := fs.String("uuid", "", "Custom UUID for VVR/VVT (blank = auto-generate)")
		customPass := fs.String("password", "", "Custom password for Hysteria 2 (blank = auto-generate)")
		enableObfs := fs.Bool("obfs", false, "Enable Salamander obfuscation for Hysteria 2")
		obfsPass := fs.String("obfs-password", "", "Custom Salamander obfuscation password")
		sharedCert := fs.String("shared-cert", "", "Reuse existing Cert Center hostname cert/key")
		hopStart := fs.Int("hop-start", 0, "UDP port hopping range start (for hy2-hop / vvr-hy2-hop)")
		hopEnd := fs.Int("hop-end", 0, "UDP port hopping range end (for hy2-hop / vvr-hy2-hop)")
		appDomain := fs.String("app-domain", "", "Custom web app HTTPS domain on shared 443 (for hybrid-443)")
		appInst := fs.String("app-instance", "", "Target Docker instance ID on umbramux-net (for hybrid-443)")
		appPort := fs.Int("app-port", 80, "Target container internal HTTP port (for hybrid-443)")
		overwriteDocker := fs.Bool("overwrite-docker", false, "Replace conflicting existing Docker container(s)")
		overwritePort := fs.Bool("overwrite-port", false, "Overwrite conflicting port / SNI / hopping rule(s)")
		start := fs.Bool("start", false, "Immediately run docker compose up -d")
		if len(args) < 2 {
			log.Fatal("usage: umbramux node deploy <vvr|vvt|hy2|hy2-hop|wireguard-vpn> [flags...]")
		}
		recipeID := args[1]
		_ = fs.Parse(args[2:])
		res, err := app.Recipes.Apply(context.Background(), model.RecipeDeployRequest{
			RecipeID:        recipeID,
			NodeName:        *nodeName,
			PinnedTag:       *pinnedTag,
			Domain:          *domain,
			Port:            *port,
			CamouflageSite:  *camo,
			SNI:             *sni,
			CustomUUID:      *customUUID,
			CustomPassword:  *customPass,
			EnableObfs:      *enableObfs,
			ObfsPassword:    *obfsPass,
			SharedCertHost:  *sharedCert,
			HopStartPort:    *hopStart,
			HopEndPort:      *hopEnd,
			AppDomain:       *appDomain,
			AppInstanceID:   *appInst,
			AppPort:         *appPort,
			OverwriteDocker: *overwriteDocker,
			OverwritePort:   *overwritePort,
		}, *start)
		if err != nil {
			var ce *recipes.DeployConflictError
			if errors.As(err, &ce) {
				printJSON(map[string]any{"error": ce.Error(), "error_code": "DEPLOY_CONFLICT", "conflicts": ce.Report, "hint": "re-run with --overwrite-docker and/or --overwrite-port, or pick another port/SNI"})
				os.Exit(2)
			}
			must(err)
		}
		printJSON(res)
		for _, n := range res.Nodes {
			if link, lErr := exporter.ShareLink(n); lErr == nil {
				fmt.Printf("\nShare Link [%s]:\n%s\n", n.Tag, link)
				if qr, qErr := qrcode.Encode(link); qErr == nil {
					fmt.Print(qr.ToTerminal())
				}
			}
		}
		return
	}
	log.Fatalf("unknown recipe/node subcommand %q (use: list, kernels, build, deploy)", args[0])
}

func runWebStackCmd(app *App, args []string) {
	if len(args) == 0 || args[0] == "list" {
		printJSON(app.Recipes.ListWebStacks())
		return
	}
	switch args[0] {
	case "catalog":
		printJSON(app.Recipes.WebStackCatalog())
	case "preview", "build":
		isBuild := args[0] == "build"
		fs := flag.NewFlagSet("site "+args[0], flag.ExitOnError)
		name := fs.String("name", "", "Stack name (blank = auto-generate)")
		ingressMod := fs.String("ingress", "nginx", "Ingress puzzle piece (nginx|caddy|haproxy|apache|camouflage-static|none)")
		runtimesCSV := fs.String("runtimes", "python", "Comma-separated runtime puzzle pieces (python,golang,cpp,rust,nodejs,php,bash)")
		addonsCSV := fs.String("addons", "", "Comma-separated addon puzzle pieces (redis,postgres,mariadb,mysql,cron)")
		routeMode := fs.String("route-mode", "hybrid", "Ingress routing mode (hybrid|proxy_root)")
		domain := fs.String("domain", "", "Optional HTTPS domain to bind via 04 Port Mgr (443)")
		bind443 := fs.Bool("bind-443", false, "Auto-bind --domain on 443/TCP via mid-nginx")
		hostPort := fs.Int("host-port", 0, "Optional direct host TCP port for ingress (0 = umbramux-net internal only)")
		start := fs.Bool("start", false, "Immediately start containers after building")
		_ = fs.Parse(args[1:])
		splitCSV := func(s string) []string {
			var out []string
			for _, p := range strings.Split(s, ",") {
				if t := strings.TrimSpace(p); t != "" {
					out = append(out, t)
				}
			}
			return out
		}
		req := model.WebStackBuildRequest{
			StackName:       *name,
			Ingress:         *ingressMod,
			Runtimes:        splitCSV(*runtimesCSV),
			Addons:          splitCSV(*addonsCSV),
			RouteMode:       *routeMode,
			Domain:          *domain,
			BindPort443:     *bind443,
			PublishHostPort: *hostPort,
		}
		if !isBuild {
			prev, err := app.Recipes.PreviewWebStack(req)
			must(err)
			printJSON(prev)
			return
		}
		res, err := app.Recipes.BuildWebStack(context.Background(), req, *start)
		must(err)
		printJSON(res)
	case "supplement":
		fs := flag.NewFlagSet("site supplement", flag.ExitOnError)
		pullCSV := fs.String("pull", "", "Comma-separated module IDs to pull on demand (e.g. mariadb,postgres)")
		domain := fs.String("domain", "", "Edition domain scope (runtime|proxy|all)")
		upgradeFull := fs.Bool("upgrade-full", false, "Switch active domain edition from standard to full")
		downgradeStd := fs.Bool("downgrade-standard", false, "Switch active domain edition back to standard")
		_ = fs.Parse(args[1:])
		var modIDs []string
		for _, p := range strings.Split(*pullCSV, ",") {
			if t := strings.TrimSpace(p); t != "" {
				modIDs = append(modIDs, t)
			}
		}
		if len(modIDs) == 0 && !*upgradeFull && !*downgradeStd {
			printJSON(app.Orch.SupplementStatusByDomain(context.Background(), *domain))
			return
		}
		res, err := app.Orch.SupplementModules(context.Background(), docker.SupplementPullRequest{
			ModuleIDs:           modIDs,
			Domain:              *domain,
			UpgradeToFull:       *upgradeFull,
			DowngradeToStandard: *downgradeStd,
		})
		must(err)
		printJSON(res)
	case "delete", "rm":
		requireArg(args, 2, "umbramux site delete <stack-name> [--purge]")
		purge := len(args) > 2 && (args[2] == "--purge" || args[2] == "true")
		n, err := app.Recipes.RemoveWebStack(context.Background(), args[1], purge)
		must(err)
		printJSON(map[string]any{"removed_stack": args[1], "removed_instances": n})
	default:
		log.Fatalf("unknown site/webstack subcommand %q (use: catalog, list, preview, build, supplement, delete)", args[0])
	}
}

func runEscapeCmd(app *App, args []string) {
	if len(args) == 0 {
		log.Fatal("usage: umbramux app <files|env|unlock|lock|snapshot|snapshots|rollback|reset> ...")
	}
	switch args[0] {
	case "files":
		requireArg(args, 2, "umbramux app files <instance-id>")
		nodes, err := app.Escape.ListFiles(args[1])
		must(err)
		printJSON(nodes)
	case "unlock":
		requireArg(args, 2, "umbramux app unlock <instance-id>")
		inst, err := app.Escape.SetMode(args[1], model.ModeUnlocked)
		must(err)
		printJSON(inst)
	case "lock":
		requireArg(args, 2, "umbramux app lock <instance-id>")
		inst, err := app.Escape.SetMode(args[1], model.ModeManaged)
		must(err)
		printJSON(inst)
	case "snapshot":
		requireArg(args, 2, "umbramux app snapshot <instance-id> [note]")
		note := "manual CLI snapshot"
		if len(args) >= 3 {
			note = strings.Join(args[2:], " ")
		}
		snap, err := app.Escape.CreateSnapshot(args[1], note)
		must(err)
		printJSON(snap)
	case "snapshots":
		instID := ""
		if len(args) >= 2 {
			instID = args[1]
		}
		printJSON(app.Store.ListSnapshots(instID))
	case "rollback":
		requireArg(args, 2, "umbramux app rollback <snapshot-id>")
		snap, err := app.Escape.Rollback(args[1])
		must(err)
		printJSON(snap)
	case "reset":
		requireArg(args, 2, "umbramux app reset <instance-id>")
		must(app.Escape.ResetDefault(args[1]))
		fmt.Println("reset to official defaults:", args[1])
	case "env":
		requireArg(args, 2, "umbramux app env <instance-id> [KEY=VAL ...]")
		env, err := app.Escape.GetEnv(args[1])
		must(err)
		if len(args) > 2 {
			for _, kv := range args[2:] {
				k, v, ok := strings.Cut(kv, "=")
				if ok {
					env[k] = v
				}
			}
			env, err = app.Escape.SetEnv(args[1], env)
			must(err)
		}
		printJSON(env)
	default:
		log.Fatalf("unknown escape subcommand %q", args[0])
	}
}

func runLegacyCmd(app *App, args []string) {
	if len(args) == 0 {
		log.Fatal("usage: umbramux node <analyze|convert|import|import-db> ...")
	}
	switch args[0] {
	case "analyze":
		requireArg(args, 3, "umbramux node analyze <core-type> <file.json>")
		raw, err := os.ReadFile(args[2])
		must(err)
		warns, err := legacy.AnalyzeConfig(args[1], string(raw))
		must(err)
		printJSON(warns)
	case "convert":
		requireArg(args, 4, "umbramux node convert <from-core> <to-core> <file.json>")
		raw, err := os.ReadFile(args[3])
		must(err)
		rep, err := legacy.Convert(args[1], args[2], string(raw))
		must(err)
		printJSON(rep)
	case "import":
		requireArg(args, 3, "umbramux node import <x-ui|3x-ui|v2-ui> <export.json> [server-ip]")
		raw, err := os.ReadFile(args[2])
		must(err)
		addr := ""
		if len(args) >= 4 {
			addr = args[3]
		}
		res, err := legacy.ImportLegacyInbounds(args[1], string(raw), addr)
		must(err)
		printJSON(res)
	case "import-db":
		requireArg(args, 2, "umbramux node import-db <x-ui.db> [server-ip] [--save]")
		dbPath := args[1]
		addr := ""
		save := false
		for _, a := range args[2:] {
			if a == "--save" {
				save = true
			} else if addr == "" {
				addr = a
			}
		}
		res, err := legacy.ImportSQLiteDB(context.Background(), app.Orch.Runner(), app.Cfg.GetDockerBin(), dbPath, addr)
		must(err)
		if save {
			for _, n := range res.Nodes {
				_ = app.Store.UpsertNode(n)
			}
		}
		printJSON(res)
	default:
		log.Fatalf("unknown legacy subcommand %q", args[0])
	}
}

func runCertCmd(app *App, args []string) {
	if len(args) == 0 || args[0] == "list" {
		printJSON(app.Certs.ListWithStatus())
		return
	}
	switch args[0] {
	case "acme":
		fs := flag.NewFlagSet("cert acme", flag.ExitOnError)
		email := fs.String("email", "", "ACME account email")
		alt := fs.String("alt", "", "Comma-separated alt/wildcard SAN domains (e.g. *.example.com,*.v2.example.com)")
		chal := fs.String("challenge", "", "Challenge mode: webroot, standalone, dns")
		dnsProv := fs.String("dns", "", "DNS provider (e.g. dns_cf)")
		server := fs.String("server", "letsencrypt", "CA server: letsencrypt or zerossl")
		staging := fs.Bool("staging", false, "Use staging CA")
		envMap := kvFlagMap{}
		fs.Var(&envMap, "env", "DNS API environment variable KEY=VAL (repeatable)")
		requireArg(args, 2, "umbramux cert acme <domain> [--alt '*.example.com'] [--email ...] [--challenge webroot|standalone|dns] [--dns dns_cf] [--env KEY=VAL]")
		domain := args[1]
		_ = fs.Parse(args[2:])
		var altDomains []string
		for _, a := range strings.Split(*alt, ",") {
			if s := strings.TrimSpace(a); s != "" {
				altDomains = append(altDomains, s)
			}
		}
		cert, out, err := app.Certs.IssueACME(context.Background(), certs.ACMERequest{
			Domain:      domain,
			AltDomains:  altDomains,
			Email:       *email,
			Challenge:   *chal,
			DNSProvider: *dnsProv,
			Env:         map[string]string(envMap),
			Server:      *server,
			Staging:     *staging,
		})
		must(err)
		printJSON(map[string]any{"certificate": cert, "output": out})
	case "resolve":
		requireArg(args, 2, "umbramux cert resolve <host>")
		res, _ := app.Certs.ResolveForHost(args[1])
		printJSON(res)
	case "upload":
		requireArg(args, 4, "umbramux cert upload <domain> <fullchain.pem> <privkey.pem>")
		certPEM, err := os.ReadFile(args[2])
		must(err)
		keyPEM, err := os.ReadFile(args[3])
		must(err)
		cert, err := app.Certs.UploadCustom(args[1], string(certPEM), string(keyPEM))
		must(err)
		printJSON(cert)
	case "renew":
		rep := app.Certs.RenewDue(context.Background(), 30)
		printJSON(rep)
	default:
		log.Fatalf("unknown cert subcommand %q", args[0])
	}
}

func runSNICmd(app *App, args []string) {
	if len(args) == 0 || args[0] == "list" {
		printJSON(app.Store.ListSNIRoutes())
		return
	}
	switch args[0] {
	case "add":
		requireArg(args, 4, "umbramux port sni add <domain> <target-type> <target>")
		route := model.SNIRoute{
			ID:         "sni-" + config.RandomHex(4),
			Domain:     args[1],
			Port:       443,
			TargetType: args[2],
			Target:     args[3],
			Enabled:    true,
		}
		must(app.Store.UpsertSNIRoute(route))
		printJSON(route)
	case "rm":
		requireArg(args, 2, "umbramux port sni rm <route-id>")
		must(app.Store.DeleteSNIRoute(args[1]))
		fmt.Println("deleted:", args[1])
	case "sync":
		reload := len(args) > 1 && args[1] == "--reload"
		res, err := app.Ingress.SyncNginxRouter(context.Background(), "", reload)
		must(err)
		printJSON(res)
	default:
		log.Fatalf("unknown sni subcommand %q", args[0])
	}
}

func runWebrootCmd(app *App, args []string) {
	if len(args) == 0 || args[0] == "templates" {
		printJSON(app.Ingress.Templates())
		return
	}
	switch args[0] {
	case "apply":
		requireArg(args, 2, "umbramux port webroot apply <corporate-cloud|tech-blog|minimal-studio> [site-title]")
		title := ""
		if len(args) >= 3 {
			title = strings.Join(args[2:], " ")
		}
		out, err := app.Ingress.ApplyTemplate(args[1], title)
		must(err)
		fmt.Println("applied template to:", out)
	case "files":
		files, err := app.Ingress.ListWebrootFiles()
		must(err)
		printJSON(files)
	default:
		log.Fatalf("unknown webroot subcommand %q", args[0])
	}
}

func runRuntimeCmd(app *App, args []string) {
	if len(args) == 0 {
		log.Fatal("usage: umbramux app <build|cron-list|cron-add|cron-run|cron-rm> ...")
	}
	switch args[0] {
	case "build":
		requireArg(args, 2, "umbramux app build <instance-id>")
		res, err := app.Runtime.BuildInstance(context.Background(), args[1])
		must(err)
		printJSON(res)
	case "cron-list":
		requireArg(args, 2, "umbramux app cron-list <instance-id>")
		inst, ok := app.Store.GetInstance(args[1])
		if !ok {
			log.Fatalf("instance %q not found", args[1])
		}
		printJSON(inst.CronJobs)
	case "cron-add":
		requireArg(args, 4, "umbramux app cron-add <instance-id> '<cron-expr>' <cmd...>")
		job, err := app.Runtime.AddCronJob(args[1], model.CronJob{
			Schedule: args[2],
			Command:  args[3:],
			Enabled:  true,
		})
		must(err)
		printJSON(job)
	case "cron-run":
		requireArg(args, 3, "umbramux app cron-run <instance-id> <job-id>")
		res, err := app.Runtime.RunCronNow(context.Background(), args[1], args[2])
		must(err)
		printJSON(res)
	case "cron-rm":
		requireArg(args, 3, "umbramux app cron-rm <instance-id> <job-id>")
		must(app.Runtime.DeleteCronJob(args[1], args[2]))
		fmt.Println("deleted cron job:", args[2])
	default:
		log.Fatalf("unknown runtime subcommand %q", args[0])
	}
}

func runExportCmd(app *App, args []string) {
	if len(args) >= 1 && args[0] == "qr" {
		nodes := app.Store.ListNodes()
		if len(nodes) == 0 {
			fmt.Println("no nodes found")
			return
		}
		targetID := ""
		if len(args) >= 2 {
			targetID = args[1]
		}
		for _, n := range nodes {
			if targetID != "" && n.ID != targetID && n.Tag != targetID {
				continue
			}
			link, err := exporter.ShareLink(n)
			must(err)
			qr, err := qrcode.Encode(link)
			must(err)
			fmt.Printf("=== %s (%s) ===\n%s\n%s\n", n.Tag, n.ID, link, qr.ToTerminal())
		}
		return
	}
	format := "raw"
	if len(args) >= 1 && args[0] == "sub" {
		if len(args) >= 2 {
			format = args[1]
		} else {
			format = "v2rayn"
		}
	} else if len(args) >= 1 && args[0] != "links" {
		format = args[0]
	}
	_, body, err := exporter.RenderSubscription(format, app.Store.ListNodes())
	must(err)
	fmt.Print(body)
}

func runDockerCmd(app *App, args []string) {
	if len(args) == 0 {
		log.Fatal("usage: umbramux app <containers|targets|add-image|add-compose|sandbox|sandboxes|shell|images|pull|rmi|prune|networks|volumes|df|exec>")
	}
	ctx := context.Background()
	switch args[0] {
	case "containers":
		list, err := app.Orch.ListContainers(ctx, true)
		must(err)
		printJSON(list)
	case "targets":
		printJSON(app.Orch.InternalTargets())
	case "add-image":
		requireArg(args, 2, "umbramux app add-image <image:tag> [--name app] [--internal-port 8080] [--desc ...]")
		img := args[1]
		fs := flag.NewFlagSet("docker add-image", flag.ExitOnError)
		name := fs.String("name", "", "Instance name")
		iport := fs.Int("internal-port", 80, "Internal container port on umbramux-net")
		desc := fs.String("desc", "", "App description")
		_ = fs.Parse(args[2:])
		inst, err := app.Orch.CreateCustomImage(docker.CustomImageRequest{
			Name: *name, Image: img, InternalPort: *iport, Description: *desc,
		})
		must(err)
		printJSON(inst)
	case "add-compose":
		requireArg(args, 3, "umbramux app add-compose <name> <docker-compose.yml> [--internal-port 80]")
		raw, err := os.ReadFile(args[2])
		must(err)
		fs := flag.NewFlagSet("docker add-compose", flag.ExitOnError)
		iport := fs.Int("internal-port", 80, "Primary internal port on umbramux-net")
		desc := fs.String("desc", "", "Project description")
		_ = fs.Parse(args[3:])
		inst, err := app.Orch.CreateCustomCompose(docker.CustomComposeRequest{
			Name: args[1], ComposeYAML: string(raw), InternalPort: *iport, Description: *desc,
		})
		must(err)
		printJSON(inst)
	case "images":
		list, err := app.Orch.ListImages(ctx)
		must(err)
		printJSON(list)
	case "pull":
		requireArg(args, 2, "umbramux app pull <image:tag>")
		out, err := app.Orch.PullImage(ctx, args[1])
		must(err)
		fmt.Println(out)
	case "rmi":
		requireArg(args, 2, "umbramux app rmi <image-ref> [--force]")
		force := len(args) > 2 && args[2] == "--force"
		out, err := app.Orch.RemoveImage(ctx, args[1], force)
		must(err)
		fmt.Println(out)
	case "prune":
		out, err := app.Orch.PruneImages(ctx)
		must(err)
		fmt.Println(out)
	case "networks":
		list, err := app.Orch.ListNetworks(ctx)
		must(err)
		printJSON(list)
	case "volumes":
		list, err := app.Orch.ListVolumes(ctx)
		must(err)
		printJSON(list)
	case "df":
		out, err := app.Orch.DiskUsage(ctx)
		must(err)
		fmt.Println(out)
	case "exec":
		requireArg(args, 3, "umbramux app exec <instance-or-container> <cmd...>")
		out, err := app.Orch.ExecOnce(ctx, args[1], args[2:])
		must(err)
		fmt.Println(out)
	case "shell", "sh":
		requireArg(args, 2, "umbramux app shell <instance-or-container> [bash|sh]")
		cname, _, err := app.Orch.ResolveContainerTarget(args[1])
		must(err)
		prefShell := ""
		if len(args) >= 3 {
			prefShell = args[2]
		}
		execArgs := docker.BuildInteractiveShellArgs(cname, prefShell)
		dockerBin := app.Cfg.GetDockerBin()
		fmt.Fprintf(os.Stderr, "[Umbramux] Zero-sshd native container shell -> %s %s\n", dockerBin, strings.Join(execArgs, " "))
		cmd := exec.Command(dockerBin, execArgs...)
		cmd.Stdin = os.Stdin
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) {
				os.Exit(exitErr.ExitCode())
			}
			must(err)
		}
	case "sandboxes":
		printJSON(app.Orch.SandboxCatalog())
	case "sandbox":
		fs := flag.NewFlagSet("app sandbox", flag.ExitOnError)
		name := fs.String("name", "", "Sandbox instance name (blank = auto)")
		distro := fs.String("distro", "debian", "Base Linux distro: debian | ubuntu | alpine")
		tag := fs.String("tag", "", "Optional image tag override")
		iport := fs.Int("port", 8080, "Internal service port on umbramux-net")
		desc := fs.String("desc", "", "Short description")
		pkgsCSV := fs.String("packages", "", "Comma-separated packages to install on first boot (e.g. curl,ca-certificates)")
		autoStart := fs.Bool("start", false, "Start sandbox container immediately after creation")
		_ = fs.Parse(args[1:])
		var pkgs []string
		for _, p := range strings.Split(*pkgsCSV, ",") {
			if p = strings.TrimSpace(p); p != "" {
				pkgs = append(pkgs, p)
			}
		}
		inst, err := app.Orch.CreateLinuxSandbox(docker.SandboxRequest{
			Name:         *name,
			Distro:       *distro,
			Tag:          *tag,
			InternalPort: *iport,
			Description:  *desc,
			InitPackages: pkgs,
		})
		must(err)
		startOut := ""
		if *autoStart {
			out, sErr := app.Orch.Start(ctx, inst.ID)
			must(sErr)
			startOut = strings.TrimSpace(out)
			if refreshed, ok := app.Store.GetInstance(inst.ID); ok {
				inst = refreshed
			}
		}
		info, _ := app.Orch.ContainerShellInfo(inst.ID)
		printJSON(map[string]any{
			"instance":     inst,
			"shell":        info,
			"start_output": startOut,
		})
	default:
		log.Fatalf("unknown docker subcommand %q", args[0])
	}
}
