// Resumen: el plano del equipo, qué necesita atención ahora y qué se gana arreglándolo.

import { h } from '../../../core/vdom.js';
import { plural } from '../../../core/format.js';
import { severityLabel } from '../../../core/model.js';
import { href } from '../../../core/router.js';
import { jobModel, noRound, overviewModel } from '../../../core/select.js';
import { button, delta, empty, head, mark, part, scoreText, section, skeleton, wrapped } from '../ui/parts.js';
import { trend } from '../ui/charts.js';
import { blankFort, brokenFort, firstFort, fort, legend, wallList } from '../ui/fort.js';
import { plaza } from '../ui/plaza.js';
import { wallsOf } from '../ui/walls.js';
import { waves } from '../ui/waves.js';

export function overview(s, a) {
  const m = overviewModel(s);
  if (noRound(s)) return first(s, a);
  if (!m.report) return waiting(s, a);
  const walls = wallsOf(m.report);
  const wave = m.repair.waves.find((w) => w.wave === s.ui.ola);
  const ids = wave?.ids ?? [];
  const next = new Set(ids);
  const job = jobModel(s);
  const states = job?.scan && job.running ? job.checked : undefined;
  const at = s.ui.at ?? '';
  const onPoint = (id) => a.ui({ at: id });
  return [
    head({ title: m.headline.replace(/\.$/, ''), sub: `Perfil ${m.report.profile.name}${m.score.partial ? '. La puntuación es parcial: hay controles sin evaluar.' : ''}` }),
    h('div', { class: 'overview' },
      h('section', { class: 'overview-plan', 'aria-labelledby': 'r-plan' },
        h('h2', { id: 'r-plan', class: 'sr-only' }, 'Plano de los controles por categoría'),
        fort(walls, { next, at, onPoint, names: true, scale: true, states,
          center: states ? underway(job) : plaza({ score: m.score, after: wave && { value: wave.value, grade: wave.grade }, gain: wave && wave.value - m.score.value, with: wave && `con la ${wave.title.toLowerCase()}`,
            note: m.delta ? delta(m.delta.value, m.delta.since) : 'Primera ronda' }) }),
        legend(walls, { at, next }),
        repair(m, wave, ids, a)),
      h('div', { class: 'block' }, priorities(m), exposure(s, m, a), changes(m),
        section({ title: 'Evolución', id: 'r-trend', cls: 'part-trend', action: h('a', { href: href('historial') }, 'Ver el historial') }, trend(m.trend))),
      h('section', { class: 'overview-walls', 'aria-labelledby': 'r-walls' }, h('h2', { id: 'r-walls' }, 'Por categorías'), wallList(walls, { next }))),
  ];
}

const underway = (job) => h('div', { class: 'plaza' }, h('p', { class: 'plaza-figures' }, h('span', { class: 'plaza-score' }, h('b', null, job.done))), h('p', { class: 'plaza-note' }, job.total ? `de ${job.total} revisados` : 'revisados'));

/** Hoy o una ola: al elegirla, el plano enseña lo que se cerraría y la plaza, en cuánto quedaría. */
function repair(m, wave, ids, a) {
  if (!m.repair.auto) return h('p', { class: 'waves-none' }, m.failing ? 'Adarve no puede reparar solo nada de lo que falla.' : 'No hay nada que reparar.');
  const changes = plural(ids.length, 'cambio', 'cambios');
  return waves({ now: m.score, failing: m.failing, steps: m.repair.waves, wave: wave?.wave ?? 0, onPick: (n) => { a.ui({ ola: n }); if (n) a.choose.wave(n); }, foot: [
    h('p', null, wave ? [h('b', null, `${changes}. `), `${wave.note}.`] : `Adarve puede reparar ${m.repair.auto} de ${plural(m.failing, 'fallo', 'fallos')}. Elige una ola para verlo en el plano.`),
    button({ label: wave ? `Revisar ${changes}` : 'Ver el plan', kind: wave ? 'next' : 'plain', href: href('plan') })] });
}

const priorities = (m) => section({ title: 'Lo primero', id: 'r-first', cls: 'part-first', action: m.pending > m.priorities.length && h('a', { href: href('controles') }, `Ver los ${m.pending}`) },
  m.priorities.length ? h('ol', { class: 'priorities' }, m.priorities.map((p) => h('li', { key: p.id }, h('a', { href: p.href }, mark('fail', p.severity),
    h('span', { class: 'priority-title' }, wrapped(p.title)), h('span', { class: 'note' }, `${severityLabel(p.severity)} · ${p.category} · ${p.auto ? 'Lo repara Adarve' : 'A mano'}`)))))
    : empty('Nada pendiente.'));

const exposure = (s, m, a) => section({ title: 'En la red', id: 'r-exposure', cls: 'part-exposure', action: h('a', { href: href('exposicion') }, 'Ver los puertos') },
  part(s.surface, a, 'surface', () => h('dl', { class: 'figures' },
    figure('Exposición', scoreText({ ...m.exposure, scored: true, value: m.exposure.score })), figure('Abiertos a cualquiera', m.exposure.unknown ? 'Sin comprobar' : [h('b', null, m.exposure.open), ` de ${m.exposure.listening}`]),
    figure('Riesgos graves', h('b', null, m.exposure.severe))), skeleton(2)));
const figure = (label, ...value) => h('div', { key: label }, h('dt', null, label), h('dd', null, value));

function changes(m) {
  const c = m.changes;
  if (!c) return section({ title: 'Desde la ronda anterior', id: 'r-changes', cls: 'part-changes' }, h('p', { class: 'note' }, 'Es la primera ronda con este perfil: aún no hay con qué comparar.'));
  const row = (list, kind, one, many) => list.length > 0 && h('div', { key: kind, class: 'change-row' }, mark(kind, 'high'),
    h('p', null, h('b', null, `${plural(list.length, one, many)}: `), list.slice(0, 2).map((x, i) => [i > 0 && ', ', h('a', { key: x.id, href: href('controles', { estado: 'todos', id: x.id }) }, x.title)]),
      list.length > 2 && [' y ', h('a', { href: href('historial') }, plural(list.length - 2, 'más', 'más'))]));
  return section({ title: `Desde la ronda anterior, ${c.since}`, id: 'r-changes', cls: 'part-changes' },
    row(c.worse, 'fail', 'fallo nuevo', 'fallos nuevos'), row(c.fixed, 'pass', 'arreglado', 'arreglados'), !c.worse.length && !c.fixed.length && h('p', null, 'Nada ha cambiado.'));
}

function waiting(s, a) {
  const failed = s.report.status === 'error' ? 'report' : 'reports';
  return [
    head({ title: s[failed].status === 'error' ? 'No se ha podido leer la última ronda' : 'Leyendo la última ronda' }),
    s[failed].status === 'error' ? brokenFort(s, a, failed) : h('div', { class: 'overview', 'aria-busy': 'true' }, h('div', { class: 'overview-plan' }, blankFort()), h('div', { class: 'block' }, h('div', { class: 'part' }, skeleton(9)))),
  ];
}

const first = (s, a) => [
  head({ title: noRound(s).replace(/\.$/, '') }),
  firstFort(s, a, 'La primera ronda lee la configuración, sin cambiar nada, y tarda menos de un minuto.'),
];
