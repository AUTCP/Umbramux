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
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/engine"
	"github.com/umbramux/umbramux/umbramux-core/portd"
)

func main() {
	var dataDir string
	var bindHost string
	var ipcEndpoint string
	var syncInterval time.Duration

	flag.StringVar(&dataDir, "data-dir", "", "Umbramux data directory (default: /opt/umbramux on Linux, ./data on Windows)")
	flag.StringVar(&bindHost, "bind", "", "Optional bind host override (default: all interfaces)")
	flag.StringVar(&ipcEndpoint, "ipc", "", "IPC control endpoint (default: <data-dir>/run/portd.sock or tcp://...)")
	flag.DurationVar(&syncInterval, "sync-interval", 5*time.Second, "Background port policy reconciliation interval")
	flag.Parse()

	args := flag.Args()
	sub := "serve"
	if len(args) > 0 {
		sub = args[0]
	}

	switch sub {
	case "version", "-v", "--version":
		if len(args) > 1 && args[1] == "--json" {
			printJSON(map[string]any{
				"component":        contract.CompUmbramuxCore,
				"binary":           contract.BinPortd,
				"version":          contract.Master,
				"build_date":       contract.BuildDate,
				"display_version":  contract.DisplayVersion(),
				"contract_version": contract.ContractVersion,
			})
			return
		}
		fmt.Printf("umbramux-portd (%s) %s [Contract v%s]\n", contract.CompUmbramuxCore, contract.DisplayVersion(), contract.ContractVersion)
		return
	case "help", "-h", "--help":
		fmt.Printf("umbramux-portd %s — Host-Native Pure-Go L4 Outer Port Router (runs strictly OUTSIDE Docker)\n", contract.DisplayVersion())
		fmt.Println("Usage: umbramux-portd [--data-dir DIR] [--bind HOST] [--ipc ENDPOINT] [serve|status|sync|version]")
		return
	}

	if len(args) > 1 {
		subFS := flag.NewFlagSet(sub, flag.ExitOnError)
		subFS.StringVar(&dataDir, "data-dir", dataDir, "Umbramux data directory")
		subFS.StringVar(&bindHost, "bind", bindHost, "Optional bind host override")
		subFS.StringVar(&ipcEndpoint, "ipc", ipcEndpoint, "IPC control endpoint")
		subFS.DurationVar(&syncInterval, "sync-interval", syncInterval, "Background port policy reconciliation interval")
		_ = subFS.Parse(args[1:])
	}

	eng, err := engine.Open(dataDir)
	if err != nil {
		log.Fatalf("umbramux-portd init failed: %v", err)
	}
	ep := strings.TrimSpace(ipcEndpoint)
	if ep == "" {
		ep = eng.Loader.Layout.PortdSocketPath()
	}

	switch sub {
	case "status":
		c := portd.NewClientWithConfig(ep, eng.Cfg)
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		st, err := c.Status(ctx)
		if err != nil {
			log.Fatalf("query umbramux-portd (%s) failed: %v", ep, err)
		}
		printJSON(st)
		return
	case "sync":
		c := portd.NewClientWithConfig(ep, eng.Cfg)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := c.Sync(ctx); err != nil {
			log.Fatalf("sync umbramux-portd (%s) failed: %v", ep, err)
		}
		st, _ := c.Status(ctx)
		printJSON(st)
		return
	case "serve":
		runServe(eng, bindHost, ep, syncInterval)
	default:
		log.Fatalf("unknown umbramux-portd command %q (use serve, status, sync, version)", sub)
	}
}

func runServe(eng *engine.Engine, bindHost, ipcEndpoint string, syncInterval time.Duration) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := eng.PortMgr.StartOuterRouter(ctx, bindHost); err != nil {
		log.Printf("WARN: umbramux-portd started with partial listener bind errors: %v", err)
	} else {
		st := eng.PortMgr.OuterStatus()
		log.Printf("umbramux-portd %s active (engine=%s, listeners=%d)", contract.DisplayVersion(), st.Engine, len(st.Listeners))
	}
	defer eng.PortMgr.StopOuterRouter()

	go func() {
		var enabledHops int
		for _, h := range eng.PortMgr.ListPortHopping() {
			if h.Enabled {
				enabledHops++
			}
		}
		if enabledHops > 0 {
			bootCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
			defer cancel()
			if res, err := eng.PortMgr.ApplyPortHopping(bootCtx); err != nil {
				log.Printf("WARN: umbramux-portd boot NAT port-hopping restore skipped/failed: %v", err)
			} else {
				log.Printf("umbramux-portd restored %d Kernel NAT port-hopping rule(s) via %s", res.AppliedRules, res.Backend)
			}
		}
	}()

	var ipcSrv *portd.Server
	if ipcEndpoint != "" && !strings.EqualFold(ipcEndpoint, "none") {
		ipcSrv = portd.NewServer(eng.PortMgr, eng.Cfg.GetAPIToken())
		ipcSrv.SetConfig(eng.Cfg)
		ln, err := ipcSrv.Listen(ipcEndpoint)
		if err != nil {
			log.Printf("WARN: umbramux-portd failed to bind IPC endpoint %s: %v", ipcEndpoint, err)
			ipcSrv = nil
		} else {
			go func() {
				log.Printf("umbramux-portd IPC control server listening on %s", ln.Addr().String())
				if sErr := ipcSrv.Serve(); sErr != nil && sErr != http.ErrServerClosed {
					log.Printf("WARN: umbramux-portd IPC server stopped: %v", sErr)
				}
			}()
		}
	}

	if syncInterval <= 0 {
		syncInterval = 5 * time.Second
	}
	go func() {
		ticker := time.NewTicker(syncInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_ = eng.PortMgr.SyncOuterRouter(ctx)
			}
		}
	}()

	<-ctx.Done()
	log.Println("Shutting down umbramux-portd...")
	if ipcSrv != nil {
		shutCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_ = ipcSrv.Shutdown(shutCtx)
		cancel()
		netw, addr := contract.ParseEndpoint(ipcEndpoint)
		if netw == "unix" && runtime.GOOS != "windows" {
			_ = os.Remove(addr)
		}
	}
}

func printJSON(v any) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}
