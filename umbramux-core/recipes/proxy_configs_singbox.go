package recipes

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strings"

	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/docker"
	"github.com/umbramux/umbramux/umbramux-core/model"
)

func (e *Engine) buildSingBoxVlessReality(ctx context.Context, req model.ProxyBuildRequest, autoStart bool, res DeployResult) (DeployResult, error) {
	sni := paramStr(req, "sni", req.SNI)
	if sni == "" {
		sni = strings.TrimSpace(req.CamouflageSite)
	}
	if sni == "" {
		sni = "www.microsoft.com"
	}
	port := req.Port
	if port <= 0 {
		port = 443
	}
	network := strings.ToLower(paramStr(req, "network", req.Network))
	if network != "ws" && network != "grpc" && network != "httpupgrade" {
		network = "tcp"
	}
	fp := paramStr(req, "fingerprint", req.Fingerprint)
	if fp == "" {
		fp = "chrome"
	}
	serverHost, autoDetected := e.resolveServerHost(ctx, req.Domain)
	if autoDetected {
		res.Stages = append(res.Stages, StageReport{Stage: "detect-ip", Status: "done", Message: "Auto-detected public VPS IP: " + serverHost})
	}
	privKey, pubKey, err := GenerateX25519KeyPair()
	if err != nil {
		return res, err
	}
	uuid, err := resolveUUID(paramStr(req, "custom_uuid", req.CustomUUID))
	if err != nil {
		return res, err
	}
	shortIDs := paramCSV(req, "short_id", []string{config.RandomHex(4)})
	destHost, destPort := singBoxSplitHostPort(paramStr(req, "reality_dest", ""), sni)

	const internalPort = 8443
	flow := ""
	userObj := map[string]any{"uuid": uuid}
	if network == "tcp" {
		fVal := strings.ToLower(paramStr(req, "flow", "xtls-rprx-vision"))
		if fVal != "none" {
			flow = "xtls-rprx-vision"
			userObj["flow"] = flow
		}
	}
	inbound := map[string]any{
		"type":        "vless",
		"tag":         "vless-reality-in",
		"listen":      "::",
		"listen_port": internalPort,
		"users":       []map[string]any{userObj},
		"tls": map[string]any{
			"enabled":     true,
			"server_name": sni,
			"reality": map[string]any{
				"enabled": true,
				"handshake": map[string]any{
					"server":      destHost,
					"server_port": destPort,
				},
				"private_key": privKey,
				"short_id":    shortIDs,
			},
		},
	}
	pathVal := ""
	svcName := ""
	hostVal := paramStr(req, "host", "")
	if network != "tcp" {
		pathVal = paramStr(req, "path", req.Path)
		if pathVal == "" {
			if network == "grpc" {
				pathVal = "sb-grpc-" + config.RandomHex(3)
			} else {
				pathVal = "/sb-" + config.RandomHex(3)
			}
		}
		if network == "grpc" {
			svcName = strings.TrimPrefix(pathVal, "/")
		} else if !strings.HasPrefix(pathVal, "/") {
			pathVal = "/" + pathVal
		}
		singBoxAttachTransport(inbound, network, pathVal, hostVal)
	}
	singBoxApplyInboundOptions(inbound, req)

	sbCfg := map[string]any{
		"log":       map[string]any{"level": "warn", "timestamp": true},
		"inbounds":  []map[string]any{inbound},
		"outbounds": singBoxOutbounds(req.PinnedTag),
	}
	if blockCNEnabled(req.BlockCN) && paramBool(req, "block_cn", true) {
		sbCfg["route"] = singBoxBlockPrivateRoute(req.PinnedTag)
	}
	rawCfg, _ := json.MarshalIndent(sbCfg, "", "  ")

	sharedPort := e.isTCPPortSharedOrBusy(port)
	ports := []model.PortMapping{{HostPort: port, ContainerPort: internalPort, Protocol: "tcp"}}
	if sharedPort {
		ports = []model.PortMapping{}
	}
	instName := pickInstanceName(req.NodeName, "sb-vless")
	inst, err := e.orch.CreateInstance(docker.CreateInstanceRequest{
		Name:         instName,
		ModuleID:     "sing-box",
		PinnedTag:    strings.TrimSpace(req.PinnedTag),
		ServerID:     req.ServerID,
		InternalPort: internalPort,
		Ports:        ports,
		Files:        map[string]string{"config.json": string(rawCfg) + "\n"},
	})
	if err != nil {
		return res, err
	}
	res.Instances = append(res.Instances, inst)
	node := model.ProxyNode{
		ID:          "node-" + config.RandomHex(4),
		InstanceID:  inst.ID,
		Tag:         nodeTag(req.NodeName, "SB-REALITY-"+inst.ID),
		Protocol:    "vless",
		Address:     serverHost,
		Port:        port,
		UUID:        uuid,
		Flow:        flow,
		Network:     network,
		Security:    "reality",
		SNI:         sni,
		Host:        hostVal,
		Path:        pathVal,
		ServiceName: svcName,
		PublicKey:   pubKey,
		ShortID:     shortIDs[0],
		Fingerprint: fp,
	}
	_ = e.store.UpsertNode(node)
	res.Nodes = append(res.Nodes, node)
	res.Stages = append(res.Stages, StageReport{Stage: "scaffold", Status: "done", Message: fmt.Sprintf("Built Sing-box VLESS+REALITY (%s) via %s on TCP %d (SNI=%s)", inst.ID, network, port, sni)})
	e.maybeStart(ctx, autoStart, inst.ID, &res)
	if err := e.bindSharedTCPPort(ctx, sharedPort, port, sni, "", inst, autoStart, &res); err != nil {
		return res, err
	}
	e.refreshResultInstances(&res)
	return res, nil
}

func (e *Engine) buildSingBoxVlessTLS(ctx context.Context, req model.ProxyBuildRequest, autoStart bool, res DeployResult) (DeployResult, error) {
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
	network := strings.ToLower(paramStr(req, "network", req.Network))
	if network != "ws" && network != "grpc" && network != "httpupgrade" {
		network = "tcp"
	}
	uuid, err := resolveUUID(paramStr(req, "custom_uuid", req.CustomUUID))
	if err != nil {
		return res, err
	}
	certDirName, certHost, insecure, certMsg, err := e.resolveHY2Cert(paramStr(req, "shared_cert_host", req.SharedCertHost), sni, serverHost)
	if err != nil {
		return res, err
	}
	res.Stages = append(res.Stages, StageReport{Stage: "tls-cert", Status: "done", Message: certMsg})

	const internalPort = 8443
	alpn := paramCSV(req, "alpn", []string{"h2", "http/1.1"})
	flow := ""
	userObj := map[string]any{"uuid": uuid}
	if network == "tcp" {
		flow = "xtls-rprx-vision"
		userObj["flow"] = flow
	}
	inbound := map[string]any{
		"type":        "vless",
		"tag":         "vless-tls-in",
		"listen":      "::",
		"listen_port": internalPort,
		"users":       []map[string]any{userObj},
		"tls": map[string]any{
			"enabled":          true,
			"alpn":             alpn,
			"certificate_path": fmt.Sprintf("/etc/umbramux/certs/%s/fullchain.pem", certDirName),
			"key_path":         fmt.Sprintf("/etc/umbramux/certs/%s/privkey.pem", certDirName),
		},
	}
	pathVal := ""
	svcName := ""
	hostVal := paramStr(req, "host", sni)
	if network != "tcp" {
		pathVal = paramStr(req, "path", req.Path)
		if pathVal == "" {
			if network == "grpc" {
				pathVal = "sb-vless-" + config.RandomHex(3)
			} else {
				pathVal = "/vless-" + config.RandomHex(3)
			}
		}
		if network == "grpc" {
			svcName = strings.TrimPrefix(pathVal, "/")
		} else if !strings.HasPrefix(pathVal, "/") {
			pathVal = "/" + pathVal
		}
		singBoxAttachTransport(inbound, network, pathVal, hostVal)
	}
	singBoxApplyInboundOptions(inbound, req)

	sbCfg := map[string]any{
		"log":       map[string]any{"level": "warn", "timestamp": true},
		"inbounds":  []map[string]any{inbound},
		"outbounds": singBoxOutbounds(req.PinnedTag),
	}
	if blockCNEnabled(req.BlockCN) && paramBool(req, "block_cn", true) {
		sbCfg["route"] = singBoxBlockPrivateRoute(req.PinnedTag)
	}
	rawCfg, _ := json.MarshalIndent(sbCfg, "", "  ")

	sharedPort := e.isTCPPortSharedOrBusy(port)
	ports := []model.PortMapping{{HostPort: port, ContainerPort: internalPort, Protocol: "tcp"}}
	if sharedPort {
		ports = []model.PortMapping{}
	}
	instName := pickInstanceName(req.NodeName, "sb-vless-tls")
	inst, err := e.orch.CreateInstance(docker.CreateInstanceRequest{
		Name:          instName,
		ModuleID:      "sing-box",
		PinnedTag:     strings.TrimSpace(req.PinnedTag),
		ServerID:      req.ServerID,
		InternalPort:  internalPort,
		TLSCertDomain: certHost,
		Ports:         ports,
		Files:         map[string]string{"config.json": string(rawCfg) + "\n"},
	})
	if err != nil {
		return res, err
	}
	res.Instances = append(res.Instances, inst)
	extra := map[string]string{}
	if insecure {
		extra["insecure"] = "1"
	}
	node := model.ProxyNode{
		ID:          "node-" + config.RandomHex(4),
		InstanceID:  inst.ID,
		Tag:         nodeTag(req.NodeName, "SB-VLESS-TLS-"+inst.ID),
		Protocol:    "vless",
		Address:     serverHost,
		Port:        port,
		UUID:        uuid,
		Flow:        flow,
		Network:     network,
		Security:    "tls",
		SNI:         sni,
		Host:        hostVal,
		Path:        pathVal,
		ServiceName: svcName,
		ALPN:        alpn,
		Extra:       extra,
	}
	_ = e.store.UpsertNode(node)
	res.Nodes = append(res.Nodes, node)
	res.Stages = append(res.Stages, StageReport{Stage: "scaffold", Status: "done", Message: fmt.Sprintf("Built Sing-box VLESS+TLS (%s) via %s on TCP %d (SNI=%s)", inst.ID, network, port, sni)})
	e.maybeStart(ctx, autoStart, inst.ID, &res)
	if err := e.bindSharedTCPPort(ctx, sharedPort, port, sni, certHost, inst, autoStart, &res); err != nil {
		return res, err
	}
	e.refreshResultInstances(&res)
	return res, nil
}

func (e *Engine) buildSingBoxVMessTLS(ctx context.Context, req model.ProxyBuildRequest, autoStart bool, res DeployResult) (DeployResult, error) {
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
	network := strings.ToLower(paramStr(req, "network", req.Network))
	if network != "tcp" && network != "grpc" && network != "httpupgrade" {
		network = "ws"
	}
	uuid, err := resolveUUID(paramStr(req, "custom_uuid", req.CustomUUID))
	if err != nil {
		return res, err
	}
	certDirName, certHost, insecure, certMsg, err := e.resolveHY2Cert(paramStr(req, "shared_cert_host", req.SharedCertHost), sni, serverHost)
	if err != nil {
		return res, err
	}
	res.Stages = append(res.Stages, StageReport{Stage: "tls-cert", Status: "done", Message: certMsg})

	const internalPort = 8443
	alpn := paramCSV(req, "alpn", []string{"http/1.1"})
	inbound := map[string]any{
		"type":        "vmess",
		"tag":         "vmess-tls-in",
		"listen":      "::",
		"listen_port": internalPort,
		"users":       []map[string]any{{"uuid": uuid, "alterId": 0}},
		"tls": map[string]any{
			"enabled":          true,
			"alpn":             alpn,
			"certificate_path": fmt.Sprintf("/etc/umbramux/certs/%s/fullchain.pem", certDirName),
			"key_path":         fmt.Sprintf("/etc/umbramux/certs/%s/privkey.pem", certDirName),
		},
	}
	pathVal := ""
	svcName := ""
	hostVal := paramStr(req, "host", sni)
	if network != "tcp" {
		pathVal = paramStr(req, "path", req.Path)
		if pathVal == "" {
			if network == "grpc" {
				pathVal = "sb-vmess-" + config.RandomHex(3)
			} else {
				pathVal = "/vmess-" + config.RandomHex(3)
			}
		}
		if network == "grpc" {
			svcName = strings.TrimPrefix(pathVal, "/")
		} else if !strings.HasPrefix(pathVal, "/") {
			pathVal = "/" + pathVal
		}
		singBoxAttachTransport(inbound, network, pathVal, hostVal)
	}
	singBoxApplyInboundOptions(inbound, req)

	sbCfg := map[string]any{
		"log":       map[string]any{"level": "warn", "timestamp": true},
		"inbounds":  []map[string]any{inbound},
		"outbounds": singBoxOutbounds(req.PinnedTag),
	}
	if blockCNEnabled(req.BlockCN) && paramBool(req, "block_cn", true) {
		sbCfg["route"] = singBoxBlockPrivateRoute(req.PinnedTag)
	}
	rawCfg, _ := json.MarshalIndent(sbCfg, "", "  ")

	sharedPort := e.isTCPPortSharedOrBusy(port)
	ports := []model.PortMapping{{HostPort: port, ContainerPort: internalPort, Protocol: "tcp"}}
	if sharedPort {
		ports = []model.PortMapping{}
	}
	instName := pickInstanceName(req.NodeName, "sb-vmess")
	inst, err := e.orch.CreateInstance(docker.CreateInstanceRequest{
		Name:          instName,
		ModuleID:      "sing-box",
		PinnedTag:     strings.TrimSpace(req.PinnedTag),
		ServerID:      req.ServerID,
		InternalPort:  internalPort,
		TLSCertDomain: certHost,
		Ports:         ports,
		Files:         map[string]string{"config.json": string(rawCfg) + "\n"},
	})
	if err != nil {
		return res, err
	}
	res.Instances = append(res.Instances, inst)
	extra := map[string]string{}
	if insecure {
		extra["insecure"] = "1"
	}
	node := model.ProxyNode{
		ID:          "node-" + config.RandomHex(4),
		InstanceID:  inst.ID,
		Tag:         nodeTag(req.NodeName, "SB-VMESS-"+inst.ID),
		Protocol:    "vmess",
		Address:     serverHost,
		Port:        port,
		UUID:        uuid,
		Network:     network,
		Security:    "tls",
		SNI:         sni,
		Host:        hostVal,
		Path:        pathVal,
		ServiceName: svcName,
		ALPN:        alpn,
		Extra:       extra,
	}
	_ = e.store.UpsertNode(node)
	res.Nodes = append(res.Nodes, node)
	res.Stages = append(res.Stages, StageReport{Stage: "scaffold", Status: "done", Message: fmt.Sprintf("Built Sing-box VMess+TLS (%s) via %s on TCP %d", inst.ID, network, port)})
	e.maybeStart(ctx, autoStart, inst.ID, &res)
	if err := e.bindSharedTCPPort(ctx, sharedPort, port, sni, certHost, inst, autoStart, &res); err != nil {
		return res, err
	}
	e.refreshResultInstances(&res)
	return res, nil
}

func (e *Engine) buildSingBoxHysteria2(ctx context.Context, req model.ProxyBuildRequest, autoStart bool, res DeployResult) (DeployResult, error) {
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
		return res, err
	}
	res.Stages = append(res.Stages, StageReport{Stage: "tls-cert", Status: "done", Message: certMsg})

	inbound := map[string]any{
		"type":        "hysteria2",
		"tag":         "hy2-in",
		"listen":      "::",
		"listen_port": port,
		"users":       []map[string]any{{"password": password}},
		"tls": map[string]any{
			"enabled":          true,
			"certificate_path": fmt.Sprintf("/etc/umbramux/certs/%s/fullchain.pem", certDirName),
			"key_path":         fmt.Sprintf("/etc/umbramux/certs/%s/privkey.pem", certDirName),
		},
	}
	if up := paramInt(req, "up_mbps", 0); up > 0 {
		inbound["up_mbps"] = up
	}
	if down := paramInt(req, "down_mbps", 0); down > 0 {
		inbound["down_mbps"] = down
	}
	if paramBool(req, "ignore_client_bandwidth", false) {
		inbound["ignore_client_bandwidth"] = true
	}
	if masq := paramStr(req, "masquerade_url", req.CamouflageSite); masq != "" {
		inbound["masquerade"] = masq
	}
	if useObfs {
		inbound["obfs"] = map[string]any{"type": "salamander", "password": obfsPass}
	}
	sbCfg := map[string]any{
		"log":       map[string]any{"level": "warn", "timestamp": true},
		"inbounds":  []map[string]any{inbound},
		"outbounds": singBoxOutbounds(req.PinnedTag),
	}
	if blockCNEnabled(req.BlockCN) && paramBool(req, "block_cn", true) {
		sbCfg["route"] = singBoxBlockPrivateRoute(req.PinnedTag)
	}
	rawCfg, _ := json.MarshalIndent(sbCfg, "", "  ")

	udpManaged := e.isUDPPortManaged(port)
	ports := []model.PortMapping{{HostPort: port, ContainerPort: port, Protocol: "udp"}}
	if udpManaged {
		ports = []model.PortMapping{}
	}
	instName := pickInstanceName(req.NodeName, "sb-hy2")
	inst, err := e.orch.CreateInstance(docker.CreateInstanceRequest{
		Name:          instName,
		ModuleID:      "sing-box",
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
		Tag:        nodeTag(req.NodeName, "SB-HY2-"+inst.ID),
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
	res.Stages = append(res.Stages, StageReport{Stage: "scaffold", Status: "done", Message: fmt.Sprintf("Built Sing-box Hysteria 2 (%s) on UDP %d (SNI=%s)", inst.ID, port, sni)})
	e.maybeStart(ctx, autoStart, inst.ID, &res)
	if udpManaged && e.portMgr != nil {
		pr := model.PortRule{Name: "sb-hy2-" + inst.ID, Enabled: true, TargetType: "instance", Target: inst.ID}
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

func (e *Engine) buildSingBoxTUIC(ctx context.Context, req model.ProxyBuildRequest, autoStart bool, res DeployResult) (DeployResult, error) {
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
	zeroRTT := paramBool(req, "zero_rtt_handshake", false)
	alpn := paramCSV(req, "alpn", []string{"h3"})
	certDirName, certHost, insecure, certMsg, err := e.resolveHY2Cert(paramStr(req, "shared_cert_host", req.SharedCertHost), sni, serverHost)
	if err != nil {
		return res, err
	}
	res.Stages = append(res.Stages, StageReport{Stage: "tls-cert", Status: "done", Message: certMsg})

	inbound := map[string]any{
		"type":               "tuic",
		"tag":                "tuic-in",
		"listen":             "::",
		"listen_port":        port,
		"users":              []map[string]any{{"uuid": uuid, "password": password}},
		"congestion_control": cc,
		"zero_rtt_handshake": zeroRTT,
		"auth_timeout":       paramStr(req, "auth_timeout", "3s"),
		"heartbeat":          paramStr(req, "heartbeat", "10s"),
		"tls": map[string]any{
			"enabled":          true,
			"alpn":             alpn,
			"certificate_path": fmt.Sprintf("/etc/umbramux/certs/%s/fullchain.pem", certDirName),
			"key_path":         fmt.Sprintf("/etc/umbramux/certs/%s/privkey.pem", certDirName),
		},
	}
	sbCfg := map[string]any{
		"log":       map[string]any{"level": "warn", "timestamp": true},
		"inbounds":  []map[string]any{inbound},
		"outbounds": singBoxOutbounds(req.PinnedTag),
	}
	if blockCNEnabled(req.BlockCN) && paramBool(req, "block_cn", true) {
		sbCfg["route"] = singBoxBlockPrivateRoute(req.PinnedTag)
	}
	rawCfg, _ := json.MarshalIndent(sbCfg, "", "  ")
	udpManaged := e.isUDPPortManaged(port)
	ports := []model.PortMapping{{HostPort: port, ContainerPort: port, Protocol: "udp"}}
	if udpManaged {
		ports = []model.PortMapping{}
	}
	instName := pickInstanceName(req.NodeName, "sb-tuic")
	inst, err := e.orch.CreateInstance(docker.CreateInstanceRequest{
		Name:          instName,
		ModuleID:      "sing-box",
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
		Tag:        nodeTag(req.NodeName, "SB-TUIC-"+inst.ID),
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
	res.Stages = append(res.Stages, StageReport{Stage: "scaffold", Status: "done", Message: fmt.Sprintf("Built Sing-box TUIC v5 (%s) on UDP %d (%s)", inst.ID, port, cc)})
	e.maybeStart(ctx, autoStart, inst.ID, &res)
	if udpManaged && e.portMgr != nil {
		pr := model.PortRule{Name: "sb-tuic-" + inst.ID, Enabled: true, TargetType: "instance", Target: inst.ID}
		if _, err := e.portMgr.EnsureManagedPortRule(ctx, port, "udp", pr, autoStart); err != nil {
			_ = e.orch.Remove(ctx, inst.ID, true)
			return res, fmt.Errorf("outer UDP %d rule bind failed (rolled back %s): %w", port, inst.ID, err)
		}
		res.PortRules = append(res.PortRules, pr)
	}
	e.refreshResultInstances(&res)
	return res, nil
}

func (e *Engine) buildSingBoxAnyTLS(ctx context.Context, req model.ProxyBuildRequest, autoStart bool, res DeployResult) (DeployResult, error) {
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
	password := paramStr(req, "custom_password", req.CustomPassword)
	if password == "" {
		password = config.RandomHex(12)
	}
	alpn := paramCSV(req, "alpn", []string{"h2", "http/1.1"})
	padProfile := paramStr(req, "padding_scheme", "default")
	certDirName, certHost, insecure, certMsg, err := e.resolveHY2Cert(paramStr(req, "shared_cert_host", req.SharedCertHost), sni, serverHost)
	if err != nil {
		return res, err
	}
	res.Stages = append(res.Stages, StageReport{Stage: "tls-cert", Status: "done", Message: certMsg})

	const internalPort = 8443
	pinnedTag := strings.TrimSpace(req.PinnedTag)
	if pinnedTag == "" || strings.HasPrefix(pinnedTag, "v1.10") || strings.HasPrefix(pinnedTag, "v1.11") {
		pinnedTag = "latest"
	}
	sbCfg := map[string]any{
		"log": map[string]any{"level": "warn", "timestamp": true},
		"inbounds": []map[string]any{
			{
				"type":           "anytls",
				"tag":            "anytls-in",
				"listen":         "::",
				"listen_port":    internalPort,
				"users":          []map[string]any{{"name": "default", "password": password}},
				"padding_scheme": anyTLSPaddingScheme(padProfile),
				"tls": map[string]any{
					"enabled":          true,
					"alpn":             alpn,
					"certificate_path": fmt.Sprintf("/etc/umbramux/certs/%s/fullchain.pem", certDirName),
					"key_path":         fmt.Sprintf("/etc/umbramux/certs/%s/privkey.pem", certDirName),
				},
			},
		},
		"outbounds": singBoxOutbounds(pinnedTag),
	}
	if blockCNEnabled(req.BlockCN) && paramBool(req, "block_cn", true) {
		sbCfg["route"] = singBoxBlockPrivateRoute(pinnedTag)
	}
	rawCfg, _ := json.MarshalIndent(sbCfg, "", "  ")

	sharedPort := e.isTCPPortSharedOrBusy(port)
	ports := []model.PortMapping{{HostPort: port, ContainerPort: internalPort, Protocol: "tcp"}}
	if sharedPort {
		ports = []model.PortMapping{}
	}
	instName := pickInstanceName(req.NodeName, "sb-anytls")
	inst, err := e.orch.CreateInstance(docker.CreateInstanceRequest{
		Name:          instName,
		ModuleID:      "sing-box",
		PinnedTag:     pinnedTag,
		ServerID:      req.ServerID,
		InternalPort:  internalPort,
		TLSCertDomain: certHost,
		Ports:         ports,
		Files:         map[string]string{"config.json": string(rawCfg) + "\n"},
	})
	if err != nil {
		return res, err
	}
	res.Instances = append(res.Instances, inst)
	extra := map[string]string{"padding": padProfile}
	if insecure {
		extra["insecure"] = "1"
	}
	node := model.ProxyNode{
		ID:         "node-" + config.RandomHex(4),
		InstanceID: inst.ID,
		Tag:        nodeTag(req.NodeName, "SB-ANYTLS-"+inst.ID),
		Protocol:   "anytls",
		Address:    serverHost,
		Port:       port,
		Password:   password,
		Security:   "tls",
		SNI:        sni,
		ALPN:       alpn,
		Extra:      extra,
	}
	_ = e.store.UpsertNode(node)
	res.Nodes = append(res.Nodes, node)
	res.Stages = append(res.Stages, StageReport{Stage: "scaffold", Status: "done", Message: fmt.Sprintf("Built Sing-box AnyTLS (%s) on TCP %d (SNI=%s)", inst.ID, port, sni)})
	e.maybeStart(ctx, autoStart, inst.ID, &res)
	if err := e.bindSharedTCPPort(ctx, sharedPort, port, sni, certHost, inst, autoStart, &res); err != nil {
		return res, err
	}
	e.refreshResultInstances(&res)
	return res, nil
}

func (e *Engine) buildSingBoxTrojanTLS(ctx context.Context, req model.ProxyBuildRequest, autoStart bool, res DeployResult) (DeployResult, error) {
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
	network := strings.ToLower(paramStr(req, "network", req.Network))
	if network != "ws" && network != "grpc" {
		network = "tcp"
	}
	password := paramStr(req, "custom_password", req.CustomPassword)
	if password == "" {
		password = config.RandomHex(12)
	}
	certDirName, certHost, insecure, certMsg, err := e.resolveHY2Cert(paramStr(req, "shared_cert_host", req.SharedCertHost), sni, serverHost)
	if err != nil {
		return res, err
	}
	res.Stages = append(res.Stages, StageReport{Stage: "tls-cert", Status: "done", Message: certMsg})

	const internalPort = 8443
	alpn := paramCSV(req, "alpn", []string{"h2", "http/1.1"})
	inbound := map[string]any{
		"type":        "trojan",
		"tag":         "trojan-in",
		"listen":      "::",
		"listen_port": internalPort,
		"users":       []map[string]any{{"password": password}},
		"tls": map[string]any{
			"enabled":          true,
			"alpn":             alpn,
			"certificate_path": fmt.Sprintf("/etc/umbramux/certs/%s/fullchain.pem", certDirName),
			"key_path":         fmt.Sprintf("/etc/umbramux/certs/%s/privkey.pem", certDirName),
		},
	}
	pathVal := ""
	svcName := ""
	hostVal := paramStr(req, "host", sni)
	if network != "tcp" {
		pathVal = paramStr(req, "path", req.Path)
		if pathVal == "" {
			if network == "grpc" {
				pathVal = "sb-tj-" + config.RandomHex(3)
			} else {
				pathVal = "/tj-" + config.RandomHex(3)
			}
		}
		if network == "grpc" {
			svcName = strings.TrimPrefix(pathVal, "/")
		} else if !strings.HasPrefix(pathVal, "/") {
			pathVal = "/" + pathVal
		}
		singBoxAttachTransport(inbound, network, pathVal, hostVal)
	}
	singBoxApplyInboundOptions(inbound, req)

	sbCfg := map[string]any{
		"log":       map[string]any{"level": "warn", "timestamp": true},
		"inbounds":  []map[string]any{inbound},
		"outbounds": singBoxOutbounds(req.PinnedTag),
	}
	if blockCNEnabled(req.BlockCN) && paramBool(req, "block_cn", true) {
		sbCfg["route"] = singBoxBlockPrivateRoute(req.PinnedTag)
	}
	rawCfg, _ := json.MarshalIndent(sbCfg, "", "  ")

	sharedPort := e.isTCPPortSharedOrBusy(port)
	ports := []model.PortMapping{{HostPort: port, ContainerPort: internalPort, Protocol: "tcp"}}
	if sharedPort {
		ports = []model.PortMapping{}
	}
	instName := pickInstanceName(req.NodeName, "sb-trojan")
	inst, err := e.orch.CreateInstance(docker.CreateInstanceRequest{
		Name:          instName,
		ModuleID:      "sing-box",
		PinnedTag:     strings.TrimSpace(req.PinnedTag),
		ServerID:      req.ServerID,
		InternalPort:  internalPort,
		TLSCertDomain: certHost,
		Ports:         ports,
		Files:         map[string]string{"config.json": string(rawCfg) + "\n"},
	})
	if err != nil {
		return res, err
	}
	res.Instances = append(res.Instances, inst)
	extra := map[string]string{}
	if insecure {
		extra["insecure"] = "1"
	}
	node := model.ProxyNode{
		ID:          "node-" + config.RandomHex(4),
		InstanceID:  inst.ID,
		Tag:         nodeTag(req.NodeName, "SB-TROJAN-"+inst.ID),
		Protocol:    "trojan",
		Address:     serverHost,
		Port:        port,
		Password:    password,
		Network:     network,
		Security:    "tls",
		SNI:         sni,
		Host:        hostVal,
		Path:        pathVal,
		ServiceName: svcName,
		ALPN:        alpn,
		Extra:       extra,
	}
	_ = e.store.UpsertNode(node)
	res.Nodes = append(res.Nodes, node)
	res.Stages = append(res.Stages, StageReport{Stage: "scaffold", Status: "done", Message: fmt.Sprintf("Built Sing-box Trojan+TLS (%s) on TCP %d (SNI=%s)", inst.ID, port, sni)})
	e.maybeStart(ctx, autoStart, inst.ID, &res)
	if err := e.bindSharedTCPPort(ctx, sharedPort, port, sni, certHost, inst, autoStart, &res); err != nil {
		return res, err
	}
	e.refreshResultInstances(&res)
	return res, nil
}

func (e *Engine) buildSingBoxShadowsocks(ctx context.Context, req model.ProxyBuildRequest, autoStart bool, res DeployResult) (DeployResult, error) {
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
	inbound := map[string]any{
		"type":        "shadowsocks",
		"tag":         "ss-in",
		"listen":      "::",
		"listen_port": port,
		"method":      method,
		"password":    password,
	}
	singBoxApplyInboundOptions(inbound, req)
	sbCfg := map[string]any{
		"log":       map[string]any{"level": "warn", "timestamp": true},
		"inbounds":  []map[string]any{inbound},
		"outbounds": singBoxOutbounds(req.PinnedTag),
	}
	if blockCNEnabled(req.BlockCN) && paramBool(req, "block_cn", true) {
		sbCfg["route"] = singBoxBlockPrivateRoute(req.PinnedTag)
	}
	rawCfg, _ := json.MarshalIndent(sbCfg, "", "  ")
	instName := pickInstanceName(req.NodeName, "sb-ss")
	inst, err := e.orch.CreateInstance(docker.CreateInstanceRequest{
		Name:         instName,
		ModuleID:     "sing-box",
		PinnedTag:    strings.TrimSpace(req.PinnedTag),
		ServerID:     req.ServerID,
		InternalPort: port,
		Ports:        []model.PortMapping{{HostPort: port, ContainerPort: port, Protocol: "tcp+udp"}},
		Files:        map[string]string{"config.json": string(rawCfg) + "\n"},
	})
	if err != nil {
		return res, err
	}
	res.Instances = append(res.Instances, inst)
	node := model.ProxyNode{
		ID:         "node-" + config.RandomHex(4),
		InstanceID: inst.ID,
		Tag:        nodeTag(req.NodeName, "SB-SS-"+inst.ID),
		Protocol:   "shadowsocks",
		Address:    serverHost,
		Port:       port,
		Method:     method,
		Password:   password,
		Security:   "none",
	}
	_ = e.store.UpsertNode(node)
	res.Nodes = append(res.Nodes, node)
	res.Stages = append(res.Stages, StageReport{Stage: "scaffold", Status: "done", Message: fmt.Sprintf("Built Sing-box Shadowsocks (%s) on TCP+UDP %d (%s)", inst.ID, port, method)})
	e.maybeStart(ctx, autoStart, inst.ID, &res)
	e.refreshResultInstances(&res)
	return res, nil
}
