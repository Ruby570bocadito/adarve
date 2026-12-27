// El marco de la consola: secciones, equipo, avisos y la pantalla actual.

import { h } from '../../../core/vdom.js';
import { designSwitch } from '../../../core/designs.js';
import { banners, jobModel, shellModel } from '../../../core/select.js';
import { button, copyable, section } from './parts.js';
import { dialogs } from './dialogs.js';
import { icon } from './icons.js';
import { jobPanel } from './jobs.js';
import { overview } from '../views/overview.js';
import { controls } from '../views/controls.js';
import { plan } from '../views/plan.js';
import { exposure } from '../views/exposure.js';
import { history } from '../views/history.js';
import { exceptions } from '../views/exceptions.js';

const VIEWS = { resumen: overview, controles: controls, plan, exposicion: exposure, historial: history, excepciones: exceptions };
const THEMES = { auto: ['Como el sistema', 'light'], light: ['Claro', 'dark'], dark: ['Oscuro', 'auto'] };
const FRONT = 4; // las secciones que caben en la barra del móvil

export function shell(s, a, theme) {
  const m = shellModel(s);
  const job = jobModel(s);
  // En Resumen la ronda se sigue en la propia costa.
  const onCoast = s.route.view === 'resumen' && job?.scan && job.running;
  return h('div', { class: 'app', 'data-view': s.route.view, 'data-menu': s.menu ? 'open' : 'closed' },
    h('button', { type: 'button', class: 'skip', onClick: () => document.getElementById('contenido').focus() }, 'Ir al contenido'),
    h('header', { class: 'frame' }, rail(s, m, a, theme), bar(m, a)),
    m.demo && h('p', { class: 'demo-note' }, 'Equipo de demostración: nada de lo que hagas aquí toca un sistema real.'),
    h('main', { id: 'contenido', class: 'main', tabindex: '-1' },
      banners(s).map((b) => h('div', { key: b.id, class: ['banner', `banner-${b.kind}`, `banner-${b.id}`], role: b.kind === 'error' ? 'alert' : undefined }, icon(b.kind === 'info' ? 'historial' : 'warn'),
        h('p', null, b.text), b.action && button({ label: b.action.label, small: true, onClick: () => run(a, b.action.run) }))),
      h('div', { key: 'live', class: 'live' },
        s.notice && h('div', { key: 'notice', class: `banner banner-${s.notice.kind}`, role: 'alert' }, icon('warn'), h('p', null, s.notice.text),
          button({ iconName: 'close', kind: 'quiet', small: true, 'aria-label': 'Cerrar el aviso', onClick: a.closeNotice })),
        !onCoast && jobPanel(s, a)),
      h('div', { key: s.route.view, class: `view view-${s.route.view}` }, VIEWS[s.route.view](s, a)),
      // Solo se ve en las pantallas que se han quedado sin datos.
      s.offline && h('div', { key: 'lost', class: 'lost' },
        section({ title: 'Si se ha cerrado, ábrela otra vez', id: 'lost' }, copyable(`${s.state.data?.family === 'windows' ? '' : 'sudo '}adarve ui`, a)))),
    dialogs(s, a),
    h('p', { class: 'sr-only', role: 'status' }, s.announce));
}

function run(a, what) {
  if (what === 'retry') a.retry();
  if (what === 'latest') a.look('');
  if (what === 'scan') a.scan();
}

function rail(s, m, a, theme) {
  const choice = theme.choice();
  const [label, next] = THEMES[choice] ?? THEMES.auto;
  const look = designSwitch(theme.design());
  return h('div', { class: 'rail' },
    h('a', { class: 'brand', href: '#/resumen', 'aria-label': 'Adarve, ir al resumen' }, mark(), h('span', null, 'Adarve')),
    h('nav', { id: 'secciones', 'aria-label': 'Secciones' }, h('ul', null, m.nav.map((n) => h('li', { key: n.view },
      h('a', { href: n.href, 'aria-current': n.current ? 'page' : undefined }, icon(n.view), h('span', { class: 'nav-label' }, n.label),
        n.count > 0 && h('span', { class: ['nav-count', n.view === 'excepciones' && 'is-plain'], title: n.what }, n.count)))))),
    h('div', { class: 'rail-foot' },
      m.readOnly && h('p', { class: 'read-only' }, icon('lock'), h('span', null, m.readOnly)),
      button({ label: `Tema: ${label.toLowerCase()}`, iconName: choice, kind: 'quiet', title: `Tema: ${label.toLowerCase()}`, 'aria-label': `Tema: ${label.toLowerCase()}. Cambiar`, onClick: () => theme.set(next) }),
      button({ label: `Diseño: ${look.name.toLowerCase()}`, iconName: 'design', kind: 'quiet', title: look.hint, 'aria-label': look.hint, onClick: () => theme.setDesign(look.next) }),
      m.version && h('p', { class: 'note' }, m.version)),
    h('button', {
      type: 'button', class: ['menu-button', m.nav.findIndex((n) => n.current) >= FRONT && 'is-current'],
      'aria-expanded': String(s.menu), 'aria-controls': 'secciones', onClick: () => a.menu(!s.menu),
    }, icon(s.menu ? 'close' : 'menu'), h('span', null, h('span', { class: 'sr-only' }, s.menu ? 'Cerrar el ' : 'Abrir el '), 'Menú')));
}

const bar = (m, a) => h('div', { class: 'bar' },
  h('p', { class: 'host', title: [m.system, m.role].filter(Boolean).join(' · ') }, h('b', null, m.host || 'Adarve'), h('span', null, [m.system, m.role].filter(Boolean).join(' · '))),
  h('div', { class: 'bar-end' },
    m.readOnly && h('p', { class: 'read-only', title: m.readOnly }, icon('lock'), h('span', null, 'Solo lectura')),
    m.round && h('p', { class: 'note last' }, `Última ronda, ${m.round.ago}`),
    button({ label: m.running || 'Hacer una ronda', iconName: 'round', class: 'btn scan', disabled: !!m.running || !m.ready, onClick: () => a.scan() })));

/** La marca: una torre con sus almenas. */
export const mark = () => h('svg', { viewBox: '0 0 24 24', 'aria-hidden': 'true' },
  h('path', { d: 'M5.500 9.500V3.500h3.200v2h1.700v-2h3.200v2h1.700v-2h3.200v6l-1.500 1.300L18.700 21h-4.500v-3.700a2.200 2.200 0 0 0-4.400 0V21H5.300l1.700-10.200z' }));
