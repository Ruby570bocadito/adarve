package cli

import (
	"fmt"
	"io"
	"os"

	"github.com/Ruby570bocadito/adarve/internal/report"
)

// Lo que las órdenes dicen en la terminal sale por say y sayErr: sin las
// secuencias de escape que pueda traer un dato del equipo y, si una línea no
// cabe, partida entre palabras (report.Hang marca dónde sigue). Cada llamada
// lleva líneas enteras.

// stdout y stderr son la terminal. Variables para los tests.
var (
	stdout = func() io.Writer { return report.SafeWriter(os.Stdout) }
	stderr = func() io.Writer { return report.SafeWriter(os.Stderr) }
)

func say(format string, a ...any)    { fmt.Fprintf(stdout(), format, a...) }
func sayErr(format string, a ...any) { fmt.Fprintf(stderr(), format, a...) }

// fact escribe un dato con su etiqueta, que ocupa width columnas.
func fact(s report.Style, indent string, width int, label, value string) {
	say("%s%s "+report.Hang+"%s\n", indent, s.Dim(fmt.Sprintf("%-*s", width, label)), value)
}
