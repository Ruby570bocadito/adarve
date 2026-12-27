// Números, fechas y frases en español.

const nf = new Intl.NumberFormat('es-ES');
export const num = (n) => nf.format(n);
export const plural = (n, one, many) => `${num(n)} ${n === 1 ? one : many}`;

/** +5, −3 o 0, con el signo menos de verdad. */
export const signed = (n) => (n > 0 ? '+' : n < 0 ? '−' : '') + num(Math.abs(n));

/** «a», «a y b», «a, b y c» (y «e» delante de i). */
export function list(items) {
  if (items.length < 2) return items.join('');
  const last = items[items.length - 1];
  return items.slice(0, -1).join(', ') + (/^h?i(?!e)/i.test(last) ? ' e ' : ' y ') + last;
}

/** t en milisegundos. Un día sin hora («2027-02-11») es su mediodía aquí: a medianoche de Londres, en América aún es el día antes. */
export const time = (t) => (t instanceof Date ? t.getTime() : typeof t === 'number' ? t : Date.parse(/^\d{4}-\d\d-\d\d$/.test(t) ? `${t}T12:00:00` : t));
const fmt = (opts) => {
  const f = new Intl.DateTimeFormat('es-ES', opts);
  return (t) => (Number.isFinite(time(t)) ? f.format(time(t)) : '—');
};
export const dateTime = fmt({ day: 'numeric', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit' });
export const date = fmt({ day: 'numeric', month: 'short', year: 'numeric' });
export const day = fmt({ day: 'numeric', month: 'short' });
export const clock = fmt({ hour: '2-digit', minute: '2-digit' });

const DAY = 86_400_000;
const midnight = (ms) => new Date(ms).setHours(0, 0, 0, 0);

/** «ahora mismo», «hace 5 min», «hace 3 h», «ayer», «hace 4 días», «el 3 oct 2026». */
export function ago(t, now) {
  const ms = now - time(t);
  if (!Number.isFinite(ms)) return '—';
  if (ms < 60_000) return 'ahora mismo';
  if (ms < 3_600_000) return `hace ${Math.floor(ms / 60_000)} min`;
  const days = Math.round((midnight(now) - midnight(time(t))) / DAY);
  if (days === 0) return `hace ${Math.floor(ms / 3_600_000)} h`;
  if (days === 1) return 'ayer';
  if (days < 30) return `hace ${days} días`;
  return 'el ' + date(t);
}

/** Lo que falta, como 1:05. */
export function countdown(ms) {
  const s = Math.max(0, Math.ceil(ms / 1000));
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;
}

export function duration(ms) {
  if (ms < 1000) return `${ms} ms`;
  if (ms < 60_000) return `${num(Math.round(ms / 100) / 10)} s`;
  return `${Math.floor(ms / 60_000)} min ${Math.round((ms % 60_000) / 1000)} s`;
}

export const capital = (s) => s.charAt(0).toUpperCase() + s.slice(1);
