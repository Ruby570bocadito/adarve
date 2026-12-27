// Las frases del parte: que estén bien escritas y que cada cifra enlazada sea
// exactamente el número de filas de la lista a la que lleva.
// Los datos los prepara scripts/demo (TestPage) en ADARVE_DEMO.

import assert from 'node:assert/strict';
import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { test as prueba } from 'node:test';

import { parse } from '../web/core/router.js';
import { controlsModel, exceptionsModel, exposureModel, historyModel, overviewModel } from '../web/core/select.js';
import { reach, severe } from '../web/core/model.js';
import { elegidos, nuevos, reparables, resueltos } from '../web/designs/parte/ui/eleccion.js';
import { conGrupo } from '../web/designs/parte/ui/grupos.js';
import { registro } from '../web/designs/parte/ui/puertas.js';
import * as F from '../web/designs/parte/ui/frases.js';
import * as T from '../web/designs/parte/ui/titulares.js';

const DATOS = process.env.ADARVE_DEMO;
const test = (nombre, fn) => prueba(nombre, { skip: DATOS ? false : 'los prepara go test ./scripts/demo' }, fn);

const leer = (host, nombre) => {
  const f = join(DATOS, host, `${nombre}.json`);
  return existsSync(f) ? JSON.parse(readFileSync(f, 'utf8')) : null;
};
// El parte se lee un rato después de la última ronda, sea cuando sea.
const NOW = DATOS ? Math.max(...leer('web-01', 'reports').map((r) => Date.parse(r.finished_at))) + 4 * 60_000 : 0;
const listo = (data) => ({ status: data === null ? 'idle' : 'ready', data, error: '', at: 0 });

function estado(host, cambia = () => {}) {
  const reports = (leer(host, 'reports') ?? []).sort((a, b) => Date.parse(b.finished_at) - Date.parse(a.finished_at));
  const s = {
    now: NOW, route: { view: 'resumen', params: {} }, offline: '', viewing: '', details: {}, choice: { wave: 0, remote: false, set: {} }, job: null, dialog: null, notice: null, announce: '', menu: false, ui: {},
    state: listo(leer(host, 'state')), reports: listo(reports), report: listo(leer(host, 'report')), plan: listo(null), surface: listo(leer(host, 'surface')), changes: listo(leer(host, 'changes')),
    exceptions: listo(leer(host, 'exceptions')), schedule: listo(leer(host, 'schedule')), compare: { ...listo(null), key: '' }, reportId: reports[0]?.id ?? '',
  };
  cambia(s);
  return s;
}
const con = (s, params, view = 'controles') => ({ ...s, route: { view, params } });
const elige = (s, choice) => ({ ...s, ui: { ...s.ui, elegida: s.reportId }, choice: { wave: 0, remote: false, set: {}, ...choice } });

// ---- Que se lea bien -----------------------------------------------------------

const NUMERO = /^(\d[\d.]*|una?|el otro|los \d+)$/;
/** Todo lo que no puede aparecer en una frase. */
function correcta(t, donde) {
  assert.ok(t.trim().length > 0, `${donde}: vacía`);
  assert.doesNotMatch(t, /undefined|NaN|null|\[object|Infinity/, `${donde}: ${t}`);
  assert.doesNotMatch(t, /  | [,.;:]|\.\.|,,|:\.|, \./, `${donde}: espacios o signos sueltos en «${t}»`);
  assert.doesNotMatch(t, /(^|\s)-\d/, `${donde}: número negativo en «${t}»`);
  // Concordancia: 1 con singular, lo demás con plural.
  for (const [, n, palabra] of t.matchAll(/(?:^|[\s(])(\d[\d.]*) (control|controles|cambio|cambios|punto|puntos|puerto|puertos|riesgo|riesgos|fallo|fallos|ronda|rondas|excepción|excepciones|día|días|hora|horas|minuto|minutos|altos?|medios?|bajos?|críticos?|informativos?)(?=[\s,.;:)]|$)/g)) {
    const plural = /s$/.test(palabra);
    assert.equal(plural, n !== '1', `${donde}: «${n} ${palabra}» en «${t}»`);
  }
  assert.doesNotMatch(t, /\b(Fallan|Seguirían fallando|siguen fallando|escuchan) 1\b/, `${donde}: verbo en plural con 1 en «${t}»`);
  assert.doesNotMatch(t, /\b(Falla|Seguiría fallando|sigue fallando|escucha) (\d{2,}|[2-9])\b/, `${donde}: verbo en singular con varios en «${t}»`);
  assert.doesNotMatch(t, /\b[Ll]os 1\b/, `${donde}: «los 1» en «${t}»`);
  assert.doesNotMatch(t, /\b0 /, `${donde}: un cero escrito como cifra en «${t}»`);
}

const cifras = (trozos) => [trozos].flat(9).flatMap((x) => (x?.de ? cifras(x.de) : x?.href ? [x] : []));

/** El número que dice una cifra: «19», «los 4», «el otro», «es grave» (uno). */
const valor = (t) => (/(\d[\d.]*)/.test(t) ? Number(t.match(/(\d[\d.]*)/)[1].replace(/\./g, '')) : 1);

/** Abre la dirección de la cifra y cuenta lo que hay al otro lado. */
function cuentaDe(s, enlace) {
  const { view, params } = parse(enlace);
  const t = con(s, params, view);
  if (view === 'controles') return conGrupo(controlsModel(t), t).rows.length;
  if (view === 'exposicion') {
    const r = registro(exposureModel(t), params);
    return params.riesgo ? r.riesgos.length : r.puertas.length;
  }
  if (view === 'historial') return 'comparación';
  return 'otra pantalla';
}

function exactas(s, frase, donde) {
  for (const c of cifras(frase)) {
    const hay = cuentaDe(s, c.href);
    if (typeof hay === 'number') assert.equal(valor(String(c.t)), hay, `${donde}: «${F.texto(frase)}» dice ${c.t} y ${c.href} enseña ${hay}`);
    assert.ok(c.nombre, `${donde}: la cifra ${c.t} no tiene nombre para quien no ve la frase`);
  }
}

/** Todas las frases que puede escribir el parte con estos datos. */
function todas(s) {
  const out = { titular: F.titular(s), previsión: F.fraseDePrevision(s), elegido: F.fraseDeLoElegido(s), 'titular de controles': T.deControles(s), 'titular del plan': T.dePlan(s) };
  if (!out.elegido.length) delete out.elegido;
  F.cuerpo(s, true).forEach((f, i) => (out[`cuerpo ${i + 1}`] = f));
  F.cuerpo(s).forEach((f, i) => (out[`en pantalla ${i + 1}`] = f));
  F.decisiones(s).forEach((d) => (out[`decisión ${d.id}`] = d.frase));
  T.entradaDeControles(s).forEach((f, i) => (out[`entradilla de controles ${i + 1}`] = f));
  T.entradaDePlan(s).forEach((f, i) => (out[`entradilla del plan ${i + 1}`] = f));
  const m = s.surface.data && exposureModel(s);
  if (m) {
    out['titular de exposición'] = T.deExposicion(m);
    T.entradaDeExposicion(m, s.surface.data.firewall).forEach((f, i) => (out[`entradilla de exposición ${i + 1}`] = f));
    out['cambio de exposición'] = [T.cambioDeExposicion(m)];
  }
  out['titular del historial'] = T.deHistorial(historyModel(s).comparable, historyModel(s).rounds.length);
  out['titular de excepciones'] = T.deExcepciones(exceptionsModel(s), s.now);
  return out;
}

function repasa(s, donde) {
  const f = todas(s);
  for (const [k, frase] of Object.entries(f)) {
    correcta(F.texto(frase), `${donde}, ${k}`);
    exactas(s, frase, `${donde}, ${k}`);
  }
  const parte = F.relevo(s, overviewModel(s).priorities);
  for (const linea of parte.split('\n').filter(Boolean)) correcta(linea.replace(/^(- |\d\. )/, ''), `${donde}, el parte copiado`);
  assert.doesNotMatch(parte, /<|\u00a0/, `${donde}: el parte copiado es texto plano`);
  return Object.fromEntries(Object.entries(f).map(([k, x]) => [k, F.texto(x)]));
}

// ---- Los equipos de muestra ------------------------------------------------------

test('web-01: el parte, tal como se lee', () => {
  const s = estado('web-01');
  const t = repasa(s, 'web-01');
  assert.equal(t.titular, 'Fallan 19 controles y hay 2 riesgos críticos en la red');
  assert.equal(t['cuerpo 2'], 'Fallan 19 de los 59 controles evaluados: 3 altos, 11 medios y 5 bajos.');
  assert.equal(t['cuerpo 3'], 'Adarve puede reparar 16; los otros 3 hay que arreglarlos a mano.');
  assert.equal(t['cuerpo 4'], 'En la red escuchan 7 puertos y a 4 llega cualquiera.');
  assert.equal(t['titular del plan'], 'Adarve puede reparar 16 de los 19 fallos');
  assert.equal(t['titular de exposición'], 'Hay 2 riesgos críticos y cualquiera llega a 4 puertos');
  assert.equal(t['entradilla de exposición 1'], 'En la red escuchan 7 puertos.');
  assert.equal(t['titular del historial'], 'De 52 a 71 en 8 rondas');
  assert.match(t['cuerpo 1'], /^Son 5 puntos más que en la ronda de .+: se han arreglado 2 controles y no ha empeorado ninguno\.$/);
});

test('pc-07: el parte de un Windows', () => {
  const t = repasa(estado('pc-07'), 'pc-07');
  assert.equal(t.titular, 'Fallan 21 controles y hay 2 riesgos altos en la red');
  assert.equal(t['cuerpo 3'], 'Adarve puede reparar 20; el otro hay que arreglarlo a mano.');
  assert.match(t['cuerpo 1'], /^Es 1 punto más que en la ronda de .+: se ha arreglado 1 control y no ha empeorado ninguno\.$/);
});

test('web-01 sin privilegios: dice lo que no se ha podido evaluar', () => {
  const t = repasa(estado('web-01-user'), 'web-01-user');
  const dice = (parte, frase) => assert.ok(Object.entries(t).some(([k, x]) => k.startsWith(parte) && x === frase), JSON.stringify(t, null, 1));
  dice('cuerpo', '15 controles se han quedado sin evaluar por falta de privilegios: la puntuación es parcial.');
  // En pantalla la causa ya está en el aviso.
  dice('en pantalla', '15 controles se han quedado sin evaluar.');
});

test('con el plan leído, las cifras siguen siendo exactas', () => {
  for (const host of ['web-01', 'pc-07']) repasa(estado(host, (s) => (s.plan = listo(leer(host, 'plan')))), `${host} con plan`);
});

test('elegir olas y cambios sueltos rehace las cuentas sin descuadrarlas', () => {
  for (const host of ['web-01', 'pc-07']) {
    const s = estado(host);
    for (const wave of [0, 1, 2, 3]) for (const remote of [false, true]) repasa(elige(s, { wave, remote }), `${host}, ola ${wave}${remote ? ' con acceso remoto' : ''}`);
    const ids = s.report.data.results.filter((r) => r.status === 'fail' && r.rule.remediation?.actions?.length).map((r) => r.rule.id);
    for (const n of [1, 2, 5]) repasa(elige(s, { set: Object.fromEntries(ids.slice(0, n).map((id) => [id, true])) }), `${host}, ${n} sueltos`);
    repasa(elige(s, { wave: 3, remote: true, set: { [ids[0]]: false } }), `${host}, todos menos uno`);
  }
});

test('elegir la ola 1 deja escrito lo que queda', () => {
  const s = elige(estado('web-01'), { wave: 1 });
  assert.equal(elegidos(s).length, 13);
  assert.equal(F.texto(F.fraseDePrevision(s)), 'Con 13 cambios quedaría en');
  assert.equal(F.texto(F.cuerpo(s)[2]), 'Con los 13 cambios elegidos quedaría en 88, B, con 6 fallos.');
  assert.equal(F.texto(T.dePlan(s)), 'Con 13 cambios quedaría en 88, B');
  assert.equal(F.texto(T.loQueQueda(s)), 'Seguirían fallando 6: 1 de la ola 2, 2 que tocan el acceso remoto y 3 que hay que arreglar a mano.');
  assert.equal(F.decisiones(s).find((d) => d.id === 'ola-1').hecho, true);
});

test('al elegir, el párrafo dice en qué quedaría en vez de qué se puede reparar', () => {
  const s = estado('web-01');
  const parrafo = (x) => F.cuerpo(x).map(F.texto);
  const antes = parrafo(s);
  const uno = parrafo(elige(s, { set: { 'LNX-FS-003': true } }));
  assert.equal(antes[2], 'Adarve puede reparar 16; los otros 3 hay que arreglarlos a mano.');
  assert.equal(uno[2], 'Con el cambio elegido quedaría en 73, C, con 18 fallos.');
  assert.deepEqual([uno.length, uno[0], uno[1], uno[3]], [antes.length, antes[0], antes[1], antes[3]]);
  const f = estado('web-01', (x) => (x.report.data.results = x.report.data.results.filter((r) => r.status !== 'fail' || r.rule.remediation?.actions?.length)));
  assert.match(parrafo(elige(f, { wave: 3, remote: true }))[2], /^Con los 16 cambios elegidos quedaría en 100, A, sin fallos\.$/);
  // Una selección suelta, sin completar ninguna ola, también va en el parte copiado.
  assert.match(F.relevo(elige(s, { set: { 'LNX-FS-003': true } }), []), /\nElegido, sin aplicar todavía\nCon el cambio elegido quedaría en 73, C, con 18 fallos\.\n/);
});

test('el parte copiado se entiende fuera de la consola', () => {
  const s = elige(estado('web-01'), { wave: 1 });
  const t = F.relevo(s, overviewModel(s).priorities);
  assert.match(t, /^Parte de web-01: fallan 19 controles y hay 2 riesgos críticos en la red\n/);
  assert.match(t, /\nPuntuación: 71 de 100, nota C\. /);
  assert.match(t, /\nElegido, sin aplicar todavía\n- 13 cambios que no deberían notarse\nCon los 13 cambios elegidos quedaría en 88, B, con 6 fallos\.\n/);
  assert.match(t, / Adarve puede reparar 16; los otros 3 hay que arreglarlos a mano\. /);
  assert.match(t, /\nLo que más pesa\n1\. Crítico: /);
});

// ---- Casos inventados ----------------------------------------------------------------

/** web-01 con los resultados cambiados: estados = lista de estados, en orden; el resto, superados o fuera. */
function inventado({ fallan = [], pasan = 0, skipped = 0, errors = 0, manual = 0, changes = undefined, puertos, riesgos = [] }) {
  return estado('web-01', (s) => {
    const base = s.report.data;
    const auto = base.results.find((r) => r.rule.id === 'LNX-FS-003');
    const mano = base.results.find((r) => r.rule.id === 'LNX-MAC-001');
    const results = [];
    const pon = (r, status, severity) => results.push({ ...r, status, rule: { ...r.rule, id: `X-${results.length + 1}`, severity } });
    for (const [severity, como] of fallan) pon(como === 'mano' ? mano : auto, 'fail', severity);
    for (let i = 0; i < pasan; i++) pon(auto, 'pass', 'medium');
    for (let i = 0; i < skipped; i++) pon(auto, 'skipped', 'medium');
    for (let i = 0; i < errors; i++) pon(auto, 'error', 'medium');
    for (let i = 0; i < manual; i++) pon(auto, 'manual', 'medium');
    const evaluados = fallan.length + pasan;
    s.report.data = { ...base, results, changes: changes === undefined ? base.changes : changes,
      score: { ...base.score, scored: evaluados > 0, passed: pasan, failed: fallan.length, skipped, errors, manual, exceptions: 0, na: 0 } };
    s.exceptions = listo([]);
    if (puertos) {
      const p = s.surface.data.ports[0];
      s.surface.data = { ...s.surface.data, findings: riesgos.map((severity, i) => ({ id: `R-${i}`, severity, subject: puertos.length ? `${1000 + (i % puertos.length)}/tcp` : 'otro', title: `Riesgo inventado ${i + 1}`, detail: '', fix: '' })),
        ports: puertos.map((firewall, i) => ({ ...p, port: 1000 + i, scope: firewall === 'local' ? 'loopback' : 'network', firewall: firewall === 'local' ? undefined : firewall === 'unknown' ? undefined : firewall })) };
    }
  });
}

test('de cero a muchos fallos', () => {
  const uno = inventado({ fallan: [['low', 'auto']], pasan: 4, puertos: [] });
  assert.equal(F.texto(F.titular(uno)), 'Falla 1 control, y no es grave');
  assert.equal(F.texto(F.fraseDeArreglo(uno)), 'Adarve puede repararlo.');
  assert.equal(F.texto(F.titular(inventado({ fallan: [['high', 'auto']], pasan: 4, puertos: [] }))), 'Falla 1 control, y es grave');
  assert.equal(F.texto(F.titular(inventado({ fallan: [['high', 'auto'], ['low', 'auto']], pasan: 4, puertos: [] }))), 'Fallan 2 controles y 1 es grave');
  assert.equal(F.texto(F.titular(inventado({ fallan: [['high', 'auto'], ['critical', 'mano']], pasan: 4, puertos: [] }))), 'Fallan 2 controles, los 2 graves');
  assert.equal(F.texto(F.titular(inventado({ fallan: [['low', 'auto'], ['medium', 'mano']], pasan: 4, puertos: [] }))), 'Fallan 2 controles, ninguno grave');
  assert.equal(F.texto(F.titular(inventado({ pasan: 5, puertos: [] }))), 'Se cumplen todos los controles evaluados');
  const sev = ['critical', 'high', 'medium', 'low'];
  for (let n = 0; n <= 6; n++) for (let pasan = 0; pasan <= 2; pasan++) for (const como of ['auto', 'mano', 'mezcla']) {
    const s = inventado({ fallan: Array.from({ length: n }, (_, i) => [sev[i % 4], como === 'mezcla' ? ['auto', 'mano'][i % 2] : como]), pasan, puertos: [] });
    repasa(s, `${n} fallos y ${pasan} superados, ${como}`);
    repasa(elige(s, { wave: 3, remote: true }), `${n} fallos y ${pasan} superados, ${como}, todo elegido`);
  }
});

test('todos fallan, todos se cumplen o no se ha evaluado ninguno', () => {
  assert.equal(F.texto(F.fraseDeFallos(inventado({ fallan: [['medium', 'auto'], ['medium', 'auto']] }))), 'Fallan los 2 controles evaluados, todos de gravedad media.');
  assert.equal(F.texto(F.fraseDeFallos(inventado({ fallan: [['high', 'auto']] }))), 'Falla el único control evaluado, de gravedad alta.');
  assert.equal(F.texto(F.fraseDeFallos(inventado({ pasan: 1 }))), 'Se cumple el único control evaluado.');
  const nada = inventado({ skipped: 3 });
  assert.equal(F.texto(F.fraseDeFallos(nada)), 'No se ha podido evaluar ningún control, así que no hay puntuación.');
  repasa(nada, 'nada evaluado');
  repasa(inventado({ skipped: 1, errors: 1, pasan: 1 }), 'uno de cada');
  repasa(inventado({ skipped: 2, errors: 3, pasan: 4, fallan: [['low', 'mano']] }), 'sin evaluar y errores');
});

test('lo que tiene arreglo pero no en este equipo se dice aparte', () => {
  const conPlan = (n, bloqueados, mano) => {
    const s = inventado({ fallan: [...Array(n).fill(['medium', 'auto']), ...Array(mano).fill(['medium', 'mano'])], pasan: 3, puertos: [] });
    s.plan = listo(s.report.data.results.filter((r) => r.status === 'fail').map((r, i) => ({ rule_id: r.rule.id, status: i >= n ? 'manual' : i < bloqueados ? 'blocked' : 'planned', title: '', severity: 'medium', wave: 1, steps: [] })));
    return s;
  };
  assert.equal(F.texto(F.fraseDeArreglo(conPlan(5, 2, 3))), 'Adarve puede reparar 3; 2 no se pueden reparar en este equipo y 3 hay que arreglarlos a mano.');
  assert.equal(F.texto(F.fraseDeArreglo(conPlan(5, 1, 0))), 'Adarve puede reparar 4; el otro no se puede reparar en este equipo.');
  for (let n = 1; n <= 4; n++) for (let b = 0; b <= n; b++) for (let m = 0; m <= 2; m++) {
    const s = conPlan(n, b, m);
    repasa(s, `${n} con arreglo, ${b} bloqueados, ${m} a mano`);
    repasa(elige(s, { wave: 3, remote: true }), `${n} con arreglo, ${b} bloqueados, ${m} a mano, todo elegido`);
  }
});

test('lo que se ha resuelto después de la ronda no se da por perdido ni por pendiente', () => {
  // Un cambio hecho a mano en el equipo: el plan solo lleva lo que falla ahora y la ronda es de antes.
  const despues = (host, cuantos) => estado(host, (s) => {
    let n = 0;
    s.plan = listo(leer(host, 'plan').filter((p) => !(p.status === 'planned' && !p.remote && n++ < cuantos)));
  });
  const s = despues('web-01', 13);
  const t = repasa(s, 'web-01 con 13 resueltos');
  assert.equal(t['cuerpo 3'], 'De ellos, 13 parecen ya resueltos: la próxima ronda lo dirá. De los demás, Adarve puede reparar 3; los otros 3 hay que arreglarlos a mano.');
  assert.equal(t['titular del plan'], 'Adarve puede reparar 3 de los 19 fallos');
  assert.equal(F.decisiones(s).some((d) => d.id === 'bloqueados'), false);
  assert.equal(F.texto(F.fraseDeLoElegido(elige(s, { wave: 3, remote: true }))), 'De ellos, 13 parecen ya resueltos: la próxima ronda lo dirá. Con los 3 cambios elegidos quedaría en 94, A, con 3 fallos.');
  for (const host of ['web-01', 'pc-07']) for (const n of [1, 2, 13, 99]) {
    repasa(despues(host, n), `${host} con ${n} resueltos`);
    repasa(elige(despues(host, n), { wave: 3, remote: true }), `${host} con ${n} resueltos, todo elegido`);
  }
  const conPlan = (planned, ya, no, mano) => {
    const x = inventado({ fallan: [...Array(planned + ya + no).fill(['medium', 'auto']), ...Array(mano).fill(['medium', 'mano'])], pasan: 3, puertos: [] });
    const estados = [...Array(planned).fill('planned'), ...Array(ya).fill(''), ...Array(no).fill('unsupported'), ...Array(mano).fill('manual')];
    x.plan = listo(x.report.data.results.filter((r) => r.status === 'fail').map((r, i) => ({ rule_id: r.rule.id, status: estados[i], title: '', severity: 'medium', wave: 1, steps: [] })).filter((p) => p.status));
    assert.equal(resueltos(x).length, ya);
    return x;
  };
  const arreglo = (...n) => F.texto(F.fraseDeArreglo(conPlan(...n)));
  assert.equal(arreglo(0, 1, 0, 0), 'Parece ya resuelto: la próxima ronda lo dirá.');
  assert.equal(arreglo(0, 4, 0, 0), 'Parecen ya resueltos los 4: la próxima ronda lo dirá.');
  assert.equal(arreglo(1, 1, 0, 0), 'De ellos, 1 parece ya resuelto: la próxima ronda lo dirá. Adarve puede reparar el otro.');
  assert.equal(arreglo(0, 2, 0, 1), 'De ellos, 2 parecen ya resueltos: la próxima ronda lo dirá. El otro hay que arreglarlo a mano.');
  assert.equal(arreglo(0, 2, 1, 0), 'De ellos, 2 parecen ya resueltos: la próxima ronda lo dirá. El otro no se puede reparar en este equipo.');
  assert.equal(F.texto(T.dePlan(conPlan(0, 1, 0, 0))), 'El único fallo parece ya resuelto');
  assert.equal(F.texto(T.dePlan(conPlan(0, 2, 0, 3))), '2 de los 5 fallos parecen ya resueltos');
  for (let p = 0; p <= 2; p++) for (let ya = 0; ya <= 2; ya++) for (let no = 0; no <= 2; no++) for (let m = 0; m <= 2; m++) {
    const donde = `${p} con arreglo, ${ya} resueltos, ${no} bloqueados, ${m} a mano`;
    repasa(conPlan(p, ya, no, m), donde);
    repasa(elige(conPlan(p, ya, no, m), { wave: 3, remote: true }), `${donde}, todo elegido`);
  }
});

test('lo que no se puede saber no se dice', () => {
  const sinTres = (s, host) => (s.plan = listo(leer(host, 'plan').filter((p) => p.remote || p.status !== 'planned')));
  // Sin privilegios, o con otro perfil, que algo falte en el plan no dice nada.
  for (const cambia of [(s) => (s.state.data.is_admin = false), (s) => (s.state.data.profile_id = 'linux-server-l2')]) {
    const s = estado('web-01', (x) => { sinTres(x, 'web-01'); cambia(x); });
    assert.deepEqual([resueltos(s).length, nuevos(s).length], [0, 0]);
    assert.equal(F.texto(F.fraseDeArreglo(s)), 'Adarve puede reparar 16; los otros 3 hay que arreglarlos a mano.');
    repasa(s, 'plan que no se puede comparar');
  }
  // Acaba de llegar una ronda nueva y el plan todavía es el de la anterior.
  const s = estado('web-01', (x) => (x.plan = listo(leer('web-01', 'plan'))));
  assert.equal(reparables(s).length, 16);
  const nueva = { ...s, report: listo({ ...s.report.data, finished_at: new Date(NOW - 60_000).toISOString(), results: s.report.data.results.map((r) => (r.status === 'fail' && r.rule.remediation?.breaking_risk === 'low' ? { ...r, status: 'pass' } : r)) }) };
  assert.deepEqual([resueltos(nueva).length, nuevos(nueva).length], [0, 0]);
  // Lo que falla ahora y en la ronda no, se dice aparte: no se puede sumar.
  const mas = estado('web-01', (x) => {
    const cumple = x.report.data.results.filter((r) => r.status === 'pass').slice(0, 2).map((r) => ({ rule_id: r.rule.id, status: 'planned', title: '', severity: 'low', wave: 1, steps: [] }));
    x.plan = listo([...leer('web-01', 'plan'), ...cumple]);
  });
  assert.equal(F.texto(F.fraseDeNuevos(mas)), 'Ahora fallan 2 controles más que en la ronda: otra los contará.');
  assert.equal(reparables(mas).length, 16);
  repasa(mas, 'web-01 con 2 nuevos');
  // La red sin leer: en la copia se dice y la lista vacía no promete nada.
  const sinRed = inventado({ pasan: 3 });
  sinRed.surface = listo(null);
  assert.equal(F.decisiones(sinRed).length, 0);
  assert.equal(F.sinDecisiones(sinRed), 'En los controles, nada. La red todavía no se ha leído.');
  assert.match(F.relevo(sinRed, []), / La red no se ha podido leer todavía\.\n\nPor decidir\nEn los controles, nada\. La red todavía no se ha leído\.\n$/);
  assert.equal(F.sinDecisiones(inventado({ skipped: 3, puertos: [] })), 'No se ha evaluado ningún control: todavía no se sabe qué hay que decidir.');
  assert.equal(F.sinDecisiones(inventado({ pasan: 3, puertos: [] })), 'Nada: no queda ninguna decisión pendiente.');
  // Los riesgos menores de la red también son algo por decidir.
  const leves = (...sev) => F.decisiones(inventado({ pasan: 3, puertos: ['open', 'open'], riesgos: sev })).map((d) => F.texto(d.frase));
  assert.deepEqual(leves('medium', 'low'), ['2 riesgos en la red, ninguno grave']);
  assert.deepEqual(leves('low'), ['1 riesgo en la red, y no es grave']);
  repasa(inventado({ pasan: 3, puertos: ['open', 'open'], riesgos: ['medium', 'low', 'low'] }), 'solo riesgos menores');
});

test('la primera ronda, otro perfil y rondas que empeoran', () => {
  const primera = estado('web-01', (s) => {
    s.reports.data = s.reports.data.slice(0, 1);
    s.report.data = { ...s.report.data, changes: null };
  });
  assert.equal(F.texto(F.fraseDeCambio(primera)), 'Es la primera ronda guardada, así que no hay con qué comparar.');
  repasa(primera, 'primera ronda');
  const otro = estado('web-01', (s) => (s.reports.data = s.reports.data.map((r, i) => (i ? { ...r, profile: 'otro' } : r))));
  assert.equal(F.texto(F.fraseDeCambio(otro)), 'Es la primera ronda guardada con este perfil, así que no hay con qué comparar.');
  const c = (n) => Array.from({ length: n }, (_, i) => ({ id: `X-${i}`, title: `Control ${i}` }));
  for (const puntos of [-7, -1, 0, 1, 7]) for (const bien of [0, 1, 3]) for (const mal of [0, 1, 3]) {
    const s = estado('web-01', (x) => {
      x.reports.data = x.reports.data.map((r, i) => (i === 1 ? { ...r, score: { ...r.score, value: x.reports.data[0].score.value - puntos } } : r));
      x.report.data = { ...x.report.data, changes: { fixed: c(bien), regressions: c(mal) } };
    });
    correcta(F.texto(F.fraseDeCambio(s)), `${puntos} puntos, ${bien} arreglados, ${mal} peores`);
  }
});

test('con qué ronda se compara, según lo que haga', () => {
  const HORA = 3_600_000;
  const mediodia = new Date(2026, 11, 23, 12).getTime(); // con la fecha escrita y sin cambio de hora
  for (const [atras, dicho] of [[20_000, 'de hace un momento'], [60_000, 'de hace 1 minuto'], [3 * 60_000, 'de hace 3 minutos'], [HORA, 'de hace 1 hora'], [5 * HORA, 'de hace 5 horas'],
    [24 * HORA, 'de ayer'], [48 * HORA, 'de anteayer'], [72 * HORA, 'de hace 3 días'], [40 * 24 * HORA, 'del 13 de noviembre']]) {
    const s = estado('web-01', (x) => {
      x.now = mediodia;
      x.reports.data = x.reports.data.slice(0, 2).map((r, i) => ({ ...r, finished_at: new Date(i ? mediodia - atras : mediodia).toISOString() }));
    });
    const t = F.texto(F.fraseDeCambio(s));
    correcta(t, dicho);
    assert.ok(t.includes(`la ronda ${dicho}:`), `esperaba «${dicho}» en «${t}»`);
  }
});

test('la red: ninguno, uno, varios y los que no se sabe', () => {
  const t = (puertos, riesgos) => F.texto(F.fraseDeRed(inventado({ pasan: 3, puertos, riesgos }).surface.data));
  assert.equal(t([]), 'En la red no escucha ningún servicio.');
  assert.equal(t(['local']), 'En la red no escucha ningún servicio.');
  assert.equal(t(['open']), 'En la red escucha 1 puerto y llega cualquiera.');
  assert.equal(t(['limited']), 'En la red escucha 1 puerto y solo llegan algunas redes.');
  assert.equal(t(['filtered']), 'En la red escucha 1 puerto, pero el firewall no deja llegar a nadie.');
  assert.equal(t(['open', 'open']), 'En la red escuchan 2 puertos y a los 2 llega cualquiera.');
  assert.equal(t(['filtered', 'limited']), 'En la red escuchan 2 puertos, pero a ninguno llega cualquiera.');
  const tipos = ['open', 'limited', 'filtered', 'unknown', 'local'];
  assert.equal(reach({ scope: 'network' }), 'unknown');
  // Todas las mezclas de cuatro puertos; el orden no cambia la frase, así que cada mezcla una vez.
  const mezclas = tipos.flatMap((_, i) => tipos.slice(i).flatMap((_, j) => tipos.slice(i + j).flatMap((_, k) => tipos.slice(i + j + k).map((d) => [tipos[i], tipos[i + j], tipos[i + j + k], d]))));
  assert.equal(mezclas.length, 70);
  for (const puertos of mezclas) {
    for (const riesgos of [[], ['critical'], ['high', 'high'], ['critical', 'low', 'high']]) {
      const s = inventado({ pasan: 3, fallan: [['low', 'auto']], puertos, riesgos });
      const donde = `${puertos.join(' ')} con ${riesgos.join(' ') || 'ningún riesgo'}`;
      for (const f of [F.fraseDeRed(s.surface.data), F.titular(s), T.deExposicion(exposureModel(s)), ...T.entradaDeExposicion(exposureModel(s), s.surface.data.firewall)]) {
        correcta(F.texto(f), donde);
        exactas(s, f, donde);
      }
      assert.equal(riesgos.filter(severe).length > 0, /riesgo/.test(F.texto(F.titular(s))), donde);
    }
  }
});

test('las excepciones: ninguna, una, varias y caducadas', () => {
  const hoy = Date.parse('2026-12-23T12:00:00Z'); // las frases llevan la fecha escrita
  const e = (dias) => ({ rule: 'LNX-SSH-012', reason: 'x', owner: 'y', created: '2026-11-13', expires: new Date(hoy + dias * 86_400_000).toISOString().slice(0, 10), expired: dias < 0, days_left: dias });
  const t = (...dias) => F.texto(T.deExcepciones(exceptionsModel(estado('web-01', (s) => { s.now = hoy; s.exceptions = listo(dias.map(e)); })), hoy));
  assert.equal(t(), 'No hay ningún riesgo aceptado');
  assert.equal(t(50), '1 riesgo aceptado hasta el 11 de febrero de 2027');
  assert.equal(t(3, 50), '2 riesgos aceptados; el primero caduca el 26 de diciembre');
  assert.equal(t(-3), 'Ha caducado la única excepción');
  assert.equal(t(-3, -8), 'Han caducado las 2 excepciones');
  assert.equal(t(-3, 50), '1 riesgo aceptado hasta el 11 de febrero de 2027 y 1 que ya ha caducado');
  assert.equal(t(-3, -9, 20, 50), '2 riesgos aceptados; el primero caduca el 12 de enero de 2027. Además, 2 que ya han caducado');
  for (const dias of [[], [1], [0], [-1], [1, 2, 3], [-1, -2, 5]]) repasa(estado('web-01', (s) => { s.now = hoy; s.exceptions = listo(dias.map(e)); }), `excepciones ${dias.join()}`);
});

test('el firewall se cuenta con lo que manda en cada sistema', () => {
  const w = (perfiles, inbound_rules = 214) => T.fraseDeFirewall({ profiles: perfiles.map(([name, enabled, block_inbound, active]) => ({ name, enabled, block_inbound, active })), inbound_rules, source: 'registry' });
  assert.equal(T.fraseDeFirewall(null), 'No se ha podido leer el firewall: no se sabe qué puertos bloquea.');
  assert.equal(T.fraseDeFirewall({ profiles: [], input_policy: 'drop', inbound_rules: 8, source: 'iptables' }), 'El firewall (iptables) descarta lo que no permite ninguna de sus 8 reglas de entrada.');
  assert.equal(T.fraseDeFirewall({ input_policy: 'drop', inbound_rules: 1, source: 'nftables' }), 'El firewall (nftables) descarta lo que no permite su única regla de entrada.');
  assert.equal(T.fraseDeFirewall({ input_policy: 'accept', inbound_rules: 5, source: 'nftables' }), 'El firewall (nftables) deja pasar todo lo que no bloquea ninguna de sus 5 reglas de entrada.');
  assert.equal(T.fraseDeFirewall({ input_policy: 'accept', inbound_rules: 0, source: 'nftables' }), 'El firewall (nftables) deja pasar todo: no tiene reglas de entrada.');
  assert.equal(T.fraseDeFirewall({ profiles: [], inbound_rules: 0 }), 'El firewall no tiene reglas de entrada: no bloquea nada.');
  // Solo cuenta el perfil de la red a la que está conectado.
  assert.equal(w([['Dominio', false, true, false], ['Privado', true, true, true]]), 'El firewall, con el perfil Privado, descarta lo que no permite ninguna de sus 214 reglas de entrada.');
  assert.equal(w([['Privado', true, false, true]]), 'El firewall, con el perfil Privado, deja pasar todo lo que no bloquea ninguna de sus 214 reglas de entrada.');
  assert.equal(w([['Privado', false, true, true], ['Público', true, true, false]]), 'El firewall está desactivado en el perfil Privado: no bloquea nada.');
  assert.equal(w([['Privado', false, true, false], ['Público', false, true, false]]), 'El firewall está desactivado en los perfiles Privado y Público: no bloquea nada.');
  assert.equal(w([['Privado', false, true, true], ['Público', true, true, true]]), 'El firewall está desactivado en el perfil Privado y descarta lo que ninguna regla permite en el perfil Público.');
  for (const s of [estado('web-01'), estado('pc-07')]) correcta(T.fraseDeFirewall(s.surface.data.firewall), 'firewall de muestra');
  assert.ok(NUMERO.test('19') && NUMERO.test('el otro'));
});
