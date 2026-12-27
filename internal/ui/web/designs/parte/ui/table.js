// Tabla de asientos. La primera columna cae en el margen de la hoja (horas,
// identificadores, puertos); en el móvil cada fila se dobla en dos líneas, según
// el nombre de sus celdas (c-…), sin perder ninguna. Los papeles van escritos
// porque una tabla doblada con CSS deja de serlo para un lector de pantalla.

import { h } from '../../../core/vdom.js';
import { icon } from './icons.js';

/** Las flechas pasan de una fila a otra. */
function arrows(ev) {
  const step = { ArrowDown: 1, ArrowUp: -1 }[ev.key];
  if (!step || !ev.target.matches?.('.fila-enlace')) return;
  const links = [...ev.currentTarget.querySelectorAll('.fila-enlace')];
  const next = links[links.indexOf(ev.target) + step];
  if (!next) return;
  ev.preventDefault();
  next.focus();
}

/**
 * columns: [{id, label, sort, num, cell(row)}]; order: 'columna' o '-columna'.
 * groups: [{id, title, note, rows}], en vez de rows, para separar la tabla en partes.
 * under(row): una segunda fila con observaciones, a todo lo ancho.
 */
export function table({ caption, columns, rows, groups, order = '', onOrder, selected = '', rowClass, under, cls }) {
  const next = (id) => (order === id ? `-${id}` : order === `-${id}` ? '' : id);
  const line = (row) => {
    const id = row.key ?? row.id;
    const more = under?.(row);
    return [h('tr', { key: id, role: 'row', class: [row.id && row.id === selected && 'es-elegida', more && 'con-nota', rowClass?.(row)] },
      columns.map((c) => h('td', { key: c.id, role: 'cell', 'data-nombre': c.label, class: [`c-${c.id}`, c.num && 'num'] }, c.cell(row)))),
    more && h('tr', { key: `${id}-nota`, role: 'row', class: ['fila-nota', row.id && row.id === selected && 'es-elegida', rowClass?.(row)] }, h('td', { class: 'c-hueco', role: 'cell' }), h('td', { class: 'c-nota', role: 'cell', colspan: String(columns.length - 1) }, more))];
  };
  return h('table', { class: ['tabla', cls], role: 'table', onKeyDown: arrows },
    h('caption', { class: 'sr-only' }, caption),
    h('thead', { role: 'rowgroup' }, h('tr', { role: 'row' }, columns.map((c) => h('th', {
      key: c.id, scope: 'col', role: 'columnheader', class: [`c-${c.id}`, c.num && 'num'],
      'aria-sort': c.sort && order === c.sort ? 'ascending' : c.sort && order === `-${c.sort}` ? 'descending' : undefined,
    }, c.sort && onOrder
      ? h('button', { type: 'button', class: ['orden-columna', order.replace('-', '') === c.sort && 'es-orden'], onClick: () => onOrder(next(c.sort)) }, c.label,
        icon(order === c.sort ? 'up' : order === `-${c.sort}` ? 'down' : 'sort'))
      : c.oculta ? h('span', { class: 'sr-only' }, c.label) : c.label)))),
    groups ? groups.map((g) => h('tbody', { key: g.id, role: 'rowgroup' }, h('tr', { class: 'fila-grupo', role: 'row' }, h('td', { class: 'c-hueco', role: 'cell' }), h('th', { class: 'c-grupo', role: 'rowheader', colspan: String(columns.length - 1), scope: 'rowgroup' }, h('b', null, g.title), g.note && h('span', { class: 'nota' }, g.note))), g.rows.map(line)))
      : h('tbody', { role: 'rowgroup' }, rows.map(line)));
}
