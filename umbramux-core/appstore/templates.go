package appstore

import (
	"strings"

	"github.com/umbramux/umbramux/umbramux-core/config"
)

type TemplateVolumeSpec struct {
	HostSubdir string `json:"host_subdir"`
	Target     string `json:"target"`
	ReadOnly   bool   `json:"read_only,omitempty"`
}

type BuiltinTemplateDetail struct {
	AppManifest
	ImageRepo   string               `json:"image_repo"`
	ImageTag    string               `json:"image_tag"`
	Volumes     []TemplateVolumeSpec `json:"volumes,omitempty"`
	AccessNotes string               `json:"access_notes,omitempty"`
}

func BuiltinTemplates() []BuiltinTemplateDetail {
	return []BuiltinTemplateDetail{
		{
			AppManifest: AppManifest{
				Schema:          SchemaVersion,
				ID:              "openspeedtest",
				Name:            "OpenSpeedTest (HTML5 Speedtest)",
				Category:        "Diagnostics",
				Summary:         "Self-hosted HTML5 LAN and WAN network speed benchmark with zero client installation.",
				SourceID:        "builtin",
				OfficialBuiltin: true,
				Edition:         config.EditionStandard,
				Homepage:        "https://openspeedtest.com",
				Image:           "openspeedtest/latest:latest",
				WebUIPort:       3000,
				WebUIPath:       "/",
				WebUIScheme:     "http",
				Supports443:     true,
				Ports: []AppPortSpec{
					{ContainerPort: 3000, DefaultHostPort: 3000, Protocol: "tcp", WebUI: true, Path: "/", Scheme: "http"},
				},
				EnvVars: []AppEnvVar{
					{Key: "ENABLE_LETSENCRYPT", Label: "Internal Let's Encrypt", Default: "False", Description: "Keep False when routing TLS through Tab 04 mid-nginx."},
				},
				Tags: []string{"speedtest", "network", "http"},
			},
			ImageRepo:   "openspeedtest/latest",
			ImageTag:    "latest",
			AccessNotes: "Bind a 443 HTTPS subdomain or publish a host TCP port to open the HTML5 test UI.",
		},
		{
			AppManifest: AppManifest{
				Schema:          SchemaVersion,
				ID:              "filebrowser",
				Name:            "FileBrowser (Cloud Drive / Web NAS)",
				Category:        "Storage",
				Summary:         "Lightweight web file manager and personal cloud storage with persistent workspace volumes.",
				SourceID:        "builtin",
				OfficialBuiltin: true,
				Edition:         config.EditionStandard,
				Homepage:        "https://filebrowser.org",
				Image:           "filebrowser/filebrowser:v2.31.2",
				WebUIPort:       80,
				WebUIPath:       "/",
				WebUIScheme:     "http",
				Supports443:     true,
				Ports: []AppPortSpec{
					{ContainerPort: 80, DefaultHostPort: 8085, Protocol: "tcp", WebUI: true, Path: "/", Scheme: "http"},
				},
				EnvVars: []AppEnvVar{
					{Key: "PUID", Label: "User ID (PUID)", Default: "1000", Description: "Container file ownership UID."},
					{Key: "PGID", Label: "Group ID (PGID)", Default: "1000", Description: "Container file ownership GID."},
					{Key: "FB_BASEURL", Label: "Base URL Path (optional)", Default: "", Description: "Leave blank when mounted at root '/' on a dedicated subdomain."},
				},
				Tags: []string{"nas", "storage", "files", "http"},
			},
			ImageRepo: "filebrowser/filebrowser",
			ImageTag:  "v2.31.2",
			Volumes: []TemplateVolumeSpec{
				{HostSubdir: "srv", Target: "/srv"},
				{HostSubdir: "database", Target: "/database"},
				{HostSubdir: "config", Target: "/config"},
			},
			AccessNotes: "Inspect initial generated admin credentials in container Logs after first start.",
		},
		{
			AppManifest: AppManifest{
				Schema:          SchemaVersion,
				ID:              "uptime-kuma",
				Name:            "Uptime Kuma (Service Monitor)",
				Category:        "Monitoring",
				Summary:         "Real-time HTTP, TCP, DNS, and Ping status monitoring dashboard with WebSocket UI and alerts.",
				SourceID:        "builtin",
				OfficialBuiltin: true,
				Edition:         config.EditionStandard,
				Homepage:        "https://uptime.kuma.pet",
				Image:           "louislam/uptime-kuma:1",
				WebUIPort:       3001,
				WebUIPath:       "/",
				WebUIScheme:     "http",
				Supports443:     true,
				Ports: []AppPortSpec{
					{ContainerPort: 3001, DefaultHostPort: 3001, Protocol: "tcp", WebUI: true, Path: "/", Scheme: "http"},
				},
				EnvVars: []AppEnvVar{
					{Key: "TZ", Label: "Timezone", Default: "Etc/UTC", Description: "IANA timezone for monitor timestamps."},
				},
				Tags: []string{"monitoring", "websocket", "alerts"},
			},
			ImageRepo: "louislam/uptime-kuma",
			ImageTag:  "1",
			Volumes: []TemplateVolumeSpec{
				{HostSubdir: "data", Target: "/app/data"},
			},
			AccessNotes: "Tab 04 mid-nginx automatically enables WebSocket upgrades required by Uptime Kuma.",
		},
		{
			AppManifest: AppManifest{
				Schema:          SchemaVersion,
				ID:              "vlmcsd-kms",
				Name:            "vlmcsd (KMS Activation Server)",
				Category:        "Utility",
				Summary:         "Minimal C-based KMS emulator over raw TCP :1688 for isolated lab and internal network testing.",
				SourceID:        "builtin",
				OfficialBuiltin: true,
				Edition:         config.EditionStandard,
				Homepage:        "https://github.com/Wind4/vlmcsd",
				Image:           "mikolatero/vlmcsd:latest",
				WebUIPort:       0,
				WebUIPath:       "",
				WebUIScheme:     "tcp",
				Supports443:     false,
				Ports: []AppPortSpec{
					{ContainerPort: 1688, DefaultHostPort: 1688, Protocol: "tcp", WebUI: false},
				},
				EnvVars: []AppEnvVar{
					{Key: "TZ", Label: "Timezone", Default: "Etc/UTC", Description: "Container timezone."},
				},
				Tags: []string{"kms", "tcp", "non-http"},
			},
			ImageRepo:   "mikolatero/vlmcsd",
			ImageTag:    "latest",
			AccessNotes: "Non-HTTP TCP service; point KMS clients to <host-ip>:<published-port> (default 1688).",
		},
		{
			AppManifest: AppManifest{
				Schema:          SchemaVersion,
				ID:              "halo-cms",
				Name:            "Halo CMS (Website & Blog Builder)",
				Category:        "Website",
				Summary:         "Modern open-source website and blog platform with visual editor, themes, and optional external PostgreSQL/MariaDB support.",
				SourceID:        "builtin",
				OfficialBuiltin: true,
				Edition:         config.EditionStandard,
				Homepage:        "https://www.halo.run",
				Image:           "halohub/halo:2.20",
				WebUIPort:       8090,
				WebUIPath:       "/console",
				WebUIScheme:     "http",
				Supports443:     true,
				Ports: []AppPortSpec{
					{ContainerPort: 8090, DefaultHostPort: 8090, Protocol: "tcp", WebUI: true, Path: "/console", Scheme: "http"},
				},
				EnvVars: []AppEnvVar{
					{Key: "HALO_EXTERNAL_URL", Label: "External Site URL", Default: "", Description: "Auto-filled with https://<domain> when bound to port 443."},
					{Key: "JVM_OPTS", Label: "JVM Memory Options", Default: "-Xmx256m -Xms128m", Description: "Memory limits for low-RAM VPS instances."},
					{Key: "TZ", Label: "Timezone", Default: "Etc/UTC", Description: "Site timezone."},
				},
				RequiredModules: []string{},
				Tags:            []string{"cms", "blog", "website", "http"},
			},
			ImageRepo: "halohub/halo",
			ImageTag:  "2.20",
			Volumes: []TemplateVolumeSpec{
				{HostSubdir: "halo2", Target: "/root/.halo2"},
			},
			AccessNotes: "Runs out-of-the-box with embedded H2 storage; open /console to complete initial site setup. Supplement MariaDB/PostgreSQL in Sub-tab 3 for external DB setups.",
		},
	}
}

func LookupBuiltinTemplate(id string) (BuiltinTemplateDetail, bool) {
	want := strings.ToLower(strings.TrimSpace(id))
	for _, tpl := range BuiltinTemplates() {
		if tpl.ID == want {
			return tpl, true
		}
	}
	return BuiltinTemplateDetail{}, false
}
