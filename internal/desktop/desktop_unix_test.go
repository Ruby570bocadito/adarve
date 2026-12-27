//go:build !windows

package desktop

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestEnv(t *testing.T) {
	p := person{home: "/home/ana", name: "ana", sudo: true, cred: syscall.Credential{Uid: 999999, Gid: 999999}}
	env := p.env([]string{"HOME=/root", "USER=root", "PATH=/root/bin", "DISPLAY=:0", "XAUTHORITY=/run/x", "LANG=es_ES.UTF-8", "SUDO_COMMAND=/usr/local/bin/adarve ui"})
	for k, want := range map[string]string{"HOME": "/home/ana", "USER": "ana", "DISPLAY": ":0", "XAUTHORITY": "/run/x", "LANG": "es_ES.UTF-8",
		"XDG_RUNTIME_DIR": "/run/user/999999", "DBUS_SESSION_BUS_ADDRESS": "unix:path=/run/user/999999/bus", "SUDO_COMMAND": "", "WAYLAND_DISPLAY": ""} {
		if got := lookup(env, k); got != want {
			t.Errorf("%s = %q, quiero %q", k, got, want)
		}
	}
	if strings.Contains(lookup(env, "PATH"), "root") {
		t.Errorf("PATH de root: %q", lookup(env, "PATH"))
	}
}

// La copia que se hace con sudo no puede servir para leer un fichero de root:
// ni por un enlace, simbólico o duro, ni quedándose esperando en una tubería.
func TestReadReport(t *testing.T) {
	dir := t.TempDir()
	at := func(name string) string { return filepath.Join(dir, name) }
	if err := os.WriteFile(at("informe.html"), []byte("<p>"), 0o600); err != nil {
		t.Fatal(err)
	}
	if b, err := readReport(at("informe.html")); err != nil || string(b) != "<p>" {
		t.Errorf("%q %v", b, err)
	}
	if err := os.WriteFile(at("secreto"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, make := range map[string]func(string) error{
		"enlace.html":  func(p string) error { return os.Symlink(at("secreto"), p) },
		"duro.html":    func(p string) error { return os.Link(at("secreto"), p) },
		"tuberia.html": func(p string) error { return syscall.Mkfifo(p, 0o600) },
		"carpeta.html": func(p string) error { return os.Mkdir(p, 0o700) },
	} {
		if err := make(at(name)); err != nil {
			t.Fatal(err)
		}
		if b, err := readReport(at(name)); err == nil {
			t.Errorf("%s: ha leído %q", name, b)
		}
	}
}

// Open lanza de verdad lo que haya en PATH como xdg-open y se entera si falla.
func TestOpen(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sin sh")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("SUDO_UID", "")
	t.Setenv("DISPLAY", ":99")
	seen := filepath.Join(dir, "visto")
	fake := func(body string) {
		t.Helper()
		for _, name := range []string{"xdg-open", "open"} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
				t.Fatal(err)
			}
		}
	}
	fake(`printf %s "$1" > ` + seen)
	if path, err := Open("/x/informe.html"); err != nil || path != "/x/informe.html" {
		t.Errorf("%q %v", path, err)
	}
	if b, _ := os.ReadFile(seen); string(b) != "/x/informe.html" {
		t.Errorf("abierto: %q", b)
	}
	fake("exit 3")
	if _, err := Open("/x/informe.html"); err == nil {
		t.Error("xdg-open falla y no se dice")
	}
}
