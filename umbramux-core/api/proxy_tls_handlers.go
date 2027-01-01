package api

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/model"
)

var certSubdirPathRe = regexp.MustCompile(`/etc/umbramux/certs/[^/\s"']+/`)

type proxyTLSBindRequest struct {
	CertDomain      string `json:"cert_domain"`
	SNI             string `json:"sni"`
	FallbackTarget  string `json:"fallback_target"`
	ApplyTemplate   string `json:"apply_template"`
	SiteTitle       string `json:"site_title"`
	AllowSelfSigned bool   `json:"allow_self_signed"`
}

func (s *Server) handleProxyTLSBind(w http.ResponseWriter, r *http.Request, instID string) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, fmt.Errorf("method not allowed"))
		return
	}
	inst, ok := s.store.GetInstance(instID)
	if !ok {
		writeErr(w, http.StatusNotFound, fmt.Errorf("instance %q not found", instID))
		return
	}
	var body proxyTLSBindRequest
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}

	sni := strings.TrimSpace(body.SNI)
	certDomain := strings.TrimSpace(body.CertDomain)
	if sni == "" {
		sni = certDomain
	}
	if certDomain == "" {
		certDomain = sni
	}
	fallback := strings.TrimSpace(body.FallbackTarget)
	if strings.ContainsAny(fallback, "\r\n;`") {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid characters in fallback_target"))
		return
	}

	if sni != "" {
		for _, other := range s.store.ListInstances() {
			if other.ID == inst.ID {
				continue
			}
			if other.Category != model.CategoryProxy && other.Category != model.CategoryLegacy {
				continue
			}
			if other.TLSCertDomain != "" && strings.EqualFold(other.TLSCertDomain, sni) {
				writeJSON(w, http.StatusConflict, map[string]any{
					"error":      fmt.Sprintf("domain %q is already locked by proxy instance %q", sni, other.ID),
					"error_code": "DOMAIN_LOCKED",
					"owner":      other.ID,
				})
				return
			}
		}
		for _, rt := range s.store.ListSNIRoutes() {
			if rt.Domain == "" || !strings.EqualFold(rt.Domain, sni) {
				continue
			}
			if rt.Target != "" && !strings.Contains(rt.Target, inst.ID) {
				writeJSON(w, http.StatusConflict, map[string]any{
					"error":      fmt.Sprintf("SNI domain %q is already locked on port 443 by route %q (%s)", sni, rt.ID, rt.Target),
					"error_code": "DOMAIN_LOCKED",
					"route_id":   rt.ID,
				})
				return
			}
		}
	}

	var warnings []string
	selfSignedWarning := false
	resolvedMatched := false
	resolvedCA := false
	resolvedPattern := ""
	resolvedSubdir := ""
	if s.certs != nil && certDomain != "" {
		resCert, found := s.certs.ResolveForHost(certDomain)
		if !found {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("no certificate in shared certs/ store matches %q (issue ACME or upload first)", certDomain))
			return
		}
		resolvedMatched = true
		resolvedCA = resCert.CATrusted
		resolvedPattern = resCert.MatchedPattern
		resolvedSubdir = strings.TrimSpace(resCert.CertSubdir)
		if !resCert.CATrusted {
			selfSignedWarning = true
			msg := fmt.Sprintf("Certificate %q is self-signed. Public 443 camouflage (VVT / NaiveProxy) strongly requires a CA-trusted ACME certificate.", certDomain)
			warnings = append(warnings, msg)
			if !body.AllowSelfSigned {
				writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
					"error":               msg,
					"error_code":          "SELF_SIGNED_CONFIRM_REQUIRED",
					"self_signed_warning": true,
					"cert_domain":         certDomain,
				})
				return
			}
		}
	}

	appliedTpl := ""
	if tplID := strings.TrimSpace(body.ApplyTemplate); tplID != "" && s.ingress != nil {
		if _, err := s.ingress.ApplyTemplate(tplID, strings.TrimSpace(body.SiteTitle)); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		appliedTpl = tplID
		if tplID == "aether-1887" {
			warnings = append(warnings, "aether-1887 is a built-in artistic demo page; consider a custom static site for high-stealth deployments.")
		}
	}

	configUpdated := false
	if resolvedMatched && resolvedSubdir != "" && s.orch != nil {
		instDir := s.orch.InstanceDir(inst.ID)
		for _, cfgName := range []string{"Caddyfile", "config.json", "config.yaml"} {
			cfgPath := filepath.Join(instDir, cfgName)
			raw, rErr := os.ReadFile(cfgPath)
			if rErr != nil || len(raw) == 0 {
				continue
			}
			orig := string(raw)
			if !certSubdirPathRe.MatchString(orig) {
				continue
			}
			replaced := certSubdirPathRe.ReplaceAllString(orig, "/etc/umbramux/certs/"+resolvedSubdir+"/")
			if replaced != orig {
				_ = s.store.AddSnapshot(model.Snapshot{
					ID:         "snap-" + config.RandomHex(4),
					InstanceID: inst.ID,
					Note:       "auto-backup before TLS cert bind",
					Files:      map[string]string{cfgName: orig},
					CreatedAt:  time.Now().UTC(),
				})
				if wErr := os.WriteFile(cfgPath, []byte(replaced), 0o600); wErr == nil {
					configUpdated = true
				}
			}
		}
	}

	if certDomain != "" {
		inst.TLSCertDomain = certDomain
	}
	if fallback != "" {
		inst.FallbackTarget = fallback
	}
	if inst.ProxyConfig != nil {
		if sni != "" {
			inst.ProxyConfig.SNI = sni
		}
		if certDomain != "" {
			inst.ProxyConfig.SharedCertHost = certDomain
		}
		if inst.ProxyConfig.Params == nil {
			inst.ProxyConfig.Params = map[string]any{}
		}
		if sni != "" {
			inst.ProxyConfig.Params["sni"] = sni
		}
		if certDomain != "" {
			inst.ProxyConfig.Params["shared_cert_host"] = certDomain
		}
	}
	inst.UpdatedAt = time.Now().UTC()
	if err := s.store.UpsertInstance(inst); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}

	if sni != "" {
		for _, rt := range s.store.ListSNIRoutes() {
			if rt.Target != "" && strings.Contains(rt.Target, inst.ID) {
				rt.Domain = sni
				_ = s.store.UpsertSNIRoute(rt)
			}
		}
	}

	for _, n := range s.store.ListNodes() {
		if n.InstanceID == inst.ID {
			if sni != "" {
				n.SNI = sni
			}
			if n.Extra == nil {
				n.Extra = map[string]string{}
			}
			if resolvedMatched && !resolvedCA {
				n.Extra["insecure"] = "1"
			} else if resolvedMatched && resolvedCA {
				delete(n.Extra, "insecure")
			}
			_ = s.store.UpsertNode(n)
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"instance":            inst,
		"cert_matched":        resolvedMatched,
		"cert_ca_trusted":     resolvedCA,
		"cert_pattern":        resolvedPattern,
		"cert_subdir":         resolvedSubdir,
		"config_updated":      configUpdated,
		"self_signed_warning": selfSignedWarning,
		"fallback_target":     inst.FallbackTarget,
		"applied_template":    appliedTpl,
		"warnings":            warnings,
	})
}
