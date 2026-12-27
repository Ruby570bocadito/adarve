package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestSetNotify(t *testing.T) {
	t.Setenv("ADARVE_HOME", t.TempDir())
	// Sin config.yaml: se crea el de por defecto con la sección.
	if err := SetNotify(Notify{Webhook: "https://ntfy.sh/adarve-pc-ana", When: "always"}); err != nil {
		t.Fatal(err)
	}
	c, err := Load()
	if err != nil || c.Notify.Webhook != "https://ntfy.sh/adarve-pc-ana" || c.Notify.When != "always" || c.Notify.Format != "" || c.Reports.Keep != 30 {
		t.Fatalf("tras crear: %+v %v", c, err)
	}
	b, _ := os.ReadFile(File())
	if !strings.Contains(string(b), "# Perfil por defecto") || !strings.Contains(string(b), "# releases_url:") {
		t.Errorf("se conservan los comentarios:\n%s", b)
	}

	// Cambiarla no la duplica y respeta el resto.
	if err := os.WriteFile(File(), []byte(strings.Replace(string(b), "keep: 30", "keep: 12", 1)), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := SetNotify(Notify{Webhook: "https://hooks.slack.com/services/T/B/X", Format: "slack"}); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(File())
	c, _ = Load()
	if strings.Count(string(b), "\nnotify:") != 1 || c.Notify.Format != "slack" || c.Notify.When != "" || c.Reports.Keep != 12 {
		t.Errorf("tras cambiar: %+v\n%s", c.Notify, b)
	}

	// Sin webhook se quita la sección.
	if err := SetNotify(Notify{}); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(File())
	if c, _ := Load(); c.Notify.Webhook != "" || strings.Contains(string(b), "\nnotify:") {
		t.Errorf("tras quitar:\n%s", b)
	}

	// Un config.yaml roto no se sobrescribe.
	if err := os.WriteFile(File(), []byte("profile: [roto"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := SetNotify(Notify{Webhook: "https://ntfy.sh/x"}); err == nil {
		t.Error("con un config.yaml roto debería fallar")
	}
}

func TestMigrated(t *testing.T) {
	base := t.TempDir()
	dir, legacy := filepath.Join(base, "Adarve"), filepath.Join(base, "Bastion")

	// Sin ninguna de las dos: la nueva.
	if got := migrated(dir, legacy); got != dir {
		t.Fatalf("sin carpetas: %s", got)
	}

	// Solo la de Bastion: se traslada con su contenido.
	if err := os.MkdirAll(filepath.Join(legacy, "reports"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "exceptions.yaml"), []byte("x"), 0o640); err != nil {
		t.Fatal(err)
	}
	if got := migrated(dir, legacy); got != dir {
		t.Fatalf("tras migrar: %s", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "exceptions.yaml")); err != nil {
		t.Errorf("el contenido no se trasladó: %v", err)
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Errorf("la carpeta de Bastion sigue ahí: %v", err)
	}

	// Las dos: manda la nueva y la antigua no se toca.
	if err := os.Mkdir(legacy, 0o750); err != nil {
		t.Fatal(err)
	}
	if got := migrated(dir, legacy); got != dir {
		t.Errorf("con las dos: %s", got)
	}
	if _, err := os.Stat(legacy); err != nil {
		t.Errorf("con las dos, la de Bastion no debe tocarse: %v", err)
	}
}

func TestEnv(t *testing.T) {
	t.Setenv("ADARVE_REPO", "")
	t.Setenv("BASTION_REPO", "viejo/bastion")
	if got := Env("REPO"); got != "viejo/bastion" {
		t.Errorf("con la variable antigua: %q", got)
	}
	t.Setenv("ADARVE_REPO", "nuevo/adarve")
	if got := Env("REPO"); got != "nuevo/adarve" {
		t.Errorf("la nueva manda: %q", got)
	}
}

// Los config.yaml que escribía "bastion init" (v0.4.3) llevan las rutas
// enteras: las de la carpeta trasladada tienen que apuntar a la nueva.
func TestRelocatedBastionConfig(t *testing.T) {
	win := folder{`C:\ProgramData\Adarve`, `C:\ProgramData\Bastion`}
	etc, lib := folder{"/etc/adarve", "/etc/bastion"}, folder{"/var/lib/adarve", "/var/lib/bastion"}
	for file, c := range map[string]struct {
		folders        []folder
		reports, rules string
	}{
		"bastion-windows.yaml": {[]folder{win, win}, `C:\ProgramData\Adarve\reports`, `C:\ProgramData\Adarve\rules.d`},
		"bastion-linux.yaml":   {[]folder{etc, lib}, "/var/lib/adarve/reports", "/etc/adarve/rules.d"},
	} {
		b, err := os.ReadFile(filepath.Join("testdata", file))
		if err != nil {
			t.Fatal(err)
		}
		text := string(b)
		for _, f := range c.folders {
			text = f.relocated(text)
		}
		var got Config
		if err := yaml.Unmarshal([]byte(text), &got); err != nil {
			t.Fatal(err)
		}
		if got.Reports.Dir != c.reports || len(got.Rules.ExtraDirs) != 1 || got.Rules.ExtraDirs[0] != c.rules {
			t.Errorf("%s: informes %q, reglas %q", file, got.Reports.Dir, got.Rules.ExtraDirs)
		}
		changed := 0
		before, after := strings.Split(string(b), "\n"), strings.Split(text, "\n")
		for i := range before {
			if before[i] != after[i] {
				changed++
			}
		}
		if changed != 2 {
			t.Errorf("%s: cambian %d líneas y debían ser las dos rutas", file, changed)
		}
	}
	for _, c := range []struct {
		f        folder
		in, want string
	}{
		{lib, "/var/lib/bastion", "/var/lib/adarve"},
		{etc, "extra_dirs: [/etc/bastion/rules.d, /srv/reglas] # las de antes", "extra_dirs: [/etc/adarve/rules.d, /srv/reglas] # las de antes"},
		{etc, "/etc/bastion2/rules.d", "/etc/bastion2/rules.d"},
		{etc, "/srv/etc/bastion/rules.d", "/srv/etc/bastion/rules.d"},
		{etc, "/etc/Bastion/rules.d", "/etc/Bastion/rules.d"},
		{win, `dir: c:/programdata/BASTION/reports`, `dir: c:/programdata/Adarve/reports`},
		{win, `C:\ProgramData\Bastion viejo\reports`, `C:\ProgramData\Bastion viejo\reports`},
	} {
		if got := c.f.relocated(c.in); got != c.want {
			t.Errorf("%q → %q, quiero %q", c.in, got, c.want)
		}
	}
}

// Una instalación de Bastion se traslada con su configuración: los informes y
// las reglas propias se leen en su sitio nuevo, también antes de que init
// cambie las rutas del fichero.
func TestMigrateBastionInstall(t *testing.T) {
	base := t.TempDir()
	oldConf, oldData := configFolder, dataFolder
	t.Cleanup(func() { configFolder, dataFolder = oldConf, oldData })
	configFolder = folder{filepath.Join(base, "etc", "adarve"), filepath.Join(base, "etc", "bastion")}
	dataFolder = folder{filepath.Join(base, "lib", "adarve"), filepath.Join(base, "lib", "bastion")}
	t.Setenv("ADARVE_HOME", "")
	t.Setenv("BASTION_HOME", "")
	put := func(content string, path ...string) {
		t.Helper()
		p := filepath.Join(path...)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	old := fmt.Sprintf(defaultFile, filepath.Join(dataFolder.legacy, "reports"), filepath.Join(configFolder.legacy, "rules.d"))
	put(old, configFolder.legacy, "config.yaml")
	put("id: X", configFolder.legacy, "rules.d", "propia.yaml")
	put("{}", dataFolder.legacy, "reports", "antiguo.json")

	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(c.Reports.Dir, "antiguo.json")); err != nil {
		t.Errorf("los informes de antes: %v", err)
	}
	if _, err := os.Stat(filepath.Join(c.Rules.ExtraDirs[0], "propia.yaml")); err != nil {
		t.Errorf("las reglas propias: %v", err)
	}

	res, err := Init()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(File())
	if !res.Relocated || strings.Contains(string(b), "bastion") || !strings.Contains(string(b), "# Perfil por defecto") {
		t.Errorf("init debe dejar las rutas nuevas (%v):\n%s", res.Relocated, b)
	}
	if res, err = Init(); err != nil || res.Relocated || len(res.Created) != 0 {
		t.Errorf("la segunda vez no hay nada que cambiar: %+v %v", res, err)
	}
}

// Con un ADARVE_HOME propio, init funciona sin privilegios.
func TestInitOwnHome(t *testing.T) {
	t.Setenv("ADARVE_HOME", filepath.Join(t.TempDir(), "casa"))
	if _, err := Init(); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(); err != nil {
		t.Error(err)
	}
}

// Una clave mal escrita se dice con su línea; el resto del fichero vale.
func TestUnknownKeys(t *testing.T) {
	home := t.TempDir()
	t.Setenv("ADARVE_HOME", home)
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(File(), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("profle: win-server-l2\nreports:\n  keep: 7\n  carpeta: /srv\n")
	c, err := Load()
	if err != nil || c.Reports.Keep != 7 || c.Profile != "auto" {
		t.Errorf("lo que sí se conoce: %+v, %v", c, err)
	}
	if len(c.Warnings) != 2 || !strings.Contains(c.Warnings[0], `línea 1: no se conoce la clave "profle"`) ||
		!strings.Contains(c.Warnings[1], `línea 4: no se conoce la clave "carpeta"`) {
		t.Errorf("avisos: %q", c.Warnings)
	}
	write(fmt.Sprintf(defaultFile, "/r", "/d"))
	if c, err := Load(); err != nil || len(c.Warnings) != 0 {
		t.Errorf("el fichero de init: %q, %v", c.Warnings, err)
	}
	write("profile: win-server-l2\n  keep: [\n")
	if c, err := Load(); err == nil || c.Profile != "auto" {
		t.Errorf("mal escrito: %+v, %v", c, err)
	}
}
