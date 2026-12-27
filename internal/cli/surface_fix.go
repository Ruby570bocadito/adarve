package cli

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/Ruby570bocadito/adarve/internal/engine"
	"github.com/Ruby570bocadito/adarve/internal/platform"
	"github.com/Ruby570bocadito/adarve/internal/probes"
	"github.com/Ruby570bocadito/adarve/internal/remediate"
	"github.com/Ruby570bocadito/adarve/internal/report"
	"github.com/Ruby570bocadito/adarve/internal/surface"
	"github.com/Ruby570bocadito/adarve/pkg/rule"
)

type surfaceFixFlags struct {
	apply, yes, includeRemote, noDeadman bool
	confirmTimeout                       time.Duration
}

func newSurfaceFixCmd() *cobra.Command {
	var f surfaceFixFlags
	cmd := &cobra.Command{
		Use:   "fix [ID...]",
		Short: "Limitar a la red local lo abierto a cualquiera (solo Windows)",
		Long: `Limita a la red local las reglas del Firewall de Windows que abren un puerto a
cualquiera. Sin --apply solo enseña el plan. Hasta para eso hacen falta
privilegios: sin ellos no se pueden leer las reglas.

Funciona como "adarve harden": guarda cómo estaba cada regla, la cambia,
comprueba que ha quedado limitada y, si no, la deja como estaba. Se deshace
con "adarve rollback".

Los puertos por los que quizá estás entrando (RDP, SSH, WinRM, VNC, Sunshine)
se omiten salvo con --include-remote. Entonces llevan un dead-man switch: si no
confirmas que sigues pudiendo entrar, se deshace solo.

Solo cambia reglas locales: las de una directiva de grupo se corrigen allí. Y
lo que ya entra por otra regla limitada, como una VPN, sigue entrando.

Al aplicar, los códigos de salida son los de "adarve harden".`,
		Example: `  adarve surface fix                         # el plan, regla por regla
  adarve surface fix --apply                 # aplicarlo
  adarve surface fix SURF-APPS-OPEN --apply  # solo ese hallazgo
  adarve rollback                            # deshacerlo`,
		Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return runSurfaceFix(f, args) },
	}
	fl := cmd.Flags()
	fl.BoolVar(&f.apply, "apply", false, "aplicar el plan; sin esto no se cambia nada")
	fl.BoolVar(&f.includeRemote, "include-remote", false, "incluir RDP, SSH, WinRM, VNC y Sunshine")
	fl.DurationVar(&f.confirmTimeout, "confirm-timeout", defaultConfirm, confirmUsage)
	fl.BoolVar(&f.noDeadman, "no-deadman", false, noDeadmanUsage)
	fl.BoolVarP(&f.yes, "yes", "y", false, "no preguntar (no vale con --include-remote)")
	return cmd
}

// surfaceFixRules convierte los hallazgos con reglas conocidas en reglas
// con acciones tipadas, una por regla del firewall. ids limita a esos
// hallazgos; devuelve también los pedidos que no se pueden arreglar.
//
// Una regla del firewall que abre puertos de dos hallazgos (un programa que
// abre el de SSDP y otros suyos) se limita solo con el primero, el más
// grave; si al otro no le queda ninguna, sale sin acciones y con la nota en
// el resumen.
func surfaceFixRules(rep *surface.Report, ids []string) (rules []*rule.Rule, unknown []string) {
	want := map[string]bool{}
	for _, id := range ids {
		want[strings.ToUpper(id)] = true
	}
	seen := map[string]bool{}
	owner := map[string]string{}
	for _, f := range rep.Findings {
		if len(want) > 0 && !want[f.ID] {
			continue
		}
		seen[f.ID] = true
		if len(f.FirewallRules) == 0 {
			continue
		}
		r := &rule.Rule{ID: f.ID, Title: f.Title, Severity: f.Severity, Category: "surface",
			Remediation: rule.Remediation{Summary: "Limitar a la red local las reglas que abren el puerto a cualquiera", BreakingRisk: "medium"}}
		if f.RemoteAccess() {
			r.Remediation.Safety = "remote-access"
		}
		var shared []string
		for _, name := range f.FirewallRules {
			if o, ok := owner[name]; ok {
				if !slices.Contains(shared, o) {
					shared = append(shared, o)
				}
				continue
			}
			owner[name] = f.ID
			r.Remediation.Actions = append(r.Remediation.Actions, rule.Action{Type: "firewall.remote_address",
				Params: map[string]any{"rule": name, "remote": "LocalSubnet"}})
		}
		if len(r.Remediation.Actions) == 0 {
			r.Remediation.Summary = "sus reglas ya se limitan con " + strings.Join(shared, " y ")
		}
		rules = append(rules, r)
	}
	for _, id := range ids {
		if !seen[strings.ToUpper(id)] {
			unknown = append(unknown, strings.ToUpper(id))
		}
	}
	return rules, unknown
}

func runSurfaceFix(f surfaceFixFlags, ids []string) error {
	if runtime.GOOS != "windows" {
		return fmt.Errorf("adarve surface fix solo funciona en Windows; en Linux, cada hallazgo de adarve surface explica cómo limitar el puerto (ufw, firewalld)")
	}
	if !f.noDeadman {
		if err := checkConfirmTimeout(f.confirmTimeout); err != nil {
			return err
		}
	}
	if err := requireAdmin("leer las reglas del firewall"); err != nil {
		return err
	}
	info := platform.Detect()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	rep, err := analyzeSurface(ctx)
	if ctx.Err() != nil {
		return stopped(ctx.Err())
	}
	if err != nil {
		return err
	}
	rules, unknown := surfaceFixRules(rep, ids)
	if len(unknown) > 0 {
		return fmt.Errorf("no hay ningún hallazgo %s (los IDs están en adarve surface)", strings.Join(unknown, ", "))
	}
	s := stdoutStyle()
	if len(rules) == 0 {
		rest := ""
		if len(rep.Findings) > 0 {
			rest = ": el resto se corrige con «adarve harden» o a mano, como indica cada hallazgo"
		}
		say("\n  %s Ningún hallazgo tiene reglas del firewall que limitar%s.\n\n", s.Green(report.Sym("✓")), rest)
		return nil
	}

	fix, err := planSurfaceFix(ctx, info.Hostname, rules, f.includeRemote)
	if err != nil {
		return stopped(err)
	}
	planned, remote := printSurfaceFixPlan(s, rep, fix.items)

	if !f.apply {
		say("\n  %s %s\n", s.Yellow(report.Sym("⚠")), s.Bold("Simulación: no se ha cambiado nada."))
		if planned > 0 {
			cmd := "adarve surface fix"
			if len(ids) > 0 {
				cmd += " " + strings.ToUpper(strings.Join(ids, " "))
			}
			if f.includeRemote {
				cmd += " --include-remote"
			}
			say("    Para aplicar: %s\n", s.Bold(report.Together(cmd+" --apply")))
		}
		say("\n")
		return nil
	}
	if planned == 0 {
		say("\n  %s Nada que aplicar con estos criterios.\n\n", s.Green(report.Sym("✓")))
		return nil
	}
	if remote > 0 && f.yes && !f.noDeadman {
		return fmt.Errorf("los cambios de acceso remoto necesitan confirmación interactiva; en máquinas desechables usa --no-deadman")
	}
	if !f.yes {
		if err := askYesNo(ctx, fmt.Sprintf("¿Limitar %s a la red local en %s? Antes se guarda cómo está, para poder deshacerlo.", count(planned, "hallazgo", "hallazgos"), info.Hostname)); err != nil {
			return err
		}
	}
	m, err := fix.applyInTerminal(ctx, s, !f.noDeadman, f.confirmTimeout)
	if err != nil {
		return err
	}
	// Los cambios ya están aplicados y verificados regla a regla: si el
	// análisis final falla, se muestra igualmente el resumen con la
	// instantánea para poder deshacerlos, y solo se avisa.
	after, err := analyzeSurface(ctx)
	if ctx.Err() != nil {
		after, err = nil, nil // interrumpido: no hay un análisis completo que mostrar
	}
	printSurfaceFixSummary(s, m, rep, after)
	if err != nil {
		say("  %s %s\n\n", s.Yellow("!"), s.Yellow("No se pudo repetir el análisis para mostrar la exposición final ("+report.Clean(err.Error())+"): compruébalo con adarve surface."))
	}
	return changeExit(ctx, m)
}

// verifyFirewallSteps comprueba, leyendo de nuevo cada regla, que quedó
// limitada a lo pedido.
func verifyFirewallSteps(items []*remediate.Item) func(ctx context.Context, r *rule.Rule) engine.Result {
	return func(ctx context.Context, r *rule.Rule) engine.Result {
		for _, it := range items {
			if it.Rule != r {
				continue
			}
			for _, st := range it.Steps {
				p := probes.Params(st.Action.Params)
				now, err := st.Rem.Capture(ctx, p)
				if err != nil {
					return engine.Result{Rule: r, Eval: engine.Eval{Status: engine.Fail, Message: err.Error()}}
				}
				if !remediate.Skipped(now) {
					return engine.Result{Rule: r, Eval: engine.Eval{Status: engine.Fail, Actual: fmt.Sprint(now["remote"])}}
				}
			}
		}
		return engine.Result{Rule: r, Eval: engine.Eval{Status: engine.Pass}}
	}
}

func printSurfaceFixPlan(s report.Style, rep *surface.Report, items []*remediate.Item) (planned, remote int) {
	say("\n  %s  %s · exposición %d/100 %s\n", s.Bold("PLAN · limitar a la red local"), report.Clean(rep.Host.Hostname), rep.Score, rep.Grade)
	say("  %s\n", s.Dim(strings.Repeat("─", 72)))
	title := func(mark string, it *remediate.Item) {
		say("  %s %s "+report.Hang+"%s\n", mark, s.Cyan(fmt.Sprintf("%-15s", it.Rule.ID)), report.Clean(it.Rule.Title))
	}
	for _, it := range items {
		if it.Status != remediate.ItemPlanned {
			title(s.Dim("·"), it)
			say("    %s\n", s.Dim(report.Clean(it.Reason)))
			continue
		}
		planned++
		title(s.Green("+"), it)
		for _, st := range it.Steps {
			if remediate.Skipped(st.Before) {
				say("    %s %s\n", s.Dim("·"), s.Dim(report.Clean(fmt.Sprint(st.Before["reason"]))))
				continue
			}
			say("    %s %s\n", s.Dim(report.Sym("→")), report.Clean(st.Desc))
		}
		if it.Remote() {
			remote++
			say("    %s %s\n", s.Yellow(report.Sym("⚠")), s.Yellow("acceso remoto: se aplica con dead-man switch"))
		}
	}
	return planned, remote
}

func printSurfaceFixSummary(s report.Style, m *remediate.Manifest, before, after *surface.Report) {
	n, _ := outcomes(m)
	limited := count(n[remediate.OutcomeVerified], "hallazgo limitado", "hallazgos limitados") + " a la red local"
	now := "?"
	if after != nil {
		now = fmt.Sprintf("%d/100 %s", after.Score, after.Grade)
		limited += fmt.Sprintf(" · %d abiertos a cualquiera (antes %d)", after.Reachable-after.Limited, before.Reachable-before.Limited)
	}
	say("\n  %s\n", s.Dim(strings.Repeat("─", 72)))
	say("  %s  %d/100 %s  →  %s\n", s.Bold("EXPOSICIÓN"), before.Score, before.Grade, s.Bold(now))
	say("  %s %s\n", s.Green(report.Sym("✓")), limited)
	if rest := notApplied(s, m); len(rest) > 0 {
		say("  %s\n", strings.Join(rest, "   "))
	}
	printUndo(s, m)
	say("\n")
}
