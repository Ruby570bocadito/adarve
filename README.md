<div align="center">

# 🛡️ Adarve

**Security auditing and hardening for Windows, Windows Server and Linux**

Checks your machines' security configuration against hardening profiles,
scores your security posture, maps it to MITRE ATT&CK and tells you what to fix first.

[![CI](https://github.com/Ruby570bocadito/adarve/actions/workflows/ci.yml/badge.svg)](https://github.com/Ruby570bocadito/adarve/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/Ruby570bocadito/adarve?sort=semver)](https://github.com/Ruby570bocadito/adarve/releases/latest)
![Platforms](https://img.shields.io/badge/platforms-Windows%20%7C%20Windows%20Server%20%7C%20Linux-2a78d6)

[Install](#-one-line-install) · [Usage](docs/10-guia-de-uso.md) · [Documentation](docs/README.md) · [Roadmap](docs/13-hoja-de-ruta.md)

<sub>Formerly <b>Bastion</b>. Updating with the installer carries everything over: history, exceptions, snapshots and the daily round.</sub>

<sub>The documentation in <code>docs/</code> and the program's own output are in Spanish for now.</sub>

</div>

---

![The Adarve console: each section of the wall is a category of controls; when wave 1 is simulated, the sections that fix themselves grow and the score rises from 74% to 89%](docs/assets/demo.gif)

<details>
<summary>More screenshots: the wall, the gates and the HTML report</summary>

| The wall (`adarve ui`) | The gates: attack surface |
|---|---|
| ![Adarve console: the wall by category, with one section selected](docs/assets/consola.png) | ![Adarve console: network ports shown as gates that are open, behind a portcullis, or closed](docs/assets/consola-puertas.png) |

| Round report, day theme | Round report, night theme |
|---|---|
| ![Adarve HTML report, light theme](docs/assets/informe-claro.png) | ![Adarve HTML report, dark theme](docs/assets/informe-oscuro.png) |

<sub>Demo data from a fictional server (`web-01`), evaluated with Adarve's real code: [`scripts/demo`](scripts/demo).</sub>

</details>

## ✨ What it does today

| | |
|---|---|
| 🔍 **Read-only audit** | 161 real controls for Windows 10/11, Windows Server 2016-2025 (member and DC) and Linux (Ubuntu, Debian, RHEL and derivatives). `scan` never modifies the system. What only a person can judge (who should be an administrator, who may use sudo…) is left **for manual review**, with the evidence gathered and kept out of the score. |
| 🛡️ **Safe hardening** | `adarve harden` fixes 121 controls with a dry run, a snapshot first, verification and **automatic rollback**; changes go in waves by breakage risk, with a dead-man switch for SSH/RDP. |
| 🎯 **Role-based profiles** | Workstation, member server, domain controller and Linux server, with L1/L2 levels. Adarve detects the role and picks the profile. |
| 📊 **Posture score** | Severity-weighted score (0-100, A-F), broken down by category and by severity. |
| 📝 **Expiring exceptions** | Accept a failed control with a reason, an owner and an expiry date (one year at most): it's listed separately, doesn't count, and fails again when it expires. |
| 🧭 **MITRE ATT&CK** | Every control links to techniques and mitigations. The report shows which techniques remain exposed. |
| 🧾 **Evidence** | For every control: the actual value, the expected value and where the data came from (registry key, `sshd -T`, `secedit`...). |
| 🛠️ **Guided remediation** | For what isn't automatic: a summary, the GPO path, copy-ready commands, breakage risk and impact. |
| 🌐 **Self-contained HTML report** | A single file, light and dark mode, filters, works offline, prints to PDF. |
| 🌍 **Attack surface** | `adarve surface` lists what is listening on the network and which process owns it, evaluates the firewall (Windows, nftables and iptables, which cover ufw and firewalld) to say whether each port is open to anyone, restricted or filtered, and flags exposed risky services (SMB, RDP, Redis, Docker API…) and shares open to everyone. |
| 🖥️ **Local console** | `adarve ui` opens a browser dashboard with the score trend, the hardening plan by waves, the history and the exceptions. Bound to 127.0.0.1 only, with a token. |
| ⚙️ **CI/CD ready** | Stable JSON output and `--min-score` to fail a golden-image pipeline. |
| 🔄 **Signed self-update** | `adarve update` and the installers verify the release signature and the SHA-256 checksum before installing anything. The rules ship inside the binary. |

## 🚀 One-line install

The same command **installs, updates, sets up and runs a first scan**. Run it again whenever you want to update.

**Linux** (as root):

```bash
curl -fsSL https://raw.githubusercontent.com/Ruby570bocadito/adarve/main/scripts/install.sh | sudo bash
```

**Windows** (PowerShell as administrator):

```powershell
irm https://raw.githubusercontent.com/Ruby570bocadito/adarve/main/scripts/install.ps1 | iex
```

Options, offline install, internal mirrors and uninstalling: [docs/09-instalacion.md](docs/09-instalacion.md).

## 🧪 Quick start

```bash
adarve info                        # detected platform, role and profile
adarve scan                        # audit with the default profile
adarve scan --save --open          # save and open the HTML report
adarve ui                          # browser console: trend, plan and history
adarve surface                     # what an attacker can reach from the network
adarve surface fix --apply         # restrict what's open to anyone to the local network (Windows, with rollback)
adarve schedule enable             # daily scan: trend and alerts when exposure changes
adarve schedule notify --set URL   # alerts on your phone or in a chat (ntfy, Slack, Discord, Teams)
adarve scan -p win-workstation-l2  # a different profile
adarve scan --format json          # JSON output (integrations)
adarve scan --min-score 80         # exit code 2 if the score falls short (CI/CD)
adarve rules show WIN-NET-001      # details and remediation for one control
adarve harden                      # dry run: what would change (touches nothing)
adarve harden --apply              # fix wave 1 (no or low risk)
adarve rollback                    # undo the last change
adarve exceptions add LNX-FW-001 --reason "Filtered at the perimeter" --expires 90d
adarve update                      # update Adarve and its rules
```

Sample output (the program currently prints in Spanish):

```text
  ▲ ADARVE  · auditoría de hardening  0.1.0
  ────────────────────────────────────────────────────────────────────────
  Equipo    web-01 · Ubuntu 24.04.1 LTS · kernel 6.8.0 · amd64
  Perfil    Linux Servidor · Nivel 1 (linux-server-l1)
  Escaneo   57 controles en 39 ms

  POSTURA    65/100 D  ███████████████████████░░░░░░░░░░░░░
           ✓ 22 superados   ✗ 15 fallidos   ! 0 errores   ○ 20 no aplican

  FALLIDOS (15)
  ✗ ALTO     LNX-FW-001    Firewall de host activo
                           ufw: actual no configurado · esperado yes
  ✗ ALTO     LNX-MAC-001   Control de acceso obligatorio activo (AppArmor o SELinux)
  ...
```

## 🗺️ Where it's heading

**v1.0** will be the best tool for hardening **a single machine**: audit Windows 11, Windows Server 2022 and Ubuntu 24.04, harden them with rollback and deliver a report you can defend, with no known false positives and signed releases.

| Area | What's left |
|---|---|
| Identity | Rename to Adarve, reports with the new identity, screenshots and GIF |
| Trust | Signed releases, security analysis and *fuzzing* in CI, installers tested end to end |
| Accuracy | Lab with *golden files* on 3 systems, `manual` state |
| Stability | Frozen schemas and an operations guide |

Details and the status of each task are in the [roadmap](docs/13-hoja-de-ruta.md). Fleets, defense and enterprise mode are the [long-term vision](docs/15-vision-a-largo-plazo.md), after v1.0.

## 🔐 Security principles

- **Nothing changes unless you ask.** `scan` is read-only and `harden` is a dry run unless you pass `--apply`. Every change saves the previous state first, is verified, and is rolled back if it fails.
- **No arbitrary execution.** Rules are declarative data: a rule pack cannot run commands. The system commands the probes use are fixed in the code and called by absolute path.
- **Signed releases.** The installer and `adarve update` verify the signature of `checksums.txt` with the public key they carry, then the file's SHA-256 checksum.
- **Hardened report.** Data read from the system is never interpreted as HTML, and the page has a CSP with a nonce.

More in [docs/08-seguridad-de-la-plataforma.md](docs/08-seguridad-de-la-plataforma.md). To report a vulnerability: [SECURITY.md](SECURITY.md).

## 📚 Documentation

All the documentation (in Spanish) is in [`docs/`](docs/README.md): vision, architecture, tooling, rule engine, safe remediation, control catalog, UI design, security, installation, user guide, development, testing, roadmap, compliance frameworks and architecture decision records (ADRs).

## 🧑‍💻 Development

```bash
make build        # bin/adarve
make test         # tests
make lint         # gofmt + go vet (Linux and Windows)
make rules-lint   # validate the rule pack
sudo make scan    # scan this machine
```

Full guide: [docs/11-desarrollo.md](docs/11-desarrollo.md).
