package cli

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"

	"github.com/spf13/cobra"

	"github.com/Ruby570bocadito/adarve/internal/config"
	"github.com/Ruby570bocadito/adarve/internal/probes"
	"github.com/Ruby570bocadito/adarve/internal/remediate"
	"github.com/Ruby570bocadito/adarve/pkg/rule"
)

// Los documentos citan órdenes, opciones y otras páginas. Estos tests fallan
// cuando algo de eso deja de existir: la documentación no se queda atrás sin
// que nadie lo note.

const repoRoot = "../.."

func markdown(t *testing.T) map[string]string {
	t.Helper()
	docs := map[string]string{}
	add := func(path string) {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		docs[path] = string(b)
	}
	for _, f := range []string{"README.md", "README.en.md", "SECURITY.md", "deploy/README.md"} {
		add(filepath.Join(repoRoot, f))
	}
	err := filepath.WalkDir(filepath.Join(repoRoot, "docs"), func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(path, ".md") {
			add(path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return docs
}

var (
	fence   = regexp.MustCompile("(?ms)^( *)```[a-z]*\n(.*?)^ *```")
	link    = regexp.MustCompile(`\]\(([^)\s]+)\)`)
	heading = regexp.MustCompile(`(?m)^#{1,6} +(.+?) *$`)
	code    = regexp.MustCompile("`([^`\n]+)`")
	command = regexp.MustCompile(`(?:^|sudo )adarve((?: +[^\s|#;&>)]+)*)`)
)

// anchors son los enlaces que GitHub crea para los títulos de una página.
func anchors(page string) []string {
	var out []string
	for _, m := range heading.FindAllStringSubmatch(fence.ReplaceAllString(page, ""), -1) {
		title := link.ReplaceAllString(strings.NewReplacer("`", "", "*", "", "[", "").Replace(m[1]), "")
		var b strings.Builder
		for _, r := range strings.ToLower(title) {
			switch {
			case r == ' ':
				b.WriteByte('-')
			case unicode.IsLetter(r), unicode.IsDigit(r), r == '-', r == '_':
				b.WriteRune(r)
			}
		}
		out = append(out, b.String())
	}
	return out
}

func TestDocsLinks(t *testing.T) {
	docs := markdown(t)
	for path, text := range docs {
		for _, m := range link.FindAllStringSubmatch(fence.ReplaceAllString(text, ""), -1) {
			target, anchor, _ := strings.Cut(m[1], "#")
			if strings.Contains(target, "://") {
				continue
			}
			file := path
			if target != "" {
				file = filepath.Join(filepath.Dir(path), filepath.FromSlash(target))
				if _, err := os.Stat(file); err != nil {
					t.Errorf("%s: el enlace %s no lleva a ningún sitio", path, m[1])
					continue
				}
			}
			if anchor != "" && strings.HasSuffix(file, ".md") && !slices.Contains(anchors(docs[file]), anchor) {
				t.Errorf("%s: en %s no hay ningún título #%s", path, file, anchor)
			}
		}
	}
}

func TestDocsCommands(t *testing.T) {
	cmd := newRoot()
	cmd.InitDefaultHelpFlag()
	cmd.InitDefaultCompletionCmd()
	seen := 0
	for path, text := range markdown(t) {
		if strings.Contains(filepath.ToSlash(path), "/adr/") {
			continue // hablan también de lo que se descartó o se pensaba hacer
		}
		var lines []string
		for _, m := range fence.FindAllStringSubmatch(text, -1) {
			for l := range strings.Lines(m[2]) {
				lines = append(lines, strings.TrimSpace(l))
			}
		}
		for _, m := range code.FindAllStringSubmatch(fence.ReplaceAllString(text, ""), -1) {
			lines = append(lines, m[1])
		}
		for _, l := range lines {
			for _, m := range command.FindAllStringSubmatch(l, -1) {
				seen++
				if err := checkCommand(cmd, strings.Fields(m[1])); err != "" {
					t.Errorf("%s: «%s»: %s", path, l, err)
				}
			}
		}
	}
	if seen < 80 {
		t.Errorf("solo se han comprobado %d órdenes: ¿ha cambiado la forma de escribirlas?", seen)
	}
}

// checkCommand comprueba que la orden y sus opciones existen; "" si es así.
// Los valores no se miran.
func checkCommand(cmd *cobra.Command, args []string) string {
	for _, a := range args {
		if strings.HasPrefix(a, "-") {
			break
		}
		name, _, _ := strings.Cut(a, "|") // rules list|show
		i := slices.IndexFunc(cmd.Commands(), func(c *cobra.Command) bool { return c.Name() == name || c.HasAlias(name) })
		if i < 0 {
			if cmd.HasParent() || strings.HasPrefix(a, "<") || strings.HasPrefix(a, "…") {
				break // un argumento, o «adarve <orden>»
			}
			return "no existe la orden " + a
		}
		cmd = cmd.Commands()[i]
	}
	for _, a := range args {
		name, _, _ := strings.Cut(strings.Trim(a, "[],."), "=")
		switch {
		case name == "-" || name == "--":
		case strings.HasPrefix(name, "--"):
			if cmd.Flag(name[2:]) == nil && cmd.InheritedFlags().Lookup(name[2:]) == nil && name != "--help" {
				return "no existe la opción " + name
			}
		case strings.HasPrefix(name, "-") && len(name) == 2:
			if cmd.Flags().ShorthandLookup(name[1:]) == nil && cmd.InheritedFlags().ShorthandLookup(name[1:]) == nil && name != "-h" {
				return "no existe la opción " + name
			}
		}
	}
	return ""
}

// La guía para escribir reglas nombra todo lo que admiten.
func TestDocsRules(t *testing.T) {
	docs := markdown(t)
	guide, repair := docs[filepath.Join(repoRoot, "docs", "reglas.md")], docs[filepath.Join(repoRoot, "docs", "remediacion.md")]
	has := func(page, name string) {
		if !strings.Contains(page, "`"+name+"`") {
			t.Errorf("falta %s", name)
		}
	}
	for name := range probes.Known {
		has(guide, name)
	}
	for op := range rule.Ops {
		has(guide, op)
	}
	for tag := range rule.Platforms {
		if short, ok := strings.CutPrefix(tag, "windows-build"); ok && !strings.Contains(guide, "`"+tag+"`") {
			tag = short // «windows-build-17763, -18362…»
		}
		has(guide, tag)
	}
	for action := range remediate.Specs {
		has(guide, action)
		has(repair, action)
	}
	cat, err := loadCatalog(config.Config{})
	if err != nil {
		t.Fatal(err)
	}
	var queries func(c rule.Check)
	queries = func(c rule.Check) {
		if c.Probe == "ps" {
			has(guide, probes.Params(c.Params).String("query"))
		}
		for _, ch := range slices.Concat(c.All, c.Any) {
			queries(ch)
		}
	}
	for _, r := range cat.Rules {
		queries(r.Check)
	}
}

// El catálogo y las cifras de la portada salen de las reglas.
func TestDocsCatalog(t *testing.T) {
	cat, err := loadCatalog(config.Config{})
	if err != nil {
		t.Fatal(err)
	}
	docs := markdown(t)
	page := func(name string) string {
		return strings.ReplaceAll(docs[filepath.Join(repoRoot, filepath.FromSlash(name))], "\r\n", "\n")
	}
	var b bytes.Buffer
	writeCatalogMarkdown(&b, cat)
	if page("docs/catalogo.md") != b.String() {
		t.Error("docs/catalogo.md no está al día: go run ./cmd/adarve rules doc > docs/catalogo.md")
	}

	fixes, remote, mitre := 0, 0, 0
	for _, r := range cat.Rules {
		if len(r.Remediation.Actions) > 0 {
			fixes++
		}
		if r.Remediation.Safety == "remote-access" {
			remote++
		}
		if len(r.References.MitreTechniques)+len(r.References.MitreMitigations) > 0 {
			mitre++
		}
	}
	for name, want := range map[string]map[string]int{
		"README.md":               {`Revisa (\d+) controles`: len(cat.Rules), `Repara (\d+) de ellos`: fixes},
		"README.en.md":            {`Checks (\d+) controls`: len(cat.Rules), `Fixes (\d+) of them`: fixes},
		"docs/remediacion.md":     {`(\d+) de los \d+ controles se reparan`: fixes, `de los (\d+) controles se reparan`: len(cat.Rules), `Hay (\d+) controles que pueden dejarte fuera`: remote},
		"docs/reglas.md":          {`y (\d+) de los \d+, técnicas`: mitre, `de los (\d+), técnicas`: len(cat.Rules)},
		"docs/README.md":          {`los (\d+) controles`: len(cat.Rules)},
		"docs/releases/v1.0.0.md": {`los (\d+) controles`: len(cat.Rules)},
	} {
		for re, n := range want {
			m := regexp.MustCompile(re).FindStringSubmatch(page(name))
			if m == nil || m[1] != strconv.Itoa(n) {
				t.Errorf("%s: %q debería decir %d: %v", name, re, n, m)
			}
		}
	}
}
