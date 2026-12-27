// Lo que se ha elegido reparar. Lo guarda el núcleo (s.choice), que empieza en
// la ola 1; en el parte no hay nada elegido hasta que alguien elige, y lo
// elegido vale solo para la ronda en la que se eligió.

import { isAuto, isRemote, waveOf } from '../../../core/model.js';
import { isLatest, model } from '../../../core/select.js';

const NADA = { wave: 0, remote: false, set: {} };

export const eleccion = (s) => (s.ui.elegida && s.ui.elegida === s.reportId ? s.choice : NADA);

const fallaron = (s) => (s.report.data?.results ?? []).filter((r) => r.status === 'fail');
const leidoCon = new WeakMap();

/**
 * El plan, por control. Solo nombra lo que falla en el equipo ahora, así que
 * vale para la ronda con la que se leyó: al llegar una nueva, el de antes sobra.
 */
function plan(s) {
  const { data, status } = s.plan;
  const ronda = s.report.data?.finished_at;
  if (!data || !ronda || !isLatest(s)) return null;
  if (!leidoCon.has(data) && status === 'ready' && s.report.status === 'ready') leidoCon.set(data, ronda);
  return leidoCon.get(data) === ronda ? new Map(data.map((p) => [p.rule_id, p.status])) : null;
}

/** Que un control no esté en el plan solo dice algo si el plan ha podido leerlo todo y es del perfil de la ronda. */
const comparable = (s) => !!s.state.data?.is_admin && s.state.data.profile_id === s.report.data?.profile?.id;

/** Lo que falla y Adarve puede reparar. Con el plan ya leído, solo lo que puede en este equipo. */
export function reparables(s) {
  const p = plan(s);
  const puede = (id) => !p || p.get(id) === 'planned' || (!p.has(id) && !comparable(s));
  return fallaron(s).filter((r) => isAuto(r.rule) && puede(r.rule.id))
    .map((r) => ({ id: r.rule.id, ola: waveOf(r.rule.remediation.breaking_risk, model(s)), remoto: isRemote(r.rule) }));
}

/** Lo que falló en la ronda y ya no está en el plan: se ha corregido o se ha aceptado después, fuera de esta consola. */
export function resueltos(s) {
  const p = comparable(s) && plan(s);
  return p ? fallaron(s).map((r) => r.rule.id).filter((id) => !p.has(id)) : [];
}

/** Al revés: lo que falla ahora y en la ronda no. */
export function nuevos(s) {
  const p = comparable(s) && plan(s);
  return p ? s.report.data.results.filter((r) => r.status !== 'fail' && p.has(r.rule.id)).map((r) => r.rule.id) : [];
}

const entra = (x, c) => c.set[x.id] ?? (x.ola <= c.wave && (c.remote || !x.remoto));

export const elegidos = (s) => reparables(s).filter((x) => entra(x, eleccion(s))).map((x) => x.id);

/** Los mandos: quien elige por primera vez parte de cero, no de la ola 1. */
export function elegir(s, a) {
  const empezar = () => {
    if (eleccion(s) !== NADA) return;
    a.choose.remote(false);
    a.choose.wave(0);
    a.ui({ elegida: s.reportId });
  };
  return {
    ola: (n) => {
      empezar();
      a.choose.wave(n);
    },
    remoto: (si) => {
      empezar();
      a.choose.remote(si);
    },
    uno: (id, si) => {
      empezar();
      a.choose.toggle(id, si);
    },
    /** Pone o quita varios a la vez. Si el resultado es una ola entera, se guarda como ola: así la orden de la terminal sale corta. */
    varios(ids, si) {
      const quedan = new Set(elegidos(s));
      for (const id of ids) si ? quedan.add(id) : quedan.delete(id);
      const todos = reparables(s);
      empezar();
      for (const wave of [0, 1, 2, 3]) {
        for (const remote of [false, true]) {
          if (!todos.every((x) => entra(x, { wave, remote, set: {} }) === quedan.has(x.id))) continue;
          a.choose.remote(remote);
          a.choose.wave(wave);
          return;
        }
      }
      for (const id of ids) a.choose.toggle(id, si);
    },
  };
}
