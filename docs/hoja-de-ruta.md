# Hoja de ruta

## Qué es la versión 1.0

> Llevar el programa en un USB, auditar un Windows 11, un Windows Server 2022 y un Ubuntu 24.04, endurecerlos con vuelta atrás y entregar un informe que se pueda defender.

Es una herramienta para **un equipo**. Lo que no sirve para eso viene después.

**Hecho:** la ronda, las reparaciones con vuelta atrás, la exposición, la ronda diaria, la consola con cambios autorizados desde la terminal, los informes, los formatos congelados, el laboratorio y los instaladores probados de punta a punta.

**Falta para publicarla:**

- Guardar la clave de firma en el repositorio.
- Publicar una candidata e instalarla en máquinas limpias.
- Publicar la v1.0.0.

## Después

Por orden de lo que más falta hace:

1. **Laboratorio propio** para lo que GitHub no tiene: Windows 11, un controlador de dominio, Debian y RHEL.
2. **Más controles**, empezando por el nivel 1 de CIS: derechos de usuario, bloqueo de cuentas, auditd, PAM, Office y Edge.
3. **Citar CIS, STIG y ENS** en cada control, con la versión del documento y comprobado contra él.
4. **`surface fix` en Linux**: ufw, firewalld y nftables.
5. **Saber qué gestiona cada directiva** preguntándolo al sistema (GPO e Intune), en lugar de deducirlo de la ruta.
6. **Comprobaciones tuyas después de un cambio**: que responda un puerto o una web, y si no, deshacer.
7. **Paquetes**: MSI con firma de Windows, `.deb` y `.rpm`.

## Más lejos

Con la 1.0 asentada, la misma base serviría para una flota: agentes, un servidor y una consola común. Sería otro producto, y no está empezado. Hasta entonces, para muchos equipos: [Operación](operacion.md).
