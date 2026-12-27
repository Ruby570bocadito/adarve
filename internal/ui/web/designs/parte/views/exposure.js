// Exposición: el registro de las puertas. A qué se llega desde la red, quién
// llega y, anotado debajo de cada puerta, el riesgo y lo que hay que hacer.

import { h } from '../../../core/vdom.js';
import { plural } from '../../../core/format.js';
import { severe } from '../../../core/model.js';
import { exposureModel, running } from '../../../core/select.js';
import { capital } from '../ui/decidir.js';
import { marcado } from '../ui/lapiz.js';
import { button, empty, head, lines, problem, section, severity, sinPartir, tabs } from '../ui/parts.js';
import { parrafo, prosa } from '../ui/prosa.js';
import { ALCANCES, registro } from '../ui/puertas.js';
import { table } from '../ui/table.js';
import { cambioDeExposicion, deExposicion, entradaDeExposicion } from '../ui/titulares.js';

const NOTAS = { open: 'Llega quien esté en la red.', unknown: 'No se ha podido saber qué hace el firewall con ellos.', limited: 'El firewall deja pasar solo a una parte de la red.', filtered: 'Escuchan, pero el firewall no deja pasar a nadie.', local: 'Solo se llega desde el propio equipo.' };

export function exposure(s, a) {
  const m = exposureModel(s);
  if (!m) return h('div', { class: 'hoja' }, h('div', { class: 'al-margen' }), h('div', { class: 'lectura' },
    h('h1', { tabindex: '-1' }, s.surface.status === 'error' ? 'No se ha podido leer la red' : 'Leyendo qué escucha en la red'), s.surface.status === 'error' ? problem(s.surface, a, 'surface', false, s.offline) : lines(9)));
  const r = registro(m, s.route.params);
  return h('div', { class: 'hoja-lista hoja-exposicion' },
    h('div', { class: 'con-lado' },
      head({ margin: [h('p', { class: 'hora-de' }, 'Leída ', m.ago), button({ label: 'Volver a leer', small: true, class: 'al-margen-mando', disabled: s.surface.status === 'loading', onClick: () => a.reload('surface') })],
        title: prosa(deExposicion(m)), lead: parrafo(entradaDeExposicion(m, s.surface.data.firewall)) }),
      score(s, a, m)),
    s.surface.status === 'error' && problem(s.surface, a, 'surface', true, s.offline),
    m.ports.length > 0 && filter(m, r, a),
    register(s, a, m, r), others(s, a, m, r), rest(m));
}

const score = (s, a, m) => h('section', { class: 'bloque lado resultado', 'aria-labelledby': 'e-nota' },
  h('h2', { id: 'e-nota' }, 'Puntuación de la red'), capital(m.score), h('p', { class: 'nota' }, cambioDeExposicion(m)),
  m.fixable.length > 0 && (m.readOnly ? h('p', { class: 'nota' }, m.readOnly)
    : h('div', { class: 'mandos' }, button({ label: `Limitar ${plural(m.fixable.length, 'riesgo', 'riesgos')} a la red local…`, kind: 'primary', disabled: running(s), onClick: () => a.limit(m.fixable.map((f) => f.id), true) }))));

function filter(m, r, a) {
  const now = r.graves ? 'graves' : r.alcance;
  const items = [
    { id: '', label: 'Todos', count: m.ports.length }, { id: 'red', label: 'En la red', count: m.network.length },
    ...ALCANCES.map((x) => ({ id: x.id, label: x.label, count: m[x.de].length })),
    { id: 'graves', label: 'Con riesgo crítico o alto', count: registro(m, { riesgo: 'graves' }).puertas.length },
  ].filter((x) => x.count > 0 || x.id === now || x.id === '');
  return h('div', { class: 'filtros' }, tabs('Quién llega', items.map((x) => ({ ...x, current: x.id === now })), (id) => a.params({ alcance: id === 'graves' ? '' : id, riesgo: id === 'graves' ? id : '', id: '' })));
}

function register(s, a, m, r) {
  if (!m.ports.length) return h('div', { class: 'hoja' }, h('div', { class: 'al-margen' }), empty('Ningún programa escucha en este equipo.'));
  const rows = r.puertas.map((p) => ({ ...p, id: p.key }));
  const groups = [...ALCANCES.map((x) => ({ id: x.id, title: x.label, note: NOTAS[x.id], rows: rows.filter((p) => p.reach === x.id && !p.ephemeral) })),
    { id: 'temporales', title: 'Temporales', note: 'El sistema los abre y los cierra según los necesita.', rows: rows.filter((p) => p.ephemeral && p.reach !== 'local') },
    { id: 'temporales-locales', title: 'Temporales, solo en este equipo', rows: rows.filter((p) => p.ephemeral && p.reach === 'local') }].filter((g) => g.rows.length);
  if (!groups.length) return h('div', { class: 'hoja' }, h('div', { class: 'al-margen' }), empty('No hay ningún puerto así.'));
  return table({
    caption: 'Puertos que escuchan', cls: 'tabla-puertas', groups, selected: rows.find((p) => p.findings.some((f) => f.current))?.key,
    under: (p) => p.notas.length > 0 && p.notas.map((f) => finding(f, s, a, m)),
    columns: [
      { id: 'puerto', label: 'Puerto', cell: (p) => h('span', { class: 'valor' }, h('b', null, p.port), `/${p.proto}`) },
      { id: 'servicio', label: 'Servicio', cell: (p) => [h('b', null, p.name || p.process || 'Desconocido'), h('span', { class: 'nota' }, [p.name && p.process, ...p.services].filter(Boolean).join(', '))] },
      { id: 'llega', label: 'Quién llega', cell: (p) => (p.reach === 'local' ? h('span', { class: 'valor' }, p.addresses.join(', ')) : sinPartir(sentence(p.why || p.reachLabel))) },
      m.ports.some((p) => p.user) && { id: 'cuenta', label: 'Cuenta', cell: (p) => p.user || h('span', { class: 'nota' }, '—') },
      { id: 'programa', label: 'Programa', cell: (p) => (p.origin ? h('span', { title: p.path }, p.origin.bad ? h('b', null, p.origin.label) : p.origin.label, p.origin.by && [' ', h('span', { class: 'nota junto' }, p.origin.by)]) : h('span', { class: 'nota', title: p.path }, 'Sin comprobar')) },
    ].filter(Boolean),
  });
}

const sentence = (t) => t.charAt(0).toUpperCase() + t.slice(1);

/** Un riesgo, anotado bajo su puerta. A lápiz solo los críticos y los altos. */
const finding = (f, s, a, m) => h('div', { key: f.id, class: ['riesgo', f.current && 'es-actual'], onMount: (el) => f.current && el.scrollIntoView({ block: 'center' }) },
  severity(f.severity),
  h('div', { class: 'riesgo-texto' },
    h('h3', null, severe(f.severity) ? marcado(`e-${f.id}`, 'decide', f.title) : f.title),
    h('p', null, sinPartir(f.detail)),
    f.fix && h('p', null, h('b', null, 'Qué hacer: '), sinPartir(f.fix)),
    f.fixable && !m.readOnly && h('div', { class: 'mandos' }, button({ label: 'Limitar a la red local…', small: true, disabled: running(s), onClick: () => a.limit([f.id], true) }))));

/** Los riesgos que no son de un puerto: una carpeta compartida, por ejemplo. */
const others = (s, a, m, r) => r.sueltos.length > 0 && section({ id: 'e-otros', title: 'Riesgos que no son de un puerto' }, r.sueltos.map((f) => h('div', { key: f.id, class: 'riesgo-suelto' }, h('p', { class: 'valor' }, f.subject), finding(f, s, a, m))));

const DERECHOS = { Full: 'control total', Change: 'puede escribir', Read: 'solo lectura' };

const block = (id, title, content) => h('section', { key: id, class: 'bloque', 'aria-labelledby': id }, h('div', { class: 'bloque-cabeza' }, h('h2', { id }, title)), content);

const rest = (m) => h('div', { class: 'pie-registro' },
  block('e-compartidas', 'Carpetas compartidas', m.shares.length ? h('ul', { class: 'renglon' }, m.shares.map((x) => h('li', { key: x.name }, h('p', null, h('b', null, x.name), ' ', h('span', { class: 'valor nota' }, x.path)),
    h('p', { class: 'nota' }, (x.access ?? []).map((q) => `${q.account}: ${DERECHOS[q.right] ?? q.right}`).join('. ') || (x.options ?? []).join(', '))))) : empty('Ninguna.')),
  block('e-admins', 'Quién administra el equipo', m.admins.length ? h('ul', { class: 'renglon' }, m.admins.map((x) => h('li', { key: x.name }, h('p', null, h('b', null, x.name)), h('p', { class: 'nota' }, x.source)))) : empty('No se ha podido leer.')),
  block('e-cambios', m.since ? `Nuevo desde ${m.since}` : 'Novedades', m.changes.length ? h('ul', { class: 'renglon' }, m.changes.map((c) => h('li', { key: c.kind + c.subject }, h('p', null, c.title)))) : empty('Nada ha cambiado.')),
  m.notes.length > 0 && block('e-notas', 'Lo que no se ha podido ver', h('ul', { class: 'renglon' }, m.notes.map((t, i) => h('li', { key: i }, h('p', null, t))))));
