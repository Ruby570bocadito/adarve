# Escribir reglas

Un control es una **regla**: un trozo de YAML que dice qué leer, qué se espera y cómo se arregla. No contiene código, así que un paquete de reglas no puede ejecutar nada en el equipo ([ADR-0002](adr/0002-reglas-declarativas.md)).

- Las oficiales están en [`rules/`](../rules) y van dentro del programa. Se ven con `adarve rules list` y en el [catálogo](catalogo.md).
- Las tuyas van en `rules.d` (`/etc/adarve/rules.d` o `C:\ProgramData\Adarve\rules.d`), o en otra carpeta con `--rules-dir`. Se suman a las oficiales, no las sustituyen: un ID repetido es un error.
- El formato es [estable](formatos.md) en toda la versión 1.

## Una regla completa

```yaml
# yaml-language-server: $schema=https://raw.githubusercontent.com/Ruby570bocadito/adarve/main/rules/schema/rule.schema.json
id: ACME-NET-001
title: LLMNR deshabilitado
description: La resolución de nombres multicast (LLMNR) debe estar deshabilitada.
rationale: Herramientas como Responder responden a LLMNR para capturar contraseñas cifradas.
category: Red
severity: high                     # critical, high, medium, low o info
platforms: [windows]               # basta con que el equipo tenga una
requires: []                       # opcional: tiene que tenerlas todas
profiles: [win-workstation-l1, win-server-l1]
references:
  nist: [CM-7, SC-20]
  mitre_techniques: [T1557.001]
  mitre_mitigations: [M1042]
check:                             # qué se comprueba
  probe: registry
  path: HKLM\SOFTWARE\Policies\Microsoft\Windows NT\DNSClient
  name: EnableMulticast
  op: eq
  expected: 0
  default: 1                       # lo que hace el sistema si nadie lo ha configurado
remediation:                       # cómo se arregla
  summary: Desactivar la resolución multicast con la directiva del cliente DNS.
  gpo: Configuración del equipo > Plantillas administrativas > Red > Cliente DNS > Desactivar la resolución de nombres multicast
  commands: reg add "HKLM\SOFTWARE\Policies\Microsoft\Windows NT\DNSClient" /v EnableMulticast /t REG_DWORD /d 0 /f
  breaking_risk: low               # none, low, medium o high: decide la ola
  actions:                         # opcional: lo que hará "adarve harden"
    - type: registry.set
      path: HKLM\SOFTWARE\Policies\Microsoft\Windows NT\DNSClient
      name: EnableMulticast
      value: 0
impact: Los equipos sin DNS dejarán de encontrarse por su nombre en la red local.
```

Otros campos: `reboot_required: true`, si hace falta reiniciar, y `safety: remote-access`, si puede cortar SSH o el escritorio remoto. `commands` es texto para una persona; Adarve no lo ejecuta nunca.

Compruébala antes de usarla:

```bash
adarve rules lint /etc/adarve/rules.d     # errores de escritura, con su sitio
sudo adarve scan --rule ACME-NET-001 -a   # qué lee en este equipo
```

Un campo mal escrito es un error, no se ignora. Un fichero puede tener varias reglas separadas por `---`.

## A qué equipos se aplica

`platforms` se cumple con **una** de las etiquetas del equipo; `requires`, con **todas**. Si falta alguna de `requires`, el control sale como «no aplica». `adarve info` enseña las de tu equipo.

| Etiqueta | Equipo |
|---|---|
| `windows` | Cualquier Windows |
| `windows-client`, `windows-server` | Windows 10 y 11, o Windows Server |
| `windows-member`, `windows-dc` | Un servidor que no es controlador de dominio, o que sí |
| `windows-joined` | Unido a un dominio o a Entra ID |
| `windows-build-17763`, `-18362`, `-22621`, `-26100` | Esa compilación de Windows o una posterior |
| `windows-credential-guard` | Una edición que incluye Credential Guard |
| `linux` | Cualquier Linux |
| `linux-debian`, `linux-ubuntu`, `linux-rhel`, `linux-fedora`, `linux-suse` | La distribución o su familia |
| `sudo-classic`, `sudo-rs` | Qué `sudo` tiene instalado |
| `container` | Un contenedor: Docker, Podman, LXC… |

Dentro de una regla, `when` limita **una comprobación o una acción**. Es una lista de etiquetas que se tienen que cumplir todas, y `!` delante niega:

```yaml
actions:
  - {type: registry.set, path: HKLM\…\Lsa, name: RunAsPPL, value: 2, when: [windows-build-22621]}
  - {type: registry.set, path: HKLM\…\Lsa, name: RunAsPPL, value: 1, when: ["!windows-build-22621"]}
```

Lo que no es para ese equipo se salta como si no estuviera.

## Comprobaciones

| Campo | Para qué |
|---|---|
| `probe` y sus parámetros | Qué se lee ([lista](#probes)) |
| `field` | Qué dato de lo leído; cada probe tiene uno por defecto. Admite rutas: `Domain.Enabled` |
| `op`, `expected` | Con qué se compara ([lista](#operadores)) |
| `default` | Qué valor usa el sistema si nadie lo ha configurado |
| `on_missing` | Si no existe y no hay `default`: `fail` (lo normal), `pass` o `na` |
| `each` | Si el valor es una lista: tienen que cumplir `all` o basta `any` |
| `label` | Un nombre para el informe |

Se combinan con `all` y `any`:

```yaml
check:
  any:
    - {label: directiva, probe: registry, path: HKLM\SOFTWARE\Policies\…, name: UserAuthentication, op: eq, expected: 1}
    - all:
        - {label: sin directiva, probe: registry, path: HKLM\SOFTWARE\Policies\…, name: UserAuthentication, op: absent}
        - {label: ajuste local, probe: registry, path: HKLM\SYSTEM\…, name: UserAuthentication, op: eq, expected: 1, default: 1}
```

Es el patrón de «la directiva manda sobre lo local». El resultado es el primero que haya entre los hijos, en este orden:

- `all`: falla, error, sin evaluar, cumple, no aplica.
- `any`: cumple, error, sin evaluar, falla, no aplica.

Así, un `any` con un dato que no se ha podido leer no dice que falla: dice que no lo sabe.

### Lo que decide una persona

Con `op: manual`, Adarve reúne los datos (quién es administrador, qué dice sudoers) y no da un veredicto. No puntúa ni entra en `harden`. Solo puede ser la comprobación principal, sin `expected`.

## Operadores

| `op` | Cumple si el valor… |
|---|---|
| `eq`, `ne` | Es igual, o distinto. No distingue mayúsculas; `"14"` es 14, y `yes`, `on`, `true` y `1` son lo mismo |
| `gt`, `gte`, `lt`, `lte` | Es mayor, mayor o igual, menor, menor o igual |
| `between` | Está entre los dos, incluidos: `[1, 5]` |
| `in`, `not_in` | Está en la lista, o no está |
| `contains`, `not_contains` | Contiene todos los de la lista, o ninguno |
| `regex`, `not_regex` | Coincide con la expresión regular (RE2), o no |
| `bits_set`, `bits_clear`, `bits_any` | Tiene todos esos bits, ninguno, o alguno |
| `mode_max` | Son permisos no más abiertos que `"0640"` (entre comillas) |
| `exists`, `absent` | Existe, o no |
| `manual` | Lo decide una persona |

## Probes

Leen el sistema y nunca lo cambian. Las órdenes que usan están fijas en el código.

| Probe | Parámetros | Qué da (en negrita, el dato por defecto) |
|---|---|---|
| `file_content` | `path` | **`value`**: el contenido de un fichero pequeño |
| `file_regex` | `path`, `pattern`, `ignore_comments` | **`count`**, `matches`, `files` |
| `file_kv` | `path`, `key`, `separator`, `case_insensitive` | **`value`**: gana la última aparición; `file` |
| `sysctl` | `key` | **`value`** en uso. Con `net.ipv4.conf.*.…`, el que aplica el kernel en cada interfaz |
| `file` | `path` | **`mode`**, `owner`, `group`, `uid`, `gid`, `type`, `size`, `exists` |
| `sshd` | `key` | **`value`** que usa el servidor SSH (`sshd -T`) |
| `kmod` | `name` | **`loaded`**, `available`, `install_disabled`, `blacklisted`, `install_command` |
| `systemd` | `unit` | **`enabled`**, `active`, `load_state` |
| `mount` | `path` | **`options`**, `mounted`, `fstype`, `source` |
| `package` | `name` | **`installed`**, `version` |
| `apt_config` | `key` | **`value`** final de una opción de APT (`apt-config dump`) |
| `sudoers` | | **`grants`**: las líneas que dan permisos, con los `@include`; `use_pty`, `logfile` y `nopasswd` (cuántas no piden contraseña) |
| `accounts` | | **`login`**: las cuentas locales que pueden abrir sesión |
| `firewall` | | **`input`**: qué hace el firewall de Linux con lo que ninguna regla menciona, `drop` o `accept` |
| `registry` | `path`, `name` | **`value`**, `type`. La ruta admite un `*`: da una lista |
| `secpol` | `section`, `key` | **`value`** de la directiva de seguridad |
| `auditpol` | `guid` | **`value`**: 0 nada, 1 aciertos, 2 errores, 3 ambos |
| `service` | `name` | **`start_type`**, `state`, `display_name` |
| `ps` | `query` | Según la consulta: hay que decir `field` |

`path` admite comodines y listas en los probes de ficheros.

Las consultas de `ps` son una lista cerrada: `smb_server`, `smb_client`, `firewall`, `firewall_profiles`, `firewall_policy`, `defender_realtime`, `defender_status`, `defender_prefs`, `defender_asr`, `defender_exclusions`, `bitlocker_os`, `device_guard`, `optional_features`, `smb_shares`, `local_admins` y `file_signatures`.

Si el dato solo se puede leer con privilegios y no los hay, el control sale «sin evaluar». No es un fallo.

## Acciones

Lo que `adarve harden` hará si el control falla. Los tipos y sus límites están en [Reparar](remediacion.md#qué-sabe-cambiar).

| Tipo | Parámetros |
|---|---|
| `registry.set` | `path` (solo `HKLM`), `name`, `value`, `value_type` (`DWORD`, `QWORD`, `SZ`, `EXPAND_SZ`) |
| `secpol.set` | `section: System Access`, `key`, `value` |
| `auditpol.set` | `guid`, `success`, `failure` |
| `service.config` | `name`, `start_type` (`disabled`, `manual`, `auto`), `stop` |
| `defender.asr` | `guid`, `mode` (`block`, `audit`, `warn`, `disabled`) |
| `defender.pref` | `name`, `value` |
| `firewall.remote_address` | `rule` (el nombre interno de la regla del firewall), `remote: LocalSubnet` |
| `sysctl.set` | `key` (también `net.ipv4.conf.*.…`, para todas las interfaces), `value`, `optional` |
| `sshd.set` | `key`, `value` |
| `kmod.block` | `name` |
| `systemd.disable` | `unit`, `mask` |
| `file.mode` | `path`, `mode`, `owner`, `group` |
| `file.kv_set` | `path` (dentro de `/etc`), `key`, `value`, `separator` |
| `sudoers.defaults` | `option` |

Varias acciones se aplican en orden y, si una falla, se deshacen las anteriores de esa regla.

## Perfiles

Un perfil es un nombre que las reglas citan en `profiles`:

```yaml
id: acme-web
name: Servidor web de ACME
description: La base de servidor más lo nuestro.
platforms: [linux]
extends: [linux-server-l1]     # todas las reglas de ese perfil
default_for: []                # etiquetas en las que se elige solo
```

Va en un fichero dentro de una carpeta `profiles/`.

## Para que una regla sea buena

1. **Una idea por control.** Dos cambios independientes son dos reglas.
2. **Lee lo que el sistema usa**, no lo que dice un fichero: `sshd -T`, no `sshd_config`.
3. **Pon el `default` del sistema.** Es la diferencia entre un aviso falso y uno cierto.
4. **`on_missing: na`** si que no exista significa que no aplica.
5. **Sé honesto con `breaking_risk` e `impact`.** Alguien va a decidir con eso.
6. **Que se pueda seguir la reparación**: la ruta completa de la directiva y órdenes que se puedan repetir.

## Marcos y licencias

Todos los controles citan [NIST SP 800-53](https://csrc.nist.gov/pubs/sp/800/53/r5/upd1/final), y 146 de los 161, técnicas o mitigaciones de [MITRE ATT&CK](https://attack.mitre.org/).

El formato tiene sitio para CIS, STIG y ENS (`cis`, `stig`, `ens`), pero **ninguna regla oficial los cita todavía**. Sus números cambian de una versión a otra, y uno equivocado en un informe de cumplimiento es peor que ninguno. Se añadirán con la versión del documento y comprobados contra él.

Si escribes reglas a partir de esas fuentes:

| Fuente | Qué puedes hacer |
|---|---|
| NIST SP 800-53, DISA STIG | Son de dominio público: copiar textos y números |
| MITRE ATT&CK | Citar técnicas con su atribución |
| CIS Benchmarks | Citar los números. Los textos son CC BY-NC-SA: no copiarlos en un producto comercial |
| Líneas base de Microsoft | Usar los valores; no redistribuir los paquetes |
| ENS y guías CCN-STIC | Citar; consultar al CCN antes de redistribuirlas |

MITRE ATT&CK® es una marca registrada de The MITRE Corporation. CIS Benchmarks™ es una marca del Center for Internet Security, Inc.
