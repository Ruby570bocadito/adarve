// El mar de Exposición: un barco por puerto, más cerca de la costa cuanto más
// lejos llega quien puede conectarse.
//
// A la izquierda está el equipo. En la arena, las barcas de lo que solo se usa
// dentro. Atracado, lo que acepta a cualquiera; detrás del dique, que es el
// firewall, lo que solo se abre a algunas redes; en el horizonte, lo bloqueado.
// El fuego de cubierta es el riesgo encontrado en ese puerto.

import { h } from '../../../core/vdom.js';
import { REACH } from '../../../core/model.js';
import { href } from '../../../core/router.js';
import { model } from '../../../core/select.js';
import { once, path, poly, r1, range, seeded } from './drawing.js';
import { fires, flameSize, mist } from './fire.js';
import { buildTower } from './towers.js';

const HORIZON = 86;
const HEIGHT = 168;

/** Cada alcance: dónde flota, a qué tamaño se ve y cuánto ancho ocupa su barco. */
const ZONES = {
  local: { y: 154, scale: 0.92, width: 0.95 },
  open: { y: 143, scale: 1, width: 1.1 },
  unknown: { y: 132, scale: 0.8, width: 1 },
  limited: { y: 119, scale: 0.68, width: 1 },
  filtered: { y: 96, scale: 0.44, width: 1 },
};
const MOST = 10; // los barcos que caben sin que se toquen los nombres

// ---- Barcos: la proa mira a la costa y la luz viene de la izquierda ---------
const HULLS = {
  /** Jabeque: tres palos con velas latinas. */
  xebec: () => [
    sail('M-47 -23L-13 -67Q-10 -41 -15 -19Q-31 -16 -47 -23Z', 'M-47 -23L-13 -67Q-25 -42 -28 -17.6Q-38 -18.6 -47 -23Z', [-51, -18, -10, -71]),
    sail('M-25 -21L21 -87Q23 -49 15 -16Q-5 -12 -25 -21Z', 'M-25 -21L21 -87Q4 -52 -1 -14.8Q-14 -15.6 -25 -21Z', [-29, -15, 24, -91]),
    sail('M11 -21L41 -62Q43 -41 38 -21Q25 -16 11 -21Z', 'M11 -21L41 -62Q29 -40 27 -18.2Q18 -18.2 11 -21Z', [8, -17, 44, -66]),
    path('b-side', 'M-52 -18L-39 -12.5Q-6 -7 24 -12.5L43 -21L46 -19.5L40 -7Q34 2 22 2H-24Q-36 1 -40 -7Z'),
    path('b-lit', 'M-52 -18L-39 -12.5Q-26 -10 -13 -9L-15 2H-24Q-36 1 -40 -7Z'), path('b-wale', 'M-41 -8.8Q-4 -3.6 39.5 -10L38.6 -7.6Q-4 -1.4 -40 -6.6Z'),
    [-22, -9, 4, 17].map((x) => path('b-port', `M${x} -3.2h2.6v2.6h-2.6z`)),
  ],
  /** Bergantín: dos palos con velas cuadras. */
  brig: () => [
    path('b-spar', 'M-40 -18L-61 -28l.7 -1.3L-39 -20z'), sail('M-59 -27.5L-17 -60L-31 -23Z', 'M-59 -27.5L-17 -60L-38 -25Z'),
    path('b-spar', 'M-17 -10h2v-68h-2zM13 -12h2.2v-75h-2.2z'),
    sail('M-31 -41H-2Q-6 -31 -2.5 -19H-32Q-36 -31 -31 -41Z', 'M-31 -41H-19Q-23 -31 -20 -19H-32Q-36 -31 -31 -41Z'), sail('M-27 -63H-6Q-10 -53 -5 -43.5H-28.5Q-32 -53 -27 -63Z', 'M-27 -63H-18Q-22 -53 -18.5 -43.5H-28.5Q-32 -53 -27 -63Z'),
    sail('M0 -45H30Q26 -33 30 -20H-1.5Q-5 -33 0 -45Z', 'M0 -45H12Q8 -33 11 -20H-1.5Q-5 -33 0 -45Z'), sail('M3 -70H27Q23 -58 27.5 -47.5H1.5Q-2 -58 3 -70Z', 'M3 -70H13Q9 -58 12.5 -47.5H1.5Q-2 -58 3 -70Z'),
    path('b-side', 'M-47 -21L-39 -18Q-8 -9 22 -14L24 -23L44 -25L41 -6Q37 2 27 2H-24Q-37 0 -42 -13Z'), path('b-lit', 'M-47 -21L-39 -18Q-26 -13.5 -12 -12L-14 2H-24Q-37 0 -42 -13Z'),
    path('b-wale', 'M-41 -11Q-6 -3.4 42 -11L41.5 -8.4Q-6 -1 -40 -8.6Z'), [-24, -10, 4, 18].map((x) => path('b-port', `M${x} -4.6h2.8v2.8h-2.8z`)), path('b-port', 'M30 -19h3v4h-3zM36 -19.5h3v4h-3z'),
  ],
  /** Falucho: un palo y una vela grande. */
  felucca: () => [
    path('b-spar', 'M-6.5 -6h2.2l-3.4 -50h-2z'),
    sail('M-35 -18L23 -72Q26 -37 17 -12Q-9 -8 -35 -18Z', 'M-35 -18L23 -72Q4 -39 -4 -11Q-21 -12.6 -35 -18Z', [-40, -13.5, 27, -76]),
    path('b-side', 'M-41 -13Q-4 -5 36 -14L32 -3Q28 2 19 2H-20Q-34 1 -41 -13Z'), path('b-lit', 'M-41 -13Q-25 -8.6 -10 -7.8L-12 2H-20Q-34 1 -41 -13Z'), path('b-wale', 'M-37.5 -7.5Q-2 -.8 33.8 -8L33 -5.6Q-2 1 -35.6 -5.2Z'),
  ],
  /** Galeota: baja, con espolón, remos y toldo a popa. */
  galley: () => [
    path('b-spar', 'M-9 -6h2v-54h-2z'), sail('M-43 -21L15 -65Q17 -37 9 -13Q-14 -9 -43 -21Z', 'M-43 -21L15 -65Q-4 -38 -11 -11.8Q-28 -14.5 -43 -21Z', [-47, -17, 19, -69]),
    path('b-side', 'M-66 -7.5L-43 -10.5Q0 -5 30 -10L33 -21Q41 -25 49 -21L47 -9Q44 2 30 2H-30Q-43 1 -48 -6Z'), path('b-lit', 'M-66 -7.5L-43 -10.5Q-28 -8.4 -14 -7.8L-16 2H-30Q-43 1 -48 -6Z'),
    range(9).map((i) => path('b-oar', `M${-29 + i * 6.4} -3.5l-6 8.6l1 .5l6.4 -8.6z`)), path('b-port', 'M34 -18h10v5h-10z'),
  ],
  /** Jábega: la barca de remos de las playas de Málaga, con su ojo en la proa. */
  skiff: () => [
    path('b-side', 'M-31 -14Q-27 -9 -18 -8Q4 -5.5 21 -10L27 -14L23 -2Q20 2 13 2H-14Q-26 0 -31 -14Z'), path('b-lit', 'M-31 -14Q-27 -9 -18 -8Q-8 -6.8 0 -6.8L-1 2H-14Q-26 0 -31 -14Z'),
    path('b-wale', 'M-29.5 -9.5Q-24 -4.5 24.5 -7.2L24 -5Q-22 -2 -28.5 -7.3Z'), path('b-eye', 'M-24.5 -4a2 1.7 0 1 1 4 0a2 1.7 0 1 1 -4 0z'), path('b-port', 'M-23.3 -4a.8 .9 0 1 1 1.6 0a.8 .9 0 1 1 -1.6 0z'), path('b-spar', 'M-8 -9.5l32 -5l.2 1.2l-32 5z'),
  ],
};
/** Una vela y su parte iluminada; yard, la entena de la que cuelga. */
const sail = (d, lit, yard) => [path('b-sail', d), path('b-sail-lit', lit), yard && path('b-yard', `M${yard[0]} ${yard[1]}L${yard[2]} ${yard[3]}`)];

const FLEET = ['xebec', 'felucca', 'brig', 'galley'];

// ---- Datos -----------------------------------------------------------------

/** Los barcos de cada alcance. Si no caben todos, van primero los que llegan más lejos y los que tienen riesgos. */
export function fleetModel(s, m) {
  const weights = Object.fromEntries((model(s)?.severities ?? []).map((x) => [x.id, x.weight]));
  const all = m.ports.filter((p) => !p.ephemeral).map((p) => ({
    key: p.key, reach: p.reach, port: p.port, proto: p.proto, name: p.name || p.process || 'Desconocido', limit: p.limit, program: p.process,
    fires: p.findings.map((f, i) => ({ id: `${f.id}${i}`, severity: f.severity, title: f.title, weight: weights[f.severity] ?? 0, out: false })).sort((a, b) => b.weight - a.weight),
    href: href('exposicion', p.findings[0] ? { id: p.findings[0].id } : { puerto: `${p.port}/${p.proto}` }),
  }));
  const order = Object.keys(ZONES);
  const shown = [...all].sort((a, b) => b.fires.length - a.fires.length || REACH[a.reach].order - REACH[b.reach].order).slice(0, MOST);
  return order.map((reach) => {
    const total = all.filter((x) => x.reach === reach).length;
    return { reach, label: REACH[reach].label, total, ships: all.filter((x) => x.reach === reach && shown.includes(x)) };
  }).filter((z) => z.total);
}

export function shipText(x) {
  const who = { local: 'solo se usa en este equipo', open: 'acepta conexiones de cualquiera', unknown: 'no se ha podido comprobar quién llega', limited: `solo se llega desde ${x.limit || 'algunas redes'}`, filtered: 'el firewall lo bloquea' }[x.reach];
  return `${x.port}/${x.proto}${x.program && x.program !== x.name ? `, de ${x.program}` : ''}: ${who}.${x.fires.length ? ` ${x.fires.map((f) => f.title).join('. ')}.` : ''}`;
}

// ---- La franja -------------------------------------------------------------

/** Rayas del agua: más juntas y cortas cuanto más lejos. */
const ripples = (i, count = 7) => {
  const n = seeded('mar' + i);
  return range(count).map((k) => {
    const y = HORIZON + 5 + (k / count) ** 1.5 * (HEIGHT - HORIZON - 12) + n() * 3;
    const w = 5 + ((y - HORIZON) / 80) * 20 + n() * 6;
    const x = n() * (98 - w);
    return poly('w-line', [[x, y], [x + w, y], [x + w - 1.2, y + 1], [x + 1.2, y + 1]]);
  });
};

/** La arena donde están varadas las barcas; en la última celda baja hasta el agua. */
const beach = (last) => once(`arena ${last}`, () => h('g', null, poly('g-sand', last ? [[-1, 150], [40, 149], [74, 155], [96, 163], [99, HEIGHT], [-1, HEIGHT]] : [[-1, 151], [50, 148], [101, 150], [101, HEIGHT], [-1, HEIGHT]]),
  last && poly('w-foam', [[70, 154], [98, 163.5], [101, HEIGHT], [98, HEIGHT], [95, 164.5], [72, 156]])));

/** El dique que cierra el puerto, en fuga hacia el horizonte: es el firewall. */
const seawall = () => once('dique', () => {
  const at = (t) => [6 + 54 * t, 148 - 60 * t]; // por dónde va el borde de arriba
  const tooth = (t) => {
    const [x, y] = at(t);
    const [x2, y2] = at(t + 0.075 * (1 - t));
    const up = 7 * (1 - t) + 0.6;
    return [poly('t-light', [[x, y], [x2, y2], [x2, y2 - up], [x, y - up]]), poly('t-mid', [[x, y], [x + up * 0.7, y], [x + up * 0.7, y - up], [x, y - up]])];
  };
  return h('div', { class: 'wall-cell' }, h('svg', { class: 'wall', viewBox: `0 0 64 ${HEIGHT}`, 'aria-hidden': 'true' },
    poly('t-edge', [[6, 148], [36, 148], [61, 88], [60, 88]]), poly('t-light', [[6, 148], [60, 88], [60, 90], [6, 166]]), poly('t-mid', [[6, 148], [36, 148], [36, 166], [6, 166]]),
    [[10, 152, 8], [21, 152, 9], [15, 157, 9], [27, 158, 7], [9, 161, 7], [20, 162, 9]].map(([x, y, w]) => poly('t-dark', [[x, y], [x + w, y], [x + w, y + 3], [x, y + 3]])),
    poly('t-mid', [[14, 143], [22, 134], [22, 137], [14, 147]]), poly('t-mid', [[28, 128], [34, 121.5], [34, 123], [28, 130]]),
    [0, 0.17, 0.33, 0.47, 0.59, 0.69, 0.78, 0.85, 0.91].map(tooth).reverse(), [18, 28].map((x) => poly('t-dark', [[x, 141.5], [x + 5, 141.5], [x + 5, 148], [x, 148]])),
    poly('w-foam', [[4, 166], [38, 166], [35, 167.6], [8, 167.6]])),
  h('p', { class: 'ship-label' }, h('span', null, 'Firewall')));
});

/** El equipo: su torre, en el cabo. */
const shoreline = (host) => once(`cabo ${host}`, () => {
  const t = buildTower('hoof', host);
  return h('svg', { class: 'cape', viewBox: `0 0 148 ${HEIGHT}`, 'aria-hidden': 'true' },
    poly('g-hill', [[0, 60], [22, 66], [52, 82], [70, HORIZON + 1], [0, HORIZON + 1]]),
    poly('g-land', [[0, 92], [96, 92], [104, 99], [112, 118], [128, 130], [140, 146], [148, 150], [148, HEIGHT], [0, HEIGHT]]),
    poly('g-lit', [[0, 97], [20, 96], [30, HEIGHT], [0, HEIGHT]]), poly('g-lit', [[44, 100], [62, 98], [70, 140], [56, 158], [48, 132]]), poly('g-shade', [[84, 99], [102, 101], [112, 122], [122, 132], [112, 158], [92, 150]]), poly('g-deep', [[30, 110], [42, 104], [46, 150], [34, HEIGHT], [30, HEIGHT]]),
    poly('g-sand', [[104, 151], [138, 145], [148, 150], [148, HEIGHT], [86, HEIGHT]]), path('g-way', 'M0 92H96L104 99L112 118L128 130L140 146L148 150'),
    h('g', { transform: 'translate(52 93) scale(.92)' }, t.back, t.front));
});

function vessel(x, i) {
  const z = ZONES[x.reach];
  const kind = x.reach === 'local' ? 'skiff' : FLEET[i % FLEET.length];
  const n = seeded(x.key);
  const dash = (cls, cx, y, w) => path(cls, `M${r1(cx - w / 2)} ${r1(y)}h${r1(w)}l-1 1.5h${r1(-w + 2)}z`);
  return h('svg', { class: 'vessel', viewBox: `-70 0 140 ${HEIGHT}`, 'aria-hidden': 'true' },
    h('g', { transform: `translate(0 ${z.y}) scale(${z.scale})${x.reach === 'local' ? ' rotate(-3)' : ''}` },
      x.reach !== 'local' && range(4).map((k) => dash('w-stone', -2 + (n() - 0.5) * 10, 5 + k * 5, 74 * [0.95, 0.6, 0.72, 0.34][k])),
      x.fires.length > 0 && x.reach !== 'local' && range(3).map((k) => dash(k ? 'f-1 f-water' : 'f-2 f-water', 24 + (n() - 0.5) * 6, 6 + k * 5, flameSize(x.fires[0].weight) * 0.6 * [1, 0.6, 0.8][k])),
      once(`barco ${kind}`, () => h('g', null, HULLS[kind]())),
      x.fires.length > 0 && h('g', { transform: 'translate(27 -15)' }, fires(x.fires, 26, 0.8))),
    x.reach === 'unknown' && h('g', { transform: 'translate(0 -36)' }, once(`bruma ${i}`, () => mist(118, seeded('bruma' + i)))));
}

/** Pasa de un barco a otro con las flechas. */
function walk(ev) {
  const all = [...ev.currentTarget.querySelectorAll('a.ship')];
  const i = all.indexOf(ev.target.closest('a.ship'));
  const to = { ArrowRight: i + 1, ArrowLeft: i - 1, Home: 0, End: all.length - 1 }[ev.key];
  if (i < 0 || to === undefined || !all[to]) return;
  ev.preventDefault();
  all[to].focus();
}

export function fleet({ zones, host, pointed = '', onPoint }) {
  const all = zones.flatMap((z) => z.ships);
  const closed = zones.find((z) => (z.reach === 'limited' || z.reach === 'filtered') && z.ships.length)?.reach;
  const width = (z) => z.ships.map((x) => `minmax(${z.ships.length > 1 ? '0' : 'var(--alone)'}, ${ZONES[x.reach].width}fr)`).join(' ');
  let i = -1;
  return h('div', { class: 'fleet', role: 'group', 'aria-label': 'Puertos por alcance', onKeyDown: walk, onPointerLeave: () => pointed && onPoint?.(''), style: { '--cols': `calc(148px * var(--k)) ${zones.map((z) => (z.reach === closed ? 'calc(64px * var(--k)) ' : '') + width(z)).join(' ')}` } },
    h('div', { key: 'cape', class: 'cape-cell' }, shoreline(host), h('p', { class: 'ship-label' }, h('b', null, host))),
    zones.flatMap((z) => [z.reach === closed && seawall(), z.ships.map((x, k) => {
      i++;
      const id = i;
      return h('a', {
        key: x.key, class: ['ship', `ship-${x.reach}`, x.key === pointed && 'is-at'], href: x.href, 'aria-label': `${x.name}, ${shipText(x)}`, tabindex: (pointed || all[0].key) === x.key ? '0' : '-1',
        onPointerEnter: (ev) => ev.pointerType !== 'touch' && onPoint?.(x.key), onFocus: () => pointed !== x.key && onPoint?.(x.key),
      },
      h('svg', { class: 'ship-sea', viewBox: `0 0 100 ${HEIGHT}`, preserveAspectRatio: 'none', 'aria-hidden': 'true' }, once(`rayas ${id}`, () => h('g', null, ripples(id))), x.reach === 'local' && beach(k === z.ships.length - 1)),
      k === 0 && h('span', { class: 'zone-label', 'aria-hidden': 'true', style: { '--span': z.ships.length } }, z.label, z.total > z.ships.length && ` (${z.ships.length} de ${z.total})`),
      vessel(x, id),
      h('span', { class: 'ship-label' }, h('b', { class: 'port' }, x.port, x.proto === 'udp' && h('i', null, '/udp')), h('span', { class: 'ship-name', title: x.name }, x.name)));
    })]));
}
