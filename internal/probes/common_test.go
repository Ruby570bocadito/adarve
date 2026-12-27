package probes

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// systemd lee el fichero principal y después todos los drop-ins por orden de
// nombre, estén en /usr/lib o en /etc; de dos que se llaman igual, solo el de
// /etc (aunque esté vacío o apunte a /dev/null).
func TestDropInOrder(t *testing.T) {
	for name, c := range map[string]struct {
		files map[string]string
		want  string
	}{
		"solo el principal":           {map[string]string{"etc/journald.conf": "Storage=persistent"}, "persistent"},
		"un drop-in de /usr/lib gana": {map[string]string{"etc/journald.conf": "Storage=persistent", "lib/journald.conf.d/20-x.conf": "Storage=volatile"}, "volatile"},
		"manda el nombre, no la carpeta": {map[string]string{"etc/journald.conf.d/10-a.conf": "Storage=persistent",
			"lib/journald.conf.d/99-b.conf": "Storage=none"}, "none"},
		"mismo nombre: el de /etc": {map[string]string{"etc/journald.conf": "Storage=auto", "etc/journald.conf.d/50-a.conf": "Storage=persistent",
			"lib/journald.conf.d/50-a.conf": "Storage=volatile"}, "persistent"},
		"anulado con uno vacío": {map[string]string{"etc/journald.conf": "Storage=persistent", "etc/journald.conf.d/50-a.conf": "",
			"lib/journald.conf.d/50-a.conf": "Storage=volatile"}, "persistent"},
	} {
		root := t.TempDir()
		for f, text := range c.files {
			f = filepath.Join(root, f)
			if err := os.MkdirAll(filepath.Dir(f), 0o750); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(f, []byte("[Journal]\n"+text+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		obs, err := fileKVProbe{}.Collect(context.Background(), Params{"key": "Storage", "separator": "=", "path": []any{
			filepath.Join(root, "etc/journald.conf"), filepath.Join(root, "lib/journald.conf.d/*.conf"), filepath.Join(root, "etc/journald.conf.d/*.conf")}})
		if err != nil || obs.Fields["value"] != c.want {
			t.Errorf("%s: %v (%v), quiero %s", name, obs.Fields["value"], err, c.want)
		}
	}
}

// La evidencia de un control manual tiene que estar entera: con diez líneas,
// la cuenta que sobraba podía ser la once. Si no cabe, se dice.
func TestFileRegexKeepsAllMatches(t *testing.T) {
	file := filepath.Join(t.TempDir(), "passwd")
	for _, c := range []struct{ lines, want int }{{40, 40}, {500, 201}} {
		if err := os.WriteFile(file, []byte(strings.Repeat("cuenta\n", c.lines)), 0o600); err != nil {
			t.Fatal(err)
		}
		obs, err := fileRegexProbe{}.Collect(context.Background(), Params{"path": file, "pattern": "cuenta"})
		if err != nil {
			t.Fatal(err)
		}
		matches := obs.Fields["matches"].([]string)
		if len(matches) != c.want || obs.Fields["count"] != c.lines {
			t.Errorf("%d líneas: %d en la evidencia, quiero %d", c.lines, len(matches), c.want)
		}
		if c.lines > 200 && matches[200] != "… y 300 líneas más" {
			t.Errorf("la última línea dice cuántas faltan: %q", matches[200])
		}
	}
}

// rollback lee los parámetros de un JSON, donde todo número es un float64.
func TestParamsStringNumber(t *testing.T) {
	for want, v := range map[string]any{"201326592": 201326592.0, "0": 0.0, "0.5": 0.5, "14": 14} {
		if got := (Params{"value": v}).String("value"); got != want {
			t.Errorf("%v: %q, quiero %q", v, got, want)
		}
	}
}
