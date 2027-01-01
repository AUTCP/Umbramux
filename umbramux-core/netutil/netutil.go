package netutil

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var (
	ipMu        sync.Mutex
	cachedIP    string
	cachedUntil time.Time
)

func DetectPublicIP(ctx context.Context) string {
	ipMu.Lock()
	if cachedIP != "" && time.Now().Before(cachedUntil) {
		ip := cachedIP
		ipMu.Unlock()
		return ip
	}
	ipMu.Unlock()

	endpoints := []string{
		"https://api.ipify.org",
		"https://ifconfig.me/ip",
		"https://icanhazip.com",
	}
	client := &http.Client{Timeout: 2 * time.Second}
	for _, ep := range endpoints {
		reqCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, ep, nil)
		if err != nil {
			cancel()
			continue
		}
		req.Header.Set("User-Agent", "Mozilla/5.0")
		resp, err := client.Do(req)
		if err != nil {
			cancel()
			continue
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 128))
		resp.Body.Close()
		cancel()

		candidate := strings.TrimSpace(string(raw))
		if ip := net.ParseIP(candidate); ip != nil {
			ipMu.Lock()
			cachedIP = ip.String()
			cachedUntil = time.Now().Add(5 * time.Minute)
			ipMu.Unlock()
			return ip.String()
		}
	}
	return ""
}

func EnsureSelfSignedCert(certsDir, host string) (certPath, keyPath string, created bool, notAfter time.Time, err error) {
	safeHost := strings.TrimSpace(host)
	if safeHost == "" {
		safeHost = "localhost"
	}
	dir := filepath.Join(certsDir, SanitizeHostDir(safeHost))
	if absCerts, e1 := filepath.Abs(certsDir); e1 == nil {
		if absDir, e2 := filepath.Abs(dir); e2 != nil || !strings.HasPrefix(absDir, absCerts+string(os.PathSeparator)) {
			return "", "", false, time.Time{}, fmt.Errorf("invalid cert host directory %q", host)
		}
	}
	certPath = filepath.Join(dir, "fullchain.pem")
	keyPath = filepath.Join(dir, "privkey.pem")

	if _, err1 := os.Stat(certPath); err1 == nil {
		if _, err2 := os.Stat(keyPath); err2 == nil {
			notAfter = readCertExpiry(certPath)
			return certPath, keyPath, false, notAfter, nil
		}
	}

	if err = os.MkdirAll(dir, 0o755); err != nil {
		return "", "", false, time.Time{}, fmt.Errorf("create cert dir: %w", err)
	}

	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return "", "", false, time.Time{}, fmt.Errorf("generate ecdsa key: %w", err)
	}

	serialLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	serial, err := rand.Int(rand.Reader, serialLimit)
	if err != nil {
		return "", "", false, time.Time{}, err
	}

	sanHost := safeHost
	if strings.HasPrefix(strings.ToLower(sanHost), "panel-") && len(sanHost) > len("panel-") {
		sanHost = strings.TrimSpace(sanHost[len("panel-"):])
	}

	now := time.Now().UTC()
	notAfter = now.Add(365 * 24 * time.Hour)
	tmpl := x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName: sanHost,
		},
		NotBefore:             now.Add(-5 * time.Minute),
		NotAfter:              notAfter,
		KeyUsage:              x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	if ip := net.ParseIP(sanHost); ip != nil {
		tmpl.IPAddresses = []net.IP{ip}
	} else {
		tmpl.DNSNames = []string{sanHost}
	}

	derBytes, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &priv.PublicKey, priv)
	if err != nil {
		return "", "", false, time.Time{}, fmt.Errorf("create certificate: %w", err)
	}
	keyBytes, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		return "", "", false, time.Time{}, fmt.Errorf("marshal private key: %w", err)
	}

	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: derBytes})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyBytes})

	if err = os.WriteFile(certPath, certPEM, 0o644); err != nil {
		return "", "", false, time.Time{}, err
	}
	if err = os.WriteFile(keyPath, keyPEM, 0o644); err != nil {
		return "", "", false, time.Time{}, err
	}
	return certPath, keyPath, true, notAfter, nil
}

func readCertExpiry(certPath string) time.Time {
	raw, err := os.ReadFile(certPath)
	if err != nil {
		return time.Time{}
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		return time.Time{}
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return time.Time{}
	}
	return cert.NotAfter.UTC()
}

func SanitizeHostDir(h string) string {
	h = strings.ToLower(strings.TrimSpace(h))
	var b strings.Builder
	for _, r := range h {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '.' || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteRune('_')
		}
	}
	out := b.String()
	for strings.Contains(out, "..") {
		out = strings.ReplaceAll(out, "..", "_")
	}
	out = strings.Trim(out, ".")
	if out == "" {
		return "_"
	}
	return out
}

func IsValidCertDomain(raw string) bool {
	d := NormalizeDomain(raw)
	if d == "" || strings.HasPrefix(d, "**.") {
		return false
	}
	return IsValidDomainPattern(d)
}

func NormalizeDomain(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.TrimSuffix(s, ".")
	return s
}

func IsWildcardDomain(raw string) bool {
	return strings.HasPrefix(NormalizeDomain(raw), "*.")
}

func DomainDepth(raw string) int {
	d := NormalizeDomain(raw)
	if d == "" {
		return 0
	}
	d = strings.TrimPrefix(d, "*.")
	d = strings.TrimPrefix(d, "**.")
	return len(strings.Split(d, "."))
}

func IsValidDomainPattern(raw string) bool {
	d := NormalizeDomain(raw)
	if d == "" || len(d) > 253 {
		return false
	}
	if net.ParseIP(d) != nil {
		return true
	}
	if strings.HasPrefix(d, "**.") {
		d = d[3:]
		if !strings.Contains(d, ".") {
			return false
		}
	} else if strings.HasPrefix(d, "*.") {
		d = d[2:]
		if !strings.Contains(d, ".") {
			return false
		}
	}
	if strings.Contains(d, "*") || strings.Contains(d, "..") {
		return false
	}
	labels := strings.Split(d, ".")
	if len(labels) < 2 {
		return false
	}
	for _, lb := range labels {
		if len(lb) == 0 || len(lb) > 63 || lb[0] == '-' || lb[len(lb)-1] == '-' {
			return false
		}
		for _, ch := range lb {
			if !((ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '-' || ch == '_') {
				return false
			}
		}
	}
	return true
}

func CertPatternCoversHost(pattern, host string) bool {
	p := NormalizeDomain(pattern)
	h := NormalizeDomain(host)
	if p == "" || h == "" {
		return false
	}
	if p == h {
		return true
	}
	if strings.HasPrefix(p, "*.") {
		suffix := p[1:]
		if strings.HasSuffix(h, suffix) && len(h) > len(suffix) {
			prefix := h[:len(h)-len(suffix)]
			return len(prefix) > 0 && !strings.Contains(prefix, ".")
		}
	}
	return false
}

func CertMatchesHost(domain string, sans []string, host string) (matched bool, exact bool, matchedPattern string) {
	h := NormalizeDomain(host)
	if h == "" {
		return false, false, ""
	}
	var wildPattern string
	check := func(pat string) bool {
		p := NormalizeDomain(pat)
		if p == "" {
			return false
		}
		if p == h {
			matchedPattern = p
			return true
		}
		if wildPattern == "" && CertPatternCoversHost(p, h) {
			wildPattern = p
		}
		return false
	}
	if check(domain) {
		return true, true, matchedPattern
	}
	for _, s := range sans {
		if check(s) {
			return true, true, matchedPattern
		}
	}
	if wildPattern != "" {
		return true, false, wildPattern
	}
	return false, false, ""
}

func ExtractCertSANs(rawPEM []byte) []string {
	block, _ := pem.Decode(rawPEM)
	if block == nil {
		return nil
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	add := func(v string) {
		v = NormalizeDomain(v)
		if v != "" && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	for _, d := range cert.DNSNames {
		add(d)
	}
	for _, ip := range cert.IPAddresses {
		add(ip.String())
	}
	if len(out) == 0 && cert.Subject.CommonName != "" {
		add(cert.Subject.CommonName)
	}
	return out
}

func ExtractCertSANsFile(certPath string) []string {
	raw, err := os.ReadFile(certPath)
	if err != nil {
		return nil
	}
	return ExtractCertSANs(raw)
}

type CertCandidate struct {
	ID       string
	Domain   string
	SANs     []string
	Provider string
	CertPath string
	KeyPath  string
	NotAfter time.Time
}

type CertMatchResult struct {
	Candidate      CertCandidate
	Exact          bool
	MatchedPattern string
	CertSubdir     string
	CertPath       string
	KeyPath        string
	CATrusted      bool
}

func ResolveHostCert(certsDir string, candidates []CertCandidate, host string) (CertMatchResult, bool) {
	h := NormalizeDomain(host)
	if h == "" {
		return CertMatchResult{}, false
	}
	var best CertMatchResult
	bestRank := -1
	for _, c := range candidates {
		cPath := strings.TrimSpace(c.CertPath)
		kPath := strings.TrimSpace(c.KeyPath)
		subDir := SanitizeHostDir(c.Domain)
		if cPath == "" && certsDir != "" && subDir != "" {
			cPath = filepath.Join(certsDir, subDir, "fullchain.pem")
		}
		if kPath == "" && certsDir != "" && subDir != "" {
			kPath = filepath.Join(certsDir, subDir, "privkey.pem")
		}
		if cPath == "" || kPath == "" {
			continue
		}
		if _, err := os.Stat(cPath); err != nil {
			continue
		}
		if _, err := os.Stat(kPath); err != nil {
			continue
		}
		sans := c.SANs
		if len(sans) == 0 {
			sans = ExtractCertSANsFile(cPath)
		}
		matched, exact, pat := CertMatchesHost(c.Domain, sans, h)
		if !matched {
			continue
		}
		caTrusted := c.Provider == "acme" || c.Provider == "custom"
		rank := 0
		if caTrusted {
			rank += 100
		}
		if exact {
			rank += 20
		} else {
			rank += 10
		}
		if !c.NotAfter.IsZero() && time.Now().UTC().Before(c.NotAfter) {
			rank += 5
		}
		if certsDir != "" {
			rel, err := filepath.Rel(certsDir, filepath.Dir(cPath))
			if err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
				subDir = filepath.ToSlash(rel)
			}
		}
		if rank > bestRank || (rank == bestRank && c.NotAfter.After(best.Candidate.NotAfter)) {
			bestRank = rank
			best = CertMatchResult{
				Candidate:      c,
				Exact:          exact,
				MatchedPattern: pat,
				CertSubdir:     subDir,
				CertPath:       cPath,
				KeyPath:        kPath,
				CATrusted:      caTrusted,
			}
		}
	}
	return best, bestRank >= 0
}
