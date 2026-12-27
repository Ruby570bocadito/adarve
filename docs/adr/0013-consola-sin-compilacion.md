# ADR-0013 · La página de la consola, en módulos de JavaScript sin compilar

**Estado:** aceptada · **Fecha:** 2026-12

## Contexto
La consola era un único fichero HTML con todo dentro: difícil de leer, de probar y de ampliar. Al rehacerla con seis pantallas y cambios autorizados ([ADR-0012](0012-cambios-desde-la-consola.md)) había que decidir con qué se escribe.

## Opciones
- **Preact, TypeScript y Vite.** Tipos y un ecosistema conocido. A cambio, cientos de paquetes de npm entran en la cadena de construcción de un programa que se ejecuta como administrador, el binario deja de construirse con `go build` y hay que vigilar esas dependencias durante años.
- **Seguir con un único HTML.** Sin herramientas, pero sin forma cómoda de separar ni de probar nada.
- **Módulos ES nativos.** El navegador ya sabe cargar ficheros `.js` que se importan entre sí. Van dentro del binario y se sirven tal como están escritos.

## Decisión
Módulos ES sin compilación y sin dependencias, en `internal/ui/web`:

- `core/`: datos, rutas, estado y un pequeño DOM virtual. `core/select.js` calcula lo que enseña cada pantalla a partir de los informes.
- `designs/`: tres diseños (almenara, plano y parte), cada uno con sus seis pantallas, sus piezas y sus estilos, con tema claro y oscuro. Solo dibujan lo que ya viene calculado. El elegido lo recuerda Adarve y no el navegador, que olvidaría lo guardado al cambiar de puerto; tampoco se usa una cookie ([ADR-0008](0008-consola-local.md)).

Los textos del equipo auditado se insertan siempre como texto. La CSP solo admite ficheros del propio servidor, sin nada en línea, y Trusted Types impide insertar HTML en los navegadores que lo tienen.

Las pruebas de la página usan `node --test`, que viene con Node, sobre los datos que produce el motor real con equipos ficticios (`go test ./scripts/demo`).

## Consecuencias
- ✅ `go build` produce el programa entero y lo que se revisa en el repositorio es lo que se ejecuta.
- ✅ Sin `package.json`: ningún paquete de terceros puede colarse por la consola.
- ✅ Cambiar un color o una pantalla se ve al recargar.
- ⚠️ Una pantalla nueva hay que dibujarla tres veces. A cambio, ningún diseño puede dar una cifra distinta: todas salen de `core/`.
- ⚠️ No hay tipos. Lo compensan las pruebas y que los cálculos estén en un solo módulo.
- ⚠️ El DOM virtual es propio. Es corto y tiene pruebas, pero no debe crecer: si algún día hay una consola de flota con un equipo detrás, se vuelve a decidir.
