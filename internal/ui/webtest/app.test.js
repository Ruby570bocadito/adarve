import { test } from 'node:test';
import assert from 'node:assert/strict';
import { ApiError, createApi } from '../web/core/api.js';
import { createApp } from '../web/core/app.js';
import { modalProps } from '../web/core/modal.js';
import { openSession } from '../web/core/session.js';
import { banners, categories, exceptionsModel, exposureModel, headline, historyModel, isLatest, jobModel, noRound, overviewModel, planModel, shellModel } from '../web/core/select.js';

const NOW = Date.parse('2026-12-23T10:00:00Z');
const MODEL = {
  severities: [{ id: 'critical', weight: 10 }, { id: 'high', weight: 5 }, { id: 'medium', weight: 3 }, { id: 'low', weight: 1 }],
  grades: [{ min: 90, grade: 'A' }, { min: 60, grade: 'D' }, { min: 0, grade: 'F' }],
  risks: [{ id: 'none', wave: 1 }, { id: 'low', wave: 1 }, { id: 'medium', wave: 2 }, { id: 'high', wave: 3 }],
};
const rule = (id, severity, risk, extra = {}) => ({ id, title: 'Control ' + id, category: 'Red', severity, references: {},
  remediation: { summary: 'x', breaking_risk: risk, actions: [{ type: 'sysctl.set' }], ...extra } });
const report = (fails) => {
  const rules = [rule('A', 'high', 'none'), rule('B', 'medium', 'medium', { safety: 'remote-access' }), rule('C', 'low', 'none', { actions: [] })];
  const results = rules.map((r) => ({ rule: r, status: fails.includes(r.id) ? 'fail' : 'pass' }));
  return { profile: { id: 'p', name: 'Perfil' }, finished_at: '2026-12-23T09:00:00Z', results, score: { value: 50, grade: 'F', scored: true, passed: 3 - fails.length, failed: fails.length, by_category: [] } };
};
const meta = (id, at, value) => ({ id, finished_at: at, hostname: 'h', profile: 'p', score: { value, grade: 'F', scored: true } });

/** Un servidor de mentira: routes['GET state'] es una respuesta, una función o un error. */
function fake(over = {}) {
  const calls = [];
  const routes = {
    'GET state': { hostname: 'h', family: 'linux', is_admin: true, actions: { enabled: true }, model: MODEL, profiles: [] },
    'GET reports': [meta('r1', '2026-12-22T09:00:00Z', 40), meta('r2', '2026-12-23T09:00:00Z', 50)],
    'GET reports/r1': report(['A', 'B', 'C']), 'GET reports/r2': report(['A', 'B', 'C']),
    'GET jobs': [], 'GET surface': { ports: [], findings: [], score: 100, grade: 'A' }, 'GET exceptions': [], 'GET changes': [], 'GET schedule': { status: {}, runs: [] },
    'GET plan': [{ rule_id: 'A', title: 'A', severity: 'high', status: 'planned', wave: 1 }, { rule_id: 'B', title: 'B', severity: 'medium', status: 'planned', wave: 2, remote: true },
      { rule_id: 'C', title: 'C', severity: 'low', status: 'manual', wave: 1 }],
    ...over,
  };
  const call = async (method, path, body) => {
    const key = `${method} ${path}`;
    calls.push(body ? [key, body] : [key]);
    const r = typeof routes[key] === 'function' ? await routes[key](body) : routes[key];
    if (r instanceof Error) throw r;
    if (r === undefined) throw new ApiError(404, 'no existe ' + key);
    return r;
  };
  return { routes, calls, count: (key) => calls.filter((c) => c[0] === key).length,
    api: { get: (p) => call('GET', p), post: (p, b) => call('POST', p, b), del: (p) => call('DELETE', p) } };
}
function open(server, hash = '', over = {}) {
  const moves = [];
  const app = createApp({ api: server.api, onChange: () => {}, now: () => NOW, sleep: async () => {}, hash, navigate: (to) => moves.push(to), ...over });
  return { app, moves, get s() { return app.state; } };
}

test('al abrir pide el equipo, las rondas y la última, y solo lo que hace falta', async () => {
  const server = fake();
  const c = open(server);
  await c.app.start();
  assert.equal(c.s.reportId, 'r2');
  assert.equal(overviewModel(c.s).delta.value, 10);
  assert.equal(server.count('GET plan'), 0, 'el plan lee el equipo: solo cuando se abre');
  await c.app.route('#/plan');
  assert.equal(server.count('GET plan'), 1);
  await c.app.route('#/resumen');
  await c.app.route('#/plan');
  assert.equal(server.count('GET plan'), 1, 'no se repite');
});

test('un fallo se queda en su apartado, conserva lo último y se puede reintentar', async () => {
  const server = fake({ 'GET surface': new ApiError(500, 'no se pudo leer ss') });
  const c = open(server);
  await c.app.start();
  assert.equal(c.s.surface.status, 'error');
  assert.equal(c.s.surface.error, 'no se pudo leer ss');
  assert.ok(overviewModel(c.s).report, 'el resto de la pantalla sigue');
  server.routes['GET surface'] = { ports: [], findings: [], score: 90 };
  await c.app.actions.reload('surface');
  assert.equal(c.s.surface.data.score, 90);
  server.routes['GET surface'] = new ApiError(500, 'otra vez');
  await c.app.actions.reload('surface');
  assert.equal(c.s.surface.data.score, 90, 'lo último bueno sigue a la vista');
});

test('lo que hace el firewall lo dice el servidor, y sin leerlo no se da nada por cerrado', async () => {
  const port = (firewall) => ({ port: 22, proto: 'tcp', scope: 'network', process: 'sshd', firewall });
  const server = fake({ 'GET surface': { ports: [port()], findings: [], score: 80, grade: 'B', firewall_view: { state: 'unknown', text: 'sin evaluar' } } });
  const c = open(server, '#/exposicion');
  await c.app.start();
  assert.equal(exposureModel(c.s).headline, '1 servicio escucha en la red, y sin leer el firewall no se sabe quién llega.');
  assert.match(exposureModel(c.s).firewall.text, /^No se ha podido leer el firewall/);
  assert.equal(overviewModel(c.s).exposure.unknown, 1);
  server.routes['GET surface'] = { ports: [port('filtered')], findings: [], score: 90, grade: 'A', firewall: {}, firewall_view: { state: 'open', text: 'nftables, permite la entrada por defecto (2 reglas de entrada)' } };
  await c.app.actions.reload('surface');
  assert.equal(exposureModel(c.s).headline, '1 servicio escucha en la red, pero el firewall no deja llegar a cualquiera.');
  assert.deepEqual(exposureModel(c.s).firewall, { state: 'off', text: 'Firewall: nftables, permite la entrada por defecto (2 reglas de entrada).' });
  assert.equal(overviewModel(c.s).exposure.unknown, 0);
});

test('retirar una excepción dice de qué equipos es: puede haber otra del mismo control', async () => {
  const sent = [];
  const server = fake({ 'POST actions': (body) => (sent.push(body), { id: 'a', title: 'x', items: [], expires_at: '2027-01-01T00:00:00Z' }) });
  const c = open(server, '#/excepciones');
  await c.app.start();
  await c.app.actions.unexcept('WIN-NET-006', ['PC-01', 'PC-02']);
  await c.app.actions.unexcept('WIN-NET-006');
  assert.deepEqual(sent, [{ kind: 'exception-remove', rule: 'WIN-NET-006', hosts: ['PC-01', 'PC-02'] }, { kind: 'exception-remove', rule: 'WIN-NET-006', hosts: [] }]);
});

test('dos excepciones del mismo control no se confunden', async () => {
  const made = (hosts, created) => ({ rule: 'WIN-NET-006', reason: 'Un motivo largo', owner: 'ana', created, expires: '2027-03-01', hosts, expired: false, days_left: 68 });
  const c = open(fake({ 'GET exceptions': [made(['H', 'PC-02'], '2026-12-01'), made(undefined, '2026-11-01'), made([], '')] }), '#/excepciones');
  await c.app.start();
  const [some, all, old] = exceptionsModel(c.s).items;
  assert.notEqual(some.key, all.key);
  assert.deepEqual([some.where, all.where], ['Solo en H y PC-02', '']);
  assert.deepEqual([some.command, all.command], ['sudo adarve exceptions remove WIN-NET-006 --host H,PC-02', 'sudo adarve exceptions remove WIN-NET-006']);
  assert.equal(some.since - all.since, 30 * 86_400_000);
  assert.equal(old.since, 0, 'las antiguas no guardan cuándo se crearon');
});

test('una excepción que es solo para otros equipos no cuenta en este', async () => {
  const made = (hosts, expired) => ({ rule: 'WIN-NET-006', reason: 'Un motivo largo', created: '2026-01-01', expires: '2026-12-01', hosts, expired, days_left: expired ? 0 : 5 });
  const c = open(fake({ 'GET exceptions': [made(['PC-01'], true), made(['PC-01', 'PC-02'], false), made(['H'], false)] }), '#/excepciones');
  await c.app.start();
  const m = exceptionsModel(c.s);
  assert.deepEqual(m.items.map((e) => e.where), ['Solo en H']);
  assert.equal(m.expired, 0);
  assert.equal(shellModel(c.s).nav.find((n) => n.view === 'excepciones').count, 0);
  assert.match(m.elsewhere, /^También hay 2 excepciones solo para otros equipos: las enseña sudo adarve exceptions list\.$/);
});

test('si la consola se ha cerrado, se dice y se puede reintentar', async () => {
  const server = fake();
  const alive = { ...server.routes };
  for (const k of Object.keys(server.routes)) server.routes[k] = new ApiError(0, 'La consola no responde');
  const c = open(server);
  await c.app.start();
  assert.match(c.s.offline, /no responde/);
  assert.equal(c.s.state.status, 'error');
  Object.assign(server.routes, alive);
  await c.app.actions.retry();
  assert.equal(c.s.offline, '');
  assert.equal(c.s.reportId, 'r2');
});

test('una ronda avanza, termina y trae sus datos', async () => {
  const steps = [{ id: 'j1', kind: 'scan', state: 'running', done: 1, total: 3 }, { id: 'j1', kind: 'scan', state: 'running', done: 2, total: 3 }, { id: 'j1', kind: 'scan', state: 'done', done: 3, total: 3, result: { report_id: 'r3' } }];
  const server = fake({ 'POST scan': { id: 'j1', kind: 'scan', state: 'running', done: 0, total: 3 }, 'GET jobs/j1': () => steps.shift() });
  const c = open(server);
  await c.app.start();
  server.routes['GET reports'] = [...server.routes['GET reports'], meta('r3', '2026-12-23T09:59:00Z', 60)];
  server.routes['GET reports/r3'] = report(['B']);
  await c.app.actions.scan();
  assert.equal(c.s.job.state, 'done');
  assert.equal(c.s.reportId, 'r3');
  assert.equal(overviewModel(c.s).failing, 1);
  assert.equal(c.s.announce, 'Ronda terminada.');
});

test('al abrir se engancha a una ronda que ya estaba en marcha', async () => {
  const live = { id: 'j9', kind: 'scan', state: 'running', done: 1, total: 2 };
  const c = open(fake({ 'GET jobs': [live], 'GET jobs/j9': { ...live, state: 'done', done: 2 } }));
  await c.app.start();
  assert.equal(c.s.job.state, 'done');
});

test('si una ronda acaba mientras se abre la página, no se queda la anterior', async () => {
  const [r1, r2] = fake().routes['GET reports'];
  const live = { id: 'j9', kind: 'scan', state: 'running', done: 1, total: 2 };
  const done = { ...live, state: 'done', done: 2, result: { report_id: 'r2' } };
  let asked = 0; // acaba en cuanto se contesta a la primera petición, sea cual sea
  const c = open(fake({ 'GET jobs': () => [asked++ ? done : live], 'GET jobs/j9': done, 'GET reports': () => (asked++ ? [r1, r2] : [r1]) }));
  await c.app.start();
  assert.equal(c.s.reportId, 'r2');
});

test('si se pierde el trabajo, no se queda esperando para siempre', async () => {
  const c = open(fake({ 'POST scan': { id: 'j1', kind: 'scan', state: 'running' }, 'GET jobs/j1': new ApiError(0, 'La consola no responde') }));
  await c.app.start();
  await c.app.actions.scan();
  assert.equal(c.s.job, null);
  assert.match(c.s.offline, /no responde/);
});

test('la pregunta del acceso remoto sigue ahí aunque se corte la conexión', async () => {
  let clock = NOW;
  const asking = { id: 'j1', kind: 'harden', title: 'x', state: 'running', confirm: { deadline: new Date(NOW + 120_000).toISOString() } };
  const gone = new ApiError(0, 'La consola no responde');
  const seen = [];
  const run = async (replies) => {
    clock = NOW;
    const server = fake({ 'GET jobs': [asking], 'GET jobs/j1': () => replies(clock - NOW) });
    const c = open(server, '', { now: () => clock, sleep: async (ms) => { seen.push(jobModel(c.s)?.confirm?.lost); clock += ms; } });
    await c.app.start();
    return { c, server };
  };
  const { c: back } = await run((ms) => (ms < 60_000 ? gone : ms < 62_000 ? asking : { ...asking, state: 'done', confirm: undefined }));
  assert.equal(back.s.job.state, 'done', 'la conexión ha vuelto a tiempo');
  assert.ok(seen.includes(true) && seen.at(-1) === false, 'mientras no hay conexión se dice, y luego se quita');

  const { c, server } = await run(() => gone);
  assert.ok(clock - NOW >= 120_000);
  assert.equal(c.s.job, null);
  assert.match(c.s.offline, /se deshace solo/);
  Object.assign(server.routes, { 'GET jobs': [{ ...asking, state: 'done', confirm: undefined, result: { summary: '1 deshecho' } }] });
  await c.app.actions.retry();
  assert.equal(jobModel(c.s).summary, '1 deshecho', 'al volver se ve cómo ha quedado');
});

test('elegir en el plan cambia la puntuación prevista', async () => {
  const c = open(fake(), '#/plan');
  await c.app.start();
  assert.deepEqual(planModel(c.s).chosen.map((r) => r.rule_id), ['A']);
  c.app.actions.choose.wave(3);
  assert.deepEqual(planModel(c.s).chosen.map((r) => r.rule_id), ['A'], 'el acceso remoto se pide aparte');
  c.app.actions.choose.remote(true);
  assert.deepEqual(planModel(c.s).chosen.map((r) => r.rule_id), ['A', 'B']);
  assert.equal(planModel(c.s).after.value, 89);
  assert.equal(planModel(c.s).command, 'sudo adarve harden --wave 3 --include-remote --apply');
  c.app.actions.choose.toggle('A', false);
  assert.deepEqual(planModel(c.s).chosen.map((r) => r.rule_id), ['B']);
  assert.equal(planModel(c.s).command, 'sudo adarve harden --rule B --wave 3 --include-remote --apply');
});

const action = { id: 'a1', kind: 'harden', title: 'Aplicar 1 cambio', items: [{ id: 'A', title: 'A' }], expires_at: '2026-12-23T10:05:00Z' };

test('un cambio pide el código, lo comprueba y sigue el trabajo hasta el final', async () => {
  let tries = 0;
  const server = fake({
    'POST actions': action,
    'POST actions/a1/run': ({ code }) => (code === '123456' ? { id: 'j2', kind: 'harden', title: 'Aplicar 1 cambio', state: 'running', done: 0, total: 1 } : (tries++, new ApiError(403, 'quedan 2 intentos'))),
    'GET jobs/j2': { id: 'j2', kind: 'harden', title: 'Aplicar 1 cambio', state: 'done', done: 1, total: 1, events: [{ kind: 'verified', id: 'A', title: 'A' }], result: { change_id: 'c1', status: 'applied', summary: '1 control reparado.', score_before: 50, score_after: 80 } },
  });
  const c = open(server, '#/plan');
  await c.app.start();
  await c.app.actions.repair(['A'], false);
  assert.deepEqual(server.calls.find((x) => x[0] === 'POST actions')[1], { kind: 'harden', rules: ['A'], remote: false });
  await c.app.actions.authorize();
  assert.match(c.s.dialog.error, /seis cifras/);
  c.app.actions.dialog({ code: '000 000' });
  await c.app.actions.authorize();
  assert.equal(c.s.dialog.status, 'ready');
  assert.equal(c.s.dialog.error, 'quedan 2 intentos');
  assert.equal(c.s.dialog.code, '');
  c.app.actions.dialog({ code: '123 456' });
  await c.app.actions.authorize();
  assert.equal(c.s.dialog, null);
  assert.equal(tries, 1);
  assert.deepEqual(jobModel(c.s).score, { before: 50, after: 80, delta: 30 });
  assert.equal(server.count('GET plan'), 2, 'el plan se vuelve a leer');
  assert.equal(server.count('DELETE actions/a1'), 0);
});

test('cerrar el diálogo anula el cambio, aunque la respuesta llegue tarde', async () => {
  let reply;
  const server = fake({ 'POST actions': () => new Promise((ok) => (reply = ok)), 'DELETE actions/a1': { ok: true } });
  const c = open(server, '#/plan');
  await c.app.start();
  const asked = c.app.actions.repair(['A'], false);
  c.app.actions.closeDialog();
  assert.equal(c.s.dialog, null);
  reply(action);
  await asked;
  assert.equal(c.s.dialog, null);
  assert.equal(server.count('DELETE actions/a1'), 1);
});

test('un código gastado deja pedir otro', async () => {
  const c = open(fake({ 'POST actions': action, 'POST actions/a1/run': new ApiError(410, 'el código ha caducado') }));
  await c.app.start();
  await c.app.actions.repair(['A'], false);
  c.app.actions.dialog({ code: '111111' });
  await c.app.actions.authorize();
  assert.equal(c.s.dialog.status, 'expired');
  await c.app.actions.again();
  assert.equal(c.s.dialog.status, 'ready');
});

test('si el servidor rechaza una excepción, el formulario vuelve con lo escrito', async () => {
  const c = open(fake({ 'POST actions': new ApiError(422, 'la caducidad pasa del máximo') }));
  await c.app.start();
  c.app.actions.except('A');
  for (const reason of ['', '  porque sí  ']) {
    c.app.actions.dialog({ reason, error: '' });
    await c.app.actions.submitException();
    assert.match(c.s.dialog.error, /por qué.*10 caracteres/);
  }
  c.app.actions.dialog({ reason: 'Lo filtra el cortafuegos' });
  await c.app.actions.submitException();
  assert.equal(c.s.dialog.kind, 'exception');
  assert.equal(c.s.dialog.reason, 'Lo filtra el cortafuegos');
  assert.equal(c.s.dialog.error, 'la caducidad pasa del máximo');
});

test('ver una ronda antigua y volver a la última', async () => {
  const c = open(fake());
  await c.app.start();
  await c.app.actions.look('r1');
  assert.equal(c.s.viewing, 'r1');
  assert.equal(c.s.reportId, 'r1');
  await c.app.actions.look('');
  assert.equal(c.s.reportId, 'r2');
  assert.equal(c.s.viewing, '');
});

test('si una ronda no se puede abrir, sigue la que estaba y se dice', async () => {
  const c = open(fake({ 'GET reports/r1': new ApiError(500, 'no se puede leer') }));
  await c.app.start();
  await c.app.actions.look('r1');
  assert.deepEqual([c.s.reportId, c.s.viewing, c.s.report.status], ['r2', '', 'ready']);
  assert.match(c.s.notice.text, /^No se ha podido abrir la ronda del 22 dic 2026.*no se puede leer$/);
  assert.equal(banners(c.s).length, 0, 'no se dice que se ve una ronda que no está');

  // Sin nada a la vista, el error ocupa su sitio y se puede reintentar.
  const server = fake({ 'GET reports/r2': new ApiError(500, 'no se puede leer') });
  const first = open(server);
  await first.app.start();
  assert.deepEqual([first.s.report.status, first.s.report.error], ['error', 'no se puede leer']);
  server.routes['GET reports/r2'] = report(['A']);
  await first.app.actions.reload('report');
  assert.equal(overviewModel(first.s).failing, 1);
});

test('la consola va de un perfil: el del plan', async () => {
  const other = { ...meta('q1', '2026-12-23T09:30:00Z', 90), profile: 'q', profile_name: 'Otro' };
  const state = { ...fake().routes['GET state'], profile: 'Perfil', profile_id: 'p', profile_flag: 'p' };
  const reports = [...fake().routes['GET reports'], other];
  const server = fake({ 'GET state': state, 'GET reports': reports, 'GET reports/q1': report(['A']), 'POST scan': { id: 'j1', kind: 'scan', state: 'done', result: { report_id: 'q1' } } });
  const c = open(server, '#/plan');
  await c.app.start();
  assert.equal(c.s.reportId, 'r2', 'la última es la de su perfil');
  assert.equal(planModel(c.s).command, 'sudo adarve harden -p p --wave 1 --apply');
  assert.deepEqual(historyModel(c.s).comparable.map((r) => r.id), ['r2', 'r1']);
  await c.app.actions.scan('q');
  assert.equal(c.s.reportId, 'q1', 'una ronda con otro perfil se enseña al terminar');
  assert.equal(isLatest(c.s), false);
  assert.match(banners(c.s)[0].text, /hecha con el perfil Otro\.$/);
  assert.equal(planModel(c.s).enabled, false);

  const none = open(fake({ 'GET state': state, 'GET reports': [other] }));
  await none.app.start();
  assert.equal(noRound(none.s), 'Todavía no se ha evaluado este equipo con el perfil Perfil.');
  assert.deepEqual([historyModel(none.s).rounds.length, historyModel(none.s).comparable.length], [1, 0]);
});

test('no se compara con una ronda sin puntuación', async () => {
  const blind = meta('r2', '2026-12-23T09:00:00Z', 0);
  blind.score.scored = false;
  const c = open(fake({ 'GET reports': [meta('r1', '2026-12-22T09:00:00Z', 40), blind, meta('r3', '2026-12-23T09:30:00Z', 50)], 'GET reports/r3': report(['A']) }));
  await c.app.start();
  const m = historyModel(c.s);
  assert.equal(overviewModel(c.s).delta, null);
  assert.deepEqual(m.rounds.map((r) => r.delta), [null, null, null]);
  assert.deepEqual([m.from.id, m.to.id, m.trend.map((r) => r.id)], ['r1', 'r3', ['r1', 'r3']]);
});

test('la frase del resumen no dice más de lo que se ha leído', () => {
  const ok = { scored: true, failed: 0 };
  const surface = (severities, firewall = {}) => ({ firewall, findings: severities.map((severity) => ({ severity })) });
  for (const [score, grave, x, want] of [
    [{ scored: true, failed: 3 }, 1, surface(['high']), '3 controles fallan (1 grave) y hay 1 exposición grave en la red.'],
    [ok, 0, surface([]), 'No queda nada por reparar: todos los controles se cumplen.'],
    [ok, 0, surface([], null), 'Todos los controles se cumplen.'],
    [ok, 0, null, 'Todos los controles se cumplen.'],
    [ok, 0, surface(['medium', 'low']), 'Todos los controles se cumplen. En la red quedan 2 hallazgos que no son graves.'],
    [{ ...ok, partial: true }, 0, surface([]), 'Todos los controles evaluados se cumplen, pero no se han podido evaluar todos.'],
    [{ scored: false, failed: 0 }, 0, surface([]), 'Ningún control se ha podido evaluar.'],
  ]) assert.equal(headline(score, grave, x), want);
});

test('una categoría sin puntuación dice por qué', () => {
  const none = { value: 0, scored: false, passed: 0, failed: 0 };
  const by = [{ name: 'Arranque', ...none, na: 1 }, { name: 'Red', value: 50, scored: true, passed: 1, failed: 1 }, { name: 'SSH', ...none, skipped: 2, na: 1 },
    { name: 'Sistema', ...none, manual: 1, exceptions: 1 }, { name: 'Kernel', ...none, exceptions: 1, na: 3 }, { name: 'Firewall', ...none, errors: 1, skipped: 1 }];
  assert.deepEqual(categories({ results: [], score: { by_category: by } }).map((c) => [c.name, c.why]),
    [['Red', ''], ['Arranque', 'No aplica'], ['Firewall', 'Error'], ['Kernel', 'Excepción'], ['Sistema', 'Revisión manual'], ['SSH', 'Sin evaluar']]);
});

test('con el plan calculado, las olas solo cuentan lo que se va a tocar', async () => {
  const server = fake();
  server.routes['GET plan'][0].status = 'gpo';
  const c = open(server);
  await c.app.start();
  assert.deepEqual([overviewModel(c.s).repair.auto, overviewModel(c.s).repair.waves[0].count], [2, 1], 'todavía no se sabe');
  await c.app.route('#/plan');
  assert.deepEqual([overviewModel(c.s).repair.auto, overviewModel(c.s).repair.waves[0].count, planModel(c.s).waves[0].count], [1, 0, 0]);
  await c.app.actions.look('r1');
  assert.equal(overviewModel(c.s).repair.auto, 2, 'el plan no es el de una ronda antigua');
});

test('una ronda hecha en otro sitio aparece sola', async () => {
  const server = fake();
  const c = open(server, '#/plan');
  await c.app.start();
  await c.app.sync();
  assert.deepEqual([server.count('GET reports'), server.count('GET plan'), c.s.announce], [2, 1, ''], 'sin novedades no se recarga nada más');
  server.routes['GET reports'] = [...server.routes['GET reports'], meta('r3', '2026-12-23T09:59:00Z', 60)];
  server.routes['GET reports/r3'] = report(['B']);
  c.app.actions.except('A');
  await c.app.sync();
  assert.equal(c.s.reportId, 'r2', 'con un diálogo abierto no cambia nada');
  c.app.actions.closeDialog();
  await c.app.sync();
  assert.deepEqual([c.s.reportId, server.count('GET plan'), c.s.announce], ['r3', 2, 'Hay una ronda nueva.']);
  const live = { id: 'j9', kind: 'scan', state: 'running', done: 1, total: 2 };
  Object.assign(server.routes, { 'GET jobs': [live], 'GET jobs/j9': { ...live, state: 'done' } });
  await c.app.sync();
  assert.equal(c.s.job.state, 'done', 'se sigue la que está en marcha');
});

test('la ronda diaria: activada, desactivada o sin poder comprobarla', async () => {
  const off = async (schedule) => {
    const c = open(fake({ 'GET schedule': { runs: [], ...schedule } }), '#/historial');
    await c.app.start();
    return historyModel(c.s).schedule.off;
  };
  assert.equal(await off({ status: { enabled: true, mechanism: 'cron' } }), '');
  assert.match(await off({ status: { enabled: false } }), /^No está activada: /);
  assert.match(await off({ status: { enabled: false, mechanism: 'systemd' } }), /^Está desactivada: /);
  assert.equal(await off({ status: { enabled: false }, error: 'la tarea existe, pero no se puede ver' }), 'No se ha podido comprobar: la tarea existe, pero no se puede ver.');
  assert.match(await off({ status: { enabled: false }, unsupported: true }), /no se puede programar/);
});

test('una ronda de solo unos controles está en el historial y en ningún sitio más', async () => {
  const part = { ...meta('r3', '2026-12-23T09:30:00Z', 0), filtered: true };
  part.score.total = 1;
  const reports = [...fake().routes['GET reports'], part];
  const c = open(fake({ 'GET reports': reports, 'GET reports/r3': report(['A']) }));
  await c.app.start();
  assert.equal(c.s.reportId, 'r2', 'la última es la última entera');
  assert.equal(shellModel(c.s).round.id, 'r2');
  assert.deepEqual(overviewModel(c.s).trend.map((r) => r.id), ['r1', 'r2']);
  const m = historyModel(c.s);
  assert.deepEqual(m.rounds.map((r) => [r.id, r.latest, r.delta, r.partial]), [['r3', false, null, 'Solo 1 control'], ['r2', true, 10, ''], ['r1', false, null, '']]);
  assert.deepEqual(m.comparable.map((r) => r.id), ['r2', 'r1']);
  assert.deepEqual([m.from.id, m.to.id, m.trend.length], ['r1', 'r2', 2]);
  await c.app.actions.look('r3');
  assert.equal(overviewModel(c.s).delta, null);
  assert.match(banners(c.s)[0].text, /que es de solo 1 control\.$/);

  // Si no hay ninguna entera, todavía no se ha hecho una ronda del equipo.
  const only = open(fake({ 'GET reports': [part] }));
  await only.app.start();
  assert.match(noRound(only.s), /^Todavía no se ha evaluado/);
  assert.equal(historyModel(only.s).rounds.length, 1);
});

test('la API explica cada error y siempre manda el token', async () => {
  const reply = (status, body) => ({ ok: status < 400, status, headers: new Headers(), text: async () => body });
  const seen = [];
  const make = (r) => createApi(async (url, init) => { seen.push([url, init]); if (r instanceof Error) throw r; return r; }, () => 'tok');
  assert.deepEqual(await make(reply(200, '{"a":1}')).get('state'), { a: 1 });
  assert.equal(seen[0][0], '/api/state');
  assert.equal(seen[0][1].headers['X-Adarve-Token'], 'tok');
  await assert.rejects(make(reply(422, '{"error":"no hay nada"}')).post('actions', {}), { status: 422, message: 'no hay nada' });
  await assert.rejects(make(reply(401, '{"error":"x"}')).get('state'), { status: 401, message: /abre la dirección/ });
  await assert.rejects(make(reply(500, 'boom')).get('state'), { status: 500, message: /500/ });
  await assert.rejects(make(new TypeError('fetch')).get('state'), { status: 0, message: /no responde/ });
});

test('los plazos se miden con el reloj del equipo, no con el del navegador', async () => {
  let date = new Date(Date.now() + 1500).toUTCString();
  const api = createApi(async () => ({ ok: true, status: 200, headers: new Headers({ Date: date }), text: async () => '1' }), () => '');
  await api.get('state');
  assert.ok(Math.abs(api.now() - Date.now()) < 5, 'la cabecera va en segundos: eso no es un desfase');
  date = new Date(Date.now() - 600_000).toUTCString();
  await api.get('state');
  assert.ok(Math.abs(api.now() - Date.now() + 600_000) < 2000);
});

test('la sesión sale de la dirección, que se limpia, y se recuerda al recargar', async () => {
  const saved = new Map();
  const storage = () => ({ setItem: (k, v) => saved.set(k, v), getItem: (k) => saved.get(k) ?? null });
  let cleaned = 0;
  const codes = ['c0'];
  const open = (query, over = {}) => openSession({
    url: 'http://127.0.0.1:8790/' + query, clean: () => cleaned++, storage,
    fetchFn: async (url, init) => {
      assert.equal(url, '/api/session');
      const ok = codes.shift() === JSON.parse(init.body).code;
      return { ok, json: async () => (ok ? { token: 'de-un-uso' } : { error: 'usado' }) };
    }, ...over,
  });
  assert.equal(await open('#/plan'), '', 'sin nada no hay sesión');
  assert.equal(cleaned, 0);
  assert.equal(await open('?c=c0#/plan'), 'de-un-uso');
  assert.equal(cleaned, 1);
  assert.equal(await open(''), 'de-un-uso', 'al recargar');
  assert.equal(await open('?c=c0'), 'de-un-uso', 'un código gastado no estropea la sesión que ya había');
  assert.equal(await open('?t=de-la-terminal'), 'de-la-terminal');
  assert.equal(await open(''), 'de-la-terminal');
  const blocked = () => { throw new Error('SecurityError'); };
  assert.equal(await open('?t=x', { storage: blocked }), 'x', 'sin almacenamiento vale mientras no se recargue');
  assert.equal(await open('', { storage: blocked }), '');
  assert.equal(await open('?c=c1', { fetchFn: async () => { throw new TypeError('fetch'); } }), 'de-la-terminal');
});

test('un diálogo solo se va cuando toca', () => {
  let closed = 0;
  const dialog = { isConnected: true, open: 0, showModal() { this.open++; } };
  const input = {};
  const fire = (props, type, target = dialog) => props[type]({ target, currentTarget: dialog, preventDefault() {} });
  const p = modalProps(() => closed++);
  fire(p, 'onPointerDown', input);
  fire(p, 'onClick');
  assert.equal(closed, 0, 'soltar fuera una selección no lo cierra');
  fire(p, 'onPointerDown');
  fire(p, 'onClick', input);
  assert.equal(closed, 0);
  fire(p, 'onPointerDown');
  fire(p, 'onClick');
  assert.equal(closed, 1, 'pulsar fuera, sí');
  fire(p, 'onCancel');
  assert.equal(closed, 2);

  const must = modalProps(undefined);
  fire(must, 'onCancel');
  fire(must, 'onClose');
  assert.equal(dialog.open, 1, 'si el navegador lo cierra sin contestar, se vuelve a abrir');
  dialog.isConnected = false;
  fire(must, 'onClose');
  assert.equal(dialog.open, 1, 'el que ya se ha quitado, no');
});
