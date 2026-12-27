//go:build windows

package probes

import "golang.org/x/sys/windows"

// ctrlC es pulsar Ctrl+C en la consola de este proceso. Quien lo ha lanzado
// puede haberlo desactivado (Git Bash lo hace) y eso se hereda: se reactiva.
func ctrlC() error { return windows.GenerateConsoleCtrlEvent(windows.CTRL_C_EVENT, 0) }

func enableCtrlC() error {
	ok, _, err := windows.NewLazySystemDLL("kernel32.dll").NewProc("SetConsoleCtrlHandler").Call(0, 0)
	if ok == 0 {
		return err
	}
	return nil
}
