// demo genera datos de demostración de Adarve sin leer ningún sistema: dos
// equipos ficticios (web-01, un servidor Ubuntu, y PC-VENTAS-07, un portátil
// con Windows 11) evaluados con el código real (reglas, motor, puntuación,
// superficie de ataque y firewall), para capturas de pantalla, documentación
// y pruebas de la interfaz que no deben mostrar datos de un equipo de verdad.
//
//	go run ./scripts/demo -out /tmp/demo          # informes HTML, JSON y CSV
//	go run ./scripts/demo -serve 127.0.0.1:8799   # la consola real con estos datos
//
// La consola de -serve es la de "adarve ui" (mismo servidor, misma CSP y el
// mismo token); solo cambia de dónde salen los datos. Las rondas y los
// cambios funcionan, pero lo único que cambia es el equipo ficticio. Con
// -web se sirve la página desde una carpeta, para trabajar en ella sin
// recompilar.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/Ruby570bocadito/adarve/internal/report"
	"github.com/Ruby570bocadito/adarve/internal/ui"
)

func main() {
	out := flag.String("out", "", "carpeta donde escribir los informes")
	serve := flag.String("serve", "", "servir la consola de demostración en esta dirección (p. ej. 127.0.0.1:8799)")
	host := flag.String("host", "linux", "equipo ficticio: linux (web-01) o windows (PC-VENTAS-07)")
	web := flag.String("web", "", "servir la página desde estas carpetas (separadas por comas; manda la primera que tenga el fichero) en lugar de la incluida")
	var opt options
	flag.BoolVar(&opt.user, "user", false, "como sin privilegios: controles sin evaluar y sin cambios")
	flag.BoolVar(&opt.empty, "empty", false, "como recién instalado: ninguna ronda")
	flag.DurationVar(&opt.pace, "pace", 40*time.Millisecond, "lo que tarda en leerse cada dato al hacer una ronda")
	flag.Parse()
	if *out == "" && *serve == "" {
		flag.Usage()
		os.Exit(2)
	}
	opt.now = time.Now()
	hosts := map[string]func() *scenario{"linux": web01, "windows": pc07}
	if hosts[*host] == nil {
		log.Fatalf("no hay ningún equipo ficticio %q: linux o windows", *host)
	}
	w, err := newWorld(hosts[*host](), opt)
	if err != nil {
		log.Fatal(err)
	}
	if *out != "" {
		if err := w.write(*out); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("informes de demostración en %s\n", *out)
	}
	if *serve != "" {
		if err := w.serve(*serve, *web); err != nil {
			log.Fatal(err)
		}
	}
}

// write deja los informes en dir.
func (w *world) write(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	cur, srf := w.current(), w.exposure()
	if cur == nil {
		return fmt.Errorf("con -empty no hay ninguna ronda que escribir")
	}
	asJSON := func(v any) func(io.Writer) error {
		return func(b io.Writer) error {
			enc := json.NewEncoder(b)
			enc.SetIndent("", "  ")
			return enc.Encode(v)
		}
	}
	for name, fn := range map[string]func(io.Writer) error{
		"informe.html":    func(b io.Writer) error { return report.HTML(b, cur) },
		"informe.csv":     func(b io.Writer) error { return report.CSV(b, cur) },
		"informe.json":    asJSON(cur),
		"exposicion.html": func(b io.Writer) error { return report.SurfaceHTML(b, srf) },
		"exposicion.json": asJSON(srf),
		// Lo que se ve en una terminal de 80 columnas.
		"ronda.txt": func(b io.Writer) error {
			report.Console(report.SafeWidth(b, 80), cur, report.ConsoleOptions{})
			return nil
		},
		"exposicion.txt": func(b io.Writer) error {
			report.SurfaceConsole(report.SafeWidth(b, 80), srf, false, report.Style{})
			return nil
		},
	} {
		var b bytes.Buffer
		if err := fn(&b); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, name), b.Bytes(), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// serve sirve la consola real ("adarve ui") con los datos de demostración.
func (w *world) serve(addr, web string) error {
	srv, err := ui.New(w)
	if err != nil {
		return err
	}
	if web != "" {
		var dirs layers
		for _, d := range strings.Split(web, ",") {
			if _, err := os.Stat(d); err != nil {
				return err
			}
			dirs = append(dirs, os.DirFS(d))
		}
		srv.UseWeb(dirs)
	}
	l, err := listen(addr)
	if err != nil {
		return err
	}
	fmt.Printf("consola de demostración: http://%s/\n", l.Addr())
	console := srv.Handler()
	hs := &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		// Los datos son ficticios: se entra sin copiar el token.
		r.Header.Set("X-Adarve-Token", srv.Token())
		console.ServeHTTP(rw, r)
	})}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	go func() {
		<-ctx.Done()
		_ = hs.Close()
	}()
	if err := hs.Serve(l); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// layers busca cada fichero en varias carpetas: así se prueba un diseño
// distinto cambiando solo unos pocos ficheros de la página.
type layers []fs.FS

func (l layers) Open(name string) (fs.File, error) {
	for _, f := range l {
		if file, err := f.Open(name); err == nil {
			return file, nil
		}
	}
	return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
}

// listen abre addr, que debe ser una dirección de loopback: la consola de
// demostración no se expone a la red.
func listen(addr string) (net.Listener, error) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	if ip := net.ParseIP(host); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return nil, fmt.Errorf("%s no es una dirección de loopback (usa 127.0.0.1:puerto)", addr)
	}
	return net.Listen("tcp", addr)
}
