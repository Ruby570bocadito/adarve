package cli

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/spf13/cobra"

	"github.com/Ruby570bocadito/adarve/internal/config"
)

// Ninguna orden admite argumentos de más ni subórdenes que no existen: solo se
// comprueban, no se ejecuta nada.
func TestStrictArgs(t *testing.T) {
	var walk func(cmd *cobra.Command)
	walk = func(cmd *cobra.Command) {
		for _, c := range cmd.Commands() {
			walk(c)
		}
		name := cmd.CommandPath()
		err := cmd.ValidateArgs([]string{"uno", "dos"})
		switch {
		case strings.Contains(cmd.Use, "..."):
			if err != nil {
				t.Errorf("%s admite varios argumentos: %v", name, err)
			}
		case err == nil:
			t.Errorf("%s uno dos: tenía que rechazarlo", name)
		}
		if strings.Contains(cmd.Use, "<") && !cmd.HasSubCommands() && cmd.ValidateArgs(nil) == nil {
			t.Errorf("%s sin argumento: tenía que pedirlo", name)
		}
		if !cmd.Runnable() {
			t.Errorf("%s: cobra no mira los argumentos de una orden que no se ejecuta", name)
		}
	}
	walk(newRoot())
}

func TestUnknownCommand(t *testing.T) {
	for line, want := range map[string]string{
		"scam --save":      `no existe la orden "adarve scam" (¿scan?)`,
		"xyz":              `no existe la orden "adarve xyz" (adarve --help las enumera)`,
		"rules lsit":       `no existe la orden "adarve rules lsit" (¿list o lint?)`,
		"rules shwo --all": `no existe la orden "adarve rules shwo" (¿show?)`,
	} {
		root := newRoot()
		root.SetArgs(strings.Fields(line))
		if err := root.Execute(); err == nil || err.Error() != want {
			t.Errorf("adarve %s: %v, quiero %s", line, err, want)
		}
	}
}

// Una errata en --rule, --category o --rules-dir no puede acabar en un análisis
// que parece completo.
func TestSelectRules(t *testing.T) {
	cat, err := loadCatalog(config.Config{})
	if err != nil {
		t.Fatal(err)
	}
	prof, tags := cat.Profiles["linux-server-l1"], []string{"linux", "linux-ubuntu"}
	for _, c := range []struct {
		ids, cats []string
		want      string // "" si vale
	}{
		{nil, nil, ""},
		{[]string{" lnx-ssh-001"}, nil, ""},
		{nil, []string{"ssh", "Red"}, ""},
		{[]string{"LNX-SSH-001", "LNX-SHS-002"}, nil, `no existe el control "LNX-SHS-002"`},
		{nil, []string{"SSH", "Rde"}, `no existe la categoría "Rde". Hay: `},
		{[]string{"WIN-NET-006"}, nil, "no hay nada que evaluar"},
		{[]string{"LNX-SSH-001"}, []string{"Red"}, "no hay nada que evaluar"},
	} {
		rs, err := selectRules(cat, tags, prof, c.ids, c.cats)
		if c.want != "" {
			if err == nil || !strings.HasPrefix(err.Error(), c.want) {
				t.Errorf("%q %q: %v, quiero %q", c.ids, c.cats, err, c.want)
			}
			continue
		}
		if err != nil || len(rs) == 0 {
			t.Errorf("%q %q: %d reglas, %v", c.ids, c.cats, len(rs), err)
		}
		for _, r := range rs {
			if (c.ids != nil && r.ID != "LNX-SSH-001") || (c.cats != nil && r.Category != "SSH" && r.Category != "Red") {
				t.Errorf("%q %q: sobra %s (%s)", c.ids, c.cats, r.ID, r.Category)
			}
		}
	}
	// La que existe pero no toca aquí se dice, y se evalúa el resto.
	if rs, err := selectRules(cat, tags, prof, []string{"LNX-SSH-001", "WIN-NET-006"}, nil); err != nil || len(rs) != 1 {
		t.Errorf("%d reglas, %v", len(rs), err)
	}
	if _, ok := warned.Load("WIN-NET-006 no se evalúa: no es del perfil linux-server-l1 para este equipo"); !ok {
		t.Error("falta el aviso de la que no se evalúa")
	}

	missing := config.Config{}
	missing.Rules.ExtraDirs = []string{t.TempDir() + "/no-existe"}
	if _, err := loadCatalog(missing); err == nil {
		t.Error("una carpeta de reglas que no existe tiene que ser un error")
	}
}

// Con ADARVE_TEST_ECHO, el binario de pruebas solo enseña sus argumentos.
func init() {
	if os.Getenv("ADARVE_TEST_ECHO") != "" {
		_ = json.NewEncoder(os.Stdout).Encode(os.Args[1:])
		os.Exit(0)
	}
}

// Las órdenes sugeridas se copian y se pegan: la terminal de verdad tiene que
// entender lo mismo.
func TestQuoteArg(t *testing.T) {
	args := []string{"LNX-SSH-001,LNX-SSH-002", "Auditoría y registro,Red", "it's", `C:\mis reglas`, `\\srv\mis reglas`,
		"$HOME `x`", "it's $5", "~/reglas", "a;b", "(x)", "#x", "@x", "*", "100%", "¡hola!", "{a}"}
	quoted := make([]string, len(args))
	for i, a := range args {
		quoted[i] = quoteArg(a)
	}
	line := " " + strings.Join(quoted, " ")
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		script := utf16.Encode([]rune("& '" + os.Args[0] + "'" + line))
		b, _ := binary.Append(nil, binary.LittleEndian, script)
		cmd = exec.Command("powershell", "-NoProfile", "-NonInteractive", "-EncodedCommand", base64.StdEncoding.EncodeToString(b))
	} else {
		cmd = exec.Command("bash", "-c", "'"+os.Args[0]+"'"+line)
	}
	if cmd.Err != nil {
		t.Skip(cmd.Err)
	}
	cmd.Env = append(os.Environ(), "ADARVE_TEST_ECHO=1")
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if !slices.Equal(got, args) {
		t.Errorf("%s\nllega %q\nquiero %q", line, got, args)
	}
	if quoteArg("LNX-SSH-001,LNX-SSH-002") != "LNX-SSH-001,LNX-SSH-002" || quoteArg("mi perfil") != `"mi perfil"` {
		t.Error("sin comillas si no hacen falta, y dobles si se puede: valen también en cmd")
	}
}
