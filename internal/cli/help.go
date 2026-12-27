package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/Ruby570bocadito/adarve/internal/report"
)

// La ayuda y los errores de cobra están en inglés y no se ajustan al ancho de
// la terminal. Aquí se dicen de nuestra manera.

// localize pone la ayuda propia en todas las órdenes.
func localize(root *cobra.Command) {
	root.PersistentFlags().BoolP("help", "h", false, "esta ayuda")
	root.Flags().BoolP("version", "v", false, "la versión")
	root.SetHelpFunc(func(cmd *cobra.Command, _ []string) {
		out := cmd.OutOrStdout()
		w := report.SafeWidth(out, 80)
		if f, ok := out.(*os.File); ok && isTerminal(f) {
			w = report.SafeWriter(f)
		}
		printHelp(w, cmd)
	})
	root.SetHelpCommand(&cobra.Command{
		Use:   "help [orden]",
		Short: "Explicar una orden",
		Args:  cobra.ArbitraryArgs,
		RunE: func(_ *cobra.Command, args []string) error {
			cmd, rest, err := root.Find(args)
			if err != nil {
				return err
			}
			if len(rest) > 0 && cmd.HasSubCommands() {
				return unknownCommand(cmd, rest[0])
			}
			return cmd.Help()
		},
	})
	var walk func(*cobra.Command)
	walk = func(cmd *cobra.Command) {
		cmd.Flags().SortFlags = false // en el orden en que se definen
		for _, c := range cmd.Commands() {
			walk(c)
		}
	}
	walk(root)
}

func printHelp(w io.Writer, cmd *cobra.Command) {
	block := func(title string) { fmt.Fprintf(w, "\n%s:\n", title) }
	text := cmd.Long
	if text == "" {
		text = cmd.Short + "."
	}
	fmt.Fprintf(w, "%s\n", text)
	block("Uso")
	fmt.Fprintf(w, "  %s\n", useLine(cmd))
	if cmd.Example != "" {
		block("Ejemplos")
		for l := range strings.Lines(cmd.Example + "\n") {
			fmt.Fprint(w, report.Together(l)) // para poder copiarla entera
		}
	}
	var rows [][2]string
	for _, c := range cmd.Commands() {
		if c.IsAvailableCommand() && c.Name() != "help" {
			rows = append(rows, [2]string{c.Name(), c.Short})
		}
	}
	if len(rows) > 0 {
		block("Órdenes")
		columns(w, rows)
	}
	if rows := flagRows(cmd.LocalFlags()); len(rows) > 0 {
		block("Opciones")
		columns(w, rows)
	}
	var general []string
	cmd.InheritedFlags().VisitAll(func(f *pflag.Flag) {
		if f.Name != "help" {
			general = append(general, "--"+f.Name)
		}
	})
	fmt.Fprintln(w)
	if len(rows) > 0 {
		fmt.Fprintf(w, "%s <orden> --help explica cada una.\n", cmd.CommandPath())
	}
	if len(general) > 0 {
		fmt.Fprintf(w, "Con cualquier orden: %s (adarve --help).\n", strings.Join(general, ", "))
	}
}

// columns escribe nombre y explicación en dos columnas.
func columns(w io.Writer, rows [][2]string) {
	width := 0
	for _, r := range rows {
		width = max(width, len([]rune(r[0])))
	}
	for _, r := range rows {
		fmt.Fprintf(w, "  %-*s  "+report.Hang+"%s\n", width, r[0], r[1])
	}
}

// flagRows son las opciones con su explicación. La palabra entre acentos
// graves del texto de una opción es el nombre de su valor.
func flagRows(fs *pflag.FlagSet) [][2]string {
	var rows [][2]string
	fs.VisitAll(func(f *pflag.Flag) {
		if f.Hidden {
			return
		}
		value, usage := pflag.UnquoteUsage(f)
		name := "    --" + f.Name
		if f.Shorthand != "" {
			name = "-" + f.Shorthand + ", --" + f.Name
		}
		if value != "" {
			name += " <" + value + ">"
		}
		switch f.DefValue {
		case "", "0", "false", "[]":
		default:
			usage += " (por defecto, " + strings.Replace(f.DefValue, "m0s", "m", 1) + ")"
		}
		rows = append(rows, [2]string{name, usage})
	})
	return rows
}

// useLine es cómo se escribe la orden.
func useLine(cmd *cobra.Command) string {
	if cmd.HasSubCommands() && strings.Contains(cmd.Use, "orden") {
		return cmd.CommandPath() + strings.TrimPrefix(cmd.Use, cmd.Name())
	}
	return strings.Replace(cmd.UseLine(), "[flags]", "[opciones]", 1)
}

// flagError dice qué opción está mal.
func flagError(cmd *cobra.Command, err error) error {
	var (
		missing *pflag.NotExistError
		empty   *pflag.ValueRequiredError
		invalid *pflag.InvalidValueError
	)
	switch {
	case errors.As(err, &missing):
		name := "--" + missing.GetSpecifiedName()
		if missing.GetSpecifiedShortnames() != "" {
			name = "-" + missing.GetSpecifiedName()
		}
		return fmt.Errorf("%s no tiene la opción %s (%s --help las enumera)", cmd.CommandPath(), name, cmd.CommandPath())
	case errors.As(err, &empty):
		return fmt.Errorf("a --%s le falta el valor", empty.GetFlag().Name)
	case errors.As(err, &invalid):
		want := map[string]string{"int": "un número", "duration": "un plazo, como 90s o 5m", "bool": "true o false"}[invalid.GetFlag().Value.Type()]
		if want == "" {
			break
		}
		return fmt.Errorf("--%s no admite %q: tiene que ser %s", invalid.GetFlag().Name, invalid.GetValue(), want)
	}
	return err
}
