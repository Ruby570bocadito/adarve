// Iconos de línea de 20 × 20. Solo donde un texto no cabe o no basta: las
// secciones, los estados y las gravedades van escritos.

import { h } from '../../../core/vdom.js';

const PATHS = {
  menu: ['M3.5 6.5h13', 'M3.5 13.5h13'],
  close: ['M5 5l10 10', 'M15 5L5 15'],
  copy: ['M7 7h9v9H7z', 'M4 12.5V4h8.5'],
  check: ['M4 10.5l4 4 8-9'],
  next: ['M4 10h11.5', 'M11 5.5l4.5 4.5-4.5 4.5'],
  search: ['M9 4a5 5 0 1 0 0 10A5 5 0 0 0 9 4z', 'M12.8 12.8l3.7 3.7'],
  warn: ['M10 3.5l7 12.5H3z', 'M10 8.2v3.6', 'M10 13.8v.2'],
  lock: ['M5 9h10v7.5H5z', 'M7 9V6.8a3 3 0 0 1 6 0V9'],
  up: ['M10 15.5v-11', 'M5.6 8.8L10 4.4l4.4 4.4'],
  down: ['M10 4.5v11', 'M5.6 11.2l4.4 4.4 4.4-4.4'],
  sort: ['M6.5 8L10 4.5 13.5 8', 'M6.5 12l3.5 3.5 3.5-3.5'],
};

export const icon = (name, cls = '') => h('svg', { class: ['icono', cls], viewBox: '0 0 20 20', 'aria-hidden': 'true', focusable: 'false' },
  (PATHS[name] ?? []).map((d) => h('path', { d })));
