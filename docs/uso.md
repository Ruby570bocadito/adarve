# Uso

Adarve lee cómo está configurado un equipo, dice qué falla y por qué importa, y puede repararlo dejando siempre la vuelta atrás preparada.

Ejecútalo como **administrador** o con **`sudo`**. Sin privilegios también funciona, pero hay datos que el sistema no enseña (la directiva de seguridad, BitLocker, `/etc/shadow`…): esos controles salen «sin evaluar» y la puntuación, «parcial».

## Empezar

```bash
adarve info                  # qué equipo es y qué perfil le toca
sudo adarve scan --open      # una ronda, con el informe en el navegador
sudo adarve harden           # qué repararía; no cambia nada
sudo adarve harden --apply   # repararlo
sudo adarve rollback         # dejarlo como estaba
sudo adarve ui               # todo lo anterior, en el navegador
```

## Todas las órdenes

| Orden | Qué hace | Más |
|---|---|---|
| `scan` | Una ronda: evalúa el equipo sin cambiar nada | [abajo](#una-ronda-scan) |
| `harden` | Repara lo que falla. Sin `--apply` solo enseña el plan | [Reparar](remediacion.md) |
| `rollback [ID]` | Deshace un cambio; sin ID, el último | [Reparar](remediacion.md#deshacer) |
| `history` | Los cambios aplicados | |
| `exceptions` | Riesgos aceptados, con motivo y fecha | [abajo](#aceptar-un-riesgo-exceptions) |
| `surface` | Qué escucha en la red y quién puede llegar | [Exposición](exposicion.md) |
| `schedule` | Una ronda cada día, con avisos | [abajo](#una-ronda-cada-día-schedule) |
| `ui` | La consola, en el navegador | [Consola](consola.md) |
| `rules list`, `rules show <ID>` | Los controles y su ficha | [Catálogo](catalogo.md) |
| `rules lint`, `rules doc` | Validar reglas propias, generar el catálogo | [Reglas](reglas.md) |
| `profiles` | Los perfiles disponibles | |
| `info` | Sistema, rol, perfil y rutas | |
| `update`, `init`, `version` | Actualizar, crear las carpetas, versión | [Instalación](instalacion.md) |

`adarve <orden> --help` explica todas las opciones. Valen para cualquier orden:

- `--rules-dir <carpeta>`: añade reglas propias (se puede repetir).
- `--no-color`: sin colores. También con la variable `NO_COLOR`.
- `--trust-env`: con privilegios, tener en cuenta las variables `ADARVE_*` ([por qué se ignoran](instalacion.md#rutas)).

Para completar órdenes con el tabulador: `adarve completion bash|zsh|fish|powershell`.

## Una ronda: `scan`

```bash
sudo adarve scan                               # el perfil que le toca al equipo
sudo adarve scan --save --open                 # guardarla y abrir el informe
sudo adarve scan -p linux-server-l2            # un perfil más estricto
sudo adarve scan --category SSH,Firewall -a    # solo esas categorías, con lo que se cumple
sudo adarve scan -o informe.html -o informe.json
sudo adarve scan --min-score 80 -q             # para un pipeline: código 2 si no llega
```

![El informe de una ronda](assets/informe.png)

| Opción | Para qué |
|---|---|
| `-p, --profile` | El perfil. Por defecto, el de `config.yaml` o el del rol del equipo |
| `--save` | Guardar el informe (HTML y JSON) con los demás |
| `--open` | Abrir el informe al terminar |
| `-o, --output` | Guardarlo donde digas, en `.html` o `.json` |
| `-f, --format json` | Sacar el JSON por la salida estándar |
| `-a, --all` | Enseñar también lo que se cumple y lo que no aplica |
| `--rule`, `--category` | Solo esos controles o categorías. La puntuación es la suya, y ninguna ronda se compara con esa |
| `--min-score` | Terminar con código 2 si la puntuación es menor |
| `-q, --quiet` | Sin resumen en la terminal |

Si hay una ronda guardada del mismo equipo y perfil, cada ronda nueva dice qué ha empeorado y qué se ha arreglado desde entonces.

### Perfiles

| Perfil | Para | Nivel 2 |
|---|---|---|
| `win-workstation-l1` | Windows 10 y 11 | `win-workstation-l2` |
| `win-server-l1` | Windows Server | `win-server-l2` |
| `win-dc-l1` | Controlador de dominio | |
| `linux-server-l1` | Linux, también de escritorio | `linux-server-l2` |

El nivel 1 es la base que debería cumplir cualquier equipo. El 2 es más estricto y puede chocar con algún programa o dispositivo antiguo.

### Qué significa cada estado

| | Estado | Qué quiere decir | ¿Puntúa? |
|---|---|---|---|
| ✓ | Superado | Cumple | Sí |
| ✗ | Fallido | No cumple | Sí |
| ◇ | Excepción | Falla, pero alguien ha aceptado el riesgo hasta una fecha | No |
| ? | Revisión manual | Solo lo puede juzgar una persona: quién debe ser administrador, quién puede usar sudo, un bloque `Match` de SSH que cambia algo para unos usuarios. Adarve reúne los datos | No |
| ⊘ | Sin evaluar | Hacían falta privilegios para leerlo | No; puntuación parcial |
| ! | Error | No se ha podido leer por otro motivo | No; puntuación parcial |
| ○ | No aplica | Este equipo no lo tiene | No |

«Por defecto» junto a un valor quiere decir que nadie lo ha configurado y que ese es el que usa el sistema.

### La puntuación

Es la parte del total que se cumple, contando más lo más grave: un control crítico pesa 10, uno alto 5, uno medio 3 y uno bajo 1. Va de 0 a 100, y solo llega a 100 si no falla nada. A partir de 90 es una A; de 80, B; de 70, C; de 60, D; por debajo, F.

Sirve para ver si un equipo mejora y para comparar equipos con el mismo perfil. No es una medida de lo seguro que es.

## Aceptar un riesgo: `exceptions`

Cuando un control falla y hay un buen motivo para no arreglarlo, se acepta por escrito y con fecha:

```bash
sudo adarve exceptions add WIN-SYS-003 --reason "Equipo sin UEFI; se sustituye en enero" --expires 2027-01-31
sudo adarve exceptions add LNX-FW-001 --reason "Lo filtra el cortafuegos del perímetro" --expires 90d
adarve exceptions
sudo adarve exceptions remove LNX-FW-001
```

- El motivo es obligatorio, de 10 a 500 caracteres.
- La caducidad también: una fecha o un plazo (`90d`, `12w`, `6m`, `1y`), un año como mucho.
- `--owner` dice quién responde de ella; por defecto, tú. `--host` la limita a unos equipos, separados por comas.
- `remove` quita todas las del control. Para quitar solo una, `--host` con los mismos equipos con los que se creó.

Mientras vale, el control no cuenta en la puntuación y `harden` no lo toca. Al caducar vuelve a fallar y Adarve lo avisa. Añadirla otra vez la renueva.

Se guardan en `exceptions.yaml`, junto a `config.yaml`. Si lo editas a mano, las que estén mal (sin motivo, sin fecha, de más de un año) se ignoran con un aviso.

## Una ronda cada día: `schedule`

```bash
sudo adarve schedule enable               # cada día a las 09:00
sudo adarve schedule enable --at 13:30
adarve schedule                           # cómo está y las últimas veces
sudo adarve schedule disable
```

Usa el Programador de tareas en Windows y systemd en Linux (o cron, si no hay systemd). Cada día guarda una ronda y un análisis de exposición, los compara con los anteriores y avisa si algo ha empeorado. Si el equipo estaba apagado a esa hora, se hace al encenderlo, salvo con cron.

La tarea se ejecuta como SYSTEM o root, así que solo se programa si nadie sin privilegios puede cambiar el programa. Donde lo deja el instalador es un sitio seguro; una carpeta de descargas, no.

### Avisos

Siempre queda anotado en el Visor de eventos (Aplicación, origen Adarve: 100 bien, 200 peor, 300 error) o en syslog (`journalctl -t adarve`), donde lo puede recoger un SIEM. Para que te llegue al móvil o a un chat:

```bash
sudo adarve schedule notify --set https://ntfy.sh/un-tema-dificil-de-adivinar
sudo adarve schedule notify --set - < webhook.txt     # para no dejar la dirección en el historial
sudo adarve schedule notify                           # mandar una prueba
sudo adarve schedule notify --clear
```

Reconoce ntfy, Slack, Discord y Teams; a cualquier otra dirección le manda un [JSON](formatos.md). Solo guarda la dirección si la prueba llega. Avisa cuando algo empeora o falla; con `--when always`, cada día.

El mensaje lleva el nombre del equipo, las puntuaciones y los títulos de lo que ha cambiado, nunca los valores leídos.

## Configuración: `config.yaml`

La crea `adarve init`. Todo es opcional:

```yaml
profile: auto                 # o un perfil concreto
reports:
  dir: /var/lib/adarve/reports
  keep: 30                    # cuántas rondas se guardan
rules:
  extra_dirs:
    - /etc/adarve/rules.d     # tus reglas
update:
  repo: ""                    # otro repositorio de GitHub
  releases_url: ""            # o un espejo interno
notify:
  webhook: ""                 # lo escribe "adarve schedule notify --set"
  format: ""                  # ntfy, slack, discord, teams o json; vacío, se deduce
  when: changes               # o always
```

Una clave que no existe se avisa con su línea. Si el fichero está mal escrito, puedes seguir mirando, pero ni `harden` ni la ronda diaria hacen nada hasta que lo corrijas: con los valores por defecto usarían otro perfil.

Con privilegios, Adarve no usa este fichero, `exceptions.yaml`, tus reglas ni las instantáneas si los puede cambiar alguien que no sea administrador, y lo dice. `sudo adarve init` aparta lo que no es de fiar, con otro nombre para que lo revises, y corrige los permisos.

## Códigos de salida

| Código | Significa |
|---|---|
| 0 | Todo bien |
| 1 | Error, o no se ha podido aplicar ningún cambio. También si sobra una palabra en la orden o se pide un control, una categoría o un perfil que no existe |
| 2 | No llega a lo que pedías: `scan --min-score`, `surface --fail-on` |
| 3 | Algo ha empeorado: `surface --fail-on-new`, `schedule run` |
| 4 | `harden` o `surface fix` solo han aplicado una parte |
| 130 | Interrumpido con Ctrl+C |
