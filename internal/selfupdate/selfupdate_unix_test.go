//go:build unix

package selfupdate

import (
	"os"
	"syscall"
	"testing"
)

// Actualizar como root con una umask restrictiva no deja Adarve inservible
// para los demás usuarios.
func TestReplaceIgnoresUmask(t *testing.T) {
	exe, newBin := fakeInstall(t)
	t.Setenv("ADARVE_TEST_VERSION", "9.9.9")
	defer syscall.Umask(syscall.Umask(0o077))
	if err := replace(exe, newBin, "v9.9.9"); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(exe); err != nil || fi.Mode().Perm() != 0o755 {
		t.Errorf("permisos %v, se esperaba 0755 (%v)", fi.Mode(), err)
	}
}
