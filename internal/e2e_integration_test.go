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
	"sync"
	"testing"
	"time"

	"github.com/umbramux/umbramux/cli"
	"github.com/umbramux/umbramux/umbramux-core/docker"
	"github.com/umbramux/umbramux/umbramux-core/exporter"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/portmgr"
	"github.com/umbramux/umbramux/umbramux-core/recipes"
	"github.com/umbramux/umbramux/umbramux-core/totp"
)

func TestFull443CoexistenceProxyWebStackSandboxAndCleanDeletion(t *testing.T) {
	st := newTestStack(t)
	ctx := context.Background()

	ts := httptest.NewServer(st.srv.Handler())
	defer ts.Close()

	doAuthJSON := func(method, path string, body any) (*http.Response, []byte) {
		var rdr *bytes.Reader
		if body != nil {
			raw, _ := json.Marshal(body)
			rdr = bytes.NewReader(raw)
		} else {
			rdr = bytes.NewReader(nil)
		}
		req, _ := http.NewRequest(method, ts.URL+path, rdr)
		req.Header.Set("Authorization", "Bearer "+st.cfg.APIToken)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s %s failed: %v", method, path, err)
		}
		defer resp.Body.Close()
		var buf bytes.Buffer
		_, _ = buf.ReadFrom(resp.Body)
		return resp, buf.Bytes()
	}

	resp, body := doAuthJSON(http.MethodPost, "/api/v1/proxy/build", map[string]any{
		"kernel":      "xray",
		"protocol_id": "vless-reality",
		"node_name":   "edge-xray",
		"domain":      "198.51.100.54",
		"port":        443,
		"sni":         "www.microsoft.com",
		"auto_start":  false,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("build xray vless-reality failed (%d): %s", resp.StatusCode, string(body))
	}

	resp, body = doAuthJSON(http.MethodPost, "/api/v1/proxy/build", map[string]any{
		"kernel":      "sing-box",
		"protocol_id": "vless-reality",
		"node_name":   "edge-sb",
		"pinned_tag":  "latest",
		"domain":      "198.51.100.54",
		"port":        443,
		"sni":         "www.apple.com",
		"auto_start":  false,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("build sing-box vless-reality on shared 443 failed (%d): %s", resp.StatusCode, string(body))
	}

	sbCfgBytes, err := os.ReadFile(filepath.Join(st.orch.InstanceDir("edge-sb"), "config.json"))
	if err != nil {
		t.Fatalf("read sing-box config.json: %v", err)
	}
	sbCfgStr := string(sbCfgBytes)
	if strings.Contains(sbCfgStr, `"type": "block"`) || !strings.Contains(sbCfgStr, `"action": "reject"`) {
		t.Fatalf("sing-box latest config must use action=reject without removed type=block outbound:\n%s", sbCfgStr)
	}

	resp, body = doAuthJSON(http.MethodPost, "/api/v1/webstacks/build", map[string]any{
		"stack_name":    "portal",
		"ingress":       "nginx",
		"runtimes":      []string{"python", "golang"},
		"addons":        []string{"redis", "postgres"},
		"route_mode":    "hybrid",
		"domain":        "portal.example.com",
		"bind_port_443": true,
		"auto_start":    false,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("build webstack portal failed (%d): %s", resp.StatusCode, string(body))
	}

	ngCfgBytes, err := os.ReadFile(filepath.Join(st.orch.InstanceDir("portal-nginx"), "nginx.conf"))
	if err != nil {
		t.Fatalf("read portal-nginx nginx.conf: %v", err)
	}
	ngCfg := string(ngCfgBytes)
	if !strings.Contains(ngCfg, "resolver 127.0.0.11") || !strings.Contains(ngCfg, "set $umx_rt_0 http://umbramux-portal-python:8000;") || !strings.Contains(ngCfg, "rewrite ^/api/python/?(.*)$ /$1 break;") {
		t.Fatalf("portal-nginx config missing dynamic resolver / variable proxy_pass / rewrite:\n%s", ngCfg)
	}

	resp, body = doAuthJSON(http.MethodPost, "/api/v1/docker/sandbox", map[string]any{
		"name":             "my-box",
		"distro":           "ubuntu",
		"internal_port":    2053,
		"init_packages":    []string{"curl"},
		"bootstrap_script": "echo hi\r\necho ok",
		"auto_start":       false,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create blank sandbox failed (%d): %s", resp.StatusCode, string(body))
	}
	initBytes, err := os.ReadFile(filepath.Join(st.orch.InstanceDir("my-box"), "data", "init.sh"))
	if err != nil {
		t.Fatalf("read sandbox init.sh: %v", err)
	}
	if !strings.Contains(string(initBytes), "set -e") || strings.Contains(string(initBytes), "\r") {
		t.Fatalf("sandbox init.sh must enable set -e and strip CRLF:\n%q", string(initBytes))
	}
	boxCompose, err := os.ReadFile(filepath.Join(st.orch.InstanceDir("my-box"), "docker-compose.yml"))
	if err != nil {
		t.Fatalf("read sandbox docker-compose.yml: %v", err)
	}
	if strings.Contains(string(boxCompose), "sleep infinity") || !strings.Contains(string(boxCompose), "tail -f /dev/null") {
		t.Fatalf("sandbox compose must use POSIX tail -f /dev/null fallback (Alpine-safe):\n%s", string(boxCompose))
	}

	resp, body = doAuthJSON(http.MethodPost, "/api/v1/mid-nginx/routes", map[string]any{
		"domain":         "box.example.com",
		"http_path":      "/",
		"target_type":    "instance",
		"target":         "my-box:2053",
		"enable_ws":      true,
		"enabled":        true,
		"bind_outer_443": true,
		"apply_now":      true,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("bind sandbox on 443 via mid-nginx failed (%d): %s", resp.StatusCode, string(body))
	}

	resp, body = doAuthJSON(http.MethodGet, "/api/v1/ports/443/tcp/topology", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /ports/443/tcp/topology failed (%d): %s", resp.StatusCode, string(body))
	}
	var topo portmgr.PortTopologyDetail
	if err := json.Unmarshal(body, &topo); err != nil {
		t.Fatalf("decode topology: %v", err)
	}
	if topo.Policy.Mode != model.PortModeMux {
		t.Fatalf("expected 443/tcp in mux mode, got %s", topo.Policy.Mode)
	}
	seenSNI := map[string]bool{}
	for _, br := range topo.Branches {
		if br.SNI != "" {
			seenSNI[br.SNI] = true
		}
	}
	for _, want := range []string{"www.microsoft.com", "www.apple.com", "portal.example.com", "box.example.com"} {
		if !seenSNI[want] {
			t.Fatalf("expected %q coexisting on 443/tcp mind-map, got branches SNIs=%+v", want, seenSNI)
		}
	}
	midCfg := st.portMgr.RenderMidNginxConfig()
	if !strings.Contains(midCfg, "server_name portal.example.com;") || !strings.Contains(midCfg, "http://umbramux-portal-nginx:80") ||
		!strings.Contains(midCfg, "server_name box.example.com;") || !strings.Contains(midCfg, "http://umbramux-my-box:2053") {
		t.Fatalf("mid-nginx.conf missing coexisting WebStack or Sandbox vhosts:\n%s", midCfg)
	}

	resp, body = doAuthJSON(http.MethodPost, "/api/v1/proxy/build", map[string]any{
		"kernel":      "xray",
		"protocol_id": "vless-reality",
		"node_name":   "edge-xray-v2",
		"domain":      "198.51.100.54",
		"port":        443,
		"sni":         "www.microsoft.com",
		"auto_start":  false,
	})
	if resp.StatusCode != http.StatusConflict || !strings.Contains(string(body), "DEPLOY_CONFLICT") {
		t.Fatalf("expected 409 DEPLOY_CONFLICT on duplicate SNI, got %d: %s", resp.StatusCode, string(body))
	}

	resp, body = doAuthJSON(http.MethodPost, "/api/v1/proxy/build", map[string]any{
		"kernel":           "xray",
		"protocol_id":      "vless-reality",
		"node_name":        "edge-xray-v2",
		"domain":           "198.51.100.54",
		"port":             443,
		"sni":              "www.microsoft.com",
		"overwrite_port":   true,
		"overwrite_docker": false,
		"auto_start":       false,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("port-only overwrite failed (%d): %s", resp.StatusCode, string(body))
	}
	if _, stillExists := st.store.GetInstance("edge-xray"); !stillExists {
		t.Fatalf("overwrite_docker=false must preserve original edge-xray container")
	}

	resp, body = doAuthJSON(http.MethodPost, "/api/v1/proxy/build", map[string]any{
		"kernel":           "xray",
		"protocol_id":      "vless-reality",
		"node_name":        "edge-xray-v3",
		"domain":           "198.51.100.54",
		"port":             443,
		"sni":              "www.microsoft.com",
		"overwrite_port":   true,
		"overwrite_docker": true,
		"auto_start":       false,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("dual overwrite failed (%d): %s", resp.StatusCode, string(body))
	}
	if _, gone := st.store.GetInstance("edge-xray-v2"); gone {
		t.Fatalf("overwrite_docker=true should have removed edge-xray-v2")
	}
	for _, n := range st.store.ListNodes() {
		if n.InstanceID == "edge-xray-v2" {
			t.Fatalf("orphan ProxyNode left behind for deleted edge-xray-v2: %+v", n)
		}
	}

	blankRep := st.rec.PreflightProxyBuild(model.ProxyBuildRequest{
		Kernel:     "xray",
		ProtocolID: "vless-tls",
		Port:       443,
	})
	for _, pc := range blankRep.PortConflicts {
		if pc.Reason == "tcp_port_policy_exists" {
			t.Fatalf("TLS TCP protocol with blank SNI must NOT fall into non-SNI tcp_port_policy_exists: %+v", blankRep)
		}
	}

	resp, _ = doAuthJSON(http.MethodDelete, "/api/v1/instances/edge-sb?purge=true", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete edge-sb failed: %d", resp.StatusCode)
	}
	if _, ok := st.store.GetInstance(portmgr.MidNginxInstanceID); !ok {
		t.Fatalf("deleting proxy must NEVER delete independent mid-nginx")
	}
	for _, n := range st.store.ListNodes() {
		if n.InstanceID == "edge-sb" {
			t.Fatalf("orphan ProxyNode left after deleting edge-sb")
		}
	}

	resp, body = doAuthJSON(http.MethodDelete, "/api/v1/webstacks/portal?purge=true", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete webstack portal failed (%d): %s", resp.StatusCode, string(body))
	}
	if _, ok := st.store.GetInstance(portmgr.MidNginxInstanceID); !ok {
		t.Fatalf("deleting webstack must NEVER delete shared mid-nginx")
	}
	for _, mr := range st.store.ListMidNginxRoutes() {
		if mr.Domain == "portal.example.com" {
			t.Fatalf("orphan MidNginxRoute left for deleted webstack portal: %+v", mr)
		}
	}
	if _, locked := st.portMgr.CheckDomainLock(443, "tcp", "portal.example.com", ""); locked {
		t.Fatalf("orphan 443/tcp SNI lock left for deleted webstack portal")
	}
	if _, locked := st.portMgr.CheckDomainLock(443, "tcp", "box.example.com", ""); !locked {
		t.Fatalf("sibling sandbox route box.example.com must remain intact after deleting webstack portal")
	}

	resp, _ = doAuthJSON(http.MethodDelete, "/api/v1/instances/mid-nginx", nil)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 conflict when deleting mid-nginx while active L7 site depends on it, got %d", resp.StatusCode)
	}

	pol443, _ := st.store.GetPortPolicy(443, "tcp")
	boxRuleID := ""
	for _, r := range pol443.Rules {
		if r.SNI == "box.example.com" {
			boxRuleID = r.ID
		}
	}
	if boxRuleID == "" {
		t.Fatalf("expected 443/tcp rule for box.example.com")
	}
	resp, _ = doAuthJSON(http.MethodDelete, "/api/v1/ports/443/tcp/rules/"+boxRuleID, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete 443/tcp rule for box.example.com failed: %d", resp.StatusCode)
	}
	for _, mr := range st.store.ListMidNginxRoutes() {
		if mr.Domain == "box.example.com" {
			t.Fatalf("deleting 443/tcp mid_nginx PortRule must also prune orphaned MidNginxRoute, found %+v", mr)
		}
	}

	resp, body = doAuthJSON(http.MethodPost, "/api/v1/webstacks/build", map[string]any{
		"stack_name":    "portal",
		"ingress":       "apache",
		"runtimes":      []string{"php", "cpp"},
		"route_mode":    "hybrid",
		"domain":        "portal.example.com",
		"bind_port_443": true,
		"auto_start":    false,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("clean rebuild of portal.example.com failed (%d): %s", resp.StatusCode, string(body))
	}

	apConf, err := os.ReadFile(filepath.Join(st.orch.InstanceDir("portal-apache"), "httpd.conf"))
	if err != nil || !strings.Contains(string(apConf), "LoadModule proxy_http_module") || !strings.Contains(string(apConf), `DocumentRoot "/srv/webroot"`) {
		t.Fatalf("expected self-contained Apache httpd.conf with mod_proxy_http and /srv/webroot: err=%v\n%s", err, string(apConf))
	}
	phpComp, err := os.ReadFile(filepath.Join(st.orch.InstanceDir("portal-php"), "docker-compose.yml"))
	if err != nil || !strings.Contains(string(phpComp), "./public:/var/www/html") {
		t.Fatalf("PHP runtime must mount ./public:/var/www/html so .env DB secrets are never web-exposed:\n%s", string(phpComp))
	}
	cppComp, err := os.ReadFile(filepath.Join(st.orch.InstanceDir("portal-cpp"), "docker-compose.yml"))
	if err != nil || !strings.Contains(string(cppComp), "g++") || !strings.Contains(string(cppComp), "tail -f /dev/null") {
		t.Fatalf("C++ runtime must compile and stay alive instead of exiting immediately:\n%s", string(cppComp))
	}

	haPrev, err := st.rec.PreviewWebStack(model.WebStackBuildRequest{
		StackName: "ha-demo",
		Ingress:   "haproxy",
		Runtimes:  []string{"python"},
		RouteMode: "hybrid",
	})
	if err != nil || !strings.Contains(haPrev.IngressConfig, "resolvers docker_dns") ||
		!strings.Contains(haPrev.IngressConfig, "init-addr last,libc,none") ||
		!strings.Contains(haPrev.IngressConfig, "http-request replace-path ^/api/python/?(.*)$ /\\1") {
		t.Fatalf("HAProxy preview missing docker_dns / init-addr / path-strip:\n%v\n%s", err, haPrev.IngressConfig)
	}
	_ = ctx
}

func TestKernelConfigValidityAndRegressions(t *testing.T) {
	st := newTestStack(t)
	ctx := context.Background()

	res, err := st.rec.BuildProxy(ctx, model.ProxyBuildRequest{
		Kernel:     "shadowsocks-rust",
		ProtocolID: "shadowsocks-2022",
		NodeName:   "ss-ok",
		Domain:     "198.51.100.54",
		Port:       8388,
	}, false)
	if err != nil {
		t.Fatalf("build shadowsocks-rust failed: %v", err)
	}
	ssComp, err := os.ReadFile(filepath.Join(st.orch.InstanceDir(res.Instances[0].ID), "docker-compose.yml"))
	if err != nil || !strings.Contains(string(ssComp), `"ssserver"`) {
		t.Fatalf("shadowsocks-rust compose must include ssserver as first command arg:\n%s", string(ssComp))
	}

	_, err = st.rec.BuildProxy(ctx, model.ProxyBuildRequest{
		Kernel:         "sing-box",
		ProtocolID:     "shadowsocks-2022",
		Method:         "2022-blake3-aes-128-gcm",
		CustomPassword: "not-valid-base64-length",
		Port:           8399,
	}, false)
	if err == nil || !strings.Contains(err.Error(), "16 bytes") {
		t.Fatalf("expected validation error for bad SS-2022 key, got: %v", err)
	}

	ssLow, err := st.rec.BuildProxy(ctx, model.ProxyBuildRequest{
		Kernel:     "xray",
		ProtocolID: "shadowsocks",
		NodeName:   "xray-ss-low",
		Domain:     "198.51.100.54",
		Port:       888,
	}, false)
	if err != nil {
		t.Fatalf("build xray shadowsocks on port 888 failed: %v", err)
	}
	if ssLow.Instances[0].InternalPort != 8388 {
		t.Fatalf("expected rootless xray shadowsocks internal port 8388 for host port 888, got %d", ssLow.Instances[0].InternalPort)
	}

	tjRes, err := st.rec.BuildProxy(ctx, model.ProxyBuildRequest{
		Kernel:     "xray",
		ProtocolID: "trojan-tls",
		NodeName:   "tj-ws",
		Domain:     "tj.example.com",
		SNI:        "tj.example.com",
		Port:       8444,
		Network:    "ws",
	}, false)
	if err != nil {
		t.Fatalf("build xray trojan ws failed: %v", err)
	}
	tjCfg, _ := os.ReadFile(filepath.Join(st.orch.InstanceDir(tjRes.Instances[0].ID), "config.json"))
	if strings.Contains(string(tjCfg), `"h2"`) || !strings.Contains(string(tjCfg), `"http/1.1"`) {
		t.Fatalf("trojan-ws config must negotiate http/1.1 only (not h2):\n%s", string(tjCfg))
	}
	if len(tjRes.Nodes) == 0 || len(tjRes.Nodes[0].ALPN) != 1 || tjRes.Nodes[0].ALPN[0] != "http/1.1" {
		t.Fatalf("trojan-ws ProxyNode ALPN must be [http/1.1], got %+v", tjRes.Nodes)
	}

	vmRes, err := st.rec.BuildProxy(ctx, model.ProxyBuildRequest{
		Kernel:     "xray",
		ProtocolID: "vmess-ws",
		NodeName:   "vm-ws",
		Domain:     "vm.example.com",
		SNI:        "vm.example.com",
		Port:       8445,
	}, false)
	if err != nil {
		t.Fatalf("build xray vmess-ws failed: %v", err)
	}
	vmCfg, _ := os.ReadFile(filepath.Join(st.orch.InstanceDir(vmRes.Instances[0].ID), "config.json"))
	if strings.Contains(string(vmCfg), `"headers"`) || !strings.Contains(string(vmCfg), `"host": "vm.example.com"`) {
		t.Fatalf("vmess-ws config must use top-level wsSettings.host instead of deprecated headers.Host:\n%s", string(vmCfg))
	}

	_, _ = st.portMgr.SetPortMode(8446, "udp", model.PortModeMux, "", "drop", "", true)
	tuicRes, err := st.rec.BuildProxy(ctx, model.ProxyBuildRequest{
		Kernel:     "tuic",
		ProtocolID: "tuic",
		NodeName:   "tuic-mux",
		Domain:     "198.51.100.54",
		Port:       8446,
	}, false)
	if err != nil {
		t.Fatalf("build tuic under managed UDP mux failed: %v", err)
	}
	if len(tuicRes.Instances[0].Ports) != 0 {
		t.Fatalf("tuic under UDP mux must not bind host UDP port directly: %+v", tuicRes.Instances[0].Ports)
	}
	link, err := exporter.ShareLink(tuicRes.Nodes[0])
	if err != nil || !strings.Contains(link, "allow_insecure=1") {
		t.Fatalf("self-signed tuic:// share link must contain allow_insecure=1, got err=%v link=%s", err, link)
	}

	falseVal := false
	hyRes, err := st.rec.BuildProxy(ctx, model.ProxyBuildRequest{
		Kernel:     "hysteria2",
		ProtocolID: "hysteria2",
		NodeName:   "hy-nocn",
		Domain:     "198.51.100.54",
		Port:       8447,
		BlockCN:    &falseVal,
	}, false)
	if err != nil {
		t.Fatalf("build hy2 block_cn=false failed: %v", err)
	}
	hyYaml, _ := os.ReadFile(filepath.Join(st.orch.InstanceDir(hyRes.Instances[0].ID), "config.yaml"))
	if strings.Contains(string(hyYaml), "geoip:cn") {
		t.Fatalf("hy2 with BlockCN=false must not emit geoip:cn reject:\n%s", string(hyYaml))
	}

	_, _ = st.portMgr.SetPortMode(9443, "tcp", model.PortModeMux, "", "drop", "", true)
	_, err = st.portMgr.AddRule(9443, "tcp", model.PortRule{
		ID:          "pr-acl",
		Name:        "acl-rule",
		Enabled:     true,
		SNI:         "acl.example.com",
		TargetType:  "instance",
		Target:      "umbramux-tj-ws:8443",
		SourceCIDRs: []string{"198.51.100.0/24"},
		DenyCIDRs:   []string{"203.0.113.5/32"},
	})
	if err != nil {
		t.Fatalf("AddRule acl failed: %v", err)
	}

	dbg := st.portMgr.DebugReport()
	for _, cf := range dbg.Conflicts {
		if cf.Kind == "orphan_target" && strings.Contains(cf.InstanceID, "tj-ws") {
			t.Fatalf("umbramux-tj-ws target must not be reported as false orphan_target: %+v", cf)
		}
	}
	polUpd, err := st.portMgr.UpdateRule(9443, "tcp", "pr-acl", model.PortRule{
		Name:       "acl-rule-renamed",
		Enabled:    true,
		SNI:        "acl.example.com",
		TargetType: "instance",
		Target:     "umbramux-tj-ws:8443",
	})
	if err != nil {
		t.Fatalf("UpdateRule failed: %v", err)
	}
	if len(polUpd.Rules) != 1 || len(polUpd.Rules[0].SourceCIDRs) != 1 || len(polUpd.Rules[0].DenyCIDRs) != 1 {
		t.Fatalf("UpdateRule wiped SourceCIDRs/DenyCIDRs: %+v", polUpd.Rules)
	}

	_, err = st.orch.CreateCustomCompose(docker.CustomComposeRequest{
		Name:        "demo-comp",
		ComposeYAML: "services:\n  web:\n    image: nginx:alpine\n",
	})
	if err != nil {
		t.Fatalf("CreateCustomCompose failed: %v", err)
	}
	composeOrch := docker.NewOrchestrator(st.cfg, st.store, st.reg, &composePSRunner{out: "umbramux-demo-comp-web-1\n"})
	cname, instID, err := composeOrch.ResolveContainerTarget("demo-comp")
	if err != nil || cname != "umbramux-demo-comp-web-1" || instID != "demo-comp" {
		t.Fatalf("expected live compose container umbramux-demo-comp-web-1, got cname=%q instID=%q err=%v", cname, instID, err)
	}

	vhRes, err := st.rec.Apply(ctx, model.RecipeDeployRequest{
		RecipeID: "vvr-hy2-hop",
		NodeName: "combo",
		Domain:   "198.51.100.54",
		Port:     9444,
	}, false)
	if err != nil {
		t.Fatalf("vvr-hy2-hop with custom NodeName failed: %v", err)
	}
	if len(vhRes.Instances) != 2 || vhRes.Instances[0].ID != "combo-vvr" || vhRes.Instances[1].ID != "combo-hy2" {
		t.Fatalf("expected combo-vvr and combo-hy2 instances, got %+v", vhRes.Instances)
	}
	_ = recipes.DeployResult{}
}

func TestConcurrentStoreDeepCloneAndTOTPAtomicity(t *testing.T) {
	st := newTestStack(t)

	if err := st.store.UpsertNode(model.ProxyNode{
		ID:         "node-conc-1",
		InstanceID: "inst-1",
		Protocol:   "vless",
		SNI:        "conc.example.com",
		Extra:      map[string]string{"insecure": "1", "fp": "chrome"},
	}); err != nil {
		t.Fatalf("seed node: %v", err)
	}

	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for i := 0; i < 40; i++ {
				nodes := st.store.ListNodes()
				for _, n := range nodes {
					if n.Extra != nil {

						n.Extra["scratch"] = "mutated"
						delete(n.Extra, "insecure")
					}
				}
				if worker%2 == 0 {
					_ = st.store.UpsertNode(model.ProxyNode{
						ID:         "node-conc-1",
						InstanceID: "inst-1",
						Protocol:   "vless",
						SNI:        "conc.example.com",
						Extra:      map[string]string{"insecure": "1", "iter": "ok"},
					})
				}
			}
		}(g)
	}
	wg.Wait()

	secret, err := totp.GenerateSecret()
	if err != nil {
		t.Fatalf("generate secret: %v", err)
	}
	if _, err := st.cfg.EnableTOTP(secret, 4); err != nil {
		t.Fatalf("enable totp: %v", err)
	}
	st.cfg.SetPassword("StrongPass#054")
	if err := st.cfg.Save(); err != nil {
		t.Fatalf("save cfg: %v", err)
	}

	h := st.srv.Handler()
	loginBody, _ := json.Marshal(map[string]string{"username": st.cfg.Snapshot().Username, "password": "StrongPass#054"})
	loginReq := httptest.NewRequest(http.MethodPost, st.cfg.EffectivePanelPath()+"/api/auth/login", bytes.NewReader(loginBody))
	loginReq.Header.Set("Content-Type", "application/json")
	loginReq.RemoteAddr = "198.51.100.90:40001"
	loginRR := httptest.NewRecorder()
	h.ServeHTTP(loginRR, loginReq)
	if loginRR.Code != http.StatusOK {
		t.Fatalf("login failed (%d): %s", loginRR.Code, loginRR.Body.String())
	}
	var loginRes struct {
		ChallengeToken string `json:"challenge_token"`
	}
	_ = json.Unmarshal(loginRR.Body.Bytes(), &loginRes)
	if loginRes.ChallengeToken == "" {
		t.Fatalf("expected 2fa challenge_token, got: %s", loginRR.Body.String())
	}

	const burst = 12
	codes := make([]int, burst)
	var bwg sync.WaitGroup
	for i := 0; i < burst; i++ {
		bwg.Add(1)
		go func(idx int) {
			defer bwg.Done()
			vb, _ := json.Marshal(map[string]string{
				"challenge_token": loginRes.ChallengeToken,
				"code":            "000000",
			})
			req := httptest.NewRequest(http.MethodPost, st.cfg.EffectivePanelPath()+"/api/auth/verify-2fa", bytes.NewReader(vb))
			req.Header.Set("Content-Type", "application/json")
			req.RemoteAddr = "198.51.100.90:40002"
			rr := httptest.NewRecorder()
			h.ServeHTTP(rr, req)
			codes[idx] = rr.Code
		}(i)
	}
	bwg.Wait()
	lockedCount := 0
	for _, c := range codes {
		if c == http.StatusOK {
			t.Fatalf("invalid 2fa burst must never succeed")
		}
		if c == http.StatusTooManyRequests {
			lockedCount++
		}
	}
	if lockedCount == 0 {
		t.Fatalf("expected rate-limiter 429 lockout under 12-request invalid 2fa burst, got codes=%v", codes)
	}
	_ = time.Second
}

type composePSRunner struct {
	out string
}

func (r *composePSRunner) Run(_ context.Context, _ string, _ string, _ ...string) (string, error) {
	return r.out, nil
}

func (r *composePSRunner) Stream(_ context.Context, _ string, _, _ io.Writer, _ string, _ ...string) error {
	return nil
}

func TestRound2DeletePortPolicyBuildCommandsAndCLIConsistency(t *testing.T) {
	st := newTestStack(t)
	ctx := context.Background()

	_, err := st.rec.BuildWebStack(ctx, model.WebStackBuildRequest{
		StackName:   "r2-site",
		Ingress:     "nginx",
		Runtimes:    []string{"php", "cpp"},
		RouteMode:   "hybrid",
		Domain:      "r2.example.com",
		BindPort443: true,
	}, false)
	if err != nil {
		t.Fatalf("BuildWebStack failed: %v", err)
	}
	if len(st.store.ListMidNginxRoutes()) == 0 {
		t.Fatalf("expected MidNginxRoute for r2.example.com")
	}
	if err := st.portMgr.DeletePortPolicy(ctx, 443, "TCP"); err != nil {
		t.Fatalf("DeletePortPolicy(443, TCP) failed: %v", err)
	}
	if rem := st.store.ListMidNginxRoutes(); len(rem) != 0 {
		t.Fatalf("DeletePortPolicy(443, tcp) must cascade all MidNginxRoutes, found %+v", rem)
	}

	phpBuild, err := st.runtime.BuildInstance(ctx, "r2-site-php")
	if err != nil || !strings.Contains(phpBuild.Command, "public/index.php") {
		t.Fatalf("PHP build command must lint public/index.php, got err=%v cmd=%q", err, phpBuild.Command)
	}
	cppBuild, err := st.runtime.BuildInstance(ctx, "r2-site-cpp")
	if err != nil || !strings.Contains(cppBuild.Command, "g++") {
		t.Fatalf("C++ build command must fallback to g++ when CMakeLists.txt is absent, got err=%v cmd=%q", err, cppBuild.Command)
	}

	zhSheet := cli.RenderCommandCheatsheet("zh-TW")
	enSheet := cli.RenderCommandCheatsheet("en")
	for _, token := range []string{"umbramux node", "kernels|build", "umbramux site", "umbramux app", "sandbox|sandboxes|shell", "umbramux port", "umbramux cert", "umbramux diag", "umbramux sys", "umbramux config", "umbramux rescue", "umbramux raw"} {
		if !strings.Contains(zhSheet, token) || !strings.Contains(enSheet, token) {
			t.Fatalf("command cheatsheet missing %q in zh-TW or en", token)
		}
	}
}
