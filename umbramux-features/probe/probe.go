package probe

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/docker"
)

func Disclaimer(lang string) string {
	return "[Disclaimer & Auxiliary Feature Notice] This project has no budget for self-hosted domestic or overseas probe servers. All diagnostic data relies strictly on free public internet resources and may fail at any time due to rate limits, outages, or terms changes; please evaluate legal and operational risks yourself. (Note: This is NOT our primary service—we lack funding to maintain probe infrastructure and invest limited effort here; treat it purely as an auxiliary reference helper.)"
}

func SpeedtestWarning(lang string) string {
	return "⚠️ Speedtest Warning: Free public endpoints have bandwidth ceilings, consume substantial VPS data (~80MB-600MB per run), and test international routes ONLY (no China speedtest)."
}

type TargetSpec struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Category    string `json:"category"`
	RiskWarning string `json:"risk_warning,omitempty"`
}

type CNPingTarget struct {
	Carrier    string  `json:"carrier"`
	City       string  `json:"city"`
	IP         string  `json:"ip"`
	Method     string  `json:"method"`
	Reachable  bool    `json:"reachable"`
	AvgRTTMs   float64 `json:"avg_rtt_ms"`
	MinRTTMs   float64 `json:"min_rtt_ms,omitempty"`
	MaxRTTMs   float64 `json:"max_rtt_ms,omitempty"`
	LossPct    float64 `json:"loss_pct"`
	RawSummary string  `json:"raw_summary,omitempty"`
}

type UnlockResult struct {
	ID         string         `json:"id"`
	Name       string         `json:"name"`
	Status     string         `json:"status"`
	Region     string         `json:"region,omitempty"`
	HTTPCode   int            `json:"http_code,omitempty"`
	LatencyMs  int64          `json:"latency_ms"`
	Note       string         `json:"note"`
	ErrorCode  string         `json:"error_code,omitempty"`
	RiskTagged bool           `json:"risk_tagged,omitempty"`
	Targets    []CNPingTarget `json:"targets,omitempty"`
}

type SpeedtestResult struct {
	Tool       string `json:"tool"`
	Success    bool   `json:"success"`
	Output     string `json:"output"`
	Warning    string `json:"warning,omitempty"`
	Note       string `json:"note"`
	Disclaimer string `json:"disclaimer,omitempty"`
	CheckedAt  string `json:"checked_at"`
}

type CloudflareSpeedResult struct {
	Success         bool    `json:"success"`
	SingleDownMbps  float64 `json:"single_down_mbps"`
	MultiDownMbps   float64 `json:"multi_down_mbps"`
	SingleUpMbps    float64 `json:"single_up_mbps"`
	TotalTransferMB float64 `json:"total_transfer_mb"`
	LatencyMs       int64   `json:"latency_ms"`
	Warning         string  `json:"warning"`
	Disclaimer      string  `json:"disclaimer"`
	Error           string  `json:"error,omitempty"`
	CheckedAt       string  `json:"checked_at"`
}

func Catalog() []TargetSpec {
	return []TargetSpec{
		{ID: "netflix", Name: "Netflix (Originals / Full Unlock & Region)", Category: "streaming"},
		{ID: "disney", Name: "Disney+", Category: "streaming"},
		{ID: "youtube", Name: "YouTube Premium (Region & CN Routing Check)", Category: "streaming"},
		{ID: "primevideo", Name: "Amazon Prime Video", Category: "streaming"},
		{ID: "openai", Name: "OpenAI / ChatGPT (API + Trace Region)", Category: "ai"},
		{ID: "claude", Name: "Anthropic Claude", Category: "ai"},
		{ID: "gemini", Name: "Google Gemini", Category: "ai"},
		{ID: "reddit", Name: "Reddit (Unauthenticated Block / Login Wall)", Category: "social"},
		{ID: "tiktok", Name: "TikTok (with Region)", Category: "social"},
		{ID: "spotify", Name: "Spotify", Category: "streaming"},
		{
			ID:          "cn_ping",
			Name:        "Active CN Unicast Ping (Reachability Reference Only)",
			Category:    "cn_risky",
			RiskWarning: "Warning: Active ping from an offshore VPS toward Mainland CN targets may increase correlation exposure; disabled by default.",
		},
	}
}

func RunUnlockChecks(ctx context.Context, ids []string) []UnlockResult {
	var clean []string
	seen := map[string]bool{}
	for _, raw := range ids {
		id := strings.ToLower(strings.TrimSpace(raw))
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		clean = append(clean, id)
	}
	if len(clean) == 0 {
		clean = []string{"netflix", "disney", "youtube", "primevideo", "openai", "claude", "gemini", "reddit", "tiktok", "spotify"}
	}
	ids = clean
	client := &http.Client{
		Timeout: 6 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return http.ErrUseLastResponse
			}
			return nil
		},
	}

	results := make([]UnlockResult, len(ids))
	var wg sync.WaitGroup
	for i, rawID := range ids {
		id := strings.ToLower(strings.TrimSpace(rawID))
		if id == "cn_ping" {
			results[i] = UnlockResult{
				ID:         "cn_ping",
				Name:       "Active CN Unicast Ping",
				Status:     "skipped",
				Note:       "To avoid exposure risk, active CN ping must be invoked explicitly via confirm_risk=true",
				RiskTagged: true,
			}
			continue
		}
		wg.Add(1)
		go func(idx int, targetID string) {
			defer wg.Done()
			results[idx] = probeSingle(ctx, client, targetID)
		}(i, id)
	}
	wg.Wait()
	return results
}

func probeSingle(ctx context.Context, client *http.Client, id string) UnlockResult {
	switch id {
	case "netflix":
		return probeNetflix(ctx, client)
	case "disney":
		return probeDisney(ctx, client)
	case "youtube":
		return probeYouTube(ctx, client)
	case "primevideo":
		return probePrimeVideo(ctx, client)
	case "openai":
		return probeOpenAI(ctx, client)
	case "claude":
		return probeSimple(ctx, client, "claude", "Anthropic Claude", "https://claude.ai/", []string{"app-unavailable-in-region", "unavailable in your region"})
	case "gemini":
		return probeSimple(ctx, client, "gemini", "Google Gemini", "https://gemini.google.com/", []string{"not supported in your country", "gemini isn't currently supported"})
	case "reddit":
		return probeReddit(ctx, client)
	case "tiktok":
		return probeTikTok(ctx, client)
	case "spotify":
		return probeSimple(ctx, client, "spotify", "Spotify", "https://open.spotify.com/", []string{"not available in your country"})
	default:
		return UnlockResult{ID: id, Name: id, Status: "error", Note: "unknown check target"}
	}
}

func probeNetflix(ctx context.Context, client *http.Client) UnlockResult {
	res := UnlockResult{ID: "netflix", Name: "Netflix"}
	code1, finalURL, _, rtt1, err1 := doGet(ctx, client, "https://www.netflix.com/title/70143836")
	res.HTTPCode = code1
	res.LatencyMs = rtt1
	if err1 != nil {
		res.Status = "error"
		res.Note = err1.Error()
		return res
	}
	if code1 == 200 {
		res.Status = "unlocked"
		res.Region = extractNetflixRegion(finalURL)
		res.Note = "Full unlock (licensed non-originals supported; reference only)"
		return res
	}
	if codeAlt, altURL, _, rttAlt, errAlt := doGet(ctx, client, "https://www.netflix.com/title/81280792"); errAlt == nil && codeAlt == 200 {
		res.HTTPCode = codeAlt
		res.LatencyMs = rttAlt
		res.Status = "unlocked"
		res.Region = extractNetflixRegion(altURL)
		res.Note = "Full unlock (cross-checked non-original title; reference only)"
		return res
	}
	code2, finalURL2, _, rtt2, err2 := doGet(ctx, client, "https://www.netflix.com/title/80018499")
	res.LatencyMs = rtt2
	if err2 == nil && code2 == 200 {
		res.Status = "originals_only"
		res.Region = extractNetflixRegion(finalURL2)
		res.Note = "Netflix Originals only (licensed catalog restricted; reference only)"
		return res
	}
	res.Status = "blocked"
	res.Note = fmt.Sprintf("Unreachable or blocked (HTTP %d)", code1)
	return res
}

func probeDisney(ctx context.Context, client *http.Client) UnlockResult {
	res := UnlockResult{ID: "disney", Name: "Disney+"}
	code, finalURL, body, rtt, err := doGet(ctx, client, "https://www.disneyplus.com/")
	res.HTTPCode = code
	res.LatencyMs = rtt
	if err != nil {
		res.Status = "error"
		res.Note = err.Error()
		return res
	}
	lowURL := strings.ToLower(finalURL)
	lowBody := strings.ToLower(body)
	if strings.Contains(lowURL, "/unavailable") ||
		strings.Contains(lowBody, "disney+ is not available") ||
		strings.Contains(lowBody, "not available in your region") {
		res.Status = "blocked"
		res.Note = "Disney+ unavailable in this region (reference only)"
		return res
	}
	if code == 200 || code == 301 || code == 302 {
		res.Status = "unlocked"
		res.Region = extractTwoLetterURLRegion(finalURL)
		res.Note = fmt.Sprintf("Disney+ landing reachable (HTTP %d; reference only)", code)
		return res
	}
	if code == 403 {
		res.Status = "challenged_or_blocked"
		res.Note = "HTTP 403 (WAF or regional block; not treated as unlocked; reference only)"
		return res
	}
	res.Status = "blocked"
	res.Note = fmt.Sprintf("HTTP %d", code)
	return res
}

var (
	reYouTubeGL    = regexp.MustCompile(`(?i)"(?:GL|countryCode)"\s*:\s*"([A-Z]{2})"`)
	rePrimeTerr    = regexp.MustCompile(`(?i)"currentTerritory"\s*:\s*"([A-Z]{2})"`)
	reTikTokRegion = regexp.MustCompile(`(?i)"region"\s*:\s*"([A-Z]{2})"`)
)

func probeYouTube(ctx context.Context, client *http.Client) UnlockResult {
	res := UnlockResult{ID: "youtube", Name: "YouTube Premium"}
	code, _, body, rtt, err := doGet(ctx, client, "https://www.youtube.com/premium")
	res.HTTPCode = code
	res.LatencyMs = rtt
	if err != nil {
		res.Status = "error"
		res.Note = err.Error()
		return res
	}
	if m := reYouTubeGL.FindStringSubmatch(body); len(m) == 2 {
		res.Region = strings.ToUpper(m[1])
	}
	low := strings.ToLower(body)
	if strings.EqualFold(res.Region, "CN") || strings.Contains(low, `"gl":"cn"`) || strings.Contains(low, "youtube premium is not available in your country") {
		res.Status = "blocked"
		if res.Region == "" {
			res.Region = "RESTRICTED"
		}
		res.Note = "Unavailable or IP geolocated to restricted region (reference only)"
		return res
	}
	if code == 200 {
		res.Status = "unlocked"
		res.Note = "YouTube Premium reachable (reference only)"
		return res
	}
	res.Status = "blocked"
	res.Note = fmt.Sprintf("HTTP %d", code)
	return res
}

func probePrimeVideo(ctx context.Context, client *http.Client) UnlockResult {
	res := UnlockResult{ID: "primevideo", Name: "Amazon Prime Video"}
	code, _, body, rtt, err := doGet(ctx, client, "https://www.primevideo.com/")
	res.HTTPCode = code
	res.LatencyMs = rtt
	if err != nil {
		res.Status = "error"
		res.Note = err.Error()
		return res
	}
	return classifyPrimeVideoBody(res, code, body)
}

func classifyPrimeVideoBody(res UnlockResult, code int, body string) UnlockResult {
	res.HTTPCode = code
	if m := rePrimeTerr.FindStringSubmatch(body); len(m) == 2 {
		res.Region = strings.ToUpper(m[1])
	}
	low := strings.ToLower(body)
	if strings.Contains(low, "vpn or proxy") || strings.Contains(low, "not available in your location") {
		res.Status = "blocked"
		res.Note = "VPN/proxy or regional restriction marker detected (reference only)"
		return res
	}
	if code == 200 || code == 301 || code == 302 {
		if res.Region != "" {
			res.Status = "unlocked"
			res.Note = fmt.Sprintf("Prime Video reachable (region %s; reference only)", res.Region)
			return res
		}
		res.Status = "unlocked"
		res.Note = fmt.Sprintf("Prime Video landing reachable (HTTP %d; reference only)", code)
		return res
	}
	if code == 403 {
		res.Status = "challenged_or_blocked"
		res.Note = "HTTP 403 (WAF challenged or blocked; reference only)"
		return res
	}
	res.Status = "blocked"
	res.Note = fmt.Sprintf("HTTP %d", code)
	return res
}

func probeReddit(ctx context.Context, client *http.Client) UnlockResult {
	res := UnlockResult{ID: "reddit", Name: "Reddit"}
	code, _, body, rtt, err := doGet(ctx, client, "https://www.reddit.com/")
	res.HTTPCode = code
	res.LatencyMs = rtt
	if err != nil {
		res.Status = "error"
		res.Note = err.Error()
		return res
	}
	return classifyRedditBody(res, code, body)
}

func classifyRedditBody(res UnlockResult, code int, body string) UnlockResult {
	res.HTTPCode = code
	low := strings.ToLower(body)
	if strings.Contains(low, "blocked by network security") ||
		strings.Contains(low, "whoa there, pardner") ||
		(code == 403 && strings.Contains(low, "log in")) {
		res.Status = "login_required"
		res.Note = "Blocked by datacenter network security; login required (reference only)"
		return res
	}
	if code == 200 {
		res.Status = "unlocked"
		res.Note = "Reddit accessible without login (reference only)"
		return res
	}
	if code == 403 || code == 429 {
		res.Status = "challenged_or_blocked"
		res.Note = fmt.Sprintf("HTTP %d (datacenter challenge or login required; reference only)", code)
		return res
	}
	res.Status = "blocked"
	res.Note = fmt.Sprintf("HTTP %d", code)
	return res
}

func probeTikTok(ctx context.Context, client *http.Client) UnlockResult {
	res := UnlockResult{ID: "tiktok", Name: "TikTok"}
	code, _, body, rtt, err := doGet(ctx, client, "https://www.tiktok.com/")
	res.HTTPCode = code
	res.LatencyMs = rtt
	if err != nil {
		res.Status = "error"
		res.Note = err.Error()
		return res
	}
	if m := reTikTokRegion.FindStringSubmatch(body); len(m) == 2 {
		res.Region = strings.ToUpper(m[1])
	}
	low := strings.ToLower(body)
	if strings.Contains(low, "service is not available") || strings.EqualFold(res.Region, "CN") || strings.EqualFold(res.Region, "HK") {
		res.Status = "blocked"
		res.Note = "TikTok restricted in this region (reference only)"
		return res
	}
	if code == 200 || code == 301 || code == 302 {
		res.Status = "unlocked"
		res.Note = fmt.Sprintf("TikTok reachable (HTTP %d; reference only)", code)
		return res
	}
	if code == 403 {
		res.Status = "challenged_or_blocked"
		res.Note = "HTTP 403 (WAF challenged or blocked; reference only)"
		return res
	}
	res.Status = "blocked"
	res.Note = fmt.Sprintf("HTTP %d", code)
	return res
}

func probeOpenAI(ctx context.Context, client *http.Client) UnlockResult {
	res := UnlockResult{ID: "openai", Name: "OpenAI / ChatGPT"}
	if tCode, _, tBody, _, tErr := doGet(ctx, client, "https://chatgpt.com/cdn-cgi/trace"); tErr == nil && tCode == 200 {
		for _, line := range strings.Split(tBody, "\n") {
			if strings.HasPrefix(line, "loc=") {
				res.Region = strings.ToUpper(strings.TrimSpace(strings.TrimPrefix(line, "loc=")))
				break
			}
		}
	}
	code, _, body, rtt, err := doGet(ctx, client, "https://api.openai.com/v1/models")
	res.HTTPCode = code
	res.LatencyMs = rtt
	if err != nil {
		res.Status = "error"
		res.Note = err.Error()
		return res
	}
	low := strings.ToLower(body)
	if strings.Contains(low, "unsupported_country_region_territory") {
		res.Status = "blocked"
		res.Note = "OpenAI API returned unsupported_country_region_territory"
		return res
	}
	if code == 401 || code == 200 {
		res.Status = "unlocked"
		res.Note = fmt.Sprintf("OpenAI API region accessible (HTTP %d; reference only)", code)
		return res
	}
	if code == 403 {
		res.Status = "challenged_or_blocked"
		res.Note = "HTTP 403 (regional restriction or WAF challenge; reference only)"
		return res
	}
	res.Status = "blocked"
	res.Note = fmt.Sprintf("HTTP %d", code)
	return res
}

func probeSimple(ctx context.Context, client *http.Client, id, name, url string, blockMarkers []string) UnlockResult {
	res := UnlockResult{ID: id, Name: name}
	code, _, body, rtt, err := doGet(ctx, client, url)
	res.HTTPCode = code
	res.LatencyMs = rtt
	if err != nil {
		res.Status = "error"
		res.Note = err.Error()
		return res
	}
	low := strings.ToLower(body)
	for _, m := range blockMarkers {
		if strings.Contains(low, m) {
			res.Status = "blocked"
			res.Note = fmt.Sprintf("Regional restriction marker detected (%s)", m)
			return res
		}
	}
	if code == 200 || code == 301 || code == 302 {
		res.Status = "unlocked"
		res.Note = fmt.Sprintf("Reachable (HTTP %d; reference only)", code)
		return res
	}
	if code == 403 {
		res.Status = "challenged_or_blocked"
		res.Note = "HTTP 403 (Cloudflare/WAF challenge or regional block; not treated as unlocked)"
		return res
	}
	res.Status = "blocked"
	res.Note = fmt.Sprintf("HTTP %d", code)
	return res
}

func doGet(ctx context.Context, client *http.Client, targetURL string) (code int, finalURL string, body string, rttMs int64, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return 0, "", "", 0, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")

	start := time.Now()
	resp, err := client.Do(req)
	rttMs = time.Since(start).Milliseconds()
	if err != nil {
		return 0, "", "", rttMs, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
	return resp.StatusCode, resp.Request.URL.String(), string(raw), rttMs, nil
}

func extractNetflixRegion(u string) string {
	if r := extractTwoLetterURLRegion(u); r != "" {
		return r
	}
	return "US/Global"
}

func extractTwoLetterURLRegion(u string) string {
	parts := strings.Split(strings.TrimPrefix(strings.TrimPrefix(u, "https://"), "http://"), "/")
	if len(parts) >= 2 {
		seg := strings.TrimSpace(parts[1])
		if len(seg) == 2 && seg[0] >= 'a' && seg[0] <= 'z' {
			return strings.ToUpper(seg)
		}
		if len(seg) == 5 && seg[2] == '-' {
			return strings.ToUpper(seg[3:5])
		}
	}
	return ""
}

func RunCloudflareSpeedtest(ctx context.Context, lang string) CloudflareSpeedResult {
	return runCloudflareSpeedtestWithBase(ctx, lang, "https://speed.cloudflare.com")
}

func runCloudflareSpeedtestWithBase(ctx context.Context, lang, baseURL string) CloudflareSpeedResult {
	baseURL = strings.TrimRight(baseURL, "/")
	res := CloudflareSpeedResult{
		Warning:    SpeedtestWarning(lang),
		Disclaimer: Disclaimer(lang),
		CheckedAt:  time.Now().UTC().Format(time.RFC3339),
	}
	client := &http.Client{Timeout: 15 * time.Second}

	t0 := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/__down?bytes=1024", nil)
	if err != nil {
		res.Error = err.Error()
		return res
	}
	req.Header.Set("User-Agent", "umbramux/"+config.Version)
	resp, err := client.Do(req)
	if err != nil {
		res.Error = "Cloudflare free speedtest endpoint unreachable: " + err.Error()
		return res
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	res.LatencyMs = time.Since(t0).Milliseconds()

	var totalBytes int64

	const singleSize = 20 * 1024 * 1024
	if n, elapsed, dErr := cfDownloadOnce(ctx, client, baseURL, singleSize); dErr == nil && elapsed.Seconds() > 0 {
		totalBytes += n
		res.SingleDownMbps = round2((float64(n) * 8) / (elapsed.Seconds() * 1_000_000))
	} else if dErr != nil {
		res.Error = "single-thread download failed: " + dErr.Error()
		return res
	}

	const threads = 4
	const chunkSize = 15 * 1024 * 1024
	var wg sync.WaitGroup
	var mu sync.Mutex
	var multiBytes int64
	mStart := time.Now()
	for i := 0; i < threads; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if n, _, dErr := cfDownloadOnce(ctx, client, baseURL, chunkSize); dErr == nil {
				mu.Lock()
				multiBytes += n
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	mElapsed := time.Since(mStart)
	if multiBytes > 0 && mElapsed.Seconds() > 0 {
		totalBytes += multiBytes
		res.MultiDownMbps = round2((float64(multiBytes) * 8) / (mElapsed.Seconds() * 1_000_000))
	}

	const upSize = 8 * 1024 * 1024
	payload := bytes.Repeat([]byte("U"), upSize)
	uStart := time.Now()
	uReq, uErr := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/__up", bytes.NewReader(payload))
	if uErr == nil {
		uReq.Header.Set("User-Agent", "umbramux/"+config.Version)
		uReq.Header.Set("Content-Type", "application/octet-stream")
		if uResp, doErr := client.Do(uReq); doErr == nil {
			_, _ = io.Copy(io.Discard, uResp.Body)
			uResp.Body.Close()
			uElapsed := time.Since(uStart)
			if uResp.StatusCode >= 200 && uResp.StatusCode < 300 && uElapsed.Seconds() > 0 {
				totalBytes += upSize
				res.SingleUpMbps = round2((float64(upSize) * 8) / (uElapsed.Seconds() * 1_000_000))
			}
		}
	}

	res.TotalTransferMB = round2(float64(totalBytes) / (1024 * 1024))
	res.Success = res.SingleDownMbps > 0 || res.MultiDownMbps > 0
	return res
}

func cfDownloadOnce(ctx context.Context, client *http.Client, baseURL string, numBytes int) (int64, time.Duration, error) {
	url := fmt.Sprintf("%s/__down?bytes=%d", baseURL, numBytes)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, 0, err
	}
	req.Header.Set("User-Agent", "umbramux/"+config.Version)
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return 0, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, 0, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	n, err := io.Copy(io.Discard, resp.Body)
	return n, time.Since(start), err
}

func RunSpeedtest(ctx context.Context, runner docker.Runner, dockerBin string) SpeedtestResult {
	if runner == nil {
		runner = docker.ExecRunner{}
	}
	if dockerBin == "" {
		dockerBin = "docker"
	}
	res := SpeedtestResult{
		Warning:    SpeedtestWarning("en"),
		Disclaimer: Disclaimer("en"),
		Note:       "External open-source Speedtest international nodes (offshore only; rate-limited and bandwidth-intensive)",
		CheckedAt:  time.Now().UTC().Format(time.RFC3339),
	}

	if _, err := exec.LookPath("speedtest"); err == nil {
		res.Tool = "ookla-speedtest"
		out, runErr := runner.Run(ctx, "", "speedtest", "--accept-license", "--accept-gdpr")
		res.Output = strings.TrimSpace(out)
		res.Success = runErr == nil
		return res
	}
	if _, err := exec.LookPath("speedtest-cli"); err == nil {
		res.Tool = "speedtest-cli"
		out, runErr := runner.Run(ctx, "", "speedtest-cli", "--simple")
		res.Output = strings.TrimSpace(out)
		res.Success = runErr == nil
		return res
	}

	res.Tool = "docker:gists/speedtest-cli"
	out, err := runner.Run(ctx, "", dockerBin, "run", "--rm", "gists/speedtest-cli", "speedtest", "--accept-license", "--accept-gdpr")
	res.Output = strings.TrimSpace(out)
	res.Success = err == nil
	if err != nil && res.Output == "" {
		res.Output = err.Error()
	}
	return res
}

func RunIperf3Client(ctx context.Context, runner docker.Runner, dockerBin, host string, port, durationSec int, reverse bool) SpeedtestResult {
	if runner == nil {
		runner = docker.ExecRunner{}
	}
	if dockerBin == "" {
		dockerBin = "docker"
	}
	host = strings.TrimSpace(host)
	res := SpeedtestResult{
		Tool:       "docker:networkstatic/iperf3",
		Warning:    SpeedtestWarning("en"),
		Disclaimer: Disclaimer("en"),
		Note:       "Ephemeral one-shot container benchmark (auto-removed on completion, no persistent listening port)",
		CheckedAt:  time.Now().UTC().Format(time.RFC3339),
	}
	if host == "" || !isSafeProbeHost(host) {
		res.Output = "valid target iperf3 server IP or hostname is required (no flags or whitespace)"
		return res
	}
	if port <= 0 || port > 65535 {
		port = 5201
	}
	if durationSec <= 0 || durationSec > 30 {
		durationSec = 5
	}
	args := []string{"run", "--rm", "networkstatic/iperf3", "-c", host, "-p", strconv.Itoa(port), "-t", strconv.Itoa(durationSec)}
	if reverse {
		args = append(args, "-R")
	}
	out, err := runner.Run(ctx, "", dockerBin, args...)
	res.Output = strings.TrimSpace(out)
	res.Success = err == nil
	if err != nil && res.Output == "" {
		res.Output = err.Error()
	}
	return res
}

var (
	rePingRTTStats = regexp.MustCompile(`(?i)(?:rtt|round-trip)\s+min/avg/max(?:/\w+)?\s*=\s*(\d+(?:\.\d+)?)/(\d+(?:\.\d+)?)/(\d+(?:\.\d+)?)`)
	rePingLossPct  = regexp.MustCompile(`(\d+(?:\.\d+)?)%\s*(?:packet\s+)?loss`)
	reWinPingAvg   = regexp.MustCompile(`(?i)Average\s*=\s*(\d+)\s*ms`)
)

func parsePingMetrics(out string) (minMs, avgMs, maxMs, lossPct float64, parsedRTT bool) {
	if m := rePingLossPct.FindStringSubmatch(out); len(m) == 2 {
		if v, err := strconv.ParseFloat(m[1], 64); err == nil {
			lossPct = round2(v)
		}
	}
	if m := rePingRTTStats.FindStringSubmatch(out); len(m) == 4 {
		minV, e1 := strconv.ParseFloat(m[1], 64)
		avgV, e2 := strconv.ParseFloat(m[2], 64)
		maxV, e3 := strconv.ParseFloat(m[3], 64)
		if e1 == nil && e2 == nil && e3 == nil {
			return round2(minV), round2(avgV), round2(maxV), lossPct, true
		}
	}
	if m := reWinPingAvg.FindStringSubmatch(out); len(m) == 2 {
		if avgV, err := strconv.ParseFloat(m[1], 64); err == nil {
			return round2(avgV), round2(avgV), round2(avgV), lossPct, true
		}
	}
	return 0, 0, 0, lossPct, false
}

func RunRiskyChinaPing(ctx context.Context, runner docker.Runner, confirmed bool) (UnlockResult, error) {
	if !confirmed {
		return UnlockResult{
			ID:         "cn_ping",
			Name:       "Active CN 3-Carrier Unicast Ping",
			Status:     "blocked",
			Note:       "Safety gate blocked: active ping from an offshore VPS toward Mainland CN targets may increase correlation risk; explicit confirm_risk=true required.",
			ErrorCode:  "RISK_CONFIRMATION_REQUIRED",
			RiskTagged: true,
		}, fmt.Errorf("explicit risk confirmation required before active CN ping")
	}
	if runner == nil {
		runner = docker.ExecRunner{}
	}
	_, isRealExec := runner.(docker.ExecRunner)
	targets := []struct {
		carrier string
		city    string
		ip      string
	}{
		{"China Telecom (CT)", "Guangzhou CT Unicast", "202.96.128.86"},
		{"China Unicom (CU)", "Shanghai CU Unicast", "210.22.97.1"},
		{"China Mobile (CM)", "Shanghai CM Unicast", "211.136.112.50"},
	}

	results := make([]CNPingTarget, len(targets))
	var wg sync.WaitGroup
	for i, t := range targets {
		wg.Add(1)
		go func(idx int, carrier, city, ip string) {
			defer wg.Done()
			res := CNPingTarget{
				Carrier: carrier,
				City:    city,
				IP:      ip,
				Method:  "unreachable",
				LossPct: 100,
			}
			pCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
			defer cancel()
			var out string
			var err error
			switch runtime.GOOS {
			case "windows":
				out, err = runner.Run(pCtx, "", "ping", "-n", "3", "-w", "2000", ip)
			case "darwin":
				out, err = runner.Run(pCtx, "", "ping", "-c", "3", "-W", "2000", ip)
			default:
				out, err = runner.Run(pCtx, "", "ping", "-c", "3", "-W", "2", ip)
			}
			minMs, avgMs, maxMs, lossPct, hasRTT := parsePingMetrics(out)
			if err == nil && hasRTT && avgMs > 0 && lossPct < 100 {
				res.Reachable = true
				res.Method = "icmp"
				res.MinRTTMs = minMs
				res.AvgRTTMs = avgMs
				res.MaxRTTMs = maxMs
				res.LossPct = lossPct
				for _, l := range strings.Split(out, "\n") {
					if strings.Contains(l, "rtt ") || strings.Contains(l, "round-trip") || strings.Contains(l, "Average") {
						res.RawSummary = strings.TrimSpace(l)
					}
				}
				results[idx] = res
				return
			}

			if !isRealExec {
				res.RawSummary = "ICMP unreachable"
				results[idx] = res
				return
			}

			dialer := &net.Dialer{Timeout: 1500 * time.Millisecond}
			addr := net.JoinHostPort(ip, "53")
			var sum float64
			var tMin, tMax float64
			okCnt := 0
			attempted := 0
			const tries = 3
			for k := 0; k < tries; k++ {
				attempted++
				t0 := time.Now()
				conn, dErr := dialer.DialContext(pCtx, "tcp", addr)
				rtt := float64(time.Since(t0).Microseconds()) / 1000.0
				if dErr == nil {
					_ = conn.Close()
					okCnt++
					sum += rtt
					if tMin == 0 || rtt < tMin {
						tMin = rtt
					}
					if rtt > tMax {
						tMax = rtt
					}
				} else if k == 0 {
					break
				}
			}
			if okCnt > 0 {
				res.Reachable = true
				res.Method = "tcp:53"
				res.MinRTTMs = round2(tMin)
				res.AvgRTTMs = round2(sum / float64(okCnt))
				res.MaxRTTMs = round2(tMax)
				res.LossPct = round2(float64(attempted-okCnt) * 100 / float64(attempted))
				res.RawSummary = fmt.Sprintf("ICMP filtered; TCP:53 avg %.1f ms (%d/%d ok)", res.AvgRTTMs, okCnt, attempted)
			} else {
				res.RawSummary = "ICMP and TCP:53 unreachable"
			}
			results[idx] = res
		}(i, t.carrier, t.city, t.ip)
	}
	wg.Wait()

	var (
		lines     []string
		sumRTT    float64
		okTargets int
	)
	for _, r := range results {
		if r.Reachable {
			okTargets++
			sumRTT += r.AvgRTTMs
			lines = append(lines, fmt.Sprintf("%s %s (%s): %.1f ms [%s, loss %.0f%%]", r.Carrier, r.City, r.IP, r.AvgRTTMs, r.Method, r.LossPct))
		} else {
			lines = append(lines, fmt.Sprintf("%s %s (%s): unreachable", r.Carrier, r.City, r.IP))
		}
	}

	status := "unreachable"
	var avgLatencyMs int64
	if okTargets > 0 {
		status = "reachable"
		avgLatencyMs = int64(sumRTT/float64(okTargets) + 0.5)
	}
	header := fmt.Sprintf("3-carrier unicast reachable %d/%d (non-Anycast)", okTargets, len(results))
	if okTargets > 0 {
		header += fmt.Sprintf(" · avg %d ms", avgLatencyMs)
	}
	return UnlockResult{
		ID:         "cn_ping",
		Name:       "Active CN 3-Carrier Unicast Ping (Risk Confirmed)",
		Status:     status,
		LatencyMs:  avgLatencyMs,
		Note:       header + " | " + strings.Join(lines, " | "),
		RiskTagged: true,
		Targets:    results,
	}, nil
}

func isSafeProbeHost(host string) bool {
	if host == "" || len(host) > 253 || strings.HasPrefix(host, "-") {
		return false
	}
	if net.ParseIP(host) != nil {
		return true
	}
	for _, r := range host {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '-') {
			return false
		}
	}
	return true
}

func round2(v float64) float64 {
	return float64(int(v*100+0.5)) / 100
}
