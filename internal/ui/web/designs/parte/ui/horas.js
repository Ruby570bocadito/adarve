// El margen: lo último que ha pasado en el equipo y a qué hora.

import { h } from '../../../core/vdom.js';
import { clock, plural } from '../../../core/format.js';
import { href } from '../../../core/router.js';
import { previous, rounds } from '../../../core/select.js';
import { dia } from './frases.js';

/** Rondas y cambios, del más reciente al más antiguo: [{t, hora, dia, que, detalle, href}]. */
function asientos(s, limite = 10) {
  const deRonda = rounds(s).map((r) => {
    const antes = previous(s, r);
    const d = antes && r.score.scored && antes.score.scored ? r.score.value - antes.score.value : null;
    return { id: r.id, t: r.finished_at, tipo: 'ronda', que: r.score.scored ? ['Ronda: ', h('b', null, r.score.value), `, ${r.score.grade}`] : ['Ronda sin puntuación'],
      detalle: r.filtered ? `solo ${plural(r.score.total, 'control', 'controles')}` : d === null ? '' : d === 0 ? 'igual que la anterior' : `${plural(Math.abs(d), 'punto', 'puntos')} ${d > 0 ? 'más' : 'menos'}`, href: href('historial', antes ? { de: antes.id, a: r.id } : { a: r.id }) };
  });
  const deCambio = (s.changes.data ?? []).map((c) => ({ id: c.id, t: c.created_at, tipo: 'cambio',
    que: [c.status === 'rolled-back' ? 'Cambio deshecho' : c.profile === 'surface' ? 'Firewall limitado' : plural(c.verified, 'control reparado', 'controles reparados')],
    detalle: [c.profile !== 'surface' && `ola ${c.wave}`, c.failed > 0 && `${c.failed} sin efecto`].filter(Boolean).join(', '), href: href('historial', { cambio: c.id }) }));
  return [...deRonda, ...deCambio].sort((x, y) => Date.parse(y.t) - Date.parse(x.t)).slice(0, limite).map((x) => ({ ...x, hora: clock(x.t), dia: dia(x.t, s.now) }));
}

/** El margen necesita los cambios, y las cuentas de las olas, saber qué se puede reparar en este equipo. */
function leer(s, a) {
  if (s.changes.status === 'idle') a.reload('changes');
  if (s.plan.status === 'idle') a.reload('plan');
}

export function horas(s, a, limite) {
  const items = asientos(s, limite);
  return h('aside', { class: 'horas', 'aria-label': 'Lo último que ha pasado', onMount: () => leer(s, a) },
    h('h2', { class: 'horas-titulo' }, 'Lo último'),
    h('ol', null, items.map((x, i) => [x.dia !== items[i - 1]?.dia && h('li', { key: `dia-${x.dia}`, class: 'horas-dia' }, x.dia),
      h('li', { key: x.id }, h('a', { href: x.href }, h('time', { datetime: x.t }, x.hora), h('span', { class: 'horas-que' }, x.que), x.detalle && h('span', { class: 'horas-detalle' }, x.detalle)))])));
}
