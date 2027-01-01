package spec

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/escapehatch"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/monitor"
	"github.com/umbramux/umbramux/umbramux-core/portmgr"
	"github.com/umbramux/umbramux/umbramux-core/store"
)

var (
	redactPathPrefixRe = regexp.MustCompile(`/(?:p|s)-[a-zA-Z0-9_-]{3,}`)
	redactUUIDRe       = regexp.MustCompile(`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)
	redactTokenRe      = regexp.MustCompile(`\bumx_(?:ro|sp|fl)_[a-fA-F0-9]{16,}\b`)
	redactIPv4Re       = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)
	redactURLRe        = regexp.MustCompile(`https?://[^\s"'<>]+`)
)

type Redactor struct {
	ipv4Map   map[string]string
	ipv6Map   map[string]string
	domainMap map[string]string
	ipv4Seq   int
	ipv6Seq   int
	domainSeq int
	secrets   []string
}

func NewRedactor(extraSecrets ...string) *Redactor {
	r := &Redactor{
		ipv4Map:   map[string]string{},
		ipv6Map:   map[string]string{},
		domainMap: map[string]string{},
	}
	for _, s := range extraSecrets {
		if t := strings.TrimSpace(s); len(t) >= 6 {
			r.secrets = append(r.secrets, t)
		}
	}
	return r
}

func isPrivateOrDocIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() {
		return true
	}
	s := ip.String()
	return strings.HasPrefix(s, "198.51.100.") || strings.HasPrefix(s, "192.0.2.") || strings.HasPrefix(s, "203.0.113.") || strings.HasPrefix(strings.ToLower(s), "2001:db8:")
}

func (r *Redactor) AliasIP(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	ip := net.ParseIP(s)
	if ip == nil {
		return r.AliasHost(s)
	}
	if isPrivateOrDocIP(ip) {
		return s
	}
	if ip4 := ip.To4(); ip4 != nil {
		k := ip4.String()
		if alias, ok := r.ipv4Map[k]; ok {
			return alias
		}
		r.ipv4Seq++
		octet := r.ipv4Seq
		if octet > 250 {
			octet = (octet % 250) + 1
		}
		alias := fmt.Sprintf("198.51.100.%d", octet)
		r.ipv4Map[k] = alias
		return alias
	}
	k := ip.String()
	if alias, ok := r.ipv6Map[k]; ok {
		return alias
	}
	r.ipv6Seq++
	alias := fmt.Sprintf("2001:db8::%x", r.ipv6Seq)
	r.ipv6Map[k] = alias
	return alias
}

func (r *Redactor) AliasHost(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if ip := net.ParseIP(s); ip != nil {
		return r.AliasIP(s)
	}
	low := strings.ToLower(s)
	if low == "localhost" || strings.HasSuffix(low, ".example.com") || strings.HasSuffix(low, ".invalid") || strings.HasSuffix(low, ".local") {
		return s
	}
	wild := ""
	base := low
	if strings.HasPrefix(base, "*.") {
		wild = "*."
		base = strings.TrimPrefix(base, "*.")
	}
	if !strings.Contains(base, ".") {
		return s
	}
	if alias, ok := r.domainMap[base]; ok {
		return wild + alias
	}
	r.domainSeq++
	alias := fmt.Sprintf("site-%d.example.com", r.domainSeq)
	r.domainMap[base] = alias
	return wild + alias
}

func (r *Redactor) ScrubText(s string) string {
	if s == "" {
		return ""
	}
	out := s
	for _, sec := range r.secrets {
		if sec != "" {
			out = strings.ReplaceAll(out, sec, "<REDACTED>")
		}
	}
	out = redactURLRe.ReplaceAllStringFunc(out, func(rawURL string) string {
		u, err := url.Parse(rawURL)
		if err != nil || u.Host == "" {
			return rawURL
		}
		h := u.Hostname()
		p := u.Port()
		ah := r.AliasHost(h)
		if p != "" {
			u.Host = net.JoinHostPort(ah, p)
		} else {
			u.Host = ah
		}
		return u.String()
	})
	out = redactTokenRe.ReplaceAllString(out, "<REDACTED_TOKEN>")
	out = redactUUIDRe.ReplaceAllString(out, "<REDACTED_UUID>")
	out = redactPathPrefixRe.ReplaceAllStringFunc(out, func(m string) string {
		if strings.HasPrefix(m, "/s-") {
			return "/s-<REDACTED>"
		}
		return "/p-<REDACTED>"
	})
	out = redactIPv4Re.ReplaceAllStringFunc(out, func(m string) string {
		return r.AliasIP(m)
	})
	if len(r.domainMap) > 0 {
		keys := make([]string, 0, len(r.domainMap))
		for origDom := range r.domainMap {
			if origDom != "" {
				keys = append(keys, origDom)
			}
		}
		sort.Slice(keys, func(i, j int) bool {
			if len(keys[i]) != len(keys[j]) {
				return len(keys[i]) > len(keys[j])
			}
			return keys[i] < keys[j]
		})
		for _, origDom := range keys {
			if strings.Contains(strings.ToLower(out), origDom) {
				domRe := regexp.MustCompile(`(?i)` + regexp.QuoteMeta(origDom))
				out = domRe.ReplaceAllString(out, r.domainMap[origDom])
			}
		}
	}
	return out
}

func (r *Redactor) ScrubAny(v any) any {
	if v == nil {
		return nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return v
	}
	var generic any
	if err := json.Unmarshal(raw, &generic); err != nil {
		return v
	}
	return r.scrubValue("", generic)
}

func (r *Redactor) scrubValue(key string, val any) any {
	lk := strings.ToLower(key)
	switch x := val.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, v := range x {
			out[k] = r.scrubValue(k, v)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, v := range x {
			out[i] = r.scrubValue(key, v)
		}
		return out
	case string:
		if lk == "sni" || lk == "http_host" || lk == "domain" || lk == "cert_domain" || lk == "tls_domain" || lk == "host" || lk == "shared_cert_host" {
			return r.AliasHost(x)
		}
		if lk == "public_ip" || lk == "ip" || lk == "client_ip" || lk == "remote_ip" {
			return r.AliasIP(x)
		}
		return r.ScrubText(x)
	default:
		return val
	}
}

type AIInstanceSummary struct {
	ID             string              `json:"id"`
	ModuleID       string              `json:"module_id"`
	Category       model.Category      `json:"category"`
	Status         model.InstanceStatus `json:"status"`
	ManagementMode model.ManagementMode `json:"management_mode"`
	ManagedDrift   bool                `json:"managed_drift,omitempty"`
	PinnedTag      string              `json:"pinned_tag,omitempty"`
	TLSCertDomain  string              `json:"tls_cert_domain,omitempty"`
	Ports          []model.PortMapping `json:"ports,omitempty"`
}

type AIBundle struct {
	SchemaVersion    string              `json:"schema_version"`
	GeneratedAt      time.Time           `json:"generated_at"`
	Redacted         bool                `json:"redacted"`
	Version          string              `json:"version"`
	BuildDate        string              `json:"build_date"`
	SafetyNotice     string              `json:"safety_notice"`
	SystemSummary    map[string]any      `json:"system_summary"`
	PortConflicts    any                 `json:"port_conflicts,omitempty"`
	Spec             Document            `json:"spec"`
	InstancesSummary []AIInstanceSummary `json:"instances_summary"`
}

func BuildAIBundle(cfg *config.Config, st *store.Store, pm *portmgr.Manager, mon *monitor.Collector, redact bool) AIBundle {
	var extraSecrets []string
	if cfg != nil {
		snap := cfg.Snapshot()
		extraSecrets = append(extraSecrets,
			snap.APIToken,
			snap.SubToken,
			snap.PasswordHash,
			snap.PasswordSalt,
			snap.APIKeyHash,
			snap.APIKeySalt,
			snap.TOTPSecret,
			snap.TOTPRecoverySalt,
		)
		for _, v := range snap.ProbeAPIKeys {
			extraSecrets = append(extraSecrets, v)
		}
	}
	red := NewRedactor(extraSecrets...)
	doc := Export(cfg, st)
	if redact {
		if doc.Panel != nil {
			doc.Panel.PanelPath = "/p-<REDACTED>"
			doc.Panel.SubPath = "/s-<REDACTED>"
			doc.Panel.ListenAddr = red.ScrubText(doc.Panel.ListenAddr)
			doc.Panel.TLSDomain = red.AliasHost(doc.Panel.TLSDomain)
			doc.Panel.SubBaseURL = red.ScrubText(doc.Panel.SubBaseURL)
			for i, h := range doc.Panel.AllowedHosts {
				doc.Panel.AllowedHosts[i] = red.AliasHost(h)
			}
		}
		if doc.Gateway != nil {
			doc.Gateway.GlobalStreamSnippet = red.ScrubText(doc.Gateway.GlobalStreamSnippet)
			doc.Gateway.GlobalHTTPSnippet = red.ScrubText(doc.Gateway.GlobalHTTPSnippet)
			doc.Gateway.RawConfig = red.ScrubText(doc.Gateway.RawConfig)
		}
		if doc.Cluster != nil {
			doc.Cluster.MasterEndpoint = red.ScrubText(doc.Cluster.MasterEndpoint)
		}
		if doc.TLS != nil {
			for i := range doc.TLS.Bindings {
				doc.TLS.Bindings[i].Domain = red.AliasHost(doc.TLS.Bindings[i].Domain)
				for j, alt := range doc.TLS.Bindings[i].AltDomains {
					doc.TLS.Bindings[i].AltDomains[j] = red.AliasHost(alt)
				}
			}
		}
		for i := range doc.Domains {
			doc.Domains[i].Domain = red.AliasHost(doc.Domains[i].Domain)
			doc.Domains[i].CertDomain = red.AliasHost(doc.Domains[i].CertDomain)
			doc.Domains[i].Target = red.ScrubText(doc.Domains[i].Target)
		}
		for i := range doc.Ports {
			doc.Ports[i].CustomSnippet = red.ScrubText(doc.Ports[i].CustomSnippet)
			for j := range doc.Ports[i].Rules {
				doc.Ports[i].Rules[j].SNI = red.AliasHost(doc.Ports[i].Rules[j].SNI)
				doc.Ports[i].Rules[j].HTTPHost = red.AliasHost(doc.Ports[i].Rules[j].HTTPHost)
				doc.Ports[i].Rules[j].CertDomain = red.AliasHost(doc.Ports[i].Rules[j].CertDomain)
			}
		}
		for i := range doc.Workloads {
			doc.Workloads[i].TLSCertDomain = red.AliasHost(doc.Workloads[i].TLSCertDomain)
			doc.Workloads[i].FallbackTarget = red.ScrubText(doc.Workloads[i].FallbackTarget)
			doc.Workloads[i].Env = nil
		}
		for i := range doc.Instances {
			doc.Instances[i].TLSCertDomain = red.AliasHost(doc.Instances[i].TLSCertDomain)
			doc.Instances[i].FallbackTarget = red.ScrubText(doc.Instances[i].FallbackTarget)
			doc.Instances[i].Env = nil
		}
		for i := range doc.Proxies {
			doc.Proxies[i].Domain = red.AliasHost(doc.Proxies[i].Domain)
			doc.Proxies[i].SNI = red.AliasHost(doc.Proxies[i].SNI)
			doc.Proxies[i].TLSCertDomain = red.AliasHost(doc.Proxies[i].TLSCertDomain)
			doc.Proxies[i].FallbackTarget = red.ScrubText(doc.Proxies[i].FallbackTarget)
			if len(doc.Proxies[i].Params) > 0 {
				if scrubbed, ok := red.ScrubAny(doc.Proxies[i].Params).(map[string]any); ok {
					doc.Proxies[i].Params = scrubbed
				}
			}
		}
	}

	sysSummary := map[string]any{"edition": "standard"}
	if cfg != nil {
		sysSummary["proxy_edition"] = cfg.GetProxyEdition()
		sysSummary["runtime_edition"] = cfg.GetRuntimeEdition()
	}
	if mon != nil {
		m := mon.Collect(context.Background())
		pubIP := m.PublicIP
		if redact {
			pubIP = red.AliasIP(pubIP)
		}
		sysSummary["cpu_cores"] = m.NumCPU
		sysSummary["cpu_percent"] = m.CPUPercent
		sysSummary["mem_used_bytes"] = m.MemUsedBytes
		sysSummary["mem_total_bytes"] = m.MemTotalBytes
		sysSummary["disk_used_bytes"] = m.DiskUsed
		sysSummary["disk_total_bytes"] = m.DiskTotal
		sysSummary["docker_ok"] = m.DockerOK
		sysSummary["public_ip"] = pubIP
	}

	var portDebug any
	if pm != nil {
		portDebug = pm.DebugReport()
		if redact {
			portDebug = red.ScrubAny(portDebug)
		}
	}

	var insts []AIInstanceSummary
	if st != nil {
		for _, inst := range st.ListInstances() {
			certDom := inst.TLSCertDomain
			if redact {
				certDom = red.AliasHost(certDom)
			}
			insts = append(insts, AIInstanceSummary{
				ID:             inst.ID,
				ModuleID:       inst.ModuleID,
				Category:       inst.Category,
				Status:         inst.Status,
				ManagementMode: inst.ManagementMode,
				ManagedDrift:   inst.ManagedDrift,
				PinnedTag:      inst.PinnedTag,
				TLSCertDomain:  certDom,
				Ports:          inst.Ports,
			})
		}
	}

	return AIBundle{
		SchemaVersion:    SchemaVersion,
		GeneratedAt:      time.Now().UTC(),
		Redacted:         redact,
		Version:          contract.Master,
		BuildDate:        contract.BuildDate,
		SafetyNotice:     escapehatch.MandatoryOutOfBoundsWarning,
		SystemSummary:    sysSummary,
		PortConflicts:    portDebug,
		Spec:             doc,
		InstancesSummary: insts,
	}
}

const AIGuideText = `# Umbramux AI Control Manual (core/v1)

## 1. Golden Rules & Safety Boundary
- Never ask for or transmit raw RootKey, panel passwords, private keys, or live VPS IPs when a redacted bundle or scoped token suffices.
- Managed instances are strictly schema-validated. Writing native kernel configs outside the Umbramux schema is hard-rejected with HTTP 422 (SCHEMA_OUT_OF_BOUNDS).
- Mandatory Warning: Writing native kernel config outside the Umbramux schema detaches this instance from standard management. The panel cannot parse, preview, or graphically edit out-of-bounds fields (Escape Hatch manual edit or reset to managed mode is required).

## 2. Scoped Token Least-Privilege Model
- readonly (umx_ro_*): GET telemetry, status, ports/debug, spec/export, proxy/kernels, ai/bundle, and dry-run POST (proxy/preview, spec/validate, spec/diff).
- spec-only (umx_sp_*): All readonly permissions + managed spec/apply, proxy/build, schema-validated PUT proxy/instances/{id}/config, and POST instances/{id}/restore-managed. Hard-blocked (403 FORBIDDEN_SCOPE) from /admin/*, Escape Hatch unlock, raw file writes, PTY shells, /servers/*, and backups.
- full (RootKey / session): Full administrative control (do not hand out for routine AI operations).

## 3. Standard Machine-Readable CLI Commands (--json Envelope)
All --json commands return: { "ok": bool, "data": any, "error_code": string, "hint": string }.

### READ Tier (Safe, Zero Side Effects)
- umbramux status --json
- umbramux ai bundle --redact --json
- umbramux ai guide
- umbramux kernel ls --json
- umbramux proxy kernels --edition full --json
- umbramux app store templates --json

### DRY-RUN Tier (Validates Without Writing Disk)
- umbramux proxy preview --kernel xray --protocol vless-reality --domain 198.51.100.10 --port 443 --json
- umbramux app store scan docker-compose.yml --json
- POST /api/core/spec/validate?strict=true
- POST /api/core/spec/diff

### WRITE Tier (Requires Confirmation & Auto-Snapshots)
- POST /api/core/spec/apply (enforces validate -> diff -> snapshot -> apply)
- POST /api/core/proxy/build (schema-validated 13-kernel builder)
- PUT /api/core/proxy/instances/{id}/config (in-place managed update with auto-snapshot)
- POST /api/core/instances/{id}/restore-managed (recover drifted instance back to Managed mode)
- umbramux kernel install <module-id> --json / umbramux kernel uninstall <module-id> [--force] --json

## 4. Standard Error Codes
- SCHEMA_OUT_OF_BOUNDS (422): Unknown field or out-of-schema native write on a managed instance.
- FORBIDDEN_SCOPE (403): Scoped token lacks permission for the target route.
- MODULE_IN_USE (409): Cached image referenced by running container(s); stop first or confirm --force.
- DOMAIN_LOCKED (409): 1-to-1 domain/SNI lock already held by another active proxy or 443 route.
- DEPLOY_CONFLICT (409): Target port or container exists; require explicit overwrite confirmation.
- SHELL_SYNTAX_FORBIDDEN (400): Raw shell operators or host binaries rejected by the standardized control console.

## 5. Shared Control Console & Optional Native Stdio MCP
- Web / API Console: GET /api/core/console/commands lists supported commands; POST /api/core/console/exec executes standardized Umbramux commands across local, single remote IDs, tag:<name>, or all with uniform { ok, target, risk, command, data, error_code, hint } envelopes (zero raw shell/SSH/docker exec).
- Local Stdio MCP Server: Run umbramux mcp --scope spec-only (pure Go stdlib JSON-RPC 2.0 over stdin/stdout, zero open ports, zero pasted API keys) to expose umbramux_status, umbramux_ports_debug, umbramux_ai_bundle, umbramux_spec_export, umbramux_proxy_preview, umbramux_spec_validate, umbramux_spec_diff, and umbramux_spec_apply.
`
