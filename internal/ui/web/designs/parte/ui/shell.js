// El marco: a la izquierda, el índice; a la derecha, la hoja con la pantalla
// actual. En el móvil el índice se pliega en una barra con la ronda a mano.

import { h } from '../../../core/vdom.js';
import { designSwitch } from '../../../core/designs.js';
import { banners, rounds, shellModel } from '../../../core/select.js';
import { button } from './parts.js';
import { dialogs } from './dialogs.js';
import { icon } from './icons.js';
import { jobPanel } from './jobs.js';
import { olvidar } from './lapiz.js';
import { overview } from '../views/overview.js';
import { controls } from '../views/controls.js';
import { plan } from '../views/plan.js';
import { exposure } from '../views/exposure.js';
import { history } from '../views/history.js';
import { exceptions } from '../views/exceptions.js';

const VIEWS = { resumen: overview, controles: controls, plan, exposicion: exposure, historial: history, excepciones: exceptions };
const THEMES = { auto: ['como el sistema', 'light'], light: ['claro', 'dark'], dark: ['oscuro', 'auto'] };

let last = '';

/** Si la ronda pedida no se ha podido leer, en memoria sigue la anterior: no se enseña con la fecha de otra. */
function visto(s) {
  const pedida = rounds(s).find((r) => r.id === s.reportId);
  return s.report.status === 'error' && s.report.data && pedida && pedida.finished_at !== s.report.data.finished_at ? { ...s, report: { ...s.report, data: null } } : s;
}

export function shell(s, a, theme) {
  const m = shellModel(s);
  if (s.route.view !== last) olvidar();
  last = s.route.view;
  return h('div', { class: 'app', 'data-view': s.route.view, 'data-menu': s.menu ? 'open' : 'closed' },
    h('button', { type: 'button', class: 'salto', onClick: () => document.getElementById('contenido').focus() }, 'Ir al contenido'),
    h('header', { class: 'indice' },
      h('a', { class: 'marca', href: '#/resumen' }, mark(), h('span', null, 'Adarve')),
      m.version && h('p', { class: 'version', title: `Adarve ${m.version}` }, m.version),
      h('div', { class: 'equipo' }, h('p', { class: 'equipo-nombre', title: m.host }, m.host), h('p', { class: 'equipo-sistema', title: [m.system, m.role].filter(Boolean).join(', ') }, m.system && h('span', null, m.system), ' ', m.role && h('span', null, m.role))),
      h('div', { class: 'ronda' },
        button({ label: m.running || 'Hacer una ronda', kind: 'primary', disabled: !!m.running || !m.ready, onClick: () => a.scan() }),
        h('p', { class: ['nota', !m.round && 'sin-ronda'] }, m.round ? `La última, ${m.round.ago}` : s.reports.status === 'ready' ? 'Todavía no se ha hecho ninguna' : '')),
      button({ iconName: s.menu ? 'close' : 'menu', kind: 'quiet', class: 'boton-menu', 'aria-label': s.menu ? 'Cerrar el menú' : 'Abrir el menú',
        'aria-expanded': String(s.menu), 'aria-controls': 'secciones', onClick: () => a.menu(!s.menu) }),
      h('div', { class: 'indice-cuerpo', id: 'secciones' }, nav(m), foot(m, theme))),
    h('main', { id: 'contenido', class: 'papel', tabindex: '-1' },
      h('div', { class: 'avisos' }, banners(s).map((b) => banner(b, a)),
        s.notice && h('div', { key: 'notice', class: ['aviso', `aviso-${s.notice.kind}`], role: 'alert' }, h('p', null, s.notice.text),
          button({ iconName: 'close', kind: 'quiet', small: true, 'aria-label': 'Cerrar el aviso', onClick: a.closeNotice })),
        jobPanel(s, a)),
      h('div', { key: s.route.view, class: `vista vista-${s.route.view}` }, VIEWS[s.route.view](visto(s), a)),
      // En tableta el pie va al final de la hoja, y así también el tabulador.
      h('div', { key: 'pie', class: 'pie-hoja' }, foot(m, theme))),
    dialogs(s, a),
    h('p', { class: 'sr-only', role: 'status' }, s.announce));
}

const RUN = { retry: (a) => a.retry(), latest: (a) => a.look(''), scan: (a) => a.scan() };

const banner = (b, a) => h('div', { key: b.id, class: ['aviso', `aviso-${b.kind}`], role: b.kind === 'error' ? 'alert' : undefined },
  b.kind === 'error' && icon('warn'), h('p', null, b.text), b.action && button({ label: b.action.label, small: true, onClick: () => RUN[b.action.run](a) }));

/** La marca: las almenas de un adarve. */
const mark = () => h('svg', { class: 'almena', viewBox: '0 0 24 24', 'aria-hidden': 'true' },
  h('path', { d: 'M3 20V7h3.6v3.4h3.2V7h4.4v3.4h3.2V7H21v13h-6.4v-3.2a2.6 2.6 0 0 0-5.2 0V20z' }));

const nav = (m) => h('nav', { 'aria-label': 'Secciones' }, h('ul', null, m.nav.map((n) => h('li', { key: n.view },
  h('a', { href: n.href, 'aria-current': n.current ? 'page' : undefined }, h('span', null, n.label),
    n.count > 0 && h('span', { class: 'cuenta', title: n.what, 'aria-hidden': 'true' }, n.count), n.count > 0 && h('span', { class: 'sr-only' }, `, ${n.what}`))))));

function foot(m, theme) {
  const [label, next] = THEMES[theme.choice()] ?? THEMES.auto;
  const look = designSwitch(theme.design());
  return h('div', { class: 'indice-pie' },
    m.readOnly && h('p', { class: 'solo-lectura' }, icon('lock'), h('span', null, m.readOnly)),
    m.demo && h('p', { class: 'nota' }, 'Equipo de demostración: nada de lo que hagas aquí toca un sistema real.'),
    button({ label: `Tema ${label}`, kind: 'quiet', small: true, onClick: () => theme.set(next) }),
    button({ label: `Diseño ${look.name.toLowerCase()}`, kind: 'quiet', small: true, title: look.hint, 'aria-label': look.hint, onClick: () => theme.setDesign(look.next) }));
}
