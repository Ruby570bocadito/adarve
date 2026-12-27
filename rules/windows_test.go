package rules_test

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/Ruby570bocadito/adarve/internal/engine"
	"github.com/Ruby570bocadito/adarve/internal/probes"
	"github.com/Ruby570bocadito/adarve/pkg/rule"
	"github.com/Ruby570bocadito/adarve/rules"
)

// fakeProbe contesta con los datos de cada caso: los valores del registro
// van como `ruta|nombre` y los campos de una consulta PowerShell, por su
// nombre.
type fakeProbe struct {
	name string
	data map[string]any
}

func (f fakeProbe) Name() string       { return f.name }
func (fakeProbe) DefaultField() string { return "value" }

func (f fakeProbe) Collect(_ context.Context, p probes.Params) (probes.Observation, error) {
	if f.name == "ps" {
		return probes.Observation{Found: true, Fields: f.data}, nil
	}
	for k, v := range f.data {
		if strings.EqualFold(k, p.String("path")+"|"+p.String("name")) {
			return probes.Observation{Found: true, Fields: map[string]any{"value": v}}, nil
		}
	}
	return probes.Observation{}, nil
}

// TestWindowsDecisions fija el resultado de las reglas de Windows que miran
// más de un dato o cambian según el equipo: qué manda sobre qué, qué vale por
// defecto y dónde no aplican.
func TestWindowsDecisions(t *testing.T) {
	c := windowsRules(t)
	const (
		lsassASR = "9e6c4e1f-7d60-472f-ba1a-a39ef669e4b2"
		lsa      = `HKLM\SYSTEM\CurrentControlSet\Control\Lsa|`
		lsaGPO   = `HKLM\SOFTWARE\Policies\Microsoft\Windows\System|`
		winrm    = `HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\WSMAN\Service|`
		winrmGPO = `HKLM\SOFTWARE\Policies\Microsoft\Windows\WinRM\Service|`
		seclog   = `HKLM\SYSTEM\CurrentControlSet\Services\EventLog\Security|MaxSize`
		logGPO   = `HKLM\SOFTWARE\Policies\Microsoft\Windows\EventLog\Security|MaxSize`
		mdns     = `HKLM\SYSTEM\CurrentControlSet\Services\Dnscache\Parameters|EnableMDNS`
		mdnsGPO  = `HKLM\SOFTWARE\Policies\Microsoft\Windows NT\DNSClient|EnableMDNS`
		modules  = `HKLM\SOFTWARE\Policies\Microsoft\Windows\PowerShell\ModuleLogging`
		lapsCSP  = `HKLM\SOFTWARE\Microsoft\Policies\LAPS|BackupDirectory`
		lapsGPO  = `HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\LAPS|BackupDirectory`
		lapsOld  = `HKLM\SOFTWARE\Policies\Microsoft Services\AdmPwd|AdmPwdEnabled`
		ntds     = `HKLM\SYSTEM\CurrentControlSet\Services\NTDS\Parameters|`
		kerberos = `HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\System\Kerberos\Parameters|SupportedEncryptionTypes`
	)
	for _, tc := range []struct {
		id, name string
		tags     []string
		data     map[string]any
		want     string // estado y valor que se enseña
	}{
		{"WIN-CRED-002", "sin configurar", win11, nil, "fail 0 (por defecto)"},
		{"WIN-CRED-002", "sin bloqueo UEFI", win11, map[string]any{lsa + "RunAsPPL": 2}, "pass 2"},
		{"WIN-CRED-002", "Windows 10 no entiende el 2", win10, map[string]any{lsa + "RunAsPPL": 2}, "fail 2"},
		{"WIN-CRED-002", "Server 2022 tampoco", server2022, map[string]any{lsa + "RunAsPPL": 2}, "fail 2"},
		{"WIN-CRED-002", "el 1 vale en todos", server2022, map[string]any{lsa + "RunAsPPL": 1}, "pass 1"},
		{"WIN-CRED-002", "basta la directiva", win11, map[string]any{lsaGPO + "RunAsPPL": 1}, "pass 1"},
		{"WIN-CRED-002", "la directiva la apaga", win11, map[string]any{lsaGPO + "RunAsPPL": 0, lsa + "RunAsPPL": 1}, "fail 0"},
		{"WIN-CRED-002", "Windows 10 no lee la directiva", win10, map[string]any{lsaGPO + "RunAsPPL": 1}, "fail 0 (por defecto)"},

		{"WIN-WRM-001", "sin configurar", server2022, nil, "pass 0 (por defecto)"},
		{"WIN-WRM-001", "Basic con winrm set", server2022, map[string]any{winrm + "auth_basic": 1}, "fail 1"},
		{"WIN-WRM-001", "sin cifrar con winrm set", server2022, map[string]any{winrm + "allow_unencrypted": 1}, "fail 1"},
		{"WIN-WRM-001", "la directiva lo impide", server2022, map[string]any{winrmGPO + "AllowBasic": 0, winrm + "auth_basic": 1}, "pass 0"},
		{"WIN-WRM-001", "la directiva lo permite", server2022, map[string]any{winrmGPO + "AllowBasic": 1, winrm + "auth_basic": 0}, "fail 1"},

		{"WIN-AUD-011", "por defecto", win11, nil, "fail 20971520 (por defecto)"},
		{"WIN-AUD-011", "ajuste local", win11, map[string]any{seclog: 201326592}, "pass 201326592"},
		{"WIN-AUD-011", "directiva", win11, map[string]any{logGPO: 196608}, "pass 196608"},
		{"WIN-AUD-011", "una directiva menor manda", win11, map[string]any{logGPO: 20480, seclog: 201326592}, "fail 20480"},

		{"WIN-NET-008", "por defecto", win11, nil, "fail 1 (por defecto)"},
		{"WIN-NET-008", "ajuste local", win11, map[string]any{mdns: 0}, "pass 0"},
		{"WIN-NET-008", "basta la directiva", win11, map[string]any{mdnsGPO: 0}, "pass 0"},
		{"WIN-NET-008", "la directiva lo activa", win11, map[string]any{mdnsGPO: 1, mdns: 0}, "fail 1"},

		{"WIN-ACC-006", "sin LAPS", joined, nil, "fail no configurado"},
		{"WIN-ACC-006", "GPO", joined, map[string]any{lapsGPO: 2}, "pass 2"},
		{"WIN-ACC-006", "Intune lo apaga aunque la GPO lo pida", joined, map[string]any{lapsCSP: 0, lapsGPO: 2}, "fail 0"},
		{"WIN-ACC-006", "LAPS heredado", joined, map[string]any{lapsOld: 1}, "pass 1"},
		{"WIN-ACC-006", "la GPO apaga también el heredado", joined, map[string]any{lapsGPO: 0, lapsOld: 1}, "fail 0"},

		{"WIN-PS-003", "activado sin módulos no registra nada", win11, map[string]any{modules + "|EnableModuleLogging": 1}, "fail no configurado"},
		{"WIN-PS-003", "todos los módulos", win11, map[string]any{modules + "|EnableModuleLogging": 1, modules + `\ModuleNames|*`: "*"}, "pass 1"},

		{"WIN-DC-002", "Server 2022 no la exige", dc2022, nil, "fail 1 (por defecto)"},
		{"WIN-DC-002", "Server 2022 no conoce la directiva que la exige", dc2022, map[string]any{ntds + "LDAPServerEnforceIntegrity": 1}, "fail 1 (por defecto)"},
		{"WIN-DC-002", "Server 2025 sí", dc2025, nil, "pass 2 (por defecto)"},
		{"WIN-DC-002", "la directiva manda sobre el nivel", dc2025, map[string]any{ntds + "LDAPServerEnforceIntegrity": 1, ntds + "LDAPServerIntegrity": 1}, "pass 1"},
		{"WIN-DC-002", "sin exigirla no vale lo que falta", dc2025, map[string]any{ntds + "LDAPServerEnforceIntegrity": 0}, "fail 0"},
		{"WIN-DC-002", "ni un nivel que no la pide", dc2025, map[string]any{ntds + "LDAPServerEnforceIntegrity": 0, ntds + "LDAPServerIntegrity": 1}, "fail 0"},
		{"WIN-DC-002", "el nivel basta", dc2025, map[string]any{ntds + "LDAPServerEnforceIntegrity": 0, ntds + "LDAPServerIntegrity": 2}, "pass 2"},
		{"WIN-DC-002", "un DC actualizado conserva el nivel antiguo", dc2025, map[string]any{ntds + "LDAPServerIntegrity": 1}, "fail 1"},
		{"WIN-DC-003", "Server 2022 no lo activa", dc2022, nil, "fail 0 (por defecto)"},
		{"WIN-DC-003", "Server 2025 sí", dc2025, nil, "pass 1 (por defecto)"},
		{"WIN-DC-003", "Server 2025 desactivado", dc2025, map[string]any{ntds + "LdapEnforceChannelBinding": 0}, "fail 0"},

		{"WIN-AUD-010", "activado si nadie lo cambia", win11, nil, "pass 1 (por defecto)"},
		{"WIN-AUD-010", "desactivado", win11, map[string]any{lsa + "SCENoApplyLegacyAuditPolicy": 0}, "fail 0"},

		{"WIN-CRED-006", "Windows Pro no lo incluye", win11, map[string]any{"SecurityServicesRunning": []any{0.0}}, "na "},
		{"WIN-CRED-006", "Enterprise sin activar", enterprise, map[string]any{"SecurityServicesRunning": []any{0.0}}, "fail 0"},
		{"WIN-CRED-006", "Enterprise en ejecución", enterprise, map[string]any{"SecurityServicesRunning": []any{1.0, 2.0}}, "pass 1, 2"},
		{"WIN-CRED-006", "un DC no debe usarlo", append(slices.Clone(dc2022), "windows-credential-guard"), nil, "otra plataforma"},

		{"WIN-CRED-007", "sin dominio no hay credenciales en caché", win11, nil, "na "},
		{"WIN-CRED-007", "en un dominio", joined, nil, "fail 10 (por defecto)"},
		{"WIN-KRB-001", "sin dominio no hay Kerberos", win11, nil, "na "},
		{"WIN-KRB-001", "en un dominio", joined, nil, "fail no configurado"},
		{"WIN-KRB-001", "en un DC", dc2022, map[string]any{kerberos: 4}, "fail 4"},

		{"WIN-DEF-006", "sin regla ASR ni protección de LSA", win11, nil, "fail 0 (por defecto)"},
		{"WIN-DEF-006", "regla ASR en Bloquear", win10, map[string]any{lsassASR: 1.0}, "pass 1"},
		{"WIN-DEF-006", "con la protección de LSA la regla sobra", win11, map[string]any{"RunAsPPL": 2.0}, "pass 2"},
		{"WIN-DEF-006", "Windows 10 no entiende RunAsPPL=2", win10, map[string]any{lsassASR: 2.0, "RunAsPPL": 2.0}, "fail 2"},
		{"WIN-DEF-006", "RunAsPPL=1 vale en todos", win10, map[string]any{"RunAsPPL": 1.0}, "pass 1"},

		{"WIN-DEF-011", "Server 2016 no tiene la regla de WMI", server2016, nil, "na "},
		{"WIN-DEF-011", "Server 2022 sí", server2022, nil, "fail 0 (por defecto)"},

		{"WIN-DEF-012", "en un cliente basta el modo", win11, map[string]any{"EnableNetworkProtection": 1.0, "AllowNetworkProtectionOnWinServer": false}, "pass 1"},
		{"WIN-DEF-012", "en un servidor hay que permitirla", server2022, map[string]any{"EnableNetworkProtection": 1.0, "AllowNetworkProtectionOnWinServer": false}, "fail false"},
		{"WIN-DEF-012", "servidor completo", server2022, map[string]any{"EnableNetworkProtection": 1.0, "AllowNetworkProtectionOnWinServer": true, "AllowNetworkProtectionDownLevel": false}, "pass 1"},
		{"WIN-DEF-012", "Server 2016 pide otro permiso", server2016, map[string]any{"EnableNetworkProtection": 1.0, "AllowNetworkProtectionOnWinServer": true, "AllowNetworkProtectionDownLevel": false}, "fail false"},
	} {
		t.Run(tc.id+"/"+tc.name, func(t *testing.T) {
			r := c.Rule(tc.id)
			if r == nil {
				t.Fatal("no existe la regla")
			}
			got, msg := "otra plataforma", ""
			if rule.MatchesPlatform(r.Platforms, tc.tags) {
				res := evaluate(r, tc.tags, tc.data)
				got, msg = string(res.Status)+" "+res.Actual, res.Message
			}
			if got != tc.want {
				t.Errorf("%q (%s), quería %q", got, msg, tc.want)
			}
		})
	}
}

// En cada versión de Windows, las acciones de una regla que solo mira el
// registro cumplen el control en un equipo sin configurar.
func TestWindowsRegistryActions(t *testing.T) {
	c := windowsRules(t)
	var onlyRegistry func(rule.Check) bool
	onlyRegistry = func(ch rule.Check) bool {
		for _, sub := range slices.Concat(ch.All, ch.Any) {
			if !onlyRegistry(sub) {
				return false
			}
		}
		return ch.IsComposite() || ch.Probe == "registry"
	}
	checked := 0
	for name, tags := range map[string][]string{"Windows 10": win10, "Windows 11": win11, "Windows 11 en dominio": joined,
		"Server 2016": server2016, "Server 2022": server2022, "DC 2022": dc2022, "DC 2025": dc2025} {
		for _, r := range c.Rules {
			if !rule.MatchesPlatform(r.Platforms, tags) || !onlyRegistry(r.Check) {
				continue
			}
			data := written(r, tags)
			if len(data) == 0 {
				continue
			}
			checked++
			if res := evaluate(r, tags, data); res.Status != engine.Pass && res.Status != engine.NA {
				t.Errorf("%s en %s: %s con %q tras aplicar sus acciones", r.ID, name, res.Status, res.Actual)
			}
		}
	}
	if checked == 0 {
		t.Error("no se ha comprobado ninguna regla")
	}
	// El 1 deja un bloqueo en el firmware que un rollback no quita: solo se
	// escribe donde el 2 no protegería nada.
	for build, want := range map[int]string{19045: "[1]", 20348: "[1]", 22621: "[2]", 26100: "[2]"} {
		if got := fmt.Sprint(slices.Collect(maps.Values(written(c.Rule("WIN-CRED-002"), windowsHost(build))))); got != want {
			t.Errorf("RunAsPPL en la compilación %d: %s, quería %s", build, got, want)
		}
	}
}

// written son los valores del registro que escriben las acciones de r en un
// equipo con esas etiquetas.
func written(r *rule.Rule, tags []string) map[string]any {
	data := map[string]any{}
	for _, a := range r.Remediation.Actions {
		if a.Type == "registry.set" && rule.Unmet(a.When, tags) == "" {
			data[fmt.Sprintf("%v|%v", a.Params["path"], a.Params["name"])] = a.Params["value"]
		}
	}
	return data
}

// Equipos de prueba, con las etiquetas que tendrían de verdad.
var (
	win10      = windowsHost(19045, "windows-client")
	win11      = windowsHost(26200, "windows-client")
	joined     = windowsHost(26200, "windows-client", "windows-joined")
	enterprise = windowsHost(26200, "windows-client", "windows-credential-guard")
	server2016 = windowsHost(14393, "windows-member", "windows-server")
	server2022 = windowsHost(20348, "windows-member", "windows-server")
	dc2022     = windowsHost(20348, "windows-dc", "windows-server", "windows-joined")
	dc2025     = windowsHost(26100, "windows-dc", "windows-server", "windows-joined")
)

// Los cambios que solo valen tras reiniciar lo dicen.
func TestWindowsReboot(t *testing.T) {
	c := windowsRules(t)
	for _, id := range []string{"WIN-CRED-002", "WIN-CRED-006", "WIN-CRED-008", "WIN-ENC-001", "WIN-SYS-008"} {
		if !c.Rule(id).Remediation.RebootRequired {
			t.Errorf("%s no avisa de que hay que reiniciar", id)
		}
	}
}

func windowsHost(build int, tags ...string) []string {
	return append(append(tags, "windows"), rule.BuildTags(build)...)
}

func windowsRules(t *testing.T) *rule.Catalog {
	c := rule.NewCatalog()
	if err := c.LoadFS(rules.FS, "rules/"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"registry", "ps"} {
		if old, ok := probes.Get(name); ok {
			t.Cleanup(func() { probes.Register(old) })
		}
	}
	return c
}

func evaluate(r *rule.Rule, tags []string, data map[string]any) engine.Result {
	probes.Register(fakeProbe{"registry", data})
	probes.Register(fakeProbe{"ps", data})
	e := engine.New()
	e.HostTags = tags
	return e.Run(context.Background(), []*rule.Rule{r}, nil)[0]
}
