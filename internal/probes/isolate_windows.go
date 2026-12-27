//go:build windows

package probes

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// Isolate da a la orden su propia consola, sin ventana. Con la de Adarve,
// Ctrl+C o cerrar la ventana la matarían también a ella, quizá a mitad de un
// cambio. Adarve recibe el aviso y decide: corta lo que solo lee y deja
// terminar lo demás.
func Isolate(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
}
