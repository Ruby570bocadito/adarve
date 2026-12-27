// Las direcciones van en el fragmento (#/controles?estado=fail): se pueden
// guardar y compartir, y el servidor no ve los filtros.

export const VIEWS = ['resumen', 'controles', 'plan', 'exposicion', 'historial', 'excepciones'];

export function parse(hash) {
  const [path, query = ''] = String(hash).replace(/^#?\/?/, '').split('?');
  const params = {};
  for (const [k, v] of new URLSearchParams(query)) params[k] = v;
  return { view: VIEWS.includes(path) ? path : VIEWS[0], params };
}

export function href(view, params = {}) {
  const q = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) if (v !== undefined && v !== null && v !== '') q.set(k, v);
  const s = q.toString();
  return '#/' + view + (s ? '?' + s : '');
}
