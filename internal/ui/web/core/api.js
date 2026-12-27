// Peticiones a la consola, cada una con el token de la sesión (session.js).

/** Un error con la explicación para quien usa la consola. */
export class ApiError extends Error {
  constructor(status, message) {
    super(message);
    this.status = status;
  }
}

/** token da el de la sesión, que se conoce después de crear esto. */
export function createApi(fetchFn, token) {
  let skew = 0;
  /** La hora del equipo, que con un túnel SSH puede no ser la de este navegador. */
  const now = () => Date.now() + skew;

  async function call(method, path, body) {
    let res;
    try {
      res = await fetchFn('/api/' + path, {
        method,
        headers: { 'X-Adarve-Token': token(), ...(body ? { 'Content-Type': 'application/json' } : {}) },
        body: body ? JSON.stringify(body) : undefined,
        credentials: 'omit',
        cache: 'no-store',
      });
    } catch {
      throw new ApiError(0, 'La consola no responde: puede que se haya cerrado en la terminal.');
    }
    // Los plazos los pone el equipo. La cabecera va en segundos: menos de dos no es un desfase.
    const theirs = Date.parse(res.headers.get('Date'));
    if (Math.abs(theirs - now()) > 2000) skew = theirs - Date.now();
    const text = await res.text();
    let data = null;
    try {
      data = text ? JSON.parse(text) : null;
    } catch {
      // Una respuesta que no es JSON solo llega con un error.
    }
    if (!res.ok) {
      if (res.status === 401) throw new ApiError(401, 'Esta página ya no vale: abre la dirección que enseña adarve ui en la terminal.');
      throw new ApiError(res.status, data?.error || `La consola ha respondido con un error (${res.status}).`);
    }
    return data;
  }
  return {
    now,
    get: (path) => call('GET', path),
    post: (path, body = {}) => call('POST', path, body),
    del: (path) => call('DELETE', path),
  };
}
