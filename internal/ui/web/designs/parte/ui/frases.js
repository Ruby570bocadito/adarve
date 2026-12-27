// El parte: los datos de una ronda convertidos en frases.
//
// Una frase es una lista de trozos: texto suelto; una cifra {t, href, nombre},
// que lleva a la lista exacta que cuenta (sin href, una nota que no cuenta nada); o un pasaje {de, lapiz, clave}, que el
// lápiz subraya («decide») o tacha («hecho») y que, sin lápiz, es lo que se ha
// reescrito al elegir. Aquí no hay nada de aspecto: las frases se dibujan
// (prosa.js), se copian como texto y se prueban sin navegador.

import { clock, num, plural, time } from '../../../core/format.js';
import { isAuto, reach, severe, simulate } from '../../../core/model.js';
import { href } from '../../../core/router.js';
import { exceptionsModel, model, previous, rounds } from '../../../core/select.js';
import { resueltos, elegidos, nuevos, reparables } from './eleccion.js';

const uno = (n, singular, muchos) => (n === 1 ? singular : muchos);

/** Una cifra enlazada. nombre es lo que oye quien no ve la frase alrededor. */
export const cifra = (n, enlace, nombre) => ({ t: typeof n === 'number' ? num(n) : n, href: enlace, nombre });

/** «19 controles», con la cifra enlazada. */
export const cuantos = (n, singular, muchos, enlace) => [cifra(n, enlace, plural(n, singular, muchos)), ` ${uno(n, singular, muchos)}`];

export const aLapiz = (clave, lapiz, ...de) => ({ clave, lapiz, de: de.flat(9) });

/** Una enumeración de frases: «a», «a y b», «a, b y c». */
export function enumera(partes) {
  return partes.flatMap((p, i) => [i === 0 ? '' : i === partes.length - 1 ? ' y ' : ', ', ...[p].flat(9)]).filter((x) => x !== '');
}

/** La frase como texto corrido. */
export const texto = (trozos) => [trozos].flat(9).map((x) => (typeof x === 'string' ? x : x?.de ? texto(x.de) : x?.t ?? '')).join('');

// ---- Fechas dentro de una frase -------------------------------------------

const DIA = 86_400_000;
const medianoche = (t) => new Date(t).setHours(0, 0, 0, 0);
const diaMes = new Intl.DateTimeFormat('es-ES', { day: 'numeric', month: 'long' });
const diaMesAno = new Intl.DateTimeFormat('es-ES', { day: 'numeric', month: 'long', year: 'numeric' });
const diasDesde = (t, now) => Math.round((medianoche(now) - medianoche(time(t))) / DIA);

/** «21 de diciembre», con el año si no es el actual. */
export const fecha = (t, now) => (new Date(time(t)).getFullYear() === new Date(now).getFullYear() ? diaMes : diaMesAno).format(time(t));

/** «hoy», «ayer» o «21 de diciembre». */
export function dia(t, now) {
  const d = diasDesde(t, now);
  return d === 0 ? 'hoy' : d === 1 ? 'ayer' : fecha(t, now);
}

/** «de hoy», «de ayer», «del 21 de diciembre». */
export const deDia = (t, now) => (diasDesde(t, now) < 2 ? `de ${dia(t, now)}` : `del ${dia(t, now)}`);
export const aLas = (t) => `${new Date(Date.parse(t)).getHours() === 1 ? 'a la' : 'a las'} ${clock(t)}`;

/** Cuál es la ronda con la que se compara: «de hace 3 horas», «de ayer», «del 3 de octubre». */
function deCuando(t, now) {
  const ms = now - Date.parse(t);
  const d = diasDesde(t, now);
  if (ms < 60_000) return 'de hace un momento';
  if (ms < 3_600_000) return `de hace ${plural(Math.floor(ms / 60_000), 'minuto', 'minutos')}`;
  if (d === 0) return `de hace ${plural(Math.floor(ms / 3_600_000), 'hora', 'horas')}`;
  if (d === 1) return 'de ayer';
  if (d === 2) return 'de anteayer';
  return d < 30 ? `de hace ${d} días` : `del ${fecha(t, now)}`;
}

// ---- La red ----------------------------------------------------------------

const adjetivo = (hallazgos) => {
  const todos = (sev) => hallazgos.every((f) => f.severity === sev);
  return todos('critical') ? ['crítico', 'críticos'] : todos('high') ? ['alto', 'altos'] : ['grave', 'graves'];
};

/** Los riesgos críticos y altos de la red: «2 riesgos críticos». */
function riesgos(surface) {
  const graves = (surface?.findings ?? []).filter((f) => severe(f.severity));
  const [u, m] = adjetivo(graves);
  return { n: graves.length, frase: cuantos(graves.length, `riesgo ${u}`, `riesgos ${m}`, href('exposicion', { riesgo: 'graves' })) };
}

const enRed = (surface) => (surface?.ports ?? []).filter((p) => p.scope === 'network' && !p.ephemeral);

/** «En la red escuchan 7 puertos y a 4 llega cualquiera.» */
export function fraseDeRed(surface) {
  const red = enRed(surface);
  if (!red.length) return ['En la red no escucha ningún servicio.'];
  const n = (k) => red.filter((p) => reach(p) === k).length;
  const ver = (k) => href('exposicion', { alcance: k });
  const abiertos = n('open');
  const dudosos = n('unknown');
  const todos = [`En la red ${uno(red.length, 'escucha', 'escuchan')} `, cuantos(red.length, 'puerto', 'puertos', ver('red'))];
  const cola = dudosos ? [uno(red.length, ', y no se sabe quién llega', dudosos === red.length ? ', y no se sabe quién llega a ellos' : ['; de ', cifra(dudosos, ver('unknown'), plural(dudosos, 'puerto sin comprobar', 'puertos sin comprobar')), ' no se sabe quién llega'])] : [];
  const sabidos = red.length - dudosos;
  if (!sabidos) return [todos, cola, '.'].flat(9);
  if (red.length === 1) {
    return [todos, abiertos ? ' y llega cualquiera.' : n('limited') ? ' y solo llegan algunas redes.' : ', pero el firewall no deja llegar a nadie.'].flat(9);
  }
  if (!abiertos) return [todos, dudosos ? cola : ', pero a ninguno llega cualquiera', '.'].flat(9);
  if (abiertos === red.length) return [todos, ' y a ', cifra(`los ${num(abiertos)}`, ver('open'), `${num(abiertos)} puertos a los que llega cualquiera`), ' llega cualquiera.'].flat(9);
  return [todos, ' y a ', cifra(abiertos, ver('open'), plural(abiertos, 'puerto al que llega cualquiera', 'puertos a los que llega cualquiera')), ' llega cualquiera', cola, '.'].flat(9);
}

// ---- El estado -------------------------------------------------------------

export const fallan = (report) => report.results.filter((r) => r.status === 'fail');
export const controles = (params) => href('controles', params);

/** El titular de Resumen: qué pasa ahora. */
export function titular(s) {
  const report = s.report.data;
  const f = fallan(report);
  const graves = f.filter((r) => severe(r.rule.severity)).length;
  const red = riesgos(s.surface.data);
  const c = report.score;
  const enLaRed = () => ['hay ', aLapiz('red', 'decide', red.frase, ' en la red')];
  if (!f.length) {
    const cumple = !(c.passed + c.failed) ? 'No se ha podido evaluar ningún control' : c.skipped || c.errors ? 'Se cumple todo lo que se ha podido evaluar' : 'Se cumplen todos los controles evaluados';
    return red.n ? [cumple, ', pero ', ...enLaRed()] : [cumple];
  }
  const cabeza = [uno(f.length, 'Falla ', 'Fallan '), cuantos(f.length, 'control', 'controles', controles({ estado: 'fail' }))];
  if (red.n) return [...cabeza, ' y ', ...enLaRed()].flat();
  const ver = controles({ estado: 'fail', grupo: 'graves' });
  if (!graves) return [...cabeza, uno(f.length, ', y no es grave', ', ninguno grave')].flat();
  if (f.length === 1) return [...cabeza, ', y ', aLapiz('graves', 'decide', 'es grave')].flat();
  return [...cabeza, graves === f.length ? ', ' : ' y ', aLapiz('graves', 'decide', graves === f.length ? ['los ', cifra(graves, ver, plural(graves, 'grave', 'graves')), ' graves'] : [cifra(graves, ver, plural(graves, 'control grave', 'controles graves')), uno(graves, ' es grave', ' son graves')])].flat(2);
}

/** «Son 5 puntos más que en la ronda de ayer: se han arreglado 2 controles y no ha empeorado ninguno.» */
export function fraseDeCambio(s) {
  const report = s.report.data;
  const esta = rounds(s).find((r) => r.id === s.reportId);
  const antes = previous(s, esta);
  if (!antes) return ['Es la primera ronda guardada', rounds(s).length > 1 && rounds(s)[rounds(s).length - 1].id !== esta?.id ? ' con este perfil' : '', ', así que no hay con qué comparar.'].filter(Boolean);
  const ver = href('historial', { de: antes.id, a: esta.id });
  const out = [];
  const igual = report.changes && !(report.changes.fixed ?? []).length && !(report.changes.regressions ?? []).length;
  if (igual && report.score.value === antes.score.value && report.score.scored === antes.score.scored) return [`Nada ha cambiado desde la ronda ${deCuando(antes.finished_at, s.now)}.`];
  if (report.score.scored && antes.score.scored) {
    const d = report.score.value - antes.score.value;
    const n = Math.abs(d);
    out.push(d === 0 ? 'Son los mismos puntos' : [uno(n, 'Es ', 'Son '), cifra(n, ver, plural(n, 'punto', 'puntos')), ` ${uno(n, 'punto', 'puntos')} ${d > 0 ? 'más' : 'menos'}`], ` que en la ronda ${deCuando(antes.finished_at, s.now)}`);
  } else {
    out.push(`La ronda anterior es ${deCuando(antes.finished_at, s.now)}`);
  }
  const c = report.changes;
  if (!c) return [...out, '.'].flat();
  const bien = (c.fixed ?? []).length;
  const mal = (c.regressions ?? []).length;
  const arreglados = () => [uno(bien, 'se ha arreglado ', 'se han arreglado '), cuantos(bien, 'control', 'controles', ver)];
  out.push(': ');
  if (!bien && !mal) out.push('ningún control se ha arreglado ni ha empeorado');
  else if (!mal) out.push(arreglados(), ' y no ha empeorado ninguno');
  else if (!bien) out.push(uno(mal, 'ha empeorado ', 'han empeorado '), cuantos(mal, 'control', 'controles', ver), ' y no se ha arreglado ninguno');
  else out.push(arreglados(), uno(mal, ' y ha empeorado ', ' y han empeorado '), cifra(mal, ver, plural(mal, 'control ha empeorado', 'controles han empeorado')));
  return [...out, '.'].flat(3);
}

/** Cada gravedad en singular, en plural y como «de gravedad…». */
export const GRAVEDAD = { critical: ['crítico', 'críticos', 'crítica'], high: ['alto', 'altos', 'alta'], medium: ['medio', 'medios', 'media'], low: ['bajo', 'bajos', 'baja'], info: ['informativo', 'informativos', 'informativa'] };

/** «Fallan 19 de los 59 controles evaluados». Es también el titular de Controles. */
export function cuantosFallan(s) {
  const report = s.report.data;
  const f = fallan(report).length;
  const n = report.score.passed + report.score.failed;
  const evaluados = cifra(n, controles({ estado: 'todos', grupo: 'evaluados' }), `${num(n)} controles evaluados`);
  if (!n) return ['No se ha podido evaluar ningún control'];
  if (!f) return n === 1 ? ['Se cumple el único control evaluado'] : ['Se cumplen los ', evaluados, ' controles evaluados'];
  if (f === n) return n === 1 ? ['Falla el único control evaluado'] : ['Fallan los ', cifra(n, controles({ estado: 'fail' }), `${num(n)} controles que fallan`), ' controles evaluados'];
  return [uno(f, 'Falla ', 'Fallan '), cifra(f, controles({ estado: 'fail' }), plural(f, 'control que falla', 'controles que fallan')), ' de los ', evaluados, ' controles evaluados'];
}

/** «3 altos, 11 medios y 5 bajos»; si todos son iguales, «todos de gravedad media». */
export function gravedades(s) {
  const f = fallan(s.report.data);
  const por = Object.keys(GRAVEDAD).map((sev) => ({ sev, n: f.filter((r) => r.rule.severity === sev).length })).filter((x) => x.n);
  if (por.length === 1) return { iguales: true, frase: [`${uno(f.length, '', 'todos ')}de gravedad ${GRAVEDAD[por[0].sev][2]}`] };
  return { iguales: false, frase: enumera(por.map((x) => cuantos(x.n, GRAVEDAD[x.sev][0], GRAVEDAD[x.sev][1], controles({ estado: 'fail', sev: x.sev })))) };
}

/** «Fallan 19 de los 59 controles evaluados: 3 altos, 11 medios y 5 bajos.» */
export function fraseDeFallos(s) {
  const { passed, failed } = s.report.data.score;
  if (!(passed + failed)) return [...cuantosFallan(s), ', así que no hay puntuación.'];
  if (!fallan(s.report.data).length) return [...cuantosFallan(s), '.'];
  const g = gravedades(s);
  return [cuantosFallan(s), g.iguales ? ', ' : ': ', g.frase, '.'].flat(9);
}

/** Los que se arreglan a mano, sin los que parecen ya resueltos. */
export const aManoEn = (s) => controles(resueltos(s).length ? { estado: 'fail', grupo: 'mano' } : { estado: 'fail', arreglo: 'manual' });

/** «De ellos, 13 parecen ya resueltos: la próxima ronda lo dirá.» Vacía si no se ha resuelto nada desde la última. */
export function fraseDeResueltos(s, principio = 'De ellos, ') {
  const ya = resueltos(s).length;
  return ya ? [principio, cifra(ya, controles({ estado: 'fail', grupo: 'resueltos' }), plural(ya, 'control que parece ya resuelto', 'controles que parecen ya resueltos')), uno(ya, ' parece ya resuelto', ' parecen ya resueltos'), ': la próxima ronda lo dirá.'] : [];
}

/** «Ahora fallan 2 controles más que en la ronda: otra los contará.» Vacía si no hay ninguno. */
export function fraseDeNuevos(s) {
  const n = nuevos(s).length;
  return n ? [uno(n, 'Ahora falla ', 'Ahora fallan '), ...cuantos(n, 'control', 'controles', controles({ estado: 'todos', grupo: 'nuevos' })), uno(n, ' más que en la ronda: otra lo contará.', ' más que en la ronda: otra los contará.')] : [];
}

/**
 * «Adarve puede reparar 16; los otros 3 hay que arreglarlos a mano.» Con el
 * plan leído, también los que tienen arreglo pero no en este equipo y los que
 * parecen resueltos después de la ronda.
 */
export function fraseDeArreglo(s) {
  const ya = resueltos(s);
  const todos = fallan(s.report.data);
  const f = todos.filter((r) => !ya.includes(r.rule.id));
  if (!ya.length) return arreglo(s, f);
  if (!f.length) return todos.length === 1 ? ['Parece ya resuelto: la próxima ronda lo dirá.'] : ['Parecen ya resueltos ', cifra(`los ${num(ya.length)}`, controles({ estado: 'fail', grupo: 'resueltos' }), `${num(ya.length)} controles que parecen ya resueltos`), ': la próxima ronda lo dirá.'];
  const resto = f.length > 1 ? ['De los demás, ', ...arreglo(s, f)]
    : reparables(s).length ? ['Adarve puede reparar el otro.'] : isAuto(f[0].rule) ? ['El otro no se puede reparar en este equipo.'] : ['El otro hay que arreglarlo a mano.'];
  return [...fraseDeResueltos(s), ' ', ...resto];
}

/** Quién arregla los fallos f: Adarve, nadie en este equipo o alguien a mano. */
function arreglo(s, f) {
  const conArreglo = f.filter((r) => isAuto(r.rule)).length;
  const auto = reparables(s).length;
  const no = conArreglo - auto;
  const mano = f.length - conArreglo;
  if (!f.length) return [];
  const deAdarve = cifra(auto, controles(no || resueltos(s).length ? { estado: 'fail', grupo: 'reparables' } : { estado: 'fail', arreglo: 'auto' }), plural(auto, 'control que Adarve puede reparar', 'controles que Adarve puede reparar'));
  const aMano = (t) => cifra(t, aManoEn(s), plural(mano, 'control que hay que arreglar a mano', 'controles que hay que arreglar a mano'));
  const noAqui = (t) => cifra(t, controles({ estado: 'fail', grupo: 'bloqueados' }), plural(no, 'control que no se puede reparar en este equipo', 'controles que no se pueden reparar en este equipo'));
  const losOtrosAMano = mano === 1 ? [aMano('el otro'), ' hay que arreglarlo a mano.'] : ['los otros ', aMano(mano), ' hay que arreglarlos a mano.'];
  if (!no && !auto) return uno(f.length, ['Adarve no puede repararlo: hay que arreglarlo a mano.'], ['Adarve no puede reparar ninguno: hay que arreglarlos a mano.']);
  if (!no && !mano) return f.length === 1 ? ['Adarve puede repararlo.'] : ['Adarve puede reparar los ', deAdarve, '.'];
  if (!no) return ['Adarve puede reparar ', deAdarve, '; ', ...losOtrosAMano];
  if (!auto && !mano) return uno(f.length, ['Adarve no puede repararlo en este equipo.'], ['Adarve no puede reparar ninguno en este equipo.']);
  if (!auto) return ['Adarve no puede reparar ', noAqui(no), ' en este equipo; ', ...losOtrosAMano];
  if (!mano) return ['Adarve puede reparar ', deAdarve, '; ', ...(no === 1 ? [noAqui('el otro'), ' no se puede reparar en este equipo.'] : ['los otros ', noAqui(no), ' no se pueden reparar en este equipo.'])];
  return ['Adarve puede reparar ', deAdarve, '; ', noAqui(no), uno(no, ' no se puede', ' no se pueden'), ' reparar en este equipo y ', aMano(mano), uno(mano, ' hay que arreglarlo a mano.', ' hay que arreglarlos a mano.')];
}

/** Lo que no se ha podido mirar. Vacía si se ha mirado todo. */
/** Sin privilegios, la causa la da el aviso de arriba; en la copia, que no lo lleva, va en la frase. */
export function fraseSinEvaluar(s, copia = false) {
  const { skipped = 0, errors = 0 } = s.report.data.score;
  const out = [];
  const conAviso = s.state.data && !s.state.data.is_admin;
  const causa = !conAviso ? ': la puntuación es parcial.' : copia ? ' por falta de privilegios: la puntuación es parcial.' : '.';
  if (skipped) out.push(cuantos(skipped, 'control se ha quedado', 'controles se han quedado', controles({ estado: 'skipped' })), ` sin evaluar${causa}`);
  if (errors) out.push(skipped ? ' ' : '', 'En ', cuantos(errors, 'control', 'controles', controles({ estado: 'error' })), ' ha habido un error al leer.');
  return out.flat().filter((x) => x !== '');
}

function fraseDeAceptados(s) {
  const n = s.report.data.score.exceptions ?? 0;
  return n ? ['Hay ', cuantos(n, 'riesgo aceptado', 'riesgos aceptados', controles({ estado: 'exception' })), uno(n, ', que no cuenta.', ', que no cuentan.')].flat() : [];
}

/**
 * El cuerpo del parte: una frase detrás de otra. Con algo elegido, la de lo que
 * se puede reparar pasa a decir en qué quedaría; en la copia, eso va aparte.
 */
export function cuerpo(s, copia = false) {
  const elegido = copia ? [] : fraseDeLoElegido(s);
  const red = s.surface.data ? fraseDeRed(s.surface.data) : copia ? ['La red no se ha podido leer todavía.'] : []; // en pantalla, su propio bloque dice qué pasa
  return [fraseDeCambio(s), fraseDeFallos(s), elegido.length ? [{ de: elegido }] : fraseDeArreglo(s), fraseDeNuevos(s), red, fraseSinEvaluar(s, copia), fraseDeAceptados(s)].filter((f) => f.length);
}

// ---- Lo que hay que decidir ------------------------------------------------

const OLAS = {
  1: ['cambio que no debería notarse', 'cambios que no deberían notarse'],
  2: ['cambio que puede afectar a algún programa', 'cambios que pueden afectar a algún programa'],
  3: ['cambio que conviene probar antes en otro equipo', 'cambios que conviene probar antes en otro equipo'],
};

/**
 * Cada decisión pendiente. Las que se toman aquí llevan ids y cómo quedaría la
 * nota sumándolas en orden; las demás llevan a donde se resuelven.
 */
export function decisiones(s) {
  const report = s.report.data;
  const m = model(s);
  const todos = reparables(s);
  const si = new Set(elegidos(s));
  const ya = resueltos(s);
  const hasta = [...ya]; // al aplicar se hace otra ronda, y ahí cuentan
  const out = [];
  const elegible = (id, de, [u, v], enlace) => {
    if (!de.length) return;
    const ids = de.map((x) => x.id);
    const puestos = ids.filter((x) => si.has(x)).length;
    const faltan = ids.length - puestos;
    hasta.push(...ids);
    out.push({
      id, ids, n: ids.length, puestos, hecho: !faltan, nota: simulate(report, hasta, m),
      frase: faltan && puestos ? [cifra(faltan, enlace.replace('grupo=', 'grupo=quedan,'), plural(faltan, u, v)), ` de ${num(ids.length)} ${v}`] : cuantos(ids.length, u, v, enlace),
    });
  };
  for (const n of [1, 2, 3]) elegible(`ola-${n}`, todos.filter((x) => !x.remoto && x.ola === n), OLAS[n], controles({ estado: 'fail', grupo: `ola-${n}` }));
  elegible('remoto', todos.filter((x) => x.remoto), ['cambio que puede cortar el acceso remoto', 'cambios que pueden cortar el acceso remoto'], controles({ estado: 'fail', grupo: 'remoto' }));

  const aparte = (id, n, singular, muchos, enlace, accion) => n > 0 && out.push({ id, n, hecho: false, href: enlace, accion, frase: cuantos(n, singular, muchos, enlace) });
  const red = riesgos(s.surface.data);
  if (red.n) out.push({ id: 'red', n: red.n, hecho: false, href: href('exposicion', { riesgo: 'graves' }), accion: 'Ver los puertos', frase: [...red.frase, ' en la red'] });
  else aparte('red', s.surface.data?.findings?.length ?? 0, 'riesgo en la red, y no es grave', 'riesgos en la red, ninguno grave', href('exposicion', { riesgo: 'todos' }), 'Ver los puertos');
  // Lo que parece resuelto no está en la lista: no hay nada que decidir.
  const f = fallan(report).filter((r) => !ya.includes(r.rule.id));
  const mano = f.filter((r) => !isAuto(r.rule)).length;
  aparte('mano', mano, 'fallo que hay que arreglar a mano', 'fallos que hay que arreglar a mano', aManoEn(s), 'Ver cómo');
  aparte('bloqueados', f.length - mano - todos.length, 'fallo que Adarve no puede reparar en este equipo', 'fallos que Adarve no puede reparar en este equipo', controles({ estado: 'fail', grupo: 'bloqueados' }), 'Ver por qué');
  aparte('revisar', report.score.manual ?? 0, 'control que se revisa a mano', 'controles que se revisan a mano', controles({ estado: 'manual' }), 'Revisar');
  const ex = exceptionsModel(s);
  aparte('caducadas', ex.expired, 'excepción caducada', 'excepciones caducadas', href('excepciones'), 'Renovar o retirar');
  aparte('caducan', ex.soon, 'excepción que caduca en menos de 15 días', 'excepciones que caducan en menos de 15 días', href('excepciones'), 'Ver cuándo');
  return out;
}

/** Lo que se dice cuando no hay nada que decidir, sin prometer más de lo que se ha podido mirar. */
export function sinDecisiones(s) {
  const c = s.report.data.score;
  if (!(c.passed + c.failed)) return 'No se ha evaluado ningún control: todavía no se sabe qué hay que decidir.';
  return s.surface.data ? 'Nada: no queda ninguna decisión pendiente.' : 'En los controles, nada. La red todavía no se ha leído.';
}

/** En qué quedaría el equipo con lo elegido, y cuántos seguirían fallando. */
export function prevision(s) {
  const ids = elegidos(s);
  const ya = ids.length ? resueltos(s) : [];
  const nota = simulate(s.report.data, [...ids, ...ya], model(s));
  return { ids, nota, hechos: resueltos(s).length, quedan: fallan(s.report.data).length - ids.length - ya.length, remoto: reparables(s).some((x) => x.remoto && ids.includes(x.id)), gana: nota.value - s.report.data.score.value };
}

/**
 * Con algo elegido, el parte deja de decir qué se puede reparar y dice en qué
 * quedaría: «Con los 13 cambios elegidos quedaría en 88, B, con 6 fallos.»
 */
export function fraseDeLoElegido(s) {
  const p = prevision(s);
  const n = p.ids.length;
  if (!n) return [];
  const lista = controles({ estado: 'fail', grupo: 'elegidos' });
  const ya = fraseDeResueltos(s);
  return [ya, ya.length ? ' ' : '',
    n === 1 ? ['Con ', cifra('el cambio', lista, '1 cambio elegido'), ' elegido'] : ['Con los ', cifra(n, lista, `${num(n)} cambios elegidos`), ' cambios elegidos'],
    p.nota.scored ? [' quedaría en ', { t: `${p.nota.value}, ${p.nota.grade}` }, ','] : ' quedaría',
    p.quedan ? [' con ', cuantos(p.quedan, 'fallo', 'fallos', controles({ estado: 'fail', grupo: 'quedan' }))] : ' sin fallos', '.'].flat(9).filter(Boolean);
}

/** «Con 13 cambios quedaría en…»: la nota va detrás, como el total de una cuenta. */
export function fraseDePrevision(s) {
  const n = elegidos(s).length;
  if (n) return ['Con ', ...cuantos(n, 'cambio', 'cambios', controles({ estado: 'fail', grupo: 'elegidos' })), ' quedaría en'];
  return [reparables(s).length ? 'Sin elegir nada se queda en' : 'Se queda en'];
}

// ---- Para copiar -----------------------------------------------------------

const GRAVE = { critical: 'Crítico', high: 'Alto', medium: 'Medio', low: 'Bajo', info: 'Info' };

/** El relevo en texto plano, para pegar en un correo o en un tique. */
export function relevo(s, prioridades) {
  const st = s.state.data;
  const report = s.report.data;
  const c = report.score;
  const out = [];
  out.push(`Parte de ${st.hostname}: ${texto(titular(s)).replace(/^./, (x) => x.toLowerCase())}`);
  out.push(`${st.system}. Ronda ${deDia(report.finished_at, s.now)} ${aLas(report.finished_at)}, perfil ${report.profile?.name ?? st.profile}.`, '');
  out.push([c.scored ? `Puntuación: ${c.value} de 100, nota ${c.grade}.` : 'Sin puntuación.', ...cuerpo(s, true).map(texto)].join(' '), '');
  const d = decisiones(s);
  const pendiente = d.filter((x) => !x.hecho);
  const hecho = d.filter((x) => x.hecho);
  if (pendiente.length) out.push('Por decidir', ...pendiente.map((x) => `- ${texto(x.frase)}${x.nota?.scored ? ` (quedaría en ${x.nota.value}, ${x.nota.grade})` : ''}`), '');
  const elegido = texto(fraseDeLoElegido(s));
  if (elegido) out.push('Elegido, sin aplicar todavía', ...hecho.map((x) => `- ${texto(x.frase)}`), elegido, '');
  if (prioridades.length) out.push('Lo que más pesa', ...prioridades.map((p, i) => `${i + 1}. ${GRAVE[p.severity] ?? p.severity}: ${p.title} (${p.kind === 'exposure' ? p.subject : p.id})`), '');
  if (!d.length) out.push('Por decidir', sinDecisiones(s), '');
  return out.join('\n').trim() + '\n';
}
