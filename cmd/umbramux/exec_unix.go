//go:build !windows

package main

import (
	"fmt"
	"os"
	"syscall"
)

func execChild(binPath string, args []string) {
	argv := make([]string, 0, len(args)+1)
	argv = append(argv, binPath)
	argv = append(argv, args...)
	if err := syscall.Exec(binPath, argv, os.Environ()); err != nil {
		fmt.Fprintf(os.Stderr, "[Umbramux] failed to execute %s: %v\n", binPath, err)
		os.Exit(1)
	}
}
