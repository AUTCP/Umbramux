package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/engine"
	"github.com/umbramux/umbramux/umbramux-core/netutil"
	"github.com/umbramux/umbramux/umbramux-features/probe"
	"github.com/umbramux/umbramux/umbramux-features/router"
	"github.com/umbramux/umbramux/umbramux-features/security"
)

func main() {
	var dataDir string
	var rpcMode bool

	flag.StringVar(&dataDir, "data-dir", "", "Umbramux data directory (default: /opt/umbramux on Linux, ./data on Windows)")
	flag.BoolVar(&rpcMode, "rpc", false, "Run one JSON RPC request from stdin and write RPCResponse to stdout")
	flag.Parse()

	if rpcMode {
		os.Exit(contract.RunSubprocessHandler(os.Stdin, os.Stdout, func(req contract.RPCRequest) (any, error) {
			dd := strings.TrimSpace(req.DataDir)
			if dd == "" {
				dd = dataDir
			}
			eng, err := engine.Open(dd)
			if err != nil {
				return nil, fmt.Errorf("open umbramux-core engine: %w", err)
			}
			return router.HandleRPC(context.Background(), eng, req)
		}))
	}

	args := flag.Args()
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		printHelp()
		return
	}

	switch args[0] {
	case "version", "-v", "--version":
		if len(args) > 1 && args[1] == "--json" {
			printJSON(map[string]any{
				"component":        contract.CompUmbramuxFeatures,
				"binary":           contract.BinFeatures,
				"version":          contract.Master,
				"build_date":       contract.BuildDate,
				"display_version":  contract.DisplayVersion(),
				"contract_version": contract.ContractVersion,
			})
			return
		}
		fmt.Printf("umbramux-features (%s) %s [Contract v%s]\n", contract.CompUmbramuxFeatures, contract.DisplayVersion(), contract.ContractVersion)
		return
	case "host-audit":
		printJSON(security.ScanHostEnvironment())
		return
	case "bbr":
		if len(args) > 1 && args[1] == "enable" {
			res, err := security.EnableBBR()
			printJSON(res)
			if err != nil {
				os.Exit(1)
			}
			return
		}
		printJSON(security.GetBBRStatus())
		return
	case "sni":
		if len(args) < 2 {
			log.Fatal("usage: umbramux-features sni <domain>")
		}
		printJSON(security.ProbeSNI(context.Background(), args[1]))
		return
	case "wall-check":
		if len(args) < 2 {
			log.Fatal("usage: umbramux-features wall-check <target-ip> [--port 443] [--lang en]")
		}
		fs := flag.NewFlagSet("wall-check", flag.ExitOnError)
		port := fs.Int("port", 443, "Target TCP port")
		lang := fs.String("lang", "en", "Output language")
		_ = fs.Parse(args[2:])
		printJSON(probe.RunLocalWallCheck(context.Background(), args[1], *port, os.Getenv("GLOBALPING_TOKEN"), *lang))
		return
	case "local-probe":
		runLocalProbe(args[1:])
		return
	}

	eng, err := engine.Open(dataDir)
	if err != nil {
		log.Fatalf("umbramux-features init failed: %v", err)
	}
	sec := security.NewEvaluator(eng.Cfg, eng.Store, eng.Orch, eng.Escape, nil)

	switch args[0] {
	case "score":
		offline := len(args) > 1 && args[1] == "--offline"
		printJSON(sec.EvaluateRPRX(context.Background(), offline))
	case "doctor":
		fix := len(args) > 1 && args[1] == "--fix"
		dockerOK := eng.Orch.CheckDocker(context.Background())
		if fix {
			rep, actions, rErr := security.RepairConfig(eng.Cfg, eng.Store, dockerOK)
			printJSON(map[string]any{"report": rep, "actions": actions})
			if rErr != nil || !rep.Healthy {
				os.Exit(2)
			}
			return
		}
		rep := security.DiagnoseConfig(eng.Cfg, eng.Store, dockerOK)
		printJSON(rep)
		if !rep.Healthy {
			os.Exit(2)
		}
	case "harden":
		if len(args) < 2 {
			log.Fatal("usage: umbramux-features harden <panel-localhost|panel-https|ban-cn>")
		}
		switch args[1] {
		case "panel-localhost":
			if err := sec.HardenPanelLocalhost(); err != nil {
				log.Fatal(err)
			}
			fmt.Println("panel locked to 127.0.0.1:", eng.Cfg.ListenAddr)
		case "panel-https":
			cert, _, err := sec.HardenPanelSelfSignedHTTPS(netutil.DetectPublicIP(context.Background()))
			if err != nil {
				log.Fatal(err)
			}
			fmt.Println("panel enabled self-signed HTTPS:", cert)
		case "ban-cn":
			updated, err := sec.HardenBanCN()
			if err != nil {
				log.Fatal(err)
			}
			printJSON(map[string]any{"updated_instances": updated})
		default:
			log.Fatalf("unknown harden target %q", args[1])
		}
	case "probe":
		runProbe(eng, args[1:])
	default:
		log.Fatalf("unknown umbramux-features command %q (run 'umbramux-features help')", args[0])
	}
}

func runProbe(eng *engine.Engine, args []string) {
	if len(args) == 0 || args[0] == "catalog" {
		printJSON(probe.Catalog())
		return
	}
	switch args[0] {
	case "ip-quality", "ip":
		fs := flag.NewFlagSet("probe ip-quality", flag.ExitOnError)
		ip := fs.String("ip", "", "Target IP")
		refresh := fs.Bool("refresh", false, "Bypass 24h local cache")
		_ = fs.Parse(args[1:])
		printJSON(probe.EvaluateIPQuality(context.Background(), *ip, eng.Cfg.CacheDir(), eng.Cfg.GetProbeAPIKeys(), *refresh, eng.Cfg.GetCLILanguage()))
	case "unlock":
		var ids []string
		if len(args) >= 2 {
			ids = strings.Split(args[1], ",")
		}
		printJSON(probe.RunUnlockChecks(context.Background(), ids))
	case "cf-speedtest":
		printJSON(probe.RunCloudflareSpeedtest(context.Background(), eng.Cfg.GetCLILanguage()))
	case "speedtest":
		printJSON(probe.RunSpeedtest(context.Background(), eng.Orch.Runner(), eng.Cfg.GetDockerBin()))
	case "iperf3":
		fs := flag.NewFlagSet("probe iperf3", flag.ExitOnError)
		host := fs.String("host", "", "Target iperf3 server host")
		port := fs.Int("port", 5201, "Target iperf3 server port")
		dur := fs.Int("duration", 5, "Duration in seconds (max 30)")
		rev := fs.Bool("reverse", false, "Reverse mode (-R)")
		_ = fs.Parse(args[1:])
		printJSON(probe.RunIperf3Client(context.Background(), eng.Orch.Runner(), eng.Cfg.GetDockerBin(), *host, *port, *dur, *rev))
	case "external":
		fs := flag.NewFlagSet("probe external", flag.ExitOnError)
		target := fs.String("target", "", "Target IP/host")
		port := fs.Int("port", 443, "Port for TCP probe")
		includeCN := fs.Bool("cn", false, "Include CN probes (requires --confirm-risk)")
		confirm := fs.Bool("confirm-risk", false, "Confirm CN probe OPSEC risk")
		kind := "ping"
		parseFrom := args[1:]
		if len(parseFrom) > 0 && !strings.HasPrefix(parseFrom[0], "-") {
			kind = parseFrom[0]
			parseFrom = parseFrom[1:]
		}
		_ = fs.Parse(parseFrom)
		rep, err := probe.RunExternalProbe(context.Background(), probe.ExternalProbeRequest{
			Target:          *target,
			Type:            kind,
			Port:            *port,
			IncludeChina:    *includeCN,
			ConfirmedRisk:   *confirm,
			GlobalpingToken: eng.Cfg.GetProbeAPIKeys()["globalping"],
			Lang:            eng.Cfg.GetCLILanguage(),
		})
		printJSON(rep)
		if err != nil {
			os.Exit(2)
		}
	case "nexttrace":
		confirm := len(args) >= 2 && args[1] == "--confirm-risk"
		rep, err := probe.RunNextTraceChinaReturn(context.Background(), eng.Orch.Runner(), eng.Cfg.GetDockerBin(), confirm, eng.Cfg.GetCLILanguage())
		printJSON(rep)
		if err != nil {
			os.Exit(2)
		}
	case "cn-ping":
		confirm := len(args) >= 2 && args[1] == "--confirm-risk"
		res, err := probe.RunRiskyChinaPing(context.Background(), eng.Orch.Runner(), confirm)
		printJSON(res)
		if err != nil {
			os.Exit(2)
		}
	default:
		log.Fatalf("unknown probe command %q", args[0])
	}
}

func runLocalProbe(args []string) {
	fs := flag.NewFlagSet("local-probe", flag.ExitOnError)
	listen := fs.String("listen", "127.0.0.1:20539", "Loopback-only listen address")
	lang := fs.String("lang", "en", "Response language")
	token := fs.String("token", "", "Bridge auth token for X-Umbramux-Local-Token (auto-generated if empty)")
	_ = fs.Parse(args)
	if !strings.HasPrefix(*listen, "127.0.0.1:") && !strings.HasPrefix(*listen, "localhost:") && !strings.HasPrefix(*listen, "[::1]:") {
		log.Fatalf("security policy: local-probe MUST bind to loopback only, got %q", *listen)
	}
	bridgeToken := strings.TrimSpace(*token)
	if bridgeToken == "" {
		bridgeToken = config.RandomHex(16)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	srv := &http.Server{
		Addr:              *listen,
		Handler:           probe.LocalProbeBridgeHandlerWithToken(os.Getenv("GLOBALPING_TOKEN"), *lang, bridgeToken),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		log.Printf("umbramux-features %s local-probe bridge listening on http://%s (X-Umbramux-Local-Token: %s)", contract.DisplayVersion(), *listen, bridgeToken)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("local-probe failed: %v", err)
		}
	}()
	<-ctx.Done()
	shutCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutCtx)
}

func printHelp() {
	fmt.Printf("umbramux-features (%s) %s — Optional UI Companion Pack (Exposure Risk Scorer, BBR, Doctor & VPS Diagnostics [80])\n",
		contract.CompUmbramuxFeatures, contract.DisplayVersion())
	fmt.Println("Usage:")
	fmt.Println("  umbramux-features --rpc                                   # Subprocess JSON RPC mode (called by umbramux-core)")
	fmt.Println("  umbramux-features score [--offline]                       # 6-dimension exposure risk score (inspired by RPRX & XTLS community)")
	fmt.Println("  umbramux-features bbr [enable]                            # TCP BBR congestion control status/enable")
	fmt.Println("  umbramux-features doctor [--fix]                          # Config & upgrade conflict doctor")
	fmt.Println("  umbramux-features sni <domain>                            # REALITY SNI TLS 1.3 + H2 probe")
	fmt.Println("  umbramux-features host-audit                              # Host legacy binary/conflict audit")
	fmt.Println("  umbramux-features harden <panel-localhost|panel-https|ban-cn>")
	fmt.Println("  umbramux-features probe <catalog|ip|unlock|external|cf-speedtest|speedtest|nexttrace|cn-ping>")
	fmt.Println("  umbramux-features wall-check <ip> [--port 443]            # Local direct GFW block check")
	fmt.Println("  umbramux-features local-probe [--listen 127.0.0.1:20539]  # Loopback bridge for Web UI wall-check")
	fmt.Println("  umbramux-features version [--json]")
}

func printJSON(v any) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}
