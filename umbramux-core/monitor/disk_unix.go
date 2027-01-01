//go:build !windows

package monitor

import "syscall"

func readDiskUsage(path string) (total, used uint64) {
	if path == "" {
		path = "/"
	}
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, 0
	}
	bsize := uint64(st.Bsize)
	total = st.Blocks * bsize
	free := st.Bfree * bsize
	if total >= free {
		used = total - free
	}
	return total, used
}
