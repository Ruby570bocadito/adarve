// La ronda o el cambio en marcha: una marca por cada control que se va mirando.
// Al terminar, lo que ha pasado y a dónde ir a verlo.

import { h } from '../../../core/vdom.js';
import { num, plural } from '../../../core/format.js';
import { href } from '../../../core/router.js';
import { gradeOf } from '../../../core/model.js';
import { jobModel, model } from '../../../core/select.js';
import { button, conEquipo, nota } from './parts.js';
import { icon } from './icons.js';

export function jobPanel(s, a) {
  const j = jobModel(s);
  if (!j || (j.scan && j.state === 'done')) return null; // el resultado de una ronda es la pantalla entera
  return h('section', { key: 'job', class: ['trabajo', `trabajo-${j.state}`], 'aria-label': j.title },
    j.running ? progress(j, s, a) : result(j, a, model(s)), !j.scan && j.events.length > 0 && log(j));
}

const progress = (j, s, a) => h('div', { class: 'trabajo-cuerpo' },
  h('p', { class: 'trabajo-cuenta' }, h('b', null, num(j.done)), j.total > 0 && h('span', { class: 'nota' }, ` de ${num(j.total)}`)),
  h('div', { class: 'trabajo-texto' },
    h('div', { class: 'trabajo-fila' }, h('p', null, h('b', null, conEquipo(j.title, s))), j.cancellable && button({ label: 'Cancelar', small: true, onClick: a.cancel })),
    h('progress', { class: 'sr-only', max: j.total || 1, value: j.total ? j.done : undefined, 'aria-label': j.title }),
    j.total > 0 && ticks(j),
    h('p', { class: 'nota trabajo-paso' }, j.step || '\u00a0')));

/** Una raya por control, en el orden en que se miran: alta y negra si falla o no surte efecto, corta si va bien. */
function ticks(j) {
  const seen = j.scan ? Object.values(j.checked) : j.events.filter((e) => e.id).map((e) => (e.bad ? 'fail' : 'pass'));
  return h('div', { class: 'rayas', 'aria-hidden': 'true' }, Array.from({ length: j.total }, (_, i) => {
    const st = seen[i] ?? (i < j.done ? 'pass' : '');
    return h('i', { key: i, class: st && (st === 'fail' || st === 'error' ? 'es-fallo' : 'es-hecho') });
  }));
}

function result(j, a, grades) {
  const bad = j.state === 'failed' || j.status === 'failed';
  const title = j.state === 'cancelled' ? 'Ronda cancelada: no se ha guardado nada.' : j.state === 'failed' ? (j.scan ? 'La ronda no ha terminado.' : 'El cambio no ha terminado.') : j.summary || j.title;
  const d = j.score?.delta;
  return h('div', { class: 'trabajo-cuerpo' },
    h('p', { class: 'trabajo-cuenta' }, j.score ? nota({ value: j.score.after, grade: gradeOf(j.score.after, grades) }) : icon(bad ? 'warn' : 'check')),
    h('div', { class: 'trabajo-texto' }, h('div', { class: 'trabajo-fila' },
      h('div', { role: 'status' }, h('p', null, h('b', null, title)), j.error && h('p', null, j.error),
        j.score && h('p', null, d === 0 ? `La puntuación sigue en ${j.score.after}.` : `La puntuación pasa de ${j.score.before} a ${j.score.after}: ${plural(Math.abs(d), 'punto', 'puntos')} ${d > 0 ? 'más' : 'menos'}.`),
        j.reboot && h('p', null, 'Hay que reiniciar para completarlo.')),
      h('div', { class: 'mandos' },
        j.changeId && button({ label: 'Ver el cambio', small: true, href: href('historial', { cambio: j.changeId }), onClick: a.closeJob }),
        j.scan && button({ label: 'Repetir', small: true, onClick: () => a.scan() }),
        button({ iconName: 'close', kind: 'quiet', small: true, 'aria-label': 'Cerrar el aviso', onClick: a.closeJob })))));
}

const log = (j) => h('details', { class: 'trabajo-pasos', open: j.running ? true : undefined }, h('summary', null, j.running ? 'Lo que va haciendo' : 'Qué se ha hecho'),
  h('ol', null, j.events.map((e) => h('li', { key: e.key, class: e.bad && 'es-malo' }, h('span', { class: 'nota' }, e.title && e.label), h('span', null, e.title || e.label, e.message && h('span', { class: 'nota' }, ` ${e.message}`))))));
