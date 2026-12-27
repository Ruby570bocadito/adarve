// La ronda o el cambio en marcha, y su resultado al terminar.

import { h } from '../../../core/vdom.js';
import { num, signed } from '../../../core/format.js';
import { href } from '../../../core/router.js';
import { jobModel } from '../../../core/select.js';
import { march } from './coast.js';
import { button } from './parts.js';
import { icon } from './icons.js';

export function jobPanel(s, a) {
  const j = jobModel(s);
  if (!j) return null;
  if (j.scan && j.state === 'done') return null; // el resultado de una ronda es la pantalla entera
  return h('section', { key: 'job', class: ['job', `job-${j.state}`], 'aria-label': j.title },
    h('div', { class: 'job-head' }, j.running ? progress(j, a) : result(j, a)),
    !j.scan && j.events.length > 0 && h('details', { class: 'job-events', open: j.running ? true : undefined }, h('summary', null, j.running ? 'Lo que va haciendo' : 'Qué se ha hecho'),
      h('ol', null, j.events.map((e) => h('li', { key: e.key, class: e.bad && 'is-bad' }, h('b', null, e.title || e.label), e.title && e.label && ` · ${e.label}`,
        e.message && h('span', { class: 'note' }, ' ', e.message))))));
}

const progress = (j, a) => [
  h('div', { class: 'job-row' },
    h('p', { class: 'job-title' }, h('b', null, j.title), j.total > 0 && ` ${num(j.done)} de ${num(j.total)}`),
    h('p', { class: 'note job-step', title: j.step }, j.step),
    j.cancellable && button({ label: 'Cancelar', small: true, onClick: a.cancel })),
  h('div', { class: 'job-way' }, h('progress', { class: 'sr-only', max: j.total || 1, value: j.total ? j.done : undefined, 'aria-label': j.title }), march(j.total ? j.done / j.total : 0)),
];

const result = (j, a) => h('div', { class: 'job-row' },
  icon(j.state === 'done' && j.status !== 'failed' ? 'check' : 'warn'),
  h('div', { class: 'job-text' },
    h('p', null, h('b', null, j.state === 'cancelled' ? 'Ronda cancelada: no se ha guardado nada.' : j.state === 'failed' ? (j.scan ? 'La ronda no ha terminado' : 'El cambio no ha terminado') : j.summary || j.title),
      j.score && ` La puntuación ${j.score.delta === 0 ? `sigue en ${j.score.after}.` : `pasa de ${j.score.before} a ${j.score.after} (${signed(j.score.delta)}).`}`),
    j.error && h('p', null, j.error),
    j.reboot && h('p', null, 'Hay que reiniciar para completarlo.')),
  j.changeId && button({ label: 'Ver el cambio', small: true, href: href('historial', { cambio: j.changeId }), onClick: a.closeJob }),
  j.scan && button({ label: 'Repetir', small: true, onClick: () => a.scan() }),
  button({ iconName: 'close', kind: 'quiet', small: true, 'aria-label': 'Cerrar el aviso', onClick: a.closeJob }));
