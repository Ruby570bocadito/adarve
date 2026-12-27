// El lápiz rojo. Significa una sola cosa: aquí hace falta una decisión tuya.
// Subraya lo que está por decidir y tacha lo que ya está decidido.
//
// Cada trazo se dibuja a la medida del texto que marca, línea a línea y con su
// propio pulso: el mismo pasaje sale siempre igual, dos pasajes nunca. Solo se
// anima el trazo que aparece porque algo ha cambiado, nunca al abrir la página.

import { h } from '../../../core/vdom.js';

/** La marca de un pasaje; va dentro de él, al final. modo: «decide» o «hecho». */
export const trazo = (clave, modo) => h('svg', { key: `${clave}/${modo}`, class: ['trazo', `trazo-${modo}`], 'aria-hidden': 'true', focusable: 'false', onMount: (el) => seguir(el, clave, modo) },
  h('path', { class: 'trazo-grueso', pathLength: '1' }), h('path', { class: 'trazo-fino', pathLength: '1' }));

/** Un texto marcado entero. */
export const marcado = (clave, modo, ...hijos) => h('span', { class: ['pasaje', `pasaje-${modo}`] }, hijos, trazo(clave, modo));

// ---- El pulso --------------------------------------------------------------

function azar(texto) {
  let a = 2166136261;
  for (let i = 0; i < texto.length; i++) a = Math.imul(a ^ texto.charCodeAt(i), 16777619);
  return () => {
    a = (a + 0x6d2b79f5) | 0;
    let t = Math.imul(a ^ (a >>> 15), 1 | a);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

/** Por dónde pasa una raya a pulso de (x, y) a (x + largo, y): puntos que se desvían poco. */
function pulso(x, y, largo, r, temblor, sesgo = 0) {
  const n = Math.max(3, Math.round(largo / (26 + r() * 12)));
  const fase = r() * 6.28;
  return Array.from({ length: n + 1 }, (_, i) => {
    const t = i / n;
    const v = (r() - 0.5) * 0.7 + Math.sin(fase + t * (3 + largo / 180)) * 0.75;
    return [x + largo * t + (i && i < n ? (r() - 0.5) * 6 : 0), y + temblor * v + sesgo * (0.5 - t)];
  });
}

/** La curva que pasa por todos los puntos. */
function curva(puntos) {
  const n = puntos.length - 1;
  let d = `M${puntos[0].map((v) => v.toFixed(1)).join(' ')}`;
  for (let i = 0; i < n; i++) {
    const [a, b, c, e] = [puntos[Math.max(0, i - 1)], puntos[i], puntos[i + 1], puntos[Math.min(n, i + 2)]];
    const k = 1 / 6;
    d += `C${(b[0] + (c[0] - a[0]) * k).toFixed(1)} ${(b[1] + (c[1] - a[1]) * k).toFixed(1)} ${(c[0] - (e[0] - b[0]) * k).toFixed(1)} ${(c[1] - (e[1] - b[1]) * k).toFixed(1)} ${c[0].toFixed(1)} ${c[1].toFixed(1)}`;
  }
  return d;
}

// ---- Medir y dibujar -------------------------------------------------------

const vivos = new Map(); // svg → {clave, modo}
const vistos = new Map(); // clave → modo con el que se dibujó por última vez
const letras = new Map();
let lienzo = null;
let ojo = null;
let tanda = 0;

/** Dónde cae la línea base y cuánto mide la x de una letra: sale de la fuente, no a ojo. */
function letra(el) {
  const { font, fontSize } = getComputedStyle(el);
  if (!letras.has(font)) {
    lienzo ??= document.createElement('canvas').getContext('2d');
    lienzo.font = font;
    const m = lienzo.measureText('x');
    letras.set(font, { cuerpo: parseFloat(fontSize), baja: m.fontBoundingBoxDescent, x: m.actualBoundingBoxAscent });
  }
  return letras.get(font);
}

function dibujar(svg) {
  const { clave, modo } = vivos.get(svg);
  const pasaje = svg.parentNode;
  const o = svg.getBoundingClientRect();
  const f = letra(pasaje);
  const grande = Math.min(1.9, Math.max(1, f.cuerpo / 19));
  const r = azar(clave + modo);
  let grueso = '';
  let fino = '';
  let largo = 0;
  for (const c of pasaje.getClientRects()) {
    if (c.width < 2) continue;
    const base = c.bottom - f.baja - o.top;
    const y = modo === 'hecho' ? base - f.x * 0.52 : base + Math.max(4, f.cuerpo * 0.2);
    const sale = modo === 'hecho' ? 3 + r() * 4 : r() * 3;
    const x = c.left - o.left - sale;
    const w = c.width + sale * 2;
    const sesgo = (modo === 'hecho' ? 1.6 : 0.9) * grande * (0.4 + r());
    const puntos = pulso(x, y, w, r, 0.85 * grande, sesgo);
    // El hilo fino recorre lo mismo casi encima y asoma por los extremos: así la punta afina como la de un lápiz.
    fino += curva(puntos.map(([a, b], i) => [a, b + (r() - 0.5) * 0.9 * grande * (i % 2 ? 1 : 0.4)]));
    const mella = [2 + r() * 4, 3 + r() * 7];
    grueso += curva(puntos.map(([a, b], i) => [i === 0 ? a + mella[0] : i === puntos.length - 1 ? a - mella[1] : a, b]));
    largo += w;
  }
  const [a, b] = svg.children;
  if (a.getAttribute('d') !== grueso) {
    a.setAttribute('d', grueso);
    b.setAttribute('d', fino);
  }
  svg.style.setProperty('--grano', grande.toFixed(2));
  return largo;
}

function repasar() {
  for (const svg of vivos.keys()) {
    if (svg.isConnected) dibujar(svg);
    else vivos.delete(svg);
  }
}

/** Una sola vez: repasar los trazos cuando cambia el texto, el ancho o la letra. */
function vigilar() {
  let pendiente = false;
  const luego = () => {
    if (pendiente) return;
    pendiente = true;
    requestAnimationFrame(() => {
      pendiente = false;
      repasar();
    });
  };
  ojo = new ResizeObserver(luego);
  new MutationObserver(luego).observe(document.getElementById('app'), { subtree: true, childList: true, characterData: true });
  document.fonts.addEventListener('loadingdone', () => {
    letras.clear();
    luego();
  });
}

function seguir(svg, clave, modo) {
  if (!ojo) vigilar();
  vivos.set(svg, { clave, modo });
  ojo.observe(svg.closest('p, h1, h2, h3, li, td, dd, label, div') ?? svg.parentNode);
  const largo = dibujar(svg);
  const antes = vistos.get(clave);
  vistos.set(clave, modo);
  if (antes === undefined || antes === modo || matchMedia('(prefers-reduced-motion: reduce)').matches) return;
  if (!tanda) requestAnimationFrame(() => (tanda = 0));
  const delay = Math.min(150, tanda++ * 16);
  const duration = Math.min(320, 170 + largo * 0.3);
  const muelle = getComputedStyle(svg).getPropertyValue('--muelle').trim();
  const easing = CSS.supports('transition-timing-function', muelle) ? muelle : 'ease-out';
  for (const p of svg.children) p.animate([{ strokeDasharray: '1 1', strokeDashoffset: 1 }, { strokeDasharray: '1 1', strokeDashoffset: 0 }], { duration, delay, easing, fill: 'backwards' });
}

/** Al cambiar de pantalla se empieza de nuevo: lo que ya estaba decidido aparece tachado, sin volver a dibujarse. */
export const olvidar = () => vistos.clear();
