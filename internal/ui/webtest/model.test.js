import { test } from 'node:test';
import assert from 'node:assert/strict';
import { filterResults, focusLeaf, gradeOf, leaves, reach, scoreOf, sortResults } from '../web/core/model.js';
import { ago, countdown, list, plural, signed } from '../web/core/format.js';
import { href, parse } from '../web/core/router.js';

const model = {
  severities: [{ id: 'critical', weight: 10 }, { id: 'high', weight: 5 }, { id: 'medium', weight: 3 }, { id: 'low', weight: 1 }, { id: 'info', weight: 0 }],
  grades: [{ min: 90, grade: 'A' }, { min: 80, grade: 'B' }, { min: 70, grade: 'C' }, { min: 60, grade: 'D' }, { min: 0, grade: 'F' }],
};
const rule = (id, severity, extra = {}) => ({ id, title: id, category: 'Red', severity, remediation: {}, references: {}, ...extra });
const result = (id, severity, status, extra) => ({ rule: rule(id, severity, extra), status });

test('la puntuación cuenta como el motor', () => {
  assert.deepEqual(scoreOf([{ severity: 'high', status: 'pass' }, { severity: 'medium', status: 'fail' }], model), { scored: true, value: 63, grade: 'D' });
  // Los errores, las excepciones y lo que no aplica no cuentan.
  assert.equal(scoreOf([{ severity: 'low', status: 'pass' }, { severity: 'critical', status: 'error' }, { severity: 'high', status: 'exception' }], model).value, 100);
  // Con algo pendiente nunca llega a 100, aunque redondee.
  assert.equal(scoreOf([...Array(30).fill({ severity: 'critical', status: 'pass' }), { severity: 'low', status: 'fail' }], model).value, 99);
  assert.deepEqual(scoreOf([{ severity: 'low', status: 'na' }], model), { scored: false, value: 0, grade: 'N/A' });
  assert.deepEqual([90, 89, 70, 59].map((v) => gradeOf(v, model)), ['A', 'B', 'C', 'F']);
});

test('busca sin tildes ni mayúsculas y filtra', () => {
  const all = [
    result('A-1', 'high', 'fail', { title: 'Autenticación básica', remediation: { actions: [{}] } }),
    result('A-2', 'low', 'pass', { title: 'Otra', references: { mitre_techniques: ['T1110'] } }),
  ];
  const ids = (f) => filterResults(all, f).map((r) => r.rule.id);
  assert.deepEqual(ids({ q: 'autenticacion BASICA' }), ['A-1']);
  assert.deepEqual(ids({ q: 't1110' }), ['A-2']);
  assert.deepEqual(ids({ estado: 'fail' }), ['A-1']);
  assert.deepEqual(ids({ arreglo: 'manual' }), ['A-2']);
  assert.deepEqual(ids({ sev: 'medium' }), []);
});

test('ordena por lo que más importa', () => {
  const all = [result('c', 'low', 'pass'), result('b', 'medium', 'fail'), result('a', 'critical', 'fail'), result('d', 'high', 'manual')];
  assert.deepEqual(sortResults(all).map((r) => r.rule.id), ['a', 'b', 'd', 'c']);
  assert.deepEqual(sortResults(all, '-severidad').map((r) => r.rule.id), ['c', 'b', 'd', 'a']);
});

test('encuentra la comprobación que explica el resultado', () => {
  const ev = { status: 'fail', label: 'todo', children: [{ status: 'pass', actual: '1' }, { status: 'fail', actual: '0', label: 'default' }] };
  assert.equal(focusLeaf(ev).actual, '0');
  assert.equal(leaves(ev).length, 2);
});

test('quién llega a un puerto', () => {
  assert.equal(reach({ scope: 'loopback', firewall: 'open' }), 'local');
  assert.equal(reach({ scope: 'network' }), 'unknown');
  assert.equal(reach({ scope: 'network', firewall: 'limited' }), 'limited');
});

test('direcciones', () => {
  assert.deepEqual(parse('#/controles?estado=fail&q=a%20b'), { view: 'controles', params: { estado: 'fail', q: 'a b' } });
  assert.equal(parse('#/nada').view, 'resumen');
  assert.equal(parse('').view, 'resumen');
  assert.equal(href('controles', { q: '', id: 'X-1' }), '#/controles?id=X-1');
});

test('textos en español', () => {
  const now = new Date(2026, 11, 23, 12, 0).getTime();
  assert.equal(ago(now - 5_000, now), 'ahora mismo');
  assert.equal(ago(now - 5 * 60_000, now), 'hace 5 min');
  assert.equal(ago(now - 3 * 3_600_000, now), 'hace 3 h');
  assert.equal(ago(now - 20 * 3_600_000, now), 'ayer');
  assert.equal(ago(now - 3 * 86_400_000, now), 'hace 3 días');
  assert.equal(ago('0001-01-01', NaN), '—');
  assert.equal(list(['a', 'b', 'hielo']), 'a, b y hielo');
  assert.equal(list(['SSH', 'IIS']), 'SSH e IIS');
  assert.equal(signed(-3), '−3');
  assert.equal(plural(1, 'control', 'controles'), '1 control');
  assert.equal(countdown(64_200), '1:05');
});
