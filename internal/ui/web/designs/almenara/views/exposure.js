// Exposición: a qué se llega desde la red y qué hacer con ello.

import { h } from '../../../core/vdom.js';
import { plural } from '../../../core/format.js';
import { REACH, severe, severityLabel, severityRank } from '../../../core/model.js';
import { href } from '../../../core/router.js';
import { exposureModel } from '../../../core/select.js';
import { farCoast } from '../ui/coast.js';
import { flame, icon } from '../ui/icons.js';
import { button, delta, empty, part, problem, score, sea, section, severity, sky } from '../ui/parts.js';
import { fleet, fleetModel, shipText } from '../ui/ships.js';
import { table } from '../ui/table.js';

export function exposure(s, a) {
  const m = exposureModel(s);
  if (!m) {
    return [
      sky({ strip: farCoast(s), title: s.surface.status === 'error' ? 'No se ha podido leer la red de este equipo.' : 'Leyendo qué escucha en la red…' }),
      sea(part(s.surface, a, 'surface', () => null, 10)),
    ];
  }
  const zones = fleetModel(s, m);
  const at = zones.flatMap((z) => z.ships).find((x) => x.key === s.ui.barco);
  const { id, puerto } = s.route.params;
  const chosen = m.ports.find((p) => (puerto ? `${p.port}/${p.proto}` === puerto : id && p.findings.some((f) => f.id === id)))?.key ?? '';
  return [
    sky({
      strip: zones.length > 0 && h('div', { class: 'strip strip-sea' }, fleet({
        zones, host: s.state.data?.hostname ?? 'Este equipo', pointed: s.ui.barco, onPoint: (barco) => a.ui({ barco }),
      })),
      figure: [score(m.score), m.delta && h('p', null, delta(m.delta.value, m.delta.since, m.delta.before))], title: m.headline, brief: brief(m),
      sub: h('span', { class: 'sub-reading', 'aria-hidden': at ? 'true' : undefined }, at ? [h('b', null, at.name), ` ${shipText(at)}`] : m.firewall.text),
      end: button({ label: 'Volver a leer', iconName: 'round', small: true, disabled: s.surface.status === 'loading', onClick: () => a.reload('surface') }),
    }),
    sea(
      s.surface.status === 'error' && problem(s.surface, a, 'surface', true),
      h('div', { class: 'exposure' }, h('div', { class: 'stack' }, ports(m, chosen), context(m)), findings(m, a))),
  ];
}

function brief(m) {
  if (!m.open.length) return undefined;
  const grave = m.findings.filter((f) => severe(f.severity)).length;
  return `Cualquiera llega a ${plural(m.open.length, 'servicio', 'servicios')}${grave ? `: hay ${plural(grave, 'riesgo grave', 'riesgos graves')}` : ''}.`;
}

const worst = (p) => (p.findings.length ? severityRank(p.findings[0].severity) : 9);
const two = (first, second) => [first, second && [' ', h('span', { class: 'note' }, second)]];

/** Primero lo que está al alcance de más gente y, dentro de eso, lo que tiene más riesgo. */
const ordered = (list) => [...list].sort((a, b) => REACH[a.reach].order - REACH[b.reach].order || worst(a) - worst(b) || a.port - b.port).map((p) => ({ ...p, id: p.key }));

const ports = (m, chosen) => section({ title: 'Servicios que escuchan', id: 'e-ports', note: plural(m.ports.length, 'puerto', 'puertos') },
  m.ports.length ? table({
    caption: 'Servicios que escuchan', cls: 'table-ports', selected: chosen, rows: ordered(m.ports),
    columns: [
      { id: 'port', label: 'Puerto', num: true, cell: (p) => h('span', { class: 'port' }, h('b', null, p.port), `/${p.proto}`) },
      { id: 'main', label: 'Servicio', cell: (p) => two(h('span', { class: 'row-title' }, p.name || p.process || 'Desconocido'), [p.name && p.process, ...p.services].filter(Boolean).join(' · ')) },
      { id: 'reach', label: 'Quién llega', cell: (p) => h('span', { class: `reach reach-${p.reach}`, title: p.why }, two(p.reachLabel, p.reach === 'limited' && p.limit)) },
      { id: 'risk', label: 'Riesgo', cell: (p) => (p.findings.length
        ? h('a', { href: href('exposicion', { id: p.findings[0].id }), title: p.findings.map((f) => f.title).join('\n') }, severity(p.findings[0].severity)) : '—') },
      m.ports.some((p) => p.user) && { id: 'user', label: 'Cuenta', cell: (p) => p.user || '—' },
      { id: 'origin', label: 'Programa', cell: (p) => (p.origin ? h('span', { title: p.path }, two(p.origin.bad ? h('b', null, p.origin.label) : p.origin.label, p.origin.by)) : '—') },
    ].filter(Boolean),
  }) : empty('Ningún servicio escucha en este equipo.'));

const findings = (m, a) => section({
  title: 'Qué hay que cerrar', id: 'e-findings',
  action: m.canFix && m.fixable.length > 1 && button({
    label: `Limitar ${plural(m.fixable.length, 'hallazgo', 'hallazgos')} a la red local…`, small: true, kind: 'primary', onClick: () => a.limit(m.fixable.map((f) => f.id), true),
  }),
},
m.readOnly && m.fixable.length > 0 && h('p', { class: 'note' }, m.readOnly),
m.findings.length ? h('ul', { class: 'findings rows' }, m.findings.map((f) => finding(f, m, a)))
  : empty('Nada que cerrar: no se ha encontrado ninguna exposición de riesgo.'));

const finding = (f, m, a) => h('li', {
  // Al elegirlo se vuelve a poner, y al ponerse se deja a la vista.
  key: f.id + f.subject + (f.current ? ' elegido' : ''), class: ['finding', f.current && 'is-current'],
  onMount: f.current ? (el) => el.scrollIntoView({ block: 'nearest' }) : undefined,
}, flame(f.severity), h('div', null,
  h('h3', null, f.title),
  h('p', { class: 'finding-tags' }, severityLabel(f.severity), h('span', { class: 'id' }, f.subject)),
  h('p', null, f.detail),
  h('p', null, h('b', null, 'Qué hacer: '), f.fix),
  f.fixable && m.canFix && button({ label: 'Limitar a la red local…', small: true, onClick: () => a.limit([f.id], true) })));

const RIGHTS = { Full: 'control total', Change: 'escritura', Read: 'lectura' };
const access = (x) => (x.access ?? []).map((q) => `${q.account}: ${RIGHTS[q.right] ?? q.right}`).join(', ') || (x.options ?? []).join(', ');
const plain = (items, cls = 'plain') => h('ul', { class: cls }, items);

const context = (m) => h('div', { class: 'context' },
  section({ title: 'Quién administra el equipo', id: 'e-admins' }, m.admins.length
    ? plain(m.admins.map((x) => h('li', { key: x.name }, h('b', null, x.name), h('span', { class: 'note' }, ' ', x.source)))) : empty('No se ha podido leer.')),
  section({ title: 'Recursos compartidos', id: 'e-shares' }, m.shares.length
    ? plain(m.shares.map((x) => h('li', { key: x.name }, h('b', null, x.name), ' ', h('span', { class: 'value' }, x.path), h('span', { class: 'note' }, ' ', access(x))))) : empty('Ninguno.')),
  m.changes.length > 0 && section({ title: 'Desde la lectura anterior', id: 'e-changes', note: m.since },
    plain(m.changes.map((c) => h('li', { key: c.kind + c.subject }, icon(c.bad ? 'up' : 'down'), h('span', null, c.title))), 'plain moves')),
  m.notes.length > 0 && section({ title: 'Lo que no se ha podido ver', id: 'e-notes' }, plain(m.notes.map((t, i) => h('li', { key: i }, t)))));
