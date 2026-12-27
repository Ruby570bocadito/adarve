# Adarve

**Audits and hardens Windows, Windows Server and Linux. Everything it changes can be undone.**

[![CI](https://github.com/Ruby570bocadito/adarve/actions/workflows/ci.yml/badge.svg)](https://github.com/Ruby570bocadito/adarve/actions/workflows/ci.yml)
[![Lab](https://github.com/Ruby570bocadito/adarve/actions/workflows/laboratorio.yml/badge.svg)](docs/desarrollo.md#laboratorio)
[![Licence](https://img.shields.io/badge/licence-Apache--2.0-blue)](LICENSE)

[Leer en español](README.md)

Adarve is a single-file program that checks how a machine is configured, explains what is wrong and why it matters, and can fix it. An *adarve* is the walkway along the top of a fortress wall, the one the guards patrol. Here each check of a machine is a *ronda*, a round.

The program itself and the full documentation are in Spanish.

<picture><source media="(prefers-color-scheme: dark)" srcset="docs/assets/consola-oscura.png"><img src="docs/assets/consola.png" alt="The Adarve console showing the summary of a demo server"></picture>

## What it does

- **Checks 161 controls** on Windows 10 and 11, Windows Server and Linux, according to the machine's role. It only reads. For each one it shows the value it found, where it found it and what it expected.
- **Fixes 121 of them.** It saves the current value, makes the change, checks it and, if it has no effect, puts things back. A change that could lock you out of SSH or Remote Desktop undoes itself unless you confirm that you can still get in.
- **Shows what can be reached from the network**: which program listens on each port, and whether the firewall lets in anyone, a few or no one.
- **Keeps watch every day** and tells you when something gets worse: Event Viewer, syslog, ntfy, Slack, Discord or Teams.
- **Works from the terminal or the browser**, and writes HTML reports for people and JSON for programs.

## Try it

There is no signed release yet, so for now you build it. You need [Go](https://go.dev/dl/):

```bash
git clone https://github.com/Ruby570bocadito/adarve && cd adarve
go build -o adarve ./cmd/adarve
sudo ./adarve scan
```

On Windows, `go build -o adarve.exe .\cmd\adarve` and then `.\adarve.exe scan` in an administrator console.

To see the console without looking at your own machine, use a made-up server:

```bash
go run ./scripts/demo -serve 127.0.0.1:8799
```

Once v1.0.0 is out, a [single command](docs/instalacion.md) will install and update it.

## In two minutes

```bash
sudo adarve scan --open       # check the machine and open the report
sudo adarve harden            # see what it would fix, without changing anything
sudo adarve harden --apply    # fix it
sudo adarve rollback          # put it back as it was
sudo adarve surface           # what can be reached from the network
sudo adarve ui                # all of it, in the browser
```

Part of what a round prints, on a made-up server (failed checks, with the value found and the one expected):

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

## Why you can trust it

- **Nothing changes unless you ask.** `scan` only reads, and `harden` only shows the plan unless you add `--apply`.
- **Rules carry no commands.** They are data: what to read, what value to expect and what to change, from a closed list of kinds of change.
- **The console alone cannot change the machine.** Every change is authorised with a code that only appears in the terminal.
- **Downloads will be signed** from v1.0.0 on, and nothing that fails the check gets installed.
- **It says what it does not know.** Whatever it could not read shows as "not evaluated", not as passed.

## Where it is tested

| System | How |
|---|---|
| Ubuntu 24.04, Windows Server 2022 and 2025 | On every change, on freshly created machines: each control's result is compared with one reviewed by hand, and fixes are applied and undone |
| Ubuntu 26.04 | A round, the installer and a full fix and rollback |
| Windows 10 and 11, domain controllers, Debian, RHEL and derivatives | They have their rules, but no automated test on those systems |

Controls cite NIST SP 800-53 and MITRE ATT&CK. They do not cite CIS, STIG or ENS yet.

## Documentation (in Spanish)

[Installation](docs/instalacion.md) · [Usage](docs/uso.md) · [Console](docs/consola.md) · [Fixing and undoing](docs/remediacion.md) · [Exposure](docs/exposicion.md) · [Many machines](docs/operacion.md) · [Writing rules](docs/reglas.md) · [Development](docs/desarrollo.md) · [everything else](docs/README.md)

Found a security problem? [SECURITY.md](SECURITY.md) explains how to report it.

## Licence

[Apache 2.0](LICENSE). The typefaces used by the console and the reports (Archivo, Eczar, Geologica, IBM Plex Mono and Work Sans) ship with their SIL Open Font License next to each file. MITRE ATT&CK® is a registered trademark of The MITRE Corporation.

Up to version 0.4.3, Adarve was called Bastion. The installer [moves everything over](docs/instalacion.md#si-vienes-de-bastion).
