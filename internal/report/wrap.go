package report

import (
	"strings"
	"unicode/utf8"
)

// Hang marca, dentro de una línea, la columna en la que sigue el texto si no
// cabe en la terminal. No se imprime: SafeWriter la quita siempre.
//
//	✗ ALTO  LNX-NET-003  Las redirecciones ICMP
//	                     no se aceptan
const Hang = "\v"

// Together une las palabras de s para que no se separen al partir la línea: una
// orden larga se puede copiar entera.
func Together(s string) string { return strings.ReplaceAll(s, " ", noBreak) }

const noBreak = "\u00a0"

// minWidth es lo más estrecho a lo que se ajusta: por debajo, las sangrías no
// dejan sitio al texto.
const minWidth = 40

// layout limpia el texto y parte por los espacios las líneas de más de width
// columnas (0: no se parte nada, como al redirigir a un fichero).
func layout(text string, width int) string {
	if width > 0 && width < minWidth {
		width = minWidth
	}
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		head, tail, marked := strings.Cut(l, Hang)
		head, tail = sanitize(head, true), sanitize(tail, true)
		line := head + tail
		if width > 0 && visible(line) > width {
			indent := visible(head)
			if !marked {
				indent = textColumn(line)
			}
			line = wrapLine(line, width, indent)
		}
		lines[i] = line
	}
	return strings.ReplaceAll(strings.Join(lines, "\n"), noBreak, " ")
}

// textColumn es donde empieza el texto de una línea sin marca: tras la
// sangría y, si lo hay, el símbolo («  → Informe guardado…»).
func textColumn(line string) int {
	plain := []rune(sgr.ReplaceAllString(line, ""))
	n := 0
	for n < len(plain) && plain[n] == ' ' {
		n++
	}
	if n+1 < len(plain) && plain[n+1] == ' ' {
		n += 2
	}
	return n
}

func wrapLine(line string, width, indent int) string {
	if strings.Trim(sgr.ReplaceAllString(line, ""), " ─") == "" {
		return cut(line, width) // una raya se acorta, no se parte
	}
	if indent > width/2 {
		indent = 4
	}
	var b strings.Builder
	col, spaces := 0, 0
	for i, word := range strings.Split(line, " ") {
		if i > 0 {
			spaces++
		}
		if word == "" {
			continue
		}
		n := visible(word)
		if col+spaces+n > width && col > indent {
			b.WriteString("\n" + strings.Repeat(" ", indent))
			col, spaces = indent, 0
		}
		b.WriteString(strings.Repeat(" ", spaces) + word)
		col += spaces + n
		spaces = 0
	}
	if col+spaces < width { // el espacio tras una pregunta: «[s/N] »
		b.WriteString(strings.Repeat(" ", spaces))
	}
	return b.String()
}

// wrapCell parte el texto de una celda. Aquí una palabra más larga que la
// columna sí se corta: si no, descuadraría la tabla.
func wrapCell(text string, width int) []string {
	var out []string
	line := ""
	for _, word := range strings.Fields(text) {
		if line != "" && utf8.RuneCountInString(line)+1+utf8.RuneCountInString(word) <= width {
			line += " " + word
			continue
		}
		if line != "" {
			out = append(out, line)
		}
		r := []rune(word)
		for ; len(r) > width; r = r[width:] {
			out = append(out, string(r[:width]))
		}
		line = string(r)
	}
	if line != "" || len(out) == 0 {
		out = append(out, line)
	}
	return out
}

// visible es lo que ocupa s en pantalla: las runas sin contar los colores.
func visible(s string) int { return utf8.RuneCountInString(sgr.ReplaceAllString(s, "")) }

// cut deja las n primeras columnas de s, con sus colores.
func cut(s string, n int) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if m := ownSGR.FindString(s[i:]); m != "" {
			b.WriteString(m)
			i += len(m)
			continue
		}
		_, size := utf8.DecodeRuneInString(s[i:])
		if n > 0 {
			b.WriteString(s[i : i+size])
			n--
		}
		i += size
	}
	return b.String()
}
