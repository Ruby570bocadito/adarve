package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Ruby570bocadito/adarve/internal/config"
	"github.com/Ruby570bocadito/adarve/internal/notify"
	"github.com/Ruby570bocadito/adarve/internal/platform"
	"github.com/Ruby570bocadito/adarve/internal/report"
	"github.com/Ruby570bocadito/adarve/internal/schedule"
)

// Una carpeta de reglas propias que falta o que otro puede cambiar no se usa,
// y se dice: sus controles desaparecerían del análisis sin que nadie lo notara.
func TestUsableRuleDirs(t *testing.T) {
	home := t.TempDir()
	t.Setenv("ADARVE_HOME", home)
	good, planted, gone := t.TempDir(), t.TempDir(), filepath.Join(home, "borrada")
	check := func(dir string) error {
		if dir == planted {
			return errors.New("la puede cambiar ana")
		}
		return nil
	}
	got := usableRuleDirs([]string{filepath.Join(home, "rules.d"), good, planted, gone}, check)
	if !slices.Equal(got, []string{good}) {
		t.Errorf("quedan %q, quiero solo %q", got, good)
	}
	for msg, want := range map[string]bool{
		gone + " no es una carpeta de reglas o no se puede leer (rules.extra_dirs de config.yaml): sus reglas no se evalúan": true,
		"no se usan las reglas de " + planted + " porque un usuario sin privilegios podría cambiarlas: la puede cambiar ana": true,
		// rules.d no la ha puesto nadie a mano: puede no estar.
		filepath.Join(home, "rules.d") + " no es una carpeta de reglas o no se puede leer (rules.extra_dirs de config.yaml): sus reglas no se evalúan": false,
	} {
		if _, got := warned.Load(msg); got != want {
			t.Errorf("aviso %q: %v, quiero %v", msg, got, want)
		}
	}
}

// init crea carpetas del sistema: sin privilegios solo vale con ADARVE_HOME.
func TestCanInit(t *testing.T) {
	t.Setenv("ADARVE_HOME", "")
	t.Setenv("BASTION_HOME", "")
	if canInit(false) == nil || canInit(true) != nil {
		t.Error("sin privilegios no se crean las carpetas del sistema")
	}
	t.Setenv("ADARVE_HOME", t.TempDir())
	if err := canInit(false); err != nil {
		t.Errorf("con ADARVE_HOME: %v", err)
	}
}

// Con privilegios, las variables de Bastion cuentan igual que las de Adarve:
// cualquier programa del usuario puede dejarlas en su entorno.
func TestDropEnv(t *testing.T) {
	names := []string{"HOME", "RELEASES_URL", "REPO"}
	for _, prefix := range []string{"ADARVE_", "BASTION_"} {
		for _, n := range names {
			t.Setenv(prefix+n, "plantada")
		}
	}
	dropEnv()
	for _, n := range names {
		if v := config.Env(n); v != "" {
			t.Errorf("%s sigue valiendo %q", n, v)
		}
	}
}

// Con config.yaml mal escrito no se calcula ningún cambio, ni en la terminal ni
// en la consola: sería el de otro perfil y sin las reglas propias.
func TestBrokenConfigStopsHarden(t *testing.T) {
	t.Setenv("ADARVE_HOME", t.TempDir())
	if err := os.WriteFile(config.File(), []byte("profile: win-server-l2\n  keep: [\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, broken := readConfig()
	if broken == nil {
		t.Fatal("readConfig tiene que devolver el error")
	}
	b := &uiBackend{cfg: config.Default(), cfgErr: broken, info: platform.Detect()}
	_, planErr := b.Plan(context.Background())
	for what, err := range map[string]error{"harden": runHarden(hardenFlags{wave: 1, noDeadman: true}), "consola": planErr} {
		if err == nil || !strings.Contains(err.Error(), "config.yaml") || !strings.Contains(err.Error(), "otro perfil") {
			t.Errorf("%s: %v", what, err)
		}
	}
	if cfg := loadConfig(); cfg.Profile != "auto" {
		t.Errorf("para mirar valen los valores por defecto: %+v", cfg)
	}
}

// Una ronda que no se puede hacer se anota y se avisa como error, y no parece
// una puntuación de 0.
func TestScheduledRunFails(t *testing.T) {
	t.Setenv("ADARVE_HOME", t.TempDir())
	run, ev := scheduledRun(context.Background(), config.Config{}, errors.New("config.yaml: línea 3"))
	if len(run.Errors) != 1 || runScanText(run) != "sin evaluar" || runSurfaceText(run) != "sin evaluar" {
		t.Errorf("sin configuración: %+v", run)
	}
	if ev.Level != notify.LevelError || !strings.Contains(ev.Text(), "config.yaml: línea 3") || !ev.ScanUnscored || !ev.SurfaceUnscored {
		t.Errorf("aviso: %+v", ev)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	run, ev = scheduledRun(ctx, config.Default(), nil)
	if len(run.Errors) != 2 || !run.ScanUnscored || !run.SurfaceUnscored || ev.Level != notify.LevelError {
		t.Errorf("interrumpida: %+v", run)
	}
}

type hiddenTask struct{ schedule.Scheduler }

func (hiddenTask) Get(context.Context) (schedule.Status, error) {
	return schedule.Status{}, schedule.ErrHidden
}

// Si no se puede ver la tarea, "schedule status" no termina como si no la
// hubiera: es un error.
func TestScheduleStatusHidden(t *testing.T) {
	t.Setenv("ADARVE_HOME", t.TempDir())
	if err := showSchedule(context.Background(), report.Style{}, hiddenTask{}); !errors.Is(err, schedule.ErrHidden) {
		t.Errorf("showSchedule: %v", err)
	}
}
