package docker

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/registry"
	"github.com/umbramux/umbramux/umbramux-core/store"
)

type Runner interface {
	Run(ctx context.Context, dir string, name string, args ...string) (string, error)
	Stream(ctx context.Context, dir string, stdout, stderr io.Writer, name string, args ...string) error
}

type ExecRunner struct{}

func (ExecRunner) Run(ctx context.Context, dir string, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	return out.String(), err
}

func (ExecRunner) Stream(ctx context.Context, dir string, stdout, stderr io.Writer, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	return cmd.Run()
}

type Orchestrator struct {
	cfg      *config.Config
	store    *store.Store
	reg      *registry.Registry
	runner   Runner
	onRemove func(instanceID string)
}

func (o *Orchestrator) SetOnRemove(fn func(instanceID string)) {
	o.onRemove = fn
}

func NewOrchestrator(cfg *config.Config, st *store.Store, reg *registry.Registry, runner Runner) *Orchestrator {
	if runner == nil {
		runner = ExecRunner{}
	}
	return &Orchestrator{
		cfg:    cfg,
		store:  st,
		reg:    reg,
		runner: runner,
	}
}

func (o *Orchestrator) InstanceDir(instanceID string) string {
	return filepath.Join(o.cfg.WorkspacesDir(), instanceID)
}

type CreateInstanceRequest struct {
	Name           string              `json:"name"`
	ModuleID       string              `json:"module_id"`
	PinnedTag      string              `json:"pinned_tag,omitempty"`
	InternalPort   int                 `json:"internal_port,omitempty"`
	Ports          []model.PortMapping `json:"ports,omitempty"`
	Env            map[string]string   `json:"env,omitempty"`
	Volumes        []model.VolumeMount `json:"volumes,omitempty"`
	NetworkMode    string              `json:"network_mode,omitempty"`
	LegacyMode     bool                `json:"legacy_mode,omitempty"`
	TLSCertDomain  string              `json:"tls_cert_domain,omitempty"`
	FallbackTarget string              `json:"fallback_target,omitempty"`
	ServerID       string              `json:"server_id,omitempty"`
	Files          map[string]string   `json:"files,omitempty"`
}

func (o *Orchestrator) CreateInstance(req CreateInstanceRequest) (model.Instance, error) {
	spec, ok := o.reg.Get(req.ModuleID)
	if !ok {
		return model.Instance{}, fmt.Errorf("unknown module %q", req.ModuleID)
	}
	name := sanitizeName(req.Name)
	if name == "" {
		name = fmt.Sprintf("%s-%s", spec.ID, config.RandomHex(3))
	}
	if _, exists := o.store.GetInstance(name); exists {
		return model.Instance{}, fmt.Errorf("instance %q already exists", name)
	}
	tag := req.PinnedTag
	if tag == "" {
		tag = spec.DefaultTag
	}
	ports := req.Ports
	if ports == nil && len(spec.DefaultPorts) > 0 {
		ports = append([]model.PortMapping(nil), spec.DefaultPorts...)
	}
	env := make(map[string]string)
	for k, v := range spec.DefaultEnv {
		env[k] = v
	}
	for k, v := range req.Env {
		env[k] = v
	}
	serverID := req.ServerID
	if serverID == "" {
		serverID = "local"
	}
	legacy := req.LegacyMode || spec.SupportsLegacy

	internalPort := req.InternalPort
	if internalPort <= 0 {
		if len(ports) > 0 {
			internalPort = ports[0].ContainerPort
		} else if len(spec.DefaultPorts) > 0 {
			internalPort = spec.DefaultPorts[0].ContainerPort
		}
	}
	loopbackPort := 0
	if internalPort > 0 && req.NetworkMode == "" {
		loopbackPort = o.store.AllocateLoopbackPort()
	}

	now := time.Now().UTC()
	inst := model.Instance{
		ID:             name,
		Name:           name,
		ModuleID:       spec.ID,
		Category:       spec.Category,
		SourceType:     model.SourceTypeModule,
		UISchema:       DefaultUISchema(spec.Category),
		Image:          spec.DefaultImage,
		PinnedTag:      tag,
		LatestTag:      spec.DefaultTag,
		Enabled:        true,
		Status:         model.StatusStopped,
		ManagementMode: model.ModeManaged,
		LegacyMode:     legacy,
		SchemaVersion:  spec.SchemaVersion,
		InternalPort:   internalPort,
		LoopbackPort:   loopbackPort,
		TLSCertDomain:  strings.TrimSpace(req.TLSCertDomain),
		FallbackTarget: strings.TrimSpace(req.FallbackTarget),
		Ports:          ports,
		Env:            env,
		Volumes:        req.Volumes,
		NetworkMode:    req.NetworkMode,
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
		return model.Instance{}, fmt.Errorf("create instance dir: %w", err)
	}

	files, err := o.reg.DefaultFiles(spec.ID, inst.Name)
	if err != nil {
		return model.Instance{}, err
	}
	for rel, content := range req.Files {
		files[rel] = content
	}
	for rel, content := range files {
		fullPath := filepath.Join(instDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
			return model.Instance{}, err
		}
		if err := os.WriteFile(fullPath, []byte(content), 0o644); err != nil {
			return model.Instance{}, err
		}
	}

	for _, dm := range spec.DataMounts {
		if strings.HasPrefix(dm, "{inst}/") {
			hostPart, _, _ := strings.Cut(strings.TrimPrefix(dm, "{inst}/"), ":")
			if hostPart != "" {
				_ = os.MkdirAll(filepath.Join(instDir, filepath.FromSlash(hostPart)), 0o755)
			}
		}
	}

	if err := o.WriteEnvFile(inst); err != nil {
		return model.Instance{}, err
	}
	if err := o.WriteInstanceCompose(inst, spec); err != nil {
		return model.Instance{}, err
	}
	if err := o.store.UpsertInstance(inst); err != nil {
		return model.Instance{}, err
	}
	_ = o.WriteGlobalCompose()

	snapFiles := o.CollectInstanceFiles(inst.ID)
	_ = o.store.AddSnapshot(model.Snapshot{
		ID:         "snap-" + config.RandomHex(4),
		InstanceID: inst.ID,
		Note:       "initial creation",
		CreatedAt:  time.Now().UTC(),
		Files:      snapFiles,
	})
	return inst, nil
}

func (o *Orchestrator) ensureWorkspaceDirs() error {
	dirs := []string{
		o.cfg.WorkspacesDir(),
		o.cfg.SocketsDir(),
		o.cfg.CertsDir(),
		o.cfg.WebrootDir(),
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}

	indexPath := filepath.Join(o.cfg.WebrootDir(), "index.html")
	if _, err := os.Stat(indexPath); os.IsNotExist(err) {
		_ = os.WriteFile(indexPath, []byte(`<!DOCTYPE html>
<html lang="en">
<head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Welcome</title></head>
<body style="font-family:system-ui,sans-serif;max-width:680px;margin:4rem auto;padding:0 1rem;color:#222;">
<h1>Service Online</h1>
<p>Static edge node operational.</p>
</body>
</html>
`), 0o644)
	}
	return nil
}

func (o *Orchestrator) Config() *config.Config {
	return o.cfg
}

func (o *Orchestrator) Runner() Runner {
	return o.runner
}

func (o *Orchestrator) LookupSpec(moduleID string) (model.ModuleSpec, bool) {
	return o.reg.Get(moduleID)
}

func (o *Orchestrator) WriteEnvFile(inst model.Instance) error {
	instDir := o.InstanceDir(inst.ID)
	keys := make([]string, 0, len(inst.Env))
	for k := range inst.Env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString("# Managed by Umbramux\n")
	for _, k := range keys {
		cleanKey := strings.TrimSpace(strings.NewReplacer("\r", "", "\n", "", "=", "").Replace(k))
		if cleanKey == "" {
			continue
		}
		cleanVal := strings.NewReplacer("\r", "", "\n", "").Replace(inst.Env[k])
		b.WriteString(fmt.Sprintf("%s=%s\n", cleanKey, cleanVal))
	}
	return os.WriteFile(filepath.Join(instDir, ".env"), []byte(b.String()), 0o600)
}

func (o *Orchestrator) RenderInstanceCompose(inst model.Instance, spec model.ModuleSpec) string {
	var b strings.Builder
	b.WriteString("# Generated by Umbramux v" + config.Version + " (Pure Docker Orchestration)\n")
	b.WriteString("services:\n")
	o.writeServiceBlock(&b, inst, spec, ".")
	b.WriteString("\nnetworks:\n")
	b.WriteString("  umbramux-net:\n")
	b.WriteString("    name: umbramux-net\n")
	b.WriteString("    external: true\n")
	return b.String()
}

func (o *Orchestrator) writeServiceBlock(b *strings.Builder, inst model.Instance, spec model.ModuleSpec, relBase string) {
	imageRef, _, _ := o.ResolveImageRef(inst.ModuleID, inst.Image, inst.PinnedTag)
	restart := inst.RestartPolicy
	if restart == "" {
		restart = "unless-stopped"
	}

	b.WriteString(fmt.Sprintf("  %s:\n", inst.ID))
	b.WriteString(fmt.Sprintf("    image: %s\n", imageRef))
	b.WriteString(fmt.Sprintf("    container_name: umbramux-%s\n", inst.ID))
	b.WriteString(fmt.Sprintf("    restart: %s\n", restart))
	b.WriteString("    labels:\n")
	b.WriteString("      umbramux.managed: \"true\"\n")
	b.WriteString(fmt.Sprintf("      umbramux.instance: %q\n", inst.ID))
	b.WriteString(fmt.Sprintf("      umbramux.module: %q\n", inst.ModuleID))
	b.WriteString(fmt.Sprintf("      umbramux.category: %q\n", inst.Category))
	uiSchema := inst.UISchema
	if uiSchema == "" {
		uiSchema = DefaultUISchema(inst.Category)
	}
	b.WriteString(fmt.Sprintf("      umbramux.ui_schema: %q\n", uiSchema))
	if inst.SourceType != "" {
		b.WriteString(fmt.Sprintf("      umbramux.source: %q\n", inst.SourceType))
	}
	b.WriteString(fmt.Sprintf("      umbramux.legacy: \"%t\"\n", inst.LegacyMode))

	cmd := inst.Command
	if len(cmd) == 0 {
		cmd = defaultContainerCmd(spec)
	}
	if len(cmd) > 0 {
		b.WriteString("    command: [")
		for i, c := range cmd {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(fmt.Sprintf("%q", c))
		}
		b.WriteString("]\n")
	}

	if inst.NetworkMode != "" {
		b.WriteString(fmt.Sprintf("    network_mode: %q\n", inst.NetworkMode))
	} else {
		if spec.Category == model.CategoryIngress {
			b.WriteString("    extra_hosts:\n")
			b.WriteString("      - \"host.docker.internal:host-gateway\"\n")
		}
		b.WriteString("    networks:\n")
		b.WriteString("      - umbramux-net\n")
		hasAnyPorts := len(inst.Ports) > 0 || (inst.LoopbackPort > 0 && inst.InternalPort > 0)
		if hasAnyPorts {
			b.WriteString("    ports:\n")
			for _, p := range inst.Ports {
				switch p.Protocol {
				case "udp":
					b.WriteString(fmt.Sprintf("      - \"%d:%d/udp\"\n", p.HostPort, p.ContainerPort))
				case "tcp+udp":
					b.WriteString(fmt.Sprintf("      - \"%d:%d/tcp\"\n", p.HostPort, p.ContainerPort))
					b.WriteString(fmt.Sprintf("      - \"%d:%d/udp\"\n", p.HostPort, p.ContainerPort))
				default:
					b.WriteString(fmt.Sprintf("      - \"%d:%d/tcp\"\n", p.HostPort, p.ContainerPort))
				}
			}

			if inst.LoopbackPort > 0 && inst.InternalPort > 0 {
				switch inst.ModuleID {
				case "hysteria2", "tuic", "wireguard":
					b.WriteString(fmt.Sprintf("      - \"127.0.0.1:%d:%d/udp\"\n", inst.LoopbackPort, inst.InternalPort))
				case "sing-box", "naiveproxy", "openvpn", "shadowsocks-rust", "mihomo", "custom-image", SandboxModuleID:
					b.WriteString(fmt.Sprintf("      - \"127.0.0.1:%d:%d/tcp\"\n", inst.LoopbackPort, inst.InternalPort))
					b.WriteString(fmt.Sprintf("      - \"127.0.0.1:%d:%d/udp\"\n", inst.LoopbackPort, inst.InternalPort))
				default:
					b.WriteString(fmt.Sprintf("      - \"127.0.0.1:%d:%d/tcp\"\n", inst.LoopbackPort, inst.InternalPort))
				}
			}
			if hp := strings.TrimSpace(inst.Env["MID_HTTP_LOOPBACK"]); hp != "" {
				b.WriteString(fmt.Sprintf("      - \"127.0.0.1:%s:80/tcp\"\n", hp))
			}
		}
	}

	workDir := strings.TrimSpace(inst.WorkingDir)
	if workDir == "" {
		workDir = spec.WorkingDir
	}
	if workDir != "" {
		b.WriteString(fmt.Sprintf("    working_dir: %q\n", workDir))
	}
	if len(spec.CapAdd) > 0 {
		b.WriteString("    cap_add:\n")
		for _, capName := range spec.CapAdd {
			b.WriteString(fmt.Sprintf("      - %s\n", capName))
		}
	}
	if len(spec.Devices) > 0 {
		b.WriteString("    devices:\n")
		for _, dev := range spec.Devices {
			b.WriteString(fmt.Sprintf("      - %s\n", dev))
		}
	}
	if len(spec.Sysctls) > 0 {
		b.WriteString("    sysctls:\n")
		for _, sc := range spec.Sysctls {
			b.WriteString(fmt.Sprintf("      - %s\n", sc))
		}
	}

	b.WriteString("    env_file:\n")
	b.WriteString(fmt.Sprintf("      - %s/.env\n", relBase))

	volumes := o.buildVolumeLines(inst, spec, relBase)
	if len(volumes) > 0 {
		b.WriteString("    volumes:\n")
		for _, v := range volumes {
			b.WriteString(fmt.Sprintf("      - %s\n", v))
		}
	}
}

func absSlashPath(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		return filepath.ToSlash(abs)
	}
	return filepath.ToSlash(p)
}

func (o *Orchestrator) buildVolumeLines(inst model.Instance, spec model.ModuleSpec, relBase string) []string {
	var vols []string

	switch spec.Category {
	case model.CategoryRuntime:
		if spec.ID == "php" {

			vols = append(vols, fmt.Sprintf("%s/public:/var/www/html", relBase))
		} else {
			vols = append(vols, fmt.Sprintf("%s:/app", relBase))
		}
	default:
		if spec.ConfigPath != "" {
			cfgBase := filepath.Base(spec.ConfigPath)
			vols = append(vols, fmt.Sprintf("%s/%s:%s", relBase, cfgBase, spec.ConfigPath))
		}
	}
	for _, dm := range spec.DataMounts {
		vols = append(vols, strings.ReplaceAll(dm, "{inst}", relBase))
	}

	if spec.Category == model.CategoryProxy || spec.Category == model.CategoryIngress ||
		spec.Category == model.CategoryLegacy || spec.Category == model.CategoryWeb2 {
		vols = append(vols, fmt.Sprintf("%s:/run/umbramux", absSlashPath(o.cfg.SocketsDir())))
		vols = append(vols, fmt.Sprintf("%s:/etc/umbramux/certs:ro", absSlashPath(o.cfg.CertsDir())))
		vols = append(vols, fmt.Sprintf("%s:/srv/webroot", absSlashPath(o.cfg.WebrootDir())))
	}
	for _, vm := range inst.Volumes {
		suffix := ""
		if vm.ReadOnly {
			suffix = ":ro"
		}
		vols = append(vols, fmt.Sprintf("%s:%s%s", vm.Source, vm.Target, suffix))
	}
	return vols
}

func defaultContainerCmd(spec model.ModuleSpec) []string {
	switch spec.ID {
	case "sing-box":
		return []string{"run", "-c", "/etc/sing-box/config.json"}
	case "xray", "xray-prepqc":
		return []string{"run", "-config", "/usr/local/etc/xray/config.json"}
	case "xray-1x":
		return []string{"/usr/bin/xray", "run", "-config", "/etc/xray/config.json"}
	case "hysteria2":
		return []string{"server", "-c", "/etc/hysteria/config.yaml"}
	case "mihomo":
		return []string{"-d", "/root/.config/mihomo"}
	case "v2ray-v4":
		return []string{"v2ray", "-config=/etc/v2ray/config.json"}
	case "v2ray-v5":
		return []string{"run", "-c", "/etc/v2ray/config.json"}
	case "shadowsocks-rust":
		return []string{"ssserver", "--log-without-time", "-c", "/etc/shadowsocks-rust/config.json"}
	case "python":
		return []string{"sh", "-c", "cd /app && pip install -q -r requirements.txt && uvicorn main:app --host 0.0.0.0 --port 8000"}
	case "golang":
		return []string{"sh", "-c", "cd /app && go run ."}
	case "cpp":
		return []string{"sh", "-c", "cd /app && g++ -std=c++20 -O2 main.cpp -o worker && ./worker && exec tail -f /dev/null"}
	case "rust":
		return []string{"sh", "-c", "cd /app && cargo run --release && exec tail -f /dev/null"}
	case "nodejs":
		return []string{"sh", "-c", "cd /app && node index.js"}
	case "bash":
		return []string{"sh", "-c", "chmod +x /app/run.sh && /app/run.sh && exec tail -f /dev/null"}
	default:
		return nil
	}
}

func (o *Orchestrator) WriteInstanceCompose(inst model.Instance, spec model.ModuleSpec) error {
	if inst.ManagementMode == model.ModeUnlocked || inst.SourceType == model.SourceTypeCustomCompose {
		return nil
	}
	yml := o.RenderInstanceCompose(inst, spec)
	return os.WriteFile(filepath.Join(o.InstanceDir(inst.ID), "docker-compose.yml"), []byte(yml), 0o644)
}

func (o *Orchestrator) WriteGlobalCompose() error {
	instances := o.store.ListInstances()
	var b strings.Builder
	b.WriteString("# Combined Uni Module Deck Compose Stack\n")
	b.WriteString("services:\n")
	count := 0
	for _, inst := range instances {
		if !inst.Enabled || inst.SourceType == model.SourceTypeCustomCompose {
			continue
		}
		spec := o.ResolveSpec(inst)
		o.writeServiceBlock(&b, inst, spec, "./"+inst.ID)
		count++
	}
	if count == 0 {
		b.WriteString("  # No enabled instances yet\n")
	}
	b.WriteString("\nnetworks:\n")
	b.WriteString("  umbramux-net:\n")
	b.WriteString("    name: umbramux-net\n")
	b.WriteString("    external: true\n")
	return os.WriteFile(filepath.Join(o.cfg.WorkspacesDir(), "docker-compose.yml"), []byte(b.String()), 0o644)
}

func (o *Orchestrator) Start(ctx context.Context, instanceID string) (string, error) {
	inst, ok := o.store.GetInstance(instanceID)
	if !ok {
		return "", fmt.Errorf("instance %q not found", instanceID)
	}

	_ = o.EnsureUMBNetwork(ctx)
	dir := o.InstanceDir(inst.ID)
	out, err := o.runner.Run(ctx, dir, o.cfg.GetDockerBin(), "compose", "-p", o.projectName(inst.ID), "up", "-d")
	if err != nil {
		_ = o.store.UpdateInstanceStatus(inst.ID, model.StatusError)
		return out, fmt.Errorf("docker compose up failed: %w (%s)", err, strings.TrimSpace(out))
	}

	_ = o.store.UpdateInstanceStatus(inst.ID, model.StatusRunning)
	return out, nil
}

func (o *Orchestrator) Stop(ctx context.Context, instanceID string) (string, error) {
	inst, ok := o.store.GetInstance(instanceID)
	if !ok {
		return "", fmt.Errorf("instance %q not found", instanceID)
	}
	dir := o.InstanceDir(inst.ID)
	out, err := o.runner.Run(ctx, dir, o.cfg.GetDockerBin(), "compose", "-p", o.projectName(inst.ID), "stop")
	if err != nil {
		return out, fmt.Errorf("docker compose stop failed: %w (%s)", err, strings.TrimSpace(out))
	}
	_ = o.store.UpdateInstanceStatus(inst.ID, model.StatusStopped)
	return out, nil
}

func (o *Orchestrator) Restart(ctx context.Context, instanceID string) (string, error) {
	inst, ok := o.store.GetInstance(instanceID)
	if !ok {
		return "", fmt.Errorf("instance %q not found", instanceID)
	}
	dir := o.InstanceDir(inst.ID)
	out, err := o.runner.Run(ctx, dir, o.cfg.GetDockerBin(), "compose", "-p", o.projectName(inst.ID), "restart")
	if err != nil {
		return out, fmt.Errorf("docker compose restart failed: %w (%s)", err, strings.TrimSpace(out))
	}
	_ = o.store.UpdateInstanceStatus(inst.ID, model.StatusRunning)
	return out, nil
}

func (o *Orchestrator) Reload(ctx context.Context, instanceID string) (string, error) {
	inst, ok := o.store.GetInstance(instanceID)
	if !ok {
		return "", fmt.Errorf("instance %q not found", instanceID)
	}
	spec, ok := o.reg.Get(inst.ModuleID)
	if !ok || len(spec.ReloadCmd) == 0 {
		return o.Restart(ctx, instanceID)
	}
	args := append([]string{"exec", "umbramux-" + inst.ID}, spec.ReloadCmd...)
	out, err := o.runner.Run(ctx, o.InstanceDir(inst.ID), o.cfg.GetDockerBin(), args...)
	if err != nil {

		restartOut, rErr := o.Restart(ctx, instanceID)
		return out + "\n[fallback restart]\n" + restartOut, rErr
	}
	return out, nil
}

func (o *Orchestrator) PinTag(instanceID, tag string) (model.Instance, error) {
	inst, ok := o.store.GetInstance(instanceID)
	if !ok {
		return model.Instance{}, fmt.Errorf("instance %q not found", instanceID)
	}
	if inst.SourceType == model.SourceTypeCustomCompose {
		return model.Instance{}, fmt.Errorf("custom compose instance %q manages its own image tags inside docker-compose.yml (edit via Escape Hatch)", instanceID)
	}
	tag = strings.TrimSpace(tag)
	if tag != "" && !isSafeDockerArg(tag) {
		return model.Instance{}, fmt.Errorf("invalid image tag %q", tag)
	}
	spec := o.ResolveSpec(inst)
	inst.PinnedTag = tag
	inst.UpdateAvailable = (inst.LatestTag != "" && inst.PinnedTag != inst.LatestTag)
	if err := o.WriteInstanceCompose(inst, spec); err != nil {
		return model.Instance{}, err
	}
	if err := o.store.UpsertInstance(inst); err != nil {
		return model.Instance{}, err
	}
	_ = o.WriteGlobalCompose()
	return inst, nil
}

func (o *Orchestrator) Remove(ctx context.Context, instanceID string, purgeFiles bool) error {
	inst, ok := o.store.GetInstance(instanceID)
	if !ok {
		return fmt.Errorf("instance %q not found", instanceID)
	}
	dir := o.InstanceDir(inst.ID)
	if _, statErr := os.Stat(dir); statErr == nil {
		_, _ = o.runner.Run(ctx, dir, o.cfg.GetDockerBin(), "compose", "-p", o.projectName(inst.ID), "down", "--remove-orphans", "-t", "5")
	}

	_, _ = o.runner.Run(ctx, "", o.cfg.GetDockerBin(), "rm", "-f", "umbramux-"+inst.ID)
	for _, flt := range []string{"label=umbramux.instance=" + inst.ID, "label=com.docker.compose.project=" + o.projectName(inst.ID)} {
		if idsOut, err := o.runner.Run(ctx, "", o.cfg.GetDockerBin(), "ps", "-aq", "--filter", flt); err == nil {
			for _, cid := range strings.Fields(idsOut) {
				if cid != "" {
					_, _ = o.runner.Run(ctx, "", o.cfg.GetDockerBin(), "rm", "-f", cid)
				}
			}
		}
	}
	if err := o.store.DeleteInstance(inst.ID); err != nil {
		return err
	}
	o.cascadeCleanupInstanceRefs(inst)
	if purgeFiles {
		_ = os.RemoveAll(dir)
	}
	_ = o.WriteGlobalCompose()
	if o.onRemove != nil {
		o.onRemove(inst.ID)
	}
	return nil
}

func (o *Orchestrator) ReconcileLiveStatus(ctx context.Context) []model.Instance {
	insts := o.store.ListInstances()
	if len(insts) == 0 {
		return insts
	}
	out, err := o.runner.Run(ctx, "", o.cfg.GetDockerBin(), "ps", "-a", "--format", "{{.Names}}\t{{.State}}\t{{.Label \"umbramux.instance\"}}\t{{.Label \"com.docker.compose.project\"}}")
	if err != nil {
		return insts
	}
	liveByInst := map[string]model.InstanceStatus{}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 2 {
			continue
		}
		name := strings.TrimSpace(parts[0])
		state := strings.ToLower(strings.TrimSpace(parts[1]))
		instID := ""
		projPrefix := o.cfg.ComposeProject + "-"
		if len(parts) >= 3 && strings.TrimSpace(parts[2]) != "" {
			instID = strings.TrimSpace(parts[2])
		} else if len(parts) >= 4 && strings.HasPrefix(strings.TrimSpace(parts[3]), projPrefix) {
			instID = strings.TrimPrefix(strings.TrimSpace(parts[3]), projPrefix)
		} else if strings.HasPrefix(name, "umbramux-") {
			instID = strings.TrimPrefix(name, "umbramux-")
		}
		if instID == "" {
			continue
		}
		switch state {
		case "running":
			liveByInst[instID] = model.StatusRunning
		case "restarting":
			liveByInst[instID] = model.StatusRestarting
		case "exited", "dead":
			if liveByInst[instID] != model.StatusRunning {
				liveByInst[instID] = model.StatusStopped
			}
		case "created":
			if liveByInst[instID] == "" {
				liveByInst[instID] = model.StatusError
			}
		}
	}
	for i := range insts {
		nextStatus := insts[i].Status
		if st, found := liveByInst[insts[i].ID]; found {
			nextStatus = st
		} else if insts[i].Status == model.StatusRunning {

			nextStatus = model.StatusStopped
		}
		if nextStatus != insts[i].Status {
			insts[i].Status = nextStatus
			_ = o.store.UpdateInstanceStatus(insts[i].ID, nextStatus)
		}
	}
	return insts
}

func (o *Orchestrator) cascadeCleanupInstanceRefs(removedInst model.Instance) {
	instID := removedInst.ID

	for _, n := range o.store.ListNodes() {
		if n.InstanceID == instID {
			_ = o.store.DeleteNode(n.ID)
		}
	}

	for _, r := range o.store.ListSNIRoutes() {
		if r.TargetType == "instance" && targetMatchesInstance(r.Target, instID) {
			_ = o.store.DeleteSNIRoute(r.ID)
		}
	}

	affectedUDPPorts := map[int]bool{}
	for _, pm := range removedInst.Ports {
		if pm.HostPort > 0 && (pm.Protocol == "udp" || pm.Protocol == "tcp+udp") {
			affectedUDPPorts[pm.HostPort] = true
		}
	}
	for _, pol := range o.store.ListPortPolicies() {
		changed := false
		if pol.BypassInstance == instID {
			pol.BypassInstance = ""
			changed = true
		}
		if pol.DefaultTarget != "" && targetMatchesInstance(pol.DefaultTarget, instID) {
			pol.DefaultTarget = ""
			if pol.DefaultAction == "default_backend" || pol.DefaultAction == "instance" || (instID == "mid-nginx" && pol.DefaultAction == "mid_nginx") {
				pol.DefaultAction = "drop"
			}
			changed = true
		} else if instID == "mid-nginx" && pol.DefaultAction == "mid_nginx" {
			pol.DefaultAction = "drop"
			pol.DefaultTarget = ""
			changed = true
		}
		if len(pol.Rules) > 0 {
			kept := make([]model.PortRule, 0, len(pol.Rules))
			for _, ru := range pol.Rules {
				isDirectMatch := (ru.TargetType == "instance" || ru.TargetType == "https_proxy" || ru.TargetType == "internal_http") && targetMatchesInstance(ru.Target, instID)
				isMidMatch := instID == "mid-nginx" && strings.EqualFold(ru.TargetType, "mid_nginx")
				if isDirectMatch || isMidMatch {
					changed = true
					if strings.EqualFold(pol.Protocol, "udp") {
						affectedUDPPorts[pol.Port] = true
					}
					continue
				}
				kept = append(kept, ru)
			}
			pol.Rules = kept
		}

		if changed && strings.EqualFold(pol.Protocol, "udp") && pol.Mode == model.PortModeMux && len(pol.Rules) == 0 && (pol.DefaultAction == "" || pol.DefaultAction == "drop") {
			pol.Mode = model.PortModeDirect
		}
		if changed {
			_ = o.store.UpsertPortPolicy(pol)
		}
	}

	for _, h := range o.store.ListPortHopping() {
		if h.InstanceID == instID {
			_ = o.store.DeletePortHopping(h.ID)
			continue
		}
		if h.InstanceID == "" && strings.EqualFold(h.Protocol, "udp") && affectedUDPPorts[h.TargetPort] && !o.hasRemainingUDPServiceOnPort(h.TargetPort) {
			_ = o.store.DeletePortHopping(h.ID)
		}
	}

	for _, ident := range o.store.ListIdentities(instID) {
		_ = o.store.DeleteIdentity(ident.ID)
	}

	removedMidDomains := map[string]bool{}
	for _, mr := range o.store.ListMidNginxRoutes() {
		if (mr.TargetType == "instance" || mr.TargetType == "internal_http") && targetMatchesInstance(mr.Target, instID) {
			removedMidDomains[strings.ToLower(strings.TrimSpace(mr.Domain))] = true
			_ = o.store.DeleteMidNginxRoute(mr.ID)
		}
	}
	if len(removedMidDomains) > 0 {
		for _, mr := range o.store.ListMidNginxRoutes() {
			if mr.Enabled {
				delete(removedMidDomains, strings.ToLower(strings.TrimSpace(mr.Domain)))
			}
		}
		if len(removedMidDomains) > 0 {
			for _, pol := range o.store.ListPortPolicies() {
				if pol.Protocol != "tcp" {
					continue
				}
				kept := make([]model.PortRule, 0, len(pol.Rules))
				changed := false
				for _, ru := range pol.Rules {
					dom := strings.ToLower(strings.TrimSpace(ru.SNI))
					if dom == "" {
						dom = strings.ToLower(strings.TrimSpace(ru.HTTPHost))
					}
					if (strings.EqualFold(ru.TargetType, "mid_nginx") || strings.EqualFold(ru.TargetType, "https_proxy")) && removedMidDomains[dom] {
						changed = true
						continue
					}
					kept = append(kept, ru)
				}
				if changed {
					pol.Rules = kept
					_ = o.store.UpsertPortPolicy(pol)
				}
			}
		}
	}
}

func (o *Orchestrator) hasRemainingUDPServiceOnPort(port int) bool {
	if pol, ok := o.store.GetPortPolicy(port, "udp"); ok && !model.IsDirectPortMode(pol.Mode) {
		for _, r := range pol.Rules {
			if r.Enabled {
				return true
			}
		}
	}
	for _, inst := range o.store.ListInstances() {
		if !inst.Enabled {
			continue
		}
		for _, pm := range inst.Ports {
			if pm.HostPort == port && (pm.Protocol == "udp" || pm.Protocol == "tcp+udp") {
				return true
			}
		}
	}
	return false
}

func targetMatchesInstance(target, instID string) bool {
	t := strings.TrimSpace(target)
	if t == "" {
		return false
	}
	t = strings.TrimPrefix(strings.TrimPrefix(t, "https://"), "http://")
	if slash := strings.IndexByte(t, '/'); slash >= 0 {
		t = t[:slash]
	}
	host := t
	if h, _, hasColon := strings.Cut(t, ":"); hasColon {
		host = h
	}
	return host == instID || host == "umbramux-"+instID
}

func (o *Orchestrator) Validate(ctx context.Context, instanceID string) (model.ValidationResult, error) {
	inst, ok := o.store.GetInstance(instanceID)
	if !ok {
		return model.ValidationResult{}, fmt.Errorf("instance %q not found", instanceID)
	}
	spec := o.ResolveSpec(inst)

	res := model.ValidationResult{
		InstanceID: inst.ID,
		ModuleID:   inst.ModuleID,
		CheckedAt:  time.Now().UTC(),
	}

	if inst.Category == model.CategoryCustom {
		dir := o.InstanceDir(inst.ID)
		args := []string{"compose", "-p", o.projectName(inst.ID), "config", "-q"}
		res.Command = o.cfg.GetDockerBin() + " " + strings.Join(args, " ")
		out, err := o.runner.Run(ctx, dir, o.cfg.GetDockerBin(), args...)
		res.Output = strings.TrimSpace(out)
		res.Valid = err == nil
		if err != nil && res.Output == "" {
			res.Output = err.Error()
		}
		return res, nil
	}

	if spec.ConfigFormat == "json" && spec.ConfigPath != "" {
		localCfg := filepath.Join(o.InstanceDir(inst.ID), filepath.Base(spec.ConfigPath))
		if raw, err := os.ReadFile(localCfg); err == nil {
			var probe any
			if jErr := json.Unmarshal(raw, &probe); jErr != nil {
				res.Valid = false
				res.Command = "json-parse " + filepath.Base(spec.ConfigPath)
				res.Output = "JSON syntax error: " + jErr.Error()
				return res, nil
			}
		}
	}

	if len(spec.ValidateCmd) == 0 {
		res.Valid = true
		res.Command = "static-check"
		res.Output = "No native kernel validator defined; static checks passed."
		return res, nil
	}

	absDir, _ := filepath.Abs(o.InstanceDir(inst.ID))
	imageRef, _, _ := o.ResolveImageRef(inst.ModuleID, inst.Image, inst.PinnedTag)
	args := []string{"run", "--rm"}
	if spec.ConfigPath != "" {
		cfgHost := filepath.Join(absDir, filepath.Base(spec.ConfigPath))
		args = append(args, "-v", fmt.Sprintf("%s:%s:ro", cfgHost, spec.ConfigPath))
	}

	if spec.Category == model.CategoryProxy || spec.Category == model.CategoryIngress ||
		spec.Category == model.CategoryLegacy || spec.Category == model.CategoryWeb2 {
		if absCerts, err := filepath.Abs(o.cfg.CertsDir()); err == nil {
			args = append(args, "-v", fmt.Sprintf("%s:/etc/umbramux/certs:ro", absCerts))
		}
		if absWeb, err := filepath.Abs(o.cfg.WebrootDir()); err == nil {
			args = append(args, "-v", fmt.Sprintf("%s:/srv/webroot:ro", absWeb))
		}
		if absSock, err := filepath.Abs(o.cfg.SocketsDir()); err == nil {
			args = append(args, "-v", fmt.Sprintf("%s:/run/umbramux", absSock))
		}
	}
	for _, vm := range inst.Volumes {
		suffix := ""
		if vm.ReadOnly {
			suffix = ":ro"
		}
		args = append(args, "-v", fmt.Sprintf("%s:%s%s", vm.Source, vm.Target, suffix))
	}
	args = append(args, "--entrypoint", spec.ValidateCmd[0], imageRef)
	args = append(args, spec.ValidateCmd[1:]...)

	res.Command = o.cfg.GetDockerBin() + " " + strings.Join(args, " ")
	out, err := o.runner.Run(ctx, absDir, o.cfg.GetDockerBin(), args...)
	res.Output = strings.TrimSpace(out)
	res.Valid = err == nil
	if err != nil && res.Output == "" {
		res.Output = err.Error()
	}
	return res, nil
}

func (o *Orchestrator) RestartAll(ctx context.Context) map[string]string {
	results := make(map[string]string)
	for _, inst := range o.store.ListInstances() {
		if !inst.Enabled {
			continue
		}
		if _, err := o.Restart(ctx, inst.ID); err != nil {
			results[inst.ID] = "error: " + err.Error()
		} else {
			results[inst.ID] = "restarted"
		}
	}
	return results
}

func (o *Orchestrator) CheckDocker(ctx context.Context) bool {
	_, err := o.runner.Run(ctx, "", o.cfg.GetDockerBin(), "info", "--format", "{{.ServerVersion}}")
	return err == nil
}

func (o *Orchestrator) ListContainers(ctx context.Context, all bool) ([]model.ContainerMetrics, error) {
	format := "{{.ID}}\t{{.Names}}\t{{.Image}}\t{{.State}}\t{{.Status}}\t{{.Ports}}\t{{.Networks}}\t{{.Label \"umbramux.managed\"}}\t{{.Label \"umbramux.instance\"}}"
	args := []string{"ps", "--format", format}
	if all {
		args = []string{"ps", "-a", "--format", format}
	}
	out, err := o.runner.Run(ctx, "", o.cfg.GetDockerBin(), args...)
	if err != nil {
		return nil, err
	}
	managedIDs := map[string]bool{}
	for _, inst := range o.store.ListInstances() {
		managedIDs[inst.ID] = true
	}
	var list []model.ContainerMetrics
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 5 {
			continue
		}
		cm := model.ContainerMetrics{
			ID:         parts[0],
			Name:       parts[1],
			Image:      parts[2],
			State:      parts[3],
			StatusText: parts[4],
		}
		if len(parts) >= 7 {
			cm.Ports = parts[5]
			cm.Networks = parts[6]
		}
		if len(parts) >= 9 && parts[7] == "true" {
			cm.Managed = true
			cm.InstanceID = parts[8]
		} else if strings.HasPrefix(cm.Name, "umbramux-") {
			cand := strings.TrimPrefix(cm.Name, "umbramux-")
			if managedIDs[cand] {
				cm.Managed = true
				cm.InstanceID = cand
			}
		}
		list = append(list, cm)
	}
	if len(list) > 0 {
		statsByName := o.fetchContainerStats(ctx)
		for i := range list {
			if st, ok := statsByName[list[i].Name]; ok {
				list[i].CPUPercent = st.CPUPercent
				list[i].MemUsage = st.MemUsage
				list[i].NetIO = st.NetIO
			}
		}
	}
	return list, nil
}

func (o *Orchestrator) fetchContainerStats(ctx context.Context) map[string]model.ContainerMetrics {
	out, err := o.runner.Run(ctx, "", o.cfg.GetDockerBin(), "stats", "--no-stream", "--format", "{{.Name}}\t{{.CPUPerc}}\t{{.MemUsage}}\t{{.NetIO}}")
	if err != nil {
		return nil
	}
	m := make(map[string]model.ContainerMetrics)
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		parts := strings.Split(strings.TrimSpace(line), "\t")
		if len(parts) < 4 {
			continue
		}
		m[parts[0]] = model.ContainerMetrics{
			Name:       parts[0],
			CPUPercent: parts[1],
			MemUsage:   parts[2],
			NetIO:      parts[3],
		}
	}
	return m
}

func (o *Orchestrator) ListImages(ctx context.Context) ([]model.DockerImageInfo, error) {
	out, err := o.runner.Run(ctx, "", o.cfg.GetDockerBin(), "images", "--format", "{{.ID}}\t{{.Repository}}\t{{.Tag}}\t{{.Size}}\t{{.CreatedSince}}")
	if err != nil {
		return nil, err
	}
	var list []model.DockerImageInfo
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 5 {
			continue
		}
		list = append(list, model.DockerImageInfo{
			ID:         parts[0],
			Repository: parts[1],
			Tag:        parts[2],
			Size:       parts[3],
			Created:    parts[4],
		})
	}
	return list, nil
}

func (o *Orchestrator) Logs(ctx context.Context, container string, tail int, filter string) (string, error) {
	container = strings.TrimSpace(container)
	if !isSafeDockerArg(container) {
		return "", fmt.Errorf("invalid container name %q", container)
	}
	if tail <= 0 {
		tail = 100
	}
	var (
		out string
		err error
	)
	if inst, ok := o.store.GetInstance(container); ok && inst.SourceType == model.SourceTypeCustomCompose {
		out, err = o.runner.Run(ctx, o.InstanceDir(inst.ID), o.cfg.GetDockerBin(), "compose", "-p", o.projectName(inst.ID), "logs", "--tail", fmt.Sprintf("%d", tail), "--timestamps")
	} else {
		if !strings.HasPrefix(container, "umbramux-") {
			if ok {
				container = "umbramux-" + container
			}
		}
		out, err = o.runner.Run(ctx, "", o.cfg.GetDockerBin(), "logs", "--tail", fmt.Sprintf("%d", tail), "--timestamps", container)
	}
	if err != nil {
		return out, err
	}
	if filter == "" {
		return out, nil
	}
	needle := strings.ToLower(filter)
	var kept []string
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(strings.ToLower(line), needle) {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n"), nil
}

func (o *Orchestrator) StreamLogs(ctx context.Context, container string, tail int, w io.Writer) error {
	container = strings.TrimSpace(container)
	if !isSafeDockerArg(container) {
		return fmt.Errorf("invalid container name %q", container)
	}
	if tail <= 0 {
		tail = 50
	}
	if inst, ok := o.store.GetInstance(container); ok && inst.SourceType == model.SourceTypeCustomCompose {
		return o.runner.Stream(ctx, o.InstanceDir(inst.ID), w, w, o.cfg.GetDockerBin(), "compose", "-p", o.projectName(inst.ID), "logs", "-f", "--tail", fmt.Sprintf("%d", tail), "--timestamps")
	}
	if !strings.HasPrefix(container, "umbramux-") {
		if _, ok := o.store.GetInstance(container); ok {
			container = "umbramux-" + container
		}
	}
	return o.runner.Stream(ctx, "", w, w, o.cfg.GetDockerBin(), "logs", "-f", "--tail", fmt.Sprintf("%d", tail), "--timestamps", container)
}

func (o *Orchestrator) ListSockets() []string {
	entries, err := os.ReadDir(o.cfg.SocketsDir())
	if err != nil {
		return nil
	}
	var socks []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".sock") {
			socks = append(socks, filepath.Join(o.cfg.SocketsDir(), e.Name()))
		}
	}
	return socks
}

func (o *Orchestrator) CollectInstanceFiles(instanceID string) map[string]string {
	root := o.InstanceDir(instanceID)
	files := make(map[string]string)
	_ = filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil || info == nil || info.IsDir() || info.Size() > 512*1024 {
			return nil
		}
		rel, rErr := filepath.Rel(root, p)
		if rErr != nil {
			return nil
		}
		raw, readErr := os.ReadFile(p)
		if readErr == nil {
			files[filepath.ToSlash(rel)] = string(raw)
		}
		return nil
	})
	return files
}

func (o *Orchestrator) projectName(instanceID string) string {
	return o.cfg.ComposeProject + "-" + instanceID
}

func sanitizeName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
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
