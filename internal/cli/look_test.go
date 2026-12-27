package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Ruby570bocadito/adarve/internal/ui"
)

// La consola abre casi siempre en otro puerto: el diseño elegido lo recuerda
// Adarve, y un fichero estropeado no impide abrirla.
func TestLookIsRemembered(t *testing.T) {
	home := t.TempDir()
	t.Setenv("ADARVE_HOME", home)
	if l := loadLook(); l != (ui.Look{}) {
		t.Errorf("sin elegir nada = %+v", l)
	}
	for _, want := range []ui.Look{{Design: "plano", Theme: "dark"}, {Design: "parte", Theme: "auto"}} {
		if err := saveLook(want); err != nil {
			t.Fatal(err)
		}
		if got := loadLook(); got != want {
			t.Errorf("se recuerda %+v, quiero %+v", got, want)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(home, ".consola-*")); len(left) > 0 {
		t.Errorf("quedan ficheros a medias: %v", left)
	}
	if err := os.WriteFile(filepath.Join(home, "consola.json"), []byte(`{"design":"plano",`), 0o600); err != nil {
		t.Fatal(err)
	}
	if l := loadLook(); l != (ui.Look{}) {
		t.Errorf("con el fichero estropeado = %+v", l)
	}
}
