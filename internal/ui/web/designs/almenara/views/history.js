// Historial: rondas, cambios aplicados y ronda diaria.

import { h } from '../../../core/vdom.js';
import { dateTime, day, plural, signed } from '../../../core/format.js';
import { href } from '../../../core/router.js';
import { historyModel, model, outcomeLabel, reportFile } from '../../../core/select.js';
import { trend } from '../ui/charts.js';
import { farCoast } from '../ui/coast.js';
import { button, copyable, empty, part, sea, section, sky } from '../ui/parts.js';
import { table } from '../ui/table.js';

export function history(s, a) {
  const m = historyModel(s);
  if (!s.reports.data) {
    return [
      sky({ strip: farCoast(s), title: s.reports.status === 'error' ? 'No se han podido leer las rondas.' : 'Leyendo las rondas…' }),
      sea(part(s.reports, a, 'reports', () => null, 8)),
    ];
  }
  const dir = s.state.data?.reports_dir;
  return [
    sky({
      ...summary(m), strip: farCoast(s),
      sub: [m.trend.length > 1 && `Desde el ${day(m.trend[0].at)}. `, dir && ['Las rondas se guardan en ', h('span', { class: 'value' }, dir)]],
    }),
    sea(
      m.trend.length > 1 && section({ title: 'Puntuación', id: 'h-trend' }, trend(
        m.trend.map((p) => ({ ...p, current: p.id === m.from?.id || p.id === m.to?.id })),
        { height: 132, bands: model(s)?.grades ?? [], href: (p) => href('historial', { ...s.route.params, a: p.id, de: '' }) })),
      h('div', { class: 'history' },
        h('div', { class: 'stack' },
          section({ title: 'Rondas', id: 'h-rounds' }, part(s.reports, a, 'reports', () => (m.rounds.length ? rounds(s, m, a) : empty('Todavía no se ha hecho ninguna ronda.')), 6)),
          section({ title: 'Ronda diaria', id: 'h-schedule' }, part(s.schedule, a, 'schedule', () => schedule(m.schedule, a, s)))),
        h('div', { class: 'stack' },
          m.comparable.length > 1 && compare(s, m, a),
          section({ title: 'Cambios aplicados', id: 'h-changes', note: s.changes.data?.length > 0 && plural(m.changes.length, 'cambio', 'cambios') },
            part(s.changes, a, 'changes', () => (m.changes.length ? h('ul', { class: 'changes rows' }, m.changes.map((c) => change(c, a)))
              : empty('Adarve todavía no ha cambiado nada en este equipo.')))))),
    ),
  ];
}

function summary(m) {
  if (m.trend.length < 2) return { title: m.rounds.length ? 'Solo hay una ronda: con la próxima se verá la evolución.' : 'Todavía no se ha hecho ninguna ronda.' };
  const [first, last] = [m.trend[0], m.trend.at(-1)];
  const by = last.value - first.value;
  return {
    figure: h('p', { class: 'figure figure-turn' }, h('b', null, by ? signed(by) : 'Igual')),
    title: `En ${m.trend.length} rondas, la puntuación ${by > 0 ? 'ha subido' : by < 0 ? 'ha bajado' : 'sigue'} ${by ? `de ${first.value} a ${last.value}` : `en ${last.value}`}.`,
  };
}

const rounds = (s, m, a) => table({
  caption: 'Rondas guardadas', cls: 'table-rounds', rows: m.rounds, selected: m.rounds.find((r) => r.current)?.id,
  columns: [ // el perfil solo se enseña si hay rondas de más de uno
    { id: 'main', label: 'Cuándo', cell: (r) => [h('span', { class: 'row-title' }, r.when), h('span', { class: 'note' }, r.latest ? 'La última' : [r.ago, r.partial].filter(Boolean).join(' · '))] },
    { id: 'score', label: 'Puntuación', num: true, cell: (r) => (r.score.scored ? [h('b', null, r.score.value), ` ${r.score.grade}`] : 'Sin puntuación') },
    { id: 'delta', label: 'Cambio', num: true, cell: (r) => (r.delta === null ? '—' : r.delta === 0 ? 'Igual' : signed(r.delta)) },
    { id: 'failed', label: 'Fallan', num: true, cell: (r) => r.score.failed },
    new Set(m.rounds.map((r) => r.profile)).size > 1 && { id: 'profile', label: 'Perfil', cell: (r) => r.profile },
    { id: 'open', label: 'Abrir', cell: (r) => h('span', { class: 'row-actions' },
      r.current ? h('span', { class: 'note' }, 'A la vista')
        : button({ label: 'Ver', small: true, kind: 'quiet', 'aria-label': `Ver la ronda del ${r.when}`, onClick: () => a.look(r.id) }),
      button({ label: 'Informe', small: true, kind: 'quiet', href: reportFile(s, r.id, 'html'), target: '_blank', 'aria-label': `Informe de la ronda del ${r.when}` })) },
  ].filter(Boolean),
});

function compare(s, m, a) {
  const choose = (name, label, value) => h('label', null, h('span', { class: 'note' }, label),
    h('select', { value: value?.id ?? '', onChange: (ev) => a.params({ [name]: ev.target.value }) },
      m.comparable.map((r) => h('option', { key: r.id, value: r.id }, `${r.when} · ${r.score.value}`))));
  const x = m.compare;
  return section({ title: 'Qué ha cambiado entre dos rondas', id: 'h-compare', cls: 'part-compare' },
    h('div', { class: 'compare-pick' }, choose('de', 'Desde', m.from), choose('a', 'Hasta', m.to)),
    x ? h('div', { class: 'compare-result' },
      h('p', null, x.delta ? `La puntuación pasa de ${m.from.score.value} a ${m.to.score.value} (${signed(x.delta)}).` : `La puntuación sigue en ${m.to.score.value}.`),
      ruleList('Han empeorado', x.regressions), ruleList('Se han arreglado', x.fixed),
      !x.regressions.length && !x.fixed.length && h('p', { class: 'note' }, 'Ningún control ha cambiado de estado.'))
      : part(s.compare, a, 'compare', () => null, 4));
}

const ruleList = (title, items) => items?.length > 0 && h('div', { class: 'change-list' }, h('h3', null, `${title}: ${items.length}`),
  h('ul', null, items.map((c) => h('li', { key: c.id }, h('a', { href: href('controles', { estado: 'todos', id: c.id }) }, c.title)))));

const change = (c, a) => h('li', { key: c.id, class: ['change', `change-${c.status}`] },
  h('div', { class: 'change-head' },
    h('div', null, h('p', { class: 'row-title' }, c.what), h('p', { class: 'note' }, `${c.when} · ${c.from} · ${outcome(c)}`)),
    h('span', { class: 'status' }, c.label),
    button({
      label: c.open ? 'Ocultar' : 'Ver', small: true, kind: 'quiet', 'aria-expanded': String(c.open), 'aria-label': `${c.open ? 'Ocultar' : 'Ver'} el cambio del ${c.when}`,
      onClick: () => a.params({ cambio: c.open ? '' : c.id }),
    }),
    c.canUndo && button({ label: 'Deshacer…', iconName: 'undo', small: true, onClick: () => a.undo(c.id) })),
  c.open && c.detail && part(c.detail, a, 'changes', () => changeDetail(c.detail.data)));

const outcome = (c) => [plural(c.verified, 'reparado', 'reparados'), c.failed && `${c.failed} sin efecto`, c.rolled_back && plural(c.rolled_back, 'deshecho', 'deshechos')]
  .filter(Boolean).join(', ');

const changeDetail = ({ rules, entries }) => h('div', { class: 'change-detail' },
  h('ul', { class: 'plain' }, rules.map((r) => h('li', { key: r.rule_id },
    h('a', { href: href('controles', { estado: 'todos', id: r.rule_id }) }, r.title), h('span', { class: 'note' }, ` ${outcomeLabel(r.outcome)}`),
    r.message && h('p', { class: 'note' }, r.message)))),
  h('details', null, h('summary', null, entries.length === 1 ? 'El valor que tocó' : `Los ${entries.length} valores que tocó`),
    h('ul', { class: 'steps' }, entries.map((e, i) => h('li', { key: i, class: ['value', e.rolled_back && 'is-undone'] },
      e.description, e.rolled_back && h('span', { class: 'note' }, ' deshecho'))))));

function schedule(x, a, s) {
  if (x.unsupported || x.error) return empty(x.off);
  const sudo = s.state.data?.family === 'windows' ? '' : 'sudo ';
  if (x.off) {
    return h('div', { class: 'schedule' },
      h('p', null, x.off, ' Para mirarlo cada día y avisar si algo empeora, ejecuta en la terminal:'),
      copyable(`${sudo}adarve schedule enable`, a));
  }
  const last = x.runs[x.runs.length - 1];
  const facts = [
    ['Cada día a las', x.status.at || '—'], ['La próxima', x.status.next_run || '—'],
    ['La última', last ? dateTime(last.time) : 'Todavía ninguna'], ['Avisa por', x.notify || 'Ningún canal'],
  ];
  return [
    h('dl', { class: 'figures' }, facts.map(([label, value]) => h('div', { key: label }, h('dt', null, label), h('dd', null, value)))),
    last?.errors?.length > 0 && h('p', { class: 'callout callout-warn' }, `La última dio error: ${last.errors.join('; ')}`),
  ];
}
