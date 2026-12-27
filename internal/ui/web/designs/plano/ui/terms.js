// Los plazos de las excepciones en una misma escala de tiempo: cuál caduca antes y cuánto le queda.
// Cada uno es la piedra rayada de su control, estirada lo que dura.

import { h } from '../../../core/vdom.js';
import { calendar } from './calendar.js';

const share = (v) => `${Math.round(v * 1e4) / 100}%`;

/** items, las excepciones del modelo; las fechas las dice la lista de al lado. */
export function terms(items, { now, at = '', onPoint }) {
  const spans = items.map((e) => ({ e, from: Math.min(e.ends, e.since || now), to: e.ends }));
  const scale = calendar(spans.flatMap((x) => [x.from, x.to]), now);
  const place = (t) => share(scale.at(t));
  return h('div', { class: 'terms', 'aria-hidden': 'true', onPointerLeave: () => at && onPoint('') },
    h('p', { class: 'terms-now', style: { '--now': place(now) } }, h('span', null, 'Hoy')),
    h('ul', null, spans.map(({ e, from, to }) => h('li', {
      key: e.key, class: ['terms-row', at === e.rule && 'is-at'], onPointerEnter: () => at !== e.rule && onPoint(e.rule),
      style: { '--from': place(from), '--to': place(to), '--now': place(Math.min(Math.max(now, from), to)) },
    }, h('p', { class: 'terms-name' }, h('span', null, e.title || e.rule), h('b', null, e.left)), h('i', { class: 'terms-bar' })))),
    h('ol', { class: 'terms-axis' }, scale.ticks.map((t) => h('li', { key: t.at, style: { '--x': share(t.at) } }, t.label))));
}
