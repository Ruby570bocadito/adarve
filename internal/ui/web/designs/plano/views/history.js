// Historial: qué ha pasado en el equipo, ronda a ronda y cambio a cambio.

import { h } from '../../../core/vdom.js';
import { clock, dateTime, day, plural, signed } from '../../../core/format.js';
import { href } from '../../../core/router.js';
import { historyModel, outcomeLabel, reportFile } from '../../../core/select.js';
import { trend } from '../ui/charts.js';
import { button, copyable, empty, head, mark, part, section, skeleton } from '../ui/parts.js';
import { table } from '../ui/table.js';

export function history(s, a) {
  const m = historyModel(s);
  const dir = s.state.data?.reports_dir;
  return [
    head({ title: title(s, m), sub: m.rounds.length > 0 && `${plural(m.rounds.length, 'ronda guardada', 'rondas guardadas')}${dir ? ` en ${dir}` : ''}` }),
    part(s.reports, a, 'reports', () => (m.rounds.length ? h('div', { class: 'block history-top' },
      section({ title: 'Puntuación ronda a ronda', id: 'h-trend' }, trend(m.trend, { every: m.trend.length <= 14, current: m.to?.id, href: m.trend.length > 1 && ((p) => href('historial', { ...s.route.params, a: p.id, de: '' })) })),
      m.comparable.length > 1 && compare(s, m, a)) : empty('Todavía no se ha hecho ninguna ronda. La primera guarda el punto de partida.')), h('div', { class: 'block' }, h('div', { class: 'part' }, skeleton(6)))),
    h('div', { class: 'split history-rest' },
      section({ title: 'Cambios aplicados', id: 'h-changes' }, part(s.changes, a, 'changes', () => (m.changes.length ? h('ul', { class: 'changes' }, m.changes.map((c) => change(c, a)))
        : empty('Adarve todavía no ha cambiado nada en este equipo.')))),
      h('div', { class: 'block' },
        m.rounds.length > 0 && section({ title: 'Rondas', id: 'h-rounds' }, rounds(s, m, a)),
        section({ title: 'Ronda diaria', id: 'h-schedule' }, part(s.schedule, a, 'schedule', () => schedule(m.schedule, a, s), skeleton(2))))),
  ];
}

function title(s, m) {
  if (s.reports.status === 'error' && !s.reports.data) return 'No se ha podido leer el historial';
  if (!s.reports.data) return 'Leyendo el historial';
  const [first, last] = [m.trend[0], m.trend[m.trend.length - 1]];
  if (!m.rounds.length) return 'Todavía no ha pasado nada aquí';
  if (m.trend.length < 2) return 'Una ronda hasta ahora';
  const where = last.value === first.value ? `La puntuación sigue en ${last.value}` : `La puntuación ha ${last.value > first.value ? 'subido' : 'bajado'} de ${first.value} a ${last.value}`;
  return `${where} desde el ${day(first.at)}`;
}

/** Lo que cambió entre dos rondas: la elegida en el perfil y, si no se dice otra, la anterior. */
function compare(s, m, a) {
  const choose = (name, value) => h('label', { class: 'pick' }, h('select', { value: value?.id ?? '', 'aria-label': name === 'de' ? 'Desde la ronda' : 'Hasta la ronda', onChange: (ev) => a.params({ [name]: ev.target.value }) },
    m.comparable.map((r) => h('option', { key: r.id, value: r.id }, r.when))));
  const c = m.compare;
  const list = (kind, title, items) => items.length > 0 && h('div', { key: kind, class: 'change-row' }, mark(kind, 'high'),
    h('div', null, h('h3', null, title), h('ul', { class: 'plain' }, items.map((x) => h('li', { key: x.id }, h('a', { href: href('controles', { estado: 'todos', id: x.id }) }, x.title))))));
  return h('section', { class: 'part compare', 'aria-labelledby': 'h-compare' },
    h('h2', { id: 'h-compare' }, 'Qué cambió entre dos rondas'),
    h('div', { class: 'compare-pick' }, choose('de', m.from), h('span', null, 'y'), choose('a', m.to),
      m.from && m.to && h('p', null, `De ${m.from.score.value} a ${m.to.score.value}`, m.to.score.value !== m.from.score.value && [': ', h('b', null, plural(Math.abs(m.to.score.value - m.from.score.value), 'punto', 'puntos')), m.to.score.value > m.from.score.value ? ' más' : ' menos'], '.')),
    c ? h('div', { class: 'compare-result' }, list('fail', plural(c.regressions.length, 'ha empeorado', 'han empeorado'), c.regressions), list('pass', plural(c.fixed.length, 'se ha arreglado', 'se han arreglado'), c.fixed),
      !c.regressions.length && !c.fixed.length && h('p', { class: 'note' }, 'Ningún control ha cambiado de estado.'))
      : m.from ? part(s.compare, a, 'compare', () => null, skeleton(2)) : h('p', { class: 'note' }, 'Es la primera ronda: no hay otra anterior con la que compararla.'));
}

const rounds = (s, m, a) => table({
  caption: 'Rondas guardadas', rows: m.rounds, selected: m.rounds.find((r) => r.current)?.id, cls: 'rounds',
  columns: [
    { id: 'when', label: 'Cuándo', cell: (r) => h('div', { class: 'two' }, h('span', { class: 'row-title', title: r.when }, `${day(r.at)}, ${clock(r.at)}`),
      h('span', { class: 'row-sub' }, [r.latest ? 'La última' : r.ago, r.partial, new Set(m.rounds.map((x) => x.profile)).size > 1 && r.profile].filter(Boolean).join(' · '))) },
    { id: 'score', label: 'Puntos', num: true, cell: (r) => (r.score.scored ? h('span', null, h('b', null, r.score.value), r.delta !== null && h('span', { class: 'note' }, ` ${r.delta === 0 ? 'igual' : signed(r.delta)}`)) : '—') },
    { id: 'failed', label: 'Fallan', num: true, cell: (r) => r.score.failed },
    { id: 'open', label: 'Abrir', cell: (r) => h('div', { class: 'row-actions' }, r.current ? h('span', { class: 'note' }, 'A la vista') : button({ label: 'Ver', 'aria-label': `Ver la ronda del ${r.when}`, small: true, kind: 'quiet', onClick: () => a.look(r.id) }),
      button({ iconName: 'external', 'aria-label': `Informe del ${r.when}`, small: true, kind: 'quiet', href: reportFile(s, r.id, 'html'), target: '_blank' })) },
  ],
});

function change(c, a) {
  const did = [plural(c.verified, 'reparado', 'reparados'), c.failed && `${c.failed} sin efecto`, c.rolled_back && plural(c.rolled_back, 'deshecho', 'deshechos')].filter(Boolean).join(', ');
  return h('li', { key: c.id, class: ['change', `change-${c.status}`, c.open && 'is-open'] },
    h('div', { class: 'change-head' }, h('div', { class: 'two' }, h('p', { class: 'row-title', title: `${c.what}: ${did}` }, `${c.what}: ${did}`),
      h('p', { class: 'row-sub', title: `${c.when} · ${c.from}` }, h('span', { class: 'compact-only' }, `${c.label} · `), c.when, h('span', { class: 'wide-only' }, ' · '), h('span', { class: 'own-line' }, c.from))),
      h('span', { class: 'note change-label' }, c.label),
      button({ label: c.open ? 'Ocultar' : 'Ver', small: true, kind: 'quiet', 'aria-label': `${c.open ? 'Ocultar' : 'Ver'} el cambio del ${c.when}`, 'aria-expanded': String(c.open), onClick: () => a.params({ cambio: c.open ? '' : c.id }) }),
      c.canUndo && button({ label: 'Deshacer…', small: true, 'aria-label': `Deshacer el cambio del ${c.when}…`, onClick: () => a.undo(c.id) })),
    c.open && c.detail && part(c.detail, a, 'changes', () => opened(c.detail.data), skeleton(2)));
}

const opened = (d) => h('div', { class: 'change-detail' },
  h('ul', { class: 'plain' }, d.rules.map((r) => h('li', { key: r.rule_id, class: 'change-row' }, mark(r.outcome === 'verified' ? 'pass' : 'manual'),
    h('div', null, h('a', { href: href('controles', { estado: 'todos', id: r.rule_id }) }, r.title), h('span', { class: 'note' }, ` · ${outcomeLabel(r.outcome)}`), r.message && h('p', { class: 'note' }, r.message))))),
  d.entries.length > 0 && h('details', null, h('summary', null, `${plural(d.entries.length, 'valor que tocó', 'valores que tocó')}`),
    h('ul', { class: 'plain value' }, d.entries.map((e, i) => h('li', { key: i }, e.rolled_back ? [h('s', null, e.description), ' deshecho'] : e.description)))));

function schedule(x, a, s) {
  if (x.unsupported || x.error) return h('p', { class: 'note' }, x.off);
  const command = `${s.state.data?.family === 'windows' ? '' : 'sudo '}adarve schedule enable`;
  if (x.off) return [h('p', null, x.off, ' Para mirarlo cada día y avisar si algo empeora, ejecuta en la terminal:'), copyable(command, a)];
  const last = x.runs[x.runs.length - 1];
  const row = (label, value) => h('li', { key: label }, h('span', { class: 'note' }, label), h('span', null, value));
  return [h('ul', { class: 'pairs' }, row('Cada día a las', x.status.at || '—'), row('La próxima', x.status.next_run || '—'), row('La última', last ? dateTime(last.time) : 'Todavía ninguna'), row('Avisa por', x.notify || 'Ningún canal')),
    last?.errors?.length > 0 && h('p', { class: 'callout callout-warn' }, h('span', null, h('b', null, 'La última dio error: '), last.errors.join('; ')))];
}
