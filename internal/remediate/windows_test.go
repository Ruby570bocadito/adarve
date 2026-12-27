//go:build windows

package remediate

import (
	"fmt"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc/mgr"

	"github.com/Ruby570bocadito/adarve/internal/probes"
)

// De un servicio solo se toca el arranque: el resto de su configuración no se
// reescribe, y el arranque retrasado solo si es automático y es otro.
func TestServiceStartOnly(t *testing.T) {
	s, done, err := openService("EventLog", windows.SERVICE_QUERY_CONFIG) // automático y sin retraso
	if err != nil {
		t.Fatal(err)
	}
	defer done()
	defer func() { changeConfig, changeConfig2 = windows.ChangeServiceConfig, windows.ChangeServiceConfig2 }()
	var calls []string
	changeConfig = func(_ windows.Handle, kind, start, errs uint32, path, group *uint16, tag *uint32, deps, user, pass, display *uint16) error {
		calls = append(calls, fmt.Sprint("arranque ", start))
		if kind != windows.SERVICE_NO_CHANGE || errs != windows.SERVICE_NO_CHANGE || path != nil || group != nil || tag != nil ||
			deps != nil || user != nil || pass != nil || display != nil {
			t.Error("cambia algo más que el tipo de arranque")
		}
		return nil
	}
	changeConfig2 = func(_ windows.Handle, level uint32, info *byte) error {
		calls = append(calls, fmt.Sprint("nivel ", level, " valor ", *info))
		return nil
	}
	for _, c := range []struct {
		start   uint32
		delayed bool
		want    string
	}{
		{mgr.StartDisabled, false, "arranque 4"},
		{mgr.StartManual, true, "arranque 3"},
		{mgr.StartAutomatic, false, "arranque 2"},
		{mgr.StartAutomatic, true, "arranque 2, nivel 3 valor 1"},
	} {
		calls = nil
		if err := changeStart(s, c.start, c.delayed); err != nil || strings.Join(calls, ", ") != c.want {
			t.Errorf("arranque %d, retrasado %v: %q (%v), quería %q", c.start, c.delayed, calls, err, c.want)
		}
	}
}

// Los errores de secedit, auditpol y PowerShell llegan en la página de códigos
// de la consola, sea la 850 o UTF-8.
func TestRunDecodesConsole(t *testing.T) {
	out, err := run(t.Context(), probes.System32(`WindowsPowerShell\v1.0\powershell.exe`), "-NoProfile", "-Command",
		"[Console]::Out.Write('ning' + [char]0xFA + 'n'); exit 3")
	if out != "ningún" || err == nil || !strings.HasSuffix(err.Error(), ": ningún") {
		t.Errorf("%q, %v", out, err)
	}
}

// Una clave que no se puede leer no es una clave que no existe: el rollback
// borraría un valor que ya estaba.
func TestRegistryCaptureDenied(t *testing.T) {
	const net = `HKLM\SYSTEM\CurrentControlSet\Control\Class\{4d36e972-e325-11ce-bfc1-08002be10318}\`
	if st, err := (registrySet{}).Capture(t.Context(), probes.Params{"path": net + "Properties", "name": "Adarve"}); err == nil {
		t.Errorf("solo SYSTEM puede leer esa clave: %v", st)
	}
	if _, err := (registrySet{}).Capture(t.Context(), probes.Params{"path": net + "NoExiste", "name": "Adarve"}); err != nil {
		t.Errorf("una clave que no existe no es un error: %v", err)
	}
}

func TestDefenderDescribe(t *testing.T) {
	asr := probes.Params{"guid": "9E6C4E1F-7D60-472F-BA1A-A39EF669E4B2", "mode": "block"}
	if got, want := (defenderASR{}).Describe(asr, State{"present": true, "mode": 5.0}),
		"regla ASR 9e6c4e1f-7d60-472f-ba1a-a39ef669e4b2: sin configurar → bloquear"; got != want {
		t.Errorf("%q, quería %q", got, want)
	}
	// Las preferencias booleanas se guardan como 1 y 0, igual que se aplican.
	if num(true) != 1 || num(false) != 0 {
		t.Errorf("booleanas: %v y %v", num(true), num(false))
	}
}
