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

	"github.com/umbramux/umbramux/umbramux-core/docker"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/webui"
)

func TestSPADeepLinksAndStaticAsset404(t *testing.T) {
	st := newTestStack(t)
	ts := httptest.NewServer(st.srv.Handler())
	defer ts.Close()

	panelPath := st.cfg.EffectivePanelPath()

	for _, deepRoute := range []string{"/dashboard", "/dashboard/", "/proxy", "/sites", "/ports", "/docker", "/settings"} {
		resp, err := http.Get(ts.URL + panelPath + deepRoute)
		if err != nil {
			t.Fatalf("GET %s failed: %v", deepRoute, err)
		}
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("SPA deep link %s returned %d, want 200", deepRoute, resp.StatusCode)
		}
		html := string(raw)
		wantBase := `<base href="` + panelPath + `/">`
		if !strings.Contains(html, wantBase) {
			t.Fatalf("SPA deep link %s missing base tag %q", deepRoute, wantBase)
		}
		if strings.Contains(html, `src="./`) || strings.Contains(html, `href="./`) {
			t.Fatalf("SPA deep link %s still contains unrewritten relative asset URLs", deepRoute)
		}
		if !strings.Contains(html, `src="`+panelPath+`/app-core.js"`) {
			t.Fatalf("SPA deep link %s missing rewritten app-core.js script path", deepRoute)
		}
		if !strings.Contains(html, `href="`+panelPath+`/styles.css"`) {
			t.Fatalf("SPA deep link %s missing rewritten styles.css link path", deepRoute)
		}
	}

	for _, missingAsset := range []string{"/does-not-exist.js", "/styles-missing.css", "/missing.json", "/favicon-missing.png"} {
		resp, err := http.Get(ts.URL + panelPath + missingAsset)
		if err != nil {
			t.Fatalf("GET %s failed: %v", missingAsset, err)
		}
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("missing static asset %s returned %d (%q), want 404 (must not fall back to index.html)", missingAsset, resp.StatusCode, string(raw))
		}
	}
}

func TestKernelLifecycleUninstallGuardAndLevel2Catalog(t *testing.T) {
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

	respAll, rawAll := doAPI(http.MethodGet, "/runtime/supplement", nil)
	if respAll.StatusCode != http.StatusOK {
		t.Fatalf("GET /runtime/supplement -> %d: %s", respAll.StatusCode, string(rawAll))
	}
	var repAll docker.SupplementStatusReport
	if err := json.Unmarshal(rawAll, &repAll); err != nil {
		t.Fatal(err)
	}
	if len(repAll.Modules) != 32 {
		t.Fatalf("expected 32 total registered modules in unified cache overview, got %d", len(repAll.Modules))
	}

	respPx, rawPx := doAPI(http.MethodGet, "/runtime/supplement?domain=proxy", nil)
	if respPx.StatusCode != http.StatusOK {
		t.Fatalf("GET /runtime/supplement?domain=proxy -> %d: %s", respPx.StatusCode, string(rawPx))
	}
	var repPx docker.SupplementStatusReport
	if err := json.Unmarshal(rawPx, &repPx); err != nil {
		t.Fatal(err)
	}
	if repPx.ProxyStandardTotal != 5 || repPx.ProxyFullTotal != 8 || len(repPx.Modules) != 13 {
		t.Fatalf("expected 5 standard + 8 full/legacy = 13 proxy modules, got std=%d full=%d total=%d", repPx.ProxyStandardTotal, repPx.ProxyFullTotal, len(repPx.Modules))
	}

	gotIDs := map[string]bool{}
	for _, m := range repPx.Modules {
		gotIDs[m.ID] = true
	}
	for _, want := range []string{
		"xray", "sing-box", "hysteria2", "wireguard", "naiveproxy",
		"mihomo", "tuic", "openvpn", "shadowsocks-rust", "xray-prepqc", "xray-1x", "v2ray-v4", "v2ray-v5",
	} {
		if !gotIDs[want] {
			t.Fatalf("proxy supplement catalog missing expected kernel %q", want)
		}
	}

	ctx := context.Background()
	built, err := st.rec.BuildProxy(ctx, model.ProxyBuildRequest{
		Kernel:     "xray",
		ProtocolID: "vless-reality",
		NodeName:   "xray-guard-edge",
		Domain:     "198.51.100.40",
		Port:       443,
		Params: map[string]any{
			"sni": "www.microsoft.com",
		},
	}, true)
	if err != nil {
		t.Fatalf("BuildProxy xray failed: %v", err)
	}
	if len(built.Instances) != 1 {
		t.Fatalf("expected 1 xray instance, got %d", len(built.Instances))
	}
	inst := built.Instances[0]
	inst.Status = model.StatusRunning
	if err := st.store.UpsertInstance(inst); err != nil {
		t.Fatal(err)
	}
	routesBefore := len(st.store.ListSNIRoutes())
	policiesBefore := len(st.store.ListPortPolicies())

	respPx2, rawPx2 := doAPI(http.MethodGet, "/runtime/supplement?domain=proxy", nil)
	if respPx2.StatusCode != http.StatusOK {
		t.Fatalf("GET /runtime/supplement?domain=proxy (with running inst) -> %d", respPx2.StatusCode)
	}
	var repPx2 docker.SupplementStatusReport
	if err := json.Unmarshal(rawPx2, &repPx2); err != nil {
		t.Fatal(err)
	}
	var xrayItem *docker.SupplementModuleItem
	for i := range repPx2.Modules {
		if repPx2.Modules[i].ID == "xray" {
			xrayItem = &repPx2.Modules[i]
			break
		}
	}
	if xrayItem == nil || xrayItem.RunningCount != 1 || len(xrayItem.InUseInstances) != 1 || xrayItem.InUseInstances[0] != inst.ID {
		t.Fatalf("expected xray supplement item to report running_count=1 and in_use_instances=[%q], got %+v", inst.ID, xrayItem)
	}

	rmBlockResp, rmBlockRaw := doAPI(http.MethodPost, "/runtime/supplement/remove", map[string]any{
		"domain":     "proxy",
		"module_ids": []string{"xray"},
		"force":      false,
	})
	if rmBlockResp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 Conflict when uninstalling in-use xray without force, got %d: %s", rmBlockResp.StatusCode, string(rmBlockRaw))
	}
	var blockEnv struct {
		ErrorCode string                        `json:"error_code"`
		Report    docker.SupplementRemoveReport `json:"report"`
	}
	if err := json.Unmarshal(rmBlockRaw, &blockEnv); err != nil {
		t.Fatal(err)
	}
	if blockEnv.ErrorCode != "MODULE_IN_USE" || blockEnv.Report.BlockedCount != 1 || blockEnv.Report.RemovedCount != 0 {
		t.Fatalf("unexpected MODULE_IN_USE payload: %+v", blockEnv)
	}
	if len(st.store.ListSNIRoutes()) != routesBefore || len(st.store.ListPortPolicies()) != policiesBefore {
		t.Fatalf("blocked uninstall must not alter port rules: routes %d->%d policies %d->%d", routesBefore, len(st.store.ListSNIRoutes()), policiesBefore, len(st.store.ListPortPolicies()))
	}

	rmForceResp, rmForceRaw := doAPI(http.MethodPost, "/runtime/supplement/remove", map[string]any{
		"domain":     "proxy",
		"module_ids": []string{"xray"},
		"force":      true,
	})
	if rmForceResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK when force-uninstalling xray, got %d: %s", rmForceResp.StatusCode, string(rmForceRaw))
	}
	var forceRep docker.SupplementRemoveReport
	if err := json.Unmarshal(rmForceRaw, &forceRep); err != nil {
		t.Fatal(err)
	}
	if forceRep.RemovedCount != 1 || forceRep.BlockedCount != 0 {
		t.Fatalf("expected force remove to succeed cleanly, got %+v", forceRep)
	}
	if len(st.store.ListSNIRoutes()) != routesBefore || len(st.store.ListPortPolicies()) != policiesBefore {
		t.Fatalf("force uninstall must preserve existing port rules without orphans: routes %d->%d policies %d->%d", routesBefore, len(st.store.ListSNIRoutes()), policiesBefore, len(st.store.ListPortPolicies()))
	}

	rmIdleResp, rmIdleRaw := doAPI(http.MethodPost, "/runtime/supplement/remove", map[string]any{
		"domain":     "proxy",
		"module_ids": []string{"naiveproxy"},
		"force":      false,
	})
	if rmIdleResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK uninstalling unused naiveproxy, got %d: %s", rmIdleResp.StatusCode, string(rmIdleRaw))
	}
	var idleRep docker.SupplementRemoveReport
	if err := json.Unmarshal(rmIdleRaw, &idleRep); err != nil {
		t.Fatal(err)
	}
	if idleRep.RemovedCount != 1 || idleRep.BlockedCount != 0 {
		t.Fatalf("expected unused module remove to succeed, got %+v", idleRep)
	}
}

func TestWebUIAssetsStructuralAndOPSECFixes(t *testing.T) {
	uiH := webui.EmbeddedHandler()
	readAsset := func(p string) string {
		t.Helper()
		rr := httptest.NewRecorder()
		uiH.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, p, nil))
		if rr.Code != http.StatusOK {
			t.Fatalf("GET %s -> %d", p, rr.Code)
		}
		return rr.Body.String()
	}

	idxHTML := readAsset("/")
	if !strings.Contains(idxHTML, `class="sidebar-brand-top"`) || !strings.Contains(idxHTML, `id="sidebar-version"`) {
		t.Fatalf("index.html missing restructured sidebar-brand-top + #sidebar-version layout")
	}

	css := readAsset("/styles.css")
	if !strings.Contains(css, ".sidebar-brand-top") || !strings.Contains(css, "white-space: nowrap") {
		t.Fatalf("styles.css missing single-line #sidebar-version layout rules")
	}

	i18nJS := readAsset("/i18n.js")
	if !strings.Contains(i18nJS, `credentials: "same-origin"`) {
		t.Fatalf("i18n.js missing hardened fetchPackFile credentials/retry guard")
	}

	appCoreJS := readAsset("/app-core.js")
	for _, tok := range []string{"_revealPublicIP: false", "maskIPAddress(", "togglePublicIPReveal()", `proxyTab: "nodes"`, "proxyMoreOpen: false"} {
		if !strings.Contains(appCoreJS, tok) {
			t.Fatalf("app-core.js missing token %q", tok)
		}
	}

	overviewJS := readAsset("/tab-overview.js")
	if !strings.Contains(overviewJS, "UMX.togglePublicIPReveal()") || !strings.Contains(overviewJS, "UMX.maskIPAddress(") {
		t.Fatalf("tab-overview.js missing default Public IP privacy mask toggle")
	}

	proxyJS := readAsset("/tab-proxy.js")
	for _, tok := range []string{
		"Active Instances &amp; Nodes",
		"Proxy Configurator",
		"Kernel Manager",
		"Proxy TLS &amp; Camouflage",
		"More &amp; Legacy Kernels",
		"UMXViewsCore.uninstallSupplementModule(",
		"UMXViewsCore.openUnifiedCacheModal(",
	} {
		if !strings.Contains(proxyJS, tok) {
			t.Fatalf("tab-proxy.js missing split/lifecycle token %q", tok)
		}
	}

	composerJS := readAsset("/tab-apps-composer.js")
	for _, tok := range []string{
		"uninstallSupplementModule(",
		"openUnifiedCacheModal(",
		"/runtime/supplement/remove",
		"MODULE_IN_USE",
	} {
		if !strings.Contains(composerJS, tok) {
			t.Fatalf("tab-apps-composer.js missing kernel/module uninstall lifecycle token %q", tok)
		}
	}
}
