package cli

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/Ruby570bocadito/adarve/internal/desktop"
	"github.com/Ruby570bocadito/adarve/internal/platform"
	"github.com/Ruby570bocadito/adarve/internal/report"
	"github.com/Ruby570bocadito/adarve/internal/ui"
	"github.com/Ruby570bocadito/adarve/internal/version"
)

type uiFlags struct {
	port             int
	noOpen, readOnly bool
	profile          string
}

func newUICmd() *cobra.Command {
	var f uiFlags
	cmd := &cobra.Command{
		Use:   "ui",
		Short: "Abrir la consola en el navegador",
		Long: `Abre la consola en el navegador: la puntuación, los controles con lo que se ha
leído, el plan, lo que se ve desde la red, el historial y las excepciones.

Solo escucha en este equipo (127.0.0.1) y exige la clave que lleva la
dirección, así que no la puede usar otra web ni otro usuario.

Para cambiar algo desde ella hay que abrirla con privilegios. Al pedir un
cambio, el plan y un código de seis cifras salen en esta terminal, y solo se
aplica si escribes ese código en la página. Con --read-only no puede cambiar
nada.

En un servidor sin escritorio, fija el puerto y usa un túnel SSH:
  adarve ui --port 8790 --no-open                 # en el servidor
  ssh -L 8790:127.0.0.1:8790 usuario@servidor     # en tu equipo
Después abre en tu equipo la dirección que ha dado el servidor.`,
		Example: `  adarve ui
  adarve ui --read-only`,
		RunE: func(cmd *cobra.Command, _ []string) error { return runUI(f) },
	}
	fl := cmd.Flags()
	fl.BoolVar(&f.readOnly, "read-only", false, "solo para mirar: desde la consola no se puede cambiar nada")
	fl.StringVarP(&f.profile, "profile", "p", "", profileUsage)
	fl.IntVar(&f.port, "port", 0, "`puerto` de 127.0.0.1 (por defecto, uno libre)")
	fl.BoolVar(&f.noOpen, "no-open", false, "no abrir el navegador, solo dar la dirección")
	return cmd
}

func runUI(f uiFlags) error {
	if f.port < 0 || f.port > 65535 {
		return fmt.Errorf("--port debe estar entre 1 y 65535 (o 0: uno libre al azar)")
	}
	cfg, cfgErr := readConfig()
	if cfgErr != nil {
		warn(cfgErr.Error())
	}
	b := &uiBackend{cfg: cfg, cfgErr: cfgErr, profile: f.profile, info: platform.Detect(), readOnly: f.readOnly, terminal: isTerminal(os.Stdout)}
	cat, err := loadCatalog(b.cfg)
	if err != nil {
		return err
	}
	if _, err := resolveProfile(cat, b.info, b.profileID()); err != nil {
		return err
	}
	srv, err := ui.New(b)
	if err != nil {
		return err
	}
	srv.Waiting = showCurrentChange
	srv.SaveLook = saveLook
	srv.SetLook(loadLook())
	l, err := ui.Listen(f.port)
	if err != nil {
		return fmt.Errorf("no se pudo abrir el puerto %d en 127.0.0.1: %w", f.port, err)
	}
	base := "http://" + net.JoinHostPort("127.0.0.1", strconv.Itoa(l.Addr().(*net.TCPAddr).Port))
	// La dirección con el token solo se enseña en la terminal.
	url := base + "/?t=" + srv.Token()

	s := stdoutStyle()
	say("\n  %s  %s %s\n", s.Bold(s.Cyan(report.Sym("▲")+" ADARVE")), s.Dim("·"), s.Dim("consola local  "+version.Version))
	say("\n  %s %s\n", s.Dim("Dirección:"), s.Bold(url))
	say("  %s\n", s.Dim("Solo se abre desde este equipo y con esa dirección. Ctrl+C para cerrar."))
	if a := b.actions(); a.Enabled {
		say("  %s\n", s.Dim("Si pides un cambio en la consola, el código que lo autoriza aparecerá aquí."))
	} else if !b.info.IsAdmin {
		say("  %s %s\n", s.Yellow(report.Sym("⚠")), s.Yellow("Sin privilegios algunos controles quedarán sin evaluar y no se pueden aplicar cambios. "+report.AdminHint(b.info.Family)))
	} else {
		say("  %s\n", s.Dim("Solo lectura: desde la consola no se puede cambiar nada."))
	}
	say("\n")

	// Al cerrar la terminal (SIGHUP; en Windows, SIGTERM) la consola se cierra
	// en orden: un cambio en marcha termina antes lo que está aplicando.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGHUP, syscall.SIGTERM)
	defer stop()
	if !f.noOpen {
		remove := openBrowser(srv, base)
		defer remove()
	}
	return srv.Serve(ctx, l)
}

// openBrowser abre la consola en el navegador, sin esperar: ya tiene que haber
// alguien atendiendo. remove borra el fichero con el que se abre.
func openBrowser(srv *ui.Server, base string) (remove func()) {
	failed := func(err error) {
		say("  %s No se pudo abrir el navegador (%v): copia la dirección.\n\n", stdoutStyle().Yellow("!"), err)
	}
	var file string
	page, err := srv.Launcher(base)
	if err == nil {
		file, err = desktop.Write("adarve-consola.html", page)
	}
	if err != nil {
		failed(err)
		return func() {}
	}
	remove = sync.OnceFunc(func() { _ = os.Remove(file) })
	srv.Opened = remove
	go func() {
		if _, err := desktop.Open(file); err != nil {
			failed(err)
		}
	}()
	return remove
}
