# Operación

Adarve en muchos equipos (GPO, Intune, Ansible), cómo endurecerlos sin sustos y qué hacer cuando algo sale mal.

Los ejemplos están en [`deploy/`](../deploy) y el CI los ejecuta en máquinas reales. Lo que no puede probar es la GPO o Intune en sí: enlazar la directiva o subir el paquete.

## Antes de desplegar

- **Fija una versión.** Todos los equipos llevan la misma y actualizas cuando tú decides.
- **Sirve la release desde dentro**, con su `checksums.txt.sig`: una carpeta compartida o un [espejo](instalacion.md#espejo-interno).
- **Protege la carpeta de los scripts.** La firma cubre los archivos de la release, no `Deploy-Adarve.ps1` ni `install.ps1`, que se ejecutan como SYSTEM en todos los equipos. Quien pueda cambiarlos controla la flota.
- **Empieza por un grupo piloto**, con un par de equipos de cada tipo.

Desplegar solo instala, programa la ronda diaria y audita. No cambia la configuración de nadie.

## Windows

### La carpeta de despliegue

GPO, Intune y Ansible usan la misma:

```
\\fs01\software$\adarve\v1.0.0\
├── Deploy-Adarve.ps1          de deploy/windows/
├── install.ps1                de scripts/
├── checksums.txt              de la release
├── checksums.txt.sig          de la release
├── adarve_windows_amd64.zip   de la release
└── adarve_windows_arm64.zip   si hay equipos ARM
```

Una carpeta por versión: así se actualiza, o se vuelve atrás, cambiando la ruta y `-Version`.

```powershell
Deploy-Adarve.ps1 -Version v1.0.0 -At 09:00
```

Instala esa versión si no es la que hay, programa la ronda diaria si falta y termina. Se puede ejecutar en cada arranque: si no hay nada que hacer, tarda un par de segundos. Lo que hace queda en `C:\ProgramData\Adarve-despliegue.log`. Con `-NoSchedule` no programa la ronda; con `-Source` toma los ficheros de otra carpeta.

### Con GPO

En una GPO de los equipos, dentro de **Configuración del equipo**:

| Para | Dónde | Qué |
|---|---|---|
| Puestos, que se reinician a menudo | Directivas › Configuración de Windows › Scripts › **Inicio**, pestaña *Scripts* | Programa: `%SystemRoot%\System32\WindowsPowerShell\v1.0\powershell.exe`. Parámetros: `-NoProfile -ExecutionPolicy Bypass -File "\\fs01\software$\adarve\v1.0.0\Deploy-Adarve.ps1" -Version v1.0.0` |
| Servidores, que casi no se reinician | Preferencias › Panel de control › Tareas programadas › Nueva › **Tarea inmediata** | Usuario `NT AUTHORITY\System`, con los privilegios más altos, y el mismo programa y parámetros |

La carpeta compartida tiene que poder leerla el grupo **Equipos del dominio**: los scripts de inicio usan la cuenta del equipo. Si no, el registro dice `Falta \\fs01\…`.

### Con Intune

**Para instalar**, una aplicación Win32:

1. Empaqueta la carpeta: `IntuneWinAppUtil.exe -c <carpeta> -s Deploy-Adarve.ps1 -o <salida>`.
2. Instalar: `powershell.exe -NoProfile -ExecutionPolicy Bypass -File Deploy-Adarve.ps1 -Version v1.0.0`. Desinstalar: `powershell.exe -NoProfile -ExecutionPolicy Bypass -File install.ps1 -Uninstall`. Comportamiento: *Sistema*.
3. Detección: el script [`Detect-Adarve.ps1`](../deploy/intune/Detect-Adarve.ps1), con `$Version` igual a la del paquete.

Para actualizar, un paquete nuevo con la versión nueva en los dos sitios.

**Para ver la postura de cada equipo**, Remediations (necesita licencias Windows Enterprise o equivalentes):

- Detección: [`Detect-Postura.ps1`](../deploy/intune/Detect-Postura.ps1), con el umbral en `$MinScore`. Hace una ronda y escribe una línea que Intune enseña por equipo. Por debajo del umbral, sale «con problemas».
- Corrección, opcional: [`Remediate-Postura.ps1`](../deploy/intune/Remediate-Postura.ps1) aplica la ola 1 en esos equipos. Empieza por un grupo piloto.

### Con Ansible

El CI prueba `Deploy-Adarve.ps1`, pero no esta conexión por WinRM:

```yaml
- name: Adarve en Windows
  hosts: windows
  tasks:
    - name: Carpeta temporal privada
      ansible.windows.win_tempfile:
        state: directory
      register: tmp
    - name: Copiar la carpeta de despliegue
      ansible.windows.win_copy:
        src: adarve-v1.0.0/
        dest: "{{ tmp.path }}\\"
    - name: Instalar o actualizar y programar la ronda
      ansible.windows.win_command: >-
        powershell.exe -NoProfile -ExecutionPolicy Bypass
        -File "{{ tmp.path }}\Deploy-Adarve.ps1" -Version v1.0.0 -At 09:00
      register: adarve
      changed_when: "' instalado en ' in adarve.stdout or 'Ronda diaria programada' in adarve.stdout"
    - name: Borrar la carpeta temporal
      ansible.windows.win_file:
        path: "{{ tmp.path }}"
        state: absent
```

No uses una carpeta fija de `C:\Windows\Temp` o `C:\ProgramData`: cualquier usuario puede crearla antes y cambiar el script justo antes de que se ejecute como SYSTEM.

## Linux con Ansible

[`deploy/ansible/adarve.yml`](../deploy/ansible/adarve.yml) instala o actualiza, programa la ronda diaria, hace una y se trae el informe de cada equipo:

```bash
ansible-playbook -i inventario deploy/ansible/adarve.yml -e adarve_version=v1.0.0
```

| Variable | Por defecto | |
|---|---|---|
| `adarve_version` | | Obligatoria |
| `adarve_hosts` | `all` | A qué equipos |
| `adarve_releases_url` | GitHub | Un espejo interno |
| `adarve_schedule_at` | `09:00` | Hora de la ronda; vacío, sin ronda |
| `adarve_reports_dir` | `deploy/ansible/informes` | Dónde deja `<equipo>.json`; vacío, no los trae |
| `adarve_min_score` | `0` | Los equipos por debajo salen como fallidos |
| `adarve_report` | `/var/lib/adarve/ultima-ronda.json` | Dónde escribe la ronda en cada equipo |
| `adarve_installer`, `adarve_prefix` | `scripts/install.sh`, `/usr/local/bin` | |

Se puede repetir: si no hay nada que cambiar, termina con `changed=0`.

## Recoger los resultados

| Qué | Dónde |
|---|---|
| El último informe de cada equipo | La [carpeta de informes](instalacion.md#rutas), en [JSON](formatos.md); con Ansible, `adarve_reports_dir` |
| Avisos cuando algo empeora | Un webhook: [`adarve schedule notify`](uso.md#avisos) |
| El registro de cada ronda | Visor de eventos (Aplicación, origen Adarve) o `journalctl -t adarve`. También `schedule.log`, en la carpeta de datos |
| La puntuación de cada equipo en Intune | Remediations, con `Detect-Postura.ps1` |

No pongas la dirección del webhook en los parámetros de una GPO: SYSVOL la puede leer cualquier usuario del dominio. Que la tarea la lea de un fichero que solo puedan leer los equipos, con `--set -`.

## Endurecer la flota

1. **Audita** una o dos semanas con la ronda diaria, para saber de dónde partes.
2. **Mira el plan** en los pilotos: `adarve harden`, sin `--apply`.
3. **Aplica la ola 1 en los pilotos** y comprueba lo que usa la gente: programas, accesos, impresoras, copias de seguridad.
4. **Acepta como [excepción](uso.md#aceptar-un-riesgo-exceptions)** lo que deba quedarse como está. `harden` no lo toca.
5. **Extiende la ola 1** por grupos, con `Remediate-Postura.ps1` o con Ansible.
6. **Las olas 2 y 3**, por grupos pequeños y probadas antes.

La ola 1 con Ansible:

```yaml
- name: Aplicar la ola 1
  ansible.builtin.command: adarve harden --apply --yes
  register: ola
  changed_when: "'Nada que aplicar' not in ola.stdout"
  failed_when: ola.rc not in [0, 4]
```

El 4 es que algún control no se ha podido aplicar y se ha quedado como estaba. Los demás sí, y `adarve history` dice cuál falta y por qué.

Los cambios que pueden cortar SSH o RDP necesitan a una persona que confirme, así que un despliegue desatendido no los aplica. No uses `--no-deadman` para saltártelo en equipos que te importen.

## Cuando algo sale mal

### Un rollback falla

```
error: rollback incompleto: LNX-SSH-007 (sshd.set): …
```

Adarve deshace lo que puede y deja pendiente lo demás. Repetir `adarve rollback <ID>` solo reintenta lo pendiente.

1. **Lee el motivo**: en la salida o en `snapshots/changes.log`.
2. **Arregla la causa y repite.**

   | Mensaje | Qué hacer |
   |---|---|
   | Defender no responde | Espera a que `Get-Service WinDefend` diga *Running* y repite |
   | Fichero o clave en uso, acceso denegado | Cierra el programa que lo usa, o reinicia, y repite como administrador o root |
   | `estado previo inválido en el manifiesto` | Alguien lo ha cambiado o está dañado, y Adarve no se fía. Restaura a mano |
   | `la acción … no está disponible en esta plataforma` | Es la instantánea de otro sistema |

3. **Si no se puede, restaura a mano.** El manifiesto guarda cómo estaba todo (`before`):

   ```bash
   M=/var/lib/adarve/snapshots/chg-20261015-193000/manifest.json
   sudo jq '.entries[] | select(.attempted and (.rolled_back | not)) | {seq, rule_id, type: .action.type, error}' "$M"
   sudo jq -r '.entries[] | select(.rule_id == "LNX-SSH-007") | .before.content' "$M" | base64 -d
   ```

   ```powershell
   $m = Get-Content C:\ProgramData\Adarve\snapshots\chg-20261015-193000\manifest.json -Raw | ConvertFrom-Json
   $m.entries | Where-Object { $_.attempted -and -not $_.rolled_back } | Format-List seq, rule_id, action, before, error
   ```

   | Acción | Qué guarda | Cómo volver |
   |---|---|---|
   | `registry.set` | Cada valor: si existía, su tipo y su dato | `reg add`, o `reg delete` si no existía |
   | `secpol.set`, `auditpol.set` | El valor de la directiva | `secpol.msc`, o `auditpol /set /subcategory:…` |
   | `service.config` | Tipo de inicio (2 automático, 3 manual, 4 deshabilitado) y si estaba en marcha | `sc.exe config <servicio> start= auto\|demand\|disabled` |
   | `defender.asr`, `defender.pref` | El modo o el valor | `Add-MpPreference` o `Set-MpPreference` |
   | `firewall.remote_address` | Las direcciones que admitía la regla | `Set-NetFirewallRule -RemoteAddress …` |
   | `sysctl.set` | El fichero, el valor en uso (`runtime` o, por interfaz, `interfaces`) y, si lo cambió, `/etc/ufw/sysctl.conf` (`ufw`) | Restaura los ficheros y `sysctl -w <clave>=<valor>` |
   | `sshd.set`, `sudoers.defaults`, `file.kv_set` | El fichero entero, en base64 | Restáuralo, o bórralo si no existía. Antes, `sshd -t` o `visudo -c -f <fichero>` |
   | `kmod.block` | El fichero y si el módulo estaba cargado | Restaura o borra el fichero y `modprobe <módulo>` |
   | `systemd.disable` | Si estaba habilitada, enmascarada y activa | `systemctl unmask`, `enable` y `start`, según lo que hubiera |
   | `file.mode` | Permisos, dueño y grupo | `chmod` y `chown`. El modo está en decimal: 420 es 0644 |

   Después, `adarve rollback <ID>` escribe lo mismo y lo marca como deshecho.

### Un cambio se cortó a medias

`adarve history` lo enseña como *interrumpido*. `adarve rollback <ID>` deshace todo lo que llegó a aplicar, incluido lo que estaba en marcha.

### Perdiste el acceso por SSH o RDP

Si usaste `--include-remote` y no confirmaste, espera: el [dead-man switch](remediacion.md#ssh-y-escritorio-remoto) lo deshace en dos minutos. Reiniciar también vale, salvo que `harden` avisara de que no sobreviviría a un reinicio.

Si no vuelve:

1. Entra por la consola del hipervisor, la del proveedor de nube, iLO o iDRAC. También sirve su «ejecutar orden».
2. `adarve rollback`.
3. ¿SSH sigue cerrado? Puede que `sshd` no haya podido recargar. `sshd -t` dice qué fichero está mal; arréglalo y `systemctl reload ssh` (`sshd` en RHEL).
4. `snapshots/<ID>/deadman.log` cuenta qué hizo el dead-man switch.

### Un cambio rompió un programa

`adarve rollback <ID>` lo deshace entero. Para quedarte con el resto, acepta como excepción el control que molesta y vuelve a aplicar.

### La ronda diaria no se ejecuta

- `adarve schedule` enseña cómo está y las últimas veces.
- En Windows, la tarea es `\Adarve\Escaneo diario`. En Linux, `systemctl status adarve-scan.timer`.
- Si al activarla dice `no se programa`, alguien sin privilegios puede cambiar el programa. Usa el instalador, que lo deja en un sitio protegido.
- Si `config.yaml` está mal escrito, la ronda no se hace: usaría otro perfil y la comparación con ayer no valdría. Queda anotado en `adarve schedule` y termina con código 1.
- Un código 3 no es un fallo: algo ha empeorado.

### Adarve ignora la configuración

Con privilegios no usa nada que otros puedan cambiar: ni `config.yaml`, ni `exceptions.yaml`, ni las carpetas de reglas de `extra_dirs`, estén donde estén. `adarve init` restablece los permisos de las carpetas de Adarve y aparta lo que no es de fiar, también instantáneas, informes y `schedule.log`, como `*.no-confiable-<fecha>`: míralo antes de volver a usarlo. Los permisos de una carpeta de reglas que esté en otro sitio los tienes que corregir tú.

### El despliegue falla

- **Windows:** `C:\ProgramData\Adarve-despliegue.log`. `Falta …` es que el fichero no está o el equipo no puede leer la carpeta; `es de otra versión`, que el `.zip` no es el de `-Version`; un error de firma, que `checksums.txt.sig` no es de ese `checksums.txt`.
- **Ansible:** lo dice la tarea que falla. Si la firma o la suma no valen, no se instala nada y se queda la versión anterior.

## Desinstalar

**Quitar Adarve no deshace lo que cambió.** Para volver atrás, `adarve rollback` antes. Con `--purge` o `-Purge` se borran también las instantáneas y ya no se puede. En un equipo con un cambio del acceso remoto sin confirmar, el desinstalador [se niega](instalacion.md#desinstalar) hasta que se deshaga.

- **Windows:** retira primero la GPO o la asignación, o se volverá a instalar. Después, `install.ps1 -Uninstall` una vez.
- **Linux:** `ansible linux -b -m script -a "scripts/install.sh --uninstall"`.
