# La consola

```bash
sudo adarve ui
```

Abre en el navegador todo lo que Adarve sabe del equipo. No es una web: la sirve el propio programa, solo escucha en `127.0.0.1` y se cierra con Ctrl+C. Con `sudo`, el navegador se abre con tu usuario, no como root.

| Pantalla | Para qué |
|---|---|
| **Resumen** | Cómo está el equipo, qué mirar primero y qué ganaría cada ola de reparación |
| **Controles** | Buscar y filtrar todos los controles; la ficha de cada uno dice qué se ha leído, por qué importa y cómo se arregla. Se exportan a JSON y a CSV, separado por punto y coma para que un Excel en español lo abra bien |
| **Plan** | Elegir qué reparar viendo cómo quedaría la puntuación |
| **Exposición** | Qué escucha en la red, quién puede llegar y cómo cerrarlo |
| **Historial** | Las rondas y su tendencia, comparar dos, los cambios aplicados y la ronda diaria |
| **Excepciones** | Los riesgos aceptados, por qué y hasta cuándo |

## Tres diseños

El mismo contenido se puede ver de tres formas. El botón «Diseño» pasa de una a otra y Adarve recuerda la elegida, igual que el tema claro u oscuro.

| Diseño | Cómo cuenta el estado del equipo |
|---|---|
| **Almenara** | Una costa de torres vigía. Cada fallo es un fuego, y los puertos abiertos son barcos. Es el de entrada |
| **Plano** | El plano de una muralla: cada control es una piedra y cada fallo, un hueco |
| **Parte** | Un parte escrito, para leerlo o copiarlo en un ticket |

![Diseño Almenara](assets/consola.png)

![Diseño Plano](assets/consola-plano.png)

![Diseño Parte](assets/consola-parte.png)

## Hacer una ronda

«Hacer una ronda» lanza un `scan`, que se guarda con los demás. Sigue aunque cierres la pestaña.

## Cambiar algo

La página pide y **la terminal autoriza**:

1. Eliges en la página qué reparar, qué deshacer o qué riesgo aceptar.
2. Adarve calcula el plan y lo enseña en la página y en la terminal donde abriste la consola. En la terminal aparece además un código de seis cifras.
3. Lees el plan en la terminal y escribes el código en la página.
4. Se aplica ese plan y ningún otro, con la misma instantánea, comprobación y vuelta atrás que desde la terminal.

El código vale cinco minutos y tres intentos. Así, quien consiga colarse en la sesión del navegador puede mirar, hacer una ronda o contestar a la pregunta del acceso remoto, pero no cambiar nada. El porqué está en el [ADR-0012](adr/0012-cambios-desde-la-consola.md).

Si el cambio puede cortar SSH o el escritorio remoto, la página pide que entres desde otro sitio y lo confirmes en menos de dos minutos. Si no, se deshace solo. Si pierdes la conexión, la página espera y, al volver, enseña cómo ha quedado.

Cerrar la pestaña no para nada. Cerrar la consola con Ctrl+C a mitad de un cambio termina el control que tiene entre manos y no empieza los demás; `adarve history` dice qué se hizo.

La consola se queda en solo lectura, y explica por qué, si:

- no la abriste como administrador o con `sudo`;
- no la abriste desde una terminal (como servicio o con la salida redirigida);
- usaste `--read-only`;
- se han escrito nueve códigos mal: ciérrala y ábrela otra vez.

## Opciones

| Opción | Para qué |
|---|---|
| `--port 8790` | Un puerto fijo; por defecto, uno libre |
| `--no-open` | No abrir el navegador |
| `--read-only` | Solo mirar |
| `-p, --profile` | El perfil de la consola: con él se hacen las rondas y el plan, y solo se comparan las rondas de ese perfil |

## En un servidor sin escritorio

Fija el puerto y abre un túnel SSH desde tu equipo:

```bash
sudo adarve ui --port 8790 --no-open            # en el servidor
ssh -L 8790:127.0.0.1:8790 usuario@servidor     # en tu equipo
```

Después abre en tu navegador la dirección que enseñó el servidor.

## Desde un script

La API de la consola acepta el token de esa dirección en la cabecera `X-Adarve-Token`:

```bash
curl -s -H "X-Adarve-Token: $TOKEN" http://127.0.0.1:8790/api/reports
```

Sirve para probar cosas, pero no es un formato estable. Para integrar Adarve con otra herramienta, usa los [informes en JSON](formatos.md).
