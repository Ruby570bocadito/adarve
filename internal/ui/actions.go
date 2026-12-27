package ui

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"time"
)

// Cambios que se pueden pedir desde la consola (docs/adr/0012).
const (
	KindHarden          = "harden"
	KindRollback        = "rollback"
	KindSurfaceFix      = "surface-fix"
	KindExceptionAdd    = "exception-add"
	KindExceptionRemove = "exception-remove"
)

// ActionRequest es lo que pide la página. Solo elige qué se quiere hacer: el
// plan lo calcula el servidor y es lo único que se ejecuta después.
type ActionRequest struct {
	Kind string `json:"kind"`
	// harden: la ola máxima, o unos controles concretos.
	Wave  int      `json:"wave,omitempty"`
	Rules []string `json:"rules,omitempty"`
	// surface-fix: los hallazgos.
	Findings []string `json:"findings,omitempty"`
	// Remote incluye lo que puede cortar el acceso remoto (SSH, RDP).
	Remote bool `json:"remote,omitempty"`
	// rollback: el cambio que se deshace.
	Change string `json:"change,omitempty"`
	// Excepciones. Al retirar una, Hosts son los equipos para los que vale:
	// puede haber otra del mismo control.
	Rule     string   `json:"rule,omitempty"`
	Reason   string   `json:"reason,omitempty"`
	Owner    string   `json:"owner,omitempty"`
	Expires  string   `json:"expires,omitempty"`
	Hosts    []string `json:"hosts,omitempty"`
	OnlyHost bool     `json:"only_host,omitempty"`
}

// ActionItem es una línea del plan: un control o un valor, y qué se hace.
type ActionItem struct {
	ID       string   `json:"id,omitempty"`
	Title    string   `json:"title"`
	Severity string   `json:"severity,omitempty"`
	Steps    []string `json:"steps,omitempty"`
	Remote   bool     `json:"remote,omitempty"`
	Reboot   bool     `json:"reboot,omitempty"`
}

// Prepared es un cambio calculado y listo para ejecutarse tal cual.
type Prepared struct {
	Kind string `json:"kind"`
	// Title dice qué se va a hacer («Aplicar 9 cambios en web-01»).
	Title    string       `json:"title"`
	Items    []ActionItem `json:"items"`
	Warnings []string     `json:"warnings,omitempty"`
	// Remote: puede cortar el acceso remoto, así que pedirá confirmar que se
	// sigue pudiendo entrar.
	Remote bool `json:"remote,omitempty"`
	// Run lo ejecuta. No recibe nada de la página: solo hace lo que se enseñó.
	// Si se cierra la consola se cancela su contexto: acaba lo que está
	// aplicando y no empieza nada más.
	Run func(context.Context, RunHooks) (*JobResult, error) `json:"-"`
	// Done (opcional) cuenta el resultado fuera de la página. Se llama con el
	// trabajo ya terminado: escribir en una terminal puede quedarse esperando
	// (en Windows, mientras haya texto seleccionado).
	Done func(*JobResult, error) `json:"-"`
}

// RunHooks conecta la ejecución de un cambio con la página.
type RunHooks struct {
	Event    func(JobEvent)
	Progress func(Progress)
	// Confirm pregunta si el acceso remoto sigue funcionando y espera como
	// mucho timeout.
	Confirm func(ctx context.Context, timeout time.Duration) bool
}

// Action es un cambio preparado que espera el código de la terminal.
type Action struct {
	ID string `json:"id"`
	*Prepared
	ExpiresAt time.Time `json:"expires_at"`
	// Demo es el código cuando no hay una terminal de verdad (scripts/demo).
	Demo string `json:"demo_code,omitempty"`

	code string
	left int
}

const (
	// actionTTL es lo que vale el código de un cambio preparado.
	actionTTL = 5 * time.Minute
	// codeTries son los intentos por cambio y maxBadCodes los de toda la
	// sesión: después, la consola se queda en solo lectura.
	codeTries   = 3
	maxBadCodes = 9
)

// Refuse es el error de algo que no se puede hacer, con la explicación para
// quien lo ha pedido en la consola.
func Refuse(format string, args ...any) error {
	return httpError{http.StatusUnprocessableEntity, fmt.Sprintf(format, args...)}
}

// NotFound es el error de algo que ya no existe.
func NotFound(format string, args ...any) error {
	return httpError{http.StatusNotFound, fmt.Sprintf(format, args...)}
}

// Actions dice si desde esta consola se pueden aplicar cambios.
type Actions struct {
	Enabled bool `json:"enabled"`
	// Reason explica por qué no y qué hacer.
	Reason string `json:"reason,omitempty"`
}

// actions junta lo que dice el backend con el bloqueo por códigos erróneos.
func (s *Server) actions() Actions {
	s.mu.Lock()
	bad := s.badCodes
	s.mu.Unlock()
	if bad >= maxBadCodes {
		return Actions{Reason: "Demasiados códigos erróneos. Cierra la consola en la terminal y vuelve a abrirla."}
	}
	return s.backend.State().Actions
}

// newCode es el código de seis cifras que autoriza un cambio.
func newCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n), nil
}

// prepareAction calcula el cambio, lo guarda y enseña el código en la
// terminal. Solo hay un cambio pendiente: preparar otro anula el anterior.
func (s *Server) prepareAction(ctx context.Context, req ActionRequest) (*Action, error) {
	if a := s.actions(); !a.Enabled {
		return nil, httpError{http.StatusForbidden, a.Reason}
	}
	if err := s.acquire(ctx); err != nil {
		return nil, err
	}
	p, err := s.backend.Prepare(ctx, req)
	s.release()
	if err != nil {
		return nil, err
	}
	if p == nil || p.Run == nil {
		return nil, httpError{http.StatusUnprocessableEntity, "no hay nada que cambiar"}
	}
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return nil, err
	}
	code, err := newCode()
	if err != nil {
		return nil, err
	}
	a := &Action{ID: hex.EncodeToString(id), Prepared: p, ExpiresAt: time.Now().Add(actionTTL).UTC(), code: code, left: codeTries}
	if a.Demo, err = s.backend.Authorize(p, code); err != nil {
		return nil, fmt.Errorf("no se pudo enseñar el código en la terminal: %w", err)
	}
	s.mu.Lock()
	s.pending = a
	s.mu.Unlock()
	return a, nil
}

// useAction gasta el cambio preparado si el código es el de la terminal.
func (s *Server) useAction(id, code string) (*Action, error) {
	code = strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1 // se enseña como «482 913»: los espacios no cuentan
	}, code)
	s.mu.Lock()
	defer s.mu.Unlock()
	a := s.pending
	if a == nil || subtle.ConstantTimeCompare([]byte(a.ID), []byte(id)) != 1 {
		return nil, httpError{http.StatusGone, "ese cambio ya no está pendiente: prepáralo otra vez"}
	}
	if time.Now().After(a.ExpiresAt) {
		s.pending = nil
		return nil, httpError{http.StatusGone, "el código ha caducado: prepara el cambio otra vez"}
	}
	if subtle.ConstantTimeCompare([]byte(a.code), []byte(code)) != 1 {
		a.left--
		s.badCodes++
		if a.left <= 0 || s.badCodes >= maxBadCodes {
			s.pending = nil
			return nil, httpError{http.StatusGone, "código incorrecto demasiadas veces: prepara el cambio otra vez"}
		}
		left := "quedan 2 intentos"
		if a.left == 1 {
			left = "queda 1 intento"
		}
		return nil, httpError{http.StatusForbidden, "ese no es el código de la terminal: " + left}
	}
	s.pending = nil
	return a, nil
}

// dropAction anula el cambio preparado (la página cerró el diálogo).
func (s *Server) dropAction(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pending != nil && s.pending.ID == id {
		s.pending = nil
	}
}

// runAction autoriza el cambio con su código y lo ejecuta como trabajo.
func (s *Server) runAction(id, code string) (*job, error) {
	if a := s.actions(); !a.Enabled {
		return nil, httpError{http.StatusForbidden, a.Reason}
	}
	a, err := s.useAction(id, code)
	if err != nil {
		return nil, err
	}
	j, err := s.startJob(task{kind: a.Kind, title: a.Title, done: a.Done, run: func(ctx context.Context, j *job) (*JobResult, error) {
		return a.Run(ctx, RunHooks{Event: j.event, Progress: j.progress, Confirm: j.waitConfirm})
	}})
	if err != nil {
		// No ha empezado, por ejemplo por una ronda en marcha: el código sigue
		// valiendo.
		s.mu.Lock()
		if s.pending == nil {
			s.pending = a
		}
		s.mu.Unlock()
	}
	return j, err
}
