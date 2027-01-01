package api

import (
	"context"
	"crypto/subtle"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/totp"
)

var (
	strictRemoteTransport = &http.Transport{
		MaxIdleConns:        64,
		MaxIdleConnsPerHost: 16,
		IdleConnTimeout:     60 * time.Second,
		TLSHandshakeTimeout: 8 * time.Second,
	}
	insecureRemoteTransport = &http.Transport{
		MaxIdleConns:        64,
		MaxIdleConnsPerHost: 16,
		IdleConnTimeout:     60 * time.Second,
		TLSHandshakeTimeout: 8 * time.Second,
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: true,
		},
	}
)

func normalizeRemoteAPIURL(raw string) (string, error) {
	u := strings.TrimSpace(raw)
	if u == "" {
		return "", fmt.Errorf("api_url is required")
	}
	parsed, err := url.Parse(u)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", fmt.Errorf("invalid api_url %q (must be http(s)://host[:port])", raw)
	}
	cleanPath := strings.TrimRight(parsed.Path, "/")
	for _, marker := range []string{"/api/v1", "/sys/v1"} {
		if idx := strings.Index(cleanPath, marker); idx >= 0 {
			cleanPath = strings.TrimRight(cleanPath[:idx], "/")
		}
	}
	if strings.HasPrefix(cleanPath, "/p-") {
		cleanPath = ""
	}
	parsed.Path = cleanPath
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return strings.TrimRight(parsed.String(), "/"), nil
}

func (s *Server) syncCredentialsAndUnlockIfChanged() *config.Config {
	s.cfg.ReloadIfChanged()
	snap := s.cfg.Snapshot()
	sig := (&snap).CredentialSignature()
	s.credSigMu.Lock()
	changed := s.lastCredSig != "" && sig != s.lastCredSig
	s.lastCredSig = sig
	s.credSigMu.Unlock()
	if changed {
		s.limiter.ResetAll()
		s.pending2FA.ClearAll()
		s.totpSetups.ClearAll()
		s.totpMu.Lock()
		s.lastTOTPStep = 0
		s.totpMu.Unlock()
	}
	return &snap
}

func (s *Server) refreshCredSig() {
	if s.cfg == nil {
		return
	}
	snap := s.cfg.Snapshot()
	sig := (&snap).CredentialSignature()
	s.credSigMu.Lock()
	s.lastCredSig = sig
	s.credSigMu.Unlock()
}

func (s *Server) verifyTOTPOrRecovery(snap *config.Config, code string) (usedRecovery bool, remRecovery int, ok bool) {
	code = strings.TrimSpace(code)
	if code == "" || snap == nil || !snap.TOTPEnabled || strings.TrimSpace(snap.TOTPSecret) == "" {
		return false, 0, false
	}
	s.totpMu.Lock()
	step, matched := totp.VerifyCode(snap.TOTPSecret, code, time.Now().UTC(), totp.DefaultSkew, s.lastTOTPStep)
	if matched {
		s.lastTOTPStep = step
		s.totpMu.Unlock()
		return false, len(snap.TOTPRecoveryHashes), true
	}
	s.totpMu.Unlock()

	rem, recOK, err := s.cfg.ConsumeTOTPRecoveryCode(code)
	if err == nil && recOK {
		return true, rem, true
	}
	return false, len(snap.TOTPRecoveryHashes), false
}

func (s *Server) issueSessionLoginResponse(w http.ResponseWriter, r *http.Request, panelPath, ip string, snap *config.Config, usedRecovery bool, remRecovery int) {
	s.limiter.RecordSuccess(ip)
	sid := s.sessions.Create(snap.Username, ip, snap.EffectivePanelPath(), snap.PasswordHash, sessionDefaultTTL)
	cookiePath := strings.TrimRight(panelPath, "/") + "/"
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    sid,
		Path:     cookiePath,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Secure:   isSecureCookieRequest(r),
		MaxAge:   int(sessionDefaultTTL.Seconds()),
	})
	resp := map[string]any{
		"ok":                      true,
		"username":                snap.Username,
		"auth_type":               "session",
		"api_key_mask":            snap.GetAPIKeyMask(),
		"panel_path":              snap.EffectivePanelPath(),
		"sub_path":                snap.EffectiveSubPath(),
		"sub_token":               snap.SubToken,
		"allowed_hosts":           snap.AllowedHosts,
		"decoy_mode":              snap.DecoyMode,
		"version":                 config.Version,
		"panel_mode":              snap.PanelMode,
		"edition":                 snap.Edition,
		"language":                snap.Language,
		"ui_language":             snap.GetUILanguage(),
		"cli_language":            snap.GetCLILanguage(),
		"dir":                     contract.LocaleDir(snap.GetUILanguage()),
		"sub_base":                snap.SubBaseURL,
		"totp_enabled":            snap.TOTPEnabled && strings.TrimSpace(snap.TOTPSecret) != "",
		"totp_recovery_remaining": remRecovery,
	}
	if usedRecovery {
		resp["recovery_code_used"] = true
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleAuthLogin(w http.ResponseWriter, r *http.Request, panelPath string) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, fmt.Errorf("use POST"))
		return
	}

	snap := s.syncCredentialsAndUnlockIfChanged()
	ip := clientIP(r)
	if allowed, retryAfter := s.limiter.Allow(ip); !allowed {
		secs := int(retryAfter.Seconds()) + 1
		w.Header().Set("Retry-After", fmt.Sprintf("%d", secs))
		writeJSON(w, http.StatusTooManyRequests, map[string]any{
			"error":       "too many failed login attempts, retry later",
			"error_code":  "LOGIN_RATE_LIMITED",
			"retry_after": secs,
		})
		return
	}
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Token    string `json:"token"`
		TOTPCode string `json:"totp_code"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErrCode(w, http.StatusBadRequest, "INVALID_JSON", err)
		return
	}
	if strings.TrimSpace(body.Token) != "" {
		s.limiter.RecordFailure(ip)
		writeErrCode(w, http.StatusBadRequest, "API_KEY_WEB_LOGIN_DISABLED", fmt.Errorf("api key login disabled on web panel, use username and password"))
		return
	}

	passOK := snap.VerifyPassword(body.Password)
	inUser := strings.ToLower(strings.TrimSpace(body.Username))
	wantUser := strings.ToLower(strings.TrimSpace(snap.Username))
	userOK := inUser != "" && subtle.ConstantTimeCompare([]byte(inUser), []byte(wantUser)) == 1
	ok := userOK && body.Password != "" && passOK
	if !ok {
		locked, remaining, retryAfter := s.limiter.RecordFailure(ip)
		if locked {
			secs := int(retryAfter.Seconds()) + 1
			w.Header().Set("Retry-After", fmt.Sprintf("%d", secs))
			writeJSON(w, http.StatusTooManyRequests, map[string]any{
				"error":       "account login temporarily locked",
				"error_code":  "LOGIN_RATE_LIMITED",
				"retry_after": secs,
			})
			return
		}
		writeJSON(w, http.StatusUnauthorized, map[string]any{
			"error":              "invalid username or password",
			"error_code":         "INVALID_CREDENTIALS",
			"attempts_remaining": remaining,
		})
		return
	}

	if snap.TOTPEnabled && strings.TrimSpace(snap.TOTPSecret) != "" {
		if strings.TrimSpace(body.TOTPCode) != "" {
			usedRec, remRec, totpOK := s.verifyTOTPOrRecovery(snap, body.TOTPCode)
			if !totpOK {
				locked, remaining, retryAfter := s.limiter.RecordFailure(ip)
				if locked {
					secs := int(retryAfter.Seconds()) + 1
					w.Header().Set("Retry-After", fmt.Sprintf("%d", secs))
					writeJSON(w, http.StatusTooManyRequests, map[string]any{
						"error":       "account login temporarily locked",
						"error_code":  "LOGIN_RATE_LIMITED",
						"retry_after": secs,
					})
					return
				}
				writeJSON(w, http.StatusUnauthorized, map[string]any{
					"error":              "invalid 2fa code",
					"error_code":         "TOTP_CODE_INVALID",
					"attempts_remaining": remaining,
				})
				return
			}
			s.issueSessionLoginResponse(w, r, panelPath, ip, snap, usedRec, remRec)
			return
		}
		chal := s.pending2FA.Create(snap.Username, ip, snap.EffectivePanelPath(), snap.PasswordHash)
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":              false,
			"requires_2fa":    true,
			"challenge_token": chal,
			"expires_in":      int(pending2FATTL.Seconds()),
			"username":        snap.Username,
		})
		return
	}

	s.issueSessionLoginResponse(w, r, panelPath, ip, snap, false, len(snap.TOTPRecoveryHashes))
}

func (s *Server) handleAuthVerify2FA(w http.ResponseWriter, r *http.Request, panelPath string) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, fmt.Errorf("use POST"))
		return
	}
	snap := s.syncCredentialsAndUnlockIfChanged()
	ip := clientIP(r)
	if allowed, retryAfter := s.limiter.Allow(ip); !allowed {
		secs := int(retryAfter.Seconds()) + 1
		w.Header().Set("Retry-After", fmt.Sprintf("%d", secs))
		writeJSON(w, http.StatusTooManyRequests, map[string]any{
			"error":       "too many failed login attempts, retry later",
			"error_code":  "LOGIN_RATE_LIMITED",
			"retry_after": secs,
		})
		return
	}
	var body struct {
		ChallengeToken string `json:"challenge_token"`
		Code           string `json:"code"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErrCode(w, http.StatusBadRequest, "INVALID_JSON", err)
		return
	}
	var usedRec bool
	var remRec int
	totpActive := snap.TOTPEnabled && strings.TrimSpace(snap.TOTPSecret) != ""
	validChal, verified, chalRem, exhausted := s.pending2FA.TryAttempt(body.ChallengeToken, ip, snap.EffectivePanelPath(), snap.PasswordHash, func() bool {
		if !totpActive {
			return true
		}
		u, rem, ok := s.verifyTOTPOrRecovery(snap, body.Code)
		usedRec = u
		remRec = rem
		return ok
	})
	if !validChal {
		locked, remaining, retryAfter := s.limiter.RecordFailure(ip)
		if locked {
			secs := int(retryAfter.Seconds()) + 1
			w.Header().Set("Retry-After", fmt.Sprintf("%d", secs))
			writeJSON(w, http.StatusTooManyRequests, map[string]any{
				"error":       "account login temporarily locked",
				"error_code":  "LOGIN_RATE_LIMITED",
				"retry_after": secs,
			})
			return
		}
		writeJSON(w, http.StatusUnauthorized, map[string]any{
			"error":              "2fa challenge expired or invalid",
			"error_code":         "TOTP_CHALLENGE_EXPIRED",
			"challenge_expired":  true,
			"attempts_remaining": remaining,
		})
		return
	}
	if !verified {
		locked, ipRem, retryAfter := s.limiter.RecordFailure(ip)
		if locked {
			secs := int(retryAfter.Seconds()) + 1
			w.Header().Set("Retry-After", fmt.Sprintf("%d", secs))
			writeJSON(w, http.StatusTooManyRequests, map[string]any{
				"error":       "account login temporarily locked",
				"error_code":  "LOGIN_RATE_LIMITED",
				"retry_after": secs,
			})
			return
		}
		minRem := chalRem
		if ipRem < minRem {
			minRem = ipRem
		}
		writeJSON(w, http.StatusUnauthorized, map[string]any{
			"error":              "invalid 2fa code",
			"error_code":         "TOTP_CODE_INVALID",
			"attempts_remaining": minRem,
			"challenge_expired":  exhausted,
		})
		return
	}
	s.issueSessionLoginResponse(w, r, panelPath, ip, snap, usedRec, remRec)
}

func (s *Server) handleAuthLogout(w http.ResponseWriter, r *http.Request, panelPath string) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, fmt.Errorf("use POST"))
		return
	}
	if ck, err := r.Cookie(sessionCookieName); err == nil {
		s.sessions.Revoke(strings.TrimSpace(ck.Value))
	}
	cookiePath := strings.TrimRight(panelPath, "/") + "/"
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     cookiePath,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Secure:   isSecureCookieRequest(r),
		MaxAge:   -1,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func sanitizeServers(list []model.ServerNode) []model.ServerNode {
	out := make([]model.ServerNode, len(list))
	for i, srv := range list {
		srv.HasToken = strings.TrimSpace(srv.APIToken) != "" || srv.IsLocal
		srv.APIToken = ""
		if srv.Role == "" && !srv.IsLocal {
			srv.Role = model.ServerRoleChild
		}
		if srv.DisclosureLevel == "" {
			srv.DisclosureLevel = model.DisclosureNone
		}
		if srv.ReverseControlScope == "" {
			srv.ReverseControlScope = model.ReverseScopeNone
		}
		srv.AllowReverseControl = srv.ReverseControlScope != model.ReverseScopeNone
		out[i] = srv
	}
	return out
}

func (s *Server) localPeerID() string {
	snap := s.cfg.Snapshot()
	if id := strings.TrimSpace(snap.NodeID); id != "" {
		return id
	}
	return "local"
}

func (s *Server) pingRemoteServer(ctx context.Context, srvID string) (map[string]any, error) {
	srv, ok := s.store.GetServer(srvID)
	if !ok {
		return nil, fmt.Errorf("server %q not found", srvID)
	}
	if srv.IsLocal {
		srv.Healthy = true
		srv.LatencyMs = 0
		srv.Version = config.Version
		_ = s.store.UpsertServer(srv)
		return map[string]any{
			"id":         srv.ID,
			"healthy":    true,
			"auth_ok":    true,
			"latency_ms": 0,
			"version":    config.Version,
		}, nil
	}
	baseURL, err := normalizeRemoteAPIURL(srv.APIURL)
	if err != nil {
		return nil, fmt.Errorf("server %q: %w", srv.ID, err)
	}

	client := remoteHTTPClient(srv.InsecureSkipVerify, 6*time.Second)
	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/healthz", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "umbramux-multivps/"+config.Version)
	resp, err := client.Do(req)
	lat := time.Since(start).Milliseconds()
	if err != nil {
		srv.Healthy = false
		srv.LatencyMs = lat
		_ = s.store.UpsertServer(srv)
		return map[string]any{
			"id":         srv.ID,
			"healthy":    false,
			"auth_ok":    false,
			"latency_ms": lat,
			"error":      err.Error(),
		}, nil
	}
	defer resp.Body.Close()

	var payload struct {
		Status  string `json:"status"`
		Version string `json:"version"`
	}
	decErr := json.NewDecoder(io.LimitReader(resp.Body, 64*1024)).Decode(&payload)
	reachOK := resp.StatusCode == http.StatusOK && decErr == nil && payload.Status == "ok"
	if payload.Version != "" {
		srv.Version = payload.Version
	}

	authOK := false
	authErr := ""
	if reachOK {
		if strings.TrimSpace(srv.APIToken) == "" {
			authErr = "remote API token is not configured"
		} else {
			endpoints := []string{baseURL + "/api/v1/health", baseURL + "/api/v1/core/version", baseURL + "/api/v1/auth/me", baseURL + "/sys/v1/auth/me"}
			for _, ep := range endpoints {
				meReq, mErr := http.NewRequestWithContext(ctx, http.MethodGet, ep, nil)
				if mErr != nil {
					authErr = mErr.Error()
					break
				}
				meReq.Header.Set("Authorization", "Bearer "+srv.APIToken)
				meReq.Header.Set("X-Umbramux-Caller-ID", s.localPeerID())
				if model.NormalizeServerRole(srv.Role) == model.ServerRoleMaster {
					meReq.Header.Set("X-Umbramux-Relation", "reverse")
				}
				meReq.Header.Set("User-Agent", "umbramux-multivps/"+config.Version)
				meResp, doErr := client.Do(meReq)
				if doErr != nil {
					authErr = doErr.Error()
					break
				}
				var meBody struct {
					Version   string `json:"version"`
					ErrorCode string `json:"error_code"`
				}
				_ = json.NewDecoder(io.LimitReader(meResp.Body, 16*1024)).Decode(&meBody)
				meResp.Body.Close()
				if meResp.StatusCode == http.StatusOK {
					authOK = true
					authErr = ""
					if meBody.Version != "" {
						srv.Version = meBody.Version
					}
					break
				}
				if meResp.StatusCode == http.StatusForbidden && meBody.ErrorCode == "REVERSE_CONTROL_FORBIDDEN" {
					authErr = "reverse control disabled by master policy (403 REVERSE_CONTROL_FORBIDDEN)"
					break
				}
				if meResp.StatusCode == http.StatusUnauthorized || meResp.StatusCode == http.StatusForbidden {
					authErr = fmt.Sprintf("remote API token verification failed (HTTP %d)", meResp.StatusCode)
					break
				}
				authErr = fmt.Sprintf("remote control endpoint returned HTTP %d (%s)", meResp.StatusCode, ep)
			}
		}
	}

	healthy := reachOK && authOK
	srv.Healthy = healthy
	srv.LatencyMs = lat
	_ = s.store.UpsertServer(srv)
	res := map[string]any{
		"id":         srv.ID,
		"healthy":    healthy,
		"reachable":  reachOK,
		"auth_ok":    authOK,
		"status":     resp.StatusCode,
		"latency_ms": lat,
		"version":    srv.Version,
	}
	if authErr != "" {
		res["error"] = authErr
	}
	return res, nil
}

func (s *Server) maybeProxyMultiVPS(w http.ResponseWriter, r *http.Request, rel string) bool {
	targetID := strings.TrimSpace(r.Header.Get("X-Umbramux-Server"))
	if targetID == "" {
		targetID = strings.TrimSpace(r.URL.Query().Get("server"))
	}
	if targetID == "" || targetID == "local" {
		return false
	}

	if rel == "servers" || strings.HasPrefix(rel, "servers/") || strings.HasPrefix(rel, "auth/") || rel == "admin" || strings.HasPrefix(rel, "admin/") || rel == "languages" || strings.HasPrefix(rel, "languages/") || rel == "theme" || strings.HasPrefix(rel, "theme/") || strings.HasPrefix(rel, "fleet/sub/") || rel == "fleet/batch-apply" || rel == "fleet/certs/distribute" || rel == "console/exec" || rel == "console/commands" {
		return false
	}
	if r.Header.Get("X-Umbramux-Proxied") == "1" {
		writeErrCode(w, http.StatusBadGateway, "PROXY_LOOP_PREVENTED", fmt.Errorf("multi-VPS proxy loop prevented"))
		return true
	}
	if scope := tokenScopeFromContext(r.Context()); scope != config.TokenScopeFull {
		writeErrCode(w, http.StatusForbidden, "FORBIDDEN_SCOPE", fmt.Errorf("token scope %q cannot forward requests to remote servers", scope))
		return true
	}

	srv, ok := s.store.GetServer(targetID)
	if !ok {
		writeErr(w, http.StatusNotFound, fmt.Errorf("remote server %q not found", targetID))
		return true
	}
	if srv.IsLocal {
		return false
	}
	baseURL, err := normalizeRemoteAPIURL(srv.APIURL)
	if err != nil {
		writeErr(w, http.StatusBadGateway, fmt.Errorf("remote server %q: %w", srv.ID, err))
		return true
	}

	q := r.URL.Query()
	q.Del("token")
	q.Del("server")
	targetURL := baseURL + "/api/v1/" + strings.TrimLeft(rel, "/")
	if encoded := q.Encode(); encoded != "" {
		targetURL += "?" + encoded
	}

	isSSE := strings.HasSuffix(rel, "/stream")
	timeout := 45 * time.Second
	if isSSE {
		timeout = 0
	}
	client := remoteHTTPClient(srv.InsecureSkipVerify, timeout)

	outReq, err := http.NewRequestWithContext(r.Context(), r.Method, targetURL, r.Body)
	if err != nil {
		writeErr(w, http.StatusBadGateway, fmt.Errorf("build remote request: %w", err))
		return true
	}
	if ct := r.Header.Get("Content-Type"); ct != "" {
		outReq.Header.Set("Content-Type", ct)
	}
	if accept := r.Header.Get("Accept"); accept != "" {
		outReq.Header.Set("Accept", accept)
	}
	if srv.APIToken != "" {
		outReq.Header.Set("Authorization", "Bearer "+srv.APIToken)
	}
	outReq.Header.Set("X-Umbramux-Proxied", "1")
	outReq.Header.Set("X-Umbramux-Caller-ID", s.localPeerID())
	if model.NormalizeServerRole(srv.Role) == model.ServerRoleMaster {
		outReq.Header.Set("X-Umbramux-Relation", "reverse")
	}
	outReq.Header.Set("User-Agent", "umbramux-multivps/"+config.Version)

	resp, err := client.Do(outReq)
	if err != nil {
		writeErr(w, http.StatusBadGateway, fmt.Errorf("remote VPS %q (%s) unreachable: %w", srv.Name, srv.ID, err))
		return true
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusForbidden {
		rawErr, _ := io.ReadAll(io.LimitReader(resp.Body, 16*1024))
		if strings.Contains(string(rawErr), "REVERSE_CONTROL_FORBIDDEN") || strings.Contains(string(rawErr), "DISCLOSURE_FORBIDDEN") || strings.Contains(string(rawErr), "FORBIDDEN_SCOPE") {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("X-Umbramux-Active-Server", srv.ID)
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write(rawErr)
			return true
		}
		w.Header().Set("X-Umbramux-Active-Server", srv.ID)
		w.Header().Set("X-Umbramux-Remote-Error", "auth")
		writeErr(w, http.StatusBadGateway, fmt.Errorf("remote VPS %q (%s) rejected API token (HTTP 403); update the remote token in Manage VPS", srv.Name, srv.ID))
		return true
	}
	if resp.StatusCode == http.StatusUnauthorized {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 16*1024))
		w.Header().Set("X-Umbramux-Active-Server", srv.ID)
		w.Header().Set("X-Umbramux-Remote-Error", "auth")
		writeErr(w, http.StatusBadGateway, fmt.Errorf("remote VPS %q (%s) rejected API token (HTTP %d); update the remote token in Manage VPS", srv.Name, srv.ID, resp.StatusCode))
		return true
	}

	for _, hdr := range []string{"Content-Type", "Cache-Control", "Content-Disposition", "X-Accel-Buffering"} {
		if v := resp.Header.Get(hdr); v != "" {
			w.Header().Set(hdr, v)
		}
	}
	w.Header().Set("X-Umbramux-Active-Server", srv.ID)
	w.WriteHeader(resp.StatusCode)

	if isSSE {
		if fl, ok := w.(http.Flusher); ok {
			buf := make([]byte, 4096)
			for {
				n, rErr := resp.Body.Read(buf)
				if n > 0 {
					_, _ = w.Write(buf[:n])
					fl.Flush()
				}
				if rErr != nil {
					break
				}
			}
			return true
		}
	}
	_, _ = io.Copy(w, resp.Body)
	return true
}

func remoteHTTPClient(insecure bool, timeout time.Duration) *http.Client {
	tr := strictRemoteTransport
	if insecure {
		tr = insecureRemoteTransport
	}
	return &http.Client{
		Transport: tr,
		Timeout:   timeout,
	}
}
