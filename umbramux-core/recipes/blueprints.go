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

func (e *Engine) applyHY2Hop(ctx context.Context, req model.RecipeDeployRequest, autoStart bool, res DeployResult) (DeployResult, error) {
	port := req.Port
	if port <= 0 {
		port = 443
	}
	hopStart := req.HopStartPort
	hopEnd := req.HopEndPort
	if hopStart <= 0 {
		hopStart = 20000
	}
	if hopEnd <= 0 {
		hopEnd = 50000
	}

	conflictRep := e.preflightTarget(conflictTarget{
		InstanceName: strings.TrimSpace(req.NodeName),
		Ports:        []portCheckSpec{{Port: port, Protocol: "udp"}},
		HopStart:     hopStart,
		HopEnd:       hopEnd,
	})
	if err := e.resolveConflicts(ctx, conflictRep, req.OverwriteDocker, req.OverwritePort, autoStart, &res); err != nil {
		return res, err
	}

	hyReq := req
	hyReq.RecipeID = "hy2"
	hyReq.Port = port
	hyRes, err := e.applyHY2(ctx, hyReq, autoStart, res)
	if err != nil {
		return res, err
	}
	hyRes.RecipeID = "hy2-hop"
	hyInstID := ""
	if len(hyRes.Instances) > 0 {
		hyInstID = hyRes.Instances[0].ID
	}
	e.attachUDPHopping(ctx, hyInstID, port, hopStart, hopEnd, autoStart, &hyRes)
	e.tagBlueprintInstances(hyRes.Instances, "hy2-hop")
	e.refreshResultInstances(&hyRes)
	return hyRes, nil
}

func (e *Engine) applyVVRHy2Hop(ctx context.Context, req model.RecipeDeployRequest, autoStart bool, res DeployResult) (DeployResult, error) {
	port := req.Port
	if port <= 0 {
		port = 443
	}
	hopStart := req.HopStartPort
	hopEnd := req.HopEndPort
	if hopStart <= 0 {
		hopStart = 20000
	}
	if hopEnd <= 0 {
		hopEnd = 50000
	}

	hopRep := e.preflightTarget(conflictTarget{HopStart: hopStart, HopEnd: hopEnd})
	if err := e.resolveConflicts(ctx, hopRep, req.OverwriteDocker, req.OverwritePort, autoStart, &res); err != nil {
		return res, err
	}

	vvrReq := req
	vvrReq.RecipeID = "vvr"
	vvrReq.Port = port
	if base := strings.TrimSpace(req.NodeName); base != "" {
		vvrReq.NodeName = base + "-vvr"
	}
	vvrRes, err := e.applyVVR(ctx, vvrReq, autoStart, DeployResult{RecipeID: "vvr", DeployedAt: res.DeployedAt})
	if err != nil {
		return res, fmt.Errorf("blueprint vvr stage: %w", err)
	}
	res.Instances = append(res.Instances, vvrRes.Instances...)
	res.Nodes = append(res.Nodes, vvrRes.Nodes...)
	res.Stages = append(res.Stages, vvrRes.Stages...)

	hy2SNI := req.SNI
	if hy2SNI == "" && len(vvrRes.Nodes) > 0 {
		hy2SNI = vvrRes.Nodes[0].SNI
	}
	hy2Req := req
	hy2Req.RecipeID = "hy2"
	hy2Req.SNI = hy2SNI
	hy2Req.Port = port
	if base := strings.TrimSpace(req.NodeName); base != "" {
		hy2Req.NodeName = base + "-hy2"
	}
	hy2Res, err := e.applyHY2(ctx, hy2Req, autoStart, DeployResult{RecipeID: "hy2", DeployedAt: res.DeployedAt})
	if err != nil {

		for _, inst := range vvrRes.Instances {
			_ = e.orch.Remove(ctx, inst.ID, true)
		}
		return res, fmt.Errorf("blueprint hy2 stage (rolled back vvr): %w", err)
	}
	res.Instances = append(res.Instances, hy2Res.Instances...)
	res.Nodes = append(res.Nodes, hy2Res.Nodes...)
	res.Stages = append(res.Stages, hy2Res.Stages...)

	if e.portMgr != nil {
		hy2InstID := ""
		if len(hy2Res.Instances) > 0 {
			hy2InstID = hy2Res.Instances[0].ID
		}
		hopRule, hErr := e.portMgr.AddPortHopping(model.PortHoppingRule{
			Name:       "hy2-udp-hopping",
			Enabled:    true,
			Protocol:   "udp",
			StartPort:  hopStart,
			EndPort:    hopEnd,
			TargetPort: hy2Req.Port,
			InstanceID: hy2InstID,
		})
		if hErr != nil {
			res.Stages = append(res.Stages, StageReport{
				Stage:   "port-hopping",
				Status:  "failed",
				Message: hErr.Error(),
			})
		} else {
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
			msg := fmt.Sprintf("Registered UDP %d-%d -> %d port-hopping rule (%s)", hopStart, hopEnd, hy2Req.Port, hopRule.ID)
			if autoStart {
				if applyRes, aErr := e.portMgr.ApplyPortHopping(ctx); aErr == nil {
					msg += fmt.Sprintf(" and applied via %s", applyRes.Backend)
				} else {
					msg += fmt.Sprintf(" (saved; kernel apply skipped: %v)", aErr)
				}
			}
			res.Stages = append(res.Stages, StageReport{
				Stage:   "port-hopping",
				Status:  "done",
				Message: msg,
			})
		}
	}

	e.tagBlueprintInstances(res.Instances, "vvr-hy2-hop")
	return res, nil
}

func (e *Engine) applyHybrid443(ctx context.Context, req model.RecipeDeployRequest, autoStart bool, res DeployResult) (DeployResult, error) {
	conflictRep := e.PreflightDeploy(req)
	if err := e.resolveConflicts(ctx, conflictRep, req.OverwriteDocker, req.OverwritePort, autoStart, &res); err != nil {
		return res, err
	}
	serverHost, autoDetected := e.resolveServerHost(ctx, req.Domain)
	if autoDetected {
		res.Stages = append(res.Stages, StageReport{
			Stage:   "detect-ip",
			Status:  "done",
			Message: "Auto-detected public VPS IP: " + serverHost,
		})
	}
	proxySNI := strings.TrimSpace(req.SNI)
	if proxySNI == "" {
		proxySNI = "www.microsoft.com"
	}
	port := req.Port
	if port <= 0 {
		port = 443
	}
	appDom := strings.TrimSpace(req.AppDomain)
	if appDom != "" && strings.EqualFold(proxySNI, appDom) {
		return res, fmt.Errorf("hybrid-443 requires distinct domains for proxy SNI (%s) and web app domain (%s)", proxySNI, appDom)
	}

	if e.portMgr != nil {
		if locked, ok := e.portMgr.CheckDomainLock(port, "tcp", proxySNI, ""); ok {
			return res, fmt.Errorf("domain lock conflict on %d/tcp for proxy SNI %q: already bound to %s (%s -> %s)", port, proxySNI, locked.ID, locked.TargetType, locked.Target)
		}
		if appDom != "" {
			if locked, ok := e.portMgr.CheckDomainLock(port, "tcp", appDom, ""); ok {
				return res, fmt.Errorf("domain lock conflict on %d/tcp for app domain %q: already bound to %s (%s -> %s)", port, appDom, locked.ID, locked.TargetType, locked.Target)
			}
		}
	}
	if conflict := e.findBypassSNIConflict(port, proxySNI); conflict != "" {
		return res, fmt.Errorf("domain lock conflict on %d/tcp for proxy SNI %q: already used by direct container %q", port, proxySNI, conflict)
	}
	if appDom != "" {
		if conflict := e.findBypassSNIConflict(port, appDom); conflict != "" {
			return res, fmt.Errorf("domain lock conflict on %d/tcp for app domain %q: already used by direct container %q", port, appDom, conflict)
		}
	}

	privKey, pubKey, err := GenerateX25519KeyPair()
	if err != nil {
		return res, err
	}
	uuid := strings.TrimSpace(req.CustomUUID)
	if uuid != "" {
		if !config.IsValidUUID(uuid) {
			return res, fmt.Errorf("invalid custom UUID %q", uuid)
		}
	} else {
		uuid = config.RandomUUID()
	}
	shortID := config.RandomHex(4)

	const internalPort = 8443
	xrayCfg := map[string]any{
		"log": map[string]any{"loglevel": "warning"},
		"inbounds": []map[string]any{
			{
				"tag":      "vless-reality-in",
				"port":     internalPort,
				"protocol": "vless",
				"settings": map[string]any{
					"clients":    []map[string]any{{"id": uuid, "flow": "xtls-rprx-vision"}},
					"decryption": "none",
				},
				"streamSettings": map[string]any{
					"network":  "tcp",
					"security": "reality",
					"realitySettings": map[string]any{
						"show":        false,
						"dest":        proxySNI + ":443",
						"xver":        0,
						"serverNames": []string{proxySNI},
						"privateKey":  privKey,
						"shortIds":    []string{shortID},
					},
				},
			},
		},
		"outbounds": []map[string]any{
			{"protocol": "freedom", "tag": "direct"},
			{"protocol": "blackhole", "tag": "block"},
		},
		"routing": map[string]any{
			"domainStrategy": "IPIfNonMatch",
			"rules": []map[string]any{
				{"type": "field", "ip": []string{"geoip:private", "geoip:cn"}, "outboundTag": "block"},
				{"type": "field", "domain": []string{"geosite:cn"}, "outboundTag": "block"},
			},
		},
	}
	rawCfg, _ := json.MarshalIndent(xrayCfg, "", "  ")

	xrayInst, err := e.orch.CreateInstance(docker.CreateInstanceRequest{
		Name:         "hybrid-xray-" + config.RandomHex(2),
		ModuleID:     "xray",
		ServerID:     req.ServerID,
		InternalPort: internalPort,
		Ports:        []model.PortMapping{},
		Files:        map[string]string{"config.json": string(rawCfg) + "\n"},
	})
	if err != nil {
		return res, err
	}
	xrayInst.InternalPort = internalPort
	xrayInst.BlueprintID = "hybrid-443"
	_ = e.store.UpsertInstance(xrayInst)
	res.Instances = append(res.Instances, xrayInst)
	res.Stages = append(res.Stages, StageReport{
		Stage:   "scaffold-proxy",
		Status:  "done",
		Message: fmt.Sprintf("Created internal-only Xray REALITY slot %s on umbramux-net:%d (SNI=%s)", xrayInst.ID, internalPort, proxySNI),
	})

	node := model.ProxyNode{
		ID:          "node-" + config.RandomHex(4),
		InstanceID:  xrayInst.ID,
		Tag:         "UMX-HYBRID443-" + xrayInst.ID,
		Protocol:    "vless",
		Address:     serverHost,
		Port:        port,
		UUID:        uuid,
		Flow:        "xtls-rprx-vision",
		Network:     "tcp",
		Security:    "reality",
		SNI:         proxySNI,
		PublicKey:   pubKey,
		ShortID:     shortID,
		Fingerprint: "chrome",
	}
	_ = e.store.UpsertNode(node)
	res.Nodes = append(res.Nodes, node)

	if e.portMgr != nil {
		proxyRule := model.PortRule{
			Name:       "hybrid-proxy-l4-" + xrayInst.ID,
			Enabled:    true,
			Priority:   10,
			SNI:        proxySNI,
			TargetType: "instance",
			Target:     fmt.Sprintf("%s:%d", xrayInst.ID, internalPort),
		}

		if _, err := e.portMgr.EnsureManagedPortRule(ctx, port, "tcp", proxyRule, false); err != nil {
			_ = e.orch.Remove(ctx, xrayInst.ID, true)
			return res, fmt.Errorf("bind hybrid proxy rule (rolled back %s): %w", xrayInst.ID, err)
		}
		res.PortRules = append(res.PortRules, proxyRule)

		if appDom != "" {
			appInst := strings.TrimSpace(req.AppInstanceID)
			appPort := req.AppPort
			midTargetType := "webroot"
			midTarget := ""
			outerTarget := "mid-nginx"
			outerTargetType := "mid_nginx"
			if appInst != "" {
				if appPort <= 0 {
					appPort = 80
				}
				if strings.HasPrefix(appInst, "http://") || strings.HasPrefix(appInst, "https://") {
					midTargetType = "internal_http"
					midTarget = appInst
				} else if strings.Contains(appInst, ":") {
					midTargetType = "instance"
					midTarget = appInst
				} else {
					midTargetType = "instance"
					midTarget = fmt.Sprintf("%s:%d", appInst, appPort)
				}
				outerTargetType = "https_proxy"
				outerTarget = midTarget
			} else if appPort > 0 {

				midTargetType = "internal_http"
				midTarget = fmt.Sprintf("http://host.docker.internal:%d", appPort)
				outerTargetType = "https_proxy"
				outerTarget = midTarget
			}
			appRuleID := "pr-hybrid-app-" + config.RandomHex(3)
			appRule := model.PortRule{
				ID:         appRuleID,
				Name:       "hybrid-webapp-l7-" + appDom,
				Enabled:    true,
				Priority:   20,
				SNI:        appDom,
				HTTPHost:   appDom,
				CertDomain: appDom,
				TargetType: outerTargetType,
				Target:     outerTarget,
			}
			if _, err := e.portMgr.AddRule(port, "tcp", appRule); err != nil {
				_ = e.orch.Remove(ctx, xrayInst.ID, true)
				return res, fmt.Errorf("bind hybrid app rule (rolled back %s): %w", xrayInst.ID, err)
			}
			res.PortRules = append(res.PortRules, appRule)

			if _, midErr := e.portMgr.AddMidNginxRoute(ctx, model.MidNginxRoute{
				Domain:     appDom,
				CertDomain: appDom,
				HTTPPath:   "/",
				TargetType: midTargetType,
				Target:     midTarget,
				EnableWS:   true,
				Enabled:    true,
				Notes:      "auto-created by hybrid-443 blueprint",
			}, false, false); midErr != nil {
				_, _ = e.portMgr.DeleteRule(port, "tcp", appRuleID)
				_ = e.orch.Remove(ctx, xrayInst.ID, true)
				return res, fmt.Errorf("register mid-nginx vhost for %s (rolled back %s): %w", appDom, xrayInst.ID, midErr)
			}
		}

		res.Stages = append(res.Stages, StageReport{
			Stage:   "port-manager-rules",
			Status:  "done",
			Message: fmt.Sprintf("Configured TCP %d dual-layer rules (%d rule(s)) on Super Port Manager", port, len(res.PortRules)),
		})
	}

	e.maybeStart(ctx, autoStart, xrayInst.ID, &res)
	if autoStart && e.portMgr != nil {
		if applyRes, aErr := e.portMgr.Apply(ctx, true, true); aErr != nil {
			res.Stages = append(res.Stages, StageReport{Stage: "port-gateway-apply", Status: "failed", Message: aErr.Error()})
		} else {
			res.Stages = append(res.Stages, StageReport{
				Stage:   "port-gateway-apply",
				Status:  "done",
				Message: fmt.Sprintf("Super Port Manager (%s) validated (valid=%v) and reloaded", applyRes.Engine, applyRes.Validation.Valid),
			})
		}
	}
	e.refreshResultInstances(&res)
	return res, nil
}

func (e *Engine) applyWireGuardVPN(ctx context.Context, req model.RecipeDeployRequest, autoStart bool, res DeployResult) (DeployResult, error) {
	serverHost, autoDetected := e.resolveServerHost(ctx, req.Domain)
	if autoDetected {
		res.Stages = append(res.Stages, StageReport{
			Stage:   "detect-ip",
			Status:  "done",
			Message: "Auto-detected public VPS IP: " + serverHost,
		})
	}
	port := req.Port
	if port <= 0 {
		port = 51820
	}
	conflictRep := e.preflightTarget(conflictTarget{
		InstanceName: strings.TrimSpace(req.NodeName),
		Ports:        []portCheckSpec{{Port: port, Protocol: "udp", SupportsUDPMux: true}},
	})
	if err := e.resolveConflicts(ctx, conflictRep, req.OverwriteDocker, req.OverwritePort, autoStart, &res); err != nil {
		return res, err
	}
	udpManaged := e.isUDPPortManaged(port)
	wgPorts := []model.PortMapping{{HostPort: port, ContainerPort: 51820, Protocol: "udp"}}
	if udpManaged {
		wgPorts = []model.PortMapping{}
	}
	wgInst, err := e.orch.CreateInstance(docker.CreateInstanceRequest{
		Name:         pickInstanceName(req.NodeName, "wg"),
		ModuleID:     "wireguard",
		PinnedTag:    strings.TrimSpace(req.PinnedTag),
		ServerID:     req.ServerID,
		InternalPort: 51820,
		Ports:        wgPorts,
		Env: map[string]string{
			"SERVERURL":  serverHost,
			"SERVERPORT": fmt.Sprintf("%d", port),
			"PEERS":      "3",
		},
	})
	if err != nil {
		return res, err
	}
	wgInst.BlueprintID = "wireguard-vpn"
	_ = e.store.UpsertInstance(wgInst)
	res.Instances = append(res.Instances, wgInst)
	res.Stages = append(res.Stages, StageReport{
		Stage:   "scaffold",
		Status:  "done",
		Message: fmt.Sprintf("Created native WireGuard VPN container %s (UDP %d, 3 peers auto-generated in ./config/peer*/)", wgInst.ID, port),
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

func (e *Engine) tagBlueprintInstances(insts []model.Instance, blueprintID string) {
	for _, inst := range insts {
		if stored, ok := e.store.GetInstance(inst.ID); ok {
			stored.BlueprintID = blueprintID
			_ = e.store.UpsertInstance(stored)
		}
	}
}
