package version

import "github.com/umbramux/umbramux/pkg/contract"

const (
	Master          = contract.Master
	BuildDate       = contract.BuildDate
	ContractVersion = contract.ContractVersion
)

type (
	ComponentVersion  = contract.ComponentVersion
	ComponentManifest = contract.ComponentManifest
	ReleaseManifest   = contract.ReleaseManifest
	Manifest          = contract.Manifest
)

func DisplayVersion() string {
	return contract.DisplayVersion()
}

func Components() []ComponentVersion {
	return contract.Components()
}

func GetManifest() Manifest {
	return contract.GetManifest()
}

func DefaultReleaseManifest(arch string) ReleaseManifest {
	return contract.DefaultReleaseManifest(arch)
}

func FormatTable(lang string) string {
	return contract.FormatTable(lang)
}
