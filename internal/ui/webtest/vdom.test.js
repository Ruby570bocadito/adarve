import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createRoot, h, textOf } from '../web/core/vdom.js';
import { createDocument } from './dom.js';

function setup() {
  const doc = createDocument();
  const root = createRoot(doc.body);
  return { doc, body: doc.body, render: (n) => root.render(n) };
}
const find = (el, tag) => (el.tagName === tag ? el : (el.childNodes ?? []).map((c) => find(c, tag)).find(Boolean));

test('pinta texto, nunca HTML', () => {
  const { body, render } = setup();
  render(h('p', { title: '<b>' }, '<img src=x onerror=alert(1)>', 3, null, false, ['a', ['b']]));
  const p = body.childNodes[0];
  assert.equal(p.textContent, '<img src=x onerror=alert(1)>3ab');
  assert.ok(p.childNodes.every((c) => c.tagName === undefined));
});

test('un nombre no puede dar la vuelta al texto', () => {
  const { body, render } = setup();
  render(h('p', { title: 'a\u202eb' }, 'factura\u202efdp.exe', ' · ', 'peña'));
  const p = body.childNodes[0];
  assert.equal(p.textContent, 'factura?fdp.exe · peña');
  assert.equal(p.attributes.title, 'a?b');
  assert.equal(textOf(['a\u2066b']), 'a?b');
});

test('actualiza sin rehacer: conserva el nodo, el foco y lo escrito', () => {
  const { doc, body, render } = setup();
  const view = (extra, value) => h('div', null, extra && h('p', null, 'aviso'), h('input', { value }));
  render(view(false, 'a'));
  const input = find(body, 'input');
  input.focus();
  input.value = 'ab'; // lo escribe quien usa la página
  render(view(true, 'ab'));
  assert.equal(find(body, 'input'), input);
  assert.equal(doc.activeElement, input);
  assert.equal(input.value, 'ab');
});

test('ordena por clave moviendo los nodos y devuelve el foco', () => {
  const { doc, body, render } = setup();
  const view = (ids) => h('ul', null, ids.map((id) => h('li', { key: id }, id)));
  render(view(['a', 'b', 'c']));
  const ul = body.childNodes[0];
  const [a, , c] = ul.childNodes;
  c.focus();
  render(view(['c', 'a', 'd']));
  assert.equal(ul.textContent, 'cad');
  assert.equal(ul.childNodes[0], c);
  assert.equal(ul.childNodes[1], a);
  assert.equal(doc.activeElement, c);
  doc.moves = 0;
  render(view(['c', 'a', 'd']));
  assert.equal(doc.moves, 0, 'sin cambios no se toca nada');
});

test('los eventos usan siempre la última función', () => {
  const { body, render } = setup();
  const calls = [];
  render(h('button', { onClick: () => calls.push(1) }));
  render(h('button', { onClick: () => calls.push(2) }));
  body.childNodes[0].fire('click');
  render(h('button', {}));
  body.childNodes[0].fire('click');
  assert.deepEqual(calls, [2]);
});

test('atributos: clases, booleanos, aria, estilos y direcciones', () => {
  const { body, render } = setup();
  render(h('a', { class: ['x', false, 'y'], hidden: true, 'aria-expanded': false, style: { '--w': '3%' }, href: 'javascript:alert(1)' }));
  const a = body.childNodes[0];
  assert.deepEqual(a.attributes, { class: 'x y', hidden: '', 'aria-expanded': 'false' });
  assert.deepEqual(a.style.props, { '--w': '3%' });
  render(h('a', { href: '#/plan', style: {} }));
  assert.deepEqual(a.attributes, { href: '#/plan' });
  assert.deepEqual(a.style.props, {});
  for (const bad of ['//otra.web', 'data:text/html,x', ' javascript:x']) {
    render(h('a', { href: bad }));
    assert.equal(a.attributes.href, undefined, bad);
  }
});

test('onMount se llama una vez, con el nodo ya en la página', () => {
  const { body, render } = setup();
  const seen = [];
  const view = () => h('dialog', { onMount: (el) => seen.push(el.isConnected) });
  render(view());
  render(view());
  assert.deepEqual(seen, [true]);
  const el = body.childNodes[0];
  el.close = () => seen.push(el.isConnected);
  render(null);
  assert.deepEqual(seen, [true, true], 'un diálogo se cierra antes de quitarlo, para que devuelva el foco');
  assert.equal(body.textContent, '');
});

test('svg con su espacio de nombres', () => {
  const { body, render } = setup();
  render(h('svg', null, h('path', { d: 'M0 0' })));
  assert.match(find(body, 'path').namespaceURI, /svg/);
  assert.equal(textOf(h('p', null, 'a', h('b', null, 1))), 'a1');
});
