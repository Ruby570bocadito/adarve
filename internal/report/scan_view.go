package report

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Ruby570bocadito/adarve/internal/engine"
	"github.com/Ruby570bocadito/adarve/internal/platform"
	"github.com/Ruby570bocadito/adarve/pkg/rule"
)

// Lo que enseña el informe de una ronda, ya contado y redactado: la plantilla
// solo lo coloca.
type scanPage struct {
	page
	Rep        *engine.Report
	Delta      int
	Compared   bool // Delta dice algo
	States     []stateCount
	Fails      []control
	Waves      []waveResult
	Remote     int // reparaciones que pueden cortar el acceso remoto
	Categories []engine.CategoryScore
	Techniques []technique
	Controls   []control
}

type stateCount struct {
	ID    engine.Status
	Label string
	N     int
}

type control struct {
	engine.Result
	Leaf    engine.Eval // la comprobación que explica el resultado
	Leaves  []engine.Eval
	Command string // la orden que lo repara, si la hay
	Wave    int    // la ola en la que Adarve lo repara; 0 si es a mano
	Search  string // por lo que se encuentra en el buscador
}

type waveResult struct {
	Wave, Fixes int
	Note        string
	Score       engine.Score
	Gain        int
}

type technique struct {
	ID       string
	Controls int
	Worst    rule.Severity
}

var stateNames = map[engine.Status]struct{ one, many string }{
	engine.Fail: {"Fallido", "Fallidos"}, engine.Error: {"Error", "Con error"}, engine.Skipped: {"Sin evaluar", "Sin evaluar"},
	engine.Manual: {"Revisión manual", "Revisión manual"}, engine.Exception: {"Excepción", "Excepciones"},
	engine.Pass: {"Superado", "Superados"}, engine.NA: {"No aplica", "No aplican"},
}

var stateOrder = []engine.Status{engine.Fail, engine.Error, engine.Skipped, engine.Manual, engine.Exception, engine.Pass, engine.NA}

var waveNotes = map[int]string{1: "No debería notarse", 2: "Puede afectar a algún programa", 3: "Pruébala antes en otro equipo"}

func scanView(p page, rep *engine.Report) scanPage {
	sc := rep.Score
	p.Host, p.Score, p.Grade, p.Scored = cmp.Or(rep.Host.Hostname, "Equipo"), sc.Value, sc.Grade, sc.Scored
	p.Facts = scanFacts(rep)
	v := scanPage{page: p, Rep: rep, Categories: sc.ByCategory}
	v.Delta, v.Compared = rep.ScoreChange()
	profile := ""
	if rep.Profile != nil {
		profile = rep.Profile.ID
	}
	counts := map[engine.Status]int{}
	techs := map[string]*technique{}
	var expired []string
	for _, r := range rep.Results {
		counts[r.Status]++
		c := newControl(r, profile)
		v.Controls = append(v.Controls, c)
		if r.Exception != nil && r.Exception.Expired {
			expired = append(expired, r.Rule.ID)
		}
		if r.Status != engine.Fail {
			continue
		}
		v.Fails = append(v.Fails, c)
		if c.Command != "" && r.Rule.Remediation.Safety == "remote-access" {
			v.Remote++
		}
		for _, id := range r.Rule.References.MitreTechniques {
			t := techs[id]
			if t == nil {
				t = &technique{ID: id, Worst: r.Rule.Severity}
				techs[id] = t
			}
			t.Controls++
			if r.Rule.Severity.Weight() > t.Worst.Weight() {
				t.Worst = r.Rule.Severity
			}
		}
	}
	for _, s := range stateOrder {
		if counts[s] > 0 {
			name := stateNames[s].many
			if counts[s] == 1 {
				name = stateNames[s].one
			}
			v.States = append(v.States, stateCount{s, name, counts[s]})
		}
	}
	// Primero lo más grave y, a igual gravedad, lo que se arregla con menos riesgo.
	slices.SortStableFunc(v.Fails, func(a, b control) int {
		return cmp.Or(b.Rule.Severity.Weight()-a.Rule.Severity.Weight(), rule.RiskWave(a.Rule.Remediation.BreakingRisk)-rule.RiskWave(b.Rule.Remediation.BreakingRisk))
	})
	for _, t := range techs {
		v.Techniques = append(v.Techniques, *t)
	}
	slices.SortFunc(v.Techniques, func(a, b technique) int {
		return cmp.Or(b.Worst.Weight()-a.Worst.Weight(), b.Controls-a.Controls, strings.Compare(a.ID, b.ID))
	})
	v.Waves = waves(rep)
	v.Verdict, v.Yours = scanVerdict(rep, v.Fails)
	v.Notices = scanNotices(rep, expired)
	return v
}

func newControl(r engine.Result, profile string) control {
	c := control{Result: r, Leaf: FocusLeaf(r.Eval), Leaves: leaves(r.Eval, nil)}
	rem := r.Rule.Remediation
	if len(rem.Actions) > 0 {
		c.Wave = rule.RiskWave(rem.BreakingRisk)
		if r.Status == engine.Fail {
			c.Command = "adarve harden"
			if profile != "" { // el del equipo puede ser otro
				c.Command += " -p " + profile
			}
			c.Command += " --rule " + r.Rule.ID
			if c.Wave > 1 {
				c.Command += " --wave " + strconv.Itoa(c.Wave)
			}
			if rem.Safety == "remote-access" {
				c.Command += " --include-remote"
			}
			c.Command += " --apply"
		}
	}
	c.Search = strings.ToLower(strings.Join(append([]string{r.Rule.ID, r.Rule.Title, r.Rule.Category, rem.Summary}, append(r.Rule.References.MitreTechniques, r.Rule.References.NIST...)...), " "))
	return c
}

func leaves(ev engine.Eval, out []engine.Eval) []engine.Eval {
	if len(ev.Children) == 0 {
		return append(out, ev)
	}
	for _, c := range ev.Children {
		if c.Label == "" {
			c.Label = ev.Label
		}
		out = leaves(c, out)
	}
	return out
}

// waves es la puntuación que daría el motor si se aplicara todo lo que Adarve
// sabe reparar hasta cada ola.
func waves(rep *engine.Report) []waveResult {
	var out []waveResult
	if !rep.Score.Scored {
		return nil
	}
	results := slices.Clone(rep.Results)
	before := rep.Score.Value
	for wave := 1; wave <= 3; wave++ {
		fixes := 0
		for i, r := range results {
			if r.Status == engine.Fail && len(r.Rule.Remediation.Actions) > 0 && rule.RiskWave(r.Rule.Remediation.BreakingRisk) == wave {
				results[i].Status = engine.Pass
				fixes++
			}
		}
		if fixes == 0 {
			continue
		}
		score := engine.ComputeScore(results)
		out = append(out, waveResult{Wave: wave, Fixes: fixes, Note: waveNotes[wave], Score: score, Gain: score.Value - before})
		before = score.Value
	}
	return out
}

// scanVerdict resume la ronda en dos o tres frases; yours es la parte que no
// puede hacer Adarve.
func scanVerdict(rep *engine.Report, fails []control) (text, yours string) {
	sc := rep.Score
	evaluated := sc.Passed + sc.Failed
	var b strings.Builder
	switch {
	case !sc.Scored:
		return "Ningún control se ha podido evaluar, así que no hay puntuación.", ""
	case sc.Failed == 0:
		fmt.Fprintf(&b, "No falla ninguno de los %d controles evaluados.", evaluated)
	default:
		fmt.Fprintf(&b, "%s %d de los %d controles evaluados: %s.", map[bool]string{true: "Falla", false: "Fallan"}[sc.Failed == 1], sc.Failed, evaluated, bySeverity(sc))
		auto := 0
		for _, f := range fails {
			if len(f.Rule.Remediation.Actions) > 0 {
				auto++
			}
		}
		rest := len(fails) - auto
		switch {
		case auto == 0:
			yours = "hay que hacerlo a mano"
			b.WriteString(" Ninguno se repara solo: " + yours + ".")
		case rest == 0 && auto == 1:
			b.WriteString(" Adarve puede repararlo.")
		case rest == 0:
			b.WriteString(" Adarve puede repararlos todos.")
		default:
			yours = plural(rest, "queda para hacer a mano", "quedan para hacer a mano")
			fmt.Fprintf(&b, " Adarve puede reparar %d; %s.", auto, yours)
		}
	}
	if sc.Manual > 0 {
		fmt.Fprintf(&b, " Además, %s.", plural(sc.Manual, "control necesita que lo revise una persona", "controles necesitan que los revise una persona"))
	}
	return b.String(), yours
}

// bySeverity son los fallos por gravedad en una frase: «3 altos, 11 medios y 5 bajos».
func bySeverity(sc engine.Score) string {
	var parts []string
	for _, sev := range rule.Severities {
		if n := sc.BySeverity[string(sev)].Failed; n > 0 {
			parts = append(parts, plural(n, strings.ToLower(severityName(sev)), severityMany[sev]))
		}
	}
	return list(parts)
}

// list une con comas y una «y» al final.
func list(parts []string) string {
	if len(parts) < 2 {
		return strings.Join(parts, "")
	}
	return strings.Join(parts[:len(parts)-1], ", ") + " y " + parts[len(parts)-1]
}

func scanNotices(rep *engine.Report, expired []string) []string {
	sc := rep.Score
	var out []string
	if rep.Filtered {
		which := "ese control"
		if n := len(rep.Results); n != 1 {
			which = fmt.Sprintf("esos %d controles", n)
		}
		out = append(out, "Solo se ha evaluado una parte del perfil: la puntuación es la de "+which+", no la del equipo.")
	}
	if sc.Skipped > 0 {
		who := "root (con sudo)"
		if rep.Host.Family == "windows" {
			who = "administrador"
		}
		out = append(out, fmt.Sprintf("La ronda se hizo sin privilegios: %s en la puntuación. Repítela como %s para verlo todo.",
			plural(sc.Skipped, "control se quedó sin evaluar y no cuenta", "controles se quedaron sin evaluar y no cuentan"), who))
	}
	if sc.Errors > 0 {
		out = append(out, plural(sc.Errors, "control dio error al leerse y no cuenta en la puntuación.", "controles dieron error al leerse y no cuentan en la puntuación."))
	}
	if len(expired) == 1 {
		out = append(out, "La excepción de "+expired[0]+" ha caducado: el control vuelve a contar como fallido.")
	} else if len(expired) > 1 {
		out = append(out, "Han caducado las excepciones de "+list(expired)+": esos controles vuelven a contar como fallidos.")
	}
	return out
}

func scanFacts(rep *engine.Report) []fact {
	h := rep.Host
	system := h.DisplayName()
	if h.Build != "" {
		system += ", compilación " + h.Build
	} else if h.Kernel != "" {
		system += ", kernel " + h.Kernel
	}
	facts := []fact{{"Sistema", system}, {"Rol", roleText(h)}}
	if rep.Profile != nil {
		facts = append(facts, fact{"Perfil", rep.Profile.Name + part(rep)})
	}
	facts = append(facts,
		fact{"Ronda", dateText(rep.FinishedAt) + ", en " + fmtDuration(time.Duration(rep.DurationMs)*time.Millisecond)},
		fact{"Adarve", rep.Tool.Version})
	return slices.DeleteFunc(facts, func(f fact) bool { return f.Value == "" })
}

func roleText(h platform.Info) string {
	role := map[string]string{"workstation": "Estación de trabajo", "server": "Servidor", "dc": "Controlador de dominio"}[h.Role]
	if h.DomainJoined && h.Domain != "" {
		role += ", dominio " + h.Domain
	}
	if h.Container {
		role += ", contenedor"
	}
	return role
}
