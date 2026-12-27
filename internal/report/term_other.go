//go:build !windows

package report

import (
	"os"

	"golang.org/x/sys/unix"
)

func enableVT(*os.File) bool { return true }

// termWidth son las columnas en las que se puede escribir, o 0 si f no es una
// terminal.
func termWidth(f *os.File) int {
	ws, err := unix.IoctlGetWinsize(int(f.Fd()), unix.TIOCGWINSZ)
	if err != nil {
		return 0
	}
	return int(ws.Col)
}
