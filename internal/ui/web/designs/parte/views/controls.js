// Controles: qué falla, qué se ha leído y quién puede arreglarlo.

import { h } from '../../../core/vdom.js';
import { num } from '../../../core/format.js';
import { severityLabel } from '../../../core/model.js';
import { controlsModel, reportFile } from '../../../core/select.js';
import { detail } from '../ui/detail.js';
import { resueltos, elegidos, reparables } from '../ui/eleccion.js';
import { conGrupo } from '../ui/grupos.js';
import { icon } from '../ui/icons.js';
import { marcado } from '../ui/lapiz.js';
import { button, cuando, empty, head, severity, sinRonda, status, tabs } from '../ui/parts.js';
import { parrafo, prosa } from '../ui/prosa.js';
import { table } from '../ui/table.js';
import { deControles, entradaDeControles } from '../ui/titulares.js';

export function controls(s, a) {
  if (!s.report.data) return sinRonda(s, a, 'Controles', 'La primera ronda dirá qué falla en este equipo.');
  const m = conGrupo(controlsModel(s), s);
  const file = (ext) => reportFile(s, s.reportId, ext);
  return h('div', { class: ['hoja-lista', m.selected && 'con-ficha'] },
    head({
      margin: cuando(s), title: prosa(deControles(s)), lead: parrafo(entradaDeControles(s)),
      actions: [button({ label: 'Informe', small: true, href: file('html'), target: '_blank' }), button({ label: 'CSV', small: true, href: file('csv') }), button({ label: 'JSON', small: true, href: file('json') })],
    }),
    filters(m, a),
    h('div', { class: 'reparto' }, h('div', { class: 'lista' }, rows(m, s, a)), m.selected && detail(m.selected, s, a, () => a.params({ id: '' }))));
}

function filters(m, a) {
  const set = (name) => (ev) => a.params({ [name]: ev.target.value, id: '' });
  const pick = (name, label, options) => h('label', { class: ['elige', m.filters[name] && 'es-puesto'] }, h('span', { class: 'sr-only' }, label),
    h('select', { value: m.filters[name], onChange: set(name) }, h('option', { value: '' }, label), options.map(([v, t]) => h('option', { key: v, value: v }, t))));
  return h('div', { class: 'filtros' },
    tabs('Estado', m.tabs, (estado) => a.params({ estado, id: '' })),
    h('div', { class: 'filtros-fila' },
      h('label', { class: 'busca' }, icon('search'), h('span', { class: 'sr-only' }, 'Buscar controles'),
        h('input', { type: 'search', 'data-search': '', placeholder: 'Buscar por nombre, ID o técnica', value: m.filters.q, onInput: set('q') })),
      pick('cat', 'Categoría', m.categories.map((c) => [c, c])),
      pick('sev', 'Severidad', m.severities.map((x) => [x, severityLabel(x)])),
      pick('arreglo', 'Arreglo', [['auto', 'Lo repara Adarve'], ['manual', 'A mano']]),
      h('p', { class: 'filtros-cuenta nota', role: 'status' }, `${num(m.rows.length)} de ${num(m.total)}`)),
    (m.grupo || m.filtered) && h('div', { class: 'filtros-puestos' },
      m.grupo && h('p', null, 'Solo los ', m.grupo.label, '.'),
      button({ label: m.grupo ? 'Ver todos' : 'Quitar los filtros', kind: 'quiet', small: true, onClick: () => a.params({ q: '', sev: '', cat: '', arreglo: '', grupo: '', id: '' }) })));
}

/** Quién lo arregla. A lápiz, lo que no se hace sin ti; tachado, lo que ya has elegido reparar. */
function who(r, waves, chosen, done) {
  const waits = r.status === 'manual' ? 'Revisar' : r.status !== 'fail' ? '' : !r.auto ? 'A mano' : r.remote && waves.has(r.id) ? 'Acceso remoto' : '';
  if (done.has(r.id)) return 'Parece resuelto';
  if (chosen.has(r.id)) return marcado(`c-${r.id}`, 'hecho', waits || `Adarve, ola ${waves.get(r.id)}`);
  if (waits) return marcado(`c-${r.id}`, 'decide', waits);
  return r.status !== 'fail' ? h('span', { class: 'nota nada' }, '—') : waves.has(r.id) ? `Adarve, ola ${waves.get(r.id)}` : 'No se puede aquí';
}

function rows(m, s, a) {
  if (!m.rows.length) return empty(m.filtered ? 'Ningún control cumple esos filtros.' : m.filters.estado === 'pendientes' ? 'No queda nada pendiente en esta ronda.' : 'No hay controles en este estado.');
  const waves = new Map(reparables(s).map((x) => [x.id, x.ola]));
  const chosen = new Set(elegidos(s));
  const done = new Set(resueltos(s));
  const mixed = new Set(m.rows.map((r) => r.status)).size > 1 || ['pendientes', 'todos'].includes(m.filters.estado);
  return table({
    caption: 'Controles', cls: 'tabla-controles', order: m.order, onOrder: (orden) => a.params({ orden }), selected: m.selectedId, rows: m.rows,
    columns: [
      { id: 'ident', label: 'Identificador', cell: (r) => h('span', { class: 'ident' }, r.id) },
      { id: 'control', label: 'Control', sort: 'control', cell: (r) => h('a', { class: 'fila-enlace', href: r.href, 'data-row': r.id, 'aria-current': r.id === m.selectedId ? 'true' : undefined }, r.title) },
      { id: 'gravedad', label: 'Severidad', sort: 'severidad', cell: (r) => severity(r.severity) },
      mixed && { id: 'estado', label: 'Estado', sort: 'estado', cell: (r) => status(r.status, r.statusLabel) },
      { id: 'categoria', label: 'Categoría', sort: 'categoria', cell: (r) => r.category },
      { id: 'leido', label: 'Leído', cell: (r) => (r.actual ? h('span', { class: 'valor', title: r.actual }, r.actual) : h('span', { class: 'nota nada' }, '—')) },
      { id: 'arreglo', label: 'Arreglo', cell: (r) => who(r, waves, chosen, done) },
    ].filter(Boolean),
  });
}
