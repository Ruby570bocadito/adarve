// Resumen: qué necesita atención ahora y qué se gana arreglándolo.

import { h } from '../../../core/vdom.js';
import { num } from '../../../core/format.js';
import { STATUS } from '../../../core/model.js';
import { href } from '../../../core/router.js';
import { exceptionsModel, exposureModel, jobModel, noRound, overviewModel } from '../../../core/select.js';
import { blankCoast, coast, coastModel, count, towerText } from '../ui/coast.js';
import { trend } from '../ui/charts.js';
import { flame, icon } from '../ui/icons.js';
import { button, copyable, delta, empty, firstRound, part, problem, score, sea, section, severity, skeleton, sky } from '../ui/parts.js';
import { waves } from '../ui/waves.js';

export function overview(s, a) {
  const m = overviewModel(s);
  const job = jobModel(s);
  const round = job?.scan && job.running ? job : null;
  if (!m.report) return blank(s, a, round);
  const wave = round ? 0 : s.ui.ola ?? 0;
  const out = new Set(m.repair.waves.find((w) => w.wave === wave)?.ids);
  const towers = coastModel(s, round ? { checked: round.checked } : { out });
  const at = towers.find((t) => t.name === s.ui.torre);
  const strip = h('div', { class: 'strip strip-full' }, coast({
    towers, pointed: s.ui.torre, onPoint: (torre) => a.ui({ torre }), waves: wave, done: round && round.done, label: 'Categorías de controles',
  }));
  return [
    round ? marching(a, round, towers, at, strip) : sky({
      strip, title: m.headline, brief: brief(m.headline), sub: reading(at, towers, wave, m, out),
      figure: [score(m.score), m.score.partial ? h('p', { class: 'delta' }, 'Parcial: faltan controles por evaluar')
        : m.delta && h('p', null, delta(m.delta.value, m.delta.since, m.delta.before))],
      end: m.trend.length > 1 && trend(m.trend),
    }),
    sea(
      section({ id: 'r-repair', cls: 'part-repair', title: 'Lo que Adarve puede reparar', note: rest(m),
        action: m.repair.auto > 0 && h('a', { href: href('plan'), onClick: () => a.choose.wave(wave || 1) }, 'Abrir el plan') },
      // Mientras dura una ronda, lo de aquí abajo sigue siendo de la anterior.
      m.repair.auto ? waves({ name: 'ola', legend: 'Ver cómo quedaría', now: m.score, first: round ? 'Última ronda' : 'Ahora', failing: m.failing,
        steps: m.repair.waves, value: wave, onChoose: (ola) => a.ui({ ola }) })
        : empty(m.failing ? 'Nada que Adarve pueda reparar solo: lo que falla hay que hacerlo a mano.' : 'Nada por reparar.')),
      h('div', { class: 'columns' }, first(m), places(towers), exposed(s, a), h('div', { class: 'stack' }, changes(m), accepted(s, a)))),
  ];
}

/** El titular sin los incisos, que se leen más abajo. */
const brief = (text) => text.replace(/ \([^)]*\)(?=.* y hay )| en la red(?=\.$)|: todos los controles se cumplen/g, '');

const progressOf = (job) => (job.total ? job.done / job.total : 0);

/** El renglón de encima de la costa: la torre señalada, la ola elegida o qué significa cada marca. */
function reading(at, towers, wave, m, out) {
  const left = m.failing - out.size;
  const line = at ? [h('b', null, at.name), ` ${towerText(at)}`]
    : wave ? `Con la ola ${wave} ${out.size === 1 ? 'dejaría de fallar 1 control' : `dejarían de fallar ${out.size} controles`} y ${left === 1 ? 'quedaría 1' : `quedarían ${left}`}.`
      : [
        'Cada fuego es un control que falla; cuanto más grande, más pesa.',
        towers.some((t) => t.blind) && ' La niebla tapa lo que no se ha podido evaluar.',
        towers.some((t) => t.manual) && ' Cada gallardete, uno por revisar a mano.',
      ];
  // Al señalar una torre, quien usa lector de pantalla ya oye su nombre en el enlace.
  return h('span', { class: 'sub-reading', 'aria-hidden': at ? 'true' : undefined }, line);
}

/** Mientras dura la ronda, la costa cuenta cómo va. */
function marching(a, job, towers, at, strip) {
  const fails = Object.values(job.checked).filter((x) => x === 'fail').length;
  return sky({
    strip,
    figure: [h('p', { class: 'figure' }, h('b', null, num(job.done)), h('span', { class: 'figure-of' }, ` de ${num(job.total)}`)), h('p', { class: 'delta' }, 'controles mirados')],
    title: `Ronda en marcha: ${fails === 1 ? 'de momento falla 1 control' : fails ? `de momento fallan ${fails} controles` : 'de momento no falla nada'}.`,
    sub: [h('span', { class: 'sub-reading' }, at ? [h('b', null, at.name), ` ${towerText(at)}`] : job.step),
      h('progress', { class: 'sr-only', max: job.total || 1, value: job.done, 'aria-label': 'Ronda en marcha' })],
    end: job.cancellable && button({ label: 'Cancelar', onClick: a.cancel }),
  });
}

/** Lo que queda fuera de las olas: el acceso remoto y lo que se hace a mano. */
function rest(m) {
  const remote = m.repair.waves.reduce((n, w) => n + w.remote, 0);
  return [
    remote > 0 && `${remote} ${remote === 1 ? 'toca el acceso remoto y va' : 'tocan el acceso remoto y van'} aparte`,
    m.repair.manual > 0 && `${m.repair.manual} ${remote ? 'más, a mano' : 'hay que hacerlos a mano'}`,
  ].filter(Boolean).join('; ');
}

const first = (m) => section({
  title: 'Lo primero', id: 'r-first', cls: 'part-first',
  action: m.failing > 0 && h('a', { href: href('controles', { estado: 'fail' }) }, m.failing === 1 ? 'Ver el que falla' : `Ver los ${m.failing} que fallan`),
}, m.priorities.length ? h('ol', { class: 'priorities rows' }, m.priorities.map((p) => h('li', { key: p.id }, h('a', { href: p.href },
  severity(p.severity),
  h('span', { class: 'priority-title' }, p.title),
  h('span', { class: 'note' }, `${p.category} · ${p.auto ? 'Adarve puede repararlo' : 'Hay que hacerlo a mano'}`),
  icon('next'))))) : empty('Nada pendiente.'));

/** Las torres, por su nombre: en el móvil la costa se ve de lejos y se elige aquí. */
const places = (towers) => section({ title: 'Categorías', id: 'r-places', cls: 'places' }, h('ul', null,
  towers.map((t) => h('li', { key: t.name }, h('a', { href: t.href }, h('span', null, t.name), h('span', { class: 'tower-count' }, count(t)))))));

function exposed(s, a) {
  return section({ title: 'Exposición', id: 'r-exposure', cls: 'part-exposure', action: h('a', { href: href('exposicion') }, 'Ver los puertos') }, part(s.surface, a, 'surface', () => {
    const x = exposureModel(s);
    const rows = [['Cualquiera', x.open], ['Solo algunas redes', x.limited], ['Nadie: bloqueado', x.filtered], ['Sin comprobar', x.unknown]]
      .filter(([, ports]) => ports.length);
    return [
      h('p', { class: 'exposure-line' }, h('b', { class: 'figure-small' }, `${x.score.value} ${x.score.grade}`), x.delta && delta(x.delta.value, x.delta.since, x.delta.before)),
      rows.length ? h('dl', { class: 'reaches' }, rows.map(([label, ports]) => h('div', { key: label }, h('dt', null, label), h('dd', null, ports.map(port)))))
        : empty('Ningún servicio escucha en la red.'),
      h('p', { class: 'note' }, x.firewall.text),
    ];
  }, 4));
}

function port(p) {
  const worst = p.findings[0];
  return h('a', {
    key: p.key, class: 'port', href: href('exposicion', worst ? { id: worst.id } : { puerto: `${p.port}/${p.proto}` }),
    title: [p.name || p.process, worst?.title].filter(Boolean).join(': '),
  }, worst && flame(worst.severity), `${p.port}${p.proto === 'udp' ? '/udp' : ''}`);
}

function changes(m) {
  const c = m.changes;
  if (!c) return section({ title: 'Cambios', id: 'r-changes', cls: 'part-changes' }, empty('Con la próxima ronda se verá aquí qué ha cambiado.'));
  return section({ title: 'Cambios', id: 'r-changes', cls: 'part-changes', note: `desde ${c.since}`, action: h('a', { href: href('historial') }, 'Ver las rondas') },
    changeList('Han empeorado', c.worse, true), changeList('Se han arreglado', c.fixed), !c.worse.length && !c.fixed.length && empty('Nada ha cambiado.'));
}

const SHOWN = 3;
const changeList = (title, items, lit = false) => items.length > 0 && h('div', { class: 'change-list' }, h('h3', null, `${title}: ${items.length}`),
  h('ul', null, items.slice(0, SHOWN).map((c) => h('li', { key: c.id }, h('a', { href: href('controles', { estado: 'todos', id: c.id }) }, c.severity && flame(c.severity, lit), h('span', null, c.title)))),
    items.length > SHOWN && h('li', { key: 'more', class: 'more' }, `y ${items.length - SHOWN} más`)));

function accepted(s, a) {
  return section({ title: 'Riesgos aceptados', id: 'r-accepted', action: h('a', { href: href('excepciones') }, 'Ver las excepciones') }, part(s.exceptions, a, 'exceptions', () => {
    const { items } = exceptionsModel(s);
    if (!items.length) return empty('Ninguno.');
    return h('ul', { class: 'accepted' }, items.slice(0, SHOWN).map((e) => h('li', { key: e.key }, h('a', { href: e.href }, e.title || e.rule), h('span', { class: 'note' }, e.left))));
  }, 1));
}

/** Lo que lleva contado la primera ronda, por estados. */
function soFar(job) {
  const seen = Object.values(job.checked);
  const by = Object.entries(STATUS).map(([id, x]) => [x.label, seen.filter((v) => v === id).length]).filter(([, n]) => n);
  return section({ title: 'Lo mirado hasta ahora', id: 'r-sofar' }, by.length ? h('dl', { class: 'reaches tally' }, by.map(([label, n]) => h('div', { key: label }, h('dt', null, label), h('dd', null, num(n)))))
    : empty('Todavía nada.'));
}

/** Sin ninguna ronda, o antes de tener los datos. */
function blank(s, a, round) {
  const failed = [s.reports, s.report].find((r) => r.status === 'error');
  const strip = h('div', { class: 'strip strip-full' }, blankCoast({ progress: round && progressOf(round) }));
  // La red no necesita una ronda: se lee al abrir la consola.
  const known = (last) => sea(h('div', { class: 'columns' }, exposed(s, a), accepted(s, a), last));
  if (round) return [marching(a, round, [], null, strip), known(soFar(round))];
  if (noRound(s)) {
    return [
      firstRound(s, a, { strip, cls: 'is-first' }),
      known(section({ title: 'La ronda, en la terminal', id: 'r-terminal' }, copyable(`${s.state.data?.family === 'windows' ? '' : 'sudo '}adarve scan`, a))),
    ];
  }
  return [
    sky({ strip, title: failed ? 'No se ha podido leer la última ronda.' : 'Leyendo la última ronda…' }),
    sea(failed ? problem(failed, a, failed === s.report ? 'report' : 'reports', false) : skeleton(8)),
  ];
}
