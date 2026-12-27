package report

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/Ruby570bocadito/adarve/internal/surface"
)

// Lo que enseña el informe de exposición, ya contado y redactado.
type surfacePage struct {
	page
	Rep     *surface.Report
	Delta   int
	Changes []surfaceChange
	Ports   []portRow // a los que se puede llegar desde la red, del más abierto al más cerrado
	Local   []portRow // solo desde el propio equipo
}

type surfaceChange struct {
	Worse bool
	Text  string
}

type portRow struct {
	surface.Port
	Reach, ReachName, Who, Origin string
	Suspect                       bool // conviene mirar de dónde sale el programa
}

var reachNames = map[string]string{
	surface.FirewallOpen: "Cualquiera", surface.FirewallLimited: "Solo algunas redes", surface.FirewallFiltered: "Nadie: bloqueado", "": "Sin comprobar",
}

var reachOrder = []string{surface.FirewallOpen, "", surface.FirewallLimited, surface.FirewallFiltered}

func surfaceView(p page, rep *surface.Report) surfacePage {
	p.Host, p.Score, p.Grade, p.Scored = cmp.Or(rep.Host.Hostname, "Equipo"), rep.Score, rep.Grade, true
	p.Facts = []fact{{"Sistema", rep.Host.DisplayName()}, {"Firewall", NewFirewall(rep.Firewall).Text}, {"Análisis", dateText(rep.FinishedAt)}, {"Adarve", rep.Version}}
	p.Facts = slices.DeleteFunc(p.Facts, func(f fact) bool { return f.Value == "" })
	p.Notices = slices.Clone(rep.Notes)
	if rep.Firewall == nil {
		p.Notices = append(p.Notices, "No se pudo evaluar el firewall: cada puerto de la red cuenta como accesible, aunque puede que lo bloquee.")
	}
	p.Verdict = surfaceVerdict(rep)
	v := surfacePage{page: p, Rep: rep}
	for _, port := range rep.Ports {
		row := newPortRow(port)
		switch {
		case port.Ephemeral:
		case port.Scope == surface.ScopeNetwork:
			v.Ports = append(v.Ports, row)
		default:
			v.Local = append(v.Local, row)
		}
	}
	slices.SortStableFunc(v.Ports, func(a, b portRow) int {
		return slices.Index(reachOrder, a.Firewall) - slices.Index(reachOrder, b.Firewall)
	})
	if ch := rep.Changes; ch != nil {
		v.Delta = rep.Score - ch.ScoreBefore
		for _, c := range ch.Items {
			text := c.Title
			switch c.Kind {
			case surface.ChangeFinding:
				text = "Hallazgo nuevo: " + text
			case surface.ChangeResolved:
				text = "Resuelto: " + text
			}
			v.Changes = append(v.Changes, surfaceChange{slices.Contains([]string{surface.ChangeNew, surface.ChangeWorse, surface.ChangeFinding}, c.Kind), text})
		}
	}
	return v
}

func newPortRow(p surface.Port) portRow {
	r := portRow{Port: p, Reach: p.Firewall, ReachName: reachNames[p.Firewall], Who: cmp.Or(p.Process, "No se sabe")}
	if p.Firewall == surface.FirewallLimited && p.FirewallLimit != "" {
		r.ReachName = "Solo " + p.FirewallLimit
	}
	if p.PID > 0 {
		r.Who += " (" + strconv.Itoa(p.PID) + ")"
	}
	r.Origin, r.Suspect = p.Origin()
	return r
}

func surfaceVerdict(rep *surface.Report) string {
	if rep.Exposed == 0 {
		return "Ningún servicio escucha en la red."
	}
	text := plural(rep.Exposed, "servicio escucha en la red", "servicios escuchan en la red")
	if rep.Firewall == nil {
		return text + ". El firewall no se pudo evaluar."
	}
	var parts []string
	if n := rep.Reachable - rep.Limited; n > 0 {
		parts = append(parts, fmt.Sprintf("a %d llega cualquiera", n))
	}
	if n := rep.Limited; n > 0 {
		parts = append(parts, fmt.Sprintf("a %d solo se llega desde algunas redes", n))
	}
	if n := rep.Exposed - rep.Reachable; n > 0 {
		parts = append(parts, map[bool]string{true: "a 1 lo bloquea el firewall", false: fmt.Sprintf("a %d los bloquea el firewall", n)}[n == 1])
	}
	return text + ": " + list(parts) + "."
}

// Firewall es qué hace el firewall con lo que llega de la red, dicho igual en
// la terminal, en el informe y en la consola.
type Firewall struct {
	State string `json:"state"`
	Text  string `json:"text"`
}

// Valores de Firewall.State.
const (
	FirewallOn      = "on"      // bloquea lo que no permite una regla
	FirewallOpen    = "open"    // deja pasar lo que no bloquea una regla
	FirewallOff     = "off"     // desactivado o sin reglas: no filtra nada
	FirewallUnknown = "unknown" // no se ha podido leer o evaluar
)

// NewFirewall resume el firewall de un análisis de superficie.
func NewFirewall(fw *surface.Firewall) Firewall {
	if fw == nil {
		return Firewall{FirewallUnknown, "sin evaluar"}
	}
	rules := " (" + plural(fw.InboundRules, "regla de entrada", "reglas de entrada") + ")"
	if fw.Linux() || strings.Contains(fw.Source, "tables") {
		switch fw.InputPolicy {
		case "":
			return Firewall{FirewallOff, "sin reglas de entrada: no filtra nada"}
		case surface.PolicyAccept:
			return Firewall{FirewallOpen, fw.Source + ", permite la entrada por defecto" + rules}
		case surface.PolicyUnknown:
			return Firewall{FirewallUnknown, fw.Source + ", con condiciones que Adarve no evalúa" + rules}
		}
		return Firewall{FirewallOn, fw.Source + ", bloquea la entrada por defecto" + rules}
	}
	// Con varias redes, cuenta la peor.
	out := Firewall{State: FirewallOn}
	var parts []string
	for _, p := range fw.Active() {
		what := "bloquea la entrada por defecto"
		switch {
		case !p.Enabled:
			what, out.State = "desactivado", FirewallOff
		case p.BlockAll:
			what = "bloquea todas las conexiones entrantes"
		case !p.BlockInbound:
			what = "permite la entrada por defecto"
			if out.State == FirewallOn {
				out.State = FirewallOpen
			}
		}
		parts = append(parts, "perfil "+p.Name+", "+what)
	}
	if len(parts) == 0 {
		return Firewall{FirewallUnknown, "no se ha podido leer el estado de sus perfiles"}
	}
	out.Text = strings.Join(parts, "; ") + rules
	return out
}

// paint es su color en la terminal.
func (f Firewall) paint(s Style) func(string) string {
	switch f.State {
	case FirewallOn:
		return s.Green
	case FirewallOff:
		return s.Red
	}
	return s.Yellow
}

// fixCommand es la orden que limita el hallazgo a la red local, si la hay.
func fixCommand(f surface.Finding) string {
	switch {
	case len(f.FirewallRules) == 0:
		return ""
	case f.RemoteAccess():
		return "adarve surface fix " + f.ID + " --include-remote --apply"
	}
	return "adarve surface fix " + f.ID + " --apply"
}

// shareAccess es quién entra en un recurso compartido y qué puede hacer.
func shareAccess(sh surface.Share) string {
	var acc []string
	for _, a := range sh.Access {
		x := a.Account + ": " + cmp.Or(map[string]string{"Full": "control total", "Change": "cambiar", "Read": "leer"}[a.Right], a.Right)
		if a.Deny {
			x += " (denegado)"
		}
		acc = append(acc, x)
	}
	return strings.Join(append(acc, sh.Options...), " · ")
}
