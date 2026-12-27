// Historial: el libro. Cada ronda y cada cambio, en su día y a su hora.

import { h } from '../../../core/vdom.js';
import { clock, dateTime, day, plural, signed } from '../../../core/format.js';
import { href } from '../../../core/router.js';
import { historyModel, model, outcomeLabel, previous, reportFile, rounds } from '../../../core/select.js';
import { trend } from '../ui/charts.js';
import { cuantos, dia, fraseDeCambio } from '../ui/frases.js';
import { button, command, empty, head, lines, nota, part, problem } from '../ui/parts.js';
import { prosa } from '../ui/prosa.js';
import { table } from '../ui/table.js';
import { deHistorial } from '../ui/titulares.js';

export function history(s, a) {
  const m = historyModel(s);
  const n = m.rounds.length;
  const first = n > 0 && m.rounds[n - 1];
  return h('div', { class: 'hoja-lista hoja-historial' },
    h('div', { class: 'con-lado' },
      head({ margin: first && h('p', { class: 'hora-de' }, 'Desde el ', h('br'), dia(first.at, s.now)), title: s.reports.data ? prosa(deHistorial(m.comparable, n)) : s.reports.status === 'error' ? 'No se ha podido leer el historial' : 'Leyendo el historial',
        lead: n > 0 && s.report.data && !s.viewing ? prosa(fraseDeCambio(s)) : null }),
      h('section', { class: 'bloque historia', 'aria-labelledby': 'h-evolucion' }, h('div', { class: 'bloque-cabeza' }, h('h2', { id: 'h-evolucion' }, 'Evolución'), m.trend.length > 1 && h('p', { class: 'nota' }, 'cada cifra lleva a lo que cambió en esa ronda')),
        !s.reports.data ? (s.reports.status === 'error' ? problem(s.reports, a, 'reports', false, s.offline) : lines(5)) : trend(m.trend, { grades: model(s)?.grades, cls: 'evolucion-grande', href: (p) => step(s, p.id) })),
      h('div', { class: 'lado' }, m.comparable.length > 1 && compare(s, m, a), schedule(s, m, a))),
    s.changes.status === 'error' && problem(s.changes, a, 'changes', !!s.changes.data, s.offline),
    book(s, m, a));
}

/** La ronda frente a la anterior, en el comparador. */
function step(s, id) {
  const r = rounds(s).find((x) => x.id === id);
  const before = previous(s, r);
  return href('historial', before ? { de: before.id, a: id } : { a: id });
}

function book(s, m, a) {
  const profiles = new Set(m.rounds.map((r) => r.profile)).size > 1;
  const entries = [...m.rounds.map((r) => ({ ...r, round: true, key: r.id })), ...m.changes.map((c) => ({ ...c, at: c.created_at, key: c.id }))].sort((x, y) => Date.parse(y.at) - Date.parse(x.at));
  if (!entries.length) return s.reports.status === 'ready' && h('div', { class: 'hoja' }, h('div', { class: 'al-margen' }), empty('Aquí quedará apuntada cada ronda y cada cambio, con su hora.', button({ label: 'Hacer la primera ronda', kind: 'primary', disabled: !!s.job, onClick: () => a.scan() })));
  const days = entries.map((e) => (/^(hoy|ayer)$/.test(dia(e.at, s.now)) ? dia(e.at, s.now) : day(e.at)));
  const rows = entries.map((e, i) => ({ ...e, id: e.key, day: days[i], opens: days[i] !== days[i - 1] }));
  const name = (r) => (r.round ? [h('b', null, 'Ronda'), h('span', { class: 'nota' }, [r.latest && 'la última', profiles && r.profile, r.partial.toLowerCase()].filter(Boolean).join(', '))]
    : [h('b', null, r.profile === 'surface' ? 'Firewall limitado a la red local' : plural(r.verified, 'control reparado', 'controles reparados')),
      h('span', { class: 'nota' }, [r.profile !== 'surface' && `ola ${r.wave}`, r.from.toLowerCase(), r.failed > 0 && `${r.failed} sin efecto`, r.rolled_back > 0 && plural(r.rolled_back, 'deshecho', 'deshechos'), r.status !== 'applied' && r.label.toLowerCase()].filter(Boolean).join(', '))]);
  return table({
    caption: 'Rondas y cambios, de lo último a lo primero', cls: 'tabla-libro', rows, rowClass: (r) => [r.opens && 'abre-dia', !r.round && 'es-cambio'].filter(Boolean).join(' '), selected: m.rounds.find((r) => r.current && !r.latest)?.id,
    under: (r) => !r.round && r.open && r.detail && part(r.detail, a, 'changes', () => done(r.detail.data)),
    columns: [
      { id: 'hora', label: 'Día y hora', cell: (r) => h('span', { class: 'cuando' }, h('span', { class: r.opens ? 'dia' : 'sr-only' }, r.day), h('time', { datetime: r.at }, clock(r.at))) },
      { id: 'asiento', label: 'Qué pasó', cell: name },
      { id: 'puntos', label: 'Puntos', num: true, cell: (r) => r.round && nota(r.score) },
      { id: 'cambio', label: 'Diferencia', num: true, cell: (r) => r.round && (r.delta === null ? '' : r.delta === 0 ? 'igual' : signed(r.delta)) },
      { id: 'fallan', label: 'Fallan', num: true, cell: (r) => r.round && r.score.failed },
      { id: 'mandos', label: 'Abrir', oculta: true, cell: (r) => h('div', { class: 'mandos' }, r.round
        ? [r.current ? h('span', { class: 'nota' }, 'a la vista') : button({ label: 'Ver esta', small: true, kind: 'quiet', onClick: () => a.look(r.id) }), button({ label: 'Informe', small: true, kind: 'quiet', href: reportFile(s, r.id, 'html'), target: '_blank' })]
        : [r.canUndo && button({ label: 'Deshacer…', small: true, kind: 'quiet', onClick: () => a.undo(r.id) }), button({ label: r.open ? 'Ocultar' : 'Qué se hizo', small: true, kind: 'quiet', 'aria-expanded': String(r.open), onClick: () => a.params({ cambio: r.open ? '' : r.id }) })]) },
    ],
  });
}

/** Lo que tocó un cambio: cada control y cada valor. */
const done = (d) => h('div', { class: 'hecho' },
  h('ul', null, d.rules.map((r) => h('li', { key: r.rule_id }, h('a', { href: href('controles', { estado: 'todos', id: r.rule_id }) }, r.title), h('span', { class: 'nota' }, ` ${outcomeLabel(r.outcome).toLowerCase()}`), r.message && h('p', { class: 'nota' }, r.message)))),
  d.entries.length > 0 && h('div', { class: 'pasos' }, h('h4', null, plural(d.entries.length, 'valor cambiado', 'valores cambiados')), h('ul', null, d.entries.map((e, i) => h('li', { key: i, class: 'valor' }, e.description, e.rolled_back && h('span', { class: 'nota' }, ' deshecho'))))));

function compare(s, m, a) {
  const pick = (name, label, value) => h('label', { class: 'campo-corto' }, h('span', { class: 'nota' }, label), h('span', { class: 'elige' },
    h('select', { value: value?.id ?? '', onChange: (ev) => a.params({ [name]: ev.target.value }) }, m.comparable.map((r) => h('option', { key: r.id, value: r.id }, `${r.when}, ${r.score.value}`)))));
  const list = (title, items) => items?.length > 0 && h('div', { key: title, class: 'comparado' }, h('h3', null, title), h('ul', null, items.map((c) => h('li', { key: c.id }, h('a', { href: href('controles', { estado: 'todos', id: c.id }) }, c.title)))));
  const c = m.compare;
  return h('section', { class: 'bloque', 'aria-labelledby': 'h-comparar' }, h('div', { class: 'bloque-cabeza' }, h('h2', { id: 'h-comparar' }, 'Entre dos rondas')),
    h('div', { class: 'comparar' }, pick('de', 'De', m.from), pick('a', 'A', m.to)),
    c ? [h('p', { class: 'comparar-nota' }, nota(m.from.score), h('span', { class: 'nota' }, ' a '), nota(m.to.score)),
      list(cuenta(c.regressions, 'ha empeorado', 'han empeorado'), c.regressions), list(cuenta(c.fixed, 'se ha arreglado', 'se han arreglado'), c.fixed),
      !c.regressions?.length && !c.fixed?.length && h('p', { class: 'nota' }, 'Ningún control ha cambiado de estado.')]
      : part(s.compare, a, 'compare', () => null, lines(3)));
}

const cuenta = (items = [], u = '', v = '') => cuantos(items?.length ?? 0, 'control', 'controles').map((x) => x.t ?? x).join('') + ` ${items?.length === 1 ? u : v}`;

function schedule(s, m, a) {
  const x = m.schedule;
  const cmd = `${s.state.data?.family === 'windows' ? '' : 'sudo '}adarve schedule enable`;
  const last = x?.runs?.[x.runs.length - 1];
  const body = () => {
    if (x.unsupported || x.error) return h('p', null, x.off);
    if (x.off) return [h('p', null, x.off, ' Para mirarlo cada día y avisar si algo empeora:'), command(s, a, cmd, 'programar')];
    return [h('p', null, `Cada día a las ${x.status.at || '—'}.`, x.status.next_run && ` La próxima, ${x.status.next_run.replace(/ (\d\d?:)/, ' a las $1')}.`),
      h('p', { class: 'nota' }, last ? `La última, ${dateTime(last.time)}.` : 'Todavía no se ha hecho ninguna.', x.notify ? ` Avisa por ${x.notify}.` : ' No avisa por ningún canal.'),
      last?.errors?.length > 0 && h('p', null, h('b', null, 'La última dio error: '), last.errors.join('; '))];
  };
  return h('section', { class: 'bloque', 'aria-labelledby': 'h-programada' }, h('div', { class: 'bloque-cabeza' }, h('h2', { id: 'h-programada' }, 'Ronda diaria')), h('div', { class: 'programada' }, part(s.schedule, a, 'schedule', body, lines(2))));
}
