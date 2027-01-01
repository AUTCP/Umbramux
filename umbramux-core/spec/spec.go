package spec

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"reflect"
	"sort"
	"strings"

	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/docker"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/netutil"
	"github.com/umbramux/umbramux/umbramux-core/portmgr"
	"github.com/umbramux/umbramux/umbramux-core/store"
)

const SchemaVersion = "core/v1"

type Document struct {
	SchemaVersion string               `json:"schema_version"`
	Cluster       *ClusterSpec         `json:"cluster,omitempty"`
	Panel         *PanelSpec           `json:"panel,omitempty"`
	Gateway       *GatewaySpec         `json:"gateway,omitempty"`
	TLS           *TLSSpec             `json:"tls,omitempty"`
	Ports         []PortSpec           `json:"ports,omitempty"`
	Domains       []DomainRouteSpec    `json:"domains,omitempty"`
	PortHopping   []HopSpec            `json:"port_hopping,omitempty"`
	Workloads     []WorkloadSpec       `json:"workloads,omitempty"`
	Proxies       []ProxySpec          `json:"proxies,omitempty"`
	Instances     []WorkloadSpec       `json:"instances,omitempty"`
	Identities    []IdentityPolicySpec `json:"identities,omitempty"`
}

type ClusterSpec struct {
	Role           string            `json:"role,omitempty"`
	NodeID         string            `json:"node_id,omitempty"`
	Region         string            `json:"region,omitempty"`
	Labels         map[string]string `json:"labels,omitempty"`
	MasterEndpoint string            `json:"master_endpoint,omitempty"`
}

type PanelSpec struct {
	Mode         string   `json:"mode,omitempty"`
	ListenAddr   string   `json:"listen_addr,omitempty"`
	TLSTier      string   `json:"tls_tier,omitempty"`
	TLSDomain    string   `json:"tls_domain,omitempty"`
	PanelPath    string   `json:"panel_path,omitempty"`
	SubPath      string   `json:"sub_path,omitempty"`
	SubBaseURL   string   `json:"sub_base_url,omitempty"`
	AllowedHosts []string `json:"allowed_hosts,omitempty"`
	DecoyMode    string   `json:"decoy_mode,omitempty"`
	Edition        string   `json:"edition,omitempty"`
	ProxyEdition   string   `json:"proxy_edition,omitempty"`
	RuntimeEdition string   `json:"runtime_edition,omitempty"`
	Language       string   `json:"language,omitempty"`
	UILanguage   string   `json:"ui_language,omitempty"`
	CLILanguage  string   `json:"cli_language,omitempty"`
}

type GatewaySpec struct {
	Mode                string `json:"mode,omitempty"`
	GlobalStreamSnippet string `json:"global_stream_snippet,omitempty"`
	GlobalHTTPSnippet   string `json:"global_http_snippet,omitempty"`
	RawConfig           string `json:"raw_config,omitempty"`
}

type TLSSpec struct {
	AutoRenewDays int              `json:"auto_renew_days,omitempty"`
	Bindings      []TLSBindingSpec `json:"bindings,omitempty"`
}

type TLSBindingSpec struct {
	Domain     string   `json:"domain"`
	AltDomains []string `json:"alt_domains,omitempty"`
	Provider   string   `json:"provider,omitempty"`
	AutoRenew  bool     `json:"auto_renew,omitempty"`
}

type PortSpec struct {
	Port            int                    `json:"port"`
	Protocol        string                 `json:"protocol"`
	Mode            model.PortTakeoverMode `json:"mode"`
	BypassInstance  string                 `json:"bypass_instance,omitempty"`
	DefaultAction   string                 `json:"default_action,omitempty"`
	DefaultTarget   string                 `json:"default_target,omitempty"`
	ProbeMonitoring bool                   `json:"probe_monitoring"`
	CustomSnippet   string                 `json:"custom_snippet,omitempty"`
	Rules           []model.PortRule       `json:"rules,omitempty"`
}

type DomainRouteSpec struct {
	ID         string `json:"id,omitempty"`
	Domain     string `json:"domain"`
	CertDomain string `json:"cert_domain,omitempty"`
	HTTPPath   string `json:"http_path,omitempty"`
	TargetType string `json:"target_type"`
	Target     string `json:"target,omitempty"`
	EnableWS   bool   `json:"enable_ws"`
	Enabled    bool   `json:"enabled"`
}

type HopSpec struct {
	ID         string `json:"id,omitempty"`
	Name       string `json:"name"`
	Protocol   string `json:"protocol"`
	StartPort  int    `json:"start_port"`
	EndPort    int    `json:"end_port"`
	TargetPort int    `json:"target_port"`
	Interface  string `json:"interface,omitempty"`
	InstanceID string `json:"instance_id,omitempty"`
	Enabled    bool   `json:"enabled"`
}

type WorkloadSpec struct {
	ID             string              `json:"id"`
	ModuleID       string              `json:"module_id,omitempty"`
	Image          string              `json:"image,omitempty"`
	Tag            string              `json:"tag,omitempty"`
	Enabled        bool                `json:"enabled"`
	TLSCertDomain  string              `json:"tls_cert_domain,omitempty"`
	FallbackTarget string              `json:"fallback_target,omitempty"`
	LoopbackPort   int                 `json:"loopback_port,omitempty"`
	InternalPort   int                 `json:"internal_port,omitempty"`
	Ports          []model.PortMapping `json:"ports,omitempty"`
	Env            map[string]string   `json:"env,omitempty"`
}

type IdentityPolicySpec struct {
	InstanceID   string  `json:"instance_id"`
	Name         string  `json:"name"`
	QuotaGB      float64 `json:"quota_gb,omitempty"`
	ResetDay     int     `json:"reset_day,omitempty"`
	ExceedAction string  `json:"exceed_action,omitempty"`
	Enabled      bool    `json:"enabled"`
}

type ValidateOptions struct {
	Strict bool `json:"strict"`
}

type ValidationReport struct {
	Valid         bool     `json:"valid"`
	SchemaVersion string   `json:"schema_version"`
	Strict        bool     `json:"strict,omitempty"`
	Errors        []string `json:"errors,omitempty"`
	Warnings      []string `json:"warnings,omitempty"`
}

type DiffChange struct {
	Section string `json:"section"`
	Key     string `json:"key"`
	Action  string `json:"action"`
	Detail  string `json:"detail"`
}

type DiffReport struct {
	HasChanges bool         `json:"has_changes"`
	Changes    []DiffChange `json:"changes,omitempty"`
}

type ApplyOptions struct {
	DryRun             bool                 `json:"dry_run"`
	Strict             bool                 `json:"strict"`
	PrunePorts         bool                 `json:"prune_ports"`
	PruneDomains       bool                 `json:"prune_domains"`
	PruneHopping       bool                 `json:"prune_hopping"`
	ReconcileWorkloads bool                 `json:"reconcile_workloads"`
	Reload             bool                 `json:"reload"`
	Note               string               `json:"note,omitempty"`
	Orchestrator       *docker.Orchestrator `json:"-"`
}

type ApplyReport struct {
	Applied         bool             `json:"applied"`
	DryRun          bool             `json:"dry_run"`
	RolledBack      bool             `json:"rolled_back,omitempty"`
	SnapshotID      string           `json:"snapshot_id,omitempty"`
	Validation      ValidationReport `json:"validation"`
	Diff            DiffReport       `json:"diff"`
	RestartRequired bool             `json:"restart_required"`
	Warnings        []string         `json:"warnings,omitempty"`
}

func Parse(raw []byte) (Document, error) {
	var doc Document
	if err := json.Unmarshal(raw, &doc); err != nil {
		return Document{}, fmt.Errorf("parse spec json: %w", err)
	}
	if len(doc.Workloads) == 0 && len(doc.Instances) > 0 {
		doc.Workloads = doc.Instances
		doc.Instances = nil
	}
	return doc, nil
}

func LoadFile(path string) (Document, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Document{}, err
	}
	return Parse(raw)
}

func Export(cfg *config.Config, st *store.Store) Document {
	doc := Document{
		SchemaVersion: SchemaVersion,
	}
	if cfg != nil {
		snap := cfg.Snapshot()
		doc.Cluster = &ClusterSpec{
			Role:           snap.NodeRole,
			NodeID:         snap.NodeID,
			Region:         snap.NodeRegion,
			Labels:         cloneStrMap(snap.NodeLabels),
			MasterEndpoint: snap.MasterEndpoint,
		}
		doc.Panel = &PanelSpec{
			Mode:         snap.PanelMode,
			ListenAddr:   snap.ListenAddr,
			TLSTier:      snap.PanelTLSTier,
			TLSDomain:    snap.PanelTLSDomain,
			PanelPath:    snap.EffectivePanelPath(),
			SubPath:      snap.EffectiveSubPath(),
			SubBaseURL:   snap.SubBaseURL,
			AllowedHosts: append([]string(nil), snap.AllowedHosts...),
			DecoyMode:    snap.DecoyMode,
			Edition:        snap.Edition,
			ProxyEdition:   cfg.GetProxyEdition(),
			RuntimeEdition: cfg.GetRuntimeEdition(),
			Language:       snap.Language,
			UILanguage:   snap.UILanguage,
			CLILanguage:  snap.CLILanguage,
		}
	}
	if st != nil {
		gw := st.GetPortGateway()
		if gw.Mode != "" || gw.GlobalStreamSnippet != "" || gw.GlobalHTTPSnippet != "" || gw.RawConfig != "" {
			doc.Gateway = &GatewaySpec{
				Mode:                gw.Mode,
				GlobalStreamSnippet: gw.GlobalStreamSnippet,
				GlobalHTTPSnippet:   gw.GlobalHTTPSnippet,
				RawConfig:           gw.RawConfig,
			}
		}
		certs := st.ListCertificates()
		if len(certs) > 0 {
			tlsSpec := &TLSSpec{AutoRenewDays: 30}
			for _, c := range certs {
				var alts []string
				for _, s := range c.SANs {
					if !strings.EqualFold(s, c.Domain) {
						alts = append(alts, s)
					}
				}
				tlsSpec.Bindings = append(tlsSpec.Bindings, TLSBindingSpec{
					Domain:     c.Domain,
					AltDomains: alts,
					Provider:   c.Provider,
					AutoRenew:  c.AutoRenew,
				})
			}
			doc.TLS = tlsSpec
		}
		pols := st.ListPortPolicies()
		sort.Slice(pols, func(i, j int) bool {
			if pols[i].Port != pols[j].Port {
				return pols[i].Port < pols[j].Port
			}
			return pols[i].Protocol < pols[j].Protocol
		})
		for _, p := range pols {
			np := model.NormalizePortPolicy(p)
			doc.Ports = append(doc.Ports, PortSpec{
				Port:            np.Port,
				Protocol:        np.Protocol,
				Mode:            np.Mode,
				BypassInstance:  np.BypassInstance,
				DefaultAction:   np.DefaultAction,
				DefaultTarget:   np.DefaultTarget,
				ProbeMonitoring: np.ProbeMonitoring,
				CustomSnippet:   np.CustomSnippet,
				Rules:           append([]model.PortRule(nil), np.Rules...),
			})
		}
		routes := st.ListMidNginxRoutes()
		sort.Slice(routes, func(i, j int) bool {
			if routes[i].Domain != routes[j].Domain {
				return routes[i].Domain < routes[j].Domain
			}
			return routes[i].HTTPPath < routes[j].HTTPPath
		})
		for _, r := range routes {
			doc.Domains = append(doc.Domains, DomainRouteSpec{
				ID:         r.ID,
				Domain:     r.Domain,
				CertDomain: r.CertDomain,
				HTTPPath:   r.HTTPPath,
				TargetType: r.TargetType,
				Target:     r.Target,
				EnableWS:   r.EnableWS,
				Enabled:    r.Enabled,
			})
		}
		for _, h := range st.ListPortHopping() {
			doc.PortHopping = append(doc.PortHopping, HopSpec{
				ID:         h.ID,
				Name:       h.Name,
				Protocol:   h.Protocol,
				StartPort:  h.StartPort,
				EndPort:    h.EndPort,
				TargetPort: h.TargetPort,
				Interface:  h.Interface,
				InstanceID: h.InstanceID,
				Enabled:    h.Enabled,
			})
		}
		for _, inst := range st.ListInstances() {
			doc.Workloads = append(doc.Workloads, WorkloadSpec{
				ID:             inst.ID,
				ModuleID:       inst.ModuleID,
				Image:          inst.Image,
				Tag:            inst.PinnedTag,
				Enabled:        inst.Enabled,
				TLSCertDomain:  inst.TLSCertDomain,
				FallbackTarget: inst.FallbackTarget,
				LoopbackPort:   inst.LoopbackPort,
				InternalPort:   inst.InternalPort,
				Ports:          append([]model.PortMapping(nil), inst.Ports...),
			})
		}
		doc.Proxies = ExportProxies(st)
		for _, id := range st.ListIdentities("") {
			doc.Identities = append(doc.Identities, IdentityPolicySpec{
				InstanceID:   id.InstanceID,
				Name:         id.Name,
				QuotaGB:      id.QuotaGB,
				ResetDay:     id.ResetDay,
				ExceedAction: id.ExceedAction,
				Enabled:      id.Enabled,
			})
		}
	}
	return doc
}

func Validate(doc Document) ValidationReport {
	return ValidateWithOptions(doc, ValidateOptions{})
}

func ValidateWithOptions(doc Document, opts ValidateOptions) ValidationReport {
	rep := ValidationReport{
		SchemaVersion: doc.SchemaVersion,
		Strict:        opts.Strict,
	}
	sv := strings.TrimSpace(doc.SchemaVersion)
	switch sv {
	case SchemaVersion:
	case "core/v1alpha1", "umbramux-core/v1alpha1":
		rep.Warnings = append(rep.Warnings, fmt.Sprintf("deprecated schema_version %q; migrate to %q", sv, SchemaVersion))
	default:
		rep.Errors = append(rep.Errors, fmt.Sprintf("unsupported schema_version %q (expected %q)", doc.SchemaVersion, SchemaVersion))
	}

	if doc.Cluster != nil {
		cl := doc.Cluster
		if cl.Role != "" {
			if _, ok := config.NormalizeNodeRole(cl.Role); !ok {
				rep.Errors = append(rep.Errors, fmt.Sprintf("cluster.role invalid: %q (use standalone, master, or agent)", cl.Role))
			}
		}
		if cl.MasterEndpoint != "" {
			u, err := url.Parse(cl.MasterEndpoint)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				rep.Errors = append(rep.Errors, fmt.Sprintf("cluster.master_endpoint invalid URL: %q", cl.MasterEndpoint))
			}
		}
		if strings.EqualFold(cl.Role, config.RoleAgent) && strings.TrimSpace(cl.MasterEndpoint) == "" {
			rep.Warnings = append(rep.Warnings, "cluster.role is agent without cluster.master_endpoint")
		}
	}

	if doc.Panel != nil {
		p := doc.Panel
		if p.Mode != "" {
			switch p.Mode {
			case config.PanelModeRandomHighPort, config.PanelModePort443Sync, config.PanelModeLocalhostOnly, config.PanelModeHeadlessCLI:
			default:
				rep.Errors = append(rep.Errors, fmt.Sprintf("panel.mode invalid: %q", p.Mode))
			}
		}
		if p.TLSTier != "" {
			switch p.TLSTier {
			case config.TLSTierSelfSigned, config.TLSTierIPCert, config.TLSTierDomainACME, config.TLSTierNone:
			default:
				rep.Errors = append(rep.Errors, fmt.Sprintf("panel.tls_tier invalid: %q", p.TLSTier))
			}
		}
		if p.TLSDomain != "" && !netutil.IsValidCertDomain(p.TLSDomain) {
			rep.Errors = append(rep.Errors, fmt.Sprintf("panel.tls_domain invalid: %q (use exact domain, IP, or single-label *.domain)", p.TLSDomain))
		}
		cleanPanel, cleanSub := "", ""
		if p.PanelPath != "" {
			cleanPanel = config.SanitizePathPrefix(p.PanelPath)
			if cleanPanel == "" {
				rep.Errors = append(rep.Errors, fmt.Sprintf("panel.panel_path invalid or reserved: %q", p.PanelPath))
			}
		}
		if p.SubPath != "" {
			cleanSub = config.SanitizePathPrefix(p.SubPath)
			if cleanSub == "" {
				rep.Errors = append(rep.Errors, fmt.Sprintf("panel.sub_path invalid or reserved: %q", p.SubPath))
			}
		}
		if cleanPanel != "" && cleanSub != "" && cleanPanel == cleanSub {
			rep.Errors = append(rep.Errors, "panel.panel_path and panel.sub_path must be distinct")
		}
		if p.DecoyMode != "" && !config.IsValidDecoyMode(p.DecoyMode) {
			rep.Errors = append(rep.Errors, fmt.Sprintf("panel.decoy_mode invalid: %q", p.DecoyMode))
		}
		if p.Edition != "" && p.Edition != config.EditionStandard && p.Edition != config.EditionFull {
			rep.Errors = append(rep.Errors, fmt.Sprintf("panel.edition invalid: %q", p.Edition))
		}
		if p.ProxyEdition != "" && p.ProxyEdition != config.EditionStandard && p.ProxyEdition != config.EditionFull {
			rep.Errors = append(rep.Errors, fmt.Sprintf("panel.proxy_edition invalid: %q", p.ProxyEdition))
		}
		if p.RuntimeEdition != "" && p.RuntimeEdition != config.EditionStandard && p.RuntimeEdition != config.EditionFull {
			rep.Errors = append(rep.Errors, fmt.Sprintf("panel.runtime_edition invalid: %q", p.RuntimeEdition))
		}
		for _, lf := range []struct {
			field string
			val   string
		}{
			{"panel.language", p.Language},
			{"panel.ui_language", p.UILanguage},
			{"panel.cli_language", p.CLILanguage},
		} {
			v := strings.TrimSpace(lf.val)
			if v == "" {
				continue
			}
			if strings.HasPrefix(strings.ToLower(v), "custom:") {
				if _, ok := contract.ParseCustomLocaleCode(v); !ok {
					rep.Errors = append(rep.Errors, fmt.Sprintf("%s has invalid custom locale identifier %q", lf.field, v))
				}
			}
		}
	}

	if doc.Gateway != nil && doc.Gateway.Mode != "" {
		switch doc.Gateway.Mode {
		case "managed", "hybrid", "raw_override":
		default:
			rep.Errors = append(rep.Errors, fmt.Sprintf("gateway.mode invalid: %q", doc.Gateway.Mode))
		}
		if doc.Gateway.Mode == "raw_override" && strings.TrimSpace(doc.Gateway.RawConfig) == "" {
			rep.Errors = append(rep.Errors, "gateway.raw_config required when gateway.mode=raw_override")
		}
	}

	if doc.TLS != nil {
		if doc.TLS.AutoRenewDays < 0 || doc.TLS.AutoRenewDays > 90 {
			rep.Errors = append(rep.Errors, fmt.Sprintf("tls.auto_renew_days out of range [0,90]: %d", doc.TLS.AutoRenewDays))
		}
		for i, b := range doc.TLS.Bindings {
			if !netutil.IsValidCertDomain(b.Domain) {
				rep.Errors = append(rep.Errors, fmt.Sprintf("tls.bindings[%d]: invalid cert domain %q", i, b.Domain))
			}
			for _, alt := range b.AltDomains {
				if !netutil.IsValidCertDomain(alt) {
					rep.Errors = append(rep.Errors, fmt.Sprintf("tls.bindings[%d]: invalid alt_domain %q", i, alt))
				}
			}
		}
	}

	seenPorts := map[string]bool{}
	port443Rules := map[string]string{}
	for i, ps := range doc.Ports {
		proto := strings.ToLower(strings.TrimSpace(ps.Protocol))
		if ps.Port < 1 || ps.Port > 65535 {
			rep.Errors = append(rep.Errors, fmt.Sprintf("ports[%d]: port %d out of range", i, ps.Port))
			continue
		}
		if proto != "tcp" && proto != "udp" {
			rep.Errors = append(rep.Errors, fmt.Sprintf("ports[%d]: protocol must be tcp or udp", i))
			continue
		}
		key := fmt.Sprintf("%d/%s", ps.Port, proto)
		if seenPorts[key] {
			rep.Errors = append(rep.Errors, fmt.Sprintf("ports[%d]: duplicate policy %s", i, key))
			continue
		}
		seenPorts[key] = true

		normMode, _, err := model.NormalizePortMode(ps.Mode)
		if err != nil {
			rep.Errors = append(rep.Errors, fmt.Sprintf("ports[%d] (%s): %v", i, key, err))
			continue
		}
		if ps.Mode != "" && ps.Mode != normMode {
			rep.Warnings = append(rep.Warnings, fmt.Sprintf("ports[%d] (%s): legacy mode %q will normalize to %q", i, key, ps.Mode, normMode))
		}
		defAct := strings.ToLower(strings.TrimSpace(ps.DefaultAction))
		if defAct != "" {
			switch defAct {
			case "drop", "default_backend", "mid_nginx", "camouflage_static", "external_site", "internal_http", "instance", "panel_backend", "unix_socket":
			default:
				rep.Errors = append(rep.Errors, fmt.Sprintf("ports[%d] (%s): invalid default_action %q", i, key, defAct))
			}
		}
		switch defAct {
		case "default_backend", "instance", "external_site", "internal_http", "unix_socket":
			if !model.IsDirectPortMode(normMode) && strings.TrimSpace(ps.DefaultTarget) == "" {
				rep.Errors = append(rep.Errors, fmt.Sprintf("ports[%d] (%s): default_target required for %s", i, key, defAct))
			}
		}

		var lockedDomains []string
		for ri, r := range ps.Rules {
			if err := portmgr.ValidateRule(r); err != nil {
				rep.Errors = append(rep.Errors, fmt.Sprintf("ports[%d].rules[%d]: %v", i, ri, err))
				continue
			}
			if !r.Enabled {
				continue
			}
			dom := netutil.NormalizeDomain(r.SNI)
			if dom == "" {
				dom = netutil.NormalizeDomain(r.HTTPHost)
			}
			if dom != "" {
				if !netutil.IsValidDomainPattern(dom) {
					rep.Errors = append(rep.Errors, fmt.Sprintf("ports[%d].rules[%d]: invalid domain %q", i, ri, dom))
					continue
				}
				for _, prev := range lockedDomains {
					if specDomainsOverlap(prev, dom) {
						rep.Errors = append(rep.Errors, fmt.Sprintf("ports[%d] (%s): domain lock conflict between %q and %q", i, key, prev, dom))
					}
				}
				lockedDomains = append(lockedDomains, dom)
				if ps.Port == 443 && proto == "tcp" {
					port443Rules[dom] = strings.ToLower(strings.TrimSpace(r.TargetType))
				}
			}
		}
	}

	seenDomainPath := map[string]bool{}
	for i, dr := range doc.Domains {
		dom := netutil.NormalizeDomain(dr.Domain)
		if !netutil.IsValidCertDomain(dom) {
			rep.Errors = append(rep.Errors, fmt.Sprintf("domains[%d]: invalid domain %q (Nginx server_name accepts exact domain or single-label *.domain)", i, dr.Domain))
			continue
		}
		if dr.CertDomain != "" && !netutil.IsValidCertDomain(dr.CertDomain) {
			rep.Errors = append(rep.Errors, fmt.Sprintf("domains[%d]: invalid cert_domain %q", i, dr.CertDomain))
		}
		switch strings.ToLower(strings.TrimSpace(dr.TargetType)) {
		case "instance", "internal_http", "external_site", "webroot", "panel_backend":
		default:
			rep.Errors = append(rep.Errors, fmt.Sprintf("domains[%d]: invalid target_type %q", i, dr.TargetType))
		}
		if dr.TargetType == "webroot" && (strings.Contains(dr.Target, "..") || strings.Contains(dr.Target, "\\")) {
			rep.Errors = append(rep.Errors, fmt.Sprintf("domains[%d]: invalid webroot path %q", i, dr.Target))
		}
		hp := strings.TrimSpace(dr.HTTPPath)
		if hp == "" {
			hp = "/"
		}
		dpKey := dom + "|" + hp
		if seenDomainPath[dpKey] {
			rep.Errors = append(rep.Errors, fmt.Sprintf("domains[%d]: duplicate domain+path %s %s", i, dom, hp))
		}
		seenDomainPath[dpKey] = true

		if dr.Enabled {
			for lockedDom, tt := range port443Rules {
				if specDomainsOverlap(lockedDom, dom) && tt != "mid_nginx" && tt != "https_proxy" {
					rep.Errors = append(rep.Errors, fmt.Sprintf("domains[%d] (%s): conflicts with 443/tcp rule %q (%s)", i, dom, lockedDom, tt))
				}
			}
		}
	}

	type hopSpan struct {
		proto string
		iface string
		start int
		end   int
	}
	var seenHops []hopSpan
	for i, h := range doc.PortHopping {
		proto := strings.ToLower(strings.TrimSpace(h.Protocol))
		if proto == "" {
			proto = "udp"
		}
		if proto != "udp" && proto != "tcp" {
			rep.Errors = append(rep.Errors, fmt.Sprintf("port_hopping[%d]: invalid protocol %q", i, h.Protocol))
		}
		if h.StartPort < 1 || h.EndPort > 65535 || h.StartPort >= h.EndPort {
			rep.Errors = append(rep.Errors, fmt.Sprintf("port_hopping[%d]: invalid range %d-%d (start_port must be < end_port)", i, h.StartPort, h.EndPort))
		}
		if h.TargetPort < 1 || h.TargetPort > 65535 {
			rep.Errors = append(rep.Errors, fmt.Sprintf("port_hopping[%d]: invalid target_port %d", i, h.TargetPort))
		}
		if h.TargetPort >= h.StartPort && h.TargetPort <= h.EndPort {
			rep.Errors = append(rep.Errors, fmt.Sprintf("port_hopping[%d]: target_port %d cannot be inside hopping range %d-%d", i, h.TargetPort, h.StartPort, h.EndPort))
		}
		if proto == "tcp" && h.StartPort <= 22 && h.EndPort >= 22 {
			rep.Errors = append(rep.Errors, fmt.Sprintf("port_hopping[%d]: TCP range cannot include SSH port 22", i))
		}
		if iface := strings.TrimSpace(h.Interface); iface != "" && !isSafeSpecIface(iface) {
			rep.Errors = append(rep.Errors, fmt.Sprintf("port_hopping[%d]: invalid interface name %q", i, iface))
		}
		span := hopSpan{proto: proto, iface: strings.TrimSpace(h.Interface), start: h.StartPort, end: h.EndPort}
		for _, prev := range seenHops {
			if prev.proto == span.proto && (prev.iface == "" || span.iface == "" || prev.iface == span.iface) &&
				prev.start <= span.end && span.start <= prev.end {
				rep.Errors = append(rep.Errors, fmt.Sprintf("port_hopping[%d]: range %d-%d overlaps with earlier range %d-%d (%s)", i, span.start, span.end, prev.start, prev.end, proto))
			}
		}
		seenHops = append(seenHops, span)
	}

	workloads := effectiveWorkloads(doc)
	seenWL := map[string]bool{}
	for i, w := range workloads {
		if strings.TrimSpace(w.ID) == "" {
			rep.Errors = append(rep.Errors, fmt.Sprintf("workloads[%d]: id is required", i))
			continue
		}
		if seenWL[w.ID] {
			rep.Errors = append(rep.Errors, fmt.Sprintf("workloads[%d]: duplicate id %q", i, w.ID))
		}
		seenWL[w.ID] = true
		if strings.TrimSpace(w.ModuleID) == "" && strings.TrimSpace(w.Image) == "" {
			rep.Errors = append(rep.Errors, fmt.Sprintf("workloads[%d] (%s): module_id or image is required", i, w.ID))
		}
		if w.TLSCertDomain != "" && !netutil.IsValidCertDomain(w.TLSCertDomain) {
			rep.Errors = append(rep.Errors, fmt.Sprintf("workloads[%d] (%s): invalid tls_cert_domain %q", i, w.ID, w.TLSCertDomain))
		}
	}

	for i, idp := range doc.Identities {
		if strings.TrimSpace(idp.InstanceID) == "" || strings.TrimSpace(idp.Name) == "" {
			rep.Errors = append(rep.Errors, fmt.Sprintf("identities[%d]: instance_id and name are required", i))
		}
		if idp.QuotaGB < 0 {
			rep.Errors = append(rep.Errors, fmt.Sprintf("identities[%d]: quota_gb must be >= 0", i))
		}
		if idp.ResetDay < 0 || idp.ResetDay > 28 {
			rep.Errors = append(rep.Errors, fmt.Sprintf("identities[%d]: reset_day must be 0..28", i))
		}
		if idp.ExceedAction != "" && idp.ExceedAction != "disable" && idp.ExceedAction != "alert" {
			rep.Errors = append(rep.Errors, fmt.Sprintf("identities[%d]: invalid exceed_action %q", i, idp.ExceedAction))
		}
	}

	ValidateProxies(doc, &rep)

	if opts.Strict && len(rep.Warnings) > 0 {
		for _, w := range rep.Warnings {
			rep.Errors = append(rep.Errors, "strict: "+w)
		}
	}
	rep.Valid = len(rep.Errors) == 0
	return rep
}

func Diff(current, desired Document, prunePorts, pruneDomains bool) DiffReport {
	var changes []DiffChange
	add := func(section, key, action, detail string) {
		changes = append(changes, DiffChange{Section: section, Key: key, Action: action, Detail: detail})
	}

	if desired.Cluster != nil && current.Cluster != nil {
		cc, dc := current.Cluster, desired.Cluster
		if dc.Role != "" && dc.Role != cc.Role {
			add("cluster", "role", "update", fmt.Sprintf("%s -> %s", cc.Role, dc.Role))
		}
		if dc.NodeID != "" && dc.NodeID != cc.NodeID {
			add("cluster", "node_id", "update", fmt.Sprintf("%s -> %s", cc.NodeID, dc.NodeID))
		}
		if dc.Region != "" && dc.Region != cc.Region {
			add("cluster", "region", "update", fmt.Sprintf("%s -> %s", cc.Region, dc.Region))
		}
		if dc.MasterEndpoint != "" && dc.MasterEndpoint != cc.MasterEndpoint {
			add("cluster", "master_endpoint", "update", fmt.Sprintf("%s -> %s", cc.MasterEndpoint, dc.MasterEndpoint))
		}
		if dc.Labels != nil && !reflect.DeepEqual(dc.Labels, cc.Labels) {
			add("cluster", "labels", "update", "labels modified")
		}
	}

	if desired.Panel != nil && current.Panel != nil {
		cp, dp := current.Panel, desired.Panel
		if dp.Mode != "" && dp.Mode != cp.Mode {
			add("panel", "mode", "update", fmt.Sprintf("%s -> %s", cp.Mode, dp.Mode))
		}
		if dp.ListenAddr != "" && dp.ListenAddr != cp.ListenAddr {
			add("panel", "listen_addr", "update", fmt.Sprintf("%s -> %s", cp.ListenAddr, dp.ListenAddr))
		}
		if dp.TLSTier != "" && dp.TLSTier != cp.TLSTier {
			add("panel", "tls_tier", "update", fmt.Sprintf("%s -> %s", cp.TLSTier, dp.TLSTier))
		}
		if dp.TLSDomain != "" && netutil.NormalizeDomain(dp.TLSDomain) != netutil.NormalizeDomain(cp.TLSDomain) {
			add("panel", "tls_domain", "update", fmt.Sprintf("%s -> %s", cp.TLSDomain, dp.TLSDomain))
		}
		if dp.PanelPath != "" && config.SanitizePathPrefix(dp.PanelPath) != cp.PanelPath {
			add("panel", "panel_path", "update", fmt.Sprintf("%s -> %s", cp.PanelPath, config.SanitizePathPrefix(dp.PanelPath)))
		}
		if dp.SubPath != "" && config.SanitizePathPrefix(dp.SubPath) != cp.SubPath {
			add("panel", "sub_path", "update", fmt.Sprintf("%s -> %s", cp.SubPath, config.SanitizePathPrefix(dp.SubPath)))
		}
		if dp.SubBaseURL != "" && strings.TrimRight(dp.SubBaseURL, "/") != strings.TrimRight(cp.SubBaseURL, "/") {
			add("panel", "sub_base_url", "update", fmt.Sprintf("%s -> %s", cp.SubBaseURL, dp.SubBaseURL))
		}
		if dp.DecoyMode != "" && dp.DecoyMode != cp.DecoyMode {
			add("panel", "decoy_mode", "update", fmt.Sprintf("%s -> %s", cp.DecoyMode, dp.DecoyMode))
		}
		if dp.Edition != "" && dp.Edition != cp.Edition {
			add("panel", "edition", "update", fmt.Sprintf("%s -> %s", cp.Edition, dp.Edition))
		}
		if dp.ProxyEdition != "" && dp.ProxyEdition != cp.ProxyEdition {
			add("panel", "proxy_edition", "update", fmt.Sprintf("%s -> %s", cp.ProxyEdition, dp.ProxyEdition))
		}
		if dp.RuntimeEdition != "" && dp.RuntimeEdition != cp.RuntimeEdition {
			add("panel", "runtime_edition", "update", fmt.Sprintf("%s -> %s", cp.RuntimeEdition, dp.RuntimeEdition))
		}
		if dp.Language != "" && dp.Language != cp.Language {
			add("panel", "language", "update", fmt.Sprintf("%s -> %s", cp.Language, dp.Language))
		}
		if dp.UILanguage != "" && dp.UILanguage != cp.UILanguage {
			add("panel", "ui_language", "update", fmt.Sprintf("%s -> %s", cp.UILanguage, dp.UILanguage))
		}
		if dp.CLILanguage != "" && dp.CLILanguage != cp.CLILanguage {
			add("panel", "cli_language", "update", fmt.Sprintf("%s -> %s", cp.CLILanguage, dp.CLILanguage))
		}
		if dp.AllowedHosts != nil && !reflect.DeepEqual(dp.AllowedHosts, cp.AllowedHosts) {
			add("panel", "allowed_hosts", "update", fmt.Sprintf("%v -> %v", cp.AllowedHosts, dp.AllowedHosts))
		}
	}

	if desired.Gateway != nil {
		curGW := GatewaySpec{}
		if current.Gateway != nil {
			curGW = *current.Gateway
		}
		if desired.Gateway.Mode != "" && desired.Gateway.Mode != curGW.Mode {
			add("gateway", "mode", "update", fmt.Sprintf("%s -> %s", curGW.Mode, desired.Gateway.Mode))
		}
		if desired.Gateway.GlobalStreamSnippet != curGW.GlobalStreamSnippet ||
			desired.Gateway.GlobalHTTPSnippet != curGW.GlobalHTTPSnippet ||
			desired.Gateway.RawConfig != curGW.RawConfig {
			add("gateway", "config", "update", "gateway snippets or raw_config modified")
		}
	}

	curPorts := map[string]PortSpec{}
	for _, p := range current.Ports {
		curPorts[fmt.Sprintf("%d/%s", p.Port, strings.ToLower(p.Protocol))] = p
	}
	desPorts := map[string]PortSpec{}
	for _, p := range desired.Ports {
		k := fmt.Sprintf("%d/%s", p.Port, strings.ToLower(p.Protocol))
		desPorts[k] = p
		cur, exists := curPorts[k]
		if !exists {
			add("ports", k, "add", fmt.Sprintf("mode=%s rules=%d", p.Mode, len(p.Rules)))
		} else {
			normDesired, _, _ := model.NormalizePortMode(p.Mode)
			wantDefAct := p.DefaultAction
			if wantDefAct == "" {
				wantDefAct = cur.DefaultAction
			}
			rulesChanged := !equalSpecPortRules(cur.Rules, p.Rules)
			if cur.Mode != normDesired || cur.DefaultAction != wantDefAct || cur.DefaultTarget != p.DefaultTarget ||
				cur.BypassInstance != p.BypassInstance || cur.ProbeMonitoring != p.ProbeMonitoring ||
				strings.TrimSpace(cur.CustomSnippet) != strings.TrimSpace(p.CustomSnippet) || rulesChanged {
				add("ports", k, "update", fmt.Sprintf("mode %s->%s fallback=%s rules=%d->%d", cur.Mode, normDesired, wantDefAct, len(cur.Rules), len(p.Rules)))
			}
		}
	}
	if prunePorts {
		for k := range curPorts {
			if _, ok := desPorts[k]; !ok {
				add("ports", k, "remove", "pruned port policy")
			}
		}
	}

	curDoms := map[string]DomainRouteSpec{}
	for _, d := range current.Domains {
		hp := d.HTTPPath
		if hp == "" {
			hp = "/"
		}
		curDoms[netutil.NormalizeDomain(d.Domain)+"|"+hp] = d
	}
	desDoms := map[string]DomainRouteSpec{}
	for _, d := range desired.Domains {
		hp := d.HTTPPath
		if hp == "" {
			hp = "/"
		}
		k := netutil.NormalizeDomain(d.Domain) + "|" + hp
		desDoms[k] = d
		cur, exists := curDoms[k]
		if !exists {
			add("domains", k, "add", fmt.Sprintf("%s -> %s", d.TargetType, d.Target))
		} else {
			wantCert := netutil.NormalizeDomain(d.CertDomain)
			if wantCert == "" {
				wantCert = netutil.NormalizeDomain(d.Domain)
			}
			curCert := netutil.NormalizeDomain(cur.CertDomain)
			if curCert == "" {
				curCert = netutil.NormalizeDomain(cur.Domain)
			}
			if cur.TargetType != d.TargetType || cur.Target != d.Target || curCert != wantCert || cur.Enabled != d.Enabled || cur.EnableWS != d.EnableWS {
				add("domains", k, "update", fmt.Sprintf("%s:%s -> %s:%s", cur.TargetType, cur.Target, d.TargetType, d.Target))
			}
		}
	}
	if pruneDomains {
		for k := range curDoms {
			if _, ok := desDoms[k]; !ok {
				add("domains", k, "remove", "pruned domain route")
			}
		}
	}

	curWL := map[string]WorkloadSpec{}
	for _, w := range effectiveWorkloads(current) {
		curWL[w.ID] = w
	}
	for _, w := range effectiveWorkloads(desired) {
		cur, exists := curWL[w.ID]
		if !exists {
			add("workloads", w.ID, "add", fmt.Sprintf("module=%s image=%s", w.ModuleID, w.Image))
		} else {
			tagChanged := w.Tag != "" && cur.Tag != w.Tag
			certChanged := w.TLSCertDomain != "" && cur.TLSCertDomain != w.TLSCertDomain
			fbChanged := w.FallbackTarget != "" && cur.FallbackTarget != w.FallbackTarget
			intPortChanged := w.InternalPort > 0 && cur.InternalPort != w.InternalPort
			if tagChanged || cur.Enabled != w.Enabled || certChanged || fbChanged || intPortChanged {
				add("workloads", w.ID, "update", fmt.Sprintf("tag %s->%s enabled=%v", cur.Tag, w.Tag, w.Enabled))
			}
		}
	}

	curHops := map[string]HopSpec{}
	for _, h := range current.PortHopping {
		curHops[hopSpecKey(h)] = h
	}
	for _, h := range desired.PortHopping {
		k := hopSpecKey(h)
		cur, exists := curHops[k]
		if !exists {
			add("port_hopping", k, "add", fmt.Sprintf("-> %d", h.TargetPort))
		} else if cur.TargetPort != h.TargetPort || cur.Enabled != h.Enabled || (h.Name != "" && cur.Name != h.Name) {
			add("port_hopping", k, "update", fmt.Sprintf("target %d->%d enabled=%v", cur.TargetPort, h.TargetPort, h.Enabled))
		}
	}

	DiffProxies(current.Proxies, desired.Proxies, add)

	return DiffReport{
		HasChanges: len(changes) > 0,
		Changes:    changes,
	}
}

func Apply(ctx context.Context, cfg *config.Config, st *store.Store, pm *portmgr.Manager, doc Document, opts ApplyOptions) (ApplyReport, error) {
	val := ValidateWithOptions(doc, ValidateOptions{Strict: opts.Strict})
	cur := Export(cfg, st)
	diff := Diff(cur, doc, opts.PrunePorts, opts.PruneDomains)
	rep := ApplyReport{
		DryRun:     opts.DryRun,
		Validation: val,
		Diff:       diff,
		Warnings:   append([]string(nil), val.Warnings...),
	}
	if !val.Valid {
		return rep, fmt.Errorf("spec validation failed: %s", strings.Join(val.Errors, "; "))
	}
	if opts.DryRun {
		return rep, nil
	}

	var preSnap SnapshotRecord
	if cfg != nil && strings.TrimSpace(cfg.DataDir) != "" {
		note := strings.TrimSpace(opts.Note)
		if note == "" {
			note = "pre-apply automatic snapshot"
		}
		snap, sErr := SaveSnapshot(cfg, st, note)
		if sErr != nil {
			return rep, fmt.Errorf("create pre-apply snapshot: %w", sErr)
		}
		preSnap = snap
		rep.SnapshotID = snap.ID
	}

	var createdWorkloads []string
	rollbackOnErr := func(origErr error) (ApplyReport, error) {
		if opts.Orchestrator != nil {
			for _, id := range createdWorkloads {
				_ = opts.Orchestrator.Remove(ctx, id, true)
			}
		}
		if preSnap.ID != "" && cfg != nil {
			if rErr := restoreSnapshotFiles(cfg, st, preSnap); rErr == nil {
				rep.RolledBack = true
			}
		}
		return rep, origErr
	}

	var panelPathOrSubChanged bool
	var prevPanelMode, newPanelMode, newPanelDomain string
	if (doc.Panel != nil || doc.Cluster != nil) && cfg != nil {
		var prevAddr, prevTier string
		var newAddr, newTier string
		if err := cfg.Update(func(c *config.Config) error {
			prevPanelMode = c.PanelMode
			prevAddr = c.EffectiveListenAddr()
			prevTier = c.PanelTLSTier
			prevDom := c.PanelTLSDomain
			prevPanelPath := c.EffectivePanelPath()
			prevSubPath := c.EffectiveSubPath()
			if doc.Cluster != nil {
				if role, ok := config.NormalizeNodeRole(doc.Cluster.Role); ok && doc.Cluster.Role != "" {
					c.NodeRole = role
				}
				if strings.TrimSpace(doc.Cluster.NodeID) != "" {
					c.NodeID = strings.TrimSpace(doc.Cluster.NodeID)
				}
				if doc.Cluster.Region != "" {
					c.NodeRegion = strings.TrimSpace(doc.Cluster.Region)
				}
				if doc.Cluster.Labels != nil {
					c.NodeLabels = cloneStrMap(doc.Cluster.Labels)
				}
				if doc.Cluster.MasterEndpoint != "" {
					c.MasterEndpoint = strings.TrimRight(strings.TrimSpace(doc.Cluster.MasterEndpoint), "/")
				}
			}
			if doc.Panel != nil {
				p := doc.Panel
				if p.Mode != "" {
					c.PanelMode = p.Mode
				}
				if p.ListenAddr != "" {
					c.ListenAddr = p.ListenAddr
				}
				if p.TLSTier != "" {
					c.PanelTLSTier = p.TLSTier
				}
				if p.TLSDomain != "" {
					c.PanelTLSDomain = netutil.NormalizeDomain(p.TLSDomain)
				}
				if p.PanelPath != "" {
					c.PanelPath = config.SanitizePathPrefix(p.PanelPath)
				}
				if p.SubPath != "" {
					c.SubPath = config.SanitizePathPrefix(p.SubPath)
				}
				if c.EffectivePanelPath() == c.EffectiveSubPath() {
					return fmt.Errorf("panel.panel_path and panel.sub_path must be distinct (both resolved to %q)", c.EffectivePanelPath())
				}
				if p.Mode != "" {
					c.ReconcilePanelMode()
					if p.ListenAddr != "" {
						c.ListenAddr = p.ListenAddr
					}
					if p.TLSTier != "" {
						c.PanelTLSTier = p.TLSTier
					}
				}
				if p.SubBaseURL != "" {
					c.SubBaseURL = strings.TrimRight(p.SubBaseURL, "/")
				}
				if p.AllowedHosts != nil {
					c.AllowedHosts = append([]string(nil), p.AllowedHosts...)
				}
				if p.DecoyMode != "" {
					c.DecoyMode = p.DecoyMode
				}
				if p.Edition != "" && p.ProxyEdition == "" && p.RuntimeEdition == "" {
					c.Edition = p.Edition
					c.ProxyEdition = p.Edition
					c.RuntimeEdition = p.Edition
				} else {
					if p.ProxyEdition != "" {
						c.ProxyEdition = p.ProxyEdition
					}
					if p.RuntimeEdition != "" {
						c.RuntimeEdition = p.RuntimeEdition
					}
					if p.ProxyEdition != "" || p.RuntimeEdition != "" {
						c.SyncAggregateEdition()
					}
				}
				if p.Language != "" {
					c.Language = p.Language
				}
				if p.UILanguage != "" {
					c.UILanguage = p.UILanguage
				}
				if p.CLILanguage != "" {
					c.CLILanguage = p.CLILanguage
				}
				if c.PanelTLSDomain != prevDom || c.PanelTLSTier != prevTier {
					c.PanelTLSCert = ""
					c.PanelTLSKey = ""
				}
			}
			panelPathOrSubChanged = c.EffectivePanelPath() != prevPanelPath || c.EffectiveSubPath() != prevSubPath
			newPanelMode = c.PanelMode
			newPanelDomain = c.PanelTLSDomain
			newAddr = c.EffectiveListenAddr()
			newTier = c.PanelTLSTier
			return nil
		}); err != nil {
			return rollbackOnErr(err)
		}
		rep.RestartRequired = prevPanelMode != newPanelMode || prevAddr != newAddr || prevTier != newTier
	}

	if doc.Gateway != nil && pm != nil {
		if _, err := pm.SetGatewayConfig(model.PortGatewayConfig{
			Mode:                doc.Gateway.Mode,
			GlobalStreamSnippet: doc.Gateway.GlobalStreamSnippet,
			GlobalHTTPSnippet:   doc.Gateway.GlobalHTTPSnippet,
			RawConfig:           doc.Gateway.RawConfig,
		}); err != nil {
			return rollbackOnErr(err)
		}
	}

	if opts.ReconcileWorkloads && opts.Orchestrator != nil && st != nil {
		for _, w := range effectiveWorkloads(doc) {
			existing, ok := st.GetInstance(w.ID)
			if ok {
				tagChanged := false
				existing.Enabled = w.Enabled
				if w.Tag != "" && existing.PinnedTag != w.Tag {
					existing.PinnedTag = w.Tag
					tagChanged = true
				}
				if w.TLSCertDomain != "" {
					existing.TLSCertDomain = w.TLSCertDomain
				}
				if w.FallbackTarget != "" {
					existing.FallbackTarget = w.FallbackTarget
				}
				if err := st.UpsertInstance(existing); err != nil {
					return rollbackOnErr(err)
				}
				if tagChanged {
					modSpec := opts.Orchestrator.ResolveSpec(existing)
					_ = opts.Orchestrator.WriteInstanceCompose(existing, modSpec)
				}
				continue
			}
			if w.ModuleID != "" && w.ModuleID != "custom-image" && w.ModuleID != "custom-compose" {
				created, err := opts.Orchestrator.CreateInstance(docker.CreateInstanceRequest{
					Name:           w.ID,
					ModuleID:       w.ModuleID,
					PinnedTag:      w.Tag,
					InternalPort:   w.InternalPort,
					Ports:          w.Ports,
					Env:            w.Env,
					TLSCertDomain:  w.TLSCertDomain,
					FallbackTarget: w.FallbackTarget,
				})
				if err != nil {
					return rollbackOnErr(err)
				}
				createdWorkloads = append(createdWorkloads, created.ID)
			} else if w.Image != "" {
				imgRef := w.Image
				if w.Tag != "" && !strings.Contains(imgRef, ":") {
					imgRef += ":" + w.Tag
				}
				created, err := opts.Orchestrator.CreateCustomImage(docker.CustomImageRequest{
					Name:         w.ID,
					Image:        imgRef,
					InternalPort: w.InternalPort,
					PublishPorts: w.Ports,
					Env:          w.Env,
				})
				if err != nil {
					return rollbackOnErr(err)
				}
				createdWorkloads = append(createdWorkloads, created.ID)
			}
		}
	}

	if doc.TLS != nil && len(doc.TLS.Bindings) > 0 {
		rep.Warnings = append(rep.Warnings, "tls.bindings are validated declaratively; issue or upload certificates via Cert Center / ACME to activate PEM files")
	}
	if len(doc.Identities) > 0 {
		rep.Warnings = append(rep.Warnings, "identities are validated declaratively; manage runtime credentials and monthly quotas via Identities API/UI")
	}

	if pm != nil {
		desiredPortKeys := map[string]bool{}
		for _, ps := range doc.Ports {
			proto := strings.ToLower(strings.TrimSpace(ps.Protocol))
			desiredPortKeys[fmt.Sprintf("%d/%s", ps.Port, proto)] = true
			pol, err := pm.SetPortMode(ps.Port, proto, ps.Mode, ps.BypassInstance, ps.DefaultAction, ps.DefaultTarget, ps.ProbeMonitoring)
			if err != nil {
				return rollbackOnErr(err)
			}
			pol.CustomSnippet = ps.CustomSnippet
			pol.Rules = nil
			for idx, r := range ps.Rules {
				if err := portmgr.ValidateRule(r); err != nil {
					return rollbackOnErr(err)
				}
				if r.ID == "" {
					r.ID = fmt.Sprintf("pr-spec-%d-%d", ps.Port, idx+1)
				}
				if r.Name == "" {
					r.Name = r.ID
				}
				if r.Priority <= 0 {
					r.Priority = (idx + 1) * 10
				}
				pol.Rules = append(pol.Rules, r)
			}
			if err := st.UpsertPortPolicy(pol); err != nil {
				return rollbackOnErr(err)
			}
		}
		if opts.PrunePorts {
			for _, existing := range st.ListPortPolicies() {
				k := fmt.Sprintf("%d/%s", existing.Port, existing.Protocol)
				if !desiredPortKeys[k] {
					_ = st.DeletePortPolicy(existing.Port, existing.Protocol)
				}
			}
		}

		if doc.Panel != nil && !desiredPortKeys["443/tcp"] {
			if newPanelMode == config.PanelModePort443Sync && newPanelDomain != "" {
				_, _ = pm.EnsureManagedPortRule(ctx, 443, "tcp", model.PortRule{
					ID:         "pr-panel-443",
					Name:       "umbramux-panel-443",
					Enabled:    true,
					SNI:        newPanelDomain,
					CertDomain: newPanelDomain,
					TargetType: "panel_backend",
					Target:     "panel",
				}, false)
			} else if prevPanelMode == config.PanelModePort443Sync && newPanelMode != config.PanelModePort443Sync {
				_, _ = pm.DeleteRule(443, "tcp", "pr-panel-443")
			}
		}

		desiredDomKeys := map[string]bool{}
		for _, dr := range doc.Domains {
			hp := strings.TrimSpace(dr.HTTPPath)
			if hp == "" {
				hp = "/"
			}
			desiredDomKeys[netutil.NormalizeDomain(dr.Domain)+"|"+hp] = true
		}
		if opts.PruneDomains {
			for _, existing := range st.ListMidNginxRoutes() {
				hp := strings.TrimSpace(existing.HTTPPath)
				if hp == "" {
					hp = "/"
				}
				k := netutil.NormalizeDomain(existing.Domain) + "|" + hp
				if !desiredDomKeys[k] {
					_ = pm.DeleteMidNginxRoute(ctx, existing.ID, false)
				}
			}
		}
		existingDomByKey := map[string]string{}
		for _, existing := range st.ListMidNginxRoutes() {
			hp := strings.TrimSpace(existing.HTTPPath)
			if hp == "" {
				hp = "/"
			}
			existingDomByKey[netutil.NormalizeDomain(existing.Domain)+"|"+hp] = existing.ID
		}

		bindOuter443 := !desiredPortKeys["443/tcp"]
		for _, dr := range doc.Domains {
			hp := strings.TrimSpace(dr.HTTPPath)
			if hp == "" {
				hp = "/"
			}
			k := netutil.NormalizeDomain(dr.Domain) + "|" + hp
			routeID := dr.ID
			if routeID == "" {
				routeID = existingDomByKey[k]
			}
			if _, err := pm.AddMidNginxRoute(ctx, model.MidNginxRoute{
				ID:         routeID,
				Domain:     netutil.NormalizeDomain(dr.Domain),
				CertDomain: netutil.NormalizeDomain(dr.CertDomain),
				HTTPPath:   hp,
				TargetType: dr.TargetType,
				Target:     dr.Target,
				EnableWS:   dr.EnableWS,
				Enabled:    dr.Enabled,
			}, bindOuter443, false); err != nil {
				return rollbackOnErr(err)
			}
		}

		desiredHopKeys := map[string]bool{}
		for _, h := range doc.PortHopping {
			desiredHopKeys[hopSpecKey(h)] = true
		}
		if opts.PruneHopping {
			for _, existing := range st.ListPortHopping() {
				k := hopSpecKey(HopSpec{
					Protocol:   existing.Protocol,
					StartPort:  existing.StartPort,
					EndPort:    existing.EndPort,
					Interface:  existing.Interface,
					TargetPort: existing.TargetPort,
				})
				if !desiredHopKeys[k] {
					_ = pm.DeletePortHopping(ctx, existing.ID, false)
				}
			}
		}
		existingHopByKey := map[string]string{}
		for _, existing := range st.ListPortHopping() {
			k := hopSpecKey(HopSpec{
				Protocol:   existing.Protocol,
				StartPort:  existing.StartPort,
				EndPort:    existing.EndPort,
				Interface:  existing.Interface,
				TargetPort: existing.TargetPort,
			})
			existingHopByKey[k] = existing.ID
		}
		for _, h := range doc.PortHopping {
			hopID := h.ID
			if hopID == "" {
				hopID = existingHopByKey[hopSpecKey(h)]
			}
			if _, err := pm.AddPortHopping(model.PortHoppingRule{
				ID:         hopID,
				Name:       h.Name,
				Enabled:    h.Enabled,
				Protocol:   h.Protocol,
				StartPort:  h.StartPort,
				EndPort:    h.EndPort,
				TargetPort: h.TargetPort,
				Interface:  h.Interface,
				InstanceID: h.InstanceID,
			}); err != nil {
				return rollbackOnErr(err)
			}
		}

		if opts.Reload {
			_ = pm.SyncOuterRouter(ctx)
			if _, hasMid := st.GetInstance(portmgr.MidNginxInstanceID); hasMid || len(doc.Domains) > 0 {
				if _, err := pm.ApplyMidNginx(ctx, true); err != nil {
					rep.Warnings = append(rep.Warnings, "mid-nginx apply: "+err.Error())
				}
			}
			if len(doc.PortHopping) > 0 || opts.PruneHopping {
				if _, err := pm.ApplyPortHopping(ctx); err != nil {
					rep.Warnings = append(rep.Warnings, "port-hopping apply: "+err.Error())
				}
			}
		} else if panelPathOrSubChanged && st != nil {
			if _, hasMid := st.GetInstance(portmgr.MidNginxInstanceID); hasMid {
				_, _ = pm.ApplyMidNginx(ctx, false)
			}
		}
	}

	rep.Applied = true
	return rep, nil
}

func hopSpecKey(h HopSpec) string {
	proto := strings.ToLower(strings.TrimSpace(h.Protocol))
	if proto == "" {
		proto = "udp"
	}
	return fmt.Sprintf("%s:%d-%d@%s", proto, h.StartPort, h.EndPort, strings.TrimSpace(h.Interface))
}

func equalSpecPortRules(a, b []model.PortRule) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		ra, rb := a[i], b[i]
		if ra.Enabled != rb.Enabled || ra.Priority != rb.Priority ||
			!strings.EqualFold(strings.TrimSpace(ra.SNI), strings.TrimSpace(rb.SNI)) ||
			!strings.EqualFold(strings.TrimSpace(ra.HTTPHost), strings.TrimSpace(rb.HTTPHost)) ||
			strings.TrimSpace(ra.HTTPPath) != strings.TrimSpace(rb.HTTPPath) ||
			!strings.EqualFold(strings.TrimSpace(ra.ALPN), strings.TrimSpace(rb.ALPN)) ||
			!strings.EqualFold(strings.TrimSpace(ra.CertDomain), strings.TrimSpace(rb.CertDomain)) ||
			!strings.EqualFold(strings.TrimSpace(ra.TargetType), strings.TrimSpace(rb.TargetType)) ||
			strings.TrimSpace(ra.Target) != strings.TrimSpace(rb.Target) ||
			!reflect.DeepEqual(ra.SourceCIDRs, rb.SourceCIDRs) ||
			!reflect.DeepEqual(ra.DenyCIDRs, rb.DenyCIDRs) {
			return false
		}
	}
	return true
}

func isSafeSpecIface(s string) bool {
	if len(s) == 0 || len(s) > 15 {
		return false
	}
	for _, r := range s {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.') {
			return false
		}
	}
	return true
}

func effectiveWorkloads(doc Document) []WorkloadSpec {
	if len(doc.Workloads) > 0 {
		return doc.Workloads
	}
	return doc.Instances
}

func cloneStrMap(in map[string]string) map[string]string {
	if in == nil {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func specDomainsOverlap(a, b string) bool {
	a = netutil.NormalizeDomain(a)
	b = netutil.NormalizeDomain(b)
	if a == "" || b == "" {
		return false
	}
	if a == b {
		return true
	}
	return specPatternCovers(a, b) || specPatternCovers(b, a)
}

func specPatternCovers(pattern, host string) bool {
	if strings.HasPrefix(pattern, "**.") {
		suf := pattern[2:]
		return strings.HasSuffix(host, suf) && len(host) > len(suf)
	}
	if strings.HasPrefix(pattern, "*.") {
		suf := pattern[1:]
		if strings.HasSuffix(host, suf) && len(host) > len(suf) {
			prefix := host[:len(host)-len(suf)]
			return len(prefix) > 0 && !strings.Contains(prefix, ".")
		}
	}
	return false
}
