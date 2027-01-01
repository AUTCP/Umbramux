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

	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/webui"
)

func TestProxyNativeTLSBindDomainLockAndCamouflageUI(t *testing.T) {
	st := newTestStack(t)
	ts := httptest.NewServer(st.srv.Handler())
	defer ts.Close()

	panelPath := st.cfg.EffectivePanelPath()
	apiKey := st.cfg.APIToken
	doAPI := func(method, rel string, body any) (*http.Response, []byte) {
		t.Helper()
		var rdr io.Reader
		if body != nil {
			b, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			rdr = bytes.NewReader(b)
		}
		req, err := http.NewRequest(method, ts.URL+panelPath+"/api/core"+rel, rdr)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+apiKey)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return resp, raw
	}

	ctx := context.Background()
	b1, err := st.rec.BuildProxy(ctx, model.ProxyBuildRequest{
		Kernel:     "naiveproxy",
		ProtocolID: "naive-https",
		NodeName:   "np-tls-1",
		Domain:     "edge.example.com",
		Port:       443,
		Params:     map[string]any{"sni": "edge.example.com"},
	}, false)
	if err != nil || len(b1.Instances) != 1 {
		t.Fatalf("build first proxy failed: %v", err)
	}
	b2, err := st.rec.BuildProxy(ctx, model.ProxyBuildRequest{
		Kernel:     "xray",
		ProtocolID: "vless-tls",
		NodeName:   "xray-tls-2",
		Domain:     "other.example.com",
		Port:       8443,
		Params:     map[string]any{"sni": "other.example.com"},
	}, false)
	if err != nil || len(b2.Instances) != 1 {
		t.Fatalf("build second proxy failed: %v", err)
	}
	inst1 := b1.Instances[0].ID
	inst2 := b2.Instances[0].ID

	warnResp, warnRaw := doAPI(http.MethodPost, "/proxy/instances/"+inst1+"/tls-bind", map[string]any{
		"cert_domain":       "edge.example.com",
		"sni":               "edge.example.com",
		"fallback_target":   "umbramux-mid-nginx:80",
		"allow_self_signed": false,
	})
	if warnResp.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(string(warnRaw), "SELF_SIGNED_CONFIRM_REQUIRED") {
		t.Fatalf("expected 422 SELF_SIGNED_CONFIRM_REQUIRED, got %d: %s", warnResp.StatusCode, string(warnRaw))
	}

	okResp, okRaw := doAPI(http.MethodPost, "/proxy/instances/"+inst1+"/tls-bind", map[string]any{
		"cert_domain":       "edge.example.com",
		"sni":               "edge.example.com",
		"fallback_target":   "umbramux-mid-nginx:80",
		"apply_template":    "aether-1887",
		"allow_self_signed": true,
	})
	if okResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on confirmed self-signed bind + template, got %d: %s", okResp.StatusCode, string(okRaw))
	}
	var bindRes struct {
		SelfSignedWarning bool     `json:"self_signed_warning"`
		AppliedTemplate   string   `json:"applied_template"`
		FallbackTarget    string   `json:"fallback_target"`
		Warnings          []string `json:"warnings"`
	}
	if err := json.Unmarshal(okRaw, &bindRes); err != nil {
		t.Fatal(err)
	}
	if !bindRes.SelfSignedWarning || bindRes.AppliedTemplate != "aether-1887" || bindRes.FallbackTarget != "umbramux-mid-nginx:80" || len(bindRes.Warnings) < 2 {
		t.Fatalf("unexpected tls-bind result: %+v", bindRes)
	}

	lockResp, lockRaw := doAPI(http.MethodPost, "/proxy/instances/"+inst2+"/tls-bind", map[string]any{
		"cert_domain":       "edge.example.com",
		"sni":               "edge.example.com",
		"fallback_target":   "umbramux-mid-nginx:80",
		"allow_self_signed": true,
	})
	if lockResp.StatusCode != http.StatusConflict || !strings.Contains(string(lockRaw), "DOMAIN_LOCKED") {
		t.Fatalf("expected 409 DOMAIN_LOCKED on duplicate domain bind, got %d: %s", lockResp.StatusCode, string(lockRaw))
	}

	uiH := webui.EmbeddedHandler()
	rrIdx := httptest.NewRecorder()
	uiH.ServeHTTP(rrIdx, httptest.NewRequest(http.MethodGet, "/", nil))
	if !strings.Contains(rrIdx.Body.String(), "tab-proxy-tls.js") {
		t.Fatalf("index.html missing tab-proxy-tls.js script include")
	}
	rrTLS := httptest.NewRecorder()
	uiH.ServeHTTP(rrTLS, httptest.NewRequest(http.MethodGet, "/tab-proxy-tls.js", nil))
	if rrTLS.Code != http.StatusOK {
		t.Fatalf("GET /tab-proxy-tls.js -> %d", rrTLS.Code)
	}
	for _, tok := range []string{"openProxyTLSBindModal", "submitProxyTLSBind", "openWebrootFileEditor", "SELF_SIGNED_CONFIRM_REQUIRED", "Demo Only"} {
		if !strings.Contains(rrTLS.Body.String(), tok) {
			t.Fatalf("tab-proxy-tls.js missing token %q", tok)
		}
	}
}
