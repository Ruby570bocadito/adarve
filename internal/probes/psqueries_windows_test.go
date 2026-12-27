//go:build windows

package probes

import (
	"fmt"
	"regexp"
	"testing"
)

// En Windows PowerShell 5.1, [string]::Join con una variable que no es un
// array (un ArrayList, una List) la toma como un único objeto y devuelve el
// nombre del tipo: «System.Collections.ArrayList» hacía fallar WIN-DEF-013
// en cualquier Windows, tuviera o no exclusiones. Con @(...) o con -join,
// no pasa.
func TestPSQueriesJoin(t *testing.T) {
	joinVar := regexp.MustCompile(`\[string\]::Join\([^,]+,\s*\$`)
	for name, q := range psQueries {
		if joinVar.MatchString(q.script) {
			t.Errorf("%s: [string]::Join sobre una variable; usa -join o @(...)", name)
		}
	}
}

// Los perfiles del firewall se leen como quedan tras aplicar las GPO, y con
// «bloquear todas las conexiones entrantes» no abre nada ninguna regla.
func TestFirewallProfiles(t *testing.T) {
	const stubs = `function New-Object { [pscustomobject]@{CurrentProfileTypes=6;Rules=@()} }; function Get-NetFirewallProfile { param($PolicyStore) if ($PolicyStore -eq 'ActiveStore') {
[pscustomobject]@{Name='Domain';Enabled='False';DefaultInboundAction='Block';AllowInboundRules='True'}
[pscustomobject]@{Name='Private';Enabled='True';DefaultInboundAction='Allow';AllowInboundRules='True'}
[pscustomobject]@{Name='Public';Enabled='True';DefaultInboundAction='Block';AllowInboundRules='False'} } }; `
	const want = "[map[Active:false Bit:1 BlockAll:false BlockInbound:true Enabled:false] " +
		"map[Active:true Bit:2 BlockAll:false BlockInbound:false Enabled:true] " +
		"map[Active:true Bit:4 BlockAll:true BlockInbound:true Enabled:true]]"
	data, err := runPS(t.Context(), stubs+psQueries["firewall_profiles"].script)
	if got := fmt.Sprint(data["profiles"]); err != nil || got != want {
		t.Errorf("%s (%v)\nquería %s", got, err, want)
	}
}

// Quién protege el equipo decide si un control de Defender falla, no aplica
// o queda en error. Se ejecutan los scripts de verdad con los cmdlets
// sustituidos por funciones (en PowerShell una función gana a un cmdlet) y
// sin elevar: un Defender parado no puede quedar en «hace falta ser
// administrador».
func TestDefenderStates(t *testing.T) {
	privileged := Privileged
	Privileged = func() bool { return false }
	t.Cleanup(func() { Privileged = privileged })
	const (
		base = `function Start-Sleep {}; function Get-MpPreference { [pscustomobject]@{AllowNetworkProtectionOnWinServer=$true;ExclusionPath=@('C:\Users\*','D:\sql');ExclusionProcess='cmd.exe'} }; ` +
			`function Get-ItemProperty { param($Path) if ($Path -like '*\Lsa') { [pscustomobject]@{RunAsPPL=2} } }; `
		self = `function Get-CimInstance { [pscustomobject]@{displayName='Windows Defender';instanceGuid='{D68DDC3A-831F-4FAE-9E44-DA132C1ACF46}'} }; `
		// En Windows Server no hay Centro de seguridad.
		server = `function Get-CimInstance { throw 'Espacio de nombres no válido' }; `
		other  = `function Get-CimInstance { [pscustomobject]@{displayName='Contoso AV';instanceGuid='{00000000-0000-0000-0000-000000000001}'} }; `

		normal  = `[pscustomobject]@{AMRunningMode='Normal';RealTimeProtectionEnabled=$true;IsTamperProtected=$false}`
		down    = `throw 'Error en la operación: 0x800106ba. Destino: MSFT_MpComputerStatus.'`
		missing = `throw (New-Object System.Management.Automation.CommandNotFoundException)`

		stopped = "el servicio de Microsoft Defender está parado"
		failure = "error: el servicio de Microsoft Defender está parado o no responde: mira WIN-DEF-001"
		avOther = "na: Microsoft Defender está apagado porque hay otro antivirus registrado en Windows: Contoso AV"
		passive = "na: Microsoft Defender está en modo pasivo: el antivirus principal de este equipo es otro"
	)
	service := func(status string) string {
		return `function Get-Service { [pscustomobject]@{Status='` + status + `'} }; `
	}
	type want = map[string]string
	both := func(realtime, status string) want {
		return want{"defender_realtime": realtime, "defender_status": status}
	}
	fields := map[string]string{
		"defender_realtime": "RealTimeProtectionEnabled", "defender_status": "IsTamperProtected",
		"defender_prefs": "AllowNetworkProtectionOnWinServer", "defender_asr": "RunAsPPL", "defender_exclusions": "Risky",
	}
	for name, tc := range map[string]struct {
		mp, stubs string // cuerpo de Get-MpComputerStatus y demás funciones
		want      want
	}{
		"activo": {normal, self, want{
			"defender_realtime": "true", "defender_status": "false", "defender_prefs": "true", "defender_asr": "2",
			"defender_exclusions": `ruta C:\Users\*; proceso cmd.exe`,
		}},
		"la directiva de LSA manda": {normal, `function Get-ItemProperty { param($Path) [pscustomobject]@{RunAsPPL=[int]($Path -like '*\Lsa')} }; `, want{"defender_asr": "0"}},
		"directiva que las oculta": {normal, `function Get-MpPreference { $na='N/A: Must be an administrator to view exclusions'; [pscustomobject]@{ExclusionPath=$na;ExclusionExtension=$na;ExclusionProcess=$na} }; `,
			want{"defender_exclusions": "na: una directiva oculta las exclusiones de Defender incluso a los administradores (HideExclusionsFromLocalAdmins)"}},
		"parado": {down, self, want{
			"defender_realtime": stopped, "defender_status": failure, "defender_prefs": failure, "defender_asr": failure, "defender_exclusions": failure,
		}},
		"parado en un servidor":     {down, server, both(stopped, failure)},
		"parado por otro antivirus": {down, other, both(avOther, avOther)},
		"reiniciándose":             {`$global:n++; if ($global:n -eq 1) { ` + down + ` }; ` + normal, self, both("true", "false")},
		"deshabilitado por GPO":     {`throw 'No se pudo ejecutar el método extrínseco.'`, self + service("Stopped"), both(stopped, failure)},
		"dice que no funciona":      {`[pscustomobject]@{AMRunningMode='Not running';RealTimeProtectionEnabled=$false}`, self, both(stopped, failure)},
		"modo pasivo":               {`[pscustomobject]@{AMRunningMode='SxS Passive Mode';RealTimeProtectionEnabled=$false}`, other, both(passive, passive)},
		"EDR en modo de bloqueo":    {`[pscustomobject]@{AMRunningMode='EDR Block Mode';RealTimeProtectionEnabled=$false}`, server, both(passive, passive)},
		"sin instalar":              {missing, server, both("Microsoft Defender no está instalado", "na: Microsoft Defender no está instalado: mira WIN-DEF-001")},
		"quitado y con otro":        {missing, other, both(avOther, avOther)},
		"otro error": {`throw 'Clase no válida'`, self + service("Running"),
			both("privilegio: Get-MpComputerStatus: Clase no válida", "privilegio: Get-MpComputerStatus: Clase no válida")},
	} {
		for query, want := range tc.want {
			t.Run(name+"/"+query, func(t *testing.T) {
				t.Parallel()
				data, err := runPS(t.Context(), base+tc.stubs+`function Get-MpComputerStatus { `+tc.mp+` }; `+psQueries[query].script)
				if err == nil {
					data, err = psResult(query, data)
				}
				got := fmt.Sprint(data[fields[query]])
				if na, ok := AsNotApplicable(err); ok {
					got = "na: " + na
				} else if p, ok := AsPrivilege(err); ok {
					got = "privilegio: " + p
				} else if err != nil {
					got = "error: " + err.Error()
				}
				if got != want {
					t.Errorf("%s\nquería %s", got, want)
				}
			})
		}
	}
}
