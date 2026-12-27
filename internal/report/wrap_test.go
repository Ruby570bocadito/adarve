package report

import (
	"bytes"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestWrapToTerminal(t *testing.T) {
	dim := Style{on: true}.Dim
	var b bytes.Buffer
	w := SafeWidth(&b, 60)
	_, _ = w.Write([]byte("  ✗ ALTO     LNX-NET-003   " + Hang + "Las redirecciones ICMP no se aceptan en ninguna interfaz\n"))
	_, _ = w.Write([]byte("  → Informe guardado en /var/lib/adarve/reports con el nombre de siempre\n"))
	_, _ = w.Write([]byte("  " + dim(strings.Repeat("─", 72)) + "\n"))
	want := "" +
		"  ✗ ALTO     LNX-NET-003   Las redirecciones ICMP no se\n" +
		"                           aceptan en ninguna interfaz\n" +
		"  → Informe guardado en /var/lib/adarve/reports con el\n" +
		"    nombre de siempre\n" +
		"  \x1b[2m" + strings.Repeat("─", 58) + "\x1b[0m\n"
	if got := b.String(); got != want {
		t.Errorf("terminal de 60 columnas:\n%s\nquiero:\n%s", got, want)
	}

	// Una pregunta conserva el espacio donde se escribe la respuesta, y una
	// orden no se parte: se podría copiar a medias.
	b.Reset()
	_, _ = w.Write([]byte("  ¿Aplicar 12 cambios en SRV-WEB01? Se guardará una instantánea para poder deshacerlos. [s/N] "))
	_, _ = w.Write([]byte("\n    Para aplicar: " + Together("adarve harden --rule LNX-SSH-001,LNX-SSH-002 --include-remote --apply") + "\n"))
	want = "" +
		"  ¿Aplicar 12 cambios en SRV-WEB01? Se guardará una\n" +
		"  instantánea para poder deshacerlos. [s/N] \n" +
		"    Para aplicar:\n" +
		"    adarve harden --rule LNX-SSH-001,LNX-SSH-002 --include-remote --apply\n"
	if got := b.String(); got != want {
		t.Errorf("pregunta y orden:\n%q\nquiero:\n%q", got, want)
	}

	// Lo que no es una terminal recibe cada dato en su línea: se filtra con
	// grep y se compara con diff.
	b.Reset()
	long := "  ✗ ALTO " + strings.Repeat("palabra ", 40)
	_, _ = SafeWriter(&b).Write([]byte("  ✗ ALTO " + Hang + strings.Repeat("palabra ", 40) + "\n"))
	if b.String() != long+"\n" {
		t.Errorf("fuera de una terminal no se parte nada:\n%q", b.String())
	}
}

// Una marca colada en un dato del sistema no llega a la terminal.
func TestWrapMarkInData(t *testing.T) {
	var b bytes.Buffer
	_, _ = SafeWidth(&b, 80).Write([]byte("  proceso " + Hang + "a\vb\vc\n"))
	if got := b.String(); got != "  proceso abc\n" {
		t.Errorf("queda una marca: %q", got)
	}
}

func TestTableFitsTerminal(t *testing.T) {
	red := Style{on: true}.Red
	var tb Table
	tb.Indent = "  "
	tb.Row("ID", "TÍTULO", "PROCESO")
	tb.Row(Styled("LNX-NET-003", red), "Las redirecciones ICMP no se aceptan en ninguna interfaz de red", "/usr/lib/systemd/systemd-resolved-con-un-nombre-larguisimo")
	tb.Row("LNX-FW-001", "Firewall activo", "")
	var b bytes.Buffer
	tb.Write(SafeWidth(&b, 64))
	lines := strings.Split(strings.TrimSuffix(b.String(), "\n"), "\n")
	title := -1
	for i, l := range lines {
		plain := sgr.ReplaceAllString(l, "")
		if n := utf8.RuneCountInString(plain); n > 64 {
			t.Errorf("línea %d de %d columnas: %q", i, n, plain)
		}
		if strings.TrimRight(plain, " ") != plain {
			t.Errorf("línea %d acaba en espacios: %q", i, plain)
		}
		if i == 0 {
			title = strings.Index(plain, "TÍTULO")
		}
	}
	if len(lines) < 5 || strings.Index(sgr.ReplaceAllString(lines[2], ""), strings.TrimSpace(sgr.ReplaceAllString(lines[2], ""))[:4]) != title {
		t.Errorf("la continuación del título no va bajo su columna:\n%s", b.String())
	}
	if !strings.Contains(b.String(), "\x1b[31mLNX-NET-003\x1b[0m") {
		t.Error("se pierde el color de la celda")
	}
}
