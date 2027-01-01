package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/api"
	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/engine"
	"github.com/umbramux/umbramux/umbramux-core/spec"
)

func main() {
	var dataDir string
	var listenAddr string
	var portdIPC string
	var coreIPC string
	var uiAssetsDir string
	var configFile string
	var noEmbeddedRouter bool
	var noTLS bool

	flag.StringVar(&dataDir, "data-dir", "", "Umbramux data directory (default: /opt/umbramux on Linux, ./data on Windows)")
	flag.StringVar(&listenAddr, "listen", "", "Override HTTP/HTTPS TCP listen address")
	flag.StringVar(&portdIPC, "portd-ipc", "", "Standalone umbramux-portd IPC endpoint (default: <data-dir>/run/portd.sock)")
	flag.StringVar(&coreIPC, "core-ipc", "", "Local umbramux-core IPC endpoint (default: <data-dir>/run/core.sock, or 'none')")
	flag.StringVar(&uiAssetsDir, "ui-assets", "", "Override external Umbramux static assets directory")
	flag.StringVar(&configFile, "config", "", "Optional declarative core spec JSON file (core/v1)")
	flag.StringVar(&configFile, "c", "", "Shorthand for --config")
	flag.BoolVar(&noEmbeddedRouter, "no-embedded-router", false, "Do not start in-process OuterRouter if standalone umbramux-portd is unavailable")
	flag.BoolVar(&noTLS, "no-tls", false, "Explicitly disable TLS on TCP listener even when panel_tls_tier is enabled")
	flag.Parse()

	args := flag.Args()
	sub := "serve"
	if len(args) > 0 {
		sub = args[0]
	}

	switch sub {
	case "version", "-v", "--version":
		if len(args) > 1 && args[1] == "--json" {
			printJSON(contract.GetManifest())
			return
		}
		fmt.Print(contract.FormatTable("en"))
		return
	case "verify":
		subFS := flag.NewFlagSet("verify", flag.ExitOnError)
		subFS.StringVar(&dataDir, "data-dir", dataDir, "Umbramux data directory")
		_ = subFS.Parse(args[1:])
		layout := contract.NewLayout(dataDir)
		rep := contract.VerifyAll(layout)
		printJSON(rep)
		if !rep.Healthy {
			os.Exit(2)
		}
		return
	case "schema":
		printJSON(spec.JSONSchema())
		return
	case "check", "validate":
		subFS := flag.NewFlagSet(sub, flag.ExitOnError)
		subFS.StringVar(&configFile, "config", configFile, "Declarative spec JSON file")
		subFS.StringVar(&configFile, "c", configFile, "Declarative spec JSON file")
		strict := subFS.Bool("strict", false, "Treat validation warnings as errors")
		_ = subFS.Parse(args[1:])
		if configFile == "" && subFS.NArg() > 0 {
			configFile = subFS.Arg(0)
		}
		if configFile == "" {
			log.Fatal("usage: umbramux-core check -c <spec.json> [--strict]")
		}
		doc, err := spec.LoadFile(configFile)
		if err != nil {
			log.Fatalf("load spec failed: %v", err)
		}
		rep := spec.ValidateWithOptions(doc, spec.ValidateOptions{Strict: *strict})
		printJSON(rep)
		if !rep.Valid {
			os.Exit(1)
		}
		return
	case "export":
		subFS := flag.NewFlagSet("export", flag.ExitOnError)
		subFS.StringVar(&dataDir, "data-dir", dataDir, "Umbramux data directory")
		_ = subFS.Parse(args[1:])
		eng, err := engine.Open(dataDir)
		if err != nil {
			log.Fatalf("umbramux-core init failed: %v", err)
		}
		printJSON(spec.Export(eng.Cfg, eng.Store))
		return
	case "history":
		subFS := flag.NewFlagSet("history", flag.ExitOnError)
		subFS.StringVar(&dataDir, "data-dir", dataDir, "Umbramux data directory")
		_ = subFS.Parse(args[1:])
		eng, err := engine.Open(dataDir)
		if err != nil {
			log.Fatalf("umbramux-core init failed: %v", err)
		}
		list, err := spec.ListSnapshots(eng.Cfg.DataDir)
		if err != nil {
			log.Fatalf("list spec snapshots failed: %v", err)
		}
		printJSON(list)
		return
	case "rollback":
		subFS := flag.NewFlagSet("rollback", flag.ExitOnError)
		subFS.StringVar(&dataDir, "data-dir", dataDir, "Umbramux data directory")
		_ = subFS.Parse(args[1:])
		if subFS.NArg() < 1 {
			log.Fatal("usage: umbramux-core rollback [--data-dir DIR] <snapshot-id>")
		}
		eng, err := engine.Open(dataDir)
		if err != nil {
			log.Fatalf("umbramux-core init failed: %v", err)
		}
		eng.AttachRemotePortd(context.Background(), portdIPC)
		eng.AttachLifecycleHooks(context.Background())
		sum, err := spec.Rollback(context.Background(), eng.Cfg, eng.Store, eng.PortMgr, subFS.Arg(0), true)
		if err != nil {
			log.Fatalf("rollback failed: %v", err)
		}
		printJSON(sum)
		return
	case "apply":
		subFS := flag.NewFlagSet("apply", flag.ExitOnError)
		subFS.StringVar(&dataDir, "data-dir", dataDir, "Umbramux data directory")
		subFS.StringVar(&configFile, "config", configFile, "Declarative spec JSON file")
		subFS.StringVar(&configFile, "c", configFile, "Declarative spec JSON file")
		dryRun := subFS.Bool("dry-run", false, "Validate and diff only without mutating state")
		strict := subFS.Bool("strict", false, "Treat validation warnings as errors")
		prunePorts := subFS.Bool("prune-ports", false, "Delete port policies not listed in spec")
		pruneDomains := subFS.Bool("prune-domains", false, "Delete domain routes not listed in spec")
		pruneHopping := subFS.Bool("prune-hopping", false, "Delete port hopping rules not listed in spec")
		reconcileWL := subFS.Bool("reconcile-workloads", false, "Reconcile declared workloads")
		_ = subFS.Parse(args[1:])
		if configFile == "" && subFS.NArg() > 0 {
			configFile = subFS.Arg(0)
		}
		if configFile == "" {
			log.Fatal("usage: umbramux-core apply -c <spec.json> [--dry-run] [--strict]")
		}
		eng, err := engine.Open(dataDir)
		if err != nil {
			log.Fatalf("umbramux-core init failed: %v", err)
		}
		eng.AttachRemotePortd(context.Background(), portdIPC)
		eng.AttachLifecycleHooks(context.Background())
		doc, err := spec.LoadFile(configFile)
		if err != nil {
			log.Fatalf("load spec failed: %v", err)
		}
		rep, err := spec.Apply(context.Background(), eng.Cfg, eng.Store, eng.PortMgr, doc, spec.ApplyOptions{
			DryRun:             *dryRun,
			Strict:             *strict,
			PrunePorts:         *prunePorts,
			PruneDomains:       *pruneDomains,
			PruneHopping:       *pruneHopping,
			ReconcileWorkloads: *reconcileWL,
			Reload:             !*dryRun,
			Orchestrator:       eng.Orch,
		})
		printJSON(rep)
		if err != nil {
			os.Exit(1)
		}
		return
	case "help", "-h", "--help":
		fmt.Printf("umbramux-core %s — Umbramux System Core Daemon (Docker, Port Policies, Proxy Engine, Certs & Core API)\n", contract.DisplayVersion())
		fmt.Println("Usage: umbramux-core [--data-dir DIR] [-c SPEC.JSON] [--listen ADDR] [--portd-ipc EP] [--ui-assets DIR] [serve|check|schema|export|apply|history|rollback|verify|version]")
		return
	case "serve":
		if len(args) > 1 {
			subFS := flag.NewFlagSet("serve", flag.ExitOnError)
			subFS.StringVar(&dataDir, "data-dir", dataDir, "Umbramux data directory")
			subFS.StringVar(&listenAddr, "listen", listenAddr, "Override HTTP/HTTPS TCP listen address")
			subFS.StringVar(&portdIPC, "portd-ipc", portdIPC, "Standalone umbramux-portd IPC endpoint")
			subFS.StringVar(&coreIPC, "core-ipc", coreIPC, "Local umbramux-core IPC endpoint")
			subFS.StringVar(&uiAssetsDir, "ui-assets", uiAssetsDir, "Override external Umbramux static assets directory")
			subFS.StringVar(&configFile, "config", configFile, "Declarative spec JSON file applied on startup")
			subFS.StringVar(&configFile, "c", configFile, "Declarative spec JSON file applied on startup")
			subFS.BoolVar(&noEmbeddedRouter, "no-embedded-router", noEmbeddedRouter, "Disable embedded OuterRouter fallback")
			subFS.BoolVar(&noTLS, "no-tls", noTLS, "Disable TLS on TCP listener")
			_ = subFS.Parse(args[1:])
		}
		eng, err := engine.Open(dataDir)
		if err != nil {
			log.Fatalf("umbramux-core init failed: %v", err)
		}
		if strings.TrimSpace(configFile) != "" {
			doc, err := spec.LoadFile(configFile)
			if err != nil {
				log.Fatalf("load declarative spec %s failed: %v", configFile, err)
			}
			if _, err := spec.Apply(context.Background(), eng.Cfg, eng.Store, eng.PortMgr, doc, spec.ApplyOptions{
				Reload:       false,
				Note:         "startup spec apply: " + configFile,
				Orchestrator: eng.Orch,
			}); err != nil {
				log.Fatalf("apply declarative spec %s failed: %v", configFile, err)
			}
			log.Printf("umbramux-core applied declarative spec %s", configFile)
		}
		runServe(eng, listenAddr, portdIPC, coreIPC, uiAssetsDir, configFile, noEmbeddedRouter, noTLS)
	default:
		log.Fatalf("unknown umbramux-core command %q (use serve, check, schema, export, apply, history, rollback, verify, version)", sub)
	}
}

func runServe(eng *engine.Engine, listenOverride, portdIPC, coreIPC, uiAssetsDir, configFile string, noEmbeddedRouter, noTLS bool) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if strings.TrimSpace(configFile) != "" {
		watchReloadSignal(ctx, func() {
			doc, err := spec.LoadFile(configFile)
			if err != nil {
				log.Printf("WARN: SIGHUP spec reload failed to read %s: %v", configFile, err)
				return
			}
			rep, err := spec.Apply(ctx, eng.Cfg, eng.Store, eng.PortMgr, doc, spec.ApplyOptions{
				Reload:       true,
				Note:         "SIGHUP reload: " + configFile,
				Orchestrator: eng.Orch,
			})
			if err != nil {
				log.Printf("WARN: SIGHUP spec reload failed (rolled_back=%v): %v", rep.RolledBack, err)
				return
			}
			log.Printf("umbramux-core SIGHUP reloaded %s (snapshot=%s changes=%d)", configFile, rep.SnapshotID, len(rep.Diff.Changes))
		})
	}

	attached := eng.AttachRemotePortd(ctx, portdIPC)
	if !attached {
		wantRetry := strings.TrimSpace(portdIPC) != "" || noEmbeddedRouter
		if !wantRetry {
			if _, statErr := os.Stat(eng.Loader.Layout.PortdSocketPath()); statErr == nil {
				wantRetry = true
			}
		}
		if wantRetry {
			for attempt := 0; attempt < 3 && !attached; attempt++ {
				select {
				case <-ctx.Done():
					return
				case <-time.After(300 * time.Millisecond):
					attached = eng.AttachRemotePortd(ctx, portdIPC)
				}
			}
		}
	}

	if attached {
		log.Printf("umbramux-core %s connected to standalone umbramux-portd via IPC", contract.DisplayVersion())
	} else if !noEmbeddedRouter {
		if err := eng.PortMgr.StartOuterRouter(ctx); err != nil {
			log.Printf("WARN: umbramux-core embedded Host Outer Router started with partial bind errors: %v", err)
		} else {
			st := eng.PortMgr.OuterStatus()
			log.Printf("umbramux-core embedded Host Outer Router (%s) active with %d listener(s)", st.Engine, len(st.Listeners))
		}
		defer eng.PortMgr.StopOuterRouter()

		go restorePortHopping(ctx, eng)
	} else {
		log.Printf("WARN: standalone umbramux-portd not reachable yet (--no-embedded-router); will auto-attach when portd IPC appears")
	}

	eng.AttachLifecycleHooks(ctx)
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if noEmbeddedRouter && !eng.PortMgr.HasRemotePortd() {
					if eng.AttachRemotePortd(ctx, portdIPC) {
						log.Printf("umbramux-core auto-attached to standalone umbramux-portd via IPC")
					}
					continue
				}

				if !eng.PortMgr.HasRemotePortd() && !noEmbeddedRouter {
					_ = eng.PortMgr.SyncOuterRouter(ctx)
				}
			}
		}
	}()

	go eng.Runtime.Start(ctx)

	srv := eng.NewAPIServer()
	if uiHandler, resolvedDir := eng.ExternalUIHandler(uiAssetsDir); uiHandler != nil {
		srv.SetUIHandler(uiHandler)
		log.Printf("umbramux-core mounted external Umbramux assets from %s", resolvedDir)
	} else {
		srv.SetUIHandler(engine.HeadlessLandingHandler(eng.Cfg.BasePath))
		log.Printf("umbramux-core running in standalone headless API mode (no external Umbramux assets found)")
	}
	handler := srv.Handler()

	var coreIPCSrv *http.Server
	coreEP := strings.TrimSpace(coreIPC)
	if coreEP == "" && runtime.GOOS != "windows" {
		coreEP = eng.Loader.Layout.CoreSocketPath()
	}
	if coreEP != "" && !strings.EqualFold(coreEP, "none") {
		if cln, err := contract.ListenIPC(coreEP); err != nil {
			log.Printf("WARN: failed to open umbramux-core IPC socket %s: %v", coreEP, err)
			coreEP = ""
		} else {
			if netw, sockAddr := contract.ParseEndpoint(coreEP); netw == "unix" && runtime.GOOS != "windows" {
				_ = os.Chmod(sockAddr, 0o600)
			}
			coreIPCSrv = &http.Server{Handler: api.WithLocalIPCAuth(handler, eng.Cfg), ReadHeaderTimeout: 10 * time.Second}
			go func() {
				log.Printf("umbramux-core local IPC API listening on %s", cln.Addr().String())
				if err := coreIPCSrv.Serve(cln); err != nil && err != http.ErrServerClosed {
					log.Printf("WARN: umbramux-core IPC server stopped: %v", err)
				}
			}()
		}
	}

	snap := eng.Cfg.Snapshot()
	if snap.PanelMode == config.PanelModeHeadlessCLI && listenOverride == "" {
		log.Printf("umbramux-core %s running in headless_cli mode (external TCP API disabled; local IPC & Cron/ACME active)", contract.DisplayVersion())
		<-ctx.Done()
		shutdownServer(coreIPCSrv, coreEP)
		return
	}

	var panelUnixSrv *http.Server
	panelSock := ""
	if runtime.GOOS != "windows" {
		panelSock = filepath.Join(eng.Cfg.SocketsDir(), "panel.sock")
		if uln, err := contract.ListenIPC(panelSock); err != nil {
			log.Printf("WARN: failed to open panel.sock %s: %v", panelSock, err)
			panelSock = ""
		} else {
			_ = os.Chmod(panelSock, 0o666)
			panelUnixSrv = &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second}
			go func() {
				log.Printf("umbramux-core Unix socket bridge listening on unix:%s", panelSock)
				if err := panelUnixSrv.Serve(uln); err != nil && err != http.ErrServerClosed {
					log.Printf("WARN: panel.sock server stopped: %v", err)
				}
			}()
		}
	}

	bindAddr := strings.TrimSpace(listenOverride)
	if bindAddr == "" {
		bindAddr = eng.Cfg.EffectiveListenAddr()
	}
	httpSrv := &http.Server{
		Addr:              bindAddr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		if eng.Cfg.UsesTLS() && !noTLS {
			certReloader := engine.NewDynamicCertLoader(eng)
			if _, err := certReloader.GetCertificate(nil); err != nil {
				log.Fatalf("prepare panel TLS cert failed: %v", err)
			}
			httpSrv.TLSConfig = &tls.Config{
				MinVersion:     tls.VersionTLS12,
				GetCertificate: certReloader.GetCertificate,
			}
			snap := eng.Cfg.Snapshot()
			log.Printf("umbramux-core %s HTTPS listening on https://%s%s/ (control API: %s | mode=%s tls=%s | dynamic cert reload ON)",
				contract.DisplayVersion(), bindAddr, snap.EffectivePanelPath(), snap.BasePath, snap.PanelMode, snap.PanelTLSTier)
			if err := httpSrv.ListenAndServeTLS("", ""); err != nil && err != http.ErrServerClosed {
				log.Fatalf("HTTPS server failed: %v", err)
			}
			return
		}
		snap := eng.Cfg.Snapshot()
		log.Printf("umbramux-core %s HTTP listening on http://%s%s/ (control API: %s | mode=%s data=%s)",
			contract.DisplayVersion(), bindAddr, snap.EffectivePanelPath(), snap.BasePath, snap.PanelMode, snap.DataDir)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("HTTP server failed: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("Shutting down umbramux-core...")
	shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(shutCtx)
	shutdownServer(coreIPCSrv, coreEP)
	shutdownServer(panelUnixSrv, panelSock)
}

func shutdownServer(srv *http.Server, endpoint string) {
	if srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_ = srv.Shutdown(ctx)
		cancel()
	}
	if endpoint != "" {
		netw, addr := contract.ParseEndpoint(endpoint)
		if netw == "unix" && runtime.GOOS != "windows" {
			_ = os.Remove(addr)
		}
	}
}

func restorePortHopping(ctx context.Context, eng *engine.Engine) {
	var enabledHops int
	for _, h := range eng.PortMgr.ListPortHopping() {
		if h.Enabled {
			enabledHops++
		}
	}
	if enabledHops == 0 {
		return
	}
	bootCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if res, err := eng.PortMgr.ApplyPortHopping(bootCtx); err != nil {
		log.Printf("WARN: boot-time Kernel NAT port-hopping restore skipped/failed: %v", err)
	} else {
		log.Printf("umbramux-core restored %d Kernel NAT port-hopping rule(s) via %s", res.AppliedRules, res.Backend)
	}
}

func printJSON(v any) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}
