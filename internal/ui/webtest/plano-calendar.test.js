// La escala de los plazos, suelta: node --test lab/plano/pruebas/calendar.test.js

import assert from 'node:assert/strict';
import { test } from 'node:test';
import { calendar } from '../web/designs/plano/ui/calendar.js';

const day = (d) => Date.parse(`${d}T12:00:00`);
const NOW = day('2026-12-23');

test('va de principio de mes a fin de mes y rotula cada uno', () => {
  const c = calendar([day('2026-11-13'), day('2027-02-11')], NOW);
  assert.deepEqual(c.ticks.map((t) => t.label), ['nov 2026', 'dic', 'ene 2027', 'feb']);
  assert.equal(c.ticks[0].at, 0);
  assert.ok(c.at(day('2027-02-11')) < 1);
});

test('hoy siempre cae dentro, aunque todo haya caducado o nada haya empezado', () => {
  for (const days of [['2026-01-10', '2026-03-02'], ['2027-05-01', '2027-09-30'], ['2026-12-23', '2026-12-23']]) {
    const c = calendar(days.map(day), NOW);
    for (const t of [NOW, ...days.map(day)]) assert.ok(c.at(t) >= 0 && c.at(t) <= 1, `${days}: ${c.at(t)}`);
  }
});

test('con plazos largos no hay más rótulos de los que caben, y cada uno en su sitio', () => {
  for (const end of ['2027-06-30', '2027-12-31', '2028-12-31', '2031-01-01', '2046-01-01']) {
    const { ticks } = calendar([day('2026-11-13'), day(end)], NOW);
    assert.ok(ticks.length >= 2 && ticks.length <= 6, `${end}: ${ticks.map((t) => t.label)}`);
    ticks.slice(1).forEach((t, i) => assert.ok(t.at > ticks[i].at && t.at < 1, `${end}: ${t.label}`));
  }
});
