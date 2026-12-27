package cli

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Ruby570bocadito/adarve/internal/config"
	"github.com/Ruby570bocadito/adarve/internal/exceptions"
	"github.com/Ruby570bocadito/adarve/internal/platform"
	"github.com/Ruby570bocadito/adarve/internal/ui"
)

// Un control puede tener una excepción para todos los equipos y otras para
// algunos: se retira la que se ve, ni otra ni todas.
func TestRemoveException(t *testing.T) {
	t.Setenv("ADARVE_HOME", t.TempDir())
	const id = "WIN-NET-006"
	save := func(reason string, hosts ...string) {
		t.Helper()
		if _, err := saveException(exceptions.Entry{Rule: id, Reason: reason, Owner: "ana", Hosts: hosts,
			Created: time.Now().Format(exceptions.DateLayout), Expires: time.Now().AddDate(0, 0, 30).Format(exceptions.DateLayout)}); err != nil {
			t.Fatal(err)
		}
	}
	left := func() string {
		f, err := exceptionsFile()
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, e := range f.Exceptions {
			out = append(out, scopeText(e.Hosts))
		}
		return strings.Join(out, " | ")
	}
	save("Lo pide el proveedor")
	save("Impresora antigua", "pc-01")
	save("Equipos de la nave", "pc-02", "pc-03")

	// Desde la consola. Sin la ronda de después, que aquí leería este equipo.
	b := &uiBackend{cfg: config.Default(), info: platform.Info{Hostname: "pc-01"}}
	noScan, cancel := context.WithCancel(context.Background())
	cancel()
	hooks := ui.RunHooks{Event: func(ui.JobEvent) {}, Progress: func(ui.Progress) {}}
	remove := func(hosts ...string) *ui.Prepared {
		t.Helper()
		pr, err := b.Prepare(context.Background(), ui.ActionRequest{Kind: ui.KindExceptionRemove, Rule: id, Hosts: hosts})
		if err != nil {
			t.Fatal(err)
		}
		if len(pr.Items) != 1 || !strings.EqualFold(pr.Items[0].Steps[1], "Valía para: "+scopeText(hosts)) {
			t.Errorf("%v: %+v", hosts, pr.Items)
		}
		return pr
	}
	res, err := remove("PC-01").Run(noScan, hooks)
	if err != nil || !strings.HasPrefix(res.Summary, "Excepción retirada. Aquí sigue aceptado por otra excepción") {
		t.Errorf("retirar la de este equipo: %+v %v", res, err)
	}
	if got := left(); got != "todos los equipos | pc-02, pc-03" {
		t.Errorf("quedan: %s", got)
	}
	// Si alguien la renueva antes de que se escriba el código, no se toca.
	all := remove()
	save("Lo pide el proveedor hasta marzo")
	if _, err := all.Run(noScan, hooks); err == nil || !strings.Contains(err.Error(), "ha cambiado mientras tanto") {
		t.Errorf("renovada mientras tanto: %v", err)
	}
	if res, err := remove().Run(noScan, hooks); err != nil || !strings.HasSuffix(res.Summary, "vuelve a contar en la puntuación.") {
		t.Errorf("retirar la de todos: %+v %v", res, err)
	}
	if _, err := b.Prepare(context.Background(), ui.ActionRequest{Kind: ui.KindExceptionRemove, Rule: id, Hosts: []string{"pc-02"}}); err == nil {
		t.Error("la de dos equipos no es la de uno")
	}

	// Desde la terminal, con la explicación de cuáles hay.
	if err := removeException(id, []string{"pc-02"}); err == nil || !strings.Contains(err.Error(), "Hay la de pc-02, pc-03") {
		t.Errorf("la de un equipo que comparte: %v", err)
	}
	screen := onScreen(t, 90, func() {
		if err := removeException(id, []string{"pc-03", "pc-02"}); err != nil {
			t.Error(err)
		}
	})
	if got := left(); got != "" || !strings.Contains(screen, "1 excepción quitada de WIN-NET-006.") {
		t.Errorf("quedan %q; %s", got, screen)
	}
}
