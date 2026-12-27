package remediate

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Ruby570bocadito/adarve/internal/engine"
	"github.com/Ruby570bocadito/adarve/pkg/rule"
)

// Con privilegios, un cambio que pudo tocar otro usuario no se lee: rollback
// escribiría los valores que él quisiera.
func TestStoreTrust(t *testing.T) {
	s := &Store{Dir: t.TempDir()}
	m := s.NewManifest("h", "p", "v", 1)
	if err := m.Save(); err != nil {
		t.Fatal(err)
	}
	var asked []string
	s.Trust = func(dir string) error { asked = append(asked, dir); return errors.New("es de ana") }
	refused := func(what string, err error) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), "es de ana") || !strings.Contains(err.Error(), "adarve init") {
			t.Errorf("%s: %v", what, err)
		}
	}
	_, err := s.Load(m.ID)
	refused("Load", err)
	_, err = s.List()
	refused("List", err)
	_, err = s.Latest()
	refused("Latest", err)
	if want := []string{filepath.Join(s.Dir, m.ID), s.Dir, s.Dir}; !reflect.DeepEqual(asked, want) {
		t.Errorf("se comprueba %q, quiero %q", asked, want)
	}
	// El dead-man switch no lo da por terminado: sigue armado.
	if done, err := RunDeadman(context.Background(), s, m.ID, 0); done || err == nil {
		t.Errorf("dead-man: done=%v err=%v", done, err)
	}
	if _, err := s.Load("chg-20261015-193000"); !errors.Is(err, ErrNoChange) {
		t.Errorf("un cambio que no existe: %v", err)
	}
	s.Trust = func(string) error { return nil }
	if all, err := s.List(); err != nil || len(all) != 1 {
		t.Errorf("fiable: %d cambios, %v", len(all), err)
	}
}

// Si rollback no se fuera a fiar de la instantánea, harden no cambia nada: no
// habría forma de volver atrás.
func TestUntrustedSnapshotStopsBeforeChanging(t *testing.T) {
	memSys = map[string]string{"a": "0"}
	ctx := context.Background()
	items := BuildPlan(ctx, engine.New().Run(ctx, []*rule.Rule{memRule("T-A-001", "a", "1", "low", "", act("a", "1", ""))}, nil), Options{Wave: 1})
	x, st := newExecutor(t)
	st.Trust = func(string) error { return errors.New("la puede cambiar cualquiera") }
	if _, err := x.Execute(ctx, st.NewManifest("h", "p", "v", 1), items); err == nil {
		t.Error("tenía que negarse")
	}
	if v, _ := memGet("a"); v != "0" {
		t.Errorf("a = %q: ha cambiado el equipo", v)
	}
}

// Antes de deshacer se enseña lo que se va a hacer, no el texto del manifiesto.
func TestDescribeFromAction(t *testing.T) {
	memSys = map[string]string{}
	e := &Entry{Action: act("clave", "1", ""), Before: State{"exists": true, "value": "0"}, Description: "otra cosa"}
	if got := e.Describe(); got != "clave" {
		t.Errorf("descripción %q, quiero la de la acción", got)
	}
	e.Action.Type = "no.existe"
	if got := e.Describe(); !strings.Contains(got, "no.existe") {
		t.Errorf("acción desconocida: %q", got)
	}
	// Con un estado previo mal formado lo dice, en vez de fallar al leerlo.
	for typ, params := range map[string]map[string]any{
		"auditpol.set": {"guid": "0CCE9215-69AE-11D9-BED3-505054503030", "success": true},
		"sysctl.set":   {"key": "net.ipv4.ip_forward", "value": "0"},
	} {
		if _, ok := Get(typ); !ok {
			continue // es de la otra plataforma
		}
		e := &Entry{Action: rule.Action{Type: typ, Params: params}}
		if got := e.Describe(); !strings.Contains(got, "estado previo") {
			t.Errorf("%s sin estado previo: %q", typ, got)
		}
	}
}

// El dead-man switch lee el manifiesto mientras el proceso principal lo guarda.
// En Windows, abrir un fichero en el instante en que lo sustituyen falla.
func TestLoadWhileSaving(t *testing.T) {
	s := &Store{Dir: t.TempDir()}
	m := s.NewManifest("h", "p", "v", 1)
	if err := m.Save(); err != nil {
		t.Fatal(err)
	}
	stop, saved := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(saved)
		for {
			select {
			case <-stop:
				return
			default:
				_ = m.Save()
			}
		}
	}()
	var err error
	for end := time.Now().Add(2 * time.Second); err == nil && time.Now().Before(end); {
		_, err = s.Load(m.ID)
	}
	close(stop)
	<-saved
	if err != nil {
		t.Error(err)
	}
}

// La descripción no cambia al pasar el estado previo por el manifiesto (JSON).
func TestDescribeAfterSaving(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "compat", "testdata", "bastion", "snapshots", "chg-20260301-102000", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	for _, e := range m.Entries {
		if _, ok := Get(e.Action.Type); !ok {
			t.Skipf("%s es de la otra plataforma", e.Action.Type)
		}
		if got := e.Describe(); got != e.Description {
			t.Errorf("%q, y al aplicarlo decía %q", got, e.Description)
		}
	}
}
