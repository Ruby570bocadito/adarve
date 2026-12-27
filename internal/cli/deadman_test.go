package cli

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Ruby570bocadito/adarve/internal/remediate"
	"github.com/Ruby570bocadito/adarve/internal/report"
	"github.com/Ruby570bocadito/adarve/internal/ui"
)

// harden y surface fix comparten withDeadman: confirmación, dead-man
// persistente (armDeadman, que intenta la tarea del sistema) y su retirada.
func TestWithDeadmanWiresAllHooks(t *testing.T) {
	x := &remediate.Executor{}
	withDeadman(x, t.TempDir(), terminalHooks(context.Background(), report.Style{}, true, defaultConfirm))
	if x.ConfirmRemote == nil || x.ArmDeadman == nil || x.DisarmDeadman == nil {
		t.Fatalf("faltan ganchos: confirm=%v arm=%v disarm=%v",
			x.ConfirmRemote != nil, x.ArmDeadman != nil, x.DisarmDeadman != nil)
	}
}

// Sin tarea del sistema ni proceso que sobreviva a la sesión no hay red de
// seguridad: el ejecutor recibe el error y no toca el acceso remoto, y la
// consola dice lo mismo que la terminal (las dos pasan por notice).
func TestDeadmanThatCannotBeArmed(t *testing.T) {
	t.Setenv("ADARVE_HOME", t.TempDir()) // con ADARVE_HOME no se intenta la tarea del sistema
	var events []ui.JobEvent
	hooks := (&uiBackend{}).hooks(context.Background(), ui.RunHooks{Event: func(e ui.JobEvent) { events = append(events, e) }}, 1)
	x := &remediate.Executor{}
	dir := t.TempDir()
	withDeadman(x, dir, hooks)
	// La carpeta del cambio no existe: el proceso no llega a lanzarse.
	err := x.ArmDeadman("20261223-100000-abcd", time.Minute)
	if err == nil || len(events) != 1 || events[0].Kind != "warning" {
		t.Fatalf("error %v, avisos %+v", err, events)
	}
	for _, want := range []string{"No se aplica ningún cambio que pueda cortar el acceso remoto", "ADARVE_HOME", "proceso independiente"} {
		if !strings.Contains(events[0].Message, want) {
			t.Errorf("falta %q en %q", want, events[0].Message)
		}
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("no debe quedar nada: %v", left)
	}
}
