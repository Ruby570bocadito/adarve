package cli

import (
	"testing"

	"github.com/Ruby570bocadito/adarve/internal/remediate"
	"github.com/Ruby570bocadito/adarve/internal/report"
)

// harden y surface fix comparten withDeadman: confirmación, dead-man
// persistente (armDeadman, que intenta la tarea del sistema) y su retirada.
func TestWithDeadmanWiresAllHooks(t *testing.T) {
	x := &remediate.Executor{}
	withDeadman(report.Style{}, x, t.TempDir())
	if x.ConfirmRemote == nil || x.ArmDeadman == nil || x.DisarmDeadman == nil {
		t.Fatalf("faltan ganchos: confirm=%v arm=%v disarm=%v",
			x.ConfirmRemote != nil, x.ArmDeadman != nil, x.DisarmDeadman != nil)
	}
}
