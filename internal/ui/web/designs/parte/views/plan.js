// Plan: cómo quedaría el equipo con lo que se elija reparar.

import { h } from '../../../core/vdom.js';
import { plural, signed } from '../../../core/format.js';
import { RISKS, simulate } from '../../../core/model.js';
import { isLatest, model, planModel } from '../../../core/select.js';
import { capital, leyenda, porDecidir } from '../ui/decidir.js';
import { detail } from '../ui/detail.js';
import { eleccion, elegir, nuevos } from '../ui/eleccion.js';
import { decisiones, prevision } from '../ui/frases.js';
import { marcado } from '../ui/lapiz.js';
import { button, command, copyButton, cuando, empty, head, lines, problem, severity, sinRonda } from '../ui/parts.js';
import { parrafo, prosa } from '../ui/prosa.js';
import { table } from '../ui/table.js';
import { dePlan, entradaDePlan } from '../ui/titulares.js';

export function plan(s, a) {
  if (!s.report.data) return sinRonda(s, a, 'Plan', 'Con la primera se sabrá qué se puede reparar y cómo quedaría el equipo.');
  if (!isLatest(s)) return old(s, a);
  if (!s.plan.data) return sheet(s, h('h1', { tabindex: '-1' }, s.plan.status === 'error' ? 'No se ha podido leer el plan' : 'Leyendo qué se puede reparar'), s.plan.status === 'error' ? problem(s.plan, a, 'plan', false, s.offline) : lines(9));
  // La cuenta se hace sobre la ronda: lo que ha empezado a fallar después se dice arriba, pero no se puede sumar.
  const despues = nuevos(s);
  const m = planModel({ ...s, choice: eleccion(s), plan: { ...s.plan, data: s.plan.data.filter((p) => !despues.includes(p.rule_id)) } });
  const entrada = entradaDePlan(s);
  if (!m.rows.length) return sheet(s, h('h1', { tabindex: '-1' }, prosa(dePlan(s))), entrada.length > 0 && h('p', { class: 'entradilla' }, parrafo(entrada)));
  return h('div', { class: ['hoja-lista', 'hoja-plan', m.selected && 'con-ficha'] },
    h('div', { class: 'con-lado' },
      head({ margin: cuando(s), title: prosa(dePlan(s)), lead: parrafo(entrada) }),
      waves(s, a, m), result(s, a, m)),
    h('div', { class: 'reparto' }, h('div', { class: 'lista' }, list(s, a, m)), m.selected && detail(m.selected, s, a, () => a.params({ id: '' }))));
}

const sheet = (s, ...content) => h('div', { class: 'hoja' }, h('div', { class: 'al-margen' }, cuando(s)), h('div', { class: 'lectura' }, content));

const old = (s, a) => sheet(s, h('h1', { tabindex: '-1' }, 'El plan se hace sobre la última ronda'), empty('Ahora estás viendo una anterior, y el equipo puede haber cambiado desde entonces.', button({ label: 'Volver a la última', kind: 'primary', onClick: () => a.look('') })));

function waves(s, a, m) {
  const items = decisiones(s).filter((d) => d.ids);
  return items.length > 0 && h('section', { class: 'bloque decidir', 'aria-labelledby': 'p-decidir' },
    h('div', { class: 'bloque-cabeza' }, h('h2', { id: 'p-decidir' }, 'Hasta dónde llegar'), leyenda('p'), h('p', { class: 'nota' }, 'hasta aquí')),
    porDecidir(s, a, items, 'p'),
    m.risky > 0 && h('p', { class: 'aviso-remoto' }, h('b', null, 'Acceso remoto. '), `${m.risky === 1 ? 'Uno de los elegidos puede' : `${m.risky} de los elegidos pueden`} dejarte fuera del equipo. Al aplicarlos tendrás que confirmar que sigues entrando; si no, se deshacen solos.`));
}

/** En qué queda la cuenta y el botón que la aplica. */
function result(s, a, m) {
  const n = m.chosen.length;
  const p = prevision(s);
  const first = decisiones(s).find((d) => d.ids);
  const apply = m.readOnly ? [h('p', { class: 'nota' }, m.readOnly), n > 0 && [h('p', null, 'Desde la terminal se hace con esta orden:'), command(s, a, m.command, 'plan')]]
    : [h('div', { class: 'mandos' },
      n ? button({ label: `Revisar ${plural(n, 'cambio', 'cambios')}…`, kind: 'primary', disabled: !m.enabled, onClick: () => a.repair(m.chosen.map((r) => r.rule_id), m.risky > 0) })
        : first && button({ label: first.id.startsWith('ola') ? `Elegir la ${first.id.replace('-', ' ')}` : 'Elegirlos', kind: 'primary', onClick: () => elegir(s, a).varios(first.ids, true) }),
      n > 0 && copyButton(s, a, { id: 'plan', label: 'Copiar la orden', small: false, text: m.command, done: 'Orden copiada para la terminal.' })),
    h('p', { class: 'nota' }, n ? [m.reboot > 0 && `${m.reboot === 1 ? 'Uno pide' : `${m.reboot} piden`} reiniciar. `, 'Antes de cambiar nada verás cada paso. Todo se guarda y se puede deshacer.'] : 'Elegir no cambia nada en el equipo.')];
  return h('section', { class: 'bloque lado resultado', 'aria-labelledby': 'p-resultado' },
    h('h2', { id: 'p-resultado' }, n ? 'Quedaría en' : p.hechos ? 'En la última ronda' : 'Ahora'), capital(n ? p.nota : m.now), apply);
}

/** Bajo la columna «Riesgo» sobra la palabra; en el móvil, sin columnas, hace falta. */
function riesgo(id) {
  const t = RISKS[id] ?? 'Sin valorar';
  return /^Riesgo /.test(t) ? [h('span', { class: 'solo-movil' }, 'Riesgo '), h('span', { class: 'inicial' }, t.slice(7))] : t;
}

function list(s, a, m) {
  const report = s.report.data;
  const e = elegir(s, a);
  const alone = (r) => simulate(report, [r.rule_id], model(s)).value - report.score.value;
  const rows = (list) => list.map((r) => ({ ...r, id: r.rule_id }));
  const groups = [
    ...m.groups.map((g) => ({ id: `ola-${g.wave}`, title: g.title, note: g.note, rows: rows(g.rows.filter((r) => !r.remote)) })),
    { id: 'remoto', title: 'Acceso remoto', note: 'Pueden cortar la conexión: van aparte y se deshacen solos si no confirmas que sigues entrando.', rows: rows(m.can.filter((r) => r.remote)) },
    { id: 'mano', title: 'A mano', note: 'Adarve no los repara; cada ficha explica cómo se hace.', rows: rows(m.manual) },
    { id: 'aqui-no', title: 'No se pueden reparar en este equipo', rows: rows(m.blocked) },
  ].filter((g) => g.rows.length);
  return table({
    caption: 'Fallos y cómo se reparan', cls: 'tabla-plan', groups, selected: m.selectedId,
    columns: [
      { id: 'ident', label: 'Identificador', cell: (r) => h('span', { class: 'ident' }, r.id) },
      { id: 'elige', label: 'Elegir', oculta: true, cell: (r) => r.can && h('label', { class: 'casilla' }, h('input', { type: 'checkbox', checked: r.chosen, 'aria-label': `Elegir: ${r.title}`, onChange: (ev) => e.uno(r.id, ev.target.checked) })) },
      { id: 'control', label: 'Cambio', cell: (r) => h('a', { class: 'fila-enlace', href: r.href, 'data-row': r.id, 'aria-current': r.id === m.selectedId ? 'true' : undefined }, r.chosen ? marcado(`p-${r.id}`, 'hecho', r.title) : r.title) },
      { id: 'gravedad', label: 'Severidad', cell: (r) => severity(r.severity) },
      !m.selected && { id: 'riesgo', label: 'Riesgo', cell: (r) => h('span', { class: ['nota', !r.can && r.status === 'manual' && 'nada'] }, r.can ? [riesgo(r.risk), r.reboot && ', pide reiniciar'] : r.status === 'manual' ? '—' : `${r.label}${r.status === 'nothing' ? ', y aun así falla' : r.reason ? `: ${r.reason}` : ''}`) },
      { id: 'puntos', label: 'Puntos', num: true, cell: (r) => { const g = alone(r); return g > 0 ? signed(g) : h('span', { class: 'nota', title: 'Sube menos de un punto' }, '<1'); } },
    ].filter(Boolean),
  });
}
