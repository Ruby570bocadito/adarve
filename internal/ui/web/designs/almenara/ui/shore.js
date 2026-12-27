// El terreno de la costa: montes, cantil, orilla y olas.
//
// Todo se calcula en coordenadas de la costa entera (la celda i va de 100i a
// 100i + 100) y cada celda recorta su trozo: por eso casan sin costura aunque
// el ancho de la pantalla las estire.

import { h } from '../../../core/vdom.js';
import { mix, once, path, poly, r1, range, seeded } from './drawing.js';

export const WATER = 176; // la línea del agua
export const HEIGHT = 214;

/** El trozo de un polígono que cae en la celda, con una unidad de solape. */
function clip(pts, i) {
  let out = pts.map(([x, y]) => [x - i * 100, y]);
  for (const [edge, side] of [[-1, 1], [101, -1]]) {
    out = out.flatMap((p, k) => {
      const q = out[(k + 1) % out.length];
      const inside = (z) => (z[0] - edge) * side >= 0;
      const cut = () => [edge, mix(p[1], q[1], (edge - p[0]) / (q[0] - p[0]))];
      return [...(inside(p) ? [p] : []), ...(inside(p) !== inside(q) ? [cut()] : [])];
    });
  }
  return out;
}
const piece = (cls, pts, i) => {
  const cut = clip(pts, i);
  return cut.length > 2 && poly(cls, cut);
};

// ---- Montes ----------------------------------------------------------------

/** Picos y collados que se turnan; cada pico, con su ladera de luz. */
function ridge(seed, step, high, low, count = 90) {
  const n = seeded(seed);
  return range(count).map((k) => [(k - 2) * step + n() * step * 0.5, k % 2 ? mix(high[0], high[1], n()) : mix(low[0], low[1], n())]);
}
const SIERRA = ridge('sierra', 46, [84, 112], [116, 132]);
const HILLS = ridge('lomas', 58, [126, 140], [144, 158]);

const mountains = (pts, base, lit, i) => [
  piece(base, [...pts, [pts.at(-1)[0], WATER], [pts[0][0], WATER]], i),
  pts.map((p, k) => {
    const [before, after] = [pts[k - 1], pts[k + 1]];
    return k % 2 === 1 && after && piece(lit, [before, p, [mix(p[0], after[0], 0.16), p[1] + 9], [p[0] - 5, p[1] + 17], [before[0] + 7, before[1] + 12]], i);
  }),
];

// ---- El cantil -------------------------------------------------------------

/** Entre torre y torre la costa baja: unas veces a una cala y otras a media ladera. */
const cove = (i) => 161 + 9 * Math.sin(i * 2.4 + 0.7) + 4 * Math.sin(i * 5.3);

/** El perfil de una celda: sube de su cala a la explanada de la torre, a la altura g, y baja a la siguiente. */
function profile(i, g) {
  const [a, b] = [cove(i), cove(i + 1)];
  const n = seeded('perfil' + i);
  const j = (k) => (n() - 0.5) * k;
  const l = 24 + n() * 7;
  const r = 70 + n() * 8;
  return [
    [-1, a], [6 + n() * 4, mix(a, g, 0.08)], [13 + j(4), mix(a, g, 0.4)], [18 + j(2), mix(a, g, 0.5)], [l - 2, mix(a, g, 0.9)], [l + 3, g],
    [r - 3, g + 0.6], [r + 2, mix(g, b, 0.14)], [84 + j(4), mix(g, b, 0.5)], [89 + j(2), mix(g, b, 0.6)], [96, mix(g, b, 0.96)], [101, b],
  ];
}

/** La altura del camino en la fracción u de la celda i, cuya torre está a la altura g. */
export function ledge(i, g, u) {
  const pts = profile(i, g);
  const k = Math.max(1, pts.findIndex(([x]) => x >= u * 100));
  const [x0, y0] = pts[k - 1];
  const [x1, y1] = pts[k];
  return mix(y0, y1, (u * 100 - x0) / (x1 - x0));
}

// El cantil se reparte en caras de distinto tono: las de la izquierda reciben la luz.
const FACES = [
  ['', 'g-lit', '', 'g-shade', '', 'g-shade', 'g-deep'],
  ['g-shade', 'g-lit', 'g-lit', '', 'g-shade', '', 'g-deep'],
  ['', 'g-lit', '', '', 'g-shade', 'g-deep', 'g-shade'],
  ['g-lit', '', 'g-lit', '', '', 'g-shade', 'g-deep'],
];

function cliff(i, g, n) {
  const at = (x) => ledge(i, g, Math.max(0.001, x) / 100);
  const cuts = [-1, 7 + n() * 8, 21 + n() * 9, 37 + n() * 8, 52 + n() * 10, 69 + n() * 9, 85 + n() * 8, 101];
  const low = () => WATER + 1 - (n() < 0.45 ? n() * 13 : 0);
  return FACES[Math.floor(n() * 4)].map((cls, k) => {
    const [x0, x1] = [cuts[k], cuts[k + 1]];
    const half = mix(x0, x1, 0.45);
    const drop = cls === 'g-lit' && k < 2 ? 0.6 : 4 + n() * 9;
    const under = (x, more = 0) => Math.min(WATER, at(x) + drop + more);
    const y = low();
    return cls && poly(cls, [
      [x0, under(x0, n() * 5)], [half, under(half)], [x1, under(x1, n() * 6)],
      [k === 6 ? 101 : x1 + (n() - 0.5) * 7, y], [mix(x0, x1, 0.4), Math.min(WATER + 1, y + n() * 6)], [x0 + (n() - 0.5) * 6, low()],
    ]);
  });
}

/** Una roca en la orilla, con su lado de luz. */
function rock(n) {
  const x = 22 + n() * 56;
  const w = 5 + n() * 9;
  const top = [x + w * 0.24, WATER - 2.4 - n() * 4];
  const up = WATER - top[1];
  return [
    poly('g-deep', [[x, WATER + 1.6], top, [x + w * 0.62, WATER - up * 0.72], [x + w, WATER + 1.6]]),
    poly('g-lit', [[x, WATER + 1.6], top, [x + w * 0.4, WATER - up * 0.3], [x + w * 0.34, WATER + 1.6]]),
  ];
}

function terrain(i, g) {
  const n = seeded('terreno' + i);
  const top = profile(i, g);
  return [
    mountains(SIERRA, 'g-far', 'g-far-lit', i),
    mountains(HILLS, 'g-hill', 'g-hill-lit', i),
    poly('g-land', [...top, [101, WATER + 1], [-1, WATER + 1]]),
    cliff(i, g, n),
    // El camino que une las torres.
    path('g-way', 'M' + top.map(([x, y]) => `${r1(x)} ${r1(y + 0.8)}`).join('L')),
    // Donde la cala baja del todo, hay playa.
    cove(i) > 165 && poly('g-sand', [[-1, WATER - 3.4], [16, WATER - 2.4], [27, WATER + 1], [-1, WATER + 1]]),
    cove(i + 1) > 165 && poly('g-sand', [[80, WATER + 1], [90, WATER - 2.4], [101, WATER - 3.4], [101, WATER + 1]]),
    range(2 + Math.floor(n() * 2)).map(() => rock(n)),
  ];
}

// ---- El agua ---------------------------------------------------------------

/** La espuma de la orilla y las rayas del agua en calma. */
function shore(i) {
  const n = seeded('orilla' + i);
  const x0 = n() * 24;
  return [
    range(2).map((k) => {
      const x = x0 + k * (38 + n() * 14);
      const w = 12 + n() * 22;
      return poly('w-foam', [[x, WATER + 1.2], [x + w, WATER + 1.2], [x + w - 3, WATER + 2.6], [x + 4, WATER + 2.4]]);
    }),
    range(3).map((k) => {
      const x = n() * 84;
      const w = 7 + n() * 15;
      const y = WATER + 9 + k * 10 + n() * 6;
      return poly('w-line', [[x, y], [x + w, y], [x + w - 1.6, y + 1.1], [x + 1.6, y + 1.1]]);
    }),
  ];
}

/** Una fila de crestas por ola elegida: lúnulas sueltas, más anchas en el centro. */
export const crest = (i, k) => once(`ola ${i} ${k}`, () => {
  const n = seeded(`ola${i}-${k}`);
  return h('g', null, range(2).map((j) => {
    const w = 24 + n() * 17;
    const x = j * 50 + 3 + n() * (44 - w * 0.8);
    const y = WATER + 9.5 + k * 9 + n() * 3;
    const q = (dx, dy, x2, y2) => `q${r1(w * dx)} ${dy} ${r1(w * x2)} ${y2}`;
    return path('w-crest', `M${r1(x)} ${r1(y)}${q(0.36, -6.4, 0.72, -1.4)}${q(0.12, 1.5, 0.28, 0.9)}${q(-0.16, 2.6, -0.36, 0.9)}${q(-0.3, -2.9, -0.64, -0.4)}z`);
  }));
});

/** La celda i entera, con la explanada a la altura g. */
export const ground = (i, g) => once(`tierra ${i} ${g}`, () => h('g', { key: 'land' }, terrain(i, g), shore(i)));
