# Reparar y deshacer

`adarve harden` arregla lo que falla en una ronda. Lo que cambia se puede deshacer, y lo que no surte efecto lo deshace él mismo.

```bash
sudo adarve harden                    # el plan; no cambia nada
sudo adarve harden --apply            # aplicar la ola 1
sudo adarve harden --wave 2 --apply   # también lo de riesgo medio
sudo adarve rollback                  # deshacer lo último
```

121 de los 161 controles se reparan solos. Los demás dependen de algo que Adarve no debe decidir por ti (cifrar el disco, quién es administrador, qué firewall usas): su ficha explica cómo hacerlo.

## Qué pasa al aplicar

Con cada control del plan, uno detrás de otro:

1. **Guarda** el valor que hay ahora en un fichero, antes de tocar nada.
2. **Aplica** el cambio.
3. **Comprueba** el control otra vez.
4. Si no se cumple, **lo deja como estaba** y sigue con el siguiente. Pasa, por ejemplo, cuando la protección contra alteraciones de Defender o una directiva de grupo lo anulan.

Si el proceso muere a mitad (un corte de luz, una sesión que se cae), lo guardado en el paso 1 permite deshacer también el cambio que estaba en marcha. Con Ctrl+C termina el control que tiene entre manos, o lo deshace si falla, y no empieza ninguno más.

## Las olas

Cada control dice qué riesgo hay de que su arreglo rompa algo. Se empieza por lo seguro:

| Ola | Riesgo | Ejemplos |
|---|---|---|
| 1, la de por defecto | Ninguno o bajo | Auditoría, registro de PowerShell, LLMNR, módulos del kernel que nadie usa |
| 2 | Medio | NTLMv2 obligatorio, NetBIOS, reenvío de paquetes en Linux |
| 3 | Alto | Kerberos solo con AES, firma LDAP obligatoria, SSH solo con clave |

`--wave 2` incluye la 1, y `--wave 3`, las tres. Antes de la 2 y la 3, prueba en un equipo que puedas permitirte parar.

El plan enseña cada cambio con su valor de antes y el de después, qué puede dejar de funcionar y si hace falta reiniciar.

## SSH y escritorio remoto

Hay 11 controles que pueden dejarte fuera si estás conectado por SSH o por escritorio remoto. Se omiten salvo con `--include-remote`, y entonces van los últimos y con un **dead-man switch**:

1. Adarve arma una tarea del sistema que deshará esos cambios cuando venza el plazo.
2. Los aplica.
3. Te pide que abras **una sesión nueva**, sin cerrar la que tienes, y escribas `confirmar`.
4. Si no lo haces en dos minutos (la pregunta se cierra 15 segundos antes), o si la sesión se corta, los cambios se deshacen solos. También si el equipo se reinicia.

`--confirm-timeout 5m` da más tiempo. `--no-deadman` lo desactiva: solo para máquinas de usar y tirar.

La tarea se ejecuta como SYSTEM o root, así que solo se arma si nadie sin privilegios puede cambiar el programa. Si no puede armarla (no hay systemd, o el programa está en una carpeta de descargas), Adarve usa un proceso aparte y avisa de que ese no sobrevive a un reinicio. Si tampoco puede, no toca nada que corte el acceso.

## Equipos de un dominio

Lo que gestiona una directiva de grupo se marca así y no se cambia en local: la directiva lo volvería a poner. Corrígelo en la GPO, o usa `--force-local` si sabes que no lo toca. Adarve lo deduce de la ruta y del tipo de cada ajuste; no consulta la directiva ni Intune.

## Deshacer

```bash
adarve history                              # los cambios, con su identificador
sudo adarve rollback                        # el último
sudo adarve rollback chg-20261015-193000    # uno concreto
```

Deshace en orden inverso y, si algo falla, sigue con lo demás. Antes enseña lo que va a restaurar y pregunta. Se puede repetir: solo reintenta lo que quedó pendiente. Qué hacer si no lo consigue: [Operación](operacion.md#un-rollback-falla).

Lo mismo se puede hacer desde la [consola](consola.md#cambiar-algo).

## Opciones de `harden`

| Opción | Para qué |
|---|---|
| `--apply` | Aplicar; sin ella solo enseña el plan |
| `-w, --wave 1\|2\|3` | Hasta qué riesgo llegar |
| `--rule`, `--category`, `-p` | Solo esos controles, esas categorías o ese perfil |
| `--include-remote` | Incluir lo que puede cortar el acceso remoto |
| `--confirm-timeout`, `--no-deadman` | El plazo para confirmar, o quitarlo |
| `--force-local` | Cambiar en local lo que gestiona una directiva de grupo |
| `-y, --yes` | No preguntar, para scripts. No vale con `--include-remote`, que necesita a alguien que confirme |

## Qué sabe cambiar

No hay ninguna acción «ejecutar una orden» ([ADR-0004](adr/0004-sin-ejecucion-arbitraria.md)). Cada cambio es de un tipo conocido, con parámetros comprobados, y sabe volver atrás:

| Windows | Qué cambia |
|---|---|
| `registry.set` | Un valor de `HKLM` |
| `secpol.set` | La directiva de contraseñas y bloqueo |
| `auditpol.set` | Una subcategoría de auditoría |
| `service.config` | El inicio de un servicio, y pararlo |
| `defender.asr`, `defender.pref` | Una regla ASR o una opción de Defender |
| `firewall.remote_address` | Desde dónde admite conexiones una regla del firewall (lo usa [`surface fix`](exposicion.md#cerrar-lo-abierto-surface-fix)) |

| Linux | Qué cambia | Dónde |
|---|---|---|
| `sysctl.set` | Un parámetro del kernel | `/etc/sysctl.d/99-zz-adarve.conf`. También `/etc/ufw/sysctl.conf`, si dice otra cosa: ufw lo aplica después, en cada arranque |
| `sshd.set` | Una opción de SSH, validada con `sshd -t` | `/etc/ssh/sshd_config.d/00-adarve.conf` |
| `kmod.block` | Impedir que se cargue un módulo | `/etc/modprobe.d/adarve-<módulo>.conf` |
| `sudoers.defaults` | Una opción de sudo, validada con `visudo -c` | `/etc/sudoers.d/00-adarve` |
| `systemd.disable` | Parar y deshabilitar una unidad | |
| `file.mode` | Permisos y dueño de un fichero | |
| `file.kv_set` | Una clave de un fichero de `/etc`, como `login.defs` | El propio fichero |

En Linux, Adarve escribe en ficheros suyos siempre que el sistema lo permite, así que las actualizaciones de paquetes no chocan con ellos. Varios controles comparten fichero: deshacer uno quita solo sus líneas. Donde ya haya ficheros de Bastion, el nombre anterior de Adarve, se siguen usando esos.

## Dónde queda guardado

```
snapshots/
├── changes.log               todo lo que ha hecho, un evento por línea
└── chg-20261015-193000/
    ├── manifest.json         cada cambio con el valor que había antes
    └── deadman.log           solo si tocó el acceso remoto
```

Está en `/var/lib/adarve` o en `C:\ProgramData\Adarve`. No lo borres mientras quieras poder volver atrás. El manifiesto tiene [formato estable](formatos.md): una versión nueva sabe deshacer lo que hizo una anterior.
