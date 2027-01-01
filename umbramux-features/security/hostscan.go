package security

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/umbramux/umbramux/i18n"
	"github.com/umbramux/umbramux/umbramux-core/backup"
	"github.com/umbramux/umbramux/umbramux-core/config"
	"github.com/umbramux/umbramux/umbramux-core/model"
	"github.com/umbramux/umbramux/umbramux-core/netutil"
	"github.com/umbramux/umbramux/umbramux-core/store"
)

type ExistingCoreFinding struct {
	Path        string `json:"path"`
	Kind        string `json:"kind"`
	Description string `json:"description"`
}

type HostAuditReport struct {
	OS           string                `json:"os"`
	Arch         string                `json:"arch"`
	BBREnabled   bool                  `json:"bbr_enabled"`
	TCPCongest   string                `json:"tcp_congestion"`
	Findings     []ExistingCoreFinding `json:"findings"`
	HasConflicts bool                  `json:"has_conflicts"`
}

func ScanHostEnvironment() HostAuditReport {
	cc := readTCPCongestion()
	rep := HostAuditReport{
		OS:         runtime.GOOS,
		Arch:       runtime.GOARCH,
		TCPCongest: cc,
		BBREnabled: strings.EqualFold(cc, "bbr"),
	}
	if runtime.GOOS != "linux" {
		return rep
	}

	checks := []ExistingCoreFinding{
		{Path: "/usr/local/bin/xray", Kind: "xray", Description: "Host standalone Xray-core binary"},
		{Path: "/usr/local/etc/xray/config.json", Kind: "xray", Description: "Host standalone Xray config"},
		{Path: "/usr/local/x-ui", Kind: "x-ui", Description: "Existing x-ui / 3x-ui panel directory"},
		{Path: "/etc/x-ui/x-ui.db", Kind: "x-ui", Description: "Existing 3x-ui SQLite database (importable)"},
		{Path: "/usr/local/bin/sing-box", Kind: "sing-box", Description: "Host standalone Sing-box binary"},
		{Path: "/etc/sing-box/config.json", Kind: "sing-box", Description: "Host standalone Sing-box config"},
		{Path: "/usr/bin/v2ray", Kind: "v2ray", Description: "Existing V2Ray binary"},
		{Path: "/etc/nginx/nginx.conf", Kind: "nginx", Description: "Host native Nginx (may bind ports 80/443)"},
		{Path: "/etc/caddy/Caddyfile", Kind: "caddy", Description: "Host native Caddy (may bind ports 80/443)"},
	}
	for _, chk := range checks {
		if _, err := os.Stat(chk.Path); err == nil {
			rep.Findings = append(rep.Findings, chk)
		}
	}
	rep.HasConflicts = len(rep.Findings) > 0
	return rep
}

func IsBBREnabled() bool {
	return strings.EqualFold(readTCPCongestion(), "bbr")
}

func readTCPCongestion() string {
	if runtime.GOOS != "linux" {
		return "n/a"
	}
	raw, err := os.ReadFile("/proc/sys/net/ipv4/tcp_congestion_control")
	if err != nil {
		return "unknown"
	}
	return strings.TrimSpace(string(raw))
}

type BBRStatus struct {
	OS                   string   `json:"os"`
	Kernel               string   `json:"kernel"`
	CurrentCongestion    string   `json:"current_congestion"`
	DefaultQdisc         string   `json:"default_qdisc"`
	AvailableCongestions []string `json:"available_congestions,omitempty"`
	BBREnabled           bool     `json:"bbr_enabled"`
	BBRAvailable         bool     `json:"bbr_available"`
	SysctlConfigPath     string   `json:"sysctl_config_path"`
}

type BBRApplyResult struct {
	Success    bool      `json:"success"`
	Changed    bool      `json:"changed"`
	Before     BBRStatus `json:"before"`
	After      BBRStatus `json:"after"`
	ConfigPath string    `json:"config_path"`
	Output     string    `json:"output,omitempty"`
}

const bbrSysctlPath = "/etc/sysctl.d/99-umbramux-bbr.conf"

func GetBBRStatus() BBRStatus {
	st := BBRStatus{
		OS:                runtime.GOOS,
		Kernel:            "n/a",
		CurrentCongestion: readTCPCongestion(),
		DefaultQdisc:      "n/a",
		SysctlConfigPath:  bbrSysctlPath,
	}
	st.BBREnabled = strings.EqualFold(st.CurrentCongestion, "bbr")
	if runtime.GOOS != "linux" {
		return st
	}
	if raw, err := os.ReadFile("/proc/sys/kernel/osrelease"); err == nil {
		st.Kernel = strings.TrimSpace(string(raw))
	}
	if raw, err := os.ReadFile("/proc/sys/net/core/default_qdisc"); err == nil {
		st.DefaultQdisc = strings.TrimSpace(string(raw))
	}
	if raw, err := os.ReadFile("/proc/sys/net/ipv4/tcp_available_congestion_control"); err == nil {
		for _, tok := range strings.Fields(string(raw)) {
			st.AvailableCongestions = append(st.AvailableCongestions, tok)
			if strings.EqualFold(tok, "bbr") {
				st.BBRAvailable = true
			}
		}
	}
	if st.BBREnabled {
		st.BBRAvailable = true
	}
	return st
}

func EnableBBR() (BBRApplyResult, error) {
	before := GetBBRStatus()
	res := BBRApplyResult{
		Before:     before,
		ConfigPath: bbrSysctlPath,
	}
	if runtime.GOOS != "linux" {
		res.After = before
		return res, fmt.Errorf("TCP BBR sysctl tuning is only supported on Linux hosts (current OS: %s)", runtime.GOOS)
	}
	if !before.BBRAvailable {
		_, _ = exec.Command("modprobe", "tcp_bbr").CombinedOutput()
	}
	conf := `# Managed by Umbramux TCP BBR & Network Optimization
net.core.default_qdisc = fq
net.ipv4.tcp_congestion_control = bbr
net.ipv4.tcp_fastopen = 3
net.core.rmem_max = 16777216
net.core.wmem_max = 16777216
`
	if err := os.MkdirAll(filepath.Dir(bbrSysctlPath), 0o755); err != nil {
		res.After = GetBBRStatus()
		return res, fmt.Errorf("create sysctl.d dir: %w", err)
	}
	if err := os.WriteFile(bbrSysctlPath, []byte(conf), 0o644); err != nil {
		res.After = GetBBRStatus()
		return res, fmt.Errorf("write %s (requires root): %w", bbrSysctlPath, err)
	}
	out, err := exec.Command("sysctl", "-p", bbrSysctlPath).CombinedOutput()
	if err != nil {

		out2, err2 := exec.Command("sysctl", "--system").CombinedOutput()
		if err2 != nil {
			_ = os.Remove(bbrSysctlPath)
			res.Output = strings.TrimSpace(string(out) + "\n" + string(out2))
			res.After = GetBBRStatus()
			return res, fmt.Errorf("apply sysctl BBR failed: %w (%s)", err2, res.Output)
		}
		out = out2
	}
	after := GetBBRStatus()
	res.After = after
	res.Output = strings.TrimSpace(string(out))
	res.Success = after.BBREnabled
	res.Changed = !before.BBREnabled && after.BBREnabled
	if !after.BBREnabled {
		_ = os.Remove(bbrSysctlPath)
		return res, fmt.Errorf("sysctl applied but kernel TCP congestion control is still %q (kernel %s may lack tcp_bbr module)", after.CurrentCongestion, after.Kernel)
	}

	const bbrModulePath = "/etc/modules-load.d/99-umbramux-bbr.conf"
	if err := os.MkdirAll(filepath.Dir(bbrModulePath), 0o755); err == nil {
		_ = os.WriteFile(bbrModulePath, []byte("tcp_bbr\n"), 0o644)
	}
	return res, nil
}

type DoctorIssue struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	AutoFix  bool   `json:"auto_fix"`
	Message  string `json:"message"`
	FixHint  string `json:"fix_hint"`
}

type DoctorReport struct {
	Healthy        bool          `json:"healthy"`
	BinaryVersion  string        `json:"binary_version"`
	ConfigVersion  string        `json:"config_version"`
	DockerOK       bool          `json:"docker_ok"`
	Issues         []DoctorIssue `json:"issues"`
	BestFixCommand string        `json:"best_fix_command,omitempty"`
}

func DiagnoseConfig(cfg *config.Config, st *store.Store, dockerOK bool) DoctorReport {
	snap := cfg.Snapshot()
	rep := DoctorReport{
		BinaryVersion: config.Version,
		ConfigVersion: snap.ConfigVersion,
		DockerOK:      dockerOK,
	}
	if snap.ConfigVersion == "" || snap.ConfigVersion != config.Version {
		oldVer := snap.ConfigVersion
		if oldVer == "" {
			oldVer = "legacy/unversioned"
		}
		rep.Issues = append(rep.Issues, DoctorIssue{
			Code:     "config_version_mismatch",
			Severity: "warn",
			AutoFix:  true,
			Message:  fmt.Sprintf("Older config schema detected (config=%s, binary=%s); some fields may need synchronization.", oldVer, config.Version),
			FixHint:  "Run `umbramux doctor --fix` to sync missing fields automatically.",
		})
	}

	validModes := map[string]bool{
		config.PanelModeRandomHighPort: true,
		config.PanelModePort443Sync:    true,
		config.PanelModeLocalhostOnly:  true,
		config.PanelModeHeadlessCLI:    true,
	}
	if !validModes[snap.PanelMode] {
		rep.Issues = append(rep.Issues, DoctorIssue{
			Code:     "invalid_panel_mode",
			Severity: "error",
			AutoFix:  true,
			Message:  fmt.Sprintf("Panel mode %q is invalid or incompatible.", snap.PanelMode),
			FixHint:  "Auto-fix resets to safe default random_high_port + self-signed HTTPS.",
		})
	}

	if snap.Edition != config.EditionStandard && snap.Edition != config.EditionFull {
		rep.Issues = append(rep.Issues, DoctorIssue{
			Code:     "invalid_edition",
			Severity: "warn",
			AutoFix:  true,
			Message:  fmt.Sprintf("Edition value %q is invalid.", snap.Edition),
			FixHint:  "Auto-fix resets edition to standard.",
		})
	}

	if !cfg.HasAPIKey() {
		rep.Issues = append(rep.Issues, DoctorIssue{
			Code:     "missing_api_key",
			Severity: "error",
			AutoFix:  true,
			Message:  "Root API Key hash is missing; machine API and Multi-VPS auth will fail.",
			FixHint:  "Run `umbramux doctor --fix` or `umbramux sys setting token` to generate a new Root API Key.",
		})
	}
	if snap.EffectivePanelPath() == snap.EffectiveSubPath() {
		rep.Issues = append(rep.Issues, DoctorIssue{
			Code:     "panel_sub_path_collision",
			Severity: "error",
			AutoFix:  true,
			Message:  "panel_path collides with sub_path; Web UI will be shadowed by subscription routing.",
			FixHint:  "Run `umbramux doctor --fix` to assign a distinct sub_path.",
		})
	}
	if strings.TrimSpace(snap.SubToken) == "" {
		rep.Issues = append(rep.Issues, DoctorIssue{
			Code:     "missing_sub_token",
			Severity: "warn",
			AutoFix:  true,
			Message:  "Independent subscription token (sub_token) is empty.",
			FixHint:  "Run `umbramux doctor --fix` to generate a random sub_token.",
		})
	}
	if !config.IsValidDecoyMode(snap.DecoyMode) {
		rep.Issues = append(rep.Issues, DoctorIssue{
			Code:     "invalid_decoy_mode",
			Severity: "warn",
			AutoFix:  true,
			Message:  fmt.Sprintf("Invalid decoy_mode %q.", snap.DecoyMode),
			FixHint:  "Run `umbramux doctor --fix` to reset decoy_mode to mimic.",
		})
	}
	if _, ok := config.NormalizeNodeRole(snap.NodeRole); !ok {
		rep.Issues = append(rep.Issues, DoctorIssue{
			Code:     "invalid_node_role",
			Severity: "warn",
			AutoFix:  true,
			Message:  fmt.Sprintf("Invalid node_role %q.", snap.NodeRole),
			FixHint:  "Run `umbramux doctor --fix` to reset node_role to standalone.",
		})
	} else if snap.NodeRole == config.RoleAgent && strings.TrimSpace(snap.MasterEndpoint) == "" {
		rep.Issues = append(rep.Issues, DoctorIssue{
			Code:     "agent_missing_master_endpoint",
			Severity: "warn",
			AutoFix:  false,
			Message:  "Node role is agent but master_endpoint is not configured.",
			FixHint:  "Run `umbramux sys setting role agent --master https://<master>:port`.",
		})
	}

	if cfg.UsesTLS() && snap.PanelTLSTier == config.TLSTierSelfSigned {
		certMissing := false
		if snap.PanelTLSCert != "" || snap.PanelTLSKey != "" {
			if _, err := os.Stat(snap.PanelTLSCert); err != nil {
				certMissing = true
			}
			if _, err := os.Stat(snap.PanelTLSKey); err != nil {
				certMissing = true
			}
		} else if snap.Initialized {
			certMissing = true
		}
		if certMissing {
			rep.Issues = append(rep.Issues, DoctorIssue{
				Code:     "missing_panel_tls_cert",
				Severity: "error",
				AutoFix:  true,
				Message:  "Panel self-signed HTTPS is enabled, but certificate/key files are missing.",
				FixHint:  "Run `umbramux doctor --fix` to regenerate the ECDSA self-signed certificate.",
			})
		}
	}

	if st != nil {
		for _, p := range st.ListPortPolicies() {
			if norm, _, err := model.NormalizePortMode(p.Mode); err == nil && p.Mode != norm {
				rep.Issues = append(rep.Issues, DoctorIssue{
					Code:     "legacy_port_policy_mode",
					Severity: "warn",
					AutoFix:  true,
					Message:  fmt.Sprintf("Port %d/%s still uses legacy mode %q (canonical mode is %q).", p.Port, p.Protocol, p.Mode, norm),
					FixHint:  "Run `umbramux doctor --fix` to migrate port policies.",
				})
			}
			if !model.IsDirectPortMode(p.Mode) && strings.EqualFold(p.DefaultAction, "default_backend") && strings.TrimSpace(p.DefaultTarget) == "" {
				rep.Issues = append(rep.Issues, DoctorIssue{
					Code:     "empty_default_backend_target",
					Severity: "error",
					AutoFix:  false,
					Message:  fmt.Sprintf("Port %d/%s has default_action=default_backend with empty default_target.", p.Port, p.Protocol),
					FixHint:  "Set default_target via `umbramux port mode` or Web UI, or switch fallback to drop/mid_nginx.",
				})
			}
		}
		instExists := map[string]bool{}
		for _, inst := range st.ListInstances() {
			instExists[inst.ID] = true
		}
		orphans := 0
		for _, n := range st.ListNodes() {
			if n.InstanceID != "" && !instExists[n.InstanceID] {
				orphans++
			}
		}
		if orphans > 0 {
			rep.Issues = append(rep.Issues, DoctorIssue{
				Code:     "orphaned_nodes",
				Severity: "warn",
				AutoFix:  true,
				Message:  fmt.Sprintf("Found %d orphaned node record(s) whose container instances no longer exist.", orphans),
				FixHint:  "Run `umbramux doctor --fix` to prune orphaned node entries.",
			})
		}
		orphanHops := 0
		for _, h := range st.ListPortHopping() {
			if h.InstanceID != "" && !instExists[h.InstanceID] {
				orphanHops++
			}
		}
		if orphanHops > 0 {
			rep.Issues = append(rep.Issues, DoctorIssue{
				Code:     "orphaned_port_hopping",
				Severity: "warn",
				AutoFix:  true,
				Message:  fmt.Sprintf("Found %d orphaned port-hopping rule(s) pointing to deleted instances.", orphanHops),
				FixHint:  "Run `umbramux doctor --fix` to prune orphaned NAT hopping rules.",
			})
		}
		orphanIdents := 0
		for _, id := range st.ListIdentities("") {
			if id.InstanceID != "" && !instExists[id.InstanceID] {
				orphanIdents++
			}
		}
		if orphanIdents > 0 {
			rep.Issues = append(rep.Issues, DoctorIssue{
				Code:     "orphaned_identities",
				Severity: "warn",
				AutoFix:  true,
				Message:  fmt.Sprintf("Found %d orphaned proxy identity record(s) pointing to deleted instances.", orphanIdents),
				FixHint:  "Run `umbramux doctor --fix` to prune orphaned identity records.",
			})
		}
	}

	if !dockerOK {
		rep.Issues = append(rep.Issues, DoctorIssue{
			Code:     "docker_offline",
			Severity: "error",
			AutoFix:  false,
			Message:  "Docker daemon is offline or unreachable.",
			FixHint:  "Run `systemctl enable --now docker` and retry.",
		})
	}

	rep.Healthy = len(rep.Issues) == 0
	if !rep.Healthy {
		hasAuto := false
		for _, is := range rep.Issues {
			if is.AutoFix {
				hasAuto = true
				break
			}
		}
		if hasAuto {
			rep.BestFixCommand = "umbramux doctor --fix"
		} else {
			rep.BestFixCommand = "systemctl enable --now docker && systemctl restart umbramux-portd umbramux-core"
		}
	}
	return rep
}

func RepairConfig(cfg *config.Config, st *store.Store, dockerOK bool) (DoctorReport, []string, error) {
	var actions []string

	validModes := map[string]bool{
		config.PanelModeRandomHighPort: true,
		config.PanelModePort443Sync:    true,
		config.PanelModeLocalhostOnly:  true,
		config.PanelModeHeadlessCLI:    true,
	}
	if err := cfg.Update(func(c *config.Config) error {
		if !validModes[c.PanelMode] {
			c.PanelMode = config.PanelModeRandomHighPort
			c.PanelTLSTier = config.TLSTierSelfSigned
			actions = append(actions, "reset invalid panel_mode to random_high_port + self_signed")
		}
		if c.Edition != config.EditionStandard && c.Edition != config.EditionFull {
			c.Edition = config.EditionStandard
			actions = append(actions, "reset invalid edition to standard")
		}
		c.Language = i18n.Normalize(c.Language)
		if !c.HasAPIKey() {
			c.SetAPIKey(config.RandomHex(24))
			c.APIToken = ""
			actions = append(actions, "regenerated missing api_key_hash (run `umbramux sys setting token` to rotate and reveal a new key)")
		}
		if c.EffectivePanelPath() == c.EffectiveSubPath() {
			c.SubPath = "/s-" + config.RandomHex(4)
			actions = append(actions, "assigned distinct sub_path "+c.SubPath)
		}
		if strings.TrimSpace(c.SubToken) == "" {
			c.SubToken = config.RandomHex(16)
			actions = append(actions, "regenerated missing sub_token")
		}
		if !config.IsValidDecoyMode(c.DecoyMode) {
			c.DecoyMode = config.DecoyModeMimic
			actions = append(actions, "reset invalid decoy_mode to mimic")
		}
		if role, ok := config.NormalizeNodeRole(c.NodeRole); !ok {
			c.NodeRole = config.RoleStandalone
			actions = append(actions, "reset invalid node_role to standalone")
		} else {
			c.NodeRole = role
		}
		if c.UsesTLS() && c.PanelTLSTier == config.TLSTierSelfSigned {
			needCert := c.PanelTLSCert == "" || c.PanelTLSKey == ""
			if !needCert {
				if _, err := os.Stat(c.PanelTLSCert); err != nil {
					needCert = true
				}
				if _, err := os.Stat(c.PanelTLSKey); err != nil {
					needCert = true
				}
			}
			if needCert {
				host := netutil.DetectPublicIP(context.Background())
				if host == "" {
					host = "127.0.0.1"
				}
				cPath, kPath, _, _, err := netutil.EnsureSelfSignedCert(c.CertsDir(), "panel-"+host)
				if err == nil {
					c.PanelTLSCert = cPath
					c.PanelTLSKey = kPath
					actions = append(actions, "regenerated panel self-signed ECDSA TLS certificate")
				}
			}
		}
		if c.ConfigVersion != config.Version {
			c.ConfigVersion = config.Version
			actions = append(actions, "synced config_version to "+config.Version)
		}
		return nil
	}); err != nil {
		return DiagnoseConfig(cfg, st, dockerOK), actions, err
	}

	if st != nil {
		for _, p := range st.ListPortPolicies() {
			if norm := model.NormalizePortPolicy(p); norm.Mode != p.Mode || norm.DefaultAction != p.DefaultAction {
				_ = st.UpsertPortPolicy(norm)
				actions = append(actions, fmt.Sprintf("migrated port %d/%s mode %s -> %s", p.Port, p.Protocol, p.Mode, norm.Mode))
			}
		}
		instExists := map[string]bool{}
		for _, inst := range st.ListInstances() {
			instExists[inst.ID] = true
		}
		pruned := 0
		for _, n := range st.ListNodes() {
			if n.InstanceID != "" && !instExists[n.InstanceID] {
				_ = st.DeleteNode(n.ID)
				pruned++
			}
		}
		if pruned > 0 {
			actions = append(actions, fmt.Sprintf("pruned %d orphaned node record(s)", pruned))
		}
		prunedHops := 0
		for _, h := range st.ListPortHopping() {
			if h.InstanceID != "" && !instExists[h.InstanceID] {
				_ = st.DeletePortHopping(h.ID)
				prunedHops++
			}
		}
		if prunedHops > 0 {
			actions = append(actions, fmt.Sprintf("pruned %d orphaned port-hopping rule(s)", prunedHops))
		}
		prunedIdents := 0
		for _, id := range st.ListIdentities("") {
			if id.InstanceID != "" && !instExists[id.InstanceID] {
				_ = st.DeleteIdentity(id.ID)
				prunedIdents++
			}
		}
		if prunedIdents > 0 {
			actions = append(actions, fmt.Sprintf("pruned %d orphaned identity record(s)", prunedIdents))
		}
	}

	return DiagnoseConfig(cfg, st, dockerOK), actions, nil
}

func ExportBackup(dataDir, outPath string) (int, error) {
	return backup.ExportBackup(dataDir, outPath)
}

func RestoreBackup(archivePath, dataDir string) (int, error) {
	return backup.RestoreBackup(archivePath, dataDir)
}
