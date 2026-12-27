package rules_test

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/Ruby570bocadito/adarve/internal/engine"
	"github.com/Ruby570bocadito/adarve/internal/platform"
	"github.com/Ruby570bocadito/adarve/internal/probes"
	"github.com/Ruby570bocadito/adarve/pkg/rule"
	"github.com/Ruby570bocadito/adarve/rules"
)

// Los ficheros que comparten varios controles, y en los que escribe harden.
var sharedFiles = map[string]string{
	"/etc/sysctl.d/":          "/etc/sysctl.d/99-zz-adarve.conf",
	"/etc/ssh/sshd_config.d/": "/etc/ssh/sshd_config.d/00-adarve.conf",
	"/etc/sudoers.d/":         "/etc/sudoers.d/00-adarve",
}

var reRedirect = regexp.MustCompile(`(>>?)\s*(/etc/\S+)`)

// Las órdenes manuales hacen lo mismo que harden y en el mismo fichero, y
// añaden: con «>», la de un control borraría lo que escribió la de otro.
func TestManualCommands(t *testing.T) {
	c := rule.NewCatalog()
	if err := c.LoadFS(rules.FS, "rules/"); err != nil {
		t.Fatal(err)
	}
	for _, r := range c.Rules {
		cmds := r.Remediation.Commands
		for _, m := range reRedirect.FindAllStringSubmatch(cmds, -1) {
			for dir, file := range sharedFiles {
				if strings.HasPrefix(m[2], dir) && (m[1] != ">>" || m[2] != file) {
					t.Errorf("%s: «%s» debe ser «>> %s»", r.ID, m[0], file)
				}
			}
		}
		for _, a := range r.Remediation.Actions {
			if a.Type != "sysctl.set" {
				continue
			}
			key, value := fmt.Sprint(a.Params["key"]), fmt.Sprint(a.Params["value"])
			for _, m := range regexp.MustCompile(regexp.QuoteMeta(key)+`\s*=\s*(\d+)`).FindAllStringSubmatch(cmds, -1) {
				if m[1] != value {
					t.Errorf("%s: las órdenes ponen %s a %s y harden a %s", r.ID, key, m[1], value)
				}
			}
		}
	}
}

// Dos arreglos que algo deshace si la regla no lo tiene en cuenta: apport pone
// fs.suid_dumpable a 2 en cada arranque, y el kernel vuelve a aceptar
// redirecciones ICMP en cuanto se apaga el reenvío (así que van después).
func TestFixesLast(t *testing.T) {
	c := rule.NewCatalog()
	if err := c.LoadFS(rules.FS, "rules/"); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string][]string{
		"LNX-KRN-005": {"systemd.disable apport.service", "sysctl.set fs.suid_dumpable"},
		"LNX-NET-001": {"sysctl.set net.ipv4.ip_forward", "sysctl.set net.ipv4.conf.*.accept_redirects"},
	} {
		for _, a := range c.Rule(id).Remediation.Actions {
			target := a.Params["key"]
			if target == nil {
				target = a.Params["unit"]
			}
			if len(want) > 0 && want[0] == fmt.Sprint(a.Type, " ", target) {
				want = want[1:]
			}
		}
		if len(want) > 0 {
			t.Errorf("%s: falta «%s», o va fuera de orden", id, want[0])
		}
	}
}

// LNX-AUTH-004: el algoritmo lo decide la línea password de pam_unix, no
// login.defs. Un comentario o la línea de otro servicio no cuentan.
func TestPAMHashPatterns(t *testing.T) {
	c := rule.NewCatalog()
	if err := c.LoadFS(rules.FS, "rules/"); err != nil {
		t.Fatal(err)
	}
	check := c.Rule("LNX-AUTH-004").Check
	pattern := func(l rule.Check) *regexp.Regexp { return regexp.MustCompile(fmt.Sprint(l.Params["pattern"])) }
	weak, strong := pattern(check.All[0]), pattern(check.All[1].Any[0])
	for line, want := range map[string][2]bool{ // [débil, robusto]
		"password\t[success=1 default=ignore]\tpam_unix.so obscure yescrypt":     {false, true},
		"password    sufficient    pam_unix.so sha512 shadow nullok use_authtok": {false, true},
		"password sufficient /usr/lib64/security/pam_unix.so md5 shadow":         {true, false},
		"password sufficient pam_unix.so md5":                                    {true, false},
		"password sufficient pam_unix.so sha256 shadow":                          {true, false},
		"password sufficient pam_unix.so shadow nullok":                          {false, false}, // manda login.defs
		"auth required pam_unix.so md5":                                          {false, false},
		"password requisite pam_pwquality.so retry=3 md5":                        {false, false},
	} {
		if got := [2]bool{weak.MatchString(line), strong.MatchString(line)}; got != want {
			t.Errorf("%q: %v, quiero %v", line, got, want)
		}
	}
}

// host responde a los probes de las pruebas: por cada unidad, opción, paquete
// o clave, su valor. Lo que no está en el mapa no existe en el equipo.
type host struct {
	probe  string
	values map[string]string
}

func (h host) Name() string         { return h.probe }
func (h host) DefaultField() string { return "value" }

func (h host) Collect(_ context.Context, p probes.Params) (probes.Observation, error) {
	v, ok := h.values[p.String("unit")+p.String("key")+p.String("name")]
	active := "inactive"
	if v == "active" {
		active, v = v, "disabled"
	}
	return probes.Observation{Found: ok, Fields: map[string]any{"value": v, "enabled": v, "active": active}}, nil
}

// Lo que tiene que haber para dar por buenas las actualizaciones automáticas y
// por apagado un servicio.
func TestUpdatesAndServices(t *testing.T) {
	c := rule.NewCatalog()
	if err := c.LoadFS(rules.FS, "rules/"); err != nil {
		t.Fatal(err)
	}
	const upgrade, enable, timer = "APT::Periodic::Unattended-Upgrade", "APT::Periodic::Enable", "apt-daily-upgrade.timer"
	for _, tc := range []struct {
		rule string
		host map[string]string
		want engine.Status
	}{
		{"LNX-UPD-001", map[string]string{"unattended-upgrades": "2.9", upgrade: "1", timer: "enabled"}, engine.Pass},
		{"LNX-UPD-001", map[string]string{"unattended-upgrades": "2.9", upgrade: "7", enable: "1", timer: "enabled"}, engine.Pass},
		{"LNX-UPD-001", map[string]string{"unattended-upgrades": "2.9", upgrade: "0", timer: "enabled"}, engine.Fail},
		{"LNX-UPD-001", map[string]string{"unattended-upgrades": "2.9", upgrade: "1", enable: "0", timer: "enabled"}, engine.Fail},
		{"LNX-UPD-001", map[string]string{"unattended-upgrades": "2.9", upgrade: "1", timer: "disabled"}, engine.Fail},
		{"LNX-UPD-001", map[string]string{"unattended-upgrades": "2.9", timer: "enabled"}, engine.Fail},
		{"LNX-UPD-001", map[string]string{upgrade: "1", timer: "enabled"}, engine.Fail},
		{"LNX-UPD-002", map[string]string{"dnf-automatic-install.timer": "enabled"}, engine.Pass},
		{"LNX-UPD-002", map[string]string{"dnf-automatic.timer": "enabled", "apply_updates": "yes"}, engine.Pass},
		{"LNX-UPD-002", map[string]string{"dnf5-automatic.timer": "enabled", "apply_updates": "True"}, engine.Pass},
		{"LNX-UPD-002", map[string]string{"dnf-automatic.timer": "enabled", "apply_updates": "no"}, engine.Fail},
		{"LNX-UPD-002", map[string]string{"dnf5-automatic.timer": "enabled"}, engine.Fail},
		{"LNX-UPD-002", map[string]string{"apply_updates": "yes"}, engine.Fail},
		{"LNX-SVC-001", map[string]string{}, engine.Pass},
		{"LNX-SVC-001", map[string]string{"avahi-daemon.service": "masked", "avahi-daemon.socket": "masked"}, engine.Pass},
		{"LNX-SVC-001", map[string]string{"avahi-daemon.service": "disabled", "avahi-daemon.socket": "enabled"}, engine.Fail},
		{"LNX-SVC-002", map[string]string{"cups.service": "disabled", "cups.socket": "active"}, engine.Fail},
		{"LNX-SVC-003", map[string]string{"rpcbind.service": "disabled", "rpcbind.socket": "enabled"}, engine.Fail},
	} {
		for _, name := range []string{"systemd", "apt_config", "package", "file_kv"} {
			probes.Register(host{name, tc.host})
		}
		if got := engine.New().Run(context.Background(), []*rule.Rule{c.Rule(tc.rule)}, nil)[0]; got.Status != tc.want {
			t.Errorf("%s con %v: %s, quiero %s", tc.rule, tc.host, got.Status, tc.want)
		}
	}
}

// La hora de un contenedor es la de la máquina que lo ejecuta: no se le pide un
// servicio que la ajuste.
func TestClockInContainer(t *testing.T) {
	c := rule.NewCatalog()
	if err := c.LoadFS(rules.FS, "rules/"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		tags   []string
		active map[string]string
		want   engine.Status
	}{
		{[]string{"linux"}, map[string]string{}, engine.Fail},
		{[]string{"linux"}, map[string]string{"chrony.service": "active"}, engine.Pass},
		{[]string{"linux", platform.TagContainer}, map[string]string{}, engine.NA},
	} {
		probes.Register(host{"systemd", tc.active})
		eng := engine.New()
		eng.HostTags = tc.tags
		if got := eng.Run(context.Background(), []*rule.Rule{c.Rule("LNX-SVC-006")}, nil)[0]; got.Status != tc.want {
			t.Errorf("%v con %v: %s (%s), quiero %s", tc.tags, tc.active, got.Status, got.Message, tc.want)
		}
	}
}

// LNX-SYS-001: «misuse» y «suse» no son lo mismo; un aviso legal en inglés no
// revela el sistema.
func TestIssuePattern(t *testing.T) {
	c := rule.NewCatalog()
	if err := c.LoadFS(rules.FS, "rules/"); err != nil {
		t.Fatal(err)
	}
	for _, leaf := range c.Rule("LNX-SYS-001").Check.All {
		re := regexp.MustCompile(fmt.Sprint(leaf.Params["pattern"]))
		for line, want := range map[string]bool{
			"Authorized users only. Misuse will be prosecuted.": false,
			"Welcome to openSUSE Leap 15.6 - Kernel (\\l).":     true,
			"Welcome to SUSE Linux Enterprise Server 15 SP6":    true,
			"Ubuntu 24.04.5 LTS \\n \\l":                        true,
			"Kernel \\r on an \\m":                              true,
			"Acceso solo para usuarios autorizados.":            false,
		} {
			if re.MatchString(line) != want {
				t.Errorf("%s, %q: quiero %v", leaf.Label, line, want)
			}
		}
	}
}

// LNX-FS-001: en Debian 12 y Ubuntu 24.04 tmp.mount no está entre las unidades
// de systemd, solo en /usr/share, y «enable» fallaría sin copiarla antes.
func TestTmpMountCommands(t *testing.T) {
	c := rule.NewCatalog()
	if err := c.LoadFS(rules.FS, "rules/"); err != nil {
		t.Fatal(err)
	}
	cmds := c.Rule("LNX-FS-001").Remediation.Commands
	copied, enabled := strings.Index(cmds, "cp /usr/share/systemd/tmp.mount /etc/systemd/system/"), strings.Index(cmds, "enable --now tmp.mount")
	if copied < 0 || enabled < copied {
		t.Errorf("hay que copiar tmp.mount antes de habilitarlo:\n%s", cmds)
	}
}

// Quitar una forma de entrar por SSH puede dejar a alguien fuera del equipo:
// esos cambios avisan de a quién afectan y van con el dead-man switch.
// HostbasedAuthentication (LNX-SSH-005) iba como si no tuviera riesgo.
func TestSSHLockoutRisk(t *testing.T) {
	c := rule.NewCatalog()
	if err := c.LoadFS(rules.FS, "rules/"); err != nil {
		t.Fatal(err)
	}
	lockout := map[string]bool{"PermitRootLogin": true, "PasswordAuthentication": true, "ChallengeResponseAuthentication": true,
		"HostbasedAuthentication": true, "MaxAuthTries": true, "Ciphers": true, "MACs": true, "KexAlgorithms": true}
	found := 0
	for _, r := range c.Rules {
		for _, a := range r.Remediation.Actions {
			if a.Type != "sshd.set" || !lockout[fmt.Sprint(a.Params["key"])] {
				continue
			}
			found++
			if r.Remediation.Safety != "remote-access" || r.Impact == "" || r.Remediation.BreakingRisk == "none" {
				t.Errorf("%s (%v): riesgo %q, seguridad %q, impacto %q", r.ID, a.Params["key"], r.Remediation.BreakingRisk, r.Remediation.Safety, r.Impact)
			}
		}
	}
	if found != len(lockout) {
		t.Errorf("%d acciones, esperaba %d: ¿ha cambiado el nombre de alguna opción?", found, len(lockout))
	}
}
