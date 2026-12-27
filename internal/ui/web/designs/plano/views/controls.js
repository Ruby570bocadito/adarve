// Controles: qué falla, dónde está en el plano y cómo se arregla.

import { h } from '../../../core/vdom.js';
import { list, plural } from '../../../core/format.js';
import { STATUS, severityLabel } from '../../../core/model.js';
import { controlsModel, noRound, reportFile } from '../../../core/select.js';
import { detail } from '../ui/detail.js';
import { brokenFort, firstFort, fort, wallList } from '../ui/fort.js';
import { icon } from '../ui/icons.js';
import { button, empty, head, mark, skeleton } from '../ui/parts.js';
import { table } from '../ui/table.js';
import { wallsOf } from '../ui/walls.js';

const ORDERS = [['', 'Lo peor primero'], ['severidad', 'Por gravedad'], ['categoria', 'Por categoría'], ['control', 'Por nombre'], ['estado', 'Por estado']];

const SHORT = 24; // lo leído que cabe en el mismo renglón que la categoría

export function controls(s, a) {
  const m = controlsModel(s);
  if (!m) {
    const failed = s.report.status === 'error';
    return [head({ title: failed ? 'No se han podido leer los controles' : noRound(s) ? 'Todavía no hay controles que mirar' : 'Leyendo los controles' }),
      failed ? brokenFort(s, a, 'report') : noRound(s) ? firstFort(s, a, 'Los controles aparecen aquí con la primera ronda.') : skeleton(10)];
  }
  const file = (ext) => reportFile(s, s.reportId, ext);
  return [
    head({ title: title(m), actions: [
      button({ label: 'Informe', iconName: 'external', small: true, kind: 'quiet', href: file('html'), target: '_blank' }),
      button({ label: 'CSV', iconName: 'download', small: true, kind: 'quiet', href: file('csv') }),
      button({ label: 'JSON', iconName: 'download', small: true, kind: 'quiet', href: file('json') })] }),
    filters(m, s, a),
    h('div', { class: ['split', m.selected && 'has-detail'] },
      h('div', { class: 'split-main' }, rows(m, s, a)),
      m.selected ? detail(m.selected, a, () => a.params({ id: '' }), { report: s.report.data }) : index(m, s, a)),
  ];
}

/** «De 64 controles, 19 fallan y 2 hay que revisar a mano.» */
function title(m) {
  const count = (id) => m.tabs.find((t) => t.id === id)?.count ?? 0;
  const pending = ['fail', 'error', 'skipped', 'manual'].filter(count).map((k) => `${count(k)} ${k === 'fail' && count(k) === 1 ? 'falla' : STATUS[k].many}`);
  const from = `${plural(count('todos'), 'control', 'controles')}${m.filters.cat ? ` de ${m.filters.cat}` : ''}`;
  if (!count('todos')) return 'Ningún control cumple esos filtros';
  return pending.length ? `De ${from}, ${list(pending)}` : `De ${from}, ninguno falla`;
}

function filters(m, s, a) {
  const set = (name) => (ev) => a.params({ [name]: ev.target.value, id: '' });
  const pick = (name, label, any, options) => h('label', { class: ['pick', m.filters[name] && 'is-set'] }, h('span', { class: 'sr-only' }, label),
    h('select', { value: m.filters[name], onChange: set(name) }, h('option', { value: '' }, any), options.map(([v, t]) => h('option', { key: v, value: v }, t))));
  const open = !!s.ui.filtros;
  const active = ['cat', 'sev', 'arreglo'].filter((k) => m.filters[k]).length;
  return h('div', { class: 'filters', 'data-open': String(open) },
    h('div', { class: 'tabs', role: 'group', 'aria-label': 'Estado' }, m.tabs.map((t) => h('button', {
      key: t.id, type: 'button', class: 'tab', 'aria-pressed': String(t.current), onClick: () => a.params({ estado: t.id, id: '' }),
    }, t.label, ' ', h('span', { class: 'tab-count' }, t.count)))),
    h('div', { class: 'filter-row' },
      h('label', { class: 'pick pick-state' }, h('span', { class: 'sr-only' }, 'Estado'), h('select', { value: m.filters.estado, onChange: set('estado') }, m.tabs.map((t) => h('option', { key: t.id, value: t.id }, `${t.label} (${t.count})`)))),
      button({ label: active ? `Filtros (${active})` : 'Filtros', cls: 'filter-toggle', 'aria-expanded': String(open), 'aria-controls': 'mas-filtros', onClick: () => a.ui({ filtros: !open }) }),
      h('label', { class: 'search' }, icon('search'), h('span', { class: 'sr-only' }, 'Buscar controles'),
        h('input', { type: 'search', 'data-search': '', placeholder: 'Buscar por nombre, ID, técnica…', value: m.filters.q, onInput: set('q') })),
      h('div', { class: 'more-filters', id: 'mas-filtros' },
        pick('cat', 'Categoría', 'Todas las categorías', m.categories.map((c) => [c, c])),
        pick('sev', 'Gravedad', 'Cualquier gravedad', m.severities.map((x) => [x, severityLabel(x)])),
        pick('arreglo', 'Arreglo', 'Cualquier arreglo', [['auto', 'Lo repara Adarve'], ['manual', 'A mano']]),
        h('label', { class: 'pick' }, h('span', { class: 'sr-only' }, 'Orden'), h('select', { value: ORDERS.some(([v]) => v === m.order) ? m.order : '', onChange: (ev) => a.params({ orden: ev.target.value }) }, ORDERS.map(([v, t]) => h('option', { key: v, value: v }, t)))),
        m.filtered && button({ label: 'Quitar filtros', kind: 'quiet', onClick: () => a.params({ q: '', sev: '', cat: '', arreglo: '', id: '' }) }))));
}

function rows(m, s, a) {
  if (!m.rows.length) {
    return empty(m.filtered ? 'Ningún control cumple esos filtros.' : m.filters.estado === 'pendientes' ? 'No queda nada pendiente en esta ronda.' : 'No hay controles en este estado.');
  }
  const at = s.ui.at ?? '';
  return table({
    caption: 'Controles', onPoint: (id) => id !== at && a.ui({ at: id }), order: m.order, onOrder: (orden) => a.params({ orden }), selected: m.selectedId, rows: m.rows, cls: 'controls',
    columns: [
      { id: 'control', label: 'Control', sort: 'control', cell: (r) => h('div', { class: 'with-mark' }, mark(r.status, r.severity), h('a', { class: 'row-link', href: r.href, 'data-row': r.id, 'aria-current': r.id === m.selectedId ? 'true' : undefined },
        h('span', { class: 'row-title', title: r.title }, r.title),
        h('span', { class: 'row-sub' }, r.status === 'fail' ? h('span', { class: 'sr-only' }, 'Fallido. ') : `${r.statusLabel} · `,
          r.actual && r.actual.length <= SHORT && h('span', { class: 'compact-only' }, h('span', { class: 'value' }, r.actual), ' · '), `${r.category} · `, h('span', { class: 'whole' }, r.id),
          r.actual?.length > SHORT && h('span', { class: 'compact-only' }, h('span', { class: 'value is-long', title: r.actual }, r.actual))))) },
      { id: 'leido', label: 'Leído', cell: (r) => h('span', { class: 'value', title: r.actual }, r.actual || '—') },
      { id: 'gravedad', label: 'Gravedad', sort: 'severidad', cell: (r) => severityLabel(r.severity) },
      { id: 'arreglo', label: 'Arreglo', cell: (r) => (r.status === 'pass' || r.status === 'na' ? h('span', { class: 'dash' }, '—') : r.auto ? 'Adarve' : 'A mano') },
    ],
  });
}

/** Sin ficha abierta, el plano hace de índice: cada lienzo es un filtro. */
function index(m, s, a) {
  const walls = wallsOf(s.report.data);
  const at = s.ui.at ?? '';
  const onPoint = (id) => a.ui({ at: id });
  const cat = m.filters.cat;
  return h('aside', { class: 'block index', 'aria-labelledby': 'c-index' },
    h('div', { class: 'part' }, h('h2', { id: 'c-index', class: 'sr-only' }, 'Categorías en el plano'), fort(walls, { at, wall: cat, onPoint, letters: true })),
    h('div', { class: 'part' }, wallList(walls, { current: cat, at, onPoint })),
    cat && h('div', { class: 'part index-foot' }, button({ label: 'Ver todas las categorías', small: true, onClick: () => a.params({ cat: '', id: '' }) })));
}
