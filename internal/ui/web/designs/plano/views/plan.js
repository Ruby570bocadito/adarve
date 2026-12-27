// Plan: elegir qué reparar viendo en el plano cómo quedaría.

import { h } from '../../../core/vdom.js';
import { plural } from '../../../core/format.js';
import { severityLabel } from '../../../core/model.js';
import { noRound, planModel } from '../../../core/select.js';
import { detail } from '../ui/detail.js';
import { brokenFort, firstFort, fort, legend } from '../ui/fort.js';
import { button, copyable, head, mark, section, skeleton } from '../ui/parts.js';
import { plaza } from '../ui/plaza.js';
import { arrows } from '../ui/table.js';
import { severitiesText, wallsOf } from '../ui/walls.js';
import { waves } from '../ui/waves.js';

export function plan(s, a) {
  const m = planModel(s);
  if (!m) {
    const failed = s.plan.data ? s.report : s.plan;
    if (noRound(s)) return [head({ title: 'Todavía no hay nada que planear' }), firstFort(s, a, 'El plan sale de lo que encuentra la primera ronda.')];
    if (failed.status === 'error') return [head({ title: 'No se ha podido calcular el plan' }), brokenFort(s, a, s.plan.data ? 'report' : 'plan')];
    return [head({ title: 'Calculando qué se puede reparar' }), skeleton(10)];
  }
  if (!m.rows.length) {
    return [head({ title: 'No hay nada que reparar', sub: 'La última ronda no ha encontrado ningún fallo.' }),
      h('div', { class: 'first-run' }, fort(wallsOf(s.report.data), { center: plaza({ score: m.now, note: 'Hoy' }) }))];
  }
  const next = new Set(m.chosen.map((r) => r.rule_id));
  return [
    head({ title: title(m), sub: 'Todo cambio guarda antes el valor que había, se comprueba después y se puede deshacer.' }),
    h('div', { class: ['split', m.selected && 'has-detail'] },
      h('div', { class: 'split-main plan-main' }, m.can.length > 0 && choice(m, a), lists(m, s, a)),
      m.selected ? detail(m.selected, a, () => a.params({ id: '' }), { report: s.report.data, next }) : drawing(m, s, a, next)),
  ];
}

function title(m) {
  if (!m.can.length) return 'Lo que falla hay que arreglarlo a mano';
  if (!m.chosen.length) return `Elige qué reparar: ahora son ${m.now.value} puntos`;
  const what = `Con ${plural(m.chosen.length, 'cambio', 'cambios')}, la puntuación`;
  return m.gain ? `${what} pasaría de ${m.now.value} a ${m.after.value}` : `${what} seguiría en ${m.now.value}`;
}

/** Hasta dónde llegar y el botón, juntos y siempre a la vista. */
function choice(m, a) {
  const n = m.chosen.length;
  const step = m.waves.find((w) => w.wave === m.wave);
  // La ola elegida cuenta también los cambios de acceso remoto si se han incluido.
  const before = m.waves.find((w) => w.wave === m.wave - 1)?.value ?? m.now.value;
  const steps = m.waves.map((w) => (w.current ? { ...w, value: m.after.value, grade: m.after.grade, gain: m.after.value - before } : w));
  const extra = [m.reboot && `${plural(m.reboot, 'necesita', 'necesitan')} reiniciar`, m.risky && `${plural(m.risky, 'toca', 'tocan')} el acceso remoto`].filter(Boolean);
  const text = !n ? 'Marca una ola o los cambios que quieras.' : [h('b', null, `${plural(n, 'cambio', 'cambios')}. `), m.custom ? 'Elegidos a mano' : step?.note ?? '', extra.length ? `; ${extra.join(' y ')}.` : '.'];
  return h('div', { class: 'choice' },
    waves({ now: m.now, failing: m.rows.length, steps, wave: m.custom ? undefined : m.wave, onPick: a.choose.wave, foot: [h('p', null, text),
      !m.readOnly && button({ label: n ? `Revisar ${plural(n, 'cambio', 'cambios')}…` : 'Elige algún cambio', kind: 'next', disabled: !m.enabled, onClick: () => a.repair(m.chosen.map((r) => r.rule_id), m.risky > 0) })] }),
    m.readOnly && h('div', { class: 'by-terminal' }, h('p', null, m.readOnly, n > 0 && ' Desde una terminal con permisos se hace así:'), n > 0 && copyable(m.command, a)));
}

function lists(m, s, a) {
  const at = s.ui.at ?? '';
  const point = (ev) => { const id = ev.target.closest('[data-rule]')?.dataset.rule ?? ''; if (ev.pointerType !== 'touch' && id !== at) a.ui({ at: id }); };
  const rows = (list) => h('ul', { class: 'plan-list', onKeyDown: arrows, onPointerOver: point, onPointerLeave: () => at && a.ui({ at: '' }) }, list.map((r) => item(r, a, m)));
  const remote = m.can.filter((r) => r.remote);
  const picked = (list) => { const n = list.filter((r) => r.chosen).length; return n === list.length ? 'Todos elegidos' : n ? `${n} de ${list.length} elegidos` : 'Sin elegir'; };
  return [
    m.groups.map((g) => ({ ...g, rows: g.rows.filter((r) => !r.remote) })).filter((g) => g.rows.length)
      .map((g) => section({ key: g.wave, title: g.title, id: `p-${g.wave}`, note: g.note, action: h('span', { class: 'note' }, picked(g.rows)) }, rows(g.rows))),
    remote.length > 0 && section({ title: 'Pueden cortar el acceso remoto', id: 'p-remote', action: h('span', { class: 'note' }, picked(remote)) },
      h('label', { class: 'callout callout-warn check-field' }, h('input', { type: 'checkbox', checked: m.remote, onChange: (ev) => a.choose.remote(ev.target.checked) }),
        h('span', null, h('b', null, 'Incluirlos con su ola. '), 'Se deshacen solos si no confirmas que sigues entrando.')), rows(remote)),
    m.manual.length > 0 && section({ title: 'Hay que hacerlos a mano', id: 'p-manual', note: 'Cada ficha explica cómo.' }, rows(m.manual)),
    m.blocked.length > 0 && section({ title: 'Adarve no los puede tocar', id: 'p-blocked' }, rows(m.blocked)),
  ];
}

/** Lo que se tocaría, con el primer paso a la vista: es lo que hay que leer antes de aceptar. */
function item(r, a, m) {
  const steps = r.steps ?? [];
  const why = r.status === 'manual' ? 'A mano' : `${r.label}${r.reason ? `: ${r.reason}` : ''}`;
  const sub = r.can ? [h('span', { class: 'value' }, steps[0] ?? r.rule_id), steps.length > 1 && h('span', { class: 'plan-more' }, `y ${steps.length - 1} más`)] : r.status === 'manual' ? r.rule_id : why;
  const flags = [r.can && r.remote && `Ola ${r.wave}`, r.can && r.reboot && 'Reinicio'].filter(Boolean);
  return h('li', { key: r.rule_id, 'data-rule': r.rule_id, class: ['plan-item', r.chosen && 'is-chosen', r.rule_id === m.selectedId && 'is-selected'] },
    r.can ? h('label', { class: 'plan-check' }, h('input', { type: 'checkbox', checked: r.chosen, 'aria-label': `Incluir: ${r.title}`, onChange: (ev) => a.choose.toggle(r.rule_id, ev.target.checked) })) : h('span', null),
    mark('fail', r.severity, r.chosen),
    h('a', { href: r.href, class: 'row-link', 'data-row': r.rule_id, 'aria-current': r.rule_id === m.selectedId ? 'true' : undefined },
      h('span', { class: 'row-title', title: r.title }, r.title), h('span', { class: 'row-sub', title: r.can ? steps.join('\n') : why }, sub)),
    h('span', { class: 'plan-flag' }, flags.map((f, i) => [i > 0 && h('span', { class: 'wide-only' }, ' · '), h('span', { class: 'own-line' }, f)])),
    h('span', { class: 'plan-severity' }, severityLabel(r.severity)));
}

function drawing(m, s, a, next) {
  const walls = wallsOf(s.report.data);
  const at = s.ui.at ?? '';
  const left = m.rows.filter((r) => !r.chosen);
  const by = m.custom ? 'con lo elegido' : `con la ola ${m.wave}`;
  return h('aside', { class: 'block plan-drawing', 'aria-labelledby': 'p-drawing' },
    h('div', { class: 'part' }, h('h2', { id: 'p-drawing', class: 'sr-only' }, 'Cómo quedaría en el plano'),
      fort(walls, { next, at, onPoint: (id) => a.ui({ at: id }), center: plaza({ score: m.now, after: m.chosen.length && { ...m.after }, gain: m.gain, with: by, note: 'Hoy' }) }),
      legend(walls, { at, next })),
    h('p', { class: 'part plan-left' }, left.length
      ? h('span', null, h('b', null, `Quedarían ${plural(left.length, 'fallo', 'fallos')}: `), `${severitiesText(left.map((r) => r.severity))}.`) : h('b', null, 'No quedaría ningún fallo.')));
}
