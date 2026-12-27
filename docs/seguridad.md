# Seguridad de Adarve

Adarve se ejecuta como administrador o root en equipos que importan. Si alguien lo controlara, controlaría el equipo. Esta página explica qué se ha hecho para que eso no pase. Para avisar de un fallo: [SECURITY.md](../SECURITY.md).

## Contra qué se protege

| Amenaza | Qué lo impide |
|---|---|
| Una regla maliciosa que ejecute algo | Las reglas son datos. No hay forma de escribir una orden en ellas ([ADR-0004](adr/0004-sin-ejecucion-arbitraria.md)) |
| Una descarga cambiada por el camino | La firma se comprueba antes que nada, con una clave que va dentro del programa ([ADR-0009](adr/0009-releases-firmadas.md)) |
| Un programa del usuario que cambie `PATH` o variables para que Adarve ejecute otra cosa | Las herramientas del sistema se llaman por su ruta completa, que se pide al sistema, no a las variables |
| Otro usuario que deje preparada una configuración | Con privilegios se comprueba quién puede escribir en cada fichero antes de creerlo |
| Otra web, u otro usuario del equipo, que use la consola | Solo escucha en `127.0.0.1`, con sesión, y los cambios se autorizan en la terminal ([ADR-0012](adr/0012-cambios-desde-la-consola.md)) |
| Texto trampa en el equipo auditado (un nombre de proceso, una línea de sudoers) | Se trata siempre como texto: escapado en el HTML y sin caracteres de control en la terminal |
| Quedarse fuera del equipo | Dead-man switch para SSH y escritorio remoto ([ADR-0011](adr/0011-dead-man-switch-persistente.md)) |
| Una herramienta del sistema que se cuelgue o un fichero enorme | 60 segundos por orden, 4 MiB por fichero, y un fallo en un control no para los demás |

## Leer

`scan` y `surface` no cambian nada. Escriben los informes que pidas y algún fichero temporal privado que borran al acabar.

Las consultas de PowerShell son textos fijos del programa. Si una necesita un dato (una ruta, el nombre de una regla), le llega en una variable de entorno, nunca pegado en el texto.

## Cambiar

- Solo hay [tipos de cambio conocidos](remediacion.md#qué-sabe-cambiar), y sus parámetros se comprueban contra listas y formatos cerrados: nada de rutas fuera de sitio ni saltos de línea dentro de `sshd_config` o `sudoers`.
- El valor de antes se guarda antes de cambiarlo.
- `sshd -t` y `visudo -c` validan el fichero antes de dejarlo puesto.
- Solo puede haber un cambio en marcha a la vez.

## La consola

- Solo escucha en `127.0.0.1` y rechaza cualquier otro nombre de servidor (*DNS rebinding*).
- El navegador entra con un código de un solo uso y lo cambia por un token, que viaja en una cabecera que otra web no puede mandar (*CSRF*). No hay cookies: el navegador se las daría también a cualquier otro programa que escuche en `127.0.0.1`.
- La página solo carga ficheros del propio programa: CSP sin nada en línea y Trusted Types.
- La sesión del navegador no basta para cambiar el equipo: hace falta el código que sale en la terminal.

## Actualizar

- `checksums.txt` va firmado con ECDSA P-256. El instalador y `adarve update` comprueban la firma, después la suma y solo entonces abren el archivo. `adarve update` pregunta además al programa descargado qué versión es: un espejo no puede servir una antigua, bien firmada, como si fuera la nueva.
- Una firma que no vale se rechaza siempre. Sin firma, hace falta decirlo (`--insecure`).
- Solo HTTPS, también en las redirecciones.
- La clave privada está en el secreto `ADARVE_SIGNING_KEY` de GitHub y en una copia fuera de línea.
- Cada archivo publicado lleva la lista de lo que contiene (SBOM) y una atestación de qué flujo de GitHub lo construyó.

## Ficheros y permisos

- **Linux:** `/etc/adarve` y `/var/lib/adarve` son de root, `0750`; los informes, `0640`.
- **Windows:** `C:\ProgramData\Adarve`, solo para Administradores y SYSTEM. Quien hizo la ronda puede leer además los informes, porque su navegador no tiene privilegios.

Cualquier usuario puede crear carpetas en `C:\ProgramData`. Si alguien creara `Adarve` antes de instalar, seguiría siendo su dueño. Por eso `adarve init` se queda con la propiedad, quita los permisos heredados y aparta lo que hubiera dentro.

## Avisos

Es la única conexión que Adarve abre además de `update`, y está apagada hasta que la configuras. Solo por HTTPS (HTTP, únicamente hacia el propio equipo o una IP privada), sin seguir redirecciones. El mensaje no lleva los valores leídos. La dirección suele ser secreta: se guarda donde solo lee un administrador, y Adarve nunca la enseña entera.

## La ronda diaria

Se ejecuta como SYSTEM o root, así que solo se programa si nadie sin privilegios puede cambiar el programa ni las carpetas donde está. Hace lo mismo que `scan --save` y `surface --save`: no aplica cambios.

## En el desarrollo

- `govulncheck`, `staticcheck` y `gosec` en cada cambio, para Linux y Windows.
- *Fuzzing* cada noche de los 14 analizadores que leen lo que devuelve el sistema y del que carga las reglas.
- Los instaladores, el despliegue y el dead-man switch se prueban de punta a punta en máquinas reales, también con releases manipuladas.
- Tres dependencias de Go directas y ninguna de JavaScript.

## Lo que no hace

- No es un antivirus ni un EDR: mira la configuración, no lo que ocurre.
- No protege de quien ya es administrador del equipo.
- `adarve.exe` todavía no lleva firma de Windows (Authenticode), así que SmartScreen puede avisar.
