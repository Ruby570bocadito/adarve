// Tabla de datos: cabecera fija, orden por columna y filas que llevan a su
// detalle. En el móvil cada fila pasa a dos líneas; las etiquetas van en data-label.

import { h } from '../../../core/vdom.js';
import { icon } from './icons.js';

/** Las flechas pasan de una fila a otra. */
function arrows(ev) {
  const step = { ArrowDown: 'nextElementSibling', ArrowUp: 'previousElementSibling' }[ev.key];
  const row = step && ev.target.matches?.('.row-link') && ev.target.closest('tr')[step];
  if (!row) return;
  ev.preventDefault();
  row.querySelector('.row-link')?.focus();
}

/**
 * columns: [{id, label, sort, num, cls, cell(row)}]; order: 'columna' o
 * '-columna'; onOrder(orden) cambia el orden.
 */
export function table({ caption, columns, rows, order = '', onOrder, selected = '', rowClass, cls }) {
  const next = (id) => (order === id ? `-${id}` : order === `-${id}` ? '' : id);
  return h('div', { class: 'table-wrap' }, h('table', { class: ['table', cls] },
    h('caption', { class: 'sr-only' }, caption),
    h('thead', null, h('tr', null, columns.map((c) => h('th', {
      key: c.id, scope: 'col', class: [`col-${c.id}`, c.cls, c.num && 'num'],
      'aria-sort': c.sort && order === c.sort ? 'ascending' : c.sort && order === `-${c.sort}` ? 'descending' : undefined,
    }, c.sort && onOrder
      ? h('button', { type: 'button', class: 'sort', onClick: () => onOrder(next(c.sort)) }, c.label, icon(order === c.sort ? 'up' : order === `-${c.sort}` ? 'down' : 'sort'))
      : c.label)))),
    h('tbody', { onKeyDown: arrows }, rows.map((row) => h('tr', { key: row.id ?? row.key, class: [row.id !== undefined && row.id === selected && 'is-selected', rowClass?.(row)] },
      columns.map((c) => h('td', { key: c.id, class: [`col-${c.id}`, c.cls, c.num && 'num'], 'data-label': c.label }, c.cell(row))))))));
}
