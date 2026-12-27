package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/Ruby570bocadito/adarve/internal/config"
	"github.com/Ruby570bocadito/adarve/internal/engine"
	"github.com/Ruby570bocadito/adarve/internal/notify"
	"github.com/Ruby570bocadito/adarve/internal/platform"
	"github.com/Ruby570bocadito/adarve/internal/probes"
	"github.com/Ruby570bocadito/adarve/internal/report"
	"github.com/Ruby570bocadito/adarve/internal/schedule"
	"github.com/Ruby570bocadito/adarve/internal/surface"
)

func newScheduleCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "schedule [orden]",
		Short: "Hacer una ronda cada día, con avisos",
		Long: `Programa una ronda y un análisis de exposición cada día. Usa el Programador de
tareas en Windows y systemd en Linux (o cron, si no hay systemd). Sin más,
dice cómo está y cómo fueron las últimas veces.

Cada día guarda los dos, los compara con los anteriores y lo anota en el Visor
de eventos o en syslog. Si algo ha empeorado, la tarea termina con código 3 y
puede avisarte al móvil o a un chat (adarve schedule notify).`,
		Example: `  adarve schedule enable             # cada día a las 09:00
  adarve schedule enable --at 13:30
  adarve schedule                    # cómo está y las últimas veces
  adarve schedule disable`,
		RunE: func(cmd *cobra.Command, _ []string) error { return scheduleStatus() },
	}
	var at string
	var unsafePath bool
	enable := &cobra.Command{
		Use:   "enable",
		Short: "Programarla, o cambiar la hora",
		Long: `Crea la tarea diaria, o la actualiza si ya existe. Si el equipo está apagado a
esa hora, se hace al encenderlo (salvo con cron).

La tarea se ejecuta como SYSTEM o root, así que solo se programa si nadie sin
privilegios puede cambiar el programa. Donde lo deja el instalador es un sitio
seguro; una carpeta de descargas, no.`,
		RunE: func(cmd *cobra.Command, _ []string) error { return scheduleEnable(at, unsafePath) },
	}
	enable.Flags().StringVar(&at, "at", "09:00", "`hora` del día, de 00:00 a 23:59")
	enable.Flags().BoolVar(&unsafePath, "unsafe-path", false, "programarla aunque otros puedan cambiar el programa: solo en laboratorios")
	disable := &cobra.Command{
		Use:   "disable",
		Short: "Quitarla; los informes guardados se quedan",
		RunE:  func(cmd *cobra.Command, _ []string) error { return scheduleDisable() },
	}
	status := &cobra.Command{
		Use:   "status",
		Short: "Ver cómo está y las últimas veces",
		RunE:  func(cmd *cobra.Command, _ []string) error { return scheduleStatus() },
	}
	run := &cobra.Command{
		Use:   "run",
		Short: "Hacerla ahora (es lo que ejecuta la tarea)",
		RunE:  func(cmd *cobra.Command, _ []string) error { return scheduleRun() },
	}
	cmd.AddCommand(enable, disable, status, run, newScheduleNotifyCmd())
	return cmd
}

func requireAdmin(what string) error {
	if probes.Privileged() {
		return nil
	}
	return fmt.Errorf("%s requiere privilegios. %s", what, report.AdminHint(platform.Detect().Family))
}

func scheduleEnable(at string, unsafePath bool) error {
	if err := schedule.ValidAt(at); err != nil {
		return err
	}
	if err := requireAdmin("programar la ronda"); err != nil {
		return err
	}
	sched, err := schedule.New()
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	// La tarea se ejecuta como SYSTEM o root: si un usuario sin privilegios
	// puede sustituir el ejecutable, obtiene esos privilegios.
	if err := schedule.SafeExecutable(exe); err != nil && !unsafePath {
		return fmt.Errorf("no se programa: %w. Instala Adarve con el instalador (Program Files o /usr/local/bin) y vuelve a intentarlo", err)
	}
	if err := ensureDataDirs(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	st, err := sched.Enable(ctx, exe, at)
	if err != nil {
		return fmt.Errorf("no se pudo programar la ronda: %w", err)
	}
	s := stdoutStyle()
	say("\n  %s Ronda programada cada día a las %s\n", s.Green(report.Sym("✓")), s.Bold(firstNonEmpty(st.At, at)))
	printScheduleStatus(s, st)
	cfg := loadConfig()
	if err := notify.InstallLocal(); err != nil {
		say("    %s %s\n", s.Yellow("!"), s.Yellow("No se pudo registrar el origen Adarve en el Visor de eventos: "+err.Error()))
	}
	fact(s, "    ", 9, "Avisos", notifyText(cfg.Notify))
	if cfg.Notify.Webhook == "" {
		fact(s, "    ", 9, "", s.Dim("Para recibirlos en el móvil o en un chat: "+report.Together("adarve schedule notify --set <url>")))
	}
	say("    %s\n\n", s.Dim("Para probarla ahora: adarve schedule run · los resultados se ven en adarve ui"))
	return nil
}

func scheduleDisable() error {
	if err := requireAdmin("quitar la ronda diaria"); err != nil {
		return err
	}
	sched, err := schedule.New()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := sched.Disable(ctx); err != nil {
		return fmt.Errorf("no se pudo quitar la tarea: %w", err)
	}
	s := stdoutStyle()
	say("\n  %s Ronda diaria quitada. Los informes guardados se quedan.\n\n", s.Green(report.Sym("✓")))
	return nil
}

func printScheduleStatus(s report.Style, st schedule.Status) {
	for _, d := range [][2]string{{"Mediante", st.Mechanism}, {"Ejecuta", st.Command}, {"Próxima", st.NextRun}, {"Estado", st.Detail}} {
		if d[1] != "" {
			fact(s, "    ", 9, d[0], d[1])
		}
	}
}

func scheduleStatus() error {
	s := stdoutStyle()
	sched, err := schedule.New()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	return showSchedule(ctx, s, sched)
}

func showSchedule(ctx context.Context, s report.Style, sched schedule.Scheduler) error {
	st, queryErr := sched.Get(ctx)
	say("\n")
	switch {
	case queryErr != nil:
		// Se dice al final, como error: un script no debe tomarlo por «no
		// hay ninguna ronda programada».
	case st.Mechanism == "":
		say("  %s No hay ninguna ronda programada. Para programarla: %s\n", s.Dim("·"), s.Bold(report.Together("adarve schedule enable")))
	case st.Enabled:
		say("  %s Ronda cada día a las %s\n", s.Green(report.Sym("✓")), s.Bold(st.At))
		printScheduleStatus(s, st)
		if probes.Privileged() {
			fact(s, "    ", 9, "Avisos", notifyText(loadConfig().Notify))
		}
	default:
		say("  %s La ronda está programada, pero desactivada\n", s.Yellow("!"))
		printScheduleStatus(s, st)
	}
	runs, err := schedule.ReadRuns(schedule.LogPath(config.DataDir()))
	switch {
	case err != nil && errors.Is(err, os.ErrPermission):
		say("  %s %s\n", s.Dim("·"), s.Dim("Sin privilegios no se pueden ver las últimas veces."))
	case len(runs) > 0:
		say("\n  %s\n", s.Bold("ÚLTIMAS VECES"))
		tb := report.Table{Indent: "  "}
		tb.Row(report.Styled("FECHA", s.Bold), report.Styled("POSTURA", s.Bold), report.Styled("EXPOSICIÓN", s.Bold), report.Styled("CAMBIOS", s.Bold))
		for i := len(runs) - 1; i >= 0 && i >= len(runs)-7; i-- {
			r := runs[i]
			changes := report.Styled("sin empeorar", s.Dim)
			var worse []string
			if r.Regressions > 0 {
				worse = append(worse, count(r.Regressions, "control empeorado", "controles empeorados"))
			}
			if r.NewExposure > 0 {
				worse = append(worse, count(r.NewExposure, "cambio que aumenta la exposición", "cambios que aumentan la exposición"))
			}
			if len(worse) > 0 {
				changes = report.Styled(strings.Join(worse, ", "), s.Red)
			}
			if len(r.Errors) > 0 {
				changes = report.Styled("error: "+strings.Join(r.Errors, "; "), s.Red)
			}
			tb.Row(r.Time.Local().Format("2006-01-02 15:04"), runScanText(r), runSurfaceText(r), changes)
		}
		tb.Write(stdout())
		if last := runs[len(runs)-1]; len(last.NotifyErrors) > 0 {
			say("\n  %s El último aviso no llegó: %s\n    %s\n", s.Yellow("!"), strings.Join(last.NotifyErrors, "; "),
				s.Dim("Para probarlo: adarve schedule notify"))
		}
	}
	say("\n")
	if queryErr != nil {
		return fmt.Errorf("no se pudo consultar la tarea: %w", queryErr)
	}
	return nil
}

// scheduleRun hace la ronda programada: guarda un escaneo y un análisis
// de superficie (comparado con el anterior) y lo anota en schedule.log.
func scheduleRun() error {
	if err := requireAdmin("hacer la ronda programada"); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	dirsErr := ensureDataDirs()
	cfg, err := config.Config{}, dirsErr
	if err == nil {
		cfg, err = readConfig()
	}
	run, ev := scheduledRun(ctx, cfg, err)
	run.NotifyErrors = deliver(ctx, cfg.Notify, ev)
	var logErr error
	if dirsErr == nil { // si no, ahí puede escribir otro usuario
		logErr = schedule.AppendRun(schedule.LogPath(config.DataDir()), run)
	}
	say("postura %s · %s · exposición %s · %s\n",
		runScanText(run), count(run.Regressions, "control empeorado", "controles empeorados"),
		runSurfaceText(run), count(run.NewExposure, "cambio que aumenta la exposición", "cambios que aumentan la exposición"))
	for _, e := range run.NotifyErrors {
		sayErr("aviso no enviado: %s\n", e)
	}
	switch {
	case len(run.Errors) > 0:
		return &ExitError{Code: 1, Msg: strings.Join(run.Errors, "; ")}
	case run.NewExposure > 0 || run.Regressions > 0:
		return &ExitError{Code: 3, Msg: "la postura o la exposición han empeorado desde el análisis anterior (adarve scan y adarve surface lo detallan)"}
	}
	if logErr != nil {
		return fmt.Errorf("no se pudo anotar la ejecución: %w", logErr)
	}
	return nil
}

// scheduledRun hace el análisis y devuelve lo que se anota y el aviso que se
// da. Si las carpetas o config.yaml están mal (err) no analiza nada, porque
// compararía otro perfil con el de ayer, pero también se anota y se avisa: si
// no, la ronda dejaría de hacerse sin que nadie lo supiera.
func scheduledRun(ctx context.Context, cfg config.Config, err error) (schedule.Run, notify.Event) {
	run := schedule.Run{Time: time.Now().UTC(), ScanUnscored: true, SurfaceUnscored: true}
	host, _ := os.Hostname()
	if err != nil {
		run.Errors = []string{err.Error()}
		return run, scheduleEvent(host, run, false, false, nil, nil)
	}
	var regressions []engine.RuleChange
	var exposure []surface.Change
	scanOK, surfaceOK := false, false

	if rep, err := scanReport(ctx, cfg, scanOptions{}); err != nil {
		run.Errors = append(run.Errors, "ronda: "+err.Error())
	} else {
		attachScanChanges(cfg, rep)
		if _, _, _, _, err := saveReport(cfg, rep); err != nil {
			run.Errors = append(run.Errors, err.Error())
		} else {
			scanOK = true
			run.ScanScore = rep.Score.Value
			run.ScanUnscored = !rep.Score.Scored
			if rep.Changes != nil {
				regressions = rep.Changes.Regressions
				run.Regressions = len(regressions)
			}
		}
	}
	if srep, err := analyzeSurface(ctx); err != nil || ctx.Err() != nil {
		// Interrumpido: no se guarda un análisis a medias.
		if err == nil {
			err = ctx.Err()
		}
		run.Errors = append(run.Errors, "superficie: "+err.Error())
	} else {
		dir, userDir := attachSurfaceChanges(cfg, srep)
		if _, _, err := report.SaveSurface(dir, srep, cfg.Reports.Keep); err != nil {
			run.Errors = append(run.Errors, "superficie: "+err.Error())
		} else {
			if !userDir {
				_ = config.GrantUserRead(dir)
			}
			surfaceOK = true
			run.SurfaceScore, run.SurfaceUnscored = srep.Score, false
			if srep.Host.Hostname != "" {
				host = srep.Host.Hostname
			}
			if srep.Changes != nil {
				for _, c := range srep.Changes.Items {
					if c.Bad() {
						exposure = append(exposure, c)
					}
				}
				run.NewExposure = len(exposure)
			}
		}
	}
	return run, scheduleEvent(host, run, scanOK, surfaceOK, regressions, exposure)
}

// runScanText es la postura de una ejecución programada para mostrarla.
func runScanText(r schedule.Run) string {
	if r.ScanUnscored {
		return "sin evaluar"
	}
	return fmt.Sprintf("%d/100", r.ScanScore)
}

// runSurfaceText es su exposición.
func runSurfaceText(r schedule.Run) string {
	if r.SurfaceUnscored {
		return "sin evaluar"
	}
	return fmt.Sprintf("%d/100", r.SurfaceScore)
}
