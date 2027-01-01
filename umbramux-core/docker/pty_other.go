//go:build !linux

package docker

import (
	"io"
	"os/exec"
)

type pipePTYHandle struct {
	stdin  io.WriteCloser
	stdout io.ReadCloser
}

func (h *pipePTYHandle) Read(p []byte) (int, error) {
	return h.stdout.Read(p)
}

func (h *pipePTYHandle) Write(p []byte) (int, error) {
	return h.stdin.Write(p)
}

func (h *pipePTYHandle) Resize(_, _ int) error {
	return nil
}

func (h *pipePTYHandle) Close() error {
	_ = h.stdin.Close()
	return h.stdout.Close()
}

func (h *pipePTYHandle) IsPTY() bool {
	return false
}

func startShellProcess(cmd *exec.Cmd, _, _ int) (ptyHandle, error) {
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	pr, pw := io.Pipe()
	cmd.Stdout = pw
	cmd.Stderr = pw
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		_ = pr.Close()
		_ = pw.Close()
		return nil, err
	}
	go func() {
		_ = cmd.Wait()
		_ = pw.Close()
	}()
	return &pipePTYHandle{stdin: stdin, stdout: pr}, nil
}

func platformSupportsPTY() bool {
	return false
}
