// Un día es el mismo en todas partes: una excepción hasta el 11 de febrero
// caduca el 11 de febrero también donde a medianoche de Londres aún es día 10.

import { test } from 'node:test';
import assert from 'node:assert/strict';

process.env.TZ = 'America/Los_Angeles'; // antes de cargar nada: los formatos se quedan con la hora que haya
const { ago, date, time } = await import('../web/core/format.js');
const { exceptionsModel } = await import('../web/core/select.js');
const { texto } = await import('../web/designs/parte/ui/frases.js');
const { deExcepciones } = await import('../web/designs/parte/ui/titulares.js');

const now = Date.parse('2027-01-20T20:00:00Z');

test('un día sin hora no se corre al día antes', () => {
  assert.equal(new Date(now).getHours(), 12, 'la prueba tiene que ir con la hora de Los Ángeles');
  assert.equal(date('2027-02-11'), '11 feb 2027');
  assert.equal(ago('2027-01-19', now), 'ayer');
  assert.equal(date('2027-02-11T03:00:00Z'), '10 feb 2027', 'con hora, manda la hora');
  assert.ok(Number.isNaN(time(undefined)));
});

test('las excepciones caducan su día en los tres diseños', () => {
  const listo = (data) => ({ status: 'ready', data });
  const m = exceptionsModel({
    now, jobs: {}, state: listo({ hostname: 'web-01', family: 'linux' }), report: listo(null), reports: listo([]),
    exceptions: listo([{ rule: 'LNX-SSH-012', reason: 'x', created: '2027-01-02', expires: '2027-02-11', days_left: 23 }]),
  });
  const [e] = m.items;
  assert.equal(e.until, '11 feb 2027');
  assert.equal(e.created, '2 ene 2027');
  assert.equal(new Date(e.ends).getDate(), 11);
  assert.equal(new Date(e.since).getDate(), 2);
  assert.equal(texto(deExcepciones(m, now)), '1 riesgo aceptado hasta el 11 de febrero');
});
