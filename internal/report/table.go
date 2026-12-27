package report

import (
	"io"
	"strings"
	"unicode/utf8"
)

// Cell es una celda de tabla con estilo opcional (color, negrita).
type Cell struct {
	Text  string
	Style func(string) string
}

// Styled crea una celda con estilo.
func Styled(text string, style func(string) string) Cell { return Cell{Text: text, Style: style} }

// Table alinea columnas por su anchura visible. text/tabwriter cuenta los
// códigos de color como caracteres y descuadra las tablas en una terminal
// con colores; aquí el estilo se aplica después de rellenar.
type Table struct {
	Indent string
	rows   [][]Cell
}

// Row añade una fila; cada celda es un string o una Cell.
func (t *Table) Row(cells ...any) {
	row := make([]Cell, len(cells))
	for i, c := range cells {
		switch v := c.(type) {
		case Cell:
			v.Text = Clean(v.Text)
			row[i] = v
		case string:
			row[i] = Cell{Text: Clean(v)}
		}
	}
	t.rows = append(t.rows, row)
}

// Len es el número de filas.
func (t *Table) Len() int { return len(t.rows) }

// Write escribe la tabla con dos espacios entre columnas. En una terminal
// estrecha, los textos largos siguen en su columna, en la línea de abajo.
func (t *Table) Write(w io.Writer) {
	var widths []int
	for _, r := range t.rows {
		for i, c := range r {
			if i >= len(widths) {
				widths = append(widths, 0)
			}
			if n := utf8.RuneCountInString(c.Text); n > widths[i] {
				widths[i] = n
			}
		}
	}
	out := SafeWriter(w).(safeWriter)
	if out.width > 0 {
		fit(widths, max(out.width, minWidth)-len(t.Indent))
	}
	var b strings.Builder
	for _, r := range t.rows {
		cells := make([][]string, len(r))
		height := 1
		for i, c := range r {
			cells[i] = []string{c.Text}
			if utf8.RuneCountInString(c.Text) > widths[i] {
				cells[i] = wrapCell(c.Text, widths[i])
			}
			height = max(height, len(cells[i]))
		}
		for l := range height {
			line, fill := t.Indent, 0
			for i, c := range r {
				if l < len(cells[i]) && cells[i][l] != "" {
					text := cells[i][l]
					line += strings.Repeat(" ", fill)
					fill = widths[i] - utf8.RuneCountInString(text) + 2
					if c.Style != nil {
						text = c.Style(text)
					}
					line += text
				} else {
					fill += widths[i] + 2
				}
			}
			b.WriteString(line + "\n")
		}
	}
	_, _ = io.WriteString(out, b.String())
}

// fit estrecha las columnas más anchas hasta que la tabla cabe en room. Ninguna
// baja de 12: más estrecha no se lee.
func fit(widths []int, room int) {
	total := 2 * (len(widths) - 1)
	for _, n := range widths {
		total += n
	}
	for ; total > room; total-- {
		widest := 0
		for i, n := range widths {
			if n > widths[widest] {
				widest = i
			}
		}
		if widths[widest] <= 12 {
			return
		}
		widths[widest]--
	}
}
