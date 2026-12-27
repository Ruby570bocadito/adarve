// El titular y la entradilla de cada pantalla. Como el resto del parte: frases
// con sus cifras enlazadas, sin nada de aspecto.

import { num, plural } from '../../../core/format.js';
import { severe } from '../../../core/model.js';
import { href } from '../../../core/router.js';
import { resueltos, reparables } from './eleccion.js';
import { GRAVEDAD, aLapiz, aManoEn, cifra, controles, cuantos, cuantosFallan, enumera, fallan, fecha, fraseDeArreglo, fraseDeResueltos, fraseDeNuevos, fraseSinEvaluar, gravedades, prevision, texto } from './frases.js';

const uno = (n, singular, muchos) => (n === 1 ? singular : muchos);

// ---- Controles --------------------------------------------------------------

export const deControles = (s) => cuantosFallan(s);

export function entradaDeControles(s) {
  const f = fallan(s.report.data).length;
  const g = f ? gravedades(s) : null;
  return [g && [uno(f, 'Es ', 'Son '), g.frase, '.'].flat(9), fraseDeArreglo(s), fraseSinEvaluar(s)].filter((x) => x?.length);
}

// ---- Plan -------------------------------------------------------------------

/** «Adarve puede reparar 16 de los 19 fallos» o, al elegir, «Con 13 cambios quedaría en 88, B». */
export function dePlan(s) {
  const f = fallan(s.report.data).length;
  const auto = reparables(s).length;
  const p = prevision(s);
  if (!f) return ['No falla nada: no hay nada que reparar'];
  if (p.ids.length) {
    const con = ['Con ', cuantos(p.ids.length, 'cambio', 'cambios', controles({ estado: 'fail', grupo: 'elegidos' }))];
    return p.nota.scored ? [...con, ` quedaría en ${p.nota.value}, ${p.nota.grade}`].flat() : [...con, p.quedan ? uno(p.quedan, ' seguiría fallando 1', ` seguirían fallando ${num(p.quedan)}`) : ' no fallaría ninguno'].flat();
  }
  const todos = cifra(f, controles({ estado: 'fail' }), plural(f, 'control que falla', 'controles que fallan'));
  const ya = resueltos(s).length;
  if (!auto && ya === f) return f === 1 ? ['El único fallo parece ya resuelto'] : ['Los ', todos, ' fallos parecen ya resueltos'];
  if (!auto && ya) return [cifra(ya, controles({ estado: 'fail', grupo: 'resueltos' }), plural(ya, 'fallo que parece ya resuelto', 'fallos que parecen ya resueltos')), ' de los ', todos, uno(ya, ' fallos parece ya resuelto', ' fallos parecen ya resueltos')];
  if (!auto) return f === 1 ? ['El único fallo hay que arreglarlo sin Adarve'] : ['Adarve no puede reparar ninguno de los ', todos, ' fallos'];
  if (auto === f) return f === 1 ? ['Adarve puede reparar el único fallo'] : ['Adarve puede reparar los ', todos, ' fallos'];
  return ['Adarve puede reparar ', cifra(auto, controles({ estado: 'fail', grupo: 'reparables' }), plural(auto, 'fallo', 'fallos')), ' de los ', todos, ' fallos'];
}

/** Lo que quedaría sin arreglar con lo elegido, por el motivo: cada cifra lleva a su lista. */
export function loQueQueda(s) {
  const p = prevision(s);
  const f = fallan(s.report.data).filter((r) => !resueltos(s).includes(r.rule.id));
  const fuera = reparables(s).filter((x) => !p.ids.includes(x.id));
  const mano = f.filter((r) => !(r.rule.remediation?.actions?.length > 0)).length;
  const bloqueados = f.length - mano - reparables(s).length;
  const deOla = (n) => fuera.filter((x) => !x.remoto && x.ola === n).length;
  const remoto = fuera.filter((x) => x.remoto).length;
  const lista = (grupo) => controles({ estado: 'fail', grupo: `quedan,${grupo}` });
  const partes = [
    ...[1, 2, 3].map((n) => deOla(n) && [cifra(deOla(n), lista(`ola-${n}`), plural(deOla(n), 'fallo', 'fallos')), ` de la ola ${n}`]),
    remoto && [cifra(remoto, lista('remoto'), plural(remoto, 'fallo', 'fallos')), uno(remoto, ' que toca el acceso remoto', ' que tocan el acceso remoto')],
    bloqueados && [cifra(bloqueados, controles({ estado: 'fail', grupo: 'bloqueados' }), plural(bloqueados, 'fallo', 'fallos')), uno(bloqueados, ' que no se puede reparar aquí', ' que no se pueden reparar aquí')],
    mano && [cifra(mano, aManoEn(s), plural(mano, 'fallo', 'fallos')), ' que hay que arreglar a mano'],
  ].filter(Boolean);
  if (!p.quedan) return ['No quedaría ningún fallo.'];
  if (partes.length === 1) return [uno(p.quedan, 'Seguiría fallando ', 'Seguirían fallando '), partes[0], '.'].flat(9);
  return ['Seguirían fallando ', cifra(p.quedan, controles({ estado: 'fail', grupo: 'quedan' }), plural(p.quedan, 'fallo', 'fallos')), ': ', enumera(partes), '.'].flat(9);
}

export function entradaDePlan(s) {
  const p = prevision(s);
  const c = s.report.data.score;
  if (!fallan(s.report.data).length) return [fraseDeNuevos(s)].filter((x) => x.length);
  const tiene = p.hechos ? 'La última ronda dio' : 'Ahora tiene';
  if (!p.ids.length) return [[c.scored ? `${tiene} ${c.value}, ${c.grade}. ` : '', reparables(s).length ? 'Elige hasta dónde llegar o marca los cambios uno a uno.' : 'Cada ficha explica cómo se arregla.'].filter(Boolean), fraseDeResueltos(s, 'Además, '), fraseDeNuevos(s)].filter((x) => x.length);
  const g = p.gana;
  const de = c.scored && p.nota.scored ? [g > 0 ? `${tiene} ${c.value}, ${c.grade}: ${uno(g, 'sube 1 punto', `sube ${num(g)} puntos`)}${p.hechos ? ', contando lo que parece ya resuelto' : ''}.` : p.hechos ? `La última ronda dio ${c.value}, ${c.grade}.` : `Se queda en los ${c.value} que tiene ahora.`] : [];
  return [de, loQueQueda(s), fraseDeNuevos(s)].filter((x) => x.length);
}

// ---- Exposición ---------------------------------------------------------------

/** m: exposureModel. «Hay 2 riesgos críticos y cualquiera llega a 4 puertos»; sin riesgos, «Cualquiera llega a 4 de los 7 puertos». */
export function deExposicion(m) {
  const n = m.network.length;
  const abiertos = m.open.length;
  const graves = m.findings.filter((f) => severe(f.severity));
  const ver = (alcance) => href('exposicion', { alcance });
  const red = cifra(n, ver('red'), plural(n, 'puerto en la red', 'puertos en la red'));
  if (graves.length) {
    const todos = (sev) => graves.every((f) => f.severity === sev);
    const [u, v] = todos('critical') ? ['crítico', 'críticos'] : todos('high') ? ['alto', 'altos'] : ['grave', 'graves'];
    const hay = ['Hay ', aLapiz('e-graves', 'decide', cuantos(graves.length, `riesgo ${u}`, `riesgos ${v}`, href('exposicion', { riesgo: 'graves' })))];
    if (!n) return [...hay, ' y en la red no escucha ningún servicio'];
    if (abiertos) return [...hay, ' y cualquiera llega a ', ...cuantos(abiertos, 'puerto', 'puertos', ver('open'))];
    if (m.unknown.length) return [...hay, ' y no se sabe quién llega a ', ...cuantos(m.unknown.length, 'puerto', 'puertos', ver('unknown'))];
    return [...hay, ', pero ningún puerto abierto a cualquiera'];
  }
  let frase;
  if (!n) frase = ['En la red no escucha ningún servicio'];
  else if (abiertos && n === 1) frase = ['Cualquiera llega al único puerto de la red'];
  else if (abiertos === n) frase = ['Cualquiera llega a los ', red, ' puertos de la red'];
  else if (abiertos) frase = ['Cualquiera llega a ', cifra(abiertos, ver('open'), plural(abiertos, 'puerto', 'puertos')), ' de los ', red, ' puertos'];
  else if (m.unknown.length) frase = m.unknown.length === n ? [uno(n, 'No se sabe quién llega al único puerto de la red', ['No se sabe quién llega a los ', red, ' puertos'])].flat() : ['No se sabe quién llega a ', cifra(m.unknown.length, ver('unknown'), plural(m.unknown.length, 'puerto', 'puertos')), ' de los ', red, ' puertos'];
  else frase = n === 1 ? ['Al único puerto de la red no llega cualquiera'] : ['A ninguno de los ', red, ' puertos llega cualquiera'];
  return frase;
}

/** «Escuchan 7 puertos. Hay 3 riesgos: 2 críticos y 1 bajo. Adarve no puede limitar ninguno: se cambian en cada servicio.» */
export function entradaDeExposicion(m, firewall) {
  const n = m.findings.length;
  const aqui = m.fixable.length;
  const resto = n - aqui;
  const por = Object.keys(GRAVEDAD).map((sev) => ({ sev, n: m.findings.filter((f) => f.severity === sev).length })).filter((x) => x.n);
  const cuenta = !n ? ['No se ha encontrado ningún riesgo.'] : por.length === 1 ? [`Hay ${plural(n, 'riesgo', 'riesgos')}, ${uno(n, '', 'todos ')}de gravedad ${GRAVEDAD[por[0].sev][2]}.`]
    : ['Hay ', `${num(n)} riesgos: `, enumera(por.map((x) => `${num(x.n)} ${GRAVEDAD[x.sev][x.n === 1 ? 0 : 1]}`)), '.'].flat();
  const mando = !n ? [] : !aqui ? [uno(n, 'Adarve no lo puede limitar: se cambia en el propio servicio.', 'Adarve no puede limitar ninguno: se cambian en cada servicio.')]
    : !resto ? [uno(n, 'Adarve puede limitarlo a la red local.', 'Adarve puede limitarlos a la red local.')]
      : [`Adarve puede limitar ${num(aqui)} a la red local; ${uno(resto, 'el otro se cambia', `los otros ${num(resto)} se cambian`)} a mano.`];
  // El titular ya cuenta los puertos cuando no hay riesgos graves.
  const red = m.network.length;
  const escuchan = red && m.findings.some((f) => severe(f.severity)) ? [`En la red ${uno(red, 'escucha', 'escuchan')} `, cuantos(red, 'puerto', 'puertos', href('exposicion', { alcance: 'red' })), '.'].flat(9) : [];
  return [escuchan, cuenta, mando, [fraseDeFirewall(firewall)]].filter((x) => x.length);
}

/** Qué hace el firewall con lo que llega de la red. */
export function fraseDeFirewall(fw) {
  if (!fw) return 'No se ha podido leer el firewall: no se sabe qué puertos bloquea.';
  const n = fw.inbound_rules ?? 0;
  const reglas = uno(n, 'su única regla de entrada', `ninguna de sus ${num(n)} reglas de entrada`);
  const cierra = n ? `descarta lo que no permite ${reglas}` : 'descarta todo lo que llega de la red';
  const abre = n ? `deja pasar todo lo que no bloquea ${reglas}` : 'deja pasar todo: no tiene reglas de entrada';
  const perfiles = fw.profiles ?? [];
  if (!perfiles.length) return fw.input_policy ? `El firewall (${fw.source || 'iptables'}) ${fw.input_policy === 'accept' ? abre : cierra}.` : 'El firewall no tiene reglas de entrada: no bloquea nada.';
  // En Windows manda el perfil de la red a la que está conectado; sin ninguno activo, cuentan todos.
  const activos = perfiles.filter((p) => p.active);
  const en = (xs) => `${uno(xs.length, 'el perfil', 'los perfiles')} ${texto(enumera(xs.map((p) => p.name)))}`;
  const [off, abiertos, cerrados] = [(p) => !p.enabled, (p) => p.enabled && !p.block_inbound, (p) => p.enabled && p.block_inbound].map((f) => (activos.length ? activos : perfiles).filter(f));
  if (!off.length && !abiertos.length) return `El firewall, con ${en(cerrados)}, ${cierra}.`;
  if (!off.length && !cerrados.length) return `El firewall, con ${en(abiertos)}, ${abre}.`;
  if (!abiertos.length && !cerrados.length) return `El firewall está desactivado en ${en(off)}: no bloquea nada.`;
  return `El firewall ${texto(enumera([off.length && `está desactivado en ${en(off)}`, abiertos.length && `deja pasar lo que ninguna regla bloquea en ${en(abiertos)}`, cerrados.length && `descarta lo que ninguna regla permite en ${en(cerrados)}`].filter(Boolean)))}.`;
}

/** «30 puntos menos que hace 1 día.» */
export function cambioDeExposicion(m) {
  if (!m.delta) return 'Es la primera lectura guardada.';
  const d = m.delta.value;
  return d === 0 ? `Igual que ${m.delta.since}.` : `${plural(Math.abs(d), 'punto', 'puntos')} ${d > 0 ? 'más' : 'menos'} que ${m.delta.since}.`;
}

// ---- Historial ------------------------------------------------------------------

/** rondas: las que se pueden comparar, de la última a la primera; n: todas las guardadas. */
export function deHistorial(rondas, n) {
  if (!n) return ['Todavía no hay ninguna ronda guardada'];
  if (rondas.length < 2) return [rondas.length === 1 && n === 1 ? `Una ronda guardada, con ${plural(rondas[0].score.value, 'punto', 'puntos')}` : plural(n, 'ronda guardada', 'rondas guardadas')];
  const [hoy, antes] = [rondas[0].score.value, rondas[rondas.length - 1].score.value];
  if (hoy === antes) return [`${num(rondas.length)} rondas y los mismos ${plural(hoy, 'punto', 'puntos')}`];
  return [`De ${antes} a ${hoy} en ${num(rondas.length)} rondas`];
}

// ---- Excepciones ------------------------------------------------------------------

/** m: exceptionsModel; now, para escribir la fecha con el año solo si hace falta. */
export function deExcepciones(m, now) {
  const n = m.items.length;
  if (!n) return ['No hay ningún riesgo aceptado'];
  const caducadas = m.expired;
  const vivas = m.items.filter((e) => e.state !== 'expired');
  const primera = [...vivas].sort((x, y) => x.ends - y.ends)[0];
  if (caducadas && !vivas.length) return [aLapiz('x-caducadas', 'decide', uno(n, 'Ha caducado la única excepción', `Han caducado las ${num(n)} excepciones`))];
  const cabeza = n === caducadas ? [] : [vivas.length === 1 ? `1 riesgo aceptado hasta el ${fecha(primera.expires, now)}` : `${num(vivas.length)} riesgos aceptados; el primero caduca el ${fecha(primera.expires, now)}`];
  return caducadas ? [...cabeza, uno(vivas.length, ' y ', '. Además, '), aLapiz('x-caducadas', 'decide', uno(caducadas, '1 que ya ha caducado', `${num(caducadas)} que ya han caducado`))] : cabeza;
}
