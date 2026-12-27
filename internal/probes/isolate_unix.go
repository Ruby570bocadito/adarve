//go:build !windows

package probes

import (
	"os/exec"
	"syscall"
)

// Isolate saca la orden de la sesión de la terminal. Dentro de ella, Ctrl+C o
// perder la conexión la matarían también, quizá a mitad de un cambio. Adarve
// recibe el aviso y decide: corta lo que solo lee y deja terminar lo demás.
func Isolate(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
