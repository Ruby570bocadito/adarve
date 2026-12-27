// Package cli implementa la línea de comandos de Adarve.
package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/spf13/cobra"

	"github.com/Ruby570bocadito/adarve/internal/config"
	"github.com/Ruby570bocadito/adarve/internal/platform"
	"github.com/Ruby570bocadito/adarve/internal/probes"
	"github.com/Ruby570bocadito/adarve/internal/remediate"
	"github.com/Ruby570bocadito/adarve/internal/report"
	"github.com/Ruby570bocadito/adarve/internal/version"
	"github.com/Ruby570bocadito/adarve/pkg/rule"
	"github.com/Ruby570bocadito/adarve/rules"
)

// ExitError permite devolver un código de salida concreto.
type ExitError struct {
	Code int
	Msg  string
}

func (e *ExitError) Error() string { return e.Msg }

type globalFlags struct {
	noColor  bool
	rulesDir []string
	// trustEnv permite, con privilegios, las variables ADARVE_HOME,
	// ADARVE_RELEASES_URL y ADARVE_REPO.
	trustEnv bool
}

var gf globalFlags

// Execute ejecuta la CLI y devuelve el código de salida.
func Execute() int {
	root := newRoot()
	if err := root.Execute(); err != nil {
		var ee *ExitError
		if errors.As(err, &ee) {
			if ee.Msg != "" {
				sayErr("%s\n", ee.Msg)
			}
			return ee.Code
		}
		sayErr("error: %v\n", err)
		return 1
	}
	return 0
}

func newRoot() *cobra.Command {
	cobra.EnableCommandSorting = false // en la ayuda, primero lo que más se usa
	root := &cobra.Command{
		Use:   "adarve <orden>",
		Short: "Revisar y reparar la seguridad de un equipo con Windows o Linux",
		Long: `Adarve lee cómo está configurado un equipo con Windows, Windows Server o Linux,
dice qué falla y por qué importa, y puede repararlo dejando siempre la vuelta
atrás preparada.

Para empezar:
  adarve info             qué equipo es y qué perfil le toca
  adarve scan --open      una ronda, con el informe en el navegador
  adarve harden           qué repararía; no cambia nada
  adarve harden --apply   repararlo
  adarve rollback         dejarlo como estaba
  adarve ui               todo lo anterior, en el navegador

Ejecútalo como administrador (Windows) o con sudo (Linux): sin privilegios hay
datos que el sistema no enseña.`,
		SilenceUsage:  true,
		SilenceErrors: true,
		Version:       version.Version,
	}
	root.SetVersionTemplate(version.String() + "\n")
	root.PersistentFlags().StringSliceVar(&gf.rulesDir, "rules-dir", nil, "añadir reglas propias de esta `carpeta` (se puede repetir)")
	root.PersistentFlags().BoolVar(&gf.noColor, "no-color", false, "sin colores")
	root.PersistentFlags().BoolVar(&gf.trustEnv, "trust-env", false, "con privilegios, tener en cuenta las variables ADARVE_*")
	root.PersistentPreRun = func(cmd *cobra.Command, _ []string) { dropUntrustedEnv(cmd) }
	root.AddCommand(newScanCmd(), newHardenCmd(), newRollbackCmd(), newHistoryCmd(), newExceptionsCmd(), newSurfaceCmd(), newScheduleCmd(), newUICmd(),
		newRulesCmd(), newProfilesCmd(), newInfoCmd(), newUpdateCmd(), newInitCmd(), newVersionCmd(), newDeadmanCmd())
	root.CompletionOptions.HiddenDefaultCmd = true
	strictArgs(root)
	localize(root)
	return root
}

// loadConfig lee config.yaml. Si está mal, avisa y sigue con los valores por
// defecto: vale para mirar, no para cambiar el equipo ni para la ronda diaria
// (ver readConfig).
func loadConfig() config.Config {
	cfg, err := readConfig()
	if err != nil {
		warn(err.Error())
	}
	return cfg
}

// readConfig lee config.yaml y devuelve el error si está mal, junto con los
// valores por defecto. Sin privilegios el fichero no se puede leer (en Windows
// la carpeta es solo para administradores): se usan esos valores sin avisar.
//
// Con privilegios, si otro usuario puede modificar la carpeta de
// configuración o config.yaml, no se usa: podría apuntar las
// actualizaciones a un espejo suyo o añadir reglas. Se avisa y se usan los
// valores por defecto ("adarve init" restablece los permisos).
func readConfig() (config.Config, error) {
	if !configTrusted() {
		c := config.Default()
		c.Rules.ExtraDirs = nil // rules.d tampoco es fiable
		return c, nil
	}
	cfg, err := config.Load()
	if errors.Is(err, fs.ErrPermission) && !probes.Privileged() {
		err = nil
	}
	for _, w := range cfg.Warnings {
		warn(w)
	}
	check := config.CheckRuleDir
	if !checksTrust() {
		check = func(string) error { return nil }
	}
	cfg.Rules.ExtraDirs = usableRuleDirs(cfg.Rules.ExtraDirs, check)
	return cfg, err
}

// brokenConfig explica por qué no se sigue con los valores por defecto.
func brokenConfig(err error) error {
	return fmt.Errorf("%w. Corrígelo antes: con la configuración por defecto se usaría otro perfil y faltarían las reglas propias", err)
}

// usableRuleDirs quita de las carpetas de reglas propias las que no se pueden
// usar, y avisa: sin decir nada, sus controles dejarían de evaluarse sin que
// nadie lo notara. check comprueba que solo las cambie un administrador: una
// regla puede llevar cambios que harden aplica con todos los privilegios.
func usableRuleDirs(dirs []string, check func(string) error) []string {
	var out []string
	for _, d := range dirs {
		if st, err := os.Stat(d); err != nil || !st.IsDir() {
			// rules.d es opcional; una carpeta puesta a mano, no.
			if d != filepath.Join(config.ConfigDir(), "rules.d") {
				warn(d + " no es una carpeta de reglas o no se puede leer (rules.extra_dirs de config.yaml): sus reglas no se evalúan")
			}
			continue
		}
		if err := check(d); err != nil {
			warn("no se usan las reglas de " + d + " porque un usuario sin privilegios podría cambiarlas: " + err.Error())
			continue
		}
		out = append(out, d)
	}
	return out
}

var warned sync.Map

// warn avisa una sola vez de cada cosa: la consola vuelve a leer la
// configuración y las reglas en cada petición.
func warn(msg string) {
	if _, dup := warned.LoadOrStore(msg, true); !dup {
		sayErr("aviso: %s\n", msg)
	}
}

var (
	trustOnce sync.Once
	trusted   = true
)

// checksTrust indica si hay que comprobar quién puede cambiar lo que lee
// Adarve. Sin privilegios no aplica cambios y la carpeta de un usuario es suya.
// Con ADARVE_HOME tampoco: con privilegios solo se conserva si se aceptó con
// --trust-env (ver dropUntrustedEnv).
func checksTrust() bool {
	return probes.Privileged() && config.Env("HOME") == ""
}

// configTrusted indica si la configuración (config.yaml, exceptions.yaml,
// rules.d) es fiable (ver checksTrust).
func configTrusted() bool {
	trustOnce.Do(func() {
		if !checksTrust() {
			return
		}
		probs := config.TrustProblems()
		if len(probs) == 0 {
			return
		}
		trusted = false
		sayErr("aviso: se ignoran config.yaml, exceptions.yaml y las reglas propias porque un usuario sin privilegios podría haberlos modificado:\n")
		for _, p := range probs {
			sayErr("  · %v\n", p.Err)
		}
		sayErr("  Revisa su contenido y ejecuta \"adarve init\" para restablecer los permisos.\n")
	})
	return trusted
}

// reportsDir es donde "scan --save" guarda los informes: el directorio de
// la configuración o, sin privilegios, la carpeta del usuario (en Windows
// solo los administradores pueden escribir en %ProgramData%\Adarve).
func reportsDir(cfg config.Config) (dir string, user bool) {
	if probes.Privileged() || config.Env("HOME") != "" {
		return cfg.Reports.Dir, false
	}
	if d, err := config.UserReportsDir(); err == nil {
		return d, true
	}
	return cfg.Reports.Dir, false
}

// ensureDataDirs prepara las carpetas de Adarve con sus permisos
// restringidos antes de que un comando con privilegios escriba en ellas.
//
//   - Si no existen (nadie ejecutó "adarve init"), las crea con "init": así
//     no heredan los permisos de %ProgramData%, donde cualquier usuario
//     puede crear ficheros.
//   - Si existen pero otro usuario puede modificarlas (las creó él antes,
//     o las creó una versión anterior sin restringirlas), aparta la
//     configuración, las instantáneas y los informes no fiables
//     (*.no-confiable-<fecha>) y restablece los permisos.
func ensureDataDirs() error {
	for _, d := range []string{config.ConfigDir(), config.DataDir()} {
		if _, err := os.Stat(d); errors.Is(err, fs.ErrNotExist) {
			if _, err := config.Init(); err != nil {
				return fmt.Errorf("no se pudieron preparar las carpetas de Adarve: %w", err)
			}
			return nil
		}
	}
	return secureDataDirs()
}

// secureDataDirs aparta lo que no es fiable y restablece los permisos si otro
// usuario puede modificar las carpetas de Adarve (ver ensureDataDirs).
func secureDataDirs() error {
	if !checksTrust() {
		return nil
	}
	probs := append(config.TrustProblems(), config.DataProblems()...)
	if len(probs) == 0 {
		return nil
	}
	sayErr("aviso: las carpetas de Adarve tenían permisos inseguros:\n")
	for _, p := range probs {
		sayErr("  · %v\n", p.Err)
		if p.Path == config.ConfigDir() || p.Path == config.DataDir() {
			continue // se restringen abajo; su contenido no fiable se aparta aparte
		}
		if dst, err := config.Quarantine(p.Path); err != nil {
			return err
		} else {
			sayErr("    apartado en %s: revísalo antes de recuperarlo\n", dst)
		}
	}
	if _, err := config.Init(); err != nil {
		return fmt.Errorf("no se pudieron restablecer los permisos de las carpetas de Adarve: %w", err)
	}
	if probs := append(config.TrustProblems(), config.DataProblems()...); len(probs) > 0 {
		return fmt.Errorf("las carpetas de Adarve siguen sin ser seguras: %v", probs[0].Err)
	}
	sayErr("  Permisos restablecidos: solo los administradores pueden modificarlas.\n")
	return nil
}

// loadCatalog carga el paquete oficial y las reglas adicionales.
func loadCatalog(cfg config.Config) (*rule.Catalog, error) {
	c := rule.NewCatalog()
	if err := c.LoadFS(rules.FS, "rules/"); err != nil {
		return nil, fmt.Errorf("paquete oficial de reglas: %w", err)
	}
	dirs := append([]string{}, cfg.Rules.ExtraDirs...)
	dirs = append(dirs, gf.rulesDir...)
	for _, d := range dirs {
		// LoadDir no se queja de una carpeta que falta: con una errata en
		// --rules-dir o en "rules lint" parecería que sus reglas están bien.
		if st, err := os.Stat(d); err != nil || !st.IsDir() {
			return nil, fmt.Errorf("%s no es una carpeta de reglas (o no se puede leer)", d)
		}
		if err := c.LoadDir(d); err != nil {
			return nil, fmt.Errorf("reglas de %s: %w", d, err)
		}
	}
	if errs := c.Validate(probes.KnownSet(), remediate.ValidateAction); len(errs) > 0 {
		var b strings.Builder
		for _, e := range errs {
			b.WriteString("\n  · " + e.Error())
		}
		return nil, fmt.Errorf("hay reglas inválidas:%s", b.String())
	}
	return c, nil
}

// resolveProfile elige el perfil pedido o el de por defecto de la plataforma.
func resolveProfile(c *rule.Catalog, info platform.Info, requested string) (*rule.Profile, error) {
	if requested != "" && requested != "auto" {
		p := c.Profiles[requested]
		if p == nil {
			var ids []string
			for _, x := range c.ProfilesFor(info.Tags) {
				ids = append(ids, x.ID)
			}
			return nil, fmt.Errorf("perfil %q desconocido; disponibles para este equipo: %s", requested, strings.Join(ids, ", "))
		}
		return p, nil
	}
	p := c.DefaultProfile(info.Tags)
	if p == nil {
		return nil, fmt.Errorf("no hay un perfil por defecto para %s (%s); usa --profile", info.Name, strings.Join(info.Tags, ", "))
	}
	return p, nil
}

func stdoutStyle() report.Style { return report.NewStyle(os.Stdout, gf.noColor) }
func stderrStyle() report.Style { return report.NewStyle(os.Stderr, gf.noColor) }

// envOverrides son las variables que cambian de dónde lee Adarve su
// configuración, sus datos o sus actualizaciones. Las de Bastion siguen
// valiendo (ver config.Env).
var envOverrides = []string{
	"ADARVE_HOME", "ADARVE_RELEASES_URL", "ADARVE_REPO",
	"BASTION_HOME", "BASTION_RELEASES_URL", "BASTION_REPO",
}

// dropUntrustedEnv descarta, con privilegios, las variables que redirigen
// la configuración, las instantáneas o las actualizaciones, salvo con
// --trust-env. En Windows, cualquier programa del usuario puede fijarlas en
// HKCU\Environment y la consola elevada del administrador las hereda: con
// ellas, "harden" o "rollback" leerían una configuración o instantáneas que
// controla ese programa, y "update" descargaría de su servidor.
//
// "deadman" es interno (lo lanza harden con su mismo entorno) y las
// conserva para usar las mismas instantáneas.
func dropUntrustedEnv(cmd *cobra.Command) {
	if gf.trustEnv || cmd.Name() == "deadman" || !probes.Privileged() {
		return
	}
	dropEnv()
}

func dropEnv() {
	for _, k := range envOverrides {
		if v := os.Getenv(k); v != "" {
			other := ""
			if !strings.HasSuffix(k, "_HOME") {
				other = ", o --releases-url / --repo en adarve update"
			}
			sayErr("aviso: con privilegios se ignora %s=%s (usa --trust-env si es a propósito%s)\n", k, report.Clean(v), other)
			_ = os.Unsetenv(k)
		}
	}
}
