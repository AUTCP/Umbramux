package appstore

import (
	"fmt"
	"net"
	"net/url"
	"strings"

	"github.com/umbramux/umbramux/umbramux-core/config"
)

const (
	SchemaVersion            = "umbramux-app/v1"
	CurrentDisclaimerVersion = "2026-12-v1"

	FormatUmbramuxV1 = "umbramux-v1"
	FormatCasaOSV1   = "casaos-v1"
	FormatComposeURL = "compose-url"
)

type DisclaimerSpec struct {
	Version string   `json:"version"`
	Title   string   `json:"title"`
	Summary string   `json:"summary"`
	Points  []string `json:"points"`
}

type AppEnvVar struct {
	Key         string `json:"key"`
	Label       string `json:"label,omitempty"`
	Default     string `json:"default,omitempty"`
	Required    bool   `json:"required,omitempty"`
	Secret      bool   `json:"secret,omitempty"`
	Description string `json:"description,omitempty"`
}

type AppPortSpec struct {
	ContainerPort   int    `json:"container_port"`
	DefaultHostPort int    `json:"default_host_port,omitempty"`
	Protocol        string `json:"protocol,omitempty"`
	WebUI           bool   `json:"web_ui,omitempty"`
	Path            string `json:"path,omitempty"`
	Scheme          string `json:"scheme,omitempty"`
}

type AppManifest struct {
	Schema          string        `json:"schema"`
	ID              string        `json:"id"`
	Name            string        `json:"name"`
	Category        string        `json:"category"`
	Summary         string        `json:"summary"`
	Icon            string        `json:"icon,omitempty"`
	SourceID        string        `json:"source_id,omitempty"`
	OfficialBuiltin bool          `json:"official_builtin,omitempty"`
	Edition         string        `json:"edition"`
	Homepage        string        `json:"homepage,omitempty"`
	Image           string        `json:"image,omitempty"`
	PrimaryService  string        `json:"primary_service,omitempty"`
	ComposeYAML     string        `json:"compose_yaml,omitempty"`
	WebUIPort       int           `json:"web_ui_port,omitempty"`
	WebUIPath       string        `json:"web_ui_path,omitempty"`
	WebUIScheme     string        `json:"web_ui_scheme,omitempty"`
	Supports443     bool          `json:"supports_443,omitempty"`
	EnvVars         []AppEnvVar   `json:"env_vars,omitempty"`
	Ports           []AppPortSpec `json:"ports,omitempty"`
	RequiredModules []string      `json:"required_modules,omitempty"`
	Tags            []string      `json:"tags,omitempty"`
}

func ThirdPartyDisclaimer() DisclaimerSpec {
	return DisclaimerSpec{
		Version: CurrentDisclaimerVersion,
		Title:   "Third-Party App Store Security & Liability Notice",
		Summary: "External third-party app stores and custom Docker Compose URLs are maintained independently by outside authors and are disabled by default.",
		Points: []string{
			"Third-party applications and container images have NOT undergone Umbramux code auditing or security review.",
			"External templates may contain bugs, breaking updates, outdated images, or elevated container privileges.",
			"Umbramux is not affiliated with third-party store maintainers and assumes no responsibility or liability for issues caused by external apps.",
			"Always inspect the Compose static permission scan report (privileged mode, docker.sock, host mounts, network_mode: host) before deploying.",
		},
	}
}

func DefaultPresetSources() []config.AppStoreSource {
	return []config.AppStoreSource{
		{
			ID:          "casaos-official",
			Name:        "CasaOS Official AppStore (Optional Preset)",
			URL:         "https://github.com/IceWhaleTech/CasaOS-AppStore",
			Format:      FormatCasaOSV1,
			Description: "Community CasaOS Docker Compose catalog (disabled by default; unreviewed external source).",
			Builtin:     true,
			Enabled:     false,
		},
		{
			ID:          "bigbear-casaos",
			Name:        "BigBearCasaOS Community Store (Optional Preset)",
			URL:         "https://github.com/bigbeartechworld/big-bear-casaos",
			Format:      FormatCasaOSV1,
			Description: "Extended self-hosted community CasaOS catalog (disabled by default; unreviewed external source).",
			Builtin:     true,
			Enabled:     false,
		},
		{
			ID:          "awesome-compose",
			Name:        "Docker Awesome Compose Samples (Optional Preset)",
			URL:         "https://github.com/docker/awesome-compose",
			Format:      FormatComposeURL,
			Description: "Reference multi-container Docker Compose examples (disabled by default; review before running).",
			Builtin:     true,
			Enabled:     false,
		},
	}
}

func MergeSources(saved []config.AppStoreSource) []config.AppStoreSource {
	presets := DefaultPresetSources()
	savedByID := make(map[string]config.AppStoreSource, len(saved))
	for _, s := range saved {
		id := normalizeSourceID(s.ID)
		if id != "" {
			savedByID[id] = s
		}
	}
	out := make([]config.AppStoreSource, 0, len(presets)+len(saved))
	seen := make(map[string]bool, len(presets)+len(saved))
	for _, p := range presets {
		item := p
		if s, ok := savedByID[p.ID]; ok {
			item.Enabled = s.Enabled
		}
		out = append(out, item)
		seen[p.ID] = true
	}
	for _, s := range saved {
		id := normalizeSourceID(s.ID)
		if id == "" || seen[id] {
			continue
		}
		s.ID = id
		s.Builtin = false
		if s.Format == "" {
			s.Format = FormatCasaOSV1
		}
		out = append(out, s)
		seen[id] = true
	}
	return out
}

func HasEnabledSource(sources []config.AppStoreSource) bool {
	for _, s := range sources {
		if s.Enabled {
			return true
		}
	}
	return false
}

func SanitizeSources(input []config.AppStoreSource) ([]config.AppStoreSource, error) {
	presets := DefaultPresetSources()
	presetMap := make(map[string]config.AppStoreSource, len(presets))
	for _, p := range presets {
		presetMap[p.ID] = p
	}
	seen := make(map[string]bool, len(input))
	cleaned := make([]config.AppStoreSource, 0, len(input))
	for _, raw := range input {
		id := normalizeSourceID(raw.ID)
		if id == "" {
			return nil, fmt.Errorf("app store source id is required")
		}
		if seen[id] {
			continue
		}
		if preset, isPreset := presetMap[id]; isPreset {
			preset.Enabled = raw.Enabled
			cleaned = append(cleaned, preset)
			seen[id] = true
			continue
		}
		normURL, err := ValidateSourceURL(raw.URL)
		if err != nil {
			return nil, fmt.Errorf("source %q: %w", id, err)
		}
		name := strings.TrimSpace(raw.Name)
		if name == "" {
			name = id
		}
		if len(name) > 80 {
			name = name[:80]
		}
		format := normalizeFormat(raw.Format)
		desc := strings.TrimSpace(raw.Description)
		if len(desc) > 240 {
			desc = desc[:240]
		}
		cleaned = append(cleaned, config.AppStoreSource{
			ID:          id,
			Name:        name,
			URL:         normURL,
			Format:      format,
			Description: desc,
			Builtin:     false,
			Enabled:     raw.Enabled,
		})
		seen[id] = true
	}
	return MergeSources(cleaned), nil
}

func normalizeSourceID(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	out := strings.Trim(b.String(), "-_")
	if len(out) > 48 {
		out = out[:48]
	}
	return out
}

func normalizeFormat(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case FormatUmbramuxV1:
		return FormatUmbramuxV1
	case FormatComposeURL:
		return FormatComposeURL
	default:
		return FormatCasaOSV1
	}
}

func ValidateSourceURL(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", fmt.Errorf("source URL is required")
	}
	if len(s) > 512 || strings.ContainsAny(s, " \t\r\n") {
		return "", fmt.Errorf("invalid source URL format")
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", fmt.Errorf("parse source URL: %w", err)
	}
	if !strings.EqualFold(u.Scheme, "https") {
		return "", fmt.Errorf("source URL must use https://")
	}
	if u.User != nil {
		return "", fmt.Errorf("source URL must not embed credentials")
	}
	host := strings.ToLower(strings.TrimSpace(u.Hostname()))
	if host == "" {
		return "", fmt.Errorf("source URL must include a hostname")
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") ||
		strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return "", fmt.Errorf("local or internal hostnames are not allowed as external store URLs")
	}
	if ip := net.ParseIP(host); ip != nil {
		if isBlockedSourceIP(ip) {
			return "", fmt.Errorf("private, loopback, or link-local IP addresses are not allowed")
		}
	}
	return u.String(), nil
}

func isBlockedSourceIP(ip net.IP) bool {
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return true
	}
	if ip4 := ip.To4(); ip4 != nil {
		if ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127 {
			return true
		}
		if ip4[0] == 0 {
			return true
		}
	}
	return false
}
