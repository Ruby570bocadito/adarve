package cli

import (
	"context"
	"testing"
	"time"

	"github.com/Ruby570bocadito/adarve/internal/config"
	"github.com/Ruby570bocadito/adarve/internal/engine"
	"github.com/Ruby570bocadito/adarve/internal/platform"
	"github.com/Ruby570bocadito/adarve/internal/report"
	"github.com/Ruby570bocadito/adarve/pkg/rule"
)

// Un escaneo de una parte del perfil (--rule, --category) no sirve de base: si
// lo hiciera, lo que empeorase en el resto no saldría en la ronda siguiente.
func TestScanBaseline(t *testing.T) {
	t.Setenv("ADARVE_HOME", t.TempDir())
	const profile = "linux-server-l1"
	cfg := config.Default()
	cfg.Reports.Dir, cfg.Profile, cfg.Rules.ExtraDirs = t.TempDir(), profile, nil
	a, b := &rule.Rule{ID: "A", Title: "A", Severity: rule.SevHigh}, &rule.Rule{ID: "B", Title: "B", Severity: rule.SevHigh}
	round := func(day int, results ...engine.Result) *engine.Report {
		return &engine.Report{Schema: engine.SchemaVersion, Host: platform.Info{Hostname: "web-01"}, Profile: &rule.Profile{ID: profile},
			FinishedAt: time.Date(2026, 12, day, 9, 0, 0, 0, time.UTC), Score: engine.ComputeScore(results), Results: results}
	}
	res := func(r *rule.Rule, st engine.Status) engine.Result {
		return engine.Result{Rule: r, Eval: engine.Eval{Status: st}}
	}
	part := round(3, res(a, engine.Pass))
	part.Filtered = true
	for _, r := range []*engine.Report{
		round(1, res(a, engine.Pass), res(b, engine.Pass)),
		round(2, res(a, engine.Fail), res(b, engine.Error)),
		part,
	} {
		if _, _, err := report.Save(cfg.Reports.Dir, r, 0); err != nil {
			t.Fatal(err)
		}
	}

	cur := round(4, res(a, engine.Pass), res(b, engine.Fail))
	attachScanChanges(cfg, cur)
	ch := cur.Changes
	if ch == nil || ch.Since.Day() != 2 || len(ch.Fixed) != 1 || ch.Fixed[0].ID != "A" || len(ch.Regressions) != 1 || ch.Regressions[0].ID != "B" {
		t.Errorf("cambios: %+v", ch)
	}
	// La puntuación de antes de un cambio hecho en la consola, tampoco, ni una de
	// otro perfil: la de después es del de la consola.
	other := round(5, res(a, engine.Pass), res(b, engine.Pass))
	other.Profile = &rule.Profile{ID: "linux-server-l2"}
	if _, _, err := report.Save(cfg.Reports.Dir, other, 0); err != nil {
		t.Fatal(err)
	}
	ui := &uiBackend{cfg: cfg, info: platform.Info{Hostname: "web-01"}}
	if s := ui.lastScore(); s == nil || *s != 0 {
		t.Errorf("última puntuación: %v", s)
	}
}

// scan --rule marca el informe como parcial; el escaneo entero, no.
func TestFilteredScan(t *testing.T) {
	t.Setenv("ADARVE_HOME", t.TempDir())
	cfg, info := loadConfig(), platform.Detect()
	cat, err := loadCatalog(cfg)
	if err != nil {
		t.Fatal(err)
	}
	prof, err := resolveProfile(cat, info, "")
	if err != nil {
		t.Skip(err)
	}
	id := cat.Select(info.Tags, prof.ID)[0].ID
	rep, err := scanReport(context.Background(), cfg, scanOptions{ids: []string{id}})
	if err != nil || !rep.Filtered || len(rep.Results) != 1 {
		t.Errorf("%s: %+v %v", id, rep, err)
	}
}
