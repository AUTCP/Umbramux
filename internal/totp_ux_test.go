package internal_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/umbramux/umbramux/cli"
	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/api"
	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/qrcode"
	"github.com/umbramux/umbramux/umbramux-core/spec"
	"github.com/umbramux/umbramux/umbramux-core/totp"
	featurecompat "github.com/umbramux/umbramux/umbramux-features/router"
	"github.com/umbramux/umbramux/webui"
)

func TestRFC6238TOTPAndRecoveryCodes(t *testing.T) {

	const rfcSecret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	vectors := []struct {
		unix int64
		want string
	}{
		{59, "287082"},
		{1111111109, "081804"},
		{1111111111, "050471"},
		{1234567890, "005924"},
		{2000000000, "279037"},
	}
	for _, tc := range vectors {
		got, err := totp.CodeAt(rfcSecret, time.Unix(tc.unix, 0).UTC())
		if err != nil {
			t.Fatalf("CodeAt(%d): %v", tc.unix, err)
		}
		if got != tc.want {
			t.Fatalf("RFC 6238 SHA-1 vector t=%d: got %s, want %s", tc.unix, got, tc.want)
		}
	}

	secret, err := totp.GenerateSecret()
	if err != nil || len(secret) != 32 {
		t.Fatalf("GenerateSecret failed: secret=%q err=%v", secret, err)
	}
	uri := totp.BuildOTPAuthURI("Umbramux", "admin_test", secret)
	if !strings.HasPrefix(uri, "otpauth://totp/Umbramux:admin_test?") || !strings.Contains(uri, "secret="+secret) || !strings.Contains(uri, "digits=6") {
		t.Fatalf("unexpected otpauth URI: %s", uri)
	}
	qr, err := qrcode.Encode(uri)
	if err != nil || !strings.Contains(qr.ToSVG(6), "<svg") || strings.TrimSpace(qr.ToTerminal()) == "" {
		t.Fatalf("QR encode for otpauth URI failed: err=%v", err)
	}

	now := time.Unix(1700000010, 0).UTC()
	prevCode, _ := totp.CodeAt(secret, now.Add(-30*time.Second))
	curCode, _ := totp.CodeAt(secret, now)
	nextCode, _ := totp.CodeAt(secret, now.Add(30*time.Second))
	oldCode, _ := totp.CodeAt(secret, now.Add(-90*time.Second))

	if _, ok := totp.VerifyCode(secret, oldCode, now, 1, 0); ok {
		t.Fatalf("expected code from -90s to fail skew=1 check")
	}
	stepPrev, ok := totp.VerifyCode(secret, prevCode, now, 1, 0)
	if !ok {
		t.Fatalf("expected -30s code to pass skew=1")
	}
	if _, ok := totp.VerifyCode(secret, prevCode, now, 1, stepPrev); ok {
		t.Fatalf("expected same-step replay to be rejected when lastUsedStep=%d", stepPrev)
	}
	stepCur, ok := totp.VerifyCode(secret, curCode[:3]+" "+curCode[3:], now, 1, stepPrev)
	if !ok || stepCur <= stepPrev {
		t.Fatalf("expected current step code (with space) to pass after prev step: ok=%v step=%d", ok, stepCur)
	}
	if _, ok := totp.VerifyCode(secret, prevCode, now, 1, stepCur); ok {
		t.Fatalf("expected older step code to be rejected after stepCur=%d", stepCur)
	}
	if _, ok := totp.VerifyCode(secret, nextCode, now, 1, stepCur); !ok {
		t.Fatalf("expected +30s step code to pass after stepCur")
	}

	plain, salt, hashes, err := totp.GenerateRecoveryCodes(8)
	if err != nil || len(plain) != 8 || len(hashes) != 8 || salt == "" {
		t.Fatalf("GenerateRecoveryCodes failed: n=%d err=%v", len(plain), err)
	}
	rem, ok := totp.VerifyAndConsumeRecoveryCode(strings.ToLower(strings.ReplaceAll(plain[0], "-", " ")), salt, hashes)
	if !ok || len(rem) != 7 {
		t.Fatalf("expected first recovery code to verify & consume: ok=%v rem=%d", ok, len(rem))
	}
	if _, ok2 := totp.VerifyAndConsumeRecoveryCode(plain[0], salt, rem); ok2 {
		t.Fatalf("consumed recovery code must not work a second time")
	}
}

func TestTwoStageWebUI2FALoginAndAdminLifecycle(t *testing.T) {
	st := newTestStack(t)
	st.cfg.SetPassword("InitialPass!046")
	_ = st.cfg.Save()
	handler := st.srv.Handler()
	panelPath := st.cfg.EffectivePanelPath()

	doJSON := func(method, target string, body any, cookie *http.Cookie) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req := httptest.NewRequest(method, target, &buf)
		req.RemoteAddr = "198.51.100.46:51234"
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if cookie != nil {
			req.AddCookie(cookie)
		}
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		return rr
	}

	loginRR := doJSON(http.MethodPost, panelPath+"/api/auth/login", map[string]string{
		"username": st.cfg.Username,
		"password": "InitialPass!046",
	}, nil)
	if loginRR.Code != http.StatusOK {
		t.Fatalf("expected 200 login without 2FA, got %d: %s", loginRR.Code, loginRR.Body.String())
	}
	var sidCookie *http.Cookie
	for _, ck := range loginRR.Result().Cookies() {
		if ck.Name == "sid" {
			sidCookie = ck
		}
	}
	if sidCookie == nil || sidCookie.Value == "" {
		t.Fatalf("expected sid cookie on login")
	}

	badSetup := doJSON(http.MethodPost, panelPath+"/api/admin/2fa/setup", map[string]string{"password": "wrong"}, sidCookie)
	if badSetup.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on wrong password for 2fa/setup, got %d", badSetup.Code)
	}

	setupRR := doJSON(http.MethodPost, panelPath+"/api/admin/2fa/setup", map[string]string{"password": "InitialPass!046"}, sidCookie)
	if setupRR.Code != http.StatusOK {
		t.Fatalf("expected 200 on 2fa/setup, got %d: %s", setupRR.Code, setupRR.Body.String())
	}
	var setupResp struct {
		SetupToken string `json:"setup_token"`
		Secret     string `json:"secret"`
		OTPAuthURI string `json:"otpauth_uri"`
		QRSVG      string `json:"qr_svg"`
	}
	_ = json.Unmarshal(setupRR.Body.Bytes(), &setupResp)
	if setupResp.SetupToken == "" || setupResp.Secret == "" || !strings.Contains(setupResp.QRSVG, "<svg") {
		t.Fatalf("incomplete 2fa setup response: %+v", setupResp)
	}

	badEnable := doJSON(http.MethodPost, panelPath+"/api/admin/2fa/enable", map[string]string{
		"setup_token": setupResp.SetupToken,
		"code":        "000000",
	}, sidCookie)
	if badEnable.Code == http.StatusOK {

		realCode, _ := totp.CodeAt(setupResp.Secret, time.Now().UTC())
		if realCode != "000000" {
			t.Fatalf("expected invalid 6-digit code to fail enable")
		}
	}

	liveCode, err := totp.CodeAt(setupResp.Secret, time.Now().UTC())
	if err != nil {
		t.Fatalf("CodeAt: %v", err)
	}
	enRR := doJSON(http.MethodPost, panelPath+"/api/admin/2fa/enable", map[string]string{
		"setup_token": setupResp.SetupToken,
		"code":        liveCode,
	}, sidCookie)
	if enRR.Code != http.StatusOK {
		t.Fatalf("expected 200 on 2fa/enable, got %d: %s", enRR.Code, enRR.Body.String())
	}
	var enResp struct {
		Enabled       bool     `json:"enabled"`
		RecoveryCodes []string `json:"recovery_codes"`
	}
	_ = json.Unmarshal(enRR.Body.Bytes(), &enResp)
	if !enResp.Enabled || len(enResp.RecoveryCodes) != 8 {
		t.Fatalf("unexpected 2fa/enable response: %+v", enResp)
	}

	cfgRaw, _ := os.ReadFile(filepath.Join(st.cfg.DataDir, "config.json"))
	for _, rc := range enResp.RecoveryCodes {
		if strings.Contains(string(cfgRaw), rc) {
			t.Fatalf("plaintext recovery code %s leaked into config.json", rc)
		}
	}
	exportedSpec, _ := json.Marshal(spec.Export(st.cfg, st.store))
	if strings.Contains(string(exportedSpec), setupResp.Secret) || strings.Contains(string(exportedSpec), "totp_secret") {
		t.Fatalf("spec.Export leaked TOTP secret!")
	}

	meRR := doJSON(http.MethodGet, panelPath+"/api/auth/me", nil, sidCookie)
	if meRR.Code != http.StatusOK || !strings.Contains(meRR.Body.String(), `"totp_enabled":true`) || strings.Contains(meRR.Body.String(), setupResp.Secret) {
		t.Fatalf("unexpected /auth/me after 2FA enable: code=%d body=%s", meRR.Code, meRR.Body.String())
	}

	stage1 := doJSON(http.MethodPost, panelPath+"/api/auth/login", map[string]string{
		"username": st.cfg.Username,
		"password": "InitialPass!046",
	}, nil)
	if stage1.Code != http.StatusOK {
		t.Fatalf("expected 200 stage1, got %d: %s", stage1.Code, stage1.Body.String())
	}
	for _, ck := range stage1.Result().Cookies() {
		if ck.Name == "sid" && ck.Value != "" {
			t.Fatalf("Stage 1 login with 2FA enabled MUST NOT set sid cookie!")
		}
	}
	var s1Resp struct {
		OK             bool   `json:"ok"`
		Requires2FA    bool   `json:"requires_2fa"`
		ChallengeToken string `json:"challenge_token"`
	}
	_ = json.Unmarshal(stage1.Body.Bytes(), &s1Resp)
	if s1Resp.OK || !s1Resp.Requires2FA || s1Resp.ChallengeToken == "" {
		t.Fatalf("expected requires_2fa challenge, got %+v", s1Resp)
	}

	badS2 := doJSON(http.MethodPost, panelPath+"/api/auth/verify-2fa", map[string]string{
		"challenge_token": s1Resp.ChallengeToken,
		"code":            "999999",
	}, nil)
	if badS2.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on wrong 2fa code, got %d: %s", badS2.Code, badS2.Body.String())
	}

	goodS2 := doJSON(http.MethodPost, panelPath+"/api/auth/verify-2fa", map[string]string{
		"challenge_token": s1Resp.ChallengeToken,
		"code":            enResp.RecoveryCodes[0],
	}, nil)
	if goodS2.Code != http.StatusOK {
		t.Fatalf("expected 200 on recovery code verify-2fa, got %d: %s", goodS2.Code, goodS2.Body.String())
	}
	var s2Resp struct {
		OK                bool `json:"ok"`
		RecoveryCodeUsed  bool `json:"recovery_code_used"`
		RecoveryRemaining int  `json:"totp_recovery_remaining"`
	}
	_ = json.Unmarshal(goodS2.Body.Bytes(), &s2Resp)
	if !s2Resp.OK || !s2Resp.RecoveryCodeUsed || s2Resp.RecoveryRemaining != 7 {
		t.Fatalf("unexpected verify-2fa response: %+v", s2Resp)
	}
	var session2Cookie *http.Cookie
	for _, ck := range goodS2.Result().Cookies() {
		if ck.Name == "sid" {
			session2Cookie = ck
		}
	}
	if session2Cookie == nil || session2Cookie.Value == "" {
		t.Fatalf("expected sid cookie after stage 2 2FA verification")
	}

	regenRR := doJSON(http.MethodPost, panelPath+"/api/admin/2fa/recovery-codes", map[string]string{
		"password": "InitialPass!046",
		"code":     enResp.RecoveryCodes[1],
	}, session2Cookie)
	if regenRR.Code != http.StatusOK {
		t.Fatalf("expected 200 on 2fa/recovery-codes, got %d: %s", regenRR.Code, regenRR.Body.String())
	}
	var regenResp struct {
		RecoveryCodes []string `json:"recovery_codes"`
	}
	_ = json.Unmarshal(regenRR.Body.Bytes(), &regenResp)
	if len(regenResp.RecoveryCodes) != 8 {
		t.Fatalf("expected 8 regenerated recovery codes, got %d", len(regenResp.RecoveryCodes))
	}

	badUser := doJSON(http.MethodPost, panelPath+"/api/admin/change-username", map[string]string{
		"current_password": "InitialPass!046",
		"new_username":     "a",
	}, session2Cookie)
	if badUser.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for short username, got %d", badUser.Code)
	}
	goodUser := doJSON(http.MethodPost, panelPath+"/api/admin/change-username", map[string]string{
		"current_password": "InitialPass!046",
		"new_username":     "ops_admin046",
	}, session2Cookie)
	if goodUser.Code != http.StatusOK || st.cfg.Snapshot().Username != "ops_admin046" {
		t.Fatalf("change-username failed: code=%d user=%q", goodUser.Code, st.cfg.Snapshot().Username)
	}

	disRR := doJSON(http.MethodPost, panelPath+"/api/admin/2fa/disable", map[string]string{
		"password": "InitialPass!046",
		"code":     regenResp.RecoveryCodes[0],
	}, session2Cookie)
	if disRR.Code != http.StatusOK || st.cfg.IsTOTPEnabled() {
		t.Fatalf("expected 2FA disabled cleanly: code=%d enabled=%v", disRR.Code, st.cfg.IsTOTPEnabled())
	}
	finalLogin := doJSON(http.MethodPost, panelPath+"/api/auth/login", map[string]string{
		"username": "ops_admin046",
		"password": "InitialPass!046",
	}, nil)
	if finalLogin.Code != http.StatusOK || !strings.Contains(finalLogin.Body.String(), `"ok":true`) {
		t.Fatalf("expected direct login after 2FA disable: code=%d body=%s", finalLogin.Code, finalLogin.Body.String())
	}
}

func TestLockoutAutoClearOnSSHResetAndLocalIPCUnlock(t *testing.T) {
	st := newTestStack(t)
	st.cfg.SetPassword("OriginalPass123")
	_ = st.cfg.Save()
	handler := st.srv.Handler()
	ipcHandler := api.WithLocalIPCAuth(handler, st.cfg)
	panelPath := st.cfg.EffectivePanelPath()

	attemptLogin := func(pass string) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(map[string]string{
			"username": st.cfg.Username,
			"password": pass,
		})
		req := httptest.NewRequest(http.MethodPost, panelPath+"/api/auth/login", bytes.NewReader(raw))
		req.RemoteAddr = "203.0.113.77:43210"
		req.Header.Set("Content-Type", "application/json")
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		return rr
	}

	for i := 1; i <= 4; i++ {
		rr := attemptLogin("wrong-pass")
		if rr.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: expected 401, got %d", i, rr.Code)
		}
	}
	lockedRR := attemptLogin("wrong-pass")
	if lockedRR.Code != http.StatusTooManyRequests {
		t.Fatalf("5th attempt: expected 429, got %d", lockedRR.Code)
	}
	retrySecs, _ := strconv.Atoi(lockedRR.Header().Get("Retry-After"))
	if retrySecs <= 0 || retrySecs > 305 {
		t.Fatalf("expected 5-min Retry-After (<=305s), got %d", retrySecs)
	}

	sshCfg, err := config.Load(st.cfg.DataDir)
	if err != nil {
		t.Fatalf("ssh config.Load: %v", err)
	}
	if err := sshCfg.Update(func(c *config.Config) error {
		c.SetPassword("FreshSSHPass!999")
		return nil
	}); err != nil {
		t.Fatalf("ssh password reset: %v", err)
	}

	recoveredRR := attemptLogin("FreshSSHPass!999")
	if recoveredRR.Code != http.StatusOK {
		t.Fatalf("expected SSH password reset to auto-clear 429 lockout, got %d: %s", recoveredRR.Code, recoveredRR.Body.String())
	}

	for i := 1; i <= 5; i++ {
		attemptLogin("still-wrong")
	}
	if rr := attemptLogin("FreshSSHPass!999"); rr.Code != http.StatusTooManyRequests {
		t.Fatalf("expected IP to be locked (429), got %d", rr.Code)
	}

	ipcSecret, err := config.LoadOrCreateIPCSecret(st.cfg.DataDir)
	if err != nil || ipcSecret == "" {
		t.Fatalf("LoadOrCreateIPCSecret: %v", err)
	}
	extReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/unlock-login", nil)
	extReq.Header.Set("Authorization", "Bearer "+ipcSecret)
	extRR := httptest.NewRecorder()
	handler.ServeHTTP(extRR, extReq)
	if extRR.Code != http.StatusUnauthorized {
		t.Fatalf("external TCP handler must reject .ipc_secret with 401, got %d", extRR.Code)
	}

	ipcReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/unlock-login", nil)
	ipcReq.Header.Set("Authorization", "Bearer "+ipcSecret)
	ipcRR := httptest.NewRecorder()
	ipcHandler.ServeHTTP(ipcRR, ipcReq)
	if ipcRR.Code != http.StatusOK {
		t.Fatalf("local IPC unlock-login failed: code=%d body=%s", ipcRR.Code, ipcRR.Body.String())
	}

	if rr := attemptLogin("FreshSSHPass!999"); rr.Code != http.StatusOK {
		t.Fatalf("expected login to succeed immediately after IPC unlock-login, got %d: %s", rr.Code, rr.Body.String())
	}
}

func TestCompactLoginCardAndWebUIAssets(t *testing.T) {
	st := newTestStack(t)
	app := &cli.App{
		Cfg:      st.cfg,
		Store:    st.store,
		Reg:      st.reg,
		Orch:     st.orch,
		Escape:   st.esc,
		Recipes:  st.rec,
		Certs:    st.certs,
		Ingress:  st.ingress,
		PortMgr:  st.portMgr,
		Runtime:  st.runtime,
		Features: featurecompat.NewInProcessRouter(st.cfg, st.store, st.orch, st.security),
		Traffic:  st.traffic,
	}

	card := app.RenderCompactLoginCard("MyTempPass123", "deadbeef0123456789")
	for _, mustContain := range []string{"Web UI", "Username", "MyTempPass123", "deadbeef0123456789", "2FA", "RootKey"} {
		if !strings.Contains(card, mustContain) {
			t.Fatalf("compact login card missing %q:\n%s", mustContain, card)
		}
	}
	redactedCard := app.RenderCompactLoginCard("", "")
	if strings.Contains(redactedCard, "MyTempPass123") || strings.Contains(redactedCard, "deadbeef0123456789") {
		t.Fatalf("redacted compact login card must not leak plaintext secrets")
	}

	uiHandler := webui.Handler()
	for _, tc := range []struct {
		path string
		want []string
	}{
		{"/", []string{"login-pass-toggle", "login-2fa-fields", "login-totp-code", "v" + contract.Master, "i18n.js", "lang-toggle-btn"}},
		{"/i18n.js", []string{"UMX_I18N", "en-US", "zh-TW", "translateNodeTree", "ensureLocale", "placeholdersMatch"}},
		{"/app-core.js", []string{"enterLogin2FA", "localizeLoginError", "toggleLanguage"}},
		{"/app.js", []string{"/api/auth/verify-2fa", contract.Master}},
		{"/tab-settings-locale.js", []string{"openEnable2FAModal", "openDisable2FAModal", "openChangeUsernameModal", "unlockLoginLimiter"}},
		{"/tab-diagnostics.js", []string{"runDiagOverview", "beginDiagTask", "buildExternalProbeVisual", "diag-raw-output"}},
	} {
		rr := httptest.NewRecorder()
		uiHandler.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rr.Code != http.StatusOK {
			t.Fatalf("GET %s returned %d", tc.path, rr.Code)
		}
		for _, w := range tc.want {
			if !strings.Contains(rr.Body.String(), w) {
				t.Fatalf("Web UI asset %s missing expected token %q", tc.path, w)
			}
		}
	}
}
