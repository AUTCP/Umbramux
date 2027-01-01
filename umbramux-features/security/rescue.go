package security

import "github.com/umbramux/umbramux/umbramux-core/backup"

type (
	StackDiskEntry   = backup.StackDiskEntry
	DiskRescueReport = backup.DiskRescueReport
)

func ScanDiskLayout(dataDir string) DiskRescueReport {
	return backup.ScanDiskLayout(dataDir)
}
