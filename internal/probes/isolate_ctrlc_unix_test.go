//go:build !windows

package probes

import "syscall"

// ctrlC es pulsar Ctrl+C en la terminal de este proceso.
func ctrlC() error { return syscall.Kill(0, syscall.SIGINT) }

func enableCtrlC() error { return nil }
