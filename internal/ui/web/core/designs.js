// Los diseños de la consola: el mismo contenido (core/), dibujado de tres formas.
// Cada uno está en designs/<id>, con su ui/shell.js; sus estilos los pone theme.js.

export const DESIGNS = [{ id: 'almenara', name: 'Almenara' }, { id: 'plano', name: 'Plano' }, { id: 'parte', name: 'Parte' }];

/** El botón que cambia de diseño: cómo se llama el que se ve y cuál viene después. */
export function designSwitch(id) {
  const i = Math.max(0, DESIGNS.findIndex((d) => d.id === id));
  const next = DESIGNS[(i + 1) % DESIGNS.length];
  return { name: DESIGNS[i].name, next: next.id, hint: `Diseño: ${DESIGNS[i].name}. Cambiar a ${next.name}` };
}
