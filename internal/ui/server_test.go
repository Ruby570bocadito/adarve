package ui

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Ruby570bocadito/adarve/internal/engine"
	"github.com/Ruby570bocadito/adarve/internal/report"
	"github.com/Ruby570bocadito/adarve/internal/schedule"
	"github.com/Ruby570bocadito/adarve/internal/surface"
)

const goodID = "adarve-pc-01-20261015-100000"

type fakeBackend struct {
	mu      sync.Mutex
	scans   int
	onScan  func(context.Context)
	block   chan struct{}
	started chan struct{}

	disabled string // por qué no se pueden aplicar cambios
	run      func(context.Context, RunHooks) (*JobResult, error)
	done     func(*JobResult, error)
	runs     int
	codes    []string // los que se han enseñado en la terminal
}

func (f *fakeBackend) State() State {
	return State{Hostname: "pc-01", Version: "test", Actions: Actions{Enabled: f.disabled == "", Reason: f.disabled}}
}
func (f *fakeBackend) Scan(ctx context.Context, profile string, progress func(Progress)) (string, error) {
	f.mu.Lock()
	f.scans++
	f.mu.Unlock()
	progress(Progress{Done: 1, Total: 2, ID: "LNX-SSH-001", Title: "SSH sin root", Status: "fail"})
	if f.onScan != nil {
		f.onScan(ctx)
	}
	if f.block != nil {
		close(f.started)
		select {
		case <-f.block:
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	return goodID, nil
}
func (f *fakeBackend) scanned() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.scans
}
func (f *fakeBackend) Prepare(ctx context.Context, req ActionRequest) (*Prepared, error) {
	if req.Kind != KindHarden {
		return nil, Refuse("no se conoce el cambio %q", req.Kind)
	}
	return &Prepared{Kind: req.Kind, Title: "Aplicar 1 cambio", Items: []ActionItem{{ID: "LNX-SSH-001", Title: "SSH sin root"}}, Done: f.done,
		Run: func(ctx context.Context, h RunHooks) (*JobResult, error) {
			f.mu.Lock()
			f.runs++
			f.mu.Unlock()
			if f.run != nil {
				return f.run(ctx, h)
			}
			return &JobResult{Status: "applied", ChangeID: "chg-20261223-100000"}, nil
		}}, nil
}
func (f *fakeBackend) Authorize(p *Prepared, code string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.codes = append(f.codes, code)
	return "", nil
}
func (f *fakeBackend) lastCode() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.codes[len(f.codes)-1]
}
func (f *fakeBackend) ran() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.runs
}
func (f *fakeBackend) Change(id string) (*ChangeDetail, error) {
	return nil, NotFound("no existe el cambio")
}
func (f *fakeBackend) Reports() ([]report.Meta, error) {
	return []report.Meta{{ID: goodID, FinishedAt: time.Now()}}, nil
}
func (f *fakeBackend) Report(id string) (*engine.Report, error) {
	if id != goodID {
		return nil, errors.New("no existe")
	}
	return &engine.Report{Schema: engine.SchemaVersion, Score: engine.Score{Value: 77}}, nil
}
func (f *fakeBackend) Plan(ctx context.Context) ([]PlanItem, error) {
	return []PlanItem{{RuleID: "WIN-NET-006", Status: "planned"}}, nil
}
func (f *fakeBackend) Changes() ([]Change, error)       { return nil, nil }
func (f *fakeBackend) Exceptions() ([]Exception, error) { return nil, nil }
func (f *fakeBackend) Surface(ctx context.Context) (*surface.Report, error) {
	return &surface.Report{Schema: surface.Schema, Score: 85, Inventory: surface.Inventory{
		Firewall: &surface.Firewall{Source: "nftables", InputPolicy: surface.PolicyDrop, InboundRules: 1}}}, nil
}
func (f *fakeBackend) Schedule(ctx context.Context) (*ScheduleInfo, error) {
	return &ScheduleInfo{Status: schedule.Status{Enabled: true, At: "09:00", Mechanism: "systemd"}}, nil
}

func newTest(t *testing.T) (*Server, http.Handler, *fakeBackend) {
	t.Helper()
	fb := &fakeBackend{}
	s, err := New(fb)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Token()) < 40 {
		t.Fatalf("token demasiado corto: %q", s.Token())
	}
	return s, s.Handler(), fb
}

func do(h http.Handler, method, target string, hdr map[string]string, body ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(strings.Join(body, "")))
	req.Host = "127.0.0.1:8790"
	for k, v := range hdr {
		if k == "Host" {
			req.Host = v
			continue
		}
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// wrongToken devuelve un token de la misma longitud que tok y distinto de él.
// Cambiar siempre el primer carácter por una «x» fallaba con 1 de cada 64
// tokens: los que ya empiezan por «x».
func wrongToken(tok string) string {
	if tok[0] == 'x' {
		return "y" + tok[1:]
	}
	return "x" + tok[1:]
}

// La página no puede llevar nada en línea: ni scripts, ni estilos, ni nonce
// que un atacante pudiera reutilizar.
func TestShellCSP(t *testing.T) {
	_, h, _ := newTest(t)
	rec := do(h, "GET", "/", nil)
	if rec.Code != 200 {
		t.Fatalf("GET / = %d", rec.Code)
	}
	csp := rec.Header().Get("Content-Security-Policy")
	for _, want := range []string{"default-src 'none'", "script-src 'self'", "style-src 'self'", "frame-ancestors 'none'", "base-uri 'none'",
		"form-action 'none'", "require-trusted-types-for 'script'", "trusted-types 'none'"} {
		if !strings.Contains(csp, want) {
			t.Errorf("a la CSP le falta %s: %s", want, csp)
		}
	}
	if strings.Contains(csp, "unsafe") || strings.Contains(csp, "nonce") {
		t.Errorf("CSP demasiado permisiva: %s", csp)
	}
	body := rec.Body.String()
	if regexp.MustCompile(`(?i)<style|\sstyle=|\son[a-z]+=|<script(>|[^>]*>[^<])`).MatchString(body) {
		t.Error("index.html lleva estilos o scripts en línea: la CSP los bloquearía")
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" || rec.Header().Get("Cache-Control") != "no-store" {
		t.Error("faltan cabeceras de seguridad")
	}
}

// Los ficheros de la página: solo los tipos conocidos, con su tipo fijo, y
// ninguno inserta HTML ni estilos en línea.
func TestAssets(t *testing.T) {
	s, h, _ := newTest(t)
	n := 0
	err := fs.WalkDir(s.web, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || name == "index.html" {
			return err
		}
		n++
		rec := do(h, "GET", "/assets/"+name, nil)
		if strings.HasSuffix(name, ".test.js") {
			if rec.Code != http.StatusNotFound {
				t.Errorf("%s: las pruebas no se sirven (%d)", name, rec.Code)
			}
			return nil
		}
		if rec.Code != 200 || rec.Header().Get("Content-Type") != assetTypes[path.Ext(name)] {
			t.Errorf("%s: %d %q", name, rec.Code, rec.Header().Get("Content-Type"))
		}
		if path.Ext(name) == ".js" {
			for _, bad := range []string{"innerHTML", "outerHTML", "insertAdjacentHTML", "document.write", "DOMParser", "eval(", "new Function", "createContextualFragment"} {
				if strings.Contains(rec.Body.String(), bad) {
					t.Errorf("%s usa %s: los datos del sistema auditado se insertan siempre como texto", name, bad)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Error("la página no tiene ficheros")
	}
	for _, p := range []string{"/assets/", "/assets/index.html", "/assets/../server.go", "/assets/%2e%2e/web.go", "/assets/nada.js"} {
		if rec := do(h, "GET", p, nil); rec.Code == 200 {
			t.Errorf("%s se sirve y no debería", p)
		}
	}
}

func TestToken(t *testing.T) {
	s, h, _ := newTest(t)
	for name, hdr := range map[string]map[string]string{
		"sin token":     nil,
		"token erróneo": {"X-Adarve-Token": wrongToken(s.Token())},
		"en la query":   nil, // la API no acepta el token en la URL
	} {
		target := "/api/state"
		if name == "en la query" {
			target += "?t=" + s.Token()
		}
		if rec := do(h, "GET", target, hdr); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s: %d, quiero 401", name, rec.Code)
		}
	}
	rec := do(h, "GET", "/api/state", map[string]string{"X-Adarve-Token": s.Token()})
	var st State
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &st) != nil || st.Hostname != "pc-01" {
		t.Errorf("con token: %d %s", rec.Code, rec.Body)
	}
}

func TestHostAndOrigin(t *testing.T) {
	s, h, fb := newTest(t)
	tok := map[string]string{"X-Adarve-Token": s.Token()}
	with := func(extra map[string]string) map[string]string {
		m := map[string]string{"X-Adarve-Token": s.Token()}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}
	// DNS rebinding: un dominio del atacante que resuelve a 127.0.0.1.
	for _, host := range []string{"evil.example:8790", "127.0.0.1.evil.example", "192.168.1.10:8790"} {
		if rec := do(h, "GET", "/", map[string]string{"Host": host}); rec.Code != http.StatusForbidden {
			t.Errorf("Host %s: %d, quiero 403", host, rec.Code)
		}
	}
	for _, host := range []string{"localhost:9000", "[::1]:8790", "127.0.0.1"} {
		if rec := do(h, "GET", "/api/state", with(map[string]string{"Host": host})); rec.Code != 200 {
			t.Errorf("Host %s: %d, quiero 200", host, rec.Code)
		}
	}
	if rec := do(h, "POST", "/api/scan", with(map[string]string{"Origin": "https://evil.example"})); rec.Code != http.StatusForbidden || fb.scanned() != 0 {
		t.Errorf("POST desde otro origen: %d (rondas %d)", rec.Code, fb.scanned())
	}
	rec := do(h, "POST", "/api/scan", with(map[string]string{"Origin": "http://127.0.0.1:8790"}))
	if j := wait(t, h, s, rec); j.State != JobDone || fb.scanned() != 1 {
		t.Errorf("POST desde la consola: %d %+v", rec.Code, j)
	}
	if rec := do(h, "GET", "/api/scan", tok); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET /api/scan: %d, quiero 405", rec.Code)
	}
}

func TestReportIDs(t *testing.T) {
	s, h, _ := newTest(t)
	tok := map[string]string{"X-Adarve-Token": s.Token()}
	if rec := do(h, "GET", "/api/reports/"+goodID, tok); rec.Code != 200 {
		t.Errorf("informe válido: %d", rec.Code)
	}
	for _, id := range []string{"..%2F..%2Fetc%2Fpasswd", "adarve-x", "%2E%2E"} {
		if rec := do(h, "GET", "/api/reports/"+id, tok); rec.Code == 200 {
			t.Errorf("%s debería rechazarse", id)
		}
	}
	if rec := do(h, "GET", "/r/"+goodID+".html", nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("informe HTML sin sesión: %d", rec.Code)
	}
	// Un enlace lleva la clave de su ronda, nunca el token, y no vale para otra.
	for _, q := range []string{"?t=" + s.Token(), "?k=" + s.Token(), "?k=", "?k=" + s.reportKey("adarve-pc-01-20261014-100000")} {
		if rec := do(h, "GET", "/r/"+goodID+".html"+q, nil); rec.Code != http.StatusUnauthorized {
			t.Errorf("informe HTML con %s: %d, quiero 401", q, rec.Code)
		}
	}
	var list []struct{ ID, Key string }
	if err := json.Unmarshal(do(h, "GET", "/api/reports", tok).Body.Bytes(), &list); err != nil || len(list) != 1 || list[0].ID != goodID {
		t.Fatalf("rondas: %+v %v", list, err)
	}
	key := "?k=" + list[0].Key
	rec := do(h, "GET", "/r/"+goodID+".html"+key, nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "<html") {
		t.Errorf("informe HTML: %d", rec.Code)
	}
	if csp := rec.Header().Get("Content-Security-Policy"); csp != "frame-ancestors 'none'" {
		t.Errorf("el informe no se puede incrustar: %q", csp)
	}
	for ext, typ := range map[string]string{".json": "application/json", ".csv": "text/csv"} {
		rec := do(h, "GET", "/r/"+goodID+ext+key, nil)
		if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), typ) ||
			rec.Header().Get("Content-Disposition") != `attachment; filename="`+goodID+ext+`"` {
			t.Errorf("%s: %d %v", ext, rec.Code, rec.Header())
		}
	}
	for _, p := range []string{"/r/../x.html", "/r/" + goodID, "/r/" + goodID + ".exe", "/r/otro.json"} {
		if rec := do(h, "GET", p, tok); rec.Code == 200 {
			t.Errorf("%s no debería servirse", p)
		}
	}
}

// El navegador se abre con un código de un solo uso, que se cambia por el token.
func TestLaunchCode(t *testing.T) {
	s, h, _ := newTest(t)
	opened := 0
	s.Opened = func() { opened++ }
	session := func(code string) (int, string) {
		rec := do(h, "POST", "/api/session", nil, `{"code":"`+code+`"}`)
		var res struct{ Token string }
		_ = json.Unmarshal(rec.Body.Bytes(), &res)
		return rec.Code, res.Token
	}
	launch := func() string {
		t.Helper()
		page, err := s.Launcher("http://127.0.0.1:8790/")
		if err != nil {
			t.Fatal(err)
		}
		m := regexp.MustCompile(`url=http://127\.0\.0\.1:8790/\?c=([\w-]+)"`).FindSubmatch(page)
		if m == nil || strings.Contains(string(page), s.Token()) {
			t.Fatalf("página de apertura:\n%s", page)
		}
		return string(m[1])
	}

	for _, code := range []string{"", "nada", s.Token()} {
		if status, tok := session(code); status != http.StatusUnauthorized || tok != "" || opened != 0 {
			t.Errorf("código %q: %d %q", code, status, tok)
		}
	}
	code := launch()
	if status, tok := session(code); status != http.StatusOK || tok != s.Token() || opened != 1 {
		t.Errorf("primer uso: %d %q, %d aperturas", status, tok, opened)
	}
	if status, _ := session(code); status != http.StatusUnauthorized || opened != 1 {
		t.Errorf("el código solo vale una vez: %d", status)
	}
	code = launch()
	s.mu.Lock()
	s.codes[code] = time.Now().Add(-time.Second)
	s.mu.Unlock()
	if status, _ := session(code); status != http.StatusUnauthorized {
		t.Errorf("código caducado: %d", status)
	}
	// Ninguna respuesta pone una cookie: llegaría a cualquier programa que
	// escuche en 127.0.0.1.
	for _, p := range []string{"/", "/?t=" + s.Token(), "/?c=" + launch()} {
		if rec := do(h, "GET", p, nil); rec.Code != http.StatusOK || len(rec.Result().Cookies()) != 0 || strings.Contains(rec.Body.String(), s.Token()) {
			t.Errorf("%s: %d %v", p, rec.Code, rec.Result().Cookies())
		}
	}
}

// wait espera a que termine el trabajo que devuelve una respuesta 202.
func wait(t *testing.T, h http.Handler, s *Server, rec *httptest.ResponseRecorder) Job {
	t.Helper()
	if rec.Code != http.StatusAccepted {
		t.Fatalf("se esperaba 202: %d %s", rec.Code, rec.Body)
	}
	var j Job
	if err := json.Unmarshal(rec.Body.Bytes(), &j); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(2 * time.Millisecond) {
		j = getJob(t, h, s, j.ID)
		if j.State != JobRunning {
			return j
		}
	}
	t.Fatalf("el trabajo no termina: %+v", j)
	return j
}

func getJob(t *testing.T, h http.Handler, s *Server, id string) Job {
	t.Helper()
	rec := do(h, "GET", "/api/jobs/"+id, map[string]string{"X-Adarve-Token": s.Token()})
	var j Job
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &j) != nil {
		t.Fatalf("GET /api/jobs/%s: %d %s", id, rec.Code, rec.Body)
	}
	return j
}

// Una ronda lanzada desde la consola no se cancela si el navegador corta la
// conexión: se guardaría a medias.
func TestScanDetachedFromRequest(t *testing.T) {
	s, h, fb := newTest(t)
	got := make(chan error, 1)
	fb.onScan = func(ctx context.Context) { got <- ctx.Err() }
	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest("POST", "/api/scan", nil).WithContext(ctx)
	req.Host = "127.0.0.1:8790"
	req.Header.Set("X-Adarve-Token", s.Token())
	cancel()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if err := <-got; err != nil {
		t.Errorf("la ronda recibió un contexto cancelado con la petición: %v", err)
	}
	j := wait(t, h, s, rec)
	if j.State != JobDone || j.Result == nil || j.Result.ReportID != goodID || j.Checked["LNX-SSH-001"] != "fail" || j.Total != 2 {
		t.Errorf("ronda: %+v", j)
	}
}

func TestPlanAndBusy(t *testing.T) {
	s, h, fb := newTest(t)
	tok := map[string]string{"X-Adarve-Token": s.Token()}
	if rec := do(h, "GET", "/api/plan", tok); rec.Code != 200 || !strings.Contains(rec.Body.String(), "WIN-NET-006") {
		t.Errorf("plan: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "GET", "/api/surface", tok); rec.Code != 200 || !strings.Contains(rec.Body.String(), surface.Schema) ||
		!strings.Contains(rec.Body.String(), `"firewall_view":{"state":"on","text":"nftables, bloquea`) {
		t.Errorf("superficie: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "GET", "/api/surface", nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("superficie sin token: %d", rec.Code)
	}
	if rec := do(h, "GET", "/api/schedule", tok); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"at":"09:00"`) || !strings.Contains(rec.Body.String(), `"runs":[]`) {
		t.Errorf("programación: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "GET", "/api/schedule", nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("programación sin token: %d", rec.Code)
	}

	// Con una ronda en curso, otra ronda responde 409 y el plan espera a que
	// termine (no falla).
	fb.block, fb.started = make(chan struct{}), make(chan struct{})
	first := do(h, "POST", "/api/scan", tok)
	<-fb.started
	if rec := do(h, "POST", "/api/scan", tok); rec.Code != http.StatusConflict {
		t.Errorf("segunda ronda: %d, quiero 409", rec.Code)
	}
	planDone := make(chan int)
	go func() { planDone <- do(h, "GET", "/api/plan", tok).Code }()
	select {
	case code := <-planDone:
		t.Fatalf("el plan no debe adelantarse a la ronda en curso (respondió %d)", code)
	case <-time.After(100 * time.Millisecond):
	}
	close(fb.block)
	if j := wait(t, h, s, first); j.State != JobDone {
		t.Errorf("primera ronda: %+v", j)
	}
	if code := <-planDone; code != 200 {
		t.Errorf("plan tras la ronda: %d", code)
	}
}

func TestCancelScan(t *testing.T) {
	s, h, fb := newTest(t)
	tok := map[string]string{"X-Adarve-Token": s.Token()}
	fb.block, fb.started = make(chan struct{}), make(chan struct{})
	rec := do(h, "POST", "/api/scan", tok)
	<-fb.started
	var j Job
	_ = json.Unmarshal(rec.Body.Bytes(), &j)
	if rec := do(h, "POST", "/api/jobs/"+j.ID+"/cancel", tok); rec.Code != 200 {
		t.Fatalf("cancelar: %d %s", rec.Code, rec.Body)
	}
	if j := wait(t, h, s, rec); j.State != JobCancelled || j.Result != nil {
		t.Errorf("ronda cancelada: %+v", j)
	}
	if rec := do(h, "GET", "/api/jobs/nada", tok); rec.Code != http.StatusNotFound {
		t.Errorf("trabajo inexistente: %d", rec.Code)
	}
}

// prepare pide un cambio y devuelve su identificador.
func prepare(t *testing.T, h http.Handler, s *Server) string {
	t.Helper()
	rec := do(h, "POST", "/api/actions", map[string]string{"X-Adarve-Token": s.Token()}, `{"kind":"harden","wave":1}`)
	var a Action
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &a) != nil || a.ID == "" {
		t.Fatalf("preparar: %d %s", rec.Code, rec.Body)
	}
	return a.ID
}

func wrongCode(code string) string {
	if code[0] == '9' {
		return "0" + code[1:]
	}
	return "9" + code[1:]
}

// Un cambio solo se ejecuta con el código que sale en la terminal, y el
// código nunca viaja al navegador.
func TestActionNeedsTerminalCode(t *testing.T) {
	s, h, fb := newTest(t)
	tok := map[string]string{"X-Adarve-Token": s.Token()}
	run := func(id, code string) *httptest.ResponseRecorder {
		b, _ := json.Marshal(map[string]string{"code": code})
		return do(h, "POST", "/api/actions/"+id+"/run", tok, string(b))
	}
	rec := do(h, "POST", "/api/actions", tok, `{"kind":"harden","wave":1}`)
	code := fb.lastCode()
	if len(code) != 6 || strings.Contains(rec.Body.String(), code) {
		t.Fatalf("la respuesta no debe llevar el código %q: %s", code, rec.Body)
	}
	var a Action
	_ = json.Unmarshal(rec.Body.Bytes(), &a)
	for _, bad := range []string{"", wrongCode(code)} {
		if rec := run(a.ID, bad); rec.Code != http.StatusForbidden || fb.ran() != 0 {
			t.Fatalf("código %q: %d %s", bad, rec.Code, rec.Body)
		}
	}
	// Con espacios, como se enseña en la terminal.
	if j := wait(t, h, s, run(a.ID, code[:3]+" "+code[3:])); j.State != JobDone || j.Kind != KindHarden || fb.ran() != 1 {
		t.Fatalf("con el código bueno: %+v (ejecutado %d veces)", j, fb.ran())
	}
	if rec := run(a.ID, code); rec.Code != http.StatusGone || fb.ran() != 1 {
		t.Errorf("el código solo vale una vez: %d", rec.Code)
	}

	// Tres errores anulan el cambio aunque después se acierte.
	id := prepare(t, h, s)
	code = fb.lastCode()
	for i, want := range []int{403, 403, 410} {
		if rec := run(id, wrongCode(code)); rec.Code != want {
			t.Errorf("fallo %d: %d, quiero %d", i+1, rec.Code, want)
		}
	}
	if rec := run(id, code); rec.Code != http.StatusGone || fb.ran() != 1 {
		t.Errorf("tras tres fallos el cambio queda anulado: %d", rec.Code)
	}

	// Preparar otro cambio anula el anterior, y su código no sirve para el nuevo.
	first := prepare(t, h, s)
	firstCode := fb.lastCode()
	second := prepare(t, h, s)
	if rec := run(first, firstCode); rec.Code != http.StatusGone {
		t.Errorf("el cambio anterior debe quedar anulado: %d", rec.Code)
	}
	if fb.lastCode() != firstCode {
		if rec := run(second, firstCode); rec.Code != http.StatusForbidden {
			t.Errorf("código de otro cambio: %d", rec.Code)
		}
	}
	if rec := do(h, "DELETE", "/api/actions/"+second, tok); rec.Code != 200 {
		t.Errorf("anular: %d", rec.Code)
	}
	if rec := run(second, fb.lastCode()); rec.Code != http.StatusGone || fb.ran() != 1 {
		t.Errorf("cambio anulado: %d", rec.Code)
	}
}

func TestActionExpires(t *testing.T) {
	s, h, fb := newTest(t)
	id := prepare(t, h, s)
	s.mu.Lock()
	s.pending.ExpiresAt = time.Now().Add(-time.Second)
	s.mu.Unlock()
	rec := do(h, "POST", "/api/actions/"+id+"/run", map[string]string{"X-Adarve-Token": s.Token()}, `{"code":"`+fb.lastCode()+`"}`)
	if rec.Code != http.StatusGone || fb.ran() != 0 {
		t.Errorf("código caducado: %d %s", rec.Code, rec.Body)
	}
}

// Tras demasiados códigos erróneos la consola deja de aceptar cambios.
func TestActionLockout(t *testing.T) {
	s, h, fb := newTest(t)
	tok := map[string]string{"X-Adarve-Token": s.Token()}
	for i := 0; i < maxBadCodes; i += codeTries {
		id := prepare(t, h, s)
		for k := 0; k < codeTries; k++ {
			do(h, "POST", "/api/actions/"+id+"/run", tok, `{"code":"`+wrongCode(fb.lastCode())+`"}`)
		}
	}
	if rec := do(h, "POST", "/api/actions", tok, `{"kind":"harden","wave":1}`); rec.Code != http.StatusForbidden {
		t.Errorf("tras %d códigos erróneos: %d", maxBadCodes, rec.Code)
	}
	var st State
	_ = json.Unmarshal(do(h, "GET", "/api/state", tok).Body.Bytes(), &st)
	if st.Actions.Enabled || st.Actions.Reason == "" {
		t.Errorf("el estado debe explicar el bloqueo: %+v", st.Actions)
	}
}

func TestActionRefused(t *testing.T) {
	s, h, fb := newTest(t)
	tok := map[string]string{"X-Adarve-Token": s.Token()}
	body := `{"kind":"harden","wave":1}`
	if rec := do(h, "POST", "/api/actions", nil, body); rec.Code != http.StatusUnauthorized {
		t.Errorf("sin sesión: %d", rec.Code)
	}
	evil := map[string]string{"X-Adarve-Token": s.Token(), "Origin": "https://evil.example"}
	if rec := do(h, "POST", "/api/actions", evil, body); rec.Code != http.StatusForbidden {
		t.Errorf("desde otra web: %d", rec.Code)
	}
	if rec := do(h, "POST", "/api/actions", tok, `{"kind":"formatear"}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("tipo desconocido: %d", rec.Code)
	}
	if rec := do(h, "POST", "/api/actions", tok, `{"kind":"harden","ola":3}`); rec.Code != http.StatusBadRequest {
		t.Errorf("campo desconocido: %d", rec.Code)
	}
	if len(fb.codes) != 0 {
		t.Errorf("no debe salir ningún código: %v", fb.codes)
	}
	fb.disabled = "sin privilegios"
	if rec := do(h, "POST", "/api/actions", tok, body); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "sin privilegios") {
		t.Errorf("sin privilegios: %d %s", rec.Code, rec.Body)
	}
}

// Si un cambio toca el acceso remoto, la página tiene que confirmar que se
// puede entrar; si no, el cambio se deshace.
func TestConfirmRemote(t *testing.T) {
	for _, keep := range []bool{true, false} {
		s, h, fb := newTest(t)
		tok := map[string]string{"X-Adarve-Token": s.Token()}
		got := make(chan bool, 1)
		fb.run = func(ctx context.Context, hk RunHooks) (*JobResult, error) {
			hk.Event(JobEvent{Kind: "remote-phase"})
			got <- hk.Confirm(ctx, 5*time.Second)
			return &JobResult{Status: "applied"}, nil
		}
		rec := do(h, "POST", "/api/actions/"+prepare(t, h, s)+"/run", tok, `{"code":"`+fb.lastCode()+`"}`)
		var j Job
		_ = json.Unmarshal(rec.Body.Bytes(), &j)
		for end := time.Now().Add(5 * time.Second); j.Confirm == nil && time.Now().Before(end); time.Sleep(2 * time.Millisecond) {
			j = getJob(t, h, s, j.ID)
		}
		if j.Confirm == nil || time.Until(j.Confirm.Deadline) <= 0 {
			t.Fatalf("no pide confirmación: %+v", j)
		}
		// Un cambio en marcha no se deja a medias.
		if rec := do(h, "POST", "/api/jobs/"+j.ID+"/cancel", tok); rec.Code != http.StatusConflict {
			t.Errorf("cancelar un cambio: %d, quiero 409", rec.Code)
		}
		b, _ := json.Marshal(map[string]bool{"keep": keep})
		if rec := do(h, "POST", "/api/jobs/"+j.ID+"/confirm", tok, string(b)); rec.Code != 200 {
			t.Fatalf("confirmar: %d %s", rec.Code, rec.Body)
		}
		if g := <-got; g != keep {
			t.Errorf("confirmado = %v, quiero %v", g, keep)
		}
		if j := wait(t, h, s, rec); j.State != JobDone || len(j.Events) != 1 || j.Confirm != nil {
			t.Errorf("cambio: %+v", j)
		}
	}
}

// serve atiende de verdad. shut cierra la consola y espera a que termine.
func serve(t *testing.T, s *Server) (shut func()) {
	t.Helper()
	l, err := Listen(0)
	if err != nil {
		t.Skip("sin red de loopback:", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan error, 1)
	go func() { served <- s.Serve(ctx, l) }()
	res, err := http.Get("http://" + l.Addr().String() + "/")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	return func() {
		t.Helper()
		cancel()
		select {
		case err := <-served:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("la consola no se cierra")
		}
	}
}

// Cerrar la consola espera al cambio en marcha, que se entera por su contexto:
// acaba lo que hace y da por no confirmado el acceso remoto.
func TestServeWaitsForChange(t *testing.T) {
	s, h, fb := newTest(t)
	inRun, finished := make(chan struct{}), make(chan bool, 1)
	fb.run = func(ctx context.Context, hk RunHooks) (*JobResult, error) {
		close(inRun)
		keep := hk.Confirm(ctx, time.Minute)
		time.Sleep(50 * time.Millisecond) // lo que tarda en deshacerlo
		finished <- !keep && ctx.Err() != nil
		return &JobResult{Status: "applied"}, nil
	}
	shut := serve(t, s)
	if _, err := s.runAction(prepare(t, h, s), fb.lastCode()); err != nil {
		t.Fatal(err)
	}
	<-inRun
	shut()
	select {
	case ok := <-finished:
		if !ok {
			t.Error("el cambio debe saber que la consola se cierra y no quedar confirmado")
		}
	default:
		t.Error("la consola se ha cerrado con el cambio a medias")
	}
}

// Al cerrar no empieza ningún cambio más: ni el que esperaba a que se terminara
// de leer el equipo, ni uno cuya petición estaba en camino.
func TestNothingStartsAfterClosing(t *testing.T) {
	s, h, fb := newTest(t)
	shut := serve(t, s)
	id := prepare(t, h, s)
	if err := s.acquire(context.Background()); err != nil { // un plan que no acaba
		t.Fatal(err)
	}
	queued, err := s.runAction(id, fb.lastCode())
	if err != nil {
		t.Fatal(err)
	}
	shut()
	if j := queued.snapshot(); j.State != JobCancelled || fb.ran() != 0 {
		t.Errorf("en cola: %+v, ejecutado %d veces", j, fb.ran())
	}
	s.release()
	id = prepare(t, h, s)
	var he httpError
	if _, err := s.runAction(id, fb.lastCode()); !errors.As(err, &he) || he.code != http.StatusServiceUnavailable || fb.ran() != 0 {
		t.Errorf("pedido al cerrar: %v, ejecutado %d veces", err, fb.ran())
	}
}

// Con una ronda en marcha el cambio no empieza, pero su código sigue valiendo.
func TestCodeSurvivesConflict(t *testing.T) {
	s, h, fb := newTest(t)
	tok := map[string]string{"X-Adarve-Token": s.Token()}
	id := prepare(t, h, s)
	run := func() *httptest.ResponseRecorder {
		return do(h, "POST", "/api/actions/"+id+"/run", tok, `{"code":"`+fb.lastCode()+`"}`)
	}
	fb.block, fb.started = make(chan struct{}), make(chan struct{})
	round := do(h, "POST", "/api/scan", tok)
	<-fb.started
	if rec := run(); rec.Code != http.StatusConflict {
		t.Fatalf("con una ronda en marcha: %d %s", rec.Code, rec.Body)
	}
	close(fb.block)
	wait(t, h, s, round)
	if j := wait(t, h, s, run()); j.State != JobDone || fb.ran() != 1 {
		t.Errorf("después, con el mismo código: %+v", j)
	}
	if rec := run(); rec.Code != http.StatusGone {
		t.Errorf("ya gastado: %d", rec.Code)
	}
}

// Contar el resultado en la terminal puede quedarse esperando (en Windows,
// mientras haya texto seleccionado): la página ya tiene que saberlo.
func TestDoneAfterJobEnds(t *testing.T) {
	s, h, fb := newTest(t)
	told, unblock := make(chan string, 1), make(chan struct{})
	fb.run = func(context.Context, RunHooks) (*JobResult, error) {
		return &JobResult{Summary: "a medias"}, errors.New("ha fallado")
	}
	fb.done = func(res *JobResult, err error) {
		told <- res.Summary + ": " + err.Error()
		<-unblock
	}
	j, err := s.runAction(prepare(t, h, s), fb.lastCode())
	if err != nil {
		t.Fatal(err)
	}
	if got := <-told; got != "a medias: ha fallado" {
		t.Errorf("contado: %q", got)
	}
	if v := j.snapshot(); v.State != JobFailed || v.Error != "ha fallado" || v.Result.Summary != "a medias" {
		t.Errorf("la página no lo sabe todavía: %+v", v)
	}
	prepare(t, h, s) // el equipo ya se puede volver a leer
	close(unblock)
	<-j.ended
}

func TestProgressStep(t *testing.T) {
	j := &job{}
	step := func(p Progress, want string) {
		t.Helper()
		if j.progress(p); j.v.Step != want {
			t.Errorf("%+v: paso %q, quiero %q", p, j.v.Step, want)
		}
	}
	step(Progress{Done: 0, Total: 3, Title: "primero"}, "primero")
	step(Progress{Done: 1, Total: 3, Title: "primero"}, "primero")
	step(Progress{Done: 1, Total: 3, Title: "segundo"}, "segundo")
	step(Progress{Done: 0, Total: 3, Title: "tarde"}, "segundo")
}

func TestListenLoopback(t *testing.T) {
	l, err := Listen(0)
	if err != nil {
		t.Skip("sin red de loopback:", err)
	}
	defer l.Close()
	if !strings.HasPrefix(l.Addr().String(), "127.0.0.1:") {
		t.Errorf("escucha en %s, quiero solo 127.0.0.1", l.Addr())
	}
}
