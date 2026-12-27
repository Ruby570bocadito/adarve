// Lo justo del DOM para probar core/vdom.js sin navegador.

class Node {
  constructor(doc) {
    this.ownerDocument = doc;
    this.childNodes = [];
    this.parentNode = null;
  }
  get firstChild() {
    return this.childNodes[0] ?? null;
  }
  get nextSibling() {
    const all = this.parentNode?.childNodes ?? [];
    return all[all.indexOf(this) + 1] ?? null;
  }
  get isConnected() {
    return this === this.ownerDocument.body || !!this.parentNode?.isConnected;
  }
  insertBefore(node, ref) {
    // Mover un nodo le quita el foco, como en un navegador.
    if (node.parentNode) node.parentNode.removeChild(node);
    this.childNodes.splice(ref ? this.childNodes.indexOf(ref) : this.childNodes.length, 0, node);
    node.parentNode = this;
    this.ownerDocument.moves++;
    return node;
  }
  removeChild(node) {
    const i = this.childNodes.indexOf(node);
    if (i < 0) throw new Error('no es hijo');
    this.childNodes.splice(i, 1);
    node.parentNode = null;
    const active = this.ownerDocument.activeElement;
    for (let n = active; n; n = n.parentNode) if (n === node) this.ownerDocument.activeElement = this.ownerDocument.body;
    return node;
  }
  get textContent() {
    return this.childNodes.map((n) => n.textContent).join('');
  }
}

class Text extends Node {
  constructor(doc, data) {
    super(doc);
    this.data = data;
  }
  get textContent() {
    return this.data;
  }
}

class Element extends Node {
  constructor(doc, tag, ns) {
    super(doc);
    this.tagName = tag;
    this.namespaceURI = ns;
    this.attributes = {};
    this.listeners = {};
    const props = {};
    this.style = { props, setProperty: (k, v) => (props[k] = v), removeProperty: (k) => delete props[k] };
  }
  setAttribute(k, v) {
    this.attributes[k] = String(v);
  }
  removeAttribute(k) {
    delete this.attributes[k];
  }
  addEventListener(type, fn) {
    (this.listeners[type] ??= []).push(fn);
  }
  fire(type) {
    for (const fn of this.listeners[type] ?? []) fn({ type, currentTarget: this, target: this });
  }
  focus() {
    this.ownerDocument.activeElement = this;
  }
}

export function createDocument() {
  const doc = {
    moves: 0,
    createElement: (tag) => new Element(doc, tag, 'http://www.w3.org/1999/xhtml'),
    createElementNS: (ns, tag) => new Element(doc, tag, ns),
    createTextNode: (data) => new Text(doc, data),
  };
  doc.body = doc.createElement('body');
  doc.activeElement = doc.body;
  return doc;
}
