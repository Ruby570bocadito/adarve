package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/user"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/Ruby570bocadito/adarve/internal/config"
	"github.com/Ruby570bocadito/adarve/internal/engine"
	"github.com/Ruby570bocadito/adarve/internal/exceptions"
	"github.com/Ruby570bocadito/adarve/internal/platform"
	"github.com/Ruby570bocadito/adarve/internal/probes"
	"github.com/Ruby570bocadito/adarve/internal/report"
	"github.com/Ruby570bocadito/adarve/pkg/rule"
)

func exceptionsPath() string { return exceptions.Path(config.ConfigDir()) }

// loadExceptions lee exceptions.yaml. Como config.yaml, sin privilegios no
// se puede leer en Windows: entonces no se aplica ninguna sin avisar.
func loadExceptions() *exceptions.File {
	if !configTrusted() {
		return &exceptions.File{Schema: exceptions.Schema} // ver loadConfig
	}
	f, err := exceptions.Load(exceptionsPath())
	if err != nil && !(errors.Is(err, fs.ErrPermission) && !probes.Privileged()) {
		warn(err.Error())
	}
	return f
}

// evaluate ejecuta las reglas y aplica las excepciones (las caducadas
// quedan anotadas en Result.Exception y el control sigue fallando).
func evaluate(ctx context.Context, eng *engine.Engine, rules []*rule.Rule, info platform.Info, progress func(int, int)) []engine.Result {
	results := eng.Run(ctx, rules, progress)
	engine.ApplyExceptions(results, loadExceptions(), info.Hostname, time.Now())
	return results
}

func newExceptionsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "exceptions [orden]",
		Aliases: []string{"exception", "excepciones"},
		Short:   "Aceptar riesgos por escrito, con motivo y fecha",
		Long: `Cuando un control falla y hay un buen motivo para no arreglarlo, se acepta con
un motivo, un responsable y una fecha de caducidad, un año como mucho. Sin más,
enumera las que hay.

Mientras vale, el control no cuenta en la puntuación y "adarve harden" no lo
toca. Al caducar vuelve a fallar y Adarve lo avisa.

Se guardan en exceptions.yaml, junto a config.yaml.`,
		RunE: func(cmd *cobra.Command, _ []string) error { return listExceptions(false) },
	}

	var asJSON bool
	list := &cobra.Command{
		Use:   "list",
		Short: "Ver las que hay y hasta cuándo valen",
		RunE:  func(cmd *cobra.Command, _ []string) error { return listExceptions(asJSON) },
	}
	list.Flags().BoolVar(&asJSON, "json", false, "en JSON")

	var reason, expires, owner string
	var hosts []string
	add := &cobra.Command{
		Use:   "add <ID>",
		Short: "Aceptar un control que falla, o renovar la excepción",
		Example: `  adarve exceptions add LNX-FW-001 --expires 90d --reason "Filtra el perímetro"
  adarve exceptions add WIN-RDP-001 --expires 2027-01-31 --host SRV-ERP01 \
      --reason "Cliente RDP heredado del proveedor"`,
		Args: argCount(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if reason == "" || expires == "" {
				return errors.New("faltan --reason, el motivo, y --expires, hasta cuándo vale")
			}
			return addException(strings.ToUpper(args[0]), reason, expires, owner, hosts)
		},
	}
	add.Flags().StringVarP(&reason, "reason", "r", "", "el `motivo`, de al menos 10 caracteres (obligatorio)")
	add.Flags().StringVarP(&expires, "expires", "e", "", "`hasta` cuándo: una fecha, 2027-01-31, o un plazo, 90d, 12w, 6m, 1y (obligatorio)")
	add.Flags().StringVar(&owner, "owner", "", "`quién` responde de ella (por defecto, tú)")
	add.Flags().StringSliceVar(&hosts, "host", nil, "solo en estos `equipos`, separados por comas")

	var rmHosts []string
	remove := &cobra.Command{
		Use:     "remove <ID>",
		Aliases: []string{"rm", "delete"},
		Short:   "Quitar las excepciones de un control",
		Args:    argCount(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return removeException(strings.ToUpper(args[0]), rmHosts)
		},
	}
	remove.Flags().StringSliceVar(&rmHosts, "host", nil, "solo la que se creó para estos `equipos`, separados por comas")

	cmd.AddCommand(list, add, remove)
	return cmd
}

func requireConfigWrite() error {
	if probes.Privileged() || config.Env("HOME") != "" {
		return ensureDataDirs()
	}
	return fmt.Errorf("modificar excepciones requiere privilegios. %s", report.AdminHint(platform.Detect().Family))
}

// newException valida una excepción sin guardarla.
func newException(cfg config.Config, id, reason, expires, owner string, hosts []string) (exceptions.Entry, *rule.Rule, error) {
	cat, err := loadCatalog(cfg)
	if err != nil {
		return exceptions.Entry{}, nil, err
	}
	r := cat.Rule(id)
	if r == nil {
		return exceptions.Entry{}, nil, fmt.Errorf("no existe la regla %s", id)
	}
	now := time.Now()
	exp, err := exceptions.ParseExpiry(expires, now)
	if err != nil {
		return exceptions.Entry{}, nil, err
	}
	if owner == "" {
		if u, err := user.Current(); err == nil {
			owner = u.Username
		}
	}
	e := exceptions.Entry{
		Rule: r.ID, Reason: strings.TrimSpace(reason), Owner: owner, Hosts: hosts,
		Created: now.Format(exceptions.DateLayout), Expires: exp.Format(exceptions.DateLayout),
	}
	if err := e.ValidateNew(now); err != nil {
		return exceptions.Entry{}, nil, err
	}
	return e, r, nil
}

// editExceptions cambia exceptions.yaml. Si fn da un error, no se guarda nada.
func editExceptions(fn func(*exceptions.File) error) error {
	if err := requireConfigWrite(); err != nil {
		return err
	}
	path := exceptionsPath()
	f, err := exceptions.Load(path)
	if err != nil {
		return err
	}
	if err := fn(f); err != nil {
		return err
	}
	if err := f.Save(path); err != nil {
		return fmt.Errorf("no se pudo guardar %s: %w", path, err)
	}
	return nil
}

// saveException añade la excepción, o renueva la que ya había.
func saveException(e exceptions.Entry) (renewed bool, err error) {
	err = editExceptions(func(f *exceptions.File) error {
		renewed = f.Upsert(e)
		return nil
	})
	return renewed, err
}

// chooseExceptions son las de un control, o solo la que se creó para esos
// equipos.
func chooseExceptions(f *exceptions.File, id string, hosts []string) ([]exceptions.Entry, error) {
	all := f.ForRule(id)
	if len(all) == 0 {
		return nil, fmt.Errorf("no hay ninguna excepción para %s", id)
	}
	if len(hosts) == 0 {
		return all, nil
	}
	if out := f.Exact(id, hosts); len(out) > 0 {
		return out, nil
	}
	var scopes []string
	for _, e := range all {
		scopes = append(scopes, "la de "+scopeText(e.Hosts))
	}
	return nil, fmt.Errorf("ninguna excepción de %s es solo para %s. Hay %s. Dale a --host sus mismos equipos o quítalas todas sin --host", id, scopeText(hosts), strings.Join(scopes, " y "))
}

// scopeText son los equipos para los que vale una excepción.
func scopeText(hosts []string) string {
	if len(hosts) == 0 {
		return "todos los equipos"
	}
	return strings.Join(hosts, ", ")
}

// afterRemoval dice qué pasa con el control en este equipo después de quitar
// unas excepciones: puede que lo cubra otra, o que no fueran de este equipo.
func afterRemoval(f *exceptions.File, gone []exceptions.Entry, host string, now time.Time) string {
	if e, expired := f.Find(gone[0].Rule, host, now); e != nil && !expired {
		return ". Aquí sigue aceptado por otra excepción, hasta el " + e.Expires + "."
	}
	for _, e := range gone {
		if e.AppliesTo(host) && !e.Expired(now) {
			return ": el control vuelve a contar en la puntuación."
		}
	}
	return "."
}

func addException(id, reason, expires, owner string, hosts []string) error {
	if err := requireConfigWrite(); err != nil {
		return err
	}
	e, r, err := newException(loadConfig(), id, reason, expires, owner, hosts)
	if err != nil {
		return err
	}
	renewed, err := saveException(e)
	if err != nil {
		return err
	}
	s := stdoutStyle()
	verb := "añadida"
	if renewed {
		verb = "renovada"
	}
	say("\n  %s Excepción %s: %s %s\n", s.Green(report.Sym("✓")), verb, s.Cyan(r.ID), r.Title)
	fact(s, "    ", 11, "Motivo", report.Clean(e.Reason))
	fact(s, "    ", 11, "Responsable", report.Clean(e.Owner))
	fact(s, "    ", 11, "Caduca", fmt.Sprintf("%s (%s)", e.Expires, count(e.DaysLeft(time.Now()), "día", "días")))
	if len(hosts) > 0 {
		fact(s, "    ", 11, "Equipos", report.Clean(strings.Join(hosts, ", ")))
	}
	say("    %s\n\n", s.Dim(exceptionsPath()))
	return nil
}

func removeException(id string, hosts []string) error {
	var gone []exceptions.Entry
	var after string
	err := editExceptions(func(f *exceptions.File) (err error) {
		if gone, err = chooseExceptions(f, id, hosts); err != nil {
			return err
		}
		if err = f.Remove(gone); err == nil {
			after = afterRemoval(f, gone, platform.Detect().Hostname, time.Now())
		}
		return err
	})
	if err != nil {
		return err
	}
	s := stdoutStyle()
	say("\n  %s %s de %s%s\n\n", s.Green(report.Sym("✓")), count(len(gone), "excepción quitada", "excepciones quitadas"), s.Cyan(id), after)
	return nil
}

func listExceptions(asJSON bool) error {
	f, err := exceptions.Load(exceptionsPath())
	if err != nil {
		if errors.Is(err, fs.ErrPermission) && !probes.Privileged() {
			return fmt.Errorf("sin privilegios no se pueden leer las excepciones: %s", report.AdminHint(platform.Detect().Family))
		}
		warn(err.Error())
	}
	now := time.Now()
	if asJSON {
		type item struct {
			exceptions.Entry
			Expired  bool `json:"expired"`
			DaysLeft int  `json:"days_left"`
		}
		out := []item{}
		for _, e := range f.Exceptions {
			out = append(out, item{e, e.Expired(now), e.DaysLeft(now)})
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(out)
	}
	s := stdoutStyle()
	if len(f.Exceptions) == 0 {
		say("\n  No hay excepciones. Para aceptar un control que falla:\n    %s\n\n",
			s.Bold(report.Together(`adarve exceptions add <ID> --reason "motivo" --expires 90d`)))
		return nil
	}
	cat, _ := loadCatalog(loadConfig())
	tb := report.Table{Indent: "  "}
	say("\n")
	tb.Row(report.Styled("CONTROL", s.Bold), report.Styled("CADUCA", s.Bold), report.Styled("RESPONSABLE", s.Bold), report.Styled("EQUIPOS", s.Bold), report.Styled("MOTIVO", s.Bold))
	expired := 0
	for _, e := range f.Exceptions {
		when := report.Styled(fmt.Sprintf("%s (%dd)", e.Expires, e.DaysLeft(now)), nil)
		switch {
		case e.Expired(now):
			when = report.Styled(e.Expires+" caducada", s.Red)
			expired++
		case e.DaysLeft(now) <= 30:
			when = report.Styled(fmt.Sprintf("%s (%dd)", e.Expires, e.DaysLeft(now)), s.Yellow)
		}
		hosts := "todos"
		if len(e.Hosts) > 0 {
			hosts = strings.Join(e.Hosts, ",")
		}
		id := report.Styled(e.Rule, s.Cyan)
		if cat != nil && cat.Rule(e.Rule) == nil {
			id = report.Styled(e.Rule+" (regla desconocida)", s.Yellow)
		}
		tb.Row(id, when, e.Owner, hosts, e.Reason)
	}
	tb.Write(stdout())
	total := count(len(f.Exceptions), "excepción", "excepciones")
	if expired > 0 {
		total += " · " + s.Red(count(expired, "caducada (vuelve a contar como fallida)", "caducadas (vuelven a contar como fallidas)"))
	}
	say("\n  %s\n  %s\n\n", total, s.Dim(exceptionsPath()))
	return nil
}
