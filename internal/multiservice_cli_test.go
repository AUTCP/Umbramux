package internal_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/umbramux/umbramux/cli"
	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/appstore"
	"github.com/umbramux/umbramux/webui"
)

func TestMultiServiceCasaOSCustomNetworksAndCleanCoexistence(t *testing.T) {
	multiSvcCasaYAML := `
name: big-bear-blog
services:
  mariadb:
    image: mariadb:11.4
    environment:
      - MARIADB_ROOT_PASSWORD=secret-db-pass
    volumes:
      - /DATA/AppData/$AppID/db:/var/lib/mysql
    networks:
      - blog_internal
  webapp:
    image: ghost:5-alpine
    ports:
      - "2368:2368"
    environment:
      - PUID=$PUID
      - TZ=$TZ
    volumes:
      - /DATA/AppData/$AppID/content:/var/lib/ghost/content
    networks:
      - blog_internal
networks:
  blog_internal:
    driver: bridge
x-casaos:
  main: webapp
  title:
    en_us: Ghost Blog Stack
  category: CMS
  port_map: "2368"
  index: /
`
	mf, rep := appstore.ParseComposeAppManifest(multiSvcCasaYAML, "ghost", "bigbear-casaos", "https://example.org/ghost")
	if !rep.Valid || mf.PrimaryService != "webapp" {
		t.Fatalf("expected PrimaryService=webapp (not mariadb), got valid=%v primary=%q", rep.Valid, mf.PrimaryService)
	}
	foundReloc := false
	for _, f := range rep.Findings {
		if f.Code == "CASAOS_DATA_RELOCATE" {
			foundReloc = true
		}
		if f.Code == "SENSITIVE_HOST_MOUNT" || f.Code == "BROAD_HOST_MOUNT" {
			t.Fatalf("CasaOS /DATA/AppData path must not trigger host mount alarm: %+v", f)
		}
	}
	if !foundReloc {
		t.Fatalf("expected CASAOS_DATA_RELOCATE info finding in %+v", rep.Findings)
	}
	envKeys := map[string]string{}
	for _, ev := range mf.EnvVars {
		envKeys[ev.Key] = ev.Default
	}
	if _, ok := envKeys["AppID"]; !ok || envKeys["PUID"] != "1000" || envKeys["TZ"] != "Etc/UTC" {
		t.Fatalf("expected unbraced CasaOS vars extracted with defaults, got %+v", envKeys)
	}

	st := newTestStack(t)
	ts := httptest.NewServer(st.srv.Handler())
	defer ts.Close()
	token := st.cfg.GetAPIToken()

	doReq := func(method, path string, body any) (*http.Response, []byte) {
		t.Helper()
		var rdr io.Reader
		if body != nil {
			raw, _ := json.Marshal(body)
			rdr = bytes.NewReader(raw)
		}
		req, _ := http.NewRequest(method, ts.URL+"/api/v1"+path, rdr)
		req.Header.Set("Authorization", "Bearer "+token)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		data, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return resp, data
	}

	resp, _ := doReq(http.MethodPost, "/appstore/disclaimer/accept", map[string]any{"accept": true})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("accept disclaimer -> %d", resp.StatusCode)
	}

	resp, data := doReq(http.MethodPost, "/appstore/templates/deploy", map[string]any{
		"template_id":   "openspeedtest",
		"instance_name": "speed-site",
		"host_port":     0,
		"domain":        "speed.example.com",
		"bind_port_443": true,
		"auto_start":    true,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("deploy openspeedtest -> %d: %s", resp.StatusCode, string(data))
	}

	resp, data = doReq(http.MethodPost, "/appstore/deploy", map[string]any{
		"compose_yaml":  multiSvcCasaYAML,
		"app_id":        "ghost",
		"source_id":     "bigbear-casaos",
		"instance_name": "my-blog",
		"domain":        "blog.example.com",
		"bind_port_443": true,
		"auto_start":    true,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("deploy multi-service ghost -> %d: %s", resp.StatusCode, string(data))
	}

	compRaw, err := st.esc.ReadFile("my-blog", "docker-compose.yml")
	if err != nil {
		t.Fatalf("read my-blog compose: %v", err)
	}
	if strings.Contains(compRaw, "/DATA/AppData/") || !strings.Contains(compRaw, "./data/content:/var/lib/ghost/content") {
		t.Fatalf("expected /DATA/AppData relocated to ./data:\n%s", compRaw)
	}

	ovRaw, err := st.esc.ReadFile("my-blog", "docker-compose.override.yml")
	if err != nil {
		t.Fatalf("read my-blog override: %v", err)
	}
	if !strings.Contains(ovRaw, "  webapp:\n") || !strings.Contains(ovRaw, "umbramux-net:") || !strings.Contains(ovRaw, "- my-blog") {
		t.Fatalf("expected override to attach umbramux-net alias on webapp while keeping blog_internal:\n%s", ovRaw)
	}
	if strings.Contains(ovRaw, "  mariadb:\n") {
		t.Fatalf("override must not attach primary alias onto mariadb:\n%s", ovRaw)
	}

	envRaw, err := st.esc.ReadFile("my-blog", ".env")
	if err != nil || !strings.Contains(envRaw, "AppID=my-blog") {
		t.Fatalf("expected AppID=my-blog seeded in .env (err=%v):\n%s", err, envRaw)
	}

	if err := st.orch.Remove(context.Background(), "my-blog", true); err != nil {
		t.Fatalf("remove my-blog: %v", err)
	}
	var hasBlog, hasSpeed bool
	for _, mr := range st.portMgr.ListMidNginxRoutes() {
		if mr.Domain == "blog.example.com" {
			hasBlog = true
		}
		if mr.Domain == "speed.example.com" {
			hasSpeed = true
		}
	}
	if hasBlog {
		t.Fatalf("expected deleted app route blog.example.com to be cleaned up")
	}
	if !hasSpeed {
		t.Fatalf("deleting my-blog must preserve coexisting speed.example.com 443 route")
	}

	cheat := cli.RenderCommandCheatsheet("en")
	if !strings.Contains(cheat, "templates|scan") || !strings.Contains(cheat, "supplement") {
		t.Fatalf("CLI cheatsheet missing commands:\n%s", cheat)
	}

	uiHandler := webui.Handler()
	for _, tc := range []struct {
		path string
		want []string
	}{
		{"/", []string{"v" + contract.Master}},
		{"/tab-docker.js", []string{"App Store", "Open in Tab 03", "isBuiltinApp", "isThirdPartyApp"}},
		{"/tab-proxy.js", []string{"03 App &amp; Runtime"}},
	} {
		rr := httptest.NewRecorder()
		uiHandler.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rr.Code != http.StatusOK {
			t.Fatalf("GET %s -> %d", tc.path, rr.Code)
		}
		for _, tok := range tc.want {
			if !strings.Contains(rr.Body.String(), tok) {
				t.Fatalf("Web UI asset %s missing token %q", tc.path, tok)
			}
		}
	}
}
