// DOM virtual mínimo. Las vistas son funciones puras que devuelven nodos h()
// y cada actualización aplica solo las diferencias: el foco, la selección y
// el desplazamiento sobreviven.
//
// Todo texto se escribe como nodo de texto. No hay ninguna forma de insertar
// HTML, ni a propósito: los datos salen del sistema auditado y no son de fiar.

const SVG = 'http://www.w3.org/2000/svg';
const TEXT = '#text';

/**
 * Crea un nodo. Los hijos pueden ser nodos, textos, números o listas; null,
 * undefined y los booleanos dejan un hueco, para que un trozo condicional no
 * desplace a sus hermanos.
 */
export function h(tag, props, ...children) {
  const p = props || {};
  return { tag, key: p.key ?? null, props: p, children: normalize(children, []) };
}

/** Lo que se lee es lo que hay: sin los caracteres que dan la vuelta al texto («factura\u202efdp.exe» parecería «facturaexe.pdf»). */
const plain = (v) => String(v).replace(/[\u2028-\u202e\u2066-\u2069]/g, '?');

function normalize(list, out) {
  for (const c of list) {
    if (Array.isArray(c)) normalize(c, out);
    else if (c !== null && typeof c === 'object') out.push(c);
    else out.push({ tag: TEXT, key: null, value: c === undefined || c === null || typeof c === 'boolean' ? '' : plain(c) });
  }
  return out;
}

/** Prepara container para pintar en él: render(nodo) lo deja como dice el nodo. */
export function createRoot(container) {
  const doc = container.ownerDocument;
  let kids = [];
  let mounted = [];
  const ctx = { doc, mount: (fn, el) => mounted.push([fn, el]) };
  return {
    render(node) {
      const active = doc.activeElement;
      kids = patchKids(ctx, container, kids, normalize([node], []), false);
      // Mover un nodo de sitio le quita el foco: se le devuelve.
      if (active && active !== doc.activeElement && active !== doc.body && active.isConnected) active.focus({ preventScroll: true });
      const now = mounted;
      mounted = [];
      for (const [fn, el] of now) fn(el);
    },
  };
}

// Una instancia es un nodo ya puesto en la página: {node, el, kids}.
function create(ctx, node, svg) {
  if (node.tag === TEXT) return { node, el: ctx.doc.createTextNode(node.value), kids: [] };
  const inSvg = svg || node.tag === 'svg';
  const el = inSvg ? ctx.doc.createElementNS(SVG, node.tag) : ctx.doc.createElement(node.tag);
  // Los hijos van antes: un <select> necesita sus opciones para tener valor.
  const kids = patchKids(ctx, el, [], node.children, inSvg);
  setProps(el, {}, node.props);
  if (node.props.onMount) ctx.mount(node.props.onMount, el);
  return { node, el, kids };
}

function update(ctx, inst, node, svg) {
  if (node === inst.node) return;
  if (node.tag === TEXT) {
    if (node.value !== inst.node.value) inst.el.data = node.value;
  } else {
    const inSvg = svg || node.tag === 'svg';
    inst.kids = patchKids(ctx, inst.el, inst.kids, node.children, inSvg);
    setProps(inst.el, inst.node.props, node.props);
  }
  inst.node = node;
}

function patchKids(ctx, parent, old, nodes, svg) {
  const keyed = new Map();
  const free = [];
  for (const inst of old) {
    if (inst.node.key !== null) keyed.set(inst.node.key, inst);
    else free.push(inst);
  }
  let next = 0;
  const reused = new Set();
  const match = nodes.map((node) => {
    const inst = node.key !== null ? keyed.get(node.key) : free[next++];
    if (!inst || inst.node.tag !== node.tag || reused.has(inst)) return null;
    reused.add(inst);
    return inst;
  });
  for (const inst of old) {
    if (reused.has(inst)) continue;
    inst.el.close?.(); // un diálogo devuelve el foco a donde estaba al cerrarse, no al quitarlo
    parent.removeChild(inst.el);
  }
  let cursor = parent.firstChild;
  return nodes.map((node, i) => {
    let inst = match[i];
    if (inst) update(ctx, inst, node, svg);
    else inst = create(ctx, node, svg);
    if (inst.el === cursor) cursor = cursor.nextSibling;
    else parent.insertBefore(inst.el, cursor);
    return inst;
  });
}

const handlers = new WeakMap();

function dispatch(ev) {
  const fn = handlers.get(ev.currentTarget)?.[ev.type];
  if (fn) fn(ev);
}

// Propiedades que hay que comparar con lo que hay en la página y no con lo
// que se pintó la última vez: las cambia quien la usa.
const LIVE = new Set(['value', 'checked', 'indeterminate']);

function setProps(el, before, after) {
  for (const name of new Set([...Object.keys(before), ...Object.keys(after)])) {
    const was = before[name];
    const is = after[name];
    if (name === 'key' || name === 'onMount') continue;
    if (LIVE.has(name)) {
      if (is !== undefined && el[name] !== is) el[name] = is;
    } else if (name.startsWith('on')) {
      const type = name.slice(2).toLowerCase();
      const set = handlers.get(el) || {};
      if (is && !(type in set)) el.addEventListener(type, dispatch);
      set[type] = is;
      handlers.set(el, set);
    } else if (name === 'style') {
      setStyle(el, was || {}, is || {});
    } else if (name === 'class') {
      const cls = Array.isArray(is) ? is.filter(Boolean).join(' ') : is;
      if (cls) el.setAttribute('class', cls);
      else el.removeAttribute('class');
    } else if (was !== is) {
      setAttr(el, name, is);
    }
  }
}

function setAttr(el, name, value) {
  const on = name.startsWith('aria-') || name.startsWith('data-');
  if (value === undefined || value === null || (value === false && !on)) el.removeAttribute(name);
  else if (name === 'href' && !/^(#|\/(?!\/)|https?:\/\/)/i.test(String(value))) el.removeAttribute(name);
  else el.setAttribute(name, value === true && !on ? '' : plain(value));
}

// Los estilos van por CSSOM: la CSP no admite el atributo style.
function setStyle(el, was, is) {
  for (const name of new Set([...Object.keys(was), ...Object.keys(is)])) {
    if (was[name] === is[name]) continue;
    if (is[name] === undefined || is[name] === null) el.style.removeProperty(name);
    else el.style.setProperty(name, String(is[name]));
  }
}

/** El texto de un nodo, sin la página: para pruebas y para copiar. */
export function textOf(node) {
  if (node === null || node === undefined || typeof node === 'boolean') return '';
  if (Array.isArray(node)) return node.map(textOf).join('');
  if (typeof node !== 'object') return plain(node);
  return node.tag === TEXT ? node.value : node.children.map(textOf).join('');
}
