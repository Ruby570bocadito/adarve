// Iconos de línea de 20 × 20 y marcas de estado, dibujados para esta consola.

import { h } from '../../../core/vdom.js';

const PATHS = {
  // Secciones: una torre, la lista de la ronda, una ola, un barco, un reloj y un plazo.
  resumen: ['M6.4 16.8L7.3 7.8h5.4l.9 9', 'M6.5 7.8V4.2h1.7v1.5h1V4.2h1.6v1.5h1V4.2h1.7v3.6z', 'M3 16.8h14', 'M10 12.4v1.8'],
  controles: ['M8.5 5h8', 'M8.5 10h8', 'M8.5 15h8', 'M3 5l1.2 1.2L6.2 4', 'M3 10l1.2 1.2L6.2 9', 'M3 15l1.2 1.2L6.2 14'],
  plan: ['M2.6 12.4C4 7.8 7.2 4.9 10.9 5.3c3.2.4 4.6 3 3.7 4.9-.7 1.5-2.9 1.5-3.2 0-.2-1 .5-1.7 1.3-1.7', 'M2.6 15.6c1.6 0 2.1-1.3 3.7-1.3s2.1 1.3 3.7 1.3 2.1-1.3 3.7-1.3 2.1 1.3 3.7 1.3'],
  exposicion: ['M3 12.6h14l-2.2 4H5.2z', 'M9.4 12.6V3.2', 'M9.4 4.2c3.4 1 5 3.2 5.3 6.2H9.4z'],
  historial: ['M10 3.2a6.8 6.8 0 1 0 0 13.6 6.8 6.8 0 0 0 0-13.6z', 'M10 6.2V10l2.6 1.7'],
  excepciones: ['M4 5h12v11.5H4z', 'M4 8.6h12', 'M7.2 3.2v3.2', 'M12.8 3.2v3.2', 'M7.6 12.5l1.7 1.7 3.2-3.3'],
  round: ['M7 8.2h6v6.2H7z', 'M7.7 8.2a2.3 2.3 0 0 1 4.6 0', 'M10 5.8V3.4', 'M6 14.4h8', 'M10 10.2v2.2'],
  menu: ['M4 6h12', 'M4 10h12', 'M4 14h12'],
  close: ['M5.5 5.5l9 9', 'M14.5 5.5l-9 9'],
  light: ['M10 6.8a3.2 3.2 0 1 0 0 6.4 3.2 3.2 0 0 0 0-6.4z', 'M10 2.8v1.2', 'M10 16v1.2', 'M2.8 10H4', 'M16 10h1.2', 'M4.9 4.9l.9.9', 'M14.2 14.2l.9.9', 'M15.1 4.9l-.9.9', 'M5.8 14.2l-.9.9'],
  dark: ['M15.8 11.7A6.4 6.4 0 0 1 8.3 4.2a6.4 6.4 0 1 0 7.5 7.5z'],
  auto: ['M3.2 4.8h13.6v8.4H3.2z', 'M7.6 16.2h4.8', 'M10 13.2v3'],
  design: ['M3.6 4h12.8v12H3.6z', 'M3.6 8.2h12.8', 'M8.2 8.2V16'],
  copy: ['M7.2 7.2h8.6v8.6H7.2z', 'M4.2 12.4V4.2h8.2'],
  check: ['M4.2 10.4l3.9 3.9 7.7-8.6'],
  next: ['M4 10h11.5', 'M11.6 6l4 4-4 4'],
  external: ['M8.2 4.8H4.8v10.4h10.4v-3.4', 'M11.6 4.6h3.8v3.8', 'M15 5L9.2 10.8'],
  search: ['M9 4.2a4.8 4.8 0 1 0 0 9.6 4.8 4.8 0 0 0 0-9.6z', 'M12.6 12.6l3.6 3.6'],
  warn: ['M10 3.8l6.8 12H3.2z', 'M10 8.4v3.4', 'M10 13.7v.2'],
  lock: ['M5.2 9.2h9.6v7H5.2z', 'M7.2 9.2V6.9a2.8 2.8 0 0 1 5.6 0v2.3'],
  download: ['M10 3.8v8.6', 'M6.6 9.2l3.4 3.4 3.4-3.4', 'M4.2 16.2h11.6'],
  up: ['M10 15.2V5', 'M6 9l4-4 4 4'],
  down: ['M10 4.8V15', 'M6 11l4 4 4-4'],
  sort: ['M7 8l3-3 3 3', 'M7 12l3 3 3-3'],
  undo: ['M4.6 8.4h7a3.8 3.8 0 0 1 0 7.6H7.2', 'M7.6 5.2L4.4 8.4l3.2 3.2'],
};

export const icon = (name, cls = '') => h('svg', { class: ['icon', cls], viewBox: '0 0 20 20', 'aria-hidden': 'true', focusable: 'false' },
  (PATHS[name] ?? []).map((d) => h('path', { d })));

// Las marcas repiten los signos de la costa: fuego lo que falla, niebla lo que
// no se ha podido evaluar y gallardete lo que hay que revisar a mano.
const FLAME = ['M8 15C5.2 15 3.5 13.3 3.5 10.8C3.5 8.2 6.2 6.8 6.6 4.2C6.7 3 6.6 2 7 1C8.9 2.4 9.9 4.3 9.9 6.2C9.9 6.8 9.8 7.3 9.6 7.7C10.3 7.3 10.8 6.6 10.9 5.8C12 7.3 12.5 8.9 12.5 10.8C12.5 13.3 10.8 15 8 15Z',
  'M8 15C6.3 15 5.3 13.9 5.3 12.3C5.3 10.5 7.2 9.7 7.6 7.4C8.9 8.5 9.3 9.5 9.3 10.5C9.8 10.3 10.1 9.9 10.2 9.4C10.6 10.3 10.8 11.2 10.8 12.3C10.8 13.9 9.7 15 8 15Z'];
const MARKS = {
  error: ['M2.5 4h11v1.9h-11z', 'M4.5 7.5h9v1.9h-9z', 'M2.5 11h6v1.9h-6z'],
  skipped: ['M3.45 4h7.1a.95 .95 0 0 1 0 1.9h-7.1a.95 .95 0 0 1 0-1.9z', 'M5.45 7.5h7.1a.95 .95 0 0 1 0 1.9h-7.1a.95 .95 0 0 1 0-1.9z', 'M3.45 11h7.1a.95 .95 0 0 1 0 1.9h-7.1a.95 .95 0 0 1 0-1.9z'],
  manual: ['M4 2h1.3v12.5H4z', 'M5.3 2.6l7.7 2.9-7.7 2.9z'],
  exception: ['M3 3h10v10.5H3zM4.4 6.3v5.8h7.2V6.3z'],
  pass: ['M3 8.7l1.2-1.2 2.7 2.7 5.5-6 1.2 1.1-6.7 7.3z'],
  na: ['M3.5 7.2h9v1.6h-9z'],
};

/** El fuego de una gravedad: la superficie crece con lo que pesa, como en la costa. Sin arder, en gris. */
export const flame = (id, lit = true) => h('svg', { class: ['mark-flame', `flame-${id}`, !lit && 'is-cold'], viewBox: '0 0 16 16', 'aria-hidden': 'true' }, FLAME.map((d, i) => h('path', { class: `flame-${i + 1}`, d })));
export const mark = (status) => h('svg', { class: ['mark', `mark-${status}`], viewBox: '0 0 16 16', 'aria-hidden': 'true' }, status === 'fail' ? FLAME.map((d, i) => h('path', { class: `flame-${i + 1}`, d })) : (MARKS[status] ?? []).map((d) => h('path', { d })));
