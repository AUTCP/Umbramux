package portmgr

import (
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/netutil"
)

type ActivePortSummary struct {
	Port            int                    `json:"port"`
	Protocol        string                 `json:"protocol"`
	Mode            model.PortTakeoverMode `json:"mode"`
	ListenerKind    string                 `json:"listener_kind"`
	Used            bool                   `json:"used"`
	Active          bool                   `json:"active"`
	HasPolicy       bool                   `json:"has_policy"`
	IsPanelPort     bool                   `json:"is_panel_port,omitempty"`
	ServiceCount    int                    `json:"service_count"`
	RuleCount       int                    `json:"rule_count"`
	MidRouteCount   int                    `json:"mid_route_count,omitempty"`
	HoppingCount    int                    `json:"hopping_count,omitempty"`
	ConflictCount   int                    `json:"conflict_count,omitempty"`
	Owners          []string               `json:"owners,omitempty"`
	HoppingRanges   []string               `json:"hopping_ranges,omitempty"`
	PreviewTags     []string               `json:"preview_tags,omitempty"`
	DefaultAction   string                 `json:"default_action,omitempty"`
	DefaultTarget   string                 `json:"default_target,omitempty"`
	ProbeMonitoring bool                   `json:"probe_monitoring"`
	SummaryLabel    string                 `json:"summary_label"`
}

type ActivePortsOverview struct {
	Ports          []ActivePortSummary `json:"ports"`
	UsedCount      int                 `json:"used_count"`
	IdleCount      int                 `json:"idle_count"`
	TotalConflicts int                 `json:"total_conflicts"`
	UnmappedCount  int                 `json:"unmapped_count"`
	OuterRouter    OuterRouterStatus   `json:"outer_router"`
}

type PortTopologyBranch struct {
	ID             string          `json:"id"`
	Kind           string          `json:"kind"`
	Priority       int             `json:"priority"`
	Enabled        bool            `json:"enabled"`
	RuleName       string          `json:"rule_name"`
	MatchLabel     string          `json:"match_label"`
	SNI            string          `json:"sni,omitempty"`
	HTTPPath       string          `json:"http_path,omitempty"`
	ALPN           string          `json:"alpn,omitempty"`
	TLSStage       string          `json:"tls_stage"`
	TLSLabel       string          `json:"tls_label"`
	CertID         string          `json:"cert_id,omitempty"`
	CertDomain     string          `json:"cert_domain,omitempty"`
	CertProvider   string          `json:"cert_provider,omitempty"`
	CertDaysLeft   int             `json:"cert_days_left,omitempty"`
	TargetType     string          `json:"target_type"`
	Target         string          `json:"target"`
	TargetLabel    string          `json:"target_label"`
	TargetCategory string          `json:"target_category"`
	BackendStatus  string          `json:"backend_status"`
	MidRouteID     string          `json:"mid_route_id,omitempty"`
	MidTarget      string          `json:"mid_target,omitempty"`
	FallbackTarget string          `json:"fallback_target,omitempty"`
	Rule           *model.PortRule `json:"rule,omitempty"`
}

type PortTopologyFallback struct {
	Action       string `json:"action"`
	Target       string `json:"target,omitempty"`
	Label        string `json:"label"`
	TargetStatus string `json:"target_status"`
}

type PortTopologyDetail struct {
	Summary      ActivePortSummary       `json:"summary"`
	Policy       model.PortPolicy        `json:"policy"`
	Branches     []PortTopologyBranch    `json:"branches"`
	Fallback     PortTopologyFallback    `json:"fallback"`
	MidRoutes    []model.MidNginxRoute   `json:"mid_routes,omitempty"`
	HoppingRules []model.PortHoppingRule `json:"hopping_rules,omitempty"`
	Conflicts    []PortConflict          `json:"conflicts,omitempty"`
	OuterRouter  OuterRouterStatus       `json:"outer_router"`
}

func (m *Manager) ActivePortsOverview(panelListenAddr string) ActivePortsOverview {
	policies := m.EnsureDefaultPolicies()
	instances := m.store.ListInstances()
	nodes := m.store.ListNodes()
	midRoutes := m.ListMidNginxRoutes()
	hopping := m.ListPortHopping()
	outerSt := m.OuterStatus()
	conflicts := m.detectConflictsWithStatus(policies, &outerSt)
	matrix := m.matrixWithSnapshot(policies, &outerSt, conflicts)

	panelPort := parseListenPort(panelListenAddr)

	type portKey struct {
		port  int
		proto string
	}
	byKey := make(map[portKey]*ActivePortSummary)
	policyByKey := make(map[portKey]model.PortPolicy)
	for _, p := range policies {
		policyByKey[portKey{port: p.Port, proto: p.Protocol}] = p
	}

	for _, me := range matrix {
		k := portKey{port: me.Port, proto: me.Protocol}
		s := &ActivePortSummary{
			Port:            me.Port,
			Protocol:        me.Protocol,
			Mode:            me.Mode,
			ListenerKind:    me.ListenerKind,
			Active:          me.HostPortActive,
			HasPolicy:       true,
			RuleCount:       me.RuleCount,
			ConflictCount:   len(me.Conflicts),
			Owners:          append([]string(nil), me.ActualOwners...),
			DefaultAction:   me.DefaultAction,
			DefaultTarget:   me.DefaultTarget,
			ProbeMonitoring: me.ProbeMonitoring,
		}
		if pol, ok := policyByKey[k]; ok {
			for _, r := range pol.Rules {
				if !r.Enabled {
					continue
				}
				dom := strings.TrimSpace(r.SNI)
				if dom == "" {
					dom = strings.TrimSpace(r.HTTPHost)
				}
				if dom != "" {
					s.PreviewTags = appendUniqueLimit(s.PreviewTags, dom, 4)
				} else if r.Name != "" {
					s.PreviewTags = appendUniqueLimit(s.PreviewTags, r.Name, 4)
				}
			}
		}
		byKey[k] = s
	}

	for _, inst := range instances {
		if !inst.Enabled || inst.ID == GatewayInstanceID {
			continue
		}
		for _, pm := range inst.Ports {
			if pm.HostPort <= 0 {
				continue
			}
			protos := expandPortProtocols(pm.Protocol)
			for _, pr := range protos {
				k := portKey{port: pm.HostPort, proto: pr}
				s, exists := byKey[k]
				if !exists {
					s = &ActivePortSummary{
						Port:         pm.HostPort,
						Protocol:     pr,
						Mode:         model.PortModeDirect,
						ListenerKind: "direct",
						Active:       inst.Status == model.StatusRunning || (pr == "tcp" && isTCPPortListening(pm.HostPort)),
						HasPolicy:    false,
					}
					byKey[k] = s
				}
				if !containsString(s.Owners, inst.ID) {
					s.Owners = append(s.Owners, inst.ID)
				}
				if inst.Status == model.StatusRunning {
					s.Active = true
				}
			}
		}
	}

	for _, hr := range hopping {
		if !hr.Enabled || hr.TargetPort <= 0 {
			continue
		}
		pr := strings.ToLower(strings.TrimSpace(hr.Protocol))
		if pr == "" {
			pr = "udp"
		}
		k := portKey{port: hr.TargetPort, proto: pr}
		s, exists := byKey[k]
		if !exists {
			s = &ActivePortSummary{
				Port:         hr.TargetPort,
				Protocol:     pr,
				Mode:         model.PortModeDirect,
				ListenerKind: "direct",
				Active:       hr.Applied,
			}
			byKey[k] = s
		}
		s.HoppingCount++
		rng := fmt.Sprintf("%d-%d", hr.StartPort, hr.EndPort)
		s.HoppingRanges = append(s.HoppingRanges, rng)
		s.PreviewTags = appendUniqueLimit(s.PreviewTags, "Hop "+rng, 4)
	}

	if panelPort > 0 {
		k := portKey{port: panelPort, proto: "tcp"}
		s, exists := byKey[k]
		if !exists {
			s = &ActivePortSummary{
				Port:         panelPort,
				Protocol:     "tcp",
				Mode:         model.PortModeDirect,
				ListenerKind: "panel",
				Active:       true,
				HasPolicy:    false,
			}
			byKey[k] = s
		}
		s.IsPanelPort = true
		s.Active = true
		if len(s.Owners) == 0 && model.IsDirectPortMode(s.Mode) {
			s.Owners = []string{"umbramux-core-panel"}
		}
		s.PreviewTags = appendUniqueLimit(s.PreviewTags, "Umbramux Panel", 4)
	}

	enabledMidCount := 0
	for _, mr := range midRoutes {
		if mr.Enabled {
			enabledMidCount++
		}
	}
	nodeSNIByInst := make(map[string]string)
	for _, n := range nodes {
		if n.InstanceID != "" && strings.TrimSpace(n.SNI) != "" && nodeSNIByInst[n.InstanceID] == "" {
			nodeSNIByInst[n.InstanceID] = strings.TrimSpace(n.SNI)
		}
	}

	out := make([]ActivePortSummary, 0, len(byKey))
	usedCount := 0
	idleCount := 0
	for _, s := range byKey {
		sort.Strings(s.Owners)
		if s.Port == 443 && s.Protocol == "tcp" {
			s.MidRouteCount = enabledMidCount
			for _, mr := range midRoutes {
				if mr.Enabled && strings.TrimSpace(mr.Domain) != "" {
					s.PreviewTags = appendUniqueLimit(s.PreviewTags, mr.Domain, 4)
				}
			}
		}
		for _, oid := range s.Owners {
			if sni := nodeSNIByInst[oid]; sni != "" {
				s.PreviewTags = appendUniqueLimit(s.PreviewTags, sni, 4)
			} else {
				s.PreviewTags = appendUniqueLimit(s.PreviewTags, oid, 4)
			}
		}

		if model.IsDirectPortMode(s.Mode) {
			s.ServiceCount = len(s.Owners)
			if s.ServiceCount == 0 && s.RuleCount > 0 {
				s.ServiceCount = s.RuleCount
			}
		} else {
			s.ServiceCount = s.RuleCount
			if s.ServiceCount == 0 {
				s.ServiceCount = len(s.Owners)
			}
		}

		s.Used = len(s.Owners) > 0 || s.RuleCount > 0 || s.MidRouteCount > 0 || s.HoppingCount > 0 || s.ConflictCount > 0 || !model.IsDirectPortMode(s.Mode) || s.IsPanelPort || s.Active
		s.SummaryLabel = buildPortSummaryLabel(*s)
		if s.Used {
			usedCount++
		} else {
			idleCount++
		}
		out = append(out, *s)
	}

	sort.Slice(out, func(i, j int) bool {
		pi := portSortWeight(out[i])
		pj := portSortWeight(out[j])
		if pi != pj {
			return pi < pj
		}
		if out[i].Port != out[j].Port {
			return out[i].Port < out[j].Port
		}
		return out[i].Protocol < out[j].Protocol
	})

	mappedInst := map[string]bool{}
	for _, p := range policies {
		if !model.IsDirectPortMode(p.Mode) {
			defAct := effectiveDefaultAction(p)
			if (defAct == "default_backend" || defAct == "instance") && strings.TrimSpace(p.DefaultTarget) != "" {
				mappedInst[extractInstID(p.DefaultTarget)] = true
			}
		}
		for _, r := range p.Rules {
			if !r.Enabled {
				continue
			}
			if strings.EqualFold(r.TargetType, "instance") {
				mappedInst[extractInstID(r.Target)] = true
			} else if strings.EqualFold(r.TargetType, "mid_nginx") || strings.EqualFold(r.TargetType, "https_proxy") || strings.EqualFold(r.TargetType, "camouflage_static") {
				mappedInst[MidNginxInstanceID] = true
			}
		}
	}
	for _, mr := range midRoutes {
		if mr.Enabled && strings.TrimSpace(mr.Target) != "" {
			mappedInst[extractInstID(mr.Target)] = true
		}
	}
	unmappedCount := 0
	for _, inst := range instances {
		if !inst.Enabled || inst.ID == GatewayInstanceID || inst.ID == MidNginxInstanceID {
			continue
		}
		if len(inst.Ports) == 0 && !mappedInst[inst.ID] {
			unmappedCount++
		}
	}
	return ActivePortsOverview{
		Ports:          out,
		UsedCount:      usedCount,
		IdleCount:      idleCount,
		TotalConflicts: len(conflicts),
		UnmappedCount:  unmappedCount,
		OuterRouter:    outerSt,
	}
}

func (m *Manager) PortTopology(port int, protocol string, panelListenAddr string) (PortTopologyDetail, error) {
	if port < 1 || port > 65535 {
		return PortTopologyDetail{}, fmt.Errorf("port %d out of range [1, 65535]", port)
	}
	proto := strings.ToLower(strings.TrimSpace(protocol))
	if proto != "tcp" && proto != "udp" {
		return PortTopologyDetail{}, fmt.Errorf("protocol must be tcp or udp, got %q", protocol)
	}

	overview := m.ActivePortsOverview(panelListenAddr)
	var summary ActivePortSummary
	foundSummary := false
	for _, s := range overview.Ports {
		if s.Port == port && s.Protocol == proto {
			summary = s
			foundSummary = true
			break
		}
	}
	if !foundSummary {
		summary = ActivePortSummary{
			Port:         port,
			Protocol:     proto,
			Mode:         model.PortModeDirect,
			ListenerKind: "idle",
			SummaryLabel: "Unconfigured (Idle)",
		}
	}

	pol, hasPol := m.store.GetPortPolicy(port, proto)
	if !hasPol {
		pol = model.PortPolicy{
			ID:              fmt.Sprintf("port-%d-%s", port, proto),
			Port:            port,
			Protocol:        proto,
			Mode:            model.PortModeDirect,
			DefaultAction:   "drop",
			ProbeMonitoring: true,
			Rules:           []model.PortRule{},
		}
	}

	instances := m.store.ListInstances()
	instByID := make(map[string]model.Instance, len(instances))
	for _, inst := range instances {
		instByID[inst.ID] = inst
	}
	nodes := m.store.ListNodes()
	nodesByInst := make(map[string][]model.ProxyNode)
	for _, n := range nodes {
		if n.InstanceID != "" {
			nodesByInst[n.InstanceID] = append(nodesByInst[n.InstanceID], n)
		}
	}
	midRoutes := m.ListMidNginxRoutes()
	midByDomain := make(map[string]model.MidNginxRoute)
	for _, mr := range midRoutes {
		if !mr.Enabled {
			continue
		}
		if d := netutil.NormalizeDomain(mr.Domain); d != "" {
			prev, exists := midByDomain[d]
			if !exists || (strings.TrimSpace(prev.HTTPPath) != "/" && (strings.TrimSpace(mr.HTTPPath) == "" || strings.TrimSpace(mr.HTTPPath) == "/")) {
				midByDomain[d] = mr
			}
		}
	}

	var portHops []model.PortHoppingRule
	for _, hr := range m.ListPortHopping() {
		if hr.TargetPort == port && strings.EqualFold(hr.Protocol, proto) {
			portHops = append(portHops, hr)
		}
	}
	outerSt := overview.OuterRouter
	allConflicts := m.detectConflictsWithStatus(m.EnsureDefaultPolicies(), &outerSt)
	var portConflicts []PortConflict
	for _, c := range allConflicts {
		if c.Port == port && strings.EqualFold(c.Protocol, proto) {
			portConflicts = append(portConflicts, c)
		}
	}

	var branches []PortTopologyBranch
	isDirect := model.IsDirectPortMode(pol.Mode)

	for idx, r := range pol.Rules {
		rCopy := r
		b := m.buildRuleBranch(rCopy, idx, instByID, nodesByInst, midByDomain)
		branches = append(branches, b)
	}

	for i, oid := range summary.Owners {
		if oid == "umbramux-core-panel" {
			continue
		}
		inst, ok := instByID[oid]
		if !ok {
			continue
		}
		branches = append(branches, m.buildDirectOwnerBranch(inst, i, nodesByInst[inst.ID]))
	}

	if summary.IsPanelPort && isDirect && len(branches) == 0 {
		branches = append(branches, PortTopologyBranch{
			ID:             "panel-listener",
			Kind:           "panel",
			Priority:       10,
			Enabled:        true,
			RuleName:       "Umbramux Admin Panel",
			MatchLabel:     fmt.Sprintf("Dedicated Panel Port (%d/TCP)", port),
			TLSStage:       "panel_tls",
			TLSLabel:       "Panel HTTPS / Stealth Path Protection",
			TargetType:     "panel_backend",
			Target:         "umbramux-core-panel",
			TargetLabel:    "Umbramux Web Console & API",
			TargetCategory: "panel",
			BackendStatus:  "active",
		})
	}

	fallback := m.buildFallbackNode(pol, isDirect, instByID)

	var relevantMid []model.MidNginxRoute
	if port == 443 && proto == "tcp" {
		relevantMid = midRoutes
	}

	return PortTopologyDetail{
		Summary:      summary,
		Policy:       pol,
		Branches:     branches,
		Fallback:     fallback,
		MidRoutes:    relevantMid,
		HoppingRules: portHops,
		Conflicts:    portConflicts,
		OuterRouter:  outerSt,
	}, nil
}

func (m *Manager) buildRuleBranch(
	r model.PortRule,
	idx int,
	instByID map[string]model.Instance,
	nodesByInst map[string][]model.ProxyNode,
	midByDomain map[string]model.MidNginxRoute,
) PortTopologyBranch {
	prio := r.Priority
	if prio <= 0 {
		prio = (idx + 1) * 10
	}
	dom := strings.TrimSpace(r.SNI)
	if dom == "" {
		dom = strings.TrimSpace(r.HTTPHost)
	}
	matchLabel := "Match All (*)"
	if dom != "" {
		matchLabel = "SNI: " + dom
		if strings.TrimSpace(r.HTTPPath) != "" && r.HTTPPath != "/" {
			matchLabel += " · " + r.HTTPPath
		}
	} else if strings.TrimSpace(r.HTTPPath) != "" {
		matchLabel = "Path: " + r.HTTPPath
	}

	b := PortTopologyBranch{
		ID:         r.ID,
		Kind:       "rule",
		Priority:   prio,
		Enabled:    r.Enabled,
		RuleName:   r.Name,
		MatchLabel: matchLabel,
		SNI:        dom,
		HTTPPath:   r.HTTPPath,
		ALPN:       r.ALPN,
		TargetType: r.TargetType,
		Target:     r.Target,
		TLSStage:   "none",
		TLSLabel:   "L4 Direct Passthrough",
		Rule:       &r,
	}

	switch r.TargetType {
	case "instance":
		instID := extractInstID(r.Target)
		if inst, ok := instByID[instID]; ok {
			b.TargetCategory = targetCategoryForInstance(inst)
			b.BackendStatus = string(inst.Status)
			b.FallbackTarget = inst.FallbackTarget
			b.TargetLabel = fmt.Sprintf("%s (%s)", inst.ID, inst.ModuleID)
			b.TLSStage, b.TLSLabel, b.CertID, b.CertDomain, b.CertProvider, b.CertDaysLeft = m.classifyInstanceTLS(inst, nodesByInst[inst.ID], dom)
		} else {
			b.TargetCategory = "site"
			b.BackendStatus = "missing"
			b.TargetLabel = fmt.Sprintf("Missing Container (%s)", r.Target)
			b.TLSStage = "none"
			b.TLSLabel = "Target container not found"
		}
	case "mid_nginx", "https_proxy":
		certHost := strings.TrimSpace(r.CertDomain)
		if certHost == "" {
			certHost = dom
		}
		b.TLSStage, b.TLSLabel, b.CertID, b.CertDomain, b.CertProvider, b.CertDaysLeft = m.classifyCertForHost(certHost)
		b.TargetCategory = "mid_nginx"
		if mid, hasMid := instByID[MidNginxInstanceID]; hasMid {
			b.BackendStatus = string(mid.Status)
		} else {
			b.BackendStatus = "missing"
		}
		if mr, ok := midByDomain[netutil.NormalizeDomain(dom)]; ok {
			b.MidRouteID = mr.ID
			b.MidTarget = mr.Target
			dst := mr.Target
			if dst == "" {
				dst = "/srv/webroot"
			}
			b.TargetLabel = fmt.Sprintf("Mid-Nginx -> %s (%s)", dst, mr.TargetType)
		} else if r.TargetType == "https_proxy" && r.Target != "" {
			b.TargetLabel = fmt.Sprintf("L7 HTTPS Reverse Proxy -> %s", r.Target)
		} else {
			b.TargetLabel = "Standalone Mid-Nginx (umbramux-mid-nginx)"
		}
	case "panel_backend":
		b.TLSStage = "panel_tls"
		b.TLSLabel = "Panel HTTPS Tunnel"
		b.TargetCategory = "panel"
		b.BackendStatus = "active"
		b.TargetLabel = "Umbramux Web Admin Panel"
	case "external_site":
		b.TLSStage = "none"
		b.TLSLabel = "External Site SNI Passthrough"
		b.TargetCategory = "external"
		b.BackendStatus = "external"
		b.TargetLabel = fmt.Sprintf("External Site (%s)", r.Target)
	case "internal_http":
		b.TLSStage = "none"
		b.TLSLabel = "Internal HTTP Forward"
		b.TargetCategory = "site"
		b.BackendStatus = "active"
		b.TargetLabel = fmt.Sprintf("Internal Service (%s)", r.Target)
	case "unix_socket":
		b.TLSStage = "none"
		b.TLSLabel = "Unix Socket Forward"
		b.TargetCategory = "site"
		b.BackendStatus = "active"
		b.TargetLabel = fmt.Sprintf("Socket (%s)", r.Target)
	case "drop":
		b.TLSStage = "none"
		b.TLSLabel = "Silent Drop"
		b.TargetCategory = "drop"
		b.BackendStatus = "dropped"
		b.TargetLabel = "Silent Drop (drop)"
	default:
		b.TargetCategory = "site"
		b.BackendStatus = "active"
		b.TargetLabel = r.Target
	}
	return b
}

func (m *Manager) buildDirectOwnerBranch(inst model.Instance, idx int, instNodes []model.ProxyNode) PortTopologyBranch {
	sni := ""
	protoHint := inst.ModuleID
	if len(instNodes) > 0 {
		sni = strings.TrimSpace(instNodes[0].SNI)
		protoHint = strings.ToUpper(instNodes[0].Protocol)
	}
	matchLabel := fmt.Sprintf("Direct Bind (%s)", protoHint)
	if sni != "" {
		matchLabel = fmt.Sprintf("Direct · SNI: %s", sni)
	}
	tlsStage, tlsLabel, certID, certDom, certProv, daysLeft := m.classifyInstanceTLS(inst, instNodes, sni)
	return PortTopologyBranch{
		ID:             "direct:" + inst.ID,
		Kind:           "direct_owner",
		Priority:       (idx + 1) * 10,
		Enabled:        inst.Enabled,
		RuleName:       "Direct Container " + inst.ID,
		MatchLabel:     matchLabel,
		SNI:            sni,
		TLSStage:       tlsStage,
		TLSLabel:       tlsLabel,
		CertID:         certID,
		CertDomain:     certDom,
		CertProvider:   certProv,
		CertDaysLeft:   daysLeft,
		TargetType:     "instance",
		Target:         inst.ID,
		TargetLabel:    fmt.Sprintf("%s (%s)", inst.ID, inst.ModuleID),
		TargetCategory: targetCategoryForInstance(inst),
		BackendStatus:  string(inst.Status),
		FallbackTarget: inst.FallbackTarget,
	}
}

func (m *Manager) classifyInstanceTLS(inst model.Instance, instNodes []model.ProxyNode, fallbackSNI string) (stage, label, certID, certDom, provider string, daysLeft int) {
	for _, n := range instNodes {
		if strings.EqualFold(n.Security, "reality") {
			return "reality_passthrough", "REALITY Passthrough (No Cert Required)", "", n.SNI, "reality", 0
		}
		if strings.EqualFold(n.Security, "tls") {
			host := strings.TrimSpace(inst.TLSCertDomain)
			if host == "" {
				host = strings.TrimSpace(n.SNI)
			}
			if host == "" {
				host = fallbackSNI
			}
			return m.classifyCertForHost(host)
		}
	}
	if strings.TrimSpace(inst.TLSCertDomain) != "" {
		return m.classifyCertForHost(inst.TLSCertDomain)
	}
	if inst.ModuleID == "wireguard" {
		return "none", "WireGuard Noise_IK Tunnel", "", "", "wireguard", 0
	}
	return "none", "L4 Passthrough (No Separate TLS Termination)", "", "", "", 0
}

func (m *Manager) classifyCertForHost(host string) (stage, label, certID, certDom, provider string, daysLeft int) {
	host = strings.TrimSpace(host)
	if host == "" {
		return "missing_cert", "TLS Cert Domain Unspecified", "", "", "", 0
	}
	if matched, ok := m.matchStoredCert(host); ok {
		days := 0
		if !matched.Candidate.NotAfter.IsZero() {
			days = int(time.Until(matched.Candidate.NotAfter).Hours() / 24)
		}
		if matched.CATrusted {
			return "ca_cert", fmt.Sprintf("CA Certificate (%s · %dd left)", matched.Candidate.Domain, days), matched.Candidate.ID, matched.Candidate.Domain, matched.Candidate.Provider, days
		}
		return "self_signed", fmt.Sprintf("Self-Signed Cert (%s · %dd left)", matched.Candidate.Domain, days), matched.Candidate.ID, matched.Candidate.Domain, matched.Candidate.Provider, days
	}
	return "missing_cert", fmt.Sprintf("Certificate Not Issued (%s)", host), "", host, "", 0
}

func (m *Manager) buildFallbackNode(pol model.PortPolicy, isDirect bool, instByID map[string]model.Instance) PortTopologyFallback {
	if isDirect {
		return PortTopologyFallback{
			Action:       "direct_none",
			Label:        "Direct Mode (no separate fallback; promote to mux to configure fallback)",
			TargetStatus: "none",
		}
	}
	act := effectiveDefaultAction(pol)
	switch act {
	case "mid_nginx", "camouflage_static":
		st := "missing"
		if mid, ok := instByID[MidNginxInstanceID]; ok {
			st = string(mid.Status)
		}
		return PortTopologyFallback{
			Action:       "mid_nginx",
			Target:       MidNginxInstanceID,
			Label:        "Mid-Nginx Camouflage Site (umbramux-mid-nginx)",
			TargetStatus: st,
		}
	case "default_backend", "instance":
		st := "missing"
		tid := extractInstID(pol.DefaultTarget)
		if inst, ok := instByID[tid]; ok {
			st = string(inst.Status)
		} else if pol.DefaultTarget != "" && (net.ParseIP(tid) != nil || tid == "localhost") {
			st = "active"
		}
		return PortTopologyFallback{
			Action:       act,
			Target:       pol.DefaultTarget,
			Label:        fmt.Sprintf("Default Backend Passthrough -> %s", pol.DefaultTarget),
			TargetStatus: st,
		}
	case "external_site":
		return PortTopologyFallback{Action: act, Target: pol.DefaultTarget, Label: "Fallback External Site -> " + pol.DefaultTarget, TargetStatus: "active"}
	case "internal_http":
		return PortTopologyFallback{Action: act, Target: pol.DefaultTarget, Label: "Fallback Internal HTTP -> " + pol.DefaultTarget, TargetStatus: "active"}
	case "panel_backend":
		return PortTopologyFallback{Action: act, Target: "umbramux-core-panel", Label: "Fallback Local Admin Panel", TargetStatus: "active"}
	case "unix_socket":
		return PortTopologyFallback{Action: act, Target: pol.DefaultTarget, Label: "Fallback Unix Socket -> " + pol.DefaultTarget, TargetStatus: "active"}
	case "drop":
		return PortTopologyFallback{Action: "drop", Label: "Silent Drop Unmatched Traffic (drop)", TargetStatus: "dropped"}
	default:
		return PortTopologyFallback{Action: act, Target: pol.DefaultTarget, Label: act, TargetStatus: "active"}
	}
}

func buildPortSummaryLabel(s ActivePortSummary) string {
	var parts []string
	if s.IsPanelPort && len(s.Owners) <= 1 && s.RuleCount == 0 {
		parts = append(parts, "Umbramux Admin Panel")
	} else if !model.IsDirectPortMode(s.Mode) {
		if s.RuleCount > 0 {
			parts = append(parts, fmt.Sprintf("%d Routing Rule(s)", s.RuleCount))
		} else {
			parts = append(parts, "Managed (No Rules Yet)")
		}
		if s.MidRouteCount > 0 {
			parts = append(parts, fmt.Sprintf("%d Mid-Nginx Site(s)", s.MidRouteCount))
		}
	} else if len(s.Owners) > 0 {
		parts = append(parts, "Direct "+strings.Join(s.Owners, ", "))
	}
	if s.HoppingCount > 0 {
		parts = append(parts, fmt.Sprintf("NAT Hop %s", strings.Join(s.HoppingRanges, ",")))
	}
	if len(parts) == 0 {
		return "Idle (No Active Service)"
	}
	return strings.Join(parts, " · ")
}

func portSortWeight(s ActivePortSummary) int {
	switch {
	case s.Port == 443 && s.Protocol == "tcp":
		return 1
	case s.Port == 443 && s.Protocol == "udp":
		return 2
	case s.Port == 80 && s.Protocol == "tcp":
		return 3
	case s.IsPanelPort:
		return 4
	case s.Used:
		return 10
	default:
		return 20
	}
}

func parseListenPort(addr string) int {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return 0
	}
	_, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		if idx := strings.LastIndexByte(addr, ':'); idx >= 0 {
			portStr = addr[idx+1:]
		} else {
			return 0
		}
	}
	p, err := strconv.Atoi(strings.TrimSpace(portStr))
	if err != nil || p < 1 || p > 65535 {
		return 0
	}
	return p
}

func expandPortProtocols(proto string) []string {
	switch strings.ToLower(strings.TrimSpace(proto)) {
	case "udp":
		return []string{"udp"}
	case "tcp+udp":
		return []string{"tcp", "udp"}
	default:
		return []string{"tcp"}
	}
}

func containsString(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}

func appendUniqueLimit(list []string, item string, limit int) []string {
	item = strings.TrimSpace(item)
	if item == "" || len(list) >= limit || containsString(list, item) {
		return list
	}
	return append(list, item)
}

func extractInstID(target string) string {
	t := strings.TrimSpace(target)
	if idx := strings.IndexByte(t, ':'); idx > 0 {
		t = t[:idx]
	}
	return strings.TrimPrefix(t, "umbramux-")
}

func (m *Manager) UpdateRule(port int, protocol, ruleID string, rule model.PortRule) (model.PortPolicy, error) {
	proto := strings.ToLower(strings.TrimSpace(protocol))
	pol, ok := m.store.GetPortPolicy(port, proto)
	if !ok {
		return model.PortPolicy{}, fmt.Errorf("port policy %d/%s not found", port, proto)
	}
	var prev model.PortRule
	found := false
	for _, existing := range pol.Rules {
		if existing.ID == ruleID {
			prev = existing
			found = true
			break
		}
	}
	if !found {
		return model.PortPolicy{}, fmt.Errorf("rule %q not found on %d/%s", ruleID, port, proto)
	}
	rule.ID = ruleID

	if rule.SourceCIDRs == nil && len(prev.SourceCIDRs) > 0 {
		rule.SourceCIDRs = append([]string(nil), prev.SourceCIDRs...)
	}
	if rule.DenyCIDRs == nil && len(prev.DenyCIDRs) > 0 {
		rule.DenyCIDRs = append([]string(nil), prev.DenyCIDRs...)
	}
	return m.AddRule(port, proto, rule)
}

func targetCategoryForInstance(inst model.Instance) string {
	if inst.ID == MidNginxInstanceID {
		return "mid_nginx"
	}
	if inst.Category == model.CategoryProxy || inst.Category == model.CategoryLegacy {
		return "proxy"
	}
	return "site"
}
