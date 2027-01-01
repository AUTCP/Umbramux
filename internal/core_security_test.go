package internal_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/docker"
	"github.com/umbramux/umbramux/umbramux-core/model"
)

func TestPortManagerRedefinitionAndDefaultBackend(t *testing.T) {
	st := newTestStack(t)
	ctx := context.Background()

	cases := []struct {
		in        model.PortTakeoverMode
		want      model.PortTakeoverMode
		wasScoped bool
	}{
		{model.PortModeBypass, model.PortModeDirect, false},
		{model.PortModeFullTakeover, model.PortModeMux, false},
		{model.PortModeScopedDomain, model.PortModeMux, true},
		{model.PortModeCustomConfig, model.PortModeRaw, false},
		{model.PortModeDirect, model.PortModeDirect, false},
		{model.PortModeMux, model.PortModeMux, false},
		{model.PortModeRaw, model.PortModeRaw, false},
	}
	for _, tc := range cases {
		got, wasScoped, err := model.NormalizePortMode(tc.in)
		if err != nil || got != tc.want || wasScoped != tc.wasScoped {
			t.Fatalf("NormalizePortMode(%q) = (%q,%v,%v), want (%q,%v,nil)", tc.in, got, wasScoped, err, tc.want, tc.wasScoped)
		}
	}
	migratedScoped := model.NormalizePortPolicy(model.PortPolicy{Port: 443, Protocol: "tcp", Mode: model.PortModeScopedDomain})
	if migratedScoped.Mode != model.PortModeMux || migratedScoped.DefaultAction != "drop" {
		t.Fatalf("expected scoped_domain migration to mux+drop, got %+v", migratedScoped)
	}

	if _, err := st.portMgr.SetPortMode(443, "tcp", model.PortModeMux, "", "default_backend", "", true); err == nil {
		t.Fatalf("expected error when default_action=default_backend without default_target")
	}

	backendLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer backendLn.Close()
	backendPort := backendLn.Addr().(*net.TCPAddr).Port
	go func() {
		for {
			c, aErr := backendLn.Accept()
			if aErr != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				buf := make([]byte, 512)
				_, _ = conn.Read(buf)
				_, _ = conn.Write([]byte("DEFAULT-BACKEND-OK"))
			}(c)
		}
	}()

	inst, err := st.orch.CreateInstance(docker.CreateInstanceRequest{
		Name:     "vvr-default-target",
		ModuleID: "xray",
	})
	if err != nil {
		t.Fatal(err)
	}
	inst.LoopbackPort = backendPort
	if err := st.store.UpsertInstance(inst); err != nil {
		t.Fatal(err)
	}

	probeLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	outerPort := probeLn.Addr().(*net.TCPAddr).Port
	_ = probeLn.Close()

	pol, err := st.portMgr.SetPortMode(outerPort, "tcp", model.PortModeMux, "", "default_backend", inst.ID, false)
	if err != nil {
		t.Fatalf("SetPortMode mux+default_backend: %v", err)
	}
	if pol.Mode != model.PortModeMux || pol.DefaultAction != "default_backend" || pol.DefaultTarget != inst.ID {
		t.Fatalf("unexpected policy: %+v", pol)
	}

	rCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	if err := st.portMgr.StartOuterRouter(rCtx, "127.0.0.1"); err != nil {
		t.Fatalf("StartOuterRouter: %v", err)
	}
	defer st.portMgr.StopOuterRouter()

	conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", stringFromInt(outerPort)), 2*time.Second)
	if err != nil {
		t.Fatalf("dial outer mux port: %v", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	hello := buildTestTLSClientHello("unmatched.example.org", nil, 0)
	if _, err := conn.Write(hello); err != nil {
		t.Fatal(err)
	}
	reply := make([]byte, 64)
	n, err := conn.Read(reply)
	if err != nil || string(reply[:n]) != "DEFAULT-BACKEND-OK" {
		t.Fatalf("expected DEFAULT-BACKEND-OK from default_backend fallback, got %q err=%v", string(reply[:n]), err)
	}

	dbg := st.portMgr.DebugReport()
	for _, u := range dbg.UnmappedContainers {
		if u.InstanceID == inst.ID {
			t.Fatalf("default_backend target %s must not be reported as unmapped", inst.ID)
		}
	}
}

func stringFromInt(v int) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func TestThreeWayAuthShowOnceKeyTwoLevelPathsAndAntiLeak(t *testing.T) {
	st := newTestStack(t)
	st.cfg.SetPassword("AdminPass#042")
	_ = st.cfg.Save()

	rawCfg, err := os.ReadFile(filepath.Join(st.cfg.DataDir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rawCfg), `"api_token"`) || strings.Contains(string(rawCfg), st.cfg.APIToken) {
		t.Fatalf("config.json must never persist plaintext api_token:\n%s", string(rawCfg))
	}
	if !strings.Contains(string(rawCfg), `"api_key_hash"`) || !strings.Contains(string(rawCfg), `"panel_path"`) || !strings.Contains(string(rawCfg), `"sub_token"`) {
		t.Fatalf("config.json missing security fields:\n%s", string(rawCfg))
	}

	legacyDir := t.TempDir()
	legacyJSON := `{"data_dir":"` + filepath.ToSlash(legacyDir) + `","listen_addr":"0.0.0.0:20530","base_path":"/api/v1","api_token":"legacy-plain-secret-041","username":"admin","password_salt":"s","password_hash":"h"}`
	if err := os.WriteFile(filepath.Join(legacyDir, "config.json"), []byte(legacyJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	migrated, err := config.Load(legacyDir)
	if err != nil {
		t.Fatal(err)
	}
	if !migrated.VerifyToken("legacy-plain-secret-041") {
		t.Fatalf("legacy plaintext api_token must migrate seamlessly to hash")
	}
	if err := migrated.Save(); err != nil {
		t.Fatal(err)
	}
	migratedDisk, _ := os.ReadFile(filepath.Join(legacyDir, "config.json"))
	if strings.Contains(string(migratedDisk), "legacy-plain-secret-041") {
		t.Fatalf("migrated config.json must purge legacy plaintext api_token")
	}

	ts := httptest.NewServer(st.srv.Handler())
	defer ts.Close()

	rootResp, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	rootBodyBytes, _ := io.ReadAll(rootResp.Body)
	rootResp.Body.Close()
	rootLow := strings.ToLower(string(rootBodyBytes))
	for _, banned := range []string{"umb", "umd", "xray", "sing-box", "vless", "proxy", "panel"} {
		if strings.Contains(rootLow, banned) {
			t.Fatalf("root decoy leaked fingerprint %q:\n%s", banned, string(rootBodyBytes))
		}
	}

	hzResp, _ := http.Get(ts.URL + "/healthz")
	hzBody, _ := io.ReadAll(hzResp.Body)
	hzResp.Body.Close()
	if strings.TrimSpace(string(hzBody)) != `{"status":"ok"}` {
		t.Fatalf("expected minimal /healthz, got %s", string(hzBody))
	}

	panelPath := st.cfg.EffectivePanelPath()
	subPath := st.cfg.EffectiveSubPath()

	uiResp, err := http.Get(ts.URL + panelPath + "/dashboard")
	if err != nil || uiResp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s/dashboard failed: resp=%v err=%v", panelPath, uiResp, err)
	}
	uiHTML, _ := io.ReadAll(uiResp.Body)
	uiResp.Body.Close()
	if !strings.Contains(string(uiHTML), `<meta name="app-base" content="`+panelPath+`">`) {
		t.Fatalf("panel HTML missing injected app-base meta")
	}
	if uiResp.Header.Get("X-Frame-Options") != "DENY" || !strings.Contains(uiResp.Header.Get("Content-Security-Policy"), "frame-ancestors 'none'") || uiResp.Header.Get("Referrer-Policy") != "no-referrer" || uiResp.Header.Get("X-Robots-Tag") != "noindex, nofollow" {
		t.Fatalf("missing strict anti-leak headers: %+v", uiResp.Header)
	}

	travResp, _ := http.Get(ts.URL + panelPath + "/..%2f..%2fetc/passwd")
	if travResp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 on path traversal, got %d", travResp.StatusCode)
	}
	travResp.Body.Close()

	tokLoginResp, _ := http.Post(ts.URL+panelPath+"/api/auth/login", "application/json",
		strings.NewReader(`{"token":"`+st.cfg.APIToken+`"}`))
	if tokLoginResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 rejecting API key login on web panel, got %d", tokLoginResp.StatusCode)
	}
	tokLoginResp.Body.Close()

	loginResp, err := http.Post(ts.URL+panelPath+"/api/auth/login", "application/json",
		strings.NewReader(`{"username":"`+st.cfg.Username+`","password":"AdminPass#042"}`))
	if err != nil || loginResp.StatusCode != http.StatusOK {
		t.Fatalf("password login failed: resp=%v err=%v", loginResp, err)
	}
	var sidCookie *http.Cookie
	for _, c := range loginResp.Cookies() {
		if c.Name == "sid" && c.HttpOnly && c.SameSite == http.SameSiteStrictMode {
			sidCookie = c
		}
	}
	loginResp.Body.Close()
	if sidCookie == nil || sidCookie.Path != panelPath+"/" {
		t.Fatalf("expected HttpOnly SameSite=Strict sid cookie scoped to %s/, got %+v", panelPath, sidCookie)
	}

	rootCookieReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/instances", nil)
	rootCookieReq.AddCookie(sidCookie)
	rootCookieResp, _ := http.DefaultClient.Do(rootCookieReq)
	if rootCookieResp.StatusCode != http.StatusNotFound {
		t.Fatalf("root machine API must reject browser session cookie (stealth 404 without Authorization), got %d", rootCookieResp.StatusCode)
	}
	rootCookieResp.Body.Close()

	l2Req, _ := http.NewRequest(http.MethodGet, ts.URL+panelPath+"/api/core/instances", nil)
	l2Req.AddCookie(sidCookie)
	l2Resp, err := http.DefaultClient.Do(l2Req)
	if err != nil || l2Resp.StatusCode != http.StatusOK {
		t.Fatalf("level-2 panel core API with session cookie failed: resp=%v err=%v", l2Resp, err)
	}
	l2Resp.Body.Close()

	origAPIKey := st.cfg.APIToken
	rotReq, _ := http.NewRequest(http.MethodPost, ts.URL+panelPath+"/api/admin/rotate-api-key",
		bytes.NewReader([]byte(`{"password":"AdminPass#042"}`)))
	rotReq.AddCookie(sidCookie)
	rotResp, err := http.DefaultClient.Do(rotReq)
	if err != nil || rotResp.StatusCode != http.StatusOK {
		t.Fatalf("rotate-api-key failed: resp=%v err=%v", rotResp, err)
	}
	var rotBody struct {
		APIKey   string `json:"api_key"`
		Mask     string `json:"api_key_mask"`
		ShowOnce bool   `json:"show_once"`
	}
	_ = json.NewDecoder(rotResp.Body).Decode(&rotBody)
	rotResp.Body.Close()
	if rotBody.APIKey == "" || !rotBody.ShowOnce || rotBody.APIKey == origAPIKey {
		t.Fatalf("unexpected rotate-api-key response: %+v", rotBody)
	}

	oldKeyReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/instances", nil)
	oldKeyReq.Header.Set("Authorization", "Bearer "+origAPIKey)
	oldKeyResp, _ := http.DefaultClient.Do(oldKeyReq)
	if oldKeyResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("old rotated API key must be rejected with 401, got %d", oldKeyResp.StatusCode)
	}
	oldKeyResp.Body.Close()

	newKeyReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/instances", nil)
	newKeyReq.Header.Set("Authorization", "Bearer "+rotBody.APIKey)
	newKeyResp, _ := http.DefaultClient.Do(newKeyReq)
	if newKeyResp.StatusCode != http.StatusOK {
		t.Fatalf("new rotated API key must succeed on root API, got %d", newKeyResp.StatusCode)
	}
	newKeyResp.Body.Close()

	subWithRootKey, _ := http.Get(ts.URL + subPath + "/" + rotBody.APIKey + "/raw")
	if subWithRootKey.StatusCode != http.StatusNotFound {
		t.Fatalf("subscription gate must reject Root API Key with 404, got %d", subWithRootKey.StatusCode)
	}
	subWithRootKey.Body.Close()

	subWithSubTok, _ := http.Get(ts.URL + subPath + "/" + st.cfg.SubToken + "/raw")
	if subWithSubTok.StatusCode != http.StatusOK {
		t.Fatalf("subscription gate must accept independent sub_token, got %d", subWithSubTok.StatusCode)
	}
	subWithSubTok.Body.Close()

	apiWithSubTok, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/instances", nil)
	apiWithSubTok.Header.Set("Authorization", "Bearer "+st.cfg.SubToken)
	apiWithSubTokResp, _ := http.DefaultClient.Do(apiWithSubTok)
	if apiWithSubTokResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("sub_token must never authorize Root Machine API, got %d", apiWithSubTokResp.StatusCode)
	}
	apiWithSubTokResp.Body.Close()

	for i := 0; i < 4; i++ {
		fResp, _ := http.Post(ts.URL+panelPath+"/api/auth/login", "application/json",
			strings.NewReader(`{"username":"`+st.cfg.Username+`","password":"bad"}`))
		if fResp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("attempt %d expected 401, got %d", i+1, fResp.StatusCode)
		}
		fResp.Body.Close()
	}
	lockResp, _ := http.Post(ts.URL+panelPath+"/api/auth/login", "application/json",
		strings.NewReader(`{"username":"`+st.cfg.Username+`","password":"bad"}`))
	if lockResp.StatusCode != http.StatusTooManyRequests || lockResp.Header.Get("Retry-After") == "" {
		t.Fatalf("5th failed login must trigger 429 lockout with Retry-After, got %d", lockResp.StatusCode)
	}
	lockResp.Body.Close()

	_ = st.cfg.Update(func(c *config.Config) error {
		c.AllowedHosts = []string{"panel.allowed.example"}
		c.DecoyMode = "404"
		return nil
	})
	hostReq, _ := http.NewRequest(http.MethodGet, ts.URL+panelPath+"/", nil)
	hostReq.Host = "evil.hijack.example"
	hostResp, _ := http.DefaultClient.Do(hostReq)
	if hostResp.StatusCode != http.StatusNotFound {
		t.Fatalf("mismatched Host must return stealth 404, got %d", hostResp.StatusCode)
	}
	hostResp.Body.Close()

	root404, _ := http.Get(ts.URL + "/")
	if root404.StatusCode != http.StatusNotFound {
		t.Fatalf("decoy_mode=404 must return 404 at root, got %d", root404.StatusCode)
	}
	root404.Body.Close()

	_ = st.cfg.Update(func(c *config.Config) error {
		c.PanelMode = config.PanelModePort443Sync
		c.PanelTLSDomain = "panel.allowed.example"
		return nil
	})
	midCfg := st.portMgr.RenderMidNginxConfig()
	if !strings.Contains(midCfg, "location ^~ "+panelPath) || !strings.Contains(midCfg, "location ^~ "+subPath) {
		t.Fatalf("mid-nginx config must mount hidden panel_path and sub_path:\n%s", midCfg)
	}
}

func TestStandaloneZeroFingerprintTemplates(t *testing.T) {
	tplDir := filepath.Join("..", "templates", "standard")
	entries, err := os.ReadDir(tplDir)
	if err != nil || len(entries) < 5 {
		t.Fatalf("expected standalone templates in %s, got entries=%d err=%v", tplDir, len(entries), err)
	}
	bannedWords := []string{"umbramux", "um-ui", "xray", "sing-box", "vless", "hysteria", "trojan", "vmess"}
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(tplDir, ent.Name()))
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		low := strings.ToLower(text)
		for _, w := range bannedWords {
			if strings.Contains(low, w) {
				t.Fatalf("template %s contains forbidden fingerprint %q", ent.Name(), w)
			}
		}
		noURL := strings.ReplaceAll(text, "://", "")
		if strings.Contains(noURL, "<!--") || strings.Contains(noURL, "/*") || strings.Contains(noURL, "//") {
			t.Fatalf("template %s must contain zero comments", ent.Name())
		}
		if strings.HasSuffix(ent.Name(), ".json") {
			var parsed map[string]any
			if err := json.Unmarshal(raw, &parsed); err != nil {
				t.Fatalf("template %s invalid JSON: %v", ent.Name(), err)
			}
		}
	}
}
