package internal_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/umbramux/umbramux/cli"
	"github.com/umbramux/umbramux/i18n"
	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/backup"
	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/spec"
	"github.com/umbramux/umbramux/umbramux-core/totp"
	"github.com/umbramux/umbramux/umbramux-features/probe"
	"github.com/umbramux/umbramux/webui"
)

func TestLocaleRegistryFallbackAndCustomSlotSafety(t *testing.T) {
	slots := contract.PlannedLocales()
	if len(slots) != 20 {
		t.Fatalf("expected 20 public Level-1 locale slots (18 standard + 19 aether + 20 custom), got %d", len(slots))
	}
	if slots[0].Code != "en-US" || slots[0].Index != 1 || !slots[0].Builtin || !slots[0].Supported || slots[0].Dir != "ltr" {
		t.Fatalf("unexpected slot 1 (en-US): %+v", slots[0])
	}
	if slots[1].Code != "zh-CN" || slots[1].Index != 2 || !slots[1].Builtin || !slots[1].Supported || slots[1].Fallback != "en-US" {
		t.Fatalf("unexpected slot 2 (zh-CN): %+v", slots[1])
	}
	if slots[2].Code != "zh-TW" || slots[2].Index != 3 || !slots[2].Builtin || !slots[2].Supported || slots[2].Dir != "ltr" || slots[2].Fallback != "zh-CN" {
		t.Fatalf("unexpected slot 3 (zh-TW): %+v", slots[2])
	}
	for i := 3; i < 18; i++ {
		if slots[i].Builtin || slots[i].Supported {
			t.Fatalf("slot %d (%s) must remain external/planned: %+v", i+1, slots[i].Code, slots[i])
		}
	}
	if contract.LocaleDir("fa-IR") != "rtl" || contract.LocaleDir("ar-SA") != "rtl" || contract.LocaleDir("zh-TW") != "ltr" {
		t.Fatalf("unexpected LocaleDir mapping")
	}

	zhCNChain := strings.Join(i18n.FallbackChain("zh-CN"), "->")
	if zhCNChain != "zh-CN->en-US" {
		t.Fatalf("expected zh-CN fallback chain zh-CN->en-US, got %s", zhCNChain)
	}
	zhTWChain := strings.Join(i18n.FallbackChain("zh-TW"), "->")
	if zhTWChain != "zh-TW->zh-CN->en-US" {
		t.Fatalf("expected zh-TW fallback chain zh-TW->zh-CN->en-US, got %s", zhTWChain)
	}
	faChain := strings.Join(i18n.FallbackChain("fa-IR"), "->")
	if faChain != "fa-IR->en-US" {
		t.Fatalf("expected fa-IR fallback chain fa-IR->en-US, got %s", faChain)
	}
	if i18n.Normalize("") != "en" || i18n.Normalize("en-US") != "en" || i18n.Normalize("zh-TW") != "zh-TW" || i18n.Normalize("zh-CN") != "zh-CN" {
		t.Fatalf("unexpected i18n.Normalize behavior")
	}
	if i18n.T("en", "m_13") == i18n.T("zh-TW", "m_13") || i18n.Pick("zh-TW", "EN", "ZH") != "ZH" || i18n.Pick("en", "EN", "ZH") != "EN" {
		t.Fatalf("expected bilingual i18n.T and i18n.Pick output")
	}

	dir := t.TempDir()
	missing := contract.InspectCustomLocale(dir)
	if missing.Exists || missing.Loaded || missing.Status != "not_loaded" {
		t.Fatalf("unexpected status for missing custom.json: %+v", missing)
	}
	p, err := contract.EnsureCustomLocalePlaceholder(dir)
	if err != nil {
		t.Fatalf("EnsureCustomLocalePlaceholder: %v", err)
	}
	skel := contract.InspectCustomLocale(dir)
	if !skel.Exists || skel.Loaded || skel.Status != "not_loaded" {
		t.Fatalf("expected unloaded skeleton status, got %+v", skel)
	}

	userJSON := `{"meta":{"code":"custom","name":"Klingon","dir":"rtl","fallback":"en-US"},"messages":{"nav.overview":"Command"}}`
	if err := os.WriteFile(p, []byte(userJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := contract.EnsureCustomLocalePlaceholder(dir); err != nil {
		t.Fatal(err)
	}
	loadedMsgs, loaded := contract.LoadCustomLocaleMessages(dir)
	if !loaded.Loaded || loaded.Status != "loaded" || loaded.Dir != "rtl" || loaded.KeyCount != 1 || loaded.Name != "Klingon" || loadedMsgs["nav.overview"] != "Command" {
		t.Fatalf("expected loaded custom locale intact, got %+v msgs=%+v", loaded, loadedMsgs)
	}

	if err := os.WriteFile(p, []byte("{corrupt json"), 0o644); err != nil {
		t.Fatal(err)
	}
	bad := contract.InspectCustomLocale(dir)
	if bad.Loaded || bad.Status != "invalid" || bad.Error == "" {
		t.Fatalf("expected invalid status for corrupt custom.json, got %+v", bad)
	}

	rep := backup.ScanDiskLayout(dir)
	if rep.LocalesDir == "" || rep.CustomLocale.Status != "invalid" {
		t.Fatalf("ScanDiskLayout missing locale info: %+v", rep)
	}
	tarPath := filepath.Join(t.TempDir(), "backup.tar.gz")
	if _, err := backup.ExportBackup(dir, tarPath); err != nil {
		t.Fatalf("ExportBackup failed: %v", err)
	}
}

func TestSplitLanguagesAPIErrorCodesAndSpecRoundtrip(t *testing.T) {
	st := newTestStack(t)
	st.cfg.SetPassword("AuditPass!047")
	_ = st.cfg.Save()
	handler := st.srv.Handler()
	panelPath := st.cfg.EffectivePanelPath()

	doJSON := func(method, target string, body any, cookie *http.Cookie) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req := httptest.NewRequest(method, target, &buf)
		req.RemoteAddr = "198.51.100.47:54321"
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

	badCred := doJSON(http.MethodPost, panelPath+"/api/auth/login", map[string]string{
		"username": st.cfg.Username,
		"password": "wrong-password",
	}, nil)
	if badCred.Code != http.StatusUnauthorized || !strings.Contains(badCred.Body.String(), `"error_code":"INVALID_CREDENTIALS"`) {
		t.Fatalf("expected INVALID_CREDENTIALS error_code, got %d: %s", badCred.Code, badCred.Body.String())
	}
	apiOnWeb := doJSON(http.MethodPost, panelPath+"/api/auth/login", map[string]string{
		"token": "some-root-api-key",
	}, nil)
	if apiOnWeb.Code != http.StatusBadRequest || !strings.Contains(apiOnWeb.Body.String(), `"error_code":"API_KEY_WEB_LOGIN_DISABLED"`) {
		t.Fatalf("expected API_KEY_WEB_LOGIN_DISABLED error_code, got %d: %s", apiOnWeb.Code, apiOnWeb.Body.String())
	}

	okLogin := doJSON(http.MethodPost, panelPath+"/api/auth/login", map[string]string{
		"username": st.cfg.Username,
		"password": "AuditPass!047",
	}, nil)
	if okLogin.Code != http.StatusOK || !strings.Contains(okLogin.Body.String(), `"ui_language"`) || !strings.Contains(okLogin.Body.String(), `"dir":"ltr"`) {
		t.Fatalf("unexpected login response: %d %s", okLogin.Code, okLogin.Body.String())
	}
	var sid *http.Cookie
	for _, ck := range okLogin.Result().Cookies() {
		if ck.Name == "sid" {
			sid = ck
		}
	}
	if sid == nil {
		t.Fatal("missing sid cookie")
	}

	langRR := doJSON(http.MethodGet, panelPath+"/api/admin/languages", nil, sid)
	if langRR.Code != http.StatusOK {
		t.Fatalf("GET /languages failed: %d %s", langRR.Code, langRR.Body.String())
	}
	var langResp struct {
		Current      string                      `json:"current"`
		UILanguage   string                      `json:"ui_language"`
		CLILanguage  string                      `json:"cli_language"`
		Dir          string                      `json:"dir"`
		CustomLocale contract.CustomLocaleStatus `json:"custom_locale"`
		Languages    []contract.LocaleSlot       `json:"languages"`
	}
	if err := json.Unmarshal(langRR.Body.Bytes(), &langResp); err != nil {
		t.Fatal(err)
	}
	if len(langResp.Languages) != 20 || langResp.Dir != "ltr" || langResp.CustomLocale.Status != "not_loaded" {
		t.Fatalf("unexpected /languages payload: %+v", langResp)
	}

	putRR := doJSON(http.MethodPut, panelPath+"/api/admin/panel-config", map[string]string{
		"ui_language":  "en-US",
		"cli_language": "zh-TW",
	}, sid)
	if putRR.Code != http.StatusOK {
		t.Fatalf("PUT /panel-config failed: %d %s", putRR.Code, putRR.Body.String())
	}
	if st.cfg.GetUILanguage() != "en" || st.cfg.GetCLILanguage() != "zh-TW" {
		t.Fatalf("expected split ui=en cli=zh-TW, got ui=%q cli=%q", st.cfg.GetUILanguage(), st.cfg.GetCLILanguage())
	}
	doc := spec.Export(st.cfg, st.store)
	if doc.Panel == nil || doc.Panel.UILanguage != "en" || doc.Panel.CLILanguage != "zh-TW" {
		t.Fatalf("spec.Export missing split ui/cli languages: %+v", doc.Panel)
	}
	doc.Panel.CLILanguage = "en"
	diff := spec.Diff(spec.Export(st.cfg, st.store), doc, false, false)
	if !diff.HasChanges {
		t.Fatalf("expected spec.Diff to detect cli_language change")
	}
	if _, err := spec.Apply(context.Background(), st.cfg, st.store, st.portMgr, doc, spec.ApplyOptions{}); err != nil {
		t.Fatalf("spec.Apply failed: %v", err)
	}
	if st.cfg.GetCLILanguage() != "en" {
		t.Fatalf("expected cli_language=en after spec.Apply, got %q", st.cfg.GetCLILanguage())
	}
}

func TestAudit2SecurityFixesRebind2FASetupCapAndVerify2FARateLimit(t *testing.T) {
	st := newTestStack(t)
	st.cfg.SetPassword("StrongAudit!047")
	_ = st.cfg.Save()
	handler := st.srv.Handler()
	panelPath := st.cfg.EffectivePanelPath()

	doJSON := func(ip, method, target string, body any, cookie *http.Cookie) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req := httptest.NewRequest(method, target, &buf)
		req.RemoteAddr = ip + ":55111"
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

	loginRR := doJSON("198.51.100.80", http.MethodPost, panelPath+"/api/auth/login", map[string]string{
		"username": st.cfg.Username,
		"password": "StrongAudit!047",
	}, nil)
	var sid *http.Cookie
	for _, ck := range loginRR.Result().Cookies() {
		if ck.Name == "sid" {
			sid = ck
		}
	}
	if sid == nil {
		t.Fatal("missing sid")
	}

	setupRR := doJSON("198.51.100.80", http.MethodPost, panelPath+"/api/admin/2fa/setup", map[string]string{
		"password": "StrongAudit!047",
	}, sid)
	var setupResp struct {
		SetupToken string `json:"setup_token"`
		Secret     string `json:"secret"`
	}
	_ = json.Unmarshal(setupRR.Body.Bytes(), &setupResp)
	realCode, _ := totp.CodeAt(setupResp.Secret, time.Now().UTC())
	wrongCode := "000000"
	if realCode == wrongCode {
		wrongCode = "111111"
	}
	for i := 1; i <= 5; i++ {
		badEn := doJSON("198.51.100.80", http.MethodPost, panelPath+"/api/admin/2fa/enable", map[string]string{
			"setup_token": setupResp.SetupToken,
			"code":        wrongCode,
		}, sid)
		if badEn.Code != http.StatusBadRequest || !strings.Contains(badEn.Body.String(), `"error_code":"TOTP_CODE_INVALID"`) {
			t.Fatalf("attempt %d: expected 400 TOTP_CODE_INVALID, got %d: %s", i, badEn.Code, badEn.Body.String())
		}
	}

	afterCap := doJSON("198.51.100.80", http.MethodPost, panelPath+"/api/admin/2fa/enable", map[string]string{
		"setup_token": setupResp.SetupToken,
		"code":        realCode,
	}, sid)
	if afterCap.Code != http.StatusBadRequest || !strings.Contains(afterCap.Body.String(), `"error_code":"TOTP_SETUP_EXPIRED"`) {
		t.Fatalf("expected setup token revoked after 5 fails, got %d: %s", afterCap.Code, afterCap.Body.String())
	}

	setupRR2 := doJSON("198.51.100.80", http.MethodPost, panelPath+"/api/admin/2fa/setup", map[string]string{
		"password": "StrongAudit!047",
	}, sid)
	_ = json.Unmarshal(setupRR2.Body.Bytes(), &setupResp)
	liveCode, _ := totp.CodeAt(setupResp.Secret, time.Now().UTC())
	enRR := doJSON("198.51.100.80", http.MethodPost, panelPath+"/api/admin/2fa/enable", map[string]string{
		"setup_token": setupResp.SetupToken,
		"code":        liveCode,
	}, sid)
	if enRR.Code != http.StatusOK {
		t.Fatalf("enable 2fa failed: %d %s", enRR.Code, enRR.Body.String())
	}
	var enResp struct {
		RecoveryCodes []string `json:"recovery_codes"`
	}
	_ = json.Unmarshal(enRR.Body.Bytes(), &enResp)

	rebindNoCode := doJSON("198.51.100.80", http.MethodPost, panelPath+"/api/admin/2fa/setup", map[string]string{
		"password": "StrongAudit!047",
	}, sid)
	if rebindNoCode.Code != http.StatusBadRequest || !strings.Contains(rebindNoCode.Body.String(), `"error_code":"TOTP_CURRENT_CODE_REQUIRED"`) {
		t.Fatalf("expected 400 TOTP_CURRENT_CODE_REQUIRED on rebind without code, got %d: %s", rebindNoCode.Code, rebindNoCode.Body.String())
	}

	rebindOK := doJSON("198.51.100.80", http.MethodPost, panelPath+"/api/admin/2fa/setup", map[string]string{
		"password":     "StrongAudit!047",
		"current_code": enResp.RecoveryCodes[0],
	}, sid)
	if rebindOK.Code != http.StatusOK {
		t.Fatalf("expected 200 on rebind with valid current_code, got %d: %s", rebindOK.Code, rebindOK.Body.String())
	}

	for i := 1; i <= 4; i++ {
		rr := doJSON("203.0.113.99", http.MethodPost, panelPath+"/api/auth/verify-2fa", map[string]string{
			"challenge_token": fmt.Sprintf("forged-%d", i),
			"code":            "123456",
		}, nil)
		if rr.Code != http.StatusUnauthorized || !strings.Contains(rr.Body.String(), `"error_code":"TOTP_CHALLENGE_EXPIRED"`) {
			t.Fatalf("forged challenge #%d: expected 401 TOTP_CHALLENGE_EXPIRED, got %d: %s", i, rr.Code, rr.Body.String())
		}
	}
	fifth := doJSON("203.0.113.99", http.MethodPost, panelPath+"/api/auth/verify-2fa", map[string]string{
		"challenge_token": "forged-5",
		"code":            "123456",
	}, nil)
	if fifth.Code != http.StatusTooManyRequests || !strings.Contains(fifth.Body.String(), `"error_code":"LOGIN_RATE_LIMITED"`) {
		t.Fatalf("5th forged challenge must trigger 429 LOGIN_RATE_LIMITED, got %d: %s", fifth.Code, fifth.Body.String())
	}
}

func TestAudit2ProbeTailHopsTracepathLocalhostAndOpenBorders(t *testing.T) {

	longTrace := strings.Join([]string{
		"traceroute to 202.96.128.86 (202.96.128.86), 20 hops max",
		" 1  10.0.0.1  0.4 ms",
		" 2  192.0.2.1  1.2 ms",
		" 3  192.0.2.2  2.5 ms",
		" 4  192.0.2.3  5.1 ms",
		" 5  198.51.100.1  12.4 ms",
		" 6  198.51.100.2  28.0 ms",
		" 7  198.51.100.3  45.3 ms",
		" 8  203.0.113.1  88.2 ms",
		" 9  203.0.113.2  110.5 ms",
		"10  59.43.188.12  145.7 ms",
		"11  59.43.246.9  158.1 ms",
		"12  202.96.128.86  162.4 ms",
	}, "\n")
	cls := probe.ClassifyReturnRoute("China Telecom", "202.96.128.86", longTrace)
	if cls.HopCount != 12 || !strings.Contains(cls.BackboneClass, "CN2") {
		t.Fatalf("expected 12 hops and CN2 classification, got hops=%d class=%q", cls.HopCount, cls.BackboneClass)
	}
	foundTailCN2 := false
	for _, h := range cls.KeyHops {
		if h == "59.43.188.12" {
			foundTailCN2 = true
		}
	}
	if !foundTailCN2 {
		t.Fatalf("expected KeyHops to preserve tail CN2 hop 59.43.188.12, got %v", cls.KeyHops)
	}

	tpAllTimeout := " 1?: [LOCALHOST]                      0.012ms pmtu 1500\n 1:  no reply\n 2:  no reply\n"
	tpRes := probe.ClassifyReturnRoute("China Unicom", "210.22.97.1", tpAllTimeout)
	if tpRes.HopCount != 0 || tpRes.AvgRTTMs != 0 {
		t.Fatalf("expected tracepath [LOCALHOST] timeout to yield 0 hops & 0 RTT, got hops=%d rtt=%v", tpRes.HopCount, tpRes.AvgRTTMs)
	}

	st := newTestStack(t)
	app := &cli.App{Cfg: st.cfg, Store: st.store}
	card := app.RenderCompactLoginCard("TempPass!1", "")
	if strings.Contains(card, "┐") || strings.Contains(card, "┘") {
		t.Fatalf("RenderCompactLoginCard must use open-ended borders (no right-closing ┐/┘):\n%s", card)
	}

	uiHandler := webui.Handler()
	cssRR := httptest.NewRecorder()
	uiHandler.ServeHTTP(cssRR, httptest.NewRequest(http.MethodGet, "/styles.css", nil))
	css := cssRR.Body.String()
	for _, want := range []string{"border-inline-end", "text-align: start", "inset-inline-end", "unicode-bidi: isolate", "direction: ltr"} {
		if !strings.Contains(css, want) {
			t.Fatalf("styles.css missing RTL/logical property groundwork %q", want)
		}
	}
	htmlRR := httptest.NewRecorder()
	uiHandler.ServeHTTP(htmlRR, httptest.NewRequest(http.MethodGet, "/", nil))
	if !strings.Contains(htmlRR.Body.String(), `dir="ltr"`) {
		t.Fatalf("index.html missing explicit dir attribute")
	}
	jsRR := httptest.NewRecorder()
	uiHandler.ServeHTTP(jsRR, httptest.NewRequest(http.MethodGet, "/app-core.js", nil))
	for _, want := range []string{"applyLocaleMeta", "LOGIN_RATE_LIMITED", "TOTP_CHALLENGE_EXPIRED"} {
		if !strings.Contains(jsRR.Body.String(), want) {
			t.Fatalf("app-core.js missing groundwork token %q", want)
		}
	}
	_ = config.Version
}
