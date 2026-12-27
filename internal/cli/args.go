package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

// strictArgs hace que cmd y sus subórdenes rechacen lo que no entienden. Cobra
// lo admite sin decir nada: "adarve scan LNX-SSH-001" evaluaba el perfil entero
// y "adarve schedule enabel" terminaba bien sin programar nada.
func strictArgs(cmd *cobra.Command) {
	for _, c := range cmd.Commands() {
		strictArgs(c)
	}
	if cmd.Args == nil {
		cmd.Args = argCount(0, 0)
	}
	if !cmd.Runnable() { // un grupo: si no se puede ejecutar, cobra no mira sus argumentos
		cmd.RunE = func(cmd *cobra.Command, _ []string) error { return cmd.Help() }
	}
	if !cmd.HasParent() {
		cmd.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error {
			// "adarve scam --save": lo que no existe es scam, no --save.
			if cmd.HasSubCommands() && cmd.Flags().NArg() > 0 {
				return unknownCommand(cmd, cmd.Flags().Arg(0))
			}
			return flagError(cmd, err)
		})
	}
}

// argCount exige entre least y most argumentos.
func argCount(least, most int) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		switch {
		case len(args) < least:
			return fmt.Errorf("falta un argumento. Uso: %s", useLine(cmd))
		case len(args) <= most:
			return nil
		case cmd.HasSubCommands():
			return unknownCommand(cmd, args[0])
		}
		return fmt.Errorf("sobra %q. Uso: %s", args[most], useLine(cmd))
	}
}

func unknownCommand(cmd *cobra.Command, name string) error {
	cmd.SuggestionsMinimumDistance = 2
	hint := cmd.CommandPath() + " --help las enumera"
	if near := cmd.SuggestionsFor(name); len(near) > 0 {
		hint = "¿" + strings.Join(near, " o ") + "?"
	}
	return fmt.Errorf("no existe la orden %q (%s)", cmd.CommandPath()+" "+name, hint)
}
