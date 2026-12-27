// La lista de lo que hay que decidir y la cifra grande de la nota. Marcar una
// decisión la tacha con el lápiz y rehace la cuenta en toda la pantalla.

import { h } from '../../../core/vdom.js';
import { isLatest } from '../../../core/select.js';
import { elegir } from './eleccion.js';
import { marcado, trazo } from './lapiz.js';
import { nota } from './parts.js';
import { prosa } from './prosa.js';

/** Qué significa cada trazo, enseñado con el propio trazo. */
export const leyenda = (donde) => h('p', { class: 'leyenda' }, marcado(`${donde}-decide`, 'decide', 'te espera'), marcado(`${donde}-hecho`, 'hecho', 'decidido'));

export function porDecidir(s, a, items, donde) {
  const e = elegir(s, a);
  const live = isLatest(s);
  const phrase = (d) => h('span', { class: ['pasaje', `pasaje-${d.hecho ? 'hecho' : 'decide'}`] }, prosa(d.frase), trazo(`${donde}-${d.id}`, d.hecho ? 'hecho' : 'decide'));
  const here = (d) => [
    h('label', { class: 'decision' },
      h('input', { type: 'checkbox', checked: d.hecho, indeterminate: d.puestos > 0 && !d.hecho, onChange: (ev) => e.varios(d.ids, ev.target.checked) }), h('span', null, phrase(d))),
    h('span', { class: 'decision-cola' }, h('span', { class: 'sr-only' }, 'Quedaría en '), nota(d.nota))];
  const elsewhere = (d) => [h('p', { class: 'decision es-aparte' }, h('span', null, phrase(d))), h('span', { class: 'decision-cola' }, d.href ? h('a', { href: d.href }, d.accion) : nota(d.nota))];
  return h('ul', { class: 'decisiones' }, items.map((d) => h('li', { key: d.id, class: d.hecho && 'es-hecho' }, d.ids && live ? here(d) : elsewhere(d))));
}

/** Una cifra a tamaño de titular; al lado, su nota o su unidad y, debajo, una precisión. dicho: lo que oye un lector de pantalla. */
export const grande = (cifra, nota, detalle, dicho) => h('p', { class: 'capital' },
  h('span', { class: 'sr-only' }, dicho),
  h('span', { class: 'capital-cifra', 'aria-hidden': 'true' }, cifra),
  h('span', { class: 'capital-nota', 'aria-hidden': 'true' }, nota && h('b', null, nota), detalle));

/** La puntuación. */
export const capital = (x) => (x.scored ? grande(x.value, x.grade, 'de 100', `Puntuación: ${x.value} de 100, nota ${x.grade}. `) : grande('—', '', '', 'Sin puntuación. '));
