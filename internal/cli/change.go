package cli

import (
	"context"
	"errors"
	"fmt"
	"os/signal"
	"syscall"
	"time"

	"github.com/Ruby570bocadito/adarve/internal/config"
	"github.com/Ruby570bocadito/adarve/internal/engine"
	"github.com/Ruby570bocadito/adarve/internal/platform"
	"github.com/Ruby570bocadito/adarve/internal/remediate"
	"github.com/Ruby570bocadito/adarve/internal/report"
	"github.com/Ruby570bocadito/adarve/internal/version"
	"github.com/Ruby570bocadito/adarve/pkg/rule"
)

// Todo cambio en el equipo pasa por aquí, lo pida la terminal ("harden",
// "surface fix") o la consola: el mismo bloqueo, la misma instantánea y el
// mismo dead-man switch.

// defaultConfirm es el plazo para confirmar que el acceso remoto sigue
// funcionando.
const defaultConfirm = 2 * time.Minute

// verifyFunc vuelve a evaluar un control después de aplicarlo.
type verifyFunc func(context.Context, *rule.Rule) engine.Result

// changeHooks conecta un cambio con quien lo pidió.
type changeHooks struct {
	events func(remediate.Event)
	// confirm pregunta si se sigue pudiendo entrar en el equipo y espera como
	// mucho el plazo que recibe.
	confirm func(time.Duration) bool
	// notice cuenta cómo ha quedado armado el dead-man switch. warn: no
	// sobrevivirá a un reinicio o no se ha podido armar.
	notice func(msg string, warn bool)
	// deadman deshace el acceso remoto si nadie confirma en timeout.
	deadman bool
	timeout time.Duration
	// source dice quién lo pidió: vacío (la terminal) o "console".
	source string
}

// terminalHooks pregunta y cuenta el cambio en la terminal. Si se cancela ctx
// (Ctrl+C), la pregunta del acceso remoto cuenta como no confirmada.
func terminalHooks(ctx context.Context, s report.Style, deadman bool, timeout time.Duration) changeHooks {
	return changeHooks{events: hardenEvents(s), confirm: confirmRemote(ctx, s), notice: terminalNotice(s), deadman: deadman, timeout: timeout}
}

func terminalNotice(s report.Style) func(string, bool) {
	return func(msg string, warn bool) {
		if warn {
			say("  %s %s\n", s.Yellow(report.Sym("⚠")), report.Clean(msg))
			return
		}
		say("  %s %s\n", s.Dim("·"), s.Dim(report.Clean(msg)))
	}
}

// change es un cambio calculado: lo que se va a hacer y cómo se comprueba.
type change struct {
	host    string
	profile string
	wave    int
	items   []*remediate.Item
	verify  verifyFunc
}

// planned son los elementos que se aplicarían y cuántos afectan al acceso
// remoto.
func (c *change) planned() (items []*remediate.Item, remote int) {
	for _, it := range c.items {
		if it.Status != remediate.ItemPlanned {
			continue
		}
		items = append(items, it)
		if it.Remote() {
			remote++
		}
	}
	return items, remote
}

// highestWave es la ola más alta de unos cambios.
func highestWave(items []*remediate.Item) int {
	wave := 1
	for _, it := range items {
		wave = max(wave, rule.RiskWave(it.Rule.Remediation.BreakingRisk))
	}
	return wave
}

// apply lo ejecuta con el bloqueo de hardening tomado y una instantánea con
// la que deshacerlo.
func (c *change) apply(ctx context.Context, h changeHooks) (*remediate.Manifest, error) {
	if err := ensureDataDirs(); err != nil {
		return nil, err
	}
	store := snapshotStore()
	unlock, err := store.Lock()
	if err != nil {
		return nil, err
	}
	defer unlock()
	x := &remediate.Executor{Store: store, Verify: c.verify, Events: h.events, DeadmanTimeout: h.timeout}
	if h.deadman {
		connectDeadman(x, store.Dir, h)
	}
	m := store.NewManifest(c.host, c.profile, version.Version, c.wave)
	m.Source = h.source
	return x.Execute(ctx, m, c.items)
}

// connectDeadman es withDeadman. Variable para los tests: la de verdad crea
// una tarea del sistema.
var connectDeadman = withDeadman

// applyInTerminal lo ejecuta contándolo en la terminal.
func (c *change) applyInTerminal(ctx context.Context, s report.Style, deadman bool, timeout time.Duration) (*remediate.Manifest, error) {
	// Si se corta la sesión SSH no queremos morir a mitad de un cambio.
	signal.Ignore(syscall.SIGHUP)
	defer context.AfterFunc(ctx, func() {
		say("\n  %s Interrumpido: lo que está en marcha termina o se deshace, y no se empieza nada más.\n", s.Yellow(report.Sym("⚠")))
	})()
	say("\n")
	return c.apply(ctx, terminalHooks(ctx, s, deadman, timeout))
}

// partialCode es el código de salida de un cambio que solo quedó aplicado en
// parte. Los códigos de salida son estables: ver
// docs/formatos.md.
const partialCode = 4

// changeExit es el código de salida de un cambio: 0 si todo quedó aplicado,
// partialCode si solo una parte, 1 si nada y 130 si se interrumpió.
func changeExit(ctx context.Context, m *remediate.Manifest) error {
	switch {
	case ctx.Err() != nil:
		return interrupted("el resumen de arriba dice qué ha quedado aplicado")
	case m.Status == remediate.StatusFailed:
		return &ExitError{Code: 1}
	case m.Status == remediate.StatusPartial:
		return &ExitError{Code: partialCode}
	}
	return nil
}

// interrupted es el error de lo que se corta con Ctrl+C.
func interrupted(msg string) error { return &ExitError{Code: 130, Msg: "interrumpido: " + msg} }

// stopped traduce el error de algo que solo lee y se cortó con Ctrl+C.
func stopped(err error) error {
	if errors.Is(err, context.Canceled) {
		return interrupted("no se ha cambiado nada")
	}
	return err
}

// outcomes cuenta en qué quedaron los controles de un cambio. Los que
// fallaron y no se pudieron deshacer del todo van aparte, en stuck: no se
// puede decir de ellos que están revertidos.
func outcomes(m *remediate.Manifest) (n map[string]int, stuck int) {
	changed := map[string]bool{}
	for _, e := range m.Entries {
		if e.Attempted && !e.RolledBack {
			changed[e.RuleID] = true
		}
	}
	n = map[string]int{}
	for _, r := range m.Rules {
		if changed[r.RuleID] && r.Outcome != remediate.OutcomeVerified {
			stuck++
			continue
		}
		n[r.Outcome]++
	}
	return n, stuck
}

// hardenPlan es el cambio de "adarve harden": los controles que fallan en un
// perfil y sus acciones.
type hardenPlan struct {
	change
	prof   *rule.Profile
	rules  []*rule.Rule
	before []engine.Result
	eng    *engine.Engine
	info   platform.Info
}

// planHarden evalúa el perfil y calcula el plan. Solo lee.
func planHarden(ctx context.Context, cfg config.Config, info platform.Info, f hardenFlags) (*hardenPlan, error) {
	if f.wave < 1 || f.wave > 3 {
		return nil, fmt.Errorf("--wave debe ser 1, 2 o 3")
	}
	cat, err := loadCatalog(cfg)
	if err != nil {
		return nil, err
	}
	prof, err := resolveProfile(cat, info, firstNonEmpty(f.profile, cfg.Profile))
	if err != nil {
		return nil, err
	}
	rules, err := selectRules(cat, info.Tags, prof, f.ids, f.category)
	if err != nil {
		return nil, err
	}
	p := &hardenPlan{prof: prof, info: info, rules: rules}
	p.eng = engine.New()
	p.eng.HostTags = info.Tags
	p.before = evaluate(ctx, p.eng, p.rules, info, nil)
	p.change = change{host: info.Hostname, profile: prof.ID, wave: f.wave,
		items: remediate.BuildPlan(ctx, p.before, remediate.Options{
			Wave: f.wave, IncludeRemote: f.includeRemote, ForceLocal: f.forceLocal, DomainJoined: info.DomainJoined, HostTags: info.Tags,
		}),
		verify: func(ctx context.Context, r *rule.Rule) engine.Result {
			return p.eng.Run(ctx, []*rule.Rule{r}, nil)[0]
		},
	}
	// Interrumpido, los controles y los estados que quedaban por leer salen
	// como error: ese plan no vale.
	return p, ctx.Err()
}

// scoreNow vuelve a evaluar el perfil después del cambio. Si se interrumpe,
// queda sin evaluar: con los controles a medias no sería la puntuación.
func (p *hardenPlan) scoreNow(ctx context.Context) engine.Score {
	results := evaluate(ctx, p.eng, p.rules, p.info, nil)
	if ctx.Err() != nil {
		return engine.Score{}
	}
	return engine.ComputeScore(results)
}

// planSurfaceFix convierte los hallazgos con reglas del firewall conocidas
// en un cambio que las limita a la red local. Solo lee.
func planSurfaceFix(ctx context.Context, host string, rules []*rule.Rule, includeRemote bool) (*change, error) {
	c := &change{host: host, profile: "surface"}
	for _, r := range rules {
		switch {
		case len(r.Remediation.Actions) == 0:
			c.items = append(c.items, &remediate.Item{Rule: r, Status: remediate.ItemNothing, Reason: r.Remediation.Summary})
		case r.Remediation.Safety == "remote-access" && !includeRemote:
			c.items = append(c.items, &remediate.Item{Rule: r, Status: remediate.ItemRemote,
				Reason: "puede cortar el acceso remoto: requiere --include-remote (con dead-man switch)"})
		default:
			c.items = append(c.items, remediate.PlanRule(ctx, r))
		}
	}
	c.verify = verifyFirewallSteps(c.items)
	return c, ctx.Err()
}
