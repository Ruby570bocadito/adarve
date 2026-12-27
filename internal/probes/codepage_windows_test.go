//go:build windows

package probes

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

// netstat en un Windows en español escribe «Dirección» en CP850 (0xA2),
// no en Windows-1252 (0xF3).
func TestDecodeCodePage(t *testing.T) {
	if got := decodeCodePage(850, []byte("Direcci\xa2n")); got != "Dirección" {
		t.Errorf("CP850 = %q", got)
	}
	if got := decodeCodePage(1252, []byte("Direcci\xf3n")); got != "Dirección" {
		t.Errorf("CP1252 = %q", got)
	}
}

// La página con la que se lee la salida de una herramienta tiene que ser la de
// su consola, que no es la de Adarve.
func TestConsoleCodePage(t *testing.T) {
	res, err := runCmd(context.Background(), System32("chcp.com"))
	if want := fmt.Sprint(consoleCP()); err != nil || !strings.Contains(res.Stdout, want) {
		t.Errorf("chcp dice %q (%v), Adarve lee con la %s", res.Stdout, err, want)
	}
}
