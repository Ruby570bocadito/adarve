package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/Ruby570bocadito/adarve/internal/config"
	"github.com/Ruby570bocadito/adarve/internal/platform"
	"github.com/Ruby570bocadito/adarve/internal/report"
	"github.com/Ruby570bocadito/adarve/internal/surface"
	"github.com/Ruby570bocadito/adarve/internal/version"
	"github.com/Ruby570bocadito/adarve/pkg/rule"
)

type surfaceFlags struct {
	format, failOn       string
	outputs              []string
	all, save, failOnNew bool
}

func newSurfaceCmd() *cobra.Command {
	var f surfaceFlags
	cmd := &cobra.Command{
		Use:   "surface",
		Short: "Ver qué escucha en la red y quién puede llegar",
		Long: `Dice qué programas aceptan conexiones, quién puede llegar a ellos según el
firewall y qué conviene cerrar: servicios de riesgo, reglas demasiado abiertas,
carpetas compartidas con todos y programas manipulados o sin firmar. Solo lee.

La puntuación va de 0 a 100 y baja con cada riesgo. Si hay un análisis guardado
(--save), dice también qué ha cambiado desde entonces.

Ejecútalo como administrador o con sudo: sin privilegios no se ven los
programas de otros usuarios.`,
		Example: `  adarve surface
  adarve surface --all                 # también lo que solo escucha en local
  adarve surface -o puertas.html       # un informe para compartir o imprimir
  adarve surface --save                # el siguiente dirá qué ha cambiado
  adarve surface --save --fail-on-new  # código 3 si la exposición ha crecido
  adarve surface --fail-on high        # código 2 si hay algo alto o crítico
  adarve surface fix                   # el plan para cerrarlo (Windows)`,
		RunE: func(cmd *cobra.Command, _ []string) error { return runSurface(f) },
	}
	fl := cmd.Flags()
	fl.BoolVarP(&f.all, "all", "a", false, "enseñar también lo que solo escucha en el propio equipo")
	fl.BoolVar(&f.save, "save", false, "guardar el análisis (HTML y JSON) para comparar el siguiente")
	fl.StringArrayVarP(&f.outputs, "output", "o", nil, "guardar el análisis en un `fichero` .html o .json (se puede repetir)")
	fl.StringVarP(&f.format, "format", "f", "console", formatUsage)
	fl.StringVar(&f.failOn, "fail-on", "", "terminar con código 2 si hay algo de esta `severidad` o más: critical, high, medium o low")
	fl.BoolVar(&f.failOnNew, "fail-on-new", false, "terminar con código 3 si la exposición ha crecido desde el último guardado")
	cmd.AddCommand(newSurfaceFixCmd())
	return cmd
}

// analyzeSurface recoge el inventario y lo analiza.
func analyzeSurface(ctx context.Context) (*surface.Report, error) {
	inv, err := surface.Collect(ctx)
	if err != nil {
		return nil, err
	}
	return surface.Analyze(inv, platform.Detect(), version.Version, time.Now()), nil
}

// attachSurfaceChanges compara el análisis con el último guardado del
// equipo. Devuelve el directorio de informes y si es el del usuario.
func attachSurfaceChanges(cfg config.Config, rep *surface.Report) (dir string, userDir bool) {
	dir, userDir = reportsDir(cfg)
	prev, err := report.LatestSurface(dir, rep.Host.Hostname)
	switch {
	case err != nil && !errors.Is(err, fs.ErrPermission):
		warn("no se pudo leer el último análisis guardado: " + err.Error())
	case prev != nil:
		rep.Changes = surface.Diff(prev, rep)
	}
	return dir, userDir
}

func runSurface(f surfaceFlags) error {
	format, outputs, failOn, all := f.format, f.outputs, f.failOn, f.all
	if format != "console" && format != "json" {
		return fmt.Errorf("--format debe ser console o json")
	}
	var threshold rule.Severity
	if failOn != "" {
		threshold = rule.Severity(strings.ToLower(failOn))
		if !threshold.Valid() || threshold == rule.SevInfo {
			return fmt.Errorf("--fail-on debe ser critical, high, medium o low")
		}
	}
	for _, o := range outputs {
		if err := report.CheckOutput(o); err != nil {
			return fmt.Errorf("-o %s: %w", o, err)
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	rep, err := analyzeSurface(ctx)
	if ctx.Err() != nil {
		return &ExitError{Code: 130, Msg: "análisis interrumpido: no se ha guardado nada"}
	}
	if err != nil {
		return err
	}
	cfg := loadConfig()
	dir, userDir := attachSurfaceChanges(cfg, rep)
	if format == "json" {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(rep); err != nil {
			return err
		}
	} else {
		report.SurfaceConsole(stdout(), rep, all, stdoutStyle())
	}
	for _, output := range outputs {
		var buf bytes.Buffer
		switch strings.ToLower(filepath.Ext(output)) {
		case ".json":
			b, err := json.MarshalIndent(rep, "", "  ")
			if err != nil {
				return err
			}
			buf.Write(append(b, '\n'))
		case ".html", ".htm":
			if err := report.SurfaceHTML(&buf, rep); err != nil {
				return err
			}
		}
		if err := os.MkdirAll(filepath.Dir(output), 0o750); err != nil {
			return err
		}
		if err := os.WriteFile(output, buf.Bytes(), 0o640); err != nil {
			return err
		}
		sayErr("  %s Análisis guardado: %s\n", report.Sym("→"), output)
	}
	if f.save {
		if !userDir {
			if err := ensureDataDirs(); err != nil {
				return err
			}
		}
		h, _, err := report.SaveSurface(dir, rep, cfg.Reports.Keep)
		if err != nil {
			return fmt.Errorf("no se pudo guardar el análisis en %s: %w", dir, err)
		}
		if !userDir {
			_ = config.GrantUserRead(dir)
		}
		sayErr("  %s Análisis guardado para comparar el siguiente: %s\n", report.Sym("→"), h)
	}
	if f.failOnNew && rep.Changes != nil {
		for _, c := range rep.Changes.Items {
			if c.Bad() {
				return &ExitError{Code: 3, Msg: "la exposición ha crecido desde el último análisis guardado"}
			}
		}
	}
	if threshold != "" {
		for _, f := range rep.Findings {
			if f.Severity.Rank() <= threshold.Rank() {
				return &ExitError{Code: 2, Msg: fmt.Sprintf("hay hallazgos de severidad %s o mayor", strings.ToLower(report.SeverityLabel(threshold)))}
			}
		}
	}
	return nil
}
