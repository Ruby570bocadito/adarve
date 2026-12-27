package cli

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/Ruby570bocadito/adarve/internal/config"
	"github.com/Ruby570bocadito/adarve/internal/engine"
	"github.com/Ruby570bocadito/adarve/internal/exceptions"
	"github.com/Ruby570bocadito/adarve/internal/platform"
	"github.com/Ruby570bocadito/adarve/internal/probes"
	"github.com/Ruby570bocadito/adarve/internal/remediate"
	"github.com/Ruby570bocadito/adarve/internal/report"
	"github.com/Ruby570bocadito/adarve/internal/schedule"
	"github.com/Ruby570bocadito/adarve/internal/surface"
	"github.com/Ruby570bocadito/adarve/internal/ui"
	"github.com/Ruby570bocadito/adarve/internal/version"
	"github.com/Ruby570bocadito/adarve/pkg/rule"
)

// uiBackend implementa ui.Backend con los mismos componentes que la CLI.
type uiBackend struct {
	cfg config.Config
	// cfgErr: config.yaml está mal y cfg son los valores por defecto. Sirve
	// para mirar; el plan de cambios sería otro.
	cfgErr  error
	profile string
	info    platform.Info
	// readOnly: la consola se abrió con --read-only.
	readOnly bool
	// terminal: la salida es una terminal, donde se enseña el código que
	// autoriza cada cambio.
	terminal bool
}

func (b *uiBackend) State() ui.State {
	st := ui.State{Version: version.Version, Hostname: b.info.Hostname, System: b.info.DisplayName(), Family: b.info.Family,
		Role: b.info.Role, IsAdmin: b.info.IsAdmin, Actions: b.actions(), ProfileFlag: b.profile}
	st.ReportsDir, _ = reportsDir(b.cfg)
	if cat, err := loadCatalog(b.cfg); err == nil {
		if p, err := resolveProfile(cat, b.info, b.profileID()); err == nil {
			st.Profile, st.ProfileID = p.Name, p.ID
		}
		for _, p := range cat.ProfilesFor(b.info.Tags) {
			st.Profiles = append(st.Profiles, ui.ProfileInfo{ID: p.ID, Name: p.Name})
		}
	}
	return st
}

// profileID es el perfil de la consola: el de --profile o el de config.yaml.
func (b *uiBackend) profileID() string { return firstNonEmpty(b.profile, b.cfg.Profile) }

func (b *uiBackend) Scan(ctx context.Context, profile string, progress func(ui.Progress)) (string, error) {
	_, id, err := b.scan(ctx, profile, progress)
	return id, err
}

// scan hace una ronda y la guarda.
func (b *uiBackend) scan(ctx context.Context, profile string, progress func(ui.Progress)) (*engine.Report, string, error) {
	o := scanOptions{profile: firstNonEmpty(profile, b.profileID())}
	if progress != nil {
		o.onResult = func(r engine.Result, done, total int) {
			progress(ui.Progress{Done: done, Total: total, ID: r.Rule.ID, Title: r.Rule.Title, Status: string(r.Status)})
		}
	}
	rep, err := scanReport(ctx, b.cfg, o)
	if err != nil {
		return nil, "", err
	}
	attachScanChanges(b.cfg, rep)
	_, jsonPath, _, _, err := saveReport(b.cfg, rep)
	if err != nil {
		return nil, "", err
	}
	return rep, strings.TrimSuffix(filepath.Base(jsonPath), ".json"), nil
}

func (b *uiBackend) Reports() ([]report.Meta, error) {
	dir, _ := reportsDir(b.cfg)
	return report.ListSaved(dir, b.info.Hostname)
}

func (b *uiBackend) Report(id string) (*engine.Report, error) {
	dir, _ := reportsDir(b.cfg)
	return report.LoadSaved(dir, id)
}

// Plan calcula todo lo que se podría reparar, sea cual sea su ola y aunque
// toque el acceso remoto: la página lo agrupa y deja elegir.
func (b *uiBackend) Plan(ctx context.Context) ([]ui.PlanItem, error) {
	p, err := b.planHarden(ctx, hardenFlags{profile: b.profile, wave: 3, includeRemote: true})
	if err != nil {
		return nil, err
	}
	out := make([]ui.PlanItem, 0, len(p.items))
	for _, it := range p.items {
		rem := it.Rule.Remediation
		out = append(out, ui.PlanItem{RuleID: it.Rule.ID, Title: it.Rule.Title, Severity: string(it.Rule.Severity), Category: it.Rule.Category,
			Status: string(it.Status), Reason: it.Reason, Summary: rem.Summary, Risk: rem.BreakingRisk, Wave: rule.RiskWave(rem.BreakingRisk),
			Remote: it.Remote(), Reboot: rem.RebootRequired, Steps: stepTexts(it)})
	}
	return out, nil
}

func (b *uiBackend) planHarden(ctx context.Context, f hardenFlags) (*hardenPlan, error) {
	if b.cfgErr != nil {
		return nil, ui.Refuse("%s. Después, vuelve a abrir la consola.", brokenConfig(b.cfgErr))
	}
	return planHarden(ctx, b.cfg, b.info, f)
}

// stepTexts describe las acciones de un elemento que cambiarían algo.
func stepTexts(it *remediate.Item) []string {
	var out []string
	for _, st := range it.Steps {
		if !remediate.Skipped(st.Before) {
			out = append(out, st.Desc)
		}
	}
	return out
}

func (b *uiBackend) Changes() ([]ui.Change, error) {
	ms, err := snapshotStore().List()
	if err != nil {
		return nil, err
	}
	out := make([]ui.Change, 0, len(ms))
	for _, m := range ms {
		out = append(out, uiChange(m))
	}
	return out, nil
}

func (b *uiBackend) Change(id string) (*ui.ChangeDetail, error) {
	m, err := snapshotStore().Load(id)
	if err != nil {
		return nil, ui.NotFound("%s", err)
	}
	d := &ui.ChangeDetail{Change: uiChange(m), Host: m.Host, ToolVersion: m.ToolVersion,
		Rules: make([]ui.ChangeRule, 0, len(m.Rules)), Entries: make([]ui.ChangeEntry, 0, len(m.Entries))}
	for _, r := range m.Rules {
		d.Rules = append(d.Rules, ui.ChangeRule{RuleID: r.RuleID, Title: r.Title, Outcome: r.Outcome, Message: r.Message})
	}
	for _, e := range m.Entries {
		d.Entries = append(d.Entries, ui.ChangeEntry{RuleID: e.RuleID, Description: e.Describe(), Remote: e.RemoteAccess,
			Applied: e.Applied, RolledBack: e.RolledBack, Error: e.Error})
	}
	return d, nil
}

func uiChange(m *remediate.Manifest) ui.Change {
	c := ui.Change{ID: m.ID, CreatedAt: m.CreatedAt, Wave: m.Wave, Status: m.Status, Profile: m.Profile, Reboot: m.RebootRequired,
		Undoable: m.Pending() > 0, Source: m.Source}
	for _, r := range m.Rules {
		switch r.Outcome {
		case remediate.OutcomeVerified:
			c.Verified++
		case remediate.OutcomeFailed, remediate.OutcomeNotEffective:
			c.Failed++
		case remediate.OutcomeNothing:
			c.Nothing++
		}
	}
	for _, e := range m.Entries {
		if e.RolledBack {
			c.RolledBack++
		}
	}
	return c
}

func (b *uiBackend) Schedule(ctx context.Context) (*ui.ScheduleInfo, error) {
	info := &ui.ScheduleInfo{}
	if runs, err := schedule.ReadRuns(schedule.LogPath(config.DataDir())); err == nil {
		if len(runs) > 10 {
			runs = runs[len(runs)-10:]
		}
		info.Runs = runs
	}
	sched, err := schedule.New()
	if err != nil {
		info.Unsupported = true
		return info, nil
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	st, err := sched.Get(ctx)
	if err != nil {
		info.Error = err.Error()
		return info, nil
	}
	info.Status = st
	if st.Mechanism != "" && probes.Privileged() {
		info.Notify = notifyText(loadConfig().Notify)
	}
	return info, nil
}

func (b *uiBackend) Surface(ctx context.Context) (*surface.Report, error) {
	rep, err := analyzeSurface(ctx)
	if err == nil {
		attachSurfaceChanges(loadConfig(), rep)
	}
	return rep, err
}

// exceptionsFile lee exceptions.yaml. Con un error, el fichero lleva las que
// sí valen, si hay alguna.
func exceptionsFile() (*exceptions.File, error) {
	if !configTrusted() {
		return &exceptions.File{}, errors.New("exceptions.yaml no es fiable: otro usuario podría haberlo modificado (adarve init restablece los permisos)")
	}
	f, err := exceptions.Load(exceptionsPath())
	if err != nil {
		err = fmt.Errorf("no se pudieron leer las excepciones: %w", err)
	}
	return f, err
}

func (b *uiBackend) Exceptions() ([]ui.Exception, error) {
	f, err := exceptionsFile()
	if err != nil && len(f.Exceptions) == 0 {
		return nil, err
	}
	now := time.Now()
	out := make([]ui.Exception, 0, len(f.Exceptions))
	for _, e := range f.Exceptions {
		out = append(out, ui.Exception{Rule: e.Rule, Reason: e.Reason, Owner: e.Owner, Hosts: e.Hosts,
			Created: e.Created, Expires: e.Expires, Expired: e.Expired(now), DaysLeft: e.DaysLeft(now)})
	}
	return out, nil
}
