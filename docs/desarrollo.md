# Desarrollo

## Empezar

Hace falta Go (la versión que dice `go.mod`; una más antigua la descarga sola) y `git`. Para probar la página de la consola, además, Node 22 o posterior; sin él, esas pruebas se saltan. No hay `npm install`.

```bash
git clone https://github.com/Ruby570bocadito/adarve && cd adarve
go build -o bin/adarve ./cmd/adarve
sudo ./bin/adarve scan
```

```powershell
go build -o bin\adarve.exe .\cmd\adarve
```

En Linux, `make help` enseña los atajos: `build`, `test`, `lint`, `rules-lint`, `cross` (compila para todos los sistemas).

Para no tocar `/etc` ni `/var/lib` mientras desarrollas:

```bash
export ADARVE_HOME=$PWD/.dev
go run ./cmd/adarve scan --save
```

## Cómo está organizado

```
cmd/adarve            el arranque
internal/cli          las órdenes: une todo lo demás
internal/platform     qué equipo es: sistema, versión, rol
internal/probes       leer el sistema
internal/engine       evaluar reglas y puntuar
internal/remediate    cambiar y deshacer
internal/surface      puertos, firewall, recursos compartidos
internal/exceptions   riesgos aceptados
internal/schedule     la ronda diaria y el dead-man switch, en el planificador
internal/notify       avisos
internal/report       la salida: terminal, JSON y HTML
internal/ui           la consola: servidor y página (web/)
internal/desktop      abrir un fichero en el navegador, también con sudo
internal/selfupdate   actualizar comprobando la firma
internal/config       rutas, permisos y config.yaml
internal/sysdir       las carpetas del sistema, preguntadas al sistema
internal/compat       pruebas de que los formatos no cambian
pkg/rule              el formato de las reglas
rules/                las reglas oficiales
deploy/               ejemplos de GPO, Intune y Ansible
scripts/              instaladores, demostración, laboratorio y pruebas de punta a punta
```

Una ronda, de principio a fin:

```
platform.Detect()  →  las etiquetas del equipo (windows-server, linux-ubuntu…)
rules/ + rules.d   →  las reglas que le tocan según el perfil
engine.Run()       →  cada regla pide un dato a un probe y lo compara
ComputeScore()     →  la puntuación
report             →  terminal, JSON o HTML
```

Reglas de la casa:

- Un probe **lee** y no sabe de reglas. El motor evalúa y no escribe en pantalla. `report` solo enseña.
- Se lee el **valor que el sistema usa**, no el fichero donde alguien lo escribió.
- Lo que no se ha podido leer nunca cuenta como superado.
- El código de cada sistema lleva su sufijo (`_windows.go`, `_linux.go`). Los que analizan texto van sin él, para probarlos en cualquier equipo.
- Lo caro (`secedit`, `sshd -T`) se lee una vez por ronda, con `cached`.

## Añadir un control

1. Escribe la [regla](reglas.md) en el fichero de su categoría, en `rules/linux/` o `rules/windows/`.
2. `go run ./cmd/adarve rules lint` y `go test ./rules/`.
3. Pruébala en un equipo de verdad: `sudo ./bin/adarve scan --rule TU-ID -a`.
4. Actualiza el catálogo: `go run ./cmd/adarve rules doc > docs/catalogo.md`.
5. En el PR, el [laboratorio](#laboratorio) la evalúa y propone su resultado esperado: revísalo y guárdalo en `scripts/lab/esperado/`.

## Añadir un probe

1. Implementa `Probe` en `internal/probes` (`Name`, `DefaultField` y `Collect`) y regístralo en el `init()` de su fichero.
2. Añádelo a `probes.Known`, a `rule.ProbeParams` (con sus parámetros) y al enum de `rules/schema/rule.schema.json`.
3. Cumple esto:
   - Solo lee. Nunca cambia nada.
   - Las órdenes están fijas en el código, con la ruta que dan `sys32()` en Windows y `sysTool()` en Linux.
   - Devuelve `Found: false` si no existe, y `NotApplicable(…)` si no tiene sentido en ese equipo.
   - Lo que analiza el texto es una función aparte, con su test y su *fuzzing*.
4. Descríbelo en [Reglas](reglas.md#probes).

## Añadir un tipo de cambio

Implementa `Type`, `Capture`, `Describe`, `Apply` y `Restore` en `internal/remediate`, valida sus parámetros en `ValidateAction` y añade un test que capture, aplique y restaure. Sin `Restore` no hay acción.

## La consola

La página está en `internal/ui/web`: módulos de JavaScript que el navegador carga tal cual, [sin compilar ni dependencias](adr/0013-consola-sin-compilacion.md).

| Carpeta | Qué hay |
|---|---|
| `core/` | Estado, rutas, API y un DOM virtual pequeño. `select.js` calcula lo que enseña cada pantalla |
| `designs/<nombre>/` | Cada diseño: `views/` (las seis pantallas), `ui/` (tablas, diálogos, dibujos), `style/` y `fonts/`. Solo dibujan |
| `theme.js` | Pone el tema y las hojas de estilo del diseño elegido antes de pintar |

Los tres diseños (`almenara`, `plano` y `parte`) comparten `core/`: una cuenta o un texto que deba salir en todos va ahí. Para añadir otro, crea su carpeta con `ui/shell.js` e `icon.svg` y apúntalo en `core/designs.js` y en `theme.js`; las pruebas dibujan todas las pantallas con cada uno.

Para trabajar en ella sin tocar ningún equipo:

```bash
go run ./scripts/demo -serve 127.0.0.1:8799 -web internal/ui/web
```

Es la consola real con un servidor ficticio (`web-01`; con `-host windows`, un portátil con Windows 11). Con `-web`, recargar la página basta para ver un cambio. Las rondas y los cambios funcionan, pero solo cambian al equipo ficticio.

Las pruebas de la página dibujan cada pantalla con lo que responde la consola en los dos equipos ficticios. Las lanza Go, que prepara los datos y llama a `node --test`:

```bash
go test ./scripts/demo
```

Al diseñar:

- Un color significa una sola cosa, y nada se dice solo con color.
- Texto con contraste de 7:1 y botones de 4,5:1, en los dos temas.
- Todo se puede hacer con el teclado y cabe en 390 píxeles.
- Con «reducir movimiento» activado, nada se mueve.
- Palabras llanas. «Ronda» es la única con historia: así se llama un `scan`.

## Probar

```bash
go test ./...
go test -race ./...                # el motor evalúa en paralelo
gofmt -l . ; go vet ./... ; GOOS=windows go vet ./...
```

| Qué se prueba en el CI | Dónde |
|---|---|
| Tests, `vet` y formato en Linux y Windows | `ci.yml` |
| Una ronda, `harden` y su `rollback` en máquinas reales recién creadas | `ci.yml` |
| Los instaladores: instalar, migrar desde Bastion, actualizar y rechazar releases manipuladas | `scripts/e2e/install-*` |
| Los ejemplos de despliegue | `scripts/e2e/deploy-*` |
| El dead-man switch: cortar la sesión y reiniciar sin confirmar | `scripts/e2e/deadman-linux.sh` |
| `govulncheck`, `staticcheck`, `gosec`, ShellCheck y PSScriptAnalyzer | `ci.yml` |
| *Fuzzing*, cada noche | `fuzz.yml` |
| El resultado de cada control, comparado con el esperado | [`laboratorio.yml`](#laboratorio) |

`gosec` se ejecuta sin las comprobaciones que Adarve incumple a propósito: lanzar herramientas del sistema y leer sus ficheros es su trabajo. Lo demás rompe el CI; un aviso revisado se anota en el código con `#nosec <regla> -- motivo`.

Para probar los instaladores en tu equipo hace falta un espejo firmado, que crea `go run ./scripts/e2e/mkmirror -out <carpeta>` con una clave de usar y tirar. Hazlo en una máquina virtual: instalan de verdad.

## Laboratorio

Un falso «superado» es peor que no tener herramienta. El [laboratorio](../.github/workflows/laboratorio.yml) hace una ronda en máquinas de GitHub recién creadas y compara cada control con su resultado esperado, revisado a mano, en `scripts/lab/esperado/`.

| Imagen | Perfil |
|---|---|
| Ubuntu 24.04 | `linux-server-l2` |
| Windows Server 2022 | `win-server-l2` |
| Windows Server 2025 | `win-server-l2` |

En cada una aplica además la ola 1 y la deshace, control por control. Se ejecuta en cada cambio y cada lunes, porque GitHub actualiza sus imágenes. Falla si un control no da lo esperado, si alguno da error, si `harden` no consigue arreglar lo que dice o si el `rollback` no lo deja todo como estaba.

No hay máquinas de GitHub con Windows 11 ni controladores de dominio, así que hay siete controles sin probar ahí: `WIN-DEF-007`, `WIN-DEF-008`, `WIN-ENC-001`, `WIN-SYS-007` y los tres `WIN-DC`.

**Cuando algo cambia**, el resumen del trabajo propone el fichero nuevo con lo que hay que mirar marcado con `# REVISAR`:

1. Si un control falla, mira en la evidencia si la imagen lo incumple de verdad. Si no, es un falso positivo: se arregla la regla o el probe, nunca el fichero.
2. Si ahora se cumple, busca por qué: ha cambiado la imagen o la regla.
3. Quita las marcas y guarda el fichero.

También se puede comparar a mano, con los informes que deja el trabajo:

```bash
go run ./scripts/lab check -golden scripts/lab/esperado/windows-2025.txt -propose propuesta.txt informe.json
```

## Capturas para la documentación

```bash
node scripts/demo/capturas.mjs
```

Rehace las imágenes de `docs/assets` con el equipo ficticio, en unos segundos. Necesita Node 22 o posterior y un navegador Chromium. No enseñes nunca datos de un equipo de verdad.

## Publicar una versión

1. Escribe las notas en `docs/releases/vX.Y.Z.md`, sin título.
2. Si estrena algo del proceso (la primera firma, un cambio en los instaladores), publica antes una candidata: `git tag v1.0.0-rc.1 && git push origin v1.0.0-rc.1`. Nadie la recibe sin pedirla con `--version`.
3. `git tag v1.0.0 && git push origin v1.0.0`, desde `main`.
4. `release.yml` comprueba que la clave de firma es la buena, pasa los tests, compila, firma y publica.
5. Comprueba lo publicado en una máquina limpia de cada sistema: la orden de instalar y la [firma](instalacion.md#comprobar-una-descarga-a-mano).

### La clave de firma

Es ECDSA P-256 ([ADR-0009](adr/0009-releases-firmadas.md)). La parte privada vive en el secreto `ADARVE_SIGNING_KEY` del repositorio y en una copia fuera de línea. La pública está en `internal/selfupdate/release-signing.pub` y en los dos instaladores; un test comprueba que es la misma.

Para cambiarla:

1. `openssl ecparam -name prime256v1 -genkey -noout -out nueva.key`
2. Añade la pública nueva **junto a** la antigua en `release-signing.pub` y en los dos instaladores.
3. Publica una versión firmada todavía con la antigua: así los equipos aprenden la nueva.
4. Cambia el secreto. Cuando no queden equipos con versiones anteriores a la del paso 3, retira la antigua.

## Para enviar un cambio

- Mensajes, documentación y textos de la herramienta, en español. Los identificadores del código, en inglés.
- Un commit dice qué cambia para quien usa Adarve y por qué.
- Un error arreglado llega con el test que lo habría encontrado.
- Una decisión de diseño importante se escribe como [ADR](adr/README.md).
