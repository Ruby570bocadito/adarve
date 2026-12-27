// El controlador: guarda el estado, pide los datos y hace lo que se pide
// desde las vistas. No toca la página, así que se prueba sin navegador.

import { ApiError } from './api.js';
import { parse, href } from './router.js';
import { latest, historyModel, rounds, running } from './select.js';
import { dateTime } from './format.js';

/** Un dato que viene del servidor. Al recargar conserva el último bueno. */
const resource = (over = {}) => ({ status: 'idle', data: null, error: '', at: 0, ...over });

const PATHS = { state: 'state', reports: 'reports', plan: 'plan', surface: 'surface', changes: 'changes', exceptions: 'exceptions', schedule: 'schedule' };

/** Lo que necesita cada pantalla además de la ronda. */
const NEEDS = {
  resumen: ['surface', 'exceptions'],
  controles: ['plan', 'exceptions'],
  plan: ['plan'],
  exposicion: ['surface'],
  historial: ['changes', 'schedule'],
  excepciones: ['exceptions'],
};

export const initialState = (now, hash = '') => ({
  now, route: parse(hash), offline: '',
  state: resource(), reports: resource(), report: resource(), reportId: '', viewing: '',
  plan: resource(), surface: resource(), changes: resource(), exceptions: resource(), schedule: resource(),
  compare: resource({ key: '' }), details: {},
  choice: { wave: 1, remote: false, set: {} },
  job: null, lost: '', dialog: null, notice: null, announce: '', menu: false,
  ui: {}, // lo que solo importa a quien dibuja: qué se señala, qué está desplegado
});

export function createApp({ api, onChange, now = () => Date.now(), sleep = (ms) => new Promise((ok) => setTimeout(ok, ms)), hash = '', navigate = () => {}, copy = async () => {} }) {
  let s = initialState(now(), hash);
  const turn = {}; // la última petición de cada dato: las respuestas atrasadas se ignoran
  let polling = '';

  function set(patch) {
    s = { ...s, ...patch, now: now() };
    onChange(s);
  }
  const say = (announce) => set({ announce });

  function failed(e) {
    if (e instanceof ApiError && (e.status === 0 || e.status === 401)) set({ offline: e.message });
    return e.message;
  }

  async function load(name, { path = PATHS[name], force = false, extra = {} } = {}) {
    if (!force && (s[name].status === 'loading' || s[name].status === 'ready')) return s[name].data;
    const n = (turn[name] = (turn[name] ?? 0) + 1);
    set({ [name]: { ...s[name], ...extra, status: 'loading', error: '' } });
    try {
      const data = await api.get(path);
      if (turn[name] !== n) return s[name].data;
      set({ [name]: { ...s[name], status: 'ready', data, at: now() }, offline: '' });
      return data;
    } catch (e) {
      if (turn[name] === n) set({ [name]: { ...s[name], status: 'error', error: failed(e) } });
      return null;
    }
  }

  /**
   * Trae una ronda (la última, si no se dice cuál) y la enseña cuando llega: lo
   * que hay en pantalla y la ronda que se dice que es cambian a la vez.
   */
  async function loadReport(id = latest(s)?.id) {
    if (!id) return;
    const viewing = () => (id === latest(s)?.id ? '' : id);
    if (id === s.reportId && s.report.status === 'ready') return set({ viewing: viewing() });
    const n = (turn.report = (turn.report ?? 0) + 1);
    set({ report: { ...s.report, status: 'loading', error: '' } });
    try {
      const data = await api.get('reports/' + id);
      if (turn.report === n) set({ reportId: id, viewing: viewing(), report: resource({ status: 'ready', data, at: now() }), offline: '' });
    } catch (e) {
      if (turn.report !== n) return;
      const error = failed(e);
      if (!s.report.data) return set({ reportId: id, viewing: viewing(), report: { ...s.report, status: 'error', error } });
      // Sigue a la vista la que había.
      const at = rounds(s).find((r) => r.id === id)?.finished_at;
      set({ viewing: s.reportId === latest(s)?.id ? '' : s.reportId, report: { ...s.report, status: 'ready' },
        notice: { kind: 'error', text: `No se ha podido abrir la ronda del ${dateTime(at)}: ${error}` } });
    }
  }

  /** Carga lo que falta para la pantalla actual. */
  async function need() {
    const wants = NEEDS[s.route.view].map((name) => load(name));
    if (s.route.view === 'historial') wants.push(loadCompare(), loadDetail(s.route.params.cambio));
    await Promise.all(wants);
  }

  async function loadCompare() {
    const { from, to } = historyModel(s);
    if (!from || !to) return;
    const key = `${from.id}|${to.id}`;
    if (s.compare.key === key && s.compare.status !== 'error') return;
    await load('compare', { path: `compare?from=${encodeURIComponent(from.id)}&to=${encodeURIComponent(to.id)}`, force: true, extra: { key, data: null } });
  }

  async function loadDetail(id) {
    if (!id || s.details[id]?.data) return;
    set({ details: { ...s.details, [id]: resource({ status: 'loading' }) } });
    try {
      const data = await api.get('changes/' + encodeURIComponent(id));
      set({ details: { ...s.details, [id]: resource({ status: 'ready', data }) } });
    } catch (e) {
      set({ details: { ...s.details, [id]: resource({ status: 'error', error: failed(e) }) } });
    }
  }

  /** Después de una ronda o de un cambio, se vuelve a leer todo lo que ya se había leído. */
  async function refresh(id) {
    await load('reports', { force: true });
    await Promise.all([
      loadReport(id || latest(s)?.id),
      ...['plan', 'surface', 'changes', 'exceptions', 'schedule'].filter((n) => s[n].status !== 'idle').map((n) => load(n, { force: true })),
    ]);
    await need();
  }

  /** Lo que no ha pedido esta página: la ronda diaria, la de otra pestaña o la de la terminal. */
  async function sync() {
    if (running(s) || s.dialog || s.offline || s.reports.status !== 'ready') return;
    const was = latest(s)?.id;
    try {
      const live = (await api.get('jobs')).find((j) => j.state === 'running');
      if (live) return await follow(live);
    } catch (e) {
      failed(e);
      return;
    }
    await load('reports', { force: true });
    if (latest(s)?.id === was) return;
    await refresh(s.viewing);
    say('Hay una ronda nueva.');
  }

  // ---- Trabajos ----------------------------------------------------------

  async function follow(job) {
    set({ job, lost: '' });
    if (job.state !== 'running') return finished(job);
    if (polling === job.id) return;
    polling = job.id;
    let misses = 0;
    while (polling === job.id) {
      await sleep(s.job?.confirm ? 1000 : 300);
      let j;
      try {
        j = await api.get('jobs/' + job.id);
        misses = 0;
        if (s.offline) set({ offline: '' });
      } catch (e) {
        // El cambio puede haber cortado justo esta conexión: mientras se espera
        // la confirmación se insiste, por si vuelve a tiempo de contestar.
        const asked = s.job.confirm;
        const waiting = asked && now() < Date.parse(asked.deadline);
        if (e.status !== 404 && e.status !== 401 && (++misses <= 5 || waiting)) {
          if (asked && misses > 1) failed(e);
          continue;
        }
        polling = '';
        const error = failed(e);
        set({ job: null, lost: job.id, offline: asked ? 'Se ha perdido la conexión sin confirmar el acceso remoto, así que lo que lo tocaba se deshace solo. Cuando vuelvas a llegar a este equipo, reinténtalo para ver cómo ha quedado.' : error });
        return;
      }
      set({ job: j });
      if (j.state !== 'running') {
        polling = '';
        await finished(j);
      }
    }
  }

  async function finished(j) {
    set({ details: {}, choice: { ...s.choice, set: {} } });
    say(j.state === 'failed' ? `Ha fallado: ${j.error}` : j.state === 'cancelled' ? 'Ronda cancelada.' : j.kind === 'scan' ? 'Ronda terminada.' : j.result?.summary || 'Cambio terminado.');
    await refresh(j.result?.report_id || s.viewing);
  }

  async function scan(profile = '') {
    if (s.job?.state === 'running') return;
    set({ notice: null });
    try {
      const job = await api.post('scan', profile ? { profile } : {});
      say('Ronda en marcha.');
      await follow(job);
    } catch (e) {
      set({ notice: { kind: 'error', text: 'No se ha podido empezar la ronda: ' + failed(e) } });
    }
  }

  // ---- Cambios -----------------------------------------------------------

  let asked = 0;

  /** Pide al servidor el plan exacto de un cambio y enseña lo que hará. */
  async function prepare(request, back = null) {
    const n = ++asked;
    drop();
    set({ dialog: { kind: 'authorize', request, back, status: 'loading', action: null, code: '', error: '' } });
    try {
      const action = await api.post('actions', request);
      if (n !== asked) {
        api.del('actions/' + action.id).catch(() => {});
        return;
      }
      set({ dialog: { ...s.dialog, status: 'ready', action } });
    } catch (e) {
      if (n !== asked) return;
      const error = failed(e);
      // Un formulario con un dato que no vale vuelve a mostrarse, con lo escrito.
      set({ dialog: back ? { ...back, error } : { ...s.dialog, status: 'error', error } });
    }
  }

  function drop() {
    const id = s.dialog?.action?.id;
    if (id && s.dialog.status !== 'sent') api.del('actions/' + id).catch(() => {});
  }

  async function authorize() {
    const d = s.dialog;
    if (d?.kind !== 'authorize' || d.status !== 'ready') return;
    const code = d.code.replace(/\D/g, '');
    if (code.length !== 6) {
      set({ dialog: { ...d, error: 'El código tiene seis cifras.' } });
      return;
    }
    set({ dialog: { ...d, status: 'sending', error: '' } });
    try {
      const job = await api.post(`actions/${d.action.id}/run`, { code });
      asked++;
      set({ dialog: null });
      say('Autorizado: ' + job.title);
      await follow(job);
    } catch (e) {
      const error = failed(e);
      // Con una ronda en marcha (409) no se ha gastado: vale el mismo código un poco después.
      const again = e.status === 403 || e.status === 409;
      set({ dialog: { ...d, code: e.status === 409 ? d.code : '', status: again ? 'ready' : 'expired', error } });
      if (e.status === 403) load('state', { force: true }); // puede haberse bloqueado por códigos erróneos
    }
  }

  function closeDialog() {
    if (s.dialog?.status === 'sending') return;
    asked++;
    drop();
    set({ dialog: null });
  }

  const actions = {
    go: (view, params) => navigate(href(view, params)),
    /** Cambia los filtros de la dirección sin llenar el historial del navegador. */
    params: (patch) => navigate(href(s.route.view, { ...s.route.params, ...patch }), true),
    menu: (menu) => set({ menu }),
    ui: (patch) => set({ ui: { ...s.ui, ...patch } }),
    scan,
    cancel: async () => {
      if (!s.job) return;
      try {
        await api.post(`jobs/${s.job.id}/cancel`);
      } catch (e) {
        set({ notice: { kind: 'error', text: failed(e) } });
      }
    },
    confirm: async (keep) => {
      if (!s.job) return;
      try {
        set({ job: await api.post(`jobs/${s.job.id}/confirm`, { keep }) });
      } catch (e) {
        set({ notice: { kind: 'error', text: failed(e) } });
      }
    },
    closeJob: () => s.job?.state !== 'running' && set({ job: null }),
    closeNotice: () => set({ notice: null }),
    /** Pone a la vista una ronda guardada; sin decir cuál, la última. */
    look: (id) => loadReport(id || undefined),
    reload: (name) => (name === 'report' ? loadReport(s.reportId) : name === 'compare' ? loadCompare() : load(name, { force: true })),
    retry: () => start(),
    choose: {
      wave: (wave) => set({ choice: { ...s.choice, wave, set: {} } }),
      remote: (remote) => set({ choice: { ...s.choice, remote, set: {} } }),
      toggle: (id, on) => set({ choice: { ...s.choice, set: { ...s.choice.set, [id]: on } } }),
    },
    repair: (ids, remote) => prepare({ kind: 'harden', rules: ids, remote }),
    undo: (change) => prepare({ kind: 'rollback', change }),
    limit: (findings, remote) => prepare({ kind: 'surface-fix', findings, remote }),
    /** Retira la excepción de esos equipos exactos: puede haber otra del mismo control. */
    unexcept: (rule, hosts = []) => prepare({ kind: 'exception-remove', rule, hosts }),
    except: (rule = '') => set({ dialog: { kind: 'exception', rule, reason: '', owner: '', expires: '90d', onlyHost: true, error: '' } }),
    dialog: (patch) => s.dialog && set({ dialog: { ...s.dialog, ...patch } }),
    submitException: () => {
      const d = s.dialog;
      if (!d.rule) return set({ dialog: { ...d, error: 'Elige el control.' } });
      if (d.reason.trim().length < 10) return set({ dialog: { ...d, error: 'Explica por qué se acepta, con 10 caracteres al menos: dentro de unos meses nadie se acordará.' } });
      return prepare({ kind: 'exception-add', rule: d.rule, reason: d.reason.trim(), owner: d.owner.trim(), expires: d.expires, only_host: d.onlyHost }, { ...d, error: '' });
    },
    again: () => s.dialog && prepare(s.dialog.request, s.dialog.back),
    authorize,
    closeDialog,
    copy: async (text, what = 'Copiado') => {
      try {
        await copy(text);
        say(what);
        return true;
      } catch {
        set({ notice: { kind: 'error', text: 'El navegador no deja copiar: selecciona el texto y cópialo a mano.' } });
        return false;
      }
    },
  };

  async function start() {
    set({ offline: '', notice: null });
    const again = s.state.status !== 'idle';
    // Antes que las rondas: si una acaba entre medias, o se la sigue o ya está en la lista.
    const jobs = await api.get('jobs').catch(() => null);
    await Promise.all([load('state', { force: again }), load('reports', { force: again })]);
    await loadReport(s.viewing || latest(s)?.id);
    const live = jobs?.find((j) => j.state === 'running' || j.id === s.lost);
    await Promise.all([need(), live ? follow(live) : null]);
  }

  return {
    actions, start,
    get state() {
      return s;
    },
    /** La dirección ha cambiado. */
    route(next) {
      const route = parse(next);
      set({ route, menu: false });
      return need();
    },
    /** Pasa el tiempo: «hace 3 min», cuentas atrás. */
    tick: () => set({}),
    sync,
  };
}
