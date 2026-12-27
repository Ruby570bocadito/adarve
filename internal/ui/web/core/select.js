// Lo que enseña cada pantalla, calculado a partir del estado y sin nada de
// aspecto: las vistas solo lo dibujan.

import { ago, capital, date, dateTime, list, plural, time } from './format.js';
import {
  CHANGE_STATUS, OUTCOMES, PLAN_STATUS, REACH, ROLES, STATUS, WAVES, countBy, filterResults, focusLeaf, isAuto, isRemote, leaves,
  origin, reach, scoreOf, severe, severityRank, simulate, sortResults, statusLabel, waveOf,
} from './model.js';
import { href } from './router.js';

const STALE = 24 * 3_600_000;

/** Las rondas guardadas, de la más reciente a la más antigua. */
export const rounds = (s) => [...(s.reports.data ?? [])].sort((a, b) => Date.parse(b.finished_at) - Date.parse(a.finished_at));

/** Las del perfil entero. Una de solo unos controles (adarve scan --rule … --save) sale en el historial, pero no dice cómo está el equipo. */
export const whole = (s) => rounds(s).filter((r) => !r.filtered);

/** Las que dicen cómo está el equipo con el perfil de la consola, el mismo del plan. */
const own = (s) => whole(s).filter((r) => !s.state.data?.profile_id || r.profile === s.state.data.profile_id);

/** La última: la que se enseña si no se elige otra. */
export const latest = (s) => own(s)[0];

/** Por qué no hay ninguna ronda que enseñar; vacío si la hay o todavía no se sabe. */
export function noRound(s) {
  if (s.report.data || !s.reports.data || latest(s)) return '';
  const others = rounds(s).length > 0 && s.state.data?.profile;
  return `Todavía no se ha evaluado este equipo${others ? ` con el perfil ${others}` : ''}.`;
}

/** La anterior a m con el mismo perfil y equipo. */
export function previous(s, m, among = whole(s)) {
  if (!m || m.filtered) return null;
  const at = Date.parse(m.finished_at);
  return among.find((x) => x.profile === m.profile && x.hostname === m.hostname && Date.parse(x.finished_at) < at) ?? null;
}

/** Lo que cambia la puntuación de una ronda a otra; null si alguna no la tiene. */
const change = (from, to) => (from?.score.scored && to?.score.scored ? to.score.value - from.score.value : null);

/** El enlace a una ronda guardada, en html, csv o json. Un enlace no puede llevar el token: lleva la clave de esa ronda. */
export const reportFile = (s, id, ext) => `/r/${id}.${ext}?k=${s.reports.data?.find((r) => r.id === id)?.key ?? ''}`;

export const model = (s) => s.state.data?.model;
export const canChange = (s) => !!s.state.data?.actions?.enabled;
export const running = (s) => s.job?.state === 'running';

const failing = (report) => report.results.filter((r) => r.status === 'fail');

/** El plan, si es el de la ronda que está a la vista. Sabe lo que no se ve en ella: lo que fija una directiva de grupo, lo que no se puede tocar en este equipo… */
const currentPlan = (s) => (isLatest(s) ? s.plan.data : null);

/** Lo que falla y Adarve puede arreglar. */
function repairable(report, plan) {
  const planned = plan && new Set(plan.filter((p) => p.status === 'planned').map((p) => p.rule_id));
  return failing(report).filter((r) => isAuto(r.rule) && (!planned || planned.has(r.rule.id)));
}

/** Los hallazgos de exposición graves, que van antes que cualquier control. */
const severeFindings = (surface) => (surface?.findings ?? []).filter((f) => severe(f.severity));

/** Las excepciones de este equipo: el fichero puede ser el mismo en varios y llevar también las de otros. */
const ownExceptions = (s) => {
  const host = (s.state.data?.hostname ?? '').toLowerCase();
  return (s.exceptions.data ?? []).filter((e) => !host || !e.hosts?.length || e.hosts.some((x) => x.toLowerCase() === host));
};

/** Marco: equipo, secciones, última ronda y avisos. */
export function shellModel(s) {
  const st = s.state.data;
  const report = s.report.data;
  const last = latest(s);
  const fails = report ? failing(report).length : 0;
  const expired = ownExceptions(s).filter((e) => e.expired).length;
  const grave = severeFindings(s.surface.data).length;
  const link = (view, label, count = 0, what = '') => ({ view, label, count, what, href: href(view), current: s.route.view === view });
  return {
    ready: !!st,
    host: st?.hostname ?? '',
    system: st?.system ?? '',
    role: ROLES[st?.role] ?? '',
    profile: st?.profile ?? '',
    profileId: st?.profile_id ?? '',
    profiles: st?.profiles ?? [],
    version: st?.version ?? '',
    demo: !!st?.demo,
    readOnly: st && !st.actions.enabled ? st.actions.reason || 'Esta consola es de solo lectura.' : '',
    nav: [
      link('resumen', 'Resumen'),
      link('controles', 'Controles', fails, plural(fails, 'control falla', 'controles fallan')),
      link('plan', 'Plan'),
      link('exposicion', 'Exposición', grave, plural(grave, 'hallazgo grave', 'hallazgos graves')),
      link('historial', 'Historial'),
      link('excepciones', 'Excepciones', expired, plural(expired, 'excepción caducada', 'excepciones caducadas')),
    ],
    round: last ? { id: last.id, at: last.finished_at, ago: ago(last.finished_at, s.now), score: last.score } : null,
    viewing: s.viewing && s.viewing !== last?.id ? rounds(s).find((r) => r.id === s.viewing) ?? null : null,
    running: !running(s) ? '' : s.job.kind === 'scan' ? 'Ronda en marcha' : 'Cambiando…',
    offline: s.offline,
    title: titleOf(s),
  };
}

function titleOf(s) {
  if (running(s) && s.job.total) return `${Math.round((s.job.done * 100) / s.job.total)} % · Adarve`;
  const st = s.state.data;
  const sc = s.report.data?.score;
  return [st?.hostname, sc?.scored ? `${sc.value} ${sc.grade}` : '', 'Adarve'].filter(Boolean).join(' · ');
}

/** Avisos que valen para cualquier pantalla, del más urgente al menos. */
export function banners(s) {
  const out = [];
  const sh = shellModel(s);
  if (s.offline) out.push({ id: 'offline', kind: 'error', text: s.offline, action: { label: 'Reintentar', run: 'retry' } });
  if (sh.viewing) {
    out.push({ id: 'viewing', kind: 'info', text: `Estás viendo la ronda del ${dateTime(sh.viewing.finished_at)}, ${
      sh.viewing.filtered ? `que es de solo ${plural(sh.viewing.score.total, 'control', 'controles')}`
        : sh.round && sh.viewing.profile !== sh.profileId ? `hecha con el perfil ${sh.viewing.profile_name || sh.viewing.profile}` : 'no la última'}.`,
      action: sh.round && { label: 'Volver a la última', run: 'latest' } });
  } else if (sh.round && s.now - Date.parse(sh.round.at) > STALE && !sh.running) {
    out.push({ id: 'stale', kind: 'warn', text: `La última ronda es de ${ago(sh.round.at, s.now)}: el equipo puede haber cambiado.`,
      action: { label: 'Hacer una ronda', run: 'scan' } });
  }
  const sc = s.report.data?.score;
  if (sc && sc.skipped > 0 && s.state.data && !s.state.data.is_admin) {
    out.push({ id: 'privileges', kind: 'warn',
      text: `${plural(sc.skipped, 'control sin evaluar', 'controles sin evaluar')} por falta de privilegios: la puntuación es parcial. ${
        s.state.data.family === 'windows' ? 'Abre PowerShell como administrador y ejecuta adarve ui.' : 'Abre la consola con sudo adarve ui.'}` });
  }
  return out;
}

/** Resumen: qué necesita atención ahora. */
export function overviewModel(s) {
  const report = s.report.data;
  if (!report) return { report: null };
  const m = model(s);
  const meta = rounds(s).find((r) => r.id === s.reportId) ?? null;
  const prev = previous(s, meta);
  const gained = change(prev, meta);
  const fails = failing(report);
  const grave = fails.filter((r) => severe(r.rule.severity));
  const counts = report.score;
  const auto = repairable(report, currentPlan(s));
  const all = simulate(report, auto.map((r) => r.rule.id), m);
  return {
    report, meta,
    score: report.score,
    at: report.finished_at,
    ago: ago(report.finished_at, s.now),
    delta: gained === null ? null : { value: gained, since: ago(prev.finished_at, s.now), before: prev.score.value },
    trend: whole(s).filter((r) => r.profile === report.profile?.id && r.score.scored).slice(0, 12).reverse()
      .map((r) => ({ id: r.id, at: r.finished_at, value: r.score.value, grade: r.score.grade })),
    failing: fails.length,
    severe: grave.length,
    evaluated: counts.passed + counts.failed,
    counts,
    headline: headline(report.score, grave.length, s.surface.data),
    priorities: priorities(report, s.surface.data).slice(0, 5),
    pending: priorities(report, s.surface.data).length,
    repair: { auto: auto.length, manual: fails.length - auto.length, score: all.value, grade: all.grade, gain: all.value - report.score.value,
      waves: waveSteps(report, m, currentPlan(s)) },
    categories: categories(report),
    changes: changesOf(report, s.now),
    exposure: s.surface.data ? exposureSummary(s.surface.data) : null,
  };
}

/** La frase que contesta a «¿cómo está este equipo?». No dice más de lo que se ha podido leer. */
export function headline(score, grave, surface) {
  const open = severeFindings(surface).length;
  const parts = [];
  if (score.failed) parts.push(plural(score.failed, 'control falla', 'controles fallan') + (grave ? ` (${plural(grave, 'grave', 'graves')})` : ''));
  if (open) parts.push(`hay ${plural(open, 'exposición grave', 'exposiciones graves')} en la red`);
  if (parts.length) return capital(parts.join(' y ')) + '.';
  if (!score.scored) return 'Ningún control se ha podido evaluar.';
  if (score.partial) return 'Todos los controles evaluados se cumplen, pero no se han podido evaluar todos.';
  const minor = surface?.findings.length ?? 0;
  if (minor) return `Todos los controles se cumplen. En la red ${minor === 1 ? 'queda 1 hallazgo que no es grave' : `quedan ${minor} hallazgos que no son graves`}.`;
  return surface?.firewall ? 'No queda nada por reparar: todos los controles se cumplen.' : 'Todos los controles se cumplen.';
}

/** Por dónde empezar: lo más grave primero y, a igual gravedad, lo que está abierto a la red y lo que se repara solo. */
export function priorities(report, surface) {
  const items = failing(report).map((r) => ({
    kind: 'control', id: r.rule.id, title: r.rule.title, severity: r.rule.severity, category: r.rule.category, auto: isAuto(r.rule), remote: isRemote(r.rule),
    why: r.rule.rationale || r.rule.description, href: href('controles', { estado: 'fail', id: r.rule.id }),
  }));
  for (const f of surface?.findings ?? []) {
    items.push({ kind: 'exposure', id: f.id, title: f.title, severity: f.severity, category: 'Exposición', subject: f.subject,
      auto: (f.firewall_rules?.length ?? 0) > 0, why: f.detail, href: href('exposicion', { id: f.id }) });
  }
  const order = (x) => severityRank(x.severity) * 4 + (x.kind === 'exposure' ? 0 : 2) + (x.auto ? 0 : 1);
  return items.sort((a, b) => order(a) - order(b) || a.id.localeCompare(b.id));
}

/** Qué se ganaría con cada ola, sumando las anteriores y sin tocar el acceso remoto. ids son los controles que arreglaría. */
export function waveSteps(report, m, plan = null) {
  const auto = repairable(report, plan);
  let before = report.score.value;
  return [1, 2, 3].map((n) => {
    const own = auto.filter((r) => waveOf(r.rule.remediation.breaking_risk, m) === n);
    const safe = auto.filter((r) => waveOf(r.rule.remediation.breaking_risk, m) <= n && !isRemote(r.rule));
    const ids = safe.map((r) => r.rule.id);
    const score = simulate(report, ids, m);
    const step = { wave: n, ...WAVES[n], ids, count: own.filter((r) => !isRemote(r.rule)).length, remote: own.filter((r) => isRemote(r.rule)).length,
      value: score.value, grade: score.grade, gain: score.value - before };
    before = score.value;
    return step;
  });
}

/** Las categorías, de la peor a la mejor; al final, las que no se han podido puntuar. */
export function categories(report) {
  const worst = {};
  const bySeverity = {};
  for (const r of failing(report)) {
    const c = r.rule.category;
    if (!(c in worst) || severityRank(r.rule.severity) < severityRank(worst[c])) worst[c] = r.rule.severity;
    (bySeverity[c] ??= []).push(r.rule.severity);
  }
  return (report.score.by_category ?? []).map((c) => ({
    ...c, evaluated: c.passed + c.failed, why: unscored(c), worst: worst[c.name] ?? null,
    severities: (bySeverity[c.name] ?? []).sort((a, b) => severityRank(a) - severityRank(b)),
    controls: report.results.filter((r) => r.rule.category === c.name),
    href: href('controles', { cat: c.name, estado: c.failed ? 'fail' : 'todos' }),
  })).sort((a, b) => Number(b.scored) - Number(a.scored) || a.value - b.value || b.failed - a.failed || a.name.localeCompare(b.name, 'es'));
}

/** Por qué una categoría no tiene puntuación; vacío si la tiene. */
const unscored = (c) => (c.scored ? '' : statusLabel(c.errors ? 'error' : c.skipped ? 'skipped' : c.manual ? 'manual' : c.exceptions ? 'exception' : 'na'));

function changesOf(report, now) {
  const c = report.changes;
  if (!c) return null;
  return { since: ago(c.since, now), at: c.since, before: c.score_before, fixed: c.fixed ?? [], worse: c.regressions ?? [] };
}

/** Controles: la tabla con sus filtros. */
export function controlsModel(s) {
  const report = s.report.data;
  const p = s.route.params;
  if (!report) return null;
  const filters = { q: p.q ?? '', estado: p.estado ?? 'pendientes', sev: p.sev ?? '', cat: p.cat ?? '', arreglo: p.arreglo ?? '' };
  // Los estados cuentan con los demás filtros puestos: así se sabe cuántos saldrán.
  const rest = filterResults(report.results, { ...filters, estado: 'todos' });
  const n = countBy(rest, (r) => r.status);
  const pending = ['fail', 'error', 'manual', 'skipped'];
  const wanted = filters.estado === 'pendientes' ? rest.filter((r) => pending.includes(r.status)) : filterResults(rest, { estado: filters.estado });
  const tabs = [
    { id: 'pendientes', label: 'Pendientes', count: pending.reduce((a, k) => a + (n[k] ?? 0), 0) },
    ...Object.entries(STATUS).filter(([k]) => report.results.some((r) => r.status === k)).map(([id, x]) => ({ id, label: x.label, count: n[id] ?? 0 })),
    { id: 'todos', label: 'Todos', count: rest.length },
  ].map((t) => ({ ...t, current: t.id === filters.estado }));
  return {
    filters, tabs, total: report.results.length,
    rows: sortResults(wanted, p.orden).map((r) => controlRow(r, s)),
    order: p.orden ?? '',
    categories: [...new Set(report.results.map((r) => r.rule.category))].sort((a, b) => a.localeCompare(b, 'es')),
    severities: ['critical', 'high', 'medium', 'low', 'info'].filter((x) => report.results.some((r) => r.rule.severity === x)),
    filtered: !!(filters.q || filters.sev || filters.cat || filters.arreglo),
    selected: p.id ? controlDetail(s, p.id) : null,
    selectedId: p.id ?? '',
  };
}

function controlRow(r, s) {
  const leaf = focusLeaf(r);
  return {
    id: r.rule.id, title: r.rule.title, category: r.rule.category, severity: r.rule.severity, status: r.status, statusLabel: statusLabel(r.status),
    actual: leaf.actual || '', expected: leaf.expected || '', auto: isAuto(r.rule), remote: isRemote(r.rule),
    href: href('controles', { ...s.route.params, id: r.rule.id }),
  };
}

const MITRE = 'https://attack.mitre.org/';

/** Todo lo que se sabe de un control. */
export function controlDetail(s, id) {
  const r = s.report.data?.results.find((x) => x.rule.id === id);
  if (!r) return null;
  const x = r.rule;
  const rem = x.remediation ?? {};
  const planned = (s.plan.data ?? []).find((p) => p.rule_id === id);
  const fix = r.status === 'fail' ? simulate(s.report.data, [id], model(s)) : null;
  const refs = x.references ?? {};
  return {
    id: x.id, title: x.title, description: x.description, rationale: x.rationale, category: x.category, severity: x.severity, status: r.status,
    statusLabel: statusLabel(r.status), message: r.message ?? '',
    checks: leaves(r).filter((e) => e.actual || e.expected || e.source || e.message)
      .map((e) => ({ label: e.label ?? '', status: e.status, actual: e.actual ?? '', expected: e.expected ?? '', source: e.source ?? '', message: e.message ?? '' })),
    summary: rem.summary ?? '', commands: (rem.commands ?? '').trim(), gpo: rem.gpo ?? '', impact: x.impact ?? '',
    risk: rem.breaking_risk, wave: waveOf(rem.breaking_risk, model(s)), reboot: !!rem.reboot_required, remote: isRemote(x), auto: isAuto(x),
    plan: planned ? { status: planned.status, label: PLAN_STATUS[planned.status] ?? planned.status, reason: planned.reason ?? '', steps: planned.steps ?? [] } : null,
    planning: s.plan.status === 'loading',
    gain: fix ? fix.value - s.report.data.score.value : 0,
    exception: r.exception ? { reason: r.exception.reason, owner: r.exception.owner, expires: date(r.exception.expires), expired: !!r.exception.expired } : null,
    canRepair: r.status === 'fail' && planned?.status === 'planned' && canChange(s) && !running(s) && isLatest(s),
    canExcept: r.status === 'fail' && canChange(s) && !running(s) && isLatest(s),
    refs: [
      ...(refs.mitre_techniques ?? []).map((t) => ({ label: t, kind: 'Técnica de ATT&CK', url: MITRE + 'techniques/' + t.replace('.', '/') + '/' })),
      ...(refs.mitre_mitigations ?? []).map((t) => ({ label: t, kind: 'Mitigación de ATT&CK', url: MITRE + 'mitigations/' + t + '/' })),
      ...(refs.nist ?? []).map((t) => ({ label: t, kind: 'NIST SP 800-53' })),
      ...(refs.cis ?? []).map((t) => ({ label: t, kind: 'CIS' })),
      ...(refs.ens ?? []).map((t) => ({ label: t, kind: 'ENS' })),
      ...(refs.stig ?? []).map((t) => ({ label: t, kind: 'STIG' })),
      ...(refs.urls ?? []).map((t) => ({ label: t.replace(/^https?:\/\//, ''), kind: 'Más información', url: t })),
    ],
  };
}

export const isLatest = (s) => !s.viewing || s.viewing === latest(s)?.id;

/** Plan: qué se puede reparar, qué se ha elegido y cómo quedaría. */
export function planModel(s) {
  const report = s.report.data;
  const items = s.plan.data;
  if (!report || !items) return null;
  const c = s.choice;
  const row = (it) => {
    const can = it.status === 'planned';
    const base = can && it.wave <= c.wave && (c.remote || !it.remote);
    return { ...it, can, chosen: can && (c.set[it.rule_id] ?? base), label: PLAN_STATUS[it.status] ?? it.status, href: href('plan', { ...s.route.params, id: it.rule_id }) };
  };
  const rows = items.map(row).sort((a, b) => a.wave - b.wave || severityRank(a.severity) - severityRank(b.severity) || a.rule_id.localeCompare(b.rule_id));
  const chosen = rows.filter((r) => r.chosen);
  const after = simulate(report, chosen.map((r) => r.rule_id), model(s));
  const can = rows.filter((r) => r.can);
  const custom = Object.keys(c.set).length > 0;
  return {
    rows, chosen, can,
    groups: [1, 2, 3].map((n) => ({ wave: n, ...WAVES[n], rows: can.filter((r) => r.wave === n) })).filter((g) => g.rows.length),
    manual: rows.filter((r) => r.status === 'manual'),
    blocked: rows.filter((r) => !r.can && r.status !== 'manual'),
    waves: waveSteps(report, model(s), items).map((w) => ({ ...w, current: !custom && c.wave === w.wave, included: c.wave >= w.wave })),
    wave: c.wave, remote: c.remote, custom,
    remoteCount: can.filter((r) => r.remote).length,
    now: report.score, after, gain: after.value - report.score.value,
    reboot: chosen.filter((r) => r.reboot).length,
    risky: chosen.filter((r) => r.remote).length,
    enabled: canChange(s) && !running(s) && isLatest(s) && chosen.length > 0,
    readOnly: canChange(s) ? '' : s.state.data?.actions?.reason ?? '',
    command: commandFor(s, chosen, custom),
    selected: s.route.params.id ? controlDetail(s, s.route.params.id) : null,
    selectedId: s.route.params.id ?? '',
  };
}

/** La orden que haría lo mismo en la terminal. */
function commandFor(s, chosen, custom) {
  const c = s.choice;
  const sudo = s.state.data?.family === 'windows' ? '' : 'sudo ';
  const which = custom ? ` --rule ${chosen.map((r) => r.rule_id).join(',')} --wave 3` : ` --wave ${c.wave}`;
  const profile = s.state.data?.profile_flag ? ` -p ${s.state.data.profile_flag}` : '';
  return `${sudo}adarve harden${profile}${which}${chosen.some((r) => r.remote) ? ' --include-remote' : ''} --apply`;
}

/** Exposición: a qué se llega desde la red. */
export function exposureModel(s) {
  const x = s.surface.data;
  if (!x) return null;
  const ports = x.ports.map((p) => {
    const to = reach(p);
    return {
      key: `${p.port}/${p.proto}/${p.pid ?? ''}`, port: p.port, proto: p.proto, name: p.known || '', process: p.process || '', services: p.services ?? [],
      user: p.user || '', path: p.path || '', addresses: p.addresses ?? [], reach: to, reachLabel: REACH[to].label, limit: p.firewall_limit || '',
      why: p.firewall_why || '', origin: origin(p), ephemeral: !!p.ephemeral,
      findings: x.findings.filter((f) => f.subject.split(/[,…]\s*/).includes(`${p.port}/${p.proto}`)),
    };
  });
  const network = ports.filter((p) => p.reach !== 'local' && !p.ephemeral);
  const fixable = x.findings.filter((f) => f.firewall_rules?.length);
  const id = s.route.params.id ?? '';
  return {
    at: x.finished_at, ago: ago(x.finished_at, s.now), score: { value: x.score, grade: x.grade, scored: true },
    delta: x.changes ? { value: x.score - x.changes.score_before, since: ago(x.changes.since, s.now), before: x.changes.score_before } : null,
    ports, network,
    open: network.filter((p) => p.reach === 'open'), limited: network.filter((p) => p.reach === 'limited'),
    filtered: network.filter((p) => p.reach === 'filtered'), unknown: network.filter((p) => p.reach === 'unknown'),
    local: ports.filter((p) => p.reach === 'local'), ephemeral: ports.filter((p) => p.reach !== 'local' && p.ephemeral),
    headline: exposureHeadline(network, x.findings),
    findings: x.findings.map((f) => ({ ...f, fixable: (f.firewall_rules?.length ?? 0) > 0, current: f.id === id })),
    fixable, canFix: canChange(s) && !running(s) && fixable.length > 0, readOnly: canChange(s) ? '' : s.state.data?.actions?.reason ?? '',
    firewall: firewallText(x),
    shares: x.shares ?? [], admins: x.admins ?? [], notes: x.notes ?? [],
    changes: (x.changes?.items ?? []).map((c) => ({ ...c, bad: ['new', 'worse', 'finding'].includes(c.kind) })),
    since: x.changes ? ago(x.changes.since, s.now) : '',
  };
}

export function exposureHeadline(network, findings) {
  if (!network.length) return 'Ningún servicio escucha en la red.';
  const open = network.filter((p) => p.reach === 'open').length;
  const grave = findings.filter((f) => severe(f.severity)).length;
  const first = `${plural(network.length, 'servicio escucha', 'servicios escuchan')} en la red`;
  const second = open ? ` y ${open === 1 ? 'uno acepta' : `${open} aceptan`} conexiones de cualquiera`
    : network.some((p) => p.reach === 'unknown') ? ', y sin leer el firewall no se sabe quién llega' : ', pero el firewall no deja llegar a cualquiera';
  return first + second + (grave ? `: ${plural(grave, 'es un riesgo grave', 'son riesgos graves')}.` : '.');
}

function exposureSummary(x) {
  const network = x.ports.filter((p) => p.scope === 'network' && !p.ephemeral);
  return {
    score: x.score, grade: x.grade, listening: network.length, open: network.filter((p) => reach(p) === 'open').length,
    limited: network.filter((p) => reach(p) === 'limited').length, filtered: network.filter((p) => reach(p) === 'filtered').length,
    unknown: network.filter((p) => reach(p) === 'unknown').length, // sin leer el firewall, «open» no dice nada
    severe: x.findings.filter((f) => severe(f.severity)).length, findings: x.findings,
  };
}

/** Qué hace el firewall. Lo explica el servidor, con las palabras del informe. */
function firewallText(x) {
  if (!x.firewall) return { state: 'unknown', text: 'No se ha podido leer el firewall: no se sabe qué puertos bloquea.' };
  const { state, text } = x.firewall_view;
  return { state: state === 'open' ? 'off' : state, text: `Firewall: ${text}.` };
}

/** Historial: rondas, cambios y ronda diaria. */
export function historyModel(s) {
  const last = latest(s);
  const comparable = own(s).filter((r) => r.score.scored);
  const p = s.route.params;
  const pick = (id) => comparable.find((r) => r.id === id);
  const to = pick(p.a) ?? comparable[0];
  const from = pick(p.de) ?? previous(s, to, comparable);
  return {
    comparable: comparable.map((r) => ({ id: r.id, when: dateTime(r.finished_at), score: r.score })),
    rounds: rounds(s).map((r) => ({
      id: r.id, at: r.finished_at, when: dateTime(r.finished_at), ago: ago(r.finished_at, s.now), score: r.score, profile: r.profile_name || r.profile,
      version: r.version, delta: change(previous(s, r), r), latest: r.id === last?.id,
      current: r.id === (s.viewing || last?.id), partial: r.filtered ? `Solo ${plural(r.score.total, 'control', 'controles')}` : '',
    })),
    trend: comparable.slice(0, 30).reverse()
      .map((r) => ({ id: r.id, at: r.finished_at, value: r.score.value, grade: r.score.grade })),
    from, to,
    compare: s.compare.data && s.compare.key === `${from?.id}|${to?.id}` ? { ...s.compare.data, delta: change(from, to) } : null,
    changes: (s.changes.data ?? []).map((c) => ({
      ...c, when: dateTime(c.created_at), ago: ago(c.created_at, s.now), label: CHANGE_STATUS[c.status] ?? c.status,
      what: c.profile === 'surface' ? 'Firewall limitado a la red local' : `Reparación, ola ${c.wave}`,
      from: c.source === 'console' ? 'Desde esta consola' : 'Desde la terminal',
      open: p.cambio === c.id, detail: s.details[c.id] ?? null, canUndo: !!c.undoable && canChange(s) && !running(s),
    })),
    schedule: s.schedule.data && { ...s.schedule.data, off: scheduleOff(s.schedule.data) },
  };
}

/** Por qué no se puede contar con la ronda diaria; vacío si está activada. */
function scheduleOff({ error, unsupported, status }) {
  if (unsupported) return 'En este sistema no se puede programar.';
  if (error) return `No se ha podido comprobar: ${error}.`;
  if (status.enabled) return '';
  return `${status.mechanism ? 'Está desactivada' : 'No está activada'}: solo se mira el equipo cuando alguien hace una ronda.`;
}

export const outcomeLabel = (o) => OUTCOMES[o] ?? o;

/** Excepciones: riesgos aceptados y hasta cuándo. */
export function exceptionsModel(s) {
  const results = s.report.data?.results ?? [];
  const sudo = s.state.data?.family === 'windows' ? '' : 'sudo ';
  const own = ownExceptions(s);
  const others = (s.exceptions.data ?? []).length - own.length;
  const items = own.map((e) => {
    const r = results.find((x) => x.rule.id === e.rule);
    const hosts = e.hosts ?? [];
    return {
      // Un control puede tener varias, cada una para sus equipos.
      ...e, key: e.rule + hosts.join(), where: hosts.length ? `Solo en ${list(hosts)}` : '', since: time(e.created) || 0, ends: time(e.expires),
      command: `${sudo}adarve exceptions remove ${e.rule}${hosts.length ? ` --host ${hosts.join(',')}` : ''}`,
      title: r?.rule.title ?? '', severity: r?.rule.severity ?? '', until: date(e.expires), created: e.created ? date(e.created) : '',
      state: e.expired ? 'expired' : e.days_left <= 14 ? 'soon' : 'valid',
      left: e.expired ? 'Caducada: el control vuelve a contar' : e.days_left === 0 ? 'Caduca hoy' : `Quedan ${plural(e.days_left, 'día', 'días')}`,
      href: href('controles', { estado: 'todos', id: e.rule }),
    };
  }).sort((a, b) => a.days_left - b.days_left);
  return {
    items, expired: items.filter((e) => e.state === 'expired').length, soon: items.filter((e) => e.state === 'soon').length,
    canChange: canChange(s) && !running(s), readOnly: canChange(s) ? '' : s.state.data?.actions?.reason ?? '',
    candidates: results.filter((r) => r.status === 'fail').map((r) => ({ id: r.rule.id, title: r.rule.title })).sort((a, b) => a.id.localeCompare(b.id)),
    cost: costOf(s, items),
    elsewhere: others ? `También hay ${plural(others, 'excepción', 'excepciones')} solo para otros equipos: ${others === 1 ? 'la' : 'las'} enseña ${sudo}adarve exceptions list.` : '',
  };
}

/** Lo que bajaría la puntuación si las excepciones vigentes contaran. */
function costOf(s, items) {
  const report = s.report.data;
  if (!report || !items.length) return 0;
  const m = model(s);
  const real = scoreOf(report.results.map((r) => ({ severity: r.rule.severity, status: r.status === 'exception' ? 'fail' : r.status })), m);
  return report.score.value - real.value;
}

const EVENTS = {
  verified: 'Comprobado', failed: 'Error: se ha restaurado', 'not-effective': 'Sin efecto: se ha restaurado', nothing: 'Ya estaba así',
  'remote-phase': 'Cambios que tocan el acceso remoto', 'remote-confirmed': 'Acceso remoto confirmado', 'remote-reverted': 'Sin confirmar: se ha deshecho lo que tocaba el acceso remoto',
  rescan: 'Ronda de comprobación',
};

/** El trabajo en marcha o el último que ha terminado. */
export function jobModel(s) {
  const j = s.job;
  if (!j) return null;
  const r = j.result ?? {};
  const score = r.score_before !== undefined && r.score_after !== undefined ? { before: r.score_before, after: r.score_after, delta: r.score_after - r.score_before } : null;
  return {
    id: j.id, scan: j.kind === 'scan', kind: j.kind, title: j.kind === 'scan' ? 'Ronda en marcha' : j.title, state: j.state, running: j.state === 'running',
    done: j.done, total: j.total, percent: j.total ? Math.round((j.done * 100) / j.total) : 0, step: j.step ?? '', cancellable: !!j.cancellable,
    events: (j.events ?? []).map((e, i) => ({ key: i, kind: e.kind, id: e.id ?? '', title: e.title ?? '', label: EVENTS[e.kind] ?? '', message: e.message ?? '',
      bad: ['failed', 'not-effective', 'remote-reverted', 'warning'].includes(e.kind) })),
    // lost: no se llega al equipo, así que ahora no se puede contestar.
    confirm: j.confirm ? { left: Math.max(0, Date.parse(j.confirm.deadline) - s.now), deadline: j.confirm.deadline, lost: !!s.offline } : null,
    error: j.error ?? '', summary: r.summary ?? '', status: r.status ?? '', score, reboot: !!r.reboot, changeId: r.change_id ?? '', reportId: r.report_id ?? '',
    checked: j.checked ?? {},
  };
}
