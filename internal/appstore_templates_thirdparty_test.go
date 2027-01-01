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

	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/appstore"
	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/webui"
)

func TestBuiltinTemplatesDeployAnd443Routing(t *testing.T) {
	st := newTestStack(t)
	_ = st.cfg.Update(func(c *config.Config) error {
		c.ImageRegistryMirror = "mirror.example.com"
		return nil
	})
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

	resp, data := doReq(http.MethodGet, "/appstore/templates", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /appstore/templates -> %d: %s", resp.StatusCode, string(data))
	}
	var listResp struct {
		SchemaVersion string                           `json:"schema_version"`
		Templates     []appstore.BuiltinTemplateDetail `json:"templates"`
	}
	_ = json.Unmarshal(data, &listResp)
	if listResp.SchemaVersion != appstore.SchemaVersion || len(listResp.Templates) != 5 {
		t.Fatalf("expected 5 built-in templates, got %d (%s)", len(listResp.Templates), listResp.SchemaVersion)
	}

	resp, data = doReq(http.MethodPost, "/appstore/templates/deploy", map[string]any{
		"template_id":   "filebrowser",
		"instance_name": "my-files",
		"host_port":     0,
		"domain":        "files.example.com",
		"bind_port_443": true,
		"auto_start":    true,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("deploy filebrowser with 443 -> %d: %s", resp.StatusCode, string(data))
	}
	var depResp struct {
		Instance    model.Instance `json:"instance"`
		WebUIURL    string         `json:"web_ui_url"`
		BoundDomain string         `json:"bound_domain"`
	}
	_ = json.Unmarshal(data, &depResp)
	if depResp.Instance.ID != "my-files" || depResp.BoundDomain != "files.example.com" || depResp.WebUIURL != "https://files.example.com" {
		t.Fatalf("unexpected filebrowser deploy response: %+v", depResp)
	}
	comp, err := st.esc.ReadFile("my-files", "docker-compose.yml")
	if err != nil || !strings.Contains(comp, "mirror.example.com/filebrowser/filebrowser:v2.31.2") {
		t.Fatalf("expected mirror-rewritten filebrowser image in compose (err=%v):\n%s", err, comp)
	}

	resp, data = doReq(http.MethodPost, "/appstore/templates/deploy", map[string]any{
		"template_id":   "vlmcsd-kms",
		"domain":        "kms.example.com",
		"bind_port_443": true,
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("non-HTTP KMS template must reject bind_port_443=true, got %d: %s", resp.StatusCode, string(data))
	}

	resp, data = doReq(http.MethodPost, "/appstore/templates/deploy", map[string]any{
		"template_id": "vlmcsd-kms",
		"host_port":   1688,
		"auto_start":  true,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("deploy vlmcsd-kms -> %d: %s", resp.StatusCode, string(data))
	}

	resp, _ = doReq(http.MethodPost, "/appstore/templates/deploy", map[string]any{
		"template_id":   "vlmcsd-kms",
		"instance_name": "kms-dup",
		"host_port":     1688,
	})
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 host port conflict on 1688, got %d", resp.StatusCode)
	}
}

func TestCasaOSParserSSRFFetcherAndThirdPartyDeployGates(t *testing.T) {
	casaYAML := `
name: memos
services:
  memos:
    image: neosmemo/memos:0.23.0
    ports:
      - "5230:5230"
    environment:
      - MEMOS_MODE=${MEMOS_MODE:-prod}
      - DB_PASSWORD=${DB_PASSWORD:-changeme}
    volumes:
      - ./data:/var/opt/memos
x-casaos:
  title:
    en_us: Memos Notes
  tagline:
    en_us: Lightweight self-hosted note taking service
  category: Productivity
  port_map: "5230"
  index: /explore
  scheme: http
`
	mf, rep := appstore.ParseComposeAppManifest(casaYAML, "memos", "mock-store", "https://example.org/memos")
	if !rep.Valid || rep.RiskLevel != "low" || !rep.HasCasaOSMeta {
		t.Fatalf("unexpected CasaOS scan report: %+v", rep)
	}
	if mf.Name != "Memos Notes" || mf.Category != "Productivity" || mf.WebUIPort != 5230 || mf.WebUIPath != "/explore" || !mf.Supports443 {
		t.Fatalf("unexpected parsed CasaOS manifest: %+v", mf)
	}
	foundMode := false
	foundSecret := false
	for _, ev := range mf.EnvVars {
		if ev.Key == "MEMOS_MODE" && ev.Default == "prod" {
			foundMode = true
		}
		if ev.Key == "DB_PASSWORD" && ev.Secret {
			foundSecret = true
		}
	}
	if !foundMode || !foundSecret {
		t.Fatalf("expected parsed ENV defaults and secret detection: %+v", mf.EnvVars)
	}

	rawNorm := appstore.NormalizeRemoteComposeURL("https://github.com/IceWhaleTech/CasaOS-AppStore/blob/main/Apps/Syncthing/docker-compose.yml")
	if rawNorm != "https://raw.githubusercontent.com/IceWhaleTech/CasaOS-AppStore/main/Apps/Syncthing/docker-compose.yml" {
		t.Fatalf("unexpected GitHub blob->raw normalization: %q", rawNorm)
	}

	safeFetcher := appstore.NewFetcher("umbramux-test")
	for _, bad := range []string{
		"https://127.0.0.1/compose.yml",
		"https://169.254.169.254/latest/meta-data",
		"http://example.com/compose.yml",
	} {
		if _, err := safeFetcher.FetchRemoteCompose(context.Background(), bad); err == nil {
			t.Fatalf("safe Fetcher must reject SSRF/non-HTTPS URL %q", bad)
		}
	}

	var mockStoreURL string
	mockRemote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/catalog.json":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"schema": appstore.SchemaVersion,
				"apps": []map[string]any{
					{
						"id":          "memos",
						"name":        "Memos Notes",
						"category":    "Productivity",
						"summary":     "Self-hosted notes",
						"compose_url": mockStoreURL + "/memos.yml",
					},
				},
			})
		case "/memos.yml":
			_, _ = io.WriteString(w, casaYAML)
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockRemote.Close()
	mockStoreURL = mockRemote.URL

	st := newTestStack(t)
	st.srv.SetAppFetcher(appstore.NewTestFetcher(mockRemote.Client()))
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

	resp, _ := doReq(http.MethodPost, "/appstore/fetch-compose", map[string]any{"compose_yaml": casaYAML})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("fetch-compose before disclaimer must fail with 400, got %d", resp.StatusCode)
	}
	resp, _ = doReq(http.MethodPost, "/appstore/deploy", map[string]any{"compose_yaml": casaYAML})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("deploy before disclaimer must fail with 400, got %d", resp.StatusCode)
	}

	resp, _ = doReq(http.MethodPost, "/appstore/disclaimer/accept", map[string]any{"accept": true})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("accept disclaimer -> %d", resp.StatusCode)
	}

	_ = st.cfg.Update(func(c *config.Config) error {
		c.AppStore.Sources = []config.AppStoreSource{
			{ID: "mock-store", Name: "Mock Store", URL: mockStoreURL + "/catalog.json", Format: appstore.FormatUmbramuxV1, Enabled: true},
		}
		return nil
	})

	resp, data := doReq(http.MethodGet, "/appstore/catalog", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /appstore/catalog -> %d: %s", resp.StatusCode, string(data))
	}
	var catResp struct {
		DisclaimerAccepted bool                       `json:"disclaimer_accepted"`
		Apps               []appstore.CatalogAppEntry `json:"apps"`
	}
	_ = json.Unmarshal(data, &catResp)
	if !catResp.DisclaimerAccepted || len(catResp.Apps) != 1 || catResp.Apps[0].ID != "memos" {
		t.Fatalf("unexpected catalog response: %+v", catResp)
	}

	resp, data = doReq(http.MethodPost, "/appstore/fetch-compose", map[string]any{
		"url":         mockStoreURL + "/memos.yml",
		"fallback_id": "memos",
		"source_id":   "mock-store",
	})
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(data), "Memos Notes") {
		t.Fatalf("POST /appstore/fetch-compose -> %d: %s", resp.StatusCode, string(data))
	}

	dangerYAML := "services:\n  rootbox:\n    image: alpine:3.21\n    privileged: true\n"
	resp, _ = doReq(http.MethodPost, "/appstore/deploy", map[string]any{
		"compose_yaml": dangerYAML,
		"ack_risks":    false,
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 when ack_risks is false on privileged compose, got %d", resp.StatusCode)
	}
	resp, _ = doReq(http.MethodPost, "/appstore/deploy", map[string]any{
		"compose_yaml":         dangerYAML,
		"ack_risks":            true,
		"override_strict_scan": false,
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 when strict scan blocks critical compose without override, got %d", resp.StatusCode)
	}

	resp, _ = doReq(http.MethodPost, "/appstore/deploy", map[string]any{
		"compose_yaml": casaYAML,
		"env":          map[string]string{"BAD_PATH": "/var/run/docker.sock"},
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for docker.sock env injection, got %d", resp.StatusCode)
	}

	resp, data = doReq(http.MethodPost, "/appstore/deploy", map[string]any{
		"url":           mockStoreURL + "/memos.yml",
		"app_id":        "memos",
		"source_id":     "mock-store",
		"instance_name": "my-memos",
		"domain":        "notes.example.com",
		"bind_port_443": true,
		"env":           map[string]string{"MEMOS_MODE": "prod", "DB_PASSWORD": "strong-secret-value"},
		"auto_start":    true,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("deploy memos third-party -> %d: %s", resp.StatusCode, string(data))
	}
	var extDep struct {
		Instance    model.Instance `json:"instance"`
		WebUIURL    string         `json:"web_ui_url"`
		BoundDomain string         `json:"bound_domain"`
	}
	_ = json.Unmarshal(data, &extDep)
	if extDep.Instance.ID != "my-memos" || extDep.BoundDomain != "notes.example.com" || extDep.WebUIURL != "https://notes.example.com/explore" {
		t.Fatalf("unexpected third-party deploy result: %+v", extDep)
	}
	envFile, err := st.esc.ReadFile("my-memos", ".env")
	if err != nil || !strings.Contains(envFile, "DB_PASSWORD=strong-secret-value") {
		t.Fatalf("expected .env persisted for third-party app (err=%v):\n%s", err, envFile)
	}

	uiHandler := webui.Handler()
	for _, tc := range []struct {
		path string
		want []string
	}{
		{"/", []string{"v" + contract.Master}},
		{"/tab-apps.js", []string{
			"/appstore/templates",
			"/appstore/templates/deploy",
			"/appstore/catalog",
			"openBuiltinTemplateDeployModal",
			"submitBuiltinTemplateDeploy",
		}},
		{"/tab-apps-store.js", []string{
			"/appstore/fetch-compose",
			"/appstore/deploy",
			"refreshExternalCatalog",
			"inspectCatalogApp",
			"fetchAndOpenThirdPartyDeployURL",
			"openThirdPartyDeployFromScan",
			"openThirdPartyDeployModal",
			"submitThirdPartyDeploy",
		}},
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
