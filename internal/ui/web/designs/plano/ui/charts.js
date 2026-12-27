// El perfil: la puntuación ronda a ronda, como un corte del terreno. Cada ronda es un
// escalón, porque entre una y otra no se sabe nada, y el rayado va bajo la línea, no hasta
// el cero: la altura se lee en los números.

import { h } from '../../../core/vdom.js';
import { day, plural } from '../../../core/format.js';

const near = (v) => Math.round(v * 100) / 100;

/** points [{id, at, value, grade}], de la más antigua a la más reciente. */
export function trend(points, { href, current = '', every = false } = {}) {
  if (points.length < 2) return h('p', { class: 'note' }, 'Con dos rondas se verá aquí la evolución.');
  const values = points.map((p) => p.value);
  const lo = Math.max(0, Math.min(...values) - 4);
  const hi = Math.min(100, Math.max(...values) + 2);
  const w = 100 / points.length;
  const y = (v) => near(100 - ((v - lo) * 100) / (hi - lo || 1));
  const steps = points.flatMap((p, i) => [[near(i * w), y(p.value)], [near((i + 1) * w), y(p.value)]]);
  const under = [...steps].reverse().map(([x, v]) => `${x}% calc(${v}% + 9px)`);
  const last = points.length - 1;
  const label = `Puntuación en ${plural(points.length, 'ronda', 'rondas')}: de ${points[0].value} el ${day(points[0].at)} a ${points[last].value} el ${day(points[last].at)}`;
  return h('figure', { class: ['trend', every && 'is-full'], role: 'group', 'aria-label': label },
    h('div', { class: 'trend-plot' },
      h('i', { class: 'trend-soil', style: { '--soil': `polygon(${[...steps.map(([x, v]) => `${x}% ${v}%`), ...under].join(', ')})` }, 'aria-hidden': 'true' }),
      h('svg', { viewBox: '0 0 100 100', preserveAspectRatio: 'none', 'aria-hidden': 'true', focusable: 'false' },
        h('path', { class: 'trend-line', d: steps.map(([x, v], i) => `${i ? 'L' : 'M'}${x} ${v}`).join('') })),
      points.map((p, i) => h(href ? 'a' : 'span', {
        key: p.id, class: ['trend-step', p.id === current && 'is-current', (every || i === 0 || i === last) && 'has-value'], href: href?.(p), title: `${day(p.at)}: ${p.value} ${p.grade}`,
        'aria-label': href ? `Ronda del ${day(p.at)}: ${p.value}` : undefined, style: { '--x': `${near(i * w)}%`, '--w': `${near(w)}%`, '--y': `${y(p.value)}%` },
      }, h('span', { class: 'trend-value' }, p.value)))),
    h('figcaption', { 'aria-hidden': 'true' }, every ? points.map((p) => h('span', { key: p.id }, day(p.at))) : [h('span', null, day(points[0].at)), h('span', null, day(points[last].at))]));
}
