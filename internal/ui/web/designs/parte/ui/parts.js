// Piezas pequeñas que comparten todas las pantallas.

import { h } from '../../../core/vdom.js';
import { num } from '../../../core/format.js';
import { severityLabel, severityRank, statusLabel } from '../../../core/model.js';
import { noRound } from '../../../core/select.js';
import { aLas, deDia } from './frases.js';
import { icon } from './icons.js';

/** La gravedad se cuenta con palotes, como en un libro: cuatro es crítico, uno es bajo. */
export const severity = (id) => h('span', { class: `grav grav-${id}` },
  h('span', { class: 'palotes', 'aria-hidden': 'true' }, [0, 1, 2, 3].map((i) => h('i', { key: i, class: i < 4 - severityRank(id) && 'lleno' }))), severityLabel(id));

export const status = (id, label = statusLabel(id)) => h('span', { class: `estado estado-${id}` }, label);

/** Un texto que nombra el equipo: el nombre no se parte por su guion al cambiar de línea. */
export function conEquipo(t, s) {
  const host = s.state.data?.hostname;
  const i = host ? t.indexOf(host) : -1;
  return i < 0 ? t : [t.slice(0, i), h('span', { class: 'junto' }, host), t.slice(i + host.length)];
}

/** Un texto con órdenes o reglas dentro: ni «-RemoteAddress» ni «INPUT #3» se parten. */
export const sinPartir = (t) => (t ?? '').split(/((?<=[\s(])--?[A-Za-z][\w-]*|«[^»]{1,14}»)/).map((x, i) => (i % 2 ? h('span', { class: 'entera' }, x) : x));

/** Un paso, «permisos /etc/shadow → 0640»: el valor no se queda solo en la línea siguiente. */
export const paso = (t) => t.replace(/ → (?=\S{1,16}$)/, ' →\u00a0');

/** Un botón o, con href, un enlace con el mismo aspecto. */
export function button({ label, iconName, kind = 'plain', small = false, href, class: extra, ...rest }) {
  const cls = ['btn', `btn-${kind}`, small && 'btn-corto', !label && 'btn-icono', extra];
  const inner = [iconName && icon(iconName), label && h('span', null, label)];
  return href ? h('a', { class: cls, href, ...rest }, inner) : h('button', { type: 'button', class: cls, ...rest }, inner);
}

/** Una puntuación escrita: la cifra y su nota. */
export const nota = (x) => (x?.scored === false ? h('span', { class: 'puntos' }, '—') : h('span', { class: 'puntos' }, h('b', null, x.value), ' ', h('span', { class: 'letra' }, x.grade)));

/** Copia y lo dice en el propio botón durante un momento. */
export const copyButton = (s, a, { id, label = 'Copiar', text, done = 'Copiado.', ...rest }) => button({
  label: s.ui.copiado === id ? 'Copiado' : label, iconName: s.ui.copiado === id ? 'check' : 'copy', small: true, ...rest,
  onClick: async () => {
    if (!(await a.copy(typeof text === 'function' ? text() : text, done))) return;
    a.ui({ copiado: id });
    setTimeout(() => a.ui({ copiado: '' }), 2400);
  },
});

/** Una orden de la terminal, lista para copiar. */
export const command = (s, a, text, id = text) => h('div', { class: 'orden' }, h('pre', { tabindex: '0', 'aria-label': 'Orden de la terminal' }, h('code', null, text)), copyButton(s, a, { id, text }));

/** El trozo de una pantalla que depende de un dato: cargando, con error o con su contenido. */
export function part(resource, a, name, content, waiting = lines(4)) {
  if (resource.data) return [resource.status === 'error' && problem(resource, a, name, true), content()];
  return resource.status === 'error' ? problem(resource, a, name, false) : waiting;
}

/** Si la consola entera no responde ya lo dice la franja de arriba: aquí solo qué mirar. */
export const problem = (resource, a, name, stale, offline = '') => h('div', { key: `problema-${name}`, class: 'problema', role: 'alert' },
  icon('warn'), h('p', null, offline && offline === resource.error ? 'Comprueba que adarve ui sigue abierto en la terminal y vuelve a intentarlo.'
    : [h('b', null, stale ? 'No se ha podido actualizar.' : 'No se ha podido leer.'), stale ? ' Esto es lo último que se leyó. ' : ' ', resource.error]),
  button({ label: 'Reintentar', small: true, onClick: () => a.reload(name) }));

/** Renglones sin escribir: lo que ocupará el texto cuando llegue. */
export const lines = (n, cls = '') => h('div', { class: ['renglones', cls], 'aria-busy': 'true', role: 'status', 'aria-label': 'Cargando' },
  Array.from({ length: n }, (_, i) => h('i', { key: i, style: { '--w': `${[96, 88, 93, 72, 90, 64][i % 6]}%` } })));

/** Estados o grupos en una fila, con su cuenta; el actual, subrayado. En el móvil no caben en una fila: son un desplegable. */
export const tabs = (label, items, pick) => [
  h('div', { key: 'pestanas', class: 'pestanas', role: 'group', 'aria-label': label }, items.map((t) => h('button', {
    key: t.id, type: 'button', class: 'pestana', 'aria-pressed': String(!!t.current), onClick: () => pick(t.id),
  }, t.label, ' ', h('span', { class: 'pestana-cuenta' }, num(t.count))))),
  h('label', { key: 'pestanas-movil', class: 'elige pestanas-movil' }, h('span', { class: 'sr-only' }, label),
    h('select', { value: items.find((t) => t.current)?.id ?? '', onChange: (ev) => pick(ev.target.value) }, items.map((t) => h('option', { key: t.id, value: t.id }, `${t.label} (${num(t.count)})`)))),
];

export const empty = (text, action) => h('div', { class: 'vacio' }, h('p', null, text), action);

/** La cabecera de una pantalla: en el margen, cuándo; al lado, qué pasa. */
export const head = ({ margin, title, lead, actions, cls }) => h('header', { class: ['cabeza', cls] },
  h('div', { class: 'al-margen' }, margin),
  h('div', { class: 'cabeza-texto' }, h('div', { class: 'cabeza-fila' }, h('h1', { tabindex: '-1' }, title), actions && h('div', { class: 'cabeza-mandos' }, actions)), lead && h('p', { class: 'entradilla' }, lead)));

/** Al margen de la cabecera: de qué ronda se habla. */
export const cuando = (s) => h('p', { class: 'hora-de' }, `Ronda ${deDia(s.report.data.finished_at, s.now)} `, h('br'), aLas(s.report.data.finished_at));

/** Una pantalla que necesita una ronda y todavía no la tiene: leyendo, con error o sin ninguna. */
export function sinRonda(s, a, title, text) {
  const failed = s.reports.status === 'error' ? 'reports' : s.report.status === 'error' ? 'report' : '';
  return h('div', { class: 'hoja' }, h('div', { class: 'al-margen' }), h('div', { class: 'lectura' }, h('h1', { tabindex: '-1' }, title),
    failed ? problem(s[failed], a, failed, false, s.offline) : noRound(s) ? empty(`${noRound(s)} ${text}`, button({ label: 'Hacer la primera ronda', kind: 'primary', disabled: !!s.job, onClick: () => a.scan() })) : lines(9)));
}

/** Un apartado: lo que va al margen, su título y su contenido. */
export const section = ({ key, id, title, margin, note, action, cls }, ...children) => h('section', { key: key ?? id, class: ['apartado', cls], 'aria-labelledby': id },
  h('div', { class: 'al-margen' }, margin),
  h('div', { class: 'apartado-texto' }, h('div', { class: 'apartado-cabeza' }, h('h2', { id }, title), note && h('p', { class: 'nota' }, note), action && h('div', { class: 'apartado-mando' }, action)), children));
