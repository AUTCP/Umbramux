package api

import (
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/umbramux/umbramux/umbramux-core/certs"
	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/netutil"
	"github.com/umbramux/umbramux/umbramux-core/portmgr"
)

func (s *Server) dispatchPortsCertsAPI(w http.ResponseWriter, r *http.Request, rel string, parts []string) (handled bool) {
	handled = true
	switch {
	case rel == "ports" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, s.portMgr.Matrix())
	case rel == "ports/topology" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, s.portMgr.ActivePortsOverview(s.cfg.Snapshot().ListenAddr))
	case len(parts) == 4 && parts[0] == "ports" && parts[3] == "topology" && r.Method == http.MethodGet:
		p, err := strconv.Atoi(parts[1])
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		detail, err := s.portMgr.PortTopology(p, parts[2], s.cfg.Snapshot().ListenAddr)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, detail)
	case rel == "ports/debug" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, s.portMgr.DebugReport())
	case rel == "ports/outer-status" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, s.portMgr.OuterStatus())
	case rel == "ports/promote" && r.Method == http.MethodPost:
		var body struct {
			Port     int    `json:"port"`
			Protocol string `json:"protocol"`
			Reload   bool   `json:"reload"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if body.Protocol == "" {
			body.Protocol = "tcp"
		}
		res, err := s.portMgr.PromoteBypassToManaged(r.Context(), body.Port, body.Protocol, body.Reload)
		if err != nil {
			writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "result": res})
			return
		}
		writeJSON(w, http.StatusOK, res)
	case rel == "ports/policies" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, s.portMgr.EnsureDefaultPolicies())
	case rel == "ports/preview" && r.Method == http.MethodGet:
		cfgText, bindings := s.portMgr.PreviewConfig()
		writeJSON(w, http.StatusOK, map[string]any{
			"gateway":  s.portMgr.GetGatewayConfig(),
			"bindings": bindings,
			"config":   cfgText,
		})
	case rel == "ports/gateway" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, s.portMgr.GetGatewayConfig())
	case rel == "ports/gateway" && r.Method == http.MethodPut:
		var body model.PortGatewayConfig
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		gw, err := s.portMgr.SetGatewayConfig(body)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, gw)
	case rel == "ports/hopping" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, s.portMgr.ListPortHopping())
	case rel == "ports/hopping" && r.Method == http.MethodPost:
		var rule model.PortHoppingRule
		if err := decodeJSON(r, &rule); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		created, err := s.portMgr.AddPortHopping(rule)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusCreated, created)
	case rel == "ports/hopping/apply" && r.Method == http.MethodPost:
		res, err := s.portMgr.ApplyPortHopping(r.Context())
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error(), "result": res})
			return
		}
		writeJSON(w, http.StatusOK, res)
	case len(parts) == 3 && parts[0] == "ports" && parts[1] == "hopping" && r.Method == http.MethodDelete:

		syncKernel := r.URL.Query().Get("sync") != "false"
		if err := s.portMgr.DeletePortHopping(r.Context(), parts[2], syncKernel); err != nil {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"deleted": parts[2]})
	case rel == "ports/policy" && r.Method == http.MethodPut:
		var body struct {
			Port            int                    `json:"port"`
			Protocol        string                 `json:"protocol"`
			Mode            model.PortTakeoverMode `json:"mode"`
			BypassInstance  string                 `json:"bypass_instance"`
			DefaultAction   string                 `json:"default_action"`
			DefaultTarget   string                 `json:"default_target"`
			ProbeMonitoring bool                   `json:"probe_monitoring"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		pol, err := s.portMgr.SetPortMode(body.Port, body.Protocol, body.Mode, body.BypassInstance, body.DefaultAction, body.DefaultTarget, body.ProbeMonitoring)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, pol)
	case rel == "ports/apply" && r.Method == http.MethodPost:
		var body struct {
			AutoArbitrate bool `json:"auto_arbitrate"`
			Reload        bool `json:"reload"`
		}
		_ = decodeJSON(r, &body)
		res, err := s.portMgr.Apply(r.Context(), body.AutoArbitrate, body.Reload)
		if err != nil {
			writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "result": res})
			return
		}
		writeJSON(w, http.StatusOK, res)
	case rel == "ports/active-probes" && r.Method == http.MethodGet:
		hrs, _ := strconv.Atoi(r.URL.Query().Get("window_hours"))
		assess := s.portMgr.AssessActiveProbes(hrs)
		if r.URL.Query().Get("format") == "widget" {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, assess.RenderWidgetLang(s.cfg.GetLanguage()))
			return
		}
		writeJSON(w, http.StatusOK, assess)
	case len(parts) == 3 && parts[0] == "ports" && r.Method == http.MethodDelete:
		p, err := strconv.Atoi(parts[1])
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		proto := strings.ToLower(strings.TrimSpace(parts[2]))
		if err := s.portMgr.DeletePortPolicy(r.Context(), p, proto); err != nil {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"deleted": fmt.Sprintf("%d/%s", p, proto)})
	case len(parts) == 4 && parts[0] == "ports" && parts[3] == "snippet" && r.Method == http.MethodPut:
		p, err := strconv.Atoi(parts[1])
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		var body struct {
			Snippet string `json:"snippet"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		pol, err := s.portMgr.SetPortCustomSnippet(p, parts[2], body.Snippet)
		if err != nil {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		writeJSON(w, http.StatusOK, pol)
	case len(parts) == 5 && parts[0] == "ports" && parts[3] == "rules" && parts[4] == "reorder" && r.Method == http.MethodPut:
		p, err := strconv.Atoi(parts[1])
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		var body struct {
			RuleIDs []string `json:"rule_ids"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		pol, err := s.portMgr.ReorderRules(p, parts[2], body.RuleIDs)
		if err != nil {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		writeJSON(w, http.StatusOK, pol)
	case len(parts) == 4 && parts[0] == "ports" && parts[3] == "rules" && r.Method == http.MethodPost:
		p, err := strconv.Atoi(parts[1])
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		var rule model.PortRule
		if err := decodeJSON(r, &rule); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		pol, err := s.portMgr.AddRule(p, parts[2], rule)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusCreated, pol)
	case len(parts) == 5 && parts[0] == "ports" && parts[3] == "rules" && r.Method == http.MethodPut:
		p, err := strconv.Atoi(parts[1])
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		var rule model.PortRule
		if err := decodeJSON(r, &rule); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		pol, err := s.portMgr.UpdateRule(p, parts[2], parts[4], rule)
		if err != nil {
			code := http.StatusBadRequest
			if strings.Contains(err.Error(), "not found") {
				code = http.StatusNotFound
			}
			writeErr(w, code, err)
			return
		}
		_ = s.portMgr.SyncOuterRouter(r.Context())
		if _, hasMid := s.store.GetInstance(portmgr.MidNginxInstanceID); hasMid {
			_, _ = s.portMgr.ApplyMidNginx(r.Context(), true)
		}
		writeJSON(w, http.StatusOK, pol)
	case len(parts) == 5 && parts[0] == "ports" && parts[3] == "rules" && r.Method == http.MethodDelete:
		p, err := strconv.Atoi(parts[1])
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		pol, err := s.portMgr.DeleteRule(p, parts[2], parts[4])
		if err != nil {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		_ = s.portMgr.SyncOuterRouter(r.Context())
		if _, hasMid := s.store.GetInstance(portmgr.MidNginxInstanceID); hasMid {
			_, _ = s.portMgr.ApplyMidNginx(r.Context(), true)
		}
		writeJSON(w, http.StatusOK, pol)

	case rel == "mid-nginx/routes" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, s.portMgr.ListMidNginxRoutes())
	case rel == "mid-nginx/routes" && r.Method == http.MethodPost:
		var body struct {
			ID           string `json:"id"`
			Domain       string `json:"domain"`
			CertDomain   string `json:"cert_domain"`
			HTTPPath     string `json:"http_path"`
			TargetType   string `json:"target_type"`
			Target       string `json:"target"`
			EnableWS     bool   `json:"enable_ws"`
			Enabled      *bool  `json:"enabled"`
			Notes        string `json:"notes"`
			BindOuter443 *bool  `json:"bind_outer_443"`
			ApplyNow     *bool  `json:"apply_now"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		enabled := true
		if body.Enabled != nil {
			enabled = *body.Enabled
		}
		bind443 := true
		if body.BindOuter443 != nil {
			bind443 = *body.BindOuter443
		}
		applyNow := true
		if body.ApplyNow != nil {
			applyNow = *body.ApplyNow
		}
		midReq := model.MidNginxRoute{
			ID:         body.ID,
			Domain:     body.Domain,
			CertDomain: body.CertDomain,
			HTTPPath:   body.HTTPPath,
			TargetType: body.TargetType,
			Target:     body.Target,
			EnableWS:   body.EnableWS,
			Enabled:    enabled,
			Notes:      body.Notes,
		}
		route, err := s.portMgr.AddMidNginxRoute(r.Context(), midReq, bind443, applyNow)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusCreated, route)
	case len(parts) == 3 && parts[0] == "mid-nginx" && parts[1] == "routes" && r.Method == http.MethodDelete:
		applyNow := r.URL.Query().Get("apply") != "false"
		if err := s.portMgr.DeleteMidNginxRoute(r.Context(), parts[2], applyNow); err != nil {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"deleted": parts[2]})
	case rel == "mid-nginx/apply" && r.Method == http.MethodPost:
		var body struct {
			Reload *bool `json:"reload"`
		}
		_ = decodeJSON(r, &body)
		reload := true
		if body.Reload != nil {
			reload = *body.Reload
		}
		res, err := s.portMgr.ApplyMidNginx(r.Context(), reload)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error(), "result": res})
			return
		}
		_ = s.portMgr.SyncOuterRouter(r.Context())
		writeJSON(w, http.StatusOK, res)
	case rel == "mid-nginx/preview" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]string{"config": s.portMgr.RenderMidNginxConfig()})

	case rel == "sni-routes" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, s.store.ListSNIRoutes())
	case rel == "sni-routes" && r.Method == http.MethodPost:
		var route model.SNIRoute
		if err := decodeJSON(r, &route); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if route.ID == "" {
			route.ID = "sni-" + config.RandomHex(4)
		}
		if err := s.store.UpsertSNIRoute(route); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusCreated, route)
	case rel == "sni-routes/sync" && r.Method == http.MethodPost:
		var body struct {
			DefaultFallback string `json:"default_fallback"`
			Reload          bool   `json:"reload"`
		}
		_ = decodeJSON(r, &body)
		res, err := s.ingress.SyncNginxRouter(r.Context(), body.DefaultFallback, body.Reload)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	case len(parts) == 2 && parts[0] == "sni-routes" && r.Method == http.MethodDelete:
		if err := s.store.DeleteSNIRoute(parts[1]); err != nil {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"deleted": parts[1]})

	case rel == "webroot/templates" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, s.ingress.Templates())
	case rel == "webroot/apply-template" && r.Method == http.MethodPost:
		var body struct {
			TemplateID string `json:"template_id"`
			SiteTitle  string `json:"site_title"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		path, err := s.ingress.ApplyTemplate(body.TemplateID, body.SiteTitle)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"template_id": body.TemplateID, "written": path})
	case rel == "webroot/files" && r.Method == http.MethodGet:
		files, err := s.ingress.ListWebrootFiles()
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, files)
	case rel == "webroot/file" && r.Method == http.MethodGet:
		p := strings.TrimSpace(r.URL.Query().Get("path"))
		data, err := s.ingress.ReadWebrootFile(p)
		if err != nil {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"path": p, "content": string(data), "size": len(data)})
	case rel == "webroot/file" && r.Method == http.MethodPut:
		p := strings.TrimSpace(r.URL.Query().Get("path"))
		var body struct {
			Path    string `json:"path"`
			Content string `json:"content"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if p == "" {
			p = strings.TrimSpace(body.Path)
		}
		if err := s.ingress.WriteWebrootFile(p, []byte(body.Content)); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"written": p})
	case rel == "webroot/file" && r.Method == http.MethodDelete:
		p := r.URL.Query().Get("path")
		if err := s.ingress.DeleteWebrootFile(p); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"deleted": p})

	case rel == "certs" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, s.certs.ListWithStatus())
	case rel == "certs/resolve" && r.Method == http.MethodGet:
		host := strings.TrimSpace(r.URL.Query().Get("host"))
		if host == "" {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("host query parameter is required"))
			return
		}
		res, _ := s.certs.ResolveForHost(host)
		writeJSON(w, http.StatusOK, res)
	case rel == "certs" && r.Method == http.MethodPost:
		var cert model.Certificate
		if err := decodeJSON(r, &cert); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if cert.ID == "" {
			cert.ID = "cert-" + config.RandomHex(4)
		}
		if err := s.store.UpsertCertificate(cert); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusCreated, cert)
	case rel == "certs/acme" && r.Method == http.MethodPost:
		var req certs.ACMERequest
		if err := decodeJSON(r, &req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		cert, out, err := s.certs.IssueACME(r.Context(), req)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		s.syncPanelCertIfMatched(cert)
		var reloaded []string
		if s.portMgr != nil {
			if _, hasMid := s.store.GetInstance(portmgr.MidNginxInstanceID); hasMid {
				_, _ = s.portMgr.ApplyMidNginx(r.Context(), true)
			}
		}
		if s.runtime != nil {
			reloaded = s.runtime.ReloadCertConsumers(r.Context(), []string{cert.Domain})
		}
		writeJSON(w, http.StatusCreated, map[string]any{"certificate": cert, "output": out, "reloaded": reloaded})
	case rel == "certs/upload" && r.Method == http.MethodPost:
		var body struct {
			Domain  string `json:"domain"`
			CertPEM string `json:"cert_pem"`
			KeyPEM  string `json:"key_pem"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		cert, err := s.certs.UploadCustom(body.Domain, body.CertPEM, body.KeyPEM)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		s.syncPanelCertIfMatched(cert)
		if s.portMgr != nil {
			if _, hasMid := s.store.GetInstance(portmgr.MidNginxInstanceID); hasMid {
				_, _ = s.portMgr.ApplyMidNginx(r.Context(), true)
			}
		}
		if s.runtime != nil {
			s.runtime.ReloadCertConsumers(r.Context(), []string{cert.Domain})
		}
		writeJSON(w, http.StatusCreated, cert)
	case rel == "certs/renew" && r.Method == http.MethodPost:
		withinDays := 30
		if d, err := strconv.Atoi(r.URL.Query().Get("within_days")); err == nil && d > 0 {
			withinDays = d
		}
		rep := s.certs.RenewDue(r.Context(), withinDays)
		if len(rep.Renewed) > 0 && s.runtime != nil {
			s.runtime.ReloadCertConsumers(r.Context(), rep.Renewed)
		}
		writeJSON(w, http.StatusOK, rep)
	case len(parts) == 2 && parts[0] == "certs" && r.Method == http.MethodDelete:
		if err := s.certs.DeleteCertificate(parts[1]); err != nil {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		if s.portMgr != nil {
			if _, hasMid := s.store.GetInstance(portmgr.MidNginxInstanceID); hasMid {
				_, _ = s.portMgr.ApplyMidNginx(r.Context(), true)
			}
		}
		writeJSON(w, http.StatusOK, map[string]string{"deleted": parts[1]})

	default:
		return false
	}
	return true
}

func (s *Server) syncPanelCertIfMatched(cert model.Certificate) {
	if cert.CertPath == "" || cert.KeyPath == "" {
		return
	}
	snap := s.cfg.Snapshot()
	host := strings.TrimSpace(snap.PanelTLSDomain)
	if host == "" {
		return
	}
	if ok, _, _ := netutil.CertMatchesHost(cert.Domain, cert.SANs, host); ok {
		_ = s.cfg.Update(func(c *config.Config) error {
			c.PanelTLSCert = cert.CertPath
			c.PanelTLSKey = cert.KeyPath
			return nil
		})
	}
}
