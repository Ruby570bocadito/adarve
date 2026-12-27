//go:build windows

package desktop

import (
	"os"
	"os/exec"

	"github.com/Ruby570bocadito/adarve/internal/sysdir"
)

func write(name string, content []byte) (string, error) {
	return writeIn(os.TempDir(), name, content, func(*os.File) error { return nil })
}

// Open abre path en el navegador. Devuelve el fichero que ha abierto: aquí,
// siempre el mismo.
func Open(path string) (string, error) {
	return path, start(exec.Command(sysdir.System32("rundll32.exe"), "url.dll,FileProtocolHandler", path))
}
