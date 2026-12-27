// Se carga antes que nada para que la página no parpadee al abrirse: pone el
// tema y el diseño elegidos. Los recuerda Adarve (look.go), que los escribe en
// <html>. Sin elegir, el tema del sistema y el primer diseño.
(function () {
  var DEFAULT = 'almenara';
  var STYLES = {
    almenara: ['tokens', 'base', 'app', 'coast', 'views', 'small'],
    plano: ['tokens', 'base', 'fort', 'app', 'views', 'narrow'],
    parte: ['tokens', 'base', 'marco', 'piezas', 'pantallas', 'estrecho'],
  };
  var root = document.documentElement;
  var dark = matchMedia('(prefers-color-scheme: dark)');
  function apply() {
    var choice = root.dataset.choice || 'auto';
    root.dataset.theme = choice === 'auto' ? (dark.matches ? 'dark' : 'light') : choice;
    try {
      localStorage.setItem('adarve-theme', choice); // para los informes que se abren desde aquí
    } catch (e) {
      // sin almacenamiento, los informes siguen al sistema
    }
  }
  function link(rel, href) {
    var el = document.createElement('link');
    el.rel = rel;
    el.href = href;
    document.head.append(el);
  }
  apply();
  var design = root.dataset.design;
  if (!Object.hasOwn(STYLES, design)) design = DEFAULT;
  root.dataset.design = design;
  link('icon', '/assets/designs/' + design + '/icon.svg');
  STYLES[design].forEach(function (name) {
    link('stylesheet', '/assets/designs/' + design + '/style/' + name + '.css');
  });
  dark.addEventListener('change', apply);
  addEventListener('adarve:theme', apply);
})();
