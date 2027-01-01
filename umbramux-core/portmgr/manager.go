package portmgr

import (
	"context"
	"fmt"
	"net"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/docker"
	"github.com/umbramux/umbramux/umbramux-core/escapehatch"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/netutil"
	"github.com/umbramux/umbramux/umbramux-core/store"
)

const (
	GatewayInstanceID  = "port-gateway"
	MidNginxInstanceID = "mid-nginx"
)

type PortConflict struct {
	Port       int    `json:"port"`
	Protocol   string `json:"protocol"`
	InstanceID string `json:"instance_id"`
	Kind       string `json:"kind"`
	Severity   string `json:"severity"`
	Domain     string `json:"domain,omitempty"`
	Reason     string `json:"reason"`
	Resolution string `json:"resolution"`
}

type DomainLockEntry struct {
	Port          int    `json:"port"`
	Protocol      string `json:"protocol"`
	Domain        string `json:"domain"`
	RuleID        string `json:"rule_id"`
	RuleName      string `json:"rule_name"`
	TargetType    string `json:"target_type"`
	Target        string `json:"target"`
	BackendStatus string `json:"backend_status"`
	OwnerKind     string `json:"owner_kind"`
}

type UnmappedContainer struct {
	InstanceID   string `json:"instance_id"`
	Name         string `json:"name"`
	ModuleID     string `json:"module_id"`
	Category     string `json:"category"`
	Status       string `json:"status"`
	LoopbackPort int    `json:"loopback_port"`
	InternalPort int    `json:"internal_port"`
}

type PortDebugReport struct {
	Engine             string              `json:"engine"`
	Healthy            bool                `json:"healthy"`
	OuterRouter        OuterRouterStatus   `json:"outer_router"`
	Matrix             []MatrixEntry       `json:"matrix"`
	DomainLocks        []DomainLockEntry   `json:"domain_locks"`
	Conflicts          []PortConflict      `json:"conflicts"`
	UnmappedContainers []UnmappedContainer `json:"unmapped_containers"`
	GeneratedAt        time.Time           `json:"generated_at"`
}

type MatrixEntry struct {
	Port            int                    `json:"port"`
	Protocol        string                 `json:"protocol"`
	Mode            model.PortTakeoverMode `json:"mode"`
	ListenerKind    string                 `json:"listener_kind"`
	BypassInstance  string                 `json:"bypass_instance,omitempty"`
	ActualOwners    []string               `json:"actual_owners,omitempty"`
	RuleCount       int                    `json:"rule_count"`
	DomainLocks     []DomainLockEntry      `json:"domain_locks,omitempty"`
	HasCustomConfig bool                   `json:"has_custom_config,omitempty"`
	DefaultAction   string                 `json:"default_action"`
	DefaultTarget   string                 `json:"default_target,omitempty"`
	ProbeMonitoring bool                   `json:"probe_monitoring"`
	HostPortActive  bool                   `json:"host_port_active"`
	Conflicts       []PortConflict         `json:"conflicts,omitempty"`
}

type ApplyResult struct {
	InstanceID   string                 `json:"instance_id"`
	Engine       string                 `json:"engine"`
	ManagedPorts []model.PortMapping    `json:"managed_ports"`
	Conflicts    []PortConflict         `json:"conflicts,omitempty"`
	Demoted      []string               `json:"demoted_instances,omitempty"`
	Config       string                 `json:"config"`
	Validation   model.ValidationResult `json:"validation"`
	Reloaded     bool                   `json:"reloaded"`
	FirewallHint []string               `json:"firewall_hint,omitempty"`
	AppliedAt    time.Time              `json:"applied_at"`
}

type Manager struct {
	cfg      *config.Config
	store    *store.Store
	orch     *docker.Orchestrator
	escape   *escapehatch.Manager
	router   *OuterRouter
	remoteMu sync.RWMutex
	remote   RemotePortdClient
}

func NewManager(cfg *config.Config, st *store.Store, orch *docker.Orchestrator, esc *escapehatch.Manager) *Manager {
	m := &Manager{cfg: cfg, store: st, orch: orch, escape: esc}
	m.router = NewOuterRouter(m, "")
	return m
}

func (m *Manager) SetRemotePortd(client RemotePortdClient) {
	m.remoteMu.Lock()
	m.remote = client
	m.remoteMu.Unlock()
}

func (m *Manager) getRemotePortd() RemotePortdClient {
	m.remoteMu.RLock()
	c := m.remote
	m.remoteMu.RUnlock()
	return c
}

func (m *Manager) HasRemotePortd() bool {
	return m.getRemotePortd() != nil
}

func (m *Manager) ForceReload() {
	if m.cfg != nil {
		m.cfg.ForceReload()
	}
	if m.store != nil {
		_ = m.store.ForceReload()
	}
}

func (m *Manager) StartOuterRouter(ctx context.Context, bindHost ...string) error {
	if len(bindHost) > 0 && strings.TrimSpace(bindHost[0]) != "" {
		m.router = NewOuterRouter(m, bindHost[0])
	}
	return m.router.Start(ctx)
}

func (m *Manager) StopOuterRouter() {
	if m.router != nil {
		m.router.Stop()
	}
}

func (m *Manager) SyncLocalOuterRouter(ctx context.Context) error {
	if m.router == nil || !m.router.IsRunning() {
		return nil
	}
	return m.router.Sync(ctx)
}

func (m *Manager) SyncOuterRouter(ctx context.Context) error {
	if remote := m.getRemotePortd(); remote != nil {
		if err := remote.Sync(ctx); err == nil {
			return nil
		} else if m.router == nil || !m.router.IsRunning() {
			return err
		}
	}
	if m.router == nil || !m.router.IsRunning() {
		return nil
	}
	return m.router.Sync(ctx)
}

func (m *Manager) OuterStatus() OuterRouterStatus {
	if remote := m.getRemotePortd(); remote != nil {
		qCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		st, err := remote.Status(qCtx)
		cancel()
		if err == nil {
			return st
		}
		if m.router == nil || !m.router.IsRunning() {
			return OuterRouterStatus{
				Running:   false,
				Engine:    "host-go-l4",
				Error:     fmt.Sprintf("umbramux-portd IPC unreachable: %v", err),
				UpdatedAt: time.Now().UTC(),
			}
		}
	}
	if m.router == nil {
		return OuterRouterStatus{Engine: "host-go-l4", UpdatedAt: time.Now().UTC()}
	}
	return m.router.Status()
}

func (m *Manager) EnsureDefaultPolicies() []model.PortPolicy {
	existing := m.store.ListPortPolicies()
	if len(existing) > 0 {
		return existing
	}
	defaults := []model.PortPolicy{
		{
			ID:              "port-443-tcp",
			Port:            443,
			Protocol:        "tcp",
			Mode:            model.PortModeDirect,
			DefaultAction:   "mid_nginx",
			ProbeMonitoring: true,
			Rules:           []model.PortRule{},
		},
		{
			ID:              "port-443-udp",
			Port:            443,
			Protocol:        "udp",
			Mode:            model.PortModeDirect,
			DefaultAction:   "drop",
			ProbeMonitoring: true,
			Rules:           []model.PortRule{},
		},
		{
			ID:              "port-80-tcp",
			Port:            80,
			Protocol:        "tcp",
			Mode:            model.PortModeDirect,
			DefaultAction:   "mid_nginx",
			ProbeMonitoring: true,
			Rules:           []model.PortRule{},
		},
	}
	for _, p := range defaults {
		_ = m.store.UpsertPortPolicy(p)
	}
	return m.store.ListPortPolicies()
}

func (m *Manager) Matrix() []MatrixEntry {
	policies := m.EnsureDefaultPolicies()
	var outerSt *OuterRouterStatus
	if m.HasRemotePortd() {
		st := m.OuterStatus()
		outerSt = &st
	}
	conflicts := m.detectConflictsWithStatus(policies, outerSt)
	return m.matrixWithSnapshot(policies, outerSt, conflicts)
}

func (m *Manager) usesNginxOverride(gw model.PortGatewayConfig, policies []model.PortPolicy) bool {
	if gw.Mode == "hybrid" || gw.Mode == "raw_override" {
		return true
	}
	for _, p := range policies {
		if p.Mode == model.PortModeRaw && strings.TrimSpace(p.CustomSnippet) != "" {
			return true
		}
	}
	return false
}

func (m *Manager) matrixWithSnapshot(policies []model.PortPolicy, outerSt *OuterRouterStatus, conflicts []PortConflict) []MatrixEntry {
	instances := m.store.ListInstances()
	gw := m.store.GetPortGateway()
	nginxOverride := m.usesNginxOverride(gw, policies)

	byKey := make(map[string][]PortConflict)
	for _, c := range conflicts {
		k := fmt.Sprintf("%d/%s", c.Port, c.Protocol)
		byKey[k] = append(byKey[k], c)
	}

	out := make([]MatrixEntry, 0, len(policies))
	for _, p := range policies {
		k := fmt.Sprintf("%d/%s", p.Port, p.Protocol)
		var owners []string
		for _, inst := range instances {
			if !inst.Enabled || inst.ID == GatewayInstanceID {
				continue
			}
			for _, pm := range inst.Ports {
				if pm.HostPort == p.Port && protocolOverlaps(pm.Protocol, p.Protocol) {
					owners = append(owners, inst.ID)
					break
				}
			}
		}
		sort.Strings(owners)

		locks := m.extractDomainLocks(p, instances)
		listenerKind := "idle"
		active := false
		if !model.IsDirectPortMode(p.Mode) {
			if nginxOverride {
				listenerKind = "nginx_override"
			} else {
				listenerKind = "host_go_router"
			}
			if m.router != nil && m.router.IsPortBound(p.Port, p.Protocol) {
				active = true
			} else if outerSt != nil {
				for _, l := range outerSt.Listeners {
					if l.Port == p.Port && strings.EqualFold(l.Protocol, p.Protocol) && l.Active {
						active = true
						break
					}
				}
			} else if p.Protocol == "tcp" {
				active = isTCPPortListening(p.Port)
			}
		} else {
			if len(owners) > 0 {
				listenerKind = "direct"
			}
			if p.Protocol == "tcp" {
				active = isTCPPortListening(p.Port)
			} else if len(owners) > 0 {
				active = true
			}
		}

		bypassInst := p.BypassInstance
		if bypassInst == "" && model.IsDirectPortMode(p.Mode) && len(owners) == 1 {
			bypassInst = owners[0]
		}

		out = append(out, MatrixEntry{
			Port:            p.Port,
			Protocol:        p.Protocol,
			Mode:            p.Mode,
			ListenerKind:    listenerKind,
			BypassInstance:  bypassInst,
			ActualOwners:    owners,
			RuleCount:       len(p.Rules),
			DomainLocks:     locks,
			HasCustomConfig: strings.TrimSpace(p.CustomSnippet) != "" || p.Mode == model.PortModeRaw,
			DefaultAction:   effectiveDefaultAction(p),
			DefaultTarget:   p.DefaultTarget,
			ProbeMonitoring: p.ProbeMonitoring,
			HostPortActive:  active,
			Conflicts:       byKey[k],
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Port != out[j].Port {
			return out[i].Port < out[j].Port
		}
		return out[i].Protocol < out[j].Protocol
	})
	return out
}

func (m *Manager) DebugReport() PortDebugReport {
	policies := m.EnsureDefaultPolicies()
	instances := m.store.ListInstances()
	outerSt := m.OuterStatus()
	conflicts := m.detectConflictsWithStatus(policies, &outerSt)
	matrix := m.matrixWithSnapshot(policies, &outerSt, conflicts)

	var allLocks []DomainLockEntry
	mappedInst := map[string]bool{}
	for _, p := range policies {
		locks := m.extractDomainLocks(p, instances)
		allLocks = append(allLocks, locks...)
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
	for _, mr := range m.store.ListMidNginxRoutes() {
		if !mr.Enabled {
			continue
		}
		id := strings.TrimSpace(mr.Target)
		if h, _, err := net.SplitHostPort(id); err == nil {
			id = h
		}
		id = strings.TrimPrefix(id, "umbramux-")
		mappedInst[id] = true
	}

	var unmapped []UnmappedContainer
	for _, inst := range instances {
		if !inst.Enabled || inst.ID == GatewayInstanceID || inst.ID == MidNginxInstanceID {
			continue
		}
		if len(inst.Ports) == 0 && !mappedInst[inst.ID] {
			unmapped = append(unmapped, UnmappedContainer{
				InstanceID:   inst.ID,
				Name:         inst.Name,
				ModuleID:     inst.ModuleID,
				Category:     string(inst.Category),
				Status:       string(inst.Status),
				LoopbackPort: inst.LoopbackPort,
				InternalPort: inst.InternalPort,
			})
		}
	}

	healthy := true
	for _, c := range conflicts {
		if c.Severity == "error" {
			healthy = false
			break
		}
	}

	return PortDebugReport{
		Engine:             outerSt.Engine,
		Healthy:            healthy,
		OuterRouter:        outerSt,
		Matrix:             matrix,
		DomainLocks:        allLocks,
		Conflicts:          conflicts,
		UnmappedContainers: unmapped,
		GeneratedAt:        time.Now().UTC(),
	}
}

func (m *Manager) extractDomainLocks(p model.PortPolicy, instances []model.Instance) []DomainLockEntry {
	instByID := make(map[string]model.Instance, len(instances))
	for _, inst := range instances {
		instByID[inst.ID] = inst
	}
	rules := append([]model.PortRule(nil), p.Rules...)
	sortPortRules(rules)

	var locks []DomainLockEntry
	for _, r := range rules {
		if !r.Enabled {
			continue
		}
		dom := normalizedRuleDomain(r)
		if dom == "" {
			continue
		}
		status, ownerKind := classifyRuleTarget(r.TargetType, r.Target, instByID)
		locks = append(locks, DomainLockEntry{
			Port:          p.Port,
			Protocol:      p.Protocol,
			Domain:        dom,
			RuleID:        r.ID,
			RuleName:      r.Name,
			TargetType:    r.TargetType,
			Target:        r.Target,
			BackendStatus: status,
			OwnerKind:     ownerKind,
		})
	}
	return locks
}

func normalizedRuleDomain(r model.PortRule) string {
	d := strings.TrimSpace(r.SNI)
	if d == "" {
		d = strings.TrimSpace(r.HTTPHost)
	}
	return strings.ToLower(d)
}

func classifyRuleTarget(targetType, target string, instByID map[string]model.Instance) (status, ownerKind string) {
	switch strings.ToLower(strings.TrimSpace(targetType)) {
	case "drop":
		return "drop", "drop"
	case "panel_backend":
		return "panel", "panel"
	case "mid_nginx", "https_proxy", "camouflage_static":
		if mid, ok := instByID[MidNginxInstanceID]; ok {
			return string(mid.Status), "mid_nginx"
		}
		return "mid_nginx", "mid_nginx"
	case "instance":
		id := extractInstID(target)
		if inst, ok := instByID[id]; ok {
			kind := "external"
			if inst.Category == model.CategoryProxy || inst.SourceType == model.SourceTypeModule {
				kind = "proxy"
			}
			return string(inst.Status), kind
		}
		return "missing", "external"
	default:
		return "external", "external"
	}
}

func (m *Manager) SetPortMode(port int, protocol string, mode model.PortTakeoverMode, bypassInstance, defaultAction, defaultTarget string, probeMon bool) (model.PortPolicy, error) {
	if port < 1 || port > 65535 {
		return model.PortPolicy{}, fmt.Errorf("port %d out of range [1, 65535]", port)
	}
	proto := strings.ToLower(strings.TrimSpace(protocol))
	if proto != "tcp" && proto != "udp" {
		return model.PortPolicy{}, fmt.Errorf("protocol must be tcp or udp, got %q", protocol)
	}
	normMode, wasScoped, err := model.NormalizePortMode(mode)
	if err != nil {
		return model.PortPolicy{}, err
	}

	defaultAction = strings.ToLower(strings.TrimSpace(defaultAction))
	if defaultAction != "" {
		switch defaultAction {
		case "drop", "default_backend", "camouflage_static", "mid_nginx", "instance", "external_site", "internal_http", "panel_backend", "unix_socket":
		default:
			return model.PortPolicy{}, fmt.Errorf("invalid fallback action %q", defaultAction)
		}
	}
	defaultTarget = strings.TrimSpace(defaultTarget)
	if !isSafeNginxToken(defaultTarget) {
		return model.PortPolicy{}, fmt.Errorf("invalid default_target %q: contains forbidden characters", defaultTarget)
	}

	pol, exists := m.store.GetPortPolicy(port, proto)
	prevMode := pol.Mode
	if !exists {
		pol = model.PortPolicy{
			ID:       fmt.Sprintf("port-%d-%s", port, proto),
			Port:     port,
			Protocol: proto,
		}
	}
	pol.Mode = normMode
	pol.BypassInstance = strings.TrimSpace(bypassInstance)
	if defaultAction != "" {
		pol.DefaultAction = defaultAction
		pol.DefaultTarget = defaultTarget
	} else if pol.DefaultAction == "" || (exists && prevMode != normMode) || wasScoped {
		if wasScoped || proto == "udp" {
			pol.DefaultAction = "drop"
		} else {
			pol.DefaultAction = "mid_nginx"
		}
		pol.DefaultTarget = defaultTarget
	} else if defaultTarget != "" {
		pol.DefaultTarget = defaultTarget
	}
	if !model.IsDirectPortMode(pol.Mode) {
		switch effectiveDefaultAction(pol) {
		case "default_backend", "instance", "external_site", "internal_http", "unix_socket":
			if strings.TrimSpace(pol.DefaultTarget) == "" {
				return model.PortPolicy{}, fmt.Errorf("default_target is required when fallback is %s", effectiveDefaultAction(pol))
			}
		}
	}
	pol.ProbeMonitoring = probeMon

	if err := m.store.UpsertPortPolicy(pol); err != nil {
		return model.PortPolicy{}, err
	}
	return pol, nil
}

func domainsOverlap(a, b string) bool {
	a = strings.ToLower(strings.TrimSpace(a))
	b = strings.ToLower(strings.TrimSpace(b))
	if a == "" || b == "" {
		return false
	}
	return a == b || matchDomainPattern(a, b) || matchDomainPattern(b, a)
}

func (m *Manager) CheckDomainLock(port int, protocol, domain, excludeRuleID string) (model.PortRule, bool) {
	dom := strings.ToLower(strings.TrimSpace(domain))
	if dom == "" {
		return model.PortRule{}, false
	}
	proto := strings.ToLower(strings.TrimSpace(protocol))
	pol, ok := m.store.GetPortPolicy(port, proto)
	if !ok {
		return model.PortRule{}, false
	}
	for _, r := range pol.Rules {
		if !r.Enabled || (excludeRuleID != "" && r.ID == excludeRuleID) {
			continue
		}
		if domainsOverlap(normalizedRuleDomain(r), dom) {
			return r, true
		}
	}
	return model.PortRule{}, false
}

func (m *Manager) AddRule(port int, protocol string, rule model.PortRule) (model.PortPolicy, error) {
	if port < 1 || port > 65535 {
		return model.PortPolicy{}, fmt.Errorf("port %d out of range [1, 65535]", port)
	}
	proto := strings.ToLower(strings.TrimSpace(protocol))
	if proto != "tcp" && proto != "udp" {
		return model.PortPolicy{}, fmt.Errorf("protocol must be tcp or udp, got %q", protocol)
	}
	pol, ok := m.store.GetPortPolicy(port, proto)
	if !ok {
		pol = model.PortPolicy{
			ID:              fmt.Sprintf("port-%d-%s", port, proto),
			Port:            port,
			Protocol:        proto,
			Mode:            model.PortModeMux,
			DefaultAction:   "drop",
			ProbeMonitoring: true,
		}
	}
	if err := validateRule(rule); err != nil {
		return model.PortPolicy{}, err
	}
	if rule.ID == "" {
		rule.ID = "pr-" + config.RandomHex(4)
	}
	if rule.Name == "" {
		rule.Name = rule.ID
	}

	if rule.Enabled {
		dom := normalizedRuleDomain(rule)
		if dom != "" {
			for _, existing := range pol.Rules {
				if !existing.Enabled || existing.ID == rule.ID {
					continue
				}
				if domainsOverlap(normalizedRuleDomain(existing), dom) {
					return model.PortPolicy{}, fmt.Errorf("domain lock conflict on %d/%s: domain %q conflicts with existing rule %q (%s -> %s); delete or disable that rule first",
						port, proto, dom, existing.ID, existing.TargetType, existing.Target)
				}
			}
		}
	}

	replaced := false
	for i := range pol.Rules {
		if pol.Rules[i].ID == rule.ID {
			if rule.Priority <= 0 {
				rule.Priority = pol.Rules[i].Priority
			}
			pol.Rules[i] = rule
			replaced = true
			break
		}
	}
	if !replaced {
		if rule.Priority <= 0 {
			rule.Priority = (len(pol.Rules) + 1) * 10
		}
		pol.Rules = append(pol.Rules, rule)
	}
	sortPortRules(pol.Rules)
	if err := m.store.UpsertPortPolicy(pol); err != nil {
		return model.PortPolicy{}, err
	}
	return pol, nil
}

func (m *Manager) ReorderRules(port int, protocol string, orderedIDs []string) (model.PortPolicy, error) {
	proto := strings.ToLower(strings.TrimSpace(protocol))
	pol, ok := m.store.GetPortPolicy(port, proto)
	if !ok {
		return model.PortPolicy{}, fmt.Errorf("port policy %d/%s not found", port, proto)
	}
	byID := make(map[string]model.PortRule, len(pol.Rules))
	for _, r := range pol.Rules {
		byID[r.ID] = r
	}
	seen := map[string]bool{}
	reordered := make([]model.PortRule, 0, len(pol.Rules))
	prio := 10
	for _, id := range orderedIDs {
		r, exists := byID[id]
		if !exists || seen[id] {
			continue
		}
		seen[id] = true
		r.Priority = prio
		prio += 10
		reordered = append(reordered, r)
	}
	for _, r := range pol.Rules {
		if seen[r.ID] {
			continue
		}
		r.Priority = prio
		prio += 10
		reordered = append(reordered, r)
	}
	pol.Rules = reordered
	if err := m.store.UpsertPortPolicy(pol); err != nil {
		return model.PortPolicy{}, err
	}
	return pol, nil
}

func (m *Manager) SetPortCustomSnippet(port int, protocol, snippet string) (model.PortPolicy, error) {
	proto := strings.ToLower(strings.TrimSpace(protocol))
	pol, ok := m.store.GetPortPolicy(port, proto)
	if !ok {
		return model.PortPolicy{}, fmt.Errorf("port policy %d/%s not found", port, proto)
	}
	pol.CustomSnippet = strings.TrimSpace(snippet)
	if err := m.store.UpsertPortPolicy(pol); err != nil {
		return model.PortPolicy{}, err
	}
	return pol, nil
}

func (m *Manager) GetGatewayConfig() model.PortGatewayConfig {
	return m.store.GetPortGateway()
}

func (m *Manager) SetGatewayConfig(gw model.PortGatewayConfig) (model.PortGatewayConfig, error) {
	mode := strings.ToLower(strings.TrimSpace(gw.Mode))
	if mode == "" {
		mode = "managed"
	}
	switch mode {
	case "managed", "hybrid", "raw_override":
	default:
		return model.PortGatewayConfig{}, fmt.Errorf("invalid gateway config mode %q (use managed, hybrid, or raw_override)", gw.Mode)
	}
	if mode == "raw_override" && strings.TrimSpace(gw.RawConfig) == "" {
		return model.PortGatewayConfig{}, fmt.Errorf("raw_config is required when mode=raw_override")
	}
	gw.Mode = mode
	if err := m.store.SavePortGateway(gw); err != nil {
		return model.PortGatewayConfig{}, err
	}
	return m.store.GetPortGateway(), nil
}

func (m *Manager) PreviewConfig() (string, []model.PortMapping) {
	return m.RenderNginxConfig(m.EnsureDefaultPolicies())
}

func sortPortRules(rules []model.PortRule) {
	sort.SliceStable(rules, func(i, j int) bool {
		pi, pj := rules[i].Priority, rules[j].Priority
		if pi <= 0 {
			pi = 100000
		}
		if pj <= 0 {
			pj = 100000
		}
		if pi != pj {
			return pi < pj
		}
		return rules[i].ID < rules[j].ID
	})
}

func (m *Manager) DeletePortPolicy(ctx context.Context, port int, protocol string) error {
	proto := strings.ToLower(strings.TrimSpace(protocol))
	if err := m.store.DeletePortPolicy(port, proto); err != nil {
		return err
	}
	if port == 443 && proto == "tcp" {
		for _, mr := range m.store.ListMidNginxRoutes() {
			_ = m.store.DeleteMidNginxRoute(mr.ID)
		}
	}
	_ = m.SyncOuterRouter(ctx)
	if _, hasMid := m.store.GetInstance(MidNginxInstanceID); hasMid {
		_, _ = m.ApplyMidNginx(ctx, true)
	}
	return nil
}

func (m *Manager) DeleteRule(port int, protocol, ruleID string) (model.PortPolicy, error) {
	proto := strings.ToLower(strings.TrimSpace(protocol))
	pol, ok := m.store.GetPortPolicy(port, proto)
	if !ok {
		return model.PortPolicy{}, fmt.Errorf("port policy %d/%s not found", port, proto)
	}
	next := make([]model.PortRule, 0, len(pol.Rules))
	var removed model.PortRule
	found := false
	for _, r := range pol.Rules {
		if r.ID == ruleID {
			removed = r
			found = true
			continue
		}
		next = append(next, r)
	}
	if !found {
		return model.PortPolicy{}, fmt.Errorf("rule %q not found on %d/%s", ruleID, port, proto)
	}
	pol.Rules = next
	if proto == "udp" && pol.Mode == model.PortModeMux && len(pol.Rules) == 0 && (pol.DefaultAction == "" || pol.DefaultAction == "drop") {
		pol.Mode = model.PortModeDirect
	}
	if err := m.store.UpsertPortPolicy(pol); err != nil {
		return model.PortPolicy{}, err
	}

	if port == 443 && proto == "tcp" && (strings.EqualFold(removed.TargetType, "mid_nginx") || strings.EqualFold(removed.TargetType, "https_proxy")) {
		dom := normalizedRuleDomain(removed)
		if dom != "" {
			stillCovered := false
			for _, remRule := range pol.Rules {
				if remRule.Enabled && (strings.EqualFold(remRule.TargetType, "mid_nginx") || strings.EqualFold(remRule.TargetType, "https_proxy")) &&
					strings.EqualFold(normalizedRuleDomain(remRule), dom) {
					stillCovered = true
					break
				}
			}
			if !stillCovered {
				for _, mr := range m.store.ListMidNginxRoutes() {
					if strings.EqualFold(netutil.NormalizeDomain(mr.Domain), dom) {
						_ = m.store.DeleteMidNginxRoute(mr.ID)
					}
				}
			}
		}
	}
	return pol, nil
}
