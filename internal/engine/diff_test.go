package engine

import (
	"testing"
	"time"

	"github.com/Ruby570bocadito/adarve/pkg/rule"
)

func TestDiffReports(t *testing.T) {
	r := func(id string, sev rule.Severity) *rule.Rule {
		return &rule.Rule{ID: id, Title: "Control " + id, Severity: sev}
	}
	res := func(rl *rule.Rule, st Status) Result { return Result{Rule: rl, Eval: Eval{Status: st}} }
	llmnr, smb, wdigest, laps, nuevo, err := r("WIN-NET-006", rule.SevHigh), r("WIN-NET-003", rule.SevHigh), r("WIN-CRED-001", rule.SevCritical),
		r("WIN-ACC-006", rule.SevMedium), r("WIN-SYS-006", rule.SevHigh), r("WIN-DEF-003", rule.SevMedium)
	ayer := time.Date(2026, 10, 15, 9, 0, 0, 0, time.UTC)
	prev := &Report{FinishedAt: ayer, Score: Score{Value: 80}, Results: []Result{
		res(llmnr, Pass), res(smb, Fail), res(wdigest, Pass), res(laps, Fail), res(err, Pass),
	}}
	cur := &Report{Score: Score{Value: 70}, Results: []Result{
		res(llmnr, Fail),   // empeora
		res(smb, Pass),     // se corrige
		res(wdigest, Fail), // empeora (crítico: va primero)
		res(laps, Exception),
		res(err, Error),  // un error no es un empeoramiento
		res(nuevo, Fail), // regla nueva: no estaba antes
	}}
	ch := Diff(prev, cur)
	if !ch.Since.Equal(ayer) || ch.ScoreBefore != 80 {
		t.Errorf("cabecera: %+v", ch)
	}
	if len(ch.Regressions) != 2 || ch.Regressions[0].ID != "WIN-CRED-001" || ch.Regressions[1].ID != "WIN-NET-006" {
		t.Errorf("empeorados: %+v", ch.Regressions)
	}
	if len(ch.Fixed) != 1 || ch.Fixed[0].ID != "WIN-NET-003" || ch.Fixed[0].Before != Fail || ch.Fixed[0].After != Pass {
		t.Errorf("corregidos: %+v", ch.Fixed)
	}
	if same := Diff(cur, cur); same.Regressions == nil || same.Fixed == nil || len(same.Regressions)+len(same.Fixed) != 0 {
		t.Errorf("sin cambios: %+v", same)
	}
}

// Un control que la última vez no se pudo leer se compara con la última vez que
// sí: si no, con superado, error y fallido en tres rondas seguidas, nadie se
// enteraba. Los escaneos más antiguos solo se leen si hacen falta.
func TestDiffLast(t *testing.T) {
	a, b, c := &rule.Rule{ID: "A", Severity: rule.SevHigh}, &rule.Rule{ID: "B", Severity: rule.SevLow}, &rule.Rule{ID: "C", Severity: rule.SevLow}
	rep := func(sa, sb, sc Status) *Report {
		res := []Result{{Rule: a, Eval: Eval{Status: sa}}, {Rule: b, Eval: Eval{Status: sb}}, {Rule: c, Eval: Eval{Status: sc}}}
		return &Report{Results: res, Score: ComputeScore(res)}
	}
	ids := func(l []RuleChange) string {
		s := ""
		for _, c := range l {
			s += c.ID
		}
		return s
	}
	for _, tc := range []struct {
		what               string
		saved              []*Report // del más reciente al más antiguo
		cur                *Report
		regressions, fixed string
		loaded             int
	}{
		{"todo leído la última vez", []*Report{rep(Pass, Fail, Pass), rep(Fail, Pass, Fail)}, rep(Fail, Pass, Pass), "A", "B", 1},
		{"dos rondas sin poder leerlo", []*Report{rep(Error, Skipped, Pass), rep(Error, Fail, Fail), rep(Pass, Pass, Fail)}, rep(Fail, Pass, Pass), "A", "B", 3},
		{"tampoco ahora", []*Report{rep(Error, Error, Pass), rep(Pass, Fail, Pass)}, rep(Error, Skipped, Pass), "", "", 1},
		{"tenía una excepción", []*Report{rep(Error, Pass, Pass), rep(Exception, Pass, Pass), rep(Pass, Pass, Pass)}, rep(Fail, Pass, Pass), "", "", 2},
		{"nunca se ha leído", []*Report{rep(Error, Pass, Pass), rep(Error, Pass, Pass)}, rep(Fail, Pass, Pass), "", "", 2},
	} {
		loaded := 0
		ch := DiffLast(tc.cur, func() *Report {
			if loaded == len(tc.saved) {
				return nil
			}
			loaded++
			return tc.saved[loaded-1]
		})
		if ids(ch.Regressions) != tc.regressions || ids(ch.Fixed) != tc.fixed || loaded != tc.loaded {
			t.Errorf("%s: empeorados %q, corregidos %q, %d leídos", tc.what, ids(ch.Regressions), ids(ch.Fixed), loaded)
		}
	}
	if ch := DiffLast(rep(Pass, Pass, Pass), func() *Report { return nil }); ch != nil {
		t.Errorf("sin escaneos guardados: %+v", ch)
	}

	// Al evaluar solo B, la puntuación de antes es la de B y no la del equipo.
	cur := &Report{Filtered: true, Results: []Result{{Rule: b, Eval: Eval{Status: Pass}}}}
	if ch := Diff(rep(Fail, Pass, Fail), cur); ch.ScoreBefore != 100 {
		t.Errorf("puntuación de antes: %d", ch.ScoreBefore)
	}
}

// Una ronda en la que no se pudo evaluar nada lleva un 0 que no es una
// puntuación: no se dice que haya subido ni bajado desde ella.
func TestScoreChange(t *testing.T) {
	r := &rule.Rule{ID: "T-A-001", Severity: rule.SevHigh}
	rep := func(s Status) *Report {
		results := []Result{{Rule: r, Eval: Eval{Status: s}}}
		return &Report{Results: results, Score: ComputeScore(results)}
	}
	for _, tc := range []struct {
		prev, cur Status
		filtered  bool
		points    int
		ok        bool
	}{
		{Fail, Pass, false, 100, true}, {Pass, Pass, false, 0, true}, {Pass, Fail, true, -100, true},
		{Error, Pass, false, 0, false}, {Error, Pass, true, 0, false}, {Pass, Error, false, 0, false},
	} {
		cur := rep(tc.cur)
		cur.Filtered = tc.filtered
		cur.Changes = Diff(rep(tc.prev), cur)
		if points, ok := cur.ScoreChange(); points != tc.points || ok != tc.ok {
			t.Errorf("de %s a %s: %d %v", tc.prev, tc.cur, points, ok)
		}
	}
	if _, ok := rep(Pass).ScoreChange(); ok {
		t.Error("sin escaneo anterior no hay cambio")
	}
}
