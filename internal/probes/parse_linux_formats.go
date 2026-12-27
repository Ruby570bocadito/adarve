package probes

// Parsers puros de formatos Linux. Están separados de los probes (que llevan
// build tag) para poder probarlos en cualquier plataforma.

import (
	"errors"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// --- sshd ---------------------------------------------------------------

// sshdTimeKeys son opciones de sshd cuyo valor es un tiempo ("1m30s").
var sshdTimeKeys = map[string]bool{"logingracetime": true, "clientaliveinterval": true}

// sshdAlgoKeys son listas de algoritmos que admiten los prefijos "+" (añadir
// a los de por defecto), "-" (quitar) y "^" (poner delante).
var sshdAlgoKeys = map[string]bool{
	"kexalgorithms": true, "ciphers": true, "macs": true, "hostkeyalgorithms": true,
	"pubkeyacceptedalgorithms": true, "pubkeyacceptedkeytypes": true,
	"hostbasedacceptedalgorithms": true, "casignaturealgorithms": true,
}

// parseSSHDTest interpreta la salida de "sshd -T" (clave valor, en minúsculas).
// Las claves repetidas (hostkey, listenaddress) se unen con comas.
func parseSSHDTest(out string) map[string]string {
	m := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		k, v, _ := strings.Cut(line, " ")
		k = strings.ToLower(k)
		v = strings.TrimSpace(v)
		if prev, ok := m[k]; ok {
			m[k] = prev + "," + v
		} else {
			m[k] = v
		}
	}
	return m
}

// sshdDefaultAlgos son las listas por defecto de OpenSSH, para saber qué
// queda con los prefijos sin "sshd -T". Son las mismas que las reglas.
var sshdDefaultAlgos = map[string]string{
	"ciphers":       "chacha20-poly1305@openssh.com,aes128-ctr,aes192-ctr,aes256-ctr,aes128-gcm@openssh.com,aes256-gcm@openssh.com",
	"macs":          "umac-64-etm@openssh.com,umac-128-etm@openssh.com,hmac-sha2-256-etm@openssh.com,hmac-sha2-512-etm@openssh.com,hmac-sha1-etm@openssh.com,umac-64@openssh.com,umac-128@openssh.com,hmac-sha2-256,hmac-sha2-512,hmac-sha1",
	"kexalgorithms": "sntrup761x25519-sha512@openssh.com,curve25519-sha256,curve25519-sha256@libssh.org,ecdh-sha2-nistp256,ecdh-sha2-nistp384,ecdh-sha2-nistp521,diffie-hellman-group-exchange-sha256,diffie-hellman-group16-sha512,diffie-hellman-group18-sha512,diffie-hellman-group14-sha256",
}

// sshdAliases son los nombres antiguos de una opción.
var sshdAliases = map[string]string{
	"challengeresponseauthentication": "kbdinteractiveauthentication",
	"skeyauthentication":              "kbdinteractiveauthentication",
}

// sshdBlock son las opciones de una parte de la configuración: la general
// (sin when) o la de un bloque Match.
type sshdBlock struct {
	when   string // las condiciones de Match, como están escritas
	values map[string]string
	seen   map[string]bool
}

// set anota una opción. Como en OpenSSH, gana la primera aparición.
func (b *sshdBlock) set(key, v string) {
	if alias := sshdAliases[key]; alias != "" {
		key = alias
	}
	if b.seen[key] {
		return
	}
	b.seen[key] = true
	if sshdTimeKeys[key] {
		if secs, ok := parseSSHDTime(v); ok {
			v = strconv.Itoa(secs)
		}
	}
	if sshdAlgoKeys[key] && v != "" && strings.Contains("+-^", v[:1]) {
		if def := sshdDefaultAlgos[key]; def != "" {
			v = sshdAlgos(def, v)
		} else if v[0] == '-' {
			return // sin la lista por defecto no se sabe qué queda: vale el de la regla
		} else {
			v = v[1:]
		}
	}
	b.values[key] = v
}

// sshdAlgos aplica a la lista por defecto un valor con prefijo: "+" añade, "-"
// quita (admite comodines) y "^" pone delante.
func sshdAlgos(def, v string) string {
	names := v[1:]
	if v[0] == '+' {
		return def + "," + names
	}
	var kept []string
	for _, a := range strings.Split(def, ",") {
		if !sshdPatternMatch(names, a) {
			kept = append(kept, a)
		}
	}
	if v[0] == '^' {
		return names + "," + strings.Join(kept, ",")
	}
	return strings.Join(kept, ",")
}

// sshdPatternMatch aplica una lista de patrones de OpenSSH ("*", "?", "!").
func sshdPatternMatch(list, name string) bool {
	match := false
	for _, p := range strings.Split(list, ",") {
		pat, neg := strings.CutPrefix(p, "!")
		if ok, _ := path.Match(pat, name); ok {
			if neg {
				return false
			}
			match = true
		}
	}
	return match
}

// sshdConfigReader abstrae la lectura de ficheros para poder probar.
type sshdConfigReader func(path string) (string, error)

// parseSSHDConfig interpreta sshd_config siguiendo las reglas de OpenSSH: gana
// la PRIMERA aparición de cada opción y se siguen los Include (con globs,
// relativos a /etc/ssh). Devuelve primero la parte general y después cada
// bloque Match. Si no puede leer algún fichero da error: lo que falta puede
// decir lo contrario que el resto.
func parseSSHDConfig(file string, read sshdConfigReader, glob func(string) ([]string, error)) ([]sshdBlock, error) {
	var blocks []sshdBlock
	open := func(when string) int {
		blocks = append(blocks, sshdBlock{when: when, values: map[string]string{}, seen: map[string]bool{}})
		return len(blocks) - 1
	}
	var walk func(p string, block, depth int) error
	walk = func(p string, block, depth int) error {
		text, err := read(p)
		if errors.Is(err, fs.ErrNotExist) && depth > 0 {
			return nil // a sshd no le importa que un Include no encuentre nada
		}
		if err != nil || depth > 8 {
			return err
		}
		outer := blocks[block].when // un Include dentro de un bloque Match
		for _, line := range strings.Split(text, "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			k, v := splitSSHDLine(line)
			k = strings.ToLower(k)
			args := sshdFields(v)
			switch k {
			case "match": // hasta el siguiente Match o el final del fichero
				block = open(strings.TrimSpace(outer + " " + strings.Join(args, " ")))
			case "include":
				for _, pat := range args {
					if !path.IsAbs(pat) { // rutas de sshd: siempre POSIX
						pat = path.Join("/etc/ssh", pat)
					}
					files, err := glob(pat)
					if err != nil {
						return err
					}
					for _, f := range files {
						if err := walk(f, block, depth+1); err != nil {
							return err
						}
					}
				}
			default:
				blocks[block].set(k, strings.Join(args, " "))
			}
		}
		return nil
	}
	if err := walk(file, open(""), 0); err != nil {
		return nil, err
	}
	return blocks, nil
}

// sshdFields separa los argumentos de una línea: admite comillas y un
// comentario al final, como OpenSSH.
func sshdFields(s string) []string {
	var out []string
	var cur strings.Builder
	quoted, inside := false, false
	for _, r := range s + " " {
		switch {
		case r == '"':
			quoted, inside = !quoted, true
		case !quoted && (r == ' ' || r == '\t'):
			if inside {
				out = append(out, cur.String())
				cur.Reset()
				inside = false
			}
		case r == '#' && !inside:
			return out
		default:
			cur.WriteRune(r)
			inside = true
		}
	}
	return out
}

// Alcance de un bloque Match, de menos a más.
const (
	matchNever  = iota // no se cumple nunca, o la opción no va con quien lo cumple
	matchSome          // para algunas conexiones: ciertos usuarios, direcciones…
	matchAnyone        // para cualquiera que se conecte de cierta forma
	matchAll           // para todas
)

// sshdScope dice a quién alcanza un bloque Match para una opción. Tienen que
// cumplirse todas sus condiciones, así que cuenta la más estrecha.
func sshdScope(when, key string) int {
	scope := matchAll
	f := sshdFields(when)
	for i := 0; i < len(f); i++ {
		name, list, ok := strings.Cut(f[i], "=")
		name = strings.ToLower(name)
		switch name {
		case "all":
			continue
		case "invalid-user":
			return matchNever // quien no existe no puede entrar
		}
		if !ok && i+1 < len(f) {
			i++
			list = f[i]
		}
		scope = min(scope, sshdCriterion(name, list, key))
	}
	return scope
}

func sshdCriterion(name, list, key string) int {
	var positive []string
	pats := strings.Split(list, ",")
	for _, p := range pats {
		if !strings.HasPrefix(p, "!") {
			positive = append(positive, p)
		}
	}
	has := func(p string) bool { return slices.Contains(positive, p) }
	switch {
	case name == "user" && key == "permitrootlogin": // solo va con root
		if sshdPatternMatch(list, "root") {
			return matchAll
		}
		return matchNever
	case len(positive) == 0:
		return matchNever // OpenSSH no cumple una lista solo con «!»
	case has("*") && len(positive) == len(pats):
		return matchAll
	case has("*"), has("0.0.0.0/0"), has("::/0"), name == "localport", name == "version":
		return matchAnyone // el puerto y la versión los elige quien se conecta
	}
	return matchSome
}

// sshdLookup busca una opción. Lo que diga un bloque Match que se cumple
// siempre es el valor general (when dice cuál); los demás bloques que la
// cambian son variantes, en el orden en que sshd los mira.
func sshdLookup(general map[string]string, matches []sshdBlock, key string) (value, when string, ok bool, variants []Variant) {
	value, ok = general[key]
	for _, b := range matches {
		v, set := b.values[key]
		if !set {
			continue
		}
		switch scope := sshdScope(b.when, key); scope {
		case matchNever:
		case matchAll:
			return v, "Match " + b.when, true, variants // a los siguientes no se llega
		default:
			variants = append(variants, Variant{Value: v, When: "Match " + b.when, Anyone: scope == matchAnyone})
		}
	}
	return value, "", ok, variants
}

func splitSSHDLine(line string) (string, string) {
	if i := strings.IndexAny(line, " \t="); i > 0 {
		return line[:i], strings.TrimSpace(strings.TrimLeft(line[i:], " \t="))
	}
	return line, ""
}

// parseSSHDTime convierte "90", "1m30s", "2h" a segundos.
func parseSSHDTime(s string) (int, bool) {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return 0, false
	}
	if n, err := strconv.Atoi(s); err == nil {
		return n, true
	}
	total, num := 0, ""
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			num += string(r)
		default:
			n, err := strconv.Atoi(num)
			if err != nil {
				return 0, false
			}
			mult := map[rune]int{'s': 1, 'm': 60, 'h': 3600, 'd': 86400, 'w': 604800}[r]
			if mult == 0 {
				return 0, false
			}
			total += n * mult
			num = ""
		}
	}
	if num != "" {
		n, err := strconv.Atoi(num)
		if err != nil {
			return 0, false
		}
		total += n
	}
	return total, true
}

// --- /proc/self/mountinfo ---------------------------------------------------

type mountEntry struct {
	MountPoint string
	Options    []string
	FSType     string
	Source     string
}

// parseMountinfo interpreta /proc/self/mountinfo.
func parseMountinfo(text string) []mountEntry {
	var out []mountEntry
	for _, line := range strings.Split(text, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 10 {
			continue
		}
		sep := -1
		for i := 6; i < len(fields); i++ {
			if fields[i] == "-" {
				sep = i
				break
			}
		}
		if sep < 0 || sep+2 >= len(fields) {
			continue
		}
		opts := strings.Split(fields[5], ",")
		out = append(out, mountEntry{
			MountPoint: unescapeMount(fields[4]),
			Options:    opts,
			FSType:     fields[sep+1],
			Source:     fields[sep+2],
		})
	}
	return out
}

// unescapeMount decodifica los escapes octales (\040 = espacio).
func unescapeMount(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) {
			if n, err := strconv.ParseUint(s[i+1:i+4], 8, 8); err == nil {
				b.WriteByte(byte(n))
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// findMount devuelve la última entrada montada en path (la que está encima).
func findMount(entries []mountEntry, path string) (mountEntry, bool) {
	var found mountEntry
	ok := false
	for _, e := range entries {
		if e.MountPoint == path {
			found, ok = e, true
		}
	}
	return found, ok
}

// --- modprobe.d -----------------------------------------------------------

// normModule normaliza nombres de módulo: el kernel trata "-" y "_" igual.
func normModule(s string) string { return strings.ReplaceAll(strings.TrimSpace(s), "-", "_") }

// modprobeDirectives analiza ficheros de modprobe.d y devuelve si el módulo
// está bloqueado con "install <mod> /bin/false|/bin/true" y si está en
// "blacklist".
func modprobeDirectives(texts []string, module string) (installDisabled, blacklisted bool, installCmd string) {
	mod := normModule(module)
	for _, text := range texts {
		for _, line := range strings.Split(text, "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			f := strings.Fields(line)
			if len(f) < 2 || normModule(f[1]) != mod {
				continue
			}
			switch f[0] {
			case "blacklist":
				blacklisted = true
			case "install":
				installCmd = strings.Join(f[2:], " ")
				base := ""
				if len(f) > 2 {
					base = filepath.Base(f[2])
				}
				installDisabled = base == "false" || base == "true"
			}
		}
	}
	return
}

// --- dpkg -------------------------------------------------------------------

// dpkgInstalled interpreta db:Status-Abbrev: la primera letra es lo que se ha
// pedido ("h" es un paquete retenido) y la segunda, cómo está. Los ficheros
// siguen en el equipo salvo que no esté ("n") o solo quede su configuración
// ("c"); a medio configurar ("F") también.
func dpkgInstalled(abbrev string) bool {
	return len(abbrev) >= 2 && abbrev[1] != 'n' && abbrev[1] != 'c'
}

// effectiveSysctl es el valor que aplica el kernel en una interfaz a partir
// del suyo (own) y del de conf/all, como las macros IN_DEV_* del kernel y, en
// IPv6, ipv6_accept_ra y rt6_do_redirect. ok es false si no se sabe cómo los
// combina.
func effectiveSysctl(family, name string, all, own int, forwarding bool) (v int, ok bool) {
	switch family + "/" + name {
	case "ipv4/rp_filter", "ipv4/send_redirects", "ipv4/log_martians":
		return max(all, own), true
	case "ipv4/accept_source_route":
		return min(all, own), true
	case "ipv4/accept_redirects": // un router solo las acepta si lo dicen los dos
		if forwarding {
			return min(all, own), true
		}
		return max(all, own), true
	case "ipv6/accept_redirects": // en IPv6 manda la interfaz, y un router no hace caso
		if forwarding {
			return 0, true
		}
		return own, true
	case "ipv6/accept_ra": // con 2 los acepta hasta un router
		if forwarding && own != 2 {
			return 0, true
		}
		return own, true
	}
	return 0, false
}

// aptOption busca una opción en lo que muestra «apt-config dump»: una línea
// por opción con su valor final, lo diga el fichero que lo diga. APT no
// distingue mayúsculas en los nombres.
func aptOption(dump, key string) (string, bool) {
	for _, l := range strings.Split(dump, "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(l), " "); ok && strings.EqualFold(k, key) {
			return strings.Trim(strings.TrimSuffix(v, ";"), `"`), true
		}
	}
	return "", false
}
