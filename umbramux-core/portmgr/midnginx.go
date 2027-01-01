package portmgr

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/docker"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/netutil"
)

type MidNginxApplyResult struct {
	InstanceID    string                 `json:"instance_id"`
	LoopbackHTTPS int                    `json:"loopback_https"`
	LoopbackHTTP  int                    `json:"loopback_http"`
	RouteCount    int                    `json:"route_count"`
	Config        string                 `json:"config"`
	Validation    model.ValidationResult `json:"validation"`
	Reloaded      bool                   `json:"reloaded"`
	AppliedAt     time.Time              `json:"applied_at"`
}

func (m *Manager) ListMidNginxRoutes() []model.MidNginxRoute {
	routes := m.store.ListMidNginxRoutes()
	sort.Slice(routes, func(i, j int) bool {
		if routes[i].Domain != routes[j].Domain {
			return routes[i].Domain < routes[j].Domain
		}
		return routes[i].HTTPPath < routes[j].HTTPPath
	})
	return routes
}

func (m *Manager) AddMidNginxRoute(ctx context.Context, route model.MidNginxRoute, bindOuter443, applyNow bool) (model.MidNginxRoute, error) {
	route.Domain = netutil.NormalizeDomain(route.Domain)
	if route.Domain == "" || !isSafeNginxToken(route.Domain) || !netutil.IsValidCertDomain(route.Domain) {
		return model.MidNginxRoute{}, fmt.Errorf("invalid domain %q (use exact domain or single-label *.domain)", route.Domain)
	}
	route.CertDomain = netutil.NormalizeDomain(route.CertDomain)
	if route.CertDomain == "" {
		route.CertDomain = route.Domain
	}
	if !isSafeNginxToken(route.CertDomain) || !netutil.IsValidCertDomain(route.CertDomain) {
		return model.MidNginxRoute{}, fmt.Errorf("invalid cert_domain %q (use exact domain or single-label *.domain)", route.CertDomain)
	}
	route.HTTPPath = strings.TrimSpace(route.HTTPPath)
	if route.HTTPPath == "" {
		route.HTTPPath = "/"
	}
	if !isSafeNginxToken(route.HTTPPath) {
		return model.MidNginxRoute{}, fmt.Errorf("invalid http_path %q", route.HTTPPath)
	}
	route.TargetType = strings.ToLower(strings.TrimSpace(route.TargetType))
	if route.TargetType == "" {
		route.TargetType = "instance"
	}
	route.Target = strings.TrimSpace(route.Target)
	switch route.TargetType {
	case "instance", "internal_http", "external_site":
		if route.Target == "" || !isSafeNginxToken(route.Target) {
			return model.MidNginxRoute{}, fmt.Errorf("target is required and must be a valid host/URL for target_type=%s", route.TargetType)
		}
	case "webroot", "panel_backend":
		if route.Target != "" && (!isSafeNginxToken(route.Target) || strings.Contains(route.Target, "..")) {
			return model.MidNginxRoute{}, fmt.Errorf("invalid target %q (path traversal or unsafe characters rejected)", route.Target)
		}
	default:
		return model.MidNginxRoute{}, fmt.Errorf("invalid mid-nginx target_type %q (use instance, internal_http, external_site, webroot, or panel_backend)", route.TargetType)
	}

	if route.ID == "" {
		route.ID = "mid-" + config.RandomHex(4)
	}

	if route.Enabled {
		for _, existing := range m.store.ListMidNginxRoutes() {
			if !existing.Enabled || existing.ID == route.ID {
				continue
			}
			exPath := strings.TrimSpace(existing.HTTPPath)
			if exPath == "" {
				exPath = "/"
			}
			if domainsOverlap(existing.Domain, route.Domain) && exPath == route.HTTPPath {
				return model.MidNginxRoute{}, fmt.Errorf("domain lock conflict in mid-nginx: %s%s overlaps existing route %q (%s -> %s)",
					route.Domain, route.HTTPPath, existing.ID, existing.TargetType, existing.Target)
			}
		}
		if lockedRule, locked := m.CheckDomainLock(443, "tcp", route.Domain, ""); locked {
			if !strings.EqualFold(lockedRule.TargetType, "mid_nginx") && !strings.EqualFold(lockedRule.TargetType, "https_proxy") {
				return model.MidNginxRoute{}, fmt.Errorf("domain lock conflict on 443/tcp: domain %q is already exclusively bound to %s (%s -> %s); cannot also bind to mid-nginx",
					route.Domain, lockedRule.ID, lockedRule.TargetType, lockedRule.Target)
			}
		}
	}

	prevRoute, existedBefore := m.store.GetMidNginxRoute(route.ID)
	if err := m.store.UpsertMidNginxRoute(route); err != nil {
		return model.MidNginxRoute{}, err
	}

	var prevPol model.PortPolicy
	var polExisted bool
	var promoted bool
	var addedOuterRuleID string

	rollbackAll := func() {
		if addedOuterRuleID != "" {
			if curPol, ok := m.store.GetPortPolicy(443, "tcp"); ok {
				kept := make([]model.PortRule, 0, len(curPol.Rules))
				for _, ru := range curPol.Rules {
					if ru.ID != addedOuterRuleID {
						kept = append(kept, ru)
					}
				}
				curPol.Rules = kept
				_ = m.store.UpsertPortPolicy(curPol)
			}
		}
		if promoted {
			if polExisted {
				_ = m.store.UpsertPortPolicy(prevPol)
			} else {
				_ = m.store.DeletePortPolicy(443, "tcp")
			}
		}
		if existedBefore {
			_ = m.store.UpsertMidNginxRoute(prevRoute)
		} else {
			_ = m.store.DeleteMidNginxRoute(route.ID)
		}
	}

	if bindOuter443 && route.Enabled {
		exactCovered := false
		if curPol, ok := m.store.GetPortPolicy(443, "tcp"); ok && !model.IsDirectPortMode(curPol.Mode) {
			for _, ru := range curPol.Rules {
				if ru.Enabled && (strings.EqualFold(ru.TargetType, "mid_nginx") || strings.EqualFold(ru.TargetType, "https_proxy")) &&
					strings.EqualFold(normalizedRuleDomain(ru), route.Domain) {
					exactCovered = true
					break
				}
			}
		}
		if !exactCovered {
			m.EnsureDefaultPolicies()
			prevPol, polExisted = m.store.GetPortPolicy(443, "tcp")
			if !polExisted || model.IsDirectPortMode(prevPol.Mode) {
				if err := m.promoteBypassConfigOnly(443, "tcp"); err != nil {
					rollbackAll()
					return model.MidNginxRoute{}, fmt.Errorf("outer 443/tcp promote failed (rolled back): %w", err)
				}
				promoted = true
			}
			newRuleID := "pr-mid-" + config.RandomHex(4)
			if _, err := m.AddRule(443, "tcp", model.PortRule{
				ID:         newRuleID,
				Name:       "mid-" + route.Domain,
				Enabled:    true,
				SNI:        route.Domain,
				CertDomain: route.CertDomain,
				TargetType: "mid_nginx",
				Target:     MidNginxInstanceID,
			}); err != nil {
				rollbackAll()
				return model.MidNginxRoute{}, fmt.Errorf("outer 443/tcp binding failed (rolled back): %w", err)
			}
			addedOuterRuleID = newRuleID
		}
	}

	if applyNow {
		if _, err := m.ApplyMidNginx(ctx, true); err != nil {
			rollbackAll()
			return model.MidNginxRoute{}, err
		}
		if _, err := m.Apply(ctx, true, true); err != nil {
			rollbackAll()
			return model.MidNginxRoute{}, err
		}
	}

	if existedBefore && (!route.Enabled || !strings.EqualFold(prevRoute.Domain, route.Domain)) {
		m.cleanupUnusedMidNginxOuterLock(prevRoute.Domain)
		if applyNow {
			_ = m.SyncOuterRouter(ctx)
		}
	}
	return route, nil
}

func (m *Manager) cleanupUnusedMidNginxOuterLock(domain string) {
	domain = strings.TrimSpace(domain)
	if domain == "" {
		return
	}
	for _, r := range m.store.ListMidNginxRoutes() {
		if r.Enabled && strings.EqualFold(r.Domain, domain) {
			return
		}
	}
	if pol, hasPol := m.store.GetPortPolicy(443, "tcp"); hasPol {
		for _, pr := range pol.Rules {
			if (strings.EqualFold(pr.TargetType, "mid_nginx") || strings.EqualFold(pr.TargetType, "https_proxy")) && strings.EqualFold(normalizedRuleDomain(pr), domain) {
				_, _ = m.DeleteRule(443, "tcp", pr.ID)
			}
		}
	}
}

func (m *Manager) DeleteMidNginxRoute(ctx context.Context, idOrDomain string, applyNow bool) error {
	target, ok := m.store.GetMidNginxRoute(idOrDomain)
	if !ok {
		return fmt.Errorf("mid-nginx route %q not found", idOrDomain)
	}
	if err := m.store.DeleteMidNginxRoute(target.ID); err != nil {
		return err
	}

	stillUsed := false
	for _, r := range m.store.ListMidNginxRoutes() {
		if r.Enabled && strings.EqualFold(r.Domain, target.Domain) {
			stillUsed = true
			break
		}
	}
	if !stillUsed {
		if pol, hasPol := m.store.GetPortPolicy(443, "tcp"); hasPol {
			for _, pr := range pol.Rules {
				if (strings.EqualFold(pr.TargetType, "mid_nginx") || strings.EqualFold(pr.TargetType, "https_proxy")) && strings.EqualFold(normalizedRuleDomain(pr), target.Domain) {
					_, _ = m.DeleteRule(443, "tcp", pr.ID)
				}
			}
		}
	}

	if applyNow {
		if _, exists := m.store.GetInstance(MidNginxInstanceID); exists {
			_, _ = m.ApplyMidNginx(ctx, true)
		}
		_ = m.SyncOuterRouter(ctx)
	}
	return nil
}

func (m *Manager) RenderMidNginxConfig() string {
	routes := m.ListMidNginxRoutes()

	type midDomainGroup struct {
		domain     string
		certDomain string
		routes     []model.MidNginxRoute
	}
	var order []string
	groups := map[string]*midDomainGroup{}
	for _, r := range routes {
		if !r.Enabled {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(r.Domain))
		if key == "" {
			continue
		}
		g, ok := groups[key]
		if !ok {
			cd := strings.TrimSpace(r.CertDomain)
			if cd == "" {
				cd = r.Domain
			}
			g = &midDomainGroup{domain: r.Domain, certDomain: cd}
			groups[key] = g
			order = append(order, key)
		}
		g.routes = append(g.routes, r)
	}

	cfgSnap := m.cfg.Snapshot()

	for _, pol := range m.store.ListPortPolicies() {
		if model.IsDirectPortMode(pol.Mode) || pol.Protocol != "tcp" || pol.Port == 80 {
			continue
		}
		for _, pr := range pol.Rules {
			if !pr.Enabled || (pr.TargetType != "https_proxy" && pr.TargetType != "panel_backend") {
				continue
			}
			dom := normalizedRuleDomain(pr)
			if dom == "" && pr.TargetType == "panel_backend" {
				dom = strings.ToLower(strings.TrimSpace(cfgSnap.PanelTLSDomain))
			}
			if dom == "" {
				continue
			}
			cd := strings.TrimSpace(pr.CertDomain)
			if cd == "" {
				cd = dom
			}
			tt := "instance"
			if pr.TargetType == "panel_backend" {
				tt = "panel_backend"
			} else if strings.HasPrefix(pr.Target, "http://") || strings.HasPrefix(pr.Target, "https://") {
				tt = "internal_http"
			}
			hp := strings.TrimSpace(pr.HTTPPath)
			if hp == "" {
				hp = "/"
			}
			newR := model.MidNginxRoute{
				ID:         "port-" + pr.ID,
				Domain:     dom,
				CertDomain: cd,
				HTTPPath:   hp,
				TargetType: tt,
				Target:     pr.Target,
				EnableWS:   true,
				Enabled:    true,
			}
			if existingGroup, exists := groups[dom]; exists {
				dupPath := false
				for _, er := range existingGroup.routes {
					ep := strings.TrimSpace(er.HTTPPath)
					if ep == "" {
						ep = "/"
					}
					if ep == hp {
						dupPath = true
						break
					}
				}
				if !dupPath {
					existingGroup.routes = append(existingGroup.routes, newR)
				}
				continue
			}
			groups[dom] = &midDomainGroup{
				domain:     dom,
				certDomain: cd,
				routes:     []model.MidNginxRoute{newR},
			}
			order = append(order, dom)
		}
	}

	if cfgSnap.PanelMode == config.PanelModePort443Sync && strings.TrimSpace(cfgSnap.PanelTLSDomain) != "" {
		pDom := strings.ToLower(strings.TrimSpace(cfgSnap.PanelTLSDomain))
		autoPanel := model.MidNginxRoute{
			ID:         "auto-panel-443",
			Domain:     pDom,
			CertDomain: pDom,
			HTTPPath:   "/",
			TargetType: "panel_backend",
			EnableWS:   true,
			Enabled:    true,
		}
		if existingGroup, exists := groups[pDom]; !exists {
			groups[pDom] = &midDomainGroup{
				domain:     pDom,
				certDomain: pDom,
				routes:     []model.MidNginxRoute{autoPanel},
			}
			order = append(order, pDom)
		} else {
			hasPanel := false
			for _, er := range existingGroup.routes {
				if er.TargetType == "panel_backend" {
					hasPanel = true
					break
				}
			}
			if !hasPanel {
				existingGroup.routes = append(existingGroup.routes, autoPanel)
			}
		}
	}

	var b strings.Builder
	b.WriteString("# =============================================================================\n")
	b.WriteString("# Auto-generated by Umbramux v" + config.Version + " Middle-Layer Nginx (mid-nginx)\n")
	b.WriteString("# Decoupled L7 Multi-Domain HTTPS Websites + VVT Xray Native Fallback (:80)\n")
	b.WriteString("# NEVER binds host 443/80 directly; receives traffic from Host Go Outer Router\n")
	b.WriteString("# =============================================================================\n")
	b.WriteString("worker_processes auto;\n")
	b.WriteString("events { worker_connections 2048; }\n\n")
	b.WriteString("http {\n")
	b.WriteString("    include mime.types;\n")
	b.WriteString("    default_type application/octet-stream;\n")
	b.WriteString("    sendfile on;\n")
	b.WriteString("    server_tokens off;\n")
	b.WriteString("    resolver 127.0.0.11 valid=10s ipv6=off;\n\n")
	b.WriteString("    log_format umbramux_probe_http '$time_iso8601|$remote_addr|$server_port|$host|$request_method|$request_uri|$status|$bytes_sent|$http_user_agent';\n")
	b.WriteString("    access_log /var/log/umbramux/port-gateway-http.log umbramux_probe_http;\n\n")

	panelPath := cfgSnap.EffectivePanelPath()
	subPath := cfgSnap.EffectiveSubPath()
	b.WriteString("    server {\n")
	b.WriteString("        listen 80 default_server;\n")
	b.WriteString("        listen [::]:80 default_server;\n")
	b.WriteString("        server_name _;\n\n")
	b.WriteString("        location ^~ /.well-known/acme-challenge/ {\n")
	b.WriteString("            root /srv/webroot;\n")
	b.WriteString("            default_type \"text/plain\";\n")
	b.WriteString("        }\n\n")

	if cfgSnap.PanelMode == config.PanelModePort443Sync && m.hasVVTProxyOnDomain(cfgSnap.PanelTLSDomain) {
		writePanelSockLocations(&b, panelPath, subPath, nil)
	}
	b.WriteString("        location / {\n")
	b.WriteString("            root /srv/webroot;\n")
	b.WriteString("            index index.html;\n")
	b.WriteString("        }\n")
	b.WriteString("    }\n\n")

	b.WriteString("    # Catch-all HTTPS :443 camouflage fallback (for unmatched SNI / bare-IP probes)\n")
	b.WriteString("    server {\n")
	b.WriteString("        listen 443 ssl default_server;\n")
	b.WriteString("        listen [::]:443 ssl default_server;\n")
	b.WriteString("        http2 on;\n")
	b.WriteString("        server_name _;\n")
	b.WriteString("        ssl_certificate /etc/umbramux/certs/camouflage-fallback/fullchain.pem;\n")
	b.WriteString("        ssl_certificate_key /etc/umbramux/certs/camouflage-fallback/privkey.pem;\n")
	b.WriteString("        ssl_protocols TLSv1.2 TLSv1.3;\n")
	b.WriteString("        location / {\n")
	b.WriteString("            root /srv/webroot;\n")
	b.WriteString("            index index.html;\n")
	b.WriteString("        }\n")
	b.WriteString("    }\n\n")

	for _, key := range order {
		g := groups[key]
		safeCert := m.resolveCertSubdir(g.certDomain)
		b.WriteString("    server {\n")
		b.WriteString("        listen 443 ssl;\n")
		b.WriteString("        listen [::]:443 ssl;\n")
		b.WriteString("        http2 on;\n")
		b.WriteString(fmt.Sprintf("        server_name %s;\n", nginxServerNamePattern(g.domain)))
		b.WriteString(fmt.Sprintf("        ssl_certificate /etc/umbramux/certs/%s/fullchain.pem;\n", safeCert))
		b.WriteString(fmt.Sprintf("        ssl_certificate_key /etc/umbramux/certs/%s/privkey.pem;\n", safeCert))
		b.WriteString("        ssl_protocols TLSv1.2 TLSv1.3;\n\n")

		hasRoot := false
		emittedLocs := map[string]bool{}
		for _, r := range g.routes {
			loc := strings.TrimSpace(r.HTTPPath)
			if loc == "" {
				loc = "/"
			}
			if r.TargetType == "panel_backend" && (loc == "/" || loc == panelPath) {
				writePanelSockLocations(&b, panelPath, subPath, emittedLocs)
				continue
			}
			if emittedLocs[loc] {
				continue
			}
			emittedLocs[loc] = true
			if loc == "/" {
				hasRoot = true
			}
			b.WriteString(fmt.Sprintf("        location %s {\n", loc))
			if r.TargetType == "webroot" {
				rootDir := "/srv/webroot"
				if sub := strings.Trim(strings.TrimSpace(r.Target), "/"); sub != "" {
					rootDir = "/srv/webroot/" + sub
				}
				b.WriteString(fmt.Sprintf("            root %s;\n", rootDir))
				b.WriteString("            index index.html;\n")
				b.WriteString("            try_files $uri $uri/ /index.html;\n")
			} else {
				up := m.resolveMidNginxUpstream(r)
				writeDynamicProxyPass(&b, up, "            ")
				b.WriteString("            proxy_http_version 1.1;\n")
				if r.EnableWS || r.TargetType == "panel_backend" {
					b.WriteString("            proxy_set_header Upgrade $http_upgrade;\n")
					b.WriteString("            proxy_set_header Connection \"upgrade\";\n")
				}
				if r.TargetType == "external_site" {
					hostHdr := extractURLHost(up)
					if hostHdr != "" {
						b.WriteString(fmt.Sprintf("            proxy_set_header Host %s;\n", hostHdr))
					}
					b.WriteString("            proxy_ssl_server_name on;\n")
				} else {
					b.WriteString("            proxy_set_header Host $host;\n")
				}
				b.WriteString("            proxy_set_header X-Real-IP $remote_addr;\n")
				b.WriteString("            proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;\n")
				b.WriteString("            proxy_set_header X-Forwarded-Proto https;\n")
			}
			b.WriteString("        }\n\n")
		}
		if !hasRoot {
			b.WriteString("        location / {\n")
			b.WriteString("            root /srv/webroot;\n")
			b.WriteString("            index index.html;\n")
			b.WriteString("        }\n")
		}
		b.WriteString("    }\n\n")
	}

	b.WriteString("}\n")
	return b.String()
}

func (m *Manager) hasVVTProxyOnDomain(domain string) bool {
	dom := netutil.NormalizeDomain(domain)
	if dom == "" {
		return false
	}
	for _, inst := range m.store.ListInstances() {
		if !inst.Enabled || !strings.Contains(inst.FallbackTarget, MidNginxInstanceID) {
			continue
		}
		if netutil.NormalizeDomain(inst.TLSCertDomain) == dom {
			return true
		}
	}
	for _, n := range m.store.ListNodes() {
		if netutil.NormalizeDomain(n.SNI) == dom {
			if inst, ok := m.store.GetInstance(n.InstanceID); ok && inst.Enabled && strings.Contains(inst.FallbackTarget, MidNginxInstanceID) {
				return true
			}
		}
	}
	return false
}

func writePanelSockLocations(b *strings.Builder, panelPath, subPath string, emitted map[string]bool) {
	for _, prefix := range []string{panelPath, subPath} {
		if prefix == "" || prefix == "/" {
			continue
		}
		if emitted != nil {
			if emitted[prefix] {
				continue
			}
			emitted[prefix] = true
		}
		b.WriteString(fmt.Sprintf("        location ^~ %s {\n", prefix))
		b.WriteString("            proxy_pass http://unix:/run/umbramux/panel.sock:;\n")
		b.WriteString("            proxy_http_version 1.1;\n")
		b.WriteString("            proxy_buffering off;\n")
		b.WriteString("            proxy_read_timeout 3600s;\n")
		b.WriteString("            proxy_set_header Upgrade $http_upgrade;\n")
		b.WriteString("            proxy_set_header Connection \"upgrade\";\n")
		b.WriteString("            proxy_set_header Host $host;\n")
		b.WriteString("            proxy_set_header X-Real-IP $remote_addr;\n")
		b.WriteString("            proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;\n")
		b.WriteString("            proxy_set_header X-Forwarded-Proto $scheme;\n")
		b.WriteString("        }\n\n")
	}
}

func (m *Manager) resolveMidNginxUpstream(r model.MidNginxRoute) string {
	t := strings.TrimSpace(r.Target)
	switch r.TargetType {
	case "panel_backend":
		return "http://unix:/run/umbramux/panel.sock:"
	case "instance":
		return "http://" + m.resolveStreamTarget("instance", t)
	case "external_site":
		clean := strings.TrimRight(t, "/")
		if strings.HasPrefix(clean, "http://") || strings.HasPrefix(clean, "https://") {
			return clean
		}
		return "https://" + clean
	case "internal_http":
		clean := strings.TrimRight(t, "/")
		if strings.HasPrefix(clean, "http://") || strings.HasPrefix(clean, "https://") {
			return clean
		}
		return "http://" + clean
	default:
		return "http://127.0.0.1:80"
	}
}

func extractURLHost(raw string) string {
	s := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(raw), "https://"), "http://")
	if idx := strings.IndexByte(s, '/'); idx >= 0 {
		s = s[:idx]
	}
	if h, _, err := net.SplitHostPort(s); err == nil {
		return h
	}
	return s
}

func (m *Manager) EnsureMidNginx(ctx context.Context, start bool) (model.Instance, error) {
	if inst, ok := m.store.GetInstance(MidNginxInstanceID); ok {
		if start && inst.Status != model.StatusRunning {
			if _, err := m.ApplyMidNginx(ctx, true); err != nil {
				return inst, err
			}
			if fresh, ok2 := m.store.GetInstance(MidNginxInstanceID); ok2 {
				return fresh, nil
			}
		}
		return inst, nil
	}
	res, err := m.ApplyMidNginx(ctx, start)
	if err != nil {
		return model.Instance{}, err
	}
	inst, _ := m.store.GetInstance(res.InstanceID)
	return inst, nil
}

func (m *Manager) ApplyMidNginx(ctx context.Context, reload bool) (MidNginxApplyResult, error) {
	if err := os.MkdirAll(m.cfg.LogsDir(), 0o755); err != nil {
		return MidNginxApplyResult{}, err
	}
	if err := os.MkdirAll(m.cfg.WebrootDir(), 0o755); err != nil {
		return MidNginxApplyResult{}, err
	}

	indexPath := filepath.Join(m.cfg.WebrootDir(), "index.html")
	if _, err := os.Stat(indexPath); os.IsNotExist(err) {
		_ = os.WriteFile(indexPath, []byte("<!doctype html><html><head><meta charset=\"utf-8\"><title>Edge Status</title></head><body><h1>Service Online</h1><p>All systems operational.</p></body></html>\n"), 0o644)
	}

	_, _, _, _, _ = netutil.EnsureSelfSignedCert(m.cfg.CertsDir(), "camouflage-fallback")
	ensureCertForHost := func(host string) {
		if strings.TrimSpace(host) == "" {
			return
		}
		if _, ok := m.matchStoredCert(host); ok {
			return
		}
		_, _, _, _, _ = netutil.EnsureSelfSignedCert(m.cfg.CertsDir(), host)
	}
	routes := m.ListMidNginxRoutes()
	for _, r := range routes {
		if !r.Enabled {
			continue
		}
		cd := strings.TrimSpace(r.CertDomain)
		if cd == "" {
			cd = r.Domain
		}
		ensureCertForHost(cd)
	}
	cfgSnap := m.cfg.Snapshot()
	for _, pol := range m.store.ListPortPolicies() {
		if model.IsDirectPortMode(pol.Mode) || pol.Protocol != "tcp" || pol.Port == 80 {
			continue
		}
		for _, pr := range pol.Rules {
			if !pr.Enabled || (pr.TargetType != "https_proxy" && pr.TargetType != "panel_backend") {
				continue
			}
			cd := strings.TrimSpace(pr.CertDomain)
			if cd == "" {
				cd = normalizedRuleDomain(pr)
			}
			if cd == "" && pr.TargetType == "panel_backend" {
				cd = strings.TrimSpace(cfgSnap.PanelTLSDomain)
			}
			ensureCertForHost(cd)
		}
	}
	if cfgSnap.PanelMode == config.PanelModePort443Sync && strings.TrimSpace(cfgSnap.PanelTLSDomain) != "" {
		ensureCertForHost(cfgSnap.PanelTLSDomain)
	}

	rendered := m.RenderMidNginxConfig()
	absLogs := m.cfg.LogsDir()
	if abs, err := filepath.Abs(absLogs); err == nil {
		absLogs = abs
	}
	logsVol := model.VolumeMount{
		Source: filepath.ToSlash(absLogs),
		Target: "/var/log/umbramux",
	}

	inst, exists := m.store.GetInstance(MidNginxInstanceID)
	if !exists {
		allocated := m.store.AllocateLoopbackPorts(2)
		httpLoopback := 28101
		if len(allocated) >= 2 {
			httpLoopback = allocated[1]
		} else if len(allocated) == 1 {
			httpLoopback = allocated[0]
		}
		created, err := m.orch.CreateInstance(docker.CreateInstanceRequest{
			Name:         MidNginxInstanceID,
			ModuleID:     "nginx",
			InternalPort: 443,
			Ports:        []model.PortMapping{},
			Env:          map[string]string{"MID_HTTP_LOOPBACK": strconv.Itoa(httpLoopback)},
			Volumes:      []model.VolumeMount{logsVol},
			Files:        map[string]string{"nginx.conf": rendered},
		})
		if err != nil {
			return MidNginxApplyResult{}, err
		}

		if created.LoopbackPort == httpLoopback {
			nextPorts := m.store.AllocateLoopbackPorts(1, created.LoopbackPort)
			if len(nextPorts) > 0 {
				httpLoopback = nextPorts[0]
			}
			if created.Env == nil {
				created.Env = map[string]string{}
			}
			created.Env["MID_HTTP_LOOPBACK"] = strconv.Itoa(httpLoopback)
			_ = m.store.UpsertInstance(created)
			_ = m.orch.WriteEnvFile(created)
			if spec, ok := m.orch.LookupSpec("nginx"); ok {
				_ = m.orch.WriteInstanceCompose(created, spec)
			}
			_ = m.orch.WriteGlobalCompose()
		}
		inst = created
	} else {
		if inst.ManagementMode == model.ModeUnlocked {
			return MidNginxApplyResult{}, fmt.Errorf("mid-nginx is unlocked in Escape Hatch; lock it back before applying")
		}
		_, _ = m.escape.CreateSnapshot(inst.ID, "before mid-nginx apply")
		if _, err := m.escape.WriteFile(inst.ID, "nginx.conf", rendered, "mid-nginx apply", true); err != nil {
			return MidNginxApplyResult{}, err
		}
		changed := false
		if inst.InternalPort != 443 {
			inst.InternalPort = 443
			changed = true
		}
		if inst.LoopbackPort <= 0 {
			p := m.store.AllocateLoopbackPorts(1)
			if len(p) > 0 {
				inst.LoopbackPort = p[0]
			}
			changed = true
		}
		if inst.Env == nil {
			inst.Env = map[string]string{}
		}
		httpStr := strings.TrimSpace(inst.Env["MID_HTTP_LOOPBACK"])
		httpInt, _ := strconv.Atoi(httpStr)
		if httpStr == "" || httpInt <= 0 || httpInt == inst.LoopbackPort {
			p := m.store.AllocateLoopbackPorts(1, inst.LoopbackPort)
			if len(p) > 0 {
				inst.Env["MID_HTTP_LOOPBACK"] = strconv.Itoa(p[0])
			}
			changed = true
		}
		if !hasVolumeTarget(inst.Volumes, "/var/log/umbramux") {
			inst.Volumes = append(inst.Volumes, logsVol)
			changed = true
		}
		if len(inst.Ports) > 0 {
			inst.Ports = []model.PortMapping{}
			changed = true
		}
		if changed {
			_ = m.store.UpsertInstance(inst)
			_ = m.orch.WriteEnvFile(inst)
			if spec, ok := m.orch.LookupSpec("nginx"); ok {
				_ = m.orch.WriteInstanceCompose(inst, spec)
			}
			_ = m.orch.WriteGlobalCompose()
		}
	}

	httpLP, _ := strconv.Atoi(strings.TrimSpace(inst.Env["MID_HTTP_LOOPBACK"]))
	res := MidNginxApplyResult{
		InstanceID:    inst.ID,
		LoopbackHTTPS: inst.LoopbackPort,
		LoopbackHTTP:  httpLP,
		RouteCount:    len(routes),
		Config:        rendered,
		AppliedAt:     time.Now().UTC(),
	}

	valRes, err := m.orch.Validate(ctx, inst.ID)
	if err != nil {
		return res, err
	}
	res.Validation = valRes
	if !valRes.Valid {
		return res, fmt.Errorf("mid-nginx nginx -t failed: %s", valRes.Output)
	}

	if reload {
		if inst.Status == model.StatusRunning {
			if _, err := m.orch.Start(ctx, inst.ID); err != nil {
				return res, err
			}
			if _, err := m.orch.Reload(ctx, inst.ID); err != nil {
				return res, fmt.Errorf("mid-nginx reload failed: %w", err)
			}
		} else {
			if _, err := m.orch.Start(ctx, inst.ID); err != nil {
				return res, err
			}
		}
		res.Reloaded = true
	}
	return res, nil
}
