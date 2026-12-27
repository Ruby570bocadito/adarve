// Piezas pequeñas que comparten todas las pantallas.

import { h } from '../../../core/vdom.js';
import { signed } from '../../../core/format.js';
import { severityLabel, statusLabel } from '../../../core/model.js';
import { noRound, running } from '../../../core/select.js';
import { flame, icon, mark } from './icons.js';

/** La gravedad: un fuego de su tamaño y su nombre. lit: falso si el control no está fallando. */
export const severity = (id, lit = true) => h('span', { class: ['sev', `sev-${id}`, !lit && 'is-cold'] }, flame(id, lit), severityLabel(id));
/** El estado, con su marca; lo que falla no la lleva si al lado ya está su fuego. */
export const status = (id, label = statusLabel(id)) => h('span', { class: `status status-${id}` }, id !== 'fail' && mark(id), label);

/** Un botón o, con href, un enlace con el mismo aspecto. */
export function button({ label, iconName, kind = 'plain', small = false, href, ...rest }) {
  const cls = ['btn', `btn-${kind}`, small && 'btn-small', !label && 'btn-icon'];
  const inner = [iconName && icon(iconName), label && h('span', null, label)];
  return href ? h('a', { class: cls, href, ...rest }, inner) : h('button', { type: 'button', class: cls, ...rest }, inner);
}

/** La diferencia con otra ronda, con su signo: siempre dice con cuál. */
export const delta = (value, since, before) => h('span', { class: 'delta' }, h('b', null, value === 0 ? 'Igual' : signed(value)),
  value === 0 ? ` que ${since}` : ` desde ${since}`, before !== undefined && value !== 0 && ` (${before})`);

/** Un texto para copiar: órdenes, rutas. */
export const copyable = (text, a, label = 'Copiar') => h('div', { class: 'code' },
  h('pre', { tabindex: '0' }, h('code', null, text)),
  button({ label, iconName: 'copy', small: true, onClick: () => a.copy(text, 'Copiado.') }));

/** El trozo de una pantalla que depende de un dato: cargando, con error o con su contenido. */
export function part(resource, a, name, content, lines = 4) {
  if (resource.data) return [resource.status === 'error' && problem(resource, a, name, true), content()];
  if (resource.status === 'error') return problem(resource, a, name, false);
  return skeleton(lines);
}

export const problem = (resource, a, name, stale) => h('div', { class: 'problem', role: 'alert' },
  icon('warn'), h('p', null, stale ? 'No se ha podido actualizar; esto es lo último que se leyó. ' : 'No se ha podido leer. ', resource.error),
  button({ label: 'Reintentar', small: true, onClick: () => a.reload(name) }));

export const skeleton = (lines) => h('div', { class: 'skeleton', 'aria-busy': 'true', 'aria-label': 'Cargando' },
  Array.from({ length: lines }, (_, i) => h('i', { key: i, style: { '--w': `${[62, 44, 54, 38, 58, 47][i % 6]}%` } })));

export const empty = (text, action) => h('div', { class: 'empty' }, h('p', null, text), action);

/** Un apartado con su título. */
export const section = ({ key, title, id, note, action, cls }, ...children) => h('section', { key: key ?? id, class: ['part', cls], 'aria-labelledby': id },
  h('div', { class: 'part-head' }, h('h2', { id }, title), note && h('p', { class: 'note' }, note), action && h('div', { class: 'part-action' }, action)), children);

/**
 * Lo de encima del horizonte: la cifra que contesta la pregunta de la pantalla,
 * el titular con lo que pasa y, si la hay, la franja dibujada. brief es el
 * titular del móvil, cuando el entero no cabe allí en dos líneas.
 */
export const sky = ({ figure, title, brief = title, sub, end, strip, cls }) => h('div', { key: 'sky', class: ['sky', strip && 'has-strip', cls] },
  h('div', { class: 'head' }, figure && h('div', { class: 'head-figure' }, figure),
    h('div', { class: 'head-text' },
      h('h1', { tabindex: '-1' }, brief === title ? title : [h('span', { class: 'wide' }, title), h('span', { class: 'brief' }, brief)]),
      sub && h('p', { class: 'sub' }, sub)),
    end && h('div', { class: 'head-end' }, end)),
  strip);

/** Lo de debajo: el mar, que es donde se trabaja. */
export const sea = (...children) => h('div', { key: 'sea', class: 'sea' }, children);

/** Antes de la primera ronda no hay más que enseñar que cómo hacerla. */
export const firstRound = (s, a, more) => sky({
  ...more, title: noRound(s), sub: 'La primera ronda lee la configuración, sin cambiar nada, y tarda menos de un minuto.',
  end: button({ label: 'Hacer la primera ronda', iconName: 'round', kind: 'primary', disabled: running(s), onClick: () => a.scan() }),
});

/** Una cifra grande con su nota. */
export const score = (x) => (x?.scored ? h('p', { class: 'figure' }, h('b', null, x.value), h('span', { class: 'figure-grade' }, x.grade))
  : h('p', { class: 'figure figure-none' }, 'Sin puntuación'));
