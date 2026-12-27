package report

import (
	"io"
	"os"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Los informes de consola muestran texto que procede del sistema auditado:
// nombres de procesos, recursos compartidos, cuentas, líneas de ficheros de
// configuración… Un usuario sin privilegios puede poner secuencias de
// escape en el nombre de un proceso que escucha en la red; impresas tal
// cual en la terminal de root podrían ocultar líneas, reescribir el texto o
// escribir en el portapapeles (OSC 52).

// ownSGR son los únicos códigos de escape que emite Style. sgr los encuentra
// en un texto que ya ha pasado por sanitize.
var (
	ownSGR = regexp.MustCompile(`^\x1b\[(?:0|1|2|31|32|33|34|35|36|1;31)m`)
	sgr    = regexp.MustCompile(`\x1b\[[0-9;]+m`)
)

// reorders dice si r da la vuelta al texto que le sigue o parte la línea sin que
// se note: «factura\u202efdp.exe» se vería como «facturaexe.pdf».
func reorders(r rune) bool {
	return r >= '\u2028' && r <= '\u202e' || r >= '\u2066' && r <= '\u2069'
}

// readable cambia por «?» lo que da la vuelta al texto.
func readable(r rune) rune {
	if reorders(r) {
		return '?'
	}
	return r
}

// sanitize quita los caracteres de control (C0, DEL y C1) salvo el salto de
// línea y el tabulador, y cambia por «?» los bytes que no son texto y lo que le
// da la vuelta. Si keepSGR es true conserva los códigos de color de
// Style; cualquier otra secuencia de escape pierde su ESC y queda como texto
// inofensivo.
func sanitize(s string, keepSGR bool) string {
	if utf8.ValidString(s) && !strings.ContainsFunc(s, func(r rune) bool { return unicode.IsControl(r) || reorders(r) }) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		if s[i] == 0x1b && keepSGR {
			if m := ownSGR.FindString(s[i:]); m != "" {
				b.WriteString(m)
				i += len(m)
				continue
			}
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == '\n' || r == '\t':
			b.WriteRune(r)
		case unicode.IsControl(r):
			// fuera
		case r == utf8.RuneError && size == 1, reorders(r):
			b.WriteByte('?')
		default:
			b.WriteString(s[i : i+size])
		}
		i += size
	}
	return b.String()
}

// Clean quita los caracteres de control de un texto procedente del sistema
// auditado antes de mostrarlo en la terminal (los saltos de línea pasan a
// espacios: cada dato ocupa una línea).
func Clean(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(sanitize(s, false), "\n", " "), "\t", " ")
}

// SafeWriter filtra lo que se escribe en w: conserva los colores de Style y
// quita cualquier otro carácter de control o secuencia de escape. Si w es una
// terminal, parte además las líneas que no caben (ver layout).
func SafeWriter(w io.Writer) io.Writer {
	if _, ok := w.(safeWriter); ok {
		return w
	}
	width := 0
	if f, ok := w.(*os.File); ok {
		width = termWidth(f)
	}
	return safeWriter{w, width}
}

// SafeWidth es SafeWriter para una terminal de width columnas; 0, sin límite.
func SafeWidth(w io.Writer, width int) io.Writer { return safeWriter{w, width} }

type safeWriter struct {
	w     io.Writer
	width int
}

func (s safeWriter) Write(p []byte) (int, error) {
	if _, err := io.WriteString(s.w, layout(string(p), s.width)); err != nil {
		return 0, err
	}
	return len(p), nil
}
