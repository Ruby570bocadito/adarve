package main

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Ruby570bocadito/adarve/internal/exceptions"
	"github.com/Ruby570bocadito/adarve/internal/remediate"
	"github.com/Ruby570bocadito/adarve/internal/ui"
)

// Los cambios de la demostración siguen los mismos pasos que los de verdad,
// pero solo cambian el equipo ficticio.

func (w *world) Authorize(p *ui.Prepared, code string) (string, error) {
	fmt.Printf("  código para «%s»: %s\n", p.Title, code)
	return code, nil // no hay una terminal a la vista: la página lo enseña
}

func (w *world) Prepare(ctx context.Context, req ui.ActionRequest) (*ui.Prepared, error) {
	switch req.Kind {
	case ui.KindHarden:
		return w.prepareHarden(ctx, req)
	case ui.KindRollback:
		return w.prepareRollback(req)
	case ui.KindSurfaceFix:
		return w.prepareSurface(req)
	case ui.KindExceptionAdd:
		return w.prepareException(req)
	case ui.KindExceptionRemove:
		return w.prepareExceptionRemove(req)
	}
	return nil, ui.Refuse("no se conoce el cambio %q", req.Kind)
}

func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

const remoteWarning = "Incluye cambios que pueden cortar el acceso remoto (SSH, RDP). Tras aplicarlos hay 2 minutos para confirmar que se puede entrar; si nadie lo confirma, se deshacen solos."

func (w *world) prepareHarden(ctx context.Context, req ui.ActionRequest) (*ui.Prepared, error) {
	plan, err := w.Plan(ctx)
	if err != nil {
		return nil, err
	}
	pr := &ui.Prepared{Kind: ui.KindHarden}
	var ids []string
	reboot := 0
	for _, it := range plan {
		chosen := slices.Contains(req.Rules, it.RuleID) || len(req.Rules) == 0 && it.Wave <= req.Wave && (req.Remote || !it.Remote)
		if !chosen || it.Status != string(remediate.ItemPlanned) {
			continue
		}
		ids = append(ids, it.RuleID)
		pr.Items = append(pr.Items, ui.ActionItem{ID: it.RuleID, Title: it.Title, Severity: it.Severity, Steps: it.Steps, Remote: it.Remote, Reboot: it.Reboot})
		pr.Remote = pr.Remote || it.Remote
		if it.Reboot {
			reboot++
		}
	}
	if len(ids) == 0 {
		return nil, ui.Refuse("no hay nada que aplicar: esos controles se corrigen a mano o ya están bien")
	}
	pr.Title = "Aplicar " + count(len(ids), "cambio", "cambios") + " en " + w.host.Hostname
	if pr.Remote {
		pr.Warnings = append(pr.Warnings, remoteWarning)
	}
	if reboot > 0 {
		pr.Warnings = append(pr.Warnings, "Hay que reiniciar para completar "+count(reboot, "cambio", "cambios")+".")
	}
	pr.Run = func(ctx context.Context, h ui.RunHooks) (*ui.JobResult, error) {
		return w.harden(ctx, h, pr.Items)
	}
	return pr, nil
}

func (w *world) pause(n int) { time.Sleep(time.Duration(n) * w.opt.pace) }

func (w *world) harden(ctx context.Context, h ui.RunHooks, items []ui.ActionItem) (*ui.JobResult, error) {
	before := w.score()
	var fixed, failed []string
	done := 0
	apply := func(it ui.ActionItem) {
		h.Progress(ui.Progress{Done: done, Total: len(items), Title: it.Title})
		w.pause(9)
		done++
		if it.ID == w.sc.stubborn {
			failed = append(failed, it.ID)
			h.Event(ui.JobEvent{Kind: "not-effective", ID: it.ID, Title: it.Title, Message: w.sc.stubbornWhy})
		} else {
			fixed = append(fixed, it.ID)
			h.Event(ui.JobEvent{Kind: "verified", ID: it.ID, Title: it.Title})
		}
		h.Progress(ui.Progress{Done: done, Total: len(items), Title: it.Title})
	}
	var remote []ui.ActionItem
	for _, it := range items {
		if it.Remote {
			remote = append(remote, it)
			continue
		}
		apply(it)
	}
	reverted := 0
	if len(remote) > 0 {
		h.Event(ui.JobEvent{Kind: "notice", Message: "Si no confirmas, lo deshace una tarea del sistema (dead-man switch), aunque se corte la sesión o se reinicie el equipo."})
		h.Event(ui.JobEvent{Kind: "remote-phase"})
		for _, it := range remote {
			apply(it)
		}
		if h.Confirm(ctx, 2*time.Minute) {
			h.Event(ui.JobEvent{Kind: "remote-confirmed"})
		} else {
			h.Event(ui.JobEvent{Kind: "remote-reverted"})
			reverted = len(remote)
			fixed = fixed[:len(fixed)-reverted]
		}
	}
	w.mu.Lock()
	for _, id := range fixed {
		delete(w.fails, id)
	}
	c := w.record(ui.KindHarden, time.Now(), fixed, failed, "console")
	res := &ui.JobResult{ChangeID: c.ID, Status: c.Status, Reboot: c.Reboot, ScoreBefore: before}
	w.mu.Unlock()
	parts := []string{}
	if n := len(fixed); n > 0 {
		parts = append(parts, count(n, "control reparado", "controles reparados"))
	}
	if n := len(failed); n > 0 {
		parts = append(parts, count(n, "sin efecto y restaurado", "sin efecto y restaurados"))
	}
	if reverted > 0 {
		parts = append(parts, count(reverted, "deshecho por no confirmar el acceso remoto", "deshechos por no confirmar el acceso remoto"))
	}
	res.Summary = strings.Join(parts, ", ") + "."
	return w.rescan(ctx, h, res)
}

func (w *world) score() *int {
	w.mu.Lock()
	defer w.mu.Unlock()
	if cur := w.current(); cur != nil {
		v := cur.Score.Value
		return &v
	}
	return nil
}

func (w *world) rescan(ctx context.Context, h ui.RunHooks, res *ui.JobResult) (*ui.JobResult, error) {
	h.Event(ui.JobEvent{Kind: "rescan"})
	id, err := w.round(ctx, w.prof.ID, time.Now(), nil)
	if err != nil {
		return nil, err
	}
	res.ReportID, res.ScoreAfter = id, w.score()
	return res, nil
}

func (w *world) prepareRollback(req ui.ActionRequest) (*ui.Prepared, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	c := w.change(req.Change)
	if c == nil {
		return nil, ui.NotFound("no existe el cambio %s", req.Change)
	}
	pr := &ui.Prepared{Kind: ui.KindRollback}
	for i := len(c.Entries) - 1; i >= 0; i-- {
		if e := c.Entries[i]; !e.RolledBack {
			pr.Items = append(pr.Items, ui.ActionItem{ID: e.RuleID, Title: e.Description, Remote: e.Remote})
		}
	}
	if len(pr.Items) == 0 {
		return nil, ui.Refuse("el cambio %s ya está deshecho", c.ID)
	}
	pr.Title = fmt.Sprintf("Deshacer el cambio del %s: %s", c.CreatedAt.Local().Format("02/01/2006 15:04"),
		count(len(pr.Items), "valor vuelve a como estaba", "valores vuelven a como estaban"))
	pr.Run = func(ctx context.Context, h ui.RunHooks) (*ui.JobResult, error) {
		before := w.score()
		w.pause(12)
		w.mu.Lock()
		for i := range c.Entries {
			if !c.Entries[i].RolledBack {
				c.Entries[i].RolledBack = true
				c.RolledBack++
				if w.cat.Rule(c.Entries[i].RuleID) != nil {
					w.fails[c.Entries[i].RuleID] = true
				}
			}
		}
		c.Status, c.Undoable = remediate.StatusRolledBack, false
		w.mu.Unlock()
		n := len(pr.Items)
		h.Progress(ui.Progress{Done: n, Total: n})
		return w.rescan(ctx, h, &ui.JobResult{ChangeID: c.ID, Status: remediate.StatusRolledBack, ScoreBefore: before,
			Summary: count(n, "valor restaurado", "valores restaurados") + "."})
	}
	return pr, nil
}

// remoteFindings son los hallazgos cuyo arreglo puede cortar el acceso
// remoto, como en "adarve surface fix".
var remoteFindings = []string{"SURF-PORT-22", "SURF-PORT-3389"}

func (w *world) prepareSurface(req ui.ActionRequest) (*ui.Prepared, error) {
	if w.host.Family != "windows" {
		return nil, ui.Refuse("en Linux los puertos se cierran a mano por ahora: cada hallazgo explica cómo (ufw, firewalld)")
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	rep := w.exposure()
	pr := &ui.Prepared{Kind: ui.KindSurfaceFix}
	names := map[string]string{}
	for _, r := range w.inv.Firewall.Rules {
		names[r.ID] = r.Name
	}
	var fwRules []string
	for _, f := range rep.Findings {
		remote := slices.Contains(remoteFindings, f.ID)
		if len(f.FirewallRules) == 0 || len(req.Findings) > 0 && !slices.Contains(req.Findings, f.ID) || remote && !req.Remote {
			continue
		}
		it := ui.ActionItem{ID: f.ID, Title: f.Title, Severity: string(f.Severity), Remote: remote}
		for _, id := range f.FirewallRules {
			it.Steps = append(it.Steps, fmt.Sprintf("regla «%s»: cualquier dirección → red local", names[id]))
			fwRules = append(fwRules, id)
		}
		pr.Items = append(pr.Items, it)
		pr.Remote = pr.Remote || remote
	}
	if len(pr.Items) == 0 {
		return nil, ui.Refuse("no hay nada que limitar con esos criterios")
	}
	pr.Title = "Limitar a la red local " + count(len(pr.Items), "hallazgo", "hallazgos") + " en " + w.host.Hostname
	if pr.Remote {
		pr.Warnings = append(pr.Warnings, remoteWarning)
	}
	pr.Run = func(ctx context.Context, h ui.RunHooks) (*ui.JobResult, error) {
		var ids []string
		for i, it := range pr.Items {
			h.Progress(ui.Progress{Done: i, Total: len(pr.Items), Title: it.Title})
			w.pause(9)
			h.Event(ui.JobEvent{Kind: "verified", ID: it.ID, Title: it.Title})
			ids = append(ids, it.ID)
		}
		h.Progress(ui.Progress{Done: len(pr.Items), Total: len(pr.Items)})
		if pr.Remote && !h.Confirm(ctx, 2*time.Minute) {
			h.Event(ui.JobEvent{Kind: "remote-reverted"})
			return &ui.JobResult{Status: remediate.StatusFailed, ScoreBefore: &rep.Score, ScoreAfter: &rep.Score,
				Summary: "No se ha confirmado el acceso remoto: todo vuelve a como estaba."}, nil
		}
		w.mu.Lock()
		defer w.mu.Unlock()
		fw := *w.inv.Firewall
		fw.Rules = slices.Clone(fw.Rules)
		for i := range fw.Rules {
			if slices.Contains(fwRules, fw.Rules[i].ID) {
				fw.Rules[i].Remote = "LocalSubnet"
			}
		}
		w.inv.Firewall = &fw
		c := w.record(ui.KindSurfaceFix, time.Now(), ids, nil, "console")
		after := w.exposure()
		return &ui.JobResult{ChangeID: c.ID, Status: c.Status, ScoreBefore: &rep.Score, ScoreAfter: &after.Score,
			Summary: count(len(ids), "hallazgo limitado", "hallazgos limitados") + " a la red local."}, nil
	}
	return pr, nil
}

func (w *world) prepareException(req ui.ActionRequest) (*ui.Prepared, error) {
	r := w.cat.Rule(req.Rule)
	if r == nil {
		return nil, ui.Refuse("no existe la regla %s", req.Rule)
	}
	exp, err := exceptions.ParseExpiry(req.Expires, time.Now())
	if err != nil {
		return nil, ui.Refuse("%s", err)
	}
	e := exceptions.Entry{Rule: r.ID, Reason: strings.TrimSpace(req.Reason), Owner: strings.TrimSpace(req.Owner),
		Created: time.Now().Format(exceptions.DateLayout), Expires: exp.Format(exceptions.DateLayout)}
	if e.Owner == "" {
		e.Owner = "ana"
	}
	if req.OnlyHost {
		e.Hosts = []string{w.host.Hostname}
	}
	if err := e.ValidateNew(time.Now()); err != nil {
		return nil, ui.Refuse("%s", err)
	}
	pr := &ui.Prepared{Kind: ui.KindExceptionAdd, Title: "Aceptar que " + r.ID + " no se cumple hasta el " + e.Expires,
		Items: []ui.ActionItem{{ID: r.ID, Title: r.Title, Severity: string(r.Severity), Steps: []string{"Motivo: " + e.Reason, "Responsable: " + e.Owner}}}}
	pr.Run = func(ctx context.Context, h ui.RunHooks) (*ui.JobResult, error) {
		before := w.score()
		w.mu.Lock()
		w.exc.Upsert(e)
		w.mu.Unlock()
		return w.rescan(ctx, h, &ui.JobResult{ScoreBefore: before,
			Summary: "Excepción añadida: el control deja de contar en la puntuación hasta el " + e.Expires + "."})
	}
	return pr, nil
}

func (w *world) prepareExceptionRemove(req ui.ActionRequest) (*ui.Prepared, error) {
	w.mu.Lock()
	entries := w.exc.Exact(req.Rule, req.Hosts)
	w.mu.Unlock()
	if len(entries) == 0 {
		return nil, ui.Refuse("ya no hay ninguna excepción de %s para esos equipos", req.Rule)
	}
	pr := &ui.Prepared{Kind: ui.KindExceptionRemove, Title: "Retirar la excepción de " + req.Rule}
	for _, e := range entries {
		scope := "todos los equipos"
		if len(e.Hosts) > 0 {
			scope = strings.Join(e.Hosts, ", ")
		}
		pr.Items = append(pr.Items, ui.ActionItem{ID: e.Rule, Title: e.Reason, Steps: []string{"Responsable: " + e.Owner, "Valía para: " + scope, "Caducaba: " + e.Expires}})
	}
	pr.Run = func(ctx context.Context, h ui.RunHooks) (*ui.JobResult, error) {
		before := w.score()
		w.mu.Lock()
		err := w.exc.Remove(entries)
		w.mu.Unlock()
		if err != nil {
			return nil, err
		}
		return w.rescan(ctx, h, &ui.JobResult{ScoreBefore: before, Summary: "Excepción retirada: el control vuelve a contar en la puntuación."})
	}
	return pr, nil
}

var _ ui.Backend = (*world)(nil)
