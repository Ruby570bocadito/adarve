# Exposición: qué se ve desde la red

`adarve surface` responde a tres preguntas: qué programas aceptan conexiones, quién puede llegar a ellos y qué conviene cerrar.

```bash
sudo adarve surface                  # riesgos y puertos que escuchan en la red
sudo adarve surface --all            # también lo que solo escucha en el propio equipo
sudo adarve surface -o puertas.html  # informe para compartir o imprimir (también .json)
sudo adarve surface --save           # guardarlo: el siguiente dirá qué ha cambiado
```

Ejecútalo con privilegios. Sin ellos no se ven los programas de otros usuarios y en Linux no se puede leer el firewall; la salida avisa de lo que falta.

## Quién puede llegar

Adarve no se queda en «el puerto está abierto». Lee el firewall y sigue sus reglas como lo haría una conexión nueva:

| Alcance | Qué quiere decir | ¿Es un riesgo? |
|---|---|---|
| **Abierto** | Cualquiera puede conectarse, o el firewall está desactivado | Según el servicio |
| **Limitado** | Solo desde unas direcciones, una interfaz, una VPN o la red local | Un nivel menos |
| **Filtrado** | El firewall no deja pasar a nadie | No |
| **Local** | Solo escucha en el propio equipo (`--all`) | No |

- **Windows:** reglas locales, de directiva de grupo y de Intune, con el perfil de red activo. Una regla de bloqueo gana a una de permiso, y con «bloquear todas las conexiones entrantes» no vale ninguna de permiso.
- **Linux:** nftables e iptables, y por tanto también ufw y firewalld, que generan reglas de esos dos. Los puertos que publica Docker cuentan como abiertos, porque no pasan por la cadena de entrada.

Ante una regla que no sabe interpretar, Adarve no da el puerto por cerrado.

## Qué busca

| Hallazgo | Gravedad |
|---|---|
| Un servicio de riesgo al que se llega: Telnet, SMB, RDP, bases de datos, la API de Docker… | Según el servicio |
| `SURF-FW-ALLOWALL`: una regla que lo permite todo | Alta |
| `SURF-FW-USERALLOWALL`: lo mismo, solo para los programas de un usuario | Media |
| `SURF-APPS-OPEN`: programas que instaló alguien y aceptan conexiones de cualquiera | Baja |
| `SURF-BADSIG`: un programa cambiado después de firmarlo (Windows) o distinto del de su paquete (Linux) | Alta; media si solo falla el certificado |
| `SURF-UNSIGNED`, `SURF-UNPACKAGED`: un programa sin firma, o que no es de ningún paquete | Baja |
| `SURF-SHARE-…`: carpetas compartidas abiertas a todos, exportaciones NFS peligrosas | Media o alta |

Lo que Windows comparte de fábrica y hace falta (`SYSVOL` y `NETLOGON` en un controlador de dominio, la lectura de `print$`) no cuenta, salvo que alguien le haya añadido permisos.

Que un programa no esté firmado no significa que sea malo: muchas herramientas y juegos no lo están. Es una lista para repasar.

SSH abierto solo cuenta en estaciones de trabajo; en un servidor es lo normal.

La puntuación empieza en 100 y resta 30 por cada riesgo crítico, 15 por uno alto, 7 por uno medio y 3 por uno bajo.

## Cerrar lo abierto: `surface fix`

En Windows, Adarve puede limitar a la red local las reglas del firewall que abren un puerto a cualquiera:

```powershell
adarve surface fix                          # el plan, regla por regla
adarve surface fix --apply
adarve surface fix SURF-APPS-OPEN --apply   # solo ese hallazgo
```

Funciona como [`harden`](remediacion.md): guarda cómo estaba cada regla, la cambia, comprueba que ha quedado limitada y, si no, la devuelve a como estaba. Se deshace con `adarve rollback`. Los puertos por los que quizá estás entrando (RDP, SSH, WinRM, VNC) se quedan fuera salvo con `--include-remote`, que arma el [dead-man switch](remediacion.md#ssh-y-escritorio-remoto).

Las reglas que vienen de una directiva de grupo o de Intune se cambian allí.

En Linux, cada hallazgo dice qué hacer, pero Adarve no toca el firewall.

## Enterarse de los cambios

Con un análisis guardado, cada uno nuevo enseña lo que ha cambiado: servicios que aparecen o desaparecen, puertos que se abren o se cierran y riesgos nuevos o resueltos. Es la forma de saber que el programa que instalaste ayer ha abierto un puerto.

[`adarve schedule`](uso.md#una-ronda-cada-día-schedule) lo hace cada día y avisa. Para un script propio:

```bash
sudo adarve surface --save --fail-on-new   # código 3 si la exposición ha crecido
sudo adarve surface --fail-on high         # código 2 si hay algo alto o crítico
```

## Límites

- Mira un equipo desde dentro. No sabe si delante hay un router o un cortafuegos que ya lo tapa.
- No mira el tráfico: dice qué puede conectarse, no quién se ha conectado.
- Los programas de contenedores salen, pero no se comprueba de qué paquete son.
