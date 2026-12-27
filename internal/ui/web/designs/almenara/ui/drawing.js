// Lo que comparten los dibujos: formas planas, azar con memoria y lo ya dibujado.

import { h } from '../../../core/vdom.js';

export const range = (n) => Array.from({ length: n }, (_, i) => i);
export const r1 = (n) => Math.round(n * 10) / 10;
export const mix = (a, b, t) => a + (b - a) * t;

export const path = (cls, d) => h('path', { class: cls, d });
export const poly = (cls, pts) => path(cls, 'M' + pts.map(([x, y]) => `${r1(x)} ${r1(y)}`).join('L') + 'Z');
export const rect = (cls, x, y, w, ht) => poly(cls, [[x, y], [x + w, y], [x + w, y + ht], [x, y + ht]]);

/** Azar con memoria: el mismo nombre da siempre el mismo dibujo. */
export function seeded(text) {
  let a = 2166136261;
  for (const c of String(text)) a = Math.imul(a ^ c.charCodeAt(0), 16777619);
  return () => {
    a = (a + 0x6d2b79f5) | 0;
    let t = Math.imul(a ^ (a >>> 15), 1 | a);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

/** El dibujo que no cambia se hace una vez: a un nodo que es el mismo no se le buscan diferencias. */
const drawn = new Map();
export const once = (key, make) => {
  if (!drawn.has(key)) drawn.set(key, make());
  return drawn.get(key);
};
