// Fuego de noche, humo de día, y la niebla que tapa lo que no se ha mirado.
//
// Cada lengua de fuego es un control que falla, y su superficie es proporcional
// al peso de su gravedad en la puntuación: por eso el alto va con la raíz.

import { h } from '../../../core/vdom.js';
import { mix, path, r1, range } from './drawing.js';
import { WATER } from './shore.js';

const CRITICAL = 46; // alto de la llama de un crítico
export const flameSize = (weight) => Math.max(7, CRITICAL * Math.sqrt(weight / 10));

// Una lengua de alto 1: la de fuera, la del medio y el corazón.
const FLAME = [
  'M0 0C-.2 0-.33-.12-.33-.31C-.33-.5-.13-.6-.1-.79C-.09-.87-.1-.94-.07-1C.07-.9.14-.77.14-.63C.14-.59.13-.55.12-.52C.17-.55.2-.6.21-.66C.29-.55.33-.44.33-.31C.33-.12.2 0 0 0Z',
  'M0 0C-.13 0-.22-.09-.22-.23C-.22-.37-.07-.44-.04-.62C.06-.53.09-.45.09-.37C.13-.39.15-.42.16-.46C.2-.38.22-.31.22-.23C.22-.09.13 0 0 0Z',
  'M0 0C-.07 0-.12-.05-.12-.13C-.12-.22-.02-.25.01-.37C.08-.29.12-.21.12-.13C.12-.05.07 0 0 0Z',
];
// Una columna de humo de alto 1, inclinada por el viento, y su lado de luz.
const SMOKE_BACK = 'M-.05 0C-.09-.05-.05-.1-.08-.15C-.13-.2-.08-.27-.11-.33C-.16-.38-.11-.46-.13-.52C-.19-.57-.13-.66-.12-.71C-.17-.79-.1-.87-.03-.88C-.02-.97.09-1.02.15-.97';
const SMOKE = [
  `${SMOKE_BACK}C.23-1.02.33-.95.31-.87C.38-.82.35-.71.27-.7C.29-.62.22-.56.17-.55C.2-.48.14-.42.11-.4C.14-.33.08-.29.06-.26C.09-.19.04-.16.03-.13C.06-.08.03-.03.05 0Z`,
  `${SMOKE_BACK}C.09-.95.05-.9.06-.84C-.01-.82-.03-.76.01-.7C-.05-.66-.06-.59-.01-.54C-.05-.5-.06-.43-.02-.39C-.05-.34-.05-.29-.02-.25C-.04-.2-.03-.16-.01-.13C-.03-.09-.02-.03-.01 0Z`,
];

const PACK = 0.66; // lo que ocupa una llama de ancho, por unidad de alto

/** Coloca los fuegos de una torre: el mayor en medio y, si son muchos, en dos o tres filas. */
function bonfire(list, width) {
  const sizes = list.map((f) => ({ f, size: flameSize(f.weight) }));
  const total = sizes.reduce((a, x) => a + x.size * PACK, 0);
  const rows = Math.min(3, Math.max(1, Math.ceil((total * 0.72) / (width * 1.5))));
  const per = Math.ceil(sizes.length / rows);
  const out = [];
  let lift = 0;
  // Las filas de delante llevan los fuegos pequeños, para que no los tapen.
  for (let k = rows - 1; k >= 0; k--) {
    const row = sizes.slice(k * per, (k + 1) * per);
    if (!row.length) continue;
    const order = [];
    row.forEach((x, i) => (i % 2 ? order.push(x) : order.unshift(x)));
    const pack = Math.min(0.74, (width * 1.5) / Math.max(1, row.reduce((a, x) => a + x.size * PACK, 0)));
    let x = -order.reduce((a, o) => a + o.size * PACK * pack, 0) / 2;
    for (const o of order) {
      const w = o.size * PACK * pack;
      out.push({ ...o.f, size: o.size, x: x + w / 2, y: -lift, row: k });
      x += w;
    }
    lift += Math.min(...row.map((o) => o.size)) * 0.42;
  }
  // Se pinta de atrás adelante y, dentro de cada fila, de mayor a menor.
  return out.sort((a, b) => a.row - b.row || b.size - a.size);
}

/** Lo que cambia de un fuego a otro es su sitio y su tamaño; apagado, se encoge con CSS. */
const place = (f, x, y, sx, sy, drawing) => h('g', {
  key: f.id, class: ['fire', f.out && 'is-out'], transform: `translate(${r1(x)} ${r1(y)}) scale(${r1(sx)} ${r1(sy)})`,
}, h('g', { class: 'flame' }, drawing));

const tongue = (f, i) => place(f, f.x, f.y, i % 2 ? -f.size : f.size, f.size, FLAME.map((d, k) => path(`f-${k + 1}`, d)));
/** De día, la misma cuenta en humo: una columna por control. */
const plume = (f) => place(f, f.x, f.y - f.size * 0.2, f.size * 1.3, f.size * 1.3, SMOKE.map((d, k) => path(`s-${k + 1}`, d)));
/** La voluta que deja un fuego recién apagado. */
const wisp = (f) => h('g', { key: f.id, class: ['wisp', f.out && 'is-in'], transform: `translate(${r1(f.x)} ${r1(f.y - 1)})` },
  path('t-wisp', 'M0 0q-3.6 -4 -.4 -7.6t-.6 -8'));

/** La leña: se queda donde estaba cuando el fuego se apaga. */
const logs = (w) => [
  path('t-log', `M${r1(-w / 2)} 0l${r1(w * 0.8)} -4.6l.9 1.8l${r1(-w * 0.78)} 4.4z`),
  path('t-log', `M${r1(w / 2)} 0l${r1(-w * 0.8)} -4.6l-.9 1.8l${r1(w * 0.78)} 4.4z`),
];

/** Un fuego suelto, con su humo de día: lo usan los barcos de Exposición. */
export function fires(list, width, scale = 1) {
  const placed = bonfire(list, width);
  return h('g', { transform: `scale(${scale})` }, h('g', { class: 'day' }, placed.map(plume)), h('g', { class: 'burn' }, placed.map(tongue)));
}

/** La hoguera de una torre, sobre su corona. */
export function beacon(list, crown) {
  if (!list.length) return null;
  const placed = bonfire(list, crown.width);
  const reach = Math.max(...placed.map((f) => f.x + f.size * 0.2)) * 2;
  return h('g', { key: 'fire', transform: `translate(${r1(crown.x)} ${r1(crown.top + 1 - (crown.lift ?? 0))})` },
    h('g', { class: 'day' }, placed.map(plume)), logs(Math.min(crown.width * 0.86, Math.max(12, reach))), h('g', { class: 'burn' }, placed.map(tongue)), placed.map(wisp));
}

/** Gallardetes: uno por control que hay que revisar a mano. */
export const pennants = (n, crown) => n > 0 && h('g', { key: 'flags', transform: `translate(${r1(crown.x - crown.width / 2 + 3)} ${r1(crown.top)})` },
  path('t-pole', `M-.6 2v${-14 - n * 6}h1.2v${14 + n * 6}z`),
  range(Math.min(n, 4)).map((i) => path('t-flag', `M-.6 ${-15 - n * 6 + i * 6.4}l-10 2.4l10 2.6z`)));

const WIDE = [0.95, 0.5, 0.78, 0.34, 0.56, 0.2]; // ancho de cada raya del reflejo, de la orilla hacia fuera

/** Lo que se ve en el agua: la torre, en gris, y cada fuego, en su color. Rayas sueltas, porque el mar casi no se mueve. */
export function reflection(list, crown, water, rnd, faint) {
  const dash = (cls, x, y, w, ht = 1.6) => path(cls, `M${r1(x - w / 2)} ${r1(y)}h${r1(w)}l-1.2 ${ht}h${r1(-w + 2.4)}z`);
  const glint = (f) => range(Math.max(2, Math.round(f.size / 7.4)))
    .map((k) => dash(['f-2', 'f-1', 'f-1'][k] ?? 'f-0', (rnd() - 0.5) * 7, k * 5.1, f.size * 0.62 * WIDE[k], 1.9));
  return h('g', { key: 'water', class: 'reflection' },
    range(faint ? 2 : 5).map((k) => dash('w-stone', crown.x - 3 + (rnd() - 0.5) * 12, water + 5 + k * 5.4, crown.width * WIDE[k] * (0.8 + rnd() * 0.3))),
    bonfire(list, crown.width).map((f) => h('g', { key: f.id, class: ['fire', f.out && 'is-out'], transform: `translate(${r1(crown.x + f.x * 1.2)} ${water + 4})` },
      h('g', { class: 'flame' }, glint(f)))));
}

/** Una lengua o una muesca de la niebla: media vuelta de alto t. dir: 1 sube, -1 baja; out: hacia fuera de la mancha. */
const turn = (t, dir, out) => `a${r1(t / 2)} ${r1(t / 2)} 0 0 ${out ? 0 : 1} 0 ${r1(-t * dir)}`;
const slit = (x, y, w, t) => `M${r1(x)} ${r1(y)}h${r1(w)}${turn(t, 1, true)}h${r1(-w)}${turn(t, -1, true)}z`;

/** Lo último de la niebla: un bulto de l a r y de alto t, que nace de la lengua de abajo sin cuello. */
const hump = (l, r, t) => {
  const q = r1(Math.min(t - 3, (r - l) / 2 - 1));
  const side = r1(t - 3 - q);
  return `H${r1(r + 3)}a3 3 0 0 1 -3 -3v${-side}a${q} ${q} 0 0 0 ${-q} ${-q}H${r1(l + q)}a${q} ${q} 0 0 0 ${-q} ${q}v${side}a3 3 0 0 1 -3 3`;
};

const LONG_LEFT = [1, 0, 0, 1, 0, 1, 1, 0]; // sin turnos exactos: con ellos parecía una pila

/**
 * Un banco de niebla que sube del mar hasta la altura top: una sola mancha con
 * lenguas que entran y salen por los lados, y rendijas por las que asoma la
 * torre. reach: lo que sobresale de más por los lados.
 */
export function mist(top, rnd, reach = 0) {
  const lean = rnd() < 0.5 ? -1 : 1; // hacia dónde la lleva el viento
  const start = Math.floor(rnd() * 4);
  const rows = [];
  for (let y = WATER + 2; y > top || !rows.length;) {
    const k = rows.length;
    const t = k ? 6.5 + rnd() * 9 : 18;
    const gap = 3.4 + rnd() * 2.8;
    const drift = lean * (WATER - y) * 0.1;
    const half = k ? mix(44, 27, Math.min(1, (WATER - y) / 130)) + reach : 58 + reach;
    const long = k ? 13 + rnd() * 17 : 0; // la lengua larga sale unas veces por un lado y otras por el otro
    const left = LONG_LEFT[(k + start) % LONG_LEFT.length];
    rows.push({ y, t, gap, l: drift - half - (left ? long : rnd() * 3), r: drift + half + (left ? rnd() * 3 : long) });
    y -= t + gap;
  }
  const cap = rows.length > 2 ? rows.pop() : null; // arriba acaba en un bulto, apoyado en la última lengua
  const last = rows[rows.length - 1];
  const notch = (k, side) => {
    const near = Math.min(Math.abs(rows[k][side]), Math.abs(rows[k + 1][side]));
    return (side === 'r' ? 1 : -1) * Math.max(4, near - 9 - (k * 7) % 11);
  };
  // El contorno sube por la derecha y baja por la izquierda: una lengua, una muesca.
  const up = rows.map((q, k) => `H${r1(q.r - q.t / 2)}${turn(q.t, 1, true)}`
    + (k < rows.length - 1 ? `H${r1(notch(k, 'r') + q.gap / 2)}${turn(q.gap, 1, false)}` : ''));
  const down = rows.map((q, k) => `H${r1(q.l + q.t / 2)}${turn(q.t, -1, true)}`
    + (k ? `H${r1(notch(k - 1, 'l') - rows[k - 1].gap / 2)}${turn(rows[k - 1].gap, -1, false)}` : '')).reverse();
  if (cap) {
    const [l, r] = [cap.l * 0.4 + lean * 7, cap.r * 0.4 + lean * 7];
    up.push(hump(Math.max(l, last.l + last.t / 2 + 4), Math.min(r, last.r - last.t / 2 - 4), cap.t));
  }
  const even = (_, k) => k % 2 === 0;
  const holes = rows.slice(1, -1).filter(even).map((q) => slit(-16 + rnd() * 14, q.y - q.t * 0.36, 6 + rnd() * 14, 2.2));
  const shines = rows.slice(1).filter(even)
    .map((q) => slit(q.l + q.t / 2 + rnd() * 8, q.y - q.t + 3.4, (q.r - q.l) * (0.24 + rnd() * 0.2), 1.5));
  return h('g', { key: 'mist', class: 'mist' },
    h('path', { class: 'm-1', 'fill-rule': 'evenodd', d: `M0 ${r1(rows[0].y)}${up.join('')}${down.join('')}z${holes.join('')}` }), path('m-2', shines.join('')));
}
