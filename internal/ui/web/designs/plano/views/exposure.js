// Exposición: a qué se llega desde la red, puerta a puerta, y qué hay que cerrar.

import { h } from '../../../core/vdom.js';
import { plural } from '../../../core/format.js';
import { severityLabel } from '../../../core/model.js';
import { exposureModel } from '../../../core/select.js';
import { brokenFort } from '../ui/fort.js';
import { byReach, gates, gatesLegend, lane, worst } from '../ui/gates.js';
import { button, delta, empty, head, mark, part, section, severity, skeleton, wrapped } from '../ui/parts.js';
import { plaza } from '../ui/plaza.js';
import { table } from '../ui/table.js';

const RIGHTS = { Full: 'control total', Change: 'escritura', Read: 'lectura' };

export function exposure(s, a) {
  const m = exposureModel(s);
  const again = button({ label: 'Volver a leer', iconName: 'round', small: true, kind: 'quiet', disabled: s.surface.status === 'loading', onClick: () => a.reload('surface') });
  const failed = s.surface.status === 'error';
  if (!m && failed) return [head({ title: 'No se ha podido leer la red' }), brokenFort(s, a, 'surface')];
  if (!m) return [head({ title: 'Leyendo qué escucha en la red', actions: again }), h('div', { class: 'split' }, skeleton(9), h('div', { class: 'block' }, h('div', { class: 'part' }, gates([]))))];
  const at = s.ui.at ?? '';
  const point = (id) => id !== at && a.ui({ at: id });
  const next = new Set(s.ui.cerrar ?? []);
  // La frase entera no cabe en un título: lo grave pasa a la segunda línea.
  const [what, grave] = m.headline.replace(/\.$/, '').split(': ');
  // Señalar el botón enseña qué puertas cerraría, antes de pulsarlo.
  const close = (ids, props) => button({ kind: 'next', ...props, onPointerEnter: () => a.ui({ cerrar: ids }), onPointerLeave: () => a.ui({ cerrar: [] }), onFocus: () => a.ui({ cerrar: ids }), onBlur: () => a.ui({ cerrar: [] }), onClick: () => a.limit(ids, true) });
  return [
    head({ title: what, sub: [grave && h('b', null, `${grave}. `), `Leído ${m.ago}. ${m.firewall.text}`], actions: again }),
    part(s.surface, a, 'surface', () => h('div', { class: 'split' },
      h('div', { class: 'split-main exposure-main' }, ports(m, at, point, next), findings(m, close)),
      side(m, at, point, next))),
  ];
}

const ports = (m, at, point, next) => section({ title: 'Puertos que escuchan', id: 'e-ports', note: m.ephemeral.length > 0 && `${plural(m.ephemeral.length, 'es pasajero', 'son pasajeros')}` },
  m.ports.length ? table({
    caption: 'Puertos que escuchan, del más abierto al más cerrado', cls: 'ports', rows: byReach(m.ports).map((p) => ({ ...p, id: p.key })), selected: at, onPoint: point,
    columns: [
      { id: 'port', label: 'Puerto', cell: (p) => h('span', { class: 'value' }, h('b', null, p.port), `/${p.proto}`) },
      { id: 'lane', label: 'De fuera a dentro', cell: (p) => lane(p.reach, worst(p)?.severity, p.reach === 'open' && p.findings.some((f) => next.has(f.id))) },
      { id: 'who', label: 'Quién llega', cell: (p) => h('span', { class: 'clip', title: p.why }, p.reach === 'limited' ? `Solo desde ${p.limit}` : p.reachLabel) },
      { id: 'service', label: 'Servicio', cell: (p) => h('div', { class: 'two' }, h('span', { class: 'row-title', title: p.name || p.process }, p.name || p.process || 'Desconocido'),
        h('span', { class: 'row-sub', title: [p.path, p.user && `Cuenta: ${p.user}`].filter(Boolean).join('\n') || undefined }, [p.name && p.process, ...p.services, p.user, p.origin?.bad && p.origin.label].filter(Boolean).join(' · '))) },
      { id: 'risk', label: 'Riesgo', cell: (p) => (worst(p) ? severity(worst(p).severity) : '—') },
    ],
  }) : empty('Ningún servicio escucha en este equipo.'));

const findings = (m, close) => section({ title: 'Qué hay que cerrar', id: 'e-findings',
  action: m.canFix && m.fixable.length > 1 && close(m.fixable.map((f) => f.id), { label: `Limitar ${plural(m.fixable.length, 'hallazgo', 'hallazgos')} a la red local…`, small: true }) },
  m.findings.length ? h('ul', { class: 'findings' }, m.findings.map((f) => h('li', { key: f.id + f.subject, class: ['finding', f.current && 'is-current'] }, mark('fail', f.severity),
    h('div', { class: 'finding-text' }, h('h3', null, wrapped(f.title)), h('p', { class: 'note' }, `${severityLabel(f.severity)} · `, h('span', { class: 'value' }, f.subject)), h('p', null, f.detail), h('p', null, h('b', null, 'Qué hacer: '), f.fix),
      f.fixable && m.canFix && h('p', null, close([f.id], { label: 'Limitar a la red local…', small: true, kind: 'plain' }))))))
    : empty('Nada que cerrar: no se ha encontrado ninguna exposición de riesgo.'));

function side(m, at, point, next) {
  const cell = (title, id, note, ...content) => section({ key: id, title, id, note }, ...content);
  return h('aside', { class: 'block exposure-side', 'aria-label': 'Las puertas del equipo' },
    cell('Exposición', 'e-drawing', m.delta && delta(m.delta.value, m.delta.since),
      gates(m.network, { next, at, onPoint: point, center: plaza({ score: m.score }) }), gatesLegend(m.network, { at, next })),
    m.changes.length > 0 && cell('Desde la lectura anterior', 'e-changes', m.since, h('ul', { class: 'plain' }, m.changes.map((c) => h('li', { key: c.kind + c.subject, class: 'change-row' }, mark(c.bad ? 'fail' : 'pass', c.severity ?? 'medium'), h('p', null, c.title))))),
    cell('Quién administra el equipo', 'e-admins', '', m.admins.length ? h('ul', { class: 'pairs' }, m.admins.map((x) => h('li', { key: x.name }, h('span', null, x.name), h('span', { class: 'note' }, x.source)))) : empty('No se ha podido leer.')),
    cell('Recursos compartidos', 'e-shares', '', m.shares.length ? h('ul', { class: 'pairs' }, m.shares.map((x) => h('li', { key: x.name }, h('span', null, x.name, ' ', h('span', { class: 'value' }, x.path)),
      h('span', { class: 'note' }, (x.access ?? []).map((q) => `${q.account}: ${RIGHTS[q.right] ?? q.right}`).join(', ') || (x.options ?? []).join(', '))))) : h('p', { class: 'note' }, 'Ninguno.')),
    m.notes.length > 0 && cell('Lo que no se ha podido ver', 'e-notes', '', h('ul', { class: 'plain' }, m.notes.map((t, i) => h('li', { key: i }, t)))));
}
