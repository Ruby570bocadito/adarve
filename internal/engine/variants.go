package engine

import (
	"fmt"
	"strings"

	"github.com/Ruby570bocadito/adarve/internal/probes"
	"github.com/Ruby570bocadito/adarve/pkg/rule"
)

// judgeVariants revisa un control cuyo valor general cumple, pero que tiene
// otro en algunos casos (un bloque Match de sshd, una interfaz de red). Si el
// que incumple le puede tocar a cualquiera, el control falla. Si solo es para
// algunos lo tiene que juzgar una persona: puede ser una excepción a propósito.
func judgeVariants(ev *Eval, c rule.Check, variants []probes.Variant) {
	var anyone, some []string
	for _, v := range variants {
		if ok, err := compareEach(c.Op, v.Value, c.Expected, c.Each); ok && err == nil {
			continue
		}
		where := formatValue(v.Value) + " en «" + v.When + "»"
		if v.Anyone {
			anyone = append(anyone, where)
		} else {
			some = append(some, where)
		}
	}
	switch {
	case len(anyone) > 0:
		ev.Status, ev.Actual = Fail, firstOf(anyone, 5)
		ev.Message = "el valor general cumple, pero no en todos los casos"
	case len(some) > 0:
		ev.Status, ev.Actual = Manual, firstOf(some, 5)
		ev.Message = "el valor general cumple, pero cambia para algunas conexiones: comprueba que es a propósito"
	}
}

// firstOf une los n primeros elementos y dice cuántos quedan.
func firstOf(items []string, n int) string {
	if len(items) <= n {
		return strings.Join(items, "; ")
	}
	return fmt.Sprintf("%s; … y %d más", strings.Join(items[:n], "; "), len(items)-n)
}
