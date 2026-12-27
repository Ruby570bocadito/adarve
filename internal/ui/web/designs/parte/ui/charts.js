// La evolución de la puntuación, dibujada con sus propias cifras: cada número
// está a la altura que vale. Las rayas son las notas, así que se ve a cuánto
// queda la siguiente. Sin leyenda: no hay nada que descifrar.

import { h } from '../../../core/vdom.js';
import { day, plural } from '../../../core/format.js';

const mes = new Intl.DateTimeFormat('es-ES', { month: 'short' });

/**
 * points: [{id, at, value, grade}], de la más antigua a la última. after: la
 * puntuación prevista, a continuación; sitio: 1 si hay que guardarle el hueco.
 * grades: los umbrales del motor.
 */
export function trend(points, { grades = [], after = null, sitio = 0, href, cls } = {}) {
  if (points.length < 2) return h('p', { class: 'nota' }, 'Con dos rondas se verá aquí la evolución.');
  const all = after ? [...points, { ...after, id: 'prevista' }] : points;
  const values = all.map((p) => p.value);
  const lo = Math.max(0, Math.min(...values) - 5);
  const hi = Math.min(100, Math.max(...values, ...grades.filter((g) => g.min <= Math.max(...values) + 20).map((g) => g.min)) + 5);
  // A la izquierda y a la derecha queda sitio para media cifra.
  const slots = points.length + sitio;
  const x = (i) => ((i + 0.5) * 100) / slots;
  const y = (v) => 100 - ((v - lo) * 100) / (hi - lo);
  const last = points[points.length - 1];
  const path = (list, from) => list.map((p, i) => `${i ? 'L' : 'M'}${x(i + from).toFixed(2)} ${y(p.value).toFixed(2)}`).join('');
  const label = `Puntuación en ${plural(points.length, 'ronda', 'rondas')}: de ${points[0].value} el ${day(points[0].at)} a ${last.value} el ${day(last.at)}`
    + (after ? `. Con lo elegido quedaría en ${after.value}` : '');
  return h('figure', { class: ['evolucion', points.length > 14 && 'evolucion-densa', cls], 'aria-label': label },
    h('div', { class: 'evolucion-campo' },
      grades.filter((g) => g.min > lo && g.min < hi).map((g) => h('span', { key: g.grade, class: 'umbral', style: { '--y': `${y(g.min)}%` }, 'aria-hidden': 'true' }, h('b', null, g.grade), ` ${g.min}`)),
      h('svg', { viewBox: '0 0 100 100', preserveAspectRatio: 'none', 'aria-hidden': 'true' },
        h('path', { class: 'evolucion-linea', d: path(points, 0) }),
        after && h('path', { class: 'evolucion-prevista', d: path([last, after], points.length - 1) })),
      points.map((p, i) => h(href ? 'a' : 'span', {
        key: p.id, class: ['punto', i === points.length - 1 && 'es-ultimo', !written(i, points.length) && 'es-marca'], href: href?.(p), title: `${day(p.at)}: ${p.value}, ${p.grade}`,
        'aria-label': href ? `Ronda del ${day(p.at)}: ${p.value}` : undefined, style: { '--x': `${x(i)}%`, '--y': `${y(p.value)}%` },
      }, p.value)),
      after && h('span', { key: 'prevista', class: 'punto es-previsto', style: { '--x': `${x(points.length)}%`, '--y': `${y(after.value)}%` } }, after.value)),
    h('figcaption', { 'aria-hidden': 'true' }, h('span', { style: { '--x': `${x(0)}%` } }, day(points[0].at)), h('span', { class: after && 'al-lado', style: { '--x': `${x(points.length - 1)}%` } }, day(last.at)),
      after && h('span', { class: 'previsto', style: { '--x': `${x(points.length)}%` } }, 'previsto')));
}

/**
 * Una regla de aquí a un año con la fecha de cada excepción. items: [{rule,
 * expires, days_left, state, until}]; las etiquetas que chocarían bajan de renglón.
 */
export function calendario(items, now) {
  const dias = Math.max(365, ...items.map((e) => e.days_left + 20));
  const x = (d) => Math.max(0, Math.min(100, (d * 100) / dias));
  const meses = [];
  const d = new Date(now);
  for (let i = 1; i <= Math.ceil(dias / 28); i++) {
    const t = new Date(d.getFullYear(), d.getMonth() + i, 1).getTime();
    const en = (t - now) / 86_400_000;
    if (en < dias - 6) meses.push({ x: x(en), t, junto: x(en) < 5 });
  }
  const libres = [];
  const marcas = [...items].sort((a, b) => a.days_left - b.days_left).map((e) => {
    const en = x(e.days_left);
    let renglon = libres.findIndex((hasta) => hasta < en);
    if (renglon < 0) renglon = libres.push(0) - 1;
    libres[renglon] = en + 16;
    return { ...e, x: en, renglon };
  });
  return h('figure', { class: 'calendario', 'aria-label': `Cuándo caduca cada excepción: ${items.map((e) => `${e.rule}, ${e.until}`).join('; ')}`, style: { '--renglones': String(libres.length) } },
    h('div', { class: 'calendario-regla', 'aria-hidden': 'true' }, h('span', { class: 'calendario-mes es-hoy', style: { '--x': '0%' } }, 'hoy'),
      meses.map((m, i) => h('span', { key: m.t, class: ['calendario-mes', i % 2 === 1 && 'es-par'], style: { '--x': `${m.x}%` } }, !m.junto && mes.format(m.t)))),
    h('div', { class: 'calendario-marcas', 'aria-hidden': 'true' }, marcas.map((e) => h('span', { key: e.rule + e.x, class: ['calendario-marca', e.x > 80 && 'a-la-izquierda'], style: { '--x': `${e.x}%`, '--r': String(e.renglon) } }, h('b', null, e.rule), ` ${e.until}`))));
}

/** Con muchas rondas no caben todas las cifras: se escribe una de cada varias y las demás son marcas. */
function written(i, n) {
  const cada = Math.ceil(n / 14);
  return cada === 1 || i === n - 1 || ((n - 1 - i) % cada === 0);
}

/** Una proporción de 0 a 100, en tinta. */
export const meter = (value) => h('span', { class: 'medida', 'aria-hidden': 'true' }, h('i', { style: { '--v': `${Math.max(0, Math.min(100, value))}%` } }));
