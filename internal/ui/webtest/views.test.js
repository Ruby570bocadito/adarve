// Dibuja todas las pantallas con lo que responde la consola de verdad en la
// demostración. Los datos los prepara scripts/demo (TestPage) en ADARVE_DEMO.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { existsSync, readFileSync, readdirSync } from 'node:fs';
import { join } from 'node:path';
import { Script } from 'node:vm';
import { textOf } from '../web/core/vdom.js';
import { initialState } from '../web/core/app.js';
import { VIEWS, parse } from '../web/core/router.js';
import { controlDetail, exposureModel, historyModel, overviewModel, planModel } from '../web/core/select.js';
import { DESIGNS, designSwitch } from '../web/core/designs.js';

const dir = process.env.ADARVE_DEMO;
const shells = await Promise.all(DESIGNS.map(async ({ id }) => ({ id, shell: (await import(`../web/designs/${id}/ui/shell.js`)).shell })));
const actions = new Proxy({}, { get: (_, k) => (k === 'choose' ? { wave() {}, remote() {}, toggle() {} } : () => {}) });
const ready = (data) => ({ status: 'ready', data, error: '', at: 0 });

function load(host) {
  const read = (name) => {
    const f = join(dir, host, name + '.json');
    return existsSync(f) ? JSON.parse(readFileSync(f, 'utf8')) : null;
  };
  const s = initialState(Date.now());
  for (const k of ['state', 'reports', 'report', 'plan', 'surface', 'changes', 'exceptions', 'schedule']) {
    const data = read(k);
    if (data) s[k] = ready(data);
  }
  s.reportId = [...(s.reports.data ?? [])].sort((a, b) => Date.parse(b.finished_at) - Date.parse(a.finished_at))[0]?.id ?? '';
  const change = read('change');
  if (change) s.details = { [change.id]: ready(change) };
  const { from, to } = historyModel(s);
  s.compare = { ...ready({ regressions: [], fixed: [] }), key: `${from?.id}|${to?.id}` };
  return s;
}

function* walk(n) {
  yield n;
  for (const c of n.children ?? []) yield* walk(c);
}

/** Lo que debe cumplir cualquier pantalla, con cualquier diseño. */
function check(tree, where) {
  const text = textOf(tree);
  assert.doesNotMatch(text, /undefined|NaN|\[object|(?<!\/dev\/)null/, where);
  const nodes = [...walk(tree)].filter((n) => n.props);
  const ids = nodes.map((n) => n.props.id).filter(Boolean);
  assert.deepEqual(ids.filter((id, i) => ids.indexOf(id) !== i), [], `${where}: identificadores repetidos`);
  assert.equal(nodes.filter((n) => n.tag === 'h1').length, 1, `${where}: un título`);
  for (const n of nodes) {
    for (const ref of ['aria-labelledby', 'for', 'aria-controls']) if (n.props[ref]) assert.ok(ids.includes(n.props[ref]), `${where}: ${ref}=${n.props[ref]} no existe`);
    if (n.tag === 'button' || n.tag === 'a') assert.ok(textOf(n).trim() || n.props['aria-label'] || n.props.title, `${where}: un ${n.tag} sin nombre`);
    if (['input', 'select', 'textarea'].includes(n.tag)) {
      const inLabel = nodes.some((l) => l.tag === 'label' && ([...walk(l)].includes(n) || (n.props.id && l.props.for === n.props.id)));
      assert.ok(inLabel || n.props['aria-label'], `${where}: un campo sin etiqueta`);
    }
    if (n.tag === 'a' && /^\/r\//.test(n.props.href)) assert.match(n.props.href, /\?k=[\w-]{22}$/, `${where}: un informe sin su clave`);
    if (n.tag === 'a' && n.props.target === '_blank' && /^https?:/.test(n.props.href)) assert.match(n.props.rel ?? '', /noreferrer/, where);
    const keys = (n.children ?? []).map((c) => c.key).filter((k) => k !== null && k !== undefined);
    assert.equal(new Set(keys).size, keys.length, `${where}: claves repetidas en <${n.tag}>: ${keys.filter((k, i) => keys.indexOf(k) !== i)}`);
  }
  return text;
}

const hosts = dir ? readdirSync(dir) : [];
test('hay datos de la demostración', { skip: dir ? false : 'los prepara go test ./scripts/demo' }, () => assert.ok(hosts.length >= 4, hosts.join()));

test('cada diseño tiene sus ficheros, y el botón los recorre todos', () => {
  const web = new URL('../web/', import.meta.url);
  const head = [];
  const root = {};
  const run = (design) => {
    head.length = 0;
    root.dataset = { design };
    new Script(readFileSync(new URL('theme.js', web), 'utf8')).runInNewContext({
      document: { documentElement: root, createElement: () => ({}), head: { append: (el) => head.push(el) } }, addEventListener() {},
      matchMedia: () => ({ matches: false, addEventListener() {} }),
    });
    return root.dataset.design;
  };
  let id = DESIGNS[0].id;
  assert.equal(run(undefined), id, 'el de entrada es el primero');
  assert.equal(run('../otro'), id, 'uno que no existe no se carga');
  assert.equal(run('constructor'), id);
  const seen = DESIGNS.map(() => {
    assert.equal(run(id), id);
    assert.ok(head.length > 3);
    for (const el of head) assert.ok(existsSync(new URL(el.href.replace('/assets/', ''), web)), el.href);
    return (id = designSwitch(id).next);
  });
  assert.equal(new Set(seen).size, DESIGNS.length);
});

for (const host of hosts) for (const { id: design, shell } of shells) {
  const theme = { choice: () => 'auto', set() {}, design: () => design, setDesign() {} };
  test(`${design}, ${host}: todas las pantallas`, () => {
    const s = load(host);
    for (const view of VIEWS) {
      const tree = shell({ ...s, route: parse('#/' + view) }, actions, theme);
      const text = check(tree, `${host}/${view}`);
      assert.ok(![...walk(tree)].some((n) => n.props?.['aria-busy'] === 'true'), `${host}/${view}: ya se ha leído todo y sigue cargando`);
      if (!s.reports.data.length && ['resumen', 'controles', 'plan'].includes(view)) assert.match(text, /primera ronda/i, `${host}/${view}: no dice que falta la primera ronda`);
    }
    // Cargando y con errores.
    const cold = { ...initialState(0), route: parse('') };
    for (const view of VIEWS) {
      check(shell({ ...cold, route: parse('#/' + view) }, actions, theme), `${host}/${view} cargando`);
      const broken = { ...cold, offline: 'La consola no responde', route: parse('#/' + view) };
      for (const k of ['state', 'reports', 'report', 'plan', 'surface', 'changes', 'exceptions', 'schedule']) broken[k] = { status: 'error', data: null, error: 'no se pudo', at: 0 };
      assert.match(check(shell(broken, actions, theme), `${host}/${view} con errores`), /no responde/);
    }
  });

  test(`${design}, ${host}: la ficha de cada control`, () => {
    const s = load(host);
    for (const r of s.report.data?.results ?? []) {
      const route = parse(`#/controles?estado=todos&id=${r.rule.id}`);
      assert.ok(controlDetail({ ...s, route }, r.rule.id));
      const text = check(shell({ ...s, route }, actions, theme), `${host}/${r.rule.id}`);
      assert.ok(text.includes(r.rule.title));
    }
  });

  test(`${design}, ${host}: diálogos y trabajos`, () => {
    const s = load(host);
    const route = parse('#/plan');
    const request = { kind: 'harden', rules: [] };
    const action = { id: 'a', title: 'Aplicar 2 cambios', expires_at: new Date(Date.now() + 60_000).toISOString(), warnings: ['Cuidado'], items: [{ id: 'X', title: 'Uno', severity: 'high', steps: ['a → b'], remote: true, reboot: true }, { title: 'Dos' }] };
    for (const dialog of [{ kind: 'authorize', request, status: 'loading', code: '' }, { kind: 'authorize', request, status: 'error', error: 'no hay nada', code: '' },
      { kind: 'authorize', request, status: 'ready', action, code: '12', error: 'no' }, { kind: 'authorize', request, status: 'ready', action: { ...action, demo_code: '123456' }, code: '', error: '' },
      { kind: 'authorize', request, status: 'expired', action, code: '', error: 'gastado' }, { kind: 'exception', rule: '', reason: '', owner: '', expires: '90d', onlyHost: true, error: '' }]) {
      check(shell({ ...s, route, dialog }, actions, theme), `${host}/${dialog.kind} ${dialog.status}`);
    }
    const job = { id: 'j', kind: 'harden', title: 'Aplicar 2 cambios', state: 'running', done: 1, total: 2, step: 'Uno', events: [{ kind: 'verified', title: 'Uno' }, { kind: 'notice', message: 'Aviso' }, { kind: 'not-effective', title: 'Dos', message: 'sigue igual' }] };
    for (const j of [job, { ...job, confirm: { deadline: new Date(Date.now() + 90_000).toISOString() } }, { ...job, state: 'done', result: { summary: 'Listo.', status: 'partial', change_id: 'c', score_before: 60, score_after: 70, reboot: true } },
      { ...job, state: 'failed', error: 'disco lleno' }, { id: 's', kind: 'scan', state: 'cancelled', done: 3, total: 9 }, { id: 's', kind: 'scan', state: 'running', done: 0, total: 0 }]) {
      check(shell({ ...s, route, job: j }, actions, theme), `${host}/trabajo ${j.state}`);
    }
    const asking = { ...job, confirm: { deadline: new Date(Date.now() + 90_000).toISOString() } };
    for (const offline of ['', 'no responde']) {
      const tree = shell({ ...s, route, job: asking, offline }, actions, theme);
      assert.equal(/perdido la conexión/.test(check(tree, `${host}/pregunta ${offline}`)), !!offline);
      const answers = [...walk(tree)].filter((n) => n.tag === 'button' && /No, deshacer|he podido entrar/.test(textOf(n)));
      assert.deepEqual(answers.map((n) => !!n.props.disabled), [!!offline, !!offline], 'sin conexión no se puede contestar');
    }
  });
}

test('las cuentas de la página son las del motor', { skip: !dir }, () => {
  const s = load('web-01');
  const m = overviewModel(s);
  assert.equal(m.failing, s.report.data.score.failed);
  // Sin elegir nada, la simulación da la puntuación que calculó el motor.
  const p = planModel({ ...s, choice: { wave: 0, remote: false, set: {} } });
  assert.equal(p.after.value, s.report.data.score.value);
  assert.equal(p.after.grade, s.report.data.score.grade);
  assert.equal(p.rows.length, m.failing);
  let fixed = 0; // cada ola arregla también los de las anteriores
  for (const w of m.repair.waves) assert.equal(w.ids.length, fixed += w.count);
  assert.ok(fixed > 0);
  const x = exposureModel(s);
  assert.equal(x.network.length, s.surface.data.exposed);
  assert.equal(x.open.length + x.limited.length, s.surface.data.reachable);
  assert.equal(x.limited.length, s.surface.data.limited);
});
