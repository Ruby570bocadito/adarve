// Las propiedades de un <dialog> modal. El navegador se encarga del foco y de
// Escape; esto, de lo que no hace bien.

let pressed = null; // dónde empezó la última pulsación

/** Sin onClose, el diálogo solo se va cuando se contesta. */
export const modalProps = (onClose) => ({
  onMount: (el) => el.showModal(),
  onCancel: (ev) => {
    ev.preventDefault();
    onClose?.();
  },
  // Al insistir con Escape, el navegador lo cierra sin preguntar: se vuelve a
  // abrir, y quien decide si se va es onClose.
  onClose: (ev) => {
    if (!ev.currentTarget.isConnected) return;
    ev.currentTarget.showModal();
    onClose?.();
  },
  // Pulsar fuera lo cierra, pero no soltar fuera una selección que empezó dentro.
  onPointerDown: (ev) => (pressed = ev.target),
  onClick: (ev) => ev.target === ev.currentTarget && pressed === ev.currentTarget && onClose?.(),
});
