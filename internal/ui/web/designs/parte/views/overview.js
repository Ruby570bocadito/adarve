// Resumen: el parte. Qué pasa, qué hay que decidir y en qué quedaría.

import { h } from '../../../core/vdom.js';
import { plural } from '../../../core/format.js';
import { href } from '../../../core/router.js';
import { severe } from '../../../core/model.js';
import { canChange, exposureModel, isLatest, model, noRound, overviewModel, running } from '../../../core/select.js';
import { trend, meter } from '../ui/charts.js';
import { capital, leyenda, porDecidir } from '../ui/decidir.js';
import { resueltos, elegidos } from '../ui/eleccion.js';
import { cuerpo, decisiones, fraseDePrevision, fraseDeRed, prevision, relevo, sinDecisiones, titular } from '../ui/frases.js';
import { horas } from '../ui/horas.js';
import { marcado } from '../ui/lapiz.js';
import { button, conEquipo, copyButton, empty, lines, nota, part, problem, severity } from '../ui/parts.js';
import { parrafo, prosa, sinEncoger } from '../ui/prosa.js';
import { registro } from '../ui/puertas.js';

export function overview(s, a) {
  const m = overviewModel(s);
  if (noRound(s)) return first(s, a);
  if (!m.report) return waiting(s, a);
  return h('div', { class: 'hoja hoja-resumen' },
    horas(s, a, 11),
    h('div', { class: 'lectura' }, written(s, a, m), decide(s, a), heaviest(s, m)),
    h('div', { class: 'lateral' }, evolution(s, m), categories(m), network(s, a, m)));
}

const written = (s, a, m) => h('section', { key: 'parte', class: 'parte' },
  h('h1', { tabindex: '-1' }, prosa(titular(s))),
  h('div', { class: 'parte-cuerpo' },
    capital(m.score),
    h('p', { class: 'relato', onMount: sinEncoger }, parrafo(cuerpo(s)))));

/** Las decisiones pendientes. Marcar una la tacha y rehace la cuenta. */
function decide(s, a) {
  const items = decisiones(s);
  const p = prevision(s);
  const live = isLatest(s);
  return h('section', { key: 'decidir', class: 'bloque decidir', 'aria-labelledby': 'r-decidir' },
    h('div', { class: 'bloque-cabeza' }, h('h2', { id: 'r-decidir' }, 'Por decidir'),
      leyenda('r'),
      items.some((d) => d.ids) && h('p', { class: 'nota' }, 'hasta aquí')),
    items.length ? porDecidir(s, a, items, 'r') : empty(sinDecisiones(s)),
    // Sin elegir nada y con algo ya resuelto, la nota de ahora no se sabe hasta la próxima ronda.
    p.nota.scored && (p.ids.length > 0 || !p.hechos) && h('p', { class: 'prevision', role: 'status' }, h('span', null, prosa(fraseDePrevision(s))), ' ', nota(p.nota)),
    h('div', { class: 'mandos' },
      p.ids.length > 0 && canChange(s)
        ? button({ label: `Revisar ${plural(p.ids.length, 'cambio', 'cambios')}…`, kind: 'primary', disabled: running(s) || !live, onClick: () => a.repair(p.ids, p.remoto) })
        : button({ label: p.ids.length ? 'Ver cómo aplicarlo' : 'Abrir el plan', href: href('plan') }),
      copyButton(s, a, { id: 'parte', label: 'Copiar el parte', small: false, text: () => relevo(s, overviewModel(s).priorities), done: 'Parte copiado: ya se puede pegar.' })));
}

function heaviest(s, m) {
  const chosen = elegidos(s);
  const ya = resueltos(s);
  return h('section', { key: 'pesa', class: 'bloque', 'aria-labelledby': 'r-pesa' },
    h('div', { class: 'bloque-cabeza' }, h('h2', { id: 'r-pesa' }, 'Lo que más pesa'), m.pending > m.priorities.length && h('a', { class: 'bloque-enlace', href: href('controles', { estado: 'fail' }) }, `Ver los ${m.failing} controles que fallan`)),
    m.priorities.length ? h('ol', { class: 'pesos' }, m.priorities.map((p) => {
      const done = p.kind === 'control' && chosen.includes(p.id);
      return h('li', { key: p.kind + p.id }, severity(p.severity),
        h('a', { href: p.href }, done ? marcado(`peso-${p.id}`, 'hecho', p.title) : p.title), h('span', { class: 'nota' }, ya.includes(p.id) ? 'Parece resuelto' : how(p)));
    })) : empty('No falla nada de lo evaluado.'));
}

const how = (p) => (p.kind === 'exposure' ? (p.auto ? 'Firewall' : 'A mano') : !p.auto ? 'A mano' : p.remote ? 'Acceso remoto' : 'Adarve');

const evolution = (s, m) => h('section', { key: 'evolucion', class: 'bloque', 'aria-labelledby': 'r-evolucion' },
  h('div', { class: 'bloque-cabeza' }, h('h2', { id: 'r-evolucion' }, 'Evolución')),
  trend(m.trend, { grades: model(s)?.grades, sitio: 1, after: elegidos(s).length ? prevision(s).nota : null }));

const categories = (m) => h('section', { key: 'categorias', class: 'bloque', 'aria-labelledby': 'r-categorias' },
  h('div', { class: 'bloque-cabeza' }, h('h2', { id: 'r-categorias' }, 'Por categorías'), h('p', { class: 'nota' }, 'fallos y puntos')),
  h('ul', { class: 'categorias' }, m.categories.map((c) => h('li', { key: c.name }, h('a', { href: c.href }, h('span', { class: 'categoria', title: c.name }, c.name),
    c.scored ? [meter(c.value), h('span', { class: 'num categoria-fallos' }, h('span', { 'aria-hidden': 'true' }, c.failed || '·'), h('span', { class: 'sr-only' }, ` ${plural(c.failed, 'fallo', 'fallos')}, `)), h('span', { class: 'num categoria-puntos' }, c.value)]
      : h('span', { class: 'nota categoria-sin' }, c.why.toLowerCase()))))));

function network(s, a, m) {
  return h('section', { key: 'red', class: 'bloque', 'aria-labelledby': 'r-red' },
    h('div', { class: 'bloque-cabeza' }, h('h2', { id: 'r-red' }, 'Exposición'), m.exposure && nota({ value: m.exposure.score, grade: m.exposure.grade }), h('a', { class: 'bloque-enlace', href: href('exposicion') }, 'Ver los puertos')),
    part(s.surface, a, 'surface', () => (m.exposure.listening ? h('dl', { class: 'puertos' }, REACHES.map(([id, label]) => doors(s, id, label))) : h('p', null, 'En la red no escucha ningún servicio.'))));
}

const REACHES = [['open', 'Cualquiera'], ['unknown', 'Sin comprobar'], ['limited', 'Algunas redes'], ['filtered', 'Bloqueado']];

/** Los puertos de un alcance; a lápiz, los que tienen un riesgo grave. */
function doors(s, id, label) {
  const m = exposureModel(s);
  const list = m.network.filter((p) => p.reach === id);
  // El mismo número por TCP y por UDP son dos puertos: el segundo dice cuál es.
  const number = (p, i) => (list.findIndex((q) => q.port === p.port) < i ? `${p.port}/${p.proto}` : p.port);
  return list.length > 0 && [h('dt', { key: id }, label), h('dd', { key: `${id}-puertos` }, list.map((p, i) => [i > 0 && ' ', h('a', { key: p.key, class: 'valor', href: href('exposicion', { alcance: id }), 'aria-label': `Puerto ${p.port}/${p.proto}` },
    p.findings.some((f) => severe(f.severity)) ? marcado(`red-${p.key}`, 'decide', number(p, i)) : number(p, i))]))];
}

/** Antes de la primera ronda: qué hará y lo que ya se sabe, que es la red. */
function first(s, a) {
  const m = s.surface.data && exposureModel(s);
  const risks = m ? registro(m, {}).riesgos : [];
  return h('div', { class: 'hoja hoja-resumen' },
    h('div', { class: 'al-margen' }),
    h('div', { class: 'lectura' },
      h('section', { class: 'parte' }, h('h1', { tabindex: '-1' }, conEquipo(noRound(s).replace('este equipo', s.state.data?.hostname ?? 'este equipo').replace(/\.$/, ''), s)),
        h('p', { class: 'relato' }, 'La primera lee la configuración sin cambiar nada. Al terminar, aquí estará escrito qué falla, qué puede reparar Adarve y qué tienes que decidir tú.'),
        h('div', { class: 'mandos' }, button({ label: 'Hacer la primera ronda', kind: 'primary', disabled: running(s), onClick: () => a.scan() }))),
      m && h('section', { class: 'bloque', 'aria-labelledby': 'r-sabe' }, h('div', { class: 'bloque-cabeza' }, h('h2', { id: 'r-sabe' }, 'Lo que ya se sabe de la red')),
        h('p', { class: 'entradilla' }, prosa(fraseDeRed(s.surface.data))),
        risks.length > 0 && h('ol', { class: 'pesos' }, risks.map((f) => h('li', { key: f.id }, severity(f.severity),
          h('a', { href: href('exposicion', { id: f.id }) }, severe(f.severity) ? marcado(`v-${f.id}`, 'decide', f.title) : f.title), h('span', { class: 'nota' }, f.fixable ? 'Firewall' : 'A mano')))))),
    m && h('div', { class: 'lateral' }, network(s, a, { exposure: { score: m.score.value, grade: m.score.grade, listening: m.network.length } })));
}

/** Mientras se lee la ronda, la misma hoja sin escribir. */
function waiting(s, a) {
  const failed = s.report.status === 'error' ? 'report' : s.reports.status === 'error' ? 'reports' : '';
  const blank = (title, n) => h('section', { key: title, class: 'bloque' }, h('div', { class: 'bloque-cabeza' }, h('h2', null, title)), lines(n));
  if (failed) return h('div', { class: 'hoja hoja-resumen' }, h('div', { class: 'al-margen' }), h('div', { class: 'lectura' }, h('section', { class: 'parte' }, h('h1', { tabindex: '-1' }, s.viewing ? 'No se ha podido leer esa ronda' : 'No se ha podido leer la última ronda'), problem(s[failed], a, failed, false, s.offline))));
  return h('div', { class: 'hoja hoja-resumen', 'aria-busy': 'true' },
    h('div', { class: 'horas' }, h('p', { class: 'horas-titulo' }, 'Lo último'), lines(8)),
    h('div', { class: 'lectura' }, h('section', { class: 'parte' }, h('h1', { tabindex: '-1' }, 'Leyendo la última ronda'), h('div', { class: 'parte-cuerpo' }, lines(6))), blank('Por decidir', 6), blank('Lo que más pesa', 5)),
    h('div', { class: 'lateral' }, blank('Evolución', 5), blank('Por categorías', 9), blank('Exposición', 3)));
}
