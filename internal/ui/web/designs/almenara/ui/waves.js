// Elegir hasta qué ola se repara: cada casilla dice cómo quedaría la nota.

import { h } from '../../../core/vdom.js';
import { plural, signed } from '../../../core/format.js';

/** steps: waveSteps(); now: la puntuación de hoy, y first, cómo se llama; value: la ola elegida (0, ninguna; -1, cambios sueltos). */
export const waves = ({ name, legend, now, first = 'Ahora', failing, steps, value, onChoose }) => h('fieldset', { class: 'waves' },
  h('legend', { class: 'sr-only' }, legend),
  option({ name, id: 0, value, onChoose, title: first, note: failing === 1 ? 'Falla 1 control' : `Fallan ${failing} controles`, score: now }),
  steps.map((w) => option({ name, id: w.wave, value, onChoose, title: w.title, count: w.count, note: `${w.note}.`, score: w, gain: w.gain })));

const option = ({ name, id, value, onChoose, title, note, count, score, gain }) => h('label', { key: id, class: ['wave', id === value && 'is-chosen', id > 0 && !count && 'is-idle'] },
  h('input', { type: 'radio', class: 'sr-only', name, value: String(id), checked: id === value, onChange: () => onChoose(id) }),
  h('span', { class: 'wave-dot', 'aria-hidden': 'true' }),
  h('span', { class: 'wave-text' },
    h('b', null, title, count !== undefined && h('span', { class: 'wave-count' }, count ? ` ${plural(count, 'cambio', 'cambios')}` : ' sin cambios')),
    h('span', { class: 'note' }, note)),
  h('span', { class: 'wave-score' },
    h('b', null, score.scored === false ? '—' : score.value), ' ', score.scored !== false && h('span', null, score.grade),
    gain > 0 && h('span', { class: 'wave-gain' }, signed(gain))));
