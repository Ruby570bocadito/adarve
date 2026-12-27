// El plano de la muralla. El dibujo en sí no lo lee un lector de pantalla: lo dicen los
// rótulos y las piedras, que son enlaces y se recorren con las flechas.

import { h } from '../../../core/vdom.js';
import { STATUS, severityLabel } from '../../../core/model.js';
import { plural } from '../../../core/format.js';
import { button, mark } from './parts.js';
import { captions, hatch, offset, path, rings, trace } from './trace.js';
import { severitiesText, tally } from './walls.js';

const BOX = { width: 560, height: 560, pad: 2 };
// Hasta dónde entra la brecha, en gruesos de muro: cuanto más grave, más adentro.
const DEPTH = { critical: 1.5, high: 1.08, medium: 0.74, low: 0.46, info: 0.3 };
const LETTERS = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ';

const to = (a, b, k) => [a[0] + (b[0] - a[0]) * k, a[1] + (b[1] - a[1]) * k];
const pct = (v) => `${Math.round((v / BOX.width) * 10000) / 100}%`;

/** La piedra con su junta: se encoge un poco por los dos lados y por los otros dos si va perfilada. */
function inset(q, side, face = 0) {
  const w = Math.hypot(q[1][0] - q[0][0], q[1][1] - q[0][1]);
  const d = Math.hypot(q[3][0] - q[0][0], q[3][1] - q[0][1]);
  const [x, y] = [Math.min(side / w, 0.3), face / d];
  const at = (u, v) => to(to(q[0], q[1], u), to(q[3], q[2], u), v);
  return [at(x, y), at(1 - x, y), at(1 - x, 1 - y), at(x, 1 - y)];
}

function stonePaths(q, stone) {
  const body = inset(q, 0.7);
  const thin = inset(q, 1.3, 0.6);
  const [a, b, c, d] = thin;
  const deep = DEPTH[stone.severity] ?? 0.5;
  const top = to(body[0], body[1], 0.5);
  const lines = {
    exception: [1, 2, 3, 4, 5].map((i) => { const k = i / 3; return path(k <= 1 ? [to(a, b, k), to(a, d, k)] : [to(b, c, k - 1), to(d, c, k - 1)], false); }).join(''),
    error: path([a, c], false) + path([b, d], false),
    manual: `${path([to(a, c, 0.5)], false)}h.01`,
  };
  return {
    mid: to(q[0], q[2], 0.5), body: path(body), thin: path(thin), lines, ring: path(inset(q, -2, -2.5)),
    gap: path([body[0], body[1], top.map((v, i) => v + (q[3][i] - q[0][i]) * deep)]),
  };
}

/** La cota de un lienzo: su línea paralela por dentro, con los topes, y dónde va la cifra. */
function cota(s, thick) {
  const [near, line, far] = [0, 5, 9].map((k) => offset(s.line, -(thick * 1.62 + k), false));
  const half = (line.length - 1) / 2;
  const [i, j] = [Math.floor(half), Math.ceil(half)];
  const mid = to(line[i], line[j], 0.5);
  return { d: [0, line.length - 1].map((k) => path([near[k], far[k]], false)).join('') + path(line, false), at: mid.map((v, k) => v - s.m[k] * (i === j ? 18 : 13)) };
}

const made = new WeakMap();

/** Todo lo que no cambia mientras se mira el mismo informe. */
function drawing(walls) {
  if (made.has(walls)) return made.get(walls);
  const t = trace(walls.map(({ id, n }) => ({ id, n })), BOX);
  const labels = captions(t, { ...BOX, line: 40 });
  const total = walls.reduce((n, w) => n + w.n, 0);
  let count = 0;
  const d = {
    center: t.center, room: t.free / BOX.width, scale: (10 * t.unit) / BOX.width,
    works: {
      slope: hatch(t.way, t.field, 3.2, { closed: true, reach: [1, 0.5, 0.78, 0.5] }), way: path(t.way), ditch: path(t.ditch),
      fill: [...t.ravelins, ...t.bastions].map((b) => hatch(b.outer, b.inner, 2.9)).join(''),
      thin: t.ravelins.map((b) => path([...b.outer, b.foot])).join('') + t.bastions.map((b) => path(b.inner, false)).join(''),
      thick: t.bastions.map((b) => path(b.outer, false)).join(''),
    },
    walls: t.stretches.filter((s) => s.id !== null).map((s, i) => {
      const wall = walls.find((w) => w.id === s.id);
      const label = labels.find((l) => l.id === s.id);
      const from = [label.at[0] - label.side * 6, label.at[1]];
      return {
        wall, letter: LETTERS[i] ?? '', sector: path(s.sector), side: label.side < 0 ? 'left' : 'right', x: pct(label.at[0]), y: pct(label.at[1]),
        lead: Math.hypot(from[0] - label.to[0], from[1] - label.to[1]) > 14 ? path([from, label.to], false) : '',
        seat: s.middle.map((v, k) => pct(v - s.m[k] * (t.thick * 1.62 + 18))), cota: cota(s, t.thick),
        stones: s.stones.map((q, k) => ({ stone: wall.stones[k], turn: count++ / total, ...stonePaths(q, wall.stones[k]) })),
      };
    }),
  };
  made.set(walls, d);
  return d;
}

/** La letra de cada lienzo, en el orden en que se recorre el recinto desde arriba. */
const letters = (walls) => Object.fromEntries(drawing(walls).walls.map((w) => [w.wall.id, w.letter]));

/**
 * El plano entero.
 *   next     conjunto de controles que pasarían a cumplirse: se cierran en amarillo
 *   at       lo señalado: el nombre de una categoría o el id de un control
 *   wall     la categoría elegida, que se acota aunque no se señale
 *   here     los controles de los que se habla: su sitio va con un círculo, como un detalle
 *   onPoint  avisa de lo que se señala
 *   names    rótulos alrededor donde caben y letras donde no; letters, solo las letras
 *   states   estados sueltos por id, para dibujar una ronda en marcha
 *   center   lo que va en la plaza
 *   say      lo que dice el rótulo de cada lienzo bajo su nombre; si no, cuántos fallan
 */
export function fort(walls, { next, at = '', wall = '', here = [], onPoint, names = false, letters: keyed = names, states, center, cls, scale = false, spot = 46, say = (w) => tally(w, next) } = {}) {
  const d = drawing(walls);
  const point = (id) => onPoint && id !== at && onPoint(id);
  const spots = here.length ? rings(d.walls.flatMap((w) => w.stones).filter((x) => here.includes(x.stone.id)).map((x) => x.mid), spot) : [];
  const marked = d.walls.find((w) => w.wall.id === (at || wall));
  const current = d.walls.find((w) => w.wall.id === at || w.stones.some((x) => x.stone.id === at)) ?? d.walls[0];
  return h('div', {
    class: ['fort', names && 'has-names', keyed && !names && 'has-letters', cls],
    onPointerOver: onPoint && ((ev) => ev.pointerType !== 'touch' && point(ev.target.closest('[data-at]')?.dataset.at ?? '')),
    onPointerLeave: onPoint && (() => point('')),
    onFocusIn: onPoint && ((ev) => ev.target.dataset?.at && point(ev.target.dataset.at)),
    onKeyDown: names && walk,
  }, h('div', { class: 'fort-sheet' },
    h('svg', { class: 'fort-drawing', viewBox: `0 0 ${BOX.width} ${BOX.height}`, 'aria-hidden': 'true', focusable: 'false' },
      d.walls.map((w) => h('path', { key: `suelo-${w.wall.id}`, class: 'sector', d: w.sector, 'data-at': w.wall.id, onClick: onPoint && ((ev) => follow(ev, at, onPoint)) })),
      h('g', { class: 'works' }, h('path', { class: 'slope', d: d.works.slope }), h('path', { class: 'way', d: d.works.way }), h('path', { class: 'ditch', d: d.works.ditch }),
        h('path', { class: 'fill', d: d.works.fill }), h('path', { class: 'thin', d: d.works.thin }), h('path', { class: 'thick', d: d.works.thick }),
        names && h('path', { class: 'lead', d: d.walls.map((w) => w.lead).join('') || 'M0 0' })),
      d.walls.map((w) => h('g', { key: w.wall.id, class: ['wall', w.stones.some((x) => here.includes(x.stone.id)) && 'is-here'] }, w.stones.map((x) => stoneShape(x, { next, state: states ? states[x.stone.id] ?? 'wait' : x.stone.status, at, here })))),
      marked && h('g', { key: `cota-${marked.wall.id}`, class: 'cota' }, h('path', { d: marked.cota.d }), h('text', { x: marked.cota.at[0], y: marked.cota.at[1], 'text-anchor': 'middle', 'dominant-baseline': 'central' }, marked.wall.n)),
      spots.map((c) => h('circle', { key: `sitio-${c.at}`, class: 'spot', cx: c.at[0], cy: c.at[1], r: c.r }))),
    onPoint && h('svg', { class: 'fort-links', viewBox: `0 0 ${BOX.width} ${BOX.height}`, role: 'group', 'aria-label': 'Controles del plano' },
      d.walls.flatMap((w) => w.stones.map((x) => h('a', { key: x.stone.id, href: x.stone.href, tabindex: '-1', 'data-at': x.stone.id, 'data-stone': w.wall.id, 'aria-label': reading(x.stone, next) }, h('path', { d: x.ring }))))),
    center && h('div', { class: 'fort-plaza', style: { '--x': pct(d.center[0]), '--y': pct(d.center[1]), '--room': d.room.toFixed(3) } }, center),
    names && h('ul', { class: 'fort-names', 'aria-label': 'Categorías alrededor del plano' }, d.walls.map((w) => h('li', { key: w.wall.id, class: `is-${w.side}`, style: { '--x': w.x, '--y': w.y } },
      h('a', { href: w.wall.href, 'data-at': w.wall.id, 'data-wall': w.wall.id, tabindex: w === current ? '0' : '-1', class: at === w.wall.id ? 'is-at' : undefined },
        h('span', { class: 'fort-name' }, w.wall.name), h('span', { class: 'fort-tally' }, states ? `${w.stones.filter((x) => states[x.stone.id]).length} de ${w.wall.n}` : say(w.wall)))))),
    keyed && h('div', { class: 'fort-letters', 'aria-hidden': 'true' }, d.walls.map((w) => h('span', { key: w.wall.id, style: { '--x': w.seat[0], '--y': w.seat[1] } }, w.letter))),
    scale && h('p', { class: 'fort-scale', style: { '--len': `${Math.round(d.scale * 10000) / 100}%` } }, h('i', { 'aria-hidden': 'true' }), '10 controles')));
}

function stoneShape(x, { next, state, at, here }) {
  const { stone } = x;
  const planned = state === 'fail' && next?.has(stone.id);
  return h('g', { key: stone.id, class: ['stone', `is-${state}`, `sev-${stone.severity}`, planned && 'is-next', at === stone.id && 'is-at', here.includes(stone.id) && 'is-here'], style: { '--turn': x.turn.toFixed(3) } },
    h('path', { class: 'body', d: state === 'pass' ? x.body : x.thin }), h('path', { class: 'gap', d: x.gap }), x.lines[state] && h('path', { class: 'lines', d: x.lines[state] }),
    stone.status === 'fail' && h('path', { class: 'next', d: x.thin }), at === stone.id && h('path', { class: 'ring', d: x.ring }));
}

/** Pulsar en el terreno de un lienzo es pulsar en su rótulo; con el dedo, primero se señala y luego se entra. */
function follow(ev, at, onPoint) {
  const id = ev.currentTarget.dataset.at;
  if (ev.pointerType === 'touch' && at !== id) return void onPoint(id);
  const near = ev.currentTarget.closest('.fort').querySelectorAll('[data-wall]');
  const links = near.length ? near : document.querySelectorAll('[data-key]');
  [...links].find((el) => (el.dataset.wall ?? el.dataset.key) === id)?.click();
}

/** Las flechas: de lado a lado del recinto, hacia dentro a las piedras y hacia fuera al rótulo. */
function walk(ev) {
  const el = ev.target.closest('[data-wall], [data-stone]');
  if (!el || ev.altKey || ev.ctrlKey || ev.metaKey) return;
  const root = ev.currentTarget;
  const walls = [...root.querySelectorAll('[data-wall]')];
  const stonesOf = (id) => [...root.querySelectorAll('[data-stone]')].filter((x) => x.dataset.stone === id);
  const ring = el.dataset.wall ? walls : stonesOf(el.dataset.stone);
  const i = ring.indexOf(el);
  const target = {
    ArrowRight: () => ring[(i + 1) % ring.length], ArrowLeft: () => ring[(i + ring.length - 1) % ring.length], Home: () => ring[0], End: () => ring[ring.length - 1],
    ArrowDown: () => el.dataset.wall && stonesOf(el.dataset.wall)[0], ArrowUp: () => el.dataset.stone && walls.find((w) => w.dataset.wall === el.dataset.stone),
  }[ev.key]?.();
  if (!target) return;
  ev.preventDefault();
  target.focus();
}

const reading = (x, next) => `${x.title}: ${next?.has(x.id) ? 'quedaría arreglado' : STATUS[x.status].label.toLowerCase()}, ${severityLabel(x.severity).toLowerCase()}`;

/** La cartela: lo que se señala o, si no se señala nada, qué quiere decir cada marca. */
export function legend(walls, { at = '', next } = {}) {
  const wall = walls.find((w) => w.id === at);
  const stone = walls.flatMap((w) => w.stones).find((x) => x.id === at);
  if (stone) {
    return h('div', { class: 'legend is-reading', 'aria-live': 'off' }, mark(stone.status, stone.severity, next?.has(stone.id)),
      h('p', null, h('b', null, stone.title), h('span', { class: 'note' }, `${stone.wall} · ${next?.has(stone.id) ? 'Quedaría arreglado' : STATUS[stone.status].label} · ${severityLabel(stone.severity)}`)));
  }
  if (wall) {
    const rest = ['exception', 'manual', 'skipped', 'error'].map((k) => [k, wall.stones.filter((x) => x.status === k).length]).filter(([, n]) => n);
    return h('div', { class: 'legend is-reading', 'aria-live': 'off' },
      h('p', null, h('b', null, wall.name), h('span', { class: 'note' }, [plural(wall.n, 'control', 'controles'), wall.failed ? `${wall.failed === 1 ? 'falla' : 'fallan'} ${severitiesText(wall.severities)}` : 'ninguno falla',
        ...rest.map(([k, n]) => `${n} ${STATUS[k].many}`), wall.na && plural(wall.na, 'no aplica', 'no aplican')].filter(Boolean).join(' · '))));
  }
  const has = (k) => walls.some((w) => w.stones.some((x) => x.status === k));
  const item = (k, label, ...m) => h('li', { key: k }, mark(...m), label);
  return h('ul', { class: 'legend', 'aria-label': 'Marcas del plano' }, item('pass', 'Superado', 'pass'),
    has('fail') && item('fail', 'Fallido, más hondo cuanto más grave', 'fail', 'high'), next?.size > 0 && item('next', 'Lo que se arreglaría', 'fail', 'high', true),
    ['exception', 'manual', 'skipped', 'error'].map((k) => has(k) && item(k, STATUS[k].label, k)));
}

/** Las categorías por la letra que llevan en el plano: es el índice donde no caben los rótulos. */
export function wallList(walls, { next, current = '', at = '', onPoint } = {}) {
  const letter = letters(walls);
  return h('ul', { class: 'wall-list', onPointerOver: onPoint && ((ev) => { const id = ev.target.closest('[data-key]')?.dataset.key ?? ''; if (ev.pointerType !== 'touch' && id !== at) onPoint(id); }), onPointerLeave: onPoint && (() => at && onPoint('')) },
    [...walls].sort((x, y) => (letter[x.id] < letter[y.id] ? -1 : 1)).map((w) => h('li', { key: w.id }, h('a', { href: w.href, 'data-key': w.id, 'aria-current': w.id === current ? 'true' : undefined },
      h('span', { class: 'letter', 'aria-hidden': 'true' }, letter[w.id]), h('span', { class: 'wall-name' }, w.name),
      h('span', { class: 'wall-strip', 'aria-hidden': 'true' }, w.stones.map((x) => mark(x.status, x.severity, next?.has(x.id), x.id))), h('span', { class: 'wall-tally' }, tally(w, next))))));
}

/** El plano mudo, para esperar o para un equipo sin rondas: el trazado de un fuerte cualquiera. */
const BLANK = Array.from({ length: 6 }, (_, i) => ({ id: `t${i}`, name: '', n: [9, 7, 8, 7, 9, 7][i], stones: Array.from({ length: [9, 7, 8, 7, 9, 7][i] }, (_, k) => ({ id: `${i}-${k}`, status: 'wait', severity: 'info' })) }));
export const blankFort = (center) => fort(BLANK, { states: {}, center, cls: 'is-blank' });

const messageFort = (role, text, action) => h('div', { class: 'first-run', role }, blankFort(h('div', { class: 'first-center' }, h('p', null, text), action)));

/** Sin ninguna ronda no hay nada que enseñar: se dice qué falta y se ofrece hacerla, en la pantalla que sea. */
export const firstFort = (s, a, text) => messageFort(undefined, text, button({ label: 'Hacer la primera ronda', iconName: 'round', kind: 'solid', disabled: s.job?.state === 'running', onClick: () => a.scan() }));

/**
 * Lo mismo cuando no se ha podido leer lo que iba en la pantalla. Si es que la consola no
 * responde, el aviso de arriba ya dice por qué y tiene el botón: aquí queda el plano mudo.
 */
export function brokenFort(s, a, name) {
  if (s.offline) return h('div', { class: 'first-run' }, blankFort());
  return messageFort('alert', [h('b', null, 'No se ha podido leer. '), s[name].error], button({ label: 'Reintentar', kind: 'solid', onClick: () => a.reload(name) }));
}
