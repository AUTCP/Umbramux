package docker

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/model"
)

type CustomImageRequest struct {
	Name          string              `json:"name"`
	Image         string              `json:"image"`
	Tag           string              `json:"tag,omitempty"`
	Description   string              `json:"description,omitempty"`
	Command       []string            `json:"command,omitempty"`
	WorkingDir    string              `json:"working_dir,omitempty"`
	InternalPort  int                 `json:"internal_port,omitempty"`
	PublishPorts  []model.PortMapping `json:"publish_ports,omitempty"`
	Env           map[string]string   `json:"env,omitempty"`
	Volumes       []model.VolumeMount `json:"volumes,omitempty"`
	RestartPolicy string              `json:"restart_policy,omitempty"`
	ServerID      string              `json:"server_id,omitempty"`
}

type CustomComposeRequest struct {
	Name           string            `json:"name"`
	ComposeYAML    string            `json:"compose_yaml"`
	Description    string            `json:"description,omitempty"`
	PrimaryService string            `json:"primary_service,omitempty"`
	InternalPort   int               `json:"internal_port,omitempty"`
	AttachUMBNet   *bool             `json:"attach_umb_net,omitempty"`
	Env            map[string]string `json:"env,omitempty"`
	Files          map[string]string `json:"files,omitempty"`
	ServerID       string            `json:"server_id,omitempty"`
}

func (o *Orchestrator) ResolveSpec(inst model.Instance) model.ModuleSpec {
	if spec, ok := o.reg.Get(inst.ModuleID); ok {
		return spec
	}
	return model.ModuleSpec{
		ID:            inst.ModuleID,
		Name:          inst.Name,
		Category:      inst.Category,
		DefaultImage:  inst.Image,
		DefaultTag:    inst.PinnedTag,
		ConfigFormat:  "yaml",
		SchemaVersion: "docker-raw",
		WorkingDir:    inst.WorkingDir,
	}
}

func DefaultUISchema(cat model.Category) string {
	switch cat {
	case model.CategoryProxy, model.CategoryLegacy:
		return model.UISchemaProxyGUI
	case model.CategoryCustom:
		return model.UISchemaDockerRaw
	default:
		return model.UISchemaComponentGUI
	}
}

func (o *Orchestrator) CreateCustomImage(req CustomImageRequest) (model.Instance, error) {
	imgRepo, imgTag := splitImageRef(req.Image, req.Tag)
	if imgRepo == "" || !isSafeDockerArg(imgRepo) {
		return model.Instance{}, fmt.Errorf("invalid image reference %q (e.g. nginx:alpine or ghcr.io/org/app:latest)", req.Image)
	}
	if imgTag != "" && !isSafeDockerArg(imgTag) {
		return model.Instance{}, fmt.Errorf("invalid image tag %q", imgTag)
	}
	name := sanitizeName(req.Name)
	if name == "" {
		base := imgRepo
		if idx := strings.LastIndex(base, "/"); idx >= 0 {
			base = base[idx+1:]
		}
		name = sanitizeName(base) + "-" + config.RandomHex(2)
	}
	if _, exists := o.store.GetInstance(name); exists {
		return model.Instance{}, fmt.Errorf("instance %q already exists", name)
	}

	internalPort := req.InternalPort
	if internalPort <= 0 && len(req.PublishPorts) > 0 {
		internalPort = req.PublishPorts[0].ContainerPort
	}
	if internalPort <= 0 {
		internalPort = 80
	}
	ports := make([]model.PortMapping, 0, len(req.PublishPorts))
	for _, pm := range req.PublishPorts {
		if pm.HostPort < 1 || pm.HostPort > 65535 || pm.ContainerPort < 1 || pm.ContainerPort > 65535 {
			return model.Instance{}, fmt.Errorf("invalid publish port mapping %d:%d (ports must be 1-65535)", pm.HostPort, pm.ContainerPort)
		}
		ports = append(ports, pm)
	}

	restart := strings.TrimSpace(req.RestartPolicy)
	if restart == "" {
		restart = "unless-stopped"
	}
	switch restart {
	case "no", "always", "on-failure", "unless-stopped":
	default:
		if !strings.HasPrefix(restart, "on-failure:") || !isSafeDockerArg(restart) {
			return model.Instance{}, fmt.Errorf("invalid restart_policy %q", restart)
		}
	}
	for _, vm := range req.Volumes {
		if strings.ContainsAny(vm.Source+vm.Target, "\r\n") {
			return model.Instance{}, fmt.Errorf("invalid volume mount containing newline")
		}
	}
	serverID := strings.TrimSpace(req.ServerID)
	if serverID == "" {
		serverID = "local"
	}
	env := make(map[string]string, len(req.Env))
	for k, v := range req.Env {
		env[k] = v
	}

	now := time.Now().UTC()
	loopbackPort := 0
	if internalPort > 0 {
		loopbackPort = o.store.AllocateLoopbackPort()
	}
	inst := model.Instance{
		ID:             name,
		Name:           name,
		ModuleID:       "custom-image",
		Category:       model.CategoryCustom,
		SourceType:     model.SourceTypeCustomImage,
		UISchema:       model.UISchemaDockerRaw,
		Description:    strings.TrimSpace(req.Description),
		Image:          imgRepo,
		PinnedTag:      imgTag,
		LatestTag:      imgTag,
		Enabled:        true,
		Status:         model.StatusStopped,
		ManagementMode: model.ModeManaged,
		SchemaVersion:  "docker-raw",
		Command:        append([]string(nil), req.Command...),
		WorkingDir:     strings.TrimSpace(req.WorkingDir),
		InternalPort:   internalPort,
		LoopbackPort:   loopbackPort,
		Ports:          ports,
		Env:            env,
		Volumes:        append([]model.VolumeMount(nil), req.Volumes...),
		RestartPolicy:  restart,
		ServerID:       serverID,
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	if err := o.ensureWorkspaceDirs(); err != nil {
		return model.Instance{}, err
	}
	instDir := o.InstanceDir(inst.ID)
	if err := os.MkdirAll(instDir, 0o755); err != nil {
		return model.Instance{}, fmt.Errorf("create custom instance dir: %w", err)
	}
	if err := o.WriteEnvFile(inst); err != nil {
		return model.Instance{}, err
	}
	if err := o.WriteInstanceCompose(inst, o.ResolveSpec(inst)); err != nil {
		return model.Instance{}, err
	}
	if err := o.store.UpsertInstance(inst); err != nil {
		return model.Instance{}, err
	}
	_ = o.WriteGlobalCompose()

	_ = o.store.AddSnapshot(model.Snapshot{
		ID:         "snap-" + config.RandomHex(4),
		InstanceID: inst.ID,
		Note:       "initial custom image creation",
		CreatedAt:  time.Now().UTC(),
		Files:      o.CollectInstanceFiles(inst.ID),
	})
	return inst, nil
}

func (o *Orchestrator) CreateCustomCompose(req CustomComposeRequest) (model.Instance, error) {
	yamlBody := strings.TrimSpace(req.ComposeYAML)
	if yamlBody == "" {
		return model.Instance{}, fmt.Errorf("compose_yaml is required")
	}
	if !strings.Contains(yamlBody, "services:") {
		return model.Instance{}, fmt.Errorf("compose_yaml must contain a top-level 'services:' block")
	}
	name := sanitizeName(req.Name)
	if name == "" {
		name = "app-" + config.RandomHex(3)
	}
	if _, exists := o.store.GetInstance(name); exists {
		return model.Instance{}, fmt.Errorf("instance %q already exists", name)
	}

	attachNet := true
	if req.AttachUMBNet != nil {
		attachNet = *req.AttachUMBNet
	}
	internalPort := req.InternalPort
	if internalPort <= 0 {
		internalPort = 80
	}
	serverID := strings.TrimSpace(req.ServerID)
	if serverID == "" {
		serverID = "local"
	}
	env := make(map[string]string, len(req.Env))
	for k, v := range req.Env {
		env[k] = v
	}

	now := time.Now().UTC()
	inst := model.Instance{
		ID:             name,
		Name:           name,
		ModuleID:       "custom-compose",
		Category:       model.CategoryCustom,
		SourceType:     model.SourceTypeCustomCompose,
		UISchema:       model.UISchemaDockerRaw,
		Description:    strings.TrimSpace(req.Description),
		Image:          "custom/compose",
		PinnedTag:      "compose",
		Enabled:        true,
		Status:         model.StatusStopped,
		ManagementMode: model.ModeUnlocked,
		SchemaVersion:  "docker-compose-raw",
		InternalPort:   internalPort,
		Ports:          []model.PortMapping{},
		Env:            env,
		RestartPolicy:  "unless-stopped",
		ServerID:       serverID,
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	if err := o.ensureWorkspaceDirs(); err != nil {
		return model.Instance{}, err
	}
	instDir := o.InstanceDir(inst.ID)
	if err := os.MkdirAll(instDir, 0o755); err != nil {
		return model.Instance{}, fmt.Errorf("create custom compose dir: %w", err)
	}
	if err := os.WriteFile(filepath.Join(instDir, "docker-compose.yml"), []byte(yamlBody+"\n"), 0o644); err != nil {
		return model.Instance{}, err
	}

	if attachNet && !strings.Contains(yamlBody, "umbramux-net") {
		primarySvc := strings.TrimSpace(req.PrimaryService)
		if !isSafeComposeServiceName(primarySvc) {
			primarySvc = detectPrimaryComposeService(yamlBody)
		}
		hasServiceNetworks := strings.Contains(yamlBody, "    networks:") || strings.Contains(yamlBody, "\tnetworks:")
		hasTopNetworks := strings.Contains("\n"+yamlBody, "\nnetworks:")
		var ov strings.Builder
		ov.WriteString("# Auto-generated by Umbramux Docker Manager v2: bridges compose stack onto umbramux-net\n")

		if !strings.Contains(yamlBody, "network_mode:") {
			if hasServiceNetworks || hasTopNetworks {
				if primarySvc != "" {
					ov.WriteString("services:\n")
					ov.WriteString(fmt.Sprintf("  %s:\n", primarySvc))
					ov.WriteString("    networks:\n")
					ov.WriteString("      umbramux-net:\n")
					ov.WriteString("        aliases:\n")
					ov.WriteString(fmt.Sprintf("          - %s\n", inst.ID))
					ov.WriteString("networks:\n  umbramux-net:\n    name: umbramux-net\n    external: true\n")
				} else {
					ov.WriteString("networks:\n  default:\n    name: umbramux-net\n    external: true\n")
				}
			} else {
				if primarySvc != "" && primarySvc != inst.ID {
					ov.WriteString("services:\n")
					ov.WriteString(fmt.Sprintf("  %s:\n", primarySvc))
					ov.WriteString("    networks:\n")
					ov.WriteString("      default:\n")
					ov.WriteString("        aliases:\n")
					ov.WriteString(fmt.Sprintf("          - %s\n", inst.ID))
				}
				ov.WriteString("networks:\n  default:\n    name: umbramux-net\n    external: true\n")
			}
			_ = os.WriteFile(filepath.Join(instDir, "docker-compose.override.yml"), []byte(ov.String()), 0o644)
		}
	}
	for rel, content := range req.Files {
		clean := filepath.Clean(filepath.FromSlash(rel))
		if filepath.IsAbs(clean) || strings.HasPrefix(clean, "..") {
			continue
		}
		full := filepath.Join(instDir, clean)
		_ = os.MkdirAll(filepath.Dir(full), 0o755)
		_ = os.WriteFile(full, []byte(content), 0o644)
	}
	if err := o.WriteEnvFile(inst); err != nil {
		return model.Instance{}, err
	}
	if err := o.store.UpsertInstance(inst); err != nil {
		return model.Instance{}, err
	}

	_ = o.store.AddSnapshot(model.Snapshot{
		ID:         "snap-" + config.RandomHex(4),
		InstanceID: inst.ID,
		Note:       "initial custom compose import",
		CreatedAt:  time.Now().UTC(),
		Files:      o.CollectInstanceFiles(inst.ID),
	})
	return inst, nil
}

func (o *Orchestrator) EnsureUMBNetwork(ctx context.Context) error {
	if _, err := o.runner.Run(ctx, "", o.cfg.GetDockerBin(), "network", "inspect", "umbramux-net"); err == nil {
		return nil
	}
	_, err := o.runner.Run(ctx, "", o.cfg.GetDockerBin(), "network", "create", "--driver", "bridge", "umbramux-net")
	return err
}

func (o *Orchestrator) InternalTargets() []model.InternalServiceTarget {
	insts := o.store.ListInstances()
	out := make([]model.InternalServiceTarget, 0, len(insts))
	for _, inst := range insts {
		if !inst.Enabled || inst.ID == "port-gateway" {
			continue
		}
		port := inst.InternalPort
		if port <= 0 && len(inst.Ports) > 0 {
			port = inst.Ports[0].ContainerPort
		}
		if port <= 0 {
			if spec, ok := o.reg.Get(inst.ModuleID); ok && len(spec.DefaultPorts) > 0 {
				port = spec.DefaultPorts[0].ContainerPort
			}
		}
		if port <= 0 {
			port = 80
		}
		cname := "umbramux-" + inst.ID
		if inst.SourceType == model.SourceTypeCustomCompose {
			cname = inst.ID
		}
		schema := inst.UISchema
		if schema == "" {
			schema = DefaultUISchema(inst.Category)
		}
		out = append(out, model.InternalServiceTarget{
			InstanceID:    inst.ID,
			ContainerName: cname,
			Category:      inst.Category,
			UISchema:      schema,
			InternalPort:  port,
			Address:       fmt.Sprintf("%s:%d", cname, port),
			Status:        string(inst.Status),
		})
	}
	return out
}

func isSafeDockerArg(s string) bool {
	if s == "" || strings.HasPrefix(s, "-") {
		return false
	}
	return !strings.ContainsAny(s, " \t\r\n\x00")
}

func (o *Orchestrator) PullImage(ctx context.Context, imageRef string) (string, error) {
	imageRef = strings.TrimSpace(imageRef)
	if !isSafeDockerArg(imageRef) {
		return "", fmt.Errorf("invalid image reference %q", imageRef)
	}
	return o.runner.Run(ctx, "", o.cfg.GetDockerBin(), "pull", imageRef)
}

func (o *Orchestrator) RemoveImage(ctx context.Context, imageRef string, force bool) (string, error) {
	imageRef = strings.TrimSpace(imageRef)
	if !isSafeDockerArg(imageRef) {
		return "", fmt.Errorf("invalid image ID or reference %q", imageRef)
	}
	args := []string{"rmi"}
	if force {
		args = append(args, "-f")
	}
	args = append(args, imageRef)
	out, err := o.runner.Run(ctx, "", o.cfg.GetDockerBin(), args...)
	if err != nil {
		msg := strings.TrimSpace(out)
		if !force {
			holders, _ := o.runner.Run(ctx, "", o.cfg.GetDockerBin(), "ps", "-a", "--filter", "ancestor="+imageRef, "--format", "{{.Names}}({{.State}})")
			holders = strings.TrimSpace(strings.ReplaceAll(holders, "\n", ", "))
			if holders != "" {
				return out, fmt.Errorf("image is in use by container(s) [%s]; remove them first or use force delete: %s", holders, msg)
			}
			return out, fmt.Errorf("failed to remove image (multiple tags or referenced container; try force delete): %s", msg)
		}
		if msg != "" {
			return out, fmt.Errorf("docker rmi -f failed: %s", msg)
		}
	}
	return out, err
}

func (o *Orchestrator) ContainerAction(ctx context.Context, nameOrID, action string) (string, error) {
	nameOrID = strings.TrimSpace(nameOrID)
	action = strings.ToLower(strings.TrimSpace(action))
	if !isSafeDockerArg(nameOrID) {
		return "", fmt.Errorf("invalid container name or ID %q", nameOrID)
	}
	switch action {
	case "start", "stop", "restart":
		out, err := o.runner.Run(ctx, "", o.cfg.GetDockerBin(), action, nameOrID)
		if err == nil {
			if instID := strings.TrimPrefix(nameOrID, "umbramux-"); instID != "" {
				if _, ok := o.store.GetInstance(instID); ok {
					if action == "stop" {
						_ = o.store.UpdateInstanceStatus(instID, model.StatusStopped)
					} else {
						_ = o.store.UpdateInstanceStatus(instID, model.StatusRunning)
					}
				}
			}
		}
		return out, err
	default:
		return "", fmt.Errorf("unsupported container action %q (use start, stop, or restart)", action)
	}
}

func (o *Orchestrator) RemoveContainer(ctx context.Context, nameOrID string, force bool) (string, error) {
	nameOrID = strings.TrimSpace(nameOrID)
	if !isSafeDockerArg(nameOrID) {
		return "", fmt.Errorf("invalid container name or ID %q", nameOrID)
	}
	args := []string{"rm"}
	if force {
		args = append(args, "-f")
	}
	args = append(args, nameOrID)
	out, err := o.runner.Run(ctx, "", o.cfg.GetDockerBin(), args...)
	if err != nil && strings.TrimSpace(out) != "" {
		return out, fmt.Errorf("docker rm failed: %s", strings.TrimSpace(out))
	}
	if err == nil {
		if instID := strings.TrimPrefix(nameOrID, "umbramux-"); instID != "" {
			if _, ok := o.store.GetInstance(instID); ok {
				_ = o.store.UpdateInstanceStatus(instID, model.StatusStopped)
			}
		}
	}
	return out, err
}

func (o *Orchestrator) ContainerBridgeIP(ctx context.Context, instanceID string) string {
	candidates := []string{"umbramux-" + instanceID, instanceID}
	if idsOut, err := o.runner.Run(ctx, "", o.cfg.GetDockerBin(), "ps", "-q", "--filter", "label=com.docker.compose.project="+o.projectName(instanceID)); err == nil {
		for _, cid := range strings.Fields(idsOut) {
			candidates = append(candidates, cid)
		}
	}
	for _, c := range candidates {
		out, err := o.runner.Run(ctx, "", o.cfg.GetDockerBin(), "inspect", "-f",
			"{{with index .NetworkSettings.Networks \"umbramux-net\"}}{{.IPAddress}}{{else}}{{range .NetworkSettings.Networks}}{{.IPAddress}} {{end}}{{end}}", c)
		if err == nil {
			for _, ip := range strings.Fields(out) {
				if parsed := net.ParseIP(ip); parsed != nil {
					return parsed.String()
				}
			}
		}
	}
	return ""
}

func (o *Orchestrator) PruneImages(ctx context.Context) (string, error) {
	return o.runner.Run(ctx, "", o.cfg.GetDockerBin(), "image", "prune", "-f")
}

func (o *Orchestrator) ListNetworks(ctx context.Context) ([]model.DockerNetworkInfo, error) {
	out, err := o.runner.Run(ctx, "", o.cfg.GetDockerBin(), "network", "ls", "--format", "{{.ID}}\t{{.Name}}\t{{.Driver}}\t{{.Scope}}")
	if err != nil {
		return nil, err
	}
	var list []model.DockerNetworkInfo
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 4 {
			continue
		}
		list = append(list, model.DockerNetworkInfo{
			ID: parts[0], Name: parts[1], Driver: parts[2], Scope: parts[3],
		})
	}
	return list, nil
}

func (o *Orchestrator) ListVolumes(ctx context.Context) ([]model.DockerVolumeInfo, error) {
	out, err := o.runner.Run(ctx, "", o.cfg.GetDockerBin(), "volume", "ls", "--format", "{{.Name}}\t{{.Driver}}\t{{.Mountpoint}}")
	if err != nil {
		return nil, err
	}
	var list []model.DockerVolumeInfo
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 2 {
			continue
		}
		mp := ""
		if len(parts) >= 3 {
			mp = parts[2]
		}
		list = append(list, model.DockerVolumeInfo{
			Name: parts[0], Driver: parts[1], Mountpoint: mp,
		})
	}
	return list, nil
}

func (o *Orchestrator) DiskUsage(ctx context.Context) (string, error) {
	return o.runner.Run(ctx, "", o.cfg.GetDockerBin(), "system", "df")
}

func (o *Orchestrator) ExecOnce(ctx context.Context, container string, cmd []string) (string, error) {
	return o.ExecWithOptions(ctx, container, "", cmd)
}

func detectPrimaryComposeService(yamlBody string) string {
	lines := strings.Split(strings.ReplaceAll(yamlBody, "\r\n", "\n"), "\n")
	var (
		inServices     bool
		inCasa         bool
		casaMain       string
		servicesIndent = -1
		svcIndent      = -1
		curSvc         string
		inPorts        bool
		portsIndent    = -1
		services       []string
		svcHasHTTPPort = map[string]bool{}
	)
	dbLike := map[string]bool{
		"db": true, "database": true, "mysql": true, "mariadb": true,
		"postgres": true, "postgresql": true, "pg": true, "redis": true,
		"valkey": true, "memcached": true, "mongo": true, "mongodb": true,
	}
	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := len(raw) - len(strings.TrimLeft(raw, " "))
		if indent == 0 {
			inServices = trimmed == "services:" || strings.HasPrefix(trimmed, "services: ")
			inCasa = trimmed == "x-casaos:" || strings.HasPrefix(trimmed, "x-casaos: ")
			if inServices {
				servicesIndent = 0
			}
			curSvc = ""
			inPorts = false
			continue
		}
		if inCasa {
			if k, v, ok := strings.Cut(trimmed, ":"); ok && strings.EqualFold(strings.TrimSpace(k), "main") {
				casaMain = strings.Trim(strings.TrimSpace(v), "\"'")
			}
			continue
		}
		if !inServices {
			continue
		}
		if indent <= servicesIndent {
			inServices = false
			continue
		}
		if (svcIndent == -1 || indent == svcIndent) && !strings.HasPrefix(trimmed, "-") && strings.Contains(trimmed, ":") {
			k := strings.Trim(strings.TrimSpace(strings.SplitN(trimmed, ":", 2)[0]), "\"'")
			if isSafeComposeServiceName(k) && k != "x-casaos" {
				svcIndent = indent
				curSvc = k
				inPorts = false
				services = append(services, k)
			}
			continue
		}
		if curSvc == "" {
			continue
		}
		if inPorts && indent <= portsIndent && !strings.HasPrefix(trimmed, "-") {
			inPorts = false
		}
		if inPorts && strings.HasPrefix(trimmed, "-") {
			svcHasHTTPPort[curSvc] = true
			continue
		}
		if k, _, ok := strings.Cut(trimmed, ":"); ok && strings.EqualFold(strings.TrimSpace(k), "ports") {
			inPorts = true
			portsIndent = indent
		}
	}
	if len(services) == 0 {
		return ""
	}
	if casaMain != "" {
		for _, s := range services {
			if strings.EqualFold(s, casaMain) {
				return s
			}
		}
	}
	for _, s := range services {
		if !dbLike[strings.ToLower(s)] && svcHasHTTPPort[s] {
			return s
		}
	}
	for _, s := range services {
		if !dbLike[strings.ToLower(s)] {
			return s
		}
	}
	return services[0]
}

func isSafeComposeServiceName(s string) bool {
	if s == "" || len(s) > 64 {
		return false
	}
	for _, r := range s {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.') {
			return false
		}
	}
	return true
}

func splitImageRef(image, explicitTag string) (repo, tag string) {
	image = strings.TrimSpace(image)
	explicitTag = strings.TrimSpace(explicitTag)
	if image == "" {
		return "", ""
	}
	lastSlash := strings.LastIndex(image, "/")
	lastColon := strings.LastIndex(image, ":")
	if lastColon > lastSlash {
		repo = image[:lastColon]
		tag = image[lastColon+1:]
	} else {
		repo = image
		tag = "latest"
	}
	if explicitTag != "" {
		tag = explicitTag
	}
	return repo, tag
}
