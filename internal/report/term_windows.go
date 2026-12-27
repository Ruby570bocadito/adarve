//go:build windows

package report

import (
	"os"

	"golang.org/x/sys/windows"
)

// enableVT activa las secuencias ANSI en la consola de Windows 10+.
func enableVT(f *os.File) bool {
	h := windows.Handle(f.Fd())
	var mode uint32
	if err := windows.GetConsoleMode(h, &mode); err != nil {
		return false
	}
	return windows.SetConsoleMode(h, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING) == nil
}

// termWidth son las columnas en las que se puede escribir, o 0 si f no es una
// consola. Es una menos que las visibles: la consola clásica salta de línea
// al llenar la última.
func termWidth(f *os.File) int {
	var info windows.ConsoleScreenBufferInfo
	if err := windows.GetConsoleScreenBufferInfo(windows.Handle(f.Fd()), &info); err != nil {
		return 0
	}
	return int(info.Window.Right - info.Window.Left)
}
