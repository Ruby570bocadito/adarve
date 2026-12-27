package desktop

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestWrite(t *testing.T) {
	home := t.TempDir()
	for _, k := range []string{"HOME", "TEMP", "TMP"} {
		t.Setenv(k, home)
	}
	t.Setenv("SUDO_UID", "")
	path, err := Write("adarve-consola.html", []byte("hola"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil || string(b) != "hola" {
		t.Errorf("contenido: %q %v", b, err)
	}
	name := filepath.Base(path)
	if !strings.HasPrefix(name, "adarve-consola-") || filepath.Ext(name) != ".html" || !strings.EqualFold(filepath.Dir(path), home) {
		t.Errorf("ruta: %s", path)
	}
	if fi, err := os.Stat(path); err != nil || runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf("solo para su dueño: %v %v", fi.Mode(), err)
	}
	if again, err := Write("adarve-consola.html", nil); err != nil || again == path {
		t.Errorf("cada vez, otro nombre: %s %v", again, err)
	}
}

// La carpeta puede ser de alguien sin privilegios y Adarve, root: ni se pisa un
// fichero ni se sigue un enlace que haya puesto ahí.
func TestWriteInTouchesNothingElse(t *testing.T) {
	dir, victim := t.TempDir(), filepath.Join(t.TempDir(), "ajeno")
	if err := os.WriteFile(victim, []byte("ajeno"), 0o600); err != nil {
		t.Fatal(err)
	}
	none := func(*os.File) error { return nil }
	if err := os.WriteFile(filepath.Join(dir, "a"), []byte("antes"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := writeIn(dir, "a", []byte("x"), none); err == nil {
		t.Error("ha pisado un fichero que ya existía")
	}
	if err := os.Symlink(victim, filepath.Join(dir, "b")); err == nil { // en Windows hacen falta permisos
		if _, err := writeIn(dir, "b", []byte("x"), none); err == nil {
			t.Error("ha seguido un enlace")
		}
	}
	if b, _ := os.ReadFile(victim); string(b) != "ajeno" {
		t.Errorf("el fichero ajeno: %q", b)
	}
	// Si no se puede entregar a su dueño, no se queda ahí.
	if _, err := writeIn(dir, "c", []byte("x"), func(*os.File) error { return os.ErrPermission }); err == nil {
		t.Error("sin error")
	}
	if _, err := os.Lstat(filepath.Join(dir, "c")); !os.IsNotExist(err) {
		t.Errorf("queda el fichero a medias: %v", err)
	}
}
