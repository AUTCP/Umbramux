package model

import (
	"fmt"
	"strings"
	"time"
)

type Category string

const (
	CategoryProxy   Category = "proxy"
	CategoryIngress Category = "ingress"
	CategoryRuntime Category = "runtime"
	CategoryWeb2    Category = "web2"
	CategoryLegacy  Category = "legacy"
	CategoryAddon   Category = "addon"
	CategoryCustom  Category = "custom"
)

const (
	UISchemaProxyGUI     = "proxy_gui"
	UISchemaComponentGUI = "component_gui"
	UISchemaDockerRaw    = "docker_raw"
)

const (
	SourceTypeModule        = "module"
	SourceTypeCustomImage   = "custom_image"
	SourceTypeCustomCompose = "custom_compose"
)

type ManagementMode string

const (
	ModeManaged  ManagementMode = "managed"
	ModeUnlocked ManagementMode = "unlocked"
)

type InstanceStatus string

const (
	StatusRunning    InstanceStatus = "running"
	StatusStopped    InstanceStatus = "stopped"
	StatusRestarting InstanceStatus = "restarting"
	StatusError      InstanceStatus = "error"
	StatusUnknown    InstanceStatus = "unknown"
)

type ModuleSpec struct {
	ID              string            `json:"id"`
	Name            string            `json:"name"`
	Category        Category          `json:"category"`
	Edition         string            `json:"edition"`
	ApproxSizeMB    int               `json:"approx_size_mb,omitempty"`
	GitHubRepo      string            `json:"github_repo,omitempty"`
	VersionNotes    map[string]string `json:"version_notes,omitempty"`
	Description     string            `json:"description"`
	DefaultImage    string            `json:"default_image"`
	DefaultTag      string            `json:"default_tag"`
	AvailableTags   []string          `json:"available_tags"`
	ConfigPath      string            `json:"config_path"`
	ConfigFormat    string            `json:"config_format"`
	ValidateCmd     []string          `json:"validate_cmd"`
	ReloadCmd       []string          `json:"reload_cmd"`
	SupportsLegacy  bool              `json:"supports_legacy"`
	SchemaVersion   string            `json:"schema_version"`
	DependencyFiles []string          `json:"dependency_files"`
	DefaultPorts    []PortMapping     `json:"default_ports"`
	DefaultEnv      map[string]string `json:"default_env"`
	CapAdd          []string          `json:"cap_add,omitempty"`
	Devices         []string          `json:"devices,omitempty"`
	Sysctls         []string          `json:"sysctls,omitempty"`
	DataMounts      []string          `json:"data_mounts,omitempty"`
	WorkingDir      string            `json:"working_dir,omitempty"`
	Protocols       []string          `json:"protocols,omitempty"`
}

type PortMapping struct {
	HostPort      int    `json:"host_port"`
	ContainerPort int    `json:"container_port"`
	Protocol      string `json:"protocol"`
}

type VolumeMount struct {
	Source   string `json:"source"`
	Target   string `json:"target"`
	ReadOnly bool   `json:"read_only,omitempty"`
	IsSocket bool   `json:"is_socket,omitempty"`
}

type CronJob struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Schedule   string     `json:"schedule"`
	Command    []string   `json:"command"`
	Enabled    bool       `json:"enabled"`
	LastRunAt  *time.Time `json:"last_run_at,omitempty"`
	LastStatus string     `json:"last_status,omitempty"`
}

type DeprecationWarning struct {
	Field       string `json:"field"`
	Severity    string `json:"severity"`
	Message     string `json:"message"`
	Replacement string `json:"replacement,omitempty"`
	SinceCore   string `json:"since_core,omitempty"`
}

type Instance struct {
	ID              string               `json:"id"`
	Name            string               `json:"name"`
	ModuleID        string               `json:"module_id"`
	Category        Category             `json:"category"`
	SourceType      string               `json:"source_type,omitempty"`
	UISchema        string               `json:"ui_schema,omitempty"`
	Description     string               `json:"description,omitempty"`
	BlueprintID     string               `json:"blueprint_id,omitempty"`
	Image           string               `json:"image"`
	PinnedTag       string               `json:"pinned_tag"`
	LatestTag       string               `json:"latest_tag,omitempty"`
	UpdateAvailable bool                 `json:"update_available"`
	Enabled         bool                 `json:"enabled"`
	Status          InstanceStatus       `json:"status"`
	ManagementMode  ManagementMode       `json:"management_mode"`
	ManagedDrift    bool                 `json:"managed_drift,omitempty"`
	DriftNote       string               `json:"drift_note,omitempty"`
	LegacyMode      bool                 `json:"legacy_mode"`
	SchemaVersion   string               `json:"schema_version"`
	Deprecations    []DeprecationWarning `json:"deprecations,omitempty"`
	Command         []string             `json:"command,omitempty"`
	WorkingDir      string               `json:"working_dir,omitempty"`
	InternalPort    int                  `json:"internal_port,omitempty"`
	LoopbackPort    int                  `json:"loopback_port,omitempty"`
	TLSCertDomain   string               `json:"tls_cert_domain,omitempty"`
	FallbackTarget  string               `json:"fallback_target,omitempty"`
	BoundDomain     string               `json:"bound_domain,omitempty"`
	WebUIURL        string               `json:"web_ui_url,omitempty"`
	WebUIPath       string               `json:"web_ui_path,omitempty"`
	Ports           []PortMapping        `json:"ports,omitempty"`
	Env             map[string]string    `json:"env,omitempty"`
	Volumes         []VolumeMount        `json:"volumes,omitempty"`
	NetworkMode     string               `json:"network_mode,omitempty"`
	RestartPolicy   string               `json:"restart_policy,omitempty"`
	ProxyConfig     *ProxyBuildRequest   `json:"proxy_config,omitempty"`
	CronJobs        []CronJob            `json:"cron_jobs,omitempty"`
	ServerID        string               `json:"server_id"`
	CreatedAt       time.Time            `json:"created_at"`
	UpdatedAt       time.Time            `json:"updated_at"`
}

const (
	ServerRoleMaster = "master"
	ServerRoleChild  = "child"
	ServerRolePeer   = "peer"

	DisclosureNone    = "none"
	DisclosureSummary = "summary"
	DisclosureFull    = "full"

	ReverseScopeNone     = "none"
	ReverseScopeReadOnly = "readonly"
	ReverseScopeSpecOnly = "spec-only"
	ReverseScopeFull     = "full"
)

func NormalizeServerRole(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case ServerRoleMaster, "parent", "upstream":
		return ServerRoleMaster
	case ServerRolePeer, "sibling":
		return ServerRolePeer
	default:
		return ServerRoleChild
	}
}

func NormalizeDisclosureLevel(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case DisclosureSummary:
		return DisclosureSummary
	case DisclosureFull:
		return DisclosureFull
	default:
		return DisclosureNone
	}
}

func NormalizeReverseControlScope(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case ReverseScopeReadOnly, "ro", "read":
		return ReverseScopeReadOnly
	case ReverseScopeSpecOnly, "spec":
		return ReverseScopeSpecOnly
	case ReverseScopeFull, "admin":
		return ReverseScopeFull
	default:
		return ReverseScopeNone
	}
}

type ServerNode struct {
	ID                  string    `json:"id"`
	Name                string    `json:"name"`
	Host                string    `json:"host"`
	APIURL              string    `json:"api_url,omitempty"`
	APIToken            string    `json:"api_token,omitempty"`
	TokenScope          string    `json:"token_scope,omitempty"`
	HasToken            bool      `json:"has_token,omitempty"`
	InsecureSkipVerify  bool      `json:"insecure_skip_verify,omitempty"`
	IsLocal             bool      `json:"is_local"`
	DockerHost          string    `json:"docker_host"`
	Healthy             bool      `json:"healthy"`
	Region              string    `json:"region,omitempty"`
	Tags                []string  `json:"tags,omitempty"`
	Role                string    `json:"role,omitempty"`
	ParentID            string    `json:"parent_id,omitempty"`
	PeerID              string    `json:"peer_id,omitempty"`
	DisclosureLevel     string    `json:"disclosure_level,omitempty"`
	ReverseControlScope string    `json:"reverse_control_scope,omitempty"`
	AllowReverseControl bool      `json:"allow_reverse_control,omitempty"`
	LatencyMs           int64     `json:"latency_ms,omitempty"`
	Version             string    `json:"version,omitempty"`
	Notes               string    `json:"notes,omitempty"`
	UpdatedAt           time.Time `json:"updated_at"`
}

type MonthlyUsage struct {
	Month     string `json:"month"`
	UpBytes   int64  `json:"up_bytes"`
	DownBytes int64  `json:"down_bytes"`
}

type IdentityBinding struct {
	InstanceID string            `json:"instance_id,omitempty"`
	Protocol   string            `json:"protocol"`
	Credential string            `json:"credential"`
	Flow       string            `json:"flow,omitempty"`
	Extra      map[string]string `json:"extra,omitempty"`
}

type Identity struct {
	ID               string            `json:"id"`
	ExternalID       string            `json:"external_id,omitempty"`
	InstanceID       string            `json:"instance_id"`
	Name             string            `json:"name"`
	Email            string            `json:"email"`
	Protocol         string            `json:"protocol"`
	Credential       string            `json:"credential"`
	Flow             string            `json:"flow,omitempty"`
	ProtocolBindings []IdentityBinding `json:"protocol_bindings,omitempty"`
	Enabled          bool              `json:"enabled"`
	QuotaGB          float64           `json:"quota_gb"`
	QuotaBytes       int64             `json:"quota_bytes"`
	UpBytes          int64             `json:"up_bytes"`
	DownBytes        int64             `json:"down_bytes"`
	ResetDay         int               `json:"reset_day"`
	LastResetMonth   string            `json:"last_reset_month,omitempty"`
	ExpiryAt         *time.Time        `json:"expiry_at,omitempty"`
	ExceedAction     string            `json:"exceed_action"`
	OverQuota        bool              `json:"over_quota,omitempty"`
	Expired          bool              `json:"expired,omitempty"`
	Tags             []string          `json:"tags,omitempty"`
	Revision         int64             `json:"revision,omitempty"`
	History          []MonthlyUsage    `json:"history,omitempty"`
	CreatedAt        time.Time         `json:"created_at"`
	UpdatedAt        time.Time         `json:"updated_at"`
}

type SNIRoute struct {
	ID             string `json:"id"`
	Domain         string `json:"domain"`
	Port           int    `json:"port"`
	TargetType     string `json:"target_type"`
	Target         string `json:"target"`
	FallbackTarget string `json:"fallback_target,omitempty"`
	CertID         string `json:"cert_id,omitempty"`
	Enabled        bool   `json:"enabled"`
}

type Certificate struct {
	ID         string    `json:"id"`
	Domain     string    `json:"domain"`
	SANs       []string  `json:"sans,omitempty"`
	IsWildcard bool      `json:"is_wildcard,omitempty"`
	Provider   string    `json:"provider"`
	CertPath   string    `json:"cert_path"`
	KeyPath    string    `json:"key_path"`
	NotAfter   time.Time `json:"not_after"`
	AutoRenew  bool      `json:"auto_renew"`
}

type Snapshot struct {
	ID         string            `json:"id"`
	InstanceID string            `json:"instance_id,omitempty"`
	Note       string            `json:"note"`
	CreatedAt  time.Time         `json:"created_at"`
	Files      map[string]string `json:"files"`
}

type ValidationResult struct {
	InstanceID string    `json:"instance_id"`
	ModuleID   string    `json:"module_id"`
	Valid      bool      `json:"valid"`
	Command    string    `json:"command"`
	Output     string    `json:"output"`
	CheckedAt  time.Time `json:"checked_at"`
}

type ProxyNode struct {
	ID          string            `json:"id"`
	InstanceID  string            `json:"instance_id"`
	Tag         string            `json:"tag"`
	Protocol    string            `json:"protocol"`
	Address     string            `json:"address"`
	Port        int               `json:"port"`
	UUID        string            `json:"uuid,omitempty"`
	Password    string            `json:"password,omitempty"`
	Method      string            `json:"method,omitempty"`
	Flow        string            `json:"flow,omitempty"`
	AlterID     int               `json:"alter_id,omitempty"`
	Network     string            `json:"network,omitempty"`
	Security    string            `json:"security,omitempty"`
	SNI         string            `json:"sni,omitempty"`
	PublicKey   string            `json:"public_key,omitempty"`
	ShortID     string            `json:"short_id,omitempty"`
	Fingerprint string            `json:"fingerprint,omitempty"`
	Path        string            `json:"path,omitempty"`
	Host        string            `json:"host,omitempty"`
	ServiceName string            `json:"service_name,omitempty"`
	ALPN        []string          `json:"alpn,omitempty"`
	Extra       map[string]string `json:"extra,omitempty"`
}

type RecipeSpec struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	Category         string   `json:"category,omitempty"`
	Summary          string   `json:"summary"`
	Modules          []string `json:"modules"`
	Protocols        []string `json:"protocols"`
	NeedsDomain      bool     `json:"needs_domain"`
	CreatesPortRules bool     `json:"creates_port_rules,omitempty"`
	CreatesHopping   bool     `json:"creates_hopping,omitempty"`
	StepsSummary     []string `json:"steps_summary,omitempty"`
	Primary          bool     `json:"primary,omitempty"`
	Legacy           bool     `json:"legacy,omitempty"`
}

type RecipeDeployRequest struct {
	RecipeID        string `json:"recipe_id"`
	NodeName        string `json:"node_name,omitempty"`
	PinnedTag       string `json:"pinned_tag,omitempty"`
	Domain          string `json:"domain"`
	Email           string `json:"email,omitempty"`
	Port            int    `json:"port,omitempty"`
	CamouflageSite  string `json:"camouflage_site,omitempty"`
	SNI             string `json:"sni,omitempty"`
	CustomUUID      string `json:"custom_uuid,omitempty"`
	CustomPassword  string `json:"custom_password,omitempty"`
	EnableObfs      bool   `json:"enable_obfs,omitempty"`
	ObfsPassword    string `json:"obfs_password,omitempty"`
	SharedCertHost  string `json:"shared_cert_host,omitempty"`
	HopStartPort    int    `json:"hop_start_port,omitempty"`
	HopEndPort      int    `json:"hop_end_port,omitempty"`
	AppDomain       string `json:"app_domain,omitempty"`
	AppInstanceID   string `json:"app_instance_id,omitempty"`
	AppPort         int    `json:"app_port,omitempty"`
	ServerID        string `json:"server_id,omitempty"`
	BlockCN         *bool  `json:"block_cn,omitempty"`
	OverwriteDocker bool   `json:"overwrite_docker,omitempty"`
	OverwritePort   bool   `json:"overwrite_port,omitempty"`
}

type ProxyFieldOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type ProxyFieldSpec struct {
	Key         string              `json:"key"`
	Label       string              `json:"label"`
	Type        string              `json:"type"`
	Group       string              `json:"group"`
	Tier        string              `json:"tier"`
	Default     string              `json:"default,omitempty"`
	Placeholder string              `json:"placeholder,omitempty"`
	Hint        string              `json:"hint,omitempty"`
	Options     []ProxyFieldOption  `json:"options,omitempty"`
	VisibleWhen map[string][]string `json:"visible_when,omitempty"`
	Min         int                 `json:"min,omitempty"`
	Max         int                 `json:"max,omitempty"`
}

type ProxyProtocolSpec struct {
	ID               string           `json:"id"`
	Name             string           `json:"name"`
	Protocol         string           `json:"protocol"`
	Transport        string           `json:"transport"`
	DefaultPort      int              `json:"default_port"`
	Security         string           `json:"security"`
	Summary          string           `json:"summary"`
	SupportsSNI      bool             `json:"supports_sni,omitempty"`
	NeedsCert        bool             `json:"needs_cert,omitempty"`
	SupportsUUID     bool             `json:"supports_uuid,omitempty"`
	SupportsPassword bool             `json:"supports_password,omitempty"`
	SupportsObfs     bool             `json:"supports_obfs,omitempty"`
	SupportsHopping  bool             `json:"supports_hopping,omitempty"`
	SupportsPath     bool             `json:"supports_path,omitempty"`
	SupportsMethod   bool             `json:"supports_method,omitempty"`
	SupportsFallback bool             `json:"supports_fallback,omitempty"`
	SupportsPeers    bool             `json:"supports_peers,omitempty"`
	Networks         []string         `json:"networks,omitempty"`
	Methods          []string         `json:"methods,omitempty"`
	Fields           []ProxyFieldSpec `json:"fields,omitempty"`
}

type ProxyKernelSpec struct {
	ID            string              `json:"id"`
	Name          string              `json:"name"`
	DefaultTag    string              `json:"default_tag"`
	AvailableTags []string            `json:"available_tags,omitempty"`
	Summary       string              `json:"summary"`
	Edition       string              `json:"edition"`
	Primary       bool                `json:"primary,omitempty"`
	Protocols     []ProxyProtocolSpec `json:"protocols"`
}

type ProxyBuildRequest struct {
	Kernel          string         `json:"kernel"`
	ProtocolID      string         `json:"protocol_id"`
	NodeName        string         `json:"node_name,omitempty"`
	PinnedTag       string         `json:"pinned_tag,omitempty"`
	Domain          string         `json:"domain,omitempty"`
	Port            int            `json:"port,omitempty"`
	Network         string         `json:"network,omitempty"`
	Path            string         `json:"path,omitempty"`
	SNI             string         `json:"sni,omitempty"`
	Fingerprint     string         `json:"fingerprint,omitempty"`
	CustomUUID      string         `json:"custom_uuid,omitempty"`
	CustomPassword  string         `json:"custom_password,omitempty"`
	Method          string         `json:"method,omitempty"`
	EnableObfs      bool           `json:"enable_obfs,omitempty"`
	ObfsPassword    string         `json:"obfs_password,omitempty"`
	EnableHopping   bool           `json:"enable_hopping,omitempty"`
	HopStartPort    int            `json:"hop_start_port,omitempty"`
	HopEndPort      int            `json:"hop_end_port,omitempty"`
	SharedCertHost  string         `json:"shared_cert_host,omitempty"`
	CamouflageSite  string         `json:"camouflage_site,omitempty"`
	BlockCN         *bool          `json:"block_cn,omitempty"`
	WireGuardPeers  int            `json:"wireguard_peers,omitempty"`
	ServerID        string         `json:"server_id,omitempty"`
	OverwriteDocker bool           `json:"overwrite_docker,omitempty"`
	OverwritePort   bool           `json:"overwrite_port,omitempty"`
	Params          map[string]any `json:"params,omitempty"`
}

type ProxyPreviewResult struct {
	Kernel        string   `json:"kernel"`
	ProtocolID    string   `json:"protocol_id"`
	ConfigFile    string   `json:"config_file"`
	ConfigFormat  string   `json:"config_format"`
	ConfigContent string   `json:"config_content"`
	ShareURI      string   `json:"share_uri,omitempty"`
	ClientJSON    string   `json:"client_json,omitempty"`
	Notes         []string `json:"notes,omitempty"`
	Warnings      []string `json:"warnings,omitempty"`
}

type DockerConflictItem struct {
	InstanceID string `json:"instance_id"`
	ModuleID   string `json:"module_id"`
	Status     string `json:"status"`
	Reason     string `json:"reason"`
	Detail     string `json:"detail"`
}

type PortConflictItem struct {
	Port       int    `json:"port"`
	Protocol   string `json:"protocol"`
	RuleID     string `json:"rule_id,omitempty"`
	RuleName   string `json:"rule_name,omitempty"`
	SNI        string `json:"sni,omitempty"`
	TargetType string `json:"target_type,omitempty"`
	Target     string `json:"target,omitempty"`
	Reason     string `json:"reason"`
	Detail     string `json:"detail"`
}

type DeployConflictReport struct {
	HasConflicts         bool                 `json:"has_conflicts"`
	TargetPort           int                  `json:"target_port"`
	TargetProtocol       string               `json:"target_protocol"`
	TargetSNI            string               `json:"target_sni,omitempty"`
	CanCoexistViaPortMgr bool                 `json:"can_coexist_via_port_mgr,omitempty"`
	RequiresDockerChoice bool                 `json:"requires_docker_choice,omitempty"`
	RequiresPortChoice   bool                 `json:"requires_port_choice,omitempty"`
	DockerConflicts      []DockerConflictItem `json:"docker_conflicts,omitempty"`
	PortConflicts        []PortConflictItem   `json:"port_conflicts,omitempty"`
	Summary              string               `json:"summary,omitempty"`
}

type WebStackPieceSpec struct {
	ID           string `json:"id"`
	Group        string `json:"group"`
	Name         string `json:"name"`
	Image        string `json:"image,omitempty"`
	DefaultPort  int    `json:"default_port,omitempty"`
	ApproxSizeMB int    `json:"approx_size_mb,omitempty"`
	Edition      string `json:"edition,omitempty"`
	SupportsHTTP bool   `json:"supports_http,omitempty"`
	Summary      string `json:"summary"`
}

type WebStackPresetSpec struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Summary  string   `json:"summary"`
	Ingress  string   `json:"ingress"`
	Runtimes []string `json:"runtimes"`
	Addons   []string `json:"addons,omitempty"`
}

type WebStackCatalog struct {
	IngressPieces []WebStackPieceSpec  `json:"ingress_pieces"`
	RuntimePieces []WebStackPieceSpec  `json:"runtime_pieces"`
	AddonPieces   []WebStackPieceSpec  `json:"addon_pieces"`
	Presets       []WebStackPresetSpec `json:"presets"`
}

type WebStackBuildRequest struct {
	StackName       string   `json:"stack_name"`
	Ingress         string   `json:"ingress"`
	Runtimes        []string `json:"runtimes,omitempty"`
	Addons          []string `json:"addons,omitempty"`
	RouteMode       string   `json:"route_mode,omitempty"`
	Domain          string   `json:"domain,omitempty"`
	BindPort443     bool     `json:"bind_port_443,omitempty"`
	PublishHostPort int      `json:"publish_host_port,omitempty"`
	ServerID        string   `json:"server_id,omitempty"`
}

type WebStackRouteWiring struct {
	Path        string `json:"path"`
	TargetID    string `json:"target_id"`
	TargetAddr  string `json:"target_addr"`
	RuntimeType string `json:"runtime_type"`
}

type WebStackPreviewResult struct {
	StackName       string                `json:"stack_name"`
	Ingress         string                `json:"ingress"`
	Runtimes        []string              `json:"runtimes,omitempty"`
	Addons          []string              `json:"addons,omitempty"`
	RouteMode       string                `json:"route_mode"`
	Routes          []WebStackRouteWiring `json:"routes,omitempty"`
	IngressConfig   string                `json:"ingress_config,omitempty"`
	ComposeYAML     string                `json:"compose_yaml"`
	EstimatedSizeMB int                   `json:"estimated_size_mb"`
	EnvSummary      map[string]string     `json:"env_summary,omitempty"`
	BindDomain      string                `json:"bind_domain,omitempty"`
}

type WebStackGroupSummary struct {
	StackName     string     `json:"stack_name"`
	BlueprintID   string     `json:"blueprint_id"`
	IngressID     string     `json:"ingress_id,omitempty"`
	IngressModule string     `json:"ingress_module,omitempty"`
	RuntimeIDs    []string   `json:"runtime_ids,omitempty"`
	AddonIDs      []string   `json:"addon_ids,omitempty"`
	BoundDomain   string     `json:"bound_domain,omitempty"`
	RunningCount  int        `json:"running_count"`
	TotalCount    int        `json:"total_count"`
	Instances     []Instance `json:"instances"`
}

type SystemMetrics struct {
	Hostname      string             `json:"hostname"`
	PublicIP      string             `json:"public_ip,omitempty"`
	OS            string             `json:"os"`
	Arch          string             `json:"arch"`
	NumCPU        int                `json:"num_cpu"`
	CPUPercent    float64            `json:"cpu_percent"`
	MemTotalBytes uint64             `json:"mem_total_bytes"`
	MemUsedBytes  uint64             `json:"mem_used_bytes"`
	DiskTotal     uint64             `json:"disk_total_bytes"`
	DiskUsed      uint64             `json:"disk_used_bytes"`
	NetRxBytesSec uint64             `json:"net_rx_bytes_sec"`
	NetTxBytesSec uint64             `json:"net_tx_bytes_sec"`
	UptimeSeconds uint64             `json:"uptime_seconds"`
	Port443InUse  bool               `json:"port_443_in_use"`
	Port80InUse   bool               `json:"port_80_in_use"`
	DockerOK      bool               `json:"docker_ok"`
	Containers    []ContainerMetrics `json:"containers,omitempty"`
	CollectedAt   time.Time          `json:"collected_at"`
}

type ContainerMetrics struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Image      string `json:"image"`
	State      string `json:"state"`
	StatusText string `json:"status_text"`
	Ports      string `json:"ports,omitempty"`
	Networks   string `json:"networks,omitempty"`
	Managed    bool   `json:"managed"`
	InstanceID string `json:"instance_id,omitempty"`
	CPUPercent string `json:"cpu_percent,omitempty"`
	MemUsage   string `json:"mem_usage,omitempty"`
	NetIO      string `json:"net_io,omitempty"`
}

type DockerImageInfo struct {
	ID         string `json:"id"`
	Repository string `json:"repository"`
	Tag        string `json:"tag"`
	Size       string `json:"size"`
	Created    string `json:"created"`
}

type DockerNetworkInfo struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Driver string `json:"driver"`
	Scope  string `json:"scope"`
}

type DockerVolumeInfo struct {
	Name       string `json:"name"`
	Driver     string `json:"driver"`
	Mountpoint string `json:"mountpoint,omitempty"`
}

type InternalServiceTarget struct {
	InstanceID    string   `json:"instance_id"`
	ContainerName string   `json:"container_name"`
	Category      Category `json:"category"`
	UISchema      string   `json:"ui_schema"`
	InternalPort  int      `json:"internal_port"`
	Address       string   `json:"address"`
	Status        string   `json:"status"`
}

type PortTakeoverMode string

const (
	PortModeDirect PortTakeoverMode = "direct"
	PortModeMux    PortTakeoverMode = "mux"
	PortModeRaw    PortTakeoverMode = "raw"

	PortModeBypass       PortTakeoverMode = "bypass"
	PortModeFullTakeover PortTakeoverMode = "full_takeover"
	PortModeScopedDomain PortTakeoverMode = "scoped_domain"
	PortModeCustomConfig PortTakeoverMode = "custom_config"
)

func NormalizePortMode(raw PortTakeoverMode) (PortTakeoverMode, bool, error) {
	switch PortTakeoverMode(strings.ToLower(strings.TrimSpace(string(raw)))) {
	case "", PortModeDirect, PortModeBypass:
		return PortModeDirect, false, nil
	case PortModeMux, PortModeFullTakeover:
		return PortModeMux, false, nil
	case PortModeScopedDomain:
		return PortModeMux, true, nil
	case PortModeRaw, PortModeCustomConfig:
		return PortModeRaw, false, nil
	default:
		return "", false, fmt.Errorf("invalid port mode %q (use direct, mux, or raw)", raw)
	}
}

func IsDirectPortMode(mode PortTakeoverMode) bool {
	m, _, err := NormalizePortMode(mode)
	return err == nil && m == PortModeDirect
}

func NormalizePortPolicy(p PortPolicy) PortPolicy {
	p.Protocol = strings.ToLower(strings.TrimSpace(p.Protocol))
	if p.Protocol == "" {
		p.Protocol = "tcp"
	}
	if norm, wasScoped, err := NormalizePortMode(p.Mode); err == nil {
		p.Mode = norm
		if wasScoped && strings.TrimSpace(p.DefaultAction) == "" {
			p.DefaultAction = "drop"
		}
	}
	return p
}

type PortRule struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Enabled     bool     `json:"enabled"`
	Priority    int      `json:"priority,omitempty"`
	SNI         string   `json:"sni,omitempty"`
	ALPN        string   `json:"alpn,omitempty"`
	HTTPHost    string   `json:"http_host,omitempty"`
	HTTPPath    string   `json:"http_path,omitempty"`
	CertDomain  string   `json:"cert_domain,omitempty"`
	SourceCIDRs []string `json:"source_cidrs,omitempty"`
	DenyCIDRs   []string `json:"deny_cidrs,omitempty"`
	TargetType  string   `json:"target_type"`
	Target      string   `json:"target,omitempty"`
}

type PortPolicy struct {
	ID              string           `json:"id"`
	Port            int              `json:"port"`
	Protocol        string           `json:"protocol"`
	Mode            PortTakeoverMode `json:"mode"`
	BypassInstance  string           `json:"bypass_instance,omitempty"`
	DefaultAction   string           `json:"default_action,omitempty"`
	DefaultTarget   string           `json:"default_target,omitempty"`
	ProbeMonitoring bool             `json:"probe_monitoring"`
	CustomSnippet   string           `json:"custom_snippet,omitempty"`
	Rules           []PortRule       `json:"rules,omitempty"`
	UpdatedAt       time.Time        `json:"updated_at"`
}

type PortGatewayConfig struct {
	Mode                string    `json:"mode"`
	GlobalStreamSnippet string    `json:"global_stream_snippet,omitempty"`
	GlobalHTTPSnippet   string    `json:"global_http_snippet,omitempty"`
	RawConfig           string    `json:"raw_config,omitempty"`
	UpdatedAt           time.Time `json:"updated_at,omitempty"`
}

type PortHoppingRule struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Enabled    bool      `json:"enabled"`
	Protocol   string    `json:"protocol"`
	StartPort  int       `json:"start_port"`
	EndPort    int       `json:"end_port"`
	TargetPort int       `json:"target_port"`
	Interface  string    `json:"interface,omitempty"`
	InstanceID string    `json:"instance_id,omitempty"`
	Backend    string    `json:"backend,omitempty"`
	Applied    bool      `json:"applied"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type MidNginxRoute struct {
	ID         string    `json:"id"`
	Domain     string    `json:"domain"`
	CertDomain string    `json:"cert_domain,omitempty"`
	HTTPPath   string    `json:"http_path,omitempty"`
	TargetType string    `json:"target_type"`
	Target     string    `json:"target,omitempty"`
	EnableWS   bool      `json:"enable_ws"`
	Enabled    bool      `json:"enabled"`
	Notes      string    `json:"notes,omitempty"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type State struct {
	Version        string            `json:"version"`
	Servers        []ServerNode      `json:"servers"`
	Instances      []Instance        `json:"instances"`
	SNIRoutes      []SNIRoute        `json:"sni_routes"`
	MidNginxRoutes []MidNginxRoute   `json:"mid_nginx_routes,omitempty"`
	PortPolicies   []PortPolicy      `json:"port_policies,omitempty"`
	PortHopping    []PortHoppingRule `json:"port_hopping,omitempty"`
	PortGateway    PortGatewayConfig `json:"port_gateway,omitempty"`
	Certificates   []Certificate     `json:"certificates"`
	Nodes          []ProxyNode       `json:"nodes"`
	Identities     []Identity        `json:"identities,omitempty"`
	Snapshots      []Snapshot        `json:"snapshots"`
	UpdatedAt      time.Time         `json:"updated_at"`
}
