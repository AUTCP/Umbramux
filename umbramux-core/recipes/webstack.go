package recipes

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/docker"
	"github.com/umbramux/umbramux/umbramux-core/model"
)

type WebStackBuildResult struct {
	StackName   string                      `json:"stack_name"`
	BlueprintID string                      `json:"blueprint_id"`
	IngressID   string                      `json:"ingress_id,omitempty"`
	Instances   []model.Instance            `json:"instances"`
	Routes      []model.WebStackRouteWiring `json:"routes,omitempty"`
	BoundDomain string                      `json:"bound_domain,omitempty"`
	ComposeYAML string                      `json:"compose_yaml"`
	Stages      []StageReport               `json:"stages"`
	DeployedAt  time.Time                   `json:"deployed_at"`
}

const webStackBlueprintPrefix = "webstack:"

func (e *Engine) WebStackCatalog() model.WebStackCatalog {
	return model.WebStackCatalog{
		IngressPieces: []model.WebStackPieceSpec{
			{ID: "nginx", Group: "ingress", Name: "Nginx (Recommended)", Image: "nginx:1.27-alpine", DefaultPort: 80, ApproxSizeMB: 45, Edition: "standard", SupportsHTTP: true, Summary: "Generates static landing page, backend reverse proxy, and WebSocket forwarding ready for port 443."},
			{ID: "caddy", Group: "ingress", Name: "Caddy", Image: "caddy:2.9-alpine", DefaultPort: 80, ApproxSizeMB: 50, Edition: "standard", SupportsHTTP: true, Summary: "Minimal Caddyfile auto-proxying language runtimes with built-in static file serving."},
			{ID: "haproxy", Group: "ingress", Name: "HAProxy", Image: "haproxy:3.0-alpine", DefaultPort: 80, ApproxSizeMB: 40, Edition: "full", SupportsHTTP: true, Summary: "High-performance L7 HTTP routing and backend load balancing ingress."},
			{ID: "apache", Group: "ingress", Name: "Apache HTTP", Image: "httpd:2.4-alpine", DefaultPort: 80, ApproxSizeMB: 70, Edition: "full", SupportsHTTP: true, Summary: "Traditional Web2 VirtualHost HTTP ingress server."},
			{ID: "camouflage-static", Group: "ingress", Name: "Static Camouflage Site", Image: "nginx:1.27-alpine", DefaultPort: 80, ApproxSizeMB: 0, Edition: "standard", SupportsHTTP: true, Summary: "Lightweight static site container reusing the Nginx image for showcase or camouflage sites."},
			{ID: "none", Group: "ingress", Name: "No Ingress (Backend Only)", DefaultPort: 0, ApproxSizeMB: 0, Edition: "standard", Summary: "Provisions code runtime containers and optional internal databases without a web server."},
		},
		RuntimePieces: []model.WebStackPieceSpec{
			{ID: "python", Group: "runtime", Name: "Python (FastAPI)", Image: "python:3.12-slim", DefaultPort: 8000, ApproxSizeMB: 130, Edition: "standard", SupportsHTTP: true, Summary: "Listens on :8000 with auto-injected database env vars and health check endpoint."},
			{ID: "nodejs", Group: "runtime", Name: "Node.js 22 LTS", Image: "node:22-alpine", DefaultPort: 3000, ApproxSizeMB: 140, Edition: "standard", SupportsHTTP: true, Summary: "Listens on :3000 for frontend SSR, bots, and JS/TS APIs."},
			{ID: "golang", Group: "runtime", Name: "Go 1.23", Image: "golang:1.23-alpine", DefaultPort: 8080, ApproxSizeMB: 240, Edition: "standard", SupportsHTTP: true, Summary: "Listens on :8080 with static binary builds and high-throughput HTTP API scaffold."},
			{ID: "bash", Group: "runtime", Name: "Bash Automation Worker", Image: "bash:5.2-alpine3.20", DefaultPort: 0, ApproxSizeMB: 15, Edition: "standard", SupportsHTTP: false, Summary: "Ultra-light 15MB worker container for background automation and ops scripts."},
			{ID: "php", Group: "runtime", Name: "PHP 8.3 (Apache)", Image: "php:8.3-apache", DefaultPort: 80, ApproxSizeMB: 420, Edition: "full", SupportsHTTP: true, Summary: "Listens on :80 serving public/ document root for traditional PHP and CMS apps."},
			{ID: "cpp", Group: "runtime", Name: "C++20 (GCC/CMake)", Image: "gcc:14-bookworm", DefaultPort: 8080, ApproxSizeMB: 1400, Edition: "full", SupportsHTTP: false, Summary: "Full GCC and CMake compilation and execution container for native C++ workloads."},
			{ID: "rust", Group: "runtime", Name: "Rust (Cargo)", Image: "rust:1.83-slim", DefaultPort: 8080, ApproxSizeMB: 1500, Edition: "full", SupportsHTTP: false, Summary: "Cargo build and microservice execution environment pulled on demand."},
		},
		AddonPieces: []model.WebStackPieceSpec{
			{ID: "redis", Group: "addon", Name: "Redis 7.4", Image: "redis:7.4-alpine", DefaultPort: 6379, ApproxSizeMB: 40, Edition: "standard", Summary: "Internal umbramux-net cache and queue (auto-injects REDIS_URL, never public)."},
			{ID: "cron", Group: "addon", Name: "Cron Scheduler", Image: "bash:5.2-alpine3.20", DefaultPort: 0, ApproxSizeMB: 15, Edition: "standard", Summary: "Isolated periodic worker container running /app/cron.sh on schedule."},
			{ID: "postgres", Group: "addon", Name: "PostgreSQL 17", Image: "postgres:17-alpine", DefaultPort: 5432, ApproxSizeMB: 240, Edition: "full", Summary: "Internal relational database (auto-generates password and injects DATABASE_URL)."},
			{ID: "mariadb", Group: "addon", Name: "MariaDB 11.4", Image: "mariadb:11.4", DefaultPort: 3306, ApproxSizeMB: 380, Edition: "full", Summary: "Internal MariaDB database widely required by third-party app store and CMS stacks."},
			{ID: "mysql", Group: "addon", Name: "MySQL 8.4", Image: "mysql:8.4", DefaultPort: 3306, ApproxSizeMB: 580, Edition: "full", Summary: "Internal MySQL database (auto-generates credentials and env vars)."},
		},
		Presets: []model.WebStackPresetSpec{
			{ID: "py-web", Name: "Nginx + Python + Redis", Summary: "Lightweight API and web stack (~215MB)", Ingress: "nginx", Runtimes: []string{"python"}, Addons: []string{"redis"}},
			{ID: "go-pg", Name: "Nginx + Go + PostgreSQL", Summary: "High-throughput full-stack service (~525MB)", Ingress: "nginx", Runtimes: []string{"golang"}, Addons: []string{"postgres"}},
			{ID: "node-web", Name: "Nginx + Node.js + Redis", Summary: "Full-stack JS and webhook platform (~225MB)", Ingress: "nginx", Runtimes: []string{"nodejs"}, Addons: []string{"redis"}},
			{ID: "cpp-lab", Name: "Nginx + C++ + Python Lab", Summary: "Static ingress with C++ builds and Python automation", Ingress: "nginx", Runtimes: []string{"cpp", "python"}, Addons: []string{"cron"}},
		},
	}
}

func (e *Engine) normalizeWebStackReq(req model.WebStackBuildRequest) (model.WebStackBuildRequest, error) {
	cat := e.WebStackCatalog()
	validIngress := map[string]model.WebStackPieceSpec{}
	for _, p := range cat.IngressPieces {
		validIngress[p.ID] = p
	}
	validRuntime := map[string]model.WebStackPieceSpec{}
	for _, p := range cat.RuntimePieces {
		validRuntime[p.ID] = p
	}
	validAddon := map[string]model.WebStackPieceSpec{}
	for _, p := range cat.AddonPieces {
		validAddon[p.ID] = p
	}

	out := req
	out.StackName = sanitizeCustomName(req.StackName)
	if out.StackName == "" {
		out.StackName = "site-" + config.RandomHex(2)
	}
	out.Ingress = strings.ToLower(strings.TrimSpace(req.Ingress))
	if out.Ingress == "" {
		out.Ingress = "nginx"
	}
	if _, ok := validIngress[out.Ingress]; !ok {
		return out, fmt.Errorf("unsupported ingress puzzle piece %q", out.Ingress)
	}

	seenRT := map[string]bool{}
	var rts []string
	for _, rt := range req.Runtimes {
		id := strings.ToLower(strings.TrimSpace(rt))
		if id == "" || seenRT[id] {
			continue
		}
		if _, ok := validRuntime[id]; !ok {
			return out, fmt.Errorf("unsupported runtime puzzle piece %q", rt)
		}
		seenRT[id] = true
		rts = append(rts, id)
	}
	out.Runtimes = rts

	seenAd := map[string]bool{}
	var ads []string
	for _, ad := range req.Addons {
		id := strings.ToLower(strings.TrimSpace(ad))
		if id == "" || seenAd[id] {
			continue
		}
		if _, ok := validAddon[id]; !ok {
			return out, fmt.Errorf("unsupported addon puzzle piece %q", ad)
		}
		seenAd[id] = true
		ads = append(ads, id)
	}
	out.Addons = ads

	if out.Ingress == "none" && len(out.Runtimes) == 0 && len(out.Addons) == 0 {
		return out, fmt.Errorf("select at least one ingress, runtime, or addon puzzle piece")
	}

	out.RouteMode = strings.ToLower(strings.TrimSpace(req.RouteMode))
	if out.RouteMode != "proxy_root" {
		out.RouteMode = "hybrid"
	}
	out.Domain = strings.TrimSpace(req.Domain)
	if out.PublishHostPort < 0 || out.PublishHostPort > 65535 {
		return out, fmt.Errorf("invalid publish_host_port %d", out.PublishHostPort)
	}
	return out, nil
}

func (e *Engine) PreviewWebStack(req model.WebStackBuildRequest) (model.WebStackPreviewResult, error) {
	norm, err := e.normalizeWebStackReq(req)
	if err != nil {
		return model.WebStackPreviewResult{}, err
	}
	cat := e.WebStackCatalog()
	pieceByID := map[string]model.WebStackPieceSpec{}
	for _, p := range cat.IngressPieces {
		pieceByID[p.ID] = p
	}
	for _, p := range cat.RuntimePieces {
		pieceByID[p.ID] = p
	}
	for _, p := range cat.AddonPieces {
		pieceByID[p.ID] = p
	}

	routes := buildWebStackRoutes(norm, pieceByID)
	ingressCfg := renderWebStackIngressConfig(norm, routes)
	envSummary := buildWebStackEnvSummary(norm, false)
	composeYAML := renderWebStackReferenceCompose(norm, pieceByID, envSummary)

	estMB := 0
	if norm.Ingress != "none" {
		estMB += pieceByID[norm.Ingress].ApproxSizeMB
	}
	for _, rt := range norm.Runtimes {
		estMB += pieceByID[rt].ApproxSizeMB
	}
	for _, ad := range norm.Addons {
		estMB += pieceByID[ad].ApproxSizeMB
	}

	bindDom := ""
	if norm.BindPort443 && norm.Domain != "" && (norm.Ingress != "none" || len(routes) > 0) {
		bindDom = norm.Domain
	}
	return model.WebStackPreviewResult{
		StackName:       norm.StackName,
		Ingress:         norm.Ingress,
		Runtimes:        norm.Runtimes,
		Addons:          norm.Addons,
		RouteMode:       norm.RouteMode,
		Routes:          routes,
		IngressConfig:   ingressCfg,
		ComposeYAML:     composeYAML,
		EstimatedSizeMB: estMB,
		EnvSummary:      envSummary,
		BindDomain:      bindDom,
	}, nil
}

func (e *Engine) BuildWebStack(ctx context.Context, req model.WebStackBuildRequest, autoStart bool) (WebStackBuildResult, error) {
	norm, err := e.normalizeWebStackReq(req)
	if err != nil {
		return WebStackBuildResult{}, err
	}
	bpID := webStackBlueprintPrefix + norm.StackName
	res := WebStackBuildResult{
		StackName:   norm.StackName,
		BlueprintID: bpID,
		DeployedAt:  time.Now().UTC(),
	}

	plannedIDs := plannedWebStackInstanceIDs(norm)
	for _, pid := range plannedIDs {
		if _, exists := e.store.GetInstance(pid); exists {
			return res, fmt.Errorf("instance %q already exists; choose a different stack_name or delete the existing stack first", pid)
		}
	}

	if norm.Ingress != "none" && norm.PublishHostPort > 0 {
		if pol, ok := e.store.GetPortPolicy(norm.PublishHostPort, "tcp"); ok && !model.IsDirectPortMode(pol.Mode) {
			return res, fmt.Errorf("host TCP port %d is managed by Outer Port Manager (%s mode); leave publish_host_port=0 and bind via 443 mid-nginx or pick another port", norm.PublishHostPort, pol.Mode)
		}
		for _, inst := range e.store.ListInstances() {
			if !inst.Enabled {
				continue
			}
			for _, pm := range inst.Ports {
				if pm.HostPort == norm.PublishHostPort && (pm.Protocol == "" || pm.Protocol == "tcp" || pm.Protocol == "tcp+udp") {
					return res, fmt.Errorf("host TCP port %d is already occupied by container %q; leave publish_host_port=0 to run internally on umbramux-net or pick another port", norm.PublishHostPort, inst.ID)
				}
			}
		}
	}

	cat := e.WebStackCatalog()
	pieceByID := map[string]model.WebStackPieceSpec{}
	for _, p := range cat.IngressPieces {
		pieceByID[p.ID] = p
	}
	for _, p := range cat.RuntimePieces {
		pieceByID[p.ID] = p
	}
	for _, p := range cat.AddonPieces {
		pieceByID[p.ID] = p
	}

	routes := buildWebStackRoutes(norm, pieceByID)
	if norm.BindPort443 && norm.Domain != "" {
		if norm.Ingress == "none" && len(routes) == 0 {
			return res, fmt.Errorf("bind_port_443 requires an HTTP ingress or at least one HTTP-capable runtime (python/golang/nodejs/php)")
		}
		if e.portMgr != nil {
			if lockedRule, locked := e.portMgr.CheckDomainLock(443, "tcp", norm.Domain, ""); locked &&
				!strings.EqualFold(lockedRule.TargetType, "mid_nginx") && !strings.EqualFold(lockedRule.TargetType, "https_proxy") {
				return res, fmt.Errorf("domain lock conflict on 443/tcp: %q is already bound to %s (%s -> %s)", norm.Domain, lockedRule.ID, lockedRule.TargetType, lockedRule.Target)
			}
		}
	}
	res.Routes = routes
	runtimeEnv := buildWebStackEnvSummary(norm, true)
	composeYAML := renderWebStackReferenceCompose(norm, pieceByID, buildWebStackEnvSummary(norm, false))
	res.ComposeYAML = composeYAML

	var createdIDs []string
	rollback := func() {
		for i := len(createdIDs) - 1; i >= 0; i-- {
			_ = e.orch.Remove(ctx, createdIDs[i], true)
		}
	}

	for _, ad := range norm.Addons {
		instID := fmt.Sprintf("%s-%s", norm.StackName, ad)
		modID := ad
		env := map[string]string{}
		files := map[string]string{}
		internalPort := pieceByID[ad].DefaultPort
		switch ad {
		case "postgres":
			env["POSTGRES_PASSWORD"] = runtimeEnv["POSTGRES_PASSWORD"]
			env["POSTGRES_DB"] = "app"
		case "mysql":
			env["MYSQL_ROOT_PASSWORD"] = runtimeEnv["MYSQL_PASSWORD"]
			env["MYSQL_DATABASE"] = "app"
		case "mariadb":
			env["MARIADB_ROOT_PASSWORD"] = runtimeEnv["MARIADB_PASSWORD"]
			env["MARIADB_DATABASE"] = "app"
		case "cron":
			modID = "bash"
			files["run.sh"] = "#!/usr/bin/env bash\nset -euo pipefail\nwhile true; do\n  echo \"[" + norm.StackName + "-cron] tick $(date -Iseconds)\"\n  sleep 3600\ndone\n"
		}
		inst, cErr := e.orch.CreateInstance(docker.CreateInstanceRequest{
			Name:         instID,
			ModuleID:     modID,
			ServerID:     norm.ServerID,
			InternalPort: internalPort,
			Ports:        []model.PortMapping{},
			Env:          env,
			Files:        files,
		})
		if cErr != nil {
			rollback()
			return res, fmt.Errorf("create addon %s: %w", ad, cErr)
		}
		inst.BlueprintID = bpID
		_ = e.store.UpsertInstance(inst)
		createdIDs = append(createdIDs, inst.ID)
		res.Instances = append(res.Instances, inst)
		res.Stages = append(res.Stages, StageReport{
			Stage:   "addon:" + ad,
			Status:  "done",
			Message: fmt.Sprintf("Provisioned internal addon container %s on umbramux-net", inst.ID),
		})
	}

	for _, rt := range norm.Runtimes {
		instID := fmt.Sprintf("%s-%s", norm.StackName, rt)
		env := map[string]string{
			"UMBRAMUX_STACK":   norm.StackName,
			"UMBRAMUX_RUNTIME": rt,
		}
		for k, v := range runtimeEnv {
			env[k] = v
		}
		inst, cErr := e.orch.CreateInstance(docker.CreateInstanceRequest{
			Name:         instID,
			ModuleID:     rt,
			ServerID:     norm.ServerID,
			InternalPort: pieceByID[rt].DefaultPort,
			Ports:        []model.PortMapping{},
			Env:          env,
		})
		if cErr != nil {
			rollback()
			return res, fmt.Errorf("create runtime %s: %w", rt, cErr)
		}
		inst.BlueprintID = bpID
		_ = e.store.UpsertInstance(inst)
		createdIDs = append(createdIDs, inst.ID)
		res.Instances = append(res.Instances, inst)
		res.Stages = append(res.Stages, StageReport{
			Stage:   "runtime:" + rt,
			Status:  "done",
			Message: fmt.Sprintf("Provisioned %s runtime container %s (umbramux-%s:%d)", rt, inst.ID, inst.ID, pieceByID[rt].DefaultPort),
		})
	}

	if norm.Ingress != "none" {
		ingressID := fmt.Sprintf("%s-%s", norm.StackName, norm.Ingress)
		ingressCfg := renderWebStackIngressConfig(norm, routes)
		files := map[string]string{
			"stack-compose.yml": composeYAML,
		}
		switch norm.Ingress {
		case "nginx", "camouflage-static":
			files["nginx.conf"] = ingressCfg
		case "caddy":
			files["Caddyfile"] = ingressCfg
		case "haproxy":
			files["haproxy.cfg"] = ingressCfg
		case "apache":
			files["httpd.conf"] = ingressCfg
		}
		ports := []model.PortMapping{}
		if norm.PublishHostPort > 0 {
			ports = []model.PortMapping{{HostPort: norm.PublishHostPort, ContainerPort: 80, Protocol: "tcp"}}
		}
		inst, cErr := e.orch.CreateInstance(docker.CreateInstanceRequest{
			Name:         ingressID,
			ModuleID:     norm.Ingress,
			ServerID:     norm.ServerID,
			InternalPort: 80,
			Ports:        ports,
			Files:        files,
		})
		if cErr != nil {
			rollback()
			return res, fmt.Errorf("create ingress %s: %w", norm.Ingress, cErr)
		}
		inst.BlueprintID = bpID
		_ = e.store.UpsertInstance(inst)
		createdIDs = append(createdIDs, inst.ID)
		res.IngressID = inst.ID
		res.Instances = append(res.Instances, inst)
		res.Stages = append(res.Stages, StageReport{
			Stage:   "ingress:" + norm.Ingress,
			Status:  "done",
			Message: fmt.Sprintf("Wired %s ingress %s -> %d backend route(s) on umbramux-net", norm.Ingress, inst.ID, len(routes)),
		})
	} else if len(res.Instances) > 0 {

		firstDir := e.orch.InstanceDir(res.Instances[0].ID)
		_ = os.WriteFile(filepath.Join(firstDir, "stack-compose.yml"), []byte(composeYAML), 0o644)
	}

	if autoStart {
		for _, inst := range res.Instances {
			if _, sErr := e.orch.Start(ctx, inst.ID); sErr != nil {
				res.Stages = append(res.Stages, StageReport{Stage: "start:" + inst.ID, Status: "failed", Message: sErr.Error()})
			} else {
				res.Stages = append(res.Stages, StageReport{Stage: "start:" + inst.ID, Status: "done", Message: "Container started on umbramux-net"})
			}
		}
	}

	if norm.BindPort443 && norm.Domain != "" && e.portMgr != nil {
		targetSpec := ""
		if res.IngressID != "" {
			targetSpec = res.IngressID + ":80"
		} else if len(routes) > 0 {
			targetSpec = fmt.Sprintf("%s:%d", routes[0].TargetID, pieceByID[routes[0].RuntimeType].DefaultPort)
		}
		if targetSpec != "" {
			if _, mErr := e.portMgr.AddMidNginxRoute(ctx, model.MidNginxRoute{
				Domain:     norm.Domain,
				CertDomain: norm.Domain,
				HTTPPath:   "/",
				TargetType: "instance",
				Target:     targetSpec,
				EnableWS:   true,
				Enabled:    true,
				Notes:      "auto-bound by puzzle stack " + norm.StackName,
			}, true, autoStart); mErr != nil {
				rollback()
				return res, fmt.Errorf("bind 443 domain %s via mid-nginx (rolled back stack): %w", norm.Domain, mErr)
			}
			res.BoundDomain = norm.Domain
			res.Stages = append(res.Stages, StageReport{
				Stage:   "bind-443",
				Status:  "done",
				Message: fmt.Sprintf("Bound https://%s -> %s on 443/TCP via mid-nginx (viewable in Tab 04 Mind-Map)", norm.Domain, targetSpec),
			})
		}
	}

	for i := range res.Instances {
		if fresh, ok := e.store.GetInstance(res.Instances[i].ID); ok {
			res.Instances[i] = fresh
		}
	}
	return res, nil
}

func (e *Engine) ListWebStacks() []model.WebStackGroupSummary {
	byStack := map[string]*model.WebStackGroupSummary{}
	midByTarget := map[string]string{}
	if e.portMgr != nil {
		for _, mr := range e.portMgr.ListMidNginxRoutes() {
			if mr.Enabled && mr.TargetType == "instance" && mr.Target != "" {
				tid := strings.TrimPrefix(strings.Split(mr.Target, ":")[0], "umbramux-")
				if tid != "" && midByTarget[tid] == "" {
					midByTarget[tid] = mr.Domain
				}
			}
		}
	}

	for _, inst := range e.store.ListInstances() {
		if !strings.HasPrefix(inst.BlueprintID, webStackBlueprintPrefix) {
			continue
		}
		name := strings.TrimPrefix(inst.BlueprintID, webStackBlueprintPrefix)
		g, exists := byStack[name]
		if !exists {
			g = &model.WebStackGroupSummary{
				StackName:   name,
				BlueprintID: inst.BlueprintID,
			}
			byStack[name] = g
		}
		g.Instances = append(g.Instances, inst)
		g.TotalCount++
		if inst.Status == model.StatusRunning {
			g.RunningCount++
		}
		switch inst.Category {
		case model.CategoryIngress:
			g.IngressID = inst.ID
			g.IngressModule = inst.ModuleID
		case model.CategoryRuntime:
			if strings.HasSuffix(inst.ID, "-cron") {
				g.AddonIDs = append(g.AddonIDs, inst.ID)
			} else {
				g.RuntimeIDs = append(g.RuntimeIDs, inst.ID)
			}
		default:
			if inst.ModuleID == "camouflage-static" && g.IngressID == "" {
				g.IngressID = inst.ID
				g.IngressModule = inst.ModuleID
			} else {
				g.AddonIDs = append(g.AddonIDs, inst.ID)
			}
		}
		if g.BoundDomain == "" && midByTarget[inst.ID] != "" {
			g.BoundDomain = midByTarget[inst.ID]
		}
	}

	out := make([]model.WebStackGroupSummary, 0, len(byStack))
	for _, g := range byStack {
		sort.Slice(g.Instances, func(i, j int) bool { return g.Instances[i].ID < g.Instances[j].ID })
		out = append(out, *g)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].StackName < out[j].StackName })
	return out
}

func (e *Engine) RemoveWebStack(ctx context.Context, stackName string, purge bool) (int, error) {
	clean := sanitizeCustomName(stackName)
	if clean == "" {
		return 0, fmt.Errorf("stack name is required")
	}
	targetBP := webStackBlueprintPrefix + clean
	var ids []string
	for _, inst := range e.store.ListInstances() {
		if inst.BlueprintID == targetBP {
			ids = append(ids, inst.ID)
		}
	}
	if len(ids) == 0 {
		return 0, fmt.Errorf("web stack %q not found", stackName)
	}
	removed := 0
	for _, id := range ids {
		if err := e.orch.Remove(ctx, id, purge); err != nil {
			return removed, fmt.Errorf("remove %s: %w", id, err)
		}
		removed++
	}
	return removed, nil
}

func plannedWebStackInstanceIDs(norm model.WebStackBuildRequest) []string {
	var ids []string
	if norm.Ingress != "none" {
		ids = append(ids, fmt.Sprintf("%s-%s", norm.StackName, norm.Ingress))
	}
	for _, rt := range norm.Runtimes {
		ids = append(ids, fmt.Sprintf("%s-%s", norm.StackName, rt))
	}
	for _, ad := range norm.Addons {
		ids = append(ids, fmt.Sprintf("%s-%s", norm.StackName, ad))
	}
	return ids
}

func buildWebStackRoutes(norm model.WebStackBuildRequest, pieceByID map[string]model.WebStackPieceSpec) []model.WebStackRouteWiring {
	var routes []model.WebStackRouteWiring
	for _, rt := range norm.Runtimes {
		sp := pieceByID[rt]
		if !sp.SupportsHTTP || sp.DefaultPort <= 0 {
			continue
		}
		instID := fmt.Sprintf("%s-%s", norm.StackName, rt)
		path := "/api/" + rt + "/"
		if norm.RouteMode == "proxy_root" && len(routes) == 0 {
			path = "/"
		}
		routes = append(routes, model.WebStackRouteWiring{
			Path:        path,
			TargetID:    instID,
			TargetAddr:  fmt.Sprintf("umbramux-%s:%d", instID, sp.DefaultPort),
			RuntimeType: rt,
		})
	}
	return routes
}

func buildWebStackEnvSummary(norm model.WebStackBuildRequest, realSecrets bool) map[string]string {
	env := map[string]string{}
	secret := func(label string) string {
		if realSecrets {
			return config.RandomHex(12)
		}
		return "<auto-generated-" + label + ">"
	}
	for _, ad := range norm.Addons {
		host := fmt.Sprintf("umbramux-%s-%s", norm.StackName, ad)
		switch ad {
		case "redis":
			env["REDIS_HOST"] = host
			env["REDIS_URL"] = fmt.Sprintf("redis://%s:6379/0", host)
		case "postgres":
			pw := secret("pg-pass")
			env["POSTGRES_HOST"] = host
			env["POSTGRES_PASSWORD"] = pw
			env["DATABASE_URL"] = fmt.Sprintf("postgres://postgres:%s@%s:5432/app?sslmode=disable", pw, host)
		case "mysql":
			pw := secret("mysql-pass")
			env["MYSQL_HOST"] = host
			env["MYSQL_PASSWORD"] = pw
			env["MYSQL_DSN"] = fmt.Sprintf("root:%s@tcp(%s:3306)/app", pw, host)
		case "mariadb":
			pw := secret("mariadb-pass")
			env["MARIADB_HOST"] = host
			env["MARIADB_PASSWORD"] = pw
			env["MARIADB_DSN"] = fmt.Sprintf("root:%s@tcp(%s:3306)/app", pw, host)
		}
	}
	return env
}

func renderWebStackIngressConfig(norm model.WebStackBuildRequest, routes []model.WebStackRouteWiring) string {
	switch norm.Ingress {
	case "none":
		return ""
	case "caddy":
		var b strings.Builder
		b.WriteString(fmt.Sprintf("# Auto-composed Caddyfile for puzzle stack %s\n:80 {\n", norm.StackName))
		hasRootProxy := false
		for _, r := range routes {
			if r.Path == "/" {
				hasRootProxy = true
				b.WriteString(fmt.Sprintf("    reverse_proxy %s\n", r.TargetAddr))
			} else {
				prefix := strings.TrimSuffix(r.Path, "/")
				b.WriteString(fmt.Sprintf("    handle_path %s/* {\n        reverse_proxy %s\n    }\n", prefix, r.TargetAddr))
			}
		}
		if !hasRootProxy {
			b.WriteString("    root * /srv/webroot\n    file_server\n")
		}
		b.WriteString("}\n")
		return b.String()
	case "haproxy":
		var b strings.Builder
		b.WriteString(fmt.Sprintf("# Auto-composed HAProxy config for puzzle stack %s\nglobal\n    log stdout format raw local0\nresolvers docker_dns\n    nameserver dns1 127.0.0.11:53\n    resolve_retries 3\n    timeout resolve 1s\n    timeout retry 1s\n    hold valid 10s\ndefaults\n    mode http\n    timeout connect 5s\n    timeout client 30s\n    timeout server 30s\n    default-server init-addr last,libc,none resolvers docker_dns\n\nfrontend http_in\n    bind *:80\n", norm.StackName))
		for i, r := range routes {
			b.WriteString(fmt.Sprintf("    acl is_rt_%d path_beg %s\n    use_backend bk_rt_%d if is_rt_%d\n", i, r.Path, i, i))
		}
		if len(routes) > 0 {
			b.WriteString("    default_backend bk_rt_0\n")
		} else {
			b.WriteString("    http-request return status 200 content-type text/plain string \"Umbramux HAProxy Ready\"\n")
		}
		for i, r := range routes {
			b.WriteString(fmt.Sprintf("\nbackend bk_rt_%d\n", i))
			if r.Path != "/" {
				prefix := strings.TrimSuffix(r.Path, "/")
				b.WriteString(fmt.Sprintf("    http-request replace-path ^%s/?(.*)$ /\\1\n", prefix))
			}
			b.WriteString(fmt.Sprintf("    server s1 %s check\n", r.TargetAddr))
		}
		return b.String()
	case "apache":
		var b strings.Builder
		b.WriteString(fmt.Sprintf(`# Auto-composed self-contained Apache httpd.conf for puzzle stack %s
ServerRoot "/usr/local/apache2"
Listen 80
LoadModule mpm_event_module modules/mod_mpm_event.so
LoadModule authn_core_module modules/mod_authn_core.so
LoadModule authz_core_module modules/mod_authz_core.so
LoadModule unixd_module modules/mod_unixd.so
LoadModule dir_module modules/mod_dir.so
LoadModule mime_module modules/mod_mime.so
LoadModule log_config_module modules/mod_log_config.so
LoadModule headers_module modules/mod_headers.so
LoadModule proxy_module modules/mod_proxy.so
LoadModule proxy_http_module modules/mod_proxy_http.so
LoadModule proxy_wstunnel_module modules/mod_proxy_wstunnel.so
User www-data
Group www-data
ServerName localhost
TypesConfig conf/mime.types
DirectoryIndex index.html
ErrorLog /proc/self/fd/2
CustomLog /proc/self/fd/1 common

<Directory "/srv/webroot">
    AllowOverride None
    Require all granted
</Directory>

<VirtualHost *:80>
    DocumentRoot "/srv/webroot"
    ProxyPreserveHost On
`, norm.StackName))
		for _, r := range routes {
			b.WriteString(fmt.Sprintf("    ProxyPass %s http://%s/\n    ProxyPassReverse %s http://%s/\n", r.Path, r.TargetAddr, r.Path, r.TargetAddr))
		}
		b.WriteString("</VirtualHost>\n")
		return b.String()
	default:

		var b strings.Builder
		b.WriteString(fmt.Sprintf("# Auto-composed Nginx config for puzzle stack %s\nworker_processes auto;\nevents { worker_connections 1024; }\nhttp {\n    include mime.types;\n    default_type application/octet-stream;\n    sendfile on;\n    resolver 127.0.0.11 valid=10s ipv6=off;\n    server {\n        listen 80;\n        server_name _;\n", norm.StackName))
		hasRootProxy := false
		for i, r := range routes {
			if r.Path == "/" {
				hasRootProxy = true
				b.WriteString(fmt.Sprintf(`        location / {
            set $umx_rt_%d http://%s;
            proxy_pass $umx_rt_%d;
            proxy_http_version 1.1;
            proxy_set_header Host $host;
            proxy_set_header X-Real-IP $remote_addr;
            proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
            proxy_set_header Upgrade $http_upgrade;
            proxy_set_header Connection "upgrade";
        }
`, i, r.TargetAddr, i))
			} else {
				prefix := strings.TrimSuffix(r.Path, "/")
				b.WriteString(fmt.Sprintf(`        location %s {
            set $umx_rt_%d http://%s;
            rewrite ^%s/?(.*)$ /$1 break;
            proxy_pass $umx_rt_%d;
            proxy_http_version 1.1;
            proxy_set_header Host $host;
            proxy_set_header X-Real-IP $remote_addr;
            proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
            proxy_set_header Upgrade $http_upgrade;
            proxy_set_header Connection "upgrade";
        }
`, r.Path, i, r.TargetAddr, prefix, i))
			}
		}
		if !hasRootProxy {
			b.WriteString("        location / {\n            root /srv/webroot;\n            index index.html;\n            try_files $uri $uri/ =404;\n        }\n")
		}
		b.WriteString("    }\n}\n")
		return b.String()
	}
}

func renderWebStackReferenceCompose(norm model.WebStackBuildRequest, pieceByID map[string]model.WebStackPieceSpec, envSummary map[string]string) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("# Auto-composed Puzzle Docker Stack: %s (Umbramux v%s)\n", norm.StackName, config.Version))
	b.WriteString("services:\n")
	if norm.Ingress != "none" {
		sp := pieceByID[norm.Ingress]
		id := fmt.Sprintf("%s-%s", norm.StackName, norm.Ingress)
		b.WriteString(fmt.Sprintf("  %s:\n    image: %s\n    container_name: umbramux-%s\n    restart: unless-stopped\n    networks:\n      - umbramux-net\n", id, sp.Image, id))
		if norm.PublishHostPort > 0 {
			b.WriteString(fmt.Sprintf("    ports:\n      - \"%d:80/tcp\"\n", norm.PublishHostPort))
		}
	}
	for _, rt := range norm.Runtimes {
		sp := pieceByID[rt]
		id := fmt.Sprintf("%s-%s", norm.StackName, rt)
		b.WriteString(fmt.Sprintf("  %s:\n    image: %s\n    container_name: umbramux-%s\n    restart: unless-stopped\n    networks:\n      - umbramux-net\n", id, sp.Image, id))
		if len(envSummary) > 0 {
			b.WriteString("    environment:\n")
			keys := make([]string, 0, len(envSummary))
			for k := range envSummary {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				b.WriteString(fmt.Sprintf("      %s: %q\n", k, envSummary[k]))
			}
		}
	}
	for _, ad := range norm.Addons {
		sp := pieceByID[ad]
		id := fmt.Sprintf("%s-%s", norm.StackName, ad)
		b.WriteString(fmt.Sprintf("  %s:\n    image: %s\n    container_name: umbramux-%s\n    restart: unless-stopped\n    networks:\n      - umbramux-net\n", id, sp.Image, id))
	}
	b.WriteString("\nnetworks:\n  umbramux-net:\n    name: umbramux-net\n    external: true\n")
	return b.String()
}
