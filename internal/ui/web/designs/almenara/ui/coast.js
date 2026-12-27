// La costa: una torre por categoría y un fuego por control que falla.
//
// Lo que se dibuja se puede contar: los fuegos (fire.js) son los controles que
// fallan; los gallardetes, los que se revisan a mano, y la niebla sube desde el
// mar tanto como la parte de la torre que no se ha podido evaluar.
//
// Cada torre es una celda que se adapta con CSS: el terreno se estira con ella
// y casa con el de al lado; la torre no se deforma.

import { h } from '../../../core/vdom.js';
import { list, plural } from '../../../core/format.js';
import { severityLabel } from '../../../core/model.js';
import { categories, model } from '../../../core/select.js';
import { once, path, r1, range, seeded } from './drawing.js';
import { beacon, mist, pennants, reflection } from './fire.js';
import { HEIGHT, WATER, crest, ground, ledge } from './shore.js';
import { buildTower, castModels, ruin } from './towers.js';

// ---- Datos -----------------------------------------------------------------

/**
 * Las torres de una ronda. out son los controles cuyo fuego se apagaría;
 * checked, el estado de los que ya ha mirado una ronda en marcha (los demás
 * están sin evaluar).
 */
export function coastModel(s, { out = new Set(), checked = null } = {}) {
  const report = s.report.data;
  if (!report) return [];
  const weights = Object.fromEntries((model(s)?.severities ?? []).map((x) => [x.id, x.weight]));
  // Van en el orden en que la ronda mira los controles, que es el de sus
  // identificadores: así el farol llega de verdad a cada una.
  const start = (c) => c.controls.map((r) => r.rule.id).sort()[0];
  const cats = [...categories(report)].sort((a, b) => start(a).localeCompare(start(b)));
  const cast = castModels(cats.map((c) => c.name));
  return cats.map((c) => {
    const seen = c.controls.map(({ rule, status }) => ({ id: rule.id, title: rule.title, severity: rule.severity, status: checked ? checked[rule.id] ?? 'skipped' : status }));
    const n = (...st) => seen.filter((x) => st.includes(x.status)).length;
    const applies = seen.length - n('na');
    const blind = n('skipped', 'error');
    const fires = seen.filter((x) => x.status === 'fail').map((x) => ({ ...x, weight: weights[x.severity] ?? 0, out: out.has(x.id) }))
      .sort((a, b) => b.weight - a.weight || a.id.localeCompare(b.id));
    return {
      name: c.name, href: c.href, model: cast[c.name], total: seen.length, applies, fires, blind, manual: n('manual'), accepted: n('exception'),
      burning: fires.filter((f) => !f.out).length, fog: applies ? blind / applies : 0, ruined: !applies,
    };
  });
}

/** Por dónde va el farol: en qué torre y por qué parte de su tramo, según los controles mirados. */
function placeOf(towers, done) {
  let left = done;
  for (const [i, t] of towers.entries()) {
    if (left < t.total) return i + left / t.total;
    left -= t.total;
  }
  return towers.length - 0.001;
}

const MANY = { critical: 'críticos', high: 'altos', medium: 'medios', low: 'bajos', info: 'informativos' };

/** Lo que dice una torre al señalarla. */
export function towerText(t) {
  if (t.ruined) return 'No aplica en este equipo.';
  const left = t.fires.filter((f) => !f.out);
  const outs = t.fires.length - left.length;
  const by = Object.keys(MANY).map((x) => [x, left.filter((f) => f.severity === x).length]).filter(([, n]) => n);
  const failing = () => `${left.length === 1 ? 'Falla' : 'Fallan'} ${left.length} de ${t.applies}: ${list(by.map(([x, n]) => `${n} ${n === 1 ? severityLabel(x).toLowerCase() : MANY[x]}`))}`;
  return [
    left.length ? failing() : t.blind === t.applies ? '' : outs ? 'No quedaría nada por reparar' : 'No falla nada de lo evaluado',
    outs > 0 && `${outs === 1 ? 'se repararía' : 'se repararían'} ${outs}`,
    t.blind > 0 && `${t.blind}${t.blind === t.applies ? ` de ${t.applies}` : ''} sin evaluar`,
    t.manual > 0 && `${t.manual} por revisar a mano`,
    t.accepted > 0 && plural(t.accepted, 'riesgo aceptado', 'riesgos aceptados'),
  ].filter(Boolean).join(' · ') + '.';
}

/** Cuántos fallan de los que cuentan. */
export function count(t) {
  if (t.ruined) return 'No aplica';
  if (t.blind === t.applies) return 'Sin evaluar';
  if (t.burning) return [h('b', null, t.burning), ` de ${t.applies}`];
  return t.blind ? `${t.blind} sin evaluar` : `0 de ${t.applies}`;
}

// ---- Una torre -------------------------------------------------------------

/** Dónde se apoya cada una: las altas, más abajo, para que las coronas no hagan una línea. */
const groundOf = (built, name) => Math.max(124, Math.min(153, 60 + seeded('altura' + name)() * 20 - built.top));

function tower(t, i) {
  const built = once(`torre ${t.ruined ? 'ruina' : t.model} ${t.name}`, () => {
    const b = t.ruined ? ruin() : buildTower(t.model, t.name);
    return { ...b, back: h('g', { key: 'back' }, b.back), front: h('g', { key: 'front' }, b.front), ground: groundOf(b, t.name) };
  });
  const rnd = seeded(t.name);
  return { y: built.ground, land: ground(i, built.ground), view: [
    h('g', { key: 'tower', transform: `translate(0 ${r1(built.ground + 1)})` }, built.back, beacon(t.fires, built), built.front, pennants(t.manual, built)),
    t.fog > 0 && mist(built.ground - t.fog * (6 - built.top), rnd),
    reflection(t.fires, built, WATER, rnd, t.ruined),
  ] };
}

const landSvg = (...children) => h('svg', { class: 'tower-land', viewBox: `0 0 100 ${HEIGHT}`, preserveAspectRatio: 'none', 'aria-hidden': 'true' }, children);
const viewSvg = (children) => h('svg', { class: 'tower-view', viewBox: `-50 0 100 ${HEIGHT}`, 'aria-hidden': 'true' }, children);

// ---- Quien hace la ronda ---------------------------------------------------

/** El vigía con su farol. La luz del farol es blanca: el color del fuego solo es de lo que falla. */
const walker = () => h('svg', { class: 'walker', viewBox: '-14 -31 34 33', 'aria-hidden': 'true' },
  path('v-beam', 'M9 -19L20 1H-2z'),
  path('v-leg v-leg-1', 'M-2.4 -8h2.6l-.6 8.4h-3z'),
  path('v-leg v-leg-2', 'M-.4 -8h2.8l1.6 8.4h-3z'),
  path('v-cloak', 'M-1.6 -20.4q-3.8 1.6 -4.6 13.8q4.6 2 9.4 .4q1 -9.6 -1 -13.6z'),
  path('v-cloak-lit', 'M.4 -20.6q2.6 1 2.8 14.4q-1.6 .6 -3 .7q.8 -8 .2 -15.1z'),
  path('v-head', 'M-2.4 -23.4a2.7 2.7 0 1 1 5.4 0a2.7 2.7 0 1 1 -5.4 0z'),
  path('v-hat', 'M-4 -24.6q4.2 -1.6 8.6 0l-1.6 -.9q-.4 -3.4 -2.7 -3.4q-2.4 0 -2.7 3.3z'),
  path('v-pole', 'M1.4 -16.8l7.4 -5.4l.7 .9l-7.4 5.4z'),
  path('v-lamp', 'M7 -21h4.2v5.6h-4.2z'),
  path('v-lamp-cap', 'M6.4 -21l2.7 -2.2l2.7 2.2zM6.6 -15.4h5v1h-5z'));

/** pos: por qué torre va, con decimales; y: la altura del camino en ese punto. */
const at = (pos, y) => h('span', { key: 'walker', class: 'walker-at', style: { '--pos': pos.toFixed(3), '--y': r1(y) } }, once('vigía', walker));

/** El camino solo, con quien hace la ronda: el progreso cuando la costa no está a la vista. */
export const march = (progress) => h('div', { class: 'march', 'aria-hidden': 'true' }, h('i', { style: { '--x': `${r1(progress * 100)}%` } }), at(Math.min(0.999, progress), 0));

// ---- La franja -------------------------------------------------------------

/** Si no cabe en una fila, la costa se parte en dos; con un número impar de torres, la segunda acaba en tierra sola. */
const ONE_ROW = 7;
const split = (n) => ({ '--n': n, '--half': n > ONE_ROW ? Math.ceil(n / 2) : n });
const rest = (n) => n > ONE_ROW && n % 2 === 1 && h('span', { key: 'rest', class: 'tower tower-rest', 'aria-hidden': 'true' }, landSvg(ground(n, 146)));

/** Las flechas pasan de una torre a otra. */
function walk(ev) {
  const cells = [...ev.currentTarget.querySelectorAll('a.tower')];
  const i = cells.indexOf(ev.target.closest('a.tower'));
  const to = { ArrowRight: i + 1, ArrowLeft: i - 1, Home: 0, End: cells.length - 1 }[ev.key];
  if (i < 0 || to === undefined || !cells[to]) return;
  ev.preventDefault();
  cells[to].focus();
}

/**
 * towers: coastModel(); pointed: la torre señalada; onPoint(nombre) al señalar;
 * href(torre): a dónde lleva; waves: filas de olas; done: los controles que
 * lleva mirados la ronda en marcha.
 */
export function coast({ towers, pointed = '', onPoint, href = (t) => t.href, current = '', waves = 0, done = null, size = 'full', label = 'Categorías' }) {
  const n = towers.length;
  const pos = done === null ? -1 : placeOf(towers, done);
  // Solo una torre está en el orden del tabulador; a las demás se llega con las flechas.
  const entry = [pointed, current].find((name) => towers.some((t) => t.name === name)) ?? towers[0]?.name;
  let step = 0; // la altura del camino por donde va la ronda
  const cells = towers.map((t, i) => {
    const { y, land, view } = tower(t, i);
    if (Math.floor(pos) === i) step = ledge(i, y, pos - i);
    return h('a', {
      key: t.name, class: ['tower', !i && 'at-start', i === n - 1 && 'at-end', t.burning > 0 && 'is-burning', t.name === pointed && 'is-at'], href: href(t),
      'aria-label': `${t.name}. ${towerText(t)}`, 'aria-current': current === t.name ? 'true' : undefined, tabindex: entry === t.name ? '0' : '-1',
      onPointerEnter: (ev) => ev.pointerType !== 'touch' && onPoint?.(t.name), onFocus: () => pointed !== t.name && onPoint?.(t.name),
    },
    landSvg(land, range(3).map((k) => h('g', { key: 'crest' + k, class: ['crest', k < waves && 'is-in'] }, crest(i, k)))),
    viewSvg(view),
    h('span', { class: 'tower-label' }, h('span', { class: 'tower-name' }, t.name), h('span', { class: 'tower-count' }, count(t))));
  });
  return h('div', {
    class: ['coast', `coast-${size}`], role: 'group', 'aria-label': label, style: split(n), onKeyDown: walk, onPointerLeave: () => pointed && onPoint?.(''),
  }, cells, rest(n), pos >= 0 && at(pos, step));
}

/** La costa sin torres: la primera vez no se sabe qué categorías hay. La niebla lo tapa todo menos lo andado. */
export function blankCoast({ n = 9, progress = null } = {}) {
  const pos = progress === null ? -1 : Math.min(n - 0.001, Math.max(0, progress) * n);
  const floor = (i) => 130 + Math.round(seeded('hueco' + i)() * 20);
  const fog = (i) => once(`niebla ${i}`, () => mist(floor(i) - 14 - seeded('alto' + i)() * 40, seeded('bruma' + i), 18));
  return h('div', { class: 'coast coast-blank', style: split(n), 'aria-hidden': 'true' },
    range(n).map((i) => h('div', { key: i, class: ['tower', !i && 'at-start', i === n - 1 && 'at-end'] }, landSvg(ground(i, floor(i))), viewSvg(i > pos && fog(i)))),
    rest(n), pos >= 0 && at(pos, ledge(Math.floor(pos), floor(Math.floor(pos)), pos % 1)));
}

/** La costa vista de lejos, en las pantallas que no tratan de ella: qué arde sigue a la vista. */
export function farCoast(s) {
  const round = s.job?.kind === 'scan' && s.job.state === 'running' ? s.job : null;
  const towers = coastModel(s, round ? { checked: round.checked ?? {} } : {});
  return towers.length > 0 && h('div', { class: 'strip strip-far' }, h('div', { class: 'coast coast-far', style: { '--n': towers.length }, 'aria-hidden': 'true' }, towers.map((t, i) => {
    const { land, view } = tower(t, i);
    return h('span', { key: t.name, class: ['tower', t.burning > 0 && 'is-burning'] }, landSvg(land), viewSvg(view));
  })));
}
