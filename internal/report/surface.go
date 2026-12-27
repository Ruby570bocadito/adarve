package report

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/Ruby570bocadito/adarve/internal/surface"
	"github.com/Ruby570bocadito/adarve/pkg/rule"
)

var severityMany = map[rule.Severity]string{rule.SevCritical: "críticos", rule.SevHigh: "altos", rule.SevMedium: "medios", rule.SevLow: "bajos", rule.SevInfo: "informativos"}

// SurfaceConsole escribe el análisis de superficie de ataque para humanos.
// Sin all, los servicios que solo escuchan en el propio equipo se resumen.
func SurfaceConsole(w io.Writer, rep *surface.Report, all bool, s Style) {
	w = SafeWriter(w) // nombres de procesos, recursos y cuentas: sin secuencias de escape
	line := s.Dim(strings.Repeat("─", 72))
	host := rep.Host
	fmt.Fprintln(w)
	fmt.Fprintf(w, "  %s  %s %s\n", s.Bold(s.Cyan(Sym("▲")+" ADARVE")), s.Dim("·"), s.Dim("superficie de ataque  "+rep.Version))
	fmt.Fprintln(w, "  "+line)
	fmt.Fprintf(w, "  %s "+Hang+"%s %s\n", s.Dim(pad("Equipo", 9)), s.Bold(host.Hostname), s.Dim("· "+host.DisplayName()))
	local, ephemeral := 0, 0
	for _, p := range rep.Ports {
		switch {
		case p.Ephemeral:
			ephemeral++
		case p.Scope != surface.ScopeNetwork:
			local++
		}
	}
	reach := fmt.Sprintf("%d en la red", rep.Exposed)
	if rep.Firewall != nil {
		open := rep.Reachable - rep.Limited
		reach += " · " + s.Bold(plural(open, "abierto", "abiertos")+" a cualquiera") +
			" · " + plural(rep.Limited, "limitado", "limitados") + " a ciertas redes · " + plural(rep.Exposed-rep.Reachable, "filtrado", "filtrados")
	} else {
		reach = s.Bold(reach)
	}
	fmt.Fprintf(w, "  %s "+Hang+"%s · %s\n", s.Dim(pad("Servicios", 9)), reach, plural(local, "solo local", "solo locales"))
	fw := NewFirewall(rep.Firewall)
	fmt.Fprintf(w, "  %s "+Hang+"%s\n", s.Dim(pad("Firewall", 9)), fw.paint(s)(fw.Text))

	fmt.Fprintln(w)
	c := scoreColor(s, rep.Score)
	fmt.Fprintf(w, "  %s  %s %s  %s\n", s.Bold("EXPOSICIÓN"), c(s.Bold(fmt.Sprintf("%3d/100", rep.Score))), c(s.Bold(rep.Grade)), bar(s, rep.Score, 32))
	counts := map[rule.Severity]int{}
	for _, f := range rep.Findings {
		counts[f.Severity]++
	}
	var parts []string
	for _, sev := range rule.Severities {
		if n := counts[sev]; n > 0 {
			parts = append(parts, plural(n, strings.ToLower(SeverityLabel(sev)), severityMany[sev]))
		}
	}
	summary := s.Green(Sym("✓") + " sin hallazgos")
	if len(rep.Findings) > 0 {
		summary = s.Red(Sym("✗")+" "+plural(len(rep.Findings), "hallazgo", "hallazgos")) + s.Dim(" ("+strings.Join(parts, ", ")+")")
	}
	fmt.Fprintf(w, "              "+Hang+"%s\n", summary)
	surfaceChanges(w, rep, s)

	if len(rep.Findings) > 0 {
		fmt.Fprintln(w)
		fmt.Fprintf(w, "  %s %s\n", s.Bold("HALLAZGOS"), s.Dim(fmt.Sprintf("(%d)", len(rep.Findings))))
		fmt.Fprintln(w, "  "+line)
		for _, f := range rep.Findings {
			sev := f.Severity
			fmt.Fprintf(w, "  %s %s %s "+Hang+"%s\n", s.Red(Sym("✗")), s.Severity(sev), s.Cyan(pad(f.Subject, 10)), f.Title)
			fmt.Fprintf(w, "  %s "+Hang+"%s\n", strings.Repeat(" ", 21), s.Dim(f.Detail))
			fmt.Fprintf(w, "  %s "+Hang+"%s\n", strings.Repeat(" ", 21), s.Green(Sym("→")+" "+f.Fix))
		}
	}

	fmt.Fprintln(w)
	var tb Table
	tb.Indent = "  "
	header := []any{Styled("PUERTO", s.Dim), Styled("DIRECCIÓN", s.Dim)}
	if all { // sin --all, todo lo que sale escucha en la red
		header = append(header, Styled("ALCANCE", s.Dim))
	}
	if rep.Firewall != nil {
		header = append(header, Styled("FIREWALL", s.Dim))
	}
	tb.Row(append(header, Styled("PROCESO", s.Dim), Styled("SERVICIO", s.Dim))...)
	for _, p := range rep.Ports {
		if !all && (p.Scope != surface.ScopeNetwork || p.Ephemeral) {
			continue
		}
		proc := p.Process
		if p.PID > 0 {
			proc = strings.TrimSpace(proc + " (" + strconv.Itoa(p.PID) + ")")
		}
		if len(p.Services) > 0 {
			proc += " · " + strings.Join(p.Services, ", ")
		}
		procCell := Styled(truncate(proc, 46), nil)
		if proc == "" {
			procCell = Styled("?", s.Dim)
		}
		// Solo lo que conviene revisar: la tabla ya es ancha.
		if text, warn := p.Origin(); warn {
			if proc == "" {
				proc = "?"
			}
			procCell = Styled(truncate(proc+" · "+text, 46), s.Yellow)
		}
		row := []any{fmt.Sprintf("%d/%s", p.Port, p.Proto), truncate(strings.Join(p.Addresses, ", "), 28)}
		switch {
		case !all:
		case p.Ephemeral:
			row = append(row, Styled("cliente", s.Dim))
		case p.Scope == surface.ScopeLoopback:
			row = append(row, Styled("local", s.Dim))
		default:
			row = append(row, Styled("red", s.Yellow))
		}
		if rep.Firewall != nil {
			switch p.Firewall {
			case surface.FirewallOpen:
				row = append(row, Styled("abierto", s.Red))
			case surface.FirewallLimited:
				row = append(row, Styled(truncate("limitado: "+p.FirewallLimit, 30), s.Yellow))
			case surface.FirewallFiltered:
				row = append(row, Styled("filtrado", s.Green))
			default:
				row = append(row, Styled("—", s.Dim))
			}
		}
		tb.Row(append(row, procCell, p.Known)...)
	}
	title := "SERVICIOS EN LA RED"
	if all {
		title = "PUERTOS A LA ESCUCHA"
	}
	fmt.Fprintf(w, "  %s %s\n", s.Bold(title), s.Dim(fmt.Sprintf("(%d)", tb.Len()-1)))
	fmt.Fprintln(w, "  "+line)
	if tb.Len() == 1 {
		fmt.Fprintf(w, "  %s\n", s.Green(Sym("✓")+" Ningún servicio escucha en la red."))
	} else {
		tb.Write(w)
	}
	if !all && local+ephemeral > 0 {
		var more []string
		if local > 0 {
			more = append(more, plural(local, "solo local", "solo locales"))
		}
		if ephemeral > 0 {
			more = append(more, plural(ephemeral, "puerto de cliente", "puertos de cliente"))
		}
		fmt.Fprintf(w, "  %s\n", s.Dim("+ "+strings.Join(more, " y ")+" (adarve surface --all)"))
	}

	if len(rep.Shares) > 0 {
		fmt.Fprintln(w)
		fmt.Fprintf(w, "  %s %s\n", s.Bold("RECURSOS COMPARTIDOS"), s.Dim(fmt.Sprintf("(%d)", len(rep.Shares))))
		fmt.Fprintln(w, "  "+line)
		tb := Table{Indent: "  "}
		for _, sh := range rep.Shares {
			var acc []string
			for _, a := range sh.Access {
				x := a.Account + ": " + a.Right
				if a.Deny {
					x += " (denegado)"
				}
				acc = append(acc, x)
			}
			acc = append(acc, sh.Options...)
			path := sh.Path
			if path == sh.Name {
				path = ""
			}
			tb.Row(Styled(sh.Kind, s.Dim), sh.Name, Styled(path, s.Dim), Styled(strings.Join(acc, " · "), s.Dim))
		}
		tb.Write(w)
	}
	if len(rep.Admins) > 0 {
		fmt.Fprintln(w)
		fmt.Fprintf(w, "  %s %s\n", s.Bold("ADMINISTRADORES"), s.Dim(fmt.Sprintf("(%d)", len(rep.Admins))))
		fmt.Fprintln(w, "  "+line)
		tb := Table{Indent: "  "}
		for _, a := range rep.Admins {
			tb.Row(a.Name, Styled(strings.Trim(strings.Join([]string{a.Kind, a.Source}, " · "), " ·"), s.Dim))
		}
		tb.Write(w)
	}

	fmt.Fprintln(w)
	for _, n := range rep.Notes {
		fmt.Fprintf(w, "  %s %s\n", s.Yellow("!"), s.Dim(n))
	}
	if rep.Firewall == nil {
		fmt.Fprintf(w, "  %s %s\n", s.Dim("·"), s.Dim("Sin evaluar el firewall, cada puerto en la red se muestra como accesible, aunque puede estar filtrado."))
	}
	fmt.Fprintln(w)
}

// surfaceChanges muestra lo que ha cambiado desde el último análisis
// guardado: primero lo que aumenta la exposición.
func surfaceChanges(w io.Writer, rep *surface.Report, s Style) {
	w = SafeWriter(w)
	ch := rep.Changes
	if ch == nil {
		return
	}
	since := ch.Since.Local().Format("02/01/2006 15:04")
	if len(ch.Items) == 0 {
		fmt.Fprintf(w, "              %s\n", s.Dim("Sin cambios en la exposición desde el "+since+"."))
		return
	}
	fmt.Fprintln(w)
	delta := ""
	if d := rep.Score - ch.ScoreBefore; d != 0 {
		delta = fmt.Sprintf(" · exposición %d → %d", ch.ScoreBefore, rep.Score)
	}
	fmt.Fprintf(w, "  %s %s\n", s.Bold("CAMBIOS DESDE EL "+since), s.Dim(fmt.Sprintf("(%d)%s", len(ch.Items), delta)))
	fmt.Fprintln(w, "  "+s.Dim(strings.Repeat("─", 72)))
	for _, c := range ch.Items {
		var sym string
		switch c.Kind {
		case surface.ChangeNew:
			sym = s.Red("+")
		case surface.ChangeWorse:
			sym = s.Red(Sym("↑"))
		case surface.ChangeBetter:
			sym = s.Green(Sym("↓"))
		case surface.ChangeGone:
			sym = s.Green("-")
		case surface.ChangeFinding:
			sym = s.Red("!")
		case surface.ChangeResolved:
			sym = s.Green(Sym("✓"))
		}
		text := c.Title
		switch c.Kind {
		case surface.ChangeFinding:
			text = "Hallazgo nuevo (" + strings.ToLower(SeverityLabel(c.Severity)) + "): " + text
		case surface.ChangeResolved:
			text = "Resuelto: " + text
		}
		fmt.Fprintf(w, "  %s %s\n", sym, text)
	}
}
