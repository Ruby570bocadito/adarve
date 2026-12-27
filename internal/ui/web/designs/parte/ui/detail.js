// La ficha de un control: qué se ha leído, qué hay que decidir, por qué importa
// y cómo se arregla. Cada apartado lleva su nombre en su propio margen.

import { h } from '../../../core/vdom.js';
import { plural } from '../../../core/format.js';
import { RISKS, WAVES } from '../../../core/model.js';
import { resueltos } from './eleccion.js';
import { button, command, paso, severity, sinPartir, status } from './parts.js';

export function detail(c, s, a, onClose) {
  return h('aside', { key: c.id, class: 'ficha', 'data-detail': '', 'aria-label': `Control ${c.id}` },
    h('header', { class: 'ficha-cabeza' },
      h('p', { class: 'ficha-datos' }, status(c.status, c.statusLabel), severity(c.severity), h('span', { class: 'ident' }, c.id)),
      button({ iconName: 'close', 'aria-label': 'Cerrar la ficha', kind: 'quiet', small: true, class: 'ficha-cerrar', onClick: onClose }),
      h('h2', { tabindex: '-1' }, c.title),
      c.description && h('p', { class: 'ficha-que' }, c.description)),
    accepted(c), evidence(c), decide(c, s, a),
    c.rationale && row('Por qué importa', h('p', null, c.rationale)),
    fix(c, s, a),
    c.refs.length > 0 && row('Referencias', h('ul', { class: 'refs' }, c.refs.map((r) => h('li', { key: r.kind + r.label, title: r.kind },
      r.url ? h('a', { href: r.url, target: '_blank', rel: 'noreferrer noopener' }, r.label) : r.label)))));
}

const row = (title, ...content) => h('section', { key: title, class: 'ficha-parte' }, h('h3', null, title), h('div', { class: 'ficha-texto' }, content));

const accepted = (c) => c.exception && row(c.exception.expired ? 'Caducada' : 'Aceptado',
  h('p', null, h('b', null, `${c.exception.expired ? 'La excepción caducó el' : 'Hasta el'} ${c.exception.expires}.`), ` ${c.exception.reason}`, c.exception.owner && h('span', { class: 'nota' }, ` ${c.exception.owner}`)));

function evidence(c) {
  if (!c.checks.length) return row('Qué hay', h('p', null, c.message || 'Este control se revisa a mano: no hay nada que leer.'));
  return row('Qué hay', h('ul', { class: 'lecturas' }, c.checks.map((e, i) => h('li', { key: i, class: `lectura-${e.status}` },
    e.label && h('p', { class: 'lectura-que' }, e.label),
    h('dl', null,
      e.actual && [h('dt', null, 'Hay'), h('dd', { class: 'valor lectura-hay' }, e.actual)],
      e.expected && [h('dt', null, 'Se espera'), h('dd', { class: 'valor' }, e.expected)],
      e.source && [h('dt', null, 'Leído en'), h('dd', { class: 'valor lectura-en' }, e.source)]),
    e.message && h('p', { class: 'nota' }, sinPartir(e.message))))),
  c.message && c.checks.every((e) => e.message !== c.message) && h('p', { class: 'nota' }, sinPartir(c.message)));
}

/** Lo que pasa si se repara, dicho antes de pulsar. */
function consequences(c, s) {
  const score = s.report.data?.score;
  return [
    `${WAVES[c.wave]?.title ?? 'Sin ola'}, ${(RISKS[c.risk] ?? 'riesgo sin valorar').toLowerCase()}.`,
    c.gain > 0 && score?.scored && `Sube ${plural(c.gain, 'punto', 'puntos')}, hasta ${score.value + c.gain}.`,
    c.remote && 'Puede cortar el acceso remoto: si no confirmas que sigues entrando, se deshace solo.',
    c.reboot && 'Hay que reiniciar para completarlo.',
  ].filter(Boolean).join(' ');
}

function decide(c, s, a) {
  if (c.status !== 'fail') return null;
  const actions = s.state.data?.actions;
  if (resueltos(s).includes(c.id)) return row('Qué hacer', h('p', null, 'Parece resuelto después de la ronda: al leer el equipo ahora ya no está entre los fallos. La próxima ronda lo dirá.'));
  const blocked = c.auto && c.plan && c.plan.status !== 'planned' && (c.plan.status === 'nothing' ? `${c.plan.label}, y aun así falla: Adarve no tiene nada que cambiar.` : `${c.plan.label}${c.plan.reason ? `: ${c.plan.reason}` : ''}`.replace(/\.?$/, '.'));
  return row('Qué hacer',
    (c.canRepair || c.canExcept) && h('div', { class: 'mandos' },
      c.canRepair && button({ label: 'Reparar este control…', kind: 'primary', onClick: () => a.repair([c.id], c.remote) }),
      c.canExcept && button({ label: 'Aceptar el riesgo…', onClick: () => a.except(c.id) })),
    blocked ? h('p', null, blocked) : c.auto && h('p', null, consequences(c, s)),
    !c.auto && h('p', null, 'Adarve no lo repara: hay que arreglarlo a mano.', c.gain > 0 && s.report.data?.score.scored && ` Sube ${plural(c.gain, 'punto', 'puntos')}.`),
    !c.canRepair && !c.canExcept && actions && !actions.enabled && h('p', { class: 'nota' }, actions.reason));
}

function fix(c, s, a) {
  const done = c.status === 'pass' || c.status === 'na';
  if (done) return c.summary ? row('Cómo se consigue', h('p', null, c.summary)) : null;
  const byHand = [command(s, a, c.commands), c.gpo && h('p', { class: 'nota' }, 'Directiva de grupo: ', c.gpo)];
  return row(c.auto ? 'Cómo se arregla' : 'Cómo se hace',
    c.summary && h('p', null, sinPartir(c.summary)),
    c.impact && h('p', null, h('b', null, 'Antes de tocarlo: '), sinPartir(c.impact)),
    c.plan?.steps.length > 0 && h('div', { class: 'pasos' }, h('h4', null, 'Lo que cambiaría'), h('ul', null, c.plan.steps.map((t, i) => h('li', { key: i, class: 'valor' }, paso(t))))),
    c.commands && (c.auto ? h('details', null, h('summary', null, 'Hacerlo a mano'), byHand) : byHand));
}
