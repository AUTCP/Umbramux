package engine

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/api"
	"github.com/umbramux/umbramux/umbramux-core/certs"
	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/docker"
	"github.com/umbramux/umbramux/umbramux-core/escapehatch"
	"github.com/umbramux/umbramux/umbramux-core/ingress"
	"github.com/umbramux/umbramux/umbramux-core/monitor"
	"github.com/umbramux/umbramux/umbramux-core/netutil"
	"github.com/umbramux/umbramux/umbramux-core/portd"
	"github.com/umbramux/umbramux/umbramux-core/portmgr"
	"github.com/umbramux/umbramux/umbramux-core/recipes"
	"github.com/umbramux/umbramux/umbramux-core/registry"
	umbramuxruntime "github.com/umbramux/umbramux/umbramux-core/runtime"
	"github.com/umbramux/umbramux/umbramux-core/store"
	"github.com/umbramux/umbramux/umbramux-core/traffic"
)

type Engine struct {
	Cfg     *config.Config
	Store   *store.Store
	Reg     *registry.Registry
	Orch    *docker.Orchestrator
	Escape  *escapehatch.Manager
	Recipes *recipes.Engine
	Monitor *monitor.Collector
	Certs   *certs.Manager
	Ingress *ingress.Manager
	PortMgr *portmgr.Manager
	Runtime *umbramuxruntime.Manager
	Traffic *traffic.Manager
	Loader  *contract.Loader
}

func Open(dataDir string) (*Engine, error) {
	cfg, err := config.Load(dataDir)
	if err != nil {
		return nil, err
	}
	st, err := store.Open(cfg.DataDir)
	if err != nil {
		return nil, err
	}
	reg := registry.New()
	orch := docker.NewOrchestrator(cfg, st, reg, nil)
	esc := escapehatch.NewManager(st, reg, orch)
	rec := recipes.NewEngine(st, orch)
	mon := monitor.NewCollector(orch)
	cm := certs.NewManager(cfg, st, orch.Runner())
	ing := ingress.NewManager(cfg, st, orch, esc)
	pm := portmgr.NewManager(cfg, st, orch, esc)
	rec.SetPortManager(pm)
	rt := umbramuxruntime.NewManager(cfg, st, orch, cm)
	tm := traffic.NewManager(cfg, st, orch, esc)
	rt.SetTrafficManager(tm)
	loader := contract.NewLoader(cfg.DataDir)

	return &Engine{
		Cfg:     cfg,
		Store:   st,
		Reg:     reg,
		Orch:    orch,
		Escape:  esc,
		Recipes: rec,
		Monitor: mon,
		Certs:   cm,
		Ingress: ing,
		PortMgr: pm,
		Runtime: rt,
		Traffic: tm,
		Loader:  loader,
	}, nil
}

func (e *Engine) NewAPIServer() *api.Server {
	srv := api.NewServer(
		e.Cfg, e.Store, e.Reg, e.Orch, e.Escape,
		e.Recipes, e.Monitor, e.Certs, e.Ingress, e.PortMgr, e.Runtime,
	)
	srv.SetTrafficManager(e.Traffic)
	srv.SetLoader(e.Loader)
	return srv
}

func (e *Engine) AttachRemotePortd(ctx context.Context, endpoint string) bool {
	ep := strings.TrimSpace(endpoint)
	if ep == "" {
		ep = e.Loader.Layout.PortdSocketPath()
	}
	client := portd.NewClientWithConfig(ep, e.Cfg)
	pingCtx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	if err := client.Ping(pingCtx); err != nil {
		return false
	}
	e.PortMgr.SetRemotePortd(client)
	return true
}

func (e *Engine) AttachLifecycleHooks(ctx context.Context) {
	if e.Orch == nil || e.PortMgr == nil {
		return
	}
	e.Orch.SetOnRemove(func(_ string) {
		_ = e.PortMgr.SyncOuterRouter(ctx)
		if _, hasMid := e.Store.GetInstance(portmgr.MidNginxInstanceID); hasMid {
			_, _ = e.PortMgr.ApplyMidNginx(ctx, true)
		}
		_, _ = e.PortMgr.ApplyPortHopping(ctx)
	})
}

func (e *Engine) ResolvePanelTLSPairSafe() (string, string, error) {
	snap := e.Cfg.Snapshot()
	if snap.PanelTLSTier == config.TLSTierDomainACME && snap.PanelTLSDomain != "" {
		if e.Certs != nil {
			if matched, ok := e.Certs.ResolveForHost(snap.PanelTLSDomain); ok && matched.CATrusted {
				return matched.CertPath, matched.KeyPath, nil
			}
		}
		safeDir := netutil.SanitizeHostDir(snap.PanelTLSDomain)
		c := filepath.Join(e.Cfg.CertsDir(), safeDir, "fullchain.pem")
		k := filepath.Join(e.Cfg.CertsDir(), safeDir, "privkey.pem")
		if fileExists(c) && fileExists(k) {
			return c, k, nil
		}
		log.Printf("WARN: domain_acme cert for %s not found yet; falling back to self-signed ECDSA cert", snap.PanelTLSDomain)
	}
	if snap.PanelTLSTier == config.TLSTierIPCert {
		if fileExists(snap.PanelTLSCert) && fileExists(snap.PanelTLSKey) && !strings.HasPrefix(filepath.Base(filepath.Dir(snap.PanelTLSCert)), "panel-") {
			return snap.PanelTLSCert, snap.PanelTLSKey, nil
		}
		targetIP := strings.TrimSpace(snap.PanelTLSDomain)
		if targetIP == "" {
			targetIP = netutil.DetectPublicIP(context.Background())
		}
		if targetIP != "" {
			if e.Certs != nil {
				if matched, ok := e.Certs.ResolveForHost(targetIP); ok && matched.CATrusted {
					return matched.CertPath, matched.KeyPath, nil
				}
			}
			safeDir := netutil.SanitizeHostDir(targetIP)
			c := filepath.Join(e.Cfg.CertsDir(), safeDir, "fullchain.pem")
			k := filepath.Join(e.Cfg.CertsDir(), safeDir, "privkey.pem")
			if fileExists(c) && fileExists(k) {
				return c, k, nil
			}
		}
		log.Printf("WARN: CA-signed IP cert for %s not found yet; falling back to self-signed IP-SAN ECDSA cert", targetIP)
	}

	host := strings.TrimSpace(snap.PanelTLSDomain)

	if fileExists(snap.PanelTLSCert) && fileExists(snap.PanelTLSKey) {
		certDir := filepath.Dir(snap.PanelTLSCert)
		if host == "" {
			return snap.PanelTLSCert, snap.PanelTLSKey, nil
		}
		expectedDir := filepath.Join(e.Cfg.CertsDir(), netutil.SanitizeHostDir("panel-"+host))
		if !strings.HasPrefix(filepath.Base(certDir), "panel-") || filepath.Clean(certDir) == filepath.Clean(expectedDir) {
			return snap.PanelTLSCert, snap.PanelTLSKey, nil
		}
	}
	if host == "" {
		host = netutil.DetectPublicIP(context.Background())
	}
	if host == "" {
		host = "127.0.0.1"
	}
	certPath, keyPath, _, _, err := netutil.EnsureSelfSignedCert(e.Cfg.CertsDir(), "panel-"+host)
	if err != nil {
		return "", "", fmt.Errorf("prepare panel TLS cert: %w", err)
	}
	_ = e.Cfg.Update(func(c *config.Config) error {
		c.PanelTLSCert = certPath
		c.PanelTLSKey = keyPath
		return nil
	})
	return certPath, keyPath, nil
}

func (e *Engine) ResolvePanelTLSPair() (string, string) {
	c, k, err := e.ResolvePanelTLSPairSafe()
	if err != nil {
		log.Printf("ERROR: %v", err)
	}
	return c, k
}

type DynamicCertLoader struct {
	eng      *Engine
	mu       sync.Mutex
	certPath string
	keyPath  string
	certMod  time.Time
	keyMod   time.Time
	cached   *tls.Certificate
}

func NewDynamicCertLoader(eng *Engine) *DynamicCertLoader {
	return &DynamicCertLoader{eng: eng}
}

func (d *DynamicCertLoader) GetCertificate(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.eng.Cfg.ReloadIfChanged()
	snap := d.eng.Cfg.Snapshot()
	if snap.StrictSNI {
		if err := enforceStrictSNI(hello, snap.PanelTLSDomain, snap.AllowedHosts); err != nil {
			return nil, err
		}
	}
	cPath, kPath, err := d.eng.ResolvePanelTLSPairSafe()
	if err != nil {
		if d.cached != nil {
			return d.cached, nil
		}
		return nil, err
	}
	var cMod, kMod time.Time
	if fi, e1 := os.Stat(cPath); e1 == nil {
		cMod = fi.ModTime()
	}
	if fi, e2 := os.Stat(kPath); e2 == nil {
		kMod = fi.ModTime()
	}
	if d.cached != nil && d.certPath == cPath && d.keyPath == kPath && d.certMod.Equal(cMod) && d.keyMod.Equal(kMod) {
		return d.cached, nil
	}
	pair, loadErr := tls.LoadX509KeyPair(cPath, kPath)
	if loadErr != nil {
		if d.cached != nil {
			log.Printf("[tls] reload %s failed (%v); keeping previous cert", cPath, loadErr)
			return d.cached, nil
		}
		return nil, loadErr
	}
	d.certPath, d.keyPath, d.certMod, d.keyMod = cPath, kPath, cMod, kMod
	d.cached = &pair
	return d.cached, nil
}

func enforceStrictSNI(hello *tls.ClientHelloInfo, panelDomain string, allowedHosts []string) error {
	var domains []string
	addDomain := func(raw string) {
		cand := strings.TrimSpace(raw)
		if cand == "" {
			return
		}
		if h, _, err := net.SplitHostPort(cand); err == nil {
			cand = h
		}
		cand = strings.TrimSuffix(strings.Trim(strings.ToLower(cand), "[]"), ".")
		if cand == "" || cand == "localhost" || net.ParseIP(cand) != nil {
			return
		}
		domains = append(domains, cand)
	}
	addDomain(panelDomain)
	for _, h := range allowedHosts {
		addDomain(h)
	}
	if len(domains) == 0 {
		return nil
	}
	sni := ""
	if hello != nil {
		sni = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(hello.ServerName)), ".")
	}
	if sni == "" {
		return errors.New("tls: strict SNI required")
	}
	for _, cand := range domains {
		if sni == cand {
			return nil
		}
		if strings.HasPrefix(cand, "*.") {
			suffix := cand[1:]
			if strings.HasSuffix(sni, suffix) && len(sni) > len(suffix) {
				prefix := strings.TrimSuffix(sni, suffix)
				if !strings.Contains(prefix, ".") {
					return nil
				}
			}
		}
	}
	return errors.New("tls: unrecognized server name")
}

func (e *Engine) ExternalUIHandler(overrideDir string) (http.Handler, string) {
	assetsDir := strings.TrimSpace(overrideDir)
	if assetsDir != "" {
		if !fileExists(filepath.Join(assetsDir, "index.html")) {
			assetsDir = ""
		}
	}
	if assetsDir == "" {
		if resolved, ok := e.Loader.ResolveWebUIAssets(); ok {
			assetsDir = resolved
		}
	}
	if assetsDir == "" {
		return nil, ""
	}
	return StaticDirSPAHandler(assetsDir), assetsDir
}

func StaticDirSPAHandler(assetsDir string) http.Handler {
	fsys := os.DirFS(assetsDir)
	fileServer := http.FileServer(http.FS(fsys))
	indexPath := filepath.Join(assetsDir, "index.html")

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := path.Clean("/" + r.URL.Path)
		if p != "/" {
			trimmed := strings.TrimPrefix(p, "/")
			full := filepath.Join(assetsDir, filepath.FromSlash(trimmed))
			if fi, err := os.Stat(full); err == nil && !fi.IsDir() {
				if strings.HasSuffix(trimmed, ".js") || strings.HasSuffix(trimmed, ".css") || strings.HasSuffix(trimmed, ".json") {
					w.Header().Set("Cache-Control", "no-cache")
				}
				fileServer.ServeHTTP(w, r)
				return
			}
		}
		raw, err := os.ReadFile(indexPath)
		if err != nil {
			http.Error(w, "Umbramux index.html missing", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(raw)
	})
}

func HeadlessLandingHandler(_ string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": "ok",
		})
	})
}

func fileExists(p string) bool {
	if p == "" {
		return false
	}
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}
