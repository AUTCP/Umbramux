//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
)

func execChild(binPath string, args []string) {
	cmd := exec.Command(binPath, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			os.Exit(exitErr.ExitCode())
		}
		fmt.Fprintf(os.Stderr, "[Umbramux] failed to execute %s: %v\n", binPath, err)
		os.Exit(1)
	}
}
