// El marco de la consola: equipo, secciones, avisos y la pantalla actual.

import { h } from '../../../core/vdom.js';
import { designSwitch } from '../../../core/designs.js';
import { banners, shellModel } from '../../../core/select.js';
import { button } from './parts.js';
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

export function shell(s, a, theme) {
  const m = shellModel(s);
  return h('div', { class: 'app', 'data-view': s.route.view, 'data-menu': s.menu ? 'open' : 'closed' },
    h('button', { type: 'button', class: 'skip', onClick: () => document.getElementById('contenido').focus() }, 'Ir al contenido'),
    bar(m, s, a),
    h('div', { class: 'side', id: 'secciones' }, nav(m), foot(m, theme)),
    h('main', { id: 'contenido', class: 'sheet', tabindex: '-1' },
      notices(s, a),
      jobPanel(s, a),
      h('div', { key: s.route.view, class: `view view-${s.route.view}` }, VIEWS[s.route.view](s, a))),
    dialogs(s, a),
    h('p', { class: 'sr-only', role: 'status' }, s.announce));
}

function bar(m, s, a) {
  return h('header', { class: 'bar' },
    button({ iconName: s.menu ? 'close' : 'menu', kind: 'quiet', cls: 'menu-button', 'aria-label': s.menu ? 'Cerrar el menú' : 'Abrir el menú',
      'aria-expanded': String(s.menu), 'aria-controls': 'secciones', onClick: () => a.menu(!s.menu) }),
    h('a', { class: 'brand', href: '#/resumen' }, icon('resumen'), h('span', null, 'Adarve')),
    h('p', { class: 'host' }, h('b', null, m.host),
      h('span', { class: 'host-system', title: [m.system, m.role].filter(Boolean).join(' · ') }, m.system, m.role && h('span', { class: 'host-role' }, m.system && ' · ', m.role))),
    h('p', { class: 'bar-round' }, m.round ? `Última ronda ${m.round.ago}` : s.reports.data?.length === 0 ? 'Todavía sin rondas' : ''),
    button({ label: m.running || 'Hacer una ronda', iconName: 'round', cls: 'scan', disabled: !!m.running || !m.ready, onClick: () => a.scan() }));
}

const RUN = { retry: (a) => a.retry(), latest: (a) => a.look(''), scan: (a) => a.scan() };

const notices = (s, a) => [
  banners(s).map((b) => h('div', { key: b.id, class: ['banner', `banner-${b.kind}`], role: b.kind === 'error' ? 'alert' : undefined },
    h('p', null, b.text), b.action && button({ label: b.action.label, small: true, onClick: () => RUN[b.action.run]?.(a) }))),
  s.notice && h('div', { key: 'notice', class: `banner banner-${s.notice.kind}`, role: 'alert' }, h('p', null, s.notice.text),
    button({ iconName: 'close', kind: 'quiet', small: true, 'aria-label': 'Cerrar el aviso', onClick: a.closeNotice })),
];

const nav = (m) => h('nav', { 'aria-label': 'Secciones' }, h('ul', null, m.nav.map((n) => h('li', { key: n.view },
  h('a', { href: n.href, 'aria-current': n.current ? 'page' : undefined }, icon(n.view), h('span', { class: 'nav-label' }, n.label),
    n.count > 0 && h('span', { class: 'nav-count', title: n.what }, n.count))))));

function foot(m, theme) {
  const choice = theme.choice();
  const [label, next] = THEMES[choice] ?? THEMES.auto;
  const look = designSwitch(theme.design());
  return h('div', { class: 'side-foot' },
    m.readOnly && h('p', { class: 'read-only' }, icon('lock'), h('span', null, m.readOnly)),
    m.demo && h('p', { class: 'note' }, 'Equipo de demostración: nada de lo que hagas aquí toca un sistema real.'),
    button({ label: `Tema: ${label.toLowerCase()}`, iconName: choice, kind: 'quiet', small: true, cls: 'theme', onClick: () => theme.set(next) }),
    button({ label: `Diseño: ${look.name.toLowerCase()}`, iconName: 'design', kind: 'quiet', small: true, cls: 'theme', title: look.hint, 'aria-label': look.hint, onClick: () => theme.setDesign(look.next) }),
    m.version && h('p', { class: 'note' }, `Adarve ${m.version}`));
}
