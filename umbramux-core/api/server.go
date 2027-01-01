package api

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"

	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/appstore"
	"github.com/umbramux/umbramux/umbramux-core/certs"
	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/docker"
	"github.com/umbramux/umbramux/umbramux-core/escapehatch"
	"github.com/umbramux/umbramux/umbramux-core/exporter"
	"github.com/umbramux/umbramux/umbramux-core/ingress"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/monitor"
	"github.com/umbramux/umbramux/umbramux-core/portmgr"
	"github.com/umbramux/umbramux/umbramux-core/recipes"
	"github.com/umbramux/umbramux/umbramux-core/registry"
	umbramuxruntime "github.com/umbramux/umbramux/umbramux-core/runtime"
	"github.com/umbramux/umbramux/umbramux-core/spec"
	"github.com/umbramux/umbramux/umbramux-core/store"
	"github.com/umbramux/umbramux/umbramux-core/traffic"
)

type ctxKeyLocalIPC struct{}

func WithLocalIPCAuth(next http.Handler, cfg *config.Config) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if cfg != nil {
			if auth := strings.TrimSpace(r.Header.Get("Authorization")); len(auth) >= 7 && strings.EqualFold(auth[:7], "Bearer ") {
				tok := strings.TrimSpace(auth[7:])
				if sec, err := config.LoadOrCreateIPCSecret(cfg.DataDir); err == nil && sec != "" && subtle.ConstantTimeCompare([]byte(tok), []byte(sec)) == 1 {
					r = r.WithContext(context.WithValue(r.Context(), ctxKeyLocalIPC{}, true))
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

type Server struct {
	cfg          *config.Config
	store        *store.Store
	reg          *registry.Registry
	orch         *docker.Orchestrator
	shellMgr     *docker.ShellSessionManager
	escape       *escapehatch.Manager
	recipes      *recipes.Engine
	monitor      *monitor.Collector
	certs        *certs.Manager
	ingress      *ingress.Manager
	portMgr      *portmgr.Manager
	runtime      *umbramuxruntime.Manager
	traffic      *traffic.Manager
	loader       *contract.Loader
	features         FeatureRouter
	appFetcher       *appstore.Fetcher
	localeMu         sync.RWMutex
	localeHTTPClient *http.Client
	localeBaseURL    string
	noticeMu          sync.RWMutex
	noticeHTTPClient  *http.Client
	noticeURL         string
	noticeCached      *announcementCacheEntry
	decoySnapshotMu   sync.RWMutex
	decoySnapshot     *decoySnapshotRecord
	decoyAllowPrivate bool
	ui                http.Handler
	sessions     *sessionStore
	limiter      *loginRateLimiter
	apiLimiter   *loginRateLimiter
	pending2FA   *totpChallengeStore
	totpSetups   *totpSetupStore
	credSigMu    sync.Mutex
	lastCredSig  string
	totpMu       sync.Mutex
	lastTOTPStep int64
}

func NewServer(
	cfg *config.Config,
	st *store.Store,
	reg *registry.Registry,
	orch *docker.Orchestrator,
	esc *escapehatch.Manager,
	rec *recipes.Engine,
	mon *monitor.Collector,
	cm *certs.Manager,
	ing *ingress.Manager,
	pm *portmgr.Manager,
	rt *umbramuxruntime.Manager,
) *Server {
	tm := traffic.NewManager(cfg, st, orch, esc)
	if rt != nil {
		rt.SetTrafficManager(tm)
	}
	dataDir := ""
	if cfg != nil {
		dataDir = cfg.DataDir
	}
	loader := contract.NewLoader(dataDir)
	bridge := NewRPCFeatureBridge(loader, cfg)
	initialCredSig := ""
	if cfg != nil {
		initialCredSig = cfg.CredentialSignature()
	}
	srv := &Server{
		cfg:         cfg,
		store:       st,
		reg:         reg,
		orch:        orch,
		shellMgr:    docker.NewShellSessionManager(orch),
		escape:      esc,
		recipes:     rec,
		monitor:     mon,
		certs:       cm,
		ingress:     ing,
		portMgr:     pm,
		runtime:     rt,
		traffic:     tm,
		loader:      loader,
		features:    bridge,
		appFetcher:  appstore.NewFetcher("umbramux/" + config.Version),
		sessions:    newSessionStore(),
		limiter:     newLoginRateLimiter(),
		apiLimiter:  newAPIRateLimiter(),
		pending2FA:  newTOTPChallengeStore(),
		totpSetups:  newTOTPSetupStore(),
		lastCredSig: initialCredSig,
	}
	bridge.SetOnMutate(srv.syncAfterFeatureMutation)
	return srv
}

func (s *Server) syncAfterFeatureMutation(ctx context.Context) {
	if s.store != nil {
		s.store.ForceReload()
	}
	if s.portMgr != nil {
		_ = s.portMgr.SyncOuterRouter(ctx)
		if s.store != nil {
			if _, hasMid := s.store.GetInstance(portmgr.MidNginxInstanceID); hasMid {
				_, _ = s.portMgr.ApplyMidNginx(ctx, true)
			}
		}
	}
}

func (s *Server) SetTrafficManager(tm *traffic.Manager) {
	if tm != nil {
		s.traffic = tm
		if s.runtime != nil {
			s.runtime.SetTrafficManager(tm)
		}
	}
}

func (s *Server) SetLoader(loader *contract.Loader) {
	if loader != nil {
		s.loader = loader
		if _, isRPC := s.features.(*RPCFeatureBridge); isRPC {
			bridge := NewRPCFeatureBridge(loader, s.cfg)
			bridge.SetOnMutate(s.syncAfterFeatureMutation)
			s.features = bridge
		}
	}
}

func (s *Server) SetFeatureRouter(fr FeatureRouter) {
	if fr != nil {
		s.features = fr
	}
}

func (s *Server) SetUIHandler(h http.Handler) {
	s.ui = h
}

func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.cfg.ReloadIfChanged()
		snap := s.cfg.Snapshot()

		if hasPathTraversal(r.URL.Path) || hasPathTraversal(r.URL.RawPath) {
			s.serveStealthReject(w, r, &snap)
			return
		}

		if r.URL.Path == "/healthz" {
			writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
			return
		}

		subPath := snap.EffectiveSubPath()
		if r.URL.Path == subPath || strings.HasPrefix(r.URL.Path, subPath+"/") {
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				s.serveStealthReject(w, r, &snap)
				return
			}
			rest := strings.Trim(strings.TrimPrefix(r.URL.Path, subPath), "/")
			parts := strings.Split(rest, "/")
			if len(parts) != 2 || parts[1] == "" || !s.cfg.VerifySubToken(parts[0]) {
				s.serveStealthReject(w, r, &snap)
				return
			}
			w.Header().Set("X-Robots-Tag", "noindex, nofollow")
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Referrer-Policy", "no-referrer")
			s.serveSubscription(w, r, parts[1])
			return
		}

		if strings.HasPrefix(r.URL.Path, "/sub/") {
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				s.serveStealthReject(w, r, &snap)
				return
			}
			tok := strings.TrimSpace(r.URL.Query().Get("token"))
			if !s.cfg.VerifySubToken(tok) {
				s.serveStealthReject(w, r, &snap)
				return
			}
			format := strings.Trim(strings.TrimPrefix(r.URL.Path, "/sub/"), "/")
			if format == "" || strings.Contains(format, "/") {
				s.serveStealthReject(w, r, &snap)
				return
			}
			w.Header().Set("X-Robots-Tag", "noindex, nofollow")
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Referrer-Policy", "no-referrer")
			s.serveSubscription(w, r, format)
			return
		}

		panelPath := snap.EffectivePanelPath()
		if r.URL.Path == panelPath {
			if !isAllowedHost(r, snap.AllowedHosts) {
				s.serveStealthReject(w, r, &snap)
				return
			}
			applyPanelSecurityHeaders(w)
			http.Redirect(w, r, panelPath+"/", http.StatusFound)
			return
		}

		if strings.HasPrefix(r.URL.Path, panelPath+"/") {
			if !isAllowedHost(r, snap.AllowedHosts) {
				s.serveStealthReject(w, r, &snap)
				return
			}
			applyPanelSecurityHeaders(w)
			sub := strings.TrimPrefix(r.URL.Path, panelPath)
			if sub == "/Aether-Poem" || sub == "/Aether-Poem/" {
				if r.Method != http.MethodGet && r.Method != http.MethodHead {
					s.serveStealthReject(w, r, &snap)
					return
				}
				if _, _, _, _, ok := s.authenticatePanelRequest(r, &snap); !ok {
					s.serveStealthReject(w, r, &snap)
					return
				}
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'")
				w.WriteHeader(http.StatusOK)
				if r.Method != http.MethodHead {
					_, _ = io.WriteString(w, ingress.RenderAetherPoemHTML("", true))
				}
				return
			}
			if strings.HasPrefix(sub, "/api/") {
				apiRel := strings.Trim(strings.TrimPrefix(sub, "/api/"), "/")
				switch apiRel {
				case "auth/login":
					s.handleAuthLogin(w, r, panelPath)
					return
				case "auth/verify-2fa":
					s.handleAuthVerify2FA(w, r, panelPath)
					return
				case "auth/logout":
					s.handleAuthLogout(w, r, panelPath)
					return
				}
				authMode, sid, scope, boundPeer, ok := s.authenticatePanelRequest(r, &snap)
				if !ok {
					writeErrCode(w, http.StatusUnauthorized, "UNAUTHORIZED", fmt.Errorf("unauthorized"))
					return
				}
				if boundPeer != "" {
					r = r.WithContext(context.WithValue(r.Context(), ctxKeyBoundPeerID{}, boundPeer))
				}
				mapped, valid := mapLevel2APIRoute(apiRel)
				if !s.enforceVerticalPeerPolicy(w, r, apiRel, mapped, &scope) {
					return
				}
				if !enforceTokenScope(w, r, apiRel, mapped, scope) {
					return
				}
				r = r.WithContext(context.WithValue(r.Context(), ctxKeyTokenScope{}, scope))
				if s.handleAdminSecurityRoute(w, r, apiRel, authMode, sid) {
					return
				}
				if !valid {
					writeErr(w, http.StatusNotFound, fmt.Errorf("unknown endpoint"))
					return
				}
				s.dispatchAPI(w, r, mapped, authMode)
				return
			}
			if s.ui == nil {
				s.serveStealthReject(w, r, &snap)
				return
			}
			r2 := r.Clone(r.Context())
			r2.URL.Path = sub
			r2.URL.RawPath = ""
			if sub == "" {
				r2.URL.Path = "/"
			}
			serveUIWithBasePath(w, r2, s.ui, panelPath)
			return
		}

		base := strings.TrimRight(snap.BasePath, "/")
		if base == "" {
			base = "/api/v1"
		}
		var rootRel string
		matchedRootAPI := false
		if strings.HasPrefix(r.URL.Path, base+"/") {
			rootRel = strings.Trim(strings.TrimPrefix(r.URL.Path, base), "/")
			matchedRootAPI = true
		} else if base != "/sys/v1" && strings.HasPrefix(r.URL.Path, "/sys/v1/") {
			rootRel = strings.Trim(strings.TrimPrefix(r.URL.Path, "/sys/v1"), "/")
			matchedRootAPI = true
		}
		if matchedRootAPI {
			authHdr := strings.TrimSpace(r.Header.Get("Authorization"))
			if authHdr == "" {
				s.serveStealthReject(w, r, &snap)
				return
			}
			tok := ""
			if len(authHdr) >= 7 && strings.EqualFold(authHdr[:7], "Bearer ") {
				tok = strings.TrimSpace(authHdr[7:])
			}
			localIPCAuth, _ := r.Context().Value(ctxKeyLocalIPC{}).(bool)
			scope := config.TokenScopeFull
			boundPeer := ""
			authType := "api_key"
			if localIPCAuth {
				authType = "local_ipc"
			} else {
				ip := clientIP(r)
				if s.apiLimiter != nil {
					if allowed, retryAfter := s.apiLimiter.Allow(ip); !allowed {
						secs := int(retryAfter.Seconds()) + 1
						w.Header().Set("Retry-After", fmt.Sprintf("%d", secs))
						writeJSON(w, http.StatusTooManyRequests, map[string]any{
							"error":       "too many failed bearer token attempts, retry later",
							"error_code":  "API_RATE_LIMITED",
							"retry_after": secs,
						})
						return
					}
				}
				sc, tokID, bp, ok := s.cfg.AuthenticateBearerDetail(tok)
				if !ok {
					if s.apiLimiter != nil {
						s.apiLimiter.RecordFailure(ip)
					}
					writeErrCode(w, http.StatusUnauthorized, "UNAUTHORIZED", fmt.Errorf("unauthorized"))
					return
				}
				if s.apiLimiter != nil {
					s.apiLimiter.RecordSuccess(ip)
				}
				scope = sc
				boundPeer = bp
				if tokID != "root" {
					authType = "scoped_token"
				}
			}
			if boundPeer != "" {
				r = r.WithContext(context.WithValue(r.Context(), ctxKeyBoundPeerID{}, boundPeer))
			}
			mapped, valid := mapLevel2APIRoute(rootRel)
			if !s.enforceVerticalPeerPolicy(w, r, rootRel, mapped, &scope) {
				return
			}
			if !enforceTokenScope(w, r, rootRel, mapped, scope) {
				return
			}
			r = r.WithContext(context.WithValue(r.Context(), ctxKeyTokenScope{}, scope))
			if s.handleAdminSecurityRoute(w, r, rootRel, authType, "") {
				return
			}
			if !valid {
				writeErr(w, http.StatusNotFound, fmt.Errorf("unknown endpoint"))
				return
			}
			s.dispatchAPI(w, r, mapped, authType)
			return
		}

		s.serveStealthDecoy(w, r, &snap)
	})
}

func mapLevel2APIRoute(rel string) (string, bool) {
	var stripped string
	var hadDomain bool
	switch {
	case strings.HasPrefix(rel, "core/"):
		stripped = strings.TrimPrefix(rel, "core/")
		hadDomain = true
	case strings.HasPrefix(rel, "features/"):
		stripped = strings.TrimPrefix(rel, "features/")
		hadDomain = true
	case strings.HasPrefix(rel, "admin/"):
		stripped = strings.TrimPrefix(rel, "admin/")
		hadDomain = true
	default:
		stripped = rel
	}

	if hadDomain {
		if stripped == "admin" || strings.HasPrefix(stripped, "admin/") ||
			stripped == "auth" || strings.HasPrefix(stripped, "auth/") ||
			strings.HasPrefix(stripped, "core/") || strings.HasPrefix(stripped, "features/") {
			return "", false
		}
	}
	return stripped, true
}

func (s *Server) authenticatePanelRequest(r *http.Request, snap *config.Config) (string, string, string, string, bool) {
	if ck, err := r.Cookie(sessionCookieName); err == nil {
		sid := strings.TrimSpace(ck.Value)
		if _, ok := s.sessions.Validate(sid, snap.EffectivePanelPath(), snap.PasswordHash); ok {
			return "session", sid, config.TokenScopeFull, "", true
		}
	}
	if auth := strings.TrimSpace(r.Header.Get("Authorization")); len(auth) >= 7 && strings.EqualFold(auth[:7], "Bearer ") {
		tok := strings.TrimSpace(auth[7:])
		if scope, tokID, boundPeer, ok := s.cfg.AuthenticateBearerDetail(tok); ok {
			if tokID == "root" {
				return "api_key", "", scope, "", true
			}
			return "scoped_token", tokID, scope, boundPeer, true
		}
	}
	return "", "", "", "", false
}

func (s *Server) findNode(id string) *model.ProxyNode {
	for _, n := range s.store.ListNodes() {
		if n.ID == id {
			cp := n
			return &cp
		}
	}
	return nil
}

func (s *Server) serveSubscription(w http.ResponseWriter, r *http.Request, format string) {
	format = strings.Trim(format, "/")

	ct, body, err := exporter.RenderSubscription(format, s.store.ListNodes())
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	w.Header().Set("Content-Type", ct)
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = io.WriteString(w, body)
	}
}

func respondAction(w http.ResponseWriter, id, action, out string, err error) {
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"instance": id,
		"action":   action,
		"output":   strings.TrimSpace(out),
	})
}

type strictSpecDecodeError struct {
	err error
}

func (e *strictSpecDecodeError) Error() string { return e.err.Error() }

func isStrictSpecDecodeErr(err error) bool {
	var se *strictSpecDecodeError
	return errors.As(err, &se)
}

func decodeSpecApplyRequest(r *http.Request) (spec.Document, spec.ApplyOptions, error) {
	defer r.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(r.Body, 4*1024*1024))
	if err != nil {
		return spec.Document{}, spec.ApplyOptions{}, err
	}
	var env struct {
		Document           json.RawMessage `json:"document"`
		DryRun             bool            `json:"dry_run"`
		Strict             bool            `json:"strict"`
		PrunePorts         bool            `json:"prune_ports"`
		PruneDomains       bool            `json:"prune_domains"`
		PruneHopping       bool            `json:"prune_hopping"`
		ReconcileWorkloads bool            `json:"reconcile_workloads"`
		Note               string          `json:"note"`
		Reload             *bool           `json:"reload"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return spec.Document{}, spec.ApplyOptions{}, err
	}
	reload := true
	if env.Reload != nil {
		reload = *env.Reload
	}
	strict := env.Strict || strings.EqualFold(r.URL.Query().Get("strict"), "true")
	opts := spec.ApplyOptions{
		DryRun:             env.DryRun,
		Strict:             strict,
		PrunePorts:         env.PrunePorts,
		PruneDomains:       env.PruneDomains,
		PruneHopping:       env.PruneHopping,
		ReconcileWorkloads: env.ReconcileWorkloads,
		Note:               env.Note,
		Reload:             reload,
	}
	docBytes := bytes.TrimSpace(env.Document)
	if len(docBytes) > 0 && string(docBytes) != "null" {
		if strict {
			doc, dErr := spec.DecodeStrictDocument(docBytes)
			if dErr != nil {
				return spec.Document{}, opts, &strictSpecDecodeError{err: dErr}
			}
			return doc, opts, nil
		}
		doc, dErr := spec.Parse(docBytes)
		return doc, opts, dErr
	}
	if strict {
		doc, dErr := spec.DecodeStrictDocument(raw)
		if dErr != nil {
			return spec.Document{}, opts, &strictSpecDecodeError{err: dErr}
		}
		return doc, opts, nil
	}
	doc, dErr := spec.Parse(raw)
	return doc, opts, dErr
}

func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, 4*1024*1024))
	return dec.Decode(dst)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, err error) {
	writeJSON(w, code, map[string]string{"error": err.Error()})
}

func writeErrCode(w http.ResponseWriter, code int, errCode string, err error) {
	writeJSON(w, code, map[string]string{
		"error":      err.Error(),
		"error_code": errCode,
	})
}

func normalizeLang(lang string) string {
	canon := contract.CanonicalLocaleCode(lang)
	if canon == "en-US" {
		return "en"
	}
	return canon
}

func validateRequestedLang(raw string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.EqualFold(trimmed, "clear") || strings.EqualFold(trimmed, "default") {
		return nil
	}
	low := strings.ToLower(trimmed)
	if strings.HasPrefix(low, "custom:") {
		if _, ok := contract.ParseCustomLocaleCode(trimmed); !ok {
			return fmt.Errorf("invalid custom locale identifier %q", raw)
		}
	}
	return nil
}

func effectiveLocaleDir(dataDir, lang string) string {
	canon := contract.CanonicalLocaleCode(lang)
	if _, isCustom := contract.ParseCustomLocaleCode(canon); isCustom {
		_, st := contract.LoadExternalLocalePack(dataDir, canon)
		if st.Dir == "rtl" {
			return "rtl"
		}
		return "ltr"
	}
	return contract.LocaleDir(canon)
}

func (s *Server) dispatchAPI(w http.ResponseWriter, r *http.Request, rel, authMode string) {
	parts := strings.Split(rel, "/")

	if s.maybeProxyMultiVPS(w, r, rel) {
		return
	}
	if s.dispatchSystemAPI(w, r, rel, parts, authMode) {
		return
	}
	if s.dispatchWorkloadsAPI(w, r, rel, parts) {
		return
	}
	if s.dispatchPortsCertsAPI(w, r, rel, parts) {
		return
	}
	if s.dispatchDockerOpsAPI(w, r, rel, parts) {
		return
	}
	writeErr(w, http.StatusNotFound, fmt.Errorf("unknown endpoint: %s %s", r.Method, r.URL.Path))
}
