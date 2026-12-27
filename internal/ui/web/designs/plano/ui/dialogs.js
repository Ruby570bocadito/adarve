// Diálogos: autorizar un cambio con el código de la terminal, aceptar un
// riesgo y confirmar que el acceso remoto sigue funcionando.

import { h } from '../../../core/vdom.js';
import { countdown } from '../../../core/format.js';
import { severityLabel } from '../../../core/model.js';
import { modalProps } from '../../../core/modal.js';
import { exceptionsModel, jobModel } from '../../../core/select.js';
import { button, mark, skeleton } from './parts.js';

export function dialogs(s, a) {
  const job = jobModel(s);
  if (job?.confirm) return confirmRemote(s, job, a);
  if (s.dialog?.kind === 'exception') return exceptionForm(s, a);
  if (s.dialog?.kind === 'authorize') return authorize(s, a);
  return null;
}

function modal({ key, title, cls, onClose, alert }, content, actions) {
  return h('dialog', {
    key, class: ['dialog', cls], 'aria-labelledby': `${key}-title`, role: alert ? 'alertdialog' : undefined, ...modalProps(onClose),
  }, h('div', { class: 'dialog-body' },
    h('header', { class: 'dialog-head' }, h('h2', { id: `${key}-title` }, title),
      onClose && button({ iconName: 'close', kind: 'quiet', 'aria-label': 'Cerrar', onClick: onClose })),
    h('div', { class: 'dialog-content' }, content), actions));
}

const submit = (fn) => (ev) => {
  ev.preventDefault();
  fn();
};

const actions = (...buttons) => h('div', { class: 'dialog-actions' }, buttons);

function authorize(s, a) {
  const d = s.dialog;
  const act = d.action;
  const frame = { key: 'authorize', cls: 'dialog-wide', onClose: a.closeDialog, title: act?.title ?? 'Preparando el cambio' };
  if (d.status === 'loading') return modal(frame, [h('p', null, 'Se lee el equipo para saber exactamente qué cambiaría. No se toca nada.'), skeleton(4)]);
  if (d.status === 'error') {
    return modal({ ...frame, title: 'No se puede preparar el cambio' }, h('p', null, d.error),
      actions(button({ label: 'Cerrar', onClick: a.closeDialog }), button({ label: 'Reintentar', kind: 'solid', onClick: a.again })));
  }
  const left = Date.parse(act.expires_at) - s.now;
  const over = d.status === 'expired' || left <= 0;
  const review = [
    act.warnings?.map((w, i) => h('p', { key: i, class: 'callout callout-warn' }, h('span', null, w))),
    h('ul', { class: 'review' }, act.items.map((it, i) => h('li', { key: i, class: 'review-item' }, mark('fail', it.severity || 'medium', true),
      h('div', null, h('p', null, h('b', null, it.title), h('span', { class: 'note' }, [it.severity && ` ${severityLabel(it.severity)}`, it.remote && 'acceso remoto', it.reboot && 'reinicio'].filter(Boolean).join(' · '))),
        it.steps?.length > 0 && h('ul', { class: 'review-steps value' }, it.steps.map((t, k) => h('li', { key: k }, t))))))),
  ];
  if (over) {
    return modal(frame, [review, h('p', { class: 'callout callout-warn', role: 'alert' }, h('span', null, d.error || 'El código ha caducado.'))],
      actions(button({ label: 'Cerrar', onClick: a.closeDialog }), button({ label: 'Pedir otro código', kind: 'solid', onClick: a.again })));
  }
  return modal(frame, review, h('form', { class: 'code-form', onSubmit: submit(a.authorize) },
    h('div', { class: 'code-text' }, h('label', { for: 'code' }, 'Código de la terminal'),
      h('p', { class: 'note', id: 'code-help' }, act.demo_code
        ? ['Esto es una demostración y no hay terminal: el código es ', h('b', { class: 'demo-code' }, `${act.demo_code.slice(0, 3)} ${act.demo_code.slice(3)}`), '.']
        : 'Míralo en la terminal donde abriste adarve ui: ahí está el mismo plan y el código que lo autoriza.')),
    h('div', { class: 'code-row' },
      h('input', {
        id: 'code', class: 'code-input', inputmode: 'numeric', autocomplete: 'one-time-code', maxlength: '7', placeholder: '000 000', readonly: d.status === 'sending',
        // Las dos cosas: el plan puede llegar con el diálogo ya abierto o antes de que se abra.
        autofocus: true, onMount: (el) => el.focus(), value: d.code, 'aria-describedby': 'code-help code-error', 'aria-invalid': d.error ? 'true' : undefined,
        onInput: (ev) => a.dialog({ code: ev.target.value, error: '' }),
      }),
      button({ label: d.status === 'sending' ? 'Autorizando…' : 'Autorizar y aplicar', kind: 'next', type: 'submit', disabled: d.status === 'sending' }),
      h('span', { class: 'note' }, `Vale ${countdown(left)}`)),
    h('p', { class: 'field-error', id: 'code-error', role: 'alert' }, d.error)));
}

const TERMS = [['30d', '30 días'], ['90d', '90 días'], ['180d', '6 meses'], ['365d', '1 año']];

function exceptionForm(s, a) {
  const d = s.dialog;
  const m = exceptionsModel(s);
  const field = (name) => (ev) => a.dialog({ [name]: ev.target.value, error: '' });
  const pick = (id, value, onChange, options, autofocus) => h('div', { class: 'pick' }, h('select', { id, value, onChange, autofocus }, options));
  return modal({ key: 'exception', title: 'Aceptar un riesgo', onClose: a.closeDialog },
    h('form', { class: 'form', id: 'ex-form', onSubmit: submit(a.submitException) },
      h('p', null, 'El control deja de contar en la puntuación hasta la fecha que elijas. Después vuelve a contar.'),
      h('div', { class: 'field' }, h('label', { for: 'ex-rule' }, 'Control'),
        pick('ex-rule', d.rule, field('rule'), [h('option', { key: '', value: '' }, 'Elige un control que falla'), m.candidates.map((c) => h('option', { key: c.id, value: c.id }, `${c.id} · ${c.title}`))], !d.rule)),
      h('div', { class: 'field' }, h('label', { for: 'ex-reason' }, 'Por qué se acepta'),
        h('textarea', { id: 'ex-reason', rows: '3', maxlength: '500', value: d.reason, onInput: field('reason'), 'aria-describedby': 'ex-error', autofocus: !!d.rule })),
      h('div', { class: 'form-row' },
        h('div', { class: 'field' }, h('label', { for: 'ex-owner' }, 'Responsable'), h('input', { id: 'ex-owner', maxlength: '100', value: d.owner, onInput: field('owner'), placeholder: 'Si lo dejas vacío, tú' })),
        h('div', { class: 'field' }, h('label', { for: 'ex-expires' }, 'Hasta dentro de'), pick('ex-expires', d.expires, field('expires'), TERMS.map(([v, t]) => h('option', { key: v, value: v }, t))))),
      h('label', { class: 'check-field' }, h('input', { type: 'checkbox', checked: d.onlyHost, onChange: (ev) => a.dialog({ onlyHost: ev.target.checked }) }),
        h('span', null, `Solo en ${s.state.data?.hostname ?? 'este equipo'}`)),
      h('p', { class: 'field-error', id: 'ex-error', role: 'alert' }, d.error)),
    actions(button({ label: 'Cancelar', onClick: a.closeDialog }), button({ label: 'Continuar', kind: 'solid', type: 'submit', form: 'ex-form' })));
}

function confirmRemote(s, job, a) {
  const ssh = s.state.data?.family !== 'windows';
  const disabled = job.confirm.lost;
  return modal({ key: 'confirm', title: '¿Sigues pudiendo entrar?', cls: 'dialog-alert', alert: true }, [
    h('p', null, `Abre una sesión nueva por ${ssh ? 'SSH' : 'Escritorio remoto'} desde otro equipo, sin cerrar la que tengas abierta. Si no se confirma a tiempo, los cambios se deshacen solos.`),
    h('p', { class: 'countdown', role: 'timer' }, countdown(job.confirm.left)),
    job.confirm.lost && h('p', { class: 'callout callout-warn', role: 'alert' }, h('span', null, 'Se ha perdido la conexión con este equipo. Si vuelve antes de que acabe la cuenta, podrás contestar.')),
  ], actions(button({ label: 'No, deshacer', disabled, onClick: () => a.confirm(false) }), button({ label: 'Sí, he podido entrar', kind: 'solid', disabled, onClick: () => a.confirm(true) })));
}
