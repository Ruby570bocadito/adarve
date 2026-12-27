//go:build windows

package schedule

import (
	"context"
	"errors"
	"testing"

	"github.com/Ruby570bocadito/adarve/internal/probes"
)

// Una tarea que no existe y otra que no se puede ver no son lo mismo. Se
// pregunta por tareas del propio Windows: aquí no se crea ninguna.
func TestTaskMissingOrHidden(t *testing.T) {
	ask := func(path, name string) error {
		t.Helper()
		out, err := runPS(context.Background(), `$tp='`+path+`'; $tn='`+name+`'; `+psMissing)
		if err != nil {
			t.Fatal(err)
		}
		st, err := parseTask(out)
		if st != (Status{}) {
			t.Errorf("%s%s: %+v", path, name, st)
		}
		return err
	}
	for _, path := range []string{`\Microsoft\Windows\`, `\No existe esta carpeta\`} {
		if err := ask(path, "No existe"); err != nil {
			t.Errorf("%sNo existe: %v", path, err)
		}
	}
	if probes.Privileged() {
		return // un administrador las ve todas
	}
	if err := ask(`\Microsoft\Windows\SoftwareProtectionPlatform\`, "SvcRestartTask"); !errors.Is(err, ErrHidden) {
		t.Errorf("tarea de SYSTEM: %v, se esperaba %v", err, ErrHidden)
	}
}

// La hora sirve igual sea cual sea el idioma del equipo: el instalador la usa
// para volver a programar la tarea al actualizar.
func TestTaskDatesAnyCulture(t *testing.T) {
	for _, culture := range []string{"es-ES", "fi-FI", "ar-SA", "th-TH"} {
		out, err := runPS(context.Background(), `[Threading.Thread]::CurrentThread.CurrentCulture = '`+culture+`'; `+
			`$t = [pscustomobject]@{State='Ready'; Triggers=@([pscustomobject]@{StartBoundary='2026-12-23T07:45:00'}); `+
			`Actions=@([pscustomobject]@{Execute='C:\adarve.exe'; Arguments='schedule run'})}; `+
			`$i = [pscustomobject]@{NextRunTime=[datetime]'2026-12-24T07:45:00'; LastRunTime=[datetime]'2026-12-23T07:45:01'; LastTaskResult=3}; `+psDescribe)
		if err != nil {
			t.Fatal(err)
		}
		st, err := parseTask(out)
		if err != nil || ValidAt(st.At) != nil || st.At != "07:45" || st.NextRun != "2026-12-24 07:45" ||
			st.Detail != "última ejecución 2026-12-23 07:45, código 3" || !st.Enabled {
			t.Errorf("%s: %+v, %v", culture, st, err)
		}
	}
}
