// La plaza del plano: la puntuación de hoy y, al elegir cambios, en cuánto quedaría.

import { h } from '../../../core/vdom.js';
import { signed } from '../../../core/format.js';

/**
 * Las dos cifras están siempre puestas y se relevan: así el paso de una a otra
 * se anima y al volver no hay que esperar a nada.
 */
export function plaza({ score, after, gain = 0, with: what = '', note }) {
  const on = !!after;
  const figure = (cls, x, hidden) => h('span', { class: ['plaza-score', cls], 'aria-hidden': hidden ? 'true' : undefined }, h('b', null, x?.value ?? '–'), h('span', { class: 'grade' }, x?.grade ?? ''));
  return h('div', { class: ['plaza', on && 'is-next'] },
    h('p', { class: 'plaza-figures' }, figure('is-now', score?.scored ? score : null, on), figure('is-after', after ?? score, !on)),
    (on || note) && h('p', { class: 'plaza-note' }, on ? h('span', null, h('b', null, gain ? signed(gain) : 'Igual'), h('span', { class: 'plaza-what' }, ` ${what}`)) : note));
}
