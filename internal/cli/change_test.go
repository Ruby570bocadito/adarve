package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Ruby570bocadito/adarve/internal/config"
	"github.com/Ruby570bocadito/adarve/internal/platform"
	"github.com/Ruby570bocadito/adarve/internal/probes"
	"github.com/Ruby570bocadito/adarve/internal/remediate"
	"github.com/Ruby570bocadito/adarve/internal/report"
	"github.com/Ruby570bocadito/adarve/internal/ui"
	"github.com/Ruby570bocadito/adarve/pkg/rule"
)

// Una lectura de la terminal no se puede cortar: la pregunta tiene que
// atender a Ctrl+C sin esperar a que se escriba algo.
func TestReadLineInterrupted(t *testing.T) {
	line, err := readLine(context.Background(), strings.NewReader("confirmar\r\nmás"))
	if err != nil || line != "confirmar\r\n" {
		t.Errorf("%q %v", line, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	silent, w := io.Pipe()
	defer w.Close()
	time.AfterFunc(20*time.Millisecond, cancel)
	if line, err := readLine(ctx, silent); !errors.Is(err, context.Canceled) || line != "" {
		t.Errorf("sin respuesta: %q %v", line, err)
	}
	// En Windows, Ctrl+C termina la lectura un instante antes de que llegue la
	// señal: no puede contar como una respuesta vacía.
	ctx, cancel = context.WithCancel(context.Background())
	time.AfterFunc(20*time.Millisecond, cancel)
	if line, err := readLine(ctx, strings.NewReader("")); !errors.Is(err, context.Canceled) {
		t.Errorf("lectura cortada: %q %v", line, err)
	}
}

// El código de salida distingue lo aplicado del todo, en parte, nada y lo
// interrumpido.
func TestChangeExit(t *testing.T) {
	code := func(err error) int {
		var ee *ExitError
		switch {
		case err == nil:
			return 0
		case errors.As(err, &ee):
			return ee.Code
		}
		return -1
	}
	for status, want := range map[string]int{
		remediate.StatusApplied: 0, remediate.StatusNothing: 0, remediate.StatusPartial: 4, remediate.StatusFailed: 1,
	} {
		if got := code(changeExit(context.Background(), &remediate.Manifest{Status: status})); got != want {
			t.Errorf("%s: código %d, quiero %d", status, got, want)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got := code(changeExit(ctx, &remediate.Manifest{Status: remediate.StatusPartial})); got != 130 {
		t.Errorf("interrumpido: código %d, quiero 130", got)
	}
	if got := code(stopped(ctx.Err())); got != 130 {
		t.Errorf("interrumpido mientras solo leía: código %d, quiero 130", got)
	}
}

// El resumen no dice que algo está revertido si no lo está, y explica cómo
// deshacerlo mientras quede algo.
func TestChangeSummary(t *testing.T) {
	m := &remediate.Manifest{ID: "chg-20261223-100000", Status: remediate.StatusFailed,
		Rules: []remediate.RuleOutcome{
			{RuleID: "T-A-001", Outcome: remediate.OutcomeFailed}, {RuleID: "T-B-001", Outcome: remediate.OutcomeNotEffective},
			{RuleID: "T-C-001", Outcome: remediate.OutcomeInterrupted},
		},
		Entries: []*remediate.Entry{
			{RuleID: "T-A-001", Attempted: true}, {RuleID: "T-B-001", Attempted: true, RolledBack: true},
		}}
	got := strings.ReplaceAll(strings.Join(notApplied(report.Style{}, m), "   "), "\u00a0", " ")
	for _, want := range []string{"1 sin deshacer del todo", "1 sin efecto (restaurado)", "1 sin empezar (interrumpido)"} {
		if !strings.Contains(got, want) {
			t.Errorf("falta %q en %q", want, got)
		}
	}
	if strings.Contains(got, "con error (restaurado") {
		t.Errorf("dice que se revirtió lo que no: %q", got)
	}
	if res := changeResult(m); !strings.Contains(res.Summary, "1 que no se ha podido deshacer del todo") ||
		strings.Contains(res.Summary, "con error y restaurado") {
		t.Errorf("en la consola: %q", res.Summary)
	}
}

// Reparar desde la página un control de riesgo nulo no queda en el historial
// como un cambio de la ola 3.
func TestHighestWave(t *testing.T) {
	item := func(risk string) *remediate.Item {
		return &remediate.Item{Rule: &rule.Rule{Remediation: rule.Remediation{BreakingRisk: risk}}}
	}
	for want, items := range map[int][]*remediate.Item{
		1: {item("none"), item("low")}, 2: {item("medium"), item("none")}, 3: {item("low"), item("high"), item("medium")},
	} {
		if got := highestWave(items); got != want {
			t.Errorf("ola %d, quiero %d", got, want)
		}
	}
}

// remoteBackend es la consola de verdad, pero su único cambio limita una
// regla del firewall (simulado) por la que se entra al equipo.
type remoteBackend struct {
	*uiBackend
	fw   remediate.Remediator
	code chan string
	// more son otras reglas que se limitan después, sin acceso remoto.
	more []string
	told chan string
}

func (*remoteBackend) State() ui.State { return ui.State{Actions: ui.Actions{Enabled: true}} }

func (b *remoteBackend) Authorize(_ *ui.Prepared, code string) (string, error) {
	b.code <- code
	return "", nil
}

func (b *remoteBackend) Prepare(ctx context.Context, _ ui.ActionRequest) (*ui.Prepared, error) {
	r := &rule.Rule{ID: "SURF-PORT-3389", Title: "RDP", Remediation: rule.Remediation{Safety: "remote-access",
		Actions: []rule.Action{{Type: b.fw.Type(), Params: map[string]any{"rule": "RDP", "remote": "LocalSubnet"}}}}}
	rules := []*rule.Rule{r}
	if len(b.more) > 0 {
		rules = nil
		for _, name := range b.more {
			rules = append(rules, &rule.Rule{ID: "SURF-" + name, Title: name, Remediation: rule.Remediation{
				Actions: []rule.Action{{Type: b.fw.Type(), Params: map[string]any{"rule": name, "remote": "LocalSubnet"}}}}})
		}
	}
	fix, err := planSurfaceFix(ctx, "pc-01", rules, true)
	if err != nil {
		return nil, err
	}
	return &ui.Prepared{Kind: ui.KindSurfaceFix, Title: "x", Run: func(ctx context.Context, h ui.RunHooks) (*ui.JobResult, error) {
		m, err := fix.apply(ctx, b.hooks(ctx, h, 1))
		if err != nil {
			return nil, err
		}
		return changeResult(m), nil
	}, Done: func(res *ui.JobResult, _ error) {
		if b.told != nil {
			b.told <- res.Status + ": " + res.Summary
		}
	}}, nil
}

// slowFirewall avisa de que ha empezado a aplicar y no acaba hasta que le dejan.
type slowFirewall struct {
	*fakeFirewall
	started, finish chan struct{}
}

func (f *slowFirewall) Apply(ctx context.Context, p probes.Params) error {
	close(f.started)
	<-f.finish
	if ctx.Err() != nil {
		return ctx.Err() // una orden del sistema fallaría a mitad
	}
	return f.fakeFirewall.Apply(ctx, p)
}

// Cerrar la consola a mitad de un cambio termina el control que se está
// aplicando, no empieza los demás y lo dice.
func TestCloseConsoleBetweenControls(t *testing.T) {
	t.Setenv("ADARVE_HOME", t.TempDir())
	fw := &slowFirewall{&fakeFirewall{remote: map[string]string{"A": "Any", "B": "Any", "C": "Any"}}, make(chan struct{}), make(chan struct{})}
	remediate.Register(fw)
	b := &remoteBackend{uiBackend: &uiBackend{cfg: config.Default(), info: platform.Info{Hostname: "pc-01"}}, fw: fw,
		code: make(chan string, 1), more: []string{"A", "B", "C"}, told: make(chan string, 1)}
	console := openConsole(t, b)
	var action, job struct{ ID string }
	console.call("POST", "/api/actions", ui.ActionRequest{Kind: ui.KindSurfaceFix}, &action)
	console.call("POST", "/api/actions/"+action.ID+"/run", map[string]string{"code": <-b.code}, &job)
	<-fw.started
	console.close()
	select {
	case <-console.ended:
		t.Fatal("la consola se cierra con el cambio a medias")
	case <-time.After(100 * time.Millisecond):
	}
	close(fw.finish)
	console.wait()
	if a, b, c := fw.get("A"), fw.get("B"), fw.get("C"); a != "LocalSubnet" || b != "Any" || c != "Any" {
		t.Errorf("A = %q, B = %q, C = %q: el primero termina y los demás no empiezan", a, b, c)
	}
	if got := <-b.told; got != "partial: 1 control reparado, 2 sin empezar." {
		t.Errorf("se cuenta así: %q", got)
	}
}

// Deshacer hace justo lo que se enseñó: si el cambio seguía en marcha y ahora
// tiene más valores, se vuelve a pedir.
func TestRollbackOnlyWhatWasShown(t *testing.T) {
	t.Setenv("ADARVE_HOME", t.TempDir())
	fw := &fakeFirewall{remote: map[string]string{"A": "Any", "B": "Any"}}
	remediate.Register(fw)
	b := &remoteBackend{uiBackend: &uiBackend{cfg: config.Default(), info: platform.Info{Hostname: "pc-01"}}, fw: fw, more: []string{"A", "B"}}
	ctx := context.Background()
	hooks := ui.RunHooks{Event: func(ui.JobEvent) {}, Progress: func(ui.Progress) {}}
	apply, err := b.Prepare(ctx, ui.ActionRequest{})
	if err != nil {
		t.Fatal(err)
	}
	made, err := apply.Run(ctx, hooks)
	if err != nil || made.Status != remediate.StatusApplied {
		t.Fatalf("aplicar: %+v %v", made, err)
	}
	undo := func() *ui.Prepared {
		t.Helper()
		pr, err := b.uiBackend.Prepare(ctx, ui.ActionRequest{Kind: ui.KindRollback, Change: made.ChangeID})
		if err != nil {
			t.Fatal(err)
		}
		return pr
	}
	noScan, cancel := context.WithCancel(ctx) // sin la ronda de después
	cancel()

	two := undo()
	m, err := snapshotStore().Load(made.ChangeID)
	if err != nil || len(two.Items) != 2 {
		t.Fatalf("%v: %+v", err, two.Items)
	}
	e := *m.Entries[1]
	e.Seq, e.RuleID = 3, "SURF-C"
	e.Action.Params = map[string]any{"rule": "C", "remote": "LocalSubnet"}
	fw.remote["C"] = "LocalSubnet"
	m.Entries = append(m.Entries, &e)
	if err := m.Save(); err != nil {
		t.Fatal(err)
	}
	if res, err := two.Run(noScan, hooks); res != nil || err == nil || !strings.Contains(err.Error(), "vuelve a pedirlo") || fw.get("A") != "LocalSubnet" {
		t.Errorf("con un valor más: %+v %v, A = %q", res, err, fw.get("A"))
	}
	res, err := undo().Run(noScan, hooks)
	if err != nil || res.Status != remediate.StatusRolledBack || res.Summary != "3 valores restaurados." || fw.get("A")+fw.get("B")+fw.get("C") != "AnyAnyAny" {
		t.Errorf("deshacer: %+v %v %v", res, err, fw.remote)
	}
}

// Si algo no se puede deshacer, el resultado dice cuánto ha quedado.
func TestRollbackThatFails(t *testing.T) {
	t.Setenv("ADARVE_HOME", t.TempDir())
	fw := &fakeFirewall{remote: map[string]string{"A": "Any", "B": "Any"}}
	remediate.Register(fw)
	b := &remoteBackend{uiBackend: &uiBackend{cfg: config.Default(), info: platform.Info{Hostname: "pc-01"}}, fw: fw, more: []string{"A", "B"}}
	hooks := ui.RunHooks{Event: func(ui.JobEvent) {}, Progress: func(ui.Progress) {}}
	apply, err := b.Prepare(context.Background(), ui.ActionRequest{})
	if err != nil {
		t.Fatal(err)
	}
	made, err := apply.Run(context.Background(), hooks)
	if err != nil {
		t.Fatal(err)
	}
	pr, err := b.uiBackend.Prepare(context.Background(), ui.ActionRequest{Kind: ui.KindRollback, Change: made.ChangeID})
	if err != nil {
		t.Fatal(err)
	}
	remediate.Register(&lockedFirewall{fw})
	noScan, cancel := context.WithCancel(context.Background())
	cancel()
	res, err := pr.Run(noScan, hooks)
	if err == nil || res == nil || res.Status != remediate.StatusApplied || res.Summary != "0 de 2 valores restaurados." {
		t.Errorf("%+v %v", res, err)
	}
	screen := onScreen(t, 90, func() { pr.Done(res, err) })
	if !strings.Contains(screen, "0 de 2 valores restaurados.") || !strings.Contains(screen, "el firewall no responde") {
		t.Errorf("en la terminal:\n%s", screen)
	}
}

// lockedFirewall aplica el cambio pero no lo sabe deshacer.
type lockedFirewall struct{ *fakeFirewall }

func (*lockedFirewall) Restore(context.Context, probes.Params, remediate.State) error {
	return errors.New("el firewall no responde")
}

// testConsole es la consola de verdad, atendiendo en un puerto.
type testConsole struct {
	*testing.T
	srv   *ui.Server
	url   string
	close context.CancelFunc
	ended chan error
}

func openConsole(t *testing.T, b ui.Backend) *testConsole {
	t.Helper()
	srv, err := ui.New(b)
	if err != nil {
		t.Fatal(err)
	}
	l, err := ui.Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	c := &testConsole{T: t, srv: srv, url: "http://" + l.Addr().String(), close: cancel, ended: make(chan error, 1)}
	go func() { c.ended <- srv.Serve(ctx, l) }()
	return c
}

func (c *testConsole) call(method, path string, body, out any) {
	c.Helper()
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest(method, c.url+path, bytes.NewReader(b))
	req.Header.Set("X-Adarve-Token", c.srv.Token())
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		c.Fatal(err)
	}
	defer res.Body.Close()
	text, _ := io.ReadAll(res.Body)
	if res.StatusCode >= 300 {
		c.Fatalf("%s %s: %d %s", method, path, res.StatusCode, text)
	}
	if err := json.Unmarshal(text, out); err != nil {
		c.Fatal(err)
	}
}

// wait espera a que la consola se cierre del todo.
func (c *testConsole) wait() {
	c.Helper()
	select {
	case err := <-c.ended:
		if err != nil {
			c.Fatal(err)
		}
	case <-time.After(20 * time.Second):
		c.Fatal("la consola no se cierra")
	}
}

// Cerrar la consola mientras espera la confirmación del acceso remoto lo
// deshace antes de salir. Si no se puede deshacer, el dead-man switch sigue
// armado: nunca queda el acceso cambiado y sin vigilar.
func TestCloseConsoleWhileConfirming(t *testing.T) {
	for _, c := range []struct {
		name, value string
		stuck       bool
	}{{"se deshace", "Any", false}, {"no se puede deshacer", "LocalSubnet", true}} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("ADARVE_HOME", t.TempDir())
			fake := &fakeFirewall{remote: map[string]string{"RDP": "Any"}}
			b := &remoteBackend{uiBackend: &uiBackend{cfg: config.Default(), info: platform.Info{Hostname: "pc-01"}}, fw: fake, code: make(chan string, 1)}
			if c.stuck {
				b.fw = &lockedFirewall{fake}
			}
			remediate.Register(b.fw)
			var mu sync.Mutex
			armed, disarmed := "", ""
			old := connectDeadman
			t.Cleanup(func() { connectDeadman = old })
			connectDeadman = func(x *remediate.Executor, _ string, h changeHooks) {
				x.ConfirmRemote = h.confirm
				x.ArmDeadman = func(id string, _ time.Duration) error { mu.Lock(); defer mu.Unlock(); armed = id; return nil }
				x.DisarmDeadman = func(id string) { mu.Lock(); defer mu.Unlock(); disarmed = id }
			}

			console := openConsole(t, b)
			var action, job struct {
				ID      string
				Confirm *ui.Confirm
			}
			console.call("POST", "/api/actions", ui.ActionRequest{Kind: ui.KindSurfaceFix}, &action)
			console.call("POST", "/api/actions/"+action.ID+"/run", map[string]string{"code": <-b.code}, &job)
			for deadline := time.Now().Add(20 * time.Second); job.Confirm == nil; time.Sleep(10 * time.Millisecond) {
				if time.Now().After(deadline) {
					t.Fatal("no llega a pedir la confirmación")
				}
				console.call("GET", "/api/jobs/"+job.ID, nil, &job)
			}
			if v := fake.get("RDP"); v != "LocalSubnet" {
				t.Fatalf("esperando la confirmación, RDP = %q", v)
			}
			console.close()
			console.wait()
			mu.Lock()
			defer mu.Unlock()
			if v := fake.get("RDP"); v != c.value || armed == "" || (disarmed == armed) == c.stuck {
				t.Errorf("RDP = %q, armado %q, desarmado %q", v, armed, disarmed)
			}
		})
	}
}
