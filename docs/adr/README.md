# Decisiones de arquitectura (ADR)

Registro de decisiones importantes: contexto, opciones, decisión y consecuencias. Si se decide otra cosa, se escribe un ADR nuevo y el antiguo lo enlaza; en los antiguos solo se corrigen datos que han dejado de ser ciertos.

| ADR | Título | Estado |
|---|---|---|
| [0001](0001-go-como-lenguaje.md) | Go como lenguaje del agente y del servidor | Aceptada |
| [0002](0002-reglas-declarativas.md) | Reglas declarativas en YAML | Aceptada |
| [0003](0003-standalone-primero.md) | Modo standalone primero, flota después | Aceptada |
| [0004](0004-sin-ejecucion-arbitraria.md) | Sin ejecución arbitraria de comandos | Aceptada |
| [0005](0005-instalador-de-una-linea.md) | Instalador de una línea con verificación SHA-256 | Aceptada |
| [0006](0006-informe-html-autocontenido.md) | Informe HTML autocontenido | Aceptada; 0014 cambia cómo se genera |
| [0007](0007-remediacion-transaccional.md) | Remediación transaccional con acciones tipadas | Aceptada |
| [0008](0008-consola-local.md) | Consola local en 127.0.0.1, con token | Aceptada; la sustituyen en parte 0012 y 0013 |
| [0009](0009-releases-firmadas.md) | Releases firmadas con una clave ECDSA propia | Aceptada |
| [0010](0010-formatos-estables.md) | Formatos estables y política de compatibilidad | Aceptada |
| [0011](0011-dead-man-switch-persistente.md) | Dead-man switch como tarea del sistema | Aceptada |
| [0012](0012-cambios-desde-la-consola.md) | La consola pide los cambios y la terminal los autoriza | Aceptada |
| [0013](0013-consola-sin-compilacion.md) | La página de la consola, en módulos sin compilar | Aceptada |
| [0014](0014-informes-sin-javascript.md) | Los informes HTML se leen sin JavaScript | Aceptada |
