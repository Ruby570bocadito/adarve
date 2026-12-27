// Listas que una cifra del parte cuenta y que los filtros de la tabla no saben
// pedir. Van en la dirección (?grupo=, varios separados por comas: los que están
// en todos) y se quitan como cualquier filtro.

import { countBy, filterResults, isAuto, severe } from '../../../core/model.js';
import { elegidos, nuevos, reparables, resueltos } from './eleccion.js';

/** Solo lo que se puede reparar en este equipo: es lo que cuentan las olas del parte. */
const ola = (n) => (s, r) => reparables(s).some((x) => x.id === r.rule.id && !x.remoto && x.ola === n);

const GRUPOS = {
  reparables: { label: 'que Adarve puede reparar', vale: (s, r) => reparables(s).some((x) => x.id === r.rule.id) },
  bloqueados: { label: 'que no se pueden reparar en este equipo', vale: (s, r) => r.status === 'fail' && isAuto(r.rule) && !reparables(s).some((x) => x.id === r.rule.id) && !resueltos(s).includes(r.rule.id) },
  resueltos: { label: 'que parecen ya resueltos', vale: (s, r) => resueltos(s).includes(r.rule.id) },
  nuevos: { label: 'que fallan ahora y en la ronda no', vale: (s, r) => nuevos(s).includes(r.rule.id) },
  mano: { label: 'que hay que arreglar a mano', vale: (s, r) => r.status === 'fail' && !isAuto(r.rule) && !resueltos(s).includes(r.rule.id) },
  evaluados: { label: 'evaluados', vale: (s, r) => r.status === 'pass' || r.status === 'fail' },
  graves: { label: 'críticos y altos', vale: (s, r) => severe(r.rule.severity) },
  'ola-1': { label: 'de la ola 1', vale: ola(1) },
  'ola-2': { label: 'de la ola 2', vale: ola(2) },
  'ola-3': { label: 'de la ola 3', vale: ola(3) },
  remoto: { label: 'que tocan el acceso remoto', vale: (s, r) => reparables(s).some((x) => x.id === r.rule.id && x.remoto) },
  elegidos: { label: 'elegidos para reparar', vale: (s, r) => elegidos(s).includes(r.rule.id) },
  quedan: { label: 'que seguirían fallando', vale: (s, r) => r.status === 'fail' && ![...elegidos(s), ...resueltos(s)].includes(r.rule.id) },
};

/** El modelo de Controles con el grupo aplicado: filas y cuenta de cada estado. */
export function conGrupo(m, s) {
  const id = s.route.params.grupo ?? '';
  const pedidos = id.split(',').map((x) => GRUPOS[x]).filter(Boolean);
  if (!m || !pedidos.length) return { ...m, grupo: null };
  const dentro = new Set(s.report.data.results.filter((r) => pedidos.every((g) => g.vale(s, r))).map((r) => r.rule.id));
  const n = countBy(filterResults(s.report.data.results, { ...m.filters, estado: 'todos' }).filter((r) => dentro.has(r.rule.id)), (r) => r.status);
  const pendientes = ['fail', 'error', 'manual', 'skipped'];
  const cuenta = (t) => (t === 'todos' ? Object.values(n) : t === 'pendientes' ? pendientes.map((k) => n[k] ?? 0) : [n[t] ?? 0]).reduce((x, y) => x + y, 0);
  return { ...m, grupo: { id, label: pedidos.map((g) => g.label).join(', ') }, filtered: true, rows: m.rows.filter((r) => dentro.has(r.id)), tabs: m.tabs.map((t) => ({ ...t, count: cuenta(t.id) })) };
}
