package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/Ruby570bocadito/adarve/internal/exceptions"
	"github.com/Ruby570bocadito/adarve/internal/remediate"
	"github.com/Ruby570bocadito/adarve/internal/report"
	"github.com/Ruby570bocadito/adarve/internal/ui"
)

// Los cambios que se piden desde la consola. Ver
// docs/adr/0012-cambios-desde-la-consola.md: la página elige, aquí se
// calcula el plan, la terminal enseña el plan y su código, y solo se ejecuta
// ese plan si alguien escribe el código en la página.

// actions dice si desde esta consola se pueden aplicar cambios y, si no, qué
// hacer para poder.
func (b *uiBackend) actions() ui.Actions {
	switch {
	case b.readOnly:
		return ui.Actions{Reason: "La consola está abierta en solo lectura. Ciérrala en la terminal y ábrela sin --read-only para poder aplicar cambios."}
	case !b.info.IsAdmin && b.info.Family == "windows":
		return ui.Actions{Reason: "Para aplicar cambios hacen falta privilegios: abre PowerShell como administrador y ejecuta adarve ui."}
	case !b.info.IsAdmin:
		return ui.Actions{Reason: "Para aplicar cambios hacen falta privilegios: abre la consola con sudo adarve ui."}
	case !b.terminal:
		return ui.Actions{Reason: "La consola no se abrió desde una terminal, así que no hay dónde enseñar el código que autoriza los cambios. Ejecuta adarve ui en una terminal."}
	}
	return ui.Actions{Enabled: true}
}

// Prepare calcula un cambio pedido desde la página, sin aplicarlo.
func (b *uiBackend) Prepare(ctx context.Context, req ui.ActionRequest) (*ui.Prepared, error) {
	p, err := b.prepare(ctx, req)
	if err != nil {
		return nil, err
	}
	p.Done = func(res *ui.JobResult, err error) { tell(p.Title, res, err) }
	return p, nil
}

func (b *uiBackend) prepare(ctx context.Context, req ui.ActionRequest) (*ui.Prepared, error) {
	switch req.Kind {
	case ui.KindHarden:
		return b.prepareHarden(ctx, req)
	case ui.KindRollback:
		return b.prepareRollback(req)
	case ui.KindSurfaceFix:
		return b.prepareSurfaceFix(ctx, req)
	case ui.KindExceptionAdd:
		return b.prepareExceptionAdd(req)
	case ui.KindExceptionRemove:
		return b.prepareExceptionRemove(req)
	}
	return nil, ui.Refuse("no se conoce el cambio %q", req.Kind)
}

func (b *uiBackend) prepareHarden(ctx context.Context, req ui.ActionRequest) (*ui.Prepared, error) {
	f := hardenFlags{profile: b.profile, wave: req.Wave, ids: req.Rules, includeRemote: req.Remote}
	if len(f.ids) > 0 && f.wave == 0 {
		// Elegidos uno a uno, con su riesgo a la vista: la ola no limita.
		f.wave = 3
	}
	p, err := b.planHarden(ctx, f)
	if err != nil {
		return nil, ui.Refuse("%s", err)
	}
	planned, remote := p.planned()
	if len(planned) == 0 {
		return nil, ui.Refuse("no hay nada que aplicar: %s", firstNonEmpty(leftOut(p.items), "esos controles ya están bien"))
	}
	pr := &ui.Prepared{Kind: ui.KindHarden, Remote: remote > 0,
		Title: "Aplicar " + count(len(planned), "cambio", "cambios") + " en " + b.info.Hostname, Items: actionItems(planned)}
	reboot := 0
	for _, it := range planned {
		if it.Rule.Remediation.RebootRequired {
			reboot++
		}
	}
	p.wave = highestWave(planned) // en el historial, la que se aplica y no el tope
	if remote > 0 {
		pr.Warnings = append(pr.Warnings, remoteWarning)
	}
	if reboot > 0 {
		pr.Warnings = append(pr.Warnings, "Hay que reiniciar para completar "+count(reboot, "cambio", "cambios")+".")
	}
	if out := leftOut(p.items); out != "" && len(req.Rules) > 0 {
		pr.Warnings = append(pr.Warnings, "Quedan fuera "+out+".")
	}
	pr.Run = func(ctx context.Context, h ui.RunHooks) (*ui.JobResult, error) {
		before := b.lastScore()
		m, err := p.apply(ctx, b.hooks(ctx, h, len(planned)))
		if err != nil {
			return nil, err
		}
		res := changeResult(m)
		res.ScoreBefore = before
		b.rescan(ctx, h, res)
		return res, nil
	}
	return pr, nil
}

const remoteWarning = "Incluye cambios que pueden cortar el acceso remoto (SSH, RDP). Tras aplicarlos hay 2 minutos para confirmar que se puede entrar; si nadie lo confirma, se deshacen solos."

// leftOut cuenta los controles del plan que no se aplicarían, con el motivo.
func leftOut(items []*remediate.Item) string {
	reasons := []struct {
		status remediate.ItemStatus
		why    string
	}{
		{remediate.ItemManual, "se corrigen a mano"},
		{remediate.ItemWave, "tienen más riesgo que la ola elegida"},
		{remediate.ItemRemote, "pueden cortar el acceso remoto"},
		{remediate.ItemGPO, "los gestiona una GPO del dominio"},
		{remediate.ItemUnsupported, "no se pueden aplicar en esta plataforma"},
		{remediate.ItemCaptureError, "no se pudo leer su estado"},
		{remediate.ItemNothing, "ya están como se pide"},
	}
	var parts []string
	for _, r := range reasons {
		var ids []string
		for _, it := range items {
			if it.Status == r.status {
				ids = append(ids, it.Rule.ID)
			}
		}
		if len(ids) > 0 {
			parts = append(parts, strings.Join(ids, ", ")+" ("+r.why+")")
		}
	}
	return strings.Join(parts, "; ")
}

func actionItems(items []*remediate.Item) []ui.ActionItem {
	out := make([]ui.ActionItem, 0, len(items))
	for _, it := range items {
		out = append(out, ui.ActionItem{ID: it.Rule.ID, Title: it.Rule.Title, Severity: string(it.Rule.Severity),
			Steps: stepTexts(it), Remote: it.Remote(), Reboot: it.Rule.Remediation.RebootRequired})
	}
	return out
}

func (b *uiBackend) prepareRollback(req ui.ActionRequest) (*ui.Prepared, error) {
	store := snapshotStore()
	m, err := store.Load(req.Change)
	if err != nil {
		return nil, ui.NotFound("%s", err)
	}
	pr := &ui.Prepared{Kind: ui.KindRollback}
	remote := false
	shown := map[int]bool{}
	for i := len(m.Entries) - 1; i >= 0; i-- {
		e := m.Entries[i]
		if e.Attempted && !e.RolledBack {
			pr.Items = append(pr.Items, ui.ActionItem{ID: e.RuleID, Title: e.Describe(), Remote: e.RemoteAccess})
			remote = remote || e.RemoteAccess
			shown[e.Seq] = true
		}
	}
	if len(pr.Items) == 0 {
		return nil, ui.Refuse("el cambio %s ya está deshecho", m.ID)
	}
	pr.Title = fmt.Sprintf("Deshacer el cambio del %s: %s", m.CreatedAt.Local().Format("02/01/2006 15:04"),
		count(len(pr.Items), "valor vuelve a como estaba", "valores vuelven a como estaban"))
	if remote {
		pr.Warnings = append(pr.Warnings, "Toca ajustes del acceso remoto: al terminar, comprueba que se puede abrir una sesión nueva.")
	}
	pr.Run = func(ctx context.Context, h ui.RunHooks) (*ui.JobResult, error) {
		before := b.lastScore()
		m, err := rollbackShown(ctx, store, m.ID, shown)
		if m == nil {
			return nil, err
		}
		left, total := m.Pending(), len(shown)
		h.Progress(ui.Progress{Done: total, Total: total})
		res := &ui.JobResult{ChangeID: m.ID, Status: m.Status, ScoreBefore: before,
			Summary: count(total-left, "valor restaurado", "valores restaurados") + "."}
		if left > 0 {
			res.Summary = fmt.Sprintf("%d de %d valores restaurados.", total-left, total)
		}
		b.rescan(ctx, h, res)
		return res, err
	}
	return pr, nil
}

// rollbackShown deshace lo que se enseñó al pedirlo. El manifiesto es nil si no
// se ha tocado nada.
func rollbackShown(ctx context.Context, store *remediate.Store, id string, shown map[int]bool) (*remediate.Manifest, error) {
	unlock, err := store.Lock()
	if err != nil {
		return nil, err
	}
	defer unlock()
	// Se relee con el bloqueo tomado. Lo que ya se haya deshecho mientras tanto
	// (el dead-man switch, otro rollback) no importa; que haya más, sí: el
	// cambio seguía en marcha y nadie ha visto el resto.
	m, err := store.Load(id)
	if err != nil {
		return nil, err
	}
	for _, e := range m.Entries {
		if e.Attempted && !e.RolledBack && !shown[e.Seq] {
			return nil, errors.New("ese cambio seguía en marcha y ahora tiene más valores que deshacer: vuelve a pedirlo para verlos")
		}
	}
	if err := remediate.Rollback(ctx, m, nil); err != nil {
		return m, fmt.Errorf("no se ha podido deshacer todo: %w", err)
	}
	return m, nil
}

func (b *uiBackend) prepareSurfaceFix(ctx context.Context, req ui.ActionRequest) (*ui.Prepared, error) {
	if b.info.Family != "windows" {
		return nil, ui.Refuse("en Linux los puertos se cierran a mano por ahora: cada hallazgo explica cómo (ufw, firewalld)")
	}
	rep, err := analyzeSurface(ctx)
	if err != nil {
		return nil, err
	}
	rules, unknown := surfaceFixRules(rep, req.Findings)
	if len(unknown) > 0 {
		return nil, ui.Refuse("ya no hay ningún hallazgo %s: actualiza la exposición", strings.Join(unknown, ", "))
	}
	fix, err := planSurfaceFix(ctx, b.info.Hostname, rules, req.Remote)
	if err != nil {
		return nil, err
	}
	planned, remote := fix.planned()
	if len(planned) == 0 {
		return nil, ui.Refuse("no hay nada que limitar: %s", firstNonEmpty(leftOut(fix.items), "esos hallazgos no los abre ninguna regla del firewall"))
	}
	pr := &ui.Prepared{Kind: ui.KindSurfaceFix, Remote: remote > 0, Items: actionItems(planned),
		Title: "Limitar a la red local " + count(len(planned), "hallazgo", "hallazgos") + " en " + b.info.Hostname}
	if remote > 0 {
		pr.Warnings = append(pr.Warnings, remoteWarning)
	}
	if out := leftOut(fix.items); out != "" {
		pr.Warnings = append(pr.Warnings, "Quedan fuera "+out+".")
	}
	pr.Run = func(ctx context.Context, h ui.RunHooks) (*ui.JobResult, error) {
		m, err := fix.apply(ctx, b.hooks(ctx, h, len(planned)))
		if err != nil {
			return nil, err
		}
		res := changeResult(m)
		res.ScoreBefore = &rep.Score
		if after, err := analyzeSurface(ctx); err != nil {
			h.Event(ui.JobEvent{Kind: "warning", Message: "No se pudo repetir el análisis para ver la exposición final: " + err.Error()})
		} else {
			res.ScoreAfter = &after.Score
		}
		return res, nil
	}
	return pr, nil
}

func (b *uiBackend) prepareExceptionAdd(req ui.ActionRequest) (*ui.Prepared, error) {
	var hosts []string
	if req.OnlyHost {
		hosts = []string{b.info.Hostname}
	}
	e, r, err := newException(b.cfg, req.Rule, req.Reason, req.Expires, strings.TrimSpace(req.Owner), hosts)
	if err != nil {
		return nil, ui.Refuse("%s", err)
	}
	if _, err := exceptionsFile(); err != nil {
		return nil, ui.Refuse("%s", err) // al guardar se perderían las que no se leen
	}
	pr := &ui.Prepared{Kind: ui.KindExceptionAdd, Title: "Aceptar que " + r.ID + " no se cumple hasta el " + e.Expires,
		Items: []ui.ActionItem{{ID: r.ID, Title: r.Title, Severity: string(r.Severity), Steps: []string{
			"Motivo: " + e.Reason, "Responsable: " + e.Owner, "Vale para: " + scopeText(e.Hosts)}}}}
	pr.Run = func(ctx context.Context, h ui.RunHooks) (*ui.JobResult, error) {
		before := b.lastScore()
		renewed, err := saveException(e)
		if err != nil {
			return nil, err
		}
		res := &ui.JobResult{ScoreBefore: before, Summary: "Excepción añadida: el control deja de contar en la puntuación hasta el " + e.Expires + "."}
		if renewed {
			res.Summary = "Excepción renovada hasta el " + e.Expires + "."
		}
		b.rescan(ctx, h, res)
		return res, nil
	}
	return pr, nil
}

func (b *uiBackend) prepareExceptionRemove(req ui.ActionRequest) (*ui.Prepared, error) {
	f, err := exceptionsFile()
	if err != nil {
		return nil, ui.Refuse("%s", err)
	}
	entries := f.Exact(req.Rule, req.Hosts)
	if len(entries) == 0 {
		return nil, ui.Refuse("ya no hay ninguna excepción de %s para %s", req.Rule, scopeText(req.Hosts))
	}
	pr := &ui.Prepared{Kind: ui.KindExceptionRemove, Title: "Retirar la excepción de " + req.Rule}
	for _, e := range entries {
		pr.Items = append(pr.Items, ui.ActionItem{ID: e.Rule, Title: e.Reason,
			Steps: []string{"Responsable: " + e.Owner, "Valía para: " + scopeText(e.Hosts), "Caducaba: " + e.Expires}})
	}
	pr.Run = func(ctx context.Context, h ui.RunHooks) (*ui.JobResult, error) {
		before := b.lastScore()
		var after string
		err := editExceptions(func(f *exceptions.File) error {
			if err := f.Remove(entries); err != nil {
				return err
			}
			after = afterRemoval(f, entries, b.info.Hostname, time.Now())
			return nil
		})
		if err != nil {
			return nil, err
		}
		res := &ui.JobResult{ScoreBefore: before, Summary: "Excepción retirada" + after}
		b.rescan(ctx, h, res)
		return res, nil
	}
	return pr, nil
}

// hooks lleva a la página lo que pasa durante un cambio y le pregunta si se
// sigue pudiendo entrar. El dead-man switch va siempre armado.
func (b *uiBackend) hooks(ctx context.Context, h ui.RunHooks, total int) changeHooks {
	done := 0
	return changeHooks{
		source: "console", deadman: true, timeout: defaultConfirm,
		confirm: func(t time.Duration) bool { return h.Confirm(ctx, t) },
		notice: func(msg string, warn bool) {
			kind := "notice"
			if warn {
				kind = "warning"
			}
			h.Event(ui.JobEvent{Kind: kind, Message: msg})
		},
		events: func(e remediate.Event) {
			ev := ui.JobEvent{Kind: e.Kind}
			if e.Item != nil {
				ev.ID, ev.Title = e.Item.Rule.ID, e.Item.Rule.Title
			}
			switch e.Kind {
			case "item-start":
				h.Progress(ui.Progress{Done: done, Total: total, Title: ev.Title})
				return
			case "verified", "nothing":
				done++
			case "failed", "not-effective":
				done++
				ev.Message = e.Item.Message
			case "remote-reverted":
				if e.Err != nil {
					ev.Message = "No se pudo deshacer del todo: " + e.Err.Error() + ". El dead-man switch lo volverá a intentar."
				}
			}
			h.Progress(ui.Progress{Done: done, Total: total, Title: ev.Title})
			h.Event(ev)
		},
	}
}

// changeResult resume en qué quedó un cambio.
func changeResult(m *remediate.Manifest) *ui.JobResult {
	n, stuck := outcomes(m)
	var parts []string
	for _, p := range []struct{ outcome, one, many string }{
		{remediate.OutcomeVerified, "control reparado", "controles reparados"},
		{remediate.OutcomeFailed, "con error y restaurado", "con error y restaurados"},
		{remediate.OutcomeNotEffective, "sin efecto y restaurado", "sin efecto y restaurados"},
		{remediate.OutcomeReverted, "deshecho por no confirmar el acceso remoto", "deshechos por no confirmar el acceso remoto"},
		{remediate.OutcomeNothing, "que ya estaba bien", "que ya estaban bien"},
		{remediate.OutcomeInterrupted, "sin empezar", "sin empezar"},
	} {
		if n[p.outcome] > 0 {
			parts = append(parts, count(n[p.outcome], p.one, p.many))
		}
	}
	if stuck > 0 {
		parts = append(parts, count(stuck, "que no se ha podido deshacer del todo", "que no se han podido deshacer del todo"))
	}
	res := &ui.JobResult{ChangeID: m.ID, Status: m.Status, Reboot: m.RebootRequired, Summary: strings.Join(parts, ", ")}
	if res.Summary != "" {
		res.Summary += "."
	}
	return res
}

// rescan hace una ronda después de un cambio, para que la puntuación sea la
// de ahora. Si falla, el cambio sigue hecho: solo se avisa.
func (b *uiBackend) rescan(ctx context.Context, h ui.RunHooks, res *ui.JobResult) {
	if ctx.Err() != nil {
		return // la consola se está cerrando
	}
	h.Event(ui.JobEvent{Kind: "rescan"})
	rep, id, err := b.scan(ctx, "", nil)
	if err != nil {
		h.Event(ui.JobEvent{Kind: "warning", Message: "El cambio está hecho, pero la ronda de después ha fallado: " + err.Error()})
		return
	}
	res.ReportID = id
	if rep.Score.Scored {
		res.ScoreAfter = &rep.Score.Value
	}
}

// lastScore es la puntuación de la última ronda con el perfil de la consola, el
// mismo de la que se hace después del cambio (rescan); nil si no hay ninguna.
func (b *uiBackend) lastScore() *int {
	profile := b.State().ProfileID
	metas, err := b.Reports()
	if err != nil {
		return nil
	}
	for i := len(metas) - 1; i >= 0; i-- {
		if metas[i].Profile == profile && metas[i].Score.Scored && !metas[i].Filtered {
			return &metas[i].Score.Value
		}
	}
	return nil
}

func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// Authorize enseña en la terminal el plan entero y el código que lo
// autoriza. El plan se escribe completo a propósito: es lo que se va a
// ejecutar, aunque la página enseñe otra cosa.
func (b *uiBackend) Authorize(p *ui.Prepared, code string) (string, error) {
	if !b.terminal {
		return "", errors.New("la salida no es una terminal")
	}
	_, err := io.WriteString(stdout(), authorizationText(stdoutStyle(), p, code))
	return "", err
}

func authorizationText(s report.Style, p *ui.Prepared, code string) string {
	var w strings.Builder
	line := "  " + s.Dim(strings.Repeat("─", 72)) + "\n"
	w.WriteString("\n" + line)
	fmt.Fprintf(&w, "  %s %s\n", s.Yellow(report.Sym("▲")), s.Bold("La consola pide permiso para cambiar este equipo"))
	fmt.Fprintf(&w, "    %s\n\n", report.Clean(p.Title))
	for _, it := range p.Items {
		fmt.Fprintf(&w, "    %s "+report.Hang+"%s\n", s.Cyan(fmt.Sprintf("%-13s", report.Clean(it.ID))), report.Clean(it.Title))
		for _, st := range it.Steps {
			fmt.Fprintf(&w, "%s%s "+report.Hang+"%s\n", strings.Repeat(" ", 18), s.Dim("·"), s.Dim(report.Clean(st)))
		}
	}
	if len(p.Warnings) > 0 {
		w.WriteString("\n")
	}
	for _, warn := range p.Warnings {
		fmt.Fprintf(&w, "    %s %s\n", s.Yellow(report.Sym("⚠")), report.Clean(warn))
	}
	fmt.Fprintf(&w, "\n    Código  %s   %s\n", s.Bold(code[:3]+" "+code[3:]), s.Dim("vale 5 minutos y una sola vez"))
	// Con un plan largo, el título de arriba ya no está en la pantalla.
	fmt.Fprintf(&w, "    Para    "+report.Hang+"%s\n", report.Clean(p.Title))
	fmt.Fprintf(&w, "    %s\n", s.Dim("Escríbelo en la consola para aplicar justo esto. Si no lo has pedido tú, no lo uses y cierra con Ctrl+C."))
	w.WriteString(line + "\n")
	return w.String()
}

// tell deja en la terminal en qué quedó un cambio pedido desde la página.
func tell(title string, res *ui.JobResult, err error) {
	s := stdoutStyle()
	mark, lines := s.Green(report.Sym("✓")), []string{}
	if res != nil {
		lines = append(lines, res.Summary)
		if res.Status == remediate.StatusPartial || res.Status == remediate.StatusFailed {
			mark = s.Yellow(report.Sym("⚠"))
		}
	}
	if err != nil {
		mark, lines = s.Red(report.Sym("✗")), append(lines, err.Error())
	}
	say("  %s %s\n", mark, report.Clean(title))
	for _, l := range lines {
		say("    %s\n", s.Dim(report.Clean(l)))
	}
}

// showCurrentChange avisa de que se espera a que termine un cambio antes de
// cerrar la consola.
func showCurrentChange(title string) {
	s := stdoutStyle()
	say("\n  %s Hay un cambio en marcha (%s). Se cierra en cuanto termine lo que está aplicando; lo que no ha empezado se queda como está.\n",
		s.Yellow(report.Sym("⚠")), report.Clean(title))
}
