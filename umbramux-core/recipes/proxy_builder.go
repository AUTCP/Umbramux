package recipes

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/portmgr"
)

type DeployConflictError struct {
	Report model.DeployConflictReport
	Msg    string
}

func (e *DeployConflictError) Error() string {
	if strings.TrimSpace(e.Msg) != "" {
		return e.Msg
	}
	if strings.TrimSpace(e.Report.Summary) != "" {
		return e.Report.Summary
	}
	return fmt.Sprintf("deploy conflict on %d/%s", e.Report.TargetPort, e.Report.TargetProtocol)
}

type portCheckSpec struct {
	Port           int
	Protocol       string
	SNI            string
	SupportsSNIMux bool
	SupportsUDPMux bool
}

type conflictTarget struct {
	InstanceName string
	Ports        []portCheckSpec
	HopStart     int
	HopEnd       int
}

func (e *Engine) lookupProxyKernelProtocol(kernelID, protocolID string) (model.ProxyKernelSpec, model.ProxyProtocolSpec, error) {
	_, k, p, err := e.lookupProxyAdapter(kernelID, protocolID)
	return k, p, err
}

func (e *Engine) PreflightDeploy(req model.RecipeDeployRequest) model.DeployConflictReport {
	id := strings.ToLower(strings.TrimSpace(req.RecipeID))
	target := conflictTarget{InstanceName: strings.TrimSpace(req.NodeName)}
	switch id {
	case "vvr":
		port := req.Port
		if port <= 0 {
			port = 443
		}
		sni := strings.TrimSpace(req.SNI)
		if sni == "" {
			sni = strings.TrimSpace(req.CamouflageSite)
		}
		if sni == "" {
			sni = "www.microsoft.com"
		}
		target.Ports = []portCheckSpec{{Port: port, Protocol: "tcp", SNI: sni, SupportsSNIMux: true}}
	case "vvt":
		port := req.Port
		if port <= 0 {
			port = 443
		}
		sni := strings.TrimSpace(req.SNI)
		if sni == "" {
			sni = strings.TrimSpace(req.Domain)
		}
		if sni == "" {
			sni = e.cachedPublicIPOrPlaceholder()
		}
		target.Ports = []portCheckSpec{{Port: port, Protocol: "tcp", SNI: sni, SupportsSNIMux: true}}
	case "hy2":
		port := req.Port
		if port <= 0 {
			port = 443
		}
		target.Ports = []portCheckSpec{{Port: port, Protocol: "udp", SupportsUDPMux: true}}
	case "hy2-hop", "hy2_hop":
		port := req.Port
		if port <= 0 {
			port = 443
		}
		hs := req.HopStartPort
		he := req.HopEndPort
		if hs <= 0 {
			hs = 20000
		}
		if he <= 0 {
			he = 50000
		}
		target.Ports = []portCheckSpec{{Port: port, Protocol: "udp", SupportsUDPMux: true}}
		target.HopStart = hs
		target.HopEnd = he
	case "vvr-hy2-hop":
		port := req.Port
		if port <= 0 {
			port = 443
		}
		sni := strings.TrimSpace(req.SNI)
		if sni == "" {
			sni = "www.microsoft.com"
		}
		hs := req.HopStartPort
		he := req.HopEndPort
		if hs <= 0 {
			hs = 20000
		}
		if he <= 0 {
			he = 50000
		}
		target.Ports = []portCheckSpec{
			{Port: port, Protocol: "tcp", SNI: sni, SupportsSNIMux: true},
			{Port: port, Protocol: "udp", SupportsUDPMux: true},
		}
		target.HopStart = hs
		target.HopEnd = he
	case "hybrid-443":
		port := req.Port
		if port <= 0 {
			port = 443
		}
		sni := strings.TrimSpace(req.SNI)
		if sni == "" {
			sni = "www.microsoft.com"
		}
		target.Ports = []portCheckSpec{{Port: port, Protocol: "tcp", SNI: sni, SupportsSNIMux: true}}
		if appDom := strings.TrimSpace(req.AppDomain); appDom != "" {
			target.Ports = append(target.Ports, portCheckSpec{Port: port, Protocol: "tcp", SNI: appDom, SupportsSNIMux: true})
		}
	case "wireguard-vpn", "wireguard":
		port := req.Port
		if port <= 0 {
			port = 51820
		}
		target.Ports = []portCheckSpec{{Port: port, Protocol: "udp", SupportsUDPMux: true}}
	case "web2":
		port := req.Port
		if port <= 0 {
			port = 80
		}
		target.Ports = []portCheckSpec{{Port: port, Protocol: "tcp"}}
	}
	return e.preflightTarget(target)
}

func (e *Engine) PreflightProxyBuild(req model.ProxyBuildRequest) model.DeployConflictReport {
	_, protoSpec, err := e.lookupProxyKernelProtocol(req.Kernel, req.ProtocolID)
	if err != nil {
		return model.DeployConflictReport{Summary: err.Error()}
	}
	port := req.Port
	if port <= 0 {
		port = protoSpec.DefaultPort
	}
	sni := strings.TrimSpace(req.SNI)
	if sni == "" {
		if protoSpec.Security == "reality" {
			sni = strings.TrimSpace(req.CamouflageSite)
			if sni == "" {
				sni = "www.microsoft.com"
			}
		} else if protoSpec.NeedsCert {
			sni = strings.TrimSpace(req.Domain)
		}
	}
	target := conflictTarget{InstanceName: strings.TrimSpace(req.NodeName)}
	switch protoSpec.Transport {
	case "tcp":
		supportsMux := protoSpec.Security == "reality" || protoSpec.Security == "tls"
		if supportsMux && sni == "" {
			sni = e.cachedPublicIPOrPlaceholder()
		}
		target.Ports = []portCheckSpec{{Port: port, Protocol: "tcp", SNI: sni, SupportsSNIMux: supportsMux}}
	case "udp":
		target.Ports = []portCheckSpec{{Port: port, Protocol: "udp", SNI: sni, SupportsUDPMux: true}}
		if protoSpec.SupportsHopping && req.EnableHopping {
			hs, he := req.HopStartPort, req.HopEndPort
			if hs <= 0 {
				hs = 20000
			}
			if he <= 0 {
				he = 50000
			}
			target.HopStart = hs
			target.HopEnd = he
		}
	case "tcp+udp":
		target.Ports = []portCheckSpec{
			{Port: port, Protocol: "tcp"},
			{Port: port, Protocol: "udp"},
		}
	}
	return e.preflightTarget(target)
}

func (e *Engine) preflightTarget(target conflictTarget) model.DeployConflictReport {
	rep := model.DeployConflictReport{}
	if len(target.Ports) > 0 {
		rep.TargetPort = target.Ports[0].Port
		rep.TargetProtocol = target.Ports[0].Protocol
		rep.TargetSNI = target.Ports[0].SNI
	}
	seenDocker := map[string]bool{}
	seenPortKey := map[string]bool{}
	addDocker := func(item model.DockerConflictItem) {
		key := item.InstanceID + "|" + item.Reason
		if item.InstanceID == "" || seenDocker[key] {
			return
		}
		seenDocker[key] = true
		rep.DockerConflicts = append(rep.DockerConflicts, item)
	}
	addPort := func(item model.PortConflictItem) {
		key := fmt.Sprintf("%d|%s|%s|%s|%s|%s", item.Port, item.Protocol, item.RuleID, item.SNI, item.Target, item.Reason)
		if seenPortKey[key] {
			return
		}
		seenPortKey[key] = true
		rep.PortConflicts = append(rep.PortConflicts, item)
	}

	if rawName := strings.TrimSpace(target.InstanceName); rawName != "" {
		cleanName := sanitizeCustomName(rawName)
		if inst, ok := e.store.GetInstance(cleanName); ok {
			rep.HasConflicts = true
			rep.RequiresDockerChoice = true
			addDocker(model.DockerConflictItem{
				InstanceID: inst.ID,
				ModuleID:   inst.ModuleID,
				Status:     string(inst.Status),
				Reason:     "instance_name_exists",
				Detail:     fmt.Sprintf("Instance name %q already exists (module %s, status %s)", inst.ID, inst.ModuleID, inst.Status),
			})
		}
	}

	allInstances := e.store.ListInstances()

	for _, pc := range target.Ports {
		if pc.Port <= 0 {
			continue
		}
		proto := strings.ToLower(strings.TrimSpace(pc.Protocol))
		if proto == "" {
			proto = "tcp"
		}
		if proto == "tcp" {
			if pc.SupportsSNIMux {
				sni := strings.TrimSpace(pc.SNI)
				if sni != "" && e.portMgr != nil {
					if locked, isLocked := e.portMgr.CheckDomainLock(pc.Port, "tcp", sni, ""); isLocked {
						rep.HasConflicts = true
						rep.RequiresPortChoice = true
						addPort(model.PortConflictItem{
							Port:       pc.Port,
							Protocol:   "tcp",
							RuleID:     locked.ID,
							RuleName:   locked.Name,
							SNI:        sni,
							TargetType: locked.TargetType,
							Target:     locked.Target,
							Reason:     "sni_domain_locked",
							Detail:     fmt.Sprintf("SNI domain %q on %d/tcp is exclusively locked by rule %s (%s -> %s)", sni, pc.Port, locked.ID, locked.TargetType, locked.Target),
						})
						if targetInstID := extractRuleTargetInstanceID(locked.Target); targetInstID != "" {
							if inst, ok := e.store.GetInstance(targetInstID); ok && inst.ID != portmgr.GatewayInstanceID && inst.ID != portmgr.MidNginxInstanceID {
								rep.RequiresDockerChoice = true
								addDocker(model.DockerConflictItem{
									InstanceID: inst.ID,
									ModuleID:   inst.ModuleID,
									Status:     string(inst.Status),
									Reason:     "sni_rule_target",
									Detail:     fmt.Sprintf("Rule %s points to existing container %s (%s)", locked.ID, inst.ID, inst.ModuleID),
								})
							}
						}
					}
				}
				if sni != "" {
					if conflictInst := e.findBypassSNIConflict(pc.Port, sni); conflictInst != "" {
						rep.HasConflicts = true
						rep.RequiresDockerChoice = true
						rep.RequiresPortChoice = true
						modID := ""
						st := ""
						if inst, ok := e.store.GetInstance(conflictInst); ok {
							modID = inst.ModuleID
							st = string(inst.Status)
						}
						addDocker(model.DockerConflictItem{
							InstanceID: conflictInst,
							ModuleID:   modID,
							Status:     st,
							Reason:     "sni_conflict",
							Detail:     fmt.Sprintf("Container %s directly occupies %d/tcp with the same SNI %q", conflictInst, pc.Port, sni),
						})
						addPort(model.PortConflictItem{
							Port:       pc.Port,
							Protocol:   "tcp",
							SNI:        sni,
							TargetType: "instance",
							Target:     conflictInst,
							Reason:     "direct_port_occupied",
							Detail:     fmt.Sprintf("Port %d/tcp is directly occupied by container %s (SNI=%s)", pc.Port, conflictInst, sni),
						})
					}
				}
				if !rep.HasConflicts && e.isTCPPortSharedOrBusy(pc.Port) {
					rep.CanCoexistViaPortMgr = true
				}
			} else {

				for _, inst := range allInstances {
					if !inst.Enabled || inst.ID == portmgr.GatewayInstanceID {
						continue
					}
					for _, pm := range inst.Ports {
						if pm.HostPort == pc.Port && (pm.Protocol == "" || pm.Protocol == "tcp" || pm.Protocol == "tcp+udp") {
							rep.HasConflicts = true
							rep.RequiresDockerChoice = true
							rep.RequiresPortChoice = true
							addDocker(model.DockerConflictItem{
								InstanceID: inst.ID,
								ModuleID:   inst.ModuleID,
								Status:     string(inst.Status),
								Reason:     "port_occupied",
								Detail:     fmt.Sprintf("Container %s (%s) directly occupies TCP port %d", inst.ID, inst.ModuleID, pc.Port),
							})
							addPort(model.PortConflictItem{
								Port:       pc.Port,
								Protocol:   "tcp",
								TargetType: "instance",
								Target:     inst.ID,
								Reason:     "direct_port_occupied",
								Detail:     fmt.Sprintf("TCP port %d is occupied by container %s", pc.Port, inst.ID),
							})
						}
					}
				}
				if e.portMgr != nil {
					if pol, ok := e.store.GetPortPolicy(pc.Port, "tcp"); ok && !model.IsDirectPortMode(pol.Mode) {
						rep.HasConflicts = true
						rep.RequiresPortChoice = true
						addPort(model.PortConflictItem{
							Port:     pc.Port,
							Protocol: "tcp",
							Reason:   "tcp_port_policy_exists",
							Detail:   fmt.Sprintf("TCP port %d is managed by Outer Port Manager (%s mode); non-SNI protocol cannot share it directly", pc.Port, pol.Mode),
						})
					}
				}
			}
		}

		if proto == "udp" {
			udpManaged := false
			if e.portMgr != nil {
				if pol, ok := e.store.GetPortPolicy(pc.Port, "udp"); ok && !model.IsDirectPortMode(pol.Mode) {
					udpManaged = true
					hasEnabledUDPRule := false
					for _, r := range pol.Rules {
						if !r.Enabled {
							continue
						}
						hasEnabledUDPRule = true
						rep.HasConflicts = true
						rep.RequiresPortChoice = true
						addPort(model.PortConflictItem{
							Port:       pc.Port,
							Protocol:   "udp",
							RuleID:     r.ID,
							RuleName:   r.Name,
							TargetType: r.TargetType,
							Target:     r.Target,
							Reason:     "udp_port_rule_exists",
							Detail:     fmt.Sprintf("UDP port %d already has managed rule %s (%s -> %s)", pc.Port, r.ID, r.TargetType, r.Target),
						})
						if tid := extractRuleTargetInstanceID(r.Target); tid != "" {
							if inst, ok := e.store.GetInstance(tid); ok {
								rep.RequiresDockerChoice = true
								addDocker(model.DockerConflictItem{
									InstanceID: inst.ID,
									ModuleID:   inst.ModuleID,
									Status:     string(inst.Status),
									Reason:     "port_occupied",
									Detail:     fmt.Sprintf("UDP %d rule targets existing container %s (%s)", pc.Port, inst.ID, inst.ModuleID),
								})
							}
						}
					}
					if !pc.SupportsUDPMux && !hasEnabledUDPRule {
						rep.HasConflicts = true
						rep.RequiresPortChoice = true
						addPort(model.PortConflictItem{
							Port:     pc.Port,
							Protocol: "udp",
							Reason:   "udp_port_policy_exists",
							Detail:   fmt.Sprintf("UDP port %d is managed by Outer Port Manager (%s mode); switch back to direct mode before direct binding", pc.Port, pol.Mode),
						})
					}
				}
			}
			if !udpManaged {
				for _, inst := range allInstances {
					if !inst.Enabled || inst.ID == portmgr.GatewayInstanceID {
						continue
					}
					for _, pm := range inst.Ports {
						if pm.HostPort == pc.Port && (pm.Protocol == "udp" || pm.Protocol == "tcp+udp") {
							rep.HasConflicts = true
							rep.RequiresDockerChoice = true
							rep.RequiresPortChoice = true
							addDocker(model.DockerConflictItem{
								InstanceID: inst.ID,
								ModuleID:   inst.ModuleID,
								Status:     string(inst.Status),
								Reason:     "port_occupied",
								Detail:     fmt.Sprintf("Container %s (%s) already occupies UDP port %d", inst.ID, inst.ModuleID, pc.Port),
							})
							addPort(model.PortConflictItem{
								Port:       pc.Port,
								Protocol:   "udp",
								TargetType: "instance",
								Target:     inst.ID,
								Reason:     "direct_port_occupied",
								Detail:     fmt.Sprintf("UDP port %d is directly occupied by container %s", pc.Port, inst.ID),
							})
						}
					}
				}
			}
		}
	}

	if target.HopStart > 0 && target.HopEnd > 0 && e.portMgr != nil {
		for _, hr := range e.portMgr.ListPortHopping() {
			if !hr.Enabled {
				continue
			}
			if hr.StartPort <= target.HopEnd && target.HopStart <= hr.EndPort {
				rep.HasConflicts = true
				rep.RequiresPortChoice = true
				addPort(model.PortConflictItem{
					Port:     hr.StartPort,
					Protocol: "udp",
					RuleID:   hr.ID,
					RuleName: hr.Name,
					Target:   hr.InstanceID,
					Reason:   "port_hopping_overlap",
					Detail:   fmt.Sprintf("UDP hopping range %d-%d overlaps existing rule %s (%d-%d -> %d)", target.HopStart, target.HopEnd, hr.ID, hr.StartPort, hr.EndPort, hr.TargetPort),
				})
				if hr.InstanceID != "" {
					if inst, ok := e.store.GetInstance(hr.InstanceID); ok {
						rep.RequiresDockerChoice = true
						addDocker(model.DockerConflictItem{
							InstanceID: inst.ID,
							ModuleID:   inst.ModuleID,
							Status:     string(inst.Status),
							Reason:     "port_occupied",
							Detail:     fmt.Sprintf("Existing UDP hopping rule %s is bound to container %s", hr.ID, inst.ID),
						})
					}
				}
			}
		}
	}

	if rep.HasConflicts {
		rep.Summary = fmt.Sprintf("Detected %d Docker container conflict(s) and %d port/rule conflict(s); confirm overwrite options before proceeding.", len(rep.DockerConflicts), len(rep.PortConflicts))
	} else if rep.CanCoexistViaPortMgr {
		rep.Summary = fmt.Sprintf("TCP port %d already hosts another instance; distinct SNI allows automatic coexistence via Outer Port Manager without overwriting.", rep.TargetPort)
	}
	return rep
}

func (e *Engine) resolveConflicts(ctx context.Context, report model.DeployConflictReport, overwriteDocker, overwritePort, autoStart bool, res *DeployResult) error {
	if !report.HasConflicts {
		return nil
	}

	for _, dc := range report.DockerConflicts {
		if dc.Reason == "instance_name_exists" && !overwriteDocker {
			return &DeployConflictError{
				Report: report,
				Msg:    fmt.Sprintf("instance name conflict: container %q already exists; enable overwrite_docker or choose a different name", dc.InstanceID),
			}
		}
	}
	for _, pc := range report.PortConflicts {
		switch pc.Reason {
		case "sni_domain_locked":
			if !overwritePort {
				return &DeployConflictError{
					Report: report,
					Msg:    fmt.Sprintf("domain lock conflict on %d/tcp: SNI %q is already bound to %s (%s -> %s); enable overwrite_port or choose another SNI", pc.Port, pc.SNI, pc.RuleID, pc.TargetType, pc.Target),
				}
			}
		case "udp_port_rule_exists":
			if !overwritePort {
				return &DeployConflictError{
					Report: report,
					Msg:    fmt.Sprintf("UDP port %d is already occupied by port rule %s (%s -> %s); enable overwrite_port or choose another UDP port", pc.Port, pc.RuleID, pc.TargetType, pc.Target),
				}
			}
		case "port_hopping_overlap":
			if !overwritePort {
				return &DeployConflictError{
					Report: report,
					Msg:    fmt.Sprintf("UDP port hopping overlap with existing rule %s; enable overwrite_port or use a non-overlapping range", pc.RuleID),
				}
			}
		case "tcp_port_policy_exists":
			if !overwritePort {
				return &DeployConflictError{
					Report: report,
					Msg:    fmt.Sprintf("TCP port %d is already managed by Outer Port Manager; choose another port or enable overwrite_port", pc.Port),
				}
			}
		case "udp_port_policy_exists":
			if !overwritePort {
				return &DeployConflictError{
					Report: report,
					Msg:    fmt.Sprintf("UDP port %d is already managed by Outer Port Manager; choose another port or enable overwrite_port", pc.Port),
				}
			}
		case "direct_port_occupied":
			if !overwriteDocker && !overwritePort {
				if pc.Protocol == "udp" {
					return &DeployConflictError{
						Report: report,
						Msg:    fmt.Sprintf("UDP port %d is already occupied by container %q; enable overwrite_docker/overwrite_port or use a different UDP port", pc.Port, pc.Target),
					}
				}
				return &DeployConflictError{
					Report: report,
					Msg:    fmt.Sprintf("domain lock conflict on %d/tcp: SNI %q is already used by existing container %q; enable overwrite_docker/overwrite_port or choose a different SNI", pc.Port, pc.SNI, pc.Target),
				}
			}
		}
	}

	removedDocker := map[string]bool{}
	if overwriteDocker {
		for _, dc := range report.DockerConflicts {
			if dc.InstanceID == "" || removedDocker[dc.InstanceID] {
				continue
			}
			if dc.InstanceID == portmgr.GatewayInstanceID || dc.InstanceID == portmgr.MidNginxInstanceID {
				continue
			}
			if err := e.orch.Remove(ctx, dc.InstanceID, true); err != nil {
				return fmt.Errorf("overwrite docker instance %q failed: %w", dc.InstanceID, err)
			}
			removedDocker[dc.InstanceID] = true
			res.Stages = append(res.Stages, StageReport{
				Stage:   "overwrite-docker",
				Status:  "done",
				Message: fmt.Sprintf("Removed conflicting Docker instance %s (%s)", dc.InstanceID, dc.Reason),
			})
		}
	}

	if overwritePort && e.portMgr != nil {
		portTouched := false
		for _, pc := range report.PortConflicts {
			switch pc.Reason {
			case "port_hopping_overlap":
				if pc.RuleID != "" {
					if err := e.portMgr.DeletePortHopping(ctx, pc.RuleID, autoStart); err != nil && !strings.Contains(err.Error(), "not found") {
						return fmt.Errorf("remove overlapping UDP hopping rule %s: %w", pc.RuleID, err)
					}
					portTouched = true
					res.Stages = append(res.Stages, StageReport{
						Stage:   "overwrite-port",
						Status:  "done",
						Message: fmt.Sprintf("Removed overlapping UDP hopping rule %s", pc.RuleID),
					})
				}
			case "sni_domain_locked", "udp_port_rule_exists":
				if pc.RuleID != "" {
					if _, err := e.portMgr.DeleteRule(pc.Port, pc.Protocol, pc.RuleID); err != nil && !strings.Contains(err.Error(), "not found") {
						return fmt.Errorf("overwrite %d/%s port rule %s: %w", pc.Port, pc.Protocol, pc.RuleID, err)
					}
					portTouched = true
					res.Stages = append(res.Stages, StageReport{
						Stage:   "overwrite-port",
						Status:  "done",
						Message: fmt.Sprintf("Overwrote conflicting %d/%s port rule %s", pc.Port, pc.Protocol, pc.RuleID),
					})
				}
			case "tcp_port_policy_exists":
				if _, err := e.portMgr.SetPortMode(pc.Port, "tcp", model.PortModeDirect, "", "", "", false); err != nil {
					return fmt.Errorf("switch %d/tcp back to direct mode: %w", pc.Port, err)
				}
				portTouched = true
				res.Stages = append(res.Stages, StageReport{
					Stage:   "overwrite-port",
					Status:  "done",
					Message: fmt.Sprintf("Switched %d/tcp port policy back to direct mode", pc.Port),
				})
			case "udp_port_policy_exists":
				if _, err := e.portMgr.SetPortMode(pc.Port, "udp", model.PortModeDirect, "", "", "", false); err != nil {
					return fmt.Errorf("switch %d/udp back to direct mode: %w", pc.Port, err)
				}
				portTouched = true
				res.Stages = append(res.Stages, StageReport{
					Stage:   "overwrite-port",
					Status:  "done",
					Message: fmt.Sprintf("Switched %d/udp port policy back to direct mode", pc.Port),
				})
			case "direct_port_occupied":
				if pc.Target != "" && !removedDocker[pc.Target] {
					if err := e.portMgr.ReleaseInstanceHostPort(ctx, pc.Target, pc.Port, pc.Protocol, autoStart); err != nil {
						return fmt.Errorf("release %d/%s from %s: %w", pc.Port, pc.Protocol, pc.Target, err)
					}
					portTouched = true
					res.Stages = append(res.Stages, StageReport{
						Stage:   "overwrite-port",
						Status:  "done",
						Message: fmt.Sprintf("Detached host %d/%s binding from %s (container files preserved)", pc.Port, pc.Protocol, pc.Target),
					})
				}
			}
		}
		if portTouched && autoStart {
			_ = e.portMgr.SyncOuterRouter(ctx)
		}
	}
	return nil
}

func (e *Engine) BuildProxy(ctx context.Context, req model.ProxyBuildRequest, autoStart bool) (DeployResult, error) {
	ad, kernelSpec, protoSpec, err := e.lookupProxyAdapter(req.Kernel, req.ProtocolID)
	if err != nil {
		return DeployResult{}, err
	}
	if err := ad.Validate(req, protoSpec); err != nil {
		return DeployResult{}, err
	}
	res := DeployResult{
		RecipeID:   fmt.Sprintf("proxy:%s:%s", kernelSpec.ID, protoSpec.ID),
		DeployedAt: time.Now().UTC(),
	}

	report := e.PreflightProxyBuild(req)
	if err := e.resolveConflicts(ctx, report, req.OverwriteDocker, req.OverwritePort, autoStart, &res); err != nil {
		return res, err
	}
	built, err := ad.Build(ctx, e, req, protoSpec, autoStart, res)
	if err != nil {
		return built, err
	}
	e.saveResultProxyConfig(req, &built)
	return built, nil
}
