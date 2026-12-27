// Excepciones: qué riesgos se han aceptado, por qué, quién y hasta cuándo.

import { h } from '../../../core/vdom.js';
import { plural } from '../../../core/format.js';
import { isAuto } from '../../../core/model.js';
import { href } from '../../../core/router.js';
import { exceptionsModel } from '../../../core/select.js';
import { calendario } from '../ui/charts.js';
import { grande } from '../ui/decidir.js';
import { fallan } from '../ui/frases.js';
import { marcado } from '../ui/lapiz.js';
import { button, head, lines, problem, section, severity } from '../ui/parts.js';
import { prosa } from '../ui/prosa.js';
import { table } from '../ui/table.js';
import { deExcepciones } from '../ui/titulares.js';

export function exceptions(s, a) {
  const m = exceptionsModel(s);
  const x = s.exceptions;
  const title = x.data ? prosa(deExcepciones(m, s.now)) : x.status === 'error' ? 'No se han podido leer las excepciones' : 'Leyendo las excepciones';
  return h('div', { class: 'hoja-lista' },
    h('div', { class: 'con-lado' },
      head({ margin: null, title, lead: x.data && lead(m) }),
      m.items.length > 0 && h('section', { class: 'bloque', 'aria-labelledby': 'x-cuando' }, h('div', { class: 'bloque-cabeza' }, h('h2', { id: 'x-cuando' }, m.items.length === 1 ? 'Cuándo caduca' : 'Cuándo caduca cada una')), calendario(m.items, s.now)),
      x.data && first(m, a)),
    x.status === 'error' && problem(x, a, 'exceptions', !!x.data, s.offline), !x.data && x.status !== 'error' && h('div', { class: 'hoja' }, h('div', { class: 'al-margen' }), lines(4)),
    m.items.length > 0 && register(m, s, a), candidates(s, m, a));
}

/** Lo primero que habrá que volver a decidir, en grande. */
function first(m, a) {
  const next = m.items.find((e) => e.state !== 'expired');
  const [title, figure, text] = m.expired ? [m.expired === 1 ? 'Ha caducado' : 'Han caducado', grande(m.expired, '', '', `${plural(m.expired, 'excepción caducada', 'excepciones caducadas')}. `), m.expired === 1 ? 'Su control vuelve a contar en la puntuación.' : 'Sus controles vuelven a contar en la puntuación.']
    : next ? ['Lo primero que caduca', grande(next.days_left, next.days_left === 1 ? 'día' : 'días', '', `${next.left}. `), next.title || next.rule]
      : ['Riesgos aceptados', grande(0, '', '', 'Ninguno. '), 'Cuando aceptes uno, aquí se verá cuántos días le quedan.'];
  return h('section', { class: 'bloque lado resultado', 'aria-labelledby': 'x-primero' }, h('h2', { id: 'x-primero' }, title), figure,
    h('p', { class: 'nota' }, text), m.canChange && h('div', { class: 'mandos' }, button({ label: 'Aceptar un riesgo…', kind: 'primary', onClick: () => a.except('') })));
}

const lead = (m) => [
  m.items.length ? 'Lo aceptado no cuenta hasta su fecha.' : 'Si un control no se puede cumplir, acéptalo con un motivo y una fecha: deja de contar hasta entonces y no se olvida.',
  m.cost > 0 && ` Si contara, habría ${plural(m.cost, 'punto', 'puntos')} menos.`.replace(/(\d) /, '$1\u00a0'),
  m.elsewhere && ` ${m.elsewhere}`,
  m.readOnly && ` ${m.readOnly}`];

/** Qué parte del plazo ha pasado, de 0 a 100. */
function spent(e, now) {
  const [from, to] = [e.since, e.ends];
  return from && to > from ? Math.max(0, Math.min(100, ((now - from) * 100) / (to - from))) : e.expired ? 100 : 0;
}

const register = (m, s, a) => table({
  caption: 'Riesgos aceptados', cls: 'tabla-excepciones', rows: m.items,
  columns: [
    { id: 'ident', label: 'Identificador', cell: (e) => h('span', { class: 'ident' }, e.rule) },
    { id: 'control', label: 'Riesgo aceptado', cell: (e) => [h('a', { class: 'fila-enlace', href: e.href }, e.title || e.rule), h('p', { class: 'motivo' }, e.reason), e.where && h('p', { class: 'nota' }, e.where)] },
    { id: 'gravedad', label: 'Severidad', cell: (e) => (e.severity ? severity(e.severity) : h('span', { class: 'nota' }, '—')) },
    { id: 'responsable', label: 'Responsable', cell: (e) => e.owner || h('span', { class: 'nota' }, 'sin nombre') },
    { id: 'hasta', label: 'Hasta', cell: (e) => [e.until, h('span', { class: 'medida', 'aria-hidden': 'true', title: e.created && `Desde el ${e.created}` }, h('i', { style: { '--v': `${spent(e, s.now)}%` } }))] },
    { id: 'quedan', label: 'Días', num: true, cell: (e) => (e.state === 'expired' ? marcado(`x-${e.key}`, 'decide', 'Caducada') : e.state === 'soon' ? marcado(`x-${e.key}`, 'decide', h('b', { class: 'dias' }, e.days_left)) : h('b', { class: 'dias', 'aria-label': e.left }, e.days_left)) },
    { id: 'mandos', label: 'Retirar', oculta: true, cell: (e) => m.canChange && button({ label: e.state === 'expired' ? 'Quitar…' : 'Retirar…', small: true, onClick: () => a.unexcept(e.rule, e.hosts) }) },
  ],
});

/** Lo que hay que arreglar a mano o aceptar: Adarve no lo repara. */
function candidates(s, m, a) {
  if (!s.report.data) return null;
  const all = fallan(s.report.data);
  const rows = all.filter((r) => !isAuto(r.rule)).map((r) => ({ id: r.rule.id, title: r.rule.title, severity: r.rule.severity, category: r.rule.category, href: href('controles', { estado: 'fail', arreglo: 'manual', id: r.rule.id }) }));
  return section({ id: 'x-mano', cls: 'apartado-tabla', title: rows.length ? 'Fallos que Adarve no repara' : 'No queda ningún fallo que Adarve no repare', note: rows.length > 0 && 'Se arreglan a mano o se aceptan con un motivo y una fecha.',
    action: all.length > 0 && h('a', { class: 'bloque-enlace', href: href('controles', { estado: 'fail' }) }, all.length === 1 ? 'Ver el control que falla' : `Ver los ${all.length} controles que fallan`) },
  rows.length > 0 && table({
    caption: 'Fallos que Adarve no repara', cls: 'tabla-candidatos', rows,
    columns: [
      { id: 'ident', label: 'Identificador', cell: (r) => h('span', { class: 'ident' }, r.id) },
      { id: 'control', label: 'Control', cell: (r) => h('a', { class: 'fila-enlace', href: r.href }, marcado(`x-${r.id}`, 'decide', r.title)) },
      { id: 'gravedad', label: 'Severidad', cell: (r) => severity(r.severity) },
      { id: 'categoria', label: 'Categoría', cell: (r) => r.category },
      { id: 'mandos', label: 'Aceptar', oculta: true, cell: (r) => h('div', { class: 'mandos' }, h('a', { href: r.href }, 'Cómo se arregla'), m.canChange && button({ label: 'Aceptar…', small: true, onClick: () => a.except(r.id) })) },
    ],
  }));
}
