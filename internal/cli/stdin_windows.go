//go:build windows

package cli

import (
	"os"

	"golang.org/x/sys/windows"
)

// discardPendingInput descarta lo que ya esté en el búfer de la consola
// antes de hacer una pregunta. Al pegar varios comandos a la vez, el salto
// de línea sobrante llegaba como respuesta vacía y cancelaba sin preguntar.
func discardPendingInput() {
	if h, err := windows.GetStdHandle(windows.STD_INPUT_HANDLE); err == nil {
		_ = windows.FlushConsoleInputBuffer(h)
	}
}

// isTerminal indica si f es una consola (NUL también es un dispositivo de
// caracteres: por eso no basta con mirar el modo).
func isTerminal(f *os.File) bool {
	var mode uint32
	return windows.GetConsoleMode(windows.Handle(f.Fd()), &mode) == nil
}
