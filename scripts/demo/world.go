package main

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Ruby570bocadito/adarve/internal/engine"
	"github.com/Ruby570bocadito/adarve/internal/exceptions"
	"github.com/Ruby570bocadito/adarve/internal/platform"
	"github.com/Ruby570bocadito/adarve/internal/remediate"
	"github.com/Ruby570bocadito/adarve/internal/report"
	"github.com/Ruby570bocadito/adarve/internal/schedule"
	"github.com/Ruby570bocadito/adarve/internal/surface"
	"github.com/Ruby570bocadito/adarve/internal/ui"
	"github.com/Ruby570bocadito/adarve/pkg/rule"
	"github.com/Ruby570bocadito/adarve/rules"
)

const version = "1.0.0"

// options son las variantes de la demostración, para ver cada estado de la
// consola.
type options struct {
	now time.Time
	// user: sin privilegios; hay controles sin evaluar y no se aplican cambios.
	user bool
	// empty: todavía no se ha hecho ninguna ronda.
	empty bool
	// pace es lo que tarda en leerse cada dato y cada paso de un cambio.
	pace time.Duration
}

// world es el equipo ficticio y su historia. Implementa ui.Backend: los
// cambios que se piden desde la consola cambian el equipo ficticio y la
// ronda siguiente lo nota.
type world struct {
	opt  options
	sc   *scenario
	host platform.Info
	cat  *rule.Catalog
	prof *rule.Profile
	mach *machine

	mu      sync.Mutex
	fails   map[string]bool
	exc     *exceptions.File
	reports []*engine.Report // de la más antigua a la actual
	ids     []string
	changes []*ui.ChangeDetail // de la más antigua a la más reciente
	inv     surface.Inventory
	prevSrf *surface.Report
}

func newWorld(sc *scenario, opt options) (*world, error) {
	cat := rule.NewCatalog()
	if err := cat.LoadFS(rules.FS, "rules/"); err != nil {
		return nil, err
	}
	// Como en un equipo real, las etiquetas de versión salen de la compilación.
	build, _ := strconv.Atoi(sc.host.Build)
	sc.host.Tags = append(sc.host.Tags, rule.BuildTags(build)...)
	w := &world{opt: opt, sc: sc, host: sc.host, cat: cat, prof: cat.Profiles[sc.profile], mach: &machine{},
		fails: map[string]bool{}, exc: &exceptions.File{Schema: exceptions.Schema}, inv: sc.surface(opt.now)}
	if w.prof == nil {
		return nil, fmt.Errorf("no existe el perfil %s", sc.profile)
	}
	if opt.user {
		w.host.IsAdmin = false
	} else {
		sc.denied = nil
	}
	if err := w.mach.install(); err != nil {
		return nil, err
	}
	ids := map[string]bool{}
	for _, r := range w.rules(sc.profile) {
		ids[r.ID] = true
		for _, given := range [][]any{sc.state[r.ID], sc.fine[r.ID]} {
			if n := len(leaves(r.Check, w.host.Tags)); len(given) > 0 && len(given) != n {
				return nil, fmt.Errorf("la demostración da %d valores a %s, que hace %d comprobaciones", len(given), r.ID, n)
			}
		}
	}
	used := slices.Concat(sc.fails, slices.Concat(sc.repaired...))
	for id := range sc.state {
		used = append(used, id)
	}
	for _, id := range used {
		if !ids[id] {
			return nil, fmt.Errorf("la demostración usa %s, que no está en el perfil %s", id, sc.profile)
		}
	}
	if err := w.history(); err != nil {
		return nil, err
	}
	w.mach.delay = opt.pace
	before := sc.surface(opt.now)
	sc.before(&before)
	w.prevSrf = surface.Analyze(before, w.host, version, opt.now.Add(-26*time.Hour))
	return w, nil
}

func (w *world) rules(profile string) []*rule.Rule {
	rs := w.cat.Select(w.host.Tags, profile)
	sort.Slice(rs, func(i, j int) bool { return rs[i].ID < rs[j].ID })
	return rs
}

// history hace las rondas anteriores: en cada una quedaban por reparar las
// brechas de ahora y las que se arreglaron después.
func (w *world) history() error {
	for _, id := range w.sc.fails {
		w.fails[id] = true
	}
	for _, e := range w.sc.exceptions {
		e.Created = w.opt.now.AddDate(0, 0, -40).Format(exceptions.DateLayout)
		e.Expires = w.opt.now.AddDate(0, 0, 50).Format(exceptions.DateLayout)
		w.exc.Upsert(e)
	}
	if w.opt.empty {
		return nil
	}
	rounds := len(w.sc.repaired) + 1
	for i := 0; i < rounds; i++ {
		for _, id := range slices.Concat(w.sc.repaired[i:]...) {
			w.fails[id] = true
		}
		when := w.opt.now.Add(-time.Duration(rounds-1-i) * 24 * time.Hour).Add(-3 * time.Minute)
		if _, err := w.round(context.Background(), w.sc.profile, when, nil); err != nil {
			return err
		}
		if i < rounds-1 {
			fixed := w.sc.repaired[i]
			for _, id := range fixed {
				delete(w.fails, id)
			}
			w.record(ui.KindHarden, when.Add(7*time.Hour), fixed, nil, "")
		}
	}
	return nil
}

// round evalúa el equipo ficticio con el motor de verdad y guarda la ronda.
func (w *world) round(ctx context.Context, profile string, when time.Time, progress func(ui.Progress)) (string, error) {
	prof := w.cat.Profiles[profile]
	if prof == nil {
		return "", ui.Refuse("no existe el perfil %s", profile)
	}
	rs := w.rules(profile)
	w.mu.Lock()
	w.mach.set(w.sc, rs, w.fails)
	w.mu.Unlock()
	eng := engine.New()
	eng.HostTags = w.host.Tags
	if progress != nil {
		var mu sync.Mutex
		done := 0
		eng.OnResult = func(r engine.Result) {
			mu.Lock()
			defer mu.Unlock()
			done++
			progress(ui.Progress{Done: done, Total: len(rs), ID: r.Rule.ID, Title: r.Rule.Title, Status: string(r.Status)})
		}
	}
	started := time.Now()
	results := eng.Run(ctx, rs, nil)
	if err := ctx.Err(); err != nil {
		return "", err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	engine.ApplyExceptions(results, w.exc, w.host.Hostname, when)
	took := time.Since(started)
	if progress == nil {
		took = 1840 * time.Millisecond
	}
	rep := &engine.Report{Schema: engine.SchemaVersion, Tool: engine.ToolInfo{Name: "adarve", Version: version, Commit: "demo"},
		Host: w.host, Profile: prof, StartedAt: when.Add(-took).UTC(), FinishedAt: when.UTC(), DurationMs: took.Milliseconds(),
		Score: engine.ComputeScore(results), Results: results}
	for i := len(w.reports) - 1; i >= 0; i-- {
		if w.reports[i].Profile.ID == profile {
			rep.Changes = engine.Diff(w.reports[i], rep)
			break
		}
	}
	id := fmt.Sprintf("adarve-%s-%s", w.host.Hostname, when.UTC().Format("20060102-150405"))
	w.reports, w.ids = append(w.reports, rep), append(w.ids, id)
	return id, nil
}

// record guarda un cambio en la historia.
func (w *world) record(kind string, when time.Time, fixed, failed []string, source string) *ui.ChangeDetail {
	c := &ui.ChangeDetail{Host: w.host.Hostname, ToolVersion: version, Rules: []ui.ChangeRule{}, Entries: []ui.ChangeEntry{},
		Change: ui.Change{ID: "chg-" + when.Format("20060102-150405"), CreatedAt: when.UTC(), Wave: 1, Status: remediate.StatusApplied,
			Profile: w.prof.ID, Undoable: true, Source: source}}
	if kind == ui.KindSurfaceFix {
		c.Profile, c.Wave = "surface", 0
	}
	add := func(id, outcome, msg string) {
		title, steps, remote, wave := id, []string{id}, false, 1
		if r := w.cat.Rule(id); r != nil {
			title, steps, remote, wave = r.Title, w.steps(r), r.Remediation.Safety == "remote-access", rule.RiskWave(r.Remediation.BreakingRisk)
			c.Reboot = c.Reboot || r.Remediation.RebootRequired && outcome == remediate.OutcomeVerified
		}
		if kind == ui.KindHarden {
			c.Wave = max(c.Wave, wave)
		}
		c.Rules = append(c.Rules, ui.ChangeRule{RuleID: id, Title: title, Outcome: outcome, Message: msg})
		for _, s := range steps {
			c.Entries = append(c.Entries, ui.ChangeEntry{RuleID: id, Description: s, Remote: remote, Applied: true, RolledBack: outcome != remediate.OutcomeVerified})
		}
	}
	for _, id := range fixed {
		add(id, remediate.OutcomeVerified, "")
		c.Verified++
	}
	for _, id := range failed {
		add(id, remediate.OutcomeNotEffective, w.sc.stubbornWhy)
		c.Failed++
		c.Status = remediate.StatusPartial
	}
	if c.Verified == 0 {
		c.Status, c.Undoable = remediate.StatusFailed, false
	}
	w.changes = append(w.changes, c)
	return c
}

// steps describe las acciones de una regla como las describe el plan real.
func (w *world) steps(r *rule.Rule) []string {
	var out []string
	for _, a := range r.Remediation.Actions {
		if rule.Unmet(a.When, w.host.Tags) != "" {
			continue
		}
		p := func(k string) string { return fmt.Sprint(a.Params[k]) }
		switch a.Type {
		case "sysctl.set":
			out = append(out, fmt.Sprintf("sysctl %s → %s  (/etc/sysctl.d/99-zz-adarve.conf)", p("key"), p("value")))
		case "sshd.set":
			out = append(out, fmt.Sprintf("sshd %s → %s  (/etc/ssh/sshd_config.d/00-adarve.conf)", p("key"), p("value")))
		case "file.kv_set":
			out = append(out, fmt.Sprintf("%s: %s → %s", p("path"), p("key"), p("value")))
		case "file.mode":
			out = append(out, fmt.Sprintf("permisos %s → %s", strings.Join(asStrings(a.Params["path"]), ", "), p("mode")))
		case "kmod.block":
			out = append(out, fmt.Sprintf("módulo %s: bloquear carga  (/etc/modprobe.d/adarve-%s.conf)", p("name"), p("name")))
		case "sudoers.defaults":
			out = append(out, fmt.Sprintf("sudoers: Defaults %s  (/etc/sudoers.d/00-adarve)", p("option")))
		case "systemd.disable":
			out = append(out, fmt.Sprintf("systemd %s: deshabilitar y detener", p("unit")))
		case "registry.set":
			out = append(out, fmt.Sprintf(`%s\%s: (no existe) → %s`, p("path"), p("name"), p("value")))
		case "secpol.set":
			out = append(out, fmt.Sprintf("directiva de seguridad %s → %s", p("key"), p("value")))
		case "auditpol.set":
			out = append(out, "auditoría: sin auditoría → aciertos y errores")
		default:
			out = append(out, strings.ReplaceAll(a.Type, ".", " ")+": "+r.Remediation.Summary)
		}
	}
	return out
}

func asStrings(v any) []string {
	var out []string
	for _, x := range list(v) {
		out = append(out, fmt.Sprint(x))
	}
	return out
}

func (w *world) current() *engine.Report {
	for i := len(w.reports) - 1; i >= 0; i-- {
		if w.reports[i].Profile.ID == w.prof.ID {
			return w.reports[i]
		}
	}
	return nil
}

// ---- ui.Backend ----------------------------------------------------------

func (w *world) State() ui.State {
	st := ui.State{Version: version, Hostname: w.host.Hostname, System: w.host.Name, Family: w.host.Family, Role: w.host.Role, Profile: w.prof.Name,
		ProfileID: w.prof.ID, IsAdmin: w.host.IsAdmin, ReportsDir: w.sc.reportsDir, Actions: ui.Actions{Enabled: true}, Demo: true}
	if w.opt.user {
		st.Actions = ui.Actions{Reason: "Para aplicar cambios hacen falta privilegios: abre la consola con sudo adarve ui."}
		if w.host.Family == "windows" {
			st.Actions.Reason = "Para aplicar cambios hacen falta privilegios: abre PowerShell como administrador y ejecuta adarve ui."
		}
	}
	for _, p := range w.cat.ProfilesFor(w.host.Tags) {
		st.Profiles = append(st.Profiles, ui.ProfileInfo{ID: p.ID, Name: p.Name})
	}
	return st
}

func (w *world) Scan(ctx context.Context, profile string, progress func(ui.Progress)) (string, error) {
	if profile == "" {
		profile = w.prof.ID
	}
	return w.round(ctx, profile, time.Now(), progress)
}

func (w *world) Reports() ([]report.Meta, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := []report.Meta{}
	for i, r := range w.reports {
		out = append(out, report.Meta{ID: w.ids[i], FinishedAt: r.FinishedAt, Hostname: w.host.Hostname,
			Profile: r.Profile.ID, ProfileName: r.Profile.Name, Version: version, Score: r.Score})
	}
	return out, nil
}

func (w *world) Report(id string) (*engine.Report, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if i := slices.Index(w.ids, id); i >= 0 {
		return w.reports[i], nil
	}
	return nil, ui.NotFound("no existe la ronda %s", id)
}

// Plan clasifica lo que falla como remediate.BuildPlan, sin leer el equipo.
func (w *world) Plan(context.Context) ([]ui.PlanItem, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	items := []ui.PlanItem{}
	cur := w.current()
	if cur == nil {
		return items, nil
	}
	for _, r := range cur.Results {
		if r.Status != engine.Fail {
			continue
		}
		rem := r.Rule.Remediation
		it := ui.PlanItem{RuleID: r.Rule.ID, Title: r.Rule.Title, Severity: string(r.Rule.Severity), Category: r.Rule.Category, Summary: rem.Summary,
			Risk: rem.BreakingRisk, Wave: rule.RiskWave(rem.BreakingRisk), Remote: rem.Safety == "remote-access", Reboot: rem.RebootRequired,
			Status: string(remediate.ItemPlanned), Steps: w.steps(r.Rule)}
		if len(rem.Actions) == 0 {
			it.Status, it.Reason = string(remediate.ItemManual), "sin acción automática: sigue la remediación manual"
		}
		items = append(items, it)
	}
	return items, nil
}

func (w *world) Changes() ([]ui.Change, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := []ui.Change{}
	for i := len(w.changes) - 1; i >= 0; i-- {
		out = append(out, w.changes[i].Change)
	}
	return out, nil
}

func (w *world) Change(id string) (*ui.ChangeDetail, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if c := w.change(id); c != nil {
		cp := *c
		cp.Rules, cp.Entries = slices.Clone(c.Rules), slices.Clone(c.Entries)
		return &cp, nil
	}
	return nil, ui.NotFound("no existe el cambio %s", id)
}

func (w *world) change(id string) *ui.ChangeDetail {
	for _, c := range w.changes {
		if c.ID == id {
			return c
		}
	}
	return nil
}

func (w *world) Exceptions() ([]ui.Exception, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	out, now := []ui.Exception{}, time.Now()
	for _, e := range w.exc.Exceptions {
		out = append(out, ui.Exception{Rule: e.Rule, Reason: e.Reason, Owner: e.Owner, Hosts: e.Hosts, Created: e.Created, Expires: e.Expires,
			Expired: e.Expired(now), DaysLeft: e.DaysLeft(now)})
	}
	return out, nil
}

func (w *world) Surface(context.Context) (*surface.Report, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.exposure(), nil
}

func (w *world) exposure() *surface.Report {
	inv := w.inv
	inv.Listeners = slices.Clone(inv.Listeners)
	rep := surface.Analyze(inv, w.host, version, time.Now())
	rep.Changes = surface.Diff(w.prevSrf, rep)
	return rep
}

func (w *world) Schedule(context.Context) (*ui.ScheduleInfo, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	info := &ui.ScheduleInfo{Runs: []schedule.Run{},
		Status: schedule.Status{Enabled: true, Mechanism: w.sc.mechanism, At: "09:00", NextRun: "mañana 09:00"}, Notify: "ntfy (https://ntfy.sh/…)"}
	if w.opt.empty {
		info.Status, info.Notify = schedule.Status{}, ""
	}
	for i, r := range w.reports {
		info.Runs = append(info.Runs, schedule.Run{Time: r.FinishedAt, ScanScore: r.Score.Value, SurfaceScore: min(w.prevSrf.Score, 64+i)})
	}
	return info, nil
}
