package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/umbramux/umbramux/cli"
	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/api"
	"github.com/umbramux/umbramux/umbramux-core/engine"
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
	layout := contract.NewLayout(dataDir)

	if len(args) > 0 {
		switch args[0] {
		case "export-ui":
			dst := layout.WebUIAssetsDir()
			if len(args) > 1 && strings.TrimSpace(args[1]) != "" {
				dst = args[1]
			}
			n, err := webui.ExportAssets(dst)
			if err != nil {
				log.Fatalf("export-ui failed: %v", err)
			}
			fmt.Printf("exported %d Umbramux UI asset file(s) to %s\n", n, dst)
			return
		case "preview-ui":
			runPreviewUI(layout.RootDir, args[1:])
			return
		}
	}

	if cli.ExecuteZeroDep(dataDir, args) {
		return
	}

	eng, err := engine.Open(dataDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "\n[ERR] um-ui init failed: %v\n", err)
		fmt.Fprintf(os.Stderr, "Zero-Dependency Rescue: umbramux rescue | umbramux raw reset-config config\n")
		os.Exit(1)
	}
	eng.AttachRemotePortd(context.Background(), "")
	eng.AttachLifecycleHooks(context.Background())

	app := &cli.App{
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
		Features: api.NewRPCFeatureBridge(eng.Loader, eng.Cfg),
		Traffic:  eng.Traffic,
	}

	cli.DispatchCommand(app, args, nil)
}

func runPreviewUI(dataDir string, args []string) {
	fs := flag.NewFlagSet("preview-ui", flag.ExitOnError)
	listen := fs.String("listen", "127.0.0.1:18080", "Local preview HTTP listen address")
	assetsDir := fs.String("assets", "", "Optional external Web UI assets directory")
	_ = fs.Parse(args)

	var handler http.Handler
	var src string
	if strings.TrimSpace(*assetsDir) != "" {
		handler = webui.Handler(*assetsDir)
		src = *assetsDir
	} else {
		handler, src = webui.HandlerForDataDir(dataDir)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	srv := &http.Server{Addr: *listen, Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		log.Printf("um-ui %s static preview listening on http://%s/ (source=%s)", contract.DisplayVersion(), *listen, src)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("preview-ui failed: %v", err)
		}
	}()
	<-ctx.Done()
	shutCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutCtx)
}
