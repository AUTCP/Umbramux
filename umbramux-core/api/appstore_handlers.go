package api

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/umbramux/umbramux/umbramux-core/appstore"
	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/docker"
	"github.com/umbramux/umbramux/umbramux-core/model"
)

type appDeployStage struct {
	Stage   string `json:"stage"`
	Status  string `json:"status"`
	Message string `json:"message"`
}

func (s *Server) SetAppFetcher(f *appstore.Fetcher) {
	if f != nil {
		s.appFetcher = f
	}
}

func (s *Server) ensureAppFetcher() *appstore.Fetcher {
	if s.appFetcher == nil {
		s.appFetcher = appstore.NewFetcher("umbramux/" + config.Version)
	}
	return s.appFetcher
}

func (s *Server) listDeployedAppStoreInstances(prefix string) []model.Instance {
	midByTarget := map[string]string{}
	if s.portMgr != nil {
		for _, mr := range s.portMgr.ListMidNginxRoutes() {
			if mr.Enabled && mr.TargetType == "instance" && mr.Target != "" {
				tid := strings.TrimPrefix(strings.Split(mr.Target, ":")[0], "umbramux-")
				if tid != "" && midByTarget[tid] == "" {
					midByTarget[tid] = mr.Domain
				}
			}
		}
	}
	var out []model.Instance
	for _, inst := range s.store.ListInstances() {
		if !strings.HasPrefix(inst.BlueprintID, prefix) {
			continue
		}
		if dom := midByTarget[inst.ID]; dom != "" {
			inst.BoundDomain = dom
			inst.WebUIURL = buildAppAccessURL("", dom, inst.WebUIPath, 0, true)
		}
		out = append(out, inst)
	}
	return out
}

func extractRequestHost(r *http.Request) string {
	if r == nil {
		return "127.0.0.1"
	}
	h := strings.TrimSpace(r.Host)
	if host, _, err := net.SplitHostPort(h); err == nil && host != "" {
		return host
	}
	if h != "" {
		return h
	}
	return "127.0.0.1"
}

func buildAppAccessURL(hostHint, boundDomain, webPath string, hostPort int, supportsHTTP bool) string {
	cleanPath := strings.TrimSpace(webPath)
	if cleanPath == "/" {
		cleanPath = ""
	} else if cleanPath != "" && !strings.HasPrefix(cleanPath, "/") {
		cleanPath = "/" + cleanPath
	}
	if dom := strings.TrimSpace(boundDomain); dom != "" {
		return "https://" + dom + cleanPath
	}
	if supportsHTTP && hostPort > 0 {
		h := strings.TrimSpace(hostHint)
		if h == "" {
			h = "127.0.0.1"
		}
		if strings.Contains(h, ":") && !strings.HasPrefix(h, "[") {
			h = "[" + h + "]"
		}
		return fmt.Sprintf("http://%s:%d%s", h, hostPort, cleanPath)
	}
	return ""
}

func sanitizeAppWebUIPath(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" || s == "/" {
		return "/", nil
	}
	if len(s) > 128 || strings.Contains(s, "..") || strings.Contains(s, "//") ||
		strings.ContainsAny(s, " \t\r\n<>\"'\\?#") {
		return "", fmt.Errorf("invalid web_ui_path %q", raw)
	}
	if !strings.HasPrefix(s, "/") {
		s = "/" + s
	}
	return s, nil
}

func validateAppDomain(raw string) (string, error) {
	d := strings.ToLower(strings.TrimSpace(raw))
	if d == "" {
		return "", nil
	}
	if len(d) > 253 || strings.HasPrefix(d, ".") || strings.HasSuffix(d, ".") || strings.Contains(d, "..") {
		return "", fmt.Errorf("invalid domain %q", raw)
	}
	for _, r := range d {
		if !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '.') {
			return "", fmt.Errorf("invalid domain %q", raw)
		}
	}
	if !strings.Contains(d, ".") {
		return "", fmt.Errorf("domain %q must be a valid FQDN", raw)
	}
	return d, nil
}

func sanitizeAppInstanceName(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else if r == ' ' || r == '.' {
			b.WriteRune('-')
		}
	}
	return strings.Trim(b.String(), "-_")
}

func (s *Server) checkHostTCPPortFree(port int) error {
	if port <= 0 {
		return nil
	}
	if port > 65535 {
		return fmt.Errorf("invalid host_port %d", port)
	}
	if pol, ok := s.store.GetPortPolicy(port, "tcp"); ok && !model.IsDirectPortMode(pol.Mode) {
		return fmt.Errorf("host TCP port %d is managed by Outer Port Manager (%s mode); pick another port or use 443 subdomain routing", port, pol.Mode)
	}
	for _, inst := range s.store.ListInstances() {
		if !inst.Enabled {
			continue
		}
		for _, pm := range inst.Ports {
			if pm.HostPort == port && (pm.Protocol == "" || pm.Protocol == "tcp" || pm.Protocol == "tcp+udp") {
				return fmt.Errorf("host TCP port %d is already occupied by instance %q", port, inst.ID)
			}
		}
	}
	return nil
}

func (s *Server) check443DomainLock(domain string) error {
	dom := strings.TrimSpace(domain)
	if dom == "" || s.portMgr == nil {
		return nil
	}
	if lockedRule, locked := s.portMgr.CheckDomainLock(443, "tcp", dom, ""); locked &&
		!strings.EqualFold(lockedRule.TargetType, "mid_nginx") && !strings.EqualFold(lockedRule.TargetType, "https_proxy") {
		return fmt.Errorf("domain lock conflict on 443/tcp: %q is already bound to %s (%s -> %s)", dom, lockedRule.ID, lockedRule.TargetType, lockedRule.Target)
	}
	return nil
}

func (s *Server) handleAppStoreTemplatesList(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"schema_version": appstore.SchemaVersion,
		"templates":      appstore.BuiltinTemplates(),
		"deployed":       s.listDeployedAppStoreInstances("appstore:builtin:"),
	})
}

func (s *Server) handleAppStoreTemplateDeploy(w http.ResponseWriter, r *http.Request) {
	var body struct {
		TemplateID   string            `json:"template_id"`
		InstanceName string            `json:"instance_name"`
		HostPort     *int              `json:"host_port"`
		Domain       string            `json:"domain"`
		BindPort443  bool              `json:"bind_port_443"`
		Env          map[string]string `json:"env"`
		AutoStart    *bool             `json:"auto_start"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	tpl, ok := appstore.LookupBuiltinTemplate(body.TemplateID)
	if !ok {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("unknown built-in template %q", body.TemplateID))
		return
	}
	autoStart := true
	if body.AutoStart != nil {
		autoStart = *body.AutoStart
	}
	domain, domErr := validateAppDomain(body.Domain)
	if domErr != nil {
		writeErr(w, http.StatusBadRequest, domErr)
		return
	}
	if body.BindPort443 && !tpl.Supports443 {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("template %q is a non-HTTP TCP service and cannot bind 443 HTTP routing", tpl.ID))
		return
	}
	if body.BindPort443 && domain == "" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("domain is required when bind_port_443 is enabled"))
		return
	}

	hostPort := 0
	containerPort := tpl.WebUIPort
	proto := "tcp"
	if len(tpl.Ports) > 0 {
		containerPort = tpl.Ports[0].ContainerPort
		if tpl.Ports[0].Protocol != "" {
			proto = tpl.Ports[0].Protocol
		}
		if body.HostPort != nil {
			hostPort = *body.HostPort
		} else if !body.BindPort443 {
			hostPort = tpl.Ports[0].DefaultHostPort
		}
	}
	if hostPort < 0 || hostPort > 65535 {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid host_port %d", hostPort))
		return
	}
	if !tpl.Supports443 && hostPort == 0 && len(tpl.Ports) > 0 {
		hostPort = tpl.Ports[0].DefaultHostPort
	}
	if err := s.checkHostTCPPortFree(hostPort); err != nil {
		writeErr(w, http.StatusConflict, err)
		return
	}
	if body.BindPort443 {
		if err := s.check443DomainLock(domain); err != nil {
			writeErr(w, http.StatusConflict, err)
			return
		}
	}

	name := sanitizeAppInstanceName(body.InstanceName)
	if name == "" {
		cand := tpl.ID
		if _, exists := s.store.GetInstance(cand); exists {
			cand = tpl.ID + "-" + config.RandomHex(2)
		}
		name = cand
	} else if _, exists := s.store.GetInstance(name); exists {
		writeErr(w, http.StatusConflict, fmt.Errorf("instance %q already exists", name))
		return
	}

	env := make(map[string]string, len(tpl.EnvVars)+len(body.Env))
	for _, ev := range tpl.EnvVars {
		if ev.Default != "" {
			env[ev.Key] = ev.Default
		}
	}
	for k, v := range body.Env {
		cleanK := strings.TrimSpace(k)
		if cleanK != "" {
			env[cleanK] = v
		}
	}
	if tpl.ID == "halo-cms" && strings.TrimSpace(env["HALO_EXTERNAL_URL"]) == "" {
		if body.BindPort443 && domain != "" {
			env["HALO_EXTERNAL_URL"] = "https://" + domain
		} else if hostPort > 0 {
			env["HALO_EXTERNAL_URL"] = buildAppAccessURL(extractRequestHost(r), "", "/", hostPort, true)
		}
	}

	instDir := s.orch.InstanceDir(name)
	vols := make([]model.VolumeMount, 0, len(tpl.Volumes))
	for _, v := range tpl.Volumes {
		hostDir := filepath.Join(instDir, filepath.FromSlash(v.HostSubdir))
		if err := os.MkdirAll(hostDir, 0o755); err != nil {
			writeErr(w, http.StatusInternalServerError, fmt.Errorf("prepare data dir %s: %w", v.HostSubdir, err))
			return
		}
		absHost, _ := filepath.Abs(hostDir)
		vols = append(vols, model.VolumeMount{
			Source:   filepath.ToSlash(absHost),
			Target:   v.Target,
			ReadOnly: v.ReadOnly,
		})
	}

	var publishPorts []model.PortMapping
	if hostPort > 0 && containerPort > 0 {
		publishPorts = []model.PortMapping{{HostPort: hostPort, ContainerPort: containerPort, Protocol: proto}}
	}

	inst, err := s.orch.CreateCustomImage(docker.CustomImageRequest{
		Name:         name,
		Image:        tpl.ImageRepo,
		Tag:          tpl.ImageTag,
		Description:  tpl.Name,
		InternalPort: containerPort,
		PublishPorts: publishPorts,
		Env:          env,
		Volumes:      vols,
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}

	inst.BlueprintID = "appstore:builtin:" + tpl.ID
	inst.ModuleID = "app-" + tpl.ID
	inst.WebUIPath = tpl.WebUIPath
	if body.BindPort443 && domain != "" {
		inst.BoundDomain = domain
	}
	inst.WebUIURL = buildAppAccessURL(extractRequestHost(r), inst.BoundDomain, tpl.WebUIPath, hostPort, tpl.Supports443)
	_ = s.orch.WriteInstanceCompose(inst, s.orch.ResolveSpec(inst))
	_ = s.store.UpsertInstance(inst)

	stages := []appDeployStage{
		{Stage: "provision", Status: "done", Message: fmt.Sprintf("Provisioned %s (%s:%s) on umbramux-net", inst.ID, tpl.ImageRepo, tpl.ImageTag)},
	}

	if autoStart {
		if _, sErr := s.orch.Start(r.Context(), inst.ID); sErr != nil {
			stages = append(stages, appDeployStage{Stage: "start", Status: "failed", Message: sErr.Error()})
		} else {
			stages = append(stages, appDeployStage{Stage: "start", Status: "done", Message: "Container started on umbramux-net"})
		}
	}

	if body.BindPort443 && domain != "" && s.portMgr != nil {
		targetSpec := fmt.Sprintf("%s:%d", inst.ID, containerPort)
		if _, mErr := s.portMgr.AddMidNginxRoute(r.Context(), model.MidNginxRoute{
			Domain:     domain,
			CertDomain: domain,
			HTTPPath:   "/",
			TargetType: "instance",
			Target:     targetSpec,
			EnableWS:   true,
			Enabled:    true,
			Notes:      "appstore builtin template " + tpl.ID,
		}, true, autoStart); mErr != nil {
			_ = s.orch.Remove(r.Context(), inst.ID, true)
			writeErr(w, http.StatusBadRequest, fmt.Errorf("bind 443 domain %s (rolled back app): %w", domain, mErr))
			return
		}
		stages = append(stages, appDeployStage{Stage: "bind-443", Status: "done", Message: fmt.Sprintf("Bound https://%s -> %s via Tab 04 mid-nginx", domain, targetSpec)})
	}

	if fresh, ok := s.store.GetInstance(inst.ID); ok {
		inst = fresh
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"instance":     inst,
		"template_id":  tpl.ID,
		"web_ui_url":   inst.WebUIURL,
		"bound_domain": inst.BoundDomain,
		"host_port":    hostPort,
		"stages":       stages,
	})
}

func (s *Server) handleAppStoreCatalog(w http.ResponseWriter, r *http.Request) {
	snap := s.cfg.Snapshot()
	deployed := s.listDeployedAppStoreInstances("appstore:thirdparty:")
	merged := appstore.MergeSources(snap.AppStore.Sources)
	enabledCount := 0
	for _, src := range merged {
		if src.Enabled {
			enabledCount++
		}
	}
	if !snap.AppStore.DisclaimerAccepted || enabledCount == 0 {
		writeJSON(w, http.StatusOK, map[string]any{
			"disclaimer_accepted": snap.AppStore.DisclaimerAccepted,
			"enabled_sources":     enabledCount,
			"apps":                []appstore.CatalogAppEntry{},
			"source_statuses":     []appstore.SourceSyncStatus{},
			"deployed":            deployed,
		})
		return
	}
	force := strings.EqualFold(r.URL.Query().Get("refresh"), "true") || r.URL.Query().Get("refresh") == "1"
	fetched := s.ensureAppFetcher().FetchCatalog(r.Context(), merged, force)
	writeJSON(w, http.StatusOK, map[string]any{
		"disclaimer_accepted": true,
		"enabled_sources":     enabledCount,
		"apps":                fetched.Apps,
		"source_statuses":     fetched.SourceStatuses,
		"deployed":            deployed,
	})
}

func (s *Server) handleAppStoreFetchCompose(w http.ResponseWriter, r *http.Request) {
	snap := s.cfg.Snapshot()
	if !snap.AppStore.DisclaimerAccepted {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("third-party security disclaimer must be accepted before fetching external compose files"))
		return
	}
	var body struct {
		URL         string `json:"url"`
		ComposeYAML string `json:"compose_yaml"`
		FallbackID  string `json:"fallback_id"`
		SourceID    string `json:"source_id"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	yamlText := strings.TrimSpace(body.ComposeYAML)
	srcURL := strings.TrimSpace(body.URL)
	if yamlText == "" {
		if srcURL == "" {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("either url or compose_yaml is required"))
			return
		}
		var err error
		yamlText, err = s.ensureAppFetcher().FetchRemoteCompose(r.Context(), srcURL)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
	}
	if len(yamlText) > 512*1024 {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("compose_yaml exceeds 512 KiB limit"))
		return
	}
	manifest, rep := appstore.ParseComposeAppManifest(yamlText, body.FallbackID, body.SourceID, srcURL)
	strict := snap.AppStore.IsStrictScan()
	rep.StrictScanBlocked = rep.HasCritical && strict
	writeJSON(w, http.StatusOK, map[string]any{
		"manifest":         manifest,
		"report":           rep,
		"compose_yaml":     yamlText,
		"strict_scan_mode": strict,
	})
}

func (s *Server) handleAppStoreDeploy(w http.ResponseWriter, r *http.Request) {
	snap := s.cfg.Snapshot()
	if !snap.AppStore.DisclaimerAccepted {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("third-party security disclaimer must be accepted before deploying external applications"))
		return
	}
	var body struct {
		URL                string            `json:"url"`
		ComposeYAML        string            `json:"compose_yaml"`
		AppID              string            `json:"app_id"`
		SourceID           string            `json:"source_id"`
		InstanceName       string            `json:"instance_name"`
		Description        string            `json:"description"`
		InternalPort       int               `json:"internal_port"`
		WebUIPath          string            `json:"web_ui_path"`
		Domain             string            `json:"domain"`
		BindPort443        bool              `json:"bind_port_443"`
		Env                map[string]string `json:"env"`
		AckRisks           bool              `json:"ack_risks"`
		OverrideStrictScan bool              `json:"override_strict_scan"`
		AutoStart          *bool             `json:"auto_start"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	yamlText := strings.TrimSpace(body.ComposeYAML)
	srcURL := strings.TrimSpace(body.URL)
	if yamlText == "" && srcURL != "" {
		var err error
		yamlText, err = s.ensureAppFetcher().FetchRemoteCompose(r.Context(), srcURL)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
	}
	if yamlText == "" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("compose_yaml or url is required"))
		return
	}
	if len(yamlText) > 512*1024 {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("compose_yaml exceeds 512 KiB limit"))
		return
	}
	for k, v := range body.Env {
		lowV := strings.ToLower(strings.TrimSpace(v))
		if strings.Contains(lowV, "docker.sock") || strings.Contains(lowV, "podman.sock") || strings.Contains(lowV, "/opt/umbramux") {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("environment variable %q references a forbidden host socket or Umbramux control-plane path", k))
			return
		}
	}

	manifest, rep := appstore.ParseComposeAppManifest(yamlText, body.AppID, body.SourceID, srcURL)
	strict := snap.AppStore.IsStrictScan()
	rep.StrictScanBlocked = rep.HasCritical && strict
	if !rep.Valid {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid compose_yaml: %s", rep.Summary))
		return
	}
	if rep.RequiresExplicitAck && !body.AckRisks {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("high or critical Compose security findings require explicit ack_risks=true confirmation"))
		return
	}
	if rep.StrictScanBlocked && !body.OverrideStrictScan {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("critical Compose security findings are blocked by strict scan mode; confirm override_strict_scan=true to proceed"))
		return
	}

	domain, domErr := validateAppDomain(body.Domain)
	if domErr != nil {
		writeErr(w, http.StatusBadRequest, domErr)
		return
	}
	if body.BindPort443 && domain == "" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("domain is required when bind_port_443 is enabled"))
		return
	}
	if body.BindPort443 {
		if err := s.check443DomainLock(domain); err != nil {
			writeErr(w, http.StatusConflict, err)
			return
		}
	}

	internalPort := body.InternalPort
	if internalPort <= 0 {
		internalPort = manifest.WebUIPort
	}
	if internalPort <= 0 {
		internalPort = 80
	}
	rawWebPath := strings.TrimSpace(body.WebUIPath)
	if rawWebPath == "" {
		rawWebPath = manifest.WebUIPath
	}
	webPath, pathErr := sanitizeAppWebUIPath(rawWebPath)
	if pathErr != nil {
		writeErr(w, http.StatusBadRequest, pathErr)
		return
	}

	name := sanitizeAppInstanceName(body.InstanceName)
	if name == "" {
		cand := sanitizeAppInstanceName(manifest.ID)
		if cand == "" {
			cand = "ext-app"
		}
		if _, exists := s.store.GetInstance(cand); exists {
			cand = cand + "-" + config.RandomHex(2)
		}
		name = cand
	} else if _, exists := s.store.GetInstance(name); exists {
		writeErr(w, http.StatusConflict, fmt.Errorf("instance %q already exists", name))
		return
	}

	env := make(map[string]string, len(manifest.EnvVars)+len(body.Env))
	for _, ev := range manifest.EnvVars {
		if ev.Default != "" {
			env[ev.Key] = ev.Default
		}
	}
	for k, v := range body.Env {
		cleanK := strings.TrimSpace(k)
		if cleanK != "" {
			env[cleanK] = v
		}
	}
	if _, hasAppID := env["AppID"]; !hasAppID {
		env["AppID"] = name
	}

	effectiveYAML, relocated := appstore.RelocateCasaOSAppData(yamlText)
	if relocated {
		_ = os.MkdirAll(filepath.Join(s.orch.InstanceDir(name), "data"), 0o755)
	}

	desc := strings.TrimSpace(body.Description)
	if desc == "" {
		desc = manifest.Name
	}
	attachNet := true
	inst, err := s.orch.CreateCustomCompose(docker.CustomComposeRequest{
		Name:           name,
		ComposeYAML:    effectiveYAML,
		Description:    desc,
		PrimaryService: manifest.PrimaryService,
		InternalPort:   internalPort,
		AttachUMBNet:   &attachNet,
		Env:            env,
	})
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}

	srcTag := sanitizeAppInstanceName(body.SourceID)
	if srcTag == "" {
		srcTag = "custom"
	}
	appTag := sanitizeAppInstanceName(manifest.ID)
	if appTag == "" {
		appTag = inst.ID
	}
	inst.BlueprintID = fmt.Sprintf("appstore:thirdparty:%s:%s", srcTag, appTag)
	inst.WebUIPath = webPath
	if body.BindPort443 && domain != "" {
		inst.BoundDomain = domain
		inst.WebUIURL = buildAppAccessURL("", domain, webPath, 0, true)
	} else if len(manifest.Ports) > 0 && manifest.Ports[0].DefaultHostPort > 0 && manifest.Supports443 {
		inst.WebUIURL = buildAppAccessURL(extractRequestHost(r), "", webPath, manifest.Ports[0].DefaultHostPort, true)
	}
	_ = s.store.UpsertInstance(inst)

	autoStart := true
	if body.AutoStart != nil {
		autoStart = *body.AutoStart
	}
	stages := []appDeployStage{
		{Stage: "security-scan", Status: "done", Message: rep.Summary},
		{Stage: "provision", Status: "done", Message: fmt.Sprintf("Provisioned third-party compose app %s on umbramux-net", inst.ID)},
	}
	if autoStart {
		if _, sErr := s.orch.Start(r.Context(), inst.ID); sErr != nil {
			stages = append(stages, appDeployStage{Stage: "start", Status: "failed", Message: sErr.Error()})
		} else {
			stages = append(stages, appDeployStage{Stage: "start", Status: "done", Message: "Compose stack started on umbramux-net"})
		}
	}
	if body.BindPort443 && domain != "" && s.portMgr != nil {
		targetSpec := fmt.Sprintf("%s:%d", inst.ID, internalPort)
		if _, mErr := s.portMgr.AddMidNginxRoute(r.Context(), model.MidNginxRoute{
			Domain:     domain,
			CertDomain: domain,
			HTTPPath:   "/",
			TargetType: "instance",
			Target:     targetSpec,
			EnableWS:   true,
			Enabled:    true,
			Notes:      "appstore thirdparty " + appTag,
		}, true, autoStart); mErr != nil {
			_ = s.orch.Remove(r.Context(), inst.ID, true)
			writeErr(w, http.StatusBadRequest, fmt.Errorf("bind 443 domain %s (rolled back app): %w", domain, mErr))
			return
		}
		stages = append(stages, appDeployStage{Stage: "bind-443", Status: "done", Message: fmt.Sprintf("Bound https://%s -> %s via Tab 04 mid-nginx", domain, targetSpec)})
	}

	if fresh, ok := s.store.GetInstance(inst.ID); ok {
		inst = fresh
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"instance":     inst,
		"web_ui_url":   inst.WebUIURL,
		"bound_domain": inst.BoundDomain,
		"risk_report":  rep,
		"manifest":     manifest,
		"stages":       stages,
	})
}
