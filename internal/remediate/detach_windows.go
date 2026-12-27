//go:build windows

package remediate

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// detach crea el proceso sin consola, en su propio grupo y fuera del objeto
// de trabajo de la sesión, para que sobreviva al cierre de la ventana y a la
// desconexión de RDP o de SSH. sshd mete cada sesión en un objeto de trabajo
// que mata todos sus procesos al cerrarse, pero deja salir de él a quien lo
// pide. Si el objeto no lo permite, el proceso no arranca: mejor eso que un
// dead-man switch que muere con la sesión que tenía que vigilar.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP | windows.CREATE_BREAKAWAY_FROM_JOB,
	}
}
