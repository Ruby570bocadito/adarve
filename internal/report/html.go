package report

import (
	"bytes"
	"crypto/rand"
	"embed"
	"encoding/base64"
	"html/template"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/Ruby570bocadito/adarve/internal/engine"
	"github.com/Ruby570bocadito/adarve/internal/surface"
	"github.com/Ruby570bocadito/adarve/pkg/rule"
)

//go:embed assets
var assets embed.FS

var pages = template.Must(template.New("").Funcs(template.FuncMap{
	"sev":       severityName,
	"state":     func(s engine.Status) string { return stateNames[s].one },
	"risk":      RiskLabel,
	"date":      dateText,
	"points":    func(n int) string { return plural(max(n, -n), "punto", "puntos") },
	"evaluated": func(c engine.Counts) int { return c.Passed + c.Failed },
	"access":    shareAccess,
	"fix":       fixCommand,
	"join":      strings.Join,
	"mitre":     mitreURL,
	"commas":    func(s string) string { return strings.ReplaceAll(s, ",", ",\u200b") }, // una lista larga se puede partir
}).ParseFS(assets, "assets/*.html"))

// page es lo que comparten los dos informes.
type page struct {
	Nonce  string
	Style  template.CSS
	Script template.JS
	Kind   string
	Host   string
	Score  int
	Grade  string
	Scored bool
	Facts  []fact
	// Notices avisa de lo que cambia cómo hay que leer el informe.
	Notices []string
	Verdict string
	// Yours es el trozo de Verdict que queda en manos de una persona: va
	// subrayado a lápiz.
	Yours string
}

// Said parte el veredicto para subrayar lo que queda para una persona.
func (p page) Said() (s struct{ Before, Yours, After string }) {
	s.Before = p.Verdict
	if p.Yours != "" {
		if before, after, ok := strings.Cut(p.Verdict, p.Yours); ok {
			s.Before, s.Yours, s.After = before, p.Yours, after
		}
	}
	return s
}

type fact struct{ Name, Value string }

// HTML genera el informe de una ronda en un único fichero: sin conexión, sin
// nada externo y legible aunque se bloquee el JavaScript, que solo añade el
// buscador, el tema y los botones de copiar.
//
// Seguridad: los datos proceden del sistema auditado y podrían contener texto
// malicioso (p. ej. una línea de sudoers manipulada). html/template escapa
// cada valor según dónde va, y la CSP de la página solo admite el estilo y el
// script que llevan el nonce de este informe.
func HTML(w io.Writer, rep *engine.Report) error {
	p, err := newPage("Informe de la ronda")
	if err != nil {
		return err
	}
	return render(w, "ronda.html", scanView(p, rep))
}

// SurfaceHTML genera el informe de "adarve surface", con las mismas garantías.
func SurfaceHTML(w io.Writer, rep *surface.Report) error {
	p, err := newPage("Informe de exposición")
	if err != nil {
		return err
	}
	return render(w, "exposicion.html", surfaceView(p, rep))
}

// render escribe la página cuando está entera, y sin nada que le dé la vuelta
// al texto: lo que se lee es lo que hay.
func render(w io.Writer, name string, view any) error {
	var b bytes.Buffer
	if err := pages.ExecuteTemplate(&b, name, view); err != nil {
		return err
	}
	_, err := w.Write(bytes.Map(readable, b.Bytes()))
	return err
}

func newPage(kind string) (page, error) {
	nonce := make([]byte, 18)
	if _, err := rand.Read(nonce); err != nil {
		return page{}, err
	}
	css, err := style()
	if err != nil {
		return page{}, err
	}
	js, err := assets.ReadFile("assets/informe.js")
	if err != nil {
		return page{}, err
	}
	return page{Nonce: base64.RawURLEncoding.EncodeToString(nonce), Style: template.CSS(css), Script: template.JS(js), Kind: kind}, nil // #nosec G203 -- ficheros propios, no datos
}

// style es la hoja de estilos con sus tipos de letra dentro: el informe se ve
// igual en cualquier equipo y no pide nada a la red.
var style = sync.OnceValues(func() (string, error) {
	var b strings.Builder
	for _, f := range []struct{ name, file, weight string }{{"Eczar", "eczar", "500"}, {"Work Sans", "work-sans", "100 900"}, {"IBM Plex Mono", "ibm-plex-mono", "400"}} {
		data, err := assets.ReadFile("assets/fonts/" + f.file + ".woff2")
		if err != nil {
			return "", err
		}
		b.WriteString(`@font-face { font-family: "` + f.name + `"; font-weight: ` + f.weight + `; src: url(data:font/woff2;base64,` +
			base64.StdEncoding.EncodeToString(data) + `) format("woff2"); }` + "\n")
	}
	css, err := assets.ReadFile("assets/informe.css")
	b.Write(css)
	return b.String(), err
})

var months = [...]string{"ene", "feb", "mar", "abr", "may", "jun", "jul", "ago", "sep", "oct", "nov", "dic"}

func dateText(t time.Time) string {
	t = t.Local()
	return t.Format("2 ") + months[t.Month()-1] + t.Format(" 2006, 15:04")
}

// severityName es la severidad en una frase o una tabla; SeverityLabel, en
// mayúsculas, la de la terminal.
func severityName(s rule.Severity) string {
	return map[rule.Severity]string{rule.SevCritical: "Crítico", rule.SevHigh: "Alto", rule.SevMedium: "Medio", rule.SevLow: "Bajo", rule.SevInfo: "Info"}[s]
}

func mitreURL(id string) string {
	if strings.HasPrefix(id, "M") {
		return "https://attack.mitre.org/mitigations/" + id + "/"
	}
	return "https://attack.mitre.org/techniques/" + strings.ReplaceAll(id, ".", "/") + "/"
}
