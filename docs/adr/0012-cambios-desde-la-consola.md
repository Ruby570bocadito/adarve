# ADR-0012 · La consola pide los cambios y la terminal los autoriza

**Estado:** aceptada · **Fecha:** 2026-12 · Sustituye el punto 5 del [ADR-0008](0008-consola-local.md), que dejaba la consola en solo lectura.

## Contexto
La consola enseñaba qué falla, con qué riesgo se arregla y cuánto subiría la puntuación, y ahí terminaba: para aplicarlo había que copiar una orden en la terminal. Se quiere cerrar ese ciclo en la página sin abrir un agujero.

El agujero sería este: `adarve ui` se ejecuta como administrador y el navegador no. Si con la sesión del navegador bastara para cambiar el equipo, una extensión, un fallo en la página o cualquier programa del usuario que leyera su sesión pasaría a mandar en un proceso con todos los privilegios.

## Opciones
- **Seguir en solo lectura.** Seguro, pero quien ya ha revisado el plan en pantalla tiene que rehacerlo en otro sitio.
- **Un botón que aplica con la sesión.** Cómodo, y convierte la consola en una vía de elevación de privilegios.
- **Pedir la contraseña de administrador en la página.** Acostumbra a escribirla en un navegador y obliga a Adarve a manejar credenciales.
- **La página pide y la terminal autoriza.** El segundo paso va por un canal que el navegador no ve: la terminal en la que se abrió la consola, que ya tiene los privilegios.

## Decisión
1. La página solo **elige**: una ola o unos controles, unos hallazgos, el cambio que se deshace o una excepción. El plan lo calcula el programa en ese momento, con el mismo código que `adarve harden`, `surface fix`, `rollback` y `exceptions`.
2. El plan completo aparece en la página y en la terminal. En la terminal sale además un **código de seis cifras** que la página nunca recibe.
3. Se ejecuta **ese plan y nada más** si alguien escribe el código en la página antes de cinco minutos. Hay tres intentos por cambio; con nueve códigos erróneos en la misma sesión, la consola se queda en solo lectura hasta que se vuelva a abrir. Solo puede haber un cambio pendiente: pedir otro anula el anterior.
4. Aplicar sigue el camino de siempre: instantánea previa, verificación de cada control, deshacer lo que no surta efecto y, si se toca el acceso remoto, dead-man switch. La confirmación de que se puede entrar se da en la página.
5. Solo está disponible si la consola se abrió **con privilegios y desde una terminal**. Si no, la página explica por qué y qué hacer. `adarve ui --read-only` lo desactiva del todo.

## Consecuencias
- ✅ Robar la sesión del navegador permite leer la postura y lanzar una ronda, como antes, pero no cambiar nada.
- ✅ Lo que se aprueba es lo que se ejecuta: el plan queda fijado en el programa, no en la página.
- ✅ La terminal y la consola comparten el código que cambia el equipo, así que no pueden comportarse de forma distinta.
- ⚠️ Quien controle el navegador puede pedir un cambio y describirlo mal en la página. Por eso el plan que vale es el de la terminal: hay que leerlo ahí antes de escribir el código.
- ⚠️ No sirve para automatizar. Para eso están las órdenes con `--yes` ([guía de operación](../operacion.md)).
