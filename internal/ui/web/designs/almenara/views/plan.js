// Plan: elegir qué reparar viendo cómo quedaría la puntuación.

import { h } from '../../../core/vdom.js';
import { plural } from '../../../core/format.js';
import { RISKS } from '../../../core/model.js';
import { noRound, planModel } from '../../../core/select.js';
import { coast, coastModel, farCoast, towerText } from '../ui/coast.js';
import { detail } from '../ui/detail.js';
import { icon } from '../ui/icons.js';
import { button, copyable, firstRound, part, sea, section, severity, sky } from '../ui/parts.js';
import { waves } from '../ui/waves.js';

const PROMISE = 'Todo cambio guarda antes el valor que había, se comprueba después y se puede deshacer.';

export function plan(s, a) {
  const m = planModel(s);
  const source = s.plan.data ? s.report : s.plan;
  if (!m) {
    if (noRound(s)) return [firstRound(s, a, { strip: farCoast(s) }), sea()];
    return [
      sky({ strip: farCoast(s), title: source.status === 'error' ? 'No se ha podido preparar el plan.' : 'Preparando el plan…', sub: PROMISE }),
      sea(part(source, a, s.plan.data ? 'report' : 'plan', () => null, 10)),
    ];
  }
  if (!m.rows.length) return [sky({ strip: farCoast(s), title: 'No falla ningún control: no hay nada que reparar.', sub: PROMISE }), sea()];
  const towers = coastModel(s, { out: new Set(m.chosen.map((r) => r.rule_id)) });
  const at = towers.find((t) => t.name === s.ui.torre);
  const chosen = plural(m.chosen.length, 'cambio', 'cambios');
  return [
    sky({
      figure: h('p', { class: 'figure figure-turn' }, m.gain !== 0 && [h('span', { class: 'figure-from' }, m.now.value), icon('next')],
        h('b', null, m.after.value), h('span', { class: 'figure-grade' }, m.after.grade)),
      title: headline(m), brief: m.reboot ? `${chosen}: de ${m.now.value} a ${m.after.value}, y hay que reiniciar.` : undefined,
      sub: h('span', { class: 'sub-reading', 'aria-hidden': at ? 'true' : undefined }, at ? [h('b', null, at.name), ` ${towerText(at)}`] : PROMISE),
      end: !m.readOnly && button({
        label: m.chosen.length ? `Revisar ${chosen}…` : 'Elige algún cambio', kind: 'primary', disabled: !m.enabled,
        onClick: () => a.repair(m.chosen.map((r) => r.rule_id), m.risky > 0),
      }),
      strip: h('div', { class: 'strip strip-mid' }, coast({
        towers, size: 'mid', pointed: s.ui.torre, onPoint: (torre) => a.ui({ torre }), waves: m.custom ? 0 : m.wave, label: 'Categorías de controles',
      })),
    }),
    sea(
      m.can.length > 0 && waves({ name: 'ola', legend: 'Hasta dónde llegar', now: m.now, failing: m.now.failed, steps: m.waves, value: m.custom ? -1 : m.wave, onChoose: a.choose.wave }),
      m.readOnly && h('div', { key: 'only', class: 'only' }, h('p', null, m.readOnly, ' También puedes hacerlo desde la terminal:'), copyable(m.command, a)),
      h('div', { class: ['split', m.selected && 'has-detail'] }, h('div', { class: 'split-main' }, groups(m, a)), m.selected && detail(m.selected, a, () => a.params({ id: '' })))),
  ];
}

function headline(m) {
  if (!m.chosen.length) return m.can.length ? 'Elige una ola o cambios sueltos para ver cómo quedaría.' : 'Adarve no puede reparar solo nada de lo que falla.';
  const turn = m.gain === 0 ? `la puntuación sigue en ${m.now.value}` : `la puntuación pasa de ${m.now.value} a ${m.after.value}`;
  return `Con ${plural(m.chosen.length, 'cambio', 'cambios')}, ${turn}${m.reboot ? ' y hay que reiniciar' : ''}.`;
}

function groups(m, a) {
  const list = (rows) => h('ul', { class: 'plan-list rows' }, rows.map((r) => item(r, a, m)));
  const remote = m.can.filter((r) => r.remote);
  return [
    m.groups.map((g) => ({ ...g, rows: g.rows.filter((r) => !r.remote) })).filter((g) => g.rows.length)
      .map((g) => section({ key: g.wave, title: g.title, id: `p-${g.wave}`, note: g.note }, list(g.rows))),
    remote.length > 0 && section({ title: 'Pueden cortar el acceso remoto', id: 'p-remote', note: 'Se deshacen solos si no confirmas que sigues entrando.' },
      h('label', { class: 'check-field' }, h('input', { type: 'checkbox', checked: m.remote, onChange: (ev) => a.choose.remote(ev.target.checked) }),
        h('span', null, remote.length === 1 ? 'Incluir este cambio en las olas' : 'Incluir estos cambios en las olas')),
      list(remote)),
    m.manual.length > 0 && section({ title: 'Hay que hacerlos a mano', id: 'p-manual', note: 'Cada ficha explica cómo.' }, list(m.manual)),
    m.blocked.length > 0 && section({ title: 'Adarve no los puede tocar', id: 'p-blocked' }, list(m.blocked)),
  ];
}

const item = (r, a, m) => h('li', { key: r.rule_id, class: ['plan-item', r.chosen && 'is-chosen', r.rule_id === m.selectedId && 'is-selected'] },
  h(r.can ? 'label' : 'span', { class: 'plan-check' }, r.can && h('input', {
    type: 'checkbox', checked: r.chosen, 'aria-label': `Incluir: ${r.title}`, onChange: (ev) => a.choose.toggle(r.rule_id, ev.target.checked),
  })),
  h('a', { href: r.href, class: 'row-link', 'data-row': r.rule_id, 'aria-current': r.rule_id === m.selectedId ? 'true' : undefined },
    h('span', { class: 'row-title' }, r.title), h('span', { class: 'id' }, r.rule_id)),
  h('span', { class: 'value plan-step', title: r.steps?.join('\n') }, r.steps?.[0] ?? '', r.steps?.length > 1 && h('i', null, ` y ${r.steps.length - 1} más`)),
  severity(r.severity, !r.chosen),
  h('span', { class: 'note plan-note' }, r.can ? [RISKS[r.risk], r.reboot && ' · reinicio'] : r.status === 'manual' ? 'A mano' : `${r.label}${r.reason ? `: ${r.reason}` : ''}`));
