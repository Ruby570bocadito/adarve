package ui

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"

	"github.com/Ruby570bocadito/adarve/internal/engine"
	"github.com/Ruby570bocadito/adarve/internal/report"
	"github.com/Ruby570bocadito/adarve/pkg/rule"
)

// La página son ficheros escritos a mano, sin dependencias ni compilación
// (docs/adr/0013): lo que hay en web/ es exactamente lo que se ejecuta.
//
//go:embed web
var embedded embed.FS

func webFiles() fs.FS {
	sub, err := fs.Sub(embedded, "web")
	if err != nil {
		panic(err) // solo si falta la carpeta, y entonces no compila
	}
	return sub
}

// assetTypes son los únicos ficheros que se sirven. El tipo es fijo: en
// Windows, mime.TypeByExtension lee el registro, donde otro programa puede
// haber cambiado el de .js.
var assetTypes = map[string]string{
	".js":    "text/javascript; charset=utf-8",
	".css":   "text/css; charset=utf-8",
	".svg":   "image/svg+xml",
	".woff2": "font/woff2",
	".txt":   "text/plain; charset=utf-8",
}

// handleAsset sirve el código, los estilos y las letras de la página. No
// llevan datos del equipo, así que no hace falta la sesión.
func (s *Server) handleAsset(w http.ResponseWriter, r *http.Request) {
	name := path.Clean("/" + r.PathValue("path"))[1:]
	typ := assetTypes[path.Ext(name)]
	if typ == "" || strings.HasSuffix(name, ".test.js") {
		http.NotFound(w, r)
		return
	}
	b, err := fs.ReadFile(s.web, name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
	w.Header().Set("Content-Type", typ)
	_, _ = w.Write(b) // #nosec G705 -- un fichero incrustado, con su tipo y sin nada de la petición
}

// Model es cómo puntúa el motor, para que la página pueda explicar la
// puntuación y simular una ola con las mismas cuentas.
type Model struct {
	Severities []SeverityInfo     `json:"severities"`
	Grades     []engine.GradeStep `json:"grades"`
	Risks      []RiskInfo         `json:"risks"`
}

// SeverityInfo es una severidad, de la más grave a la más leve.
type SeverityInfo struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Weight int    `json:"weight"`
}

// RiskInfo es un riesgo de rotura y la ola en la que se aplica.
type RiskInfo struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Wave  int    `json:"wave"`
}

// NewModel saca el modelo del motor y de las reglas.
func NewModel() Model {
	m := Model{Grades: engine.Grades}
	for _, s := range rule.Severities {
		label := strings.ToLower(report.SeverityLabel(s))
		r := []rune(label)
		m.Severities = append(m.Severities, SeverityInfo{ID: string(s), Label: strings.ToUpper(string(r[:1])) + string(r[1:]), Weight: s.Weight()})
	}
	for _, id := range []string{"none", "low", "medium", "high"} {
		m.Risks = append(m.Risks, RiskInfo{ID: id, Label: report.RiskLabel(id), Wave: rule.RiskWave(id)})
	}
	return m
}
