//go:build linux

package surface

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/Ruby570bocadito/adarve/internal/platform"
)

// Un dpkg instalado en Fedora no conoce ningún paquete: preguntarle marcaría
// todo el sistema como «fuera de los paquetes».
func TestPackageOwnersFollowDistro(t *testing.T) {
	if !hasTool("dpkg-query") || hasTool("rpm") {
		t.Skip("necesita dpkg y que no haya rpm")
	}
	old := platform.PackageManager
	t.Cleanup(func() { platform.PackageManager = old })
	paths := []string{"/usr/bin/dpkg"}
	platform.PackageManager = func() string { return "dpkg" }
	if got := packageOwners(context.Background(), paths); got["/usr/bin/dpkg"] != "dpkg" {
		t.Fatalf("en Debian: %v", got)
	}
	platform.PackageManager = func() string { return "rpm" }
	if got := packageOwners(context.Background(), paths); got != nil {
		t.Errorf("en una distribución de RPM sin rpm no hay dato: %v", got)
	}
}

// start arranca un proceso que espera a que acabe la prueba.
func start(t *testing.T, cmd *exec.Cmd) int {
	t.Helper()
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Skipf("no se puede crear el proceso de prueba: %v", err)
	}
	t.Cleanup(func() { in.Close(); _ = cmd.Wait() })
	if _, err := io.ReadFull(out, make([]byte, 2)); err != nil { // "ok": ya ejecuta sh
		t.Fatal(err)
	}
	return cmd.Process.Pid
}

const waitScript = "echo ok; read x"

// Un servicio con PrivateTmp o ProtectSystem tiene su propio espacio de
// montaje, pero la misma raíz: sus programas son los del equipo.
func TestExePathSandboxed(t *testing.T) {
	plain, _ := exePath(start(t, exec.Command("/bin/sh", "-c", waitScript)))
	if plain == "" {
		t.Fatal("un proceso normal tiene ruta")
	}
	box := exec.Command("/bin/sh", "-c", waitScript)
	box.SysProcAttr = &syscall.SysProcAttr{
		Cloneflags:  syscall.CLONE_NEWUSER | syscall.CLONE_NEWNS,
		UidMappings: []syscall.SysProcIDMap{{ContainerID: os.Getuid(), HostID: os.Getuid(), Size: 1}},
		GidMappings: []syscall.SysProcIDMap{{ContainerID: os.Getgid(), HostID: os.Getgid(), Size: 1}},
	}
	if got, deleted := exePath(start(t, box)); got != plain || deleted {
		t.Errorf("con espacio de montaje propio: %q (borrado %v), quiero %q", got, deleted, plain)
	}
}

// Un programa que se borra después de arrancarlo se señala: lo que diga el
// paquete del fichero del disco no habla de lo que se está ejecutando.
func TestDeletedExecutable(t *testing.T) {
	sh, err := os.ReadFile("/bin/sh")
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(t.TempDir(), "servidor")
	if err := os.WriteFile(bin, sh, 0o700); err != nil {
		t.Fatal(err)
	}
	pid := start(t, exec.Command(bin, "-c", waitScript))
	if err := os.Remove(bin); err != nil {
		t.Fatal(err)
	}
	inv := Inventory{Listeners: []Listener{{Proto: "tcp", Port: 8080, Scope: ScopeNetwork, PID: pid, Process: "servidor"}}}
	collectPackages(context.Background(), &inv)
	if l := inv.Listeners[0]; l.Path != bin {
		t.Errorf("ruta: %q", l.Path)
	}
	if len(inv.Notes) != 1 || !strings.Contains(inv.Notes[0], "ya no está en el disco: servidor (8080/tcp)") {
		t.Errorf("notas: %q", inv.Notes)
	}
}

// Si la comprobación de los paquetes no llega a hacerse, no puede quedar como
// que todo coincide.
func TestModifiedFilesFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if !usesDpkg() && !usesRPM() {
		t.Skip("sin dpkg ni rpm")
	}
	if _, err := modifiedFiles(ctx, map[string]string{"/bin/sh": "dash"}); err == nil {
		t.Error("dpkg --verify no se ha ejecutado: debe dar error")
	}
}

// Con la activación por socket, systemd y el servicio comparten el socket:
// quien atiende es el servicio.
func TestSocketOwnerIsTheService(t *testing.T) {
	owners := map[string]int{}
	for _, pid := range []int{1, 812, 813} {
		addOwner(owners, "4242", pid)
	}
	addOwner(owners, "5353", 1)
	if owners["4242"] != 812 || owners["5353"] != 1 {
		t.Errorf("dueños: %v", owners)
	}
}
