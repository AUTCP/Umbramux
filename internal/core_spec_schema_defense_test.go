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
	"github.com/umbramux/umbramux/umbramux-core/spec"
)

func TestCoreV1ProxiesAndHardSchemaDefenseGuard(t *testing.T) {
	st := newTestStack(t)
	ts := httptest.NewServer(st.srv.Handler())
	defer ts.Close()

	panelPath := st.cfg.EffectivePanelPath()
	apiKey := st.cfg.APIToken
	doReq := func(method, apiPath string, body any) (*http.Response, []byte) {
		t.Helper()
		var rdr io.Reader
		if body != nil {
			b, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			rdr = bytes.NewReader(b)
		}
		req, err := http.NewRequest(method, ts.URL+panelPath+apiPath, rdr)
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
	built, err := st.rec.BuildProxy(ctx, model.ProxyBuildRequest{
		Kernel:     "naiveproxy",
		ProtocolID: "naive-https",
		NodeName:   "schema-guard-np",
		Domain:     "guard.example.com",
		Port:       443,
		Params: map[string]any{
			"sni":             "guard.example.com",
			"username":        "secretuser",
			"custom_password": "SuperSecretValue999",
			"camouflage_mode": "file_server",
			"padding":         true,
		},
	}, false)
	if err != nil || len(built.Instances) != 1 {
		t.Fatalf("build naiveproxy failed: %v", err)
	}
	instID := built.Instances[0].ID

	expResp, expRaw := doReq(http.MethodGet, "/api/core/spec/export", nil)
	if expResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /spec/export -> %d: %s", expResp.StatusCode, string(expRaw))
	}
	if strings.Contains(string(expRaw), "SuperSecretValue999") || strings.Contains(string(expRaw), "secretuser") {
		t.Fatalf("core/v1 spec export leaked secrets: %s", string(expRaw))
	}
	var exported spec.Document
	if err := json.Unmarshal(expRaw, &exported); err != nil {
		t.Fatal(err)
	}
	if len(exported.Proxies) != 1 || exported.Proxies[0].Kernel != "naiveproxy" || exported.Proxies[0].ID != instID {
		t.Fatalf("expected exported proxies[] to contain naiveproxy instance, got %+v", exported.Proxies)
	}

	badSpecResp, badSpecRaw := doReq(http.MethodPost, "/api/core/spec/validate?strict=true", map[string]any{
		"schema_version": "core/v1",
		"unknown_root":   true,
	})
	if badSpecResp.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(string(badSpecRaw), "SCHEMA_OUT_OF_BOUNDS") {
		t.Fatalf("expected 422 SCHEMA_OUT_OF_BOUNDS on unknown root field, got %d: %s", badSpecResp.StatusCode, string(badSpecRaw))
	}

	badParamResp, badParamRaw := doReq(http.MethodPut, "/api/core/proxy/instances/"+instID+"/config", map[string]any{
		"kernel":      "naiveproxy",
		"protocol_id": "naive-https",
		"params": map[string]any{
			"evil_unmanaged_flag": "injected",
		},
	})
	if badParamResp.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(string(badParamRaw), "SCHEMA_OUT_OF_BOUNDS") {
		t.Fatalf("expected 422 SCHEMA_OUT_OF_BOUNDS on unknown proxy param, got %d: %s", badParamResp.StatusCode, string(badParamRaw))
	}

	blockedFileResp, blockedFileRaw := doReq(http.MethodPut, "/api/core/instances/"+instID+"/file?path=Caddyfile", map[string]any{
		"content": ":8443 { respond \"raw\" }",
		"note":    "attempt raw write on managed instance",
	})
	if blockedFileResp.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(string(blockedFileRaw), "SCHEMA_OUT_OF_BOUNDS") {
		t.Fatalf("expected 422 SCHEMA_OUT_OF_BOUNDS writing native file in managed mode, got %d: %s", blockedFileResp.StatusCode, string(blockedFileRaw))
	}

	unlockResp, unlockRaw := doReq(http.MethodPut, "/api/core/instances/"+instID+"/mode", map[string]any{
		"mode": "unlocked",
	})
	if unlockResp.StatusCode != http.StatusOK {
		t.Fatalf("unlock instance failed: %d %s", unlockResp.StatusCode, string(unlockRaw))
	}

	writeResp, writeRaw := doReq(http.MethodPut, "/api/core/instances/"+instID+"/file?path=Caddyfile", map[string]any{
		"content": ":8443 { respond \"custom-unlocked\" }",
		"note":    "intentional expert tweak",
	})
	if writeResp.StatusCode != http.StatusOK || !strings.Contains(string(writeRaw), `"managed_drift":true`) {
		t.Fatalf("expected 200 with managed_drift=true after unlock, got %d: %s", writeResp.StatusCode, string(writeRaw))
	}
	instAfterDrift, _ := st.store.GetInstance(instID)
	if !instAfterDrift.ManagedDrift {
		t.Fatalf("expected store instance ManagedDrift=true after unlocked write")
	}

	restoreResp, restoreRaw := doReq(http.MethodPost, "/api/core/instances/"+instID+"/restore-managed", map[string]any{})
	if restoreResp.StatusCode != http.StatusOK || !strings.Contains(string(restoreRaw), `"managed_drift":false`) {
		t.Fatalf("expected restore-managed to recover cleanly, got %d: %s", restoreResp.StatusCode, string(restoreRaw))
	}
	instRecovered, _ := st.store.GetInstance(instID)
	if instRecovered.ManagedDrift || instRecovered.ManagementMode != model.ModeManaged {
		t.Fatalf("expected instance returned to ModeManaged with ManagedDrift=false, got %+v", instRecovered)
	}
}
