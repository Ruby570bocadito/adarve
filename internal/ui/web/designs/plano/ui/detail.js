// La ficha de un control: qué se ha leído, por qué importa y cómo se arregla. Arriba,
// dónde está en el plano; abajo, siempre a mano, lo que se puede hacer con él.

import { h } from '../../../core/vdom.js';
import { plural } from '../../../core/format.js';
import { RISKS, STATUS, WAVES, severityLabel } from '../../../core/model.js';
import { fort } from './fort.js';
import { button, copyable, mark } from './parts.js';
import { wallsOf } from './walls.js';

export function detail(c, a, onClose, { report, next } = {}) {
  const walls = report ? wallsOf(report) : [];
  const drawn = walls.some((w) => w.stones.some((x) => x.id === c.id));
  return h('aside', { key: c.id, class: 'detail', 'data-detail': '', 'aria-label': `Control ${c.id}` },
    h('div', { class: 'detail-scroll' },
      h('header', { class: 'detail-head' },
        h('div', { class: 'detail-text' },
          h('p', { class: 'detail-tags' }, mark(c.status, c.severity), h('span', null, h('b', null, c.statusLabel), ` · ${severityLabel(c.severity)}`)),
          h('h2', { tabindex: '-1' }, c.title),
          h('p', { class: 'id' }, `${c.category} · ${c.id}`)),
        drawn && h('div', { class: 'detail-place' }, fort(walls, { here: [c.id], next, cls: 'is-place' })),
        button({ iconName: 'close', 'aria-label': 'Cerrar la ficha', kind: 'quiet', cls: 'detail-close', onClick: onClose })),
      h('p', { class: 'detail-desc' }, c.description),
      c.exception && h('p', { class: ['callout', c.exception.expired && 'callout-warn'] },
        h('span', null, h('b', null, c.exception.expired ? `La excepción caducó el ${c.exception.expires}. ` : `Aceptado hasta el ${c.exception.expires}. `), c.exception.reason, c.exception.owner && ` (${c.exception.owner})`)),
      h('section', { class: 'detail-part' }, h('h3', null, 'Qué se ha leído'), evidence(c)),
      c.rationale && h('section', { class: 'detail-part' }, h('h3', null, 'Por qué importa'), h('p', null, c.rationale)),
      fix(c, a),
      c.refs.length > 0 && h('section', { class: 'detail-part' }, h('h3', null, 'Referencias'),
        h('ul', { class: 'refs' }, c.refs.map((r) => h('li', { key: r.kind + r.label, title: r.kind },
          r.url ? h('a', { href: r.url, target: '_blank', rel: 'noreferrer noopener' }, r.label) : r.label))))),
    (c.canRepair || c.canExcept) && h('div', { class: 'detail-actions' },
      c.canRepair && button({ label: 'Reparar este control…', kind: 'next', onClick: () => a.repair([c.id], c.remote) }),
      c.canExcept && button({ label: 'Aceptar el riesgo…', onClick: () => a.except(c.id) }),
      c.canRepair && c.gain > 0 && h('p', { class: 'note' }, `+${plural(c.gain, 'punto', 'puntos')}`, h('span', { class: 'gain-more' }, ' al repararlo'))));
}

function evidence(c) {
  if (!c.checks.length) return h('p', null, c.message || 'Este control se revisa a mano: no hay nada que leer.');
  const bad = (e) => e.status === 'fail' || e.status === 'error';
  return [
    h('ul', { class: 'checks' }, c.checks.map((e, i) => h('li', { key: i, class: ['check', bad(e) && 'is-bad'] },
      e.label && h('p', { class: 'check-label' }, c.checks.length > 1 && mark(e.status, c.severity), e.label, h('span', { class: 'sr-only' }, ` (${STATUS[e.status]?.label ?? e.status})`)),
      h('dl', null,
        e.actual && [h('dt', null, 'Leído'), h('dd', { class: 'value is-read' }, e.actual)],
        e.expected && [h('dt', null, 'Esperado'), h('dd', { class: 'value' }, e.expected)],
        e.source && [h('dt', null, 'De'), h('dd', { class: 'value' }, e.source)]),
      e.message && h('p', { class: 'note' }, e.message)))),
    c.message && c.checks.every((e) => e.message !== c.message) && h('p', { class: 'note' }, c.message),
  ];
}

function fix(c, a) {
  if (c.status === 'pass' || c.status === 'na') {
    return c.summary && h('section', { class: 'detail-part' }, h('h3', null, 'Cómo se consigue'), h('p', null, c.summary));
  }
  return h('section', { class: 'detail-part' }, h('h3', null, c.auto ? 'Cómo se arregla' : 'Cómo se arregla a mano'),
    h('p', null, c.summary),
    c.impact && h('p', { class: 'callout callout-warn' }, h('span', null, h('b', null, 'Antes de tocarlo: '), c.impact)),
    c.plan?.steps.length > 0 && h('div', { class: 'steps' }, h('h4', null, 'Lo que cambiaría'), h('ul', { class: 'value' }, c.plan.steps.map((t, i) => h('li', { key: i }, t)))),
    c.auto && h('ul', { class: 'facts' },
      h('li', null, `${RISKS[c.risk] ?? 'Riesgo sin valorar'}: ${WAVES[c.wave]?.title.toLowerCase()}`),
      c.remote && h('li', null, 'Puede cortar el acceso remoto: se deshace solo si no lo confirmas'),
      c.reboot && h('li', null, 'Hay que reiniciar para completarlo')),
    c.plan && c.plan.status !== 'planned' && c.auto && h('p', { class: 'note' }, c.plan.label, c.plan.reason && `: ${c.plan.reason}`),
    c.commands && h('details', { class: 'by-hand', open: c.auto ? undefined : true }, h('summary', null, 'Hacerlo a mano'), copyable(c.commands, a), c.gpo && h('p', { class: 'note' }, 'Directiva de grupo: ', c.gpo)));
}
