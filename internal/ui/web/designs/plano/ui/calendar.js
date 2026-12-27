// Una escala de tiempo por meses. Cuentas sueltas, sin página: así se prueban solas.

const MONTHS = ['ene', 'feb', 'mar', 'abr', 'may', 'jun', 'jul', 'ago', 'sep', 'oct', 'nov', 'dic'];
const MOST = 6; // los rótulos que caben en un móvil

const month = (d, by = 0) => new Date(d.getFullYear(), d.getMonth() + by, 1);

/** Los meses enteros que cubren esos días y hoy; si son muchos, se rotula uno de cada tantos. */
export function calendar(days, now) {
  const start = month(new Date(Math.min(now, ...days)));
  const end = month(new Date(Math.max(now, ...days)), 1);
  const months = (end.getFullYear() - start.getFullYear()) * 12 + end.getMonth() - start.getMonth();
  const step = [1, 2, 3, 6].find((n) => months / n <= MOST) ?? 12 * Math.ceil(months / 12 / MOST);
  const at = (t) => (t - start) / (end - start);
  let year = 0;
  const ticks = Array.from({ length: Math.ceil(months / step) }, (_, i) => {
    const d = month(start, i * step);
    const label = MONTHS[d.getMonth()] + (d.getFullYear() === year ? '' : ` ${d.getFullYear()}`);
    year = d.getFullYear();
    return { at: at(d.getTime()), label };
  });
  return { at, ticks };
}
