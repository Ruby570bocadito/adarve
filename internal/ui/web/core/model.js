// Lo que significan los datos de Adarve: etiquetas, puntuación, olas,
// filtros. Son funciones puras; los pesos, las notas y las olas los da el
// servidor (state.model) para que la página cuente igual que el motor.

export const STATUS = {
  fail: { label: 'Fallido', many: 'fallan', order: 0 },
  error: { label: 'Error', many: 'dan error', order: 1 },
  skipped: { label: 'Sin evaluar', many: 'sin evaluar', order: 2 },
  manual: { label: 'Revisión manual', many: 'hay que revisar a mano', order: 3 },
  exception: { label: 'Excepción', many: 'aceptados', order: 4 },
  pass: { label: 'Superado', many: 'superados', order: 5 },
  na: { label: 'No aplica', many: 'no aplican', order: 6 },
};
export const statusLabel = (s) => STATUS[s]?.label ?? s;

const SEVERITIES = ['critical', 'high', 'medium', 'low', 'info'];
const SEVERITY_LABELS = { critical: 'Crítico', high: 'Alto', medium: 'Medio', low: 'Bajo', info: 'Info' };
export const severityLabel = (s) => SEVERITY_LABELS[s] ?? s;
export const severityRank = (s) => (SEVERITIES.includes(s) ? SEVERITIES.indexOf(s) : SEVERITIES.length);
export const severe = (s) => s === 'critical' || s === 'high';

export const ROLES = { workstation: 'Estación de trabajo', server: 'Servidor', dc: 'Controlador de dominio' };
export const RISKS = { none: 'Sin riesgo', low: 'Riesgo bajo', medium: 'Riesgo medio', high: 'Riesgo alto' };
export const WAVES = {
  1: { title: 'Ola 1', note: 'No debería notarse' },
  2: { title: 'Ola 2', note: 'Puede afectar a algún programa' },
  3: { title: 'Ola 3', note: 'Pruébala antes en otro equipo' },
};
export const CHANGE_STATUS = {
  applied: 'Aplicado', partial: 'Parcial', failed: 'Fallido', 'rolled-back': 'Deshecho', 'in-progress': 'A medias', nothing: 'Sin cambios',
};
export const OUTCOMES = {
  verified: 'Comprobado', 'not-effective': 'Sin efecto: restaurado', failed: 'Error: restaurado', reverted: 'Deshecho sin confirmar', nothing: 'Ya estaba así',
  interrupted: 'Sin empezar: se interrumpió antes',
};
/** Lo que no se puede reparar solo y por qué, según remediate.BuildPlan. */
export const PLAN_STATUS = {
  planned: 'Adarve puede repararlo', manual: 'Hay que hacerlo a mano', gpo: 'Lo fija una directiva de grupo', wave: 'Es de una ola posterior',
  remote: 'Puede cortar el acceso remoto', unsupported: 'No se puede reparar en este equipo', 'capture-error': 'No se ha podido leer el valor actual',
  nothing: 'Ya está como debe',
};

export const isRemote = (rule) => rule.remediation?.safety === 'remote-access';
export const isAuto = (rule) => (rule.remediation?.actions?.length ?? 0) > 0;
export const scored = (score) => !!score?.scored;

export function waveOf(risk, model) {
  return model?.risks?.find((r) => r.id === risk)?.wave ?? 3;
}

/** La puntuación de una lista de {severity, status}, con las cuentas del motor. */
export function scoreOf(items, model) {
  const weight = Object.fromEntries((model?.severities ?? []).map((s) => [s.id, s.weight]));
  let got = 0;
  let max = 0;
  for (const { severity, status } of items) {
    if (status !== 'pass' && status !== 'fail') continue;
    max += weight[severity] ?? 0;
    if (status === 'pass') got += weight[severity] ?? 0;
  }
  if (!max) return { scored: false, value: 0, grade: 'N/A' };
  // 100 quiere decir que no falla nada: lo que redondearía a 100 se queda en 99.
  const value = got < max ? Math.min(99, Math.floor((got * 100 + Math.floor(max / 2)) / max)) : 100;
  return { scored: true, value, grade: gradeOf(value, model) };
}

export function gradeOf(value, model) {
  return (model?.grades ?? []).find((g) => value >= g.min)?.grade ?? 'F';
}

/** La puntuación si los controles de ids pasaran a cumplirse. */
export function simulate(report, ids, model) {
  const fixed = new Set(ids);
  return scoreOf(report.results.map((r) => ({ severity: r.rule.severity, status: fixed.has(r.rule.id) && r.status === 'fail' ? 'pass' : r.status })), model);
}

/** Lo leído que explica el resultado: baja por las comprobaciones que comparten su estado. */
export function focusLeaf(ev) {
  let e = ev;
  while (e.children?.length) {
    const next = e.children.find((c) => c.status === e.status) ?? e.children[0];
    e = next.label || next.children?.length ? next : { ...next, label: e.label };
  }
  return e;
}

/** Todas las comprobaciones de un control, en orden. */
export function leaves(ev, out = []) {
  if (ev.children?.length) for (const c of ev.children) leaves(c, out);
  else out.push(ev);
  return out;
}

const fold = (s) => String(s ?? '').normalize('NFD').replace(/[\u0300-\u036f]/g, '').toLowerCase();

/** Controles que cumplen los filtros {q, estado, sev, cat, arreglo}. */
export function filterResults(results, f = {}) {
  const words = fold(f.q).split(/\s+/).filter(Boolean);
  return results.filter((r) => {
    const x = r.rule;
    if (f.estado && f.estado !== 'todos' && r.status !== f.estado) return false;
    if (f.sev && x.severity !== f.sev) return false;
    if (f.cat && x.category !== f.cat) return false;
    if (f.arreglo === 'auto' && !isAuto(x)) return false;
    if (f.arreglo === 'manual' && isAuto(x)) return false;
    if (!words.length) return true;
    const leaf = focusLeaf(r);
    const hay = fold([x.id, x.title, x.category, x.description, x.remediation?.summary, leaf.source, leaf.actual,
      ...(x.references?.nist ?? []), ...(x.references?.mitre_techniques ?? [])].join(' '));
    return words.every((w) => hay.includes(w));
  });
}

const by = {
  severidad: (r) => severityRank(r.rule.severity),
  estado: (r) => STATUS[r.status]?.order ?? 9,
  control: (r) => r.rule.title.toLocaleLowerCase('es'),
  categoria: (r) => r.rule.category.toLocaleLowerCase('es'),
};
const cmp = (a, b) => (typeof a === 'string' ? a.localeCompare(b, 'es') : a - b);

/** Ordena por columna ('severidad', '-severidad'…); de base, lo que falla y lo más grave primero. */
export function sortResults(results, order = '') {
  const desc = order.startsWith('-');
  const key = by[order.replace('-', '')];
  const base = (a, b) => cmp(by.estado(a), by.estado(b)) || cmp(by.severidad(a), by.severidad(b)) || a.rule.id.localeCompare(b.rule.id);
  return [...results].sort((a, b) => (key ? cmp(key(a), key(b)) * (desc ? -1 : 1) : 0) || base(a, b));
}

export function countBy(items, fn) {
  const out = {};
  for (const it of items) out[fn(it)] = (out[fn(it)] ?? 0) + 1;
  return out;
}

/** Quién llega a un puerto. */
export const REACH = {
  open: { label: 'Cualquiera', order: 0 },
  unknown: { label: 'Sin comprobar', order: 1 },
  limited: { label: 'Solo algunas redes', order: 2 },
  filtered: { label: 'Nadie: bloqueado', order: 3 },
  local: { label: 'Solo este equipo', order: 4 },
};
export function reach(port) {
  if (port.scope !== 'network') return 'local';
  return port.firewall || 'unknown';
}

/** De dónde sale el ejecutable. bad: conviene mirarlo. */
export function origin(port) {
  const o = {
    valid: ['Firmado', false], package: ['De un paquete', false], unsigned: ['Sin firma', true], unpackaged: ['Fuera de los paquetes', true],
    invalid: ['Firma no válida', true], untrusted: ['Firma sin confianza', true], modified: ['Modificado', true],
  }[port.signature];
  return o ? { label: o[0], bad: o[1], by: port.signer || '' } : null;
}
