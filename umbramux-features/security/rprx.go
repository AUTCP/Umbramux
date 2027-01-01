package security

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/docker"
	"github.com/umbramux/umbramux/umbramux-core/escapehatch"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/netutil"
	"github.com/umbramux/umbramux/umbramux-core/store"
)

type RiskItem struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Category      string `json:"category"`
	MaxPoints     int    `json:"max_points"`
	Score         int    `json:"score"`
	Triggered     bool   `json:"triggered"`
	Indeterminate bool   `json:"indeterminate,omitempty"`
	Detail        string `json:"detail"`
	Remediation   string `json:"remediation,omitempty"`
	AutoFixAction string `json:"auto_fix_action,omitempty"`
}

type IPGeoInfo struct {
	IP          string `json:"ip"`
	CountryCode string `json:"country_code"`
	Country     string `json:"country"`
	ASN         string `json:"asn"`
	Org         string `json:"org"`
	ISP         string `json:"isp"`
}

type RiskReport struct {
	TotalScore    int        `json:"total_score"`
	MaxPossible   int        `json:"max_possible"`
	Level         string     `json:"level"`
	LevelLabel    string     `json:"level_label"`
	PublicIP      string     `json:"public_ip,omitempty"`
	Geo           *IPGeoInfo `json:"geo,omitempty"`
	BBREnabled    bool       `json:"bbr_enabled"`
	Items         []RiskItem `json:"items"`
	EvaluatedAt   time.Time  `json:"evaluated_at"`
	ThresholdNote string     `json:"threshold_note"`
	Attribution   string     `json:"attribution,omitempty"`
}

type SNIProbeResult struct {
	Domain      string    `json:"domain"`
	Reachable   bool      `json:"reachable"`
	TLS13       bool      `json:"tls13"`
	ALPN        string    `json:"alpn"`
	H2Supported bool      `json:"h2_supported"`
	RTTMs       int64     `json:"rtt_ms"`
	Issuer      string    `json:"issuer,omitempty"`
	NotAfter    time.Time `json:"not_after,omitempty"`
	Suitable    bool      `json:"suitable"`
	Message     string    `json:"message"`
}

type GeoLookupFunc func(ctx context.Context, ip string) (*IPGeoInfo, error)

type Evaluator struct {
	cfg       *config.Config
	store     *store.Store
	orch      *docker.Orchestrator
	escape    *escapehatch.Manager
	geoLookup GeoLookupFunc
}

func NewEvaluator(cfg *config.Config, st *store.Store, orch *docker.Orchestrator, esc *escapehatch.Manager, geo GeoLookupFunc) *Evaluator {
	if geo == nil {
		geo = LookupIPGeoNonChina
	}
	return &Evaluator{
		cfg:       cfg,
		store:     st,
		orch:      orch,
		escape:    esc,
		geoLookup: geo,
	}
}

func (e *Evaluator) EvaluateRPRX(ctx context.Context, offline bool) RiskReport {
	var hostGeo *IPGeoInfo
	var pubIP string
	if !offline {
		if ip := netutil.DetectPublicIP(ctx); ip != "" {
			pubIP = ip
			if g, err := e.geoLookup(ctx, ip); err == nil && g != nil {
				hostGeo = g
			}
		}
	}
	return e.EvaluateRPRXWithInputs(ctx, pubIP, hostGeo, collectRecentSSHIPs(), offline)
}

func (e *Evaluator) EvaluateRPRXWithInputs(ctx context.Context, pubIP string, hostGeo *IPGeoInfo, sshIPs []string, offline bool) RiskReport {
	rep := RiskReport{
		MaxPossible:   200,
		PublicIP:      pubIP,
		Geo:           hostGeo,
		BBREnabled:    IsBBREnabled(),
		EvaluatedAt:   time.Now().UTC(),
		ThresholdNote: "Baseline dynamic blocking threshold is roughly 80-100 points (40-50 during sensitive periods); aim to harden below 30 points.",
		Attribution:   "Scoring methodology inspired by RPRX & the XTLS community.",
	}

	hotDCItem := e.evalHotDatacenter(hostGeo, offline)
	items := []RiskItem{
		hotDCItem,
		e.evalPlaintextPanel(),
		e.evalBanChinaTraffic(),
		e.evalChinaSSHFromIPs(ctx, sshIPs, offline),
		e.evalCamouflageAndPort(hotDCItem.Triggered),
		e.evalFingerprintAndTransport(),
	}

	total := 0
	for _, it := range items {
		total += it.Score
	}
	rep.Items = items
	rep.TotalScore = total
	switch {
	case total <= 30:
		rep.Level = "low"
		rep.LevelLabel = "Low Risk (Green)"
	case total <= 60:
		rep.Level = "moderate"
		rep.LevelLabel = "Moderate Risk (Yellow - Caution During Sensitive Periods)"
	case total <= 90:
		rep.Level = "high"
		rep.LevelLabel = "High Risk (Orange - Hardening Recommended)"
	default:
		rep.Level = "critical"
		rep.LevelLabel = "Critical Risk (Red - Immediate Hardening Required)"
	}
	return rep
}

func (e *Evaluator) evalHotDatacenter(geo *IPGeoInfo, offline bool) RiskItem {
	item := RiskItem{
		ID:        "hot_dc",
		Name:      "High-Scrutiny Datacenter ASN Reputation",
		Category:  "Infrastructure / IP Reputation",
		MaxPoints: 50,
	}
	if offline || geo == nil {
		item.Indeterminate = true
		item.Detail = "Public ASN unavailable (offline mode or lookup timed out; unscored)"
		return item
	}
	exactHotASNs := map[string]string{
		"AS20473": "Vultr / Choopa (AS20473)",
		"AS25820": "BandwagonHost / IT7 (AS25820)",
		"AS36352": "ColoCrossing / RackNerd (AS36352)",
		"AS14061": "DigitalOcean (AS14061)",
		"AS63949": "Linode / Akamai Cloud (AS63949)",
		"AS53667": "BuyVM / FranTech (AS53667)",
		"AS906":   "DMIT (AS906)",
		"AS51167": "Contabo (AS51167)",
	}
	asnNorm := strings.ToUpper(strings.TrimSpace(geo.ASN))
	if label, hit := exactHotASNs[asnNorm]; hit {
		item.Score = 50
		item.Triggered = true
		item.Detail = fmt.Sprintf("High-scrutiny datacenter detected: %s (%s %s)", label, asnNorm, geo.Org)
		item.Remediation = "Datacenter ASN cannot be changed in software; harden the remaining 5 dimensions (panel, CN block, SSH, port 443 SNI, fingerprint) down to 0."
		return item
	}

	orgHaystack := strings.ToLower(geo.Org + " " + geo.ISP)
	hotKeywords := []struct {
		key   string
		label string
	}{
		{"vultr", "Vultr"},
		{"choopa", "Choopa / Vultr"},
		{"constant company", "Vultr / The Constant Company"},
		{"it7 networks", "IT7 Networks / BandwagonHost"},
		{"bandwagon", "BandwagonHost"},
		{"racknerd", "RackNerd"},
		{"colocrossing", "ColoCrossing"},
		{"digitalocean", "DigitalOcean"},
		{"linode", "Linode"},
		{"cloudcone", "CloudCone"},
		{"dmit", "DMIT"},
		{"virmach", "VirMach"},
		{"contabo", "Contabo"},
		{"frantech", "BuyVM / FranTech"},
	}
	for _, hp := range hotKeywords {
		if strings.Contains(orgHaystack, hp.key) {
			item.Score = 50
			item.Triggered = true
			item.Detail = fmt.Sprintf("High-scrutiny datacenter detected: %s (%s %s)", hp.label, asnNorm, geo.Org)
			item.Remediation = "Datacenter ASN cannot be changed in software; harden the remaining 5 dimensions (panel, CN block, SSH, port 443 SNI, fingerprint) down to 0."
			return item
		}
	}
	item.Detail = fmt.Sprintf("Not a known high-scrutiny proxy datacenter (%s %s, %s)", asnNorm, geo.Org, geo.CountryCode)
	return item
}

func (e *Evaluator) evalPlaintextPanel() RiskItem {
	item := RiskItem{
		ID:            "plaintext_panel",
		Name:          "Plaintext HTTP Admin Panel Exposure",
		Category:      "Operational Exposure",
		MaxPoints:     50,
		AutoFixAction: "harden_panel_localhost",
	}
	snap := e.cfg.Snapshot()
	switch snap.PanelMode {
	case config.PanelModeHeadlessCLI:
		item.Detail = "External panel disabled (headless_cli mode); zero web attack surface"
		return item
	case config.PanelModeLocalhostOnly:
		item.Detail = "Panel bound strictly to 127.0.0.1 (access via SSH tunnel or encrypted proxy)"
		return item
	case config.PanelModePort443Sync:
		item.Detail = "Panel running in port_443_sync mode (loopback listener behind port 443 HTTPS)"
		return item
	}

	eff := strings.TrimSpace(e.cfg.EffectiveListenAddr())
	if strings.HasPrefix(eff, "127.0.0.1:") || strings.HasPrefix(eff, "[::1]:") || strings.HasPrefix(eff, "localhost:") {
		item.Detail = "Panel bound strictly to loopback address"
		return item
	}
	if e.cfg.UsesTLS() {
		item.Detail = fmt.Sprintf("Panel served over encrypted HTTPS (mode=%s, tls=%s)", snap.PanelMode, snap.PanelTLSTier)
		if snap.PanelTLSTier == config.TLSTierSelfSigned {
			item.Remediation = "Tip: Self-signed HTTPS is active (0 pts); switch to localhost_only (127.0.0.1) to eliminate public scan surface."
		}
		return item
	}

	item.Score = 50
	item.Triggered = true
	item.Detail = fmt.Sprintf("Critical: panel listening over plaintext HTTP publicly (%s) without TLS or loopback restriction", eff)
	item.Remediation = "Run one-click hardening to switch to localhost_only (127.0.0.1) or enable self-signed/ACME HTTPS on a random high port."
	return item
}

func (e *Evaluator) evalBanChinaTraffic() RiskItem {
	item := RiskItem{
		ID:            "no_ban_cn",
		Name:          "Server-Side Return-to-CN & Private Traffic Blocking",
		Category:      "Traffic Behavior",
		MaxPoints:     40,
		AutoFixAction: "harden_ban_cn",
	}
	instances := e.store.ListInstances()
	var routingProxies []model.Instance
	var tunnelOnly []string
	for _, inst := range instances {
		if !inst.Enabled {
			continue
		}
		if inst.Category == model.CategoryProxy || inst.Category == model.CategoryLegacy {
			if supportsServerCNRouting(inst.ModuleID) {
				routingProxies = append(routingProxies, inst)
			} else {
				tunnelOnly = append(tunnelOnly, inst.ID)
			}
		}
	}
	if len(routingProxies) == 0 {
		if len(tunnelOnly) > 0 {
			item.Detail = fmt.Sprintf("Tunnel-only cores (%s) lack built-in GeoIP routing; enable client-side direct split routing", strings.Join(tunnelOnly, ", "))
			return item
		}
		item.Detail = "No active proxy core instances yet (new blueprints block CN return traffic by default)"
		return item
	}

	var missing []string
	for _, inst := range routingProxies {
		if !e.instanceHasCNBlock(inst) {
			missing = append(missing, inst.ID)
		}
	}
	if len(missing) > 0 {
		item.Score = 40
		item.Triggered = true
		item.Detail = fmt.Sprintf("Missing CN return-traffic block rules (geoip:cn / geosite:cn) on instances: %s", strings.Join(missing, ", "))
		item.Remediation = "Run one-click hardening to inject blackhole/reject rules and prevent outbound IP leakage to domestic services."
		return item
	}
	item.Detail = fmt.Sprintf("All routing-capable proxy instances (%d) enforce CN return-traffic blocking", len(routingProxies))
	if len(tunnelOnly) > 0 {
		item.Detail += fmt.Sprintf(" (Note: configure client-side direct routing for tunnel-only cores: %s)", strings.Join(tunnelOnly, ", "))
	}
	return item
}

func supportsServerCNRouting(moduleID string) bool {
	switch moduleID {
	case "xray", "xray-prepqc", "xray-pqc", "xray-1x", "v2ray-v4", "v2ray-v5", "sing-box", "hysteria2", "mihomo":
		return true
	default:

		return false
	}
}

func (e *Evaluator) instanceHasCNBlock(inst model.Instance) bool {
	dir := e.orch.InstanceDir(inst.ID)

	if raw, err := os.ReadFile(filepath.Join(dir, "config.json")); err == nil {
		var doc map[string]any
		if json.Unmarshal(raw, &doc) == nil {

			if routing, ok := doc["routing"].(map[string]any); ok {
				blockTags := collectBlackholeTags(doc)
				if rules, ok := routing["rules"].([]any); ok {
					for _, r := range rules {
						rm, ok := r.(map[string]any)
						if !ok {
							continue
						}
						tag := strings.ToLower(fmt.Sprint(rm["outboundTag"]))
						if !blockTags[tag] && tag != "block" && tag != "blocked" {
							continue
						}
						if sliceHasCN(rm["ip"]) || sliceHasCN(rm["domain"]) {
							return true
						}
					}
				}
			}

			if route, ok := doc["route"].(map[string]any); ok {
				sbBlockTags := collectSingBoxBlockTags(doc)
				if rules, ok := route["rules"].([]any); ok {
					for _, r := range rules {
						rm, ok := r.(map[string]any)
						if !ok {
							continue
						}
						ob := strings.ToLower(fmt.Sprint(rm["outbound"]))
						act := strings.ToLower(fmt.Sprint(rm["action"]))
						if !sbBlockTags[ob] && ob != "block" && ob != "blocked" && act != "reject" {
							continue
						}
						if sliceHasCN(rm["rule_set"]) || sliceHasCN(rm["geoip"]) || sliceHasCN(rm["geosite"]) {
							return true
						}
					}
				}
			}
		}
		return false
	}

	if raw, err := os.ReadFile(filepath.Join(dir, "config.yaml")); err == nil {
		inACL := false
		inRules := false
		for _, line := range strings.Split(string(raw), "\n") {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}
			if !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") {
				inACL = strings.HasPrefix(trimmed, "acl:")
				inRules = strings.HasPrefix(trimmed, "rules:")
				continue
			}
			low := strings.ToLower(trimmed)
			if inACL && strings.Contains(low, "reject(") && (strings.Contains(low, "geoip:cn") || strings.Contains(low, "geosite:cn")) {
				return true
			}
			if inRules && strings.Contains(low, "reject") && (strings.Contains(low, "geoip,cn") || strings.Contains(low, "geosite,cn")) {
				return true
			}
		}
	}
	return false
}

func collectSingBoxBlockTags(doc map[string]any) map[string]bool {
	tags := map[string]bool{}
	outbounds, _ := doc["outbounds"].([]any)
	for _, ob := range outbounds {
		if m, ok := ob.(map[string]any); ok {
			if strings.EqualFold(fmt.Sprint(m["type"]), "block") {
				tags[strings.ToLower(fmt.Sprint(m["tag"]))] = true
			}
		}
	}
	return tags
}

func collectBlackholeTags(doc map[string]any) map[string]bool {
	tags := map[string]bool{}
	outbounds, _ := doc["outbounds"].([]any)
	for _, ob := range outbounds {
		if m, ok := ob.(map[string]any); ok {
			if strings.EqualFold(fmt.Sprint(m["protocol"]), "blackhole") {
				tags[strings.ToLower(fmt.Sprint(m["tag"]))] = true
			}
		}
	}
	return tags
}

func sliceHasCN(v any) bool {
	arr, ok := v.([]any)
	if !ok {
		return false
	}
	for _, item := range arr {
		s := strings.ToLower(strings.TrimSpace(fmt.Sprint(item)))
		if s == "cn" || s == "geoip:cn" || s == "geosite:cn" || s == "geoip-cn" || s == "geosite-cn" {
			return true
		}
	}
	return false
}

func (e *Evaluator) evalChinaSSHFromIPs(ctx context.Context, ips []string, offline bool) RiskItem {
	item := RiskItem{
		ID:        "cn_ssh_login",
		Name:      "Direct Mainland CN SSH Exposure",
		Category:  "Operational Exposure",
		MaxPoints: 30,
	}
	if len(ips) == 0 {
		item.Detail = "No public SSH source IPs detected (local or non-SSH environment)"
		return item
	}
	if offline {
		item.Indeterminate = true
		item.Detail = fmt.Sprintf("Offline mode skipped SSH source GeoIP lookup (%d source IP(s) detected)", len(ips))
		return item
	}
	checkedCount := 0
	for i, ip := range ips {
		if i >= 3 {
			break
		}
		geo, err := e.geoLookup(ctx, ip)
		if err != nil || geo == nil {
			continue
		}
		checkedCount++
		if strings.EqualFold(geo.CountryCode, "CN") {
			item.Score = 30
			item.Triggered = true
			item.Detail = fmt.Sprintf("Direct Mainland CN SSH connection detected (%s, %s)", maskIP(ip), geo.ISP)
			item.Remediation = "Connect to SSH via an encrypted proxy tunnel or offshore bastion host instead of direct domestic broadband."
			return item
		}
	}
	if checkedCount == 0 {
		item.Indeterminate = true
		item.Detail = fmt.Sprintf("Detected %d public SSH source IP(s), but external GeoIP lookups failed (indeterminate)", len(ips))
		return item
	}
	item.Detail = fmt.Sprintf("Recent SSH connections originated from non-CN IPs (%d source(s) verified)", checkedCount)
	return item
}

func (e *Evaluator) evalCamouflageAndPort(isHotDC bool) RiskItem {
	item := RiskItem{
		ID:        "camouflage_port_flaw",
		Name:      "Port 443 & SNI Camouflage Quality",
		Category:  "Protocol Camouflage",
		MaxPoints: 20,
	}
	nodes := e.store.ListNodes()
	if len(nodes) == 0 {
		item.Detail = "No proxy nodes configured yet"
		return item
	}
	hasNon443 := false
	hasBadSNI := false
	hasMegaCorpOnHotDC := false
	var issues []string
	for _, n := range nodes {
		isHy2 := strings.EqualFold(n.Protocol, "hysteria2") || strings.EqualFold(n.Protocol, "hy2")
		if n.Port != 443 && (n.Security == "reality" || n.Security == "tls" || isHy2) {
			hasNon443 = true
			issues = append(issues, fmt.Sprintf("%s uses non-443 port (%d)", n.Tag, n.Port))
		}
		if n.Security == "reality" {
			sni := strings.ToLower(strings.TrimSpace(n.SNI))
			if sni == "" || net.ParseIP(sni) != nil || sni == "example.com" {
				hasBadSNI = true
				issues = append(issues, fmt.Sprintf("%s has unnatural REALITY SNI (%q)", n.Tag, n.SNI))
			} else if isHotDC && (sni == "www.microsoft.com" || sni == "www.apple.com" || sni == "www.amazon.com") {
				hasMegaCorpOnHotDC = true
			}
		} else if n.Security == "tls" && !isHy2 {
			sni := strings.ToLower(strings.TrimSpace(n.SNI))
			if sni == "" || net.ParseIP(sni) != nil {
				hasBadSNI = true
				issues = append(issues, fmt.Sprintf("%s TCP TLS node uses bare IP or empty SNI (%q), easily detected by active probes", n.Tag, n.SNI))
			} else if n.Extra != nil && n.Extra["insecure"] == "1" {
				hasBadSNI = true
				issues = append(issues, fmt.Sprintf("%s TCP TLS (VVT) node uses a self-signed cert (allowInsecure=1), easily detected by active probes", n.Tag))
			}
		}
	}
	pts := 0
	if hasNon443 {
		pts += 10
	}
	if hasBadSNI {
		pts += 10
	}
	if pts > 0 {
		item.Score = pts
		item.Triggered = true
		item.Detail = strings.Join(issues, "; ")
		item.Remediation = "Deploy primary nodes on TCP/UDP 443 and use the REALITY SNI Probe to select a nearby TLS 1.3 + H2 target domain."
		return item
	}
	if hasMegaCorpOnHotDC {
		item.Detail = "All nodes run on port 443; note: on a high-scrutiny datacenter, prefer a nearby low-profile TLS 1.3 SNI over default mega-corp domains"
		return item
	}
	item.Detail = "All TLS/REALITY nodes run on port 443 with valid SNI configuration"
	return item
}

func (e *Evaluator) evalFingerprintAndTransport() RiskItem {
	item := RiskItem{
		ID:        "fingerprint_transport",
		Name:      "Client Fingerprint & Transport Hygiene",
		Category:  "Transport / Fingerprint",
		MaxPoints: 10,
	}
	nodes := e.store.ListNodes()
	if len(nodes) == 0 {
		item.Detail = "No proxy nodes configured yet"
		return item
	}
	var issues []string
	for _, n := range nodes {
		if n.Security == "reality" && strings.TrimSpace(n.Fingerprint) == "" {
			issues = append(issues, fmt.Sprintf("%s missing uTLS browser fingerprint (may expose Go default TLS fingerprint)", n.Tag))
		}
		if strings.EqualFold(n.Protocol, "vmess") && n.AlterID > 0 {
			issues = append(issues, fmt.Sprintf("%s uses legacy VMess alterId=%d (set to 0 / AEAD)", n.Tag, n.AlterID))
		}
		if strings.EqualFold(n.Protocol, "vless") && (n.Security == "" || n.Security == "none") {
			issues = append(issues, fmt.Sprintf("%s uses unencrypted plaintext VLESS", n.Tag))
		}
	}
	if len(issues) > 0 {
		item.Score = 10
		item.Triggered = true
		item.Detail = strings.Join(issues, "; ")
		item.Remediation = "Configure a browser uTLS fingerprint (chrome/safari/firefox) for REALITY nodes and disable legacy AlterID or plaintext transport."
		return item
	}
	item.Detail = "Client fingerprint and transport parameters are compliant"
	return item
}

func (e *Evaluator) HardenPanelLocalhost() error {
	if err := e.cfg.Update(func(c *config.Config) error {
		port := config.SplitListenPort(c.ListenAddr)
		c.PanelMode = config.PanelModeLocalhostOnly
		c.PanelTLSTier = config.TLSTierNone
		c.ListenAddr = "127.0.0.1:" + port
		c.SubBaseURL = "http://127.0.0.1:" + port
		return nil
	}); err != nil {
		return err
	}
	e.cleanupPanel443Rule()
	return nil
}

func (e *Evaluator) HardenPanelSelfSignedHTTPS(host string) (string, string, error) {
	if host == "" {
		host = "127.0.0.1"
	}
	certPath, keyPath, _, _, err := netutil.EnsureSelfSignedCert(e.cfg.CertsDir(), "panel-"+host)
	if err != nil {
		return "", "", err
	}
	if err := e.cfg.Update(func(c *config.Config) error {
		port := config.SplitListenPort(c.ListenAddr)
		if port == "" {
			port = fmt.Sprintf("%d", config.RandomHighPort())
		}
		c.ListenAddr = "0.0.0.0:" + port
		c.PanelMode = config.PanelModeRandomHighPort
		c.PanelTLSTier = config.TLSTierSelfSigned
		c.PanelTLSDomain = ""
		c.PanelTLSCert = certPath
		c.PanelTLSKey = keyPath
		c.SubBaseURL = fmt.Sprintf("https://%s:%s", host, port)
		return nil
	}); err != nil {
		return "", "", err
	}
	e.cleanupPanel443Rule()
	return certPath, keyPath, nil
}

func (e *Evaluator) cleanupPanel443Rule() {
	if e.store == nil {
		return
	}
	if pol, ok := e.store.GetPortPolicy(443, "tcp"); ok {
		kept := make([]model.PortRule, 0, len(pol.Rules))
		changed := false
		for _, r := range pol.Rules {
			if r.ID == "pr-panel-443" {
				changed = true
				continue
			}
			kept = append(kept, r)
		}
		if changed {
			pol.Rules = kept
			_ = e.store.UpsertPortPolicy(pol)
		}
	}
}

func (e *Evaluator) HardenBanCN() ([]string, error) {
	var updated []string
	for _, inst := range e.store.ListInstances() {
		if !inst.Enabled || (inst.Category != model.CategoryProxy && inst.Category != model.CategoryLegacy) {
			continue
		}
		if e.instanceHasCNBlock(inst) {
			continue
		}
		switch inst.ModuleID {
		case "xray", "xray-prepqc", "xray-pqc", "xray-1x", "v2ray-v4", "v2ray-v5":
			if err := e.injectXrayBanCN(inst.ID); err != nil {
				return updated, err
			}
			updated = append(updated, inst.ID)
		case "sing-box":
			if err := e.injectSingBoxBanCN(inst.ID); err != nil {
				return updated, err
			}
			updated = append(updated, inst.ID)
		case "hysteria2":
			if err := e.injectHy2BanCN(inst.ID); err != nil {
				return updated, err
			}
			updated = append(updated, inst.ID)
		case "mihomo":
			if err := e.injectMihomoBanCN(inst.ID); err != nil {
				return updated, err
			}
			updated = append(updated, inst.ID)
		}
	}
	return updated, nil
}

func (e *Evaluator) injectXrayBanCN(instanceID string) error {
	raw, err := e.escape.ReadFile(instanceID, "config.json")
	if err != nil {
		return err
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		return err
	}

	outbounds, _ := doc["outbounds"].([]any)
	blockTag := ""
	for _, ob := range outbounds {
		if m, ok := ob.(map[string]any); ok {
			if strings.EqualFold(fmt.Sprint(m["protocol"]), "blackhole") {
				if t, ok := m["tag"].(string); ok && strings.TrimSpace(t) != "" {
					blockTag = t
				} else {
					m["tag"] = "block"
					blockTag = "block"
				}
				break
			}
		}
	}
	if blockTag == "" {
		blockTag = "block"
		outbounds = append(outbounds, map[string]any{"protocol": "blackhole", "tag": blockTag})
		doc["outbounds"] = outbounds
	}
	routing, _ := doc["routing"].(map[string]any)
	if routing == nil {
		routing = map[string]any{"domainStrategy": "IPIfNonMatch"}
	}
	rules, _ := routing["rules"].([]any)

	var apiRules, restRules []any
	for _, r := range rules {
		if rm, ok := r.(map[string]any); ok && strings.EqualFold(fmt.Sprint(rm["outboundTag"]), "api") {
			apiRules = append(apiRules, r)
			continue
		}
		restRules = append(restRules, r)
	}
	cnRules := []any{
		map[string]any{
			"type":        "field",
			"ip":          []string{"geoip:private", "geoip:cn"},
			"outboundTag": blockTag,
		},
		map[string]any{
			"type":        "field",
			"domain":      []string{"geosite:cn"},
			"outboundTag": blockTag,
		},
	}
	combined := make([]any, 0, len(apiRules)+len(cnRules)+len(restRules))
	combined = append(combined, apiRules...)
	combined = append(combined, cnRules...)
	combined = append(combined, restRules...)
	routing["rules"] = combined
	doc["routing"] = routing

	pretty, _ := json.MarshalIndent(doc, "", "  ")
	_, err = e.escape.WriteFile(instanceID, "config.json", string(pretty)+"\n", "Security harden: block CN & private return traffic", true)
	return err
}

func (e *Evaluator) injectSingBoxBanCN(instanceID string) error {
	raw, err := e.escape.ReadFile(instanceID, "config.json")
	if err != nil {
		return err
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		return err
	}
	outbounds, _ := doc["outbounds"].([]any)
	blockTag := ""
	for _, ob := range outbounds {
		if m, ok := ob.(map[string]any); ok && strings.EqualFold(fmt.Sprint(m["type"]), "block") {
			if t, ok := m["tag"].(string); ok && strings.TrimSpace(t) != "" {
				blockTag = t
			} else {
				m["tag"] = "block"
				blockTag = "block"
			}
			break
		}
	}
	if blockTag == "" {
		blockTag = "block"
		outbounds = append(outbounds, map[string]any{"type": "block", "tag": blockTag})
		doc["outbounds"] = outbounds
	}
	route, _ := doc["route"].(map[string]any)
	if route == nil {
		route = map[string]any{}
	}
	ruleSets, _ := route["rule_set"].([]any)
	existingRS := map[string]bool{}
	for _, rs := range ruleSets {
		if m, ok := rs.(map[string]any); ok {
			existingRS[fmt.Sprint(m["tag"])] = true
		}
	}
	if !existingRS["geoip-cn"] {
		ruleSets = append(ruleSets, map[string]any{
			"tag":    "geoip-cn",
			"type":   "remote",
			"format": "binary",
			"url":    "https://raw.githubusercontent.com/SagerNet/sing-geoip/rule-set/geoip-cn.srs",
		})
	}
	if !existingRS["geosite-cn"] {
		ruleSets = append(ruleSets, map[string]any{
			"tag":    "geosite-cn",
			"type":   "remote",
			"format": "binary",
			"url":    "https://raw.githubusercontent.com/SagerNet/sing-geosite/rule-set/geosite-cn.srs",
		})
	}
	route["rule_set"] = ruleSets
	rules, _ := route["rules"].([]any)
	rules = append([]any{
		map[string]any{"ip_is_private": true, "outbound": blockTag},
		map[string]any{"rule_set": []string{"geoip-cn", "geosite-cn"}, "outbound": blockTag},
	}, rules...)
	route["rules"] = rules
	doc["route"] = route

	pretty, _ := json.MarshalIndent(doc, "", "  ")
	_, err = e.escape.WriteFile(instanceID, "config.json", string(pretty)+"\n", "Security harden: block CN & private return traffic", true)
	return err
}

func (e *Evaluator) injectHy2BanCN(instanceID string) error {
	raw, err := e.escape.ReadFile(instanceID, "config.yaml")
	if err != nil {
		return err
	}
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")

	aclIdx := -1
	inlineIdx := -1
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		isTop := len(line) > 0 && line[0] != ' ' && line[0] != '\t' && !strings.HasPrefix(trimmed, "#")
		if isTop {
			if strings.HasPrefix(trimmed, "acl:") {
				aclIdx = i
			} else if aclIdx >= 0 {
				break
			}
		} else if aclIdx >= 0 && strings.HasPrefix(trimmed, "inline:") {
			inlineIdx = i
			break
		}
	}
	injectLines := []string{
		"    - reject(geoip:cn)",
		"    - reject(geosite:cn)",
		"    - reject(10.0.0.0/8)",
		"    - reject(172.16.0.0/12)",
		"    - reject(192.168.0.0/16)",
		"    - reject(127.0.0.0/8)",
	}
	var updated string
	if inlineIdx >= 0 {
		out := make([]string, 0, len(lines)+len(injectLines))
		out = append(out, lines[:inlineIdx+1]...)
		out = append(out, injectLines...)
		out = append(out, lines[inlineIdx+1:]...)
		updated = strings.Join(out, "\n")
	} else if aclIdx >= 0 {
		out := make([]string, 0, len(lines)+len(injectLines)+1)
		out = append(out, lines[:aclIdx+1]...)
		out = append(out, "  inline:")
		out = append(out, injectLines...)
		out = append(out, lines[aclIdx+1:]...)
		updated = strings.Join(out, "\n")
	} else {
		aclBlock := "\n# Exposure Hardening: Block return-to-CN & private traffic (omitting geoip/geosite paths enables auto-download)\nacl:\n  inline:\n    - reject(geoip:cn)\n    - reject(geosite:cn)\n    - reject(10.0.0.0/8)\n    - reject(172.16.0.0/12)\n    - reject(192.168.0.0/16)\n    - reject(127.0.0.0/8)\n    - direct(all)\n"
		updated = strings.TrimRight(normalized, "\n") + "\n" + aclBlock
	}
	_, err = e.escape.WriteFile(instanceID, "config.yaml", strings.TrimRight(updated, "\n")+"\n", "Security harden: block CN ACL", true)
	return err
}

func (e *Evaluator) injectMihomoBanCN(instanceID string) error {
	raw, err := e.escape.ReadFile(instanceID, "config.yaml")
	if err != nil {
		return err
	}
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")
	rulesIdx := -1
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		isTop := len(line) > 0 && line[0] != ' ' && line[0] != '\t' && !strings.HasPrefix(trimmed, "#")
		if isTop && strings.HasPrefix(trimmed, "rules:") {
			rulesIdx = i
			break
		}
	}
	cnRules := []string{
		"  - GEOIP,PRIVATE,REJECT",
		"  - GEOIP,CN,REJECT",
		"  - GEOSITE,CN,REJECT",
	}
	var updated string
	if rulesIdx >= 0 {
		out := make([]string, 0, len(lines)+len(cnRules))
		out = append(out, lines[:rulesIdx+1]...)
		out = append(out, cnRules...)
		out = append(out, lines[rulesIdx+1:]...)
		updated = strings.Join(out, "\n")
	} else {
		updated = strings.TrimRight(normalized, "\n") + "\n\nrules:\n" + strings.Join(cnRules, "\n") + "\n  - MATCH,DIRECT\n"
	}
	_, err = e.escape.WriteFile(instanceID, "config.yaml", strings.TrimRight(updated, "\n")+"\n", "Security harden: block CN rules in Mihomo", true)
	return err
}

func ProbeSNI(ctx context.Context, domain string) SNIProbeResult {
	dom := strings.TrimSpace(domain)
	dom = strings.TrimPrefix(dom, "https://")
	dom = strings.TrimPrefix(dom, "http://")
	if idx := strings.IndexByte(dom, '/'); idx >= 0 {
		dom = dom[:idx]
	}
	if host, _, err := net.SplitHostPort(dom); err == nil {
		dom = host
	}
	res := SNIProbeResult{Domain: dom}
	if dom == "" {
		res.Message = "empty domain"
		return res
	}

	start := time.Now()
	dialer := &tls.Dialer{
		NetDialer: &net.Dialer{Timeout: 4 * time.Second},
		Config: &tls.Config{
			ServerName: dom,
			MinVersion: tls.VersionTLS12,
			NextProtos: []string{"h2", "http/1.1"},
		},
	}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(dom, "443"))
	res.RTTMs = time.Since(start).Milliseconds()
	if err != nil {
		res.Message = "TLS handshake failed: " + err.Error()
		return res
	}
	defer conn.Close()

	tlsConn, ok := conn.(*tls.Conn)
	if !ok {
		res.Message = "unexpected non-TLS connection"
		return res
	}
	st := tlsConn.ConnectionState()
	res.Reachable = true
	res.TLS13 = st.Version == tls.VersionTLS13
	res.ALPN = st.NegotiatedProtocol
	res.H2Supported = st.NegotiatedProtocol == "h2"
	if len(st.PeerCertificates) > 0 {
		cert := st.PeerCertificates[0]
		res.Issuer = cert.Issuer.CommonName
		res.NotAfter = cert.NotAfter.UTC()
	}
	res.Suitable = res.Reachable && res.TLS13 && res.H2Supported
	if res.Suitable {
		res.Message = fmt.Sprintf("Suitable REALITY target: TLS 1.3 + H2 supported, RTT %dms", res.RTTMs)
	} else {
		res.Message = fmt.Sprintf("Not recommended for REALITY target (TLS1.3=%v, ALPN=%q)", res.TLS13, res.ALPN)
	}
	return res
}

func LookupIPGeoNonChina(ctx context.Context, ip string) (*IPGeoInfo, error) {
	if g, err := lookupIPWhoIs(ctx, ip); err == nil && g != nil {
		return g, nil
	}
	return lookupIPInfoIO(ctx, ip)
}

func lookupIPWhoIs(ctx context.Context, ip string) (*IPGeoInfo, error) {
	url := "https://ipwho.is/"
	if ip != "" {
		url += ip
	}
	reqCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "umbramux/"+config.Version)
	resp, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var payload struct {
		Success     bool   `json:"success"`
		IP          string `json:"ip"`
		Country     string `json:"country"`
		CountryCode string `json:"country_code"`
		Connection  struct {
			ASN int    `json:"asn"`
			Org string `json:"org"`
			ISP string `json:"isp"`
		} `json:"connection"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}
	if !payload.Success {
		return nil, fmt.Errorf("ipwho.is lookup unsuccessful")
	}
	asn := ""
	if payload.Connection.ASN > 0 {
		asn = fmt.Sprintf("AS%d", payload.Connection.ASN)
	}
	return &IPGeoInfo{
		IP:          payload.IP,
		CountryCode: payload.CountryCode,
		Country:     payload.Country,
		ASN:         asn,
		Org:         payload.Connection.Org,
		ISP:         payload.Connection.ISP,
	}, nil
}

func lookupIPInfoIO(ctx context.Context, ip string) (*IPGeoInfo, error) {
	url := "https://ipinfo.io/json"
	if ip != "" {
		url = fmt.Sprintf("https://ipinfo.io/%s/json", ip)
	}
	reqCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "umbramux/"+config.Version)
	resp, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ipinfo.io status %d", resp.StatusCode)
	}
	var payload struct {
		IP      string `json:"ip"`
		Country string `json:"country"`
		Org     string `json:"org"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}
	asn, orgName := "", payload.Org
	if strings.HasPrefix(payload.Org, "AS") {
		if a, rest, ok := strings.Cut(payload.Org, " "); ok {
			asn = a
			orgName = rest
		}
	}
	return &IPGeoInfo{
		IP:          payload.IP,
		CountryCode: payload.Country,
		Country:     payload.Country,
		ASN:         asn,
		Org:         orgName,
		ISP:         orgName,
	}, nil
}

func collectRecentSSHIPs() []string {
	seen := make(map[string]bool)
	var out []string
	add := func(raw string) {
		fields := strings.Fields(raw)
		if len(fields) == 0 {
			return
		}
		ip := net.ParseIP(fields[0])
		if ip == nil || ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() {
			return
		}
		s := ip.String()
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	add(os.Getenv("SSH_CLIENT"))
	add(os.Getenv("SSH_CONNECTION"))

	if runtime.GOOS == "linux" {
		raw, err := exec.Command("last", "-i", "-w", "-n", "10").Output()
		if err != nil {
			raw, err = exec.Command("last", "-i", "-n", "10").Output()
		}
		if err == nil {
			for _, line := range strings.Split(string(raw), "\n") {
				fields := strings.Fields(line)
				if len(fields) >= 3 {
					add(fields[2])
				}
			}
		}
	}
	return out
}

func maskIP(ip string) string {
	if strings.Contains(ip, ".") {
		parts := strings.Split(ip, ".")
		if len(parts) == 4 {
			return parts[0] + "." + parts[1] + ".*.*"
		}
	}
	return ip
}
