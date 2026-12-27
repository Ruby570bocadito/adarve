package cli

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/spf13/cobra"

	"github.com/Ruby570bocadito/adarve/internal/config"
	"github.com/Ruby570bocadito/adarve/internal/desktop"
	"github.com/Ruby570bocadito/adarve/internal/engine"
	"github.com/Ruby570bocadito/adarve/internal/platform"
	"github.com/Ruby570bocadito/adarve/internal/probes"
	"github.com/Ruby570bocadito/adarve/internal/report"
	"github.com/Ruby570bocadito/adarve/internal/version"
	"github.com/Ruby570bocadito/adarve/pkg/rule"
)

type scanFlags struct {
	profile  string
	format   string
	outputs  []string
	save     bool
	open     bool
	minScore int
	showAll  bool
	ids      []string
	category []string
	quiet    bool
}

func newScanCmd() *cobra.Command {
	var f scanFlags
	cmd := &cobra.Command{
		Use:   "scan",
		Short: "Hacer una ronda: evaluar el equipo sin cambiar nada",
		Long: `Evalúa los controles del perfil y dice qué falla, por qué y qué puntuación
queda. Solo lee: no cambia nada.

Si hay una ronda guardada del mismo equipo y perfil, dice también qué ha
empeorado y qué se ha arreglado desde entonces. Con --rule o --category la
puntuación es solo la de esos controles, y ninguna ronda se compara con esa.

Ejecútalo como administrador (Windows) o con sudo (Linux): sin privilegios hay
controles que no se pueden leer y la puntuación es parcial.`,
		Example: `  adarve scan
  adarve scan --save --open                    # guardarla y abrir el informe
  adarve scan -p linux-server-l2               # un perfil más estricto
  adarve scan --category SSH,Firewall --all    # solo eso, con lo que se cumple
  adarve scan -o informe.html -o informe.json
  adarve scan --min-score 80 --quiet           # para un pipeline`,
		RunE: func(cmd *cobra.Command, _ []string) error { return runScan(f) },
	}
	fl := cmd.Flags()
	fl.StringVarP(&f.profile, "profile", "p", "", profileUsage)
	fl.StringSliceVar(&f.ids, "rule", nil, "solo los controles con estos `ID`, separados por comas")
	fl.StringSliceVar(&f.category, "category", nil, "solo estas `categorías`, separadas por comas")
	fl.BoolVarP(&f.showAll, "all", "a", false, "enseñar también lo que se cumple y lo que no aplica")
	fl.BoolVar(&f.save, "save", false, "guardar el informe (HTML y JSON) con los demás")
	fl.StringArrayVarP(&f.outputs, "output", "o", nil, "guardar el informe en un `fichero` .html o .json (se puede repetir)")
	fl.BoolVar(&f.open, "open", false, "abrir el informe al terminar; si no hay -o con un .html, lo guarda como --save")
	fl.StringVarP(&f.format, "format", "f", "console", formatUsage)
	fl.IntVar(&f.minScore, "min-score", 0, "terminar con código 2 si la puntuación es menor que `N`")
	fl.BoolVarP(&f.quiet, "quiet", "q", false, "sin resumen en la terminal")
	return cmd
}

func runScan(f scanFlags) error {
	if f.format != "console" && f.format != "json" {
		return fmt.Errorf("--format debe ser console o json")
	}
	if f.minScore < 0 || f.minScore > 100 {
		return fmt.Errorf("--min-score debe estar entre 0 y 100")
	}
	// Los ficheros de salida se comprueban antes de escanear: un error al
	// final no debe tirar un escaneo largo ni vaciar un fichero existente.
	for _, o := range f.outputs {
		if err := report.CheckOutput(o); err != nil {
			return fmt.Errorf("-o %s: %w", o, err)
		}
	}
	cfg := loadConfig()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	progress := newProgress(f.format == "console" && !f.quiet)
	rep, err := scanReport(ctx, cfg, scanOptions{profile: f.profile, ids: f.ids, cats: f.category, progress: progress.update})
	progress.done()
	if errors.Is(err, context.Canceled) {
		// Un escaneo interrumpido no se guarda ni se escribe: sería la base
		// de la próxima comparación con la mayoría de controles en error.
		return &ExitError{Code: 130, Msg: "ronda interrumpida: no se ha guardado nada"}
	}
	if err != nil {
		return err
	}
	attachScanChanges(cfg, rep)

	switch f.format {
	case "json":
		if err := report.JSON(os.Stdout, rep); err != nil {
			return err
		}
	default:
		if !f.quiet {
			report.Console(stdout(), rep, report.ConsoleOptions{ShowAll: f.showAll, Style: stdoutStyle()})
		}
	}

	// Ficheros de informe.
	msg, s := say, stdoutStyle()
	if f.format == "json" {
		msg, s = sayErr, stderrStyle()
	}
	htmlOut := ""
	for _, o := range f.outputs {
		if err := report.WriteFile(o, rep); err != nil {
			return err
		}
		if ext := strings.ToLower(filepath.Ext(o)); ext == ".html" || ext == ".htm" {
			htmlOut = o
		}
		msg("  %s Informe guardado: %s\n", s.Cyan(report.Sym("→")), o)
	}
	if f.save || (f.open && htmlOut == "") {
		h, j, _, userDir, err := saveReport(cfg, rep)
		if err != nil {
			return err
		}
		htmlOut = h
		msg("  %s Informe HTML: %s\n", s.Cyan(report.Sym("→")), h)
		msg("  %s Informe JSON: %s\n", s.Cyan(report.Sym("→")), j)
		if userDir {
			msg("    %s\n", s.Dim("(en tu carpeta de usuario: sin privilegios no se puede escribir en "+cfg.Reports.Dir+")"))
		}
	}
	if f.open && htmlOut != "" {
		if opened, err := desktop.Open(htmlOut); err != nil {
			msg("  %s No se pudo abrir el navegador (%v): abre tú el fichero.\n", s.Yellow("!"), err)
		} else if opened != htmlOut {
			msg("  %s Copia para tu navegador, que no puede leer los ficheros de root: %s\n", s.Cyan(report.Sym("→")), opened)
		}
	}
	if f.format == "console" && !f.quiet && rep.Score.Failed > 0 {
		next := func(what, cmd string) { msg("  %s %-34s%s\n", s.Dim("·"), what, s.Bold(report.Together(cmd))) }
		next("Por qué falla y cómo se arregla:", "adarve rules show <ID>")
		next("Repararlo (primero, el plan):", hardenCmdLine(hardenFlags{wave: 1, profile: f.profile}, false))
		if htmlOut == "" {
			next("El informe, en el navegador:", "adarve scan --open")
		}
		msg("\n")
	}

	if f.minScore > 0 && !rep.Score.Scored {
		return &ExitError{Code: 2, Msg: fmt.Sprintf("no se ha podido evaluar ningún control: no hay puntuación que comparar con --min-score %d (¿falta ejecutarlo con privilegios?)", f.minScore)}
	}
	if f.minScore > 0 && rep.Score.Value < f.minScore {
		return &ExitError{Code: 2, Msg: fmt.Sprintf("puntuación %d inferior al mínimo exigido (%d)", rep.Score.Value, f.minScore)}
	}
	return nil
}

// scanOptions es qué se evalúa y a quién se le cuenta.
type scanOptions struct {
	profile   string // vacío: el de config.yaml o el del rol del equipo
	ids, cats []string
	// progress recibe (hechas, total) y onResult, cada resultado según se
	// conoce. Se llaman desde varias goroutines a la vez.
	progress func(done, total int)
	onResult func(r engine.Result, done, total int)
}

// scanReport evalúa el perfil (el pedido, el de config.yaml o el del rol
// del equipo), aplica las excepciones y construye el informe.
func scanReport(ctx context.Context, cfg config.Config, o scanOptions) (*engine.Report, error) {
	cat, err := loadCatalog(cfg)
	if err != nil {
		return nil, err
	}
	info := platform.Detect()
	prof, err := resolveProfile(cat, info, firstNonEmpty(o.profile, cfg.Profile))
	if err != nil {
		return nil, err
	}
	if !rule.MatchesPlatform(prof.Platforms, info.Tags) {
		warn(fmt.Sprintf("el perfil %s está pensado para %s y este equipo es %s",
			prof.ID, strings.Join(prof.Platforms, ", "), strings.Join(info.Tags, ", ")))
	}
	selected, err := selectRules(cat, info.Tags, prof, o.ids, o.cats)
	if err != nil {
		return nil, err
	}
	started := time.Now()
	eng := engine.New()
	eng.HostTags = info.Tags
	if o.onResult != nil {
		var done atomic.Int64
		eng.OnResult = func(r engine.Result) { o.onResult(r, int(done.Add(1)), len(selected)) }
	}
	results := evaluate(ctx, eng, selected, info, o.progress)
	if err := ctx.Err(); err != nil {
		// Interrumpido o caducado: los controles que quedaban saldrían como
		// error. No se devuelve un informe para que nadie lo guarde.
		return nil, fmt.Errorf("ronda incompleta: %w", err)
	}
	finished := time.Now()
	return &engine.Report{
		Schema:     engine.SchemaVersion,
		Tool:       engine.ToolInfo{Name: "adarve", Version: version.Version, Commit: version.Commit},
		Host:       info,
		Profile:    prof,
		StartedAt:  started.UTC(),
		FinishedAt: finished.UTC(),
		DurationMs: finished.Sub(started).Milliseconds(),
		Score:      engine.ComputeScore(results),
		Results:    results,
		Filtered:   len(o.ids)+len(o.cats) > 0,
	}, nil
}

// attachScanChanges compara el escaneo con el último guardado del mismo
// equipo y perfil: controles que han empeorado y que se han corregido. Uno de
// una parte del perfil (scan --rule … --save) no vale como base: lo que
// empeorase en el resto pasaría desapercibido.
func attachScanChanges(cfg config.Config, rep *engine.Report) {
	if rep.Profile == nil {
		return
	}
	dir, _ := reportsDir(cfg)
	metas, err := report.ListSaved(dir, rep.Host.Hostname)
	if err != nil {
		return
	}
	i := len(metas)
	rep.Changes = engine.DiffLast(rep, func() *engine.Report {
		for i--; i >= 0; i-- {
			if metas[i].Filtered || metas[i].Profile != rep.Profile.ID {
				continue
			}
			if prev, err := report.LoadSaved(dir, metas[i].ID); err == nil {
				return prev
			}
		}
		return nil
	})
}

// saveReport guarda el informe HTML y JSON en el directorio de informes.
func saveReport(cfg config.Config, rep *engine.Report) (htmlPath, jsonPath, dir string, userDir bool, err error) {
	dir, userDir = reportsDir(cfg)
	if !userDir && probes.Privileged() {
		// Con privilegios se escribe en la carpeta de datos: antes, que
		// exista con sus permisos restringidos (si no, en Windows heredaría
		// los de %ProgramData%, donde cualquier usuario crea ficheros).
		if err := ensureDataDirs(); err != nil {
			return "", "", dir, userDir, err
		}
	}
	htmlPath, jsonPath, err = report.Save(dir, rep, cfg.Reports.Keep)
	if err != nil {
		return "", "", dir, userDir, fmt.Errorf("no se pudo guardar el informe en %s: %w", dir, err)
	}
	if !userDir {
		_ = config.GrantUserRead(dir) // que el navegador sin elevar pueda abrirlo
	}
	return htmlPath, jsonPath, dir, userDir, nil
}

// selectRules elige los controles del perfil para este equipo y, de ellos, los
// de --rule y --category. Un ID o una categoría que no existen son un error:
// con una errata se evaluaría menos de lo pedido sin que nadie lo notara.
func selectRules(cat *rule.Catalog, tags []string, prof *rule.Profile, ids, cats []string) ([]*rule.Rule, error) {
	category := map[string]string{} // en minúsculas → como se escribe
	for _, r := range cat.Rules {
		category[strings.ToLower(r.Category)] = r.Category
	}
	wantID, wantCat := map[string]bool{}, map[string]bool{}
	for _, id := range ids {
		r := cat.Rule(strings.TrimSpace(id))
		if r == nil {
			return nil, fmt.Errorf("no existe el control %q (adarve rules list --all los enumera)", id)
		}
		wantID[r.ID] = true
	}
	for _, c := range cats {
		key := strings.ToLower(strings.TrimSpace(c))
		if category[key] == "" {
			return nil, fmt.Errorf("no existe la categoría %q. Hay: %s", c, strings.Join(slices.Sorted(maps.Values(category)), ", "))
		}
		wantCat[key] = true
	}
	applies := map[string]bool{}
	var out []*rule.Rule
	for _, r := range cat.Select(tags, prof.ID) {
		applies[r.ID] = true
		if (len(wantID) == 0 || wantID[r.ID]) && (len(wantCat) == 0 || wantCat[strings.ToLower(r.Category)]) {
			out = append(out, r)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no hay nada que evaluar: el perfil %s no tiene esos controles para este equipo", prof.ID)
	}
	for _, id := range slices.Sorted(maps.Keys(wantID)) {
		if !applies[id] {
			warn(id + " no se evalúa: no es del perfil " + prof.ID + " para este equipo")
		}
	}
	return out, nil
}

// progress muestra una barra en stderr cuando es una terminal.
type progress struct {
	on    bool
	style report.Style
	mu    sync.Mutex // el motor avisa desde varios hilos
	last  time.Time
	shown int
}

func newProgress(enabled bool) *progress {
	st := stderrStyle()
	return &progress{on: enabled && st.Enabled(), style: st}
}

func (p *progress) update(done, total int) {
	if !p.on || total == 0 {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if done <= p.shown || time.Since(p.last) < 50*time.Millisecond && done < total {
		return
	}
	p.last, p.shown = time.Now(), done
	const w = 28
	filled := done * w / total
	fmt.Fprintf(os.Stderr, "\r  %s %s%s %d/%d controles", p.style.Cyan("Evaluando"),
		p.style.Cyan(strings.Repeat("█", filled)), p.style.Dim(strings.Repeat("░", w-filled)), done, total)
}

func (p *progress) done() {
	if p.on {
		fmt.Fprint(os.Stderr, "\r\x1b[2K")
	}
}

// scoreLabel es la puntuación para mostrar: «72/100 C» o «— (sin evaluar)»
// si no se pudo evaluar ningún control (un 0/100 sería engañoso).
func scoreLabel(sc engine.Score) string {
	if !sc.Scored {
		return "— (sin evaluar)"
	}
	return fmt.Sprintf("%d/100 %s", sc.Value, sc.Grade)
}
