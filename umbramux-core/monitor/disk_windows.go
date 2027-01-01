//go:build windows

package monitor

import (
	"syscall"
	"unsafe"
)

func readDiskUsage(path string) (total, used uint64) {
	if path == "" {
		path = `C:\`
	}
	k32 := syscall.NewLazyDLL("kernel32.dll")
	proc := k32.NewProc("GetDiskFreeSpaceExW")
	ptr, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, 0
	}
	var freeAvail, totalBytes, totalFree uint64
	r1, _, _ := proc.Call(
		uintptr(unsafe.Pointer(ptr)),
		uintptr(unsafe.Pointer(&freeAvail)),
		uintptr(unsafe.Pointer(&totalBytes)),
		uintptr(unsafe.Pointer(&totalFree)),
	)
	if r1 == 0 {
		return 0, 0
	}
	if totalBytes >= totalFree {
		return totalBytes, totalBytes - totalFree
	}
	return totalBytes, 0
}
