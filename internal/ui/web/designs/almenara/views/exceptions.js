// Excepciones: riesgos aceptados, por qué y hasta cuándo.

import { h } from '../../../core/vdom.js';
import { day, plural } from '../../../core/format.js';
import { isAuto, sortResults } from '../../../core/model.js';
import { href } from '../../../core/router.js';
import { exceptionsModel } from '../../../core/select.js';
import { farCoast } from '../ui/coast.js';
import { button, copyable, empty, part, sea, section, severity, sky } from '../ui/parts.js';
import { table } from '../ui/table.js';

const DAY = 86_400_000;
const SHOWN = 8;

export function exceptions(s, a) {
  const m = exceptionsModel(s);
  const strip = farCoast(s);
  if (!s.exceptions.data) {
    return [
      sky({ strip, title: s.exceptions.status === 'error' ? 'No se han podido leer las excepciones.' : 'Leyendo las excepciones…' }),
      sea(part(s.exceptions, a, 'exceptions', () => null, 4)),
    ];
  }
  const next = m.items.find((e) => !e.expired);
  const cost = m.cost > 0 && ` Sin ${m.items.length === 1 ? 'esta excepción' : 'estas excepciones'}, la puntuación sería ${plural(m.cost, 'punto', 'puntos')} más baja.`;
  return [
    sky({
      strip, title: headline(m, next), brief: m.expired ? headline(m) : undefined,
      sub: ['El control deja de contar en la puntuación hasta su fecha; después vuelve a contar.', cost],
      figure: next && [
        h('p', { class: 'figure' }, h('b', null, next.days_left), h('span', { class: 'figure-of' }, next.days_left === 1 ? 'día' : 'días')),
        h('p', { class: 'delta' }, m.items.length === 1 ? 'para que caduque' : 'para la primera'),
      ],
      end: m.canChange && button({ label: 'Aceptar un riesgo…', kind: 'primary', onClick: () => a.except('') }),
    }),
    sea(
      m.readOnly && h('p', { class: 'note' }, m.readOnly),
      m.items.length ? section({ title: 'Aceptados', id: 'x-items' }, rows(s, m, a))
        : empty('Si un control no se puede cumplir, acéptalo con un motivo y una fecha: así deja de contar y no se olvida.'),
      m.elsewhere && h('p', { class: 'note' }, m.elsewhere),
      pending(s, m, a)),
  ];
}

function headline(m, next) {
  if (!m.items.length) return 'No hay ningún riesgo aceptado.';
  const late = m.expired ? ` y ${m.expired === 1 ? '1 ha caducado' : `${m.expired} han caducado`}` : '';
  return `${plural(m.items.length, 'riesgo aceptado', 'riesgos aceptados')}${late}${next ? `, ${m.items.length === 1 ? 'hasta' : 'el primero hasta'} el ${next.until}` : ''}.`;
}

/** La tabla lleva dentro el calendario: cada barra va del día en que se aceptó al día en que caduca. */
function rows(s, m, a) {
  const from = (e) => e.since || s.now;
  const start = Math.min(s.now - 7 * DAY, ...m.items.map(from));
  const end = Math.max(s.now + 30 * DAY, ...m.items.map((e) => e.ends)) + 6 * DAY;
  const x = (t) => `${(((t - start) * 100) / (end - start)).toFixed(2)}%`;
  const months = [];
  for (let d = new Date(start), i = 1; ; i++) {
    const t = new Date(d.getFullYear(), d.getMonth() + i, 1).getTime();
    if (t > end) break;
    months.push(t);
  }
  const each = Math.ceil(months.length / 6); // no más de seis meses escritos
  const axis = h('span', { class: 'time' }, h('span', { class: 'sr-only' }, 'Plazo'),
    months.filter((_, i) => i % each === 0).map((t) => h('i', { key: t, 'aria-hidden': 'true', style: { '--x': x(t) } }, day(t))));
  const bar = (cls, a0, b0) => h('span', { class: cls, style: { '--a': x(a0), '--b': x(b0) } });
  return table({
    caption: 'Excepciones', cls: 'table-exceptions', rows: m.items,
    columns: [
      { id: 'main', label: 'Control', cell: (e) => h('a', { class: 'row-link', href: e.href, 'data-row': e.key }, h('span', { class: 'row-title' }, e.title || e.rule), h('span', { class: 'id' }, e.rule), e.where && h('span', { class: 'note' }, e.where)) },
      { id: 'severity', label: 'Gravedad', cell: (e) => (e.severity ? severity(e.severity, e.expired) : '—') },
      { id: 'reason', label: 'Por qué', cell: (e) => [e.reason, h('span', { class: 'note' }, [e.owner, e.created && `desde el ${e.created}`].filter(Boolean).join(', '))] },
      { id: 'time', label: axis, cell: (e) => h('span', { class: ['time', `is-${e.state}`], title: `Del ${e.created || 'día en que se aceptó'} al ${e.until}` },
        bar('time-past', from(e), Math.min(s.now, e.ends)), !e.expired && bar('time-left', s.now, e.ends),
        h('span', { class: 'time-now', style: { '--x': x(s.now) } })) },
      { id: 'until', label: 'Hasta', cell: (e) => [h('span', { class: 'row-title' }, e.until), h('span', { class: 'note' }, e.left)] },
      { id: 'actions', label: 'Acción', cell: (e) => (m.canChange
        ? button({ label: 'Retirar…', small: true, 'aria-label': `Retirar la excepción de ${e.title || e.rule}`, onClick: () => a.unexcept(e.rule, e.hosts) })
        : copyable(e.command, a)) },
    ],
  });
}

/** Lo que falla y nadie ha aceptado, con lo que hay que hacer a mano primero: Adarve no lo puede quitar de en medio. */
function pending(s, m, a) {
  const fails = sortResults((s.report.data?.results ?? []).filter((r) => r.status === 'fail'));
  if (!fails.length) return null;
  const list = [...fails.filter((r) => !isAuto(r.rule)), ...fails.filter((r) => isAuto(r.rule))].slice(0, SHOWN);
  return section({
    title: 'Fallan y nadie los ha aceptado', id: 'x-pending', note: plural(fails.length, 'control', 'controles'),
    action: fails.length > SHOWN && h('a', { href: href('controles', { estado: 'fail' }) }, `Ver los ${fails.length}`),
  }, table({
    caption: 'Controles que fallan sin excepción', cls: 'table-pending', rows: list.map((r) => ({ key: r.rule.id, ...r.rule, auto: isAuto(r.rule) })),
    columns: [
      { id: 'main', label: 'Control', cell: (r) => h('a', { class: 'row-link', href: href('controles', { estado: 'fail', id: r.id }) }, h('span', { class: 'row-title' }, r.title), h('span', { class: 'id' }, r.id)) },
      { id: 'severity', label: 'Gravedad', cell: (r) => severity(r.severity) },
      { id: 'why', label: 'Por qué importa', cell: (r) => h('span', { class: 'clip', title: r.rationale }, r.rationale || r.description) },
      { id: 'fix', label: 'Arreglo', cell: (r) => (r.auto ? 'Adarve puede repararlo' : 'Hay que hacerlo a mano') },
      m.canChange && { id: 'actions', label: 'Acción',
        cell: (r) => button({ label: 'Aceptar…', small: true, 'aria-label': `Aceptar el riesgo de ${r.title}`, onClick: () => a.except(r.id) }) },
    ].filter(Boolean),
  }));
}
