// La sesión: el token con el que la consola reconoce a quien la abrió. El
// navegador lo guarda para esta dirección y este puerto. No es una cookie: las
// cookies llegan a cualquier otro programa que escuche en 127.0.0.1.

const KEY = 'adarve-session';

/**
 * El token: el de la dirección (?t=), el que se consigue con su código de un
 * solo uso (?c=) o, al recargar, el guardado. La dirección se limpia para que no
 * se quede a la vista.
 */
export async function openSession({ url, clean, fetchFn, storage }) {
  const q = new URL(url).searchParams;
  const code = q.get('c');
  let token = q.get('t') ?? '';
  if (code || token) clean();
  if (code) {
    const res = await fetchFn('/api/session', { method: 'POST', body: JSON.stringify({ code }), cache: 'no-store' }).catch(() => null);
    if (res?.ok) token = (await res.json()).token;
  }
  try {
    if (token) storage().setItem(KEY, token);
    return token || (storage().getItem(KEY) ?? '');
  } catch {
    return token; // sin almacenamiento, vale hasta que se recargue la página
  }
}
