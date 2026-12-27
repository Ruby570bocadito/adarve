// Qué puertos y qué riesgos se enseñan según la dirección (?alcance=, ?riesgo=).
// Las cifras del parte llevan aquí, así que las listas tienen que salir exactas.

import { severe, severityRank } from '../../../core/model.js';

export const ALCANCES = [
  { id: 'open', label: 'Cualquiera', de: 'open' },
  { id: 'unknown', label: 'Sin comprobar', de: 'unknown' },
  { id: 'limited', label: 'Solo algunas redes', de: 'limited' },
  { id: 'filtered', label: 'Nadie: bloqueado', de: 'filtered' },
  { id: 'local', label: 'Solo este equipo', de: 'local' },
];

/** m: exposureModel. Las puertas en el orden del registro: de la más abierta a la más cerrada. */
export function registro(m, params) {
  const graves = params.riesgo === 'graves';
  const alcance = params.alcance ?? '';
  const conocido = alcance === 'red' || ALCANCES.some((x) => x.id === alcance);
  const de = { red: m.network, open: m.open, unknown: m.unknown, limited: m.limited, filtered: m.filtered, local: m.local };
  const orden = [...m.open, ...m.unknown, ...m.limited, ...m.filtered, ...m.local, ...m.ephemeral];
  const riesgos = [...m.findings].filter((f) => !graves || severe(f.severity)).sort((a, b) => severityRank(a.severity) - severityRank(b.severity));
  const suyo = (p, f) => p.findings.some((x) => x.id === f.id);
  let puertas = conocido ? de[alcance] : orden;
  if (graves) puertas = puertas.filter((p) => riesgos.some((f) => suyo(p, f)));
  const vistos = new Set(); // un riesgo con varios puertos se anota solo en el primero
  return {
    graves, alcance: conocido ? alcance : '', riesgos,
    todas: orden, puertas: puertas.map((p) => ({ ...p, notas: riesgos.filter((f) => suyo(p, f) && !vistos.has(f.id) && vistos.add(f.id)) })),
    sueltos: conocido && !graves ? [] : riesgos.filter((f) => !orden.some((p) => suyo(p, f))),
  };
}
