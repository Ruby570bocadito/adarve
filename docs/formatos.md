# Formatos estables

Lo que otros programas pueden leer de Adarve, o escribir para él, sin miedo a que cambie. La decisión está en el [ADR-0010](adr/0010-formatos-estables.md).

## Qué es estable

| Formato | Esquema | De dónde sale | Todos los campos |
|---|---|---|---|
| Una ronda | `adarve.report/v1` | `scan --format json`, `-o informe.json`, los informes guardados | [report.txt](../internal/compat/testdata/report.txt) |
| La exposición | `adarve.surface/v1` | `surface --format json`, los análisis guardados | [surface.txt](../internal/compat/testdata/surface.txt) |
| Un aviso | `adarve.notify/v1` | Un webhook con formato `json` | [notify.txt](../internal/compat/testdata/notify.txt) |
| Las excepciones | `adarve.exceptions/v1` | `exceptions.yaml` | [exceptions.txt](../internal/compat/testdata/exceptions.txt) |
| Un cambio aplicado | `adarve.change/v1` | `snapshots/<ID>/manifest.json` | [change.txt](../internal/compat/testdata/change.txt) |
| La configuración | | `config.yaml` | [config.txt](../internal/compat/testdata/config.txt) |
| Reglas y perfiles | | El paquete oficial y `rules.d` | [Reglas](reglas.md) y su [esquema](../rules/schema/rule.schema.json) |
| La línea de órdenes | | Órdenes, opciones y [códigos de salida](uso.md#códigos-de-salida) | |

El texto de la terminal, el informe HTML y la API de la [consola](consola.md#desde-un-script) **no** son estables. Para automatizar, usa el JSON.

## Una ronda en JSON

```json
{
  "schema": "adarve.report/v1",
  "tool": { "name": "adarve", "version": "1.0.0" },
  "host": { "hostname": "web-01", "os": "linux", "name": "Ubuntu 24.04.1 LTS", "role": "server" },
  "profile": { "id": "linux-server-l1", "name": "Linux Servidor · Nivel 1" },
  "started_at": "2026-12-23T09:00:00Z",
  "score": { "value": 74, "grade": "C", "scored": true, "partial": false, "passed": 45, "failed": 14 },
  "results": [
    {
      "rule": { "id": "LNX-SSH-001", "title": "…", "severity": "high" },
      "status": "fail", "actual": "yes", "expected": "no", "source": "sshd -T"
    }
  ],
  "changes": { "since": "2026-12-22T09:00:00Z", "score_before": 71, "regressions": [], "fixed": [] }
}
```

`status` es `pass`, `fail`, `error`, `skipped`, `exception`, `manual` o `na`. Está recortado: la lista completa de campos es la de la tabla.

Un 0 no siempre es una nota. Estos campos solo aparecen, a `true`, cuando hay que tenerlo en cuenta:

| Campo | Dónde | Qué quiere decir |
|---|---|---|
| `filtered` | Una ronda | Solo se miró una parte (`--rule`, `--category`). `score` y `changes.score_before` son de esos controles, no del equipo |
| `changes.unscored_before` | Una ronda | En la anterior no se pudo evaluar nada: `score_before` no es una nota |
| `scan_unscored`, `surface_unscored` | Un aviso y `schedule.log` | Esa ronda o ese análisis no se pudo hacer: `scan_score` o `surface_score` no es una nota |

Con `jq`, lo que falla y es grave:

```bash
sudo adarve scan --format json | jq -r '.results[] | select(.status == "fail" and (.rule.severity == "high" or .rule.severity == "critical")) | .rule.id'
```

## Qué puede cambiar

Dentro de la versión 1 solo se **añade**: campos opcionales, valores nuevos en una lista (un estado, un tipo de hallazgo), reglas, órdenes y opciones. Los textos también pueden mejorar.

Quitar un campo, cambiarle el nombre, el tipo o el significado, o hacerlo obligatorio exige un esquema nuevo (`…/v2`), y Adarve seguirá leyendo el anterior durante toda la versión mayor siguiente. Un control retirado no presta su ID a otro. Una orden que se vaya a quitar avisa antes durante al menos una versión.

La garantía va en un sentido: lo que hoy funciona seguirá funcionando con una versión más nueva, no al revés.

## Qué tiene que hacer quien los lee

- Comprobar `schema` antes que nada.
- Ignorar los campos que no conozca.
- Tratar un valor que no conozca como «sin evaluar», no como un error.
- No depender del orden.

## Cómo se comprueba

Un test compara los tipos del código con esas listas de campos: si algo falta o cambia, falla; si aparece algo nuevo, también, para que sea una decisión. Otro carga un [paquete de reglas](../rules/testdata/v1/rules.d) que usa toda la sintaxis, y otro lee una carpeta de datos de Bastion, el nombre anterior de Adarve.
