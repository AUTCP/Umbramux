package portmgr

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type ProbeEvent struct {
	Timestamp  time.Time `json:"timestamp"`
	RemoteIP   string    `json:"remote_ip"`
	Port       int       `json:"port"`
	Protocol   string    `json:"protocol"`
	SNI        string    `json:"sni,omitempty"`
	ALPN       string    `json:"alpn,omitempty"`
	HTTPPath   string    `json:"http_path,omitempty"`
	UserAgent  string    `json:"user_agent,omitempty"`
	Status     int       `json:"status"`
	BytesRx    int64     `json:"bytes_rx"`
	SessionSec float64   `json:"session_sec,omitempty"`
	Signatures []string  `json:"signatures"`
}

type SuspectIP struct {
	IP         string    `json:"ip"`
	Hits       int       `json:"hits"`
	Ports      []int     `json:"ports"`
	SNIs       []string  `json:"snis,omitempty"`
	Signatures []string  `json:"signatures"`
	LastSeen   time.Time `json:"last_seen"`
}

type ActiveProbeAssessment struct {
	WindowHours      int            `json:"window_hours"`
	TotalConnections int            `json:"total_connections"`
	SuspiciousHits   int            `json:"suspicious_hits"`
	UniqueSuspects   int            `json:"unique_suspects"`
	IntensityScore   int            `json:"intensity_score"`
	ThreatLevel      string         `json:"threat_level"`
	ThreatLabel      string         `json:"threat_label"`
	BySignature      map[string]int `json:"by_signature"`
	TopSuspects      []SuspectIP    `json:"top_suspects,omitempty"`
	RecentEvents     []ProbeEvent   `json:"recent_events,omitempty"`
	Recommendations  []string       `json:"recommendations,omitempty"`
	LogsAvailable    bool           `json:"logs_available"`
	AnalyzedAt       time.Time      `json:"analyzed_at"`
}

func (m *Manager) AssessActiveProbes(windowHours int) ActiveProbeAssessment {
	if windowHours <= 0 {
		windowHours = 24
	}
	now := time.Now().UTC()
	cutoff := now.Add(-time.Duration(windowHours) * time.Hour)
	knownSNIs := m.collectKnownSNIs()

	res := ActiveProbeAssessment{
		WindowHours: windowHours,
		BySignature: map[string]int{
			"bare_ip_sni":    0,
			"unknown_sni":    0,
			"protocol_probe": 0,
			"burst_replay":   0,
			"panel_scan":     0,
			"scanner_ua":     0,
		},
		AnalyzedAt: now,
	}

	streamLog := filepath.Join(m.cfg.LogsDir(), "port-gateway-stream.log")
	httpLog := filepath.Join(m.cfg.LogsDir(), "port-gateway-http.log")

	var events []ProbeEvent
	if sTotal, sEvents, ok := parseStreamProbeLog(streamLog, cutoff, knownSNIs); ok {
		res.LogsAvailable = true
		res.TotalConnections += sTotal
		events = append(events, sEvents...)
	}
	if hTotal, hEvents, ok := parseHTTPProbeLog(httpLog, cutoff); ok {
		res.LogsAvailable = true
		res.TotalConnections += hTotal
		events = append(events, hEvents...)
	}

	type ipTracker struct {
		hits  int
		ports map[int]bool
		snis  map[string]bool
		sigs  map[string]bool
		times []time.Time
		last  time.Time
	}
	byIP := make(map[string]*ipTracker)

	for _, ev := range events {
		tr, ok := byIP[ev.RemoteIP]
		if !ok {
			tr = &ipTracker{
				ports: map[int]bool{},
				snis:  map[string]bool{},
				sigs:  map[string]bool{},
			}
			byIP[ev.RemoteIP] = tr
		}
		tr.hits++
		tr.ports[ev.Port] = true
		if ev.SNI != "" && ev.SNI != "-" {
			tr.snis[ev.SNI] = true
		}
		for _, sig := range ev.Signatures {
			tr.sigs[sig] = true
			res.BySignature[sig]++
		}
		tr.times = append(tr.times, ev.Timestamp)
		if ev.Timestamp.After(tr.last) {
			tr.last = ev.Timestamp
		}
	}

	for _, tr := range byIP {
		sort.Slice(tr.times, func(i, j int) bool { return tr.times[i].Before(tr.times[j]) })
		isBurst := len(tr.ports) >= 2
		if !isBurst && len(tr.times) >= 5 {
			for i := 0; i+4 < len(tr.times); i++ {
				if tr.times[i+4].Sub(tr.times[i]) <= 60*time.Second {
					isBurst = true
					break
				}
			}
		}
		if isBurst {
			tr.sigs["burst_replay"] = true
			res.BySignature["burst_replay"]++
		}
	}

	res.SuspiciousHits = len(events)
	res.UniqueSuspects = len(byIP)

	suspects := make([]SuspectIP, 0, len(byIP))
	for ip, tr := range byIP {
		ports := make([]int, 0, len(tr.ports))
		for p := range tr.ports {
			ports = append(ports, p)
		}
		sort.Ints(ports)
		snis := make([]string, 0, len(tr.snis))
		for s := range tr.snis {
			snis = append(snis, s)
		}
		sort.Strings(snis)
		sigs := make([]string, 0, len(tr.sigs))
		for sg := range tr.sigs {
			sigs = append(sigs, sg)
		}
		sort.Strings(sigs)
		suspects = append(suspects, SuspectIP{
			IP:         ip,
			Hits:       tr.hits,
			Ports:      ports,
			SNIs:       snis,
			Signatures: sigs,
			LastSeen:   tr.last,
		})
	}
	sort.Slice(suspects, func(i, j int) bool {
		if suspects[i].Hits != suspects[j].Hits {
			return suspects[i].Hits > suspects[j].Hits
		}
		return suspects[i].IP < suspects[j].IP
	})
	if len(suspects) > 10 {
		suspects = suspects[:10]
	}
	res.TopSuspects = suspects

	sort.Slice(events, func(i, j int) bool { return events[i].Timestamp.After(events[j].Timestamp) })
	if len(events) > 20 {
		events = events[:20]
	}
	res.RecentEvents = events

	score := 0
	score += minCap(res.BySignature["bare_ip_sni"]*4, 20)
	score += minCap(res.BySignature["unknown_sni"]*3, 15)
	score += minCap(res.BySignature["protocol_probe"]*10, 30)
	score += minCap(res.BySignature["burst_replay"]*18, 35)
	score += minCap(res.BySignature["panel_scan"]*8, 25)
	score += minCap(res.BySignature["scanner_ua"]*4, 15)
	if score > 100 {
		score = 100
	}
	res.IntensityScore = score

	switch {
	case score <= 15:
		res.ThreatLevel = "calm"
		res.ThreatLabel = "Calm (Green - Baseline Noise)"
	case score <= 40:
		res.ThreatLevel = "elevated"
		res.ThreatLabel = "Elevated (Yellow - Routine Scanning)"
	case score <= 70:
		res.ThreatLevel = "probed"
		res.ThreatLabel = "Probed (Orange - Active Probing Detected)"
	default:
		res.ThreatLevel = "under_probe"
		res.ThreatLabel = "Under Probe (Red - High-Intensity / Replay Probing)"
	}

	if !res.LogsAvailable {
		res.Recommendations = append(res.Recommendations, "No port-gateway probe logs detected yet; enable mux mode in the Port Manager and apply.")
	} else {
		if res.BySignature["protocol_probe"] > 0 || res.BySignature["burst_replay"] > 0 {
			res.Recommendations = append(res.Recommendations, "Protocol probing or burst replay detected: switch TCP 443 to mux mode and set default_action to silent drop or a camouflage site.")
		}
		if res.BySignature["panel_scan"] > 0 {
			res.Recommendations = append(res.Recommendations, "Admin panel path scanning detected: restrict the panel to localhost_only (127.0.0.1) or enforce source CIDR allowlists.")
		}
		if len(res.Recommendations) == 0 {
			res.Recommendations = append(res.Recommendations, "No high-risk targeted active probing observed; maintain existing camouflage and routing policies.")
		}
	}
	return res
}

func (a ActiveProbeAssessment) RenderWidget() string {
	return a.renderWidgetEN()
}

func (a ActiveProbeAssessment) RenderWidgetLang(_ string) string {
	return a.renderWidgetEN()
}

func (a ActiveProbeAssessment) renderWidgetEN() string {
	levelEN := map[string]string{
		"calm":        "Calm (Green - Baseline Noise)",
		"elevated":    "Elevated (Yellow - Light Scanning)",
		"probed":      "Probed (Orange - Active Probing)",
		"under_probe": "Under Probe (Red - High Intensity)",
	}[a.ThreatLevel]
	if levelEN == "" {
		levelEN = a.ThreatLevel
	}
	var b strings.Builder
	b.WriteString("┌────────────────────────────────────────────────────────────────┐\n")
	b.WriteString(fmt.Sprintf("│  Active Probe Watch Assessment Widget (Last %2dh)               │\n", a.WindowHours))
	b.WriteString("├────────────────────────────────────────────────────────────────┤\n")
	b.WriteString(fmt.Sprintf("│  Threat: %-36s Score: %3d / 100 │\n", levelEN, a.IntensityScore))
	b.WriteString(fmt.Sprintf("│  Total Conns: %-8d  Suspicious: %-8d  Unique IPs: %-5d│\n",
		a.TotalConnections, a.SuspiciousHits, a.UniqueSuspects))
	b.WriteString("├────────────────────────────────────────────────────────────────┤\n")
	b.WriteString("│  Probe Signature Breakdown:                                    │\n")
	b.WriteString(fmt.Sprintf("│   • Bare IP / Empty SNI   (bare_ip_sni)    : %-6d            │\n", a.BySignature["bare_ip_sni"]))
	b.WriteString(fmt.Sprintf("│   • Unknown / Spoofed SNI (unknown_sni)    : %-6d            │\n", a.BySignature["unknown_sni"]))
	b.WriteString(fmt.Sprintf("│   • Malformed Handshake   (protocol_probe) : %-6d            │\n", a.BySignature["protocol_probe"]))
	b.WriteString(fmt.Sprintf("│   • Burst / Replay Scan   (burst_replay)   : %-6d            │\n", a.BySignature["burst_replay"]))
	b.WriteString(fmt.Sprintf("│   • Panel Path Scanning   (panel_scan)     : %-6d            │\n", a.BySignature["panel_scan"]))
	b.WriteString(fmt.Sprintf("│   • Known Scanner UA      (scanner_ua)     : %-6d            │\n", a.BySignature["scanner_ua"]))
	if len(a.TopSuspects) > 0 {
		b.WriteString("├────────────────────────────────────────────────────────────────┤\n")
		b.WriteString("│  Top Suspicious Source IPs:                                    │\n")
		limit := len(a.TopSuspects)
		if limit > 5 {
			limit = 5
		}
		for i := 0; i < limit; i++ {
			s := a.TopSuspects[i]
			b.WriteString(fmt.Sprintf("│   %d. %-16s hits:%-4d ports:%-10v sigs:%s\n",
				i+1, s.IP, s.Hits, s.Ports, strings.Join(s.Signatures, ",")))
		}
	}
	b.WriteString("├────────────────────────────────────────────────────────────────┤\n")
	if !a.LogsAvailable {
		b.WriteString("│  Tip: Enable Super Port Manager mux mode on 443/80 and apply.  │\n")
	} else if a.IntensityScore >= 50 {
		b.WriteString("│  Tip: Consider mux mode + default_action=drop on TCP 443.      │\n")
	} else {
		b.WriteString("│  Tip: No critical targeted probing detected; keep OPSEC clean. │\n")
	}
	b.WriteString("└────────────────────────────────────────────────────────────────┘\n")
	return b.String()
}

func (m *Manager) collectKnownSNIs() map[string]bool {
	known := map[string]bool{}
	add := func(s string) {
		d := strings.ToLower(strings.TrimSpace(s))
		if d != "" && d != "-" && net.ParseIP(d) == nil {
			known[d] = true
		}
	}
	for _, p := range m.store.ListPortPolicies() {
		for _, r := range p.Rules {
			add(r.SNI)
			add(r.HTTPHost)
		}
	}
	for _, r := range m.store.ListMidNginxRoutes() {
		add(r.Domain)
	}
	for _, r := range m.store.ListSNIRoutes() {
		add(r.Domain)
	}
	for _, c := range m.store.ListCertificates() {
		add(c.Domain)
		for _, san := range c.SANs {
			add(san)
		}
	}
	for _, n := range m.store.ListNodes() {
		add(n.SNI)
	}
	add(m.cfg.Snapshot().PanelTLSDomain)
	return known
}

func isKnownSNI(sni string, knownSNIs map[string]bool) bool {
	if knownSNIs[sni] {
		return true
	}
	for pat := range knownSNIs {
		if (strings.HasPrefix(pat, "*.") || strings.HasPrefix(pat, "**.")) && matchDomainPattern(pat, sni) {
			return true
		}
	}
	return false
}

func parseStreamProbeLog(path string, cutoff time.Time, knownSNIs map[string]bool) (int, []ProbeEvent, bool) {
	f, err := os.Open(path)
	if err != nil {
		return 0, nil, false
	}
	defer f.Close()

	total := 0
	var events []ProbeEvent
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 512*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}

		parts := strings.Split(line, "|")
		if len(parts) < 11 {
			continue
		}
		ts, err := time.Parse(time.RFC3339, strings.TrimSpace(parts[0]))
		if err != nil {
			continue
		}
		if ts.Before(cutoff) {
			continue
		}
		ip := normalizeIP(parts[1])
		if isLocalIP(ip) {
			continue
		}
		total++

		port, _ := strconv.Atoi(strings.TrimSpace(parts[2]))
		proto := strings.ToLower(strings.TrimSpace(parts[3]))
		sni := strings.ToLower(strings.TrimSpace(parts[4]))
		alpn := strings.TrimSpace(parts[5])
		status, _ := strconv.Atoi(strings.TrimSpace(parts[6]))
		bytesRx, _ := strconv.ParseInt(strings.TrimSpace(parts[7]), 10, 64)
		sessSec, _ := strconv.ParseFloat(strings.TrimSpace(parts[9]), 64)

		var sigs []string
		isEmptySNI := (sni == "" || sni == "-")
		if proto == "tcp" && (isEmptySNI || net.ParseIP(sni) != nil) {
			sigs = append(sigs, "bare_ip_sni")
		} else if proto == "tcp" && len(knownSNIs) > 0 && !isKnownSNI(sni, knownSNIs) {
			sigs = append(sigs, "unknown_sni")
		}

		if proto == "tcp" && (status >= 400 || (port == 443 && isEmptySNI && (alpn == "" || alpn == "-") && bytesRx > 0 && bytesRx < 512 && sessSec < 1.5)) {
			sigs = append(sigs, "protocol_probe")
		}

		if len(sigs) > 0 {
			events = append(events, ProbeEvent{
				Timestamp:  ts,
				RemoteIP:   ip,
				Port:       port,
				Protocol:   proto,
				SNI:        sni,
				ALPN:       alpn,
				Status:     status,
				BytesRx:    bytesRx,
				SessionSec: sessSec,
				Signatures: sigs,
			})
		}
	}
	return total, events, true
}

func parseHTTPProbeLog(path string, cutoff time.Time) (int, []ProbeEvent, bool) {
	f, err := os.Open(path)
	if err != nil {
		return 0, nil, false
	}
	defer f.Close()

	total := 0
	var events []ProbeEvent
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 512*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}

		parts := strings.Split(line, "|")
		if len(parts) < 9 {
			continue
		}
		ts, err := time.Parse(time.RFC3339, strings.TrimSpace(parts[0]))
		if err != nil || ts.Before(cutoff) {
			continue
		}
		ip := normalizeIP(parts[1])
		if isLocalIP(ip) {
			continue
		}
		total++

		port, _ := strconv.Atoi(strings.TrimSpace(parts[2]))
		host := strings.ToLower(strings.TrimSpace(parts[3]))
		uri := strings.ToLower(strings.TrimSpace(parts[5]))
		status, _ := strconv.Atoi(strings.TrimSpace(parts[6]))
		ua := strings.TrimSpace(parts[8])
		uaLow := strings.ToLower(ua)

		var sigs []string
		if isSensitivePanelPath(uri) {
			sigs = append(sigs, "panel_scan")
		}
		if isKnownScannerUA(uaLow) {
			sigs = append(sigs, "scanner_ua")
		}
		if net.ParseIP(host) != nil && (status == 400 || status == 404 || status == 444) {
			sigs = append(sigs, "bare_ip_sni")
		}
		if len(sigs) > 0 {
			events = append(events, ProbeEvent{
				Timestamp:  ts,
				RemoteIP:   ip,
				Port:       port,
				Protocol:   "http",
				SNI:        host,
				HTTPPath:   uri,
				UserAgent:  ua,
				Status:     status,
				Signatures: sigs,
			})
		}
	}
	return total, events, true
}

func isSensitivePanelPath(uri string) bool {
	markers := []string{
		"/xui", "/x-ui", "/3x-ui", "/login", "/admin", "/api/v1",
		"/.env", "/.git", "/wp-login", "/phpmyadmin", "/manager", "/console", "/actuator",
	}
	for _, mk := range markers {
		if strings.Contains(uri, mk) {
			return true
		}
	}
	return false
}

func isKnownScannerUA(uaLow string) bool {
	markers := []string{
		"zgrab", "censys", "shodan", "masscan", "nuclei", "nikto", "nmap",
		"sqlmap", "l9explore", "palo alto", "expanse", "python-requests", "go-http-client",
	}
	for _, mk := range markers {
		if strings.Contains(uaLow, mk) {
			return true
		}
	}
	return false
}

func normalizeIP(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "::ffff:")
	if ip := net.ParseIP(s); ip != nil {
		return ip.String()
	}
	return s
}

func isLocalIP(raw string) bool {
	ip := net.ParseIP(raw)
	if ip == nil {
		return false
	}
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified()
}

func minCap(v, capVal int) int {
	if v > capVal {
		return capVal
	}
	return v
}
