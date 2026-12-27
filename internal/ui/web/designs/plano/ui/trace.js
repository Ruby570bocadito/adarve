// El trazado de la muralla: de cuántos controles tiene cada categoría sale un
// recinto cerrado, con un lienzo por categoría y un baluarte en cada esquina.
// Solo geometría, sin colores ni textos ni nada del informe, para probarla suelta.
//
// La medida es la piedra: un control ocupa 1 a lo largo de su lienzo, así que un
// lienzo de n controles mide exactamente n. Al final todo se escala a la caja.
// Si una categoría pesa mucho más que las demás, su lienzo se quiebra en tramos con
// una torre en cada quiebro: sigue midiendo n, pero rodea en vez de aplastar el recinto.

const RAD = Math.PI / 180;
const THICK = 1.9; // grueso del muro
const BAND = 1.25; // grueso del terraplén de los baluartes, que es solo dibujo
const GORGE = 2.5; // de la esquina del polígono al arranque del flanco
const TOWER = 1.3; // lo mismo en la torre de un quiebro, por delante del muro
const FLANK = 0.8; // largo del flanco, en gargantas
const LEAN = 10 * RAD; // lo que el flanco se abre respecto a la perpendicular del lienzo
const DITCH = 1.7; // ancho del foso
const RAVELIN = 4; // con menos controles que estos, ante el lienzo no cabe un revellín
const WAY = 0.7; // ancho del camino cubierto
const GLACIS = 1.5; // largo de los trazos del glacis
const MOST = 0.3; // un lado no puede llevarse más que esto del perímetro
const FEW = 3; // ni un tramo quedarse en menos controles que estos

const add = (a, b, k = 1) => [a[0] + b[0] * k, a[1] + b[1] * k];
const sub = (a, b) => [a[0] - b[0], a[1] - b[1]];
const lerp = (a, b, t) => add(a, sub(b, a), t);
const mid = (a, b) => lerp(a, b, 0.5);
const size = (a) => Math.hypot(a[0], a[1]);
const unit = (a) => { const l = size(a) || 1; return [a[0] / l, a[1] / l]; };
const cross = (a, b) => a[0] * b[1] - a[1] * b[0];
const turn = (a, rad) => [a[0] * Math.cos(rad) - a[1] * Math.sin(rad), a[0] * Math.sin(rad) + a[1] * Math.cos(rad)];
/** Hacia fuera de un tramo que recorre el recinto en el sentido de las agujas del reloj. */
const outward = (d) => [d[1], -d[0]];

/** Donde se cortan la recta que pasa por p con dirección d y la que pasa por q con dirección e. */
function meet(p, d, q, e) {
  const k = cross(d, e);
  return Math.abs(k) < 1e-6 ? mid(p, q) : add(p, d, cross(sub(q, p), e) / k);
}

/** La misma línea a una distancia dada hacia fuera (o hacia dentro si es negativa), con las esquinas a inglete. */
export function offset(line, by, closed = true) {
  const n = line.length;
  return line.map((p, i) => {
    const before = closed || i > 0 ? unit(sub(p, line[(i + n - 1) % n])) : null;
    const after = closed || i < n - 1 ? unit(sub(line[(i + 1) % n], p)) : null;
    const [d, e] = [before ?? after, after ?? before];
    return meet(add(p, outward(d), by), d, add(p, outward(e), by), e);
  });
}

/**
 * El orden de los lienzos en el sentido de las agujas del reloj, con el más largo arriba:
 * los largos se reparten y los cortos van entre ellos, para que el fuerte quede equilibrado.
 */
function arrange(counts) {
  const order = counts.map((n, i) => i).sort((a, b) => counts[b] - counts[a] || a - b);
  const long = order.slice(0, Math.ceil(order.length / 2));
  const short = order.slice(long.length).reverse();
  // Los largos alternan a un lado y a otro del primero: así el peso queda repartido.
  const sides = [];
  long.forEach((i, k) => (k % 2 ? sides.unshift(i) : sides.push(i)));
  const ring = sides.flatMap((i, k) => (short[k] === undefined ? [i] : [i, short[k]]));
  const top = ring.indexOf(order[0]);
  return [...ring.slice(top), ...ring.slice(0, top)];
}

/** En cuántos tramos va cada lienzo para que ningún lado aplaste el recinto. */
export function folds(counts) {
  const most = MOST * counts.reduce((sum, n) => sum + n + 2 * GORGE, 0);
  return counts.map((n) => Math.max(1, Math.min(Math.floor(n / FEW), Math.ceil((n + 2 * GORGE) / most))));
}

/** El radio de la circunferencia que pasa por las esquinas de un polígono con esos lados. */
function radius(sides) {
  let lo = Math.max(...sides) / 2;
  let hi = sides.reduce((a, b) => a + b, 0);
  for (let i = 0; i < 60; i++) {
    const r = (lo + hi) / 2;
    if (sides.reduce((a, l) => a + 2 * Math.asin(Math.min(1, l / (2 * r))), 0) > 2 * Math.PI) lo = r;
    else hi = r;
  }
  return hi;
}

/** El polígono de esos lados con las esquinas en una circunferencia y los `first` primeros centrados arriba. */
function polygon(sides, first) {
  const r = radius(sides);
  const angles = sides.map((l) => 2 * Math.asin(Math.min(1, l / (2 * r))));
  let at = -Math.PI / 2 - angles.slice(0, first).reduce((a, b) => a + b, 0) / 2;
  return { angles, corners: angles.map((a) => { const p = [r * Math.cos(at), r * Math.sin(at)]; at += a; return p; }) };
}

/** El centro de gravedad de un polígono: ahí va la plaza, aunque un lado pese más que otros. */
function centroid(points) {
  let [x, y, area] = [0, 0, 0];
  points.forEach((p, i) => {
    const q = points[(i + 1) % points.length];
    const k = cross(p, q);
    [x, y, area] = [x + (p[0] + q[0]) * k, y + (p[1] + q[1]) * k, area + k];
  });
  return [x / (3 * area), y / (3 * area)];
}

/** Un baluarte entre dos tramos: garganta, flancos y caras. Las torres son iguales, con menos garganta. */
function bastion(before, after, g) {
  const a = add(after.a, before.d, -g);
  const b = add(after.a, after.d, g);
  const sa = add(a, turn(before.m, LEAN), g * FLANK);
  const sb = add(b, turn(after.m, -LEAN), g * FLANK);
  // El ángulo de la punta sigue al del polígono: agudo en un cuadrado, más abierto con muchos lados.
  const inner = Math.PI - Math.acos(Math.max(-1, Math.min(1, before.d[0] * after.d[0] + before.d[1] * after.d[1])));
  const point = Math.min(82 * RAD, 34 * RAD + inner / 3);
  const tip = add(mid(sa, sb), unit(add(before.m, after.m)), size(sub(sb, sa)) / 2 / Math.tan(point / 2));
  const outer = [a, sa, tip, sb, b];
  return { tip, outer, inner: offset(outer, -BAND * Math.min(1, g / GORGE), false) };
}

/** El revellín: la punta de flecha que cubre un lienzo largo desde el otro lado del foso. */
function ravelin(w, deep) {
  const half = Math.min(w.n * 0.36, 2.9) + 0.4;
  const foot = add(w.mid, w.m, deep + DITCH);
  const sides = [-1, 1].map((k) => add(add(foot, w.d, half * k), w.m, half * 0.32));
  const outer = [sides[0], add(foot, w.m, half * 0.32 + half * 1.3), sides[1]];
  // El rayado acaba en la gola, no en la perpendicular de la cara: por dentro, ni un trazo fuera.
  const inner = offset(outer, -BAND * 0.8, false);
  for (const k of [0, 2]) inner[k] = meet(inner[k], sub(inner[1], inner[k]), foot, sub(outer[k], foot));
  return { tip: outer[1], foot, outer, inner };
}

/**
 * Una línea paralela a las obras a distancia r: dobla en arco ante cada punta y se
 * quiebra hacia dentro donde se cruzan las paralelas de dos caras vecinas.
 */
function around(points, r) {
  const n = points.length;
  const side = (from, to) => { const d = unit(sub(to, from)); return { p: add(from, outward(d), r), d }; };
  return points.flatMap((w, i) => {
    const next = points[(i + 1) % n];
    const [come, go] = [side(w.left, w.tip), side(w.tip, w.right)];
    const start = Math.atan2(-come.d[0], come.d[1]);
    let sweep = Math.atan2(-go.d[0], go.d[1]) - start;
    while (sweep < 0) sweep += 2 * Math.PI;
    const steps = Math.max(1, Math.round(sweep / (12 * RAD)));
    const arc = Array.from({ length: steps + 1 }, (_, k) => add(w.tip, [Math.cos(start + (sweep * k) / steps), Math.sin(start + (sweep * k) / steps)], r));
    const other = side(next.left, next.tip);
    return [...arc, meet(go.p, go.d, other.p, other.d)];
  });
}

/** Los tramos de cada lienzo, con sus controles repartidos por igual, y las esquinas donde se juntan. */
function legsOf(ring) {
  const parts = folds(ring.map((s) => s.n));
  const legs = ring.flatMap((s, of) => Array.from({ length: parts[of] }, (_, k) => {
    const [from, to] = [k, k + 1].map((j) => Math.round((s.n * j) / parts[of]));
    // Un lienzo sin controles también separa sus dos baluartes.
    return { of, n: to - from, long: Math.max(1, to - from), first: k === 0, last: k === parts[of] - 1 };
  }));
  // En un quiebro el muro deja libre la esquina, lo justo para que las piedras no se pisen por
  // dentro. Eso alarga los lados y cambia los ángulos: se repite hasta que lo dejado basta.
  let joint = 0;
  let shape;
  for (let k = 0; k < 30; k++) {
    shape = polygon(legs.map((l) => (l.first ? GORGE : joint) + l.long + (l.last ? GORGE : joint)), parts[0]);
    const need = Math.max(0, ...legs.map((l, i) => (l.last ? 0 : THICK * Math.tan((shape.angles[i] + shape.angles[i + 1]) / 4))));
    if (need <= joint) break;
    joint = need * 1.01;
  }
  return legs.map((l, i) => {
    const [a, b] = [shape.corners[i], shape.corners[(i + 1) % legs.length]];
    const d = unit(sub(b, a));
    const start = add(a, d, l.first ? GORGE : joint);
    return { ...l, a, b, d, m: outward(d), start, mid: add(start, d, l.long / 2) };
  });
}

/**
 * El recinto entero.
 *   stretches  [{ id, n }]: un lienzo por elemento, con n controles
 *   width, height, pad  la caja en la que tiene que caber
 * Devuelve las medidas ya en la caja: lienzos con sus piedras, baluartes y obras de fuera.
 */
export function trace(stretches, { width = 600, height = 600, pad = 0 } = {}) {
  // Con menos de cuatro categorías no hay recinto: se cierra con lienzos sin controles.
  const all = [...stretches];
  while (all.length < 4) all.push({ id: null, n: 0 });
  const ring = arrange(all.map((s) => s.n)).map((i) => all[i]);
  const legs = legsOf(ring);
  const before = (i) => legs[(i + legs.length - 1) % legs.length];

  const bastions = legs.map((w, i) => bastion(before(i), w, w.first ? GORGE : TOWER));
  const deep = GORGE * FLANK * Math.cos(LEAN);
  const ravelins = legs.map((w) => (w.n >= RAVELIN ? ravelin(w, deep) : null));
  // Las obras de fuera, en orden: cada baluarte y, si lo hay, el revellín del tramo que le sigue.
  const works = bastions.flatMap((b, i) => [
    { left: b.outer[1], tip: b.tip, right: b.outer[3] },
    ...(ravelins[i] ? [{ left: ravelins[i].outer[0], tip: ravelins[i].tip, right: ravelins[i].outer[2] }] : []),
  ]);
  const ditch = around(works, DITCH);
  const way = around(works, DITCH + WAY);
  const field = around(works, DITCH + WAY + GLACIS);

  // A la caja: misma escala en los dos sentidos y el dibujo centrado.
  const xs = field.map((p) => p[0]);
  const ys = field.map((p) => p[1]);
  const [x0, x1, y0, y1] = [Math.min(...xs), Math.max(...xs), Math.min(...ys), Math.max(...ys)];
  const u = Math.min((width - 2 * pad) / (x1 - x0), (height - 2 * pad) / (y1 - y0));
  const fit = (p) => [(p[0] - (x0 + x1) / 2) * u + width / 2, (p[1] - (y0 + y1) / 2) * u + height / 2];
  const block = (w, k) => [[k, 0], [k + 1, 0], [k + 1, THICK], [k, THICK]].map(([t, d]) => fit(add(add(w.start, w.d, t), w.m, -d)));
  const work = (b) => ({ tip: fit(b.tip), outer: b.outer.map(fit), inner: b.inner.map(fit), foot: b.foot && fit(b.foot) });
  const center = centroid(legs.map((w) => w.a));
  const reach = Math.max(...field.map((p) => size(sub(p, center))));
  const beyond = (p) => add(center, unit(sub(p, center)), reach);
  return {
    unit: u, thick: THICK * u, center: fit(center),
    // Lo que queda libre alrededor del centro hasta el muro más cercano.
    free: u * (Math.min(...legs.map((w) => cross(w.d, sub(center, w.a)))) - THICK),
    stretches: ring.map((s, of) => {
      const own = legs.filter((w) => w.of === of);
      const [l, r] = [own[Math.ceil(own.length / 2) - 1], own[Math.floor(own.length / 2)]];
      const m = unit(add(l.m, r.m));
      return {
        id: s.id, n: s.n, m, d: [-m[1], m[0]],
        // La mitad del lienzo: en un tramo o, si son pares, en el quiebro del medio.
        middle: fit(l === r ? l.mid : r.a),
        line: [own[0].start, ...own.slice(1).map((w) => w.a), add(own.at(-1).start, own.at(-1).d, own.at(-1).long)].map(fit),
        stones: own.flatMap((w) => Array.from({ length: w.n }, (_, k) => block(w, k))),
        // La cuña de terreno que le toca, del centro al campo: es lo que se señala.
        sector: [center, ...own.flatMap((w) => [beyond(w.a), beyond(w.mid)]), beyond(own.at(-1).b)].map(fit),
      };
    }),
    bastions: bastions.map(work), ravelins: ravelins.filter(Boolean).map(work),
    ditch: ditch.map(fit), way: way.map(fit), field: field.map(fit),
  };
}

/** A qué distancia, saliendo de p en la dirección m, se cruza un contorno cerrado por última vez. */
export function cast(line, p, m) {
  let far = 0;
  line.forEach((a, i) => {
    const e = sub(line[(i + 1) % line.length], a);
    const k = cross(m, e);
    if (Math.abs(k) < 1e-9) return;
    const along = cross(sub(a, p), e) / k;
    const on = cross(sub(a, p), m) / k;
    if (on >= 0 && on <= 1) far = Math.max(far, along);
  });
  return far;
}

/** De dónde a dónde llega un contorno, en horizontal, dentro de una franja. */
function extent(line, y0, y1) {
  const xs = [];
  line.forEach((p, i) => {
    const q = line[(i + 1) % line.length];
    const [a, b] = p[1] <= q[1] ? [p, q] : [q, p];
    if (b[1] < y0 || a[1] > y1) return;
    const at = (y) => (b[1] - a[1] < 1e-6 ? [a[0], b[0]] : [a[0] + ((b[0] - a[0]) * (y - a[1])) / (b[1] - a[1])]);
    xs.push(...at(Math.max(a[1], y0)), ...at(Math.min(b[1], y1)));
  });
  return [Math.min(...xs), Math.max(...xs)];
}

/** Separa valores ya ordenados para que disten al menos `step`, moviéndolos lo menos posible. */
export function spread(values, step, lo, hi) {
  const groups = [];
  values.forEach((v, i) => {
    let g = { sum: v - i * step, n: 1 };
    while (groups.length && groups.at(-1).sum / groups.at(-1).n > g.sum / g.n) { const p = groups.pop(); g = { sum: p.sum + g.sum, n: p.n + g.n }; }
    groups.push(g);
  });
  const flat = groups.flatMap((g) => Array(g.n).fill(g.sum / g.n));
  return flat.map((v, i) => Math.max(lo, Math.min(v, hi - (values.length - 1) * step)) + i * step);
}

/**
 * Dónde va el rótulo de cada lienzo: fuera del recinto, pegado a su contorno, sin pisar a
 * otro, y con el punto del contorno al que apunta su línea.
 */
export function captions(t, { width, height, line = 38, air = 10 }) {
  const out = t.stretches.map((s) => {
    return { id: s.id, to: add(s.middle, s.m, cast(t.field, s.middle, s.m)), side: Math.abs(s.m[0]) < 0.12 ? 0 : Math.sign(s.m[0]) };
  });
  // Los que miran arriba o abajo van al lado que tenga menos rótulos.
  for (const c of out) if (!c.side) c.side = out.filter((x) => x.side > 0).length > out.filter((x) => x.side < 0).length ? -1 : 1;
  for (const side of [-1, 1]) {
    const own = out.filter((c) => c.side === side).sort((a, b) => a.to[1] - b.to[1]);
    const ys = spread(own.map((c) => c.to[1]), line, line / 2, height - line / 2);
    own.forEach((c, i) => {
      const [lo, hi] = extent(t.field, ys[i] - line / 2, ys[i] + line / 2);
      c.at = [Number.isFinite(lo) ? (side < 0 ? lo - air : hi + air) : c.to[0] + side * air, ys[i]];
    });
  }
  return out;
}

const f = (n) => String(Math.round(n * 100) / 100);

/** Una lista de puntos como trazo de SVG. */
export const path = (points, closed = true) => 'M' + points.map((p) => `${f(p[0])} ${f(p[1])}`).join('L') + (closed ? 'Z' : '');

/** Rayado de una línea a su paralela, cada `step`; `reach` acorta los trazos por turnos. */
export function hatch(line, other, step, { closed = false, reach = [1] } = {}) {
  let out = '';
  let turnOf = 0;
  const last = closed ? line.length : line.length - 1;
  for (let i = 0; i < last; i++) {
    const k = (i + 1) % line.length;
    const long = Math.max(size(sub(line[k], line[i])), size(sub(other[k], other[i])));
    const count = Math.max(long > step / 2 ? 1 : 0, Math.round(long / step));
    for (let j = 0; j < count; j++) {
      const t = (j + 0.5) / count;
      const p = lerp(line[i], line[k], t);
      out += path([p, lerp(p, lerp(other[i], other[k], t), reach[turnOf++ % reach.length])], false);
    }
  }
  return out;
}

/** El menor círculo que abarca otros dos. */
function wrap(a, b) {
  const d = Math.hypot(b.at[0] - a.at[0], b.at[1] - a.at[1]);
  if (d + b.r <= a.r) return a;
  if (d + a.r <= b.r) return b;
  const r = (d + a.r + b.r) / 2;
  const k = (r - a.r) / d;
  return { at: [a.at[0] + (b.at[0] - a.at[0]) * k, a.at[1] + (b.at[1] - a.at[1]) * k], r };
}

/** Un círculo de radio r por punto; los que se pisarían se juntan en uno que los abarca. */
export function rings(points, r) {
  const out = [];
  for (const at of points) {
    let c = { at, r };
    for (;;) {
      const i = out.findIndex((o) => Math.hypot(o.at[0] - c.at[0], o.at[1] - c.at[1]) < o.r + c.r);
      if (i < 0) break;
      c = wrap(out.splice(i, 1)[0], c);
    }
    out.push(c);
  }
  return out;
}
