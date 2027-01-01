package main

import (
	"context"
	"crypto/tls"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"github.com/umbramux/umbramux/cli"
	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/api"
	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/engine"
	featurecompat "github.com/umbramux/umbramux/umbramux-features/router"
	"github.com/umbramux/umbramux/umbramux-features/security"
	"github.com/umbramux/umbramux/webui"
)

func main() {
	var dataDir string
	flag.StringVar(&dataDir, "data-dir", "", "Umbramux data directory (default: /opt/umbramux on Linux, ./data on Windows)")
	flag.Usage = func() {
		fmt.Print(cli.RenderCommandCheatsheet("en"))
	}
	flag.Parse()

	args := flag.Args()
	if cli.ExecuteZeroDep(dataDir, args) {
		return
	}

	app, err := initApp(dataDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "\n[ERR] Umbramux init failed: %v\n", err)
		fmt.Fprintf(os.Stderr, "------------------------------------------------------------------\n")
		fmt.Fprintf(os.Stderr, "  Zero-Dependency Rescue Commands (work even when config/state broken):\n")
		fmt.Fprintf(os.Stderr, "    1. Inspect file paths & JSON health : umbramux rescue\n")
		fmt.Fprintf(os.Stderr, "    2. Quarantine corrupted file safely : umbramux raw reset-config config   (or state)\n")
		fmt.Fprintf(os.Stderr, "    3. Edit underlying file directly    : umbramux raw edit config\n")
		fmt.Fprintf(os.Stderr, "------------------------------------------------------------------\n")
		os.Exit(1)
	}

	cli.DispatchCommand(app, args, func(serveArgs []string) {
		runServe(app, serveArgs)
	})
}

func initApp(dataDir string) (*cli.App, error) {
	eng, err := engine.Open(dataDir)
	if err != nil {
		return nil, err
	}
	if !eng.AttachRemotePortd(context.Background(), "") {
		if _, statErr := os.Stat(eng.Loader.Layout.PortdSocketPath()); statErr == nil {
			for attempt := 0; attempt < 3; attempt++ {
				time.Sleep(250 * time.Millisecond)
				if eng.AttachRemotePortd(context.Background(), "") {
					break
				}
			}
		}
	}
	eng.AttachLifecycleHooks(context.Background())
	sec := security.NewEvaluator(eng.Cfg, eng.Store, eng.Orch, eng.Escape, nil)
	return &cli.App{
		Cfg:      eng.Cfg,
		Store:    eng.Store,
		Reg:      eng.Reg,
		Orch:     eng.Orch,
		Escape:   eng.Escape,
		Recipes:  eng.Recipes,
		Monitor:  eng.Monitor,
		Certs:    eng.Certs,
		Ingress:  eng.Ingress,
		PortMgr:  eng.PortMgr,
		Runtime:  eng.Runtime,
		Features: featurecompat.NewInProcessRouter(eng.Cfg, eng.Store, eng.Orch, sec),
		Traffic:  eng.Traffic,
	}, nil
}

func runServe(app *cli.App, args []string) {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	listen := fs.String("listen", "", "Override HTTP/HTTPS listen address")
	noTLS := fs.Bool("no-tls", false, "Explicitly disable TLS on TCP listener")
	_ = fs.Parse(args)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if app.PortMgr.HasRemotePortd() {
		log.Printf("Umbramux compat daemon connected to standalone umbramux-portd via IPC (skipping embedded OuterRouter)")
	} else {
		if err := app.PortMgr.StartOuterRouter(ctx); err != nil {
			log.Printf("WARN: Host Outer Port Manager started with partial listener errors: %v", err)
		} else {
			st := app.PortMgr.OuterStatus()
			log.Printf("Umbramux Host Outer Port Manager (%s) active with %d listener(s)", st.Engine, len(st.Listeners))
		}
		defer app.PortMgr.StopOuterRouter()

		go func() {
			var enabledHops int
			for _, h := range app.PortMgr.ListPortHopping() {
				if h.Enabled {
					enabledHops++
				}
			}
			if enabledHops > 0 {
				bootCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
				defer cancel()
				if res, err := app.PortMgr.ApplyPortHopping(bootCtx); err != nil {
					log.Printf("WARN: boot-time Kernel NAT port-hopping restore skipped/failed: %v", err)
				} else {
					log.Printf("Umbramux restored %d Kernel NAT port-hopping rule(s) via %s", res.AppliedRules, res.Backend)
				}
			}
		}()
	}

	app.Orch.SetOnRemove(func(_ string) {
		_ = app.PortMgr.SyncOuterRouter(ctx)
		if _, hasMid := app.Store.GetInstance("mid-nginx"); hasMid {
			_, _ = app.PortMgr.ApplyMidNginx(ctx, true)
		}
		_, _ = app.PortMgr.ApplyPortHopping(ctx)
	})
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if !app.PortMgr.HasRemotePortd() {
					_ = app.PortMgr.SyncOuterRouter(ctx)
				}
			}
		}
	}()

	go app.Runtime.Start(ctx)

	snap := app.Cfg.Snapshot()
	srv := api.NewServer(app.Cfg, app.Store, app.Reg, app.Orch, app.Escape, app.Recipes, app.Monitor, app.Certs, app.Ingress, app.PortMgr, app.Runtime)
	srv.SetFeatureRouter(app.Features)
	if app.Traffic != nil {
		srv.SetTrafficManager(app.Traffic)
	}
	uiHandler, uiSrc := webui.HandlerForDataDir(snap.DataDir)
	srv.SetUIHandler(uiHandler)
	log.Printf("Umbramux mounted Web UI handler (source=%s)", uiSrc)
	handler := srv.Handler()

	var coreIPCSrv *http.Server
	coreSock := ""
	if runtime.GOOS != "windows" {
		coreSock = contract.NewLayout(snap.DataDir).CoreSocketPath()
		if cln, cErr := contract.ListenIPC(coreSock); cErr != nil {
			log.Printf("WARN: failed to open core IPC socket %s: %v", coreSock, cErr)
			coreSock = ""
		} else {
			_ = os.Chmod(coreSock, 0o600)
			coreIPCSrv = &http.Server{Handler: api.WithLocalIPCAuth(handler, app.Cfg), ReadHeaderTimeout: 10 * time.Second}
			go func() {
				log.Printf("Umbramux local IPC API listening on %s", cln.Addr().String())
				if err := coreIPCSrv.Serve(cln); err != nil && err != http.ErrServerClosed {
					log.Printf("WARN: core IPC server stopped: %v", err)
				}
			}()
		}
	}

	if snap.PanelMode == config.PanelModeHeadlessCLI && *listen == "" {
		log.Printf("Umbramux %s running in headless_cli mode (external API/UI disabled; local IPC & Cron/ACME active)", contract.DisplayVersion())
		<-ctx.Done()
		log.Println("Shutting down Umbramux daemon...")
		if coreIPCSrv != nil {
			shutCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			_ = coreIPCSrv.Shutdown(shutCtx)
			cancel()
		}
		if coreSock != "" {
			_ = os.Remove(coreSock)
		}
		return
	}

	bindAddr := *listen
	if bindAddr == "" {
		bindAddr = app.Cfg.EffectiveListenAddr()
	}

	httpSrv := &http.Server{
		Addr:              bindAddr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	var unixSrv *http.Server
	var sockPath string
	if runtime.GOOS != "windows" {
		if err := os.MkdirAll(app.Cfg.SocketsDir(), 0o755); err == nil {
			sockPath = filepath.Join(app.Cfg.SocketsDir(), "panel.sock")
			if uln, lErr := contract.ListenIPC(sockPath); lErr != nil {
				log.Printf("WARN: failed to open panel Unix socket %s: %v", sockPath, lErr)
				sockPath = ""
			} else {
				_ = os.Chmod(sockPath, 0o666)
				unixSrv = &http.Server{
					Handler:           handler,
					ReadHeaderTimeout: 10 * time.Second,
				}
				go func() {
					log.Printf("Umbramux %s Unix socket bridge listening on unix:%s", contract.DisplayVersion(), sockPath)
					if err := unixSrv.Serve(uln); err != nil && err != http.ErrServerClosed {
						log.Printf("WARN: panel Unix socket server stopped: %v", err)
					}
				}()
			}
		}
	}

	engView := &engine.Engine{
		Cfg:   app.Cfg,
		Store: app.Store,
		Certs: app.Certs,
	}
	go func() {
		if app.Cfg.UsesTLS() && !*noTLS {
			certReloader := engine.NewDynamicCertLoader(engView)
			if _, err := certReloader.GetCertificate(nil); err != nil {
				log.Fatalf("prepare panel TLS cert failed: %v", err)
			}
			httpSrv.TLSConfig = &tls.Config{
				MinVersion:     tls.VersionTLS12,
				GetCertificate: certReloader.GetCertificate,
			}
			cur := app.Cfg.Snapshot()
			log.Printf("Umbramux %s HTTPS daemon + Web UI listening on https://%s%s/ (control API: %s | mode=%s tls=%s | dynamic cert reload ON)",
				contract.DisplayVersion(), bindAddr, cur.EffectivePanelPath(), cur.BasePath, cur.PanelMode, cur.PanelTLSTier)
			if err := httpSrv.ListenAndServeTLS("", ""); err != nil && err != http.ErrServerClosed {
				log.Fatalf("HTTPS server failed: %v", err)
			}
			return
		}
		cur := app.Cfg.Snapshot()
		log.Printf("Umbramux %s HTTP daemon + Web UI listening on http://%s%s/ (control API: %s | mode=%s data=%s)",
			contract.DisplayVersion(), bindAddr, cur.EffectivePanelPath(), cur.BasePath, cur.PanelMode, cur.DataDir)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server failed: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("Shutting down Umbramux daemon...")
	shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(shutCtx)
	if coreIPCSrv != nil {
		_ = coreIPCSrv.Shutdown(shutCtx)
	}
	if unixSrv != nil {
		_ = unixSrv.Shutdown(shutCtx)
	}
	if coreSock != "" {
		_ = os.Remove(coreSock)
	}
	if sockPath != "" {
		_ = os.Remove(sockPath)
	}
}
