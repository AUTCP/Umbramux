//go:build linux

package docker

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"unsafe"
)

const (
	ioctlTIOCGPTN   = uintptr(0x80045430)
	ioctlTIOCSPTLCK = uintptr(0x40045431)
	ioctlTIOCSWINSZ = uintptr(0x5414)
)

type linuxWinsize struct {
	Rows uint16
	Cols uint16
	X    uint16
	Y    uint16
}

type linuxPTYHandle struct {
	master *os.File
}

func (h *linuxPTYHandle) Read(p []byte) (int, error) {
	return h.master.Read(p)
}

func (h *linuxPTYHandle) Write(p []byte) (int, error) {
	return h.master.Write(p)
}

func (h *linuxPTYHandle) Resize(cols, rows int) error {
	return setLinuxPTYSize(h.master, cols, rows)
}

func (h *linuxPTYHandle) Close() error {
	return h.master.Close()
}

func (h *linuxPTYHandle) IsPTY() bool {
	return true
}

func setLinuxPTYSize(f *os.File, cols, rows int) error {
	if cols < 20 {
		cols = 80
	}
	if cols > 400 {
		cols = 400
	}
	if rows < 5 {
		rows = 24
	}
	if rows > 160 {
		rows = 160
	}
	ws := linuxWinsize{Rows: uint16(rows), Cols: uint16(cols)}
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), ioctlTIOCSWINSZ, uintptr(unsafe.Pointer(&ws)))
	if errno != 0 {
		return errno
	}
	return nil
}

func startShellProcess(cmd *exec.Cmd, cols, rows int) (ptyHandle, error) {
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("open /dev/ptmx: %w", err)
	}
	var unlock int32
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, master.Fd(), ioctlTIOCSPTLCK, uintptr(unsafe.Pointer(&unlock))); errno != 0 {
		_ = master.Close()
		return nil, fmt.Errorf("unlock pty slave: %w", errno)
	}
	var ptyNum uint32
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, master.Fd(), ioctlTIOCGPTN, uintptr(unsafe.Pointer(&ptyNum))); errno != 0 {
		_ = master.Close()
		return nil, fmt.Errorf("query pty slave index: %w", errno)
	}
	slavePath := fmt.Sprintf("/dev/pts/%d", ptyNum)
	slave, err := os.OpenFile(slavePath, os.O_RDWR|syscall.O_NOCTTY|syscall.O_CLOEXEC, 0)
	if err != nil {
		_ = master.Close()
		return nil, fmt.Errorf("open %s: %w", slavePath, err)
	}
	_ = setLinuxPTYSize(master, cols, rows)
	cmd.Stdin = slave
	cmd.Stdout = slave
	cmd.Stderr = slave
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setsid:  true,
		Setctty: true,
		Ctty:    0,
	}
	if err := cmd.Start(); err != nil {
		_ = slave.Close()
		_ = master.Close()
		return nil, err
	}
	_ = slave.Close()
	return &linuxPTYHandle{master: master}, nil
}

func platformSupportsPTY() bool {
	return true
}
