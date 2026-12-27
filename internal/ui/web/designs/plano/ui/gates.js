// La misma muralla, vista por sus puertas: un frente por cada puerto que escucha en la red.
// El camino de cada uno llega hasta donde lo deja el firewall: entra en la plaza, se para
// ante la puerta o muere en el foso.

import { h } from '../../../core/vdom.js';
import { list } from '../../../core/format.js';
import { REACH, severityLabel, severityRank } from '../../../core/model.js';
import { cast, hatch, path, trace } from './trace.js';

const BOX = { width: 560, height: 560, pad: 56 };
const FRONT = 3; // muro, puerta y muro
const LEAST = 7; // con menos frentes la puntuación no cabe en la plaza: los que sobran son muro
const MOST = 12; // con más frentes los caminos no se distinguen: el resto queda en la tabla
const DEPTH = { critical: 1.5, high: 1.08, medium: 0.74, low: 0.46, info: 0.3 };

const pct = (v) => `${Math.round((v / BOX.width) * 10000) / 100}%`;
const made = new Map();

/** El terreno solo depende de cuántos frentes hay. */
function ground(n) {
  if (made.has(n)) return made.get(n);
  const t = trace(Array.from({ length: n }, (_, i) => ({ id: i, n: FRONT })), BOX);
  const g = {
    center: t.center, room: (t.free / BOX.width).toFixed(3),
    slope: hatch(t.way, t.field, 3.2, { closed: true, reach: [1, 0.5, 0.78, 0.5] }), way: path(t.way), ditch: path(t.ditch),
    fill: t.bastions.map((b) => hatch(b.outer, b.inner, 2.9)).join(''), thin: t.bastions.map((b) => path(b.inner, false)).join(''), thick: t.bastions.map((b) => path(b.outer, false)).join(''),
    fronts: t.stretches.map((s) => {
      const at = (u, v) => [s.middle[0] + s.d[0] * u + s.m[0] * v, s.middle[1] + s.d[1] * u + s.m[1] * v];
      const half = t.unit * 0.2;
      const far = cast(t.field, s.middle, s.m) + 16;
      const ditch = cast(t.ditch, s.middle, s.m);
      const road = (end) => ({ bed: path([at(-half, far), at(half, far), at(half, end), at(-half, end)]), sides: path([at(-half, far), at(-half, end)], false) + path([at(half, far), at(half, end)], false) });
      const [a, b] = [t.unit / 2 - 1, t.thick];
      return {
        wall: s.stones.filter((_, i) => i !== 1).map((q) => path(q)).join(''), gate: path(s.stones[1]), closed: path([at(-a, -0.6), at(a, -0.6), at(a, 0.6 - b), at(-a, 0.6 - b)]),
        roads: { open: road(-b * 1.2), limited: road(0), unknown: road(0), filtered: road(ditch + 2) },
        head: path([at(-half * 2.4, -b * 1.15), at(half * 2.4, -b * 1.15), at(0, -b * 1.75)]),
        stop: path([at(-half * 2.4, ditch + half * 2), at(half * 2.4, ditch - half * 2)], false) + path([at(half * 2.4, ditch + half * 2), at(-half * 2.4, ditch - half * 2)], false),
        breach: Object.fromEntries(Object.entries(DEPTH).map(([k, v]) => [k, path([at(-a, 0), at(a, 0), at(0, -b * v)])])),
        hit: path([at(0, far + 30), at(0, -b * 2)], false), end: at(0, far).map(pct), out: s.m,
      };
    }),
  };
  made.set(n, g);
  return g;
}

export const worst = (p) => [...p.findings].sort((a, b) => severityRank(a.severity) - severityRank(b.severity))[0];

/** De lo más abierto a lo más cerrado y, dentro de eso, lo que tiene riesgos antes. */
export const byReach = (ports) => [...ports].sort((a, b) => REACH[a.reach].order - REACH[b.reach].order
  || severityRank(worst(a)?.severity ?? 'info') - severityRank(worst(b)?.severity ?? 'info') || b.findings.length - a.findings.length || a.port - b.port);

/** ports, los que escuchan en la red; next, los hallazgos que se limitarían; at, el puerto señalado. */
export function gates(ports, { next, at = '', onPoint, center } = {}) {
  const shown = byReach(ports).slice(0, MOST);
  const g = ground(Math.max(LEAST, shown.length));
  return h('div', {
    class: 'fort gates', onPointerOver: onPoint && ((ev) => { const id = ev.target.closest('[data-at]')?.dataset.at ?? ''; if (ev.pointerType !== 'touch' && id !== at) onPoint(id); }), onPointerLeave: onPoint && (() => at && onPoint('')),
  }, h('div', { class: 'fort-sheet' },
    h('svg', { class: 'fort-drawing', viewBox: `0 0 ${BOX.width} ${BOX.height}`, 'aria-hidden': 'true', focusable: 'false' },
      h('g', { class: 'works' }, h('path', { class: 'slope', d: g.slope }), h('path', { class: 'way', d: g.way }), h('path', { class: 'ditch', d: g.ditch }),
        h('path', { class: 'fill', d: g.fill }), h('path', { class: 'thin', d: g.thin }), h('path', { class: 'thick', d: g.thick })),
      g.fronts.map((f, i) => front(f, shown[i], next, at, i))),
    center && h('div', { class: 'fort-plaza', style: { '--x': pct(g.center[0]), '--y': pct(g.center[1]), '--room': g.room } }, center),
    h('ul', { class: 'gate-names', 'aria-hidden': 'true' }, shown.map((p, i) => label(p, g.fronts[i], shown.some((x) => x !== p && x.port === p.port), at)))));
}

/** El rótulo empieza donde acaba el camino, sea cual sea su tamaño: --n letras y --l renglones.
    Si dos puertos comparten número dice también el protocolo; a los lados, debajo, que ahí falta ancho. */
function label(p, { end, out }, twin, at) {
  const tall = twin && Math.abs(out[0]) > 0.7;
  const text = twin && !tall ? `${p.port}/${p.proto}` : String(p.port);
  return h('li', { key: p.key, class: at === p.key && 'is-at', style: { '--x': end[0], '--y': end[1], '--mx': out[0].toFixed(3), '--my': out[1].toFixed(3), '--n': text.length, '--l': tall ? 2 : 1 } }, text, tall && [h('br'), p.proto]);
}

function front(f, p, next, at, i) {
  if (!p) return h('g', { key: `m${i}`, class: 'front' }, h('path', { class: 'front-wall', d: f.wall + f.gate }));
  const road = f.roads[p.reach];
  const bad = worst(p);
  const closing = p.reach === 'open' && p.findings.some((x) => next?.has(x.id));
  return h('g', { key: p.key, class: ['front', `reach-${p.reach}`, at === p.key && 'is-at', closing && 'is-next'], 'data-at': p.key },
    h('path', { class: 'road-bed', d: road.bed }), h('path', { class: 'road', d: road.sides }),
    h('path', { class: 'front-wall', d: p.reach === 'filtered' ? f.wall + f.gate : f.wall }),
    (p.reach === 'limited' || p.reach === 'unknown') && h('path', { class: 'front-gate', d: f.closed }),
    p.reach === 'open' && !bad && h('path', { class: 'road-head', d: f.head }),
    p.reach === 'filtered' && h('path', { class: 'road-stop', d: f.stop }),
    bad && h('path', { class: ['breach', `sev-${bad.severity}`], d: f.breach[bad.severity] ?? f.breach.low }),
    p.reach === 'open' && h('path', { class: 'front-next', d: f.closed }),
    h('path', { class: 'front-hit', d: f.hit }));
}

/** El mismo camino en una fila de la tabla: de fuera, a la izquierda, a dentro. */
export const lane = (reach, sev, closing) => h('span', { class: ['lane', `lane-${reach}`, closing && 'is-next'], 'aria-hidden': 'true' },
  h('i', { class: 'lane-road' }), h('i', { class: 'lane-gate' }), h('i', { class: 'lane-end' }), sev && h('i', { class: ['lane-breach', `sev-${sev}`] }));

const MARKS = [['open', 'Entra cualquiera'], ['limited', 'Algunas redes'], ['unknown', 'Sin comprobar'], ['filtered', 'Bloqueado']];

/** Qué quiere decir cada camino y, si se señala algo, qué es: en el mismo sitio, para que nada de debajo se mueva. */
export function gatesLegend(ports, { at = '', next } = {}) {
  const told = reading(ports, at, next);
  return h('div', { class: 'legend-place' },
    h('ul', { class: ['legend', told && 'is-away'], 'aria-label': 'Marcas del plano' }, MARKS.filter(([k]) => ports.some((x) => x.reach === k)).map(([k, label]) => h('li', { key: k }, h('span', { class: 'lane-mark' }, lane(k)), label)),
      ports.some((x) => x.findings.length) && h('li', null, h('span', { class: 'lane-mark' }, lane('open', 'high')), 'Con riesgo')),
    told && h('div', { class: 'legend is-reading' }, h('p', null, h('b', null, told[0]), h('span', { class: 'note' }, told[1]))));
}

/** El puerto señalado o, si se va a limitar, a cuáles alcanza. */
function reading(ports, at, next) {
  const p = ports.find((x) => x.key === at);
  if (p) {
    const bad = worst(p);
    return [`${p.port}/${p.proto} · ${p.name || p.process || 'Desconocido'}`,
      [p.reach === 'limited' ? `Solo desde ${p.limit}` : p.reachLabel, bad && `Riesgo ${severityLabel(bad.severity).toLowerCase()}`].filter(Boolean).join(' · ')];
  }
  const closing = ports.filter((x) => x.reach === 'open' && x.findings.some((f) => next?.has(f.id)));
  return closing.length ? ['Solo entraría la red local', list(closing.map((x) => `${x.port}/${x.proto}`))] : null;
}
