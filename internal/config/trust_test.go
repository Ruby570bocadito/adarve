package config

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func TestCheckAdminOnly(t *testing.T) {
	// Un fichero recién creado en la carpeta temporal es del usuario que
	// ejecuta las pruebas: solo es «de administrador» si las pruebas corren
	// como root.
	f := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(f, []byte("profile: auto\n"), 0o666); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(f, 0o666); err != nil {
			t.Fatal(err)
		}
	}
	if err := CheckAdminOnly(f, KindFile); err == nil {
		t.Error("un fichero con escritura para todos (o de un usuario) no es fiable")
	}

	sys := "/bin/sh"
	if runtime.GOOS == "windows" {
		sys = filepath.Join(os.Getenv("SystemRoot"), "System32", "kernel32.dll")
	}
	if err := CheckAdminOnly(sys, KindFile); err != nil {
		t.Errorf("%s solo lo modifican los administradores: %v", sys, err)
	}
	if err := CheckAdminOnly(filepath.Dir(sys), KindAncestor); err != nil {
		t.Errorf("%s: %v", filepath.Dir(sys), err)
	}
}

func TestTrustProblems(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("como root, la carpeta temporal ya es de root")
	}
	home := t.TempDir()
	t.Setenv("ADARVE_HOME", home)
	if err := os.WriteFile(File(), []byte("profile: auto\n"), 0o666); err != nil {
		t.Fatal(err)
	}
	probs := TrustProblems()
	var dir, file bool
	for _, p := range probs {
		dir = dir || (p.Path == home && p.Dir)
		file = file || (p.Path == File() && !p.Dir)
	}
	if !dir || !file {
		t.Errorf("un ADARVE_HOME del usuario no es fiable: %v", probs)
	}
	dst, err := Quarantine(File())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(File()); !os.IsNotExist(err) {
		t.Error("el fichero apartado no debe seguir en su sitio")
	}
	if _, err := os.Stat(dst); err != nil {
		t.Error(err)
	}
}

// Una regla propia puede llevar cambios que harden aplica con privilegios: si
// otro usuario puede cambiar la carpeta, no se puede usar.
func TestCheckRuleDir(t *testing.T) {
	mine := t.TempDir()
	if err := os.WriteFile(filepath.Join(mine, "regla.yaml"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := CheckRuleDir(mine); err == nil {
		t.Error("una carpeta temporal la puede cambiar cualquier usuario")
	}
	// No /etc/skel: en las máquinas de GitHub enlaza a carpetas con permiso para todos.
	sys := "/etc/pam.d"
	if runtime.GOOS == "windows" {
		sys = filepath.Join(os.Getenv("SystemRoot"), "System32", "drivers", "etc")
	}
	if _, err := os.Stat(sys); err != nil {
		t.Skipf("sin %s", sys)
	}
	if err := CheckRuleDir(sys); err != nil {
		t.Errorf("%s solo lo cambia un administrador: %v", sys, err)
	}
}

// Quien pueda escribir en la carpeta de datos puede dejar instantáneas, que
// rollback restauraría como administrador, o informes con los que comparar.
func TestDataProblems(t *testing.T) {
	home := t.TempDir()
	t.Setenv("ADARVE_HOME", home)
	if probs := DataProblems(); len(probs) != 0 {
		t.Errorf("sin datos no hay nada que apartar: %v", probs)
	}
	want := []string{filepath.Join(home, "snapshots"), filepath.Join(home, "reports"), filepath.Join(home, "schedule.log")}
	for _, d := range want[:2] {
		if err := os.Mkdir(d, 0o777); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(want[2], nil, 0o666); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" { // sin la umask
		for _, p := range want {
			if err := os.Chmod(p, 0o777); err != nil {
				t.Fatal(err)
			}
		}
	}
	var got []string
	for _, p := range DataProblems() {
		got = append(got, p.Path)
	}
	if !slices.Equal(got, want) {
		t.Errorf("no son de fiar %q, quiero %q", got, want)
	}
}
