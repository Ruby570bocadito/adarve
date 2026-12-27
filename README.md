# Adarve

**Audita y endurece Windows, Windows Server y Linux. Todo lo que cambia se puede deshacer.**

[![CI](https://github.com/Ruby570bocadito/adarve/actions/workflows/ci.yml/badge.svg)](https://github.com/Ruby570bocadito/adarve/actions/workflows/ci.yml)
[![Laboratorio](https://github.com/Ruby570bocadito/adarve/actions/workflows/laboratorio.yml/badge.svg)](docs/desarrollo.md#laboratorio)
[![Licencia](https://img.shields.io/badge/licencia-Apache--2.0-blue)](LICENSE)

[Read this in English](README.en.md)

Adarve es un programa de un solo fichero que revisa cómo está configurado un equipo, explica qué falla y por qué importa, y puede repararlo. Un *adarve* es el camino que corre por lo alto de una muralla, el que recorre la guardia. Aquí cada revisión es una **ronda**.

<picture><source media="(prefers-color-scheme: dark)" srcset="docs/assets/consola-oscura.png"><img src="docs/assets/consola.png" alt="La consola de Adarve con el resumen de un servidor de demostración"></picture>

## Qué hace

- **Revisa 161 controles** de Windows 10 y 11, Windows Server y Linux, según el papel del equipo. Solo lee. De cada uno dice el valor que ha encontrado, dónde y cuál esperaba.
- **Repara 121 de ellos.** Guarda cómo estaba, cambia, comprueba y, si no surte efecto, lo deja como estaba. Si un cambio puede dejarte sin SSH o sin escritorio remoto, se deshace solo salvo que confirmes que sigues entrando.
- **Enseña qué se ve desde la red**: qué programa escucha en cada puerto y si el firewall deja llegar a cualquiera, a unos pocos o a nadie.
- **Vigila cada día** y avisa si algo empeora: Visor de eventos, syslog, ntfy, Slack, Discord o Teams.
- **Se usa desde la terminal o desde el navegador**, y deja informes en HTML para personas y en JSON para programas.

## Probarlo

Todavía no hay una versión publicada con firma, así que por ahora se compila. Hace falta [Go](https://go.dev/dl/):

```bash
git clone https://github.com/Ruby570bocadito/adarve && cd adarve
go build -o adarve ./cmd/adarve
sudo ./adarve scan
```

En Windows, `go build -o adarve.exe .\cmd\adarve` y después `.\adarve.exe scan` en una consola de administrador.

Para ver la consola sin mirar tu equipo, con un servidor ficticio:

```bash
go run ./scripts/demo -serve 127.0.0.1:8799
```

Cuando salga la v1.0.0 bastará una [orden de una línea](docs/instalacion.md) para instalarlo y actualizarlo.

## En dos minutos

```bash
sudo adarve scan --open       # revisar el equipo y abrir el informe
sudo adarve harden            # ver qué repararía, sin cambiar nada
sudo adarve harden --apply    # repararlo
sudo adarve rollback          # dejarlo como estaba
sudo adarve surface           # qué se ve desde la red
sudo adarve ui                # todo, en el navegador
```

Un trozo de lo que enseña una ronda, en un servidor inventado:

```text
  POSTURA   71/100 C  █████████████████████████░░░░░░░░░░░
           ✓ 40 superados   ✗ 19 fallidos   ◇ 1 excepción
           ? 2 para revisar a mano   ○ 2 no aplican

  FALLIDOS (19)
  ✗ ALTO     LNX-FS-003    Permisos de /etc/shadow
                           permisos: actual 0644 · esperado permisos ≤ 0640
  ✗ ALTO     LNX-SSH-001   Prohibir el acceso de root por SSH
                           actual yes · esperado no
```

## Por qué puedes fiarte

- **Nada cambia sin pedirlo.** `scan` solo lee y `harden` solo enseña el plan, salvo con `--apply`.
- **Las reglas no llevan órdenes.** Son datos: qué leer, qué valor esperar y qué cambiar, de una lista cerrada de tipos de cambio.
- **La consola no basta para cambiar el equipo.** Cada cambio se autoriza con un código que solo sale en la terminal.
- **Las descargas irán firmadas** desde la v1.0.0, y no se instala nada que no cuadre con la firma.
- **Dice lo que no sabe.** Lo que no ha podido leer sale como «sin evaluar», no como superado.

## Dónde está probado

| Sistema | Cómo |
|---|---|
| Ubuntu 24.04, Windows Server 2022 y 2025 | En cada cambio, en máquinas recién creadas: el resultado de cada control se compara con uno revisado a mano, y se repara y se deshace |
| Ubuntu 26.04 | Una ronda, el instalador y reparar y deshacer |
| Windows 10 y 11, controladores de dominio, Debian, RHEL y derivados | Tienen sus reglas, pero no una prueba automática en esos sistemas |

Los controles citan NIST SP 800-53 y MITRE ATT&CK. Todavía no citan CIS, STIG ni ENS.

## Documentación

[Instalación](docs/instalacion.md) · [Uso](docs/uso.md) · [Consola](docs/consola.md) · [Reparar y deshacer](docs/remediacion.md) · [Exposición](docs/exposicion.md) · [Muchos equipos](docs/operacion.md) · [Escribir reglas](docs/reglas.md) · [Desarrollo](docs/desarrollo.md) · [todo lo demás](docs/README.md)

¿Has encontrado un fallo de seguridad? [SECURITY.md](SECURITY.md) dice cómo avisar.

## Licencia

[Apache 2.0](LICENSE). Los tipos de letra de la consola y de los informes (Archivo, Eczar, Geologica, IBM Plex Mono y Work Sans) van con su licencia SIL Open Font License, junto a cada uno. MITRE ATT&CK® es una marca registrada de The MITRE Corporation.

Hasta la versión 0.4.3, Adarve se llamaba Bastion. El instalador [traslada todo](docs/instalacion.md#si-vienes-de-bastion).
