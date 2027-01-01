package docker

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/model"
)

const SandboxModuleID = "linux-sandbox"

type SandboxQuickCmd struct {
	Label       string `json:"label"`
	Command     string `json:"command"`
	Description string `json:"description,omitempty"`
}

type SandboxPackagePreset struct {
	ID             string   `json:"id"`
	Label          string   `json:"label"`
	Description    string   `json:"description,omitempty"`
	Edition        string   `json:"edition,omitempty"`
	Packages       []string `json:"packages"`
	DefaultChecked bool     `json:"default_checked,omitempty"`
}

type SandboxDistroSpec struct {
	ID             string                 `json:"id"`
	Name           string                 `json:"name"`
	Image          string                 `json:"image"`
	Tag            string                 `json:"tag"`
	PkgManager     string                 `json:"pkg_manager"`
	DefaultShell   string                 `json:"default_shell"`
	ApproxSizeMB   int                    `json:"approx_size_mb"`
	Recommended    bool                   `json:"recommended,omitempty"`
	Summary        string                 `json:"summary"`
	QuickCommands  []SandboxQuickCmd      `json:"quick_commands"`
	PackagePresets []SandboxPackagePreset `json:"package_presets"`
}

type SandboxRequest struct {
	Name            string              `json:"name"`
	Distro          string              `json:"distro"`
	Tag             string              `json:"tag,omitempty"`
	Description     string              `json:"description,omitempty"`
	InternalPort    int                 `json:"internal_port,omitempty"`
	PublishPorts    []model.PortMapping `json:"publish_ports,omitempty"`
	InitPackages    []string            `json:"init_packages,omitempty"`
	BootstrapScript string              `json:"bootstrap_script,omitempty"`
	Env             map[string]string   `json:"env,omitempty"`
	ServerID        string              `json:"server_id,omitempty"`
	AutoStart       bool                `json:"auto_start,omitempty"`
}

type ContainerShellInfo struct {
	Container      string            `json:"container"`
	InstanceID     string            `json:"instance_id,omitempty"`
	Distro         string            `json:"distro,omitempty"`
	OSName         string            `json:"os_name,omitempty"`
	Image          string            `json:"image,omitempty"`
	IsSandbox      bool              `json:"is_sandbox"`
	DefaultWorkDir string            `json:"default_workdir,omitempty"`
	DefaultShell   string            `json:"default_shell"`
	PTYAvailable   bool              `json:"pty_available"`
	CLICommand     string            `json:"cli_command"`
	DockerCommand  string            `json:"docker_command"`
	ZeroSSHNote    string            `json:"zero_ssh_note"`
	QuickCommands  []SandboxQuickCmd `json:"quick_commands"`
}

func sandboxPackagePresets(pkgMgr string) []SandboxPackagePreset {
	if pkgMgr == "apk" {
		return []SandboxPackagePreset{
			{
				ID:             "core-cli",
				Label:          "Core CLI & HTTPS",
				Description:    "curl, ca-certificates, wget, tar, gzip, unzip, bash",
				Edition:        config.EditionStandard,
				Packages:       []string{"curl", "ca-certificates", "wget", "tar", "gzip", "unzip", "bash"},
				DefaultChecked: true,
			},
			{
				ID:             "admin-tools",
				Label:          "Admin & Network Utils",
				Description:    "sudo, nano, procps, iproute2",
				Edition:        config.EditionStandard,
				Packages:       []string{"sudo", "nano", "procps", "iproute2"},
				DefaultChecked: true,
			},
			{
				ID:          "git-diag",
				Label:       "Git & Diagnostics",
				Description: "git, jq, bind-tools, net-tools, openssh-client",
				Edition:     config.EditionStandard,
				Packages:    []string{"git", "jq", "bind-tools", "net-tools", "openssh-client"},
			},
			{
				ID:          "python3",
				Label:       "Python 3",
				Description: "python3, py3-pip",
				Edition:     config.EditionStandard,
				Packages:    []string{"python3", "py3-pip"},
			},
			{
				ID:          "nodejs",
				Label:       "Node.js & npm",
				Description: "nodejs, npm",
				Edition:     config.EditionStandard,
				Packages:    []string{"nodejs", "npm"},
			},
			{
				ID:          "build-essential",
				Label:       "C/C++ Build Toolchain",
				Description: "build-base, cmake, pkgconfig, autoconf",
				Edition:     config.EditionFull,
				Packages:    []string{"build-base", "cmake", "pkgconfig", "autoconf"},
			},
			{
				ID:          "db-clients",
				Label:       "Database CLI Clients",
				Description: "sqlite, postgresql-client, mariadb-client, redis",
				Edition:     config.EditionFull,
				Packages:    []string{"sqlite", "postgresql-client", "mariadb-client", "redis"},
			},
		}
	}
	return []SandboxPackagePreset{
		{
			ID:             "core-cli",
			Label:          "Core CLI & HTTPS",
			Description:    "curl, ca-certificates, wget, tar, gzip, unzip",
			Edition:        config.EditionStandard,
			Packages:       []string{"curl", "ca-certificates", "wget", "tar", "gzip", "unzip"},
			DefaultChecked: true,
		},
		{
			ID:             "admin-tools",
			Label:          "Admin & Network Utils",
			Description:    "sudo, nano, procps, iproute2",
			Edition:        config.EditionStandard,
			Packages:       []string{"sudo", "nano", "procps", "iproute2"},
			DefaultChecked: true,
		},
		{
			ID:          "git-diag",
			Label:       "Git & Diagnostics",
			Description: "git, jq, dnsutils, net-tools, openssh-client",
			Edition:     config.EditionStandard,
			Packages:    []string{"git", "jq", "dnsutils", "net-tools", "openssh-client"},
		},
		{
			ID:          "python3",
			Label:       "Python 3",
			Description: "python3, python3-pip, python3-venv",
			Edition:     config.EditionStandard,
			Packages:    []string{"python3", "python3-pip", "python3-venv"},
		},
		{
			ID:          "nodejs",
			Label:       "Node.js & npm",
			Description: "nodejs, npm",
			Edition:     config.EditionStandard,
			Packages:    []string{"nodejs", "npm"},
		},
		{
			ID:          "build-essential",
			Label:       "C/C++ Build Toolchain",
			Description: "build-essential, cmake, pkg-config, autoconf",
			Edition:     config.EditionFull,
			Packages:    []string{"build-essential", "cmake", "pkg-config", "autoconf"},
		},
		{
			ID:          "db-clients",
			Label:       "Database CLI Clients",
			Description: "sqlite3, postgresql-client, mariadb-client, redis-tools",
			Edition:     config.EditionFull,
			Packages:    []string{"sqlite3", "postgresql-client", "mariadb-client", "redis-tools"},
		},
	}
}

func (o *Orchestrator) SandboxCatalog() []SandboxDistroSpec {
	return []SandboxDistroSpec{
		{
			ID:             "debian",
			Name:           "Debian 12 (Bookworm Slim)",
			Image:          "debian",
			Tag:            "bookworm-slim",
			PkgManager:     "apt",
			DefaultShell:   "bash",
			ApproxSizeMB:   75,
			Recommended:    true,
			Summary:        "Minimal and stable base compatible with most Linux scripts and apt packages (recommended default).",
			QuickCommands:  sandboxQuickCommands("apt"),
			PackagePresets: sandboxPackagePresets("apt"),
		},
		{
			ID:             "ubuntu",
			Name:           "Ubuntu 24.04 LTS (Noble)",
			Image:          "ubuntu",
			Tag:            "24.04",
			PkgManager:     "apt",
			DefaultShell:   "bash",
			ApproxSizeMB:   78,
			Summary:        "Standard Ubuntu LTS sandbox compatible with one-click installer scripts, bots, and custom services.",
			QuickCommands:  sandboxQuickCommands("apt"),
			PackagePresets: sandboxPackagePresets("apt"),
		},
		{
			ID:             "alpine",
			Name:           "Alpine Linux 3.21",
			Image:          "alpine",
			Tag:            "3.21",
			PkgManager:     "apk",
			DefaultShell:   "sh",
			ApproxSizeMB:   8,
			Summary:        "Ultra-lightweight (~8MB) musl environment ideal for static binaries, shell utilities, and low-RAM workloads.",
			QuickCommands:  sandboxQuickCommands("apk"),
			PackagePresets: sandboxPackagePresets("apk"),
		},
	}
}

func (o *Orchestrator) LookupSandboxDistro(id string) (SandboxDistroSpec, bool) {
	want := strings.ToLower(strings.TrimSpace(id))
	if want == "" {
		want = "debian"
	}
	for _, s := range o.SandboxCatalog() {
		if s.ID == want {
			return s, true
		}
	}
	return SandboxDistroSpec{}, false
}

func sandboxQuickCommands(pkgMgr string) []SandboxQuickCmd {
	cmds := []SandboxQuickCmd{
		{Label: "System Info", Command: "uname -a && cat /etc/os-release 2>/dev/null | head -n 6", Description: "Inspect kernel version and OS release metadata"},
		{Label: "Workspace Files", Command: "ls -la /workspace", Description: "List files in persistent /workspace volume"},
		{Label: "Listening Ports", Command: "ss -tulpn 2>/dev/null || netstat -tulpn 2>/dev/null || echo 'ss/netstat not installed'", Description: "Inspect active listening ports inside the container"},
		{Label: "Processes", Command: "ps aux 2>/dev/null || ps", Description: "Inspect running processes inside the container"},
		{Label: "Disk Usage", Command: "df -h / /workspace", Description: "Check container and persistent workspace disk capacity"},
	}
	if pkgMgr == "apk" {
		cmds = append(cmds,
			SandboxQuickCmd{Label: "apk update", Command: "apk update", Description: "Refresh Alpine package index"},
			SandboxQuickCmd{Label: "Install curl/bash", Command: "apk add --no-cache curl ca-certificates bash", Description: "Install curl, CA certificates, and Bash"},
		)
	} else {
		cmds = append(cmds,
			SandboxQuickCmd{Label: "apt update", Command: "apt-get update", Description: "Refresh Debian/Ubuntu apt package index"},
			SandboxQuickCmd{Label: "Install curl/ca", Command: "apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends curl ca-certificates", Description: "Install curl and HTTPS root certificates for installer scripts"},
		)
	}
	return cmds
}

func isSafePkgName(pkg string) bool {
	if pkg == "" || len(pkg) > 64 || strings.HasPrefix(pkg, "-") {
		return false
	}
	for _, r := range pkg {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '+' || r == '_' || r == '-') {
			return false
		}
	}
	return true
}

func (o *Orchestrator) CreateLinuxSandbox(req SandboxRequest) (model.Instance, error) {
	spec, ok := o.LookupSandboxDistro(req.Distro)
	if !ok {
		return model.Instance{}, fmt.Errorf("unsupported sandbox distro %q (use debian, ubuntu, or alpine)", req.Distro)
	}
	tag := strings.TrimSpace(req.Tag)
	if tag == "" {
		tag = spec.Tag
	}
	if !isSafeDockerArg(tag) {
		return model.Instance{}, fmt.Errorf("invalid sandbox image tag %q", tag)
	}
	name := sanitizeName(req.Name)
	if name == "" {
		name = "sandbox-" + spec.ID + "-" + config.RandomHex(2)
	}
	if _, exists := o.store.GetInstance(name); exists {
		return model.Instance{}, fmt.Errorf("instance %q already exists", name)
	}

	internalPort := req.InternalPort
	if internalPort <= 0 && len(req.PublishPorts) > 0 {
		internalPort = req.PublishPorts[0].ContainerPort
	}
	if internalPort <= 0 {
		internalPort = 8080
	}
	if internalPort < 1 || internalPort > 65535 {
		return model.Instance{}, fmt.Errorf("invalid internal_port %d (must be 1-65535)", internalPort)
	}
	ports := make([]model.PortMapping, 0, len(req.PublishPorts))
	for _, pm := range req.PublishPorts {
		if pm.HostPort < 1 || pm.HostPort > 65535 || pm.ContainerPort < 1 || pm.ContainerPort > 65535 {
			return model.Instance{}, fmt.Errorf("invalid publish port mapping %d:%d (ports must be 1-65535)", pm.HostPort, pm.ContainerPort)
		}
		ports = append(ports, pm)
	}

	cleanPkgs := make([]string, 0, len(req.InitPackages))
	if len(req.InitPackages) > 64 {
		return model.Instance{}, fmt.Errorf("too many init_packages (max 64)")
	}
	for _, rawPkg := range req.InitPackages {
		p := strings.TrimSpace(rawPkg)
		if p == "" {
			continue
		}
		if !isSafePkgName(p) {
			return model.Instance{}, fmt.Errorf("invalid package name %q (allowed: letters, digits, . + _ -)", p)
		}
		cleanPkgs = append(cleanPkgs, p)
	}

	serverID := strings.TrimSpace(req.ServerID)
	if serverID == "" {
		serverID = "local"
	}
	env := make(map[string]string, len(req.Env)+2)
	for k, v := range req.Env {
		env[k] = v
	}
	if _, hasTZ := env["TZ"]; !hasTZ {
		env["TZ"] = "Asia/Taipei"
	}
	if spec.PkgManager == "apt" {
		if _, hasDF := env["DEBIAN_FRONTEND"]; !hasDF {
			env["DEBIAN_FRONTEND"] = "noninteractive"
		}
	}

	desc := strings.TrimSpace(req.Description)
	if desc == "" {
		desc = fmt.Sprintf("Blank Linux Sandbox (%s · zero-sshd · persistent /workspace & /root)", spec.Name)
	}

	if err := o.ensureWorkspaceDirs(); err != nil {
		return model.Instance{}, err
	}
	instDir := o.InstanceDir(name)
	dataDir := filepath.Join(instDir, "data")
	rootDir := filepath.Join(instDir, "root")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return model.Instance{}, fmt.Errorf("create sandbox workspace dir: %w", err)
	}
	if err := os.MkdirAll(rootDir, 0o755); err != nil {
		return model.Instance{}, fmt.Errorf("create sandbox root dir: %w", err)
	}

	entrypointSh := "#!/bin/sh\n" +
		"# Auto-generated by Umbramux Blank Linux Sandbox (zero-sshd keep-alive)\n" +
		"set -u\n" +
		"if [ -f /workspace/init.sh ]; then\n" +
		"  if command -v bash >/dev/null 2>&1; then\n" +
		"    bash /workspace/init.sh || true\n" +
		"  else\n" +
		"    sh /workspace/init.sh || true\n" +
		"  fi\n" +
		"fi\n" +
		"trap 'exit 0' TERM INT\n" +
		"while true; do\n" +
		"  sleep 3600 &\n" +
		"  wait $!\n" +
		"done\n"
	if err := os.WriteFile(filepath.Join(dataDir, "entrypoint.sh"), []byte(entrypointSh), 0o755); err != nil {
		return model.Instance{}, fmt.Errorf("write sandbox entrypoint.sh: %w", err)
	}

	var initBuf strings.Builder
	initBuf.WriteString("#!/bin/sh\n")
	initBuf.WriteString("# One-time bootstrap script executed on first container start.\n")
	initBuf.WriteString("# Delete /workspace/.umbramux_bootstrapped if you want it to re-run.\n")
	initBuf.WriteString("set -e\n")
	initBuf.WriteString("if [ -f /workspace/.umbramux_bootstrapped ]; then\n  exit 0\nfi\n")
	if len(cleanPkgs) > 0 {
		if spec.PkgManager == "apk" {
			initBuf.WriteString("apk add --no-cache " + strings.Join(cleanPkgs, " ") + "\n")
		} else {
			initBuf.WriteString("apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends " + strings.Join(cleanPkgs, " ") + "\n")
		}
	}
	if bs := strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(req.BootstrapScript, "\r\n", "\n"), "\r", "\n")); bs != "" {
		initBuf.WriteString("\n# User-supplied bootstrap commands:\n")
		initBuf.WriteString(bs + "\n")
	}
	initBuf.WriteString("touch /workspace/.umbramux_bootstrapped\n")
	if err := os.WriteFile(filepath.Join(dataDir, "init.sh"), []byte(initBuf.String()), 0o755); err != nil {
		return model.Instance{}, fmt.Errorf("write sandbox init.sh: %w", err)
	}

	readmeTxt := fmt.Sprintf(
		"Umbramux Blank Linux Sandbox: %s (%s:%s)\n"+
			"============================================================\n"+
			"Zero-sshd Interactive Shell (from VPS SSH):\n"+
			"  umbramux app shell %s\n"+
			"  docker exec -it umbramux-%s sh -c 'if command -v bash >/dev/null 2>&1; then exec bash -l; else exec sh; fi'\n\n"+
			"Persistent Directories:\n"+
			"  /workspace  -> %s\n"+
			"  /root       -> %s\n\n"+
			"Internal Network Target (umbramux-net, zero public ports by default):\n"+
			"  umbramux-%s:%d  (Expose over 443 HTTPS via Tab 04 Port & TLS Manager)\n",
		name, spec.Image, tag, name, name,
		filepath.ToSlash(dataDir), filepath.ToSlash(rootDir),
		name, internalPort,
	)
	_ = os.WriteFile(filepath.Join(dataDir, "README.txt"), []byte(readmeTxt), 0o644)

	now := time.Now().UTC()
	loopbackPort := o.store.AllocateLoopbackPort()
	inst := model.Instance{
		ID:             name,
		Name:           name,
		ModuleID:       SandboxModuleID,
		Category:       model.CategoryCustom,
		SourceType:     model.SourceTypeCustomImage,
		UISchema:       model.UISchemaDockerRaw,
		BlueprintID:    "sandbox:" + spec.ID,
		Description:    desc,
		Image:          spec.Image,
		PinnedTag:      tag,
		LatestTag:      tag,
		Enabled:        true,
		Status:         model.StatusStopped,
		ManagementMode: model.ModeManaged,
		SchemaVersion:  "docker-raw",
		Command:        []string{"sh", "-c", "if [ -f /workspace/entrypoint.sh ]; then exec sh /workspace/entrypoint.sh; fi; exec tail -f /dev/null"},
		WorkingDir:     "/workspace",
		InternalPort:   internalPort,
		LoopbackPort:   loopbackPort,
		Ports:          ports,
		Env:            env,
		Volumes: []model.VolumeMount{
			{Source: absSlashPath(dataDir), Target: "/workspace"},
			{Source: absSlashPath(rootDir), Target: "/root"},
		},
		RestartPolicy: "unless-stopped",
		ServerID:      serverID,
		CreatedAt:     now,
		UpdatedAt:     now,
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
		Note:       "initial blank linux sandbox (" + spec.ID + ")",
		CreatedAt:  time.Now().UTC(),
		Files:      o.CollectInstanceFiles(inst.ID),
	})
	return inst, nil
}

func isSafeContainerName(s string) bool {
	if s == "" || len(s) > 128 {
		return false
	}
	for i, r := range s {
		isAlnum := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
		if i == 0 && !isAlnum {
			return false
		}
		if !(isAlnum || r == '_' || r == '.' || r == '-') {
			return false
		}
	}
	return true
}

func (o *Orchestrator) ResolveContainerTarget(nameOrID string) (containerName, instanceID string, err error) {
	target := strings.TrimSpace(nameOrID)
	if !isSafeContainerName(target) {
		return "", "", fmt.Errorf("invalid container or instance identifier %q", nameOrID)
	}
	if inst, ok := o.store.GetInstance(target); ok {
		if inst.SourceType == model.SourceTypeCustomCompose {
			return o.resolveCustomComposeContainerName(inst.ID), inst.ID, nil
		}
		return "umbramux-" + inst.ID, inst.ID, nil
	}
	if strings.HasPrefix(target, "umbramux-") {
		trimmed := strings.TrimPrefix(target, "umbramux-")
		if inst, ok := o.store.GetInstance(trimmed); ok {
			if inst.SourceType == model.SourceTypeCustomCompose {
				return o.resolveCustomComposeContainerName(inst.ID), inst.ID, nil
			}
			return target, trimmed, nil
		}
	}
	return target, "", nil
}

func (o *Orchestrator) resolveCustomComposeContainerName(instID string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	proj := o.projectName(instID)
	out, err := o.runner.Run(ctx, "", o.cfg.GetDockerBin(), "ps", "--filter", "label=com.docker.compose.project="+proj, "--format", "{{.Names}}")
	if err != nil {
		return instID
	}
	var names []string
	for _, ln := range strings.Split(strings.TrimSpace(out), "\n") {
		if n := strings.TrimSpace(ln); n != "" {
			names = append(names, n)
		}
	}
	if len(names) == 0 {
		return instID
	}
	if len(names) == 1 {
		return names[0]
	}
	if raw, rErr := os.ReadFile(filepath.Join(o.InstanceDir(instID), "docker-compose.yml")); rErr == nil {
		if primarySvc := detectPrimaryComposeService(string(raw)); primarySvc != "" {
			for _, n := range names {
				if strings.Contains(n, "-"+primarySvc+"-") || strings.HasSuffix(n, "-"+primarySvc) || n == primarySvc {
					return n
				}
			}
		}
	}
	return names[0]
}

func BuildInteractiveShellArgs(containerName, preferredShell string) []string {
	sh := strings.TrimSpace(preferredShell)
	if sh != "" && isSafeDockerArg(sh) {
		return []string{"exec", "-it", containerName, sh}
	}
	return []string{"exec", "-it", containerName, "sh", "-c", "if command -v bash >/dev/null 2>&1; then exec bash -l; else exec sh; fi"}
}

func (o *Orchestrator) ContainerShellInfo(nameOrID string) (ContainerShellInfo, error) {
	cname, instID, err := o.ResolveContainerTarget(nameOrID)
	if err != nil {
		return ContainerShellInfo{}, err
	}
	cliTarget := cname
	if instID != "" {
		cliTarget = instID
	}
	info := ContainerShellInfo{
		Container:     cname,
		InstanceID:    instID,
		DefaultShell:  "bash",
		PTYAvailable:  platformSupportsPTY(),
		CLICommand:    "umbramux app shell " + cliTarget,
		DockerCommand: fmt.Sprintf("docker exec -it %s sh -c 'if command -v bash >/dev/null 2>&1; then exec bash -l; else exec sh; fi'", cname),
		ZeroSSHNote:   "Zero-sshd: attaches directly via host Docker exec without exposing an SSH port or key attack surface inside the container.",
		QuickCommands: sandboxQuickCommands("apt"),
	}
	if instID != "" {
		if inst, ok := o.store.GetInstance(instID); ok {
			if inst.Image != "" {
				info.Image = inst.Image
				if inst.PinnedTag != "" {
					info.Image = inst.Image + ":" + inst.PinnedTag
				}
			}
			if strings.HasPrefix(inst.BlueprintID, "sandbox:") {
				distro := strings.TrimPrefix(inst.BlueprintID, "sandbox:")
				info.IsSandbox = true
				info.Distro = distro
				info.DefaultWorkDir = "/workspace"
				if spec, found := o.LookupSandboxDistro(distro); found {
					info.OSName = spec.Name
					info.DefaultShell = spec.DefaultShell
					info.QuickCommands = spec.QuickCommands
				}
			} else if strings.TrimSpace(inst.WorkingDir) != "" {
				info.DefaultWorkDir = strings.TrimSpace(inst.WorkingDir)
			}
			if strings.Contains(strings.ToLower(inst.Image+":"+inst.PinnedTag), "alpine") {
				info.DefaultShell = "sh"
				info.QuickCommands = sandboxQuickCommands("apk")
			}
		}
	}
	return info, nil
}

func (o *Orchestrator) ExecWithOptions(ctx context.Context, container, workdir string, cmd []string) (string, error) {
	cname, _, err := o.ResolveContainerTarget(container)
	if err != nil || len(cmd) == 0 {
		return "", fmt.Errorf("valid container name and command are required")
	}
	args := []string{"exec"}
	wd := strings.TrimSpace(workdir)
	if wd != "" {
		if !isSafeDockerArg(wd) {
			return "", fmt.Errorf("invalid workdir %q", workdir)
		}
		args = append(args, "-w", wd)
	}
	args = append(args, cname)
	args = append(args, cmd...)
	return o.runner.Run(ctx, "", o.cfg.GetDockerBin(), args...)
}
