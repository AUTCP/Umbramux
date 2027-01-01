package recipes

import (
	"context"
	"fmt"
	"net"
	"strings"

	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/docker"
	"github.com/umbramux/umbramux/umbramux-core/model"
)

func sanitizeEnvValue(raw string) string {
	return strings.TrimSpace(strings.NewReplacer("\r", "", "\n", "", "`", "", "$", "", ";", "", "\"", "", "'", "").Replace(raw))
}

func renderMihomoYAML(mixedPort, socksPort, controllerPort int, allowLAN bool, mode, logLevel, secret string) string {
	if mixedPort <= 0 {
		mixedPort = 7890
	}
	if controllerPort <= 0 {
		controllerPort = 9090
	}
	safeMode := strings.ToLower(sanitizeConfigLine(mode))
	if safeMode != "global" && safeMode != "direct" {
		safeMode = "rule"
	}
	safeLog := strings.ToLower(sanitizeConfigLine(logLevel))
	if safeLog != "debug" && safeLog != "warning" && safeLog != "error" && safeLog != "silent" {
		safeLog = "info"
	}
	safeSecret := sanitizeConfigLine(secret)
	var b strings.Builder
	b.WriteString(fmt.Sprintf("mixed-port: %d\n", mixedPort))
	if socksPort > 0 && socksPort != mixedPort {
		b.WriteString(fmt.Sprintf("socks-port: %d\n", socksPort))
	}
	b.WriteString(fmt.Sprintf("allow-lan: %t\n", allowLAN))
	b.WriteString(fmt.Sprintf("mode: %s\n", safeMode))
	b.WriteString(fmt.Sprintf("log-level: %s\n", safeLog))
	b.WriteString(fmt.Sprintf("external-controller: 127.0.0.1:%d\n", controllerPort))
	if safeSecret != "" {
		b.WriteString(fmt.Sprintf("secret: %q\n", safeSecret))
	}
	b.WriteString("rules:\n  - MATCH,DIRECT\n")
	return b.String()
}

func buildOpenVPNEnv(serverHost string, port int, proto, dns1, clientName string) map[string]string {
	if port <= 0 {
		port = 1194
	}
	p := strings.ToLower(strings.TrimSpace(proto))
	if p != "tcp" {
		p = "udp"
	}
	if strings.TrimSpace(dns1) == "" {
		dns1 = "1.1.1.1"
	}
	if strings.TrimSpace(clientName) == "" {
		clientName = "client"
	}
	return map[string]string{
		"VPN_SERVER_URL":  sanitizeEnvValue(serverHost),
		"VPN_PORT":        fmt.Sprintf("%d", port),
		"VPN_PROTOCOL":    p,
		"VPN_DNS_SRV1":    sanitizeEnvValue(dns1),
		"VPN_CLIENT_NAME": sanitizeEnvValue(clientName),
	}
}

func renderOpenVPNEnvText(env map[string]string) string {
	keys := []string{"VPN_SERVER_URL", "VPN_PORT", "VPN_PROTOCOL", "VPN_DNS_SRV1", "VPN_CLIENT_NAME"}
	var b strings.Builder
	for _, k := range keys {
		b.WriteString(fmt.Sprintf("%s=%s\n", k, env[k]))
	}
	return b.String()
}

type mihomoAdapter struct{}

func (mihomoAdapter) ID() string { return "mihomo" }

func (mihomoAdapter) Spec() model.ProxyKernelSpec {
	return model.ProxyKernelSpec{
		ID:            "mihomo",
		Name:          "Mihomo (Clash.Meta Core · Proxy Full)",
		DefaultTag:    "latest",
		AvailableTags: []string{"latest", "Alpha"},
		Summary:       "Rule-based Clash.Meta multi-protocol routing core unlocked via Proxy Full Edition.",
		Edition:       config.EditionFull,
		Primary:       false,
		Protocols: []model.ProxyProtocolSpec{
			{
				ID:               "mihomo-mixed",
				Name:             "Mihomo Mixed Proxy & Router",
				Protocol:         "mixed",
				Transport:        "tcp+udp",
				DefaultPort:      7890,
				Security:         "none",
				Summary:          "Runs Mihomo mixed-port listener with loopback-scoped external controller and rule engine.",
				SupportsPassword: true,
				Fields: []model.ProxyFieldSpec{
					{Key: "socks_port", Label: "Dedicated SOCKS5 Port (0 = disabled)", Type: "number", Group: "transport", Tier: "advanced", Default: "0", Min: 0, Max: 65535},
					{Key: "controller_port", Label: "Controller Port (127.0.0.1)", Type: "number", Group: "tuning", Tier: "basic", Default: "9090", Min: 1, Max: 65535},
					{Key: "custom_password", Label: "Controller API Secret (blank = auto)", Type: "secret", Group: "auth", Tier: "basic", Placeholder: "Auto-generated if blank"},
					{Key: "routing_mode", Label: "Routing Mode", Type: "select", Group: "routing", Tier: "basic", Default: "rule", Options: optsFromStrings("rule", "global", "direct")},
					{Key: "log_level", Label: "Log Level", Type: "select", Group: "tuning", Tier: "advanced", Default: "info", Options: optsFromStrings("debug", "info", "warning", "error", "silent")},
					{Key: "allow_lan", Label: "Allow LAN Connections", Type: "bool", Group: "routing", Tier: "advanced", Default: "false"},
				},
			},
		},
	}
}

func (mihomoAdapter) Validate(req model.ProxyBuildRequest, _ model.ProxyProtocolSpec) error {
	p := req.Port
	if p < 0 || p > 65535 {
		return fmt.Errorf("invalid port %d", p)
	}
	return nil
}

func (mihomoAdapter) Preview(_ *Engine, req model.ProxyBuildRequest, _ model.ProxyProtocolSpec) (model.ProxyPreviewResult, error) {
	port := req.Port
	if port <= 0 {
		port = 7890
	}
	secret := paramStr(req, "custom_password", req.CustomPassword)
	if secret == "" {
		secret = "auto-secret"
	}
	yml := renderMihomoYAML(
		port,
		paramInt(req, "socks_port", 0),
		paramInt(req, "controller_port", 9090),
		paramBool(req, "allow_lan", false),
		paramStr(req, "routing_mode", "rule"),
		paramStr(req, "log_level", "info"),
		secret,
	)
	return model.ProxyPreviewResult{
		Kernel:        "mihomo",
		ProtocolID:    "mihomo-mixed",
		ConfigFile:    "config.yaml",
		ConfigFormat:  "yaml",
		ConfigContent: yml,
		Notes:         []string{"Controller binds to 127.0.0.1 inside container namespace by default."},
	}, nil
}

func (mihomoAdapter) Build(ctx context.Context, e *Engine, req model.ProxyBuildRequest, _ model.ProxyProtocolSpec, autoStart bool, res DeployResult) (DeployResult, error) {
	port := req.Port
	if port <= 0 {
		port = 7890
	}
	secret := paramStr(req, "custom_password", req.CustomPassword)
	if secret == "" {
		secret = config.RandomHex(12)
	}
	yml := renderMihomoYAML(
		port,
		paramInt(req, "socks_port", 0),
		paramInt(req, "controller_port", 9090),
		paramBool(req, "allow_lan", false),
		paramStr(req, "routing_mode", "rule"),
		paramStr(req, "log_level", "info"),
		secret,
	)
	inst, err := e.orch.CreateInstance(docker.CreateInstanceRequest{
		Name:         pickInstanceName(req.NodeName, "mihomo"),
		ModuleID:     "mihomo",
		PinnedTag:    strings.TrimSpace(req.PinnedTag),
		ServerID:     req.ServerID,
		InternalPort: port,
		Ports:        []model.PortMapping{{HostPort: port, ContainerPort: port, Protocol: "tcp+udp"}},
		Files:        map[string]string{"config.yaml": yml},
	})
	if err != nil {
		return res, err
	}
	res.Instances = append(res.Instances, inst)
	res.Stages = append(res.Stages, StageReport{Stage: "scaffold", Status: "done", Message: fmt.Sprintf("Built Mihomo instance %s on %d/tcp+udp", inst.ID, port)})
	e.maybeStart(ctx, autoStart, inst.ID, &res)
	e.refreshResultInstances(&res)
	return res, nil
}

type openVPNAdapter struct{}

func (openVPNAdapter) ID() string { return "openvpn" }

func (openVPNAdapter) Spec() model.ProxyKernelSpec {
	return model.ProxyKernelSpec{
		ID:            "openvpn",
		Name:          "OpenVPN (Legacy L3 VPN Core · Proxy Full)",
		DefaultTag:    "latest",
		AvailableTags: []string{"latest"},
		Summary:       "Legacy OpenVPN server container with automatic .ovpn client profile generation.",
		Edition:       config.EditionFull,
		Primary:       false,
		Protocols: []model.ProxyProtocolSpec{
			{
				ID:          "openvpn",
				Name:        "OpenVPN (UDP / TCP Tunnel)",
				Protocol:    "openvpn",
				Transport:   "udp",
				DefaultPort: 1194,
				Security:    "tls",
				Summary:     "Provisions OpenVPN server environment and generates client .ovpn profile.",
				Fields: []model.ProxyFieldSpec{
					{Key: "transport", Label: "Tunnel Protocol", Type: "select", Group: "transport", Tier: "basic", Default: "udp", Options: optsFromStrings("udp", "tcp")},
					{Key: "client_name", Label: "Initial Client Profile Name", Type: "text", Group: "auth", Tier: "basic", Default: "client", Placeholder: "client"},
					{Key: "dns_primary", Label: "Pushed Primary DNS", Type: "text", Group: "routing", Tier: "advanced", Default: "1.1.1.1", Placeholder: "1.1.1.1"},
				},
			},
		},
	}
}

func (openVPNAdapter) Validate(req model.ProxyBuildRequest, _ model.ProxyProtocolSpec) error {
	if req.Port < 0 || req.Port > 65535 {
		return fmt.Errorf("invalid port %d", req.Port)
	}
	return nil
}

func (openVPNAdapter) Preview(_ *Engine, req model.ProxyBuildRequest, _ model.ProxyProtocolSpec) (model.ProxyPreviewResult, error) {
	host := strings.TrimSpace(req.Domain)
	if host == "" {
		host = "198.51.100.10"
	}
	port := req.Port
	if port <= 0 {
		port = 1194
	}
	env := buildOpenVPNEnv(host, port, paramStr(req, "transport", "udp"), paramStr(req, "dns_primary", "1.1.1.1"), paramStr(req, "client_name", "client"))
	return model.ProxyPreviewResult{
		Kernel:        "openvpn",
		ProtocolID:    "openvpn",
		ConfigFile:    ".env",
		ConfigFormat:  "env",
		ConfigContent: renderOpenVPNEnvText(env),
		Notes:         []string{"Client .ovpn profile is generated inside the container volume on first start."},
	}, nil
}

func (openVPNAdapter) Build(ctx context.Context, e *Engine, req model.ProxyBuildRequest, _ model.ProxyProtocolSpec, autoStart bool, res DeployResult) (DeployResult, error) {
	serverHost, autoDetected := e.resolveServerHost(ctx, req.Domain)
	if autoDetected {
		res.Stages = append(res.Stages, StageReport{Stage: "detect-ip", Status: "done", Message: "Auto-detected public VPS IP: " + serverHost})
	}
	port := req.Port
	if port <= 0 {
		port = 1194
	}
	proto := strings.ToLower(paramStr(req, "transport", "udp"))
	if proto != "tcp" {
		proto = "udp"
	}
	env := buildOpenVPNEnv(serverHost, port, proto, paramStr(req, "dns_primary", "1.1.1.1"), paramStr(req, "client_name", "client"))
	inst, err := e.orch.CreateInstance(docker.CreateInstanceRequest{
		Name:         pickInstanceName(req.NodeName, "ovpn"),
		ModuleID:     "openvpn",
		PinnedTag:    strings.TrimSpace(req.PinnedTag),
		ServerID:     req.ServerID,
		InternalPort: port,
		Ports:        []model.PortMapping{{HostPort: port, ContainerPort: 1194, Protocol: proto}},
		Env:          env,
		Files:        map[string]string{".env": renderOpenVPNEnvText(env)},
	})
	if err != nil {
		return res, err
	}
	res.Instances = append(res.Instances, inst)
	res.Stages = append(res.Stages, StageReport{Stage: "scaffold", Status: "done", Message: fmt.Sprintf("Built OpenVPN instance %s on %d/%s", inst.ID, port, proto)})
	e.maybeStart(ctx, autoStart, inst.ID, &res)
	e.refreshResultInstances(&res)
	return res, nil
}

type xrayPrePQCAdapter struct{}

func (xrayPrePQCAdapter) ID() string { return "xray-prepqc" }

func (xrayPrePQCAdapter) Spec() model.ProxyKernelSpec {
	sp := (xrayAdapter{}).Spec()
	sp.ID = "xray-prepqc"
	sp.Name = "Xray-core 26.3.27 (Pre-PQC Legacy Track · Proxy Full)"
	sp.DefaultTag = "26.3.27"
	sp.AvailableTags = []string{"26.3.27", "25.12.8"}
	sp.Summary = "Pinned Xray 26.3.27 core without post-quantum ML-KEM768 for legacy client compatibility."
	sp.Edition = config.EditionFull
	sp.Primary = false
	return sp
}

func (xrayPrePQCAdapter) Validate(req model.ProxyBuildRequest, proto model.ProxyProtocolSpec) error {
	return (xrayAdapter{}).Validate(req, proto)
}

func (xrayPrePQCAdapter) Preview(e *Engine, req model.ProxyBuildRequest, proto model.ProxyProtocolSpec) (model.ProxyPreviewResult, error) {
	prev, err := e.previewXrayConfig(req, proto)
	if err != nil {
		return prev, err
	}
	prev.Kernel = "xray-prepqc"
	prev.Notes = append(prev.Notes, "Pre-PQC Xray 1.8.x target: disable ML-KEM768 flags on legacy clients.")
	return prev, nil
}

func (xrayPrePQCAdapter) Build(ctx context.Context, e *Engine, req model.ProxyBuildRequest, proto model.ProxyProtocolSpec, autoStart bool, res DeployResult) (DeployResult, error) {
	reqCopy := req
	if strings.TrimSpace(reqCopy.PinnedTag) == "" {
		reqCopy.PinnedTag = "26.3.27"
	}
	out, err := (xrayAdapter{}).Build(ctx, e, reqCopy, proto, false, res)
	if err != nil {
		return out, err
	}
	for i := range out.Instances {
		out.Instances[i].ModuleID = "xray-prepqc"
		out.Instances[i].LegacyMode = true
		out.Instances[i].PinnedTag = reqCopy.PinnedTag
		_ = e.store.UpsertInstance(out.Instances[i])
		e.maybeStart(ctx, autoStart, out.Instances[i].ID, &out)
	}
	e.refreshResultInstances(&out)
	return out, nil
}

func renderLegacyV2RayJSON(kernelID, protoID, host string, port int, uuid, path, method, password string, alterID int) (string, model.ProxyNode, []string) {
	if port <= 0 {
		port = 10086
	}
	if uuid == "" {
		uuid = "00000000-0000-4000-8000-000000000000"
	}
	if path == "" {
		path = "/ray"
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	warnings := []string{fmt.Sprintf("%s is a legacy kernel kept strictly for migration compatibility.", kernelID)}
	var inbound map[string]any
	var node model.ProxyNode
	switch protoID {
	case "vless-xtls":
		warnings = append(warnings, "Legacy xtls-rprx-direct is deprecated in modern Xray; prefer Xray VLESS+Vision+REALITY.")
		inbound = map[string]any{
			"tag": "legacy-vless-xtls", "port": port, "protocol": "vless",
			"settings": map[string]any{
				"clients":    []map[string]any{{"id": uuid, "flow": "xtls-rprx-direct"}},
				"decryption": "none",
			},
			"streamSettings": map[string]any{"network": "tcp", "security": "xtls"},
		}
		node = model.ProxyNode{Tag: "LEGACY-VLESS-XTLS", Protocol: "vless", Address: host, Port: port, UUID: uuid, Flow: "xtls-rprx-direct", Network: "tcp", Security: "tls"}
	case "shadowsocks-legacy":
		if method == "" {
			method = "aes-256-gcm"
		}
		if password == "" {
			password = "auto-secret"
		}
		inbound = map[string]any{
			"tag": "legacy-ss", "port": port, "protocol": "shadowsocks",
			"settings": map[string]any{"method": method, "password": password, "network": "tcp,udp"},
		}
		node = model.ProxyNode{Tag: "LEGACY-SS", Protocol: "shadowsocks", Address: host, Port: port, Method: method, Password: password}
	default:
		client := map[string]any{"id": uuid}
		if kernelID == "v2ray-v4" {
			client["alterId"] = alterID
			warnings = append(warnings, "VMess alterId > 0 is deprecated; migrate to AEAD (alterId: 0) or VLESS.")
		}
		inbound = map[string]any{
			"tag": "legacy-vmess-ws", "port": port, "protocol": "vmess",
			"settings":       map[string]any{"clients": []map[string]any{client}},
			"streamSettings": map[string]any{"network": "ws", "wsSettings": map[string]any{"path": path}},
		}
		node = model.ProxyNode{Tag: strings.ToUpper(kernelID) + "-VMESS", Protocol: "vmess", Address: host, Port: port, UUID: uuid, Network: "ws", Path: path}
	}
	cfg := map[string]any{
		"log":       map[string]any{"loglevel": "warning"},
		"inbounds":  []map[string]any{inbound},
		"outbounds": []map[string]any{{"protocol": "freedom", "tag": "direct"}},
	}
	return formatPreviewJSON(cfg), node, warnings
}

func buildLegacyV2RayInstance(ctx context.Context, e *Engine, kernelID string, proto model.ProxyProtocolSpec, req model.ProxyBuildRequest, autoStart bool, res DeployResult) (DeployResult, error) {
	serverHost, autoDetected := e.resolveServerHost(ctx, req.Domain)
	if autoDetected {
		res.Stages = append(res.Stages, StageReport{Stage: "detect-ip", Status: "done", Message: "Auto-detected public VPS IP: " + serverHost})
	}
	port := req.Port
	if port <= 0 {
		port = proto.DefaultPort
	}
	uuid, err := resolveUUID(paramStr(req, "custom_uuid", req.CustomUUID))
	if err != nil {
		return res, err
	}
	pass := paramStr(req, "custom_password", req.CustomPassword)
	if pass == "" {
		pass = config.RandomHex(12)
	}
	cfgText, node, _ := renderLegacyV2RayJSON(
		kernelID, proto.ID, serverHost, port, uuid,
		paramStr(req, "path", "/ray"),
		paramStr(req, "method", "aes-256-gcm"),
		pass,
		paramInt(req, "alter_id", 0),
	)
	pmProto := "tcp"
	if strings.EqualFold(proto.Transport, "tcp+udp") || strings.EqualFold(proto.Transport, "udp") {
		pmProto = strings.ToLower(proto.Transport)
	}
	inst, err := e.orch.CreateInstance(docker.CreateInstanceRequest{
		Name:         pickInstanceName(req.NodeName, kernelID),
		ModuleID:     kernelID,
		PinnedTag:    strings.TrimSpace(req.PinnedTag),
		ServerID:     req.ServerID,
		InternalPort: port,
		Ports:        []model.PortMapping{{HostPort: port, ContainerPort: port, Protocol: pmProto}},
		Files:        map[string]string{"config.json": cfgText},
	})
	if err != nil {
		return res, err
	}
	inst.LegacyMode = true
	_ = e.store.UpsertInstance(inst)
	node.ID = "node-" + config.RandomHex(4)
	node.InstanceID = inst.ID
	node.Tag = nodeTag(req.NodeName, node.Tag+"-"+inst.ID)
	_ = e.store.UpsertNode(node)
	res.Instances = append(res.Instances, inst)
	res.Nodes = append(res.Nodes, node)
	res.Stages = append(res.Stages, StageReport{Stage: "scaffold", Status: "done", Message: fmt.Sprintf("Built legacy %s instance %s on %d", kernelID, inst.ID, port)})
	e.maybeStart(ctx, autoStart, inst.ID, &res)
	e.refreshResultInstances(&res)
	return res, nil
}

type xray1xAdapter struct{}

func (xray1xAdapter) ID() string { return "xray-1x" }

func (xray1xAdapter) Spec() model.ProxyKernelSpec {
	return model.ProxyKernelSpec{
		ID:            "xray-1x",
		Name:          "Xray-core 1.x (Legacy XTLS · Proxy Full)",
		DefaultTag:    "1.8.24",
		AvailableTags: []string{"1.8.24", "1.8.4", "1.7.5", "1.6.1"},
		Summary:       "Legacy Xray 1.x core retained for xtls-rprx-direct compatibility.",
		Edition:       config.EditionFull,
		Primary:       false,
		Protocols: []model.ProxyProtocolSpec{
			{
				ID: "vless-xtls", Name: "VLESS + XTLS Direct (Legacy)", Protocol: "vless", Transport: "tcp", DefaultPort: 443, Security: "tls",
				Summary: "Deprecated legacy xtls-rprx-direct inbound.", SupportsUUID: true,
				Fields: []model.ProxyFieldSpec{
					{Key: "custom_uuid", Label: "Custom UUID (blank = auto)", Type: "secret", Group: "auth", Tier: "basic", Placeholder: "xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"},
					{Key: "sni", Label: "TLS SNI Domain", Type: "text", Group: "security", Tier: "basic", Placeholder: "edge.example.com"},
				},
			},
			{
				ID: "vmess-ws", Name: "VMess + WebSocket (Legacy)", Protocol: "vmess", Transport: "ws", DefaultPort: 10086, Security: "none",
				Summary: "Legacy VMess WebSocket inbound.", SupportsUUID: true, SupportsPath: true,
				Fields: []model.ProxyFieldSpec{
					{Key: "custom_uuid", Label: "Custom UUID (blank = auto)", Type: "secret", Group: "auth", Tier: "basic", Placeholder: "xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"},
					{Key: "path", Label: "WebSocket Path", Type: "text", Group: "transport", Tier: "basic", Default: "/ray"},
				},
			},
		},
	}
}

func (xray1xAdapter) Validate(req model.ProxyBuildRequest, _ model.ProxyProtocolSpec) error {
	if req.Port < 0 || req.Port > 65535 {
		return fmt.Errorf("invalid port %d", req.Port)
	}
	if u := paramStr(req, "custom_uuid", req.CustomUUID); u != "" && !config.IsValidUUID(u) {
		return fmt.Errorf("invalid custom_uuid %q", u)
	}
	return nil
}

func (xray1xAdapter) Preview(_ *Engine, req model.ProxyBuildRequest, proto model.ProxyProtocolSpec) (model.ProxyPreviewResult, error) {
	host := strings.TrimSpace(req.Domain)
	if host == "" {
		host = "198.51.100.10"
	}
	cfg, node, warns := renderLegacyV2RayJSON("xray-1x", proto.ID, host, req.Port, paramStr(req, "custom_uuid", req.CustomUUID), paramStr(req, "path", "/ray"), "", "", 0)
	if net.ParseIP(host) == nil && proto.ID == "vless-xtls" {
		node.SNI = host
	}
	return model.ProxyPreviewResult{Kernel: "xray-1x", ProtocolID: proto.ID, ConfigFile: "config.json", ConfigFormat: "json", ConfigContent: cfg, ShareURI: safePreviewShareURI(node), Warnings: warns}, nil
}

func (xray1xAdapter) Build(ctx context.Context, e *Engine, req model.ProxyBuildRequest, proto model.ProxyProtocolSpec, autoStart bool, res DeployResult) (DeployResult, error) {
	return buildLegacyV2RayInstance(ctx, e, "xray-1x", proto, req, autoStart, res)
}

type v2rayV4Adapter struct{}

func (v2rayV4Adapter) ID() string { return "v2ray-v4" }

func (v2rayV4Adapter) Spec() model.ProxyKernelSpec {
	return model.ProxyKernelSpec{
		ID:            "v2ray-v4",
		Name:          "V2Ray Core v4 (Legacy · Proxy Full)",
		DefaultTag:    "v4.45.0",
		AvailableTags: []string{"v4.45.0", "v4.34.0"},
		Summary:       "Legacy V2Ray v4 core retained for alterId and migration workflows.",
		Edition:       config.EditionFull,
		Primary:       false,
		Protocols: []model.ProxyProtocolSpec{
			{
				ID: "vmess-ws", Name: "VMess + WebSocket (v4)", Protocol: "vmess", Transport: "ws", DefaultPort: 10086, Security: "none",
				Summary: "Legacy VMess v4 inbound with optional alterId.", SupportsUUID: true, SupportsPath: true,
				Fields: []model.ProxyFieldSpec{
					{Key: "custom_uuid", Label: "Custom UUID (blank = auto)", Type: "secret", Group: "auth", Tier: "basic", Placeholder: "xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"},
					{Key: "path", Label: "WebSocket Path", Type: "text", Group: "transport", Tier: "basic", Default: "/ray"},
					{Key: "alter_id", Label: "Legacy alterId (0 recommended)", Type: "number", Group: "auth", Tier: "advanced", Default: "0", Min: 0, Max: 64},
				},
			},
			{
				ID: "shadowsocks-legacy", Name: "Shadowsocks AEAD (v4)", Protocol: "shadowsocks", Transport: "tcp+udp", DefaultPort: 8388, Security: "none",
				Summary: "Legacy Shadowsocks inbound.", SupportsPassword: true, SupportsMethod: true,
				Fields: []model.ProxyFieldSpec{
					{Key: "method", Label: "Cipher Method", Type: "select", Group: "auth", Tier: "basic", Default: "aes-256-gcm", Options: ssMethodOptions(true)},
					{Key: "custom_password", Label: "Password (blank = auto)", Type: "secret", Group: "auth", Tier: "basic"},
				},
			},
		},
	}
}

func (v2rayV4Adapter) Validate(req model.ProxyBuildRequest, _ model.ProxyProtocolSpec) error {
	if req.Port < 0 || req.Port > 65535 {
		return fmt.Errorf("invalid port %d", req.Port)
	}
	if u := paramStr(req, "custom_uuid", req.CustomUUID); u != "" && !config.IsValidUUID(u) {
		return fmt.Errorf("invalid custom_uuid %q", u)
	}
	return nil
}

func (v2rayV4Adapter) Preview(_ *Engine, req model.ProxyBuildRequest, proto model.ProxyProtocolSpec) (model.ProxyPreviewResult, error) {
	host := strings.TrimSpace(req.Domain)
	if host == "" {
		host = "198.51.100.10"
	}
	cfg, node, warns := renderLegacyV2RayJSON("v2ray-v4", proto.ID, host, req.Port, paramStr(req, "custom_uuid", req.CustomUUID), paramStr(req, "path", "/ray"), paramStr(req, "method", "aes-256-gcm"), paramStr(req, "custom_password", req.CustomPassword), paramInt(req, "alter_id", 0))
	return model.ProxyPreviewResult{Kernel: "v2ray-v4", ProtocolID: proto.ID, ConfigFile: "config.json", ConfigFormat: "json", ConfigContent: cfg, ShareURI: safePreviewShareURI(node), Warnings: warns}, nil
}

func (v2rayV4Adapter) Build(ctx context.Context, e *Engine, req model.ProxyBuildRequest, proto model.ProxyProtocolSpec, autoStart bool, res DeployResult) (DeployResult, error) {
	return buildLegacyV2RayInstance(ctx, e, "v2ray-v4", proto, req, autoStart, res)
}

type v2rayV5Adapter struct{}

func (v2rayV5Adapter) ID() string { return "v2ray-v5" }

func (v2rayV5Adapter) Spec() model.ProxyKernelSpec {
	return model.ProxyKernelSpec{
		ID:            "v2ray-v5",
		Name:          "V2Ray Core v5 (Legacy · Proxy Full)",
		DefaultTag:    "latest",
		AvailableTags: []string{"latest", "v5.16.1"},
		Summary:       "V2Ray v5 compatibility core unlocked via Proxy Full Edition.",
		Edition:       config.EditionFull,
		Primary:       false,
		Protocols: []model.ProxyProtocolSpec{
			{
				ID: "vmess-ws", Name: "VMess + WebSocket (v5)", Protocol: "vmess", Transport: "ws", DefaultPort: 10086, Security: "none",
				Summary: "Standard VMess WebSocket inbound for V2Ray v5.", SupportsUUID: true, SupportsPath: true,
				Fields: []model.ProxyFieldSpec{
					{Key: "custom_uuid", Label: "Custom UUID (blank = auto)", Type: "secret", Group: "auth", Tier: "basic", Placeholder: "xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"},
					{Key: "path", Label: "WebSocket Path", Type: "text", Group: "transport", Tier: "basic", Default: "/ray"},
				},
			},
			{
				ID: "shadowsocks-legacy", Name: "Shadowsocks AEAD (v5)", Protocol: "shadowsocks", Transport: "tcp+udp", DefaultPort: 8388, Security: "none",
				Summary: "Shadowsocks inbound for V2Ray v5.", SupportsPassword: true, SupportsMethod: true,
				Fields: []model.ProxyFieldSpec{
					{Key: "method", Label: "Cipher Method", Type: "select", Group: "auth", Tier: "basic", Default: "aes-256-gcm", Options: ssMethodOptions(true)},
					{Key: "custom_password", Label: "Password (blank = auto)", Type: "secret", Group: "auth", Tier: "basic"},
				},
			},
		},
	}
}

func (v2rayV5Adapter) Validate(req model.ProxyBuildRequest, _ model.ProxyProtocolSpec) error {
	if req.Port < 0 || req.Port > 65535 {
		return fmt.Errorf("invalid port %d", req.Port)
	}
	if u := paramStr(req, "custom_uuid", req.CustomUUID); u != "" && !config.IsValidUUID(u) {
		return fmt.Errorf("invalid custom_uuid %q", u)
	}
	return nil
}

func (v2rayV5Adapter) Preview(_ *Engine, req model.ProxyBuildRequest, proto model.ProxyProtocolSpec) (model.ProxyPreviewResult, error) {
	host := strings.TrimSpace(req.Domain)
	if host == "" {
		host = "198.51.100.10"
	}
	cfg, node, warns := renderLegacyV2RayJSON("v2ray-v5", proto.ID, host, req.Port, paramStr(req, "custom_uuid", req.CustomUUID), paramStr(req, "path", "/ray"), paramStr(req, "method", "aes-256-gcm"), paramStr(req, "custom_password", req.CustomPassword), 0)
	return model.ProxyPreviewResult{Kernel: "v2ray-v5", ProtocolID: proto.ID, ConfigFile: "config.json", ConfigFormat: "json", ConfigContent: cfg, ShareURI: safePreviewShareURI(node), Warnings: warns}, nil
}

func (v2rayV5Adapter) Build(ctx context.Context, e *Engine, req model.ProxyBuildRequest, proto model.ProxyProtocolSpec, autoStart bool, res DeployResult) (DeployResult, error) {
	return buildLegacyV2RayInstance(ctx, e, "v2ray-v5", proto, req, autoStart, res)
}
