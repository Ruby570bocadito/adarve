// Controles: buscar, filtrar y entender cada comprobación.

import { h } from '../../../core/vdom.js';
import { list } from '../../../core/format.js';
import { countBy, severityLabel } from '../../../core/model.js';
import { href } from '../../../core/router.js';
import { controlsModel, jobModel, noRound, reportFile } from '../../../core/select.js';
import { coast, coastModel, farCoast, towerText } from '../ui/coast.js';
import { detail } from '../ui/detail.js';
import { icon } from '../ui/icons.js';
import { button, empty, firstRound, part, sea, severity, sky, status } from '../ui/parts.js';
import { table } from '../ui/table.js';

const ORDERS = [['severidad', 'Por gravedad'], ['control', 'Por nombre'], ['estado', 'Por estado'], ['categoria', 'Por categoría']];

export function controls(s, a) {
  const m = controlsModel(s);
  if (!m) {
    if (noRound(s)) return [firstRound(s, a, { strip: farCoast(s) }), sea()];
    return [
      sky({ strip: farCoast(s), title: s.report.status === 'error' ? 'No se han podido leer los controles.' : 'Leyendo los controles…' }),
      sea(part(s.report, a, 'report', () => null, 10)),
    ];
  }
  const file = (label, iconName, ext, more) => button({ label, iconName, kind: 'quiet', small: true, href: reportFile(s, s.reportId, ext), ...more });
  const job = jobModel(s);
  const towers = coastModel(s, job?.scan && job.running ? { checked: job.checked } : {});
  const at = towers.find((t) => t.name === (s.ui.torre || m.filters.cat));
  return [
    sky({
      title: headline(s, m), brief: headline(s, m, true),
      sub: h('span', { class: 'sub-reading', 'aria-hidden': at ? 'true' : undefined },
        at ? [h('b', null, at.name), ` ${towerText(at)}`] : `${m.total} controles del perfil ${s.report.data.profile.name}`),
      end: h('div', { class: 'head-actions' }, file('Informe', 'external', 'html', { target: '_blank' }), file('CSV', 'download', 'csv'), file('JSON', 'download', 'json')),
      strip: h('div', { class: 'strip strip-slim' }, coast({
        towers, size: 'slim', pointed: s.ui.torre, current: m.filters.cat, onPoint: (torre) => a.ui({ torre }),
        done: job?.scan && job.running ? job.done : null, label: 'Filtrar por categoría',
        // Pulsar otra vez la misma torre quita el filtro.
        href: (t) => href('controles', { ...s.route.params, id: '', cat: t.name === m.filters.cat ? '' : t.name }),
      })),
    }),
    sea(filters(m, a), h('div', { class: ['split', m.selected && 'has-detail'] },
      h('div', { class: 'split-main' }, rows(m, a)), m.selected && detail(m.selected, a, () => a.params({ id: '' })))),
  ];
}

/** short: el del móvil, con lo que falla y lo que está sin evaluar; lo demás lo cuentan las pestañas. */
function headline(s, m, short = false) {
  const { cat } = m.filters;
  const n = countBy(s.report.data.results.filter((r) => !cat || r.rule.category === cat), (r) => r.status);
  const blind = (n.skipped ?? 0) + (n.error ?? 0);
  const noun = short && cat ? '' : n.fail === 1 ? ' control' : ' controles';
  const parts = [
    n.fail && `${n.fail}${noun} ${n.fail === 1 ? 'falla' : 'fallan'}`,
    blind && `${blind} ${blind === 1 ? 'está' : 'están'} sin evaluar`,
    n.manual && `${n.manual} ${n.manual === 1 ? 'se revisa' : 'se revisan'} a mano`,
  ].filter(Boolean).slice(0, short ? 2 : 3);
  return `${cat ? `${cat}: ` : ''}${parts.length ? list(parts) : cat ? 'nada pendiente' : 'No queda nada pendiente'}.`;
}

function filters(m, a) {
  const set = (name) => (ev) => a.params({ [name]: ev.target.value, id: '' });
  const pick = (name, label, options, value = m.filters[name], onChange = set(name)) => h('label', { class: `pick pick-${name}` }, h('span', { class: 'sr-only' }, label),
    h('select', { value, onChange }, h('option', { value: '' }, label), options.map(([v, t]) => h('option', { key: v, value: v }, t))));
  return h('div', { class: 'filters' },
    h('div', { class: 'tabs', role: 'group', 'aria-label': 'Estado' }, m.tabs.map((t) => h('button', {
      key: t.id, type: 'button', class: 'tab', 'aria-pressed': String(t.current), onClick: () => a.params({ estado: t.id, id: '' }),
    }, h('span', null, t.label, ' ', h('span', { class: 'tab-count' }, t.count))))),
    h('div', { class: 'filter-row' },
      h('label', { class: 'search' }, icon('search'), h('span', { class: 'sr-only' }, 'Buscar controles'),
        h('input', { type: 'search', 'data-search': '', placeholder: 'Buscar por nombre, ID, técnica…', value: m.filters.q, onInput: set('q') })),
      h('div', { class: 'picks' },
        pick('cat', 'Categoría', m.categories.map((c) => [c, c])),
        pick('sev', 'Gravedad', m.severities.map((x) => [x, severityLabel(x)])),
        pick('arreglo', 'Arreglo', [['auto', 'Lo repara Adarve'], ['manual', 'A mano']]),
        // En el móvil la tabla no tiene cabecera donde pulsar.
        pick('orden', 'Orden', ORDERS, m.order, (ev) => a.params({ orden: ev.target.value }))),
      m.filtered && button({ label: 'Quitar filtros', kind: 'quiet', class: 'btn btn-quiet clear', onClick: () => a.params({ q: '', sev: '', cat: '', arreglo: '', id: '' }) })));
}

function rows(m, a) {
  if (!m.rows.length) {
    return empty(m.filtered ? 'Ningún control cumple esos filtros.'
      : m.filters.estado === 'pendientes' ? 'No queda nada pendiente en esta ronda.' : 'No hay controles en este estado.');
  }
  return table({
    caption: 'Controles', cls: `table-controls${m.filters.estado === 'todos' ? ' is-mixed' : ''}`, order: m.order, onOrder: (orden) => a.params({ orden }), selected: m.selectedId, rows: m.rows,
    columns: [
      { id: 'main', label: 'Control', sort: 'control', cell: (r) => h('a', { class: 'row-link', href: r.href, 'data-row': r.id, 'aria-current': r.id === m.selectedId ? 'true' : undefined },
        h('span', { class: 'row-title' }, r.title), h('span', { class: 'id' }, r.id)) },
      { id: 'severity', label: 'Gravedad', sort: 'severidad', cell: (r) => severity(r.severity, r.status === 'fail') },
      { id: 'status', label: 'Estado', sort: 'estado', cell: (r) => status(r.status, r.statusLabel) },
      { id: 'category', label: 'Categoría', sort: 'categoria', cls: 'col-optional', cell: (r) => r.category },
      { id: 'read', label: 'Leído', cls: 'col-optional', cell: (r) => h('span', { class: 'value', title: r.actual }, r.actual || '—') },
      { id: 'fix', label: 'Arreglo', cls: 'col-optional', cell: (r) => (r.status === 'pass' || r.status === 'na' ? '—' : r.auto ? 'Adarve' : 'A mano') },
    ],
  });
}
