package recipes

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"strings"

	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/docker"
	"github.com/umbramux/umbramux/umbramux-core/model"
)

func renderHysteria2YAML(port int, certDirName, password string, useObfs bool, obfsPass string, req model.ProxyBuildRequest) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("listen: :%d\n\n", port))
	b.WriteString("tls:\n")
	b.WriteString(fmt.Sprintf("  cert: /etc/umbramux/certs/%s/fullchain.pem\n", certDirName))
	b.WriteString(fmt.Sprintf("  key: /etc/umbramux/certs/%s/privkey.pem\n\n", certDirName))
	b.WriteString("auth:\n  type: password\n")
	b.WriteString(fmt.Sprintf("  password: %q\n", password))
	if useObfs {
		b.WriteString("\nobfs:\n  type: salamander\n  salamander:\n")
		b.WriteString(fmt.Sprintf("    password: %q\n", obfsPass))
	}
	upMbps := paramInt(req, "up_mbps", 0)
	downMbps := paramInt(req, "down_mbps", 0)
	if upMbps > 0 || downMbps > 0 {
		b.WriteString("\nbandwidth:\n")
		if upMbps > 0 {
			b.WriteString(fmt.Sprintf("  up: %d mbps\n", upMbps))
		}
		if downMbps > 0 {
			b.WriteString(fmt.Sprintf("  down: %d mbps\n", downMbps))
		}
	}
	if paramBool(req, "ignore_client_bandwidth", false) {
		b.WriteString("\nignoreClientBandwidth: true\n")
	}
	idleTimeout := sanitizeConfigLine(paramStr(req, "quic_max_idle_timeout", ""))
	disablePMTU := paramBool(req, "disable_path_mtu", false)
	if (idleTimeout != "" && idleTimeout != "30s") || disablePMTU {
		b.WriteString("\nquic:\n")
		if idleTimeout != "" {
			b.WriteString(fmt.Sprintf("  maxIdleTimeout: %s\n", idleTimeout))
		}
		if disablePMTU {
			b.WriteString("  disablePathMTUDiscovery: true\n")
		}
	}
	masqType := strings.ToLower(paramStr(req, "masquerade_type", "proxy"))
	switch masqType {
	case "file":
		b.WriteString("\nmasquerade:\n  type: file\n  file:\n    dir: /srv/webroot\n")
	case "string":
		code := paramInt(req, "masquerade_status_code", 404)
		if code < 200 || code > 599 {
			code = 404
		}
		b.WriteString(fmt.Sprintf("\nmasquerade:\n  type: string\n  string:\n    content: \"Not Found\"\n    headers:\n      content-type: text/plain\n    statusCode: %d\n", code))
	default:
		masqURL := paramStr(req, "masquerade_url", req.CamouflageSite)
		if masqURL == "" {
			masqURL = "https://www.bing.com"
		}
		if !strings.HasPrefix(strings.ToLower(masqURL), "http://") && !strings.HasPrefix(strings.ToLower(masqURL), "https://") {
			masqURL = "https://" + masqURL
		}
		rwHost := paramBool(req, "masquerade_rewrite_host", true)
		b.WriteString(fmt.Sprintf("\nmasquerade:\n  type: proxy\n  proxy:\n    url: %q\n    rewriteHost: %t\n", masqURL, rwHost))
	}
	if blockCNEnabled(req.BlockCN) && paramBool(req, "block_cn", true) {
		b.WriteString("\nacl:\n  inline:\n    - reject(geoip:cn)\n    - reject(geosite:cn)\n    - reject(10.0.0.0/8)\n    - reject(172.16.0.0/12)\n    - reject(192.168.0.0/16)\n    - reject(127.0.0.0/8)\n    - direct(all)\n")
	} else {
		b.WriteString("\nacl:\n  inline:\n    - reject(10.0.0.0/8)\n    - reject(172.16.0.0/12)\n    - reject(192.168.0.0/16)\n    - reject(127.0.0.0/8)\n    - direct(all)\n")
	}
	return b.String()
}

func (e *Engine) buildHysteria2Dedicated(ctx context.Context, req model.ProxyBuildRequest, autoStart bool, res DeployResult) (DeployResult, error) {
	serverHost, autoDetected := e.resolveServerHost(ctx, req.Domain)
	if autoDetected {
		res.Stages = append(res.Stages, StageReport{Stage: "detect-ip", Status: "done", Message: "Auto-detected public VPS IP: " + serverHost})
	}
	port := req.Port
	if port <= 0 {
		port = 443
	}
	sni := paramStr(req, "sni", req.SNI)
	if sni == "" {
		if d := strings.TrimSpace(req.Domain); d != "" && net.ParseIP(d) == nil {
			sni = d
		} else {
			sni = "www.bing.com"
		}
	}
	password := paramStr(req, "custom_password", req.CustomPassword)
	if password == "" {
		password = config.RandomHex(12)
	}
	obfsPass := paramStr(req, "obfs_password", req.ObfsPassword)
	useObfs := req.EnableObfs || paramBool(req, "enable_obfs", false) || obfsPass != ""
	if useObfs && obfsPass == "" {
		obfsPass = config.RandomHex(12)
	}
	certDirName, certHost, insecure, certMsg, err := e.resolveHY2Cert(paramStr(req, "shared_cert_host", req.SharedCertHost), sni, serverHost)
	if err != nil {
		return res, fmt.Errorf("prepare tls cert: %w", err)
	}
	res.Stages = append(res.Stages, StageReport{Stage: "tls-cert", Status: "done", Message: certMsg})

	hy2YAML := renderHysteria2YAML(port, certDirName, password, useObfs, obfsPass, req)
	udpManaged := e.isUDPPortManaged(port)
	ports := []model.PortMapping{{HostPort: port, ContainerPort: port, Protocol: "udp"}}
	if udpManaged {
		ports = []model.PortMapping{}
	}
	instName := pickInstanceName(req.NodeName, "hy2")
	inst, err := e.orch.CreateInstance(docker.CreateInstanceRequest{
		Name:          instName,
		ModuleID:      "hysteria2",
		PinnedTag:     strings.TrimSpace(req.PinnedTag),
		ServerID:      req.ServerID,
		InternalPort:  port,
		TLSCertDomain: certHost,
		Ports:         ports,
		Files:         map[string]string{"config.yaml": hy2YAML},
	})
	if err != nil {
		return res, err
	}
	res.Instances = append(res.Instances, inst)
	extra := map[string]string{}
	if insecure {
		extra["insecure"] = "1"
	}
	if useObfs {
		extra["obfs"] = "salamander"
		extra["obfs-password"] = obfsPass
	}
	node := model.ProxyNode{
		ID:         "node-" + config.RandomHex(4),
		InstanceID: inst.ID,
		Tag:        nodeTag(req.NodeName, "UMX-HY2-"+inst.ID),
		Protocol:   "hysteria2",
		Address:    serverHost,
		Port:       port,
		Password:   password,
		Security:   "tls",
		SNI:        sni,
		Extra:      extra,
	}
	_ = e.store.UpsertNode(node)
	res.Nodes = append(res.Nodes, node)
	res.Stages = append(res.Stages, StageReport{Stage: "scaffold", Status: "done", Message: fmt.Sprintf("Built Hysteria 2 (%s) on UDP %d (sni=%s, obfs=%v)", inst.ID, port, sni, useObfs)})
	e.maybeStart(ctx, autoStart, inst.ID, &res)
	if udpManaged && e.portMgr != nil {
		pr := model.PortRule{Name: "hy2-" + inst.ID, Enabled: true, TargetType: "instance", Target: inst.ID}
		if _, err := e.portMgr.EnsureManagedPortRule(ctx, port, "udp", pr, autoStart); err != nil {
			_ = e.orch.Remove(ctx, inst.ID, true)
			return res, fmt.Errorf("outer UDP %d rule bind failed (rolled back %s): %w", port, inst.ID, err)
		}
		res.PortRules = append(res.PortRules, pr)
	}
	if req.EnableHopping || paramBool(req, "enable_hopping", false) {
		hs := paramInt(req, "hop_start_port", req.HopStartPort)
		he := paramInt(req, "hop_end_port", req.HopEndPort)
		e.attachUDPHopping(ctx, inst.ID, port, hs, he, autoStart, &res)
	}
	e.refreshResultInstances(&res)
	return res, nil
}

func (e *Engine) previewHysteria2Config(req model.ProxyBuildRequest) (model.ProxyPreviewResult, error) {
	port := req.Port
	if port <= 0 {
		port = 443
	}
	host := strings.TrimSpace(req.Domain)
	if host == "" {
		host = "198.51.100.10"
	}
	sni := paramStr(req, "sni", req.SNI)
	if sni == "" {
		sni = "www.bing.com"
	}
	pass := paramStr(req, "custom_password", req.CustomPassword)
	if pass == "" {
		pass = "<auto-generated-secret>"
	}
	useObfs := req.EnableObfs || paramBool(req, "enable_obfs", false) || paramStr(req, "obfs_password", req.ObfsPassword) != ""
	obfsPass := paramStr(req, "obfs_password", req.ObfsPassword)
	if useObfs && obfsPass == "" {
		obfsPass = "<auto-obfs-secret>"
	}
	yamlCfg := renderHysteria2YAML(port, "<cert>", pass, useObfs, obfsPass, req)
	extra := map[string]string{}
	if useObfs {
		extra["obfs"] = "salamander"
		extra["obfs-password"] = obfsPass
	}
	if req.EnableHopping || paramBool(req, "enable_hopping", false) {
		hs := paramInt(req, "hop_start_port", 20000)
		he := paramInt(req, "hop_end_port", 50000)
		if hs <= 0 {
			hs = 20000
		}
		if he <= 0 {
			he = 50000
		}
		extra["mport"] = fmt.Sprintf("%d-%d", hs, he)
	}
	node := model.ProxyNode{Tag: nodeTag(req.NodeName, "HY2"), Protocol: "hysteria2", Address: host, Port: port, Password: pass, Security: "tls", SNI: sni, Extra: extra}
	return model.ProxyPreviewResult{
		Kernel:        "hysteria2",
		ProtocolID:    "hysteria2",
		ConfigFile:    "config.yaml",
		ConfigFormat:  "yaml",
		ConfigContent: yamlCfg,
		ShareURI:      safePreviewShareURI(node),
		Notes:         []string{"UDP traffic coexists cleanly with TCP 443 proxy/web workloads."},
	}, nil
}

func renderNaiveCaddyfile(internalPort int, sni, certDirName, username, password, probeHost, camoMode, camoSite string, hideIP, hideVia bool) string {
	return renderNaiveCaddyfileEx(internalPort, sni, certDirName, username, password, probeHost, camoMode, camoSite, hideIP, hideVia, true)
}

func renderNaiveCaddyfileEx(internalPort int, sni, certDirName, username, password, probeHost, camoMode, camoSite string, hideIP, hideVia, enableH3 bool) string {
	safeUser := sanitizeCaddyToken(username)
	if safeUser == "" {
		safeUser = "user"
	}
	safePass := sanitizeCaddyToken(password)
	safeSNI := sanitizeCaddyToken(sni)
	safeProbe := sanitizeCaddyToken(probeHost)
	siteAddr := fmt.Sprintf(":%d", internalPort)
	if safeSNI != "" && net.ParseIP(safeSNI) == nil {
		siteAddr = fmt.Sprintf("https://%s:%d", safeSNI, internalPort)
	}
	var b strings.Builder
	b.WriteString("{\n  order forward_proxy before file_server\n  admin off\n")
	if !enableH3 {
		b.WriteString("  servers {\n    protocols h1 h2\n  }\n")
	}
	b.WriteString("}\n\n")
	b.WriteString(fmt.Sprintf("%s {\n", siteAddr))
	b.WriteString(fmt.Sprintf("  tls /etc/umbramux/certs/%s/fullchain.pem /etc/umbramux/certs/%s/privkey.pem\n", certDirName, certDirName))
	b.WriteString("  route {\n    forward_proxy {\n")
	b.WriteString(fmt.Sprintf("      basic_auth %s %s\n", safeUser, safePass))
	if hideIP {
		b.WriteString("      hide_ip\n")
	}
	if hideVia {
		b.WriteString("      hide_via\n")
	}
	if safeProbe != "" {
		b.WriteString(fmt.Sprintf("      probe_resistance %s\n", safeProbe))
	} else {
		b.WriteString("      probe_resistance\n")
	}
	b.WriteString("    }\n")
	if strings.EqualFold(camoMode, "reverse_proxy") {
		target := sanitizeCaddyToken(camoSite)
		if target == "" {
			target = "https://www.bing.com"
		}
		if !strings.HasPrefix(strings.ToLower(target), "http://") && !strings.HasPrefix(strings.ToLower(target), "https://") {
			target = "https://" + target
		}
		b.WriteString(fmt.Sprintf("    reverse_proxy %s {\n      header_up Host {upstream_hostport}\n    }\n", target))
	} else {
		b.WriteString("    file_server {\n      root /srv/webroot\n    }\n")
	}
	b.WriteString("  }\n}\n")
	return b.String()
}

func (e *Engine) buildNaiveProxy(ctx context.Context, req model.ProxyBuildRequest, autoStart bool, res DeployResult) (DeployResult, error) {
	serverHost, autoDetected := e.resolveServerHost(ctx, req.Domain)
	if autoDetected {
		res.Stages = append(res.Stages, StageReport{Stage: "detect-ip", Status: "done", Message: "Auto-detected public VPS IP: " + serverHost})
	}
	port := req.Port
	if port <= 0 {
		port = 443
	}
	sni := paramStr(req, "sni", req.SNI)
	if sni == "" {
		sni = serverHost
	}
	username := sanitizeCaddyToken(paramStr(req, "username", ""))
	if username == "" {
		username = "u" + config.RandomHex(3)
	}
	password := sanitizeCaddyToken(paramStr(req, "custom_password", req.CustomPassword))
	if password == "" {
		password = config.RandomHex(12)
	}
	probeHost := sanitizeCaddyToken(paramStr(req, "probe_resistance", ""))
	if probeHost == "" {
		probeHost = "probe-" + config.RandomHex(4) + ".invalid"
	}
	camoMode := paramStr(req, "camouflage_mode", "file_server")
	camoSite := paramStr(req, "camouflage_site", req.CamouflageSite)
	hideIP := paramBool(req, "hide_ip", true)
	hideVia := paramBool(req, "hide_via", true)
	padding := paramBool(req, "padding", true)
	enableH3 := paramBool(req, "enable_h3", true)
	tMode := strings.ToLower(paramStr(req, "transport_mode", "https"))
	if tMode != "quic" {
		tMode = "https"
	}

	certDirName, certHost, insecure, certMsg, err := e.resolveHY2Cert(paramStr(req, "shared_cert_host", req.SharedCertHost), sni, serverHost)
	if err != nil {
		return res, fmt.Errorf("prepare tls cert: %w", err)
	}
	res.Stages = append(res.Stages, StageReport{Stage: "tls-cert", Status: "done", Message: certMsg})

	const internalPort = 8443
	caddyfile := renderNaiveCaddyfileEx(internalPort, sni, certDirName, username, password, probeHost, camoMode, camoSite, hideIP, hideVia, enableH3)

	sharedPort := e.isTCPPortSharedOrBusy(port)
	var ports []model.PortMapping
	if !sharedPort {
		if enableH3 && !e.isUDPPortManaged(port) {
			ports = []model.PortMapping{{HostPort: port, ContainerPort: internalPort, Protocol: "tcp+udp"}}
		} else {
			ports = []model.PortMapping{{HostPort: port, ContainerPort: internalPort, Protocol: "tcp"}}
		}
	}
	instName := pickInstanceName(req.NodeName, "naive")
	inst, err := e.orch.CreateInstance(docker.CreateInstanceRequest{
		Name:          instName,
		ModuleID:      "naiveproxy",
		PinnedTag:     strings.TrimSpace(req.PinnedTag),
		ServerID:      req.ServerID,
		InternalPort:  internalPort,
		TLSCertDomain: certHost,
		Ports:         ports,
		Files:         map[string]string{"Caddyfile": caddyfile},
	})
	if err != nil {
		return res, err
	}
	res.Instances = append(res.Instances, inst)

	extra := map[string]string{
		"username":         username,
		"probe_resistance": probeHost,
	}
	if padding {
		extra["padding"] = "1"
	} else {
		extra["padding"] = "0"
	}
	if insecure {
		extra["insecure"] = "1"
	}
	alpn := []string{"h2", "http/1.1"}
	if enableH3 {
		alpn = []string{"h3", "h2", "http/1.1"}
	}
	node := model.ProxyNode{
		ID:         "node-" + config.RandomHex(4),
		InstanceID: inst.ID,
		Tag:        nodeTag(req.NodeName, "NAIVE-"+inst.ID),
		Protocol:   "naive",
		Address:    serverHost,
		Port:       port,
		Password:   password,
		Network:    tMode,
		Security:   "tls",
		SNI:        sni,
		ALPN:       alpn,
		Extra:      extra,
	}
	_ = e.store.UpsertNode(node)
	res.Nodes = append(res.Nodes, node)
	res.Stages = append(res.Stages, StageReport{Stage: "scaffold", Status: "done", Message: fmt.Sprintf("Built NaiveProxy Caddy ForwardProxy (%s) on %d (%s, SNI=%s)", inst.ID, port, tMode, sni)})
	e.maybeStart(ctx, autoStart, inst.ID, &res)
	if err := e.bindSharedTCPPort(ctx, sharedPort, port, sni, certHost, inst, autoStart, &res); err != nil {
		return res, err
	}
	e.refreshResultInstances(&res)
	return res, nil
}

func (e *Engine) previewNaiveProxyConfig(req model.ProxyBuildRequest) (model.ProxyPreviewResult, error) {
	port := req.Port
	if port <= 0 {
		port = 443
	}
	host := strings.TrimSpace(req.Domain)
	if host == "" {
		host = "edge.example.com"
	}
	sni := paramStr(req, "sni", req.SNI)
	if sni == "" {
		sni = host
	}
	user := sanitizeCaddyToken(paramStr(req, "username", ""))
	if user == "" {
		user = "naive-user"
	}
	pass := sanitizeCaddyToken(paramStr(req, "custom_password", req.CustomPassword))
	if pass == "" {
		pass = "auto-secret"
	}
	probe := sanitizeCaddyToken(paramStr(req, "probe_resistance", "probe-demo.invalid"))
	tMode := strings.ToLower(paramStr(req, "transport_mode", "https"))
	if tMode != "quic" {
		tMode = "https"
	}
	enableH3 := paramBool(req, "enable_h3", true)
	caddyfile := renderNaiveCaddyfileEx(8443, sni, "<cert>", user, pass, probe, paramStr(req, "camouflage_mode", "file_server"), paramStr(req, "camouflage_site", req.CamouflageSite), paramBool(req, "hide_ip", true), paramBool(req, "hide_via", true), enableH3)
	padBool := paramBool(req, "padding", true)
	padFlag := "1"
	if !padBool {
		padFlag = "0"
	}
	clientListen := sanitizeConfigLine(paramStr(req, "client_listen", "socks://127.0.0.1:1080"))
	if clientListen == "" {
		clientListen = "socks://127.0.0.1:1080"
	}
	uInfo := url.UserPassword(user, pass).String()
	clientScheme := "https"
	if tMode == "quic" {
		clientScheme = "quic"
	}
	clientObj := map[string]any{
		"listen":  clientListen,
		"proxy":   fmt.Sprintf("%s://%s@%s:%d", clientScheme, uInfo, sni, port),
		"padding": padBool,
	}
	clientJSON := formatPreviewJSON(clientObj)
	node := model.ProxyNode{Tag: nodeTag(req.NodeName, "NAIVE"), Protocol: "naive", Address: host, Port: port, Password: pass, Network: tMode, Security: "tls", SNI: sni, Extra: map[string]string{"username": user, "padding": padFlag}}
	notes := []string{"NaiveProxy works best with a valid ACME domain certificate from Tab 02 / Tab 04; supports 443 SNI coexistence."}
	if enableH3 {
		notes = append(notes, "HTTP/3 (QUIC/UDP) is enabled alongside TLS/TCP when UDP port is free.")
	}
	var warnings []string
	if net.ParseIP(sni) != nil {
		warnings = append(warnings, "SNI is an IP literal; NaiveProxy clients strongly prefer a real domain certificate.")
	}
	return model.ProxyPreviewResult{
		Kernel:        "naiveproxy",
		ProtocolID:    "naive-https",
		ConfigFile:    "Caddyfile",
		ConfigFormat:  "conf",
		ConfigContent: caddyfile,
		ShareURI:      safePreviewShareURI(node),
		ClientJSON:    clientJSON,
		Notes:         notes,
		Warnings:      warnings,
	}, nil
}

func (e *Engine) buildShadowsocksRust(ctx context.Context, req model.ProxyBuildRequest, autoStart bool, res DeployResult) (DeployResult, error) {
	serverHost, autoDetected := e.resolveServerHost(ctx, req.Domain)
	if autoDetected {
		res.Stages = append(res.Stages, StageReport{Stage: "detect-ip", Status: "done", Message: "Auto-detected public VPS IP: " + serverHost})
	}
	port := req.Port
	if port <= 0 {
		port = 8388
	}
	method, password, credErr := resolveShadowsocksCreds(paramStr(req, "method", req.Method), paramStr(req, "custom_password", req.CustomPassword))
	if credErr != nil {
		return res, credErr
	}
	ssMode := paramStr(req, "ss_mode", "tcp_and_udp")
	if ssMode != "tcp_only" && ssMode != "udp_only" {
		ssMode = "tcp_and_udp"
	}
	timeout := paramInt(req, "timeout", 300)
	if timeout < 30 || timeout > 3600 {
		timeout = 300
	}
	ssCfg := map[string]any{
		"server":      "0.0.0.0",
		"server_port": port,
		"password":    password,
		"method":      method,
		"mode":        ssMode,
		"timeout":     timeout,
	}
	rawCfg, _ := json.MarshalIndent(ssCfg, "", "  ")
	instName := pickInstanceName(req.NodeName, "ss-rust")
	pmProto := "tcp+udp"
	if ssMode == "tcp_only" {
		pmProto = "tcp"
	} else if ssMode == "udp_only" {
		pmProto = "udp"
	}
	inst, err := e.orch.CreateInstance(docker.CreateInstanceRequest{
		Name:         instName,
		ModuleID:     "shadowsocks-rust",
		PinnedTag:    strings.TrimSpace(req.PinnedTag),
		ServerID:     req.ServerID,
		InternalPort: port,
		Ports:        []model.PortMapping{{HostPort: port, ContainerPort: port, Protocol: pmProto}},
		Files:        map[string]string{"config.json": string(rawCfg) + "\n"},
	})
	if err != nil {
		return res, err
	}
	res.Instances = append(res.Instances, inst)
	node := model.ProxyNode{
		ID:         "node-" + config.RandomHex(4),
		InstanceID: inst.ID,
		Tag:        nodeTag(req.NodeName, "SS-RUST-"+inst.ID),
		Protocol:   "shadowsocks",
		Address:    serverHost,
		Port:       port,
		Method:     method,
		Password:   password,
		Security:   "none",
	}
	_ = e.store.UpsertNode(node)
	res.Nodes = append(res.Nodes, node)
	res.Stages = append(res.Stages, StageReport{Stage: "scaffold", Status: "done", Message: fmt.Sprintf("Built Shadowsocks-Rust (%s) on %s %d (%s)", inst.ID, pmProto, port, method)})
	e.maybeStart(ctx, autoStart, inst.ID, &res)
	e.refreshResultInstances(&res)
	return res, nil
}

func (e *Engine) previewShadowsocksRustConfig(req model.ProxyBuildRequest) (model.ProxyPreviewResult, error) {
	port := req.Port
	if port <= 0 {
		port = 8388
	}
	host := strings.TrimSpace(req.Domain)
	if host == "" {
		host = "198.51.100.10"
	}
	method := paramStr(req, "method", "2022-blake3-aes-128-gcm")
	pass := paramStr(req, "custom_password", "<auto-generated-key>")
	cfg := map[string]any{"server": "0.0.0.0", "server_port": port, "password": pass, "method": method, "mode": paramStr(req, "ss_mode", "tcp_and_udp"), "timeout": paramInt(req, "timeout", 300)}
	node := model.ProxyNode{Tag: nodeTag(req.NodeName, "SS-RUST"), Protocol: "shadowsocks", Address: host, Port: port, Method: method, Password: pass}
	return model.ProxyPreviewResult{Kernel: "shadowsocks-rust", ProtocolID: "shadowsocks-2022", ConfigFile: "config.json", ConfigFormat: "json", ConfigContent: formatPreviewJSON(cfg), ShareURI: safePreviewShareURI(node)}, nil
}

func (e *Engine) buildTUICStandalone(ctx context.Context, req model.ProxyBuildRequest, autoStart bool, res DeployResult) (DeployResult, error) {
	serverHost, autoDetected := e.resolveServerHost(ctx, req.Domain)
	if autoDetected {
		res.Stages = append(res.Stages, StageReport{Stage: "detect-ip", Status: "done", Message: "Auto-detected public VPS IP: " + serverHost})
	}
	port := req.Port
	if port <= 0 {
		port = 8443
	}
	sni := paramStr(req, "sni", req.SNI)
	if sni == "" {
		if d := strings.TrimSpace(req.Domain); d != "" && net.ParseIP(d) == nil {
			sni = d
		} else {
			sni = "www.bing.com"
		}
	}
	uuid, err := resolveUUID(paramStr(req, "custom_uuid", req.CustomUUID))
	if err != nil {
		return res, err
	}
	password := paramStr(req, "custom_password", req.CustomPassword)
	if password == "" {
		password = config.RandomHex(12)
	}
	cc := strings.ToLower(paramStr(req, "congestion_control", "bbr"))
	if cc != "cubic" && cc != "new_reno" {
		cc = "bbr"
	}
	alpn := paramCSV(req, "alpn", []string{"h3"})
	zeroRTT := paramBool(req, "zero_rtt_handshake", false)
	certDirName, certHost, insecure, certMsg, err := e.resolveHY2Cert(paramStr(req, "shared_cert_host", req.SharedCertHost), sni, serverHost)
	if err != nil {
		return res, err
	}
	res.Stages = append(res.Stages, StageReport{Stage: "tls-cert", Status: "done", Message: certMsg})

	tuicCfg := map[string]any{
		"server":             fmt.Sprintf("[::]:%d", port),
		"users":              map[string]string{uuid: password},
		"certificate":        fmt.Sprintf("/etc/umbramux/certs/%s/fullchain.pem", certDirName),
		"private_key":        fmt.Sprintf("/etc/umbramux/certs/%s/privkey.pem", certDirName),
		"congestion_control": cc,
		"zero_rtt_handshake": zeroRTT,
		"alpn":               alpn,
		"log_level":          "warn",
	}
	rawCfg, _ := json.MarshalIndent(tuicCfg, "", "  ")
	udpManaged := e.isUDPPortManaged(port)
	ports := []model.PortMapping{{HostPort: port, ContainerPort: port, Protocol: "udp"}}
	if udpManaged {
		ports = []model.PortMapping{}
	}
	instName := pickInstanceName(req.NodeName, "tuic")
	inst, err := e.orch.CreateInstance(docker.CreateInstanceRequest{
		Name:          instName,
		ModuleID:      "tuic",
		PinnedTag:     strings.TrimSpace(req.PinnedTag),
		ServerID:      req.ServerID,
		InternalPort:  port,
		TLSCertDomain: certHost,
		Ports:         ports,
		Files:         map[string]string{"config.json": string(rawCfg) + "\n"},
	})
	if err != nil {
		return res, err
	}
	res.Instances = append(res.Instances, inst)
	extra := map[string]string{"congestion_control": cc}
	if insecure {
		extra["insecure"] = "1"
	}
	if zeroRTT {
		extra["zero_rtt"] = "1"
	}
	node := model.ProxyNode{
		ID:         "node-" + config.RandomHex(4),
		InstanceID: inst.ID,
		Tag:        nodeTag(req.NodeName, "TUIC-"+inst.ID),
		Protocol:   "tuic",
		Address:    serverHost,
		Port:       port,
		UUID:       uuid,
		Password:   password,
		Security:   "tls",
		SNI:        sni,
		ALPN:       alpn,
		Extra:      extra,
	}
	_ = e.store.UpsertNode(node)
	res.Nodes = append(res.Nodes, node)
	res.Stages = append(res.Stages, StageReport{Stage: "scaffold", Status: "done", Message: fmt.Sprintf("Built TUIC v5 (%s) on UDP %d (%s)", inst.ID, port, cc)})
	e.maybeStart(ctx, autoStart, inst.ID, &res)
	if udpManaged && e.portMgr != nil {
		pr := model.PortRule{Name: "tuic-" + inst.ID, Enabled: true, TargetType: "instance", Target: inst.ID}
		if _, err := e.portMgr.EnsureManagedPortRule(ctx, port, "udp", pr, autoStart); err != nil {
			_ = e.orch.Remove(ctx, inst.ID, true)
			return res, fmt.Errorf("outer UDP %d rule bind failed (rolled back %s): %w", port, inst.ID, err)
		}
		res.PortRules = append(res.PortRules, pr)
	}
	e.refreshResultInstances(&res)
	return res, nil
}

func (e *Engine) previewTUICConfig(req model.ProxyBuildRequest) (model.ProxyPreviewResult, error) {
	port := req.Port
	if port <= 0 {
		port = 8443
	}
	host := strings.TrimSpace(req.Domain)
	if host == "" {
		host = "198.51.100.10"
	}
	sni := paramStr(req, "sni", "www.bing.com")
	uuid := paramStr(req, "custom_uuid", "00000000-0000-4000-8000-000000000000")
	pass := paramStr(req, "custom_password", "<auto-generated-secret>")
	cc := paramStr(req, "congestion_control", "bbr")
	cfg := map[string]any{"server": fmt.Sprintf("[::]:%d", port), "users": map[string]string{uuid: pass}, "certificate": "/etc/umbramux/certs/<cert>/fullchain.pem", "private_key": "/etc/umbramux/certs/<cert>/privkey.pem", "congestion_control": cc, "zero_rtt_handshake": paramBool(req, "zero_rtt_handshake", false), "alpn": paramCSV(req, "alpn", []string{"h3"}), "log_level": "warn"}
	node := model.ProxyNode{Tag: nodeTag(req.NodeName, "TUIC"), Protocol: "tuic", Address: host, Port: port, UUID: uuid, Password: pass, Security: "tls", SNI: sni, Extra: map[string]string{"congestion_control": cc}}
	return model.ProxyPreviewResult{Kernel: "tuic", ProtocolID: "tuic", ConfigFile: "config.json", ConfigFormat: "json", ConfigContent: formatPreviewJSON(cfg), ShareURI: safePreviewShareURI(node)}, nil
}

func buildWireGuardEnv(serverHost string, port, peers int, req model.ProxyBuildRequest) map[string]string {
	env := map[string]string{
		"SERVERURL":  serverHost,
		"SERVERPORT": fmt.Sprintf("%d", port),
		"PEERS":      fmt.Sprintf("%d", peers),
		"PEERDNS":    sanitizeConfigLine(paramStr(req, "peer_dns", "auto")),
		"ALLOWEDIPS": sanitizeConfigLine(paramStr(req, "allowed_ips", "0.0.0.0/0, ::/0")),
		"TZ":         sanitizeConfigLine(paramStr(req, "tz", "Etc/UTC")),
	}
	if sub := sanitizeConfigLine(paramStr(req, "internal_subnet", "10.13.13.0")); sub != "" {
		env["INTERNAL_SUBNET"] = sub
	}
	if mtu := paramInt(req, "mtu", 0); mtu >= 1200 && mtu <= 1500 {
		env["WG_MTU"] = fmt.Sprintf("%d", mtu)
	}
	if ka := paramInt(req, "persistent_keepalive", 25); ka > 0 && ka <= 300 {
		env["PERSISTENTKEEPALIVE_PEERS"] = "all"
	}
	return env
}

func (e *Engine) buildWireGuardCustom(ctx context.Context, req model.ProxyBuildRequest, autoStart bool, res DeployResult) (DeployResult, error) {
	serverHost, autoDetected := e.resolveServerHost(ctx, req.Domain)
	if autoDetected {
		res.Stages = append(res.Stages, StageReport{Stage: "detect-ip", Status: "done", Message: "Auto-detected public VPS IP: " + serverHost})
	}
	port := req.Port
	if port <= 0 {
		port = 51820
	}
	peers := paramInt(req, "wireguard_peers", req.WireGuardPeers)
	if peers <= 0 {
		peers = 3
	}
	if peers > 50 {
		peers = 50
	}
	udpManaged := e.isUDPPortManaged(port)
	wgPorts := []model.PortMapping{{HostPort: port, ContainerPort: 51820, Protocol: "udp"}}
	if udpManaged {
		wgPorts = []model.PortMapping{}
	}
	instName := pickInstanceName(req.NodeName, "wg")
	wgInst, err := e.orch.CreateInstance(docker.CreateInstanceRequest{
		Name:         instName,
		ModuleID:     "wireguard",
		PinnedTag:    strings.TrimSpace(req.PinnedTag),
		ServerID:     req.ServerID,
		InternalPort: 51820,
		Ports:        wgPorts,
		Env:          buildWireGuardEnv(serverHost, port, peers, req),
	})
	if err != nil {
		return res, err
	}
	res.Instances = append(res.Instances, wgInst)
	res.Stages = append(res.Stages, StageReport{
		Stage:   "scaffold",
		Status:  "done",
		Message: fmt.Sprintf("Built native WireGuard VPN (%s) on UDP %d (%d peers generated in ./config/)", wgInst.ID, port, peers),
	})
	e.maybeStart(ctx, autoStart, wgInst.ID, &res)
	if udpManaged && e.portMgr != nil {
		pr := model.PortRule{Name: "wg-" + wgInst.ID, Enabled: true, TargetType: "instance", Target: wgInst.ID}
		if _, err := e.portMgr.EnsureManagedPortRule(ctx, port, "udp", pr, autoStart); err != nil {
			_ = e.orch.Remove(ctx, wgInst.ID, true)
			return res, fmt.Errorf("outer UDP %d rule bind failed (rolled back %s): %w", port, wgInst.ID, err)
		}
		res.PortRules = append(res.PortRules, pr)
	}
	e.refreshResultInstances(&res)
	return res, nil
}

func (e *Engine) previewWireGuardConfig(req model.ProxyBuildRequest) (model.ProxyPreviewResult, error) {
	port := req.Port
	if port <= 0 {
		port = 51820
	}
	host := strings.TrimSpace(req.Domain)
	if host == "" {
		host = "198.51.100.10"
	}
	peers := paramInt(req, "wireguard_peers", req.WireGuardPeers)
	if peers <= 0 {
		peers = 3
	}
	env := buildWireGuardEnv(host, port, peers, req)
	var b strings.Builder
	for _, k := range []string{"SERVERURL", "SERVERPORT", "PEERS", "INTERNAL_SUBNET", "PEERDNS", "ALLOWEDIPS", "WG_MTU", "PERSISTENTKEEPALIVE_PEERS", "TZ"} {
		if v, ok := env[k]; ok && v != "" {
			b.WriteString(fmt.Sprintf("%s=%s\n", k, v))
		}
	}
	return model.ProxyPreviewResult{
		Kernel:        "wireguard",
		ProtocolID:    "wireguard",
		ConfigFile:    ".env",
		ConfigFormat:  "env",
		ConfigContent: b.String(),
		Notes:         []string{"Client peer*.conf and QR codes are automatically generated under ./config/peer*/ after container start."},
	}, nil
}

func (e *Engine) bindSharedTCPPort(ctx context.Context, sharedPort bool, port int, sni, certHost string, inst model.Instance, autoStart bool, res *DeployResult) error {
	if !sharedPort || e.portMgr == nil {
		return nil
	}
	pr := model.PortRule{
		Name:       "proxy-" + inst.ID,
		Enabled:    true,
		SNI:        sni,
		CertDomain: certHost,
		TargetType: "instance",
		Target:     inst.ID,
	}
	if _, err := e.portMgr.EnsureManagedPortRule(ctx, port, "tcp", pr, autoStart); err != nil {
		_ = e.orch.Remove(ctx, inst.ID, true)
		return fmt.Errorf("outer port binding on %d/tcp failed (rolled back %s): %w", port, inst.ID, err)
	}
	res.PortRules = append(res.PortRules, pr)
	res.Stages = append(res.Stages, StageReport{
		Stage:   "outer-port-bind",
		Status:  "done",
		Message: fmt.Sprintf("Bound SNI %s -> %s (127.0.0.1:%d) on Host Outer Port Manager %d/tcp", sni, inst.ID, inst.LoopbackPort, port),
	})
	return nil
}

func (e *Engine) attachUDPHopping(ctx context.Context, instID string, targetPort, hopStart, hopEnd int, autoStart bool, res *DeployResult) {
	if e.portMgr == nil {
		return
	}
	if hopStart <= 0 {
		hopStart = 20000
	}
	if hopEnd <= 0 {
		hopEnd = 50000
	}
	hopRule, hErr := e.portMgr.AddPortHopping(model.PortHoppingRule{
		Name:       "hy2-udp-hopping-" + instID,
		Enabled:    true,
		Protocol:   "udp",
		StartPort:  hopStart,
		EndPort:    hopEnd,
		TargetPort: targetPort,
		InstanceID: instID,
	})
	if hErr != nil {
		res.Stages = append(res.Stages, StageReport{Stage: "port-hopping", Status: "failed", Message: hErr.Error()})
		return
	}
	res.HoppingRules = append(res.HoppingRules, hopRule)
	if len(res.Nodes) > 0 {
		last := &res.Nodes[len(res.Nodes)-1]
		if last.Protocol == "hysteria2" {
			if last.Extra == nil {
				last.Extra = map[string]string{}
			}
			last.Extra["mport"] = fmt.Sprintf("%d-%d", hopStart, hopEnd)
			_ = e.store.UpsertNode(*last)
		}
	}
	msg := fmt.Sprintf("Registered UDP %d-%d -> %d port-hopping rule (%s)", hopStart, hopEnd, targetPort, hopRule.ID)
	if autoStart {
		if applyRes, aErr := e.portMgr.ApplyPortHopping(ctx); aErr == nil {
			msg += fmt.Sprintf(" and applied via %s", applyRes.Backend)
		} else {
			msg += fmt.Sprintf(" (saved; kernel apply skipped: %v)", aErr)
		}
	}
	res.Stages = append(res.Stages, StageReport{Stage: "port-hopping", Status: "done", Message: msg})
}

func (e *Engine) isUDPPortManaged(port int) bool {
	if e.portMgr == nil {
		return false
	}
	if pol, ok := e.store.GetPortPolicy(port, "udp"); ok && !model.IsDirectPortMode(pol.Mode) {
		return true
	}
	return false
}

func resolveUUID(raw string) (string, error) {
	u := strings.TrimSpace(raw)
	if u == "" {
		return config.RandomUUID(), nil
	}
	if !config.IsValidUUID(u) {
		return "", fmt.Errorf("invalid custom UUID %q: expected RFC 4122 format (xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx)", u)
	}
	return u, nil
}

func resolveShadowsocksCreds(methodRaw, passRaw string) (string, string, error) {
	method := strings.TrimSpace(methodRaw)
	if method == "" {
		method = "2022-blake3-aes-128-gcm"
	}
	pass := strings.TrimSpace(passRaw)
	if pass != "" {
		wantLen := 0
		switch method {
		case "2022-blake3-aes-128-gcm":
			wantLen = 16
		case "2022-blake3-aes-256-gcm", "2022-blake3-chacha20-poly1305":
			wantLen = 32
		}
		if wantLen > 0 {
			decoded, err := base64.StdEncoding.DecodeString(pass)
			if err != nil || len(decoded) != wantLen {
				return "", "", fmt.Errorf("invalid Shadowsocks-2022 password for %s: must be standard Base64 decoding to exactly %d bytes (leave blank to auto-generate)", method, wantLen)
			}
		}
		return method, pass, nil
	}
	switch method {
	case "2022-blake3-aes-128-gcm":
		b := make([]byte, 16)
		_, _ = rand.Read(b)
		return method, base64.StdEncoding.EncodeToString(b), nil
	case "2022-blake3-aes-256-gcm", "2022-blake3-chacha20-poly1305":
		b := make([]byte, 32)
		_, _ = rand.Read(b)
		return method, base64.StdEncoding.EncodeToString(b), nil
	default:
		return method, config.RandomHex(16), nil
	}
}

func blockCNEnabled(p *bool) bool {
	if p == nil {
		return true
	}
	return *p
}

func xrayBlockCNRouting() map[string]any {
	return map[string]any{
		"domainStrategy": "IPIfNonMatch",
		"rules": []map[string]any{
			{"type": "field", "ip": []string{"geoip:private", "geoip:cn"}, "outboundTag": "block"},
			{"type": "field", "domain": []string{"geosite:cn"}, "outboundTag": "block"},
		},
	}
}

func singBoxUsesModernActions(pinnedTag string) bool {
	t := strings.ToLower(strings.TrimSpace(pinnedTag))
	if t == "" || strings.HasPrefix(t, "v1.10") || strings.HasPrefix(t, "1.10") {
		return false
	}
	return true
}

func singBoxOutbounds(pinnedTag string) []map[string]any {
	if singBoxUsesModernActions(pinnedTag) {
		return []map[string]any{
			{"type": "direct", "tag": "direct"},
		}
	}
	return []map[string]any{
		{"type": "direct", "tag": "direct"},
		{"type": "block", "tag": "block"},
	}
}

func singBoxBlockPrivateRoute(pinnedTag string) map[string]any {
	if singBoxUsesModernActions(pinnedTag) {
		return map[string]any{
			"rules": []map[string]any{
				{"ip_is_private": true, "action": "reject"},
			},
		}
	}
	return map[string]any{
		"rules": []map[string]any{
			{"ip_is_private": true, "outbound": "block"},
		},
	}
}

func (e *Engine) cachedPublicIPOrPlaceholder() string {
	for _, n := range e.store.ListNodes() {
		if addr := strings.TrimSpace(n.Address); addr != "" {
			return addr
		}
	}
	return ""
}

func pickInstanceName(custom, prefix string) string {
	if s := sanitizeCustomName(custom); s != "" {
		return s
	}
	return prefix + "-" + config.RandomHex(2)
}

func nodeTag(custom, fallback string) string {
	if s := strings.TrimSpace(custom); s != "" {
		return s
	}
	return fallback
}

func sanitizeCustomName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else if r == ' ' || r == '.' {
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), "-_")
}

func extractRuleTargetInstanceID(target string) string {
	t := strings.TrimSpace(target)
	if t == "" || strings.HasPrefix(t, "http://") || strings.HasPrefix(t, "https://") || strings.Contains(t, "127.0.0.1") {
		return ""
	}
	if idx := strings.IndexByte(t, ':'); idx > 0 {
		t = t[:idx]
	}
	return strings.TrimPrefix(t, "umbramux-")
}
