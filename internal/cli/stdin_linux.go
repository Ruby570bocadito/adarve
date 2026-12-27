//go:build linux

package cli

import (
	"os"

	"golang.org/x/sys/unix"
)

// discardPendingInput descarta la entrada pendiente de la terminal antes de
// hacer una pregunta (p. ej. líneas pegadas de más).
func discardPendingInput() {
	_ = unix.IoctlSetInt(int(os.Stdin.Fd()), unix.TCFLSH, unix.TCIFLUSH)
}

// isTerminal indica si f es una terminal. /dev/null también es un
// dispositivo de caracteres: por eso no basta con mirar el modo.
func isTerminal(f *os.File) bool {
	_, err := unix.IoctlGetTermios(int(f.Fd()), unix.TCGETS)
	return err == nil
}
