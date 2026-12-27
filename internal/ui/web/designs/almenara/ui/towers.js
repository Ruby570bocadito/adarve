// Las torres de la costa: dibujos planos en píxeles, con el pie en (0, 0) y la
// altura hacia arriba (y negativa). La luz llega siempre de la izquierda y se
// reparte por hiladas: el borde entre luz y sombra baja en escalera, como los
// sillares. Los tonos son clases (style/coast.css), así que el mismo dibujo
// sirve de noche y de día.

import { h } from '../../../core/vdom.js';
import { path, poly, r1, range, rect, seeded } from './drawing.js';

// ---- Fábrica ---------------------------------------------------------------

/** Las hiladas de un cuerpo: dónde empieza y acaba cada una. flare ensancha el pie. */
function courses({ base, top, height, from = 0, lean = 0, flare = 0 }) {
  const n = Math.max(3, Math.round(height / 6.2));
  return range(n + 1).map((k) => {
    const up = (k / n) * height;
    const half = (base + ((top - base) * k) / n) / 2 + (flare ? flare * Math.max(0, 1 - up / (height * 0.26)) ** 1.6 : 0);
    const cx = (lean * (from + up)) / (from + height);
    return { y: -from - up, l: cx - half, r: cx + half };
  });
}

/** Un lado del cuerpo a la fracción u de su ancho; con step, dentado por hiladas. */
function edge(rows, u, step, rnd) {
  const at = (k) => rows[k].l + (rows[k].r - rows[k].l) * u;
  return range(rows.length - 1).map((k) => {
    if (!step) return [at(k), at(k + 1)];
    const x = (at(k) + at(k + 1)) / 2 + (k % 2 ? 1 : -1) * step + (rnd() - 0.5) * step;
    return [x, x];
  });
}

function between(cls, rows, left, right) {
  const up = left.flatMap(([a, b], k) => [[a, rows[k].y], [b, rows[k + 1].y]]);
  const down = right.flatMap(([a, b], k) => [[a, rows[k].y], [b, rows[k + 1].y]]).reverse();
  return poly(cls, [...up, ...down]);
}

/** Sillares sueltos de otro tono, para que el muro no sea liso. */
function stones(rows, n, rnd, from = 0.08, to = 0.92) {
  return range(n).map(() => {
    const k = 1 + Math.floor(rnd() * (rows.length - 2));
    const { y, l, r } = rows[k];
    const u = from + rnd() * (to - from);
    const w = 4 + rnd() * 4.5;
    const x = Math.min(l + (r - l) * u, r - w - 1.5);
    const cls = u < 0.36 ? 't-mid' : u < 0.62 ? (rnd() < 0.5 ? 't-light' : 't-dark') : 't-deep';
    return rect(cls, x, y - 5.2, w, 4.4);
  });
}

/** Cuerpo redondo: cilindro o tronco de cono. */
function drum(spec, rnd) {
  const rows = courses(spec);
  const l = edge(rows, 0);
  const r = edge(rows, 1);
  return [
    between('t-mid', rows, l, r),
    between('t-light', rows, edge(rows, 0.07), edge(rows, 0.36, 2.2, rnd)),
    between('t-dark', rows, edge(rows, 0.64, 2.2, rnd), r),
    between('t-deep', rows, edge(rows, 0.88, 1, rnd), r),
    stones(rows, spec.stones ?? Math.round(spec.height / 8), rnd),
  ];
}

/** Cuerpo de caras planas: at son las aristas (de 0 a 1) y tones, la luz de cada cara. */
function faces(spec, rnd, at = [0, 0.6, 1], tones = ['t-light', 't-dark'], quoins = true) {
  const rows = courses(spec);
  const blocks = (u, cls) => range(rows.length - 1).map((k) => {
    const x = rows[k].l + (rows[k].r - rows[k].l) * u;
    const w = k % 2 ? 6.4 : 3.8;
    return rect(cls, u === 0 ? x : x - w, rows[k + 1].y + 0.5, w, rows[k].y - rows[k + 1].y - 1);
  });
  return [
    tones.map((tone, i) => between(tone, rows, edge(rows, at[i]), edge(rows, at[i + 1]))),
    quoins && [blocks(at[1], 't-edge'), blocks(0, 't-edge')],
    stones(rows, spec.stones ?? Math.round(spec.height / 9), rnd, 0.1, at[1] - 0.14).map((s) => ({ ...s, props: { ...s.props, class: 't-mid' } })),
    stones(rows, 3, rnd, at[1] + 0.06, 0.94).map((s) => ({ ...s, props: { ...s.props, class: 't-deep' } })),
  ];
}

// ---- Remates ---------------------------------------------------------------

const tone = (x, r) => (x < -0.28 * r ? 't-light' : x < 0.3 * r ? 't-mid' : x < 0.78 * r ? 't-dark' : 't-deep');

/** Una banda curvada como la ve quien mira desde el mar: el centro, más alto que los lados. */
function hoop(cls, x0, x1, top, bottom, r, bend) {
  const n = 5;
  const at = (i) => x0 + ((x1 - x0) * i) / n;
  const y = (x, base) => base + bend * (x / r) ** 2;
  return poly(cls, [...range(n + 1).map((i) => [at(i), y(at(i), top)]), ...range(n + 1).map((i) => [at(n - i), y(at(n - i), bottom)])]);
}

/**
 * Corona redonda. back va detrás del fuego y front, delante: así las almenas se
 * recortan contra la llama.
 */
function roundCrown({ x = 0, y, r, height = 7, merlons = 0, tall = 6, bend = 2.4, corbels = 0, gap = 0 }) {
  const top = y - height;
  const spots = range(merlons).map((i) => ((i + 0.5) / merlons) * Math.PI - Math.PI / 2);
  const half = (Math.PI / Math.max(1, merlons)) * (0.3 - gap);
  const tooth = (cls, a, rr, lift, tallness) => {
    const x0 = rr * Math.sin(a - half);
    const x1 = rr * Math.sin(a + half);
    return hoop(cls ?? tone((x0 + x1) / 2, rr), x0, x1, top - tallness + lift, top + 1, rr, bend);
  };
  const shift = (nodes) => (x ? h('g', { transform: `translate(${r1(x)} 0)` }, nodes) : nodes);
  return {
    top, x, width: r * 2, lift: merlons ? 4 : 0, // sobre las almenas, para que se vean hasta los fuegos pequeños
    // Entre las almenas se ve la cara de dentro del pretil del fondo.
    back: merlons > 0 && shift([hoop('t-inner', -r * 0.9, r * 0.9, top - tall * 0.5, top + 3, r, bend * 0.4), spots.slice(0, -1).map((a) => tooth('t-inner', a + Math.PI / merlons / 2, r * 0.9, 1.4, tall))]),
    front: shift(h('g', { class: 'crown' },
      corbels > 0 && range(corbels).map((i) => {
        const cx = (r - 1.6) * Math.sin(((i + 0.5) / corbels) * Math.PI - Math.PI / 2);
        return hoop(tone(cx, r) === 't-light' ? 't-edge' : 't-dark', cx - 1.5, cx + 1.5, y - 1, y + 5, r, bend);
      }),
      hoop('t-mid', -r, r, top, y, r, bend),
      hoop('t-light', -r * 0.93, -r * 0.34, top, y, r, bend),
      hoop('t-dark', r * 0.34, r, top, y, r, bend),
      hoop('t-deep', r * 0.8, r, top, y, r, bend),
      hoop('t-slot', -r + 1.4, r - 1.4, y, y + 1.6, r, bend),
      hoop('t-rim', -r, r, top, top + 1.2, r, bend),
      spots.map((a) => [tooth(null, a, r, 0, tall), hoop('t-rim', r * Math.sin(a - half), r * Math.sin(a + half), top - tall, top - tall + 1.3, r, bend)]))),
  };
}

/** Corona de planta cuadrada, vista de esquina: la arista cercana queda más alta. */
function squareCrown({ x = 0, y, half, corner = 0.6, height = 7, tall = 6, lit = 3, shade = 2, cap = false, drop = 2.2, corbels = 0 }) {
  const l = -half;
  const r = half;
  const e = l + (r - l) * corner;
  const top = y - height;
  const slope = (px) => (px < e ? ((e - px) / (e - l)) * drop : ((px - e) / (r - e)) * drop);
  const slab = (cls, x0, x1, a, b) => poly(cls, [[x0, a + slope(x0)], [x1, a + slope(x1)], [x1, b + slope(x1)], [x0, b + slope(x0)]]);
  const teeth = (n, x0, x1, cls) => range(n).map((i) => {
    const w = (x1 - x0) / (n + (n - 1) * 0.72);
    const a = x0 + i * w * 1.72;
    const body = slab(cls, a, a + w, top - tall, top + 0.8);
    if (!cap) return [body, slab('t-rim', a, a + w, top - tall, top - tall + 1.3)];
    const mid = a + w / 2;
    return [body, poly(cls, [[a - 0.4, top - tall + slope(a)], [mid, top - tall - 3.6 + slope(mid)], [a + w + 0.4, top - tall + slope(a + w)]]), slab('t-rim', a, a + w, top - tall, top - tall + 1)];
  });
  const shift = (nodes) => (x ? h('g', { transform: `translate(${r1(x)} 0)` }, nodes) : nodes);
  return {
    top, x, width: half * 2, lift: lit ? 4 : 0,
    back: lit > 0 && shift([slab('t-inner', l + 2, r - 2, top - 3, top + 3), teeth(Math.max(2, lit), l + 5, r - 4, 't-inner').map((t) => t[0])]),
    front: shift(h('g', { class: 'crown' },
      corbels > 0 && range(corbels).map((i) => slab(i / corbels < corner ? 't-edge' : 't-dark', l + 1.5 + (i * (r - l - 5)) / (corbels - 1), l + 4.2 + (i * (r - l - 5)) / (corbels - 1), y - 1, y + 4.6)),
      slab('t-light', l, e, top, y), slab('t-dark', e, r, top, y),
      slab('t-slot', l + 1.2, r - 1.2, y, y + 1.5),
      slab('t-rim', l, r, top, top + 1.2),
      teeth(lit, l, e - 1, 't-light'), teeth(shade, e + 2.4, r, 't-dark'))),
  };
}

// ---- Piezas ----------------------------------------------------------------

/** Puerta en alto, con la jamba que recibe la luz. */
const door = (x, y, w = 6, ht = 9) => [
  path('t-hole', `M${x - w / 2} ${y}v${-(ht - w / 2)}a${w / 2} ${w / 2} 0 0 1 ${w} 0v${ht - w / 2}z`),
  path('t-edge', `M${x + w / 2} ${y}v${-(ht - w / 2)}a${w / 2} ${w / 2} 0 0 0 ${r1(-w * 0.18)} ${r1(-w * 0.34)}v${r1(ht - w / 2 + w * 0.34)}z`),
  rect('t-edge', x - w / 2 - 1.2, y, w + 2.4, 1.6),
];
const slit = (x, y) => rect('t-hole', x - 0.9, y - 7, 1.8, 7);

/** Escala de cuerda: de la puerta al suelo. */
function ropeLadder(x, y) {
  const n = Math.max(2, Math.round(-y / 4.6));
  const sway = (k) => Math.sin(k * 0.55) * 0.9;
  const side = (dx) => 'M' + range(n + 1).map((k) => `${r1(x + dx + sway(k))} ${r1(y - (y * k) / n)}`).join('L');
  return path('t-rope', side(-1.9) + side(1.9) + range(n).map((k) => `M${r1(x - 1.9 + sway(k + 0.5))} ${r1(y - (y * (k + 0.5)) / n)}h3.8`).join(''));
}

/** Escalera de piedra pegada al muro, que sube hacia la puerta. */
function stairs(x, y, dir, run = 20) {
  const n = 6;
  const pts = range(n).flatMap((k) => [[x + dir * run * (1 - k / n), (y * k) / n], [x + dir * run * (1 - k / n), (y * (k + 1)) / n]]);
  return [poly('t-mid', [...pts, [x, y], [x, 0]]), range(n).map((k) => rect('t-edge', Math.min(x + dir * run * (1 - k / n), x + dir * run * (1 - (k + 1) / n)), (y * (k + 1)) / n, run / n, 1.3))];
}

/** Ladronera: el cajón volado desde el que se defiende la puerta. */
function box(x, y, w = 13, ht = 11, side = 0) {
  const cut = side ? 3 : 0;
  return [
    range(3).map((i) => path('t-dark', `M${r1(x - w / 2 + 1 + (i * (w - 5)) / 2)} ${y}h3v${side ? 5 - i * side : 5}a3 3 0 0 1 -3 -3z`)),
    rect(side > 0 ? 't-dark' : 't-light', x - w / 2, y - ht, w, ht),
    rect(side > 0 ? 't-deep' : 't-dark', x + w / 2 - 3.4 + cut * 0, y - ht, 3.4, ht),
    poly('t-edge', [[x - w / 2 - 1, y - ht], [x - w / 2 + 1.6, y - ht - 3], [x + w / 2 - 1.2, y - ht - 3], [x + w / 2 + 1, y - ht]]),
    rect('t-hole', x - w / 2 + 3.6, y - ht + 3.4, 1.7, 4.8),
  ];
}

/** Garita: puesto de guardia en una esquina de la terraza. */
const sentryBox = (x, y) => [
  rect('t-mid', x - 4.4, y - 11, 8.8, 13), rect('t-light', x - 4.4, y - 11, 3.4, 13), rect('t-dark', x + 1.8, y - 11, 2.6, 13),
  rect('t-hole', x - 1.3, y - 8.4, 1.8, 4.6),
  path('t-edge', `M${x - 5.6} ${y - 11}q0.6 -5.4 5.6 -7.4q5 2 5.6 7.4z`), path('t-dark', `M${x + 0.4} ${y - 18.2}q4.6 2 5.2 7.2h-3.6q0 -4.6 -1.6 -7.2z`),
  rect('t-edge', x - 0.7, y - 21, 1.4, 3),
];

/** Espadaña: un muro con su campana. */
const bellGable = (x, y) => [
  path('t-light', `M${x - 7} ${y}v-13h2.4v-2.6h2.2l2.4 -4.4l2.4 4.4h2.2v2.6h2.4v13z`),
  path('t-dark', `M${x + 3.4} ${y}v-15.6h1.2v2.6h2.4v13z`),
  path('t-hole', `M${x - 3.2} ${y - 3.4}v-5.4a3.2 3.2 0 0 1 6.4 0v5.4z`),
  path('t-edge', `M${x - 2} ${y - 4.8}q0.9 -0.8 0.9 -3.4a1.1 1.1 0 0 1 2.2 0q0 2.6 0.9 3.4z`),
];

const crack = (x, y, s = 1) => path('t-slot', `M${x} ${y}l${1.6 * s} 5l${-2.4 * s} 4.4l${2.6 * s} 5.4l${-1.4 * s} 5.2l${0.4 * s} -5.2l${-2.8 * s} -5l${2.2 * s} -4.8z`);
const tuft = (x, y, s = 1) => path('t-bush', `M${r1(x - 5 * s)} ${y}q${r1(0.4 * s)} ${r1(-3.6 * s)} ${r1(2.8 * s)} ${r1(-2.6 * s)}q${r1(0.6 * s)} ${r1(-3.6 * s)} ${r1(3 * s)} ${r1(-1.8 * s)}q${r1(3 * s)} ${r1(-1.2 * s)} ${r1(3.4 * s)} ${r1(1.8 * s)}q${r1(1.4 * s)} ${r1(0.8 * s)} ${r1(1 * s)} ${r1(2.6 * s)}z`);

/** Casa pegada al pie. */
const cottage = (x, w = 24, ht = 13) => [
  rect('t-light', x, -ht, w * 0.64, ht), rect('t-dark', x + w * 0.64, -ht, w * 0.36, ht),
  poly('t-roof', [[x - 1.6, -ht], [x + w * 0.32, -ht - 7], [x + w * 0.64 + 0.8, -ht]]), poly('t-deep', [[x + w * 0.32, -ht - 7], [x + w * 0.74, -ht - 6.4], [x + w + 1.4, -ht], [x + w * 0.64 + 0.8, -ht]]),
  rect('t-hole', x + w * 0.24, -8, 4.4, 8), rect('t-hole', x + w * 0.76, -8.6, 2.8, 3.2),
];

/** Cerca almenada alrededor del pie. */
const wall = (w, ht = 11) => [
  rect('t-mid', -w / 2, -ht, w, ht), rect('t-light', -w / 2, -ht, w * 0.3, ht), rect('t-dark', w * 0.2, -ht, w * 0.3, ht),
  range(7).map((i) => rect(i < 3 ? 't-light' : i < 5 ? 't-mid' : 't-dark', -w / 2 + i * ((w - 5) / 6), -ht - 4, 5, 4.6)),
  path('t-hole', 'M-4.4 0v-5a4.4 4.4 0 0 1 8.8 0v5z'),
];

// ---- Modelos ---------------------------------------------------------------
// Cada uno devuelve {top, x, width, back, front}: top es la altura de la
// terraza, donde arde el fuego.

const over = (crown, ...front) => ({ ...crown, front: [front, crown.front] });
const plus = (built, ...more) => ({ ...built, front: [built.front, more] });

const MODELS = {
  // Cónica y esbelta, con la ladronera volada a un lado y la puerta en alto.
  slender: (rnd) => plus(over(roundCrown({ y: -80, r: 17.5, height: 9, bend: 2.6 }), drum({ base: 42, top: 32, height: 81 }, rnd), ropeLadder(4, -38), door(4, -38), slit(-4, -58)),
    box(-18, -71, 11, 12, -1)),
  // Baja y ancha, con el pie en talud y un cordón de piedra.
  corded: (rnd) => plus(over(roundCrown({ y: -56, r: 23, height: 7, merlons: 5, tall: 6.5 }), drum({ base: 50, top: 43, height: 57, flare: 9 }, rnd), hoop('t-edge', -24.6, 24.6, -20, -17, 24.6, 1.8), hoop('t-slot', -24, 24, -17, -15.6, 24.6, 1.8), door(-3, -27), ropeLadder(-3, -27), slit(10, -40)),
    sentryBox(17, -61)),
  // Cuadrada, de sillares, con almenas de capirote.
  square: (rnd) => plus(over(squareCrown({ y: -70, half: 24, height: 7, lit: 3, shade: 2, cap: true, tall: 6 }), faces({ base: 46, top: 43, height: 71 }, rnd), door(-6, -30), ropeLadder(-6, -30), slit(13, -44), slit(-9, -52)),
    box(-6, -63, 13, 10)),
  // De ocho lados: tres caras a la vista.
  octagon: (rnd) => over(roundCrown({ y: -64, r: 23.5, height: 8, merlons: 0, bend: 3.4, corbels: 9 }), faces({ base: 50, top: 42, height: 65 }, rnd, [0, 0.3, 0.7, 1], ['t-light', 't-mid', 't-dark'], false), door(0, 0, 9, 14), slit(0, -34), slit(-16, -40), slit(16, -40)),
  // De pezuña: artillera, baja, con tres cañoneras hacia el mar.
  hoof: (rnd) => plus(over(roundCrown({ y: -42, r: 30, height: 12, merlons: 4, tall: 5, bend: 3.2, gap: -0.09 }), drum({ base: 64, top: 57, height: 43, flare: 4 }, rnd), hoop('t-edge', -29.6, 29.6, -42, -40, 29.6, 3), door(8, -14, 7, 11)), stairs(8, -14, 1, 17)),
  // De dos cuerpos: cuadrado el de abajo y redondo el de arriba.
  twin: (rnd) => {
    const low = squareCrown({ y: -36, half: 27, height: 5, lit: 4, shade: 2, tall: 5 });
    return over(roundCrown({ y: -76, r: 16.5, height: 7, merlons: 4, tall: 6 }), faces({ base: 52, top: 49, height: 37 }, rnd), h('g', { class: 'calm' }, low.back), drum({ base: 32, top: 29, height: 36, from: 40 }, rnd), h('g', { class: 'calm' }, low.front), door(-8, 0, 8, 13), slit(3, -54), slit(16, -16));
  },
  // Vencida por los años: inclinada, con una grieta y un contrafuerte.
  leaning: (rnd) => plus(over(roundCrown({ x: 7, y: -70, r: 17.4, height: 8, bend: 2.6 }), drum({ base: 42, top: 32, height: 71, lean: 7 }, rnd), crack(6, -66), door(-1, -34), ropeLadder(-1, -34)),
    poly('t-dark', [[13, 0], [16.5, -30], [21, -29], [31, 0]]), poly('t-mid', [[13, 0], [16.5, -30], [18.4, -29.6], [20, 0]]), tuft(-11, -74, 0.8)),
  // Cuadrada y estrecha, con espadaña y campana.
  belfry: (rnd) => plus(over(squareCrown({ y: -66, half: 20, height: 6, lit: 0, shade: 0, corner: 0.62 }), faces({ base: 39, top: 36, height: 67 }, rnd, [0, 0.62, 1]), door(-4, 0, 8, 13), slit(-4, -34), slit(12, -42)),
    bellGable(11, -71)),
  // Con una casa al pie.
  farm: (rnd) => plus(over(roundCrown({ x: -7, y: -68, r: 17, height: 8, merlons: 4, tall: 6 }), h('g', { transform: 'translate(-7 0)' }, drum({ base: 40, top: 31, height: 69 }, rnd), door(-2, -32), ropeLadder(-2, -32), slit(5, -50))), cottage(10)),
  // Dentro de una cerca almenada.
  walled: (rnd) => plus(over(roundCrown({ y: -72, r: 18, height: 7, merlons: 5, tall: 6 }), drum({ base: 40, top: 33, height: 73 }, rnd), door(0, -34), ropeLadder(0, -34), slit(-8, -54)), wall(64)),
  // Remendada, con media corona caída.
  patched: (rnd) => plus({ ...over(roundCrown({ y: -62, r: 20.5, height: 5, bend: 2.6 }), drum({ base: 46, top: 38, height: 63, stones: 12 }, rnd), door(-6, -28), ropeLadder(-6, -28), range(7).map((i) => rect(i % 2 ? 't-light' : 't-edge', 1 + (i % 3) * 6.4 + (i > 2 ? 2 : 0), -44 + Math.floor(i / 3) * 5.4, 5.6, 4.6))) },
    rect('t-light', -19, -74, 10, 8), rect('t-mid', -9, -71, 7, 5), rect('t-rim', -19, -74, 10, 1.3), tuft(13, -66, 0.9)),
  // Con escalera de piedra hasta la puerta.
  stepped: (rnd) => over(squareCrown({ y: -62, half: 22, height: 7, lit: 3, shade: 2, corbels: 9 }), stairs(20, -24, 1, 18), faces({ base: 42, top: 40, height: 63 }, rnd), door(13, -24, 6.4, 10), slit(-8, -38), slit(-8, -14)),
  // Con matacán corrido: la corona vuela sobre canes en todo el contorno.
  corbelled: (rnd) => over(roundCrown({ y: -74, r: 22, height: 9, merlons: 6, tall: 6, corbels: 11, bend: 2.8 }), drum({ base: 40, top: 35, height: 75 }, rnd), door(3, -34), ropeLadder(3, -34), slit(-6, -52), slit(10, -56)),
};

/** Lo que queda de una torre: aquí no hay nada que vigilar. */
export function ruin() {
  const rnd = seeded('ruina');
  const rows = courses({ base: 42, top: 38, height: 24 });
  return {
    top: -24, x: 0, width: 38, back: null, front: [
      poly('t-mid', [[-21, 0], [-20, -21], [-14, -25], [-10, -17], [-4, -14], [2, -16], [7, -9], [13, -11], [19, -5], [21, 0]]),
      poly('t-light', [[-19.6, 0], [-18.8, -20.6], [-14, -24], [-11, -17], [-9, -12], [-10, 0]]), poly('t-dark', [[8, 0], [8, -9], [13, -11], [19, -5], [21, 0]]),
      stones(rows.slice(0, 3), 4, rnd, 0.1, 0.6), rect('t-mid', 24, -4, 6, 4), rect('t-light', 24, -4, 3, 4), rect('t-dark', -29, -3, 5, 3), tuft(2, -13, 0.8),
    ],
  };
}

// Cada categoría conocida tiene siempre la misma torre, en cualquier equipo.
const KNOWN = {
  SSH: 'slender', Red: 'hoof', 'Control de acceso': 'walled', Autenticación: 'square', Kernel: 'corbelled', 'Módulos del kernel': 'twin',
  'Registro y auditoría': 'belfry', 'Sistema de ficheros': 'farm', Actualizaciones: 'patched', Firewall: 'corded', Servicios: 'stepped', Sistema: 'octagon', Arranque: 'leaning',
  'Auditoría y registro': 'belfry', 'Acceso remoto': 'slender', Cuentas: 'square', Credenciales: 'walled', Cifrado: 'corbelled', Defender: 'twin', PowerShell: 'leaning',
};

/** El modelo de cada categoría: el suyo si lo tiene y, si no, uno que no esté ya en la costa. */
export function castModels(names) {
  const all = Object.keys(MODELS);
  const used = new Set();
  const out = {};
  for (const name of names) if (KNOWN[name] && !used.has(KNOWN[name])) used.add((out[name] = KNOWN[name]));
  for (const name of names) {
    if (out[name]) continue;
    const free = all.filter((m) => !used.has(m));
    const pool = free.length ? free : all;
    used.add((out[name] = pool[Math.floor(seeded(name)() * pool.length)]));
  }
  return out;
}

export const buildTower = (model, name) => MODELS[model](seeded(name));
