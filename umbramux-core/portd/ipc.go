package portd

import (
	"context"
	"crypto/subtle"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/portmgr"
)

type Server struct {
	mgr   *portmgr.Manager
	cfg   *config.Config
	token string
	ln    net.Listener
	srv   *http.Server
}

func NewServer(mgr *portmgr.Manager, token string) *Server {
	return &Server{
		mgr:   mgr,
		token: strings.TrimSpace(token),
	}
}

func (s *Server) SetConfig(cfg *config.Config) {
	s.cfg = cfg
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/rpc/healthz", func(w http.ResponseWriter, r *http.Request) {
		contract.WriteRPCJSON(w, http.StatusOK, map[string]any{
			"status":           "ok",
			"component":        contract.BinPortd,
			"version":          contract.Master,
			"build_date":       contract.BuildDate,
			"contract_version": contract.ContractVersion,
		})
	})
	mux.HandleFunc("/rpc/status", s.withAuth(func(w http.ResponseWriter, r *http.Request) {
		contract.WriteRPCJSON(w, http.StatusOK, s.mgr.OuterStatus())
	}))
	mux.HandleFunc("/rpc/sync", s.withAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			contract.WriteRPCError(w, http.StatusMethodNotAllowed, "use POST")
			return
		}

		s.mgr.ForceReload()
		if err := s.mgr.SyncLocalOuterRouter(r.Context()); err != nil {
			contract.WriteRPCError(w, http.StatusInternalServerError, err.Error())
			return
		}
		contract.WriteRPCJSON(w, http.StatusOK, s.mgr.OuterStatus())
	}))
	mux.HandleFunc("/rpc/debug", s.withAuth(func(w http.ResponseWriter, r *http.Request) {
		contract.WriteRPCJSON(w, http.StatusOK, s.mgr.DebugReport())
	}))
	return mux
}

func (s *Server) activeToken() string {
	if s.cfg != nil {
		s.cfg.ReloadIfChanged()
		if sec, err := config.LoadOrCreateIPCSecret(s.cfg.DataDir); err == nil && sec != "" {
			return sec
		}
		if tok := strings.TrimSpace(s.cfg.GetAPIToken()); tok != "" {
			return tok
		}
	}
	return s.token
}

func (s *Server) withAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		want := s.activeToken()
		auth := strings.TrimSpace(r.Header.Get("Authorization"))
		got := auth
		if len(auth) >= 7 && strings.EqualFold(auth[:7], "Bearer ") {
			got = strings.TrimSpace(auth[7:])
		}
		ok := want == "" && (s.cfg == nil || !s.cfg.HasAPIKey())
		if !ok && want != "" && subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1 {
			ok = true
		}
		if !ok && s.cfg != nil && s.cfg.VerifyToken(got) {
			ok = true
		}
		if !ok {
			contract.WriteRPCError(w, http.StatusUnauthorized, "invalid portd IPC token")
			return
		}
		next(w, r)
	}
}

func (s *Server) Listen(endpoint string) (net.Listener, error) {
	ln, err := contract.ListenIPC(endpoint)
	if err != nil {
		return nil, err
	}
	s.ln = ln
	s.srv = &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	return ln, nil
}

func (s *Server) Serve() error {
	if s.srv == nil || s.ln == nil {
		return fmt.Errorf("portd server not listening")
	}
	return s.srv.Serve(s.ln)
}

func (s *Server) Shutdown(ctx context.Context) error {
	if s.srv == nil {
		return nil
	}
	return s.srv.Shutdown(ctx)
}

type Client struct {
	endpoint string
	cfg      *config.Config
	ipc      *contract.IPCClient
}

func NewClient(endpoint, token string) *Client {
	return &Client{
		endpoint: endpoint,
		ipc:      contract.NewIPCClient(endpoint, 5*time.Second, token),
	}
}

func NewClientWithConfig(endpoint string, cfg *config.Config) *Client {
	tok := ""
	if cfg != nil {
		if sec, err := config.LoadOrCreateIPCSecret(cfg.DataDir); err == nil && sec != "" {
			tok = sec
		} else {
			tok = cfg.GetAPIToken()
		}
	}
	return &Client{
		endpoint: endpoint,
		cfg:      cfg,
		ipc:      contract.NewIPCClient(endpoint, 5*time.Second, tok),
	}
}

func (c *Client) syncToken() {
	if c.cfg != nil {
		c.cfg.ReloadIfChanged()
		if sec, err := config.LoadOrCreateIPCSecret(c.cfg.DataDir); err == nil && sec != "" {
			c.ipc.SetToken(sec)
			return
		}
		c.ipc.SetToken(c.cfg.GetAPIToken())
	}
}

func (c *Client) Ping(ctx context.Context) error {
	var env contract.RPCResponse
	if err := c.ipc.GetJSON(ctx, "/rpc/healthz", &env); err != nil {
		return err
	}
	if env.ContractVersion != "" && env.ContractVersion != contract.ContractVersion {
		return fmt.Errorf("%w: portd v%s, expected v%s", contract.ErrContractMismatch, env.ContractVersion, contract.ContractVersion)
	}
	if !env.OK {
		return fmt.Errorf("portd healthz failed: %s", env.Error)
	}
	return nil
}

func (c *Client) Status(ctx context.Context) (portmgr.OuterRouterStatus, error) {
	c.syncToken()
	var out portmgr.OuterRouterStatus
	err := c.ipc.CallRPC(ctx, "/rpc/status", contract.RPCRequest{Action: "portd.status"}, &out)
	return out, err
}

func (c *Client) Sync(ctx context.Context) error {
	c.syncToken()
	var out portmgr.OuterRouterStatus
	return c.ipc.CallRPC(ctx, "/rpc/sync", contract.RPCRequest{Action: "portd.sync"}, &out)
}
