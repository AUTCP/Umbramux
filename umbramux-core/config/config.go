package config

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/umbramux/umbramux/pkg/contract"
	"github.com/umbramux/umbramux/umbramux-core/totp"
)

const (
	Version = contract.Master
	AppName = "umbramux"

	PanelModeRandomHighPort = "random_high_port"
	PanelModePort443Sync    = "port_443_sync"
	PanelModeLocalhostOnly  = "localhost_only"
	PanelModeHeadlessCLI    = "headless_cli"

	TLSTierSelfSigned = "self_signed"
	TLSTierIPCert     = "ip_cert"
	TLSTierDomainACME = "domain_acme"
	TLSTierNone       = "none"

	EditionStandard = "standard"
	EditionFull     = "full"

	RoleStandalone = "standalone"
	RoleMaster     = "master"
	RoleAgent      = "agent"

	ConsoleTierReadOnly      = "readonly"
	ConsoleTierStandard      = "standard"
	ConsoleTierContainerExec = "container_exec"
	ConsoleTierHostRoot      = "host_root"

	DecoyModeClose      = "close"
	DecoyModeMimic      = "mimic"
	DecoyModeProxy      = "proxy"
	DecoyModeCustomHTML = "custom_html"

	DecoyMimicMixed = "mixed"
	DecoyMimicNginx = "nginx"
	DecoyMimicCaddy = "caddy"
	DecoyMimicGo    = "go"

	DecoyProxyLive     = "live"
	DecoyProxySnapshot = "snapshot"
	DecoyProxyHybrid   = "hybrid"
)

func IsValidDecoyMode(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case DecoyModeClose, DecoyModeMimic, "404", DecoyModeProxy, DecoyModeCustomHTML, "html":
		return true
	default:
		return false
	}
}

func CanonicalDecoyMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case DecoyModeClose:
		return DecoyModeClose
	case DecoyModeMimic, "404":
		return DecoyModeMimic
	case DecoyModeProxy:
		return DecoyModeProxy
	case DecoyModeCustomHTML, "html":
		return DecoyModeCustomHTML
	default:
		return DecoyModeMimic
	}
}

func IsValidDecoyMimicProfile(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case DecoyMimicMixed, DecoyMimicNginx, DecoyMimicCaddy, DecoyMimicGo:
		return true
	default:
		return false
	}
}

func IsValidDecoyProxyMode(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case DecoyProxyLive, DecoyProxySnapshot, DecoyProxyHybrid:
		return true
	default:
		return false
	}
}

var DefaultRepoSlug = "AUTCP/Umbramux"

func ValidateRepoSlug(raw string) (string, error) {
	s := strings.Trim(strings.TrimSpace(raw), "/")
	if s == "" {
		return "", fmt.Errorf("repo_slug is required (expected owner/repo)")
	}
	if strings.Contains(s, "://") || strings.Contains(s, "..") || strings.ContainsAny(s, " \t\r\n?#\\@:") {
		return "", fmt.Errorf("invalid repo_slug %q (must be GitHub owner/repo)", raw)
	}
	parts := strings.Split(s, "/")
	if len(parts) != 2 {
		return "", fmt.Errorf("invalid repo_slug %q (expected owner/repo)", raw)
	}
	owner, repo := parts[0], parts[1]
	if len(owner) == 0 || len(owner) > 39 || len(repo) == 0 || len(repo) > 100 {
		return "", fmt.Errorf("invalid repo_slug length %q", raw)
	}
	for idx, seg := range parts {
		for i, r := range seg {
			ok := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || (i > 0 && (r == '-' || r == '_' || (idx == 1 && r == '.')))
			if !ok {
				return "", fmt.Errorf("invalid character in repo_slug %q", raw)
			}
		}
	}
	return owner + "/" + repo, nil
}

func EffectiveDefaultRepoSlug() string {
	s, err := ValidateRepoSlug(DefaultRepoSlug)
	if err != nil {
		return "AUTCP/Umbramux"
	}
	return s
}

func (c *Config) EffectiveRepoSlug() string {
	if c != nil {
		if s, err := ValidateRepoSlug(c.Snapshot().RepoSlug); err == nil {
			return s
		}
	}
	return EffectiveDefaultRepoSlug()
}

func RepoURL(slug string) string {
	s, err := ValidateRepoSlug(slug)
	if err != nil {
		s = EffectiveDefaultRepoSlug()
	}
	return "https://github.com/" + s
}

type AppStoreSource struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	URL         string `json:"url"`
	Format      string `json:"format,omitempty"`
	Description string `json:"description,omitempty"`
	Builtin     bool   `json:"builtin,omitempty"`
	Enabled     bool   `json:"enabled"`
}

type AppStoreSettings struct {
	DisclaimerAccepted   bool             `json:"disclaimer_accepted"`
	DisclaimerVersion    string           `json:"disclaimer_version,omitempty"`
	DisclaimerAcceptedAt string           `json:"disclaimer_accepted_at,omitempty"`
	StrictScanMode       *bool            `json:"strict_scan_mode,omitempty"`
	Sources              []AppStoreSource `json:"sources,omitempty"`
}

func (s AppStoreSettings) IsStrictScan() bool {
	if s.StrictScanMode == nil {
		return true
	}
	return *s.StrictScanMode
}

func cloneAppStoreSettings(in AppStoreSettings) AppStoreSettings {
	out := in
	if in.StrictScanMode != nil {
		v := *in.StrictScanMode
		out.StrictScanMode = &v
	}
	if in.Sources != nil {
		out.Sources = make([]AppStoreSource, len(in.Sources))
		copy(out.Sources, in.Sources)
	}
	return out
}

type Config struct {
	DataDir            string            `json:"data_dir"`
	ListenAddr         string            `json:"listen_addr"`
	BasePath           string            `json:"base_path"`
	APIToken           string            `json:"-"`
	APIKeySalt         string            `json:"api_key_salt,omitempty"`
	APIKeyHash         string            `json:"api_key_hash,omitempty"`
	APIKeyMask         string            `json:"api_key_mask,omitempty"`
	ScopedTokens       []ScopedToken     `json:"scoped_tokens,omitempty"`
	PanelPath          string            `json:"panel_path,omitempty"`
	SubPath            string            `json:"sub_path,omitempty"`
	SubToken           string            `json:"sub_token,omitempty"`
	AllowedHosts       []string          `json:"allowed_hosts,omitempty"`
	DecoyMode          string            `json:"decoy_mode,omitempty"`
	DecoyMimicProfile  string            `json:"decoy_mimic_profile,omitempty"`
	DecoyProxyMode     string            `json:"decoy_proxy_mode,omitempty"`
	DecoyProxyTarget   string            `json:"decoy_proxy_target,omitempty"`
	StrictSNI          bool              `json:"strict_sni,omitempty"`
	NodeRole           string            `json:"node_role,omitempty"`
	NodeID             string            `json:"node_id,omitempty"`
	NodeRegion         string            `json:"node_region,omitempty"`
	NodeLabels         map[string]string `json:"node_labels,omitempty"`
	MasterEndpoint     string            `json:"master_endpoint,omitempty"`
	Username           string            `json:"username"`
	PasswordSalt       string            `json:"password_salt"`
	PasswordHash       string            `json:"password_hash"`
	TOTPEnabled        bool              `json:"totp_enabled,omitempty"`
	TOTPSecret         string            `json:"totp_secret,omitempty"`
	TOTPRecoverySalt   string            `json:"totp_recovery_salt,omitempty"`
	TOTPRecoveryHashes []string          `json:"totp_recovery_hashes,omitempty"`
	DockerBin          string            `json:"docker_bin"`
	ComposeProject     string            `json:"compose_project"`
	SubBaseURL         string            `json:"sub_base_url"`
	RepoSlug           string            `json:"repo_slug"`
	Language           string            `json:"language"`
	UILanguage         string            `json:"ui_language,omitempty"`
	CLILanguage        string            `json:"cli_language,omitempty"`
	Edition             string            `json:"edition"`
	ProxyEdition        string            `json:"proxy_edition,omitempty"`
	RuntimeEdition      string            `json:"runtime_edition,omitempty"`
	PanelMode           string            `json:"panel_mode"`
	PanelTLSTier       string            `json:"panel_tls_tier"`
	PanelTLSDomain     string            `json:"panel_tls_domain,omitempty"`
	PanelTLSCert       string            `json:"panel_tls_cert,omitempty"`
	PanelTLSKey        string            `json:"panel_tls_key,omitempty"`
	Initialized         bool              `json:"initialized"`
	ConfigVersion       string            `json:"config_version,omitempty"`
	ImageRegistryMirror string            `json:"image_registry_mirror,omitempty"`
	CustomCoreURLs       map[string]string `json:"custom_core_urls,omitempty"`
	AppStore             AppStoreSettings  `json:"app_store,omitempty"`
	ProbeAPIKeys         map[string]string `json:"probe_api_keys,omitempty"`
	ConsolePrivilegeTier      string            `json:"console_privilege_tier,omitempty"`
	AnnouncementsEnabled      bool              `json:"announcements_enabled,omitempty"`
	AnnouncementPopupLevel    int               `json:"announcement_popup_level,omitempty"`
	AnnouncementCooldownHours int               `json:"announcement_cooldown_hours,omitempty"`

	mu          sync.RWMutex
	lastInfo    os.FileInfo
	lastModTime time.Time
	lastSize    int64
}

func DefaultDataDir() string {
	if env := os.Getenv("UMBRAMUX_DATA_DIR"); env != "" {
		return env
	}
	if runtime.GOOS == "windows" {
		return filepath.Join(".", "data")
	}
	return "/opt/umbramux"
}

func Default(dataDir string) *Config {
	if dataDir == "" {
		dataDir = DefaultDataDir()
	}
	salt := RandomHex(16)
	port := RandomHighPort()
	cfg := &Config{
		DataDir:        dataDir,
		ListenAddr:     fmt.Sprintf("0.0.0.0:%d", port),
		BasePath:       "/api/v1",
		PanelPath:      "/p-" + RandomAlphaNum(10),
		SubPath:           "/s-" + RandomAlphaNum(10),
		SubToken:          RandomHex(16),
		DecoyMode:         DecoyModeMimic,
		DecoyMimicProfile: DecoyMimicMixed,
		DecoyProxyMode:    DecoyProxyLive,
		NodeRole:          RoleStandalone,
		NodeID:         "node-" + RandomHex(4),
		Username:       "admin_" + RandomHex(3),
		PasswordSalt:   salt,
		PasswordHash:   HashPassword(RandomHex(8), salt),
		DockerBin:      "docker",
		ComposeProject: "umbramux",
		SubBaseURL:     fmt.Sprintf("https://127.0.0.1:%d", port),
		RepoSlug:       EffectiveDefaultRepoSlug(),
		Language:       "en",
		Edition:        EditionStandard,
		ProxyEdition:   EditionStandard,
		RuntimeEdition: EditionStandard,
		PanelMode:            PanelModeRandomHighPort,
		PanelTLSTier:         TLSTierSelfSigned,
		ConfigVersion:        Version,
		ConsolePrivilegeTier: ConsoleTierStandard,
	}
	cfg.setAPIKeyUnlocked(RandomHex(24))
	cfg.applyEnv()
	return cfg
}

func Load(dataDir string) (*Config, error) {
	if dataDir == "" {
		dataDir = DefaultDataDir()
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	_, _ = contract.EnsureCustomLocalePlaceholder(dataDir)
	cfgPath := filepath.Join(dataDir, "config.json")
	if _, statErr := os.Stat(cfgPath); os.IsNotExist(statErr) {
		cfg := Default(dataDir)

		err := withConfigLock(cfgPath, func() error {
			if raw, rErr := os.ReadFile(cfgPath); rErr == nil {
				loaded, _, uErr := unmarshalConfig(raw, dataDir, true)
				if uErr != nil {
					return uErr
				}
				cfg.copyFromLocked(loaded)
				if fi, fErr := os.Stat(cfgPath); fErr == nil {
					cfg.lastInfo = fi
					cfg.lastModTime = fi.ModTime()
					cfg.lastSize = fi.Size()
				}
				return nil
			}
			return cfg.saveUnlocked()
		})
		if err != nil {
			return nil, err
		}
		return cfg, nil
	}
	info, statErr := os.Stat(cfgPath)
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	cfg, migrated, err := unmarshalConfig(raw, dataDir, true)
	if err != nil {
		return nil, err
	}
	if statErr == nil && info != nil {
		cfg.lastInfo = info
		cfg.lastModTime = info.ModTime()
		cfg.lastSize = info.Size()
	}
	if migrated {
		_ = withConfigLock(cfgPath, func() error {
			latestRaw, rErr := os.ReadFile(cfgPath)
			if rErr != nil {
				return rErr
			}
			latest, stillMigrated, uErr := unmarshalConfig(latestRaw, dataDir, true)
			if uErr != nil {
				return uErr
			}
			cfg.copyFromLocked(latest)
			if stillMigrated {
				return cfg.saveUnlocked()
			}
			if fi, fErr := os.Stat(cfgPath); fErr == nil {
				cfg.lastInfo = fi
				cfg.lastModTime = fi.ModTime()
				cfg.lastSize = fi.Size()
			}
			return nil
		})
	}
	return cfg, nil
}

type diskConfig struct {
	Config
	LegacyAPIToken string `json:"api_token,omitempty"`
}

func unmarshalConfig(raw []byte, dataDir string, applyEnvOnLoad bool) (*Config, bool, error) {
	var dc diskConfig
	if err := json.Unmarshal(raw, &dc); err != nil {
		return nil, false, fmt.Errorf("parse config.json: %w", err)
	}
	cfg := &dc.Config
	cfg.DataDir = dataDir
	migrated := false
	if strings.TrimSpace(dc.LegacyAPIToken) != "" {
		migrated = true
		if cfg.APIKeyHash == "" {
			cfg.setAPIKeyUnlocked(strings.TrimSpace(dc.LegacyAPIToken))
			cfg.APIToken = ""
		}
	}
	if cfg.APIKeyHash == "" || SanitizePathPrefix(cfg.PanelPath) == "" || SanitizePathPrefix(cfg.SubPath) == "" ||
		SanitizePathPrefix(cfg.PanelPath) == SanitizePathPrefix(cfg.SubPath) ||
		strings.TrimSpace(cfg.SubToken) == "" || strings.TrimSpace(cfg.NodeID) == "" {
		migrated = true
	}
	cfg.normalizeDefaults()
	if applyEnvOnLoad {
		cfg.applyEnv()
	}
	return cfg, migrated, nil
}

func (c *Config) normalizeDefaults() {
	if c.ListenAddr == "" {
		c.ListenAddr = fmt.Sprintf("0.0.0.0:%d", RandomHighPort())
	}
	if c.BasePath == "" {
		c.BasePath = "/api/v1"
	}
	if c.APIKeyHash == "" {
		if strings.TrimSpace(c.APIToken) != "" {
			c.setAPIKeyUnlocked(strings.TrimSpace(c.APIToken))
		} else {
			c.setAPIKeyUnlocked(RandomHex(24))
		}
	}
	c.PanelPath = SanitizePathPrefix(c.PanelPath)
	if c.PanelPath == "" {
		c.PanelPath = "/p-" + RandomAlphaNum(10)
	}
	c.SubPath = SanitizePathPrefix(c.SubPath)
	if c.SubPath == "" || c.SubPath == c.PanelPath {
		c.SubPath = "/s-" + RandomAlphaNum(10)
	}
	if strings.TrimSpace(c.SubToken) == "" {
		c.SubToken = RandomHex(16)
	}
	if !IsValidDecoyMode(c.DecoyMode) {
		c.DecoyMode = DecoyModeMimic
	} else {
		c.DecoyMode = strings.ToLower(strings.TrimSpace(c.DecoyMode))
	}
	if !IsValidDecoyMimicProfile(c.DecoyMimicProfile) {
		c.DecoyMimicProfile = DecoyMimicMixed
	} else {
		c.DecoyMimicProfile = strings.ToLower(strings.TrimSpace(c.DecoyMimicProfile))
	}
	if !IsValidDecoyProxyMode(c.DecoyProxyMode) {
		c.DecoyProxyMode = DecoyProxyLive
	} else {
		c.DecoyProxyMode = strings.ToLower(strings.TrimSpace(c.DecoyProxyMode))
	}
	c.DecoyProxyTarget = strings.TrimSpace(c.DecoyProxyTarget)
	if role, ok := NormalizeNodeRole(c.NodeRole); ok {
		c.NodeRole = role
	} else {
		c.NodeRole = RoleStandalone
	}
	if strings.TrimSpace(c.NodeID) == "" {
		c.NodeID = "node-" + RandomHex(4)
	}
	if c.Username == "" {
		c.Username = "admin_" + RandomHex(3)
	}
	if c.PasswordSalt == "" {
		c.PasswordSalt = RandomHex(16)
		c.PasswordHash = HashPassword("admin", c.PasswordSalt)
	}
	if c.DockerBin == "" {
		c.DockerBin = "docker"
	}
	if c.ComposeProject == "" {
		c.ComposeProject = "umbramux"
	}
	if c.RepoSlug == "" {
		c.RepoSlug = EffectiveDefaultRepoSlug()
	}
	if c.Language == "" {
		c.Language = "en"
	}
	if c.Edition == "" {
		c.Edition = EditionStandard
	}
	if c.ProxyEdition == "" {
		c.ProxyEdition = c.Edition
	}
	if c.RuntimeEdition == "" {
		c.RuntimeEdition = c.Edition
	}
	if c.PanelMode == "" {
		host, _, err := net.SplitHostPort(c.ListenAddr)
		if err == nil && (host == "127.0.0.1" || host == "::1" || host == "localhost") {
			c.PanelMode = PanelModeLocalhostOnly
		} else {
			c.PanelMode = PanelModeRandomHighPort
		}
	}
	if c.PanelTLSTier == "" {
		if c.PanelMode == PanelModeRandomHighPort {
			c.PanelTLSTier = TLSTierSelfSigned
		} else {
			c.PanelTLSTier = TLSTierNone
		}
	}
	if c.SubBaseURL == "" {
		_, port, err := net.SplitHostPort(c.ListenAddr)
		if err != nil || port == "" {
			port = "20530"
		}
		scheme := "http"
		if c.PanelTLSTier != TLSTierNone && c.PanelMode != PanelModeLocalhostOnly && c.PanelMode != PanelModeHeadlessCLI {
			scheme = "https"
		}
		c.SubBaseURL = fmt.Sprintf("%s://127.0.0.1:%s", scheme, port)
	}
	if c.ConfigVersion == "" {
		c.ConfigVersion = Version
	}
}

func (c *Config) isFileUnchangedLocked(info os.FileInfo) bool {
	if c.lastInfo == nil || info == nil {
		return false
	}
	return os.SameFile(c.lastInfo, info) && info.ModTime().Equal(c.lastModTime) && info.Size() == c.lastSize
}

func (c *Config) copyFromLocked(next *Config) {
	c.ListenAddr = next.ListenAddr
	c.BasePath = next.BasePath
	if next.APIToken != "" {
		c.APIToken = next.APIToken
	} else if next.APIKeyHash != c.APIKeyHash {
		c.APIToken = ""
	}
	c.APIKeySalt = next.APIKeySalt
	c.APIKeyHash = next.APIKeyHash
	c.APIKeyMask = next.APIKeyMask
	c.ScopedTokens = cloneScopedTokens(next.ScopedTokens)
	c.PanelPath = next.PanelPath
	c.SubPath = next.SubPath
	c.SubToken = next.SubToken
	c.AllowedHosts = cloneStringSlice(next.AllowedHosts)
	c.DecoyMode = next.DecoyMode
	c.DecoyMimicProfile = next.DecoyMimicProfile
	c.DecoyProxyMode = next.DecoyProxyMode
	c.DecoyProxyTarget = next.DecoyProxyTarget
	c.StrictSNI = next.StrictSNI
	c.NodeRole = next.NodeRole
	c.NodeID = next.NodeID
	c.NodeRegion = next.NodeRegion
	c.NodeLabels = cloneStringMap(next.NodeLabels)
	c.MasterEndpoint = next.MasterEndpoint
	c.Username = next.Username
	c.PasswordSalt = next.PasswordSalt
	c.PasswordHash = next.PasswordHash
	c.TOTPEnabled = next.TOTPEnabled
	c.TOTPSecret = next.TOTPSecret
	c.TOTPRecoverySalt = next.TOTPRecoverySalt
	c.TOTPRecoveryHashes = cloneStringSlice(next.TOTPRecoveryHashes)
	c.DockerBin = next.DockerBin
	c.ComposeProject = next.ComposeProject
	c.SubBaseURL = next.SubBaseURL
	c.RepoSlug = next.RepoSlug
	c.Language = next.Language
	c.UILanguage = next.UILanguage
	c.CLILanguage = next.CLILanguage
	c.Edition = next.Edition
	c.ProxyEdition = next.ProxyEdition
	c.RuntimeEdition = next.RuntimeEdition
	c.PanelMode = next.PanelMode
	c.PanelTLSTier = next.PanelTLSTier
	c.PanelTLSDomain = next.PanelTLSDomain
	c.PanelTLSCert = next.PanelTLSCert
	c.PanelTLSKey = next.PanelTLSKey
	c.Initialized = next.Initialized
	c.ConfigVersion = next.ConfigVersion
	c.ImageRegistryMirror = next.ImageRegistryMirror
	c.CustomCoreURLs = cloneStringMap(next.CustomCoreURLs)
	c.AppStore = cloneAppStoreSettings(next.AppStore)
	c.ProbeAPIKeys = cloneStringMap(next.ProbeAPIKeys)
	c.ConsolePrivilegeTier = next.ConsolePrivilegeTier
	c.AnnouncementsEnabled = next.AnnouncementsEnabled
	c.AnnouncementPopupLevel = next.AnnouncementPopupLevel
	c.AnnouncementCooldownHours = next.AnnouncementCooldownHours
}

func cloneStringSlice(in []string) []string {
	if in == nil {
		return nil
	}
	out := make([]string, len(in))
	copy(out, in)
	return out
}

func cloneStringMap(in map[string]string) map[string]string {
	if in == nil {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func (c *Config) ReloadIfChanged() bool {
	if c == nil || strings.TrimSpace(c.DataDir) == "" {
		return false
	}
	cfgPath := filepath.Join(c.DataDir, "config.json")
	info, err := os.Stat(cfgPath)
	if err != nil {
		return false
	}
	c.mu.RLock()
	unchanged := c.isFileUnchangedLocked(info)
	c.mu.RUnlock()
	if unchanged {
		return false
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	info, err = os.Stat(cfgPath)
	if err != nil || c.isFileUnchangedLocked(info) {
		return false
	}
	return c.reloadFromDiskLocked(cfgPath, info)
}

func (c *Config) ForceReload() bool {
	if c == nil || strings.TrimSpace(c.DataDir) == "" {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	cfgPath := filepath.Join(c.DataDir, "config.json")
	info, err := os.Stat(cfgPath)
	if err != nil {
		return false
	}
	return c.reloadFromDiskLocked(cfgPath, info)
}

func (c *Config) reloadFromDiskLocked(cfgPath string, info os.FileInfo) bool {
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		return false
	}
	next, _, err := unmarshalConfig(raw, c.DataDir, true)
	if err != nil {
		return false
	}
	c.copyFromLocked(next)
	if info != nil {
		c.lastInfo = info
		c.lastModTime = info.ModTime()
		c.lastSize = info.Size()
	}
	return true
}

func (c *Config) snapshotUnlocked() Config {
	return Config{
		DataDir:            c.DataDir,
		ListenAddr:         c.ListenAddr,
		BasePath:           c.BasePath,
		APIToken:           c.APIToken,
		APIKeySalt:         c.APIKeySalt,
		APIKeyHash:         c.APIKeyHash,
		APIKeyMask:         c.APIKeyMask,
		ScopedTokens:       cloneScopedTokens(c.ScopedTokens),
		PanelPath:          c.PanelPath,
		SubPath:            c.SubPath,
		SubToken:           c.SubToken,
		AllowedHosts:       cloneStringSlice(c.AllowedHosts),
		DecoyMode:          c.DecoyMode,
		DecoyMimicProfile:  c.DecoyMimicProfile,
		DecoyProxyMode:     c.DecoyProxyMode,
		DecoyProxyTarget:   c.DecoyProxyTarget,
		StrictSNI:          c.StrictSNI,
		NodeRole:           c.NodeRole,
		NodeID:             c.NodeID,
		NodeRegion:         c.NodeRegion,
		NodeLabels:         cloneStringMap(c.NodeLabels),
		MasterEndpoint:     c.MasterEndpoint,
		Username:           c.Username,
		PasswordSalt:       c.PasswordSalt,
		PasswordHash:       c.PasswordHash,
		TOTPEnabled:        c.TOTPEnabled,
		TOTPSecret:         c.TOTPSecret,
		TOTPRecoverySalt:   c.TOTPRecoverySalt,
		TOTPRecoveryHashes: cloneStringSlice(c.TOTPRecoveryHashes),
		DockerBin:          c.DockerBin,
		ComposeProject:     c.ComposeProject,
		SubBaseURL:         c.SubBaseURL,
		RepoSlug:           c.RepoSlug,
		Language:           c.Language,
		UILanguage:         c.UILanguage,
		CLILanguage:        c.CLILanguage,
		Edition:             c.Edition,
		ProxyEdition:        c.ProxyEdition,
		RuntimeEdition:      c.RuntimeEdition,
		PanelMode:           c.PanelMode,
		PanelTLSTier:       c.PanelTLSTier,
		PanelTLSDomain:     c.PanelTLSDomain,
		PanelTLSCert:       c.PanelTLSCert,
		PanelTLSKey:        c.PanelTLSKey,
		Initialized:         c.Initialized,
		ConfigVersion:       c.ConfigVersion,
		ImageRegistryMirror: c.ImageRegistryMirror,
		CustomCoreURLs:      cloneStringMap(c.CustomCoreURLs),
		AppStore:             cloneAppStoreSettings(c.AppStore),
		ProbeAPIKeys:         cloneStringMap(c.ProbeAPIKeys),
		ConsolePrivilegeTier:      c.ConsolePrivilegeTier,
		AnnouncementsEnabled:      c.AnnouncementsEnabled,
		AnnouncementPopupLevel:    c.AnnouncementPopupLevel,
		AnnouncementCooldownHours: c.AnnouncementCooldownHours,
	}
}

func (c *Config) Snapshot() Config {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.snapshotUnlocked()
}

func normalizeEditionValue(raw string) string {
	if strings.EqualFold(strings.TrimSpace(raw), EditionFull) {
		return EditionFull
	}
	return EditionStandard
}

func (c *Config) GetProxyEdition() string {
	if c == nil {
		return EditionStandard
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	if strings.TrimSpace(c.ProxyEdition) != "" {
		return normalizeEditionValue(c.ProxyEdition)
	}
	return normalizeEditionValue(c.Edition)
}

func (c *Config) GetRuntimeEdition() string {
	if c == nil {
		return EditionStandard
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	if strings.TrimSpace(c.RuntimeEdition) != "" {
		return normalizeEditionValue(c.RuntimeEdition)
	}
	return normalizeEditionValue(c.Edition)
}

func (c *Config) SyncAggregateEdition() {
	if c == nil {
		return
	}
	pe := normalizeEditionValue(c.ProxyEdition)
	re := normalizeEditionValue(c.RuntimeEdition)
	c.ProxyEdition = pe
	c.RuntimeEdition = re
	if pe == EditionFull && re == EditionFull {
		c.Edition = EditionFull
	} else {
		c.Edition = EditionStandard
	}
}

func NormalizeConsoleTier(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case ConsoleTierReadOnly, "read", "0", "tier0":
		return ConsoleTierReadOnly
	case ConsoleTierContainerExec, "docker", "container", "2", "tier2":
		return ConsoleTierContainerExec
	case ConsoleTierHostRoot, "root", "host", "3", "tier3":
		return ConsoleTierHostRoot
	default:
		return ConsoleTierStandard
	}
}

func ConsoleTierLevel(tier string) int {
	switch NormalizeConsoleTier(tier) {
	case ConsoleTierReadOnly:
		return 0
	case ConsoleTierContainerExec:
		return 2
	case ConsoleTierHostRoot:
		return 3
	default:
		return 1
	}
}

func (c *Config) GetConsolePrivilegeTier() string {
	if c == nil {
		return ConsoleTierStandard
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	if strings.TrimSpace(c.ConsolePrivilegeTier) == "" {
		return ConsoleTierStandard
	}
	return NormalizeConsoleTier(c.ConsolePrivilegeTier)
}

func (c *Config) GetLanguage() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.Language == "" {
		return "en"
	}
	return c.Language
}

func (c *Config) GetUILanguage() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if strings.TrimSpace(c.UILanguage) != "" {
		return c.UILanguage
	}
	if c.Language == "" {
		return "en"
	}
	return c.Language
}

func (c *Config) GetCLILanguage() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if strings.TrimSpace(c.CLILanguage) != "" {
		return c.CLILanguage
	}
	if c.Language == "" {
		return "en"
	}
	return c.Language
}

func (c *Config) GetProbeAPIKeys() map[string]string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return cloneStringMap(c.ProbeAPIKeys)
}

func (c *Config) Update(fn func(cfg *Config) error) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := os.MkdirAll(c.DataDir, 0o755); err != nil {
		return err
	}
	cfgPath := filepath.Join(c.DataDir, "config.json")
	return withConfigLock(cfgPath, func() error {
		if info, sErr := os.Stat(cfgPath); sErr == nil && !c.isFileUnchangedLocked(info) {
			c.reloadFromDiskLocked(cfgPath, info)
		}
		draft := c.snapshotUnlocked()
		if err := fn(&draft); err != nil {
			return err
		}
		c.copyFromLocked(&draft)
		return c.saveUnlocked()
	})
}

func (c *Config) ReconcilePanelMode() {
	port := SplitListenPort(c.ListenAddr)
	switch c.PanelMode {
	case PanelModeLocalhostOnly, PanelModeHeadlessCLI:
		c.ListenAddr = "127.0.0.1:" + port
		c.PanelTLSTier = TLSTierNone
		c.SubBaseURL = "http://127.0.0.1:" + port
	case PanelModeRandomHighPort:
		if strings.HasPrefix(c.ListenAddr, "127.0.0.1:") || strings.HasPrefix(c.ListenAddr, "[::1]:") {
			c.ListenAddr = "0.0.0.0:" + port
		}
		if c.PanelTLSTier == "" || c.PanelTLSTier == TLSTierNone {
			c.PanelTLSTier = TLSTierSelfSigned
		}
		if strings.HasPrefix(c.SubBaseURL, "http://127.0.0.1:") && c.PanelTLSTier != TLSTierNone {
			c.SubBaseURL = "https://127.0.0.1:" + port
		}
	case PanelModePort443Sync:
		c.ListenAddr = "127.0.0.1:" + port
		if c.PanelTLSTier == "" || c.PanelTLSTier == TLSTierNone {
			c.PanelTLSTier = TLSTierSelfSigned
		}
		if strings.TrimSpace(c.PanelTLSDomain) != "" {
			c.SubBaseURL = "https://" + strings.TrimSpace(c.PanelTLSDomain)
		}
	}
}

func (c *Config) GetAPIToken() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.APIToken
}

func SplitListenPort(addr string) string {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return "20530"
	}
	if _, port, err := net.SplitHostPort(addr); err == nil && port != "" {
		return port
	}
	if idx := strings.LastIndex(addr, ":"); idx >= 0 && idx+1 < len(addr) {
		p := strings.TrimSpace(addr[idx+1:])
		if p != "" && !strings.Contains(p, "]") {
			return p
		}
	}
	return "20530"
}

func (c *Config) EffectiveListenAddr() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	port := SplitListenPort(c.ListenAddr)
	switch c.PanelMode {
	case PanelModeLocalhostOnly, PanelModePort443Sync:

		return "127.0.0.1:" + port
	case PanelModeHeadlessCLI:
		return ""
	default:
		return c.ListenAddr
	}
}

func (c *Config) UsesTLS() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.PanelMode == PanelModeHeadlessCLI || c.PanelMode == PanelModeLocalhostOnly {
		return false
	}
	return c.PanelTLSTier != "" && c.PanelTLSTier != TLSTierNone
}

func RandomHighPort() int {
	var b [2]byte
	if _, err := rand.Read(b[:]); err != nil {
		return 20530
	}
	n := int(binary.BigEndian.Uint16(b[:]))
	return 20000 + (n % 40000)
}

func withConfigLock(cfgPath string, fn func() error) error {
	lockPath := cfgPath + ".lock"
	deadline := time.Now().Add(3 * time.Second)
	acquired := false
	for time.Now().Before(deadline) {
		f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			_, _ = fmt.Fprintf(f, "%d\n", os.Getpid())
			_ = f.Close()
			acquired = true
			break
		}
		if info, sErr := os.Stat(lockPath); sErr == nil && time.Since(info.ModTime()) > 10*time.Second {
			_ = os.Remove(lockPath)
			continue
		}
		time.Sleep(15 * time.Millisecond)
	}
	if !acquired {
		return fmt.Errorf("timeout acquiring config.json lock (%s)", lockPath)
	}
	defer os.Remove(lockPath)
	return fn()
}

func (c *Config) Save() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := os.MkdirAll(c.DataDir, 0o755); err != nil {
		return err
	}
	cfgPath := filepath.Join(c.DataDir, "config.json")
	return withConfigLock(cfgPath, func() error {
		return c.saveUnlocked()
	})
}

func (c *Config) saveUnlocked() error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	cfgPath := filepath.Join(c.DataDir, "config.json")
	tmpPath := fmt.Sprintf("%s.tmp.%d", cfgPath, os.Getpid())
	if err := os.WriteFile(tmpPath, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, cfgPath); err != nil {
		if wErr := os.WriteFile(cfgPath, data, 0o600); wErr != nil {
			_ = os.Remove(tmpPath)
			return err
		}
		_ = os.Remove(tmpPath)
	}
	if info, sErr := os.Stat(cfgPath); sErr == nil {
		c.lastInfo = info
		c.lastModTime = info.ModTime()
		c.lastSize = info.Size()
	}
	return nil
}

func (c *Config) applyEnv() {
	if v := os.Getenv("UMBRAMUX_LISTEN"); v != "" {
		c.ListenAddr = v
	}
	if v := os.Getenv("UMBRAMUX_TOKEN"); v != "" {
		c.setAPIKeyUnlocked(v)
	}
	if v := os.Getenv("UMBRAMUX_DOCKER_BIN"); v != "" {
		c.DockerBin = v
	}
	if v := os.Getenv("UMBRAMUX_BASE_PATH"); v != "" {
		c.BasePath = v
	}
	if v := os.Getenv("UMBRAMUX_PANEL_PATH"); v != "" {
		if clean := SanitizePathPrefix(v); clean != "" {
			c.PanelPath = clean
		}
	}
	if v := os.Getenv("UMBRAMUX_SUB_PATH"); v != "" {
		if clean := SanitizePathPrefix(v); clean != "" {
			c.SubPath = clean
		}
	}
	if v := os.Getenv("UMBRAMUX_SUB_URL"); v != "" {
		c.SubBaseURL = strings.TrimRight(v, "/")
	}
	if v := os.Getenv("UMBRAMUX_ROLE"); v != "" {
		if role, ok := NormalizeNodeRole(v); ok {
			c.NodeRole = role
		}
	}
	if v := os.Getenv("UMBRAMUX_NODE_ID"); v != "" {
		c.NodeID = strings.TrimSpace(v)
	}
	if v := os.Getenv("UMBRAMUX_REGION"); v != "" {
		c.NodeRegion = strings.TrimSpace(v)
	}
	if v := strings.TrimSpace(os.Getenv("UMBRAMUX_REPO")); v != "" {
		if clean, err := ValidateRepoSlug(v); err == nil {
			c.RepoSlug = clean
		}
	}
	if v := os.Getenv("UMBRAMUX_MASTER_ENDPOINT"); v != "" {
		c.MasterEndpoint = strings.TrimRight(strings.TrimSpace(v), "/")
	}
}

func NormalizeNodeRole(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", RoleStandalone:
		return RoleStandalone, true
	case RoleMaster:
		return RoleMaster, true
	case RoleAgent:
		return RoleAgent, true
	default:
		return "", false
	}
}

func (c *Config) SpecSnapshotsDir() string {
	return filepath.Join(c.DataDir, "spec-snapshots")
}

func HashAPIKey(plain, salt string) string {
	sum := sha256.Sum256([]byte(salt + ":" + plain))
	return hex.EncodeToString(sum[:])
}

func MaskSecret(s string) string {
	s = strings.TrimSpace(s)
	if len(s) <= 8 {
		return "****"
	}
	return s[:4] + "..." + s[len(s)-4:]
}

func (c *Config) setAPIKeyUnlocked(plain string) {
	plain = strings.TrimSpace(plain)
	if plain == "" {
		return
	}
	salt := RandomHex(16)
	c.APIKeySalt = salt
	c.APIKeyHash = HashAPIKey(plain, salt)
	c.APIKeyMask = MaskSecret(plain)
	c.APIToken = plain
}

func (c *Config) SetAPIKey(plain string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.setAPIKeyUnlocked(plain)
}

func (c *Config) RotateAPIKey() (string, error) {
	plain := RandomHex(24)
	err := c.Update(func(cfg *Config) error {
		cfg.setAPIKeyUnlocked(plain)
		cfg.APIToken = ""
		return nil
	})
	if err != nil {
		return "", err
	}
	return plain, nil
}

func (c *Config) HasAPIKey() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.APIKeyHash != ""
}

func (c *Config) GetAPIKeyMask() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.APIKeyMask != "" {
		return c.APIKeyMask
	}
	if c.APIKeyHash != "" {
		return "****"
	}
	return ""
}

func (c *Config) ConsumeOneTimeAPIKey() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	v := c.APIToken
	c.APIToken = ""
	return v
}

func (c *Config) RotateSubToken() (string, error) {
	tok := RandomHex(16)
	err := c.Update(func(cfg *Config) error {
		cfg.SubToken = tok
		return nil
	})
	if err != nil {
		return "", err
	}
	return tok, nil
}

func (c *Config) VerifySubToken(token string) bool {
	c.mu.RLock()
	want := c.SubToken
	c.mu.RUnlock()
	if want == "" || token == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(token), []byte(want)) == 1
}

func SanitizePathPrefix(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	s = strings.Trim(s, "/")
	if s == "" || strings.Contains(s, "..") || strings.ContainsAny(s, " \t\r\n\\?#%") {
		return ""
	}
	parts := strings.Split(s, "/")
	clean := make([]string, 0, len(parts))
	for _, p := range parts {
		if p == "" || p == "." || p == ".." {
			return ""
		}
		for _, ch := range p {
			if !((ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '-' || ch == '_' || ch == '.') {
				return ""
			}
		}
		clean = append(clean, p)
	}
	out := "/" + strings.Join(clean, "/")
	low := strings.ToLower(out)
	for _, reserved := range []string{"/api", "/sub", "/healthz", "/sys", "/.well-known"} {
		if low == reserved || strings.HasPrefix(low, reserved+"/") {
			return ""
		}
	}
	return out
}

func (c *Config) EffectivePanelPath() string {
	c.mu.RLock()
	raw := c.PanelPath
	c.mu.RUnlock()
	if p := SanitizePathPrefix(raw); p != "" {
		return p
	}
	return "/p-panel"
}

func (c *Config) EffectiveSubPath() string {
	c.mu.RLock()
	raw := c.SubPath
	c.mu.RUnlock()
	if p := SanitizePathPrefix(raw); p != "" {
		return p
	}
	return "/s-feed"
}

func (c *Config) GetDockerBin() string {
	c.mu.RLock()
	bin := c.DockerBin
	c.mu.RUnlock()
	if strings.TrimSpace(bin) == "" {
		return "docker"
	}
	return bin
}

func (c *Config) SetLanguageInMemory(lang string) {
	lang = strings.TrimSpace(lang)
	if lang == "" {
		return
	}
	c.mu.Lock()
	c.Language = lang
	c.mu.Unlock()
}

func LoadOrCreateIPCSecret(dataDir string) (string, error) {
	if strings.TrimSpace(dataDir) == "" {
		dataDir = DefaultDataDir()
	}
	runDir := filepath.Join(dataDir, "run")
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		return "", err
	}
	secretPath := filepath.Join(runDir, ".ipc_secret")
	if raw, err := os.ReadFile(secretPath); err == nil {
		if s := strings.TrimSpace(string(raw)); s != "" {
			return s, nil
		}
	}
	var out string
	err := withConfigLock(secretPath, func() error {
		if raw, err := os.ReadFile(secretPath); err == nil {
			if s := strings.TrimSpace(string(raw)); s != "" {
				out = s
				return nil
			}
		}
		out = RandomHex(24)
		tmpPath := fmt.Sprintf("%s.tmp.%d", secretPath, os.Getpid())
		if err := os.WriteFile(tmpPath, []byte(out+"\n"), 0o600); err != nil {
			return err
		}
		if err := os.Rename(tmpPath, secretPath); err != nil {
			_ = os.Remove(tmpPath)
			return os.WriteFile(secretPath, []byte(out+"\n"), 0o600)
		}
		return nil
	})
	return out, err
}

func (c *Config) SetPassword(plain string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.PasswordSalt = RandomHex(16)
	c.PasswordHash = HashPassword(plain, c.PasswordSalt)
}

func (c *Config) VerifyPassword(plain string) bool {
	c.mu.RLock()
	salt := c.PasswordSalt
	hash := c.PasswordHash
	c.mu.RUnlock()
	expected := HashPassword(plain, salt)
	return subtle.ConstantTimeCompare([]byte(expected), []byte(hash)) == 1
}

func ValidateUsername(raw string) (string, error) {
	u := strings.TrimSpace(raw)
	if len(u) < 3 || len(u) > 32 {
		return "", fmt.Errorf("username must be 3-32 characters")
	}
	for _, ch := range u {
		if !((ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '_' || ch == '-' || ch == '.') {
			return "", fmt.Errorf("username may only contain letters, digits, '.', '_' or '-'")
		}
	}
	return u, nil
}

func (c *Config) IsTOTPEnabled() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.TOTPEnabled && strings.TrimSpace(c.TOTPSecret) != ""
}

func (c *Config) TOTPRecoveryCount() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.TOTPRecoveryHashes)
}

func (c *Config) CredentialSignature() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return fmt.Sprintf("%s|%s|%t|%s", c.Username, c.PasswordHash, c.TOTPEnabled, c.TOTPSecret)
}

func (c *Config) EnableTOTP(secret string, recoveryCount int) ([]string, error) {
	if _, err := totp.DecodeSecret(secret); err != nil {
		return nil, err
	}
	plain, salt, hashes, err := totp.GenerateRecoveryCodes(recoveryCount)
	if err != nil {
		return nil, err
	}
	norm := totp.NormalizeSecret(secret)
	if err := c.Update(func(cfg *Config) error {
		cfg.TOTPEnabled = true
		cfg.TOTPSecret = norm
		cfg.TOTPRecoverySalt = salt
		cfg.TOTPRecoveryHashes = hashes
		return nil
	}); err != nil {
		return nil, err
	}
	return plain, nil
}

func (c *Config) DisableTOTP() error {
	return c.Update(func(cfg *Config) error {
		cfg.TOTPEnabled = false
		cfg.TOTPSecret = ""
		cfg.TOTPRecoverySalt = ""
		cfg.TOTPRecoveryHashes = nil
		return nil
	})
}

func (c *Config) RegenerateTOTPRecoveryCodes(count int) ([]string, error) {
	plain, salt, hashes, err := totp.GenerateRecoveryCodes(count)
	if err != nil {
		return nil, err
	}
	if err := c.Update(func(cfg *Config) error {
		if !cfg.TOTPEnabled || strings.TrimSpace(cfg.TOTPSecret) == "" {
			return fmt.Errorf("2FA is not enabled")
		}
		cfg.TOTPRecoverySalt = salt
		cfg.TOTPRecoveryHashes = hashes
		return nil
	}); err != nil {
		return nil, err
	}
	return plain, nil
}

var errTOTPRecoveryNoMatch = errors.New("totp recovery code did not match")

func (c *Config) ConsumeTOTPRecoveryCode(code string) (int, bool, error) {
	remainingCount := 0
	err := c.Update(func(cfg *Config) error {
		if !cfg.TOTPEnabled || strings.TrimSpace(cfg.TOTPSecret) == "" {
			return errTOTPRecoveryNoMatch
		}
		rem, ok := totp.VerifyAndConsumeRecoveryCode(code, cfg.TOTPRecoverySalt, cfg.TOTPRecoveryHashes)
		if !ok {
			remainingCount = len(cfg.TOTPRecoveryHashes)
			return errTOTPRecoveryNoMatch
		}
		cfg.TOTPRecoveryHashes = rem
		remainingCount = len(rem)
		return nil
	})
	if errors.Is(err, errTOTPRecoveryNoMatch) {
		return remainingCount, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return remainingCount, true, nil
}

func (c *Config) VerifyToken(token string) bool {
	c.mu.RLock()
	salt := c.APIKeySalt
	hash := c.APIKeyHash
	plainFallback := c.APIToken
	c.mu.RUnlock()
	if token == "" {
		return false
	}
	if hash != "" && salt != "" {
		got := HashAPIKey(token, salt)
		if subtle.ConstantTimeCompare([]byte(got), []byte(hash)) == 1 {
			return true
		}
	}
	if plainFallback != "" {
		return subtle.ConstantTimeCompare([]byte(token), []byte(plainFallback)) == 1
	}
	return false
}

func HashPassword(plain, salt string) string {
	sum := sha256.Sum256([]byte(salt + ":" + plain))
	buf := make([]byte, len(salt)+len(sum))
	copy(buf, salt)
	for i := 0; i < 10000; i++ {
		copy(buf[len(salt):], sum[:])
		sum = sha256.Sum256(buf)
	}
	return hex.EncodeToString(sum[:])
}

func RandomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic("crypto/rand failed: " + err.Error())
	}
	return hex.EncodeToString(b)
}

func RandomAlphaNum(n int) string {
	const charset = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	if n <= 0 {
		return ""
	}
	max := big.NewInt(int64(len(charset)))
	out := make([]byte, n)
	for i := 0; i < n; i++ {
		idx, err := rand.Int(rand.Reader, max)
		if err != nil {
			panic("crypto/rand failed: " + err.Error())
		}
		out[i] = charset[idx.Int64()]
	}
	return string(out)
}

func RandomUUID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic("crypto/rand failed: " + err.Error())
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func IsValidUUID(s string) bool {
	s = strings.TrimSpace(s)
	if len(s) != 36 {
		return false
	}
	for i, c := range s {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
			continue
		}
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func (c *Config) WorkspacesDir() string {
	return filepath.Join(c.DataDir, "stacks")
}

func (c *Config) SocketsDir() string {
	return filepath.Join(c.DataDir, "run")
}

func (c *Config) CertsDir() string {
	return filepath.Join(c.DataDir, "certs")
}

func (c *Config) WebrootDir() string {
	return filepath.Join(c.DataDir, "webroot")
}

func (c *Config) LogsDir() string {
	return filepath.Join(c.DataDir, "logs")
}

func (c *Config) CacheDir() string {
	return filepath.Join(c.DataDir, "cache")
}

func (c *Config) LocalesDir() string {
	return filepath.Join(c.DataDir, "locales")
}

func (c *Config) CustomLocalePath() string {
	return filepath.Join(c.LocalesDir(), "custom.json")
}

func NormalizeImageMirror(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	s = strings.TrimPrefix(s, "https://")
	s = strings.TrimPrefix(s, "http://")
	s = strings.TrimRight(s, "/")
	if s == "" || len(s) > 200 {
		return "", fmt.Errorf("invalid image registry mirror")
	}
	if strings.Contains(s, "..") || strings.ContainsAny(s, " \t\r\n?#;|&$`'\"<>\\") || strings.HasPrefix(s, "-") {
		return "", fmt.Errorf("image registry mirror contains forbidden characters")
	}
	hostPart := s
	if idx := strings.Index(hostPart, "/"); idx >= 0 {
		hostPart = hostPart[:idx]
	}
	if hostPart == "" || (!strings.Contains(hostPart, ".") && !strings.Contains(hostPart, ":")) {
		return "", fmt.Errorf("image registry mirror must include a valid host (e.g. mirror.example.com)")
	}
	return s, nil
}

func ValidateCustomCoreURL(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	if len(s) > 300 {
		return "", fmt.Errorf("custom core URL or image ref is too long")
	}
	if strings.HasPrefix(s, "-") || strings.Contains(s, "..") || strings.ContainsAny(s, " \t\r\n;|&$`'\"<>\\") {
		return "", fmt.Errorf("custom core URL or image ref contains forbidden characters")
	}
	low := strings.ToLower(s)
	if strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "file://") || strings.HasPrefix(low, "javascript:") {
		return "", fmt.Errorf("only https:// URLs or Docker image references are allowed")
	}
	return s, nil
}
