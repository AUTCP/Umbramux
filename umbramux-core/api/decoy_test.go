package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/umbramux/umbramux/umbramux-core/config"
)

func newDecoyTestServer(t *testing.T) *Server {
	t.Helper()
	cfg := config.Default(t.TempDir())
	return &Server{
		cfg:               cfg,
		decoyAllowPrivate: true,
	}
}

func TestDecoyCloseMode(t *testing.T) {
	srv := newDecoyTestServer(t)
	snap := srv.cfg.Snapshot()
	snap.DecoyMode = config.DecoyModeClose

	rec := httptest.NewRecorder()
	srv.serveStealthDecoy(rec, httptest.NewRequest(http.MethodGet, "/", nil), &snap)
	if rec.Code != 444 || rec.Body.Len() != 0 {
		t.Fatalf("expected 444 empty close fallback, got %d body=%q", rec.Code, rec.Body.String())
	}
}

func TestDecoyMimicProfiles(t *testing.T) {
	srv := newDecoyTestServer(t)
	snap := srv.cfg.Snapshot()
	snap.DecoyMode = config.DecoyModeMimic

	for _, tc := range []struct {
		profile      string
		wantServer   string
		wantContains string
	}{
		{config.DecoyMimicNginx, "nginx", "404 Not Found"},
		{config.DecoyMimicCaddy, "Caddy", ""},
		{config.DecoyMimicGo, "", "404 page not found"},
	} {
		snap.DecoyMimicProfile = tc.profile
		rec := httptest.NewRecorder()
		srv.serveStealthDecoy(rec, httptest.NewRequest(http.MethodGet, "/", nil), &snap)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("profile %s expected 404, got %d", tc.profile, rec.Code)
		}
		if tc.wantServer != "" && !strings.HasPrefix(rec.Header().Get("Server"), tc.wantServer) {
			t.Fatalf("profile %s expected Server prefix %q, got %q", tc.profile, tc.wantServer, rec.Header().Get("Server"))
		}
		if tc.wantContains != "" && !strings.Contains(rec.Body.String(), tc.wantContains) {
			t.Fatalf("profile %s body %q missing %q", tc.profile, rec.Body.String(), tc.wantContains)
		}
		if strings.Contains(strings.ToLower(rec.Body.String()), "umb") {
			t.Fatalf("profile %s leaked fingerprint: %q", tc.profile, rec.Body.String())
		}
	}

	snap.DecoyMimicProfile = config.DecoyMimicMixed
	for i := 0; i < 12; i++ {
		rec := httptest.NewRecorder()
		srv.serveStealthDecoy(rec, httptest.NewRequest(http.MethodGet, "/", nil), &snap)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("mixed profile iteration %d expected 404, got %d", i, rec.Code)
		}
	}
}

func TestDecoyCustomHTMLPlaceholderFallback(t *testing.T) {
	srv := newDecoyTestServer(t)
	snap := srv.cfg.Snapshot()
	snap.DecoyMode = config.DecoyModeCustomHTML

	rec := httptest.NewRecorder()
	srv.serveStealthDecoy(rec, httptest.NewRequest(http.MethodGet, "/", nil), &snap)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("custom_html placeholder expected 404 fallback, got %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "Service Operational") {
		t.Fatalf("legacy Service Operational card must be retired")
	}
}

func TestDecoyProxyModes(t *testing.T) {
	var hits atomic.Int64
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprintf(w, "<html><head><title>Up</title></head><body>path=%s hit=%d</body></html>", r.URL.Path, n)
	}))
	defer upstream.Close()

	srv := newDecoyTestServer(t)
	snap := srv.cfg.Snapshot()
	snap.DecoyMode = config.DecoyModeProxy
	snap.DecoyProxyTarget = upstream.URL

	snap.DecoyProxyMode = config.DecoyProxyLive
	r1 := httptest.NewRecorder()
	srv.serveStealthDecoy(r1, httptest.NewRequest(http.MethodGet, "/", nil), &snap)
	r2 := httptest.NewRecorder()
	srv.serveStealthDecoy(r2, httptest.NewRequest(http.MethodGet, "/", nil), &snap)
	if r1.Code != http.StatusOK || r2.Code != http.StatusOK || r1.Body.String() == r2.Body.String() {
		t.Fatalf("live mode should forward each request, got r1=%q r2=%q", r1.Body.String(), r2.Body.String())
	}

	snap.DecoyProxyMode = config.DecoyProxySnapshot
	s1 := httptest.NewRecorder()
	srv.serveStealthDecoy(s1, httptest.NewRequest(http.MethodGet, "/", nil), &snap)
	beforeHits := hits.Load()
	s2 := httptest.NewRecorder()
	srv.serveStealthDecoy(s2, httptest.NewRequest(http.MethodGet, "/", nil), &snap)
	if s1.Code != http.StatusOK || s2.Code != http.StatusOK || s1.Body.String() != s2.Body.String() {
		t.Fatalf("snapshot mode must serve identical cached page, got s1=%q s2=%q", s1.Body.String(), s2.Body.String())
	}
	if hits.Load() != beforeHits {
		t.Fatalf("snapshot mode must not re-fetch upstream after initial capture")
	}
	if !strings.Contains(s1.Body.String(), "<base href=") {
		t.Fatalf("snapshot mode should inject base tag for HTML, got %q", s1.Body.String())
	}

	snap.DecoyProxyMode = config.DecoyProxyHybrid
	hRoot := httptest.NewRecorder()
	srv.serveStealthDecoy(hRoot, httptest.NewRequest(http.MethodGet, "/", nil), &snap)
	if hRoot.Body.String() != s1.Body.String() {
		t.Fatalf("hybrid mode root should serve cached snapshot")
	}
	hSub := httptest.NewRecorder()
	srv.serveStealthDecoy(hSub, httptest.NewRequest(http.MethodGet, "/about", nil), &snap)
	if hSub.Code != http.StatusOK || !strings.Contains(hSub.Body.String(), "path=/about") {
		t.Fatalf("hybrid mode subpath should live-forward, got %d %q", hSub.Code, hSub.Body.String())
	}
}

func TestValidateDecoyProxyTargetSSRF(t *testing.T) {
	badTargets := []string{
		"",
		(&url.URL{Scheme: "ftp", Host: "example.com"}).String(),
		(&url.URL{Scheme: "http", Host: "127.0.0.1:8080"}).String(),
		(&url.URL{Scheme: "http", Host: "localhost", Path: "/test"}).String(),
		(&url.URL{Scheme: "http", Host: "169.254.10.20", Path: "/"}).String(),
		(&url.URL{Scheme: "http", Host: "10.0.0.1", Path: "/"}).String(),
	}
	for _, bad := range badTargets {
		if _, err := validateDecoyProxyTarget(bad, false); err == nil {
			t.Fatalf("expected SSRF/invalid target %q to be rejected", bad)
		}
	}
	good := (&url.URL{Scheme: "https", Host: "example.com"}).String()
	if _, err := validateDecoyProxyTarget(good, false); err != nil {
		t.Fatalf("expected %s to be accepted, got %v", good, err)
	}
}

func TestAdminSecurityPolicyDecoyRoundTrip(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, "<html><head><title>Mirror</title></head><body>ok</body></html>")
	}))
	defer upstream.Close()

	srv := newDecoyTestServer(t)
	payload, _ := json.Marshal(map[string]any{
		"decoy_mode":             config.DecoyModeProxy,
		"decoy_mimic_profile":    config.DecoyMimicNginx,
		"decoy_proxy_mode":       config.DecoyProxyHybrid,
		"decoy_proxy_target":     upstream.URL,
		"strict_sni":             true,
		"refresh_decoy_snapshot": true,
	})
	putReq := httptest.NewRequest(http.MethodPut, "/api/v1/admin/security-policy", bytes.NewReader(payload))
	putRec := httptest.NewRecorder()
	if !srv.handleAdminSecurityRoute(putRec, putReq, "admin/security-policy", "api_key", "") {
		t.Fatalf("expected admin/security-policy PUT to be handled")
	}
	if putRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on PUT, got %d: %s", putRec.Code, putRec.Body.String())
	}
	var putResp map[string]any
	if err := json.Unmarshal(putRec.Body.Bytes(), &putResp); err != nil {
		t.Fatal(err)
	}
	if putResp["decoy_mode"] != config.DecoyModeProxy || putResp["decoy_proxy_mode"] != config.DecoyProxyHybrid || putResp["strict_sni"] != true || putResp["snapshot_refreshed"] != true {
		t.Fatalf("unexpected PUT response: %+v", putResp)
	}

	getReq := httptest.NewRequest(http.MethodGet, "/api/v1/admin/security-policy", nil)
	getRec := httptest.NewRecorder()
	if !srv.handleAdminSecurityRoute(getRec, getReq, "admin/security-policy", "api_key", "") {
		t.Fatalf("expected admin/security-policy GET to be handled")
	}
	var getResp map[string]any
	if err := json.Unmarshal(getRec.Body.Bytes(), &getResp); err != nil {
		t.Fatal(err)
	}
	if getResp["decoy_mode"] != config.DecoyModeProxy || getResp["decoy_mimic_profile"] != config.DecoyMimicNginx || getResp["decoy_proxy_target"] != upstream.URL || getResp["strict_sni"] != true || getResp["decoy_snapshot_cached"] != true {
		t.Fatalf("unexpected GET response: %+v", getResp)
	}
}
