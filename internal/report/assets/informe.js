// Lo que el informe gana con JavaScript: tema, buscador, copiar e imprimir.
// Sin él se lee y se filtra igual por estado.
(() => {
  'use strict';
  const root = document.documentElement;
  const all = (sel) => [...document.querySelectorAll(sel)];
  const one = (sel) => document.querySelector(sel);

  const theme = one('[data-theme-toggle]');
  const system = matchMedia('(prefers-color-scheme: dark)');
  const isDark = () => (root.dataset.theme ? root.dataset.theme === 'dark' : system.matches);
  const name = () => { theme.textContent = isDark() ? 'Tema claro' : 'Tema oscuro'; };
  try { root.dataset.theme = localStorage.getItem('adarve-theme') || ''; } catch { /* sin almacenamiento: manda el sistema */ }
  if (!root.dataset.theme) delete root.dataset.theme;
  theme.addEventListener('click', () => {
    root.dataset.theme = isDark() ? 'light' : 'dark';
    try { localStorage.setItem('adarve-theme', root.dataset.theme); } catch { /* se pierde al cerrar */ }
    name();
  });
  system.addEventListener('change', name);
  name();
  one('[data-print]').addEventListener('click', () => print());
  one('.tools').hidden = false;

  for (const pre of all('pre')) {
    const text = pre.textContent;
    const b = document.createElement('button');
    b.type = 'button';
    b.textContent = 'Copiar';
    b.addEventListener('click', async () => {
      await navigator.clipboard.writeText(text);
      b.textContent = 'Copiado';
      setTimeout(() => { b.textContent = 'Copiar'; }, 1500);
    });
    if (navigator.clipboard) pre.append(b);
  }

  const controls = all('.control');
  const search = one('[data-search]');
  const fold = (s) => s.normalize('NFD').replace(/[\u0300-\u036f]/g, '').toLowerCase();
  const text = new Map(controls.map((c) => [c, fold(c.dataset.find)]));
  const filter = () => {
    const words = fold(search.value).split(/\s+/).filter(Boolean);
    for (const c of controls) c.hidden = !words.every((w) => text.get(c).includes(w));
    one('[data-empty]').hidden = controls.some((c) => c.offsetParent);
  };
  if (search) {
    search.hidden = false;
    search.addEventListener('input', filter);
    for (const r of all('[name="estado"]')) r.addEventListener('change', filter);
  }

  // Un enlace a un control lo abre aunque el filtro lo tuviera escondido.
  const reveal = () => {
    const c = document.getElementById(decodeURIComponent(location.hash.slice(1)))?.closest('.control');
    if (!c) return;
    if (!c.offsetParent) {
      search.value = '';
      one('#e-todos').checked = true;
      filter();
    }
    c.open = true;
    c.scrollIntoView({ block: 'start' });
    c.querySelector('summary').focus({ preventScroll: true });
  };
  addEventListener('hashchange', reveal);
  reveal();

  // En papel, los controles que fallan salen abiertos.
  let opened = [];
  addEventListener('beforeprint', () => {
    opened = all('.control[data-state="fail"]:not([open])');
    for (const c of opened) c.open = true;
  });
  addEventListener('afterprint', () => { for (const c of opened) c.open = false; });
})();
