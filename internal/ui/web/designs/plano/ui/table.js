// Tabla de datos: orden por columna y filas que llevan a su detalle. En el móvil cada
// fila pasa a dos renglones, sin perder ningún dato (data-label dice qué es cada uno).

import { h } from '../../../core/vdom.js';
import { icon } from './icons.js';

/** Las flechas pasan de una fila a otra. */
export function arrows(ev) {
  const step = { ArrowDown: 'nextElementSibling', ArrowUp: 'previousElementSibling' }[ev.key];
  const row = step && ev.target.matches?.('.row-link') && ev.target.closest('tr, li')?.[step];
  const link = row && row.querySelector('.row-link');
  if (!link) return;
  ev.preventDefault();
  link.focus();
}

/**
 * columns: [{id, label, sort, num, cls, cell(row)}]; order: 'columna' o
 * '-columna'; onOrder(orden) cambia el orden; onPoint(id) avisa de la fila señalada.
 */
export function table({ caption, columns, rows, order = '', onOrder, selected = '', rowClass, cls, onPoint }) {
  const next = (id) => (order === id ? `-${id}` : order === `-${id}` ? '' : id);
  return h('table', { class: ['table', cls] },
    h('caption', { class: 'sr-only' }, caption),
    h('thead', null, h('tr', null, columns.map((c) => h('th', {
      key: c.id, scope: 'col', class: [c.cls, c.num && 'num'],
      'aria-sort': c.sort && order === c.sort ? 'ascending' : c.sort && order === `-${c.sort}` ? 'descending' : undefined,
    }, c.sort && onOrder
      ? h('button', { type: 'button', class: 'sort', onClick: () => onOrder(next(c.sort)) }, c.label,
        icon(order === c.sort ? 'up' : order === `-${c.sort}` ? 'down' : 'sort'))
      : c.label)))),
    h('tbody', { onKeyDown: arrows, onPointerOver: onPoint && ((ev) => ev.pointerType !== 'touch' && onPoint(ev.target.closest('tr')?.dataset.id ?? '')), onPointerLeave: onPoint && (() => onPoint('')) },
      rows.map((row) => h('tr', { key: row.key ?? row.id, 'data-id': row.id, class: [row.id !== undefined && row.id === selected && 'is-selected', rowClass?.(row)] },
      columns.map((c) => h('td', { key: c.id, class: [`cell-${c.id}`, c.cls, c.num && 'num'], 'data-label': c.label }, c.cell(row)))))));
}
