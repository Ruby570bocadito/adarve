// La ronda o el cambio en marcha, y su resultado al terminar.

import { h } from '../../../core/vdom.js';
import { num, signed } from '../../../core/format.js';
import { href } from '../../../core/router.js';
import { jobModel } from '../../../core/select.js';
import { fort } from './fort.js';
import { button, mark } from './parts.js';
import { wallsOf } from './walls.js';

export function jobPanel(s, a) {
  const j = jobModel(s);
  if (!j) return null;
  if (j.scan && j.state === 'done') return null; // el resultado de una ronda es la pantalla entera
  return h('section', { key: 'job', class: ['job', `job-${j.state}`], 'aria-label': j.title },
    j.running ? progress(j, s, a) : result(j, a),
    !j.scan && j.events.length > 0 && h('details', { class: 'job-events', open: j.running ? true : undefined }, h('summary', null, j.running ? 'Lo que va haciendo' : 'Qué se ha hecho'),
      h('ol', null, j.events.map((e) => h('li', { key: e.key, class: 'change-row' }, mark(e.bad ? 'fail' : e.kind === 'verified' || e.kind === 'nothing' || e.kind === 'remote-confirmed' ? 'pass' : 'manual', 'high'),
        h('p', null, h('b', null, e.title || e.label), e.title && e.label && ` · ${e.label}`, e.message && h('span', { class: 'note' }, ' ', e.message)))))));
}

/** En Resumen el progreso es el propio plano; en las demás pantallas va aquí en pequeño. */
const progress = (j, s, a) => h('div', { class: 'job-row' },
  j.scan && s.route.view !== 'resumen' && s.report.data && h('div', { class: 'job-plan' }, fort(wallsOf(s.report.data), { states: j.checked, cls: 'is-place is-drawn' })),
  h('div', { class: 'job-text' },
    h('p', { class: 'job-title' }, h('b', null, j.title), j.total > 0 && h('span', null, `${num(j.done)} de ${num(j.total)}`)),
    h('progress', { class: 'progress', max: j.total || 1, value: j.total ? j.done : undefined, 'aria-label': j.title }),
    h('p', { class: 'note job-step', title: j.step }, j.step || ' ')),
  j.cancellable && button({ label: 'Cancelar', small: true, onClick: a.cancel }));

function result(j, a) {
  const good = j.state === 'done' && j.status !== 'failed';
  const title = j.state === 'cancelled' ? 'Ronda cancelada: no se ha guardado nada.' : j.state === 'failed' ? (j.scan ? 'La ronda no ha terminado' : 'El cambio no ha terminado') : j.summary || j.title;
  return h('div', { class: 'job-row' }, mark(good ? 'pass' : j.state === 'cancelled' ? 'skipped' : 'error'),
    h('div', { class: 'job-text' },
      h('p', null, h('b', null, title), j.score && (j.score.delta === 0 ? ` La puntuación sigue en ${j.score.after}.` : [` La puntuación pasa de ${j.score.before} a ${j.score.after} (`, h('b', null, signed(j.score.delta)), ').'])),
      j.error && h('p', null, j.error),
      j.reboot && h('p', null, 'Hay que reiniciar para completarlo.')),
    j.changeId && button({ label: 'Ver el cambio', small: true, href: href('historial', { cambio: j.changeId }), onClick: a.closeJob }),
    j.scan && button({ label: 'Repetir', small: true, onClick: () => a.scan() }),
    button({ iconName: 'close', kind: 'quiet', small: true, 'aria-label': 'Cerrar el aviso', onClick: a.closeJob }));
}
