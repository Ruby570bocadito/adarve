// Une el controlador con la página: pinta, escucha la dirección y el teclado
// y lleva el foco a donde toca.

import { createRoot } from './core/vdom.js';
import { createApi } from './core/api.js';
import { createApp } from './core/app.js';
import { openSession } from './core/session.js';
import { shellModel } from './core/select.js';

// El diseño lo ha puesto theme.js. No se pinta hasta tener sus estilos: sin ellos la página daría un salto.
const design = document.documentElement.dataset.design;
const styles = [...document.querySelectorAll('link[rel="stylesheet"]')].filter((el) => !el.sheet)
  .map((el) => new Promise((ok) => { el.onload = el.onerror = ok; }));
const [{ shell }] = await Promise.all([import(`./designs/${design}/ui/shell.js`), ...styles]);

const root = createRoot(document.getElementById('app'));
const theme = {
  design: () => design,
  // Cada diseño tiene sus propios ficheros: se empieza la página de nuevo.
  setDesign: (id) => api.post('look', { design: id, theme: theme.choice() }).then(() => location.reload(), () => app.sync()),
  choice: () => document.documentElement.dataset.choice || 'auto',
  set(choice) {
    document.documentElement.dataset.choice = choice;
    dispatchEvent(new Event('adarve:theme'));
    draw();
    api.post('look', { design, theme: choice }).catch(() => {}); // si no se puede guardar, vale mientras esté abierta
  },
};

let queued = false;
let view = '';
let selected = '';
let token = '';
const api = createApi((...args) => fetch(...args), () => token);

const app = createApp({
  api,
  now: api.now,
  hash: location.hash,
  copy: (text) => navigator.clipboard.writeText(text),
  navigate(to, replace) {
    if (replace) {
      history.replaceState(null, '', to);
      app.route(to);
    } else if (location.hash !== to) {
      location.hash = to;
    }
  },
  onChange() {
    if (queued) return;
    queued = true;
    // En una pestaña oculta no hay fotogramas, pero el título debe seguir.
    if (document.hidden) setTimeout(draw, 100);
    else requestAnimationFrame(draw);
  },
});

function draw() {
  queued = false;
  const s = app.state;
  const focused = document.activeElement;
  root.render(shell(s, app.actions, theme));
  // Si se va lo que tenía el foco, se sigue desde el contenido y no desde el principio de la página.
  if (focused !== document.body && document.activeElement === document.body) document.getElementById('contenido')?.focus({ preventScroll: true });
  document.title = shellModel(s).title;
  if (s.route.view !== view) {
    if (view) {
      scrollTo(0, 0);
      document.querySelector('h1')?.focus({ preventScroll: true });
    }
    view = s.route.view;
  }
  const id = s.route.params.id ?? '';
  if (id !== selected) {
    // Quien abre un detalle con el teclado sigue leyendo en él.
    if (id && byKeyboard) document.querySelector('[data-detail] [tabindex="-1"]')?.focus();
    else if (!id && byKeyboard) document.querySelector(`[data-row="${CSS.escape(selected)}"]`)?.focus();
    selected = id;
  }
}

let byKeyboard = false;
addEventListener('pointerdown', () => (byKeyboard = false), true);
addEventListener('keydown', (ev) => {
  byKeyboard = true;
  if (ev.key === 'Escape' && !app.state.dialog && app.state.route.params.id) app.actions.params({ id: '' });
  const typing = ev.target.closest?.('input, textarea, select, [contenteditable]');
  if (ev.key === '/' && !typing && !ev.ctrlKey && !ev.metaKey) {
    const search = document.querySelector('[data-search]');
    if (search) {
      ev.preventDefault();
      search.focus();
      search.select();
    }
  }
}, true);
addEventListener('hashchange', () => app.route(location.hash));

let synced = Date.now();
setInterval(() => {
  const s = app.state;
  const busy = s.job?.confirm || s.dialog?.action;
  if (busy || api.now() - s.now > 30_000) app.tick();
  if (!document.hidden && Date.now() - synced > 60_000) {
    synced = Date.now();
    app.sync();
  }
}, 1000);

app.tick();
token = await openSession({
  url: location.href,
  clean: () => history.replaceState(null, '', location.pathname + location.hash),
  fetchFn: (...args) => fetch(...args),
  storage: () => localStorage,
});
app.start();
