package surface

import (
	"encoding/json"
	"fmt"
	"net"
	"path"
	"sort"
	"strconv"
	"strings"
)

// netfilter es el cortafuegos del kernel de Linux (nftables o iptables),
// reducido a lo que decide si una conexión nueva llega a un puerto local:
// las cadenas base del gancho input y las que estas llaman. ufw y firewalld
// generan reglas de nftables o iptables, así que se evalúan igual.
type netfilter struct {
	bases  []nfBase
	chains map[string]*nfChain // clave: familia/tabla/cadena
	// uncovered son cadenas que pueden descartar tráfico antes de la
	// entrada (prerouting, ingress, tablas raw/mangle) y que no se evalúan:
	// un puerto puede aparecer accesible sin estarlo.
	uncovered []string
}

// nfBase es una cadena base del gancho input.
type nfBase struct {
	family string // inet, ip o ip6
	policy string // accept o drop
	chain  *nfChain
}

type nfChain struct {
	name  string
	rules []nfRule
	count int // reglas del firewall: una con un vmap ocupa varias en rules
}

// Restricciones de una regla que también mira inputDefault.
const (
	unknownLimit    = "con condiciones que Adarve no evalúa"
	ifaceLimit      = "en la interfaz "
	sourcePortLimit = "desde el puerto de origen "
)

type portRange struct{ lo, hi int }

// nfRule es una regla con sus condiciones ya interpretadas.
type nfRule struct {
	ref      string // cómo se nombra: su comentario o «cadena #n»
	proto    string // "" cualquiera, tcp, udp, th (tcp o udp), other
	ports    []portRange
	portsNeg bool
	family   string   // "" cualquiera, ip o ip6
	limits   []string // restricciones de origen: direcciones, interfaz, puerto de origen
	dst      string   // direcciones de destino (como en Windows, las locales)
	skip     bool     // no se aplica a una conexión nueva a un puerto local
	unknown  bool     // tiene condiciones que no se evalúan
	// some indica que la regla solo afecta a ciertos paquetes: mira los flags
	// TCP (--syn, --tcp-flags, "tcp flags & …") o tiene un límite de velocidad.
	// Un bloqueo así (anti escaneo) no impide una conexión normal; un permiso
	// sí la deja pasar (el SYN que la abre).
	some    bool
	verdict string // accept, drop, jump, goto, return o "" (sigue)
	target  string // clave de la cadena de jump/goto
}

// nfResult es el resultado de recorrer una cadena.
type nfResult struct {
	verdict    string   // accept, drop o return (llega al final)
	limits     []string // desde dónde se acepta, si solo es desde ciertos orígenes
	limitRules []string
	rule       string // la regla que aceptó o bloqueó
}

// setPolicy resume en InputPolicy qué pasa con lo que ninguna regla menciona.
// La política de las cadenas no basta: la de firewalld es aceptar, y es su
// última regla la que rechaza el resto. v6 y wan son los de inputDefault.
func (fw *Firewall) setPolicy(v6 bool, wan []string) {
	if len(fw.nf.bases) == 0 {
		return
	}
	policy, _, err := fw.inputDefault(v6, wan)
	if err != nil {
		policy = PolicyUnknown
	}
	fw.InputPolicy = policy
}

// ruleCount cuenta las reglas alcanzables desde las cadenas de entrada.
func (nf *netfilter) ruleCount() int {
	seen := map[*nfChain]bool{}
	var walk func(c *nfChain) int
	walk = func(c *nfChain) int {
		if c == nil || seen[c] {
			return 0
		}
		seen[c] = true
		n := c.count
		for _, r := range c.rules {
			if r.target != "" {
				n += walk(nf.chains[r.target])
			}
		}
		return n
	}
	n := 0
	for _, b := range nf.bases {
		n += walk(b.chain)
	}
	return n
}

// evaluate decide desde dónde llega una conexión nueva al puerto. Como en
// Windows, se peca de considerar el puerto accesible: un bloqueo con
// condiciones que no se pueden evaluar no cuenta.
func (nf *netfilter) evaluate(p Port) Access {
	if strings.EqualFold(p.Process, "docker-proxy") {
		return Access{State: FirewallOpen, Why: "Docker publica el puerto con DNAT: el tráfico no pasa por la cadena input del firewall"}
	}
	if len(nf.bases) == 0 {
		return Access{State: FirewallOpen, Why: "el firewall no tiene reglas de entrada"}
	}
	rank := map[string]int{FirewallOpen: 0, FirewallLimited: 1, FirewallFiltered: 2}
	var best *Access
	for _, fam := range portFamilies(p) {
		// En cada familia, todas las cadenas base deben aceptar: gana la
		// más restrictiva.
		var worst *Access
		for _, b := range nf.bases {
			if b.family != "inet" && b.family != fam {
				continue
			}
			res := nf.run(b.chain, p, fam, 0)
			a := res.access(b)
			if worst == nil || rank[a.State] > rank[worst.State] {
				worst = &a
			} else if a.State == FirewallLimited && worst.State == FirewallLimited {
				for _, x := range a.Limits {
					worst.Limits = appendOnce(worst.Limits, x)
				}
				for _, x := range a.Rules {
					worst.Rules = appendOnce(worst.Rules, x)
				}
			}
		}
		if worst == nil {
			worst = &Access{State: FirewallOpen, Why: "el firewall no tiene reglas de entrada para " + famName(fam)}
		}
		// Entre familias (IPv4, IPv6) gana la menos restrictiva.
		if best == nil || rank[worst.State] < rank[best.State] {
			best = worst
		}
	}
	if best.State == FirewallLimited {
		sortLimits(best.Limits)
		best.Limit = joinHuman(best.Limits)
		best.Why = limitedWhy(best.Limit, best.Rules)
	}
	return *best
}

func (res nfResult) access(b nfBase) Access {
	switch {
	case res.verdict == "accept":
		return Access{State: FirewallOpen, Why: "lo permite la regla " + res.rule, Rules: []string{res.rule}}
	case res.verdict == "return" && b.policy != "drop":
		return Access{State: FirewallOpen, Why: fmt.Sprintf("ninguna regla lo bloquea y la cadena %s acepta por defecto", b.chain.name)}
	case len(res.limits) > 0:
		return Access{State: FirewallLimited, Limits: res.limits, Rules: res.limitRules}
	case res.verdict == "drop":
		return Access{State: FirewallFiltered, Why: "lo bloquea la regla " + res.rule}
	}
	return Access{State: FirewallFiltered, Why: fmt.Sprintf("ninguna regla lo permite (la cadena %s descarta por defecto)", b.chain.name)}
}

// inputDefault dice qué hace el firewall con una conexión que ninguna regla
// menciona (drop o accept) y por qué. v6 indica si el equipo tiene IPv6 y wan
// son las interfaces por las que sale a la red. Da error si depende de
// condiciones que no se evalúan.
func (fw *Firewall) inputDefault(v6 bool, wan []string) (policy, why string, err error) {
	p := Port{Port: fw.nf.unusedPort(), Addresses: []string{"0.0.0.0"}}
	if v6 {
		p.Addresses = []string{"::"} // también IPv4: decide la familia que más deja pasar
	}
	for _, p.Proto = range []string{"udp", "tcp"} {
		a := fw.nf.evaluate(p)
		if a.State == FirewallOpen || anyoneFrom(a.Limits, wan) {
			return PolicyAccept, a.Why, nil
		}
		if containsFold(a.Limits, unknownLimit) {
			err = fmt.Errorf("el firewall deja pasar tráfico con condiciones que Adarve no evalúa (regla %s): revísalas a mano", strings.Join(a.Rules, ", "))
		}
		why = a.Why
	}
	if err != nil {
		return "", "", err
	}
	return PolicyDrop, why, nil
}

// anyoneFrom indica si alguna restricción deja pasar a cualquiera: la interfaz
// que da a la red, o un puerto de origen, que elige quien se conecta.
func anyoneFrom(limits, wan []string) bool {
	for _, l := range limits {
		if strings.HasPrefix(l, sourcePortLimit) {
			return true
		}
		names, ok := strings.CutPrefix(l, ifaceLimit)
		for _, n := range strings.Split(names, ", ") {
			for _, w := range wan {
				if match, _ := path.Match(n, w); ok && match {
					return true
				}
			}
		}
	}
	return false
}

// unusedPort es el primer puerto que no menciona ninguna regla.
func (nf *netfilter) unusedPort() int {
	used := map[int]bool{}
	for _, c := range nf.chains {
		for _, r := range c.rules {
			for _, pr := range r.ports {
				for i := max(pr.lo, 0); i <= min(pr.hi, 65535); i++ {
					used[i] = true
				}
			}
		}
	}
	for i := 1; i <= 65535; i++ {
		if !used[i] {
			return i
		}
	}
	return 1
}

func famName(f string) string {
	if f == "ip6" {
		return "IPv6"
	}
	return "IPv4"
}

// portFamilies devuelve las familias por las que llega tráfico al puerto.
// En Linux, un socket en :: también acepta IPv4 (salvo bindv6only).
func portFamilies(p Port) []string {
	var v4, v6 bool
	for _, a := range p.Addresses {
		a = strings.Trim(a, "[]")
		if i := strings.IndexByte(a, '%'); i >= 0 {
			a = a[:i]
		}
		ip := net.ParseIP(a)
		switch {
		case ip == nil:
			v4, v6 = true, true
		case ip.To4() != nil:
			v4 = true
		default:
			v6 = true
			if ip.IsUnspecified() {
				v4 = true
			}
		}
	}
	var out []string
	if v4 || !v6 {
		out = append(out, "ip")
	}
	if v6 {
		out = append(out, "ip6")
	}
	return out
}

// run recorre una cadena para una conexión nueva al puerto p.
func (nf *netfilter) run(c *nfChain, p Port, fam string, depth int) nfResult {
	var res nfResult
	if c == nil || depth > 16 {
		res.verdict = "return"
		return res
	}
	// Tras un return con condiciones, lo que sigue solo afecta a parte del
	// tráfico: sus bloqueos ya no se dan por seguros.
	partial := false
	for i := range c.rules {
		r := &c.rules[i]
		if !r.applies(p, fam) {
			continue
		}
		labels := r.labels()
		restricted := len(labels) > 0
		switch r.verdict {
		case "accept":
			if !restricted {
				res.verdict, res.rule = "accept", r.ref
				return res
			}
			res.addLimits(labels, r.ref)
		case "drop":
			if restricted || partial || r.some {
				continue
			}
			res.verdict, res.rule = "drop", r.ref
			return res
		case "jump", "goto":
			sub := nf.run(nf.chains[r.target], p, fam, depth+1)
			if sub.verdict == "accept" {
				if !restricted {
					return sub
				}
				res.addLimits(labels, sub.rule)
			} else {
				// Lo que la subcadena solo acepta desde ciertos orígenes cuenta
				// siempre, y es más concreto que las condiciones del salto.
				for _, x := range sub.limits {
					res.limits = appendOnce(res.limits, x)
				}
				for _, x := range sub.limitRules {
					res.limitRules = appendOnce(res.limitRules, x)
				}
			}
			switch {
			case restricted || r.some:
				// Solo va parte del tráfico (una interfaz, ciertos paquetes): lo
				// que la subcadena bloquee no es todo. Con goto, esa parte ya no
				// vuelve a esta cadena.
				partial = partial || r.verdict == "goto"
			case sub.verdict == "drop" && !partial:
				res.verdict, res.rule = "drop", sub.rule
				return res
			case r.verdict == "goto":
				res.verdict = "return"
				return res
			}
		case "return":
			if restricted || r.some {
				partial = true
				continue
			}
			res.verdict = "return"
			return res
		}
	}
	res.verdict = "return"
	return res
}

func (res *nfResult) addLimits(labels []string, rule string) {
	for _, x := range labels {
		res.limits = appendOnce(res.limits, x)
	}
	res.limitRules = appendOnce(res.limitRules, rule)
}

// applies indica si la regla puede aplicarse a una conexión nueva al puerto.
func (r *nfRule) applies(p Port, fam string) bool {
	if r.skip || (r.family != "" && r.family != fam) {
		return false
	}
	switch r.proto {
	case "", "th":
	case "tcp", "udp":
		if r.proto != p.Proto {
			return false
		}
	default:
		return false
	}
	if r.ports != nil {
		in := false
		for _, pr := range r.ports {
			if p.Port >= pr.lo && p.Port <= pr.hi {
				in = true
				break
			}
		}
		if in == r.portsNeg {
			return false
		}
	}
	if r.dst != "" {
		// Una regla limitada a ciertas direcciones de destino no cubre un
		// puerto que solo escucha en otras.
		if specific := specificAddrs(p.Addresses); len(specific) > 0 && !parseAddrs(r.dst).containsAny(specific) {
			return false
		}
	}
	return true
}

// from limita la regla a esos orígenes (0.0.0.0/0 y ::/0 son cualquiera).
func (r *nfRule) from(addrs []string) {
	if !containsFold(addrs, "0.0.0.0/0") && !containsFold(addrs, "::/0") {
		r.limits = append(r.limits, parseAddrs(strings.Join(addrs, ",")).describe(false)...)
	}
}

// ctState aplica una condición sobre el estado de la conexión. La que llega a
// un puerto es nueva, así que las demás reglas no van con ella.
func (r *nfRule) ctState(states []string, pos bool) {
	switch isNew := containsFold(states, "new"); {
	case isNew == pos:
	case pos && containsFold(states, "untracked"):
		r.unknown = true // solo si una regla notrack la deja sin seguimiento
	default:
		r.skip = true
	}
}

// labels devuelve las restricciones de la regla (vacío si no tiene).
func (r *nfRule) labels() []string {
	out := append([]string(nil), r.limits...)
	if r.dst != "" {
		out = append(out, parseAddrs(r.dst).describe(true)...)
	}
	if r.unknown {
		out = append(out, unknownLimit)
	}
	return out
}

// ifaceLabel nombra una interfaz de red como restricción.
func ifaceLabel(names []string) string {
	var out []string
	for _, n := range names {
		if strings.HasPrefix(n, "tailscale") {
			return "Tailscale"
		}
		out = append(out, n)
	}
	return ifaceLimit + strings.Join(out, ", ")
}

// ---- nftables (nft -j list ruleset) -----------------------------------------

// parseNftJSON interpreta la salida de "nft -j list ruleset". skipTables
// excluye tablas (familia/nombre) que se leen mejor con iptables-save.
func parseNftJSON(data []byte, skipTables map[string]bool) (*netfilter, error) {
	var doc struct {
		Nftables []map[string]json.RawMessage `json:"nftables"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("salida de nft no válida: %w", err)
	}
	type chainObj struct {
		Family, Table, Name, Hook, Type, Policy string
	}
	type ruleObj struct {
		Family, Table, Chain, Comment string
		Handle                        int
		Expr                          []map[string]json.RawMessage
	}
	type setObj struct {
		Family, Table, Name string
		Elem                []json.RawMessage
	}
	nf := &netfilter{chains: map[string]*nfChain{}}
	sets := map[string][]string{}
	maps := map[string][]json.RawMessage{}
	var chains []chainObj
	var rules []ruleObj
	for _, item := range doc.Nftables {
		for kind, raw := range item {
			switch kind {
			case "chain":
				var c chainObj
				if json.Unmarshal(raw, &c) == nil {
					chains = append(chains, c)
				}
			case "rule":
				var r ruleObj
				if json.Unmarshal(raw, &r) == nil {
					rules = append(rules, r)
				}
			case "set", "map":
				var s setObj
				if json.Unmarshal(raw, &s) != nil {
					continue
				}
				k := s.Family + "/" + s.Table + "/" + s.Name
				if kind == "map" {
					maps[k] = s.Elem
				} else if all, err := json.Marshal(s.Elem); err == nil {
					sets[k] = nftValues(all)
				}
			}
		}
	}
	key := func(fam, table, name string) string { return fam + "/" + table + "/" + name }
	pre := map[string]bool{} // cadenas de prerouting/ingress → política drop
	for _, c := range chains {
		if skipTables[c.Family+"/"+c.Table] {
			continue
		}
		ch := &nfChain{name: c.Name}
		nf.chains[key(c.Family, c.Table, c.Name)] = ch
		if c.Hook == "input" && (c.Type == "" || c.Type == "filter") && (c.Family == "inet" || c.Family == "ip" || c.Family == "ip6") {
			pol := "accept"
			if c.Policy == "drop" {
				pol = "drop"
			}
			nf.bases = append(nf.bases, nfBase{family: c.Family, policy: pol, chain: ch})
		}
		if (c.Hook == "prerouting" || c.Hook == "ingress") && (c.Type == "" || c.Type == "filter") {
			pre[key(c.Family, c.Table, c.Name)] = c.Policy == "drop"
		}
	}
	for _, r := range rules {
		ch := nf.chains[key(r.Family, r.Table, r.Chain)]
		if ch == nil {
			continue
		}
		ch.count++
		rule := nfRule{ref: fmt.Sprintf("«%s #%d»", r.Chain, ch.count)}
		if r.Comment != "" {
			rule.ref = "«" + r.Comment + "»"
		}
		set := func(name string) []string { return sets[key(r.Family, r.Table, name)] }
		var split []nfRule
		for _, e := range r.Expr {
			if raw, ok := e["vmap"]; ok {
				split = nftVmap(rule, raw, set, func(name string) []json.RawMessage { return maps[key(r.Family, r.Table, name)] })
			} else {
				nftExpr(&rule, e, set)
			}
		}
		if split == nil {
			split = []nfRule{rule}
		}
		for _, one := range split {
			if one.target != "" {
				one.target = key(r.Family, r.Table, one.target)
			}
			if r.Family == "ip" || r.Family == "ip6" {
				one.family = firstNonEmpty(one.family, r.Family)
			}
			ch.rules = append(ch.rules, one)
		}
	}
	// Cadenas anteriores a la entrada que descartan tráfico: no se evalúan
	// (las antisuplantación no cuentan: no afectan a una conexión normal).
	for k, drop := range pre {
		for _, r := range nf.chains[k].rules {
			drop = drop || (r.verdict == "drop" && !r.skip)
		}
		if drop {
			nf.uncovered = appendOnce(nf.uncovered, "nft "+k)
		}
	}
	sort.Strings(nf.uncovered)
	return nf, nil
}

// nftExpr incorpora a la regla una expresión de nft. Lo que no se reconoce no
// se ignora: deja la regla con condiciones sin evaluar, y así ni un bloqueo
// cierra el puerto ni un permiso se pierde.
func nftExpr(r *nfRule, e map[string]json.RawMessage, set func(string) []string) {
	for kind, raw := range e {
		switch kind {
		case "accept", "drop", "return":
			r.verdict = kind
		case "reject":
			r.verdict = "drop"
		case "jump", "goto":
			var t struct{ Target string }
			if json.Unmarshal(raw, &t) == nil {
				r.verdict, r.target = kind, t.Target
			}
		case "continue", "counter", "log", "notrack", "mangle", "last", "flow", "secmark", "dup",
			"ct helper", "ct timeout", "ct expectation":
			// Sin efecto en la decisión.
		case "limit", "quota", "ct count", "set", "map", "meter":
			r.some = true // con un límite, solo llega al veredicto parte del tráfico
		case "match":
			var m struct {
				Op    string
				Left  map[string]json.RawMessage
				Right json.RawMessage
			}
			if json.Unmarshal(raw, &m) != nil || !nftMatch(r, m.Op, m.Left, m.Right, set) {
				r.unknown = true
			}
		case "xt":
			// Extensión de iptables: nft da su nombre, pero no los argumentos.
			var x struct{ Type, Name string }
			_ = json.Unmarshal(raw, &x)
			switch {
			case x.Name == "comment" || iptNoEffect[x.Name]:
			case x.Name == "REJECT":
				r.verdict = "drop"
			case x.Name == "icmp" || x.Name == "icmp6":
				r.proto = "other"
			case x.Name == "limit":
				r.some = true
			case x.Type == "match":
				r.unknown = true
			default:
				r.decidesAlone()
			}
		default:
			r.decidesAlone()
		}
	}
}

// decidesAlone marca una regla que pasa la conexión a quien decide fuera del
// firewall (queue, synproxy…) o que no se conoce: no se puede dar por cerrada.
func (r *nfRule) decidesAlone() {
	r.unknown = true
	if r.verdict == "" {
		r.verdict = "accept"
	}
}

// nftVmap reparte una regla con un mapa de veredictos ("tcp dport vmap { 22 :
// accept, 25 : drop }") en una por elemento.
func nftVmap(r nfRule, raw json.RawMessage, set func(string) []string, elems func(string) []json.RawMessage) []nfRule {
	var m struct {
		Key  map[string]json.RawMessage
		Data json.RawMessage
	}
	_ = json.Unmarshal(raw, &m)
	var inline struct{ Set []json.RawMessage }
	var name string
	if json.Unmarshal(m.Data, &name) == nil {
		inline.Set = elems(strings.TrimPrefix(name, "@"))
	} else {
		_ = json.Unmarshal(m.Data, &inline)
	}
	var out, rest []nfRule
	for _, el := range inline.Set {
		var pair [2]json.RawMessage
		var verdict map[string]json.RawMessage
		one := r
		one.limits = append([]string(nil), r.limits...)
		if json.Unmarshal(el, &pair) != nil || json.Unmarshal(pair[1], &verdict) != nil {
			one.decidesAlone()
			out = append(out, one)
			continue
		}
		var wrapped struct{ Elem struct{ Val json.RawMessage } } // con caducidad o contador
		if json.Unmarshal(pair[0], &wrapped) == nil && wrapped.Elem.Val != nil {
			pair[0] = wrapped.Elem.Val
		}
		nftExpr(&one, verdict, set)
		if string(pair[0]) == `"*"` { // lo que no está en el mapa
			rest = append(rest, one)
			continue
		}
		one.unknown = !nftMatch(&one, "==", m.Key, pair[0], set) || one.unknown
		out = append(out, one)
	}
	if len(inline.Set) == 0 { // vacío (se llena en marcha) o ilegible
		r.decidesAlone()
		return []nfRule{r}
	}
	return append(out, rest...)
}

// nftMatch aplica a la regla una condición de nft. Devuelve false si no la
// entiende del todo: solo vale lo que se reconoce aquí.
func nftMatch(r *nfRule, op string, left map[string]json.RawMessage, right json.RawMessage, set func(string) []string) bool {
	pos := op == "==" || op == "in" || op == ""
	vals := nftValues(right)
	named := len(vals) == 1 && strings.HasPrefix(vals[0], "@")
	if named {
		if v := set(vals[0][1:]); len(v) > 0 {
			vals, named = v, false
		}
	}
	for kind, raw := range left {
		var k struct {
			Protocol, Field string   // payload
			Key             string   // meta, ct
			Result          string   // fib
			Flags           []string // fib
		}
		_ = json.Unmarshal(raw, &k)
		switch kind {
		case "payload":
			return nftPayload(r, k.Protocol, k.Field, op, pos, vals, named)
		case "concat":
			// "ip saddr . tcp dport": cada parte del valor, con la suya.
			var keys []map[string]json.RawMessage
			var val struct{ Concat []json.RawMessage }
			if !pos || json.Unmarshal(raw, &keys) != nil || json.Unmarshal(right, &val) != nil || len(keys) != len(val.Concat) {
				return false
			}
			ok := true
			for i := range keys {
				ok = nftMatch(r, op, keys[i], val.Concat[i], set) && ok
			}
			return ok
		case "&":
			// "tcp flags & (fin | syn) == syn": solo ciertos paquetes (ver some).
			var args []json.RawMessage
			var first struct {
				Payload struct{ Protocol, Field string }
			}
			if json.Unmarshal(raw, &args) != nil || len(args) == 0 || json.Unmarshal(args[0], &first) != nil ||
				first.Payload.Protocol != "tcp" || first.Payload.Field != "flags" {
				return false
			}
			return nftPayload(r, "tcp", "flags", op, pos, vals, named)
		case "meta":
			switch k.Key {
			case "iifname", "iif":
				if len(vals) == 1 && vals[0] == "lo" {
					r.skip = r.skip || pos // "!= lo" es todo lo que llega de la red
					return true
				}
				if pos && len(vals) > 0 {
					r.limits = append(r.limits, ifaceLabel(vals))
					return true
				}
			case "l4proto":
				if pos && !named && len(vals) > 0 {
					setProto(r, vals)
					return true
				}
			case "nfproto", "protocol":
				v4, v6 := only(vals, "ipv4", "ip"), only(vals, "ipv6", "ip6")
				switch {
				case v4 && pos, v6 && !pos:
					r.family = "ip"
					return true
				case v6 && pos, v4 && !pos:
					r.family = "ip6"
					return true
				}
			case "pkttype":
				if only(vals, "host", "broadcast", "multicast", "other") {
					r.skip = r.skip || containsFold(vals, "host") != pos // difusión: no es una conexión
					return true
				}
			}
		case "ct":
			switch {
			case k.Key == "state" && only(vals, "new", "established", "related", "invalid", "untracked"):
				r.ctState(vals, pos)
				return true
			case k.Key == "status" && pos && containsFold(vals, "dnat"):
				r.skip = true // solo tráfico redirigido (DNAT)
				return true
			}
		case "fib":
			switch {
			case k.Result == "type" && containsFold(k.Flags, "daddr") && !named && len(vals) > 0:
				r.skip = r.skip || containsFold(vals, "local") != pos // difusión o multidifusión
				return true
			case k.Result != "type" && op == "==" && (string(right) == "false" || string(right) == "0"):
				r.skip = true // antisuplantación: solo lo que llega por una interfaz que no le toca
				return true
			}
		}
	}
	return false
}

// only indica si hay valores y todos son de los conocidos.
func only(vals []string, known ...string) bool {
	for _, v := range vals {
		if !containsFold(known, v) {
			return false
		}
	}
	return len(vals) > 0
}

func nftPayload(r *nfRule, proto, field, op string, pos bool, vals []string, named bool) bool {
	transport := proto == "tcp" || proto == "udp" || proto == "th"
	ip := proto == "ip" || proto == "ip6"
	if transport {
		mergeProto(r, proto)
	}
	if ip {
		r.family = proto
	}
	switch {
	case transport && field == "dport":
		ports, ok := parsePorts(vals, op)
		if !ok || r.ports != nil { // con dos condiciones sobre el puerto, solo se mira la primera
			return false
		}
		r.ports, r.portsNeg = ports, op == "!="
		return true
	case transport && field == "sport" && pos && len(vals) > 0:
		r.limits = append(r.limits, sourcePortLimit+strings.Join(vals, ", "))
		return true
	case proto == "tcp" && field == "flags":
		r.some = true
		return true
	case ip && field == "saddr" && pos && len(vals) > 0:
		r.from(vals)
		return true
	case ip && field == "daddr" && pos && len(vals) > 0:
		r.dst = strings.Join(vals, ",")
		return true
	case ip && (field == "protocol" || field == "nexthdr") && pos && !named && len(vals) > 0:
		setProto(r, vals)
		return true
	case proto == "icmp" || proto == "icmpv6" || proto == "sctp" || proto == "esp" || proto == "ah":
		r.proto = "other"
		return true
	}
	return false
}

// setProto aplica "meta l4proto" o "ip protocol" con uno o varios valores.
func setProto(r *nfRule, vals []string) {
	tcp, udp := containsFold(vals, "tcp") || containsFold(vals, "6"), containsFold(vals, "udp") || containsFold(vals, "17")
	switch {
	case tcp && udp:
		mergeProto(r, "th")
	case tcp:
		mergeProto(r, "tcp")
	case udp:
		mergeProto(r, "udp")
	default:
		r.proto = "other"
	}
}

func mergeProto(r *nfRule, p string) {
	switch {
	case r.proto == "other":
	case r.proto == "" || r.proto == "th":
		r.proto = p
	case p != "th" && p != r.proto:
		r.proto = "other" // tcp y udp a la vez: imposible
	}
}

// parsePorts interpreta puertos sueltos, rangos ("8000-8010") y
// comparaciones (">= 1024").
func parsePorts(vals []string, op string) ([]portRange, bool) {
	var out []portRange
	for _, v := range vals {
		lo, hi, isRange := strings.Cut(v, "-")
		a, err1 := strconv.Atoi(strings.TrimSpace(lo))
		b := a
		var err2 error
		if isRange {
			b, err2 = strconv.Atoi(strings.TrimSpace(hi))
		}
		if err1 != nil || err2 != nil {
			return nil, false
		}
		out = append(out, portRange{a, b})
	}
	if len(out) != 1 {
		return out, len(out) > 0
	}
	switch op {
	case ">=":
		out[0].hi = 65535
	case ">":
		out[0] = portRange{out[0].lo + 1, 65535}
	case "<=":
		out[0].lo = 0
	case "<":
		out[0] = portRange{0, out[0].hi - 1}
	}
	return out, true
}

// nftValues convierte un valor de nft JSON en texto: números, cadenas,
// conjuntos, rangos y prefijos. Vacío si alguna parte no se entiende: con el
// resto se daría por cerrado lo que falta.
func nftValues(raw json.RawMessage) []string {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return nil
	}
	return flatten(v)
}

func flatten(v any) []string {
	switch x := v.(type) {
	case float64:
		return []string{strconv.Itoa(int(x))}
	case string:
		return []string{x}
	case []any:
		var out []string
		for _, e := range x {
			v := flatten(e)
			if len(v) == 0 {
				return nil
			}
			out = append(out, v...)
		}
		return out
	case map[string]any:
		switch {
		case x["set"] != nil:
			return flatten(x["set"])
		case x["prefix"] != nil:
			if p, ok := x["prefix"].(map[string]any); ok {
				addr, n := flatten(p["addr"]), flatten(p["len"])
				if len(addr) == 1 && len(n) == 1 {
					return []string{addr[0] + "/" + n[0]}
				}
			}
		case x["range"] != nil:
			if r := flatten(x["range"]); len(r) == 2 {
				return []string{r[0] + "-" + r[1]}
			}
		case x["elem"] != nil:
			if el, ok := x["elem"].(map[string]any); ok {
				return flatten(el["val"])
			}
		}
	}
	return nil
}

// ---- iptables-save -----------------------------------------------------------

// parseIptablesSave añade al cortafuegos la tabla filter de la salida de
// iptables-save (family "ip") o ip6tables-save ("ip6").
func (nf *netfilter) parseIptablesSave(text, family string) {
	inFilter := false
	table := ""
	policies := map[string]string{}
	key := func(name string) string { return family + "/iptables/" + name }
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "*"):
			table = strings.TrimPrefix(line, "*")
			inFilter = table == "filter"
		case (table == "raw" || table == "mangle") && (strings.HasPrefix(line, ":PREROUTING DROP") ||
			strings.HasPrefix(line, "-A PREROUTING ") && strings.Contains(line, " -j DROP")):
			// Descartes antes de la entrada que no se evalúan.
			nf.uncovered = appendOnce(nf.uncovered, family+"tables "+table+" PREROUTING")
		case !inFilter || line == "" || strings.HasPrefix(line, "#"):
		case line == "COMMIT":
			inFilter, table = false, ""
		case strings.HasPrefix(line, ":"):
			f := strings.Fields(line[1:])
			if len(f) >= 2 {
				nf.chains[key(f[0])] = &nfChain{name: f[0]}
				policies[f[0]] = strings.ToLower(f[1])
			}
		case strings.HasPrefix(line, "-A "):
			args := splitArgs(line[3:])
			if len(args) == 0 {
				continue
			}
			ch := nf.chains[key(args[0])]
			if ch == nil {
				continue
			}
			ch.count++
			r := iptRule(args[1:], family)
			if r.ref == "" {
				r.ref = fmt.Sprintf("«%s #%d»", args[0], ch.count)
			}
			if r.target != "" {
				r.target = key(r.target)
				if nf.chains[r.target] == nil { // una extensión (NFQUEUE, SYNPROXY…), no una cadena
					r.verdict, r.target = "", ""
					r.decidesAlone()
				}
			}
			ch.rules = append(ch.rules, r)
		}
	}
	if c := nf.chains[key("INPUT")]; c != nil {
		pol := "accept"
		if policies["INPUT"] == "drop" {
			pol = "drop"
		}
		nf.bases = append(nf.bases, nfBase{family: family, policy: pol, chain: c})
	}
}

// iptNoEffect son las acciones de iptables que no deciden: la conexión sigue
// con la regla siguiente.
var iptNoEffect = map[string]bool{
	"LOG": true, "NFLOG": true, "ULOG": true, "AUDIT": true, "TRACE": true, "TEE": true, "SET": true,
	"MARK": true, "CONNMARK": true, "SECMARK": true, "CONNSECMARK": true, "CT": true, "NOTRACK": true,
	"CLASSIFY": true, "DSCP": true, "TOS": true, "TCPMSS": true,
}

// iptRule interpreta las opciones de una regla de iptables. Las que no se
// reconocen dejan la regla con condiciones sin evaluar.
func iptRule(args []string, family string) nfRule {
	r := nfRule{family: family}
	neg := false
	next := func(i *int) string {
		if *i+1 < len(args) {
			*i++
			return args[*i]
		}
		return ""
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "!" {
			neg = true
			continue
		}
		switch a {
		case "-p", "--protocol":
			v := strings.ToLower(next(&i))
			switch {
			case neg:
				r.unknown = true
			case v == "all" || v == "0":
			default:
				setProto(&r, []string{v})
			}
		case "-s", "--source", "--src-range":
			v := next(&i)
			if neg {
				r.unknown = true
			} else {
				r.from([]string{v})
			}
		case "-d", "--destination", "--dst-range":
			v := next(&i)
			if neg {
				r.unknown = true
			} else {
				r.dst = v
			}
		case "-i", "--in-interface":
			v := strings.Replace(next(&i), "+", "*", 1) // eth+ son todas las que empiezan así
			switch {
			case neg && v == "lo":
			case neg:
				r.unknown = true
			case v == "lo":
				r.skip = true
			default:
				r.limits = append(r.limits, ifaceLabel([]string{v}))
			}
		case "--log-prefix", "--log-level", "--reject-with", "--limit-burst",
			"--icmp-type", "--icmpv6-type", "--mask", "--name", "--seconds", "--hitcount":
			next(&i)
		case "--limit":
			next(&i)
			r.some = true
		case "--tcp-flags":
			next(&i)
			next(&i)
			r.some = true
		case "-m", "--match":
			switch m := next(&i); m {
			case "tcp", "udp", "comment", "limit", "multiport", "conntrack", "state", "addrtype", "iprange", "icmp", "icmp6":
			case "set":
				// Los nombres del ipset van en --match-set.
			default:
				r.unknown = true // recent, mark, owner…
			}
		case "--dport", "--destination-port", "--dports", "--destination-ports", "--ports":
			v := strings.ReplaceAll(next(&i), ":", "-")
			ports, ok := parsePorts(strings.Split(v, ","), "")
			if !ok || r.ports != nil {
				r.unknown = true
			} else {
				r.ports, r.portsNeg = ports, neg
			}
		case "--sport", "--source-port", "--sports", "--source-ports":
			v := next(&i)
			if neg {
				r.unknown = true
			} else {
				r.limits = append(r.limits, sourcePortLimit+strings.ReplaceAll(v, ":", "-"))
			}
		case "--ctstate", "--state":
			r.ctState(strings.Split(next(&i), ","), !neg)
		case "--dst-type":
			v := strings.ToUpper(next(&i))
			switch {
			case neg:
				r.unknown = true
			case strings.Contains(v, "LOCAL"):
			default:
				r.skip = true // difusión o multidifusión
			}
		case "--syn":
			r.some = true
		case "--src-type", "--set", "--update", "--rcheck", "--remove", "--rsource", "--rdest", "--limit-iface-in":
			if a == "--src-type" {
				next(&i)
				r.unknown = true
			}
		case "--match-set":
			name := next(&i)
			dir := next(&i)
			if neg || !strings.Contains(dir, "src") {
				r.unknown = true
			} else {
				r.limits = append(r.limits, "las direcciones del ipset "+name)
			}
		case "--comment":
			if c := strings.Trim(next(&i), `"'\`); c != "" {
				r.ref = "«" + c + "»"
			}
		case "-j", "--jump", "-g", "--goto":
			switch t := next(&i); {
			case t == "ACCEPT":
				r.verdict = "accept"
			case t == "DROP" || t == "REJECT":
				r.verdict = "drop"
			case t == "RETURN":
				r.verdict = "return"
			case iptNoEffect[t]:
			default:
				r.verdict, r.target = "jump", t
				if a == "-g" || a == "--goto" {
					r.verdict = "goto"
				}
			}
		default:
			if strings.HasPrefix(a, "-") {
				r.unknown = true
			}
		}
		neg = false
	}
	return r
}

// splitArgs separa los argumentos de una línea de iptables-save respetando
// las comillas de los comentarios.
func splitArgs(s string) []string {
	var out []string
	var cur strings.Builder
	quote := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '\\' && i+1 < len(s) && quote:
			i++
			cur.WriteByte(s[i])
		case c == '"':
			quote = !quote
		case c == ' ' && !quote:
			if cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteByte(c)
		}
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

// iptablesManagedTables devuelve las tablas de nftables que gestiona
// iptables-nft (las mismas que muestra iptables-save, con más detalle).
func iptablesManagedTables(save4, save6 string) map[string]bool {
	out := map[string]bool{}
	for fam, save := range map[string]string{"ip": save4, "ip6": save6} {
		if !strings.Contains(firstLine(save), "nf_tables") {
			continue
		}
		for _, line := range strings.Split(save, "\n") {
			if strings.HasPrefix(line, "*") {
				out[fam+"/"+strings.TrimPrefix(strings.TrimSpace(line), "*")] = true
			}
		}
	}
	return out
}

func firstLine(s string) string {
	for _, l := range strings.Split(s, "\n") {
		if strings.HasPrefix(l, "#") {
			return l
		}
	}
	return ""
}

// ParseLinuxFirewall evalúa un firewall de Linux a partir de la salida de
// "nft -j list ruleset" y de iptables-save (IPv4 e IPv6), como los
// colectores, pero con datos ya guardados: lo usan las herramientas que no
// leen el sistema (scripts/demo).
func ParseLinuxFirewall(nft []byte, save4, save6 string) (*Firewall, error) {
	return newLinuxFirewall(nft, save4, save6)
}

// newLinuxFirewall une nftables e iptables en la vista del firewall.
func newLinuxFirewall(nft []byte, save4, save6 string) (*Firewall, error) {
	nf := &netfilter{chains: map[string]*nfChain{}}
	var sources []string
	if len(nft) > 0 {
		parsed, err := parseNftJSON(nft, iptablesManagedTables(save4, save6))
		if err != nil {
			return nil, err
		}
		nf = parsed
		if len(nf.bases) > 0 {
			sources = append(sources, "nftables")
		}
	}
	before := len(nf.bases)
	if save4 != "" {
		nf.parseIptablesSave(save4, "ip")
	}
	if save6 != "" {
		nf.parseIptablesSave(save6, "ip6")
	}
	if len(nf.bases) > before {
		sources = append(sources, "iptables")
	}
	sort.SliceStable(nf.bases, func(i, j int) bool { return nf.bases[i].family < nf.bases[j].family })
	src := strings.Join(sources, "+")
	if src == "" {
		src = "nftables"
	}
	fw := &Firewall{Profiles: []FirewallProfile{}, Source: src, InboundRules: nf.ruleCount(), nf: nf}
	fw.setPolicy(false, nil)
	return fw, nil
}
