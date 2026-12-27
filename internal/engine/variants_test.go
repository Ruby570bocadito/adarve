package engine

import (
	"context"
	"testing"

	"github.com/Ruby570bocadito/adarve/internal/probes"
	"github.com/Ruby570bocadito/adarve/pkg/rule"
)

// matchProbe imita a sshd: el valor general es «no» y cada clave trae lo que
// cambian los bloques Match.
type matchProbe struct{}

func (matchProbe) Name() string         { return "fakematch" }
func (matchProbe) DefaultField() string { return "value" }
func (matchProbe) Collect(_ context.Context, p probes.Params) (probes.Observation, error) {
	v := map[string][]probes.Variant{
		"ana":      {{Value: "yes", When: "Match User ana"}},
		"estricto": {{Value: "no", When: "Match User ana"}},
		"puerto":   {{Value: "yes", When: "Match User ana"}, {Value: "yes", When: "Match LocalPort 2222", Anyone: true}},
		"interfaces": {{Value: "yes", When: "eth0", Anyone: true}, {Value: "no", When: "eth1", Anyone: true}, {Value: "yes", When: "eth2", Anyone: true},
			{Value: "yes", When: "eth3", Anyone: true}, {Value: "yes", When: "eth4", Anyone: true}, {Value: "yes", When: "eth5", Anyone: true},
			{Value: "yes", When: "eth6", Anyone: true}},
		"implícito": {{Value: "yes", When: "Match User ana"}},
	}[p.String("key")]
	if p.String("key") == "implícito" {
		return probes.Observation{Variants: v}, nil
	}
	return probes.Observation{Found: true, Fields: map[string]any{"value": "no"}, Variants: v}, nil
}

func init() { probes.Register(matchProbe{}) }

// Un bloque Match que afloja el control lo hace fallar si vale para cualquiera
// y, si no, lo manda a revisar con el bloque como evidencia.
func TestVariants(t *testing.T) {
	check := func(key string) rule.Check {
		return rule.Check{Probe: "fakematch", Op: "eq", Expected: "no", Default: "no", HasDefault: true, Params: map[string]any{"key": key}}
	}
	many := check("interfaces")
	bad := rule.Check{Probe: "fakematch", Op: "eq", Expected: "yes", Params: map[string]any{"key": "nada"}}
	good := check("nada")
	for name, c := range map[string]struct {
		check  rule.Check
		status Status
		actual string
	}{
		"sin bloques":               {good, Pass, "no"},
		"un bloque igual de seguro": {check("estricto"), Pass, "no"},
		"solo para ana":             {check("ana"), Manual, "yes en «Match User ana»"},
		"con el valor por defecto":  {check("implícito"), Manual, "yes en «Match User ana»"},
		"para cualquiera":           {check("puerto"), Fail, "yes en «Match LocalPort 2222»"},
		"varias":                    {many, Fail, "yes en «eth0»; yes en «eth2»; yes en «eth3»; yes en «eth4»; yes en «eth5»; … y 1 más"},
		"all: manda la revisión":    {rule.Check{All: []rule.Check{good, check("ana")}}, Manual, "yes en «Match User ana»"},
		"all: manda el fallo":       {rule.Check{All: []rule.Check{bad, check("ana")}}, Fail, "no"},
		"any: podría cumplir":       {rule.Check{Any: []rule.Check{bad, check("ana")}}, Manual, "yes en «Match User ana»"},
		"any: otra cumple":          {rule.Check{Any: []rule.Check{check("ana"), good}}, Pass, "no"},
	} {
		ev := New().evalCheck(context.Background(), c.check)
		if ev.Status != c.status || ev.Actual != c.actual {
			t.Errorf("%s: %s «%s», quiero %s «%s»", name, ev.Status, ev.Actual, c.status, c.actual)
		}
	}
}
