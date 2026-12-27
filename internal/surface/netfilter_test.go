package surface

import (
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Ruby570bocadito/adarve/internal/platform"
	"github.com/Ruby570bocadito/adarve/pkg/rule"
)

// Los ficheros de testdata son salida real de nft 1.0.9 e iptables-nft
// 1.8.10, generada cargando nftables.conf, firewalld.nft y ufw.rules en un
// espacio de red aislado (unshare -n).

func readTestdata(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type fwCase struct {
	name  string
	p     Port
	state string
	limit string
	why   string // fragmento de la explicación
}

func checkCases(t *testing.T, fw *Firewall, cases []fwCase) {
	t.Helper()
	for _, c := range cases {
		a := fw.Evaluate(c.p)
		if a.State != c.state || a.Limit != c.limit || !strings.Contains(a.Why, c.why) {
			t.Errorf("%s: %s %q (%s), quiero %s %q (…%s…)", c.name, a.State, a.Limit, a.Why, c.state, c.limit, c.why)
		}
	}
}

var anyAddr4and6 = []string{"0.0.0.0", "::"}

func TestNftablesConf(t *testing.T) {
	fw, err := newLinuxFirewall(readTestdata(t, "nft-nftables-conf.json"), "", "")
	if err != nil {
		t.Fatal(err)
	}
	if fw.Source != "nftables" || fw.InputPolicy != "drop" || fw.InboundRules != 18 || !fw.Linux() {
		t.Errorf("firewall: %+v", fw)
	}
	checkCases(t, fw, []fwCase{
		{"SSH", Port{Proto: "tcp", Port: 22, Addresses: anyAddr4and6}, FirewallOpen, "", "«input #6»"},
		{"HTTPS por su comentario", Port{Proto: "tcp", Port: 443, Addresses: anyAddr4and6}, FirewallOpen, "", "«web»"},
		{"node_exporter desde un conjunto", Port{Proto: "tcp", Port: 9100, Addresses: []string{"0.0.0.0"}}, FirewallLimited, "10.8.0.0/24, 192.168.50.0/24", "«input #8»"},
		{"PostgreSQL por WireGuard", Port{Proto: "tcp", Port: 5432, Addresses: []string{"0.0.0.0"}}, FirewallLimited, "en la interfaz wg0", ""},
		{"WireGuard", Port{Proto: "udp", Port: 51820, Addresses: anyAddr4and6}, FirewallOpen, "", ""},
		{"rango desde la LAN", Port{Proto: "tcp", Port: 8005, Addresses: []string{"0.0.0.0"}}, FirewallLimited, "192.168.1.0/24", ""},
		{"SMTP bloqueado", Port{Proto: "tcp", Port: 25, Addresses: anyAddr4and6}, FirewallFiltered, "", "lo bloquea la regla «input #12»"},
		{"marca: no se evalúa", Port{Proto: "tcp", Port: 6379, Addresses: []string{"0.0.0.0"}}, FirewallLimited, "con condiciones que Adarve no evalúa", ""},
		{"subcadena solo IPv6", Port{Proto: "tcp", Port: 3000, Addresses: anyAddr4and6}, FirewallLimited, "fd00::/8", "«services #1»"},
		{"subcadena", Port{Proto: "udp", Port: 53, Addresses: anyAddr4and6}, FirewallOpen, "", "«services #2»"},
		{"sin regla", Port{Proto: "tcp", Port: 3306, Addresses: anyAddr4and6}, FirewallFiltered, "", "«input #15»"},
		{"Docker publica con DNAT", Port{Proto: "tcp", Port: 8080, Addresses: []string{"0.0.0.0"}, Process: "docker-proxy"}, FirewallOpen, "", "DNAT"},
	})
}

func TestFirewalld(t *testing.T) {
	fw, err := newLinuxFirewall(readTestdata(t, "nft-firewalld.json"), "", "")
	if err != nil {
		t.Fatal(err)
	}
	if fw.InputPolicy != PolicyDrop {
		t.Errorf("firewalld rechaza el resto con su última regla, aunque la política sea aceptar: %q", fw.InputPolicy)
	}
	checkCases(t, fw, []fwCase{
		{"SSH en la zona public", Port{Proto: "tcp", Port: 22, Addresses: anyAddr4and6}, FirewallOpen, "", "«filter_IN_public_allow #1»"},
		{"Cockpit", Port{Proto: "tcp", Port: 9090, Addresses: anyAddr4and6}, FirewallOpen, "", ""},
		{"regla enriquecida y zona trusted", Port{Proto: "tcp", Port: 5432, Addresses: []string{"0.0.0.0"}}, FirewallLimited, "10.0.0.0/8 y en la interfaz wg0", ""},
		{"solo por la zona trusted", Port{Proto: "tcp", Port: 3306, Addresses: anyAddr4and6}, FirewallLimited, "en la interfaz wg0", ""},
		{"mDNS solo multidifusión", Port{Proto: "udp", Port: 5353, Addresses: []string{"0.0.0.0"}}, FirewallLimited, "en la interfaz wg0", ""},
	})
	// Sin la zona trusted, lo que no permite public queda rechazado.
	nf := fw.nf
	for _, c := range nf.chains {
		if c.name == "filter_INPUT_POLICIES" {
			c.rules = c.rules[2:]
		}
	}
	checkCases(t, fw, []fwCase{
		{"rechazado", Port{Proto: "tcp", Port: 3306, Addresses: anyAddr4and6}, FirewallFiltered, "", "lo bloquea la regla «filter_INPUT_POLICIES"},
		{"solo desde 10.0.0.0/8", Port{Proto: "tcp", Port: 5432, Addresses: []string{"0.0.0.0"}}, FirewallLimited, "10.0.0.0/8", ""},
	})
}

func TestUfwIptablesSave(t *testing.T) {
	save := string(readTestdata(t, "ufw-iptables-save.txt"))
	fw, err := newLinuxFirewall(readTestdata(t, "nft-ufw-iptables.json"), save, "")
	if err != nil {
		t.Fatal(err)
	}
	// Las tablas de iptables-nft se leen de iptables-save, con todo el detalle.
	if fw.Source != "iptables" || fw.InputPolicy != "drop" {
		t.Errorf("firewall: %+v", fw)
	}
	v4 := []string{"0.0.0.0"}
	checkCases(t, fw, []fwCase{
		{"SSH por su comentario de ufw", Port{Proto: "tcp", Port: 22, Addresses: v4}, FirewallOpen, "", "«dapp_OpenSSH»"},
		{"MySQL desde la LAN y Tailscale", Port{Proto: "tcp", Port: 3306, Addresses: v4}, FirewallLimited, "Tailscale y 192.168.1.0/24", ""},
		{"multiport: rango", Port{Proto: "tcp", Port: 8005, Addresses: v4}, FirewallOpen, "", ""},
		{"multiport: suelto", Port{Proto: "tcp", Port: 9000, Addresses: v4}, FirewallOpen, "", ""},
		{"ufw limit", Port{Proto: "tcp", Port: 2222, Addresses: v4}, FirewallOpen, "", "«ufw-user-limit-accept #1»"},
		{"deny 25: solo por Tailscale", Port{Proto: "tcp", Port: 25, Addresses: v4}, FirewallLimited, "Tailscale", ""},
		{"mDNS a la multidifusión", Port{Proto: "udp", Port: 5353, Addresses: v4}, FirewallLimited, "Tailscale y hacia 224.0.0.251", ""},
		{"SMB de la política", Port{Proto: "tcp", Port: 445, Addresses: v4}, FirewallLimited, "Tailscale", ""},
	})
	// Sin la regla de Tailscale, lo no permitido queda filtrado.
	for _, c := range fw.nf.chains {
		if c.name == "ufw-user-input" {
			c.rules = append(c.rules[:2:2], c.rules[3:]...)
		}
	}
	checkCases(t, fw, []fwCase{
		{"política drop", Port{Proto: "tcp", Port: 8080, Addresses: v4}, FirewallFiltered, "", "descarta por defecto"},
		{"deny explícito", Port{Proto: "tcp", Port: 25, Addresses: v4}, FirewallFiltered, "", "«ufw-user-input"},
	})
}

func TestUfwOnlyNftJSON(t *testing.T) {
	// Sin iptables-save, nft no traduce multiport, conntrack ni addrtype:
	// no debe darse nada por bloqueado sin motivo.
	fw, err := newLinuxFirewall(readTestdata(t, "nft-ufw-iptables.json"), "", "")
	if err != nil {
		t.Fatal(err)
	}
	v4 := []string{"0.0.0.0"}
	checkCases(t, fw, []fwCase{
		{"SSH", Port{Proto: "tcp", Port: 22, Addresses: v4}, FirewallOpen, "", ""},
		{"multiport sin detalle", Port{Proto: "tcp", Port: 8005, Addresses: v4}, FirewallLimited, "Tailscale y con condiciones que Adarve no evalúa", ""},
	})
}

func TestLinuxFirewallEmptyAndAnalyze(t *testing.T) {
	fw, err := newLinuxFirewall(nil, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if a := fw.Evaluate(Port{Proto: "tcp", Port: 22, Addresses: []string{"0.0.0.0"}}); a.State != FirewallOpen || !strings.Contains(a.Why, "no tiene reglas") {
		t.Errorf("sin reglas: %+v", a)
	}
	fw, _ = newLinuxFirewall(readTestdata(t, "nft-nftables-conf.json"), "", "")
	inv := Inventory{Firewall: fw, Listeners: []Listener{
		{Proto: "tcp", Address: "0.0.0.0", Port: 22, Scope: ScopeNetwork, Process: "sshd"},
		{Proto: "tcp", Address: "0.0.0.0", Port: 3306, Scope: ScopeNetwork, Process: "mysqld"},
		{Proto: "tcp", Address: "0.0.0.0", Port: 5432, Scope: ScopeNetwork, Process: "postgres"},
	}}
	rep := Analyze(inv, platform.Info{}, "test", time.Now())
	if rep.Exposed != 3 || rep.Reachable != 2 || rep.Limited != 1 {
		t.Errorf("expuestos %d, accesibles %d, limitados %d", rep.Exposed, rep.Reachable, rep.Limited)
	}
	// MySQL filtrado no es hallazgo; PostgreSQL por WireGuard baja a bajo.
	if len(rep.Findings) != 1 || rep.Findings[0].ID != "SURF-PORT-5432" || rep.Findings[0].Severity != rule.SevLow {
		t.Errorf("hallazgos: %+v", rep.Findings)
	}

	// WireGuard solo responde a pares autenticados: abierto a propósito,
	// no es un programa abierto.
	inv.Listeners = append(inv.Listeners, Listener{Proto: "udp", Address: "0.0.0.0", Port: 51820, Scope: ScopeNetwork, Process: "wg-quick"})
	rep = Analyze(inv, platform.Info{}, "test", time.Now())
	if len(rep.Findings) != 1 {
		t.Errorf("WireGuard abierto no es un hallazgo: %+v", rep.Findings)
	}

	// Un programa abierto a cualquiera: la solución habla de ufw, no de
	// perfiles de Windows.
	fw, err = newLinuxFirewall(nil, "*filter\n:INPUT DROP [0:0]\n-A INPUT -p tcp -m tcp --dport 8766 -j ACCEPT\nCOMMIT\n", "")
	if err != nil {
		t.Fatal(err)
	}
	inv = Inventory{Firewall: fw, Listeners: []Listener{{Proto: "tcp", Address: "0.0.0.0", Port: 8766, Scope: ScopeNetwork, Process: "escaner"}}}
	rep = Analyze(inv, platform.Info{}, "test", time.Now())
	var apps *Finding
	for i := range rep.Findings {
		if rep.Findings[i].ID == "SURF-APPS-OPEN" {
			apps = &rep.Findings[i]
		}
	}
	if apps == nil || !strings.Contains(apps.Fix, "ufw allow from 192.168.1.0/24 to any port 8766 proto tcp") ||
		strings.Contains(apps.Detail, "perfil") || !strings.Contains(apps.Detail, "«INPUT #1»") {
		t.Errorf("programa abierto en Linux: %+v", apps)
	}
}

func TestIptablesArgs(t *testing.T) {
	got := splitArgs(`ufw-user-input -p tcp --dport 22 -m comment --comment "\'dapp_OpenSSH\'" -j ACCEPT`)
	if len(got) != 11 || got[9] != "-j" || got[8] != "'dapp_OpenSSH'" {
		t.Errorf("splitArgs: %q", got)
	}
	r := iptRule(strings.Fields("-s 10.0.0.0/8 ! -i lo -p udp -m multiport --dports 53,5000:5010 -m conntrack --ctstate NEW -j ACCEPT"), "ip")
	if r.proto != "udp" || len(r.ports) != 2 || r.ports[1] != (portRange{5000, 5010}) || r.skip || r.unknown || joinHuman(r.limits) != "10.0.0.0/8" || r.verdict != "accept" {
		t.Errorf("iptRule: %+v", r)
	}
	if r := iptRule(strings.Fields("-m conntrack --ctstate RELATED,ESTABLISHED -j ACCEPT"), "ip"); !r.skip {
		t.Error("ESTABLISHED no se aplica a conexiones nuevas")
	}
	if r := iptRule(strings.Fields("-m addrtype --dst-type BROADCAST -j ufw-skip-to-policy-input"), "ip"); !r.skip || r.verdict != "jump" {
		t.Errorf("difusión: %+v", r)
	}
	if r := iptRule(strings.Fields("-m recent --update --seconds 30 -j DROP"), "ip"); !r.unknown {
		t.Error("recent no se evalúa")
	}
}

// nftInput monta un firewall de nftables con una cadena input y sus reglas;
// las entradas que empiezan por "+" son otros objetos (cadenas, conjuntos…).
func nftInput(t *testing.T, policy string, rules ...string) *Firewall {
	t.Helper()
	doc := []string{`{"chain":{"family":"inet","table":"f","name":"input","type":"filter","hook":"input","prio":0,"policy":"` + policy + `"}}`}
	for _, r := range rules {
		if obj, ok := strings.CutPrefix(r, "+"); ok {
			doc = append(doc, obj)
			continue
		}
		doc = append(doc, `{"rule":{"family":"inet","table":"f","chain":"input","expr":[`+r+`]}}`)
	}
	fw, err := newLinuxFirewall([]byte(`{"nftables":[`+strings.Join(doc, ",")+`]}`), "", "")
	if err != nil {
		t.Fatal(err)
	}
	return fw
}

const (
	nftRedis = `{"match":{"op":"==","left":{"payload":{"protocol":"tcp","field":"dport"}},"right":6379}},{"accept":null}`
	accept   = `,{"accept":null}`
	drop     = `,{"drop":null}`
)

func match(op, left, right string) string {
	return `{"match":{"op":"` + op + `","left":` + left + `,"right":` + right + `}}`
}

// Una condición que no se sabe evaluar no puede cerrar un puerto: ni un
// bloqueo con ella impide llegar, ni un permiso con ella se pierde.
func TestUnknownConditionsNeverClose(t *testing.T) {
	redis := Port{Proto: "tcp", Port: 6379, Addresses: []string{"0.0.0.0"}}
	for name, cond := range map[string]string{
		"ether saddr":                  match("==", `{"payload":{"protocol":"ether","field":"saddr"}}`, `"00:11:22:33:44:55"`),
		"vlan id":                      match("==", `{"payload":{"protocol":"vlan","field":"id"}}`, `10`),
		"ip ttl <":                     match("<", `{"payload":{"protocol":"ip","field":"ttl"}}`, `5`),
		"ip dscp":                      match("==", `{"payload":{"protocol":"ip","field":"dscp"}}`, `"cs1"`),
		"ip frag-off &":                match("!=", `{"&":[{"payload":{"protocol":"ip","field":"frag-off"}},8191]}`, `0`),
		"tcp window":                   match("==", `{"payload":{"protocol":"tcp","field":"window"}}`, `1024`),
		"@th,0,16":                     match("==", `{"payload":{"base":"th","offset":0,"len":16}}`, `53`),
		"meta length >":                match(">", `{"meta":{"key":"length"}}`, `1500`),
		"meta cpu":                     match("==", `{"meta":{"key":"cpu"}}`, `0`),
		"meta skuid":                   match("==", `{"meta":{"key":"skuid"}}`, `1000`),
		"oifname":                      match("==", `{"meta":{"key":"oifname"}}`, `"eth1"`),
		"iifname != { lo, eth1 }":      match("!=", `{"meta":{"key":"iifname"}}`, `{"set":["lo","eth1"]}`),
		"meta mark &":                  match("==", `{"&":[{"meta":{"key":"mark"}},255]}`, `1`),
		"meta l4proto @vacío":          match("==", `{"meta":{"key":"l4proto"}}`, `"@vacio"`),
		"ct state untracked":           match("in", `{"ct":{"key":"state"}}`, `"untracked"`),
		"fib saddr type local":         match("==", `{"fib":{"result":"type","flags":["saddr"]}}`, `"local"`),
		"ip saddr . tcp dport @set":    match("==", `{"concat":[{"payload":{"protocol":"ip","field":"saddr"}},{"payload":{"protocol":"tcp","field":"dport"}}]}`, `"@pares"`),
		"conjunto con algo sin leer":   match("==", `{"payload":{"protocol":"tcp","field":"dport"}}`, `{"set":[22,{"nuevo":1}]}`),
		"dos condiciones de puerto":    match(">=", `{"payload":{"protocol":"tcp","field":"dport"}}`, `6000`) + "," + match("<", `{"payload":{"protocol":"tcp","field":"dport"}}`, `6380`),
		"conntrack de iptables-nft":    `{"xt":{"type":"match","name":"conntrack"}}`,
		"un tipo de expresión nuevo":   match("==", `{"futuro":{"key":"x"}}`, `1`),
		"una sentencia nueva":          `{"futuro":{"a":1}}`,
		"tcp flags != syn (y ct new)":  match("!=", `{"payload":{"protocol":"tcp","field":"flags"}}`, `"syn"`) + "," + match("in", `{"ct":{"key":"state"}}`, `"new"`),
		"limit rate":                   `{"limit":{"rate":5,"burst":5,"per":"second"}}`,
		"add @set { ip saddr limit… }": `{"set":{"op":"add","elem":{"payload":{"protocol":"ip","field":"saddr"}},"set":"@s","stmt":[{"limit":{"rate":5,"per":"second"}}]}}`,
	} {
		if a := nftInput(t, "drop", cond+drop, nftRedis).Evaluate(redis); a.State != FirewallOpen {
			t.Errorf("%s drop: %s (%s), y la regla siguiente lo permite", name, a.State, a.Why)
		}
		if a := nftInput(t, "drop", cond+accept).Evaluate(redis); a.State == FirewallFiltered {
			t.Errorf("%s accept: %s (%s), y puede llegar tráfico", name, a.State, a.Why)
		}
	}
	// Suricata en línea y synproxy deciden ellos: no es lo mismo que la
	// política drop.
	for _, st := range []string{`{"queue":{"num":0}}`, `{"synproxy":{"mss":1460}}`, `{"xt":{"type":"target","name":"NFQUEUE"}}`} {
		if a := nftInput(t, "drop", st).Evaluate(redis); a.State != FirewallLimited {
			t.Errorf("%s: %s (%s)", st, a.State, a.Why)
		}
	}
	for _, r := range []string{
		"-m mac --mac-source 00:11:22:33:44:55", "-m ttl --ttl-lt 5", "-f", "-o eth1", "-m limit --limit 5/sec",
		"-p tcp -m tcp ! --tcp-flags FIN,SYN,RST,ACK SYN -m conntrack --ctstate NEW", "-m conntrack --ctstate UNTRACKED",
		"-p tcp -m tcp --dport 6000:7000 -m multiport --dports 6379,8080",
	} {
		save := func(rules string) string { return "*filter\n:INPUT DROP [0:0]\n" + rules + "\nCOMMIT\n" }
		fw, _ := newLinuxFirewall(nil, save("-A INPUT "+r+" -j DROP\n-A INPUT -p tcp -m tcp --dport 6379 -j ACCEPT"), "")
		if a := fw.Evaluate(redis); a.State != FirewallOpen {
			t.Errorf("%s -j DROP: %s (%s), y la regla siguiente lo permite", r, a.State, a.Why)
		}
		fw, _ = newLinuxFirewall(nil, save("-A INPUT "+r+" -j ACCEPT"), "")
		if a := fw.Evaluate(redis); a.State == FirewallFiltered {
			t.Errorf("%s -j ACCEPT: %s (%s), y puede llegar tráfico", r, a.State, a.Why)
		}
	}
	for _, target := range []string{"NFQUEUE --queue-num 0", "SYNPROXY --sack-perm"} {
		fw, _ := newLinuxFirewall(nil, "*filter\n:INPUT DROP [0:0]\n-A INPUT -p tcp -m tcp --dport 6379 -j "+target+"\nCOMMIT\n", "")
		if a := fw.Evaluate(redis); a.State != FirewallLimited {
			t.Errorf("-j %s: %s (%s)", target, a.State, a.Why)
		}
	}
}

// Los mapas de veredictos (vmap) son una regla por elemento.
func TestNftVmap(t *testing.T) {
	v4 := []string{"0.0.0.0"}
	port := `{"payload":{"protocol":"tcp","field":"dport"}}`
	fw := nftInput(t, "drop",
		`{"vmap":{"key":{"ct":{"key":"state"}},"data":{"set":[["invalid",{"drop":null}],["established",{"accept":null}],["related",{"accept":null}]]}}}`,
		`{"vmap":{"key":{"meta":{"key":"iifname"}},"data":{"set":[["lo",{"accept":null}],["wg0",{"jump":{"target":"vpn"}}]]}}}`,
		`{"vmap":{"key":`+port+`,"data":{"set":[[25,{"drop":null}],[{"range":[6000,6400]},{"accept":null}]]}}}`,
		`{"vmap":{"key":{"concat":[{"payload":{"protocol":"ip","field":"saddr"}},`+port+`]},"data":"@pares"}}`,
		`{"match":{"op":"==","left":`+port+`,"right":25}},{"accept":null}`,
		`+{"map":{"family":"inet","table":"f","name":"pares","type":["ipv4_addr","inet_service"],"map":"verdict","elem":[[{"elem":{"val":{"concat":["10.0.0.5",3306]},"comment":"copias"}},{"accept":null}]]}}`,
		`+{"chain":{"family":"inet","table":"f","name":"vpn"}}`,
		`+{"rule":{"family":"inet","table":"f","chain":"vpn","expr":[`+match("==", port, "5432")+accept+`]}}`)
	checkCases(t, fw, []fwCase{
		{"en un rango del mapa", Port{Proto: "tcp", Port: 6379, Addresses: v4}, FirewallOpen, "", "«input #3»"},
		{"el mapa lo bloquea antes", Port{Proto: "tcp", Port: 25, Addresses: v4}, FirewallFiltered, "", "«input #3»"},
		{"mapa con nombre y dos campos", Port{Proto: "tcp", Port: 3306, Addresses: v4}, FirewallLimited, "10.0.0.5", "«input #4»"},
		{"salto a una cadena", Port{Proto: "tcp", Port: 5432, Addresses: v4}, FirewallLimited, "en la interfaz wg0", "«vpn #1»"},
		{"no está en ningún mapa", Port{Proto: "tcp", Port: 8080, Addresses: v4}, FirewallFiltered, "", "descarta por defecto"},
	})
	if fw.InboundRules != 6 {
		t.Errorf("reglas: %d, y un mapa es una sola", fw.InboundRules)
	}
	// "*" es lo que no está en el mapa, esté donde esté.
	fw = nftInput(t, "accept", `{"vmap":{"key":`+port+`,"data":{"set":[["*",{"drop":null}],[22,{"accept":null}]]}}}`)
	checkCases(t, fw, []fwCase{
		{"en el mapa", Port{Proto: "tcp", Port: 22, Addresses: v4}, FirewallOpen, "", "«input #1»"},
		{"el resto", Port{Proto: "tcp", Port: 23, Addresses: v4}, FirewallFiltered, "", "«input #1»"},
	})
	// Un mapa que se llena en marcha no se puede dar por cerrado.
	fw = nftInput(t, "drop", `{"vmap":{"key":`+port+`,"data":"@vacio"}}`)
	if a := fw.Evaluate(Port{Proto: "tcp", Port: 22, Addresses: v4}); a.State != FirewallLimited {
		t.Errorf("mapa vacío: %+v", a)
	}
}

func TestNftConditions(t *testing.T) {
	v4, v6 := []string{"0.0.0.0"}, []string{"2001:db8::1"}
	for _, c := range []struct {
		cond  string
		addrs []string
		open  bool // un permiso con esta condición, y la política drop
	}{
		{match("!=", `{"meta":{"key":"nfproto"}}`, `"ipv4"`), v4, false},
		{match("!=", `{"meta":{"key":"nfproto"}}`, `"ipv4"`), v6, true},
		{match("==", `{"meta":{"key":"protocol"}}`, `"ip6"`), v4, false},
		{match("==", `{"meta":{"key":"protocol"}}`, `"ip"`), v4, true},
		{match("!=", `{"meta":{"key":"pkttype"}}`, `"multicast"`), v4, true},
		{match("==", `{"meta":{"key":"pkttype"}}`, `{"set":["broadcast","multicast"]}`), v4, false},
		{match("!=", `{"fib":{"result":"type","flags":["daddr"]}}`, `{"set":["broadcast","multicast"]}`), v4, true},
		{match("==", `{"fib":{"result":"oif","flags":["saddr","iif"]}}`, `false`), v4, false},
		{match("!=", `{"ct":{"key":"state"}}`, `"invalid"`), v4, true},
		{match("==", `{"payload":{"protocol":"ip","field":"saddr"}}`, `{"prefix":{"addr":"0.0.0.0","len":0}}`), v4, true},
	} {
		want := FirewallFiltered
		if c.open {
			want = FirewallOpen
		}
		if a := nftInput(t, "drop", c.cond+accept).Evaluate(Port{Proto: "tcp", Port: 6379, Addresses: c.addrs}); a.State != want {
			t.Errorf("%s con %v: %s (%s), quiero %s", c.cond, c.addrs, a.State, a.Why, want)
		}
	}
}

// Lo que una subcadena acepta desde ciertos orígenes no se pierde porque
// después bloquee el resto, aunque solo vaya a ella parte del tráfico.
func TestSubchainLimitsSurvive(t *testing.T) {
	for name, save := range map[string]string{
		"salto con flags":         "-A INPUT -p tcp -m tcp --syn -j LAN",
		"tras un return a medias": "-A INPUT -i eth1 -j RETURN\n-A INPUT -j LAN",
	} {
		fw, err := newLinuxFirewall(nil, "*filter\n:INPUT DROP [0:0]\n:LAN - [0:0]\n"+save+"\n-A LAN -s 10.0.0.0/8 -j ACCEPT\n-A LAN -j DROP\nCOMMIT\n", "")
		if err != nil {
			t.Fatal(err)
		}
		checkCases(t, fw, []fwCase{{name, Port{Proto: "tcp", Port: 6379, Addresses: []string{"0.0.0.0"}}, FirewallLimited, "10.0.0.0/8", "«LAN #1»"}})
	}
	// Un goto que solo se lleva ciertos paquetes no corta la cadena.
	fw, err := newLinuxFirewall(nil, "*filter\n:INPUT DROP [0:0]\n:RAROS - [0:0]\n-A INPUT -p tcp -m tcp ! --syn -g RAROS\n-A INPUT -p tcp -m tcp --dport 6379 -j ACCEPT\n-A RAROS -j LOG\nCOMMIT\n", "")
	if err != nil {
		t.Fatal(err)
	}
	checkCases(t, fw, []fwCase{{"goto de paquetes raros", Port{Proto: "tcp", Port: 6379, Addresses: []string{"0.0.0.0"}}, FirewallOpen, "", "«INPUT #2»"}})
}

// LNX-FW-001 mira qué pasa con lo que ninguna regla menciona, no si hay un
// servicio de firewall en marcha.
func TestInputDefault(t *testing.T) {
	save := func(rules ...string) string {
		return "*filter\n:INPUT " + strings.Join(rules, "\n") + "\nCOMMIT\n"
	}
	estab := "-A INPUT -m conntrack --ctstate RELATED,ESTABLISHED -j ACCEPT"
	for name, c := range map[string]struct {
		nft          []byte
		save4, save6 string
		v6           bool
		want, why    string
	}{
		"firewalld: política accept y un rechazo al final": {nft: readTestdata(t, "nft-firewalld.json"), v6: true, want: "drop", why: "wg0"},
		"nftables.conf con política drop":                  {nft: readTestdata(t, "nft-nftables-conf.json"), v6: true, want: "drop", why: "«input #15»"},
		"ufw":                                              {save4: string(readTestdata(t, "ufw-iptables-save.txt")), want: "drop", why: "Tailscale"},
		"ufw solo en IPv4":                                 {save4: string(readTestdata(t, "ufw-iptables-save.txt")), v6: true, want: "accept", why: "IPv6"},
		"sin reglas":                                       {want: "accept", why: "no tiene reglas"},
		"reglas sin denegar el resto":                      {save4: save("ACCEPT [0:0]", estab, "-A INPUT -p tcp -m tcp --dport 22 -j ACCEPT"), want: "accept", why: "acepta por defecto"},
		"solo se deniega TCP":                              {save4: save("ACCEPT [0:0]", "-A INPUT -p tcp -j DROP"), want: "accept", why: "acepta por defecto"},
		"todo por la interfaz de salida":                   {save4: save("DROP [0:0]", "-A INPUT -i eth0 -j ACCEPT"), want: "accept", why: "eth0"},
		"todo por eth+":                                    {save4: save("DROP [0:0]", "-A INPUT -i eth+ -j ACCEPT"), want: "accept", why: "eth*"},
		"todo por la red interna":                          {save4: save("DROP [0:0]", "-A INPUT -i docker0 -j ACCEPT"), want: "drop", why: "docker0"},
		"respuestas DNS sin estado":                        {save4: save("DROP [0:0]", "-A INPUT -p udp -m udp --sport 53 -j ACCEPT"), want: "accept", why: "puerto de origen 53"},
		"IPv6 también filtrado":                            {save4: save("DROP [0:0]", estab), save6: save("DROP [0:0]", estab), v6: true, want: "drop", why: "descarta por defecto"},
	} {
		fw, err := newLinuxFirewall(c.nft, c.save4, c.save6)
		if err != nil {
			t.Fatal(err)
		}
		got, why, err := fw.inputDefault(c.v6, []string{"eth0"})
		if err != nil || got != c.want || !strings.Contains(why, c.why) {
			t.Errorf("%s: %s (%s) %v, quiero %s (…%s…)", name, got, why, err, c.want, c.why)
		}
	}
	// Todo pasa por Suricata: ni se cumple ni se incumple.
	fw, _ := newLinuxFirewall(nil, save("DROP [0:0]", "-A INPUT -j NFQUEUE --queue-num 0"), "")
	if got, _, err := fw.inputDefault(false, nil); err == nil || !strings.Contains(err.Error(), "«INPUT #1»") || fw.InputPolicy != PolicyUnknown {
		t.Errorf("NFQUEUE: %q (%s), %v", got, fw.InputPolicy, err)
	}
	if fw, _ := newLinuxFirewall(nil, "", ""); fw.InputPolicy != "" {
		t.Errorf("sin reglas no hay política: %q", fw.InputPolicy)
	}
}

func TestDefaultInterfaces(t *testing.T) {
	got := defaultInterfaces("Iface\tDestination\tGateway \tFlags\tRefCnt\tUse\tMetric\tMask\t\tMTU\tWindow\tIRTT\n" +
		"eth0\t00000000\t0102A8C0\t0003\t0\t0\t100\t00000000\t0\t0\t0\n" +
		"docker0\t000011AC\t00000000\t0001\t0\t0\t0\t0000FFFF\t0\t0\t0\n")
	if len(got) != 1 || got[0] != "eth0" {
		t.Errorf("interfaces con la ruta por defecto: %v", got)
	}
}

// Con IPv6 en la red, el firewall tiene que cerrar también IPv6. Cuenta la
// dirección de enlace local, a la que llega cualquiera de la misma red, y no
// la del propio equipo (::1).
func TestHasIPv6(t *testing.T) {
	for addr, want := range map[string]bool{"::1/128": false, "192.168.1.10/24": false, "fe80::1/64": true, "2001:db8::10/64": true} {
		ip, n, err := net.ParseCIDR(addr)
		if err != nil {
			t.Fatal(err)
		}
		if got := hasIPv6([]net.Addr{&net.IPNet{IP: ip, Mask: n.Mask}}); got != want {
			t.Errorf("%s: %v, quiero %v", addr, got, want)
		}
	}
}
