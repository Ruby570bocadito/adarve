package ui

import (
	"net/http"
	"strings"
	"testing"
)

// El aspecto elegido se guarda, sale escrito en la página y solo puede ser uno
// de los que hay.
func TestLook(t *testing.T) {
	s, h, _ := newTest(t)
	var saved []Look
	s.SaveLook = func(l Look) error { saved = append(saved, l); return nil }
	page := func() string { return do(h, "GET", "/", nil).Body.String() }
	if p := page(); strings.Contains(p, "data-design") || strings.Contains(p, "data-choice") {
		t.Error("sin elegir nada, el aspecto lo decide la página")
	}
	post := func(body, token string) int {
		return do(h, "POST", "/api/look", map[string]string{"X-Adarve-Token": token}, body).Code
	}
	if c := post(`{"design":"plano"}`, ""); c != http.StatusUnauthorized {
		t.Errorf("sin token = %d", c)
	}
	if c := post(`{"design":"plano","theme":"dark"}`, s.Token()); c != http.StatusOK {
		t.Fatalf("elegir = %d", c)
	}
	want := `<html lang="es" data-design="plano" data-choice="dark"`
	if !strings.Contains(page(), want) {
		t.Errorf("falta %s", want)
	}
	for _, body := range []string{`{"design":"otro"}`, `{"design":"../core"}`, `{"design":"\"><script>"}`, `{"theme":"rosa"}`} {
		if c := post(body, s.Token()); c != http.StatusBadRequest {
			t.Errorf("%s = %d", body, c)
		}
	}
	if len(saved) != 1 || !strings.Contains(page(), want) {
		t.Errorf("un aspecto que no existe no cambia nada: %v", saved)
	}
	s.SetLook(Look{Design: `x" onload="`, Theme: "x"}) // un fichero estropeado
	if p := page(); strings.Contains(p, "data-design") || strings.Contains(p, "onload") {
		t.Error("lo que no existe no se escribe en la página")
	}
}
