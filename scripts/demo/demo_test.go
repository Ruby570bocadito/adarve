package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Ruby570bocadito/adarve/internal/engine"
	"github.com/Ruby570bocadito/adarve/internal/report"
	"github.com/Ruby570bocadito/adarve/internal/ui"
)

// Los equipos ficticios se evalúan con el motor de verdad: lo que el
// escenario dice que falla tiene que fallar, y lo demás, no.
func TestScenarios(t *testing.T) {
	for name, mk := range map[string]func() *scenario{"web-01": web01, "pc-07": pc07} {
		t.Run(name, func(t *testing.T) {
			sc := mk()
			w, err := newWorld(sc, options{now: time.Now()})
			if err != nil {
				t.Fatal(err)
			}
			for i, rep := range w.reports {
				want := map[string]bool{}
				for _, id := range slices.Concat(sc.fails, slices.Concat(sc.repaired[i:]...)) {
					want[id] = true
				}
				for _, r := range rep.Results {
					failed := r.Status == engine.Fail || r.Status == engine.Exception
					if r.Status == engine.Error || failed != want[r.Rule.ID] {
						t.Errorf("ronda %d, %s: %s, ¿tenía que fallar? %t: %+v", i, r.Rule.ID, r.Status, want[r.Rule.ID], r.Eval)
					}
				}
				if i > 0 && rep.Score.Value <= w.reports[i-1].Score.Value {
					t.Errorf("la ronda %d no mejora: %d → %d", i, w.reports[i-1].Score.Value, rep.Score.Value)
				}
			}
			sum := w.reports[len(w.reports)-1].Score
			t.Logf("%s: %d/100 %s, %d fallan, %d superados, %d manuales, %d no aplican; exposición %d",
				name, sum.Value, sum.Grade, sum.Failed, sum.Passed, sum.Manual, sum.NA, w.exposure().Score)
		})
	}
}

func TestStates(t *testing.T) {
	w, err := newWorld(web01(), options{now: time.Now(), user: true})
	if err != nil {
		t.Fatal(err)
	}
	if s := w.current().Score; s.Skipped == 0 || !s.Partial || w.State().Actions.Enabled {
		t.Errorf("sin privilegios: %+v", s)
	}
	w, err = newWorld(web01(), options{now: time.Now(), empty: true})
	if err != nil {
		t.Fatal(err)
	}
	if ms, _ := w.Reports(); len(ms) != 0 {
		t.Errorf("recién instalado: %d rondas", len(ms))
	}
}

// Un cambio repara el equipo ficticio, la ronda siguiente lo nota y
// deshacerlo lo deja como estaba.
func TestChangeAndRollback(t *testing.T) {
	w, err := newWorld(web01(), options{now: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	hooks := ui.RunHooks{Event: func(ui.JobEvent) {}, Progress: func(ui.Progress) {},
		Confirm: func(context.Context, time.Duration) bool { return true }}
	run := func(req ui.ActionRequest) *ui.JobResult {
		t.Helper()
		p, err := w.Prepare(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		res, err := p.Run(context.Background(), hooks)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	before := w.current().Score.Value
	res := run(ui.ActionRequest{Kind: ui.KindHarden, Wave: 3, Remote: true})
	if *res.ScoreBefore != before || *res.ScoreAfter <= before || res.Status != "partial" || res.ChangeID == "" {
		t.Errorf("reparar: %+v (antes %d)", res, before)
	}
	res = run(ui.ActionRequest{Kind: ui.KindRollback, Change: res.ChangeID})
	if *res.ScoreAfter != before {
		t.Errorf("deshacer: %d, quiero %d", *res.ScoreAfter, before)
	}
	res = run(ui.ActionRequest{Kind: ui.KindExceptionAdd, Rule: "LNX-SSH-001", Reason: "Lo filtra el cortafuegos perimetral", Expires: "90d"})
	if *res.ScoreAfter <= before {
		t.Errorf("excepción: %d → %d", before, *res.ScoreAfter)
	}
	res = run(ui.ActionRequest{Kind: ui.KindExceptionRemove, Rule: "LNX-SSH-001"})
	if *res.ScoreAfter != before {
		t.Errorf("retirar la excepción: %d, quiero %d", *res.ScoreAfter, before)
	}

	w, err = newWorld(pc07(), options{now: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	res = run(ui.ActionRequest{Kind: ui.KindSurfaceFix, Remote: true})
	if *res.ScoreAfter <= *res.ScoreBefore {
		t.Errorf("limitar el firewall: %d → %d", *res.ScoreBefore, *res.ScoreAfter)
	}
}

// TestPage pasa las pruebas de la página (internal/ui/webtest) con lo que
// responde la consola de verdad en cada equipo ficticio: si cambia el
// formato de una respuesta, alguna pantalla deja de dibujarse bien.
func TestPage(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil && os.Getenv("CI") != "" {
		t.Fatal("en el CI, la página se prueba siempre: ", err)
	} else if err != nil {
		t.Skip("hace falta Node para probar la página")
	}
	dir, now := t.TempDir(), time.Now()
	for name, h := range map[string]struct {
		sc  *scenario
		opt options
	}{
		"web-01": {web01(), options{now: now}}, "web-01-user": {web01(), options{now: now, user: true}},
		"web-01-empty": {web01(), options{now: now, empty: true}}, "pc-07": {pc07(), options{now: now}},
	} {
		w, err := newWorld(h.sc, h.opt)
		if err != nil {
			t.Fatal(err)
		}
		srv, err := ui.New(w)
		if err != nil {
			t.Fatal(err)
		}
		paths := map[string]string{"state": "state", "reports": "reports", "plan": "plan", "surface": "surface",
			"changes": "changes", "exceptions": "exceptions", "schedule": "schedule"}
		if n := len(w.ids); n > 0 {
			paths["report"], paths["change"] = "reports/"+w.ids[n-1], "changes/"+w.changes[0].ID
		}
		if err := os.Mkdir(filepath.Join(dir, name), 0o755); err != nil {
			t.Fatal(err)
		}
		for file, path := range paths {
			req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1/api/"+path, nil)
			req.Header.Set("X-Adarve-Token", srv.Token())
			rec := httptest.NewRecorder()
			srv.Handler().ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
			}
			if err := os.WriteFile(filepath.Join(dir, name, file+".json"), rec.Body.Bytes(), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	files, err := filepath.Glob("../../internal/ui/webtest/*.test.js")
	if err != nil || len(files) == 0 {
		t.Fatalf("no hay pruebas de la página: %v", err)
	}
	cmd := exec.Command(node, append([]string{"--test"}, files...)...)
	cmd.Env = append(os.Environ(), "ADARVE_DEMO="+dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

// La muestra de los README es lo que sale de verdad por la terminal.
func TestReadmeSample(t *testing.T) {
	w, err := newWorld(web01(), options{now: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	report.Console(report.SafeWidth(&out, 80), w.current(), report.ConsoleOptions{})
	for _, name := range []string{"README.md", "README.en.md"} {
		b, err := os.ReadFile(filepath.Join("..", "..", name))
		if err != nil {
			t.Fatal(err)
		}
		_, sample, ok := strings.Cut(strings.ReplaceAll(string(b), "\r\n", "\n"), "```text\n")
		sample, _, end := strings.Cut(sample, "```")
		if !ok || !end {
			t.Fatalf("%s: no encuentro la muestra", name)
		}
		for line := range strings.Lines(sample) {
			var want strings.Builder // con los símbolos de esta consola
			for _, r := range line {
				want.WriteString(report.Sym(string(r)))
			}
			if !strings.Contains(out.String(), want.String()) {
				t.Errorf("%s: la ronda ya no enseña %q", name, want.String())
			}
		}
	}
}
