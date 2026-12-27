// Package ui sirve la consola local de Adarve ("adarve ui"): un panel en
// el navegador con la postura, la tendencia, el plan de hardening, el
// historial y las excepciones del equipo.
//
// Seguridad (ver docs/adr/0008-consola-local.md):
//   - Solo escucha en la interfaz de loopback (127.0.0.1).
//   - Toda la API exige, en la cabecera X-Adarve-Token, un token aleatorio de
//     256 bits que solo conoce quien lanzó "adarve ui". Otro usuario del mismo
//     equipo puede conectarse al puerto, pero no hacer nada sin él. No hay
//     cookies: no distinguen puertos, así que el navegador se las daría a
//     cualquier programa que escuche en 127.0.0.1. La página guarda el token
//     en el almacén del navegador, que es solo de esta dirección y puerto.
//   - La dirección con el token solo se enseña en la terminal. El navegador se
//     abre con un fichero que solo puede leer su dueño y lleva un código de un
//     solo uso, que la página cambia por el token: así no pasa por la línea de
//     órdenes del navegador, que otros usuarios ven en /proc.
//   - Los enlaces a los informes no pueden llevar una cabecera: llevan una
//     clave propia, que solo vale para esa ronda y hasta que se cierra la
//     consola.
//   - Se rechaza cualquier cabecera Host que no sea de loopback, lo que
//     frena los ataques de DNS rebinding, y no se responde a CORS: una web
//     maliciosa no puede enviar la cabecera del token ni leer respuestas.
//   - CSP estricta: la página solo carga ficheros de este servidor, sin
//     scripts ni estilos en línea, y los navegadores con Trusted Types
//     impiden insertar HTML. Los datos del sistema auditado se insertan
//     siempre como texto.
//   - La consola lee y escanea. Para cambiar algo, la página lo pide, el
//     servidor calcula el plan y lo enseña en la terminal con un código, y
//     solo se ejecuta ese plan si alguien escribe el código
//     (docs/adr/0012-cambios-desde-la-consola.md): tener la sesión del
//     navegador no basta para tocar el equipo.
package ui

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"html"
	"io"
	"io/fs"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Ruby570bocadito/adarve/internal/engine"
	"github.com/Ruby570bocadito/adarve/internal/report"
	"github.com/Ruby570bocadito/adarve/internal/schedule"
	"github.com/Ruby570bocadito/adarve/internal/surface"
)

// State describe el equipo y la sesión de la consola.
type State struct {
	Version   string `json:"version"`
	Hostname  string `json:"hostname"`
	System    string `json:"system"`
	Family    string `json:"family"`
	Role      string `json:"role"`
	Profile   string `json:"profile"`
	ProfileID string `json:"profile_id"`
	// ProfileFlag es el perfil pedido con --profile, si se pidió: las órdenes
	// que enseña la página tienen que llevarlo.
	ProfileFlag string `json:"profile_flag,omitempty"`
	IsAdmin     bool   `json:"is_admin"`
	ReportsDir  string `json:"reports_dir"`
	// Profiles son los perfiles que se pueden evaluar en este equipo.
	Profiles []ProfileInfo `json:"profiles"`
	// Actions dice si desde aquí se pueden aplicar cambios.
	Actions Actions `json:"actions"`
	// Model son los pesos, las calificaciones y las olas con los que calcula
	// el motor: la página los usa, no los repite.
	Model Model `json:"model"`
	// Demo: los datos son de un equipo ficticio (scripts/demo).
	Demo bool `json:"demo,omitempty"`
}

// ProfileInfo es un perfil que se puede elegir para la ronda.
type ProfileInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// PlanItem es un control fallido y lo que "harden" haría con él. El plan
// lleva todas las olas y el acceso remoto; la página filtra.
type PlanItem struct {
	RuleID   string `json:"rule_id"`
	Title    string `json:"title"`
	Severity string `json:"severity"`
	Category string `json:"category"`
	Status   string `json:"status"`
	Reason   string `json:"reason,omitempty"`
	Summary  string `json:"summary,omitempty"`
	Risk     string `json:"risk"`
	// Wave es la primera ola que lo incluye (1, 2 o 3).
	Wave int `json:"wave"`
	// Remote: puede cortar el acceso remoto.
	Remote bool     `json:"remote,omitempty"`
	Reboot bool     `json:"reboot,omitempty"`
	Steps  []string `json:"steps,omitempty"`
}

// Change resume un cambio de hardening aplicado.
type Change struct {
	ID         string    `json:"id"`
	CreatedAt  time.Time `json:"created_at"`
	Wave       int       `json:"wave"`
	Status     string    `json:"status"`
	Profile    string    `json:"profile"`
	Verified   int       `json:"verified"`
	Failed     int       `json:"failed"`
	RolledBack int       `json:"rolled_back"`
	// Nothing cuenta los controles que al aplicar ya no necesitaban cambios.
	Nothing int  `json:"nothing,omitempty"`
	Reboot  bool `json:"reboot,omitempty"`
	// Undoable: queda algo que deshacer.
	Undoable bool `json:"undoable,omitempty"`
	// Source es "console" si se aplicó desde la consola.
	Source string `json:"source,omitempty"`
}

// ChangeDetail es un cambio con cada control y cada valor que tocó.
type ChangeDetail struct {
	Change
	Host        string        `json:"host"`
	ToolVersion string        `json:"tool_version"`
	Rules       []ChangeRule  `json:"rules"`
	Entries     []ChangeEntry `json:"entries"`
}

// ChangeRule es en qué quedó un control dentro de un cambio.
type ChangeRule struct {
	RuleID  string `json:"rule_id"`
	Title   string `json:"title"`
	Outcome string `json:"outcome"`
	Message string `json:"message,omitempty"`
}

// ChangeEntry es un valor que se cambió.
type ChangeEntry struct {
	RuleID      string `json:"rule_id"`
	Description string `json:"description"`
	Remote      bool   `json:"remote,omitempty"`
	Applied     bool   `json:"applied"`
	RolledBack  bool   `json:"rolled_back,omitempty"`
	Error       string `json:"error,omitempty"`
}

// Exception es una excepción con su vigencia calculada.
type Exception struct {
	Rule     string   `json:"rule"`
	Reason   string   `json:"reason"`
	Owner    string   `json:"owner,omitempty"`
	Hosts    []string `json:"hosts,omitempty"`
	Created  string   `json:"created"`
	Expires  string   `json:"expires"`
	Expired  bool     `json:"expired"`
	DaysLeft int      `json:"days_left"`
}

// ScheduleInfo es el análisis programado y sus últimas ejecuciones.
type ScheduleInfo struct {
	Status schedule.Status `json:"status"`
	Runs   []schedule.Run  `json:"runs"`
	// Error es por qué no se ha podido consultar: Status no dice nada.
	Error string `json:"error,omitempty"`
	// Unsupported indica que el sistema no tiene un planificador conocido.
	Unsupported bool `json:"unsupported,omitempty"`
	// Notify describe dónde avisa cada ejecución (sin el secreto del
	// webhook).
	Notify string `json:"notify,omitempty"`
}

// surfaceView es el análisis de superficie con el firewall ya explicado.
type surfaceView struct {
	*surface.Report
	FirewallView report.Firewall `json:"firewall_view"`
}

// Backend es lo que la consola necesita de Adarve. Lo implementa la CLI.
type Backend interface {
	State() State
	// Scan evalúa el perfil (vacío: el del equipo), guarda el informe y
	// devuelve su ID.
	Scan(ctx context.Context, profile string, progress func(Progress)) (string, error)
	Reports() ([]report.Meta, error)
	Report(id string) (*engine.Report, error)
	// Plan es lo que "harden" haría con todas las olas y el acceso remoto.
	Plan(ctx context.Context) ([]PlanItem, error)
	Changes() ([]Change, error)
	Change(id string) (*ChangeDetail, error)
	Exceptions() ([]Exception, error)
	// Surface analiza la superficie de ataque (puertos, recursos, administradores).
	Surface(ctx context.Context) (*surface.Report, error)
	// Schedule describe el análisis programado (adarve schedule).
	Schedule(ctx context.Context) (*ScheduleInfo, error)
	// Prepare calcula un cambio sin aplicarlo.
	Prepare(ctx context.Context, req ActionRequest) (*Prepared, error)
	// Authorize enseña en la terminal lo que se va a hacer y el código que lo
	// autoriza. demo es el código si no hay una terminal de verdad (la
	// demostración): la página lo enseña ella misma.
	Authorize(p *Prepared, code string) (demo string, err error)
}

// Server es la consola local.
type Server struct {
	backend Backend
	token   string
	// codes son los códigos de un solo uso para abrir el navegador, con su
	// caducidad.
	mu    sync.Mutex
	codes map[string]time.Time
	// Un único escaneo, plan o análisis de superficie a la vez: todos leen
	// el sistema entero. Un segundo escaneo se rechaza; el plan y la
	// superficie esperan a que termine el que está en curso.
	busy chan struct{}
	// base es el contexto de Serve: se cancela al cerrar la consola.
	base context.Context
	// jobs son las rondas y los cambios de esta sesión, del más antiguo al
	// más reciente. Solo el último puede estar en marcha.
	jobs []*job
	// pending es el cambio preparado que espera su código y badCodes, los
	// códigos erróneos de la sesión.
	pending  *Action
	badCodes int
	// web son los ficheros de la página.
	web fs.FS
	// Waiting (opcional) avisa de que se espera a que termine un cambio antes
	// de cerrar.
	Waiting func(title string)
	// Opened (opcional) avisa de que el navegador ya ha abierto la consola con
	// el fichero de Launcher, que ya no hace falta.
	Opened func()
	// SaveLook (opcional) recuerda el aspecto elegido para la próxima vez.
	SaveLook func(Look) error
	look     Look
}

// scanTimeout limita un escaneo lanzado desde la consola.
const scanTimeout = 15 * time.Minute

func (s *Server) baseContext() context.Context {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.base == nil {
		return context.Background()
	}
	return s.base
}

func (s *Server) acquire(ctx context.Context) error {
	select {
	case s.busy <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Server) release() { <-s.busy }

// New crea la consola con un token aleatorio.
func New(b Backend) (*Server, error) {
	t := make([]byte, 32)
	if _, err := rand.Read(t); err != nil {
		return nil, err
	}
	return &Server{backend: b, token: base64.RawURLEncoding.EncodeToString(t),
		codes: map[string]time.Time{}, busy: make(chan struct{}, 1), web: webFiles()}, nil
}

// UseWeb sirve la página desde otra carpeta: para desarrollarla sin
// recompilar (scripts/demo -web).
func (s *Server) UseWeb(files fs.FS) { s.web = files }

// Token es el secreto de la sesión. Solo se muestra en la terminal.
func (s *Server) Token() string { return s.token }

// codeTTL es lo que dura un código de apertura sin usar.
const codeTTL = 2 * time.Minute

// newLaunchCode crea un código de un solo uso para abrir la consola.
func (s *Server) newLaunchCode() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	c := base64.RawURLEncoding.EncodeToString(b)
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for k, exp := range s.codes {
		if now.After(exp) {
			delete(s.codes, k)
		}
	}
	s.codes[c] = now.Add(codeTTL)
	return c, nil
}

// useLaunchCode gasta un código de apertura válido.
func (s *Server) useLaunchCode(c string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, exp := range s.codes {
		if subtle.ConstantTimeCompare([]byte(k), []byte(c)) == 1 {
			delete(s.codes, k)
			return time.Now().Before(exp)
		}
	}
	return false
}

// Launcher es una página que lleva a la consola, en base, con un código de un
// solo uso. Se abre un fichero con ella en lugar de la dirección: la línea de
// órdenes del navegador solo contiene su ruta.
func (s *Server) Launcher(base string) ([]byte, error) {
	code, err := s.newLaunchCode()
	if err != nil {
		return nil, err
	}
	target := html.EscapeString(strings.TrimRight(base, "/") + "/?c=" + code)
	return []byte(`<!doctype html><meta charset="utf-8"><meta name="referrer" content="no-referrer">` +
		`<meta http-equiv="refresh" content="0;url=` + target + `">` +
		`<title>Adarve</title><p>Abriendo la consola de Adarve… <a href="` + target + `">continuar</a></p>`), nil
}

// Listen abre el puerto en loopback (0 = uno libre al azar).
func Listen(port int) (net.Listener, error) {
	return net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
}

// Serve atiende hasta que ctx se cancela. Si hay un cambio en marcha, no
// vuelve hasta que termina.
func (s *Server) Serve(ctx context.Context, l net.Listener) error {
	ctx, closing := context.WithCancel(ctx)
	defer closing()
	s.mu.Lock()
	s.base = ctx
	s.mu.Unlock()
	srv := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      scanTimeout + time.Minute, // el plan y la superficie responden al terminar de leer el sistema
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    32 << 10,
	}
	go func() { // #nosec G118 -- cierra el servidor al cancelar ctx; el apagado no puede depender de una petición
		<-ctx.Done()
		sh, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(sh)
	}()
	err := srv.Serve(l)
	closing() // también si ha fallado el servidor: que no empiece nada más
	s.waitChanges(s.Waiting)
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// Handler devuelve el enrutador con todas las protecciones aplicadas.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.handleShell)
	mux.HandleFunc("GET /assets/{path...}", s.handleAsset)
	// La página cambia por el token el código con el que se ha abierto.
	mux.Handle("POST /api/session", s.json(func(w http.ResponseWriter, r *http.Request) (any, error) {
		var req struct {
			Code string `json:"code"`
		}
		if err := readJSON(w, r, &req); err != nil {
			return nil, err
		}
		if !s.useLaunchCode(req.Code) {
			return nil, httpError{http.StatusUnauthorized, "ese código ya se ha usado o ha caducado"}
		}
		if s.Opened != nil {
			s.Opened()
		}
		return map[string]string{"token": s.token}, nil
	}))
	mux.Handle("GET /api/state", s.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		st := s.backend.State()
		st.Actions, st.Model = s.actions(), NewModel()
		if st.Profiles == nil {
			st.Profiles = []ProfileInfo{}
		}
		return st, nil
	}))
	mux.Handle("POST /api/look", s.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		var l Look
		if err := readJSON(w, r, &l); err != nil {
			return nil, err
		}
		if l != s.known(l) {
			return nil, httpError{http.StatusBadRequest, "no hay un diseño o un tema con ese nombre"}
		}
		s.SetLook(l)
		if s.SaveLook != nil {
			return l, s.SaveLook(l)
		}
		return l, nil
	}))
	mux.Handle("GET /api/reports", s.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		list, err := s.backend.Reports()
		out := make([]savedReport, 0, len(list))
		for _, m := range list {
			out = append(out, savedReport{m, s.reportKey(m.ID)})
		}
		return out, err
	}))
	mux.Handle("GET /api/reports/{id}", s.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		id := r.PathValue("id")
		if !report.ValidReportID(id) {
			return nil, httpError{http.StatusBadRequest, "identificador de informe inválido"}
		}
		return s.backend.Report(id)
	}))
	mux.Handle("GET /api/compare", s.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		from, to := r.URL.Query().Get("from"), r.URL.Query().Get("to")
		if !report.ValidReportID(from) || !report.ValidReportID(to) {
			return nil, httpError{http.StatusBadRequest, "identificador de informe inválido"}
		}
		a, err := s.backend.Report(from)
		if err != nil {
			return nil, err
		}
		b, err := s.backend.Report(to)
		if err != nil {
			return nil, err
		}
		return engine.Diff(a, b), nil
	}))
	// La ronda es un trabajo: no depende de la petición. Si el navegador
	// cierra la pestaña, termina igual y se guarda completa.
	mux.Handle("POST /api/scan", s.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		var req struct {
			Profile string `json:"profile"`
		}
		if err := readJSON(w, r, &req); err != nil {
			return nil, err
		}
		j, err := s.startJob(task{kind: KindScan, title: "Ronda", cancellable: true, run: func(ctx context.Context, j *job) (*JobResult, error) {
			id, err := s.backend.Scan(ctx, req.Profile, j.progress)
			if err != nil {
				return nil, err
			}
			return &JobResult{ReportID: id}, nil
		}})
		if err != nil {
			return nil, err
		}
		return accepted{j.snapshot()}, nil
	}))
	mux.Handle("GET /api/jobs", s.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.jobList(), nil
	}))
	mux.Handle("GET /api/jobs/{id}", s.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		j, err := s.job(r.PathValue("id"))
		if err != nil {
			return nil, err
		}
		return j.snapshot(), nil
	}))
	mux.Handle("POST /api/jobs/{id}/cancel", s.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		j, err := s.job(r.PathValue("id"))
		if err != nil {
			return nil, err
		}
		if !j.snapshot().Cancellable {
			return nil, httpError{http.StatusConflict, "un cambio no se puede dejar a medias: termina y luego se puede deshacer"}
		}
		j.cancel()
		return j.snapshot(), nil
	}))
	mux.Handle("POST /api/jobs/{id}/confirm", s.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		var req struct {
			Keep bool `json:"keep"`
		}
		if err := readJSON(w, r, &req); err != nil {
			return nil, err
		}
		j, err := s.job(r.PathValue("id"))
		if err != nil {
			return nil, err
		}
		if j.snapshot().Confirm == nil {
			return nil, httpError{http.StatusConflict, "ese trabajo no espera ninguna confirmación"}
		}
		select {
		case j.answer <- req.Keep:
		default:
		}
		return j.snapshot(), nil
	}))
	// Un cambio se prepara (el servidor calcula el plan y enseña su código en
	// la terminal) y se ejecuta con ese código.
	mux.Handle("POST /api/actions", s.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		var req ActionRequest
		if err := readJSON(w, r, &req); err != nil {
			return nil, err
		}
		return s.prepareAction(r.Context(), req)
	}))
	mux.Handle("POST /api/actions/{id}/run", s.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		var req struct {
			Code string `json:"code"`
		}
		if err := readJSON(w, r, &req); err != nil {
			return nil, err
		}
		j, err := s.runAction(r.PathValue("id"), req.Code)
		if err != nil {
			return nil, err
		}
		return accepted{j.snapshot()}, nil
	}))
	mux.Handle("DELETE /api/actions/{id}", s.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		s.dropAction(r.PathValue("id"))
		return map[string]bool{"ok": true}, nil
	}))
	mux.Handle("GET /api/plan", s.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		if err := s.acquire(r.Context()); err != nil {
			return nil, err
		}
		defer s.release()
		items, err := s.backend.Plan(r.Context())
		if items == nil {
			items = []PlanItem{}
		}
		return items, err
	}))
	mux.Handle("GET /api/changes", s.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		list, err := s.backend.Changes()
		if list == nil {
			list = []Change{}
		}
		return list, err
	}))
	mux.Handle("GET /api/changes/{id}", s.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		return s.backend.Change(r.PathValue("id"))
	}))
	mux.Handle("GET /api/exceptions", s.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		list, err := s.backend.Exceptions()
		if list == nil {
			list = []Exception{}
		}
		return list, err
	}))
	mux.Handle("GET /api/schedule", s.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		info, err := s.backend.Schedule(r.Context())
		if info != nil && info.Runs == nil {
			info.Runs = []schedule.Run{}
		}
		return info, err
	}))
	mux.Handle("GET /api/surface", s.api(func(w http.ResponseWriter, r *http.Request) (any, error) {
		if err := s.acquire(r.Context()); err != nil {
			return nil, err
		}
		defer s.release()
		rep, err := s.backend.Surface(r.Context())
		if err != nil {
			return nil, err
		}
		return surfaceView{rep, report.NewFirewall(rep.Firewall)}, nil
	}))
	// Una ronda guardada, para abrirla o descargarla: .html, .json o .csv.
	mux.HandleFunc("GET /r/{file}", s.handleReportFile)
	return s.guard(mux)
}

// guard aplica a todas las respuestas las cabeceras de seguridad y rechaza
// los Host que no son de loopback (DNS rebinding).
func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		if !loopbackHost(r.Host) {
			http.Error(w, "host no permitido", http.StatusForbidden)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if o := r.Header.Get("Origin"); o != "" && !loopbackOrigin(o) {
				http.Error(w, "origen no permitido", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func loopbackHost(hostport string) bool {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		host = hostport
	}
	host = strings.Trim(strings.ToLower(host), "[]")
	return host == "127.0.0.1" || host == "localhost" || host == "::1"
}

func loopbackOrigin(o string) bool {
	rest, ok := strings.CutPrefix(o, "http://")
	return ok && loopbackHost(rest)
}

func (s *Server) validToken(t string) bool {
	return t != "" && subtle.ConstantTimeCompare([]byte(t), []byte(s.token)) == 1
}

// savedReport es una ronda guardada con la clave de sus enlaces.
type savedReport struct {
	report.Meta
	Key string `json:"key"`
}

// reportKey es la clave de los enlaces a una ronda (/r/<id>.html?k=<clave>).
// Sale del token, pero no sirve para averiguarlo ni para nada más.
func (s *Server) reportKey(id string) string {
	mac := hmac.New(sha256.New, []byte(s.token))
	mac.Write([]byte("/r/" + id))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil)[:16])
}

// maxBody es lo máximo que puede ocupar una petición de la página.
const maxBody = 64 << 10

// readJSON lee el cuerpo de una petición. Vacío vale por {}; un campo
// desconocido es un error, para que una errata no se ignore en silencio.
func readJSON(w http.ResponseWriter, r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil && !errors.Is(err, io.EOF) {
		return httpError{http.StatusBadRequest, "petición mal formada: " + err.Error()}
	}
	return nil
}

// accepted es una respuesta 202: el trabajo ha empezado, pero no ha terminado.
type accepted struct{ v any }

type httpError struct {
	code int
	msg  string
}

func (e httpError) Error() string { return e.msg }

// api es json con el token por delante.
func (s *Server) api(fn func(http.ResponseWriter, *http.Request) (any, error)) http.Handler {
	return s.json(func(w http.ResponseWriter, r *http.Request) (any, error) {
		if !s.validToken(r.Header.Get("X-Adarve-Token")) {
			return nil, httpError{http.StatusUnauthorized, noSession}
		}
		return fn(w, r)
	})
}

const noSession = "falta el token o no es el de esta consola: abre la dirección que enseña \"adarve ui\""

// json envuelve un manejador que responde con datos.
func (s *Server) json(fn func(http.ResponseWriter, *http.Request) (any, error)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		v, err := fn(w, r)
		if err != nil {
			code := http.StatusInternalServerError
			var he httpError
			if errors.As(err, &he) {
				code = he.code
			}
			writeJSON(w, code, map[string]string{"error": err.Error()})
			return
		}
		if a, ok := v.(accepted); ok {
			writeJSON(w, http.StatusAccepted, a.v)
			return
		}
		writeJSON(w, http.StatusOK, v)
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// handleShell sirve la aplicación. No contiene datos: los pide a la API con el
// token, así que puede servirse sin él. El de la dirección de la terminal
// (?t=<token>) o el código del fichero de apertura (?c=<código>) los recoge la
// página, que los quita de la barra (web/core/session.js).
func (s *Server) handleShell(w http.ResponseWriter, _ *http.Request) {
	page, err := fs.ReadFile(s.web, "index.html")
	if err != nil {
		http.Error(w, "error interno", http.StatusInternalServerError)
		return
	}
	page = s.dressed(page)
	w.Header().Set("Content-Security-Policy", shellCSP)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(page)
}

// shellCSP es la política de la página: solo ficheros de este servidor. Nada
// en línea, así que un texto del sistema auditado no puede convertirse en
// código ni en estilo, y Trusted Types impide además insertarlo como HTML.
const shellCSP = "default-src 'none'; script-src 'self'; style-src 'self'; font-src 'self'; img-src 'self' data:; " +
	"connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'; " +
	"require-trusted-types-for 'script'; trusted-types 'none'"

// handleReportFile sirve una ronda guardada: el informe HTML, el JSON o una
// tabla CSV. Son enlaces: se autorizan con su clave (reportKey), nunca con el
// token en la dirección, que se quedaría en el historial.
func (s *Server) handleReportFile(w http.ResponseWriter, r *http.Request) {
	file := r.PathValue("file")
	ext := filepath.Ext(file)
	id := strings.TrimSuffix(file, ext)
	if !hmac.Equal([]byte(r.URL.Query().Get("k")), []byte(s.reportKey(id))) && !s.validToken(r.Header.Get("X-Adarve-Token")) {
		http.Error(w, noSession, http.StatusUnauthorized)
		return
	}
	write := map[string]func(io.Writer, *engine.Report) error{".html": report.HTML, ".json": report.JSON, ".csv": report.CSV}[ext]
	if write == nil || !report.ValidReportID(id) {
		http.NotFound(w, r)
		return
	}
	rep, err := s.backend.Report(id)
	if err != nil {
		http.Error(w, "informe no disponible", http.StatusNotFound)
		return
	}
	var buf bytes.Buffer
	if err := write(&buf, rep); err != nil {
		http.Error(w, "error interno", http.StatusInternalServerError)
		return
	}
	switch ext {
	case ".html":
		// El informe trae su propia CSP con nonce; aquí solo se prohíbe
		// incrustarlo.
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	default:
		w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		w.Header().Set("Content-Disposition", `attachment; filename="`+id+ext+`"`)
		w.Header().Set("Content-Type", map[string]string{".json": "application/json; charset=utf-8", ".csv": "text/csv; charset=utf-8"}[ext])
	}
	_, _ = w.Write(buf.Bytes())
}
