package internal_test

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/spec"
)

func generateTestSelfSignedPEM(t *testing.T, domain string) (string, string) {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: domain},
		DNSNames:     []string{domain, "*." + domain},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(365 * 24 * time.Hour),
		KeyUsage:     x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	return string(certPEM), string(keyPEM)
}

func TestVerticalMultiVPSBidirectionalTopologySubCertAndRollback(t *testing.T) {
	master := newTestStack(t)
	childA := newTestStack(t)
	childB := newTestStack(t)

	_ = master.cfg.Update(func(c *config.Config) error { c.NodeID = "master-01"; c.NodeRole = "master"; return nil })
	_ = childA.cfg.Update(func(c *config.Config) error { c.NodeID = "child-a"; c.NodeRole = "agent"; return nil })
	_ = childB.cfg.Update(func(c *config.Config) error { c.NodeID = "child-b"; c.NodeRole = "agent"; return nil })

	masterTS := httptest.NewServer(master.srv.Handler())
	defer masterTS.Close()
	childATS := httptest.NewServer(childA.srv.Handler())
	defer childATS.Close()
	childBTS := httptest.NewServer(childB.srv.Handler())
	defer childBTS.Close()

	_, roTokB, err := childB.cfg.CreateScopedToken("master-ro", config.TokenScopeReadOnly)
	if err != nil {
		t.Fatal(err)
	}

	doJSON := func(baseURL, panelPath, token, method, path string, headers map[string]string, body any) (*http.Response, []byte) {
		t.Helper()
		var rdr io.Reader
		if body != nil {
			b, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			rdr = bytes.NewReader(b)
		}
		req, err := http.NewRequest(method, baseURL+panelPath+path, rdr)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return resp, raw
	}

	mPanel := master.cfg.EffectivePanelPath()
	mKey := master.cfg.APIToken
	aPanel := childA.cfg.EffectivePanelPath()
	aKey := childA.cfg.APIToken

	resp, raw := doJSON(masterTS.URL, mPanel, mKey, http.MethodPost, "/api/admin/servers", nil, map[string]any{
		"id":                    "child-a",
		"name":                  "Edge-APAC",
		"role":                  "child",
		"peer_id":               "child-a",
		"tags":                  []string{"prod", "apac"},
		"api_url":               childATS.URL,
		"api_token":             aKey,
		"disclosure_level":      "none",
		"reverse_control_scope": "none",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register child-a failed: %d %s", resp.StatusCode, string(raw))
	}

	resp, raw = doJSON(masterTS.URL, mPanel, mKey, http.MethodPost, "/api/admin/servers", nil, map[string]any{
		"id":                    "child-b",
		"name":                  "Edge-EU",
		"role":                  "child",
		"peer_id":               "child-b",
		"tags":                  []string{"prod", "eu"},
		"api_url":               childBTS.URL,
		"api_token":             roTokB,
		"token_scope":           "readonly",
		"disclosure_level":      "none",
		"reverse_control_scope": "none",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register child-b failed: %d %s", resp.StatusCode, string(raw))
	}

	resp, raw = doJSON(masterTS.URL, mPanel, mKey, http.MethodPost, "/api/admin/servers/child-b/ping", nil, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"healthy":true`) {
		t.Fatalf("expected readonly scoped peer token ping to succeed, got %d %s", resp.StatusCode, string(raw))
	}

	resp, raw = doJSON(childATS.URL, aPanel, aKey, http.MethodPost, "/api/admin/servers", nil, map[string]any{
		"id":        "master-01",
		"name":      "HQ-Master",
		"role":      "master",
		"peer_id":   "master-01",
		"api_url":   masterTS.URL,
		"api_token": mKey,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register master on child-a failed: %d %s", resp.StatusCode, string(raw))
	}

	resp, raw = doJSON(masterTS.URL, mPanel, mKey, http.MethodGet, "/api/core/spec/export", map[string]string{
		"X-Umbramux-Server":  "child-a",
		"X-Umbramux-Proxied": "1",
	}, nil)
	if resp.StatusCode != http.StatusBadGateway || !strings.Contains(string(raw), "PROXY_LOOP_PREVENTED") {
		t.Fatalf("expected 502 PROXY_LOOP_PREVENTED, got %d %s", resp.StatusCode, string(raw))
	}

	resp, raw = doJSON(childATS.URL, aPanel, aKey, http.MethodGet, "/api/core/spec/export", map[string]string{
		"X-Umbramux-Server": "master-01",
	}, nil)
	if resp.StatusCode != http.StatusForbidden || !strings.Contains(string(raw), "REVERSE_CONTROL_FORBIDDEN") {
		t.Fatalf("expected default child->master 403 REVERSE_CONTROL_FORBIDDEN, got %d %s", resp.StatusCode, string(raw))
	}

	resp, raw = doJSON(childATS.URL, aPanel, aKey, http.MethodGet, "/api/core/fleet/info", map[string]string{
		"X-Umbramux-Server": "master-01",
	}, nil)
	if resp.StatusCode != http.StatusForbidden || !strings.Contains(string(raw), "DISCLOSURE_FORBIDDEN") {
		t.Fatalf("expected disclosure=none 403 DISCLOSURE_FORBIDDEN, got %d %s", resp.StatusCode, string(raw))
	}

	resp, raw = doJSON(masterTS.URL, mPanel, mKey, http.MethodPut, "/api/admin/servers/child-a/policy", nil, map[string]any{
		"disclosure_level":      "summary",
		"reverse_control_scope": "readonly",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update child-a policy failed: %d %s", resp.StatusCode, string(raw))
	}

	resp, raw = doJSON(childATS.URL, aPanel, aKey, http.MethodGet, "/api/core/fleet/info", map[string]string{
		"X-Umbramux-Server": "master-01",
	}, nil)
	if resp.StatusCode != http.StatusOK || strings.Contains(string(raw), `"peers"`) || !strings.Contains(string(raw), `"summary"`) {
		t.Fatalf("expected filtered summary disclosure, got %d %s", resp.StatusCode, string(raw))
	}

	resp, raw = doJSON(childATS.URL, aPanel, aKey, http.MethodGet, "/api/core/spec/export", map[string]string{
		"X-Umbramux-Server": "master-01",
	}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected child->master readonly GET to succeed, got %d %s", resp.StatusCode, string(raw))
	}

	resp, raw = doJSON(childATS.URL, aPanel, aKey, http.MethodPost, "/api/core/spec/apply", map[string]string{
		"X-Umbramux-Server": "master-01",
	}, map[string]any{"dry_run": true, "document": spec.Export(master.cfg, master.store)})
	if resp.StatusCode != http.StatusForbidden || !strings.Contains(string(raw), "FORBIDDEN_SCOPE") {
		t.Fatalf("expected child->master write clamped to readonly (403 FORBIDDEN_SCOPE), got %d %s", resp.StatusCode, string(raw))
	}

	resp, raw = doJSON(masterTS.URL, mPanel, mKey, http.MethodPut, "/api/admin/servers/child-a/policy", nil, map[string]any{
		"disclosure_level": "full",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update child-a disclosure full failed: %d %s", resp.StatusCode, string(raw))
	}
	resp, raw = doJSON(childATS.URL, aPanel, aKey, http.MethodGet, "/api/core/fleet/info", map[string]string{
		"X-Umbramux-Server": "master-01",
	}, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"peers"`) {
		t.Fatalf("expected full disclosure with peers, got %d %s", resp.StatusCode, string(raw))
	}

	resp, raw = doJSON(childATS.URL, aPanel, aKey, http.MethodGet, "/api/admin/servers/topology", nil, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"layer":0`) || !strings.Contains(string(raw), `"master-01"`) {
		t.Fatalf("expected child-a topology to include layer 0 master, got %d %s", resp.StatusCode, string(raw))
	}

	_ = master.store.UpsertNode(model.ProxyNode{ID: "n-m", InstanceID: "i-m", Tag: "HQ-VLESS", Protocol: "vless", Address: "198.51.100.1", Port: 443, UUID: "11111111-1111-1111-1111-111111111111", Network: "tcp"})
	_ = childA.store.UpsertNode(model.ProxyNode{ID: "n-a", InstanceID: "i-a", Tag: "APAC-VLESS", Protocol: "vless", Address: "198.51.100.2", Port: 443, UUID: "22222222-2222-2222-2222-222222222222", Network: "tcp"})
	_ = childB.store.UpsertNode(model.ProxyNode{ID: "n-b", InstanceID: "i-b", Tag: "EU-VLESS", Protocol: "vless", Address: "198.51.100.3", Port: 443, UUID: "33333333-3333-3333-3333-333333333333", Network: "tcp"})

	resp, raw = doJSON(masterTS.URL, mPanel, mKey, http.MethodGet, "/api/admin/fleet/sub/raw?targets=all&json=1", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("fleet sub all failed: %d %s", resp.StatusCode, string(raw))
	}
	var subAll struct {
		TotalNodes int    `json:"total_nodes"`
		Body       string `json:"body"`
	}
	if err := json.Unmarshal(raw, &subAll); err != nil {
		t.Fatal(err)
	}
	if subAll.TotalNodes != 3 || !strings.Contains(subAll.Body, "198.51.100.1") || !strings.Contains(subAll.Body, "198.51.100.2") || !strings.Contains(subAll.Body, "198.51.100.3") {
		t.Fatalf("expected 3 consolidated nodes, got %+v", subAll)
	}

	resp, raw = doJSON(masterTS.URL, mPanel, mKey, http.MethodGet, "/api/admin/fleet/sub/raw?targets=tag:apac&json=1", nil, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"total_nodes":1`) {
		t.Fatalf("expected tag:apac sub to return 1 node, got %d %s", resp.StatusCode, string(raw))
	}

	_, _ = doJSON(masterTS.URL, mPanel, mKey, http.MethodPost, "/api/admin/servers", nil, map[string]any{
		"id":        "child-b",
		"name":      "Edge-EU",
		"role":      "child",
		"peer_id":   "child-b",
		"tags":      []string{"prod", "eu"},
		"api_url":   childBTS.URL,
		"api_token": childB.cfg.APIToken,
	})
	certPEM, keyPEM := generateTestSelfSignedPEM(t, "fleet.example.com")
	if _, err := master.certs.UploadCustom("fleet.example.com", certPEM, keyPEM); err != nil {
		t.Fatal(err)
	}
	resp, raw = doJSON(masterTS.URL, mPanel, mKey, http.MethodPost, "/api/admin/fleet/certs/distribute", nil, map[string]any{
		"domain":  "fleet.example.com",
		"targets": "tag:prod",
	})
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"pushed_count":2`) || !strings.Contains(string(raw), `"failed_count":0`) {
		t.Fatalf("fleet cert distribute failed: %d %s", resp.StatusCode, string(raw))
	}
	hasCert := func(list []model.Certificate, dom string) bool {
		for _, c := range list {
			if c.Domain == dom {
				return true
			}
		}
		return false
	}
	if !hasCert(childA.store.ListCertificates(), "fleet.example.com") || !hasCert(childB.store.ListCertificates(), "fleet.example.com") {
		t.Fatalf("expected fleet.example.com certificate synced to both childA and childB")
	}

	flakyTS := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/core/spec/apply" {
			var b struct {
				DryRun bool `json:"dry_run"`
			}
			_ = json.NewDecoder(r.Body).Decode(&b)
			if b.DryRun {
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"applied":false,"dry_run":true}`)
				return
			}
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, `{"error":"simulated mid-batch crash"}`)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer flakyTS.Close()

	_, _ = doJSON(masterTS.URL, mPanel, mKey, http.MethodPost, "/api/admin/servers", nil, map[string]any{
		"id":        "child-flaky",
		"name":      "Flaky-Node",
		"role":      "child",
		"tags":      []string{"rollback-test"},
		"api_url":   flakyTS.URL,
		"api_token": "test-tok",
	})

	batchDoc := spec.Export(childA.cfg, childA.store)
	batchDoc.Domains = append(batchDoc.Domains, spec.DomainRouteSpec{
		ID:         "dom-batch-rb",
		Domain:     "batch-rollback.example.com",
		TargetType: "webroot",
		Target:     "default",
		Enabled:    true,
	})
	resp, raw = doJSON(masterTS.URL, mPanel, mKey, http.MethodPost, "/api/admin/fleet/batch-apply", nil, map[string]any{
		"targets":           "child-a,child-flaky",
		"document":          batchDoc,
		"dry_run":           false,
		"rollback_on_error": true,
		"reload":            false,
	})
	if resp.StatusCode != http.StatusConflict || !strings.Contains(string(raw), "FLEET_PARTIAL_APPLY_ROLLED_BACK") || !strings.Contains(string(raw), `"rolled_back":true`) {
		t.Fatalf("expected 409 partial apply rollback, got %d %s", resp.StatusCode, string(raw))
	}
	for _, r := range childA.store.ListMidNginxRoutes() {
		if r.Domain == "batch-rollback.example.com" {
			t.Fatalf("expected child-a to roll back batch-rollback.example.com after child-flaky failure")
		}
	}
}
