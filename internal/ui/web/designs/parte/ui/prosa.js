// Las frases de frases.js, dibujadas: las cifras son enlaces y los pasajes
// marcados llevan su trazo de lápiz.

import { h } from '../../../core/vdom.js';
import { trazo } from './lapiz.js';

/** Una cifra no se separa de lo que cuenta al cambiar de línea: ni la que es enlace ni la que va escrita en la frase. */
const juntas = (t, trasCifra) => (trasCifra ? t.replace(/^ /, '\u00a0') : t).replace(/(\d) (?=\p{L})/gu, '$1\u00a0');

export const prosa = (trozos) => [trozos].flat(9).map((x, i, todos) => {
  if (typeof x === 'string') return juntas(x, todos[i - 1]?.t !== undefined);
  if (x.de) return x.lapiz ? h('span', { class: ['pasaje', `pasaje-${x.lapiz}`] }, prosa(x.de), trazo(x.clave, x.lapiz)) : h('span', { class: 'reescrito' }, prosa(x.de));
  return x.href ? h('a', { class: 'cifra', href: x.href, 'aria-label': x.nombre }, x.t) : h('span', { class: 'cifra' }, x.t);
});

/** Al elegir, el parte cambia de largo. Que no encoja, o la lista de debajo se movería bajo el puntero. */
export function sinEncoger(el) {
  let ancho = 0;
  const fijar = () => {
    if (el.clientWidth !== ancho || !el.querySelector('.reescrito')) el.style.minHeight = '';
    ancho = el.clientWidth;
    el.style.minHeight = `${el.offsetHeight}px`;
  };
  new ResizeObserver(fijar).observe(el);
  new MutationObserver(fijar).observe(el, { subtree: true, childList: true, characterData: true });
}

/** Varias frases seguidas, en un párrafo. */
export const parrafo = (frases) => frases.map((f, i) => [i > 0 && ' ', prosa(f)]);
