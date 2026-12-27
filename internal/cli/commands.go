package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/Ruby570bocadito/adarve/internal/config"
	"github.com/Ruby570bocadito/adarve/internal/platform"
	"github.com/Ruby570bocadito/adarve/internal/probes"
	"github.com/Ruby570bocadito/adarve/internal/report"
	"github.com/Ruby570bocadito/adarve/internal/selfupdate"
	"github.com/Ruby570bocadito/adarve/internal/version"
	"github.com/Ruby570bocadito/adarve/pkg/rule"
)

// ---- info ------------------------------------------------------------------

func newInfoCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "info",
		Short: "Ver el sistema, el rol, el perfil y las rutas",
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg := loadConfig()
			info := platform.Detect()
			cat, err := loadCatalog(cfg)
			if err != nil {
				return err
			}
			prof, _ := resolveProfile(cat, info, cfg.Profile)
			repDir, _ := reportsDir(cfg)
			if asJSON {
				out := map[string]any{"version": version.Version, "host": info, "config": config.File(), "reports": repDir}
				if prof != nil {
					out["default_profile"] = prof.ID
				}
				enc := json.NewEncoder(os.Stdout)
				enc.SetIndent("", "  ")
				return enc.Encode(out)
			}
			s := stdoutStyle()
			row := func(k, v string) { fact(s, "  ", 19, k, v) }
			say("\n")
			row("Versión", version.String())
			row("Equipo", info.Hostname)
			row("Sistema", info.DisplayName())
			if info.Build != "" {
				row("Compilación", info.Build)
			}
			if info.Kernel != "" {
				row("Kernel", info.Kernel)
			}
			row("Arquitectura", info.Arch)
			row("Rol", firstNonEmpty(report.RoleLabel(info.Role), info.Role))
			if info.DomainJoined {
				row("Dominio", info.Domain)
			}
			row("Etiquetas", strings.Join(info.Tags, ", "))
			row("Con privilegios", map[bool]string{true: s.Green("sí"), false: s.Yellow("no: hay controles que no se podrán leer")}[info.IsAdmin])
			if prof != nil {
				row("Perfil por defecto", prof.ID+" · "+prof.Name)
			}
			row("Controles", fmt.Sprint(len(cat.Select(info.Tags, profID(prof)))))
			row("Tipos de consulta", strings.Join(probes.Available(), ", "))
			row("Configuración", config.File())
			row("Informes", repDir)
			say("\n")
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "en JSON")
	return cmd
}

func profID(p *rule.Profile) string {
	if p == nil {
		return ""
	}
	return p.ID
}

// ---- rules -----------------------------------------------------------------

func newRulesCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "rules <orden>", Short: "Consultar los controles y comprobar reglas propias"}

	var all bool
	var profile string
	list := &cobra.Command{
		Use:   "list",
		Short: "Ver los controles de este equipo, o todos con --all",
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg := loadConfig()
			cat, err := loadCatalog(cfg)
			if err != nil {
				return err
			}
			var rs []*rule.Rule
			switch {
			case all:
				rs = append(rs, cat.Rules...)
				rule.SortRules(rs)
			default:
				info := platform.Detect()
				p, err := resolveProfile(cat, info, firstNonEmpty(profile, cfg.Profile))
				if err != nil {
					return err
				}
				rs = cat.Select(info.Tags, p.ID)
			}
			s := stdoutStyle()
			var tb report.Table
			tb.Row(report.Styled("ID", s.Bold), report.Styled("SEVERIDAD", s.Bold), report.Styled("CATEGORÍA", s.Bold), report.Styled("TÍTULO", s.Bold))
			for _, r := range rs {
				tb.Row(r.ID, report.SeverityLabel(r.Severity), r.Category, r.Title)
			}
			tb.Write(stdout())
			say("\n%s\n", count(len(rs), "control", "controles"))
			return nil
		},
	}
	list.Flags().BoolVar(&all, "all", false, "los de todos los sistemas y perfiles")
	list.Flags().StringVarP(&profile, "profile", "p", "", profileUsage)

	show := &cobra.Command{
		Use:   "show <ID>",
		Short: "Ver la ficha de un control: por qué importa y cómo se arregla",
		Args:  argCount(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg := loadConfig()
			cat, err := loadCatalog(cfg)
			if err != nil {
				return err
			}
			r := cat.Rule(args[0])
			if r == nil {
				return fmt.Errorf("no existe el control %s (adarve rules list --all los enumera)", args[0])
			}
			printRule(r)
			if e, expired := loadExceptions().Find(r.ID, platform.Detect().Hostname, time.Now()); e != nil {
				s := stdoutStyle()
				state := s.Blue(fmt.Sprintf("vigente hasta el %s", e.Expires))
				if expired {
					state = s.Yellow("caducada el " + e.Expires)
				}
				say("  %s "+report.Hang+"%s · %s · %s\n\n", s.Bold("EXCEPCIÓN"), state, report.Clean(e.Owner), report.Clean(e.Reason))
			}
			return nil
		},
	}

	lint := &cobra.Command{
		Use:   "lint [carpeta...]",
		Short: "Comprobar que las reglas propias están bien escritas",
		Args:  cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg := config.Default()
			cfg.Rules.ExtraDirs = args
			cat, err := loadCatalog(cfg)
			if err != nil {
				return err
			}
			say("%s %d reglas y %d perfiles válidos\n", report.Sym("✓"), len(cat.Rules), len(cat.Profiles))
			return nil
		},
	}
	doc := &cobra.Command{
		Use:   "doc",
		Short: "Generar el catálogo en Markdown (docs/catalogo.md)",
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg := loadConfig()
			cat, err := loadCatalog(cfg)
			if err != nil {
				return err
			}
			writeCatalogMarkdown(os.Stdout, cat)
			return nil
		},
	}
	cmd.AddCommand(list, show, lint, doc)
	return cmd
}

// writeCatalogMarkdown genera docs/catalogo.md entero.
func writeCatalogMarkdown(w io.Writer, cat *rule.Catalog) {
	groups := []struct {
		title string
		match func(*rule.Rule) bool
	}{
		{"Linux", func(r *rule.Rule) bool { return strings.HasPrefix(r.Platforms[0], "linux") }},
		{"Windows y Windows Server", func(r *rule.Rule) bool { return strings.HasPrefix(r.Platforms[0], "windows") }},
	}
	profiles := make([]*rule.Profile, 0, len(cat.Profiles))
	for _, p := range cat.Profiles {
		profiles = append(profiles, p)
	}
	sort.Slice(profiles, func(i, j int) bool { return profiles[i].ID < profiles[j].ID })

	auto, manual := 0, 0
	for _, r := range cat.Rules {
		if len(r.Remediation.Actions) > 0 {
			auto++
		}
		if r.Check.Op == "manual" {
			manual++
		}
	}
	fmt.Fprintf(w, `# Catálogo de controles

<!-- Generado con "adarve rules doc". No lo edites a mano: cambia las reglas en rules/. -->

Los %d controles que trae Adarve. %d los repara %s; los %d de revisión manual reúnen los datos y dejan el veredicto a una persona, sin contar en la puntuación. Para ver uno entero, con lo que mira, por qué importa y qué puede romper:

%s
adarve rules show LNX-SSH-001
%s

Los que dicen «acceso remoto» pueden cortarte el paso y solo se reparan con %s.

## Perfiles

`, len(cat.Rules), auto, "`adarve harden`", manual, "```bash", "```", "`--include-remote`")
	fmt.Fprintln(w, "| Perfil | Nombre | Hereda de | Por defecto en |")
	fmt.Fprintln(w, "|---|---|---|---|")
	for _, p := range profiles {
		fmt.Fprintf(w, "| `%s` | %s | %s | %s |\n", p.ID, p.Name, strings.Join(p.Extends, ", "), strings.Join(p.DefaultFor, ", "))
	}
	for _, g := range groups {
		var rs []*rule.Rule
		for _, r := range cat.Rules {
			if g.match(r) {
				rs = append(rs, r)
			}
		}
		sort.SliceStable(rs, func(i, j int) bool {
			if rs[i].Category != rs[j].Category {
				return rs[i].Category < rs[j].Category
			}
			return rs[i].ID < rs[j].ID
		})
		fmt.Fprintf(w, "\n## %s (%d)\n", g.title, len(rs))
		cur := ""
		for _, r := range rs {
			if r.Category != cur {
				cur = r.Category
				fmt.Fprintf(w, "\n### %s\n\n", cur)
				fmt.Fprintln(w, "| ID | Control | Severidad | Perfiles | ATT&CK | Riesgo de rotura | Lo repara |")
				fmt.Fprintln(w, "|---|---|---|---|---|---|---|")
			}
			auto := ""
			if len(r.Remediation.Actions) > 0 {
				auto = "sí"
				if r.Remediation.Safety == "remote-access" {
					auto = "sí, acceso remoto"
				}
			}
			title := strings.ReplaceAll(r.Title, "|", "\\|")
			if r.Check.Op == "manual" {
				title += " *(revisión manual)*"
			}
			fmt.Fprintf(w, "| `%s` | %s | %s | %s | %s | %s | %s |\n", r.ID, title,
				strings.ToLower(report.SeverityLabel(r.Severity)), strings.Join(r.Profiles, ", "),
				strings.Join(r.References.MitreTechniques, ", "), report.RiskLabel(r.Remediation.BreakingRisk), auto)
		}
	}
}

func printRule(r *rule.Rule) {
	s := stdoutStyle()
	sec := func(t string) { say("\n  %s\n", s.Bold(strings.ToUpper(t))) }
	para := func(t string) {
		for l := range strings.Lines(strings.TrimSpace(t)) {
			say("  %s\n", strings.TrimRight(l, "\n"))
		}
	}
	say("\n  %s  %s\n", s.Cyan(s.Bold(r.ID)), s.Bold(r.Title))
	say("  %s · %s · %s\n", report.SeverityLabel(r.Severity), r.Category, s.Dim(strings.Join(r.Platforms, ", ")))
	if r.Check.Op == "manual" {
		say("  %s\n", s.Cyan("Revisión manual: Adarve reúne los datos y el veredicto es tuyo. No cuenta en la puntuación."))
	}
	sec("Qué comprueba")
	para(r.Description)
	if r.Rationale != "" {
		sec("Por qué importa")
		para(r.Rationale)
	}
	sec("Cómo se arregla")
	para(r.Remediation.Summary)
	if r.Remediation.GPO != "" {
		say("  %s "+report.Hang+"%s\n", s.Dim("GPO:"), r.Remediation.GPO)
	}
	if r.Remediation.Commands != "" {
		say("\n")
		for l := range strings.Lines(strings.TrimRight(r.Remediation.Commands, "\n")) {
			say("    %s\n", s.Green(report.Together(strings.TrimRight(l, "\n"))))
		}
	}
	if len(r.Remediation.Actions) > 0 {
		cmdline := "adarve harden --rule " + r.ID + " --apply"
		if w := rule.RiskWave(r.Remediation.BreakingRisk); w > 1 {
			cmdline += fmt.Sprintf(" --wave %d", w)
		}
		if r.Remediation.Safety == "remote-access" {
			cmdline += " --include-remote"
		}
		say("\n  %s %s\n", s.Green("Lo repara Adarve:"), s.Bold(report.Together(cmdline)))
	}
	risk := report.RiskLabel(r.Remediation.BreakingRisk)
	if r.Remediation.RebootRequired {
		risk += " · hay que reiniciar"
	}
	say("\n  %s %s\n", s.Dim("Riesgo de romper algo:"), risk)
	if r.Impact != "" {
		sec("Antes de tocarlo")
		para(r.Impact)
	}
	refs := r.References
	var parts []string
	add := func(label string, xs []string) {
		if len(xs) > 0 {
			parts = append(parts, label+" "+strings.Join(xs, ", "))
		}
	}
	add("ATT&CK", refs.MitreTechniques)
	add("Mitigaciones", refs.MitreMitigations)
	add("NIST 800-53", refs.NIST)
	add("CIS", refs.CIS)
	add("STIG", refs.STIG)
	add("ENS", refs.ENS)
	if len(parts) > 0 {
		sec("Referencias")
		for _, p := range parts {
			say("  %s\n", p)
		}
	}
	say("\n  %s %s · perfiles: %s\n\n", s.Dim("Fuente:"), r.Source, strings.Join(r.Profiles, ", "))
}

// ---- profiles ----------------------------------------------------------------

func newProfilesCmd() *cobra.Command {
	var all bool
	cmd := &cobra.Command{
		Use:   "profiles",
		Short: "Ver los perfiles disponibles",
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg := loadConfig()
			cat, err := loadCatalog(cfg)
			if err != nil {
				return err
			}
			info := platform.Detect()
			tags := info.Tags
			if all {
				tags = nil
			}
			def := cat.DefaultProfile(info.Tags)
			s := stdoutStyle()
			var tb report.Table
			tb.Row(report.Styled("PERFIL", s.Bold), report.Styled("NOMBRE", s.Bold), report.Styled("INCLUYE", s.Bold), report.Styled("CONTROLES", s.Bold))
			for _, p := range cat.ProfilesFor(tags) {
				id := report.Styled(p.ID, nil)
				if def != nil && p.ID == def.ID {
					id = report.Styled(p.ID+" (por defecto)", s.Green)
				}
				n := len(cat.Select(representativeTags(p.Platforms), p.ID))
				if !all {
					n = len(cat.Select(info.Tags, p.ID))
				}
				tb.Row(id, p.Name, strings.Join(p.Extends, ", "), strconv.Itoa(n))
			}
			tb.Write(stdout())
			return nil
		},
	}
	cmd.Flags().BoolVar(&all, "all", false, "también los de otros sistemas")
	return cmd
}

// ---- update ------------------------------------------------------------------

// planUpdate decide si instalar target sobre current y lo explica.
// explicit indica que la versión se pidió con --version (puede ser una
// vuelta atrás); force reinstala aunque no haga falta.
func planUpdate(current, target string, explicit, force bool) (install bool, msg string) {
	if !selfupdate.IsRelease(current) {
		if force {
			return true, fmt.Sprintf("Compilación de desarrollo (%s): se instala %s.", current, target)
		}
		return false, fmt.Sprintf("Esta es una compilación de desarrollo (%s): no se compara con las versiones publicadas (%s). Para sustituirla: adarve update --force", current, target)
	}
	cmp, _ := selfupdate.Compare(target, current)
	switch {
	case cmp > 0:
		return true, fmt.Sprintf("Hay una versión nueva: %s.", target)
	case cmp == 0 && force:
		return true, fmt.Sprintf("Se reinstala %s.", target)
	case cmp == 0 && explicit:
		return false, "Ya tienes esa versión."
	case cmp == 0:
		return false, "Adarve está actualizado."
	case explicit:
		return true, fmt.Sprintf("%s es anterior a la instalada: se vuelve atrás.", target)
	case force:
		return true, fmt.Sprintf("Se instala %s, anterior a la instalada.", target)
	}
	return false, fmt.Sprintf("Adarve está actualizado (la versión instalada es posterior a la última publicada, %s).", target)
}

func newUpdateCmd() *cobra.Command {
	var check, force, pause, insecure bool
	var wanted, repo, releasesURL string
	cmd := &cobra.Command{
		Use:   "update",
		Short: "Actualizar Adarve y sus reglas",
		Long: `Descarga la última versión de Adarve, comprueba su firma y su suma SHA-256 y
sustituye el programa. Las reglas oficiales van dentro, así que también se
actualizan.

La busca en las releases de GitHub. Para usar un espejo interno, siempre por
HTTPS: --releases-url, o update.releases_url en config.yaml.`,
		Example: `  adarve update
  adarve update --check             # solo mirar si la hay
  adarve update --version v1.0.0    # una concreta, también anterior`,
		RunE: func(cmd *cobra.Command, _ []string) (err error) {
			if pause {
				// Ventana de administrador abierta por la elevación: que no
				// se cierre antes de poder leer el resultado.
				defer func() {
					if err != nil {
						sayErr("error: %v\n", err)
						code := 1
						var ee *ExitError
						if errors.As(err, &ee) {
							code = ee.Code
						}
						err = &ExitError{Code: code}
					}
					say("\n  Pulsa Intro para cerrar esta ventana…")
					_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
				}()
			}
			cfg := loadConfig()
			src := selfupdate.Source{
				Repo:     firstNonEmpty(repo, config.Env("REPO"), cfg.Update.Repo, version.Repo),
				BaseURL:  firstNonEmpty(releasesURL, config.Env("RELEASES_URL"), cfg.Update.ReleasesURL),
				Unsigned: insecure,
			}
			if err := src.Validate(); err != nil {
				return err
			}
			s := stdoutStyle()
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			defer cancel()
			current := version.Version
			var target string
			if wanted != "" {
				// Versión concreta: no depende de "latest" (que GitHub cachea
				// unos minutos tras publicar) y permite volver atrás.
				if !selfupdate.ValidTag(wanted) {
					return fmt.Errorf("--version %q no es una versión válida (ejemplo: v1.0.0)", wanted)
				}
				target = "v" + strings.TrimPrefix(wanted, "v")
				say("  Versión instalada: %s · versión pedida: %s\n", current, target)
			} else {
				say("  Comprobando %s …\n", src.Base())
				target, err = src.Latest(ctx)
				if err != nil {
					return fmt.Errorf("no se pudo consultar la última versión: %w", err)
				}
				say("  Versión instalada: %s · última publicada: %s\n", current, target)
			}
			install, msg := planUpdate(current, target, wanted != "", force)
			if !install {
				say("  %s %s\n", s.Green(report.Sym("✓")), msg)
				return nil
			}
			if wanted != "" {
				// Antes de pedir la elevación: que la versión exista.
				if err := src.Published(ctx, target); selfupdate.IsNotFound(err) {
					return fmt.Errorf("la versión %s no está publicada en %s. Si acabas de crear la etiqueta, "+
						"la release tarda unos minutos en aparecer: vuelve a intentarlo luego", target, src.Base())
				} else if err != nil {
					return fmt.Errorf("no se pudo comprobar la versión %s: %w", target, err)
				}
			}
			if check {
				line := "adarve update"
				if wanted != "" {
					line += " --version " + target
				}
				// Sin el origen pedido, la instalaría de otro sitio.
				if repo != "" {
					line += " --repo " + quoteArg(repo)
				}
				if releasesURL != "" {
					line += " --releases-url " + quoteArg(releasesURL)
				}
				if insecure {
					line += " --insecure"
				}
				if force {
					line += " --force"
				}
				say("  %s %s Para instalarla: %s\n", s.Yellow(report.Sym("↑")), msg, s.Bold(report.Together(line)))
				return nil
			}
			say("  %s\n", msg)
			// En Windows, Adarve vive en Program Files: sin elevar no se puede
			// sustituir. En vez de fallar al final, se repite la actualización
			// en una ventana de administrador (como hace el instalador) y se
			// espera a que termine. El proceso elevado no hereda las variables
			// de esta consola: el origen se le pasa explícitamente.
			if dir, werr := selfupdate.InstallDirWritable(); werr != nil && !probes.Privileged() {
				if !canElevate() {
					return fmt.Errorf("no se puede escribir en %s: repite con sudo (sudo adarve update)", dir)
				}
				args := []string{"update", "--pause", "--version", target, "--repo", src.Repo}
				if src.BaseURL != "" {
					args = append(args, "--releases-url", src.BaseURL)
				}
				if force || !selfupdate.IsRelease(current) {
					args = append(args, "--force")
				}
				if insecure {
					args = append(args, "--insecure")
				}
				if gf.noColor {
					args = append(args, "--no-color")
				}
				say("  %s %s solo lo puede modificar un administrador.\n", s.Yellow("!"), dir)
				say("    Se abre una ventana de administrador para terminar la actualización (acepta el aviso de Windows).\n")
				code, err := relaunchElevated(args)
				if err != nil {
					return err
				}
				if code != 0 {
					return &ExitError{Code: code, Msg: fmt.Sprintf("la actualización en la ventana de administrador terminó con el código %d", code)}
				}
				say("  %s Actualizado a %s\n", s.Green(report.Sym("✓")), target)
				return nil
			}
			say("  Descargando %s …\n", selfupdate.AssetName(runtimeGOOS(), runtimeGOARCH()))
			bin, tmp, signed, err := src.Download(ctx, target)
			if err != nil {
				return err
			}
			defer os.RemoveAll(tmp)
			if signed {
				say("  %s Firma y suma SHA-256 comprobadas\n", s.Green(report.Sym("✓")))
			} else {
				say("  %s Versión sin firma (--insecure): solo se ha comprobado la suma SHA-256\n", s.Yellow("!"))
			}
			if err := selfupdate.Apply(bin, target); err != nil {
				return err
			}
			say("  %s Actualizado a %s\n", s.Green(report.Sym("✓")), target)
			return nil
		},
	}
	cmd.Flags().BoolVar(&check, "check", false, "solo mirar si hay una versión nueva")
	cmd.Flags().StringVar(&wanted, "version", "", "instalar esta `versión`, aunque sea anterior")
	cmd.Flags().BoolVar(&force, "force", false, "instalarla aunque ya la tengas, o en lugar de una compilación de desarrollo")
	cmd.Flags().StringVar(&releasesURL, "releases-url", "", "`dirección` de un espejo interno de las releases (https://…)")
	cmd.Flags().StringVar(&repo, "repo", "", "otro `repositorio` de GitHub (dueño/nombre)")
	cmd.Flags().BoolVar(&insecure, "insecure", false, "admitir una versión sin firma, las anteriores a la v1.0.0; una firma que no cuadra se rechaza siempre")
	cmd.Flags().BoolVar(&pause, "pause", false, "esperar a Intro al terminar (ventana abierta por la elevación)")
	_ = cmd.Flags().MarkHidden("pause")
	return cmd
}

// ---- init ----------------------------------------------------------------------

func newInitCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "init",
		Short: "Crear las carpetas y config.yaml (lo hace el instalador)",
		Long: `Crea las carpetas de Adarve y config.yaml, con permisos para que solo las
cambie un administrador. Lo que ya existe se respeta; si alguien más podía
modificarlo, se aparta con otro nombre para que lo revises.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := canInit(probes.Privileged()); err != nil {
				return err
			}
			selfupdate.CleanupOld()
			// Si las carpetas ya existían con permisos inseguros, aparta los
			// ficheros que otro usuario pudo dejar antes de restringirlas (si
			// no, se volverían de confianza).
			if err := secureDataDirs(); err != nil {
				return err
			}
			res, err := config.Init()
			if err != nil {
				return fmt.Errorf("init: %w", err)
			}
			s := stdoutStyle()
			sort.Strings(res.Created)
			for _, c := range res.Created {
				say("  %s creado %s\n", s.Green("+"), c)
			}
			if res.Relocated {
				say("  %s actualizadas las rutas de Bastion en %s\n", s.Green("+"), res.Config)
			}
			say("  %s Adarve preparado · configuración: %s\n", s.Green(report.Sym("✓")), res.Config)
			return nil
		},
	}
}

// canInit exige privilegios para crear las carpetas del sistema. En Windows
// cualquier usuario puede crear una en %ProgramData%: quedaría a su nombre y
// Adarve no podría fiarse de ella.
func canInit(privileged bool) error {
	if privileged || config.Env("HOME") != "" {
		return nil
	}
	return fmt.Errorf("crear las carpetas del sistema requiere privilegios. %s", report.AdminHint(platform.Detect().Family))
}

// ---- version --------------------------------------------------------------------

func newVersionCmd() *cobra.Command {
	var short bool
	cmd := &cobra.Command{
		Use:   "version",
		Short: "Ver la versión",
		Run: func(cmd *cobra.Command, _ []string) {
			if short {
				fmt.Println(version.Version)
				return
			}
			fmt.Println(version.String())
		},
	}
	cmd.Flags().BoolVar(&short, "short", false, "solo el número")
	return cmd
}

// representativeTags expande las plataformas de un perfil a las etiquetas
// que tendría un equipo típico de esa plataforma (para contar reglas).
func representativeTags(platforms []string) []string {
	expand := map[string][]string{
		"windows-dc":     {"windows-dc", "windows-server", "windows"},
		"windows-server": {"windows-member", "windows-server", "windows"},
		"windows-member": {"windows-member", "windows-server", "windows"},
		"windows-client": {"windows-client", "windows"},
		"linux":          {"linux-ubuntu", "linux-debian", "linux"},
	}
	var out []string
	for _, p := range platforms {
		if e, ok := expand[p]; ok {
			out = append(out, e...)
		} else {
			out = append(out, p)
		}
	}
	return out
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
