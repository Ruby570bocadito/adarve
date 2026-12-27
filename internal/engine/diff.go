package engine

import (
	"sort"
	"time"

	"github.com/Ruby570bocadito/adarve/pkg/rule"
)

// RuleChange es un control que ha cambiado de estado desde el escaneo
// anterior.
type RuleChange struct {
	ID       string        `json:"id"`
	Title    string        `json:"title"`
	Severity rule.Severity `json:"severity"`
	Before   Status        `json:"before"`
	After    Status        `json:"after"`
}

// Changes compara el escaneo con el último guardado del mismo equipo y
// perfil: los controles que han empeorado (una actualización, una GPO o
// alguien que ha deshecho un ajuste) y los que se han corregido.
type Changes struct {
	Since       time.Time    `json:"since"`
	ScoreBefore int          `json:"score_before"` // con los mismos controles, si este escaneo es de una parte
	Regressions []RuleChange `json:"regressions"`  // superado → fallido
	Fixed       []RuleChange `json:"fixed"`        // fallido → superado
	// UnscoredBefore: la otra vez no se pudo evaluar ningún control, así que
	// ScoreBefore es 0 pero no es una puntuación.
	UnscoredBefore bool `json:"unscored_before,omitempty"`
}

// ScoreChange es lo que ha cambiado la puntuación desde el escaneo anterior.
// ok es false si no lo hay o si alguno de los dos no tiene puntuación.
func (r *Report) ScoreChange() (points int, ok bool) {
	if r.Changes == nil || r.Changes.UnscoredBefore || !r.Score.Scored {
		return 0, false
	}
	return r.Score.Value - r.Changes.ScoreBefore, true
}

// Diff compara dos escaneos. Solo cuenta los controles evaluados en ambos;
// los errores, los no evaluados y las excepciones no son cambios.
func Diff(prev, cur *Report) *Changes {
	return DiffLast(cur, func() *Report {
		r := prev
		prev = nil
		return r
	})
}

// DiffLast compara cur con el último escaneo guardado (nil si no hay). older da
// los guardados del más reciente al más antiguo, y nil cuando no quedan.
//
// Un control que la última vez no se pudo leer se compara con la última vez que
// sí. Si no, con superado, error y fallido en tres rondas seguidas, el
// empeoramiento no saldría en ninguna. Los más antiguos solo se piden entonces.
func DiffLast(cur *Report, older func() *Report) *Changes {
	prev := older()
	if prev == nil {
		return nil
	}
	score := prev.Score
	if cur.Filtered {
		score = scoreOf(prev, cur)
	}
	ch := &Changes{Since: prev.FinishedAt, ScoreBefore: score.Value, UnscoredBefore: !score.Scored, Regressions: []RuleChange{}, Fixed: []RuleChange{}}
	before, unread := map[string]Status{}, map[string]bool{}
	for _, r := range prev.Results {
		if r.Rule != nil {
			before[r.Rule.ID] = r.Status
			unread[r.Rule.ID] = r.Status == Error || r.Status == Skipped
		}
	}
	pending := map[string]bool{} // evaluados ahora y no la última vez
	for _, r := range cur.Results {
		if r.Rule != nil && unread[r.Rule.ID] && (r.Status == Pass || r.Status == Fail) {
			pending[r.Rule.ID] = true
		}
	}
	for len(pending) > 0 {
		rep := older()
		if rep == nil {
			break
		}
		for _, r := range rep.Results {
			if r.Rule != nil && pending[r.Rule.ID] && r.Status != Error && r.Status != Skipped {
				before[r.Rule.ID] = r.Status
				delete(pending, r.Rule.ID)
			}
		}
	}
	for _, r := range cur.Results {
		if r.Rule == nil {
			continue
		}
		old, ok := before[r.Rule.ID]
		if !ok {
			continue
		}
		c := RuleChange{ID: r.Rule.ID, Title: r.Rule.Title, Severity: r.Rule.Severity, Before: old, After: r.Status}
		switch {
		case old == Pass && r.Status == Fail:
			ch.Regressions = append(ch.Regressions, c)
		case old == Fail && r.Status == Pass:
			ch.Fixed = append(ch.Fixed, c)
		}
	}
	for _, l := range [][]RuleChange{ch.Regressions, ch.Fixed} {
		sort.SliceStable(l, func(i, j int) bool {
			if l[i].Severity.Rank() != l[j].Severity.Rank() {
				return l[i].Severity.Rank() < l[j].Severity.Rank()
			}
			return l[i].ID < l[j].ID
		})
	}
	return ch
}

// scoreOf es la puntuación de prev contando solo los controles de cur.
func scoreOf(prev, cur *Report) Score {
	in := map[string]bool{}
	for _, r := range cur.Results {
		if r.Rule != nil {
			in[r.Rule.ID] = true
		}
	}
	var same []Result
	for _, r := range prev.Results {
		if r.Rule != nil && in[r.Rule.ID] {
			same = append(same, r)
		}
	}
	return ComputeScore(same)
}
