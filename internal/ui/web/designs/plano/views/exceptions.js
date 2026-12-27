// Excepciones: los huecos que alguien ha dado por buenos, por qué y hasta cuándo.

import { h } from '../../../core/vdom.js';
import { list, plural } from '../../../core/format.js';
import { severityLabel } from '../../../core/model.js';
import { exceptionsModel } from '../../../core/select.js';
import { blankFort, fort, legend } from '../ui/fort.js';
import { button, head, mark, part, skeleton } from '../ui/parts.js';
import { plaza } from '../ui/plaza.js';
import { terms } from '../ui/terms.js';
import { wallsOf } from '../ui/walls.js';

export function exceptions(s, a) {
  const m = exceptionsModel(s);
  const ready = !!s.exceptions.data;
  const accept = m.canChange && button({ label: 'Aceptar un riesgo…', small: true, onClick: () => a.except('') });
  return [
    head({
      title: ready ? title(m) : s.exceptions.status === 'error' ? 'No se han podido leer las excepciones' : 'Leyendo las excepciones', actions: accept,
      sub: [m.expired > 0 && m.expired < m.items.length && h('b', null, `${plural(m.expired, 'excepción ha caducado', 'excepciones han caducado')}. `), 'Un riesgo aceptado no cuenta en la puntuación mientras no caduque.'],
    }),
    // El plano con sus plazos ocupa unas cuantas excepciones de alto; las demás siguen debajo.
    part(s.exceptions, a, 'exceptions', () => h('div', { class: ['overview', m.items.length > 4 && 'is-many'], style: { '--beside': Math.round(3 + m.items.length / 4) } }, drawing(m, s, a),
      h('div', { class: 'block' }, m.items.length ? [h('ul', { class: 'accepted' }, m.items.map((e) => item(e, m, s, a))),
        m.cost > 0 && h('p', { class: 'part accepted-cost' }, h('span', null, `${m.items.length === 1 ? 'Sin ella' : 'Sin ellas'} la puntuación sería `, h('b', null, plural(m.cost, 'punto', 'puntos')), ' más baja.'))] : none(), m.elsewhere && h('p', { class: 'part note' }, m.elsewhere))),
    h('div', { class: 'overview' }, h('div', { class: 'overview-plan' }, blankFort()), h('div', { class: 'block' }, h('div', { class: 'part' }, skeleton(5))))),
  ];
}

function title(m) {
  if (!m.items.length) return 'No hay ningún riesgo aceptado';
  const valid = m.items.length - m.expired;
  const next = m.items.find((e) => e.state !== 'expired');
  if (!valid) return `${plural(m.expired, 'excepción caducada', 'excepciones caducadas')}: ya no vale ninguna`;
  return `${plural(valid, 'riesgo aceptado', 'riesgos aceptados')}: ${valid === 1 ? 'caduca' : 'el primero caduca'} el ${next.until}`;
}

/** Dónde están en la muralla; lo demás se queda atrás. */
function drawing(m, s, a) {
  const at = s.ui.at ?? '';
  const ids = m.items.map((e) => e.rule);
  const onPoint = (id) => a.ui({ at: id });
  const walls = s.report.data ? wallsOf(s.report.data) : null;
  const spans = ids.length > 0 && terms(m.items, { now: s.now, at, onPoint });
  if (!walls) return h('div', { class: 'overview-plan' }, blankFort(), spans);
  return h('section', { class: 'overview-plan', 'aria-label': 'Las excepciones en el plano' },
    fort(walls, { at, here: ids, spot: 24, onPoint, names: true, cls: ids.length ? 'is-spotted' : '', say: ids.length ? (w) => { const n = w.stones.filter((x) => ids.includes(x.id)).length; return n ? plural(n, 'excepción', 'excepciones') : ''; } : undefined,
      center: plaza({ score: s.report.data.score, note: 'Hoy' }) }),
    spans || legend(walls, { at }));
}

function item(e, m, s, a) {
  const at = s.ui.at ?? '';
  const facts = [e.severity && severityLabel(e.severity), e.title && e.rule, e.hosts?.length && `solo en ${list(e.hosts)}`].filter(Boolean).join(' · ');
  return h('li', { key: e.key, class: ['accepted-item', `is-${e.state}`], onPointerEnter: () => a.ui({ at: e.rule }), onPointerLeave: () => at && a.ui({ at: '' }) },
    h('div', { class: 'with-mark' }, mark(e.state === 'expired' ? 'fail' : 'exception', e.severity || 'medium'),
      h('a', { class: 'row-link', href: e.href }, h('span', { class: 'row-title', title: e.title || e.rule }, e.title || e.rule), facts && h('span', { class: 'row-sub' }, facts))),
    h('div', null, h('p', null, e.reason), h('p', { class: 'note' }, e.owner ? ['Lo acepta ', h('span', { class: 'whole' }, e.owner)] : 'Sin responsable')),
    h('p', null, h('b', { class: 'accepted-left' }, e.left),
      h('span', { class: 'note' }, e.created ? ` · del ${e.created} al ${e.until}` : ` · hasta el ${e.until}`)),
    m.canChange && button({ label: 'Retirar…', small: true, 'aria-label': `Retirar la excepción de ${e.title || e.rule}…`, onClick: () => a.unexcept(e.rule, e.hosts) }));
}

const none = () => h('div', { class: 'part' }, h('p', null, 'Si un control no se puede cumplir, acéptalo con un motivo y una fecha: así deja de contar y no se olvida.'),
  h('p', { class: 'note' }, 'Cuando caduca, el control vuelve a contar.'));
