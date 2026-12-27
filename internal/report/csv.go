package report

import (
	"encoding/csv"
	"io"
	"strconv"
	"strings"

	"github.com/Ruby570bocadito/adarve/internal/engine"
	"github.com/Ruby570bocadito/adarve/pkg/rule"
)

// StatusLabel es el estado de un control tal como se enseña a las personas.
func StatusLabel(s engine.Status) string {
	if l, ok := map[engine.Status]string{
		engine.Pass: "Superado", engine.Fail: "Fallido", engine.Error: "Error", engine.NA: "No aplica",
		engine.Skipped: "Sin evaluar", engine.Exception: "Excepción", engine.Manual: "Revisión manual",
	}[s]; ok {
		return l
	}
	return string(s)
}

// csvHeader son las columnas de CSV, en orden. Las nuevas van al final.
var csvHeader = []string{"id", "control", "categoria", "severidad", "estado", "actual", "esperado", "fuente", "mensaje",
	"remediacion", "automatica", "ola", "reinicio", "acceso_remoto", "nist", "mitre", "excepcion_motivo", "excepcion_caduca"}

// CSV escribe una fila por control, para abrirla en una hoja de cálculo o
// pasarla a un gestor de incidencias. Está pensado para un Excel en español:
// separa con punto y coma, porque la coma es la decimal, y empieza por la marca
// UTF-8, sin la que estropea las tildes.
func CSV(w io.Writer, rep *engine.Report) error {
	if _, err := io.WriteString(w, "\ufeff"); err != nil {
		return err
	}
	c := csv.NewWriter(w)
	c.Comma = ';'
	if err := c.Write(csvHeader); err != nil {
		return err
	}
	for _, r := range rep.Results {
		if r.Rule == nil {
			continue
		}
		leaf := FocusLeaf(r.Eval)
		rem := r.Rule.Remediation
		row := []string{r.Rule.ID, r.Rule.Title, r.Rule.Category, string(r.Rule.Severity), StatusLabel(r.Status),
			leaf.Actual, leaf.Expected, leaf.Source, firstText(r.Message, leaf.Message), rem.Summary,
			yesNo(len(rem.Actions) > 0), strconv.Itoa(rule.RiskWave(rem.BreakingRisk)), yesNo(rem.RebootRequired),
			yesNo(rem.Safety == "remote-access"), strings.Join(r.Rule.References.NIST, " "),
			strings.Join(append(append([]string{}, r.Rule.References.MitreTechniques...), r.Rule.References.MitreMitigations...), " "), "", ""}
		if r.Exception != nil {
			row[16], row[17] = r.Exception.Reason, r.Exception.Expires
		}
		for i := range row {
			row[i] = csvCell(row[i])
		}
		if err := c.Write(row); err != nil {
			return err
		}
	}
	c.Flush()
	return c.Error()
}

// csvCell evita que algo leído en el equipo se ejecute como fórmula al abrir el
// fichero en una hoja de cálculo. Mira también dentro de la celda: si el
// programa usa otro separador, lo que va detrás de una coma es otra celda.
func csvCell(s string) string {
	var b strings.Builder
	start := true
	for _, r := range s {
		if start && strings.ContainsRune("=+-@", r) {
			b.WriteByte('\'')
		}
		b.WriteRune(r)
		start = strings.ContainsRune(";,\t\r\n", r)
	}
	return b.String()
}

func yesNo(b bool) string {
	if b {
		return "sí"
	}
	return "no"
}

func firstText(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
