package probe

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/umbramux/umbramux/umbramux-core/config"
)

type LocalDirectCheck struct {
	ICMPReachable bool    `json:"icmp_reachable"`
	ICMPDetail    string  `json:"icmp_detail"`
	TCPPort       int     `json:"tcp_port"`
	TCPReachable  bool    `json:"tcp_reachable"`
	TCPAvgRTTMs   float64 `json:"tcp_avg_rtt_ms"`
	TCPLossPct    float64 `json:"tcp_loss_pct"`
}

type WallCheckReport struct {
	Target        string              `json:"target"`
	Port          int                 `json:"port"`
	Verdict       string              `json:"verdict"`
	VerdictLabel  string              `json:"verdict_label"`
	Local         LocalDirectCheck    `json:"local"`
	External      ExternalProbeReport `json:"external"`
	ProxyReminder string              `json:"proxy_reminder"`
	Disclaimer    string              `json:"disclaimer"`
	CheckedAt     string              `json:"checked_at"`
}

func RunLocalWallCheck(ctx context.Context, target string, port int, globalpingToken, lang string) WallCheckReport {
	target = strings.TrimSpace(target)
	if port <= 0 || port > 65535 {
		port = 443
	}
	var (
		local LocalDirectCheck
		ext   ExternalProbeReport
		wg    sync.WaitGroup
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		local = runDirectLocalICMPAndTCP(ctx, target, port)
	}()
	go func() {
		defer wg.Done()

		ext, _ = RunExternalProbe(ctx, ExternalProbeRequest{
			Target:          target,
			Type:            "tcp",
			Port:            port,
			GlobalpingToken: globalpingToken,
			Lang:            lang,
		})
		if ext.TotalNodes == 0 {
			ext, _ = RunExternalProbe(ctx, ExternalProbeRequest{
				Target:          target,
				Type:            "ping",
				Port:            port,
				GlobalpingToken: globalpingToken,
				Lang:            lang,
			})
		}
	}()
	wg.Wait()
	return EvaluateWallVerdict(target, port, local, ext, lang)
}

func EvaluateWallVerdict(target string, port int, local LocalDirectCheck, ext ExternalProbeReport, lang string) WallCheckReport {
	rep := WallCheckReport{
		Target:        target,
		Port:          port,
		Local:         local,
		External:      ext,
		ProxyReminder: "⚠️ Reminder: Temporarily disable system proxy / TUN virtual NIC (Clash/v2rayN TUN) before running local wall-check. HTTP_PROXY env vars are ignored automatically, but OS-level TUN still intercepts packets.",
		Disclaimer:    Disclaimer(lang),
		CheckedAt:     time.Now().UTC().Format(time.RFC3339),
	}

	extAvailable := ext.TotalNodes > 0
	extHealthy := ext.ReachableNodes > 0

	switch {
	case !extAvailable:
		rep.Verdict = "inconclusive"
		rep.VerdictLabel = "Inconclusive (free external probes temporarily unavailable; refer to local direct results)"
	case !extHealthy && !local.ICMPReachable && !local.TCPReachable:
		rep.Verdict = "host_down"
		rep.VerdictLabel = "Host Down or Firewall Drop (unreachable from both global probes and local direct)"
	case extHealthy && local.TCPReachable:
		rep.Verdict = "healthy"
		rep.VerdictLabel = fmt.Sprintf("Healthy Direct Connectivity (global OK & local TCP %d reachable)", port)
	case extHealthy && local.ICMPReachable && !local.TCPReachable:
		rep.Verdict = "port_blocked"
		rep.VerdictLabel = fmt.Sprintf("Port %d Likely Blocked or Service Closed (global OK, local ICMP OK, local TCP %d failed)", port, port)
	case extHealthy && !local.ICMPReachable && !local.TCPReachable:
		rep.Verdict = "ip_blocked"
		rep.VerdictLabel = fmt.Sprintf("IP Likely Blocked (global probes reachable, but local direct ICMP & TCP %d both failed)", port)
	default:
		rep.Verdict = "inconclusive"
		rep.VerdictLabel = "Mixed Result (host may drop ICMP or network jitter occurred)"
	}
	return rep
}

func runDirectLocalICMPAndTCP(ctx context.Context, target string, port int) LocalDirectCheck {
	res := LocalDirectCheck{TCPPort: port}
	if target == "" {
		res.ICMPDetail = "empty target"
		res.TCPLossPct = 100
		return res
	}

	pingCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.CommandContext(pingCtx, "ping", "-n", "3", "-w", "2000", target)
	case "darwin":

		cmd = exec.CommandContext(pingCtx, "ping", "-c", "3", "-W", "2000", target)
	default:
		cmd = exec.CommandContext(pingCtx, "ping", "-c", "3", "-W", "2", target)
	}
	outBytes, err := cmd.CombinedOutput()
	outStr := strings.TrimSpace(string(outBytes))
	lowOut := strings.ToLower(outStr)
	if err == nil && (strings.Contains(lowOut, "ttl=") || strings.Contains(lowOut, "bytes from")) {
		res.ICMPReachable = true
	}
	for _, line := range strings.Split(outStr, "\n") {
		l := strings.TrimSpace(line)
		if strings.Contains(l, "Average") || strings.Contains(l, "avg") || strings.Contains(l, "loss") || strings.Contains(l, "Lost") {
			res.ICMPDetail = l
		}
	}
	if res.ICMPDetail == "" {
		if res.ICMPReachable {
			res.ICMPDetail = "ICMP reply received"
		} else if err != nil {
			res.ICMPDetail = "ICMP unreachable (" + err.Error() + ")"
		} else {
			res.ICMPDetail = "ICMP timeout"
		}
	}

	addr := net.JoinHostPort(target, strconv.Itoa(port))
	dialer := &net.Dialer{Timeout: 3 * time.Second}
	var sumMs float64
	okCnt := 0
	const attempts = 3
	for i := 0; i < attempts; i++ {
		t0 := time.Now()
		conn, dErr := dialer.DialContext(ctx, "tcp", addr)
		rtt := float64(time.Since(t0).Microseconds()) / 1000.0
		if dErr == nil {
			conn.Close()
			okCnt++
			sumMs += rtt
		}
	}
	res.TCPReachable = okCnt > 0
	if okCnt > 0 {
		res.TCPAvgRTTMs = round2(sumMs / float64(okCnt))
	}
	res.TCPLossPct = round2(float64(attempts-okCnt) * 100 / float64(attempts))
	return res
}

func LocalProbeBridgeHandler(globalpingToken, lang string) http.Handler {
	return LocalProbeBridgeHandlerWithToken(globalpingToken, lang, "")
}

func LocalProbeBridgeHandlerWithToken(globalpingToken, lang, bridgeToken string) http.Handler {
	bridgeToken = strings.TrimSpace(bridgeToken)
	requireAlways := bridgeToken != ""
	if bridgeToken == "" {
		bridgeToken = config.RandomHex(16)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		setLocalCORS(w, r)
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": "ok",
			"module": "umbramux-local-probe",
			"os":     runtime.GOOS,
			"arch":   runtime.GOARCH,
		})
	})
	mux.HandleFunc("/wall-check", func(w http.ResponseWriter, r *http.Request) {
		setLocalCORS(w, r)
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "POST required", http.StatusMethodNotAllowed)
			return
		}
		origin := strings.TrimSpace(r.Header.Get("Origin"))
		if requireAlways || origin != "" {
			got := strings.TrimSpace(r.Header.Get("X-Umbramux-Local-Token"))
			if got == "" {
				auth := strings.TrimSpace(r.Header.Get("Authorization"))
				if len(auth) > 7 && strings.EqualFold(auth[:7], "Bearer ") {
					got = strings.TrimSpace(auth[7:])
				}
			}
			if subtle.ConstantTimeCompare([]byte(got), []byte(bridgeToken)) != 1 {
				if requireAlways {
					http.Error(w, "unauthorized local probe request (token required)", http.StatusUnauthorized)
				} else {
					http.Error(w, "unauthorized cross-origin local probe request (X-Umbramux-Local-Token required)", http.StatusForbidden)
				}
				return
			}
		}
		var body struct {
			Target string `json:"target"`
			Port   int    `json:"port"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Target) == "" {
			http.Error(w, "valid JSON with target is required", http.StatusBadRequest)
			return
		}
		target := strings.TrimSpace(body.Target)

		if strings.EqualFold(target, "localhost") || strings.HasSuffix(strings.ToLower(target), ".local") {
			http.Error(w, "private or loopback targets are not permitted for wall-check", http.StatusBadRequest)
			return
		}
		if ip := net.ParseIP(target); ip != nil {
			if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() {
				http.Error(w, "private or loopback IP targets are not permitted for wall-check", http.StatusBadRequest)
				return
			}
		}
		rep := RunLocalWallCheck(r.Context(), target, body.Port, globalpingToken, lang)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(rep)
	})
	return mux
}

func setLocalCORS(w http.ResponseWriter, r *http.Request) {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if u, err := url.Parse(origin); err == nil && (u.Scheme == "http" || u.Scheme == "https") {
		h := strings.ToLower(u.Hostname())
		if h == "127.0.0.1" || h == "localhost" || h == "::1" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
		}
	}
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Umbramux-Local-Token")
}
