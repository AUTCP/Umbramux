package certs

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/docker"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/netutil"
	"github.com/umbramux/umbramux/umbramux-core/store"
)

const acmeImage = "neilpang/acme.sh:latest"

type ACMERequest struct {
	Domain      string            `json:"domain"`
	AltDomains  []string          `json:"alt_domains,omitempty"`
	Email       string            `json:"email"`
	Challenge   string            `json:"challenge"`
	DNSProvider string            `json:"dns_provider,omitempty"`
	Env         map[string]string `json:"env,omitempty"`
	Server      string            `json:"server,omitempty"`
	Profile     string            `json:"profile,omitempty"`
	Staging     bool              `json:"staging,omitempty"`
}

type ResolvedCert struct {
	Matched        bool              `json:"matched"`
	Host           string            `json:"host"`
	Exact          bool              `json:"exact"`
	CATrusted      bool              `json:"ca_trusted"`
	MatchedPattern string            `json:"matched_pattern,omitempty"`
	CertSubdir     string            `json:"cert_subdir,omitempty"`
	CertPath       string            `json:"cert_path,omitempty"`
	KeyPath        string            `json:"key_path,omitempty"`
	Certificate    model.Certificate `json:"certificate,omitempty"`
}

type CertStatus struct {
	model.Certificate
	DaysLeft     int      `json:"days_left"`
	Expired      bool     `json:"expired"`
	ExpiringSoon bool     `json:"expiring_soon"`
	BoundTo      []string `json:"bound_to,omitempty"`
}

type RenewReport struct {
	Checked int      `json:"checked"`
	Renewed []string `json:"renewed"`
	Failed  []string `json:"failed,omitempty"`
	Skipped []string `json:"skipped,omitempty"`
}

type Manager struct {
	cfg    *config.Config
	store  *store.Store
	runner docker.Runner
}

func NewManager(cfg *config.Config, st *store.Store, runner docker.Runner) *Manager {
	if runner == nil {
		runner = docker.ExecRunner{}
	}
	return &Manager{cfg: cfg, store: st, runner: runner}
}

func (m *Manager) ListWithStatus() []CertStatus {
	certs := m.store.ListCertificates()
	now := time.Now().UTC()
	out := make([]CertStatus, 0, len(certs))
	for _, c := range certs {
		if c.NotAfter.IsZero() && c.CertPath != "" {
			if exp, err := parseCertExpiryFile(c.CertPath); err == nil {
				c.NotAfter = exp
			}
		}
		if len(c.SANs) == 0 && c.CertPath != "" {
			c.SANs = netutil.ExtractCertSANsFile(c.CertPath)
		}
		if !c.IsWildcard {
			c.IsWildcard = certHasWildcard(c.Domain, c.SANs)
		}
		days := 0
		expired := false
		if !c.NotAfter.IsZero() {
			days = int(c.NotAfter.Sub(now).Hours() / 24)
			expired = now.After(c.NotAfter)
		}
		soonThreshold := 30
		if isIPHost(c.Domain) {
			soonThreshold = 2
		}
		out = append(out, CertStatus{
			Certificate:  c,
			DaysLeft:     days,
			Expired:      expired,
			ExpiringSoon: !c.NotAfter.IsZero() && days <= soonThreshold,
			BoundTo:      m.CertConsumersForCert(c),
		})
	}
	return out
}

func (m *Manager) ResolveForHost(host string) (ResolvedCert, bool) {
	list := m.store.ListCertificates()
	cands := make([]netutil.CertCandidate, 0, len(list))
	byID := make(map[string]model.Certificate, len(list))
	for _, c := range list {
		byID[c.ID] = c
		cands = append(cands, netutil.CertCandidate{
			ID:       c.ID,
			Domain:   c.Domain,
			SANs:     c.SANs,
			Provider: c.Provider,
			CertPath: c.CertPath,
			KeyPath:  c.KeyPath,
			NotAfter: c.NotAfter,
		})
	}
	res, ok := netutil.ResolveHostCert(m.cfg.CertsDir(), cands, host)
	if !ok {
		return ResolvedCert{Matched: false, Host: netutil.NormalizeDomain(host)}, false
	}
	return ResolvedCert{
		Matched:        true,
		Host:           netutil.NormalizeDomain(host),
		Exact:          res.Exact,
		CATrusted:      res.CATrusted,
		MatchedPattern: res.MatchedPattern,
		CertSubdir:     res.CertSubdir,
		CertPath:       res.CertPath,
		KeyPath:        res.KeyPath,
		Certificate:    byID[res.Candidate.ID],
	}, true
}

func (m *Manager) CertConsumers(domain string) []string {
	for _, c := range m.store.ListCertificates() {
		if strings.EqualFold(c.Domain, strings.TrimSpace(domain)) {
			return m.CertConsumersForCert(c)
		}
	}
	return m.CertConsumersForCert(model.Certificate{Domain: domain})
}

func (m *Manager) CertConsumersForCert(cert model.Certificate) []string {
	dom := netutil.NormalizeDomain(cert.Domain)
	if dom == "" {
		return nil
	}
	covers := func(target string) bool {
		t := netutil.NormalizeDomain(target)
		if t == "" {
			return false
		}
		if t == dom {
			return true
		}
		ok, _, _ := netutil.CertMatchesHost(cert.Domain, cert.SANs, t)
		return ok
	}
	seen := map[string]bool{}
	var out []string
	add := func(label string) {
		if !seen[label] {
			seen[label] = true
			out = append(out, label)
		}
	}

	for _, inst := range m.store.ListInstances() {
		if !inst.Enabled {
			continue
		}
		if covers(inst.TLSCertDomain) {
			prefix := "instance:"
			if inst.Category == model.CategoryProxy {
				prefix = "proxy:"
			}
			add(prefix + inst.ID)
		}
	}
	for _, r := range m.store.ListMidNginxRoutes() {
		if !r.Enabled {
			continue
		}
		cd := strings.TrimSpace(r.CertDomain)
		if cd == "" {
			cd = strings.TrimSpace(r.Domain)
		}
		if covers(cd) || covers(r.Domain) {
			add("mid-nginx:" + r.Domain)
		}
	}
	for _, p := range m.store.ListPortPolicies() {
		for _, r := range p.Rules {
			if !r.Enabled {
				continue
			}
			if r.TargetType != "https_proxy" && r.TargetType != "panel_backend" {
				continue
			}
			cd := strings.TrimSpace(r.CertDomain)
			if cd == "" {
				cd = strings.TrimSpace(r.SNI)
			}
			if covers(cd) || covers(r.SNI) {
				add(fmt.Sprintf("port:%d/%s:%s", p.Port, p.Protocol, r.SNI))
			}
		}
	}
	if covers(m.cfg.Snapshot().PanelTLSDomain) {
		add("panel:webui")
	}
	return out
}

func (m *Manager) ClearInsecureFlagForDomain(domain string) {
	m.ClearInsecureFlagForCert(model.Certificate{Domain: domain})
}

func (m *Manager) ClearInsecureFlagForCert(cert model.Certificate) {
	if netutil.NormalizeDomain(cert.Domain) == "" {
		return
	}
	for _, n := range m.store.ListNodes() {
		if n.Extra == nil || n.Extra["insecure"] != "1" {
			continue
		}
		sni := strings.TrimSpace(n.SNI)
		var matched bool
		if sni != "" {
			matched, _, _ = netutil.CertMatchesHost(cert.Domain, cert.SANs, sni)
		} else {
			matched, _, _ = netutil.CertMatchesHost(cert.Domain, cert.SANs, n.Address)
		}
		if matched {
			delete(n.Extra, "insecure")
			_ = m.store.UpsertNode(n)
		}
	}
}

func certHasWildcard(domain string, sans []string) bool {
	if netutil.IsWildcardDomain(domain) {
		return true
	}
	for _, s := range sans {
		if netutil.IsWildcardDomain(s) {
			return true
		}
	}
	return false
}

func (m *Manager) DeleteCertificate(idOrDomain string) error {
	var target *model.Certificate
	for _, c := range m.store.ListCertificates() {
		if c.ID == idOrDomain || strings.EqualFold(c.Domain, idOrDomain) {
			cp := c
			target = &cp
			break
		}
	}
	deleteKey := idOrDomain
	if target != nil {
		deleteKey = target.ID
	}
	if err := m.store.DeleteCertificate(deleteKey); err != nil {
		return err
	}
	if target != nil {
		safeDir := filepath.Join(m.cfg.CertsDir(), sanitizeDomain(target.Domain))
		if absCerts, e1 := filepath.Abs(m.cfg.CertsDir()); e1 == nil {
			if absDir, e2 := filepath.Abs(safeDir); e2 == nil && strings.HasPrefix(absDir, absCerts+string(os.PathSeparator)) {
				_ = os.RemoveAll(absDir)
			}
		}
	}
	return nil
}

func (m *Manager) UploadCustom(domain, certPEM, keyPEM string) (model.Certificate, error) {
	domain = netutil.NormalizeDomain(domain)
	if domain == "" {
		return model.Certificate{}, fmt.Errorf("domain is required")
	}
	if !netutil.IsValidCertDomain(domain) {
		return model.Certificate{}, fmt.Errorf("invalid certificate domain %q", domain)
	}
	if strings.TrimSpace(certPEM) == "" || strings.TrimSpace(keyPEM) == "" {
		return model.Certificate{}, fmt.Errorf("both cert_pem and key_pem are required")
	}

	if _, err := tls.X509KeyPair([]byte(certPEM), []byte(keyPEM)); err != nil {
		return model.Certificate{}, fmt.Errorf("invalid certificate/key pair: %w", err)
	}
	notAfter, err := parseCertExpiryBytes([]byte(certPEM))
	if err != nil {
		return model.Certificate{}, fmt.Errorf("parse x509 certificate: %w", err)
	}

	dir := filepath.Join(m.cfg.CertsDir(), sanitizeDomain(domain))
	absCerts, e1 := filepath.Abs(m.cfg.CertsDir())
	absDir, e2 := filepath.Abs(dir)
	if e1 != nil || e2 != nil || !strings.HasPrefix(absDir, absCerts+string(os.PathSeparator)) {
		return model.Certificate{}, fmt.Errorf("certificate path escapes certs directory")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return model.Certificate{}, err
	}
	certPath := filepath.Join(dir, "fullchain.pem")
	keyPath := filepath.Join(dir, "privkey.pem")
	if err := os.WriteFile(certPath, []byte(certPEM), 0o644); err != nil {
		return model.Certificate{}, err
	}
	if err := os.WriteFile(keyPath, []byte(keyPEM), 0o644); err != nil {
		return model.Certificate{}, err
	}

	sans := netutil.ExtractCertSANs([]byte(certPEM))
	if len(sans) == 0 {
		sans = []string{netutil.NormalizeDomain(domain)}
	}
	cert := model.Certificate{
		ID:         m.existingOrNewID(domain),
		Domain:     netutil.NormalizeDomain(domain),
		SANs:       sans,
		IsWildcard: certHasWildcard(domain, sans),
		Provider:   "custom",
		CertPath:   certPath,
		KeyPath:    keyPath,
		NotAfter:   notAfter,
		AutoRenew:  false,
	}
	if err := m.store.UpsertCertificate(cert); err != nil {
		return model.Certificate{}, err
	}
	m.ClearInsecureFlagForCert(cert)
	return cert, nil
}

func (m *Manager) IssueACME(ctx context.Context, req ACMERequest) (model.Certificate, string, error) {
	domain := netutil.NormalizeDomain(req.Domain)
	if domain == "" {
		return model.Certificate{}, "", fmt.Errorf("domain is required for ACME issuance")
	}
	if !netutil.IsValidCertDomain(domain) {
		return model.Certificate{}, "", fmt.Errorf("invalid certificate domain %q (ACME accepts exact domains or single-label *.domain)", domain)
	}
	allDomains := []string{domain}
	seenDom := map[string]bool{domain: true}
	for _, alt := range req.AltDomains {
		a := netutil.NormalizeDomain(alt)
		if a == "" || seenDom[a] {
			continue
		}
		if !netutil.IsValidCertDomain(a) {
			return model.Certificate{}, "", fmt.Errorf("invalid alt_domain %q (ACME accepts exact domains or single-label *.domain)", alt)
		}
		seenDom[a] = true
		allDomains = append(allDomains, a)
	}
	hasWild := certHasWildcard(domain, allDomains)
	hasIP := false
	for _, d := range allDomains {
		if isIPHost(d) {
			hasIP = true
			if !isPublicIPHost(d) {
				return model.Certificate{}, "", fmt.Errorf("public IP address is required for CA-signed IP certificates (got %q)", d)
			}
		}
	}
	challenge := strings.ToLower(strings.TrimSpace(req.Challenge))
	if challenge == "" {
		if hasWild {
			challenge = "dns"
		} else if hasIP {
			challenge = "standalone"
		} else {
			challenge = "webroot"
		}
	}
	if hasWild && challenge != "dns" {
		return model.Certificate{}, "", fmt.Errorf("wildcard certificates require challenge=dns with dns_provider")
	}
	if hasIP && challenge == "dns" {
		return model.Certificate{}, "", fmt.Errorf("IP address certificates do not support DNS-01 challenge; use standalone or webroot (HTTP-01 on port 80)")
	}
	caServer := strings.ToLower(strings.TrimSpace(req.Server))
	if caServer == "" {
		caServer = "letsencrypt"
	}
	certProfile := strings.TrimSpace(req.Profile)
	if hasIP && certProfile == "" {
		certProfile = "shortlived"
	}

	acmeStateDir := filepath.Join(m.cfg.DataDir, "acme")
	domainCertDir := filepath.Join(m.cfg.CertsDir(), sanitizeDomain(domain))
	if err := os.MkdirAll(acmeStateDir, 0o755); err != nil {
		return model.Certificate{}, "", err
	}
	if err := os.MkdirAll(domainCertDir, 0o755); err != nil {
		return model.Certificate{}, "", err
	}
	if err := os.MkdirAll(m.cfg.WebrootDir(), 0o755); err != nil {
		return model.Certificate{}, "", err
	}

	absAcme, _ := filepath.Abs(acmeStateDir)
	absCerts, _ := filepath.Abs(m.cfg.CertsDir())
	absWebroot, _ := filepath.Abs(m.cfg.WebrootDir())

	baseDockerArgs := []string{
		"run", "--rm",
		"-v", fmt.Sprintf("%s:/acme.sh", absAcme),
		"-v", fmt.Sprintf("%s:/out-certs", absCerts),
		"-v", fmt.Sprintf("%s:/srv/webroot", absWebroot),
	}
	for k, v := range req.Env {
		baseDockerArgs = append(baseDockerArgs, "-e", fmt.Sprintf("%s=%s", k, v))
	}
	issueDockerArgs := append([]string(nil), baseDockerArgs...)
	if challenge == "standalone" {
		issueDockerArgs = append(issueDockerArgs, "-p", "80:80")
	}

	issueCmd := []string{"--issue"}
	for _, d := range allDomains {
		issueCmd = append(issueCmd, "-d", d)
	}
	issueCmd = append(issueCmd, "--server", caServer, "--keylength", "ec-384")
	if certProfile != "" {
		issueCmd = append(issueCmd, "--certificate-profile", certProfile)
	}
	if hasIP || strings.EqualFold(certProfile, "shortlived") {
		issueCmd = append(issueCmd, "--days", "3")
	}
	if req.Email != "" {
		issueCmd = append(issueCmd, "--accountemail", req.Email)
	}
	if req.Staging {
		issueCmd = append(issueCmd, "--staging")
	}
	switch challenge {
	case "webroot":
		issueCmd = append(issueCmd, "-w", "/srv/webroot")
	case "standalone":
		issueCmd = append(issueCmd, "--standalone")
	case "dns":
		if req.DNSProvider == "" {
			return model.Certificate{}, "", fmt.Errorf("dns_provider is required when challenge=dns (e.g. dns_cf)")
		}
		issueCmd = append(issueCmd, "--dns", req.DNSProvider)
	default:
		return model.Certificate{}, "", fmt.Errorf("unsupported ACME challenge %q (use webroot, standalone, or dns)", challenge)
	}

	out1, err := m.runner.Run(ctx, "", m.cfg.GetDockerBin(), append(issueDockerArgs, append([]string{acmeImage}, issueCmd...)...)...)
	if err != nil {
		return model.Certificate{}, out1, fmt.Errorf("acme.sh issue failed: %w (%s)", err, strings.TrimSpace(out1))
	}

	safeDom := sanitizeDomain(domain)
	installCmd := []string{
		"--install-cert", "-d", domain, "--ecc",
		"--fullchain-file", fmt.Sprintf("/out-certs/%s/fullchain.pem", safeDom),
		"--key-file", fmt.Sprintf("/out-certs/%s/privkey.pem", safeDom),
	}
	out2, err := m.runner.Run(ctx, "", m.cfg.GetDockerBin(), append(append([]string(nil), baseDockerArgs...), append([]string{acmeImage}, installCmd...)...)...)
	combined := strings.TrimSpace(out1 + "\n" + out2)
	if err != nil {
		return model.Certificate{}, combined, fmt.Errorf("acme.sh install-cert failed: %w (%s)", err, strings.TrimSpace(out2))
	}

	certPath := filepath.Join(domainCertDir, "fullchain.pem")
	keyPath := filepath.Join(domainCertDir, "privkey.pem")
	_ = os.Chmod(certPath, 0o644)
	_ = os.Chmod(keyPath, 0o644)

	notAfter, parseErr := parseCertExpiryFile(certPath)
	if parseErr != nil {
		if hasIP {
			notAfter = time.Now().UTC().Add(6 * 24 * time.Hour)
		} else {
			notAfter = time.Now().UTC().Add(90 * 24 * time.Hour)
		}
	}
	sans := netutil.ExtractCertSANsFile(certPath)
	if len(sans) == 0 {
		sans = allDomains
	}

	cert := model.Certificate{
		ID:         m.existingOrNewID(domain),
		Domain:     domain,
		SANs:       sans,
		IsWildcard: certHasWildcard(domain, sans),
		Provider:   "acme",
		CertPath:   certPath,
		KeyPath:    keyPath,
		NotAfter:   notAfter,
		AutoRenew:  true,
	}
	if err := m.store.UpsertCertificate(cert); err != nil {
		return model.Certificate{}, combined, err
	}
	m.ClearInsecureFlagForCert(cert)
	return cert, combined, nil
}

func (m *Manager) RenewDue(ctx context.Context, withinDays int) RenewReport {
	if withinDays <= 0 {
		withinDays = 30
	}
	statuses := m.ListWithStatus()
	rep := RenewReport{Checked: len(statuses)}

	acmeStateDir := filepath.Join(m.cfg.DataDir, "acme")
	absAcme, _ := filepath.Abs(acmeStateDir)
	absCerts, _ := filepath.Abs(m.cfg.CertsDir())
	absWebroot, _ := filepath.Abs(m.cfg.WebrootDir())

	for _, st := range statuses {
		if !st.AutoRenew || st.Provider != "acme" {
			rep.Skipped = append(rep.Skipped, st.Domain)
			continue
		}
		effectiveWithin := withinDays
		if isIPHost(st.Domain) && effectiveWithin > 3 {
			effectiveWithin = 3
		}
		if !st.Expired && st.DaysLeft > effectiveWithin {
			rep.Skipped = append(rep.Skipped, st.Domain)
			continue
		}
		args := []string{
			"run", "--rm",
			"-v", fmt.Sprintf("%s:/acme.sh", absAcme),
			"-v", fmt.Sprintf("%s:/out-certs", absCerts),
			"-v", fmt.Sprintf("%s:/srv/webroot", absWebroot),
		}

		if acmeConf, rErr := os.ReadFile(filepath.Join(acmeStateDir, st.Domain+"_ecc", st.Domain+".conf")); rErr == nil {
			if strings.Contains(string(acmeConf), "Le_Webroot='no'") {
				args = append(args, "-p", "80:80")
			}
		}
		args = append(args, acmeImage, "--renew", "-d", st.Domain, "--ecc")
		if out, err := m.runner.Run(ctx, "", m.cfg.GetDockerBin(), args...); err != nil {

			var exitErr *exec.ExitError
			if (errors.As(err, &exitErr) && exitErr.ExitCode() == 2) || strings.Contains(strings.ToLower(out), "skip, next renewal time") {
				rep.Skipped = append(rep.Skipped, st.Domain)
				continue
			}
			rep.Failed = append(rep.Failed, fmt.Sprintf("%s: %v", st.Domain, err))
			continue
		}
		_ = os.Chmod(st.CertPath, 0o644)
		_ = os.Chmod(st.KeyPath, 0o644)
		if exp, err := parseCertExpiryFile(st.CertPath); err == nil {
			c := st.Certificate
			c.NotAfter = exp
			_ = m.store.UpsertCertificate(c)
		}
		rep.Renewed = append(rep.Renewed, st.Domain)
	}
	return rep
}

func isIPHost(host string) bool {
	return net.ParseIP(strings.TrimSpace(host)) != nil
}

func isPublicIPHost(host string) bool {
	ip := net.ParseIP(strings.TrimSpace(host))
	if ip == nil {
		return false
	}
	return !ip.IsLoopback() && !ip.IsPrivate() && !ip.IsLinkLocalUnicast() && !ip.IsLinkLocalMulticast() && !ip.IsUnspecified() && !ip.IsMulticast()
}

func (m *Manager) existingOrNewID(domain string) string {
	for _, c := range m.store.ListCertificates() {
		if strings.EqualFold(c.Domain, domain) {
			return c.ID
		}
	}
	return "cert-" + config.RandomHex(4)
}

func parseCertExpiryFile(path string) (time.Time, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return time.Time{}, err
	}
	return parseCertExpiryBytes(raw)
}

func parseCertExpiryBytes(raw []byte) (time.Time, error) {
	block, _ := pem.Decode(raw)
	if block == nil {
		return time.Time{}, fmt.Errorf("no PEM block found in certificate")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return time.Time{}, err
	}
	return cert.NotAfter.UTC(), nil
}

func sanitizeDomain(d string) string {
	return netutil.SanitizeHostDir(d)
}
