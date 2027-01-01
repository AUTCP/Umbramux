package recipes

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/docker"
	"github.com/umbramux/umbramux/umbramux-core/model"
)

func xraySniffingBlock(req model.ProxyBuildRequest) map[string]any {
	if !paramBool(req, "sniffing", true) {
		return nil
	}
	return map[string]any{
		"enabled":      true,
		"destOverride": []string{"http", "tls", "quic"},
	}
}

func xrayAttachSockopt(streamSettings map[string]any, req model.ProxyBuildRequest) {
	if paramBool(req, "tcp_fast_open", false) {
		streamSettings["sockopt"] = map[string]any{"tcpFastOpen": true}
	}
}

func xrayAttachTransportSettings(streamSettings map[string]any, network, path, host, xhttpMode string) (string, string) {
	switch network {
	case "xhttp":
		p := strings.TrimSpace(path)
		if p == "" {
			p = "/xhttp-" + config.RandomHex(3)
		}
		if !strings.HasPrefix(p, "/") {
			p = "/" + p
		}
		m := strings.ToLower(strings.TrimSpace(xhttpMode))
		if m != "packet-up" && m != "stream-up" && m != "stream-one" {
			m = "auto"
		}
		xs := map[string]any{"path": p, "mode": m}
		if strings.TrimSpace(host) != "" {
			xs["host"] = strings.TrimSpace(host)
		}
		streamSettings["xhttpSettings"] = xs
		return p, ""
	case "ws":
		p := strings.TrimSpace(path)
		if p == "" {
			p = "/ws-" + config.RandomHex(3)
		}
		if !strings.HasPrefix(p, "/") {
			p = "/" + p
		}
		ws := map[string]any{"path": p}
		if strings.TrimSpace(host) != "" {
			ws["host"] = strings.TrimSpace(host)
		}
		streamSettings["wsSettings"] = ws
		return p, ""
	case "httpupgrade":
		p := strings.TrimSpace(path)
		if p == "" {
			p = "/hu-" + config.RandomHex(3)
		}
		if !strings.HasPrefix(p, "/") {
			p = "/" + p
		}
		hu := map[string]any{"path": p}
		if strings.TrimSpace(host) != "" {
			hu["host"] = strings.TrimSpace(host)
		}
		streamSettings["httpupgradeSettings"] = hu
		return p, ""
	case "grpc":
		svc := strings.TrimPrefix(strings.TrimSpace(path), "/")
		if svc == "" {
			svc = "grpc-" + config.RandomHex(3)
		}
		streamSettings["grpcSettings"] = map[string]any{"serviceName": svc}
		return "", svc
	default:
		return "", ""
	}
}

func xrayTLSSettings(certDirName string, req model.ProxyBuildRequest, defaultALPN []string) map[string]any {
	alpn := paramCSV(req, "alpn", defaultALPN)
	minVer := paramStr(req, "min_tls_version", "1.2")
	if minVer != "1.3" {
		minVer = "1.2"
	}
	tlsObj := map[string]any{
		"alpn":       alpn,
		"minVersion": minVer,
		"certificates": []map[string]any{
			{
				"certificateFile": fmt.Sprintf("/etc/umbramux/certs/%s/fullchain.pem", certDirName),
				"keyFile":         fmt.Sprintf("/etc/umbramux/certs/%s/privkey.pem", certDirName),
			},
		},
	}
	if paramBool(req, "reject_unknown_sni", false) {
		tlsObj["rejectUnknownSni"] = true
	}
	return tlsObj
}

func (e *Engine) buildXrayVVR(ctx context.Context, req model.ProxyBuildRequest, autoStart bool, res DeployResult) (DeployResult, error) {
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
	if network != "grpc" && network != "xhttp" {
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
	dest := paramStr(req, "reality_dest", sni+":443")
	if !strings.Contains(dest, ":") {
		dest += ":443"
	}
	spiderX := paramStr(req, "spider_x", "/")
	vlessEnc := paramStr(req, "vless_encryption", "none")

	const internalPort = 8443
	clientObj := map[string]any{"id": uuid}
	flow := ""
	if network == "tcp" {
		if strings.ToLower(paramStr(req, "flow", "xtls-rprx-vision")) != "none" {
			flow = "xtls-rprx-vision"
			clientObj["flow"] = flow
		}
	}
	streamSettings := map[string]any{
		"network":  network,
		"security": "reality",
		"realitySettings": map[string]any{
			"show":        false,
			"dest":        dest,
			"xver":        0,
			"serverNames": []string{sni},
			"privateKey":  privKey,
			"shortIds":    shortIDs,
		},
	}
	xhttpMode := paramStr(req, "xhttp_mode", "auto")
	hostHdr := paramStr(req, "host", "")
	pathVal, serviceName := xrayAttachTransportSettings(streamSettings, network, paramStr(req, "path", req.Path), hostHdr, xhttpMode)
	xrayAttachSockopt(streamSettings, req)

	inbound := map[string]any{
		"tag":      "vless-reality-in",
		"port":     internalPort,
		"protocol": "vless",
		"settings": map[string]any{
			"clients":    []map[string]any{clientObj},
			"decryption": vlessEnc,
		},
		"streamSettings": streamSettings,
	}
	if sn := xraySniffingBlock(req); sn != nil {
		inbound["sniffing"] = sn
	}
	xrayCfg := map[string]any{
		"log":      map[string]any{"loglevel": "warning"},
		"inbounds": []map[string]any{inbound},
		"outbounds": []map[string]any{
			{"protocol": "freedom", "tag": "direct"},
			{"protocol": "blackhole", "tag": "block"},
		},
	}
	if blockCNEnabled(req.BlockCN) && paramBool(req, "block_cn", true) {
		xrayCfg["routing"] = xrayBlockCNRouting()
	}
	rawCfg, _ := json.MarshalIndent(xrayCfg, "", "  ")

	sharedPort := e.isTCPPortSharedOrBusy(port)
	ports := []model.PortMapping{{HostPort: port, ContainerPort: internalPort, Protocol: "tcp"}}
	if sharedPort {
		ports = []model.PortMapping{}
	}
	instName := pickInstanceName(req.NodeName, "xray-vless")
	inst, err := e.orch.CreateInstance(docker.CreateInstanceRequest{
		Name:         instName,
		ModuleID:     "xray",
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
	extra := map[string]string{}
	if network == "xhttp" {
		extra["xhttp_mode"] = xhttpMode
	}
	if spiderX != "" && spiderX != "/" {
		extra["spider_x"] = spiderX
	}
	if vlessEnc != "" && vlessEnc != "none" {
		extra["encryption"] = vlessEnc
	}
	node := model.ProxyNode{
		ID:          "node-" + config.RandomHex(4),
		InstanceID:  inst.ID,
		Tag:         nodeTag(req.NodeName, "XRAY-REALITY-"+inst.ID),
		Protocol:    "vless",
		Address:     serverHost,
		Port:        port,
		UUID:        uuid,
		Flow:        flow,
		Network:     network,
		Security:    "reality",
		SNI:         sni,
		Host:        hostHdr,
		Path:        pathVal,
		PublicKey:   pubKey,
		ShortID:     shortIDs[0],
		Fingerprint: fp,
		ServiceName: serviceName,
		Extra:       extra,
	}
	_ = e.store.UpsertNode(node)
	res.Nodes = append(res.Nodes, node)
	res.Stages = append(res.Stages, StageReport{Stage: "scaffold", Status: "done", Message: fmt.Sprintf("Built Xray VLESS+REALITY (%s) on %s:%d (SNI=%s)", inst.ID, network, port, sni)})
	e.maybeStart(ctx, autoStart, inst.ID, &res)
	if err := e.bindSharedTCPPort(ctx, sharedPort, port, sni, "", inst, autoStart, &res); err != nil {
		return res, err
	}
	e.refreshResultInstances(&res)
	return res, nil
}

func (e *Engine) buildXrayVlessTLS(ctx context.Context, req model.ProxyBuildRequest, autoStart bool, res DeployResult) (DeployResult, error) {
	network := strings.ToLower(paramStr(req, "network", req.Network))
	if network == "" {
		network = "tcp"
	}
	if network == "tcp" && len(req.Params) == 0 {
		return e.applyVVT(ctx, model.RecipeDeployRequest{
			RecipeID:        "vvt",
			NodeName:        req.NodeName,
			PinnedTag:       req.PinnedTag,
			Domain:          req.Domain,
			Port:            req.Port,
			SNI:             req.SNI,
			CustomUUID:      req.CustomUUID,
			SharedCertHost:  req.SharedCertHost,
			ServerID:        req.ServerID,
			BlockCN:         req.BlockCN,
			OverwriteDocker: req.OverwriteDocker,
			OverwritePort:   req.OverwritePort,
		}, autoStart, res)
	}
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
	clientObj := map[string]any{"id": uuid}
	flow := ""
	if network == "tcp" && strings.ToLower(paramStr(req, "flow", "xtls-rprx-vision")) != "none" {
		flow = "xtls-rprx-vision"
		clientObj["flow"] = flow
	}
	defaultALPN := []string{"h2", "http/1.1"}
	if network == "ws" || network == "httpupgrade" {
		defaultALPN = []string{"http/1.1"}
	}
	tlsObj := xrayTLSSettings(certDirName, req, defaultALPN)
	alpn, _ := tlsObj["alpn"].([]string)
	streamSettings := map[string]any{
		"network":     network,
		"security":    "tls",
		"tlsSettings": tlsObj,
	}
	xhttpMode := paramStr(req, "xhttp_mode", "auto")
	hostHdr := paramStr(req, "host", sni)
	pathVal, serviceName := xrayAttachTransportSettings(streamSettings, network, paramStr(req, "path", req.Path), hostHdr, xhttpMode)
	xrayAttachSockopt(streamSettings, req)

	settings := map[string]any{
		"clients":    []map[string]any{clientObj},
		"decryption": "none",
	}
	if network == "tcp" {
		settings["fallbacks"] = []map[string]any{{"dest": "umbramux-mid-nginx:80"}}
	}
	inbound := map[string]any{
		"tag":            "vless-tls-in",
		"port":           internalPort,
		"protocol":       "vless",
		"settings":       settings,
		"streamSettings": streamSettings,
	}
	if sn := xraySniffingBlock(req); sn != nil {
		inbound["sniffing"] = sn
	}
	xrayCfg := map[string]any{
		"log":      map[string]any{"loglevel": "warning"},
		"inbounds": []map[string]any{inbound},
		"outbounds": []map[string]any{
			{"protocol": "freedom", "tag": "direct"},
			{"protocol": "blackhole", "tag": "block"},
		},
	}
	if blockCNEnabled(req.BlockCN) && paramBool(req, "block_cn", true) {
		xrayCfg["routing"] = xrayBlockCNRouting()
	}
	rawCfg, _ := json.MarshalIndent(xrayCfg, "", "  ")

	sharedPort := e.isTCPPortSharedOrBusy(port)
	ports := []model.PortMapping{{HostPort: port, ContainerPort: internalPort, Protocol: "tcp"}}
	if sharedPort {
		ports = []model.PortMapping{}
	}
	instName := pickInstanceName(req.NodeName, "xray-vless-tls")
	inst, err := e.orch.CreateInstance(docker.CreateInstanceRequest{
		Name:          instName,
		ModuleID:      "xray",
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
	if network == "xhttp" {
		extra["xhttp_mode"] = xhttpMode
	}
	node := model.ProxyNode{
		ID:          "node-" + config.RandomHex(4),
		InstanceID:  inst.ID,
		Tag:         nodeTag(req.NodeName, "XRAY-VLESS-TLS-"+inst.ID),
		Protocol:    "vless",
		Address:     serverHost,
		Port:        port,
		UUID:        uuid,
		Flow:        flow,
		Network:     network,
		Security:    "tls",
		SNI:         sni,
		Host:        hostHdr,
		Path:        pathVal,
		ServiceName: serviceName,
		ALPN:        alpn,
		Extra:       extra,
	}
	_ = e.store.UpsertNode(node)
	res.Nodes = append(res.Nodes, node)
	res.Stages = append(res.Stages, StageReport{Stage: "scaffold", Status: "done", Message: fmt.Sprintf("Built Xray VLESS+TLS (%s) via %s on TCP %d (SNI=%s)", inst.ID, network, port, sni)})
	e.maybeStart(ctx, autoStart, inst.ID, &res)
	if err := e.bindSharedTCPPort(ctx, sharedPort, port, sni, certHost, inst, autoStart, &res); err != nil {
		return res, err
	}
	e.refreshResultInstances(&res)
	return res, nil
}

func (e *Engine) buildXrayVMessWS(ctx context.Context, req model.ProxyBuildRequest, autoStart bool, res DeployResult) (DeployResult, error) {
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
	if network != "tcp" && network != "xhttp" && network != "httpupgrade" && network != "grpc" {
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
	tlsObj := xrayTLSSettings(certDirName, req, []string{"http/1.1"})
	alpn, _ := tlsObj["alpn"].([]string)
	streamSettings := map[string]any{
		"network":     network,
		"security":    "tls",
		"tlsSettings": tlsObj,
	}
	xhttpMode := paramStr(req, "xhttp_mode", "auto")
	hostHdr := paramStr(req, "host", sni)
	pathVal, serviceName := xrayAttachTransportSettings(streamSettings, network, paramStr(req, "path", req.Path), hostHdr, xhttpMode)
	xrayAttachSockopt(streamSettings, req)

	inbound := map[string]any{
		"tag":      "vmess-ws-in",
		"port":     internalPort,
		"protocol": "vmess",
		"settings": map[string]any{
			"clients": []map[string]any{{"id": uuid, "alterId": 0}},
		},
		"streamSettings": streamSettings,
	}
	if sn := xraySniffingBlock(req); sn != nil {
		inbound["sniffing"] = sn
	}
	xrayCfg := map[string]any{
		"log":      map[string]any{"loglevel": "warning"},
		"inbounds": []map[string]any{inbound},
		"outbounds": []map[string]any{
			{"protocol": "freedom", "tag": "direct"},
			{"protocol": "blackhole", "tag": "block"},
		},
	}
	if blockCNEnabled(req.BlockCN) && paramBool(req, "block_cn", true) {
		xrayCfg["routing"] = xrayBlockCNRouting()
	}
	rawCfg, _ := json.MarshalIndent(xrayCfg, "", "  ")

	sharedPort := e.isTCPPortSharedOrBusy(port)
	ports := []model.PortMapping{{HostPort: port, ContainerPort: internalPort, Protocol: "tcp"}}
	if sharedPort {
		ports = []model.PortMapping{}
	}
	instName := pickInstanceName(req.NodeName, "xray-vmess")
	inst, err := e.orch.CreateInstance(docker.CreateInstanceRequest{
		Name:          instName,
		ModuleID:      "xray",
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
		Tag:         nodeTag(req.NodeName, "XRAY-VMESS-"+inst.ID),
		Protocol:    "vmess",
		Address:     serverHost,
		Port:        port,
		UUID:        uuid,
		Network:     network,
		Security:    "tls",
		SNI:         sni,
		Host:        hostHdr,
		Path:        pathVal,
		ServiceName: serviceName,
		ALPN:        alpn,
		Extra:       extra,
	}
	_ = e.store.UpsertNode(node)
	res.Nodes = append(res.Nodes, node)
	res.Stages = append(res.Stages, StageReport{Stage: "scaffold", Status: "done", Message: fmt.Sprintf("Built Xray VMess+TLS (%s) via %s on TCP %d", inst.ID, network, port)})
	e.maybeStart(ctx, autoStart, inst.ID, &res)
	if err := e.bindSharedTCPPort(ctx, sharedPort, port, sni, certHost, inst, autoStart, &res); err != nil {
		return res, err
	}
	e.refreshResultInstances(&res)
	return res, nil
}

func (e *Engine) buildXrayTrojanTLS(ctx context.Context, req model.ProxyBuildRequest, autoStart bool, res DeployResult) (DeployResult, error) {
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
	network := strings.ToLower(paramStr(req, "network", req.Network))
	if network != "ws" && network != "xhttp" && network != "grpc" {
		network = "tcp"
	}
	certDirName, certHost, insecure, certMsg, err := e.resolveHY2Cert(paramStr(req, "shared_cert_host", req.SharedCertHost), sni, serverHost)
	if err != nil {
		return res, err
	}
	res.Stages = append(res.Stages, StageReport{Stage: "tls-cert", Status: "done", Message: certMsg})

	const internalPort = 8443
	defaultALPN := []string{"h2", "http/1.1"}
	if network == "ws" {
		defaultALPN = []string{"http/1.1"}
	}
	tlsObj := xrayTLSSettings(certDirName, req, defaultALPN)
	alpn, _ := tlsObj["alpn"].([]string)
	streamSettings := map[string]any{
		"network":     network,
		"security":    "tls",
		"tlsSettings": tlsObj,
	}
	xhttpMode := paramStr(req, "xhttp_mode", "auto")
	hostHdr := paramStr(req, "host", sni)
	pathVal, serviceName := xrayAttachTransportSettings(streamSettings, network, paramStr(req, "path", req.Path), hostHdr, xhttpMode)
	xrayAttachSockopt(streamSettings, req)

	inbound := map[string]any{
		"tag":      "trojan-tls-in",
		"port":     internalPort,
		"protocol": "trojan",
		"settings": map[string]any{
			"clients": []map[string]any{{"password": password}},
		},
		"streamSettings": streamSettings,
	}
	if sn := xraySniffingBlock(req); sn != nil {
		inbound["sniffing"] = sn
	}
	xrayCfg := map[string]any{
		"log":      map[string]any{"loglevel": "warning"},
		"inbounds": []map[string]any{inbound},
		"outbounds": []map[string]any{
			{"protocol": "freedom", "tag": "direct"},
			{"protocol": "blackhole", "tag": "block"},
		},
	}
	if blockCNEnabled(req.BlockCN) && paramBool(req, "block_cn", true) {
		xrayCfg["routing"] = xrayBlockCNRouting()
	}
	rawCfg, _ := json.MarshalIndent(xrayCfg, "", "  ")

	sharedPort := e.isTCPPortSharedOrBusy(port)
	ports := []model.PortMapping{{HostPort: port, ContainerPort: internalPort, Protocol: "tcp"}}
	if sharedPort {
		ports = []model.PortMapping{}
	}
	instName := pickInstanceName(req.NodeName, "xray-trojan")
	inst, err := e.orch.CreateInstance(docker.CreateInstanceRequest{
		Name:          instName,
		ModuleID:      "xray",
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
		Tag:         nodeTag(req.NodeName, "XRAY-TROJAN-"+inst.ID),
		Protocol:    "trojan",
		Address:     serverHost,
		Port:        port,
		Password:    password,
		Network:     network,
		Security:    "tls",
		SNI:         sni,
		Host:        hostHdr,
		Path:        pathVal,
		ServiceName: serviceName,
		ALPN:        alpn,
		Extra:       extra,
	}
	_ = e.store.UpsertNode(node)
	res.Nodes = append(res.Nodes, node)
	res.Stages = append(res.Stages, StageReport{Stage: "scaffold", Status: "done", Message: fmt.Sprintf("Built Xray Trojan+TLS (%s) via %s on TCP %d (SNI=%s)", inst.ID, network, port, sni)})
	e.maybeStart(ctx, autoStart, inst.ID, &res)
	if err := e.bindSharedTCPPort(ctx, sharedPort, port, sni, certHost, inst, autoStart, &res); err != nil {
		return res, err
	}
	e.refreshResultInstances(&res)
	return res, nil
}

func (e *Engine) buildXrayShadowsocks(ctx context.Context, req model.ProxyBuildRequest, autoStart bool, res DeployResult) (DeployResult, error) {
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
	ssNet := paramStr(req, "ss_network", "tcp,udp")
	if ssNet != "tcp" && ssNet != "udp" {
		ssNet = "tcp,udp"
	}
	internalPort := port
	if internalPort < 1024 {
		internalPort = 8388
	}
	xrayCfg := map[string]any{
		"log": map[string]any{"loglevel": "warning"},
		"inbounds": []map[string]any{
			{
				"tag":      "ss-in",
				"port":     internalPort,
				"protocol": "shadowsocks",
				"settings": map[string]any{
					"method":   method,
					"password": password,
					"network":  ssNet,
				},
			},
		},
		"outbounds": []map[string]any{
			{"protocol": "freedom", "tag": "direct"},
			{"protocol": "blackhole", "tag": "block"},
		},
	}
	if blockCNEnabled(req.BlockCN) && paramBool(req, "block_cn", true) {
		xrayCfg["routing"] = xrayBlockCNRouting()
	}
	rawCfg, _ := json.MarshalIndent(xrayCfg, "", "  ")
	instName := pickInstanceName(req.NodeName, "xray-ss")
	pmProto := "tcp+udp"
	if ssNet == "tcp" || ssNet == "udp" {
		pmProto = ssNet
	}
	inst, err := e.orch.CreateInstance(docker.CreateInstanceRequest{
		Name:         instName,
		ModuleID:     "xray",
		PinnedTag:    strings.TrimSpace(req.PinnedTag),
		ServerID:     req.ServerID,
		InternalPort: internalPort,
		Ports:        []model.PortMapping{{HostPort: port, ContainerPort: internalPort, Protocol: pmProto}},
		Files:        map[string]string{"config.json": string(rawCfg) + "\n"},
	})
	if err != nil {
		return res, err
	}
	res.Instances = append(res.Instances, inst)
	node := model.ProxyNode{
		ID:         "node-" + config.RandomHex(4),
		InstanceID: inst.ID,
		Tag:        nodeTag(req.NodeName, "XRAY-SS-"+inst.ID),
		Protocol:   "shadowsocks",
		Address:    serverHost,
		Port:       port,
		Method:     method,
		Password:   password,
		Security:   "none",
	}
	_ = e.store.UpsertNode(node)
	res.Nodes = append(res.Nodes, node)
	res.Stages = append(res.Stages, StageReport{Stage: "scaffold", Status: "done", Message: fmt.Sprintf("Built Xray Shadowsocks (%s) on %s %d (%s)", inst.ID, ssNet, port, method)})
	e.maybeStart(ctx, autoStart, inst.ID, &res)
	e.refreshResultInstances(&res)
	return res, nil
}

func (e *Engine) previewXrayConfig(req model.ProxyBuildRequest, proto model.ProxyProtocolSpec) (model.ProxyPreviewResult, error) {
	port := req.Port
	if port <= 0 {
		port = proto.DefaultPort
	}
	host := strings.TrimSpace(req.Domain)
	if host == "" {
		host = "198.51.100.10"
	}
	sni := paramStr(req, "sni", req.SNI)
	if sni == "" {
		if proto.Security == "reality" {
			sni = "www.microsoft.com"
		} else {
			sni = host
		}
	}
	uuid := paramStr(req, "custom_uuid", req.CustomUUID)
	if uuid == "" {
		uuid = "00000000-0000-4000-8000-000000000000"
	}
	pass := paramStr(req, "custom_password", req.CustomPassword)
	if pass == "" {
		pass = "<auto-generated-secret>"
	}
	var inbound map[string]any
	var node model.ProxyNode
	notes := []string{"Preview keys/secrets are synthetic placeholders; fresh cryptographic keys are generated on build."}
	switch proto.ID {
	case "vless-reality":
		netType := strings.ToLower(paramStr(req, "network", req.Network))
		if netType != "xhttp" && netType != "grpc" {
			netType = "tcp"
		}
		dest := paramStr(req, "reality_dest", sni+":443")
		if !strings.Contains(dest, ":") {
			dest += ":443"
		}
		flow := ""
		client := map[string]any{"id": uuid}
		if netType == "tcp" && strings.ToLower(paramStr(req, "flow", "xtls-rprx-vision")) != "none" {
			flow = "xtls-rprx-vision"
			client["flow"] = flow
		}
		ss := map[string]any{
			"network":  netType,
			"security": "reality",
			"realitySettings": map[string]any{
				"show": false, "dest": dest, "xver": 0, "serverNames": []string{sni},
				"privateKey": "<auto-x25519-privkey>", "shortIds": paramCSV(req, "short_id", []string{"a1b2c3d4"}),
			},
		}
		xm := paramStr(req, "xhttp_mode", "auto")
		pVal, svc := xrayAttachTransportSettings(ss, netType, paramStr(req, "path", "/xhttp-edge"), paramStr(req, "host", ""), xm)
		xrayAttachSockopt(ss, req)
		inbound = map[string]any{
			"tag": "vless-reality-in", "port": 8443, "protocol": "vless",
			"settings": map[string]any{"clients": []map[string]any{client}, "decryption": paramStr(req, "vless_encryption", "none")}, "streamSettings": ss,
		}
		extra := map[string]string{}
		if netType == "xhttp" {
			extra["xhttp_mode"] = xm
		}
		node = model.ProxyNode{Tag: nodeTag(req.NodeName, "XRAY-REALITY"), Protocol: "vless", Address: host, Port: port, UUID: uuid, Flow: flow, Network: netType, Security: "reality", SNI: sni, Path: pVal, ServiceName: svc, PublicKey: "<auto-pbk>", ShortID: "a1b2c3d4", Fingerprint: paramStr(req, "fingerprint", "chrome"), Extra: extra}
	case "vless-tls", "vmess-ws", "trojan-tls":
		netType := strings.ToLower(paramStr(req, "network", req.Network))
		if proto.ID == "vmess-ws" && netType == "" {
			netType = "ws"
		}
		if netType == "" {
			netType = "tcp"
		}
		tlsObj := xrayTLSSettings("<cert>", req, []string{"h2", "http/1.1"})
		alpn, _ := tlsObj["alpn"].([]string)
		ss := map[string]any{"network": netType, "security": "tls", "tlsSettings": tlsObj}
		pVal, svc := xrayAttachTransportSettings(ss, netType, paramStr(req, "path", "/edge"), paramStr(req, "host", sni), paramStr(req, "xhttp_mode", "auto"))
		xrayAttachSockopt(ss, req)
		settings := map[string]any{}
		if proto.ID == "trojan-tls" {
			settings["clients"] = []map[string]any{{"password": pass}}
		} else if proto.ID == "vmess-ws" {
			settings["clients"] = []map[string]any{{"id": uuid, "alterId": 0}}
		} else {
			cObj := map[string]any{"id": uuid}
			if netType == "tcp" {
				cObj["flow"] = "xtls-rprx-vision"
				settings["fallbacks"] = []map[string]any{{"dest": "umbramux-mid-nginx:80"}}
			}
			settings["clients"] = []map[string]any{cObj}
			settings["decryption"] = "none"
		}
		inbound = map[string]any{"tag": proto.ID + "-in", "port": 8443, "protocol": proto.Protocol, "settings": settings, "streamSettings": ss}
		node = model.ProxyNode{Tag: nodeTag(req.NodeName, "XRAY-"+strings.ToUpper(proto.Protocol)), Protocol: proto.Protocol, Address: host, Port: port, UUID: uuid, Password: pass, Network: netType, Security: "tls", SNI: sni, Path: pVal, ServiceName: svc, ALPN: alpn}
	default:
		method := paramStr(req, "method", "2022-blake3-aes-128-gcm")
		ssNet := paramStr(req, "ss_network", "tcp,udp")
		inbound = map[string]any{"tag": "ss-in", "port": port, "protocol": "shadowsocks", "settings": map[string]any{"method": method, "password": pass, "network": ssNet}}
		node = model.ProxyNode{Tag: nodeTag(req.NodeName, "XRAY-SS"), Protocol: "shadowsocks", Address: host, Port: port, Method: method, Password: pass}
	}
	if sn := xraySniffingBlock(req); sn != nil && proto.ID != "shadowsocks" {
		inbound["sniffing"] = sn
	}
	cfg := map[string]any{"log": map[string]any{"loglevel": "warning"}, "inbounds": []map[string]any{inbound}, "outbounds": []map[string]any{{"protocol": "freedom", "tag": "direct"}, {"protocol": "blackhole", "tag": "block"}}}
	if blockCNEnabled(req.BlockCN) && paramBool(req, "block_cn", true) {
		cfg["routing"] = xrayBlockCNRouting()
	}
	return model.ProxyPreviewResult{
		Kernel:        "xray",
		ProtocolID:    proto.ID,
		ConfigFile:    "config.json",
		ConfigFormat:  "json",
		ConfigContent: formatPreviewJSON(cfg),
		ShareURI:      safePreviewShareURI(node),
		Notes:         notes,
	}, nil
}
