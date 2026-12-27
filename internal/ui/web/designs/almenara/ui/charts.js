// La puntuación a lo largo de las rondas: una línea con su escala y sus fechas.

import { h } from '../../../core/vdom.js';
import { day, plural } from '../../../core/format.js';

/**
 * El dibujo se estira al ancho que haya; los puntos y los textos van aparte,
 * para que no se deformen. bands: las líneas de las notas. Si hay dos puntos
 * con current, el tramo que los une va en el color de lo elegido.
 */
export function trend(points, { height = 44, href, bands = [] } = {}) {
  if (points.length < 2) return h('p', { class: 'note' }, 'Con dos rondas se verá aquí la evolución.');
  const values = points.map((p) => p.value);
  const lo = Math.max(0, Math.min(...values) - (bands.length ? 4 : 3));
  const hi = Math.min(100, Math.max(...values) + (bands.length ? 5 : 3));
  // En la gráfica grande cada ronda va en su fecha; en la pequeña, a pasos iguales.
  const [t0, t1] = [Date.parse(points[0].at), Date.parse(points.at(-1).at)];
  const x = (i) => (bands.length && t1 > t0 ? ((Date.parse(points[i].at) - t0) * 100) / (t1 - t0) : (i * 100) / (points.length - 1));
  const y = (v) => 100 - ((v - lo) * 100) / (hi - lo || 1);
  const line = (from, to) => 'M' + points.slice(from, to + 1).map((p, i) => `${x(from + i).toFixed(2)} ${y(p.value).toFixed(2)}`).join('L');
  const last = points.at(-1);
  const [from, to] = [points.findIndex((p) => p.current), points.findLastIndex((p) => p.current)];
  const caption = (p) => (bands.length ? day(p.at) : `${p.value} el ${day(p.at)}`);
  const label = `Puntuación en ${plural(points.length, 'ronda', 'rondas')}: de ${points[0].value} el ${day(points[0].at)} a ${last.value} el ${day(last.at)}`;
  return h('figure', { class: ['trend', bands.length > 0 && 'has-scale'], style: { '--h': `${height}px` } },
    h('div', { class: 'trend-plot', role: href ? 'group' : 'img', 'aria-label': label },
      bands.filter((b) => b.min >= lo && b.min <= hi)
        .map((b) => h('span', { key: b.grade, class: 'trend-band', 'aria-hidden': 'true', style: { '--y': `${y(b.min).toFixed(2)}%` } }, h('i', null, `${b.min} ${b.grade}`))),
      h('svg', { viewBox: '0 0 100 100', preserveAspectRatio: 'none', 'aria-hidden': 'true' },
        h('path', { class: 'trend-line', d: line(0, points.length - 1) }), to > from && h('path', { class: 'trend-line is-chosen', d: line(from, to) })),
      points.map((p, i) => h(href ? 'a' : 'span', {
        key: p.id, class: ['trend-dot', i === points.length - 1 && 'is-last', p.current && 'is-current'], href: href?.(p), title: `${day(p.at)}: ${p.value} ${p.grade}`,
        'aria-label': href ? `Ronda del ${day(p.at)}: ${p.value} ${p.grade}` : undefined, style: { '--x': `${x(i).toFixed(2)}%`, '--y': `${y(p.value).toFixed(2)}%` },
      }, href && h('span', { class: 'trend-value', 'aria-hidden': 'true' }, p.value)))),
    h('figcaption', { 'aria-hidden': 'true' }, h('span', null, caption(points[0])), h('span', null, caption(last))));
}
