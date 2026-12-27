// Piezas pequeñas que comparten todas las pantallas.

import { h } from '../../../core/vdom.js';
import { signed } from '../../../core/format.js';
import { severityLabel } from '../../../core/model.js';
import { icon } from './icons.js';

/**
 * La marca de un control, la misma que lleva su piedra en el plano: bloque si se cumple,
 * brecha si falla (más honda cuanto más grave) y un dibujo distinto para cada otro estado.
 */
const DEPTH = { critical: 16, high: 12, medium: 8.5, low: 5.5, info: 4 };
const LINES = { exception: 'M.5 5L4.5 .5M.5 9.5L8.5 .5M2.5 11.5L9.5 3.7M6.5 11.5L9.5 8.2', error: 'M.5 .5L9.5 11.5M9.5 .5L.5 11.5', manual: 'M5 6h.01' };
export function mark(status, severity = 'medium', next = false, key) {
  const kind = next ? 'next' : status;
  return h('svg', { key, class: ['mark', `mark-${kind}`, kind === 'fail' && `sev-${severity}`], viewBox: '0 0 10 16', 'aria-hidden': 'true', focusable: 'false' },
    kind === 'fail' ? h('path', { class: 'gap', d: `M0 0H10L5 ${DEPTH[severity] ?? 8}z` })
      : h('path', { class: 'body', d: kind === 'pass' ? 'M0 0H10V12H0z' : 'M.5 .5H9.5V11.5H.5z' }),
    LINES[kind] && h('path', { class: 'lines', d: LINES[kind] }));
}

/** La gravedad de algo que falla, con su marca. */
export const severity = (id) => h('span', { class: 'marked' }, mark('fail', id), severityLabel(id));

/** Un botón o, con href, un enlace con el mismo aspecto. */
export function button({ label, iconName, kind = 'plain', small = false, href, cls, ...rest }) {
  const all = ['btn', `btn-${kind}`, small && 'btn-small', !label && 'btn-icon', cls];
  const inner = [iconName && icon(iconName), label && h('span', null, label)];
  return href ? h('a', { class: all, href, ...rest }, inner) : h('button', { type: 'button', class: all, ...rest }, inner);
}

/** La diferencia con otra ronda: siempre dice con cuál. */
export const delta = (value, since, before) => h('span', { class: 'delta' }, h('b', null, value === 0 ? 'Igual' : signed(value)),
  value === 0 ? ` que ${since}` : ` desde ${since}`, before !== undefined && value !== 0 && h('span', { class: 'note' }, ` (${before})`));

export const scoreText = (score) => (score?.scored ? [h('b', null, score.value), ' ', h('span', { class: 'grade' }, score.grade)] : 'Sin puntuación');

/** Un texto para copiar: órdenes, rutas. */
export const copyable = (text, a, label = 'Copiar') => h('div', { class: 'code' },
  h('pre', { tabindex: '0' }, h('code', null, text)),
  button({ label, iconName: 'copy', small: true, onClick: () => a.copy(text, 'Copiado.') }));

/** El trozo de una pantalla que depende de un dato: cargando, con error o con su contenido. */
export function part(resource, a, name, content, waiting = skeleton(4)) {
  if (resource.data) return [resource.status === 'error' && problem(resource, a, name, true), content()];
  if (resource.status === 'error') return problem(resource, a, name, false);
  return waiting;
}

const problem = (resource, a, name, stale) => h('div', { class: 'problem', role: 'alert' },
  icon('warn'), h('p', null, h('b', null, stale ? 'No se ha podido actualizar; esto es lo último que se leyó. ' : 'No se ha podido leer. '), resource.error),
  button({ label: 'Reintentar', small: true, onClick: () => a.reload(name) }));

export const skeleton = (lines) => h('div', { class: 'skeleton', 'aria-busy': 'true', 'aria-label': 'Cargando' },
  Array.from({ length: lines }, (_, i) => h('i', { key: i, style: { '--w': `${[92, 74, 84, 61, 88, 70][i % 6]}%` } })));

/** Un título que puede ocupar dos renglones: el segundo nunca empieza por el punto que separa. */
export const wrapped = (text) => text.replaceAll(' · ', '\u00a0· ');

export const empty = (text, action) => h('div', { class: 'empty' }, h('p', null, text), action);

/** Un apartado con su título. */
export const section = ({ key, title, id, note, action, cls }, ...children) => h('section', { key: key ?? id, class: ['part', cls], 'aria-labelledby': id },
  h('div', { class: 'part-head' }, h('h2', { id }, title), note && h('p', { class: 'note' }, note), action && h('div', { class: 'part-action' }, action)), children);

export const head = ({ title, sub, actions }) => h('header', { class: 'head' },
  h('div', { class: 'head-text' }, h('h1', { tabindex: '-1' }, title), sub && h('p', { class: 'sub' }, sub)),
  actions && h('div', { class: 'head-actions' }, actions));
