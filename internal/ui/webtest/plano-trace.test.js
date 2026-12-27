// El trazado, suelto: node --test lab/plano/pruebas/trace.test.js

import assert from 'node:assert/strict';
import { test } from 'node:test';
import { captions, cast, folds, rings, spread, trace } from '../web/designs/plano/ui/trace.js';

const CASES = {
  'web-01': [12, 10, 8, 8, 7, 6, 6, 2, 1, 1, 1, 1],
  'pc-07': [12, 11, 11, 10, 7, 7, 6, 2, 2, 1],
  'cinco parecidas': [14, 9, 9, 6, 5],
  'cinco sueltas': [1, 1, 1, 1, 1],
  'cinco muy desiguales': [40, 1, 1, 1, 1],
  'una que se lo lleva todo': [58, 1, 1, 1, 2],
  'dos enormes': [40, 38, 1, 1, 1],
  'siete con una grande': [28, 12, 8, 4, 4, 4, 3],
  'una enorme y once sueltas': [60, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1],
  'doce iguales': Array(12).fill(6),
  'doce sueltas': Array(12).fill(1),
  'una sola': [9],
  'tres': [5, 4, 3],
};
const build = (counts, box = { width: 560, height: 560 }) => trace(counts.map((n, i) => ({ id: `c${i}`, n })), box);
const dist = (a, b) => Math.hypot(a[0] - b[0], a[1] - b[1]);
const near = (a, b, what, eps = 1e-6) => assert.ok(Math.abs(a - b) <= eps * Math.max(1, Math.abs(b)), `${what}: ${a} y ${b}`);

/** ¿Se pisan dos cuadriláteros? Ejes separadores, con un pelo de margen para los que se tocan. */
function overlap(p, q) {
  for (const shape of [p, q]) {
    for (let i = 0; i < shape.length; i++) {
      const a = shape[i];
      const b = shape[(i + 1) % shape.length];
      const axis = [b[1] - a[1], a[0] - b[0]];
      const span = (s) => s.map((v) => (v[0] * axis[0] + v[1] * axis[1]) / Math.hypot(...axis));
      const [x, y] = [span(p), span(q)];
      if (Math.max(...x) <= Math.min(...y) + 1e-6 || Math.max(...y) <= Math.min(...x) + 1e-6) return false;
    }
  }
  return true;
}

/** ¿Se cortan los segmentos ab y cd? */
function meets(a, b, c, d) {
  const side = (p, q, r) => (q[0] - p[0]) * (r[1] - p[1]) - (q[1] - p[1]) * (r[0] - p[0]);
  return side(a, b, c) * side(a, b, d) < 0 && side(c, d, a) * side(c, d, b) < 0;
}

const edges = (line, closed) => line.slice(0, closed ? undefined : -1).map((p, i) => [p, line[(i + 1) % line.length]]);
const cuts = (one, other) => one.some(([a, b]) => other.some(([c, d]) => meets(a, b, c, d)));

for (const [name, counts] of Object.entries(CASES)) {
  const t = build(counts);
  const stones = t.stretches.flatMap((s) => s.stones);

  test(`${name}: un lienzo por categoría y una piedra por control`, () => {
    const real = t.stretches.filter((s) => s.id !== null);
    assert.deepEqual(real.map((s) => s.id).sort(), counts.map((_, i) => `c${i}`).sort());
    for (const s of real) assert.equal(s.stones.length, counts[Number(s.id.slice(1))]);
    assert.ok(t.stretches.length >= 4, 'con menos de cuatro lados no hay recinto');
  });

  test(`${name}: el largo es proporcional a los controles`, () => {
    for (const s of t.stretches) {
      for (const q of s.stones) near(dist(q[0], q[1]), t.unit, `piedra de ${s.id}`);
      // Las piedras van seguidas y solo se separan en los quiebros.
      const jumps = s.stones.slice(1).filter((q, i) => dist(s.stones[i][1], q[0]) > 1e-6).length;
      assert.equal(jumps, s.line.length - 2, `saltos en ${s.id}`);
    }
  });

  test(`${name}: el recinto cierra`, () => {
    let leg = 0;
    for (const s of t.stretches) {
      // Cada lienzo empieza donde acaba el baluarte anterior y acaba donde empieza el siguiente.
      near(dist(s.line[0], t.bastions[leg].outer[4]), 0, 'principio');
      leg += s.line.length - 1;
      near(dist(s.line.at(-1), t.bastions[leg % t.bastions.length].outer[0]), 0, 'final');
    }
    assert.equal(leg, t.bastions.length);
  });

  test(`${name}: nada se pisa ni se sale de la caja`, () => {
    for (let i = 0; i < stones.length; i++) for (let j = i + 1; j < stones.length; j++) assert.ok(!overlap(stones[i], stones[j]), `se pisan las piedras ${i} y ${j}`);
    const works = [...t.bastions, ...t.ravelins].map((b) => edges(b.outer));
    works.forEach((a, i) => works.slice(i + 1).forEach((b, k) => assert.ok(!cuts(a, b), `se cruzan las obras ${i} y ${i + 1 + k}`)));
    for (const { outer, inner, foot } of t.ravelins) for (const k of [0, 2]) near(dist(outer[k], inner[k]) + dist(inner[k], foot), dist(outer[k], foot), 'el rayado se sale del revellín');
    const lines = [t.ditch, t.way].map((l) => edges(l, true));
    for (const line of lines) for (const w of works) assert.ok(!cuts(line, w), 'el foso corta una obra');
    for (const p of [...t.field, ...t.way, ...t.ditch, ...stones.flat(), ...t.bastions.flatMap((b) => b.outer), ...t.ravelins.flatMap((b) => b.outer)]) {
      assert.ok(p.every(Number.isFinite), 'un punto sin medida');
      assert.ok(p[0] >= -0.01 && p[0] <= 560.01 && p[1] >= -0.01 && p[1] <= 560.01, `fuera de la caja: ${p}`);
    }
  });

  test(`${name}: queda sitio para la plaza y el recinto no se aplasta`, () => {
    for (const p of stones.flat()) assert.ok(dist(p, t.center) >= t.free - 1e-6, 'una piedra invade la plaza');
    const [w, h] = [0, 1].map((k) => Math.max(...t.field.map((p) => p[k])) - Math.min(...t.field.map((p) => p[k])));
    if (counts.length < 5) return;
    assert.ok(t.free >= 45, `solo quedan ${t.free}`);
    assert.ok(t.unit >= 8.5, `piedras de ${t.unit}`);
    assert.ok(w / h > 0.8 && w / h < 1.25, `ancho por alto: ${w / h}`);
  });

  test(`${name}: los rótulos no se pisan`, () => {
    const c = captions(t, { width: 560, height: 560, line: 38 });
    for (const side of [-1, 1]) {
      const ys = c.filter((x) => x.side === side).map((x) => x.at[1]).sort((a, b) => a - b);
      ys.slice(1).forEach((y, i) => assert.ok(y - ys[i] >= 38 - 1e-6, `a ${y - ys[i]}`));
      assert.ok(ys.every((y) => y >= 19 - 1e-6 && y <= 541 + 1e-6), 'fuera de la lámina');
    }
  });
}

test('el mismo equipo da siempre el mismo dibujo', () => assert.deepEqual(build(CASES['web-01']), build(CASES['web-01'])));
test('el lienzo más largo va arriba, y centrado aunque se quiebre', () => {
  for (const counts of [CASES['pc-07'], CASES['cinco muy desiguales'], CASES['siete con una grande']]) {
    const t = build(counts);
    assert.equal(t.stretches[0].n, counts[0]);
    assert.ok(t.stretches[0].m[1] < -0.999);
  }
});
test('solo se quiebra lo que aplastaría el recinto', () => {
  assert.deepEqual(folds(CASES['web-01']), Array(12).fill(1));
  assert.deepEqual(folds(CASES['pc-07']), Array(10).fill(1));
  assert.deepEqual(folds(CASES['siete con una grande']), [2, 1, 1, 1, 1, 1, 1]);
  assert.deepEqual(folds([1, 1, 1, 1]), [1, 1, 1, 1]);
});
test('separar mueve lo justo', () => {
  assert.deepEqual(spread([10, 50, 90], 20, 0, 100), [10, 50, 90]);
  assert.deepEqual(spread([50, 50], 20, 0, 100), [40, 60]);
  assert.deepEqual(spread([95, 99], 20, 0, 100), [80, 100]);
});

test('un rayo mide hasta el último corte con el contorno', () => {
  const box = [[0, 0], [10, 0], [10, 10], [0, 10]];
  near(cast(box, [5, 5], [1, 0]), 5, 'desde dentro');
  near(cast(box, [-5, 5], [1, 0]), 15, 'desde fuera');
  assert.equal(cast(box, [5, 20], [1, 0]), 0);
});

test('los círculos abarcan todos los sitios y no se pisan', () => {
  for (const points of [[[0, 0]], [[0, 0], [8, 0]], [[0, 0], [100, 0]], [[0, 0], [40, 0], [80, 0]], [[0, 0], [0, 0]], [[0, 0], [60, 0], [30, 5], [300, 9], [310, 40]]]) {
    const c = rings(points, 24);
    for (const p of points) assert.ok(c.some((o) => dist(o.at, p) + 24 <= o.r + 1e-9), `${p} se queda fuera`);
    c.forEach((a, i) => c.slice(i + 1).forEach((b) => assert.ok(dist(a.at, b.at) >= a.r + b.r - 1e-9, 'dos círculos se pisan')));
  }
  assert.equal(rings([[0, 0], [8, 0]], 24).length, 1);
  assert.equal(rings([[0, 0], [100, 0]], 24).length, 2);
});

for (let n = 5; n <= 12; n++) {
  test(`${n} puertas: los caminos entran sin pisar los baluartes`, () => {
    const t = build(Array(n).fill(3), { width: 560, height: 560, pad: 56 });
    for (const s of t.stretches) {
      const [ditch, field] = [cast(t.ditch, s.middle, s.m), cast(t.field, s.middle, s.m)];
      assert.ok(ditch > 0 && field > ditch, `foso a ${ditch} y campo a ${field}`);
      for (const k of [-1, 1]) {
        const foot = s.middle.map((v, i) => v + s.d[i] * k * t.unit * 0.2);
        const far = foot.map((v, i) => v + s.m[i] * (field + 16));
        for (const b of t.bastions) b.outer.slice(1).forEach((q, i) => assert.ok(!meets(foot, far, b.outer[i], q), 'el camino cruza un baluarte'));
      }
    }
  });
}
