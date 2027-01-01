package portmgr

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/umbramux/umbramux/umbramux-core/docker"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/netutil"
)

func (m *Manager) DetectConflicts(policies []model.PortPolicy) []PortConflict {
	var outerSt *OuterRouterStatus
	if m.HasRemotePortd() {
		st := m.OuterStatus()
		outerSt = &st
	}
	return m.detectConflictsWithStatus(policies, outerSt)
}

func (m *Manager) detectConflictsWithStatus(policies []model.PortPolicy, outerSt *OuterRouterStatus) []PortConflict {
	var conflicts []PortConflict
	if outerSt != nil && strings.TrimSpace(outerSt.Error) != "" {
		conflicts = append(conflicts, PortConflict{
			Port:       0,
			Protocol:   "ipc",
			InstanceID: "umbramux-portd",
			Kind:       "portd_unreachable",
			Severity:   "error",
			Reason:     fmt.Sprintf("Standalone outer port daemon umbramux-portd unreachable: %s", outerSt.Error),
			Resolution: "Run 'systemctl restart umbramux-portd' and inspect 'journalctl -u umbramux-portd -n 30'",
		})
	}
	instances := m.store.ListInstances()
	instByID := make(map[string]model.Instance, len(instances))
	for _, inst := range instances {
		instByID[inst.ID] = inst
	}

	type portKey struct {
		port  int
		proto string
	}
	directOwners := map[portKey][]string{}
	for _, inst := range instances {
		if !inst.Enabled || inst.ID == GatewayInstanceID {
			continue
		}
		for _, pm := range inst.Ports {
			if pm.HostPort <= 0 {
				continue
			}
			protos := []string{strings.ToLower(pm.Protocol)}
			if protos[0] == "" {
				protos = []string{"tcp"}
			} else if protos[0] == "tcp+udp" {
				protos = []string{"tcp", "udp"}
			}
			for _, pr := range protos {
				pk := portKey{port: pm.HostPort, proto: pr}
				directOwners[pk] = append(directOwners[pk], inst.ID)
			}
		}
	}

	policyByKey := map[portKey]model.PortPolicy{}
	for _, pol := range policies {
		pk := portKey{port: pol.Port, proto: pol.Protocol}
		policyByKey[pk] = pol

		if !model.IsDirectPortMode(pol.Mode) {
			for _, inst := range instances {
				if !inst.Enabled || inst.ID == GatewayInstanceID {
					continue
				}
				for _, pm := range inst.Ports {
					if pm.HostPort == pol.Port && protocolOverlaps(pm.Protocol, pol.Protocol) {
						conflicts = append(conflicts, PortConflict{
							Port:       pol.Port,
							Protocol:   pol.Protocol,
							InstanceID: inst.ID,
							Kind:       "host_port_collision",
							Severity:   "error",
							Reason:     fmt.Sprintf("Instance %s binds host port %d/%s directly, conflicting with outer port manager mode %s", inst.ID, pol.Port, pol.Protocol, pol.Mode),
							Resolution: fmt.Sprintf("Enable auto_arbitrate=true to remove %s's host port binding and route via 127.0.0.1:%d loopback without modifying proxy configs", inst.ID, inst.LoopbackPort),
						})
					}
				}
			}

			type seenLock struct {
				dom string
				id  string
			}
			var seenDoms []seenLock
			for _, r := range pol.Rules {
				if !r.Enabled {
					continue
				}
				dom := normalizedRuleDomain(r)
				if dom != "" {
					dupFound := false
					for _, prev := range seenDoms {
						if domainsOverlap(prev.dom, dom) {
							conflicts = append(conflicts, PortConflict{
								Port:       pol.Port,
								Protocol:   pol.Protocol,
								InstanceID: r.ID,
								Kind:       "domain_lock_duplicate",
								Severity:   "error",
								Domain:     dom,
								Reason:     fmt.Sprintf("Domain lock conflict: %s overlaps %s on %d/%s (rules %s and %s; one-to-many routing is forbidden)", dom, prev.dom, pol.Port, pol.Protocol, prev.id, r.ID),
								Resolution: fmt.Sprintf("Delete or disable duplicate rule %s so each domain maps to a single backend", r.ID),
							})
							dupFound = true
							break
						}
					}
					if !dupFound {
						seenDoms = append(seenDoms, seenLock{dom: dom, id: r.ID})
					}
				}
				if strings.EqualFold(r.TargetType, "instance") {
					targetID := extractInstID(r.Target)
					if _, exists := instByID[targetID]; !exists && net.ParseIP(targetID) == nil && targetID != "localhost" {
						conflicts = append(conflicts, PortConflict{
							Port:       pol.Port,
							Protocol:   pol.Protocol,
							InstanceID: targetID,
							Kind:       "orphan_target",
							Severity:   "warn",
							Domain:     dom,
							Reason:     fmt.Sprintf("Rule %s (%s) references missing instance %q", r.Name, dom, targetID),
							Resolution: fmt.Sprintf("Delete stale rule %s or repoint it to an existing container instance", r.ID),
						})
					}
				}
			}
			defAct := effectiveDefaultAction(pol)
			if (defAct == "default_backend" || defAct == "instance") && strings.TrimSpace(pol.DefaultTarget) != "" {
				targetID := extractInstID(pol.DefaultTarget)
				if _, exists := instByID[targetID]; !exists && net.ParseIP(targetID) == nil && targetID != "localhost" {
					conflicts = append(conflicts, PortConflict{
						Port:       pol.Port,
						Protocol:   pol.Protocol,
						InstanceID: targetID,
						Kind:       "orphan_target",
						Severity:   "warn",
						Reason:     fmt.Sprintf("Port %d/%s default fallback (%s) references missing instance %q", pol.Port, pol.Protocol, defAct, targetID),
						Resolution: fmt.Sprintf("Update default_target on port %d/%s or switch default_action to drop/mid_nginx", pol.Port, pol.Protocol),
					})
				}
			}

			var bindErr string
			if m.router != nil && m.router.IsRunning() {
				bindErr = m.router.ListenerError(pol.Port, pol.Protocol)
			} else if outerSt != nil {
				for _, l := range outerSt.Listeners {
					if l.Port == pol.Port && strings.EqualFold(l.Protocol, pol.Protocol) && l.Error != "" {
						bindErr = l.Error
						break
					}
				}
			}
			if bindErr != "" {
				conflicts = append(conflicts, PortConflict{
					Port:       pol.Port,
					Protocol:   pol.Protocol,
					InstanceID: "host-outer-router",
					Kind:       "listener_error",
					Severity:   "error",
					Reason:     fmt.Sprintf("Host outer port router failed to bind %d/%s: %s", pol.Port, pol.Protocol, bindErr),
					Resolution: "Check for lingering containers or host processes occupying this port, stop them, and re-apply",
				})
			}
		}
	}

	for pk, owners := range directOwners {
		if len(owners) < 2 {
			continue
		}
		if pol, hasPol := policyByKey[pk]; hasPol && !model.IsDirectPortMode(pol.Mode) {
			continue
		}
		sort.Strings(owners)
		conflicts = append(conflicts, PortConflict{
			Port:       pk.port,
			Protocol:   pk.proto,
			InstanceID: strings.Join(owners, ", "),
			Kind:       "bypass_multi_owner",
			Severity:   "error",
			Reason:     fmt.Sprintf("Direct-mode port collision: %s simultaneously bind host port %d/%s", strings.Join(owners, " and "), pk.port, pk.proto),
			Resolution: fmt.Sprintf("Promote %d/%s to Outer SNI Multiplexing (mux) or reassign one container's external port", pk.port, pk.proto),
		})
	}

	return conflicts
}

func (m *Manager) promoteBypassConfigOnly(port int, proto string) error {
	instances := m.store.ListInstances()
	nodes := m.store.ListNodes()

	var owners []model.Instance
	for _, inst := range instances {
		if !inst.Enabled || inst.ID == GatewayInstanceID {
			continue
		}
		for _, pm := range inst.Ports {
			if pm.HostPort == port && protocolOverlaps(pm.Protocol, proto) {
				if inst.SourceType == model.SourceTypeCustomCompose {
					return fmt.Errorf("cannot auto-promote port %d/%s while custom Compose project %q directly binds it; remove its host port binding first", port, proto, inst.ID)
				}
				if inst.ManagementMode == model.ModeUnlocked {
					return fmt.Errorf("cannot auto-promote port %d/%s while unlocked instance %q directly binds it; lock it back or edit its compose file first", port, proto, inst.ID)
				}
				owners = append(owners, inst)
				break
			}
		}
	}

	defAction := "drop"
	if proto != "udp" {
		if _, hasMid := m.store.GetInstance(MidNginxInstanceID); hasMid {
			defAction = "mid_nginx"
		}
	}
	if _, err := m.SetPortMode(port, proto, model.PortModeMux, "", defAction, "", true); err != nil {
		return err
	}

	for _, owner := range owners {
		sni := ""
		for _, n := range nodes {
			if n.InstanceID == owner.ID && strings.TrimSpace(n.SNI) != "" {
				sni = strings.TrimSpace(n.SNI)
				break
			}
		}
		if sni == "" {
			if cd := strings.TrimSpace(owner.TLSCertDomain); cd != "" && !netutil.IsWildcardDomain(cd) {
				sni = cd
			}
		}
		if sni != "" {
			if _, locked := m.CheckDomainLock(port, proto, sni, ""); !locked {
				_, _ = m.AddRule(port, proto, model.PortRule{
					Name:       "auto-" + owner.ID,
					Enabled:    true,
					SNI:        sni,
					TargetType: "instance",
					Target:     owner.ID,
				})
			}
		}
	}
	return nil
}

func (m *Manager) PromoteBypassToManaged(ctx context.Context, port int, protocol string, reload bool) (ApplyResult, error) {
	proto := strings.ToLower(strings.TrimSpace(protocol))
	if proto == "" {
		proto = "tcp"
	}
	if err := m.promoteBypassConfigOnly(port, proto); err != nil {
		return ApplyResult{}, err
	}
	return m.Apply(ctx, true, reload)
}

func (m *Manager) EnsureManagedPortRule(ctx context.Context, port int, protocol string, rule model.PortRule, reload bool) (ApplyResult, error) {
	proto := strings.ToLower(strings.TrimSpace(protocol))
	if proto == "" {
		proto = "tcp"
	}
	m.EnsureDefaultPolicies()
	prevPol, existedBefore := m.store.GetPortPolicy(port, proto)
	promoted := false
	if !existedBefore || model.IsDirectPortMode(prevPol.Mode) {
		if err := m.promoteBypassConfigOnly(port, proto); err != nil {
			return ApplyResult{}, err
		}
		promoted = true
	}
	if _, err := m.AddRule(port, proto, rule); err != nil {

		if promoted {
			if existedBefore {
				_ = m.store.UpsertPortPolicy(prevPol)
			} else {
				_ = m.store.DeletePortPolicy(port, proto)
			}
		}
		return ApplyResult{}, err
	}
	return m.Apply(ctx, true, reload)
}

func (m *Manager) Apply(ctx context.Context, autoArbitrate, reload bool) (ApplyResult, error) {
	policies := m.EnsureDefaultPolicies()
	allConflicts := m.DetectConflicts(policies)
	gw := m.store.GetPortGateway()

	engine := "host-go-l4"
	if m.usesNginxOverride(gw, policies) {
		engine = "nginx-override"
	}

	var hostCollisions []PortConflict
	var domainDuplicates []PortConflict
	for _, c := range allConflicts {
		switch c.Kind {
		case "host_port_collision":
			hostCollisions = append(hostCollisions, c)
		case "domain_lock_duplicate":
			domainDuplicates = append(domainDuplicates, c)
		}
	}

	res := ApplyResult{
		InstanceID: GatewayInstanceID,
		Engine:     engine,
		Conflicts:  allConflicts,
		AppliedAt:  time.Now().UTC(),
	}

	if len(domainDuplicates) > 0 {
		return res, fmt.Errorf("detected %d domain lock conflict(s): %s", len(domainDuplicates), domainDuplicates[0].Reason)
	}

	if len(hostCollisions) > 0 && !autoArbitrate {
		return res, fmt.Errorf("detected %d host port conflict(s); pass auto_arbitrate=true or switch conflicting port to direct mode", len(hostCollisions))
	}

	if len(hostCollisions) > 0 && autoArbitrate {
		demotedSet := map[string]bool{}
		for _, c := range hostCollisions {
			if err := m.demoteHostPort(c.InstanceID, c.Port, c.Protocol); err != nil {
				return res, err
			}
			if !demotedSet[c.InstanceID] {
				demotedSet[c.InstanceID] = true
				res.Demoted = append(res.Demoted, c.InstanceID)
			}
		}

		for _, id := range res.Demoted {
			if inst, ok := m.store.GetInstance(id); ok && inst.Status == model.StatusRunning {
				if reload {
					if inst.Env != nil && inst.Env["UMBRAMUX_NEEDS_RECREATE"] != "" {
						delete(inst.Env, "UMBRAMUX_NEEDS_RECREATE")
						_ = m.store.UpsertInstance(inst)
					}
					_, _ = m.orch.Start(ctx, id)
				} else {
					if inst.Env == nil {
						inst.Env = map[string]string{}
					}
					inst.Env["UMBRAMUX_NEEDS_RECREATE"] = "1"
					_ = m.store.UpsertInstance(inst)
				}
			}
		}
		res.Conflicts = m.DetectConflicts(policies)
	}

	if reload {
		for _, inst := range m.store.ListInstances() {
			if inst.Status == model.StatusRunning && inst.Env != nil && inst.Env["UMBRAMUX_NEEDS_RECREATE"] == "1" {
				delete(inst.Env, "UMBRAMUX_NEEDS_RECREATE")
				_ = m.store.UpsertInstance(inst)
				_, _ = m.orch.Start(ctx, inst.ID)
			}
		}
	}

	if err := os.MkdirAll(m.cfg.LogsDir(), 0o755); err != nil {
		return res, err
	}

	var activeStream []model.PortPolicy
	for _, p := range policies {
		if !model.IsDirectPortMode(p.Mode) && !isPureHTTPPolicy(p) {
			activeStream = append(activeStream, p)
		}
	}
	if len(activeStream) > 0 {
		_, _, _, _, _ = netutil.EnsureSelfSignedCert(m.cfg.CertsDir(), "camouflage-fallback")
	}
	for _, vh := range m.collectL7HTTPSVhosts(activeStream) {
		if _, ok := m.matchStoredCert(vh.certDomain); !ok {
			_, _, _, _, _ = netutil.EnsureSelfSignedCert(m.cfg.CertsDir(), vh.certDomain)
		}
	}

	rendered, bindings := m.RenderNginxConfig(policies)
	res.ManagedPorts = bindings
	res.Config = rendered
	for _, b := range bindings {
		res.FirewallHint = append(res.FirewallHint, fmt.Sprintf("ufw allow %d/%s", b.HostPort, b.Protocol))
	}

	if len(bindings) == 0 {
		if gw.Mode == "raw_override" {
			return res, fmt.Errorf("gateway mode is raw_override, but all port policies are direct (0 ports published); switch at least one port (e.g. 443/tcp) to raw or mux")
		}
		if reload {
			_ = m.SyncOuterRouter(ctx)
			if _, exists := m.store.GetInstance(GatewayInstanceID); exists {
				_, _ = m.orch.Stop(ctx, GatewayInstanceID)
			}
		}
		res.Validation = model.ValidationResult{
			InstanceID: GatewayInstanceID,
			ModuleID:   engine,
			Valid:      true,
			Command:    "direct-all",
			Output:     "All ports set to direct mode; host outer router idle.",
			CheckedAt:  time.Now().UTC(),
		}
		return res, nil
	}

	if engine == "host-go-l4" {
		if reload {

			if m.policiesNeedMidNginx(policies) {
				if _, midErr := m.ApplyMidNginx(ctx, true); midErr != nil {
					return res, fmt.Errorf("apply decoupled mid-nginx failed: %w", midErr)
				}
			}

			if gwInst, exists := m.store.GetInstance(GatewayInstanceID); exists && gwInst.Status == model.StatusRunning {
				_, _ = m.orch.Stop(ctx, GatewayInstanceID)
			}
			if (m.router != nil && m.router.IsRunning()) || m.HasRemotePortd() {
				if err := m.SyncOuterRouter(ctx); err != nil {
					res.Validation = model.ValidationResult{
						InstanceID: "host-outer-router",
						ModuleID:   "host-go-l4",
						Valid:      false,
						Command:    "host-go-l4 sync",
						Output:     err.Error(),
						CheckedAt:  time.Now().UTC(),
					}
					return res, err
				}
				res.Reloaded = true
			} else {

				res.Reloaded = false
			}
		}
		res.Validation = model.ValidationResult{
			InstanceID: "host-outer-router",
			ModuleID:   "host-go-l4",
			Valid:      true,
			Command:    "host-go-l4 validate",
			Output:     fmt.Sprintf("Host-Native Go Outer Router validated (%d managed port(s), 0 domain lock conflicts).", len(bindings)),
			CheckedAt:  time.Now().UTC(),
		}
		return res, nil
	}

	logsVol := model.VolumeMount{
		Source: filepath.ToSlash(m.cfg.LogsDir()),
		Target: "/var/log/umbramux",
	}

	inst, exists := m.store.GetInstance(GatewayInstanceID)
	if !exists {
		created, err := m.orch.CreateInstance(docker.CreateInstanceRequest{
			Name:     GatewayInstanceID,
			ModuleID: "nginx",
			Ports:    bindings,
			Volumes:  []model.VolumeMount{logsVol},
			Files:    map[string]string{"nginx.conf": rendered},
		})
		if err != nil {
			return res, err
		}
		inst = created
	} else {
		if inst.ManagementMode == model.ModeUnlocked {
			return res, fmt.Errorf("port-gateway is unlocked in Escape Hatch; lock it back via 'umbramux app lock port-gateway' before applying")
		}
		_, _ = m.escape.CreateSnapshot(inst.ID, "before super-port-manager apply")
		if _, err := m.escape.WriteFile(inst.ID, "nginx.conf", rendered, "super-port-manager apply", true); err != nil {
			return res, err
		}
		inst.Ports = bindings
		if !hasVolumeTarget(inst.Volumes, "/var/log/umbramux") {
			inst.Volumes = append(inst.Volumes, logsVol)
		}
		_ = m.store.UpsertInstance(inst)
		if spec, ok := m.orch.LookupSpec("nginx"); ok {
			_ = m.orch.WriteInstanceCompose(inst, spec)
		}
	}

	valRes, err := m.orch.Validate(ctx, inst.ID)
	if err != nil {
		return res, err
	}
	res.Validation = valRes
	if !valRes.Valid {
		return res, fmt.Errorf("nginx -t pre-check failed: %s", valRes.Output)
	}

	if reload {

		if (m.router != nil && m.router.IsRunning()) || m.HasRemotePortd() {
			_ = m.SyncOuterRouter(ctx)
		}
		if inst.Status == model.StatusRunning {
			if _, rErr := m.orch.Start(ctx, inst.ID); rErr != nil {
				return res, rErr
			}
			if _, relErr := m.orch.Reload(ctx, inst.ID); relErr != nil {
				return res, relErr
			}
		} else {
			if _, sErr := m.orch.Start(ctx, inst.ID); sErr != nil {
				return res, sErr
			}
		}
		res.Reloaded = true
	}
	return res, nil
}

func (m *Manager) demoteHostPort(instanceID string, port int, proto string) error {
	inst, ok := m.store.GetInstance(instanceID)
	if !ok {
		return fmt.Errorf("instance %q not found", instanceID)
	}

	if inst.SourceType == model.SourceTypeCustomCompose {
		return fmt.Errorf("cannot auto-arbitrate port %d/%s on custom Compose project %q: remove the host port binding manually via 'umbramux raw edit %s docker-compose.yml'", port, proto, inst.ID, inst.ID)
	}
	if inst.ManagementMode == model.ModeUnlocked {
		return fmt.Errorf("cannot auto-arbitrate port %d/%s on unlocked instance %q: lock it back via 'umbramux app lock %s' or edit via 'umbramux raw edit %s'", port, proto, inst.ID, inst.ID, inst.ID)
	}
	var kept []model.PortMapping
	for _, pm := range inst.Ports {
		if pm.HostPort == port && protocolOverlaps(pm.Protocol, proto) {
			if pm.Protocol == "tcp+udp" {

				other := "udp"
				if proto == "udp" {
					other = "tcp"
				}
				kept = append(kept, model.PortMapping{HostPort: pm.HostPort, ContainerPort: pm.ContainerPort, Protocol: other})
			}
			continue
		}
		kept = append(kept, pm)
	}
	inst.Ports = kept
	if err := m.store.UpsertInstance(inst); err != nil {
		return err
	}
	if err := m.orch.WriteInstanceCompose(inst, m.orch.ResolveSpec(inst)); err != nil {
		return err
	}
	_ = m.orch.WriteGlobalCompose()
	return nil
}

func (m *Manager) ReleaseInstanceHostPort(ctx context.Context, instanceID string, port int, proto string, applyRunning bool) error {
	inst, ok := m.store.GetInstance(instanceID)
	if !ok {
		return fmt.Errorf("instance %q not found", instanceID)
	}
	wasRunning := inst.Status == model.StatusRunning
	if err := m.demoteHostPort(instanceID, port, proto); err != nil {
		return err
	}
	if applyRunning && wasRunning {
		if _, err := m.orch.Start(ctx, instanceID); err != nil {
			return fmt.Errorf("re-apply compose after releasing %d/%s on %s: %w", port, proto, instanceID, err)
		}
	} else if wasRunning {
		if refreshed, ok := m.store.GetInstance(instanceID); ok {
			if refreshed.Env == nil {
				refreshed.Env = map[string]string{}
			}
			refreshed.Env["UMBRAMUX_NEEDS_RECREATE"] = "1"
			_ = m.store.UpsertInstance(refreshed)
		}
	}
	return nil
}

func isPureHTTPPolicy(p model.PortPolicy) bool {
	if p.Protocol == "udp" || p.Port == 443 {
		return false
	}
	if p.Port == 80 {
		return true
	}
	for _, r := range p.Rules {
		if !r.Enabled {
			continue
		}
		if r.TargetType == "https_proxy" || r.TargetType == "panel_backend" {
			return false
		}
		if (r.HTTPPath != "" || r.HTTPHost != "") && r.SNI == "" {
			return true
		}
	}
	return false
}

func effectiveDefaultAction(p model.PortPolicy) string {
	if p.DefaultAction != "" {
		return p.DefaultAction
	}
	if p.Mode == model.PortModeScopedDomain || p.Protocol == "udp" {
		return "drop"
	}
	return "mid_nginx"
}

func protocolOverlaps(a, b string) bool {
	a = strings.ToLower(a)
	b = strings.ToLower(b)
	if a == "" {
		a = "tcp"
	}
	if b == "" {
		b = "tcp"
	}
	if a == "tcp+udp" || b == "tcp+udp" {
		return true
	}
	return a == b
}

func ValidateRule(r model.PortRule) error {
	return validateRule(r)
}

func nginxMapHostPattern(dom string) string {
	d := strings.ToLower(strings.TrimSpace(dom))
	if strings.HasPrefix(d, "**.") {
		escaped := strings.ReplaceAll(d[3:], ".", `\.`)
		return `~^.+\.` + escaped + `$`
	}
	return d
}

func nginxServerNamePattern(dom string) string {
	d := strings.ToLower(strings.TrimSpace(dom))
	if strings.HasPrefix(d, "**.") {
		escaped := strings.ReplaceAll(d[3:], ".", `\.`)
		return `~^.+\.` + escaped + `$`
	}
	return d
}

func validateRule(r model.PortRule) error {
	for _, field := range []struct {
		name string
		val  string
	}{
		{"sni", r.SNI},
		{"http_host", r.HTTPHost},
		{"http_path", r.HTTPPath},
		{"cert_domain", r.CertDomain},
		{"target", r.Target},
	} {
		if !isSafeNginxToken(field.val) {
			return fmt.Errorf("invalid %s %q: contains forbidden Nginx directive characters (whitespace, newline, ';', '{', '}', quotes)", field.name, field.val)
		}
	}
	for _, cidr := range append(append([]string(nil), r.SourceCIDRs...), r.DenyCIDRs...) {
		c := strings.TrimSpace(cidr)
		if c == "" {
			continue
		}
		if strings.Contains(c, "/") {
			if _, _, err := net.ParseCIDR(c); err != nil {
				return fmt.Errorf("invalid CIDR %q: %w", c, err)
			}
		} else if net.ParseIP(c) == nil {
			return fmt.Errorf("invalid IP %q", c)
		}
	}
	switch strings.ToLower(strings.TrimSpace(r.TargetType)) {
	case "instance", "mid_nginx", "unix_socket", "internal_http", "external_site", "panel_backend", "camouflage_static", "drop":
		return nil
	case "https_proxy":
		if strings.TrimSpace(r.SNI) == "" && strings.TrimSpace(r.HTTPHost) == "" {
			return fmt.Errorf("https_proxy rule requires sni or http_host domain")
		}
		if strings.TrimSpace(r.Target) == "" {
			return fmt.Errorf("https_proxy rule requires target backend (e.g. my-app:8080 or http://...)")
		}
		return nil
	default:
		return fmt.Errorf("invalid target_type %q", r.TargetType)
	}
}

func isSafeNginxToken(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return true
	}
	return !strings.ContainsAny(s, " \t\r\n;{}\"'")
}

func (m *Manager) policiesNeedMidNginx(policies []model.PortPolicy) bool {
	for _, p := range policies {
		if model.IsDirectPortMode(p.Mode) {
			continue
		}
		def := effectiveDefaultAction(p)
		if def == "mid_nginx" || def == "camouflage_static" {
			return true
		}
		for _, r := range p.Rules {
			if !r.Enabled {
				continue
			}
			switch strings.ToLower(strings.TrimSpace(r.TargetType)) {
			case "mid_nginx", "camouflage_static", "https_proxy":
				return true
			case "panel_backend":
				if p.Port != 80 && !m.cfg.UsesTLS() {
					return true
				}
			}
		}
	}
	return false
}

func hasVolumeTarget(vols []model.VolumeMount, target string) bool {
	for _, v := range vols {
		if v.Target == target {
			return true
		}
	}
	return false
}

func normalizeStreamHostPort(raw string, defaultTLS bool) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	explicitScheme := ""
	toParse := raw
	if strings.HasPrefix(strings.ToLower(raw), "https://") {
		explicitScheme = "https"
	} else if strings.HasPrefix(strings.ToLower(raw), "http://") {
		explicitScheme = "http"
	} else {
		toParse = "http://" + raw
	}
	if u, err := url.Parse(toParse); err == nil && u.Host != "" {
		hostPort := u.Host
		if _, _, sErr := net.SplitHostPort(hostPort); sErr == nil {
			return hostPort
		}
		port := "80"
		if explicitScheme == "https" || (explicitScheme == "" && defaultTLS) {
			port = "443"
		}
		return net.JoinHostPort(u.Hostname(), port)
	}
	clean := strings.TrimPrefix(strings.TrimPrefix(raw, "https://"), "http://")
	if idx := strings.IndexByte(clean, '/'); idx >= 0 {
		clean = clean[:idx]
	}
	if clean == "" {
		return ""
	}
	if _, _, err := net.SplitHostPort(clean); err == nil {
		return clean
	}
	if defaultTLS {
		return net.JoinHostPort(clean, "443")
	}
	return net.JoinHostPort(clean, "80")
}

func isTCPPortListening(port int) bool {
	conn, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(port), 120*time.Millisecond)
	if err == nil {
		_ = conn.Close()
		return true
	}
	return false
}
