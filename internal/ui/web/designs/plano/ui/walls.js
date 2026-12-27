// De un informe a los lienzos del plano: una categoría, un lienzo; un control, una piedra.

import { categories } from '../../../core/select.js';
import { isAuto, isRemote, severityLabel, severityRank } from '../../../core/model.js';
import { list, plural } from '../../../core/format.js';
import { href } from '../../../core/router.js';

const made = new WeakMap();

/**
 * Las categorías con algo que dibujar. Los controles que no aplican a este equipo no son
 * piedras. Cada uno guarda su sitio entre rondas: van por identificador, no por estado.
 */
export function wallsOf(report) {
  if (!made.has(report)) {
    made.set(report, categories(report).map((c) => {
      const stones = c.controls.filter((r) => r.status !== 'na').sort((a, b) => a.rule.id.localeCompare(b.rule.id)).map((r) => ({
        id: r.rule.id, title: r.rule.title, status: r.status, severity: r.rule.severity, auto: isAuto(r.rule), remote: isRemote(r.rule), wall: c.name,
        href: href('controles', { cat: c.name, estado: r.status === 'fail' ? 'fail' : 'todos', id: r.rule.id }),
      }));
      return { id: c.name, name: c.name, n: stones.length, na: c.na, failed: c.failed, passed: c.passed, value: c.value, scored: c.scored, severities: c.severities, href: c.href, stones };
    }).filter((w) => w.n > 0));
  }
  return made.get(report);
}

/** Cuántos fallan en un lienzo o, con cambios elegidos, cuántos fallarían. */
export function tally(wall, next) {
  const left = wall.stones.filter((x) => x.status === 'fail' && !next?.has(x.id)).length;
  if (left < wall.failed) return left ? `${left} de ${wall.n} ${left === 1 ? 'fallaría' : 'fallarían'}` : 'Ninguno fallaría';
  if (wall.failed) return `${wall.failed} de ${wall.n} ${wall.failed === 1 ? 'falla' : 'fallan'}`;
  const unseen = wall.stones.filter((x) => x.status === 'skipped' || x.status === 'error').length;
  if (unseen) return `${unseen} de ${wall.n} sin evaluar`;
  if (wall.passed) return wall.passed === wall.n ? plural(wall.n, 'superado', 'superados') : `${wall.passed} de ${wall.n} superados`;
  return plural(wall.n, 'sin puntuar', 'sin puntuar');
}

/** «1 alto, 2 medios y 1 bajo». */
export function severitiesText(ids) {
  const count = {};
  for (const id of ids) count[id] = (count[id] ?? 0) + 1;
  return list(Object.keys(count).sort((a, b) => severityRank(a) - severityRank(b)).map((id) => {
    const word = severityLabel(id).toLowerCase();
    return `${count[id]} ${count[id] === 1 || id === 'info' ? word : `${word}s`}`;
  }));
}
