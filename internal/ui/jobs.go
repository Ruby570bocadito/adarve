package ui

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"maps"
	"net/http"
	"slices"
	"sync"
	"time"
)

// Estados de un trabajo.
const (
	JobRunning   = "running"
	JobDone      = "done"
	JobFailed    = "failed"
	JobCancelled = "cancelled"
)

// KindScan es el trabajo de una ronda. Los demás son los de las acciones.
const KindScan = "scan"

// Job es algo que tarda: una ronda o un cambio. La página pregunta por su
// estado mientras dura. No depende de la pestaña que lo lanzó: si se cierra,
// el trabajo sigue y otra pestaña lo encuentra en GET /api/jobs.
type Job struct {
	ID        string     `json:"id"`
	Kind      string     `json:"kind"`
	Title     string     `json:"title,omitempty"`
	State     string     `json:"state"`
	StartedAt time.Time  `json:"started_at"`
	EndedAt   *time.Time `json:"ended_at,omitempty"`
	// Cancellable indica si se puede dejar a medias: una ronda sí (solo lee),
	// un cambio no.
	Cancellable bool `json:"cancellable,omitempty"`
	Done        int  `json:"done"`
	Total       int  `json:"total"`
	// Step es lo último que se ha mirado y Checked, el estado de cada control
	// ya evaluado: la página los pinta según llegan.
	Step    string            `json:"step,omitempty"`
	Checked map[string]string `json:"checked,omitempty"`
	Events  []JobEvent        `json:"events"`
	// Confirm está mientras se espera a que alguien confirme que el acceso
	// remoto sigue funcionando.
	Confirm *Confirm   `json:"confirm,omitempty"`
	Error   string     `json:"error,omitempty"`
	Result  *JobResult `json:"result,omitempty"`
}

// JobEvent es un paso de un cambio: un control aplicado, revertido…
type JobEvent struct {
	At      time.Time `json:"at"`
	Kind    string    `json:"kind"`
	ID      string    `json:"id,omitempty"`
	Title   string    `json:"title,omitempty"`
	Message string    `json:"message,omitempty"`
}

// Confirm es la espera de la confirmación del acceso remoto.
type Confirm struct {
	Deadline time.Time `json:"deadline"`
}

// JobResult es en qué quedó un trabajo.
type JobResult struct {
	// ReportID es la ronda que se hizo (o la que se hizo después del cambio).
	ReportID string `json:"report_id,omitempty"`
	// ChangeID es la instantánea del cambio, con la que se deshace.
	ChangeID string `json:"change_id,omitempty"`
	// Status es el del cambio: applied, partial, failed, rolled-back, nothing…
	Status      string `json:"status,omitempty"`
	Summary     string `json:"summary,omitempty"`
	ScoreBefore *int   `json:"score_before,omitempty"`
	ScoreAfter  *int   `json:"score_after,omitempty"`
	Reboot      bool   `json:"reboot,omitempty"`
}

// job es un trabajo en marcha o terminado.
type job struct {
	mu     sync.Mutex
	v      Job
	cancel context.CancelFunc
	answer chan bool
	ended  chan struct{}
}

func (j *job) snapshot() Job {
	j.mu.Lock()
	defer j.mu.Unlock()
	v := j.v
	v.Events = slices.Clone(j.v.Events)
	if v.Events == nil {
		v.Events = []JobEvent{}
	}
	v.Checked = maps.Clone(j.v.Checked)
	return v
}

func (j *job) update(fn func(*Job)) {
	j.mu.Lock()
	defer j.mu.Unlock()
	fn(&j.v)
}

func (j *job) event(e JobEvent) {
	if e.At.IsZero() {
		e.At = time.Now().UTC()
	}
	j.update(func(v *Job) { v.Events = append(v.Events, e) })
}

// Progress es cómo avanza un trabajo: el control que se acaba de mirar o de
// aplicar.
type Progress struct {
	Done, Total       int
	ID, Title, Status string
}

func (j *job) progress(p Progress) {
	j.update(func(v *Job) {
		// Las reglas se evalúan en paralelo: un aviso puede llegar tarde. Con
		// los mismos hechos, es un cambio que empieza con el siguiente.
		if p.Done >= v.Done {
			v.Done, v.Step = p.Done, p.Title
		}
		v.Total = p.Total
		if p.ID != "" && p.Status != "" {
			if v.Checked == nil {
				v.Checked = map[string]string{}
			}
			v.Checked[p.ID] = p.Status
		}
	})
}

// waitConfirm espera a que la página confirme el acceso remoto. Sin
// respuesta antes del plazo, no se confirma y el cambio se deshace.
func (j *job) waitConfirm(ctx context.Context, timeout time.Duration) bool {
	j.update(func(v *Job) { v.Confirm = &Confirm{Deadline: time.Now().Add(timeout).UTC()} })
	defer j.update(func(v *Job) { v.Confirm = nil })
	t := time.NewTimer(timeout)
	defer t.Stop()
	select {
	case keep := <-j.answer:
		return keep
	case <-t.C:
	case <-ctx.Done():
	}
	return false
}

// maxJobs son los trabajos terminados que se recuerdan.
const maxJobs = 12

// task es lo que hace un trabajo.
type task struct {
	kind, title string
	// cancellable: se puede dejar a medias, porque solo lee. Lo demás se
	// cancela solo al cerrar la consola, y run decide dónde parar.
	cancellable bool
	run         func(context.Context, *job) (*JobResult, error)
	// done (opcional) se llama con el trabajo ya terminado.
	done func(*JobResult, error)
}

// startJob lanza t. Solo hay un trabajo a la vez: con otro en marcha responde
// 409. Al cerrar la consola se cancela su contexto y, si es un cambio, se
// espera a que termine (Serve).
func (s *Server) startJob(t task) (*job, error) {
	id := make([]byte, 8)
	if _, err := rand.Read(id); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(s.baseContext())
	if t.cancellable {
		cancel()
		ctx, cancel = context.WithTimeout(s.baseContext(), scanTimeout)
	}
	j := &job{cancel: cancel, answer: make(chan bool, 1), ended: make(chan struct{}),
		v: Job{ID: hex.EncodeToString(id), Kind: t.kind, Title: t.title, State: JobRunning, StartedAt: time.Now().UTC(), Cancellable: t.cancellable}}

	s.mu.Lock()
	// Con el bloqueo: lo que no se rechace aquí lo ve waitChanges.
	if ctx.Err() != nil {
		s.mu.Unlock()
		cancel()
		return nil, httpError{http.StatusServiceUnavailable, "la consola se está cerrando"}
	}
	if n := len(s.jobs); n > 0 {
		if last := s.jobs[n-1].snapshot(); last.State == JobRunning {
			s.mu.Unlock()
			cancel()
			msg := "hay un cambio en curso: espera a que termine"
			if last.Kind == KindScan {
				msg = "ya hay una ronda en curso"
			}
			return nil, httpError{http.StatusConflict, msg}
		}
	}
	s.jobs = append(s.jobs, j)
	if len(s.jobs) > maxJobs {
		s.jobs = slices.Clone(s.jobs[len(s.jobs)-maxJobs:])
	}
	s.mu.Unlock()

	go func() {
		defer close(j.ended)
		defer cancel()
		var res *JobResult
		// Un plan o un análisis de superficie en curso termina antes. Si
		// mientras tanto se cierra la consola, no se empieza.
		err := s.acquire(ctx)
		if err == nil {
			if err = ctx.Err(); err == nil {
				res, err = t.run(ctx, j)
			}
			s.release()
		}
		if errors.Is(err, context.Canceled) {
			err = errCancelled
		}
		now := time.Now().UTC()
		j.update(func(v *Job) {
			v.EndedAt, v.Result, v.Confirm = &now, res, nil
			switch {
			case err == nil:
				v.State = JobDone
			case err == errCancelled:
				v.State, v.Error = JobCancelled, err.Error()
			default:
				v.State, v.Error = JobFailed, err.Error()
			}
		})
		if t.done != nil {
			t.done(res, err)
		}
	}()
	return j, nil
}

var errCancelled = errors.New("cancelado: no se ha cambiado ni guardado nada")

func (s *Server) job(id string) (*job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, j := range s.jobs {
		if j.v.ID == id { // el ID no cambia: no hace falta el bloqueo del trabajo
			return j, nil
		}
	}
	return nil, httpError{http.StatusNotFound, "no existe ese trabajo"}
}

// jobList son los trabajos, del más reciente al más antiguo.
func (s *Server) jobList() []Job {
	s.mu.Lock()
	js := slices.Clone(s.jobs)
	s.mu.Unlock()
	out := make([]Job, 0, len(js))
	for i := len(js) - 1; i >= 0; i-- {
		out = append(out, js[i].snapshot())
	}
	return out
}

// waitChanges espera a que termine el cambio en curso, si lo hay: cerrar la
// consola no puede dejar un cambio a medias. Con el contexto ya cancelado, el
// cambio acaba el control que está aplicando y no empieza ninguno más; si
// esperaba la confirmación del acceso remoto, lo da por no confirmado y lo
// deshace.
func (s *Server) waitChanges(waiting func(title string)) {
	s.mu.Lock()
	js := slices.Clone(s.jobs)
	s.mu.Unlock()
	for _, j := range js {
		v := j.snapshot()
		if v.State != JobRunning || v.Cancellable {
			continue
		}
		if waiting != nil {
			waiting(v.Title)
		}
		<-j.ended
	}
}
