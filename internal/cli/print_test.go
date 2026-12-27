package cli

import (
	"bytes"
	"io"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/Ruby570bocadito/adarve/internal/engine"
	"github.com/Ruby570bocadito/adarve/internal/platform"
	"github.com/Ruby570bocadito/adarve/internal/remediate"
	"github.com/Ruby570bocadito/adarve/internal/report"
	"github.com/Ruby570bocadito/adarve/internal/ui"
	"github.com/Ruby570bocadito/adarve/pkg/rule"
)

// onScreen devuelve lo que se ve en una terminal de width columnas.
func onScreen(t *testing.T, width int, f func()) string {
	t.Helper()
	var b bytes.Buffer
	old := stdout
	stdout = func() io.Writer { return report.SafeWidth(&b, width) }
	defer func() { stdout = old }()
	f()
	return b.String()
}

// fits comprueba que ninguna línea se sale y que no se ha perdido ni una
// palabra de words.
func fits(t *testing.T, screen string, width int, words ...string) {
	t.Helper()
	for l := range strings.Lines(screen) {
		if n := utf8.RuneCountInString(strings.TrimRight(l, "\n")); n > width {
			t.Errorf("%d columnas en una terminal de %d: %q", n, width, l)
		}
	}
	flat := strings.Join(strings.Fields(screen), " ")
	for _, w := range words {
		if !strings.Contains(flat, w) {
			t.Errorf("falta %q en:\n%s", w, screen)
		}
	}
}

// El plan cabe en la terminal y dice qué cambia y qué puede dejar de funcionar.
func TestPlanOnScreen(t *testing.T) {
	impact := "Los equipos que solo hablen SMBv1 (impresoras, NAS antiguos) dejarán de conectarse a este servidor."
	r := &rule.Rule{ID: "WIN-NET-001", Title: "El protocolo SMBv1 está desactivado en el servidor y en el cliente", Severity: rule.SevHigh,
		Impact: impact, Remediation: rule.Remediation{BreakingRisk: "low", RebootRequired: true}}
	remote := &rule.Rule{ID: "LNX-SSH-001", Title: "SSH no deja entrar a root", Severity: rule.SevCritical, Remediation: rule.Remediation{BreakingRisk: "high"}}
	step := "parámetro SMB1 del servidor de ficheros: activado → desactivado, y no se vuelve a instalar"
	items := []*remediate.Item{
		{Rule: r, Status: remediate.ItemPlanned, Steps: []*remediate.Step{{Desc: step}}},
		{Rule: remote, Status: remediate.ItemRemote},
	}
	info := platform.Info{Hostname: "SRV-FICHEROS01", Name: "Windows Server 2022 Datacenter"}
	prof := &rule.Profile{ID: "win-server-l1", Name: "Windows Server · nivel 1"}
	for _, width := range []int{60, 80, 120} {
		screen := onScreen(t, width, func() {
			printPlan(report.Style{}, info, prof, hardenFlags{wave: 1}, items, engine.Score{Scored: true, Value: 62, Grade: "D", Counts: engine.Counts{Failed: 1}})
		})
		fits(t, screen, width, "62/100 D · 1 control fallido", r.Title, step, "Antes de tocarlo: "+impact, "riesgo bajo · reinicio",
			"SE REPARAN (1)", "PUEDEN CORTAR EL ACCESO REMOTO (1)", "→ añade --include-remote")
		if !strings.Contains(screen, "\n"+strings.Repeat(" ", planColumn)+"Antes de tocarlo:") {
			t.Errorf("a %d columnas, el aviso no va bajo el título:\n%s", width, screen)
		}
	}
}

// Lo que se autoriza desde la consola se lee entero también en una terminal
// estrecha, y el código no se parte.
func TestAuthorizationOnScreen(t *testing.T) {
	step := "archivo /etc/ssh/sshd_config.d/00-adarve.conf: PermitRootLogin yes → no"
	p := &ui.Prepared{Title: "Reparar 1 control en srv-web01",
		Items:    []ui.ActionItem{{ID: "LNX-SSH-001", Title: "SSH no deja entrar a root con contraseña ni con clave", Steps: []string{step}}},
		Warnings: []string{"Puede cortar el acceso remoto: si no confirmas que sigues pudiendo entrar, se deshace solo."}}
	screen := onScreen(t, 60, func() { _, _ = io.WriteString(stdout(), authorizationText(report.Style{}, p, "123456")) })
	fits(t, screen, 60, p.Title, p.Items[0].Title, step, p.Warnings[0], "Código 123 456")
	// Con un plan largo solo se ve el final: ahí está para qué es el código.
	if _, end, ok := strings.Cut(screen, "    Código  123 456 "); !ok || !strings.Contains(end, "\n    Para    "+p.Title) {
		t.Errorf("el código y lo que autoriza no están juntos:\n%s", screen)
	}
}

// La ayuda está en español, cabe en 80 columnas y cada opción con valor dice
// cuál es.
func TestHelp(t *testing.T) {
	var walk func(cmd *cobra.Command)
	walk = func(cmd *cobra.Command) {
		for _, c := range cmd.Commands() {
			walk(c)
		}
		if cmd.Hidden {
			return
		}
		name := cmd.CommandPath()
		if cmd.Short == "" || len([]rune(cmd.Short)) > 64 {
			t.Errorf("%s: explicación corta de %d letras", name, len([]rune(cmd.Short)))
		}
		cmd.LocalFlags().VisitAll(func(f *pflag.Flag) {
			if f.Value.Type() != "bool" && !strings.Contains(f.Usage, "`") {
				t.Errorf("%s --%s: falta el nombre del valor entre acentos graves", name, f.Name)
			}
		})
		var b bytes.Buffer
		printHelp(report.SafeWidth(&b, 80), cmd)
		fits(t, b.String(), 80, "Uso: "+name)
		for _, english := range []string{"Usage", "Flags", "[flags]", "(default", "help for", "command"} {
			if strings.Contains(b.String(), english) {
				t.Errorf("%s --help dice %q", name, english)
			}
		}
	}
	walk(newRoot())
}

func TestFlagErrors(t *testing.T) {
	for line, want := range map[string]string{
		"scan --formta json":               "adarve scan no tiene la opción --formta (adarve scan --help las enumera)",
		"scan -Z":                          "adarve scan no tiene la opción -Z (adarve scan --help las enumera)",
		"scan -o":                          "a --output le falta el valor",
		"scan --min-score alto":            `--min-score no admite "alto": tiene que ser un número`,
		"harden --confirm-timeout pronto":  `--confirm-timeout no admite "pronto": tiene que ser un plazo, como 90s o 5m`,
		"exceptions add WIN-NET-006 -e 9d": "faltan --reason, el motivo, y --expires, hasta cuándo vale",
		"help scna":                        `no existe la orden "adarve scna" (¿scan?)`,
	} {
		root := newRoot()
		root.SetArgs(strings.Fields(line))
		if err := root.Execute(); err == nil || err.Error() != want {
			t.Errorf("adarve %s: %v, quiero %s", line, err, want)
		}
	}
}
