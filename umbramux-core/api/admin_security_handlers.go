package api

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/portmgr"
	"github.com/umbramux/umbramux/umbramux-core/qrcode"
	"github.com/umbramux/umbramux/umbramux-core/totp"
)

func (s *Server) handleAdminSecurityRoute(w http.ResponseWriter, r *http.Request, rel, authMode, sid string) bool {
	switch rel {
	case "admin/tokens":
		if r.Method == http.MethodGet {
			writeJSON(w, http.StatusOK, s.cfg.ListScopedTokens())
			return true
		}
		if r.Method == http.MethodPost {
			var body struct {
				Name        string `json:"name"`
				Scope       string `json:"scope"`
				BoundPeerID string `json:"bound_peer_id"`
			}
			if err := decodeJSON(r, &body); err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return true
			}
			rec, plain, err := s.cfg.CreateScopedTokenForPeer(body.Name, body.Scope, body.BoundPeerID)
			if err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return true
			}
			writeJSON(w, http.StatusCreated, map[string]any{
				"token":     rec,
				"secret":    plain,
				"show_once": true,
			})
			return true
		}
		writeErr(w, http.StatusMethodNotAllowed, fmt.Errorf("use GET or POST"))
		return true

	case "admin/rotate-api-key":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, fmt.Errorf("use POST"))
			return true
		}
		if authMode == "session" {
			var body struct {
				Password string `json:"password"`
			}
			if err := decodeJSON(r, &body); err != nil || body.Password == "" {
				writeErrCode(w, http.StatusBadRequest, "PASSWORD_CONFIRMATION_REQUIRED", fmt.Errorf("password confirmation required"))
				return true
			}
			if !s.cfg.VerifyPassword(body.Password) {
				writeErrCode(w, http.StatusForbidden, "INVALID_PASSWORD", fmt.Errorf("invalid password"))
				return true
			}
		}
		plain, err := s.cfg.RotateAPIKey()
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return true
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"api_key":      plain,
			"api_key_mask": s.cfg.GetAPIKeyMask(),
			"show_once":    true,
		})
		return true

	case "admin/rotate-sub-token":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, fmt.Errorf("use POST"))
			return true
		}
		var body struct {
			SubPath string `json:"sub_path"`
		}
		_ = decodeJSON(r, &body)
		var newToken, newSubPath string
		if err := s.cfg.Update(func(c *config.Config) error {
			c.SubToken = config.RandomHex(16)
			if strings.TrimSpace(body.SubPath) != "" {
				clean := config.SanitizePathPrefix(body.SubPath)
				if clean == "" {
					return fmt.Errorf("invalid sub_path")
				}
				if clean == c.EffectivePanelPath() {
					return fmt.Errorf("sub_path cannot match panel_path")
				}
				c.SubPath = clean
			}
			newToken = c.SubToken
			newSubPath = c.EffectiveSubPath()
			return nil
		}); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return true
		}
		if s.portMgr != nil {
			if _, hasMid := s.store.GetInstance(portmgr.MidNginxInstanceID); hasMid {
				_, _ = s.portMgr.ApplyMidNginx(r.Context(), true)
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"sub_token": newToken,
			"sub_path":  newSubPath,
		})
		return true

	case "admin/change-password":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, fmt.Errorf("use POST"))
			return true
		}
		var body struct {
			CurrentPassword string `json:"current_password"`
			NewPassword     string `json:"new_password"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return true
		}
		if len(body.NewPassword) < 6 {
			writeErrCode(w, http.StatusBadRequest, "PASSWORD_TOO_SHORT", fmt.Errorf("new_password must be at least 6 characters"))
			return true
		}
		if authMode == "session" && !s.cfg.VerifyPassword(body.CurrentPassword) {
			writeErrCode(w, http.StatusForbidden, "INVALID_PASSWORD", fmt.Errorf("invalid current_password"))
			return true
		}
		var newHash string
		if err := s.cfg.Update(func(c *config.Config) error {
			c.PasswordSalt = config.RandomHex(16)
			c.PasswordHash = config.HashPassword(body.NewPassword, c.PasswordSalt)
			newHash = c.PasswordHash
			return nil
		}); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return true
		}
		s.sessions.RevokeExcept(sid)
		s.sessions.UpdatePasswordHash(sid, newHash)
		s.limiter.ResetAll()
		s.pending2FA.ClearAll()
		s.refreshCredSig()
		writeJSON(w, http.StatusOK, map[string]any{"updated": true})
		return true

	case "admin/change-username":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, fmt.Errorf("use POST"))
			return true
		}
		var body struct {
			CurrentPassword string `json:"current_password"`
			NewUsername     string `json:"new_username"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return true
		}
		cleanUser, err := config.ValidateUsername(body.NewUsername)
		if err != nil {
			writeErrCode(w, http.StatusBadRequest, "INVALID_USERNAME", err)
			return true
		}
		if authMode == "session" && !s.cfg.VerifyPassword(body.CurrentPassword) {
			writeErrCode(w, http.StatusForbidden, "INVALID_PASSWORD", fmt.Errorf("invalid current_password"))
			return true
		}
		if err := s.cfg.Update(func(c *config.Config) error {
			c.Username = cleanUser
			return nil
		}); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return true
		}
		s.sessions.RevokeExcept(sid)
		s.sessions.UpdateUsername(sid, cleanUser)
		s.limiter.ResetAll()
		s.pending2FA.ClearAll()
		s.refreshCredSig()
		writeJSON(w, http.StatusOK, map[string]any{"updated": true, "username": cleanUser})
		return true

	case "admin/unlock-login":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, fmt.Errorf("use POST"))
			return true
		}
		s.limiter.ResetAll()
		s.pending2FA.ClearAll()
		writeJSON(w, http.StatusOK, map[string]any{"unlocked": true})
		return true

	case "admin/2fa/setup":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, fmt.Errorf("use POST"))
			return true
		}
		snap := s.cfg.Snapshot()
		if authMode == "session" {
			var body struct {
				Password    string `json:"password"`
				CurrentCode string `json:"current_code"`
				Code        string `json:"code"`
			}
			if err := decodeJSON(r, &body); err != nil || body.Password == "" {
				writeErrCode(w, http.StatusBadRequest, "PASSWORD_CONFIRMATION_REQUIRED", fmt.Errorf("password confirmation required"))
				return true
			}
			if !snap.VerifyPassword(body.Password) {
				writeErrCode(w, http.StatusForbidden, "INVALID_PASSWORD", fmt.Errorf("invalid password"))
				return true
			}
			if snap.TOTPEnabled && strings.TrimSpace(snap.TOTPSecret) != "" {
				curCode := strings.TrimSpace(body.CurrentCode)
				if curCode == "" {
					curCode = strings.TrimSpace(body.Code)
				}
				if curCode == "" {
					writeErrCode(w, http.StatusBadRequest, "TOTP_CURRENT_CODE_REQUIRED", fmt.Errorf("current 2fa code required to re-bind authenticator"))
					return true
				}
				if _, _, ok := s.verifyTOTPOrRecovery(&snap, curCode); !ok {
					writeErrCode(w, http.StatusForbidden, "TOTP_CODE_INVALID", fmt.Errorf("invalid 2fa code"))
					return true
				}
			}
		}
		secret, err := totp.GenerateSecret()
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return true
		}
		uri := totp.BuildOTPAuthURI("Umbramux", snap.Username, secret)
		qrObj, err := qrcode.Encode(uri)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return true
		}
		setupTok := s.totpSetups.Create(secret, snap.Username, authMode+":"+sid)
		writeJSON(w, http.StatusOK, map[string]any{
			"setup_token": setupTok,
			"secret":      secret,
			"otpauth_uri": uri,
			"qr_svg":      qrObj.ToSVG(6),
			"issuer":      "Umbramux",
			"account":     snap.Username,
			"expires_in":  int(pending2FASetupTTL.Seconds()),
		})
		return true

	case "admin/2fa/enable":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, fmt.Errorf("use POST"))
			return true
		}
		var body struct {
			SetupToken string `json:"setup_token"`
			Code       string `json:"code"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeErrCode(w, http.StatusBadRequest, "INVALID_JSON", err)
			return true
		}
		secret, matchedStep, validSetup, codeOK, rem, exhausted := s.totpSetups.TryVerifyAndClaim(body.SetupToken, authMode+":"+sid, func(sec string) (int64, bool) {
			return totp.VerifyCode(sec, body.Code, time.Now().UTC(), totp.DefaultSkew, 0)
		})
		if !validSetup {
			writeErrCode(w, http.StatusBadRequest, "TOTP_SETUP_EXPIRED", fmt.Errorf("2fa setup session expired or invalid"))
			return true
		}
		if !codeOK {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"error":              "invalid 6-digit verification code",
				"error_code":         "TOTP_CODE_INVALID",
				"attempts_remaining": rem,
				"setup_expired":      exhausted,
			})
			return true
		}
		codes, err := s.cfg.EnableTOTP(secret, totp.DefaultRecoveryCount)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return true
		}
		s.totpMu.Lock()
		s.lastTOTPStep = matchedStep
		s.totpMu.Unlock()
		s.sessions.RevokeExcept(sid)
		s.pending2FA.ClearAll()
		s.refreshCredSig()
		writeJSON(w, http.StatusOK, map[string]any{
			"enabled":            true,
			"recovery_codes":     codes,
			"recovery_remaining": len(codes),
			"show_once":          true,
		})
		return true

	case "admin/2fa/disable":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, fmt.Errorf("use POST"))
			return true
		}
		snap := s.cfg.Snapshot()
		if authMode == "session" {
			var body struct {
				Password string `json:"password"`
				Code     string `json:"code"`
			}
			if err := decodeJSON(r, &body); err != nil || body.Password == "" {
				writeErrCode(w, http.StatusBadRequest, "PASSWORD_CONFIRMATION_REQUIRED", fmt.Errorf("password and 2fa code required"))
				return true
			}
			if !snap.VerifyPassword(body.Password) {
				writeErrCode(w, http.StatusForbidden, "INVALID_PASSWORD", fmt.Errorf("invalid password"))
				return true
			}
			if snap.TOTPEnabled && strings.TrimSpace(snap.TOTPSecret) != "" {
				if _, _, ok := s.verifyTOTPOrRecovery(&snap, body.Code); !ok {
					writeErrCode(w, http.StatusForbidden, "TOTP_CODE_INVALID", fmt.Errorf("invalid 2fa code"))
					return true
				}
			}
		}
		if err := s.cfg.DisableTOTP(); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return true
		}
		s.totpMu.Lock()
		s.lastTOTPStep = 0
		s.totpMu.Unlock()
		s.pending2FA.ClearAll()
		s.totpSetups.ClearAll()
		s.limiter.ResetAll()
		s.refreshCredSig()
		writeJSON(w, http.StatusOK, map[string]any{"enabled": false})
		return true

	case "admin/2fa/recovery-codes":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, fmt.Errorf("use POST"))
			return true
		}
		snap := s.cfg.Snapshot()
		if !snap.TOTPEnabled || strings.TrimSpace(snap.TOTPSecret) == "" {
			writeErrCode(w, http.StatusBadRequest, "TOTP_NOT_ENABLED", fmt.Errorf("2FA is not enabled"))
			return true
		}
		if authMode == "session" {
			var body struct {
				Password string `json:"password"`
				Code     string `json:"code"`
			}
			if err := decodeJSON(r, &body); err != nil || body.Password == "" {
				writeErrCode(w, http.StatusBadRequest, "PASSWORD_CONFIRMATION_REQUIRED", fmt.Errorf("password and 2fa code required"))
				return true
			}
			if !snap.VerifyPassword(body.Password) {
				writeErrCode(w, http.StatusForbidden, "INVALID_PASSWORD", fmt.Errorf("invalid password"))
				return true
			}
			if _, _, ok := s.verifyTOTPOrRecovery(&snap, body.Code); !ok {
				writeErrCode(w, http.StatusForbidden, "TOTP_CODE_INVALID", fmt.Errorf("invalid 2fa code"))
				return true
			}
		}
		codes, err := s.cfg.RegenerateTOTPRecoveryCodes(totp.DefaultRecoveryCount)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return true
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"recovery_codes":     codes,
			"recovery_remaining": len(codes),
			"show_once":          true,
		})
		return true

	case "admin/security-policy":
		if r.Method == http.MethodGet {
			snap := s.cfg.Snapshot()
			snapCached, snapFetchedAt := s.readDecoySnapshotMetadata(snap.DecoyProxyTarget)
			writeJSON(w, http.StatusOK, map[string]any{
				"username":                  snap.Username,
				"panel_path":                snap.EffectivePanelPath(),
				"sub_path":                  snap.EffectiveSubPath(),
				"sub_token":                 snap.SubToken,
				"api_key_mask":              snap.GetAPIKeyMask(),
				"allowed_hosts":             snap.AllowedHosts,
				"decoy_mode":                snap.DecoyMode,
				"decoy_mimic_profile":       snap.DecoyMimicProfile,
				"decoy_proxy_mode":          snap.DecoyProxyMode,
				"decoy_proxy_target":        snap.DecoyProxyTarget,
				"strict_sni":                snap.StrictSNI,
				"decoy_snapshot_cached":     snapCached,
				"decoy_snapshot_fetched_at": snapFetchedAt,
				"sub_base":                  snap.SubBaseURL,
				"totp_enabled":              snap.TOTPEnabled && strings.TrimSpace(snap.TOTPSecret) != "",
				"totp_recovery_remaining":   len(snap.TOTPRecoveryHashes),
			})
			return true
		}
		if r.Method == http.MethodPut {
			var body struct {
				PanelPath           *string   `json:"panel_path"`
				SubPath             *string   `json:"sub_path"`
				AllowedHosts        *[]string `json:"allowed_hosts"`
				DecoyMode           *string   `json:"decoy_mode"`
				DecoyMimicProfile   *string   `json:"decoy_mimic_profile"`
				DecoyProxyMode      *string   `json:"decoy_proxy_mode"`
				DecoyProxyTarget    *string   `json:"decoy_proxy_target"`
				StrictSNI           *bool     `json:"strict_sni"`
				RefreshDecoySnapshot bool     `json:"refresh_decoy_snapshot"`
			}
			if err := decodeJSON(r, &body); err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return true
			}
			oldPanel := s.cfg.EffectivePanelPath()
			var outPanel, outSub, outDecoy, outMimic, outProxyMode, outProxyTarget string
			var outHosts []string
			var outStrictSNI bool
			if err := s.cfg.Update(func(c *config.Config) error {
				if body.PanelPath != nil {
					clean := config.SanitizePathPrefix(*body.PanelPath)
					if clean == "" {
						return fmt.Errorf("invalid panel_path")
					}
					c.PanelPath = clean
				}
				if body.SubPath != nil {
					clean := config.SanitizePathPrefix(*body.SubPath)
					if clean == "" {
						return fmt.Errorf("invalid sub_path")
					}
					c.SubPath = clean
				}
				if c.EffectivePanelPath() == c.EffectiveSubPath() {
					return fmt.Errorf("panel_path and sub_path must be distinct")
				}
				if body.AllowedHosts != nil {
					var cleaned []string
					for _, h := range *body.AllowedHosts {
						h = strings.TrimSpace(h)
						if h != "" {
							cleaned = append(cleaned, h)
						}
					}
					c.AllowedHosts = cleaned
				}
				if body.DecoyMode != nil {
					m := strings.ToLower(strings.TrimSpace(*body.DecoyMode))
					if !config.IsValidDecoyMode(m) {
						return fmt.Errorf("invalid decoy_mode %q", m)
					}
					c.DecoyMode = m
				}
				if body.DecoyMimicProfile != nil {
					p := strings.ToLower(strings.TrimSpace(*body.DecoyMimicProfile))
					if p == "" {
						p = config.DecoyMimicMixed
					}
					if !config.IsValidDecoyMimicProfile(p) {
						return fmt.Errorf("invalid decoy_mimic_profile %q", p)
					}
					c.DecoyMimicProfile = p
				}
				if body.DecoyProxyMode != nil {
					pm := strings.ToLower(strings.TrimSpace(*body.DecoyProxyMode))
					if pm == "" {
						pm = config.DecoyProxyLive
					}
					if !config.IsValidDecoyProxyMode(pm) {
						return fmt.Errorf("invalid decoy_proxy_mode %q", pm)
					}
					c.DecoyProxyMode = pm
				}
				if body.DecoyProxyTarget != nil {
					t := strings.TrimSpace(*body.DecoyProxyTarget)
					if t != "" {
						if _, vErr := validateDecoyProxyTarget(t, s.decoyAllowPrivate); vErr != nil {
							return vErr
						}
					}
					c.DecoyProxyTarget = t
				}
				if config.CanonicalDecoyMode(c.DecoyMode) == config.DecoyModeProxy {
					if _, vErr := validateDecoyProxyTarget(c.DecoyProxyTarget, s.decoyAllowPrivate); vErr != nil {
						return vErr
					}
				}
				if body.StrictSNI != nil {
					c.StrictSNI = *body.StrictSNI
				}
				outPanel = c.EffectivePanelPath()
				outSub = c.EffectiveSubPath()
				outHosts = c.AllowedHosts
				outDecoy = c.DecoyMode
				outMimic = c.DecoyMimicProfile
				outProxyMode = c.DecoyProxyMode
				outProxyTarget = c.DecoyProxyTarget
				outStrictSNI = c.StrictSNI
				return nil
			}); err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return true
			}
			snapshotRefreshed := false
			snapshotErr := ""
			if body.RefreshDecoySnapshot && outProxyTarget != "" {
				if u, uErr := validateDecoyProxyTarget(outProxyTarget, s.decoyAllowPrivate); uErr == nil {
					if _, cErr := s.captureDecoySnapshot(r.Context(), u); cErr != nil {
						snapshotErr = cErr.Error()
					} else {
						snapshotRefreshed = true
					}
				}
			}
			snapCached, snapFetchedAt := s.readDecoySnapshotMetadata(outProxyTarget)
			if outPanel != oldPanel {
				if authMode == "session" && sid != "" {
					s.sessions.RevokeExcept(sid)
					s.sessions.UpdatePanelPath(sid, outPanel)
					isSecure := isSecureCookieRequest(r)
					http.SetCookie(w, &http.Cookie{
						Name:     sessionCookieName,
						Value:    "",
						Path:     strings.TrimRight(oldPanel, "/") + "/",
						HttpOnly: true,
						SameSite: http.SameSiteStrictMode,
						Secure:   isSecure,
						MaxAge:   -1,
					})
					http.SetCookie(w, &http.Cookie{
						Name:     sessionCookieName,
						Value:    sid,
						Path:     strings.TrimRight(outPanel, "/") + "/",
						HttpOnly: true,
						SameSite: http.SameSiteStrictMode,
						Secure:   isSecure,
						MaxAge:   int(sessionDefaultTTL.Seconds()),
					})
				} else {
					s.sessions.RevokeAll()
				}
			}
			if s.portMgr != nil {
				if _, hasMid := s.store.GetInstance(portmgr.MidNginxInstanceID); hasMid {
					_, _ = s.portMgr.ApplyMidNginx(r.Context(), true)
				}
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"updated":                   true,
				"panel_path":                outPanel,
				"sub_path":                  outSub,
				"allowed_hosts":             outHosts,
				"decoy_mode":                outDecoy,
				"decoy_mimic_profile":       outMimic,
				"decoy_proxy_mode":          outProxyMode,
				"decoy_proxy_target":        outProxyTarget,
				"strict_sni":                outStrictSNI,
				"decoy_snapshot_cached":     snapCached,
				"decoy_snapshot_fetched_at": snapFetchedAt,
				"snapshot_refreshed":        snapshotRefreshed,
				"snapshot_error":            snapshotErr,
			})
			return true
		}
		writeErr(w, http.StatusMethodNotAllowed, fmt.Errorf("use GET or PUT"))
		return true
	default:
		if strings.HasPrefix(rel, "admin/tokens/") {
			if r.Method != http.MethodDelete {
				writeErr(w, http.StatusMethodNotAllowed, fmt.Errorf("use DELETE"))
				return true
			}
			id := strings.Trim(strings.TrimPrefix(rel, "admin/tokens/"), "/")
			if id == "" || strings.Contains(id, "/") {
				writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid token id"))
				return true
			}
			if err := s.cfg.RevokeScopedToken(id); err != nil {
				writeErr(w, http.StatusNotFound, err)
				return true
			}
			writeJSON(w, http.StatusOK, map[string]any{"revoked": true, "id": id})
			return true
		}
	}
	return false
}
