package internal_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/umbramux/umbramux/umbramux-core/model"
)

func TestStage1AuditRegressionFixes(t *testing.T) {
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

	for _, ad := range st.rec.ProxyBuilderCatalogForEdition("full") {
		regSpec, ok := st.reg.Get(ad.ID)
		if !ok {
			t.Fatalf("proxy adapter %q not registered in registry.go", ad.ID)
		}
		allowed := map[string]bool{regSpec.DefaultTag: true}
		for _, tag := range regSpec.AvailableTags {
			allowed[tag] = true
		}
		if !allowed[ad.DefaultTag] {
			t.Fatalf("adapter %q DefaultTag=%q not present in registry AvailableTags=%v", ad.ID, ad.DefaultTag, regSpec.AvailableTags)
		}
	}

	ctx := context.Background()
	vvrBuilt, err := st.rec.BuildProxy(ctx, model.ProxyBuildRequest{
		Kernel:     "xray",
		ProtocolID: "vless-reality",
		NodeName:   "audit-vvr",
		Domain:     "198.51.100.77",
		Port:       443,
		Params:     map[string]any{"sni": "www.microsoft.com"},
	}, false)
	if err != nil || len(vvrBuilt.Instances) != 1 {
		t.Fatalf("build xray reality failed: %v", err)
	}
	vvrID := vvrBuilt.Instances[0].ID
	cfgPath := filepath.Join(st.orch.InstanceDir(vvrID), "config.json")
	origCfgBytes, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("read initial xray config.json: %v", err)
	}
	if strings.Contains(string(origCfgBytes), "<auto-x25519-privkey>") {
		t.Fatalf("initial xray config.json unexpectedly contains placeholder")
	}

	badKernResp, _ := doAPI(http.MethodPut, "/proxy/instances/"+vvrID+"/config", map[string]any{
		"kernel":      "sing-box",
		"protocol_id": "vless-reality",
	})
	if badKernResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 when attempting cross-kernel in-place edit, got %d", badKernResp.StatusCode)
	}

	editResp, editRaw := doAPI(http.MethodPut, "/proxy/instances/"+vvrID+"/config", map[string]any{
		"kernel":      "xray",
		"protocol_id": "vless-reality",
		"domain":      "198.51.100.77",
		"port":        443,
		"auto_reload": false,
		"params":      map[string]any{"sni": "www.cloudflare.com"},
	})
	if editResp.StatusCode != http.StatusOK {
		t.Fatalf("in-place edit xray reality failed: %d %s", editResp.StatusCode, string(editRaw))
	}
	newCfgBytes, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("read updated xray config.json: %v", err)
	}
	newCfgStr := string(newCfgBytes)
	if strings.Contains(newCfgStr, "<auto-") || strings.Contains(newCfgStr, "/<cert>/") {
		t.Fatalf("in-place edit wrote unresolved placeholder into live config.json:\n%s", newCfgStr)
	}
	if !strings.Contains(newCfgStr, "www.cloudflare.com") {
		t.Fatalf("in-place edit did not apply updated SNI:\n%s", newCfgStr)
	}

	putWR, putWRRaw := doAPI(http.MethodPut, "/webroot/file?path=audit-test.html", map[string]any{
		"content": "<h1>Audit OK</h1>",
	})
	if putWR.StatusCode != http.StatusOK {
		t.Fatalf("PUT /webroot/file failed: %d %s", putWR.StatusCode, string(putWRRaw))
	}
	getWR, getWRRaw := doAPI(http.MethodGet, "/webroot/file?path=audit-test.html", nil)
	if getWR.StatusCode != http.StatusOK || !strings.Contains(string(getWRRaw), "Audit OK") {
		t.Fatalf("GET /webroot/file failed: %d %s", getWR.StatusCode, string(getWRRaw))
	}
	travWR, _ := doAPI(http.MethodGet, "/webroot/file?path=../config.json", nil)
	if travWR.StatusCode == http.StatusOK {
		t.Fatalf("GET /webroot/file allowed path traversal!")
	}

	npBuilt, err := st.rec.BuildProxy(ctx, model.ProxyBuildRequest{
		Kernel:     "naiveproxy",
		ProtocolID: "naive-https",
		NodeName:   "audit-np-tls",
		Domain:     "tls-audit.example.com",
		Port:       8443,
		Params:     map[string]any{"sni": "tls-audit.example.com", "username": "u:name", "custom_password": "p@ss%1"},
	}, false)
	if err != nil || len(npBuilt.Instances) != 1 {
		t.Fatalf("build naiveproxy failed: %v", err)
	}
	npID := npBuilt.Instances[0].ID
	npPrev, err := st.rec.PreviewProxyBuild(model.ProxyBuildRequest{
		Kernel:     "naiveproxy",
		ProtocolID: "naive-https",
		Domain:     "tls-audit.example.com",
		Port:       8443,
		Params:     map[string]any{"sni": "tls-audit.example.com", "username": "u:name", "custom_password": "p@ss%1"},
	})
	if err != nil || !strings.Contains(npPrev.ClientJSON, "u%3Aname:p%40ss%251@") {
		t.Fatalf("NaiveProxy ClientJSON failed URL escaping: err=%v json=%s", err, npPrev.ClientJSON)
	}

	bindResp, bindRaw := doAPI(http.MethodPost, "/proxy/instances/"+npID+"/tls-bind", map[string]any{
		"cert_domain":       "tls-audit.example.com",
		"sni":               "tls-audit.example.com",
		"fallback_target":   "umbramux-mid-nginx:80",
		"allow_self_signed": true,
	})
	if bindResp.StatusCode != http.StatusOK {
		t.Fatalf("tls-bind failed: %d %s", bindResp.StatusCode, string(bindRaw))
	}

	badUUIDResp, _ := doAPI(http.MethodPost, "/proxy/preview", map[string]any{
		"kernel":      "v2ray-v4",
		"protocol_id": "vmess-ws",
		"params":      map[string]any{"custom_uuid": "not-a-valid-uuid"},
	})
	if badUUIDResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on invalid params.custom_uuid for v2ray-v4, got %d", badUUIDResp.StatusCode)
	}

	ssBuilt, err := st.rec.BuildProxy(ctx, model.ProxyBuildRequest{
		Kernel:     "v2ray-v4",
		ProtocolID: "shadowsocks-legacy",
		NodeName:   "audit-v4-ss",
		Domain:     "198.51.100.78",
		Port:       18388,
	}, false)
	if err != nil || len(ssBuilt.Instances) != 1 || len(ssBuilt.Instances[0].Ports) != 1 || ssBuilt.Instances[0].Ports[0].Protocol != "tcp+udp" {
		t.Fatalf("expected v2ray-v4 shadowsocks-legacy to map tcp+udp, got err=%v inst=%+v", err, ssBuilt.Instances)
	}
}
