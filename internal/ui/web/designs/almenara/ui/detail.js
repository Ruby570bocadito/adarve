// La ficha de un control: por qué importa, qué se ha leído y cómo se arregla.

import { h } from '../../../core/vdom.js';
import { plural } from '../../../core/format.js';
import { RISKS, WAVES } from '../../../core/model.js';
import { button, copyable, severity, status } from './parts.js';

export function detail(c, a, onClose) {
  return h('aside', { key: c.id, class: 'detail', 'data-detail': '', 'aria-label': `Control ${c.id}` },
    h('header', { class: 'detail-head' },
      h('div', { class: 'detail-tags' }, status(c.status, c.statusLabel), severity(c.severity, c.status === 'fail'), h('span', { class: 'id' }, c.id)),
      button({ iconName: 'close', 'aria-label': 'Cerrar la ficha', kind: 'quiet', onClick: onClose }),
      h('h2', { tabindex: '-1' }, c.title),
      c.description && h('p', { class: 'detail-desc' }, c.description)),
    (c.canRepair || c.canExcept) && h('div', { class: 'detail-actions' },
      c.canRepair && button({ label: 'Reparar este control…', kind: 'primary', onClick: () => a.repair([c.id], c.remote) }),
      c.canExcept && button({ label: 'Aceptar el riesgo…', onClick: () => a.except(c.id) }),
      c.canRepair && c.gain > 0 && h('p', { class: 'note' }, `Sube ${plural(c.gain, 'punto', 'puntos')}.`)),
    c.exception && h('p', { class: ['callout', c.exception.expired && 'callout-warn'] },
      h('b', null, c.exception.expired ? `La excepción caducó el ${c.exception.expires}. ` : `Aceptado hasta el ${c.exception.expires}. `), c.exception.reason, c.exception.owner && ` (${c.exception.owner})`),
    c.rationale && block('Por qué importa', h('p', null, c.rationale)),
    block('Qué se ha leído', evidence(c)),
    fix(c, a),
    c.refs.length > 0 && block('Referencias', h('ul', { class: 'refs' }, c.refs.map((r) => h('li', { key: r.kind + r.label, title: r.kind },
      r.url ? h('a', { href: r.url, target: '_blank', rel: 'noreferrer noopener' }, r.label) : r.label)))));
}

const block = (title, ...children) => h('section', { key: title, class: 'detail-part' }, h('h3', null, title), children);

function evidence(c) {
  if (!c.checks.length) return h('p', { class: 'note' }, c.message || 'Este control se revisa a mano: no hay nada que leer.');
  return [
    h('table', { class: 'checks' }, h('caption', { class: 'sr-only' }, 'Lo esperado y lo leído'),
      h('thead', null, h('tr', null, h('th', { scope: 'col' }, 'Dónde'), h('th', { scope: 'col' }, 'Esperado'), h('th', { scope: 'col' }, 'Leído'))),
      // Primero lo que no se cumple.
      h('tbody', null, [...c.checks].sort((x, y) => (x.status === 'pass') - (y.status === 'pass')).map((e, i) => h('tr', { key: i, class: `check check-${e.status}` },
        h('td', null, e.label && h('span', { class: 'check-label' }, e.label), ' ', e.source && h('span', { class: 'value value-source' }, e.source), e.message && h('span', { class: 'note' }, e.message)),
        h('td', { class: 'value', 'data-label': 'Esperado' }, e.expected || '—'), h('td', { class: 'value value-read', 'data-label': 'Leído' }, e.actual || '—'))))),
    c.message && c.checks.every((e) => e.message !== c.message) && h('p', { class: 'note' }, c.message),
  ];
}

function fix(c, a) {
  if (c.status === 'pass' || c.status === 'na') return c.summary && block('Cómo se consigue', h('p', null, c.summary));
  return block(c.auto ? 'Cómo se arregla' : 'Cómo se arregla a mano',
    h('p', null, c.summary),
    c.impact && h('p', { class: 'callout callout-warn' }, h('b', null, 'Antes de tocarlo: '), c.impact),
    c.auto && h('ul', { class: 'facts' },
      h('li', null, `${RISKS[c.risk] ?? 'Riesgo sin valorar'}: ${WAVES[c.wave]?.title.toLowerCase()}`),
      c.remote && h('li', null, 'Puede cortar el acceso remoto: se deshace solo si no lo confirmas'),
      c.reboot && h('li', null, 'Hay que reiniciar para completarlo')),
    c.plan?.steps.length > 0 && h('div', { class: 'steps' }, h('h4', null, 'Lo que cambiaría'), h('ul', null, c.plan.steps.map((t, i) => h('li', { key: i, class: 'value' }, t)))),
    c.plan && c.plan.status !== 'planned' && c.auto && h('p', { class: 'note' }, c.plan.label, c.plan.reason && `: ${c.plan.reason}`),
    c.commands && h('details', { class: 'by-hand' }, h('summary', null, 'Hacerlo a mano'), copyable(c.commands, a), c.gpo && h('p', { class: 'note' }, 'Directiva de grupo: ', c.gpo)));
}
