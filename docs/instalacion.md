# Instalación

> **Todavía no hay ninguna versión firmada publicada.** Los instaladores y `adarve update` exigen la firma, así que las órdenes de esta página funcionarán cuando salga la v1.0.0. Hasta entonces, [compila desde el código](desarrollo.md#empezar): `go build ./cmd/adarve`.

Una sola orden instala Adarve, prepara sus carpetas y hace una primera ronda, que solo lee. La misma orden sirve para actualizar.

## Linux

Hace falta amd64 o arm64, root, `bash`, `tar`, `openssl`, `curl` o `wget` y `sha256sum` o `shasum`.

```bash
curl -fsSL https://raw.githubusercontent.com/Ruby570bocadito/adarve/main/scripts/install.sh | sudo bash
```

Las opciones van detrás de `--`:

```bash
curl -fsSL https://raw.githubusercontent.com/Ruby570bocadito/adarve/main/scripts/install.sh | sudo bash -s -- --no-scan
```

| Opción | Variable | Para qué |
|---|---|---|
| `--version vX.Y.Z` | `ADARVE_VERSION` | Una versión concreta; por defecto, la última |
| `--no-scan` | `ADARVE_NO_SCAN=1` | No hacer la primera ronda |
| `--force` | | Reinstalar aunque ya esté al día, o [desinstalar con un cambio sin confirmar](#desinstalar) |
| `--local <fichero.tar.gz>` | | [Instalar sin conexión](#sin-conexión) |
| `--releases-url <url>` | `ADARVE_RELEASES_URL` | Descargar de un [espejo interno](#espejo-interno) |
| `--repo <dueño/repo>` | `ADARVE_REPO` | Descargar de otro repositorio de GitHub |
| `--prefix <carpeta>` | `ADARVE_PREFIX` | Dónde va el binario; por defecto, `/usr/local/bin` |
| `--insecure` | | Aceptar una release sin firma. Una firma que no vale se rechaza siempre |
| `--uninstall [--purge]` | | [Desinstalar](#desinstalar) |

Para leer el script antes de ejecutarlo:

```bash
curl -fsSLO https://raw.githubusercontent.com/Ruby570bocadito/adarve/main/scripts/install.sh
less install.sh
sudo bash install.sh
```

## Windows

Windows 10 y 11, y Windows Server 2016 a 2025, en amd64 o arm64. Abre PowerShell como administrador y pega:

```powershell
irm https://raw.githubusercontent.com/Ruby570bocadito/adarve/main/scripts/install.ps1 | iex
```

Si la ventana no es de administrador, el instalador pide permiso (UAC) y sigue en otra.

Con parámetros:

```powershell
& ([scriptblock]::Create((irm https://raw.githubusercontent.com/Ruby570bocadito/adarve/main/scripts/install.ps1))) -NoScan
```

| Parámetro | Variable | Para qué |
|---|---|---|
| `-Version vX.Y.Z` | `ADARVE_VERSION` | Una versión concreta |
| `-NoScan` | `ADARVE_NO_SCAN=1` | No hacer la primera ronda |
| `-NoOpen` | | No abrir el informe al terminar |
| `-Force` | | Reinstalar aunque ya esté al día, o [desinstalar con un cambio sin confirmar](#desinstalar) |
| `-Local <fichero.zip>` | | [Instalar sin conexión](#sin-conexión) |
| `-ReleasesUrl <url>` | `ADARVE_RELEASES_URL` | Descargar de un [espejo interno](#espejo-interno) |
| `-Repo <dueño/repo>` | `ADARVE_REPO` | Descargar de otro repositorio de GitHub |
| `-Insecure` | | Aceptar una release sin firma. Una firma que no vale se rechaza siempre |
| `-Uninstall [-Purge]` | | [Desinstalar](#desinstalar) |

## Qué hace el instalador

1. Averigua la última versión y la compara con la instalada.
2. Descarga `checksums.txt` y su firma, y **comprueba la firma** con la clave pública que lleva dentro.
3. Descarga el archivo de tu sistema y comprueba su suma SHA-256.
4. Mira que el programa funcione en tu equipo y sea de la versión pedida, y lo cambia de una vez. Si algo falla, se queda el que había.
5. Ejecuta `adarve init`, que crea las carpetas con permisos solo para administradores.
6. Hace la primera ronda y te dice dónde está el informe.

Si la descarga del script se corta a medias, no se ejecuta nada.

## Rutas

| | Linux | Windows |
|---|---|---|
| Programa | `/usr/local/bin/adarve` | `C:\Program Files\Adarve\adarve.exe` |
| Configuración | `/etc/adarve/` | `C:\ProgramData\Adarve\` |
| Informes | `/var/lib/adarve/reports/` | `C:\ProgramData\Adarve\reports\` |
| Instantáneas | `/var/lib/adarve/snapshots/` | `C:\ProgramData\Adarve\snapshots\` |

En la carpeta de configuración están `config.yaml`, `exceptions.yaml` y `rules.d/`, para tus reglas.

Sin privilegios, los informes van a tu carpeta: `~/.local/share/adarve/reports` en Linux y `%LOCALAPPDATA%\Adarve\reports` en Windows.

`ADARVE_HOME` pone la configuración y los datos en otra carpeta, útil para desarrollar. Con privilegios se ignora, igual que `ADARVE_RELEASES_URL`, `ADARVE_REPO` y las tres con el nombre antiguo (`BASTION_…`), salvo con `--trust-env`: en Windows cualquier programa del usuario puede fijarlas, y una consola de administrador las hereda.

## Actualizar

```bash
sudo adarve update            # la última versión
sudo adarve update --check    # solo mirar si hay una nueva
sudo adarve update --version v1.0.0
```

Comprueba la firma y la suma igual que el instalador. Las reglas van dentro del programa, así que se actualizan con él. En Windows, desde una ventana normal, pide permiso y termina en otra.

`--version` también sirve para volver a una versión anterior, siempre que esté firmada: las de antes de la v1.0.0 no lo están y se llamaban de otra forma, así que no se pueden instalar con las órdenes de hoy.

## Comprobar una descarga a mano

```bash
curl -fsSLO https://raw.githubusercontent.com/Ruby570bocadito/adarve/main/internal/selfupdate/release-signing.pub
openssl dgst -sha256 -verify release-signing.pub -signature checksums.txt.sig checksums.txt
sha256sum -c --ignore-missing checksums.txt
```

Cada archivo lleva además una atestación de GitHub que dice de qué repositorio, qué flujo y qué etiqueta salió:

```bash
gh attestation verify adarve_linux_amd64.tar.gz --repo Ruby570bocadito/adarve
```

## Sin conexión

Copia a una misma carpeta el archivo de tu sistema, `checksums.txt` y `checksums.txt.sig`, los tres de la misma release, y el instalador:

```bash
sudo bash install.sh --local ./adarve_linux_amd64.tar.gz
```

```powershell
.\install.ps1 -Local .\adarve_windows_amd64.zip
```

## Espejo interno

Cualquier servidor web sirve, con la misma estructura que GitHub:

```
https://espejo.interno/adarve/
├── latest/download/version.txt      la etiqueta de la última, por ejemplo v1.0.0
└── download/v1.0.0/
    ├── checksums.txt
    ├── checksums.txt.sig
    ├── adarve_linux_amd64.tar.gz
    ├── adarve_linux_arm64.tar.gz
    ├── adarve_windows_amd64.zip
    └── adarve_windows_arm64.zip
```

Se indica en el instalador (`--releases-url` o `-ReleasesUrl`), en `adarve update --releases-url` o en `config.yaml`:

```yaml
update:
  releases_url: https://espejo.interno/adarve
```

La firma protege aunque alguien controle el espejo: no puede colar un programa suyo, ni una versión antigua como si fuera la nueva. Lo que sí puede es callarse que hay otra más reciente, porque `version.txt` no va firmado. Tiene que servirse por HTTPS; `http://` solo se admite hacia el propio equipo.

## Si vienes de Bastion

Adarve se llamaba Bastion hasta la v0.4.3. Vuelve a ejecutar el instalador (`bastion update` no encuentra las versiones nuevas) y él se encarga:

- Traslada la configuración, tus reglas, los informes, las excepciones y las instantáneas, y pone al día las rutas de `config.yaml`.
- Si tenías activada la ronda diaria, la programa a la misma hora. La de Bastion se retira siempre.
- Borra el programa antiguo y su entrada en el `PATH`.

`adarve rollback` deshace también lo que aplicó Bastion. En Linux, si ya existe un fichero suyo, como `/etc/sysctl.d/99-zz-bastion.conf`, Adarve sigue escribiendo en él en vez de crear otro que le lleve la contraria.

## Desinstalar

```bash
curl -fsSL https://raw.githubusercontent.com/Ruby570bocadito/adarve/main/scripts/install.sh | sudo bash -s -- --uninstall
```

```powershell
& ([scriptblock]::Create((irm https://raw.githubusercontent.com/Ruby570bocadito/adarve/main/scripts/install.ps1))) -Uninstall
```

Quita el programa y la ronda diaria. La configuración, los informes y las instantáneas se conservan; con `--purge` o `-Purge` también se borran.

Si acabas de cambiar algo del acceso remoto y no lo has confirmado, no desinstala: quitaría el [dead-man switch](remediacion.md#ssh-y-escritorio-remoto), que es lo único que te devolvería el acceso. Espera a que se deshaga solo, o usa `adarve rollback`, y repite. Con `--force` o `-Force` desinstala ya y el cambio se queda.

**Desinstalar no deshace los cambios** que hizo `adarve harden`. Si quieres volver atrás, ejecuta antes `adarve rollback`: sin instantáneas ya no se puede.

Para instalarlo en muchos equipos (GPO, Intune, Ansible): [Operación](operacion.md).
