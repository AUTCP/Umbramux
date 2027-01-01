package contract

import "fmt"

const Master = "1.0.0"

const BuildDate = "20270101"

const ContractVersion = "1"

const (
	CompUmbramuxUI       = "umbramux-ui"
	CompUmbramuxCore     = "umbramux-core"
	CompUmbramuxFeatures = "umbramux-features"
)

const (
	KindUIProduct   = "ui-product"
	KindCoreService = "core-service"
	KindFeaturePack = "feature-pack"
)

const (
	BinLauncher = "umbramux"
	BinUI       = "um-ui"
	BinCore     = "umbramux-core"
	BinPortd    = "umbramux-portd"
	BinFeatures = "umbramux-features"
)

func DisplayVersion() string {
	return fmt.Sprintf("v%s (%s)", Master, BuildDate)
}

type ComponentVersion struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	BuildDate   string `json:"build_date"`
	Stage       string `json:"stage"`
	RepoPath    string `json:"repo_path"`
	InstallPath string `json:"install_path"`
	Scope       string `json:"scope"`
	UpdatedFor  string `json:"updated_for"`
}

type ComponentManifest struct {
	ID              string            `json:"id"`
	Version         string            `json:"version"`
	BuildDate       string            `json:"build_date"`
	ContractVersion string            `json:"contract_version"`
	Kind            string            `json:"kind"`
	InstallPath     string            `json:"install_path"`
	Entrypoints     []string          `json:"entrypoints,omitempty"`
	FileHashes      map[string]string `json:"file_hashes,omitempty"`
	SHA256          string            `json:"sha256,omitempty"`
}

type ReleaseManifest struct {
	Product         string              `json:"product"`
	Version         string              `json:"version"`
	BuildDate       string              `json:"build_date"`
	ContractVersion string              `json:"contract_version"`
	Arch            string              `json:"arch,omitempty"`
	Components      []ComponentManifest `json:"components"`
}

type Manifest struct {
	App             string             `json:"app"`
	Master          string             `json:"master_version"`
	BuildDate       string             `json:"build_date"`
	Display         string             `json:"display_version"`
	ContractVersion string             `json:"contract_version"`
	Components      []ComponentVersion `json:"components"`
}

func Components() []ComponentVersion {
	return []ComponentVersion{
		{
			ID:          CompUmbramuxUI,
			Name:        "UI Product Shell (Web UI Deck, Interactive Console & Installer)",
			Version:     Master,
			BuildDate:   BuildDate,
			Stage:       "beta",
			RepoPath:    "/",
			InstallPath: "/opt/umbramux/components/umbramux-ui",
			Scope:       "Monochrome Web UI deck, interactive 9-category SSH console, zero-dep rescue CLI, install.sh and unified launcher",
			UpdatedFor:  Master,
		},
		{
			ID:          CompUmbramuxCore,
			Name:        "System Core (Host L4 Port Router, Docker Orchestrator & Proxy Engine)",
			Version:     Master,
			BuildDate:   BuildDate,
			Stage:       "stable",
			RepoPath:    "umbramux-core/",
			InstallPath: "/opt/umbramux/components/umbramux-core",
			Scope:       "Host Go L4 outer router, 1-to-1 domain lock, debugger, mid-nginx, NAT hopping, Docker orchestrator, 31 modules, kernel supplement & mirror engine, appstore security scanner, proxy builder & templates, web stacks, TLS certs, identities, escape hatch and core API",
			UpdatedFor:  Master,
		},
		{
			ID:          CompUmbramuxFeatures,
			Name:        "Companion Features (Exposure Risk Scorer, TCP BBR & Network Diagnostics)",
			Version:     Master,
			BuildDate:   BuildDate,
			Stage:       "stable",
			RepoPath:    "umbramux-features/",
			InstallPath: "/opt/umbramux/components/umbramux-features",
			Scope:       "6-dimension exposure risk scorer & hardening (inspired by RPRX & XTLS community), TCP BBR tuning, config Doctor, IP quality, streaming unlocks, external probes and local wall-check",
			UpdatedFor:  Master,
		},
	}
}

func GetManifest() Manifest {
	return Manifest{
		App:             "Umbramux",
		Master:          Master,
		BuildDate:       BuildDate,
		Display:         DisplayVersion(),
		ContractVersion: ContractVersion,
		Components:      Components(),
	}
}

func DefaultReleaseManifest(arch string) ReleaseManifest {
	return ReleaseManifest{
		Product:         "Umbramux",
		Version:         Master,
		BuildDate:       BuildDate,
		ContractVersion: ContractVersion,
		Arch:            arch,
		Components: []ComponentManifest{
			{
				ID:              CompUmbramuxUI,
				Version:         Master,
				BuildDate:       BuildDate,
				ContractVersion: ContractVersion,
				Kind:            KindUIProduct,
				InstallPath:     "/opt/umbramux/components/umbramux-ui",
				Entrypoints:     []string{BinUI, "assets/index.html"},
			},
			{
				ID:              CompUmbramuxCore,
				Version:         Master,
				BuildDate:       BuildDate,
				ContractVersion: ContractVersion,
				Kind:            KindCoreService,
				InstallPath:     "/opt/umbramux/components/umbramux-core",
				Entrypoints:     []string{BinCore, BinPortd},
			},
			{
				ID:              CompUmbramuxFeatures,
				Version:         Master,
				BuildDate:       BuildDate,
				ContractVersion: ContractVersion,
				Kind:            KindFeaturePack,
				InstallPath:     "/opt/umbramux/components/umbramux-features",
				Entrypoints:     []string{BinFeatures},
			},
		},
	}
}

func FormatTable(_ string) string {
	out := fmt.Sprintf("Umbramux Release: %s [Contract v%s]\n", DisplayVersion(), ContractVersion)
	out += "------------------------------------------------------------------------\n"
	out += fmt.Sprintf("  %-18s %-10s %-10s %-8s %s\n", "COMPONENT", "VERSION", "DATE", "STAGE", "ROLE")
	out += "------------------------------------------------------------------------\n"
	for _, c := range Components() {
		out += fmt.Sprintf("  %-18s %-10s %-10s %-8s %s\n", c.ID, "v"+c.Version, c.BuildDate, c.Stage, c.Name)
	}
	out += "------------------------------------------------------------------------\n"
	return out
}
