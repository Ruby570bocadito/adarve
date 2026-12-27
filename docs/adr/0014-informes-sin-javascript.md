# ADR-0014 · Los informes HTML se escriben en Go y se leen sin JavaScript

**Estado:** aceptada · **Fecha:** 2026-12 · Cambia cómo se genera el informe del [ADR-0006](0006-informe-html-autocontenido.md). Sigue siendo un único fichero, sin recursos externos.

## Contexto
El informe era una página vacía con un JSON dentro que el navegador dibujaba al abrirla. Donde los scripts no se ejecutan (la vista previa de un gestor de tíquets o de correo, un navegador endurecido, algunos conversores a PDF) quien lo recibía veía una página en blanco. Es el documento que se entrega: tiene que leerse siempre.

## Opciones
- **Seguir con el JSON y añadir un aviso «activa JavaScript».** Lo más barato, y deja el problema donde estaba.
- **Dibujarlo en el navegador y guardar una copia ya dibujada.** Necesita un navegador en el equipo que se audita.
- **Escribirlo entero en Go con `html/template`.** El escape de cada dato lo hace la librería según el sitio donde va (texto, atributo o dirección).

## Decisión
- `internal/report` calcula lo que enseña el informe (`scan_view.go`, `surface_view.go`) y lo escribe con `html/template`. El fichero contiene todo el texto.
- Filtrar por estado funciona solo con CSS. El JavaScript, que va en el propio fichero, añade comodidades: buscar, copiar una orden, cambiar de tema e imprimir.
- Lleva sus tipos de letra dentro (unos 110 KB): se ve igual en cualquier equipo y sin conexión.
- El único color es un lápiz rojo, que marca lo que queda para una persona. La gravedad son de uno a cuatro palotes y su palabra, así que en blanco y negro no se pierde nada.
- La CSP solo admite el estilo y el script propios, cada uno con su *nonce*.
- Hay hoja de estilos para papel: el PDF que se imprime lleva todos los controles, aunque en pantalla haya un filtro.

## Consecuencias
- ✅ Se lee sin JavaScript, y un test lo comprueba.
- ✅ La salida HTML se puede comprobar en Go, sin navegador.
- ⚠️ El HTML ya no lleva el JSON dentro. Para procesar los datos se guarda también el JSON (`-o informe.json`), que es el formato estable.
