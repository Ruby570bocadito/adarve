package cli

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/Ruby570bocadito/adarve/internal/config"
	"github.com/Ruby570bocadito/adarve/internal/engine"
	"github.com/Ruby570bocadito/adarve/internal/platform"
	"github.com/Ruby570bocadito/adarve/internal/remediate"
	"github.com/Ruby570bocadito/adarve/internal/report"
	"github.com/Ruby570bocadito/adarve/internal/version"
	"github.com/Ruby570bocadito/adarve/pkg/rule"
)

type hardenFlags struct {
	profile        string
	wave           int
	ids            []string
	category       []string
	apply          bool
	yes            bool
	includeRemote  bool
	forceLocal     bool
	noDeadman      bool
	confirmTimeout time.Duration
}

func snapshotStore() *remediate.Store {
	s := &remediate.Store{Dir: filepath.Join(config.DataDir(), "snapshots")}
	if checksTrust() {
		s.Trust = config.CheckTree
	}
	return s
}

// Opciones que comparten varias órdenes.
const (
	profileUsage   = "`perfil` (por defecto, el de config.yaml o el del rol del equipo)"
	confirmUsage   = "`plazo` para confirmar que sigues pudiendo entrar"
	noDeadmanUsage = "sin dead-man switch: solo en máquinas de usar y tirar"
	formatUsage    = "`formato` de lo que sale por la terminal: console o json"
)

func newHardenCmd() *cobra.Command {
	var f hardenFlags
	cmd := &cobra.Command{
		Use:   "harden",
		Short: "Reparar lo que falla (sin --apply, solo enseña el plan)",
		Long: `Repara los controles que fallan. Sin --apply solo enseña el plan: qué
cambiaría y qué puede dejar de funcionar.

Al aplicar, con cada control guarda cómo estaba, hace el cambio y vuelve a
comprobarlo; si no surte efecto, lo deja como estaba. Después se puede
deshacer todo con "adarve rollback".

La ola dice hasta qué riesgo de romper algo se llega: 1, ninguno o bajo;
2, también medio; 3, también alto.

Lo que puede dejarte fuera si entras por SSH o por escritorio remoto se omite
salvo con --include-remote. Entonces va lo último y con un dead-man switch: si
no confirmas que sigues pudiendo entrar, se deshace solo.

Con Ctrl+C termina el control en marcha y no empieza ninguno más.

Al aplicar, el código de salida es 0 si todo quedó aplicado, 4 si solo una
parte, 1 si nada y 130 si se interrumpió.`,
		Example: `  adarve harden                             # el plan de la ola 1
  adarve harden --apply                     # aplicarla
  adarve harden --wave 2 --apply            # hasta riesgo medio
  adarve harden --rule WIN-NET-006 --apply  # solo ese control
  adarve rollback                           # deshacerlo`,
		RunE: func(cmd *cobra.Command, _ []string) error { return runHarden(f) },
	}
	fl := cmd.Flags()
	fl.BoolVar(&f.apply, "apply", false, "aplicar el plan; sin esto no se cambia nada")
	fl.IntVarP(&f.wave, "wave", "w", 1, "hasta qué `ola` llegar: 1, 2 o 3")
	fl.StringSliceVar(&f.ids, "rule", nil, "solo los controles con estos `ID`, separados por comas")
	fl.StringSliceVar(&f.category, "category", nil, "solo estas `categorías`, separadas por comas")
	fl.StringVarP(&f.profile, "profile", "p", "", profileUsage)
	fl.BoolVar(&f.includeRemote, "include-remote", false, "incluir lo que puede cortar el acceso remoto (SSH, RDP)")
	fl.DurationVar(&f.confirmTimeout, "confirm-timeout", defaultConfirm, confirmUsage)
	fl.BoolVar(&f.noDeadman, "no-deadman", false, noDeadmanUsage)
	fl.BoolVar(&f.forceLocal, "force-local", false, "cambiar en local lo que gestiona una directiva de grupo")
	fl.BoolVarP(&f.yes, "yes", "y", false, "no preguntar (no vale con --include-remote)")
	return cmd
}

func runHarden(f hardenFlags) error {
	if f.wave < 1 || f.wave > 3 {
		return fmt.Errorf("--wave debe ser 1, 2 o 3")
	}
	if !f.noDeadman {
		if err := checkConfirmTimeout(f.confirmTimeout); err != nil {
			return err
		}
	}
	if f.apply {
		if err := requireAdmin("aplicar cambios"); err != nil {
			return err
		}
	}
	info := platform.Detect()
	cfg, err := readConfig()
	if err != nil {
		return brokenConfig(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	p, err := planHarden(ctx, cfg, info, f)
	if err != nil {
		return stopped(err)
	}
	before := engine.ComputeScore(p.before)
	s := stdoutStyle()
	printPlan(s, info, p.prof, f, p.items, before)

	planned, remote := p.planned()
	if !f.apply {
		say("\n  %s %s\n", s.Yellow(report.Sym("⚠")), s.Bold("Simulación: no se ha cambiado nada."))
		if len(planned) > 0 {
			say("    Para aplicar: %s\n", s.Bold(report.Together(hardenCmdLine(f, true))))
		}
		if !info.IsAdmin {
			if before.Skipped > 0 {
				say("    %s\n", s.Dim("Sin privilegios faltan en el plan "+count(before.Skipped, "control que no se ha podido evaluar.", "controles que no se han podido evaluar.")))
			}
			say("    %s\n", s.Dim("Aplicar requiere privilegios. "+report.AdminHint(info.Family)))
		}
		say("\n")
		return nil
	}
	if len(planned) == 0 {
		say("\n  %s Nada que aplicar con estos criterios.\n\n", s.Green(report.Sym("✓")))
		return nil
	}
	if remote > 0 && f.yes && !f.noDeadman {
		return fmt.Errorf("los cambios de acceso remoto necesitan confirmación interactiva; en máquinas desechables usa --no-deadman")
	}
	if !f.yes {
		if err := askYesNo(ctx, fmt.Sprintf("¿Reparar %s en %s? Antes se guarda cómo está, para poder deshacerlo.", count(len(planned), "control", "controles"), info.Hostname)); err != nil {
			return err
		}
	}
	m, err := p.applyInTerminal(ctx, s, !f.noDeadman, f.confirmTimeout)
	if err != nil {
		return err
	}
	printHardenSummary(s, m, before, p.scoreNow(ctx))
	return changeExit(ctx, m)
}

func hardenCmdLine(f hardenFlags, apply bool) string {
	parts := []string{"adarve harden"}
	if f.wave != 1 {
		parts = append(parts, fmt.Sprintf("--wave %d", f.wave))
	}
	if f.profile != "" {
		parts = append(parts, "-p "+quoteArg(f.profile))
	}
	if len(f.ids) > 0 {
		parts = append(parts, "--rule "+quoteArg(strings.Join(f.ids, ",")))
	}
	if len(f.category) > 0 {
		parts = append(parts, "--category "+quoteArg(strings.Join(f.category, ",")))
	}
	if f.includeRemote {
		parts = append(parts, "--include-remote")
	}
	// Sin estas opciones el plan sería otro: con --force-local entran los
	// valores gestionados por GPO y con --rules-dir, las reglas propias.
	if f.forceLocal {
		parts = append(parts, "--force-local")
	}
	for _, d := range gf.rulesDir {
		parts = append(parts, "--rules-dir "+quoteArg(d))
	}
	if apply {
		parts = append(parts, "--apply")
	}
	return strings.Join(parts, " ")
}

var waveNames = map[int]string{
	1: "solo lo que no debería notarse",
	2: "también lo que puede afectar a algún programa",
	3: "también lo que conviene probar antes en otro equipo",
}

// planColumn es donde empieza el texto de cada control en el plan: tras la
// severidad y el ID.
const planColumn = 25

func printPlan(s report.Style, info platform.Info, prof *rule.Profile, f hardenFlags, items []*remediate.Item, sc engine.Score) {
	line := s.Dim(strings.Repeat("─", 72))
	say("\n  %s  %s %s\n", s.Bold(s.Cyan(report.Sym("▲")+" ADARVE")), s.Dim("·"), s.Dim("plan de reparación  "+version.Version))
	say("  %s\n", line)
	fact(s, "  ", 9, "Equipo", s.Bold(info.Hostname)+" "+s.Dim("· "+info.DisplayName()))
	fact(s, "  ", 9, "Perfil", prof.Name+" "+s.Dim("("+prof.ID+")"))
	fact(s, "  ", 9, "Ola", fmt.Sprintf("%d · %s", f.wave, waveNames[f.wave]))
	fact(s, "  ", 9, "Postura", scoreLabel(sc)+" · "+count(sc.Failed, "control fallido", "controles fallidos"))
	if sc.Exceptions > 0 {
		fact(s, "  ", 9, "", s.Dim(fmt.Sprintf("%d con excepción vigente: no se tocan (adarve exceptions)", sc.Exceptions)))
	}

	groups := []struct {
		status remediate.ItemStatus
		title  string
		hint   string
	}{
		{remediate.ItemPlanned, "SE REPARAN", ""},
		{remediate.ItemWave, "SON DE UNA OLA POSTERIOR", "añade --wave 2 o --wave 3"},
		{remediate.ItemRemote, "PUEDEN CORTAR EL ACCESO REMOTO", "añade --include-remote"},
		{remediate.ItemGPO, "LOS FIJA UNA DIRECTIVA DE GRUPO", "corrígelos en la GPO o añade --force-local"},
		{remediate.ItemManual, "HAY QUE HACERLOS A MANO", "adarve rules show <ID>"},
		{remediate.ItemCaptureError, "NO SE HA PODIDO LEER CÓMO ESTÁN", ""},
		{remediate.ItemUnsupported, "NO SE PUEDEN REPARAR EN ESTE SISTEMA", ""},
		{remediate.ItemNothing, "SIN NADA QUE CAMBIAR", ""},
	}
	under := strings.Repeat(" ", planColumn)
	for _, g := range groups {
		var sel []*remediate.Item
		for _, it := range items {
			if it.Status == g.status {
				sel = append(sel, it)
			}
		}
		if len(sel) == 0 {
			continue
		}
		title := s.Bold(g.title) + " " + s.Dim(fmt.Sprintf("(%d)", len(sel)))
		if g.hint != "" {
			title += "  " + s.Dim(report.Together("→ "+g.hint))
		}
		say("\n  %s\n  %s\n", title, line)
		for _, it := range sel {
			rem := it.Rule.Remediation
			risk := "sin riesgo"
			if rem.BreakingRisk != "none" {
				risk = "riesgo " + report.RiskLabel(rem.BreakingRisk)
			}
			if g.status == remediate.ItemWave {
				risk += fmt.Sprintf(" · ola %d", rule.RiskWave(rem.BreakingRisk))
			}
			if rem.RebootRequired {
				risk += " · reinicio"
			}
			say("  %s %s "+report.Hang+"%s  %s\n", s.Severity(it.Rule.Severity), s.Cyan(fmt.Sprintf("%-13s", it.Rule.ID)), it.Rule.Title, s.Dim(report.Together(risk)))
			switch g.status {
			case remediate.ItemPlanned:
				for _, st := range it.Steps {
					say("%s%s "+report.Hang+"%s\n", under, s.Dim("·"), report.Clean(st.Desc))
				}
				if it.Rule.Impact != "" {
					say("%s"+report.Hang+"%s %s\n", under, s.Yellow("Antes de tocarlo:"), report.Clean(it.Rule.Impact))
				}
			case remediate.ItemManual:
				say("%s"+report.Hang+"%s\n", under, s.Dim(report.Clean(rem.Summary)))
			case remediate.ItemCaptureError, remediate.ItemUnsupported, remediate.ItemNothing:
				say("%s"+report.Hang+"%s\n", under, s.Dim(report.Clean(it.Reason)))
			}
		}
	}
}

func hardenEvents(s report.Style) func(remediate.Event) {
	item := func(mark string, it *remediate.Item, note string) {
		say("  %s %s "+report.Hang+"%s\n", mark, s.Cyan(fmt.Sprintf("%-13s", it.Rule.ID)), report.Clean(it.Rule.Title))
		if note != "" {
			say("%s"+report.Hang+"%s\n", strings.Repeat(" ", 18), note)
		}
	}
	return func(e remediate.Event) {
		switch e.Kind {
		case "verified":
			item(s.Green(report.Sym("✓")), e.Item, "")
		case "failed":
			item(s.Red(report.Sym("✗")), e.Item, s.Red("error: "+report.Clean(e.Item.Message)))
		case "not-effective":
			item(s.Yellow("↺"), e.Item, s.Yellow(report.Clean(e.Item.Message)))
		case "nothing":
			// Al aplicar, todas sus acciones se omitieron: ya no había nada
			// que cambiar (alguien lo corrigió entre el plan y la aplicación).
			item(s.Dim("·"), e.Item, s.Dim("sin cambios: ya estaba como se pedía"))
		case "remote-phase":
			say("\n  %s\n", s.Bold("Cambios de acceso remoto (con dead-man switch)"))
		case "remote-confirmed":
			say("  %s Acceso remoto confirmado: se mantienen los cambios.\n", s.Green(report.Sym("✓")))
		case "remote-reverted":
			if e.Err != nil {
				say("  %s %s\n", s.Red(report.Sym("✗")), s.Red("Acceso remoto no confirmado y NO se pudo deshacer del todo: "+report.Clean(e.Err.Error())))
				say("    %s\n", s.Red("El dead-man switch sigue armado y lo reintentará; también puedes usar adarve rollback."))
				return
			}
			say("  %s Acceso remoto no confirmado: cambios deshechos.\n", s.Yellow("↺"))
		}
	}
}

func confirmRemote(ctx context.Context, s report.Style) func(time.Duration) bool {
	return func(timeout time.Duration) bool {
		say("\n  %s %s\n", s.Yellow(report.Sym("⚠")), s.Bold("Comprueba AHORA que puedes abrir una sesión NUEVA (SSH/RDP) en este equipo."))
		say("    Si no confirmas en %s, los cambios de acceso remoto se deshacen solos.\n", timeout.Round(time.Second))
		say("    Escribe %s y pulsa Intro para mantenerlos: ", s.Bold("confirmar"))
		ctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		line, err := readLine(ctx, os.Stdin)
		if err != nil {
			say("\n")
			return false
		}
		return strings.EqualFold(strings.TrimSpace(line), "confirmar")
	}
}

// askYesNo pregunta en la terminal antes de cambiar algo. Solo devuelve nil si
// la respuesta es que sí.
func askYesNo(ctx context.Context, q string) error {
	if st, err := os.Stdin.Stat(); err != nil || st.Mode()&os.ModeCharDevice == 0 {
		sayErr("\n  Aquí no se puede preguntar: usa --yes para confirmar.\n")
		return &ExitError{Code: 1, Msg: cancelled}
	}
	discardPendingInput()
	say("\n  %s [s/N] ", q)
	line, err := readLine(ctx, os.Stdin)
	if err != nil {
		say("\n")
		return stopped(err)
	}
	if !isYes(line) {
		return &ExitError{Code: 1, Msg: cancelled}
	}
	return nil
}

// ctrlCGrace es lo que se espera a la señal de Ctrl+C cuando la lectura de la
// terminal se corta: en Windows acaba un instante antes de que llegue.
const ctrlCGrace = 200 * time.Millisecond

// readLine lee una línea sin dejar de atender a ctx: una lectura de la
// terminal no se puede interrumpir, así que va aparte y se abandona. Con
// Ctrl+C o al vencer el plazo devuelve el error de ctx.
func readLine(ctx context.Context, in io.Reader) (string, error) {
	ch := make(chan string, 1)
	go func() {
		line, err := bufio.NewReader(in).ReadString('\n')
		if err != nil {
			select {
			case <-ctx.Done():
			case <-time.After(ctrlCGrace):
			}
		}
		ch <- line
	}()
	select {
	case line := <-ch:
		return line, ctx.Err()
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

// cancelled explica cómo confirmar cuando la respuesta no fue "s".
const cancelled = "cancelado: no se ha cambiado nada. Para confirmar, escribe s y pulsa Intro (o añade --yes)."

// isYes acepta s, si, sí, y o yes en cualquier caja. La consola de Windows
// puede entregar la "í" de "sí" en otra página de códigos (uno o dos bytes
// que no son ASCII): también se acepta.
func isYes(answer string) bool {
	// Solo se pasan a minúsculas las letras ASCII: strings.ToLower cambiaría
	// los bytes inválidos por U+FFFD.
	a := []byte(strings.TrimSpace(answer))
	for i, c := range a {
		if 'A' <= c && c <= 'Z' {
			a[i] = c + 'a' - 'A'
		}
	}
	return yesWord(string(a))
}

func yesWord(a string) bool {
	switch a {
	case "s", "si", "sí", "y", "yes":
		return true
	}
	if rest, ok := strings.CutPrefix(a, "s"); ok && len(rest) >= 1 && len(rest) <= 2 {
		for i := 0; i < len(rest); i++ {
			if rest[i] < 0x80 {
				return false
			}
		}
		return true
	}
	return false
}

func printHardenSummary(s report.Style, m *remediate.Manifest, before, after engine.Score) {
	n, _ := outcomes(m)
	say("\n  %s\n", s.Dim(strings.Repeat("─", 72)))
	say("  %s  %s  →  %s\n", s.Bold("POSTURA"), scoreLabel(before), s.Bold(scoreLabel(after)))
	say("  %s\n", strings.Join(append([]string{
		s.Green(report.Sym("✓")) + " " + report.Together(count(n[remediate.OutcomeVerified], "reparado y comprobado", "reparados y comprobados")),
	}, notApplied(s, m)...), "   "))
	if m.Status == remediate.StatusNothing {
		say("  %s No se ha cambiado nada: no hay nada que deshacer.\n", s.Dim("·"))
	}
	printUndo(s, m)
	if m.RebootRequired {
		say("  %s Reinicia el equipo para completar algunos cambios.\n", s.Yellow(report.Sym("⚠")))
	}
	say("\n")
}

// notApplied resume los controles que no quedaron aplicados y por qué.
func notApplied(s report.Style, m *remediate.Manifest) []string {
	n, stuck := outcomes(m)
	var out []string
	add := func(mark string, n int, one, many string) {
		if n > 0 {
			out = append(out, mark+" "+report.Together(count(n, one, many)))
		}
	}
	add(s.Red(report.Sym("✗")), stuck, "sin deshacer del todo", "sin deshacer del todo")
	add(s.Red(report.Sym("✗")), n[remediate.OutcomeFailed], "con error (restaurado)", "con error (restaurados)")
	add(s.Yellow("↺"), n[remediate.OutcomeNotEffective], "sin efecto (restaurado)", "sin efecto (restaurados)")
	add(s.Yellow("↺"), n[remediate.OutcomeReverted], "deshecho (acceso remoto)", "deshechos (acceso remoto)")
	add(s.Yellow("·"), n[remediate.OutcomeInterrupted], "sin empezar (interrumpido)", "sin empezar (interrumpido)")
	add(s.Dim("·"), n[remediate.OutcomeNothing], "sin cambios (ya estaba bien)", "sin cambios (ya estaban bien)")
	return out
}

// printUndo dice cómo deshacer el cambio mientras quede algo que deshacer,
// también si falló y no se pudo revertir.
func printUndo(s report.Style, m *remediate.Manifest) {
	if m.Pending() > 0 {
		say("  %s Para deshacerlo: %s\n", s.Cyan(report.Sym("→")), s.Bold(report.Together("adarve rollback "+m.ID)))
	}
}

// ---- rollback / history / deadman ------------------------------------------------

func newRollbackCmd() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "rollback [ID]",
		Short: "Deshacer un cambio (por defecto, el último)",
		Long: `Deja los valores que cambió Adarve como estaban antes. Sin ID deshace el
último cambio; los demás los enumera "adarve history".

Antes enseña lo que va a restaurar y pregunta. Si algo falla sigue con lo
demás, y se puede repetir: solo reintenta lo que quedó pendiente.`,
		Example: `  adarve rollback
  adarve rollback chg-20261015-193000`,
		Args: argCount(0, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := requireAdmin("deshacer un cambio"); err != nil {
				return err
			}
			store := snapshotStore()
			var m *remediate.Manifest
			var err error
			if len(args) == 1 {
				m, err = store.Load(args[0])
			} else {
				m, err = store.Latest()
			}
			if err != nil {
				return err
			}
			s := stdoutStyle()
			say("\n  %s %s · %s · %s\n", s.Bold("Deshacer"), s.Bold(m.ID), m.CreatedAt.Local().Format("2006-01-02 15:04"), report.Clean(m.Profile))
			n := 0
			for i := len(m.Entries) - 1; i >= 0; i-- {
				e := m.Entries[i]
				if e.Attempted && !e.RolledBack {
					n++
					say("  %s %s "+report.Hang+"%s\n", s.Dim("↺"), s.Cyan(fmt.Sprintf("%-13s", e.RuleID)), report.Clean(e.Describe()))
				}
			}
			if n == 0 {
				say("  %s Este cambio ya está deshecho.\n\n", s.Green(report.Sym("✓")))
				return nil
			}
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
			defer stop()
			if !yes {
				if err := askYesNo(ctx, fmt.Sprintf("¿Dejar %s como estaba antes?", count(n, "valor", "valores"))); err != nil {
					return err
				}
			}
			unlock, err := store.Lock()
			if err != nil {
				return err
			}
			defer unlock()
			// Se relee con el bloqueo tomado: mientras se pedía confirmación,
			// el dead-man switch u otro rollback pudo cambiar el manifiesto.
			if m, err = store.Load(m.ID); err != nil {
				return err
			}
			// Empezado, termina aunque se pulse Ctrl+C o se corte la sesión.
			signal.Ignore(syscall.SIGHUP)
			if err := remediate.Rollback(ctx, m, nil); err != nil {
				return fmt.Errorf("rollback incompleto: %w", err)
			}
			say("  %s Cambio %s deshecho.\n\n", s.Green(report.Sym("✓")), m.ID)
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "no pedir confirmación")
	return cmd
}

func newHistoryCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "history",
		Short: "Ver los cambios aplicados",
		RunE: func(cmd *cobra.Command, _ []string) error {
			all, err := snapshotStore().List()
			if err != nil {
				return err
			}
			if len(all) == 0 {
				say("No hay cambios registrados.\n")
				return nil
			}
			s := stdoutStyle()
			names := map[string]string{
				remediate.StatusApplied: "aplicado", remediate.StatusPartial: "parcial", remediate.StatusFailed: "fallido",
				remediate.StatusRolledBack: "deshecho", remediate.StatusInProgress: "interrumpido", remediate.StatusNothing: "sin cambios",
			}
			var tb report.Table
			tb.Row(report.Styled("CAMBIO", s.Bold), report.Styled("FECHA", s.Bold), report.Styled("PERFIL", s.Bold), report.Styled("OLA", s.Bold), report.Styled("ESTADO", s.Bold), report.Styled("CONTROLES", s.Bold))
			for _, m := range all {
				ok := 0
				for _, r := range m.Rules {
					if r.Outcome == remediate.OutcomeVerified {
						ok++
					}
				}
				wave := strconv.Itoa(m.Wave)
				if m.Wave == 0 {
					wave = "—" // adarve surface fix no va por olas
				}
				tb.Row(m.ID, m.CreatedAt.Local().Format("2006-01-02 15:04"), m.Profile, wave, names[m.Status], fmt.Sprintf("%d de %d", ok, len(m.Rules)))
			}
			tb.Write(stdout())
			return nil
		},
	}
}

func newDeadmanCmd() *cobra.Command {
	var timeout time.Duration
	cmd := &cobra.Command{
		Use:    "deadman ID",
		Short:  "Uso interno: revierte el acceso remoto si no se confirma a tiempo",
		Hidden: true,
		Args:   argCount(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			signal.Ignore(syscall.SIGHUP)
			return runDeadman(args[0], timeout)
		},
	}
	cmd.Flags().DurationVar(&timeout, "timeout", 2*time.Minute, "plazo de confirmación")
	return cmd
}
