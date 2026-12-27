package report

import (
	"bytes"
	"encoding/csv"
	"strings"
	"testing"

	"github.com/Ruby570bocadito/adarve/internal/engine"
	"github.com/Ruby570bocadito/adarve/internal/exceptions"
	"github.com/Ruby570bocadito/adarve/pkg/rule"
)

func TestCSV(t *testing.T) {
	rep := &engine.Report{Results: []engine.Result{
		{Rule: &rule.Rule{ID: "LNX-SSH-001", Title: "Prohibir el acceso de root por SSH", Category: "SSH", Severity: rule.SevHigh,
			Remediation: rule.Remediation{Summary: "Pon PermitRootLogin no", BreakingRisk: "medium", Safety: "remote-access",
				Actions: []rule.Action{{Type: "sshd.set"}}}},
			Eval: engine.Eval{Status: engine.Fail, Actual: "=cmd|' /C calc'!A0", Expected: `"no"`, Source: "sshd -T, línea 3"}},
		{Rule: &rule.Rule{ID: "LNX-SSH-012", Title: "Acceso restringido", Severity: rule.SevMedium}, Eval: engine.Eval{Status: engine.Exception},
			Exception: &engine.ExceptionRef{Entry: exceptions.Entry{Reason: "Lo filtra\nel cortafuegos", Expires: "2027-02-01"}}},
		{}, // un resultado sin regla no rompe el fichero
	}}
	var b bytes.Buffer
	if err := CSV(&b, rep); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(b.String(), "\ufeff") {
		t.Error("falta la marca UTF-8: Excel estropearía las tildes")
	}
	in := csv.NewReader(strings.NewReader(strings.TrimPrefix(b.String(), "\ufeff")))
	in.Comma = ';' // con comas, Excel en español lo pone todo en una columna
	rows, err := in.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || len(rows[1]) != len(csvHeader) {
		t.Fatalf("%d filas, %d columnas", len(rows), len(rows[1]))
	}
	cell := func(row int, col string) string {
		for i, h := range rows[0] {
			if h == col {
				return rows[row][i]
			}
		}
		t.Fatalf("no hay columna %s", col)
		return ""
	}
	for _, c := range []struct {
		row       int
		col, want string
	}{
		{1, "actual", "'=cmd|' /C calc'!A0"}, // no se ejecuta como fórmula
		{1, "estado", "Fallido"}, {1, "ola", "2"}, {1, "automatica", "sí"}, {1, "acceso_remoto", "sí"},
		{2, "estado", "Excepción"}, {2, "excepcion_motivo", "Lo filtra\nel cortafuegos"}, {2, "excepcion_caduca", "2027-02-01"}, {2, "automatica", "no"},
	} {
		if got := cell(c.row, c.col); got != c.want {
			t.Errorf("%s: %q, quiero %q", c.col, got, c.want)
		}
	}
}

func TestCSVCell(t *testing.T) {
	for in, want := range map[string]string{"": "", "0644": "0644", "a=1": "a=1", "+1": "'+1", "-1": "'-1", "@SUM": "'@SUM", "\t=1": "\t'=1",
		"/tmp/x;=cmd|' /C calc'!A0": "/tmp/x;'=cmd|' /C calc'!A0", "a,=1\n+2": "a,'=1\n'+2", "sudo, -u ana": "sudo, -u ana"} {
		if got := csvCell(in); got != want {
			t.Errorf("%q → %q, quiero %q", in, got, want)
		}
	}
}
