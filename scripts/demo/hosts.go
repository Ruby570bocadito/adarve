package main

import (
	"time"

	"github.com/Ruby570bocadito/adarve/internal/exceptions"
	"github.com/Ruby570bocadito/adarve/internal/platform"
	"github.com/Ruby570bocadito/adarve/internal/surface"
	"github.com/Ruby570bocadito/adarve/pkg/rule"
)

// scenario describe un equipo ficticio.
type scenario struct {
	host       platform.Info
	profile    string
	reportsDir string
	mechanism  string
	// fails son los controles que fallan ahora y repaired, los que se fueron
	// reparando en las rondas anteriores, de la más antigua a la más reciente.
	fails    []string
	repaired [][]string
	// state son los valores que se leen cuando un control falla, uno por
	// comprobación, y fine cuando se cumple (sin ellos, se deducen).
	state, fine map[string][]any
	// na son los controles que no aplican y por qué.
	na map[string]string
	// denied dice qué no se puede leer sin privilegios (con -user).
	denied     func(id string, c rule.Check) string
	exceptions []exceptions.Entry
	// stubborn es un control cuyo arreglo no surte efecto, para ver cómo se
	// comprueba y se restaura.
	stubborn, stubbornWhy string
	surface               func(now time.Time) surface.Inventory
	// before quita del inventario lo que no estaba en el análisis anterior.
	before func(*surface.Inventory)
}

// web01 es un servidor web con Ubuntu al que le faltan las cosas habituales.
func web01() *scenario {
	return &scenario{
		host: platform.Info{Hostname: "web-01", OS: "linux", Family: "linux", Name: "Ubuntu 24.04.3 LTS", Distro: "ubuntu", Version: "24.04",
			Kernel: "6.8.0-79-generic", Arch: "amd64", Role: "server", IsAdmin: true,
			Tags: []string{"linux-ubuntu", "linux-debian", "linux", platform.TagSudoClassic}},
		profile: "linux-server-l1", reportsDir: "/var/lib/adarve/reports", mechanism: "systemd (adarve-scan.timer)",
		fails: []string{"LNX-MAC-001", "LNX-SSH-001", "LNX-FS-003", "LNX-SSH-003", "LNX-SSH-004", "LNX-SSH-012", "LNX-AUTH-006", "LNX-FS-001",
			"LNX-FS-007", "LNX-LOG-001", "LNX-KRN-003", "LNX-NET-002", "LNX-NET-003", "LNX-NET-004", "LNX-MOD-006",
			"LNX-AUTH-003", "LNX-AUTH-005", "LNX-SSH-006", "LNX-MOD-001", "LNX-NET-007"},
		repaired: [][]string{{"LNX-SSH-010", "LNX-FS-006"}, {"LNX-SSH-007", "LNX-SSH-008"}, {"LNX-NET-006"}, {"LNX-MOD-002", "LNX-MOD-003", "LNX-MOD-004"},
			{"LNX-SSH-002"}, {"LNX-UPD-001"}, {"LNX-KRN-001", "LNX-KRN-002"}},
		state: map[string][]any{
			"LNX-MAC-001":  {"N", missing{}},
			"LNX-SSH-001":  {"yes"},
			"LNX-SSH-002":  {"yes"},
			"LNX-SSH-003":  {"6"},
			"LNX-SSH-004":  {"yes"},
			"LNX-SSH-006":  {"120"},
			"LNX-SSH-007":  {"aes128-ctr,aes192-ctr,aes256-ctr,aes128-cbc,3des-cbc"},
			"LNX-SSH-008":  {"hmac-sha1,hmac-md5,hmac-sha2-256"},
			"LNX-SSH-010":  {"0644", "root"},
			"LNX-FS-001":   {"presente", []any{"rw", "nosuid", "nodev"}},
			"LNX-FS-003":   {"0644", "root", "shadow"},
			"LNX-FS-006":   {"0644", "root"},
			"LNX-FS-007":   {"0755", "0755", "0755", "0755", "0755"},
			"LNX-AUTH-003": {"99999"},
			"LNX-AUTH-005": {"022"},
			"LNX-AUTH-006": {false},
			"LNX-KRN-001":  {1},
			"LNX-KRN-002":  {0},
			"LNX-KRN-003":  {0},
			"LNX-LOG-001":  {missing{}, missing{}},
			"LNX-MOD-001":  {true, true, false, false},
			"LNX-MOD-002":  {true, false, false, false},
			"LNX-MOD-003":  {true, false, false, false},
			"LNX-MOD-004":  {true, false, false, false},
			"LNX-MOD-006":  {true, true, false, false},
			"LNX-NET-002":  {1, 1},
			"LNX-NET-003":  {1},
			"LNX-NET-004":  {0, 1, 0, 0},
			"LNX-NET-006":  {0},
			"LNX-NET-007":  {0, 0},
		},
		fine: map[string][]any{
			"LNX-AUTH-007": {"/var/log/sudo.log"},
			"LNX-AUTH-010": {[]any{"/etc/group:27: sudo:x:27:ana,deploy", "/etc/sudoers:50: %sudo ALL=(ALL:ALL) ALL",
				"/etc/sudoers.d/90-deploy:1: deploy ALL=(root) NOPASSWD: /usr/bin/systemctl restart web"}},
			"LNX-AUTH-011": {[]any{"/etc/passwd:1: root:x:0:0:root:/root:/bin/bash", "/etc/passwd:31: ana:x:1000:1000:Ana Ruiz:/home/ana:/bin/bash",
				"/etc/passwd:32: deploy:x:1001:1001:despliegues:/home/deploy:/bin/bash", "/etc/passwd:33: backup-old:x:1002:1002::/home/backup-old:/bin/sh"}},
			"LNX-FW-001":  {"drop"},
			"LNX-SSH-007": {"chacha20-poly1305@openssh.com,aes256-gcm@openssh.com,aes128-gcm@openssh.com,aes256-ctr,aes192-ctr,aes128-ctr"},
			"LNX-SSH-008": {"hmac-sha2-512-etm@openssh.com,hmac-sha2-256-etm@openssh.com,hmac-sha2-512,hmac-sha2-256"},
		},
		na: map[string]string{"LNX-BOOT-001": "el equipo arranca con systemd-boot: no hay configuración de GRUB"},
		denied: func(id string, c rule.Check) string {
			switch {
			case c.Probe == "sshd":
				return "hace falta root para leer la configuración efectiva (sshd -T)"
			case c.Probe == "firewall":
				return "hace falta root para leer las reglas del firewall (nftables, iptables)"
			case c.Probe == "sudoers":
				return "sin permiso para leer /etc/sudoers"
			case id == "LNX-AUTH-002":
				return "sin permiso para leer " + source(c.Probe, c.Params)
			}
			return ""
		},
		exceptions: []exceptions.Entry{{Rule: "LNX-SSH-012", Owner: "equipo-infra",
			Reason: "El acceso SSH ya se filtra en el cortafuegos de la red de gestión (FW-02)"}},
		stubborn:    "LNX-NET-004",
		stubbornWhy: "tras aplicarlo el control sigue fallando: /etc/sysctl.d/99-docker.conf vuelve a poner accept_source_route a 1",
		surface:     web01Surface,
		before: func(inv *surface.Inventory) {
			var ls []surface.Listener
			for _, l := range inv.Listeners {
				if l.Port != 6379 {
					ls = append(ls, l)
				}
			}
			inv.Listeners = ls
		},
	}
}

// Firewall de web-01 (iptables-save): entrada bloqueada por defecto, SSH solo
// desde la red de gestión, la web abierta y dos puertas que nadie debería
// haber abierto (Redis y la API de Docker).
const iptablesSave = `*filter
:INPUT DROP [0:0]
:FORWARD DROP [0:0]
:OUTPUT ACCEPT [0:0]
-A INPUT -i lo -j ACCEPT
-A INPUT -m conntrack --ctstate RELATED,ESTABLISHED -j ACCEPT
-A INPUT -s 192.168.10.0/24 -p tcp -m tcp --dport 22 -j ACCEPT
-A INPUT -p tcp -m tcp --dport 80 -j ACCEPT
-A INPUT -p tcp -m tcp --dport 443 -j ACCEPT
-A INPUT -p tcp -m tcp --dport 6379 -j ACCEPT
-A INPUT -p tcp -m tcp --dport 2375 -j ACCEPT
-A INPUT -s 10.20.0.0/16 -p tcp -m tcp --dport 9100 -j ACCEPT
COMMIT
`

func web01Surface(time.Time) surface.Inventory {
	fw, err := surface.ParseLinuxFirewall(nil, iptablesSave, "")
	if err != nil {
		panic(err) // el texto es de este fichero
	}
	l := func(port int, addr, proc, user, path, pkg string, pid int) surface.Listener {
		sig := surface.SigPackage
		if pkg == "" {
			sig = surface.SigNoPackage
		}
		return surface.Listener{Proto: "tcp", Address: addr, Port: port, Scope: surface.ScopeOf(addr), PID: pid,
			Process: proc, User: user, Path: path, Signature: sig, Signer: pkg}
	}
	return surface.Inventory{
		Listeners: []surface.Listener{
			l(22, "0.0.0.0", "sshd", "root", "/usr/sbin/sshd", "openssh-server", 812),
			l(80, "0.0.0.0", "nginx", "root", "/usr/sbin/nginx", "nginx", 1034),
			l(443, "0.0.0.0", "nginx", "root", "/usr/sbin/nginx", "nginx", 1034),
			l(2375, "0.0.0.0", "dockerd", "root", "/usr/bin/dockerd", "docker-ce", 1201),
			l(3306, "0.0.0.0", "mysqld", "mysql", "/usr/sbin/mysqld", "mysql-server-8.0", 990),
			l(5432, "127.0.0.1", "postgres", "postgres", "/usr/lib/postgresql/16/bin/postgres", "postgresql-16", 1102),
			l(6379, "0.0.0.0", "redis-server", "redis", "/usr/bin/redis-server", "redis-server", 1150),
			l(9100, "0.0.0.0", "node_exporter", "prometheus", "/usr/local/bin/node_exporter", "", 1312),
		},
		Admins: []surface.Account{
			{Name: "root", Kind: "usuario", Source: "uid 0"},
			{Name: "ana", Kind: "usuario", Source: "grupo sudo"},
			{Name: "deploy", Kind: "usuario", Source: "grupo sudo"},
		},
		Shares:   []surface.Share{},
		Firewall: fw,
	}
}

// pc07 es un portátil de oficina con Windows 11 casi recién instalado.
func pc07() *scenario {
	return &scenario{
		host: platform.Info{Hostname: "PC-VENTAS-07", OS: "windows", Family: "windows", Name: "Windows 11 Pro", Version: "25H2", Build: "26200",
			Arch: "amd64", Role: "workstation", IsAdmin: true, Tags: []string{"windows-client", "windows"}},
		profile: "win-workstation-l1", reportsDir: `C:\ProgramData\Adarve\reports`, mechanism: "Programador de tareas (Adarve\\Análisis)",
		fails: []string{"WIN-CRED-003", "WIN-DEF-007", "WIN-NET-006", "WIN-NET-007", "WIN-PS-001", "WIN-ENC-001", "WIN-ACC-001",
			"WIN-AUD-001", "WIN-AUD-002", "WIN-AUD-011", "WIN-CRED-005", "WIN-DEF-005", "WIN-RDP-003", "WIN-RDP-004", "WIN-SYS-002", "WIN-SYS-004",
			"WIN-SYS-008", "WIN-ACC-003", "WIN-RDP-001", "WIN-NET-013", "WIN-NET-014", "WIN-RDP-006"},
		repaired: [][]string{{"WIN-NET-001"}, {"WIN-DEF-008", "WIN-DEF-009"}, {"WIN-ACC-002"}, {"WIN-AUD-003", "WIN-AUD-004", "WIN-AUD-005"},
			{"WIN-SYS-006"}, {"WIN-AUD-006"}, {"WIN-NET-005"}},
		state: map[string][]any{
			"WIN-ENC-001":  {"Off"},
			"WIN-ACC-001":  {8},
			"WIN-ACC-002":  {0},
			"WIN-ACC-003":  {10},
			"WIN-NET-001":  {true},
			"WIN-NET-005":  {true},
			"WIN-NET-007":  {[]any{0, 0, 2}},
			"WIN-DEF-005":  {0},
			"WIN-RDP-001":  {missing{}, missing{}, 0},
			"WIN-RDP-006":  {2},
			"WIN-AUD-011":  {missing{}, missing{}, 20971520},
			"WIN-CRED-005": {1, 0},
			"WIN-SYS-006":  {1},
		},
		fine: map[string][]any{
			"WIN-ACC-007": {[]any{`PC-VENTAS-07\Administrador`, `PC-VENTAS-07\soporte`, `PC-VENTAS-07\mruiz`}},
			"WIN-NET-015": {[]any{"ADMIN$", "C$", "IPC$", "Facturas"}},
			// LSASS ya está protegido (WIN-CRED-002): la regla ASR sobra.
			"WIN-DEF-006": {0, 2},
		},
		denied: func(id string, c rule.Check) string {
			switch c.Probe {
			case "secpol", "auditpol":
				return "hace falta abrir la consola como administrador para leer la directiva"
			}
			if q, _ := c.Params["query"].(string); q == "bitlocker_os" || q == "optional_features" || q == "defender_exclusions" {
				return "hace falta abrir la consola como administrador"
			}
			return ""
		},
		exceptions: []exceptions.Entry{{Rule: "WIN-RDP-003", Owner: "soporte",
			Reason: "El programa de facturación del proveedor abre sesiones RDP guardadas; se retira en marzo"}},
		surface: pc07Surface,
		before: func(inv *surface.Inventory) {
			var ls []surface.Listener
			for _, l := range inv.Listeners {
				if l.Process != "AnyRemote.exe" {
					ls = append(ls, l)
				}
			}
			inv.Listeners = ls
		},
	}
}

func pc07Surface(time.Time) surface.Inventory {
	l := func(proto string, port int, addr, proc string, services []string, path, signer string, pid int) surface.Listener {
		sig := surface.SigValid
		if signer == "" {
			sig = surface.SigUnsigned
		}
		return surface.Listener{Proto: proto, Address: addr, Port: port, Scope: surface.ScopeOf(addr), PID: pid, Process: proc,
			Services: services, Path: path, Signature: sig, Signer: signer}
	}
	const sys, ms = `C:\Windows\System32\svchost.exe`, "Microsoft Windows"
	rule := func(id, name string, proto int, ports, app, service, remote string) surface.FirewallRule {
		return surface.FirewallRule{ID: id, Name: name, Allow: true, Protocol: proto, LocalPorts: ports, App: app, Service: service,
			Profiles: 7, Local: "*", Remote: remote, IfTypes: "All"}
	}
	return surface.Inventory{
		Listeners: []surface.Listener{
			l("tcp", 135, "0.0.0.0", "svchost.exe", []string{"RpcEptMapper", "RpcSs"}, sys, ms, 1180),
			l("tcp", 445, "0.0.0.0", "System", nil, "", ms, 4),
			l("tcp", 3389, "0.0.0.0", "svchost.exe", []string{"TermService"}, sys, ms, 1520),
			l("udp", 3389, "0.0.0.0", "svchost.exe", []string{"TermService"}, sys, ms, 1520),
			l("udp", 5353, "0.0.0.0", "chrome.exe", nil, `C:\Program Files\Google\Chrome\Application\chrome.exe`, "Google LLC", 9312),
			l("udp", 5355, "0.0.0.0", "svchost.exe", []string{"Dnscache"}, sys, ms, 2044),
			l("tcp", 7070, "0.0.0.0", "AnyRemote.exe", nil, `C:\Users\mruiz\AppData\Local\AnyRemote\AnyRemote.exe`, "", 7788),
			l("tcp", 5432, "127.0.0.1", "postgres.exe", nil, `C:\Program Files\PostgreSQL\17\bin\postgres.exe`, "EnterpriseDB", 5120),
		},
		Admins: []surface.Account{
			{Name: `PC-VENTAS-07\Administrador`, Kind: "usuario", Source: "local"}, {Name: `PC-VENTAS-07\soporte`, Kind: "usuario", Source: "local"},
			{Name: `PC-VENTAS-07\mruiz`, Kind: "usuario", Source: "local"},
		},
		Shares: []surface.Share{{Kind: "smb", Name: "Facturas", Path: `C:\Facturas`,
			Access: []surface.ShareAccess{{Account: "Todos", SID: "S-1-1-0", Right: "Change"}}}},
		Firewall: &surface.Firewall{Source: "registry", InboundRules: 214,
			Profiles: []surface.FirewallProfile{{Name: "Dominio", Bit: 1, Enabled: true, BlockInbound: true},
				{Name: "Privado", Bit: 2, Enabled: true, BlockInbound: true, Active: true}, {Name: "Público", Bit: 4, Enabled: true, BlockInbound: true}},
			Rules: []surface.FirewallRule{
				rule("RemoteDesktop-UserMode-In-TCP", "Escritorio remoto: modo usuario (TCP de entrada)", 6, "3389", "", "TermService", "*"),
				rule("RemoteDesktop-UserMode-In-UDP", "Escritorio remoto: modo usuario (UDP de entrada)", 17, "3389", "", "TermService", "*"),
				rule("FPS-SMB-In-TCP", "Compartir archivos e impresoras (SMB de entrada)", 6, "445", "System", "", "LocalSubnet"),
				rule("{4B7E21A0-7C6D-4E0B-9D43-6A1F0C8E2B11}", "AnyRemote", 6, "*", `C:\Users\mruiz\AppData\Local\AnyRemote\AnyRemote.exe`, "", "*"),
				rule("{A6B0F6D2-90C1-4A53-8B8C-3E5D3B7F6A02}", "Google Chrome (mDNS de entrada)", 17, "5353", `C:\Program Files\Google\Chrome\Application\chrome.exe`, "", "*"),
			}},
	}
}
