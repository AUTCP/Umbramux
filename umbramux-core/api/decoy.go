package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/umbramux/umbramux/umbramux-core/config"
)

const (
	maxDecoySnapshotBytes = 2 << 20
	decoyFetchTimeout     = 10 * time.Second
)

type decoySnapshotRecord struct {
	TargetURL   string `json:"target_url"`
	StatusCode  int    `json:"status_code"`
	ContentType string `json:"content_type"`
	BodyBase64  string `json:"body_base64"`
	FetchedAt   string `json:"fetched_at"`
}

var nginxMimicBanners = []string{
	"nginx",
	"nginx/1.24.0",
	"nginx/1.26.2",
	"nginx/1.22.1",
}

func randomChoiceIndex(n int) int {
	if n <= 1 {
		return 0
	}
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		return 0
	}
	return int(v.Int64())
}

func validateDecoyProxyTarget(raw string, allowPrivate bool) (*url.URL, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, errors.New("decoy_proxy_target is required for proxy mode")
	}
	u, err := url.Parse(trimmed)
	if err != nil || u == nil {
		return nil, fmt.Errorf("invalid decoy_proxy_target: %q", raw)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, errors.New("decoy_proxy_target must start with http:// or https://")
	}
	host := strings.TrimSpace(u.Hostname())
	if host == "" {
		return nil, errors.New("decoy_proxy_target missing host")
	}
	if !allowPrivate {
		low := strings.ToLower(host)
		if low == "localhost" || strings.HasSuffix(low, ".localhost") || strings.HasSuffix(low, ".local") {
			return nil, errors.New("decoy_proxy_target cannot point to localhost or local domains")
		}
		if ip := net.ParseIP(host); ip != nil && isDisallowedDecoyIP(ip) {
			return nil, errors.New("decoy_proxy_target cannot point to loopback or private IP addresses")
		}
	}
	return u, nil
}

func isDisallowedDecoyIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() {
		return true
	}
	if ip4 := ip.To4(); ip4 != nil {
		if ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127 {
			return true
		}
		if ip4[0] == 0 {
			return true
		}
	}
	return false
}

func newDecoyTransport(allowPrivate bool) *http.Transport {
	dialer := &net.Dialer{
		Timeout:   6 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	return &http.Transport{
		Proxy:                 nil,
		MaxIdleConns:          16,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   6 * time.Second,
		ResponseHeaderTimeout: 8 * time.Second,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if allowPrivate {
				return dialer.DialContext(ctx, network, addr)
			}
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil || len(ips) == 0 {
				return nil, fmt.Errorf("resolve decoy target %s failed", host)
			}
			for _, ipAddr := range ips {
				if isDisallowedDecoyIP(ipAddr.IP) {
					return nil, errors.New("decoy target resolved to disallowed address")
				}
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].IP.String(), port))
		},
	}
}

func (s *Server) serveStealthDecoy(w http.ResponseWriter, r *http.Request, snap *config.Config) {
	mode := config.DecoyModeMimic
	mimicProfile := config.DecoyMimicMixed
	proxyMode := config.DecoyProxyLive
	proxyTarget := ""
	if snap != nil {
		mode = config.CanonicalDecoyMode(snap.DecoyMode)
		mimicProfile = snap.DecoyMimicProfile
		proxyMode = snap.DecoyProxyMode
		proxyTarget = snap.DecoyProxyTarget
	}
	switch mode {
	case config.DecoyModeClose:
		serveCloseDecoy(w)
	case config.DecoyModeProxy:
		s.serveProxyDecoy(w, r, proxyMode, proxyTarget, mimicProfile)
	case config.DecoyModeCustomHTML:
		serveMimicDecoy(w, r, config.DecoyMimicGo)
	default:
		serveMimicDecoy(w, r, mimicProfile)
	}
}

func (s *Server) serveStealthReject(w http.ResponseWriter, r *http.Request, snap *config.Config) {
	if snap != nil && config.CanonicalDecoyMode(snap.DecoyMode) == config.DecoyModeClose {
		serveCloseDecoy(w)
		return
	}
	profile := config.DecoyMimicMixed
	if snap != nil && snap.DecoyMimicProfile != "" {
		profile = snap.DecoyMimicProfile
	}
	serveMimicDecoy(w, r, profile)
}

func serveCloseDecoy(w http.ResponseWriter) {
	if hj, ok := w.(http.Hijacker); ok {
		conn, _, err := hj.Hijack()
		if err == nil && conn != nil {
			_ = conn.Close()
			return
		}
	}
	w.Header().Set("Connection", "close")
	w.WriteHeader(444)
}

func serveMimicDecoy(w http.ResponseWriter, r *http.Request, profile string) {
	p := strings.ToLower(strings.TrimSpace(profile))
	if p == "" || p == config.DecoyMimicMixed {
		profiles := []string{config.DecoyMimicNginx, config.DecoyMimicCaddy, config.DecoyMimicGo}
		p = profiles[randomChoiceIndex(len(profiles))]
	}
	switch p {
	case config.DecoyMimicNginx:
		banner := nginxMimicBanners[randomChoiceIndex(len(nginxMimicBanners))]
		w.Header().Set("Server", banner)
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusNotFound)
		if r.Method != http.MethodHead {
			_, _ = fmt.Fprintf(w, "<html>\r\n<head><title>404 Not Found</title></head>\r\n<body>\r\n<center><h1>404 Not Found</h1></center>\r\n<hr><center>%s</center>\r\n</body>\r\n</html>\r\n", banner)
		}
	case config.DecoyMimicCaddy:
		w.Header().Set("Server", "Caddy")
		w.WriteHeader(http.StatusNotFound)
	default:
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(http.StatusNotFound)
		if r.Method != http.MethodHead {
			_, _ = io.WriteString(w, "404 page not found\n")
		}
	}
}

func (s *Server) serveProxyDecoy(w http.ResponseWriter, r *http.Request, proxyMode, targetRaw, fallbackProfile string) {
	target, err := validateDecoyProxyTarget(targetRaw, s.decoyAllowPrivate)
	if err != nil {
		serveMimicDecoy(w, r, fallbackProfile)
		return
	}
	pm := strings.ToLower(strings.TrimSpace(proxyMode))
	switch pm {
	case config.DecoyProxySnapshot:
		if r.URL.Path != "/" && r.URL.Path != "/index.html" {
			serveMimicDecoy(w, r, fallbackProfile)
			return
		}
		if rec, ok := s.loadOrCaptureDecoySnapshot(r.Context(), target); ok {
			writeSnapshotResponse(w, r, rec)
			return
		}
		serveMimicDecoy(w, r, fallbackProfile)
	case config.DecoyProxyHybrid:
		if (r.URL.Path == "/" || r.URL.Path == "/index.html") && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
			if rec, ok := s.loadOrCaptureDecoySnapshot(r.Context(), target); ok {
				writeSnapshotResponse(w, r, rec)
				return
			}
		}
		s.serveProxyLive(w, r, target, fallbackProfile)
	default:
		s.serveProxyLive(w, r, target, fallbackProfile)
	}
}

func (s *Server) serveProxyLive(w http.ResponseWriter, r *http.Request, target *url.URL, fallbackProfile string) {
	proxy := &httputil.ReverseProxy{
		Transport: newDecoyTransport(s.decoyAllowPrivate),
		Director: func(req *http.Request) {
			req.URL.Scheme = target.Scheme
			req.URL.Host = target.Host
			if target.Path != "" && target.Path != "/" && (req.URL.Path == "" || req.URL.Path == "/") {
				req.URL.Path = target.Path
			}
			req.Host = target.Host
			req.Header.Del("Cookie")
			req.Header.Del("Authorization")
			req.Header.Del("X-Forwarded-For")
			req.Header.Del("X-Real-IP")
			req.Header.Del("X-Forwarded-Host")
			req.Header.Del("X-Forwarded-Proto")
			if req.Header.Get("User-Agent") == "" {
				req.Header.Set("User-Agent", "Mozilla/5.0")
			}
		},
		ModifyResponse: func(resp *http.Response) error {
			resp.Header.Del("Set-Cookie")
			resp.Header.Del("Strict-Transport-Security")
			resp.Header.Del("Alt-Svc")
			resp.Header.Del("Public-Key-Pins")
			return nil
		},
		ErrorHandler: func(rw http.ResponseWriter, req *http.Request, _ error) {
			serveMimicDecoy(rw, req, fallbackProfile)
		},
	}
	proxy.ServeHTTP(w, r)
}

func (s *Server) decoySnapshotFilePath() string {
	if s.cfg == nil || strings.TrimSpace(s.cfg.DataDir) == "" {
		return ""
	}
	return filepath.Join(s.cfg.DataDir, "cache", "decoy_snapshot.json")
}

func (s *Server) readDecoySnapshotMetadata(targetRaw string) (bool, string) {
	s.decoySnapshotMu.RLock()
	cached := s.decoySnapshot
	s.decoySnapshotMu.RUnlock()
	if cached != nil && (targetRaw == "" || cached.TargetURL == targetRaw) {
		return true, cached.FetchedAt
	}
	p := s.decoySnapshotFilePath()
	if p == "" {
		return false, ""
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return false, ""
	}
	var rec decoySnapshotRecord
	if err := json.Unmarshal(raw, &rec); err != nil || rec.BodyBase64 == "" {
		return false, ""
	}
	if targetRaw != "" && rec.TargetURL != targetRaw {
		return false, ""
	}
	s.decoySnapshotMu.Lock()
	s.decoySnapshot = &rec
	s.decoySnapshotMu.Unlock()
	return true, rec.FetchedAt
}

func (s *Server) loadOrCaptureDecoySnapshot(ctx context.Context, target *url.URL) (*decoySnapshotRecord, bool) {
	targetStr := target.String()
	s.decoySnapshotMu.RLock()
	cached := s.decoySnapshot
	s.decoySnapshotMu.RUnlock()
	if cached != nil && cached.TargetURL == targetStr && cached.BodyBase64 != "" {
		return cached, true
	}

	if p := s.decoySnapshotFilePath(); p != "" {
		if raw, err := os.ReadFile(p); err == nil {
			var rec decoySnapshotRecord
			if json.Unmarshal(raw, &rec) == nil && rec.TargetURL == targetStr && rec.BodyBase64 != "" {
				s.decoySnapshotMu.Lock()
				s.decoySnapshot = &rec
				s.decoySnapshotMu.Unlock()
				return &rec, true
			}
		}
	}

	rec, err := s.captureDecoySnapshot(ctx, target)
	if err != nil {
		return nil, false
	}
	return rec, true
}

func (s *Server) captureDecoySnapshot(ctx context.Context, target *url.URL) (*decoySnapshotRecord, error) {
	fetchCtx, cancel := context.WithTimeout(ctx, decoyFetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(fetchCtx, http.MethodGet, target.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	client := &http.Client{
		Transport: newDecoyTransport(s.decoyAllowPrivate),
		Timeout:   decoyFetchTimeout,
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("stopped after 5 redirects")
			}
			if _, err := validateDecoyProxyTarget(r.URL.String(), s.decoyAllowPrivate); err != nil {
				return fmt.Errorf("decoy redirect blocked: %w", err)
			}
			return nil
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxDecoySnapshotBytes))
	if err != nil {
		return nil, err
	}
	ct := strings.TrimSpace(resp.Header.Get("Content-Type"))
	if ct == "" {
		ct = "text/html; charset=utf-8"
	}
	if strings.Contains(strings.ToLower(ct), "text/html") && !bytes.Contains(bytes.ToLower(body), []byte("<base ")) {
		origin := target.Scheme + "://" + target.Host + "/"
		if loc := headTagRe.FindIndex(body); loc != nil {
			var out bytes.Buffer
			out.Write(body[:loc[1]])
			out.WriteString(`<base href="`)
			out.WriteString(origin)
			out.WriteString(`">`)
			out.Write(body[loc[1]:])
			body = out.Bytes()
		}
	}
	status := resp.StatusCode
	if status <= 0 {
		status = http.StatusOK
	}
	rec := &decoySnapshotRecord{
		TargetURL:   target.String(),
		StatusCode:  status,
		ContentType: ct,
		BodyBase64:  base64.StdEncoding.EncodeToString(body),
		FetchedAt:   time.Now().UTC().Format(time.RFC3339),
	}
	s.decoySnapshotMu.Lock()
	s.decoySnapshot = rec
	s.decoySnapshotMu.Unlock()
	if p := s.decoySnapshotFilePath(); p != "" {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err == nil {
			if enc, mErr := json.MarshalIndent(rec, "", "  "); mErr == nil {
				_ = os.WriteFile(p, enc, 0o600)
			}
		}
	}
	return rec, nil
}

func writeSnapshotResponse(w http.ResponseWriter, r *http.Request, rec *decoySnapshotRecord) {
	raw, err := base64.StdEncoding.DecodeString(rec.BodyBase64)
	if err != nil {
		serveMimicDecoy(w, r, config.DecoyMimicGo)
		return
	}
	ct := rec.ContentType
	if ct == "" {
		ct = "text/html; charset=utf-8"
	}
	w.Header().Set("Content-Type", ct)
	status := rec.StatusCode
	if status <= 0 {
		status = http.StatusOK
	}
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_, _ = w.Write(raw)
	}
}
