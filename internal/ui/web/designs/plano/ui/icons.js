// Iconos de 20 × 20 con el trazo del plano: esquinas vivas y las mismas figuras que el dibujo.

import { h } from '../../../core/vdom.js';

const PATHS = {
  resumen: ['M2.5 2.5L7 3.8 6.6 6h6.8L13 3.8l4.5-1.3L16.2 7l-2.2-.4v6.8l2.2-.4 1.3 4.5-4.5-1.3.4-2.3H6.6l.4 2.3-4.5 1.3L3.8 13l2.2.4V6.6L3.8 7z'],
  controles: ['M2.5 6h4.2v8H2.5z', 'M7.9 6h4.2v8H7.9z', 'M13.3 6h4.2l-2.1 8z'],
  plan: ['M2.5 9.5h4.2v7H2.5z', 'M13.3 9.5h4.2v7h-4.2z', 'M10 2.5v12', 'M7.7 12.2l2.3 2.4 2.3-2.4'],
  exposicion: ['M2.5 8h4.6v3.4H2.5z', 'M12.9 8h4.6v3.4h-4.6z', 'M10 17.5V3', 'M7.7 5.4L10 3l2.3 2.4'],
  historial: ['M2.5 16.5V13l3.4-1 2.7-3.4 3-.8 3-4.3h2.9v13z'],
  excepciones: ['M4.5 3.5h11v13h-11z', 'M4.5 9.6l6.1-6.1', 'M4.5 16l11-11', 'M9.4 16.5l6.1-6.1'],
  menu: ['M3 5.5h14', 'M3 10h14', 'M3 14.5h14'],
  close: ['M5 5l10 10', 'M15 5L5 15'],
  light: ['M10 6.4L13.6 10 10 13.6 6.4 10z', 'M10 2v2.2', 'M10 15.8V18', 'M2 10h2.2', 'M15.8 10H18', 'M4.6 4.6l1.5 1.5', 'M13.9 13.9l1.5 1.5', 'M15.4 4.6l-1.5 1.5', 'M6.1 13.9l-1.5 1.5'],
  dark: ['M16.4 11.9A6.8 6.8 0 0 1 8.1 3.6a6.8 6.8 0 1 0 8.3 8.3z'],
  auto: ['M3 4h14v9.5H3z', 'M7 16.5h6', 'M10 13.5v3'],
  design: ['M3 3.5h14v13H3z', 'M3 8h14', 'M8 8v8.5'],
  copy: ['M7.5 7.5h9v9h-9z', 'M4.5 12.5h-1v-9h9v1'],
  check: ['M4 10.5l4 4 8-9'],
  round: ['M16.4 10A6.4 6.4 0 1 1 14.5 5.5', 'M16.8 3v3.4h-3.4'],
  next: ['M8 5l5 5-5 5'],
  external: ['M8 4.5H4.5v11h11V12', 'M11.5 4.5h4v4', 'M15.5 4.5L9 11'],
  search: ['M9 4a5 5 0 1 0 0 10A5 5 0 0 0 9 4z', 'M12.8 12.8l3.9 3.9'],
  warn: ['M10 3l7.5 13.5h-15z', 'M10 8v4', 'M10 13.6v1.2'],
  lock: ['M5 9h10v7.5H5z', 'M7 9V6.6a3 3 0 0 1 6 0V9'],
  terminal: ['M3 4h14v12H3z', 'M6 7.6L8.4 10 6 12.4', 'M10 12.8h4'],
  download: ['M10 3v9.4', 'M6.2 8.8L10 12.6l3.8-3.8', 'M4 16.5h12'],
  undo: ['M6.6 3.6L3.2 7l3.4 3.4', 'M3.4 7h8.2a4.7 4.7 0 0 1 0 9.4H7'],
  up: ['M10 15.5v-11', 'M5.6 8.8L10 4.4l4.4 4.4'],
  down: ['M10 4.5v11', 'M5.6 11.2l4.4 4.4 4.4-4.4'],
  sort: ['M6.5 8L10 4.5 13.5 8', 'M6.5 12l3.5 3.5 3.5-3.5'],
};

export const icon = (name, cls = '') => h('svg', { class: ['icon', cls], viewBox: '0 0 20 20', 'aria-hidden': 'true', focusable: 'false' },
  (PATHS[name] ?? []).map((d) => h('path', { d })));
