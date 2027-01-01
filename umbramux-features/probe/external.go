package probe

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/docker"
	"github.com/umbramux/umbramux/umbramux-core/netutil"
)

type ExternalProbeRequest struct {
	Target          string   `json:"target"`
	Type            string   `json:"type"`
	Port            int      `json:"port,omitempty"`
	Countries       []string `json:"countries,omitempty"`
	IncludeChina    bool     `json:"include_china,omitempty"`
	ConfirmedRisk   bool     `json:"confirm_risk,omitempty"`
	GlobalpingToken string   `json:"-"`
	Lang            string   `json:"-"`
}

type ExternalProbeNode struct {
	Country   string  `json:"country"`
	City      string  `json:"city,omitempty"`
	Network   string  `json:"network,omitempty"`
	Reachable bool    `json:"reachable"`
	AvgRTTMs  float64 `json:"avg_rtt_ms"`
	LossPct   float64 `json:"loss_pct"`
	RawOutput string  `json:"raw_output,omitempty"`
}

type ExternalProbeReport struct {
	Target         string              `json:"target"`
	Type           string              `json:"type"`
	Port           int                 `json:"port,omitempty"`
	Provider       string              `json:"provider"`
	FallbackUsed   bool                `json:"fallback_used"`
	TotalNodes     int                 `json:"total_nodes"`
	ReachableNodes int                 `json:"reachable_nodes"`
	AvgRTTMs       float64             `json:"avg_rtt_ms"`
	MinRTTMs       float64             `json:"min_rtt_ms"`
	MaxRTTMs       float64             `json:"max_rtt_ms"`
	AvgLossPct     float64             `json:"avg_loss_pct"`
	FastestNode    string              `json:"fastest_node,omitempty"`
	Verdict        string              `json:"verdict,omitempty"`
	VerdictLabel   string              `json:"verdict_label,omitempty"`
	Nodes          []ExternalProbeNode `json:"nodes"`
	Warning        string              `json:"warning,omitempty"`
	Disclaimer     string              `json:"disclaimer"`
	Error          string              `json:"error,omitempty"`
	ErrorCode      string              `json:"error_code,omitempty"`
	CheckedAt      string              `json:"checked_at"`
}

type externalProbeEndpoints struct {
	GlobalpingBase string
	CheckHostBase  string
	PollInterval   time.Duration
}

func defaultExternalEndpoints() externalProbeEndpoints {
	return externalProbeEndpoints{
		GlobalpingBase: "https://api.globalping.io",
		CheckHostBase:  "https://check-host.net",
		PollInterval:   700 * time.Millisecond,
	}
}

func RunExternalProbe(ctx context.Context, req ExternalProbeRequest) (ExternalProbeReport, error) {
	return runExternalProbeWithEndpoints(ctx, req, defaultExternalEndpoints())
}

func runExternalProbeWithEndpoints(ctx context.Context, req ExternalProbeRequest, ep externalProbeEndpoints) (ExternalProbeReport, error) {
	lang := req.Lang
	rep := ExternalProbeReport{
		Target:     strings.TrimSpace(req.Target),
		Type:       strings.ToLower(strings.TrimSpace(req.Type)),
		Port:       req.Port,
		Disclaimer: Disclaimer(lang),
		CheckedAt:  time.Now().UTC().Format(time.RFC3339),
	}
	if rep.Type == "" {
		rep.Type = "ping"
	}
	if rep.Target == "" {
		rep.Target = netutil.DetectPublicIP(ctx)
	}
	if rep.Target == "" {
		rep.Verdict = "bad"
		rep.ErrorCode = "MISSING_TARGET"
		rep.Error = "unable to determine target IP or hostname"
		return rep, fmt.Errorf("%s", rep.Error)
	}

	if req.IncludeChina && !req.ConfirmedRisk {
		rep.Verdict = "bad"
		rep.ErrorCode = "RISK_CONFIRMATION_REQUIRED"
		rep.Error = "⚠️ Safety gate: China probe selection requires explicit risk confirmation (confirm_risk=true)."
		return rep, fmt.Errorf("explicit risk confirmation required for China external probes")
	}

	countries := req.Countries
	if len(countries) == 0 {
		if req.IncludeChina {
			countries = []string{"CN", "HK"}
			rep.Warning = "⚠️ Note: Free community probes inside Mainland China are sparse and may go offline or drop packets at any time."
		} else {

			countries = []string{"TW", "HK", "JP", "SG", "KR", "US", "DE", "GB"}
		}
	}

	gpRep, gpErr := queryGlobalping(ctx, ep, rep.Target, rep.Type, req.Port, countries, req.GlobalpingToken, lang)
	if gpErr == nil && len(gpRep.Nodes) > 0 {
		gpRep.Warning = rep.Warning
		finalizeExternalProbeSummary(&gpRep, lang)
		return gpRep, nil
	}

	if rep.Type == "ping" || rep.Type == "tcp" {
		chRep, chErr := queryCheckHost(ctx, ep, rep.Target, rep.Type, req.Port, lang)
		if chErr == nil && len(chRep.Nodes) > 0 {
			chRep.FallbackUsed = true
			var warns []string
			if rep.Warning != "" {
				warns = append(warns, rep.Warning)
			}
			if gpErr != nil {
				warns = append(warns, fmt.Sprintf("Globalping unavailable (%v); automatically switched to check-host.net fallback.", gpErr))
			}
			if req.IncludeChina {
				warns = append(warns, "check-host.net fallback uses general global nodes and cannot guarantee Mainland China locations.")
			}
			chRep.Warning = strings.Join(warns, " ")
			finalizeExternalProbeSummary(&chRep, lang)
			return chRep, nil
		}
		if chErr != nil && gpErr != nil {
			rep.Provider = "globalping + check-host.net"
			rep.Verdict = "bad"
			rep.ErrorCode = "EXTERNAL_PROBE_UNAVAILABLE"
			rep.Error = fmt.Sprintf("all free external probe providers unavailable (globalping: %v; check-host: %v)", gpErr, chErr)
			return rep, fmt.Errorf("%s", rep.Error)
		}
	}

	rep.Provider = "globalping.io"
	rep.Verdict = "bad"
	if gpErr != nil {
		rep.ErrorCode = "EXTERNAL_PROBE_UNAVAILABLE"
		rep.Error = fmt.Sprintf("Globalping free API unavailable (%v); please retry later", gpErr)
		return rep, gpErr
	}
	rep.ErrorCode = "NO_PROBE_RESULTS"
	rep.Error = "no probes returned results (free upstream may be temporarily busy)"
	return rep, fmt.Errorf("%s", rep.Error)
}

func queryGlobalping(ctx context.Context, ep externalProbeEndpoints, target, kind string, port int, countries []string, token, lang string) (ExternalProbeReport, error) {
	rep := ExternalProbeReport{
		Target:     target,
		Type:       kind,
		Port:       port,
		Provider:   "globalping.io",
		Disclaimer: Disclaimer(lang),
		CheckedAt:  time.Now().UTC().Format(time.RFC3339),
	}
	var locs []map[string]any
	for _, c := range countries {
		c = strings.ToUpper(strings.TrimSpace(c))
		if c != "" {
			locs = append(locs, map[string]any{"country": c, "limit": 1})
		}
	}
	gpType := kind
	opts := map[string]any{}
	switch kind {
	case "ping":
		gpType = "ping"
		opts["packets"] = 3
	case "tcp":
		gpType = "traceroute"
		opts["protocol"] = "TCP"
		if port <= 0 {
			port = 443
		}
		opts["port"] = port
	case "mtr":
		gpType = "mtr"
		opts["packets"] = 3
		if port > 0 {
			opts["protocol"] = "TCP"
			opts["port"] = port
		}
	default:
		gpType = "ping"
		opts["packets"] = 3
	}

	bodyMap := map[string]any{
		"type":               gpType,
		"target":             target,
		"locations":          locs,
		"measurementOptions": opts,
	}
	rawBody, _ := json.Marshal(bodyMap)

	client := &http.Client{Timeout: 8 * time.Second}
	postURL := strings.TrimRight(ep.GlobalpingBase, "/") + "/v1/measurements"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, postURL, bytes.NewReader(rawBody))
	if err != nil {
		return rep, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "umbramux/"+config.Version)
	if strings.TrimSpace(token) != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(token))
	}
	resp, err := client.Do(req)
	if err != nil {
		return rep, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted && resp.StatusCode != http.StatusOK {
		return rep, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil || created.ID == "" {
		return rep, fmt.Errorf("invalid measurement creation response")
	}

	pollInterval := ep.PollInterval
	if pollInterval <= 0 {
		pollInterval = 700 * time.Millisecond
	}
	getURL := strings.TrimRight(ep.GlobalpingBase, "/") + "/v1/measurements/" + created.ID
	deadline := time.Now().Add(14 * time.Second)

	type gpMeasurement struct {
		Status  string `json:"status"`
		Results []struct {
			Probe struct {
				Country string `json:"country"`
				City    string `json:"city"`
				Network string `json:"network"`
			} `json:"probe"`
			Result struct {
				Status          string `json:"status"`
				RawOutput       string `json:"rawOutput"`
				ResolvedAddress string `json:"resolvedAddress"`
				Stats           struct {
					Avg  float64 `json:"avg"`
					Loss float64 `json:"loss"`
				} `json:"stats"`
				Hops []struct {
					ResolvedAddress  string `json:"resolvedAddress"`
					ResolvedHostname string `json:"resolvedHostname"`
					Stats            struct {
						Avg  float64 `json:"avg"`
						Loss float64 `json:"loss"`
					} `json:"stats"`
					Timings []struct {
						RTT float64 `json:"rtt"`
					} `json:"timings"`
				} `json:"hops"`
			} `json:"result"`
		} `json:"results"`
	}
	var gpResult gpMeasurement

	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return rep, ctx.Err()
		case <-time.After(pollInterval):
		}
		gReq, err := http.NewRequestWithContext(ctx, http.MethodGet, getURL, nil)
		if err != nil {
			return rep, err
		}
		gReq.Header.Set("Accept", "application/json")
		gReq.Header.Set("User-Agent", "umbramux/"+config.Version)
		if strings.TrimSpace(token) != "" {
			gReq.Header.Set("Authorization", "Bearer "+strings.TrimSpace(token))
		}
		gResp, err := client.Do(gReq)
		if err != nil {
			continue
		}
		if gResp.StatusCode != http.StatusOK {
			gResp.Body.Close()
			continue
		}
		var attempt gpMeasurement
		decErr := json.NewDecoder(gResp.Body).Decode(&attempt)
		gResp.Body.Close()
		if decErr != nil {
			continue
		}
		gpResult = attempt
		if gpResult.Status == "finished" {
			break
		}
	}

	for _, r := range gpResult.Results {
		node := ExternalProbeNode{
			Country:   r.Probe.Country,
			City:      r.Probe.City,
			Network:   r.Probe.Network,
			AvgRTTMs:  round2(r.Result.Stats.Avg),
			LossPct:   round2(r.Result.Stats.Loss),
			RawOutput: strings.TrimSpace(r.Result.RawOutput),
		}
		if gpType == "ping" {
			node.Reachable = r.Result.Status == "finished" && r.Result.Stats.Loss < 100 && (r.Result.Stats.Avg > 0 || strings.Contains(strings.ToLower(node.RawOutput), "ttl="))
		} else {

			targetIP := strings.TrimSpace(r.Result.ResolvedAddress)
			if targetIP == "" && net.ParseIP(target) != nil {
				targetIP = target
			}
			for i := len(r.Result.Hops) - 1; i >= 0; i-- {
				h := r.Result.Hops[i]
				if !matchDestinationHop(h.ResolvedAddress, h.ResolvedHostname, target, targetIP) {
					continue
				}
				var hopRTT float64
				if h.Stats.Avg > 0 {
					hopRTT = h.Stats.Avg
				} else {
					for _, t := range h.Timings {
						if t.RTT > 0 {
							hopRTT = t.RTT
							break
						}
					}
				}
				if hopRTT > 0 && h.Stats.Loss < 100 {
					node.Reachable = true
					if node.AvgRTTMs == 0 {
						node.AvgRTTMs = round2(hopRTT)
					}
					if h.Stats.Loss > 0 && node.LossPct == 0 {
						node.LossPct = round2(h.Stats.Loss)
					}
				}
				break
			}
		}
		if !node.Reachable && node.LossPct == 0 {
			node.LossPct = 100
		}
		rep.Nodes = append(rep.Nodes, node)
		if node.Reachable {
			rep.ReachableNodes++
		}
	}
	rep.TotalNodes = len(rep.Nodes)
	if rep.TotalNodes == 0 {
		return rep, fmt.Errorf("empty measurement results")
	}
	return rep, nil
}

func matchDestinationHop(hopAddr, hopHost, target, targetIP string) bool {
	hopAddr = strings.TrimSpace(hopAddr)
	hopHost = strings.TrimSuffix(strings.TrimSpace(hopHost), ".")
	cleanTarget := strings.TrimSuffix(strings.TrimSpace(target), ".")
	if hopAddr != "" && (strings.EqualFold(hopAddr, cleanTarget) || (targetIP != "" && strings.EqualFold(hopAddr, targetIP))) {
		return true
	}
	if hopHost != "" && strings.EqualFold(hopHost, cleanTarget) {
		return true
	}
	return false
}

func queryCheckHost(ctx context.Context, ep externalProbeEndpoints, target, kind string, port int, lang string) (ExternalProbeReport, error) {
	rep := ExternalProbeReport{
		Target:     target,
		Type:       kind,
		Port:       port,
		Provider:   "check-host.net",
		Disclaimer: Disclaimer(lang),
		CheckedAt:  time.Now().UTC().Format(time.RFC3339),
	}
	hostArg := target
	endpoint := "/check-ping"
	if kind == "tcp" {
		endpoint = "/check-tcp"
		if port <= 0 {
			port = 443
		}
		hostArg = net.JoinHostPort(target, fmt.Sprintf("%d", port))
	}
	client := &http.Client{Timeout: 8 * time.Second}
	initURL := fmt.Sprintf("%s%s?host=%s&max_nodes=5", strings.TrimRight(ep.CheckHostBase, "/"), endpoint, url.QueryEscape(hostArg))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, initURL, nil)
	if err != nil {
		return rep, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "umbramux/"+config.Version)
	resp, err := client.Do(req)
	if err != nil {
		return rep, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return rep, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var initPayload struct {
		OK        int              `json:"ok"`
		RequestID string           `json:"request_id"`
		Nodes     map[string][]any `json:"nodes"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&initPayload); err != nil || initPayload.RequestID == "" {
		return rep, fmt.Errorf("invalid check-host init response")
	}

	pollInterval := ep.PollInterval
	if pollInterval <= 0 {
		pollInterval = 900 * time.Millisecond
	}
	resURL := fmt.Sprintf("%s/check-result/%s", strings.TrimRight(ep.CheckHostBase, "/"), url.PathEscape(initPayload.RequestID))

	var results map[string]json.RawMessage
	for attempt := 0; attempt < 6; attempt++ {
		select {
		case <-ctx.Done():
			return rep, ctx.Err()
		case <-time.After(pollInterval):
		}
		gReq, err := http.NewRequestWithContext(ctx, http.MethodGet, resURL, nil)
		if err != nil {
			return rep, err
		}
		gReq.Header.Set("Accept", "application/json")
		gReq.Header.Set("User-Agent", "umbramux/"+config.Version)
		gResp, err := client.Do(gReq)
		if err != nil {
			continue
		}
		if gResp.StatusCode != http.StatusOK {
			gResp.Body.Close()
			continue
		}
		attemptResults := map[string]json.RawMessage{}
		decErr := json.NewDecoder(gResp.Body).Decode(&attemptResults)
		gResp.Body.Close()
		if decErr != nil {
			continue
		}
		results = attemptResults

		doneCount := 0
		for _, v := range results {
			if len(v) > 0 && string(v) != "null" {
				doneCount++
			}
		}
		if doneCount > 0 && doneCount >= len(initPayload.Nodes) {
			break
		}
	}

	for nodeKey, rawVal := range results {
		if len(rawVal) == 0 || string(rawVal) == "null" {
			continue
		}
		country, city := parseCheckHostMeta(initPayload.Nodes[nodeKey], nodeKey)
		node := ExternalProbeNode{Country: country, City: city}
		if kind == "tcp" {

			var tcpItems []struct {
				Time  float64 `json:"time"`
				Error string  `json:"error"`
			}
			if json.Unmarshal(rawVal, &tcpItems) == nil && len(tcpItems) > 0 && tcpItems[0].Error == "" && tcpItems[0].Time > 0 {
				node.Reachable = true
				node.AvgRTTMs = round2(tcpItems[0].Time * 1000)
			}
		} else {

			var outer [][][]any
			if json.Unmarshal(rawVal, &outer) == nil && len(outer) > 0 {
				var sum float64
				var okCnt, totalCnt int
				for _, entry := range outer[0] {
					totalCnt++
					if len(entry) >= 2 {
						if st, _ := entry[0].(string); strings.EqualFold(st, "OK") {
							okCnt++
							if rttSec, ok := entry[1].(float64); ok {
								sum += rttSec * 1000
							}
						}
					}
				}
				if okCnt > 0 {
					node.Reachable = true
					node.AvgRTTMs = round2(sum / float64(okCnt))
				}
				if totalCnt > 0 {
					node.LossPct = round2(float64(totalCnt-okCnt) * 100 / float64(totalCnt))
				}
			}
		}
		if !node.Reachable && node.LossPct == 0 {
			node.LossPct = 100
		}
		rep.Nodes = append(rep.Nodes, node)
		if node.Reachable {
			rep.ReachableNodes++
		}
	}
	rep.TotalNodes = len(rep.Nodes)
	if rep.TotalNodes == 0 {
		return rep, fmt.Errorf("check-host returned no completed nodes")
	}
	return rep, nil
}

func parseCheckHostMeta(meta []any, fallbackKey string) (country, city string) {
	if len(meta) >= 3 {
		if c, ok := meta[0].(string); ok {
			country = strings.ToUpper(c)
		}
		if ct, ok := meta[2].(string); ok {
			city = ct
		}
		return country, city
	}
	prefix := strings.Split(fallbackKey, ".")[0]
	if len(prefix) >= 2 {
		return strings.ToUpper(prefix[:2]), fallbackKey
	}
	return "GL", fallbackKey
}

func finalizeExternalProbeSummary(rep *ExternalProbeReport, lang string) {
	if rep == nil || len(rep.Nodes) == 0 {
		return
	}
	sort.SliceStable(rep.Nodes, func(i, j int) bool {
		a, b := rep.Nodes[i], rep.Nodes[j]
		if a.Reachable != b.Reachable {
			return a.Reachable
		}
		if a.AvgRTTMs == 0 && b.AvgRTTMs > 0 {
			return false
		}
		if b.AvgRTTMs == 0 && a.AvgRTTMs > 0 {
			return true
		}
		return a.AvgRTTMs < b.AvgRTTMs
	})

	var sumRTT, sumLoss float64
	var rttCount int
	var minRTT, maxRTT float64
	fastestLabel := ""
	reachable := 0
	for _, n := range rep.Nodes {
		sumLoss += n.LossPct
		if n.Reachable {
			reachable++
			if n.AvgRTTMs > 0 {
				sumRTT += n.AvgRTTMs
				rttCount++
				if minRTT == 0 || n.AvgRTTMs < minRTT {
					minRTT = n.AvgRTTMs
					loc := strings.TrimSpace(n.Country + " " + n.City)
					fastestLabel = fmt.Sprintf("%s (%.1f ms)", loc, n.AvgRTTMs)
				}
				if n.AvgRTTMs > maxRTT {
					maxRTT = n.AvgRTTMs
				}
			}
		}
	}
	rep.TotalNodes = len(rep.Nodes)
	rep.ReachableNodes = reachable
	rep.AvgLossPct = round2(sumLoss / float64(len(rep.Nodes)))
	if rttCount > 0 {
		rep.AvgRTTMs = round2(sumRTT / float64(rttCount))
		rep.MinRTTMs = round2(minRTT)
		rep.MaxRTTMs = round2(maxRTT)
	}
	rep.FastestNode = fastestLabel

	ratio := float64(reachable) / float64(len(rep.Nodes))
	switch {
	case reachable == 0:
		rep.Verdict = "bad"
		if rep.Type == "tcp" {
			rep.VerdictLabel = fmt.Sprintf("Unreachable (0/%d global probes reached TCP %d; check firewall/listener)", rep.TotalNodes, rep.Port)
		} else {
			rep.VerdictLabel = fmt.Sprintf("Unreachable (0/%d global probes responded; host may be offline or dropping ICMP)", rep.TotalNodes)
		}
	case ratio >= 0.8 && rep.AvgLossPct <= 5:
		rep.Verdict = "good"
		rep.VerdictLabel = fmt.Sprintf("Healthy Global Reachability (%d/%d reachable, fastest %s, avg %.1f ms, loss %.1f%%; overseas view only)", reachable, rep.TotalNodes, fastestLabel, rep.AvgRTTMs, rep.AvgLossPct)
	default:
		rep.Verdict = "warn"
		rep.VerdictLabel = fmt.Sprintf("Partial / Degraded (%d/%d reachable, avg %.1f ms, loss %.1f%%)", reachable, rep.TotalNodes, rep.AvgRTTMs, rep.AvgLossPct)
	}
}

type CarrierRouteResult struct {
	Carrier       string   `json:"carrier"`
	City          string   `json:"city,omitempty"`
	ReferenceIP   string   `json:"reference_ip"`
	Success       bool     `json:"success"`
	BackboneClass string   `json:"backbone_class"`
	HopCount      int      `json:"hop_count"`
	AvgRTTMs      float64  `json:"avg_rtt_ms,omitempty"`
	DetectedASNs  []string `json:"detected_asns,omitempty"`
	KeyHops       []string `json:"key_hops,omitempty"`
	Error         string   `json:"error,omitempty"`
	RawSummary    string   `json:"raw_summary,omitempty"`
}

type NextTraceReport struct {
	Success      bool                 `json:"success"`
	Verdict      string               `json:"verdict,omitempty"`
	VerdictLabel string               `json:"verdict_label,omitempty"`
	Tool         string               `json:"tool"`
	Routes       []CarrierRouteResult `json:"routes"`
	Warning      string               `json:"warning"`
	Disclaimer   string               `json:"disclaimer"`
	Error        string               `json:"error,omitempty"`
	ErrorCode    string               `json:"error_code,omitempty"`
	CheckedAt    string               `json:"checked_at"`
}

var reHopRTT = regexp.MustCompile(`(\d+(?:\.\d+)?)\s*ms`)

func RunNextTraceChinaReturn(ctx context.Context, runner docker.Runner, dockerBin string, confirmedRisk bool, lang string) (NextTraceReport, error) {
	rep := NextTraceReport{
		Warning:    "⚠️ High OPSEC Risk: Running return-route traceroutes from an overseas VPS toward China emits TTL probes into Chinese backbone routers. Use only during initial VPS vetting.",
		Disclaimer: Disclaimer(lang),
		CheckedAt:  time.Now().UTC().Format(time.RFC3339),
	}
	if !confirmedRisk {
		rep.Verdict = "failed"
		rep.ErrorCode = "RISK_CONFIRMATION_REQUIRED"
		rep.Error = "explicit risk confirmation required (confirm_risk=true) before running China return traceroute"
		return rep, fmt.Errorf("%s", rep.Error)
	}
	if runner == nil {
		runner = docker.ExecRunner{}
	}
	if dockerBin == "" {
		dockerBin = "docker"
	}

	targets := []struct {
		carrier string
		city    string
		ip      string
	}{
		{"China Telecom (CT)", "Guangzhou CT Unicast", "202.96.128.86"},
		{"China Unicom (CU)", "Shanghai CU Unicast", "210.22.97.1"},
		{"China Mobile (CM)", "Shanghai CM Unicast", "211.136.112.50"},
	}

	toolKind := "docker-alpine-traceroute"
	switch {
	case hasBinary("nexttrace"):
		toolKind = "host-nexttrace"
		rep.Tool = "host:nexttrace"
	case hasBinary("traceroute"):
		toolKind = "host-traceroute"
		rep.Tool = "host:traceroute"
	case hasBinary("tracepath"):
		toolKind = "host-tracepath"
		rep.Tool = "host:tracepath"
	default:
		rep.Tool = "docker:alpine:3.20 (traceroute)"
	}

	results := make([]CarrierRouteResult, len(targets))
	var wg sync.WaitGroup
	for i, t := range targets {
		wg.Add(1)
		go func(idx int, carrier, city, ip string) {
			defer wg.Done()
			tCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
			defer cancel()
			var out string
			var err error
			switch toolKind {
			case "host-nexttrace":
				out, err = runner.Run(tCtx, "", "nexttrace", "--raw", "--no-rdns", "-q", "1", ip)
			case "host-traceroute":
				out, err = runner.Run(tCtx, "", "traceroute", "-n", "-q", "1", "-w", "2", "-m", "20", ip)
			case "host-tracepath":
				out, err = runner.Run(tCtx, "", "tracepath", "-n", "-m", "20", ip)
			default:
				out, err = runner.Run(tCtx, "", dockerBin, "run", "--rm", "--net=host", "alpine:3.20", "traceroute", "-n", "-q", "1", "-w", "2", "-m", "20", ip)
			}
			results[idx] = buildCarrierRouteResult(tCtx, carrier, city, ip, out, err)
		}(i, t.carrier, t.city, t.ip)
	}
	wg.Wait()

	rep.Routes = results
	okCount := 0
	premiumCount := 0
	var summaryParts []string
	for _, r := range results {
		if r.Success {
			okCount++
			if strings.Contains(r.BackboneClass, "CN2") || strings.Contains(r.BackboneClass, "9929") || strings.Contains(r.BackboneClass, "CMIN2") {
				premiumCount++
			}
			summaryParts = append(summaryParts, fmt.Sprintf("%s: %s", r.Carrier, r.BackboneClass))
		}
	}

	rep.Success = okCount > 0
	switch {
	case okCount == 0:
		rep.Verdict = "failed"
		rep.ErrorCode = "NEXTTRACE_ALL_FAILED"
		rep.Error = "All 3 carrier return traceroutes failed (host traceroute/nexttrace missing or Docker pull blocked)"
		rep.VerdictLabel = rep.Error
	case premiumCount > 0:
		rep.Verdict = "good"
		rep.VerdictLabel = fmt.Sprintf("Premium China return route detected (%d/3 succeeded, %d optimized)", okCount, premiumCount)
	default:
		rep.Verdict = "normal"
		rep.VerdictLabel = fmt.Sprintf("Return route trace completed (%d/3 succeeded; standard international/backbone routes)", okCount)
	}
	return rep, nil
}

func hasBinary(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

func isDockerHardFailure(raw string) bool {
	low := strings.ToLower(raw)
	return strings.Contains(low, "error response from daemon") ||
		strings.Contains(low, "error from registry") ||
		strings.Contains(low, "pull access denied") ||
		strings.Contains(low, "manifest unknown") ||
		strings.Contains(low, "cannot connect to the docker daemon") ||
		strings.Contains(low, "executable file not found") ||
		strings.Contains(low, "command not found") ||
		strings.Contains(low, "operation not permitted") ||
		strings.Contains(low, "permission denied")
}

func buildCarrierRouteResult(ctx context.Context, carrier, city, refIP, raw string, runErr error) CarrierRouteResult {
	res := ClassifyReturnRoute(carrier, refIP, raw)
	res.City = city

	if isDockerHardFailure(raw) || (runErr != nil && res.HopCount == 0) {
		res.Success = false
		res.HopCount = 0
		res.KeyHops = nil
		res.AvgRTTMs = 0
		res.BackboneClass = "Probe Failed (Traceroute Execution Error)"
		if runErr != nil {
			res.Error = runErr.Error()
		} else {
			res.Error = "traceroute tool or Docker image error"
		}
		return res
	}
	if res.HopCount == 0 {
		res.Success = false
		res.BackboneClass = "No Valid Hops (Timed Out or Filtered)"
		res.Error = "0 hops captured"
		return res
	}

	allHops, _ := extractTracerouteHops(refIP, raw)
	asns := enrichHopASNs(ctx, allHops, raw)
	if len(asns) > 0 {
		res.DetectedASNs = asns

		recheck := ClassifyReturnRoute(carrier, refIP, raw+"\n"+strings.Join(asns, " "))
		res.BackboneClass = recheck.BackboneClass
	}
	res.Success = true
	return res
}

func enrichHopASNs(ctx context.Context, hops []string, raw string) []string {
	if len(hops) == 0 {
		return nil
	}

	reAS := regexp.MustCompile(`(?i)\bAS(\d{2,7})\b`)
	seenAS := map[string]bool{}
	var out []string
	for _, m := range reAS.FindAllStringSubmatch(raw, -1) {
		tag := "AS" + m[1]
		if !seenAS[tag] {
			seenAS[tag] = true
			out = append(out, tag)
		}
	}
	if len(out) > 0 {
		return out
	}

	lookupCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var (
		mu sync.Mutex
		wg sync.WaitGroup
	)
	checked := 0

	for i := len(hops) - 1; i >= 0; i-- {
		ip := net.ParseIP(hops[i])
		if ip == nil || ip.IsPrivate() || ip.IsLoopback() || ip.To4() == nil {
			continue
		}
		if checked >= 12 {
			break
		}
		checked++
		wg.Add(1)
		go func(v4 net.IP) {
			defer wg.Done()
			q := fmt.Sprintf("%d.%d.%d.%d.origin.asn.cymru.com", v4[3], v4[2], v4[1], v4[0])
			txts, err := net.DefaultResolver.LookupTXT(lookupCtx, q)
			if err != nil || len(txts) == 0 {
				return
			}
			first := strings.TrimSpace(strings.Split(txts[0], "|")[0])
			for _, field := range strings.Fields(first) {
				if _, nErr := strconv.Atoi(field); nErr == nil {
					tag := "AS" + field
					mu.Lock()
					if !seenAS[tag] {
						seenAS[tag] = true
						out = append(out, tag)
					}
					mu.Unlock()
					break
				}
			}
		}(ip.To4())
	}
	wg.Wait()
	return out
}

var reIPv4Token = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)

func extractTracerouteHops(refIP, raw string) ([]string, float64) {
	seen := map[string]bool{}
	var hops []string
	var lastRTT float64
	for _, line := range strings.Split(raw, "\n") {
		trim := strings.TrimSpace(line)
		lowLine := strings.ToLower(trim)

		if strings.HasPrefix(lowLine, "traceroute to ") ||
			strings.HasPrefix(lowLine, "nexttrace ") ||
			strings.Contains(lowLine, "[localhost]") {
			continue
		}
		for _, m := range reIPv4Token.FindAllString(trim, -1) {
			if seen[m] {
				continue
			}

			if m == refIP && len(hops) == 0 && !strings.Contains(trim, "ms") {
				continue
			}
			seen[m] = true
			hops = append(hops, m)
		}
		if rm := reHopRTT.FindStringSubmatch(trim); len(rm) == 2 {
			if v, err := strconv.ParseFloat(rm[1], 64); err == nil && v > 0 {
				lastRTT = v
			}
		}
	}
	return hops, lastRTT
}

func ClassifyReturnRoute(carrier, refIP, raw string) CarrierRouteResult {
	res := CarrierRouteResult{
		Carrier:       carrier,
		ReferenceIP:   refIP,
		BackboneClass: "Standard International / Unknown Backbone",
	}
	hops, lastRTT := extractTracerouteHops(refIP, raw)
	res.HopCount = len(hops)
	if lastRTT > 0 {
		res.AvgRTTMs = round2(lastRTT)
	}

	low := strings.ToLower(raw)
	switch {
	case hasPrefixAny(hops, "59.43.") || strings.Contains(low, "as4809"):
		res.BackboneClass = "CT CN2 GIA / GT (AS4809 · 59.43.*)"
	case hasPrefixAny(hops, "210.51.") || strings.Contains(low, "as9929"):
		res.BackboneClass = "CU 9929 / CUII Premium (AS9929)"
	case hasPrefixAny(hops, "223.120.", "221.183.") || strings.Contains(low, "as58807") || strings.Contains(low, "as58453"):
		if strings.Contains(low, "as58807") {
			res.BackboneClass = "CM CMIN2 Premium (AS58807)"
		} else {
			res.BackboneClass = "CM CMI International Backbone (AS58453)"
		}
	case hasPrefixAny(hops, "219.158.") || strings.Contains(low, "as4837"):
		res.BackboneClass = "CU 4837 / 169 Backbone (AS4837)"
	case hasPrefixAny(hops, "202.97.") || strings.Contains(low, "as4134"):
		res.BackboneClass = "CT 163 Backbone (AS4134 · 202.97.*)"
	}

	if len(hops) > 12 {

		res.KeyHops = append(append([]string(nil), hops[:4]...), hops[len(hops)-8:]...)
	} else {
		res.KeyHops = hops
	}
	if len(raw) > 800 {
		res.RawSummary = strings.TrimSpace(raw[:800]) + "..."
	} else {
		res.RawSummary = strings.TrimSpace(raw)
	}
	return res
}

func hasPrefixAny(items []string, prefixes ...string) bool {
	for _, it := range items {
		for _, p := range prefixes {
			if strings.HasPrefix(it, p) {
				return true
			}
		}
	}
	return false
}
