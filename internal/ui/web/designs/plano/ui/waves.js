// Hoy y cada ola, una casilla cada una: lo que se elige aquí se ve en el plano y en la plaza.

import { h } from '../../../core/vdom.js';
import { plural, signed } from '../../../core/format.js';

/**
 *   now     {value, grade} de hoy, con cuántos fallan
 *   steps   las olas de waveSteps
 *   wave    la elegida: 0 es quedarse como hoy, y undefined, una mezcla hecha a mano
 *   foot    qué supone lo elegido y su botón
 */
export function waves({ now, failing, steps, wave, onPick, foot }) {
  const cell = (n, name, value, grade, gain) => h('button', { key: n, type: 'button', class: ['wave', n > 0 && 'is-wave'], 'aria-pressed': String(wave === n), onClick: () => onPick(n) },
    h('span', { class: 'wave-name' }, name), h('span', { class: 'wave-score' }, h('b', null, value), ' ', grade), h('span', { class: 'wave-gain' }, gain));
  return h('div', { class: 'waves' },
    h('div', { class: 'wave-row', role: 'group', 'aria-label': 'Ver cómo quedaría' },
      cell(0, 'Hoy', now.scored ? now.value : '–', now.grade ?? '', plural(failing, 'fallo', 'fallos')),
      steps.map((w) => cell(w.wave, w.title, w.value, w.grade, w.gain ? signed(w.gain) : 'Igual'))),
    h('div', { class: 'wave-foot' }, foot));
}
