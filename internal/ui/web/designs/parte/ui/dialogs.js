// Diálogos: autorizar un cambio con el código de la terminal, aceptar un riesgo
// y confirmar que el acceso remoto sigue funcionando.

import { h } from '../../../core/vdom.js';
import { countdown } from '../../../core/format.js';
import { modalProps } from '../../../core/modal.js';
import { exceptionsModel, jobModel } from '../../../core/select.js';
import { button, conEquipo, lines, paso, severity } from './parts.js';

export function dialogs(s, a) {
  const job = jobModel(s);
  if (job?.confirm) return confirmRemote(s, job, a);
  if (s.dialog?.kind === 'exception') return exceptionForm(s, a);
  if (s.dialog?.kind === 'authorize') return authorize(s, a);
  return null;
}

function modal({ key, title, cls, onClose, alert }, ...children) {
  return h('dialog', {
    key, class: ['dialogo', cls], 'aria-labelledby': `${key}-titulo`, role: alert ? 'alertdialog' : undefined, ...modalProps(onClose),
  }, h('div', { class: 'dialogo-cuerpo' },
    h('header', { class: 'dialogo-cabeza' }, h('h2', { id: `${key}-titulo` }, title),
      onClose && button({ iconName: 'close', kind: 'quiet', small: true, 'aria-label': 'Cerrar', onClick: onClose })), children));
}

const submit = (fn) => (ev) => {
  ev.preventDefault();
  fn();
};

function authorize(s, a) {
  const d = s.dialog;
  const act = d.action;
  const frame = { key: 'autorizar', cls: 'dialogo-ancho', onClose: a.closeDialog, title: act ? conEquipo(act.title, s) : 'Preparando el cambio' };
  if (d.status === 'loading') return modal(frame, h('p', null, 'Se lee el equipo para saber exactamente qué cambiaría. No se toca nada.'), lines(4));
  if (d.status === 'error') return modal({ ...frame, title: 'No se puede preparar el cambio' }, h('p', null, d.error), h('div', { class: 'dialogo-mandos' }, button({ label: 'Cerrar', onClick: a.closeDialog }), button({ label: 'Reintentar', kind: 'primary', onClick: a.again })));
  const left = Date.parse(act.expires_at) - s.now;
  return modal(frame,
    h('ol', { class: 'revision' }, act.items.map((it, i) => h('li', { key: i },
      h('div', { class: 'revision-que' }, h('p', null, h('b', null, it.title)), h('p', { class: 'nota' }, it.severity && severity(it.severity), it.remote && h('b', null, 'Toca el acceso remoto'), it.reboot && 'Pide reiniciar')),
      it.steps?.length > 0 && h('ul', null, it.steps.map((t, k) => h('li', { key: k, class: 'valor' }, paso(t))))))),
    act.warnings?.length > 0 && h('ul', { class: 'advertencias' }, act.warnings.map((w, i) => h('li', { key: i }, w))),
    d.status === 'expired' || left <= 0 ? expired(d, a) : code(d, act, left, a));
}

const expired = (d, a) => h('div', { class: 'firma' }, h('p', { role: 'alert' }, h('b', null, d.error || 'El código ha caducado.')),
  h('div', { class: 'dialogo-mandos' }, button({ label: 'Cerrar', onClick: a.closeDialog }), button({ label: 'Pedir otro código', kind: 'primary', onClick: a.again })));

/** La firma: el código de seis cifras que autoriza exactamente lo de arriba. */
const code = (d, act, left, a) => h('form', { class: 'firma', onSubmit: submit(a.authorize) },
  h('div', { class: 'firma-codigo' },
    h('label', { for: 'code' }, 'Código de la terminal'),
    h('input', {
      id: 'code', class: 'codigo', inputmode: 'numeric', autocomplete: 'one-time-code', maxlength: '7', placeholder: '000 000', readonly: d.status === 'sending',
      // Las dos cosas: el plan puede llegar con el diálogo ya abierto o antes de abrirlo, y entonces el foco iría a «Cerrar».
      autofocus: true, onMount: (el) => el.focus(), value: d.code, 'aria-describedby': 'code-ayuda code-error', 'aria-invalid': d.error ? 'true' : undefined, onInput: (ev) => a.dialog({ code: ev.target.value, error: '' }),
    }),
    h('p', { class: 'nota' }, `Vale ${countdown(left)}`)),
  h('div', { class: 'firma-texto' },
    h('p', { id: 'code-ayuda' }, act.demo_code ? ['Esto es una demostración y no hay terminal: el código es ', h('b', { class: 'codigo-demo' }, `${act.demo_code.slice(0, 3)} ${act.demo_code.slice(3)}`), '.']
      : 'Míralo en la terminal donde abriste adarve ui: ahí está este mismo plan y el código que lo autoriza.'),
    h('p', { class: 'fallo-campo', id: 'code-error', role: 'alert' }, d.error),
    h('div', { class: 'dialogo-mandos' }, button({ label: 'Cancelar', onClick: a.closeDialog }), button({ label: d.status === 'sending' ? 'Autorizando…' : 'Autorizar y aplicar', kind: 'primary', type: 'submit', disabled: d.status === 'sending' }))));

const TERMS = [['30d', '30 días'], ['90d', '90 días'], ['180d', '6 meses'], ['365d', '1 año']];

function exceptionForm(s, a) {
  const d = s.dialog;
  const m = exceptionsModel(s);
  const field = (name) => (ev) => a.dialog({ [name]: ev.target.value, error: '' });
  const row = (id, label, control) => h('div', { class: 'campo-fila' }, h('label', { for: id }, label), control);
  return modal({ key: 'excepcion', title: 'Aceptar un riesgo', onClose: a.closeDialog },
    h('p', null, 'El control deja de contar en la puntuación hasta la fecha que elijas. Después vuelve a contar.'),
    h('form', { class: 'formulario', onSubmit: submit(a.submitException) },
      row('ex-rule', 'Control', h('span', { class: 'elige' }, h('select', { id: 'ex-rule', autofocus: !d.rule, value: d.rule, onChange: field('rule') }, h('option', { value: '' }, 'Elige un control que falla'), m.candidates.map((c) => h('option', { key: c.id, value: c.id }, `${c.id}, ${c.title}`))))),
      row('ex-reason', 'Por qué se acepta', h('textarea', { id: 'ex-reason', rows: '3', maxlength: '500', value: d.reason, onInput: field('reason'), 'aria-describedby': 'ex-error', autofocus: !!d.rule })),
      row('ex-owner', 'Responsable', h('input', { id: 'ex-owner', class: 'campo', maxlength: '100', value: d.owner, onInput: field('owner'), placeholder: 'Si lo dejas vacío, tú' })),
      row('ex-expires', 'Hasta dentro de', h('span', { class: 'elige' }, h('select', { id: 'ex-expires', value: d.expires, onChange: field('expires') }, TERMS.map(([v, t]) => h('option', { key: v, value: v }, t))))),
      h('div', { class: 'campo-fila' }, h('span', null, 'Dónde'), h('label', { class: 'marca-campo' }, h('input', { type: 'checkbox', checked: d.onlyHost, onChange: (ev) => a.dialog({ onlyHost: ev.target.checked }) }), h('span', null, `Solo en ${s.state.data?.hostname ?? 'este equipo'}`))),
      h('p', { class: 'fallo-campo', id: 'ex-error', role: 'alert' }, d.error),
      h('div', { class: 'dialogo-mandos' }, button({ label: 'Cancelar', onClick: a.closeDialog }), button({ label: 'Continuar', kind: 'primary', type: 'submit' }))));
}

function confirmRemote(s, job, a) {
  const how = s.state.data?.family !== 'windows' ? 'SSH' : 'Escritorio remoto';
  const disabled = job.confirm.lost;
  return modal({ key: 'confirmar', title: '¿Sigues pudiendo entrar?', cls: 'dialogo-alerta', alert: true },
    h('p', null, `Abre una sesión nueva por ${how} desde otro equipo, sin cerrar la que tengas abierta. Si no se confirma a tiempo, los cambios se deshacen solos.`),
    h('p', { class: 'cuenta-atras', role: 'timer', 'aria-label': `Quedan ${countdown(job.confirm.left)}` }, countdown(job.confirm.left)),
    job.confirm.lost && h('p', { class: 'fallo-campo', role: 'alert' }, 'Se ha perdido la conexión con este equipo. Si vuelve antes de que acabe la cuenta, podrás contestar.'),
    h('div', { class: 'dialogo-mandos' }, button({ label: 'No, deshacer', disabled, onClick: () => a.confirm(false) }), button({ label: 'Sí, he podido entrar', kind: 'primary', disabled, onClick: () => a.confirm(true) })));
}
