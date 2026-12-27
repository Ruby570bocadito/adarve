package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/Ruby570bocadito/adarve/internal/probes"
	"github.com/Ruby570bocadito/adarve/pkg/rule"
)

// machine es el equipo ficticio: lo que respondería cada probe. Sustituye a
// los probes de verdad, así que la demostración no lee el sistema en el que
// se ejecuta, pero las reglas las evalúa el motor de verdad: textos,
// evidencias y puntuación son los de un equipo real en ese estado.
type machine struct {
	mu     sync.RWMutex
	obs    map[string]probes.Observation
	denied map[string]string
	na     map[string]string
	// delay es lo que tarda cada lectura, para ver avanzar una ronda.
	delay time.Duration
}

// missing es el valor de algo que no existe en el equipo.
type missing struct{}

// fakeProbe responde por un probe de verdad.
type fakeProbe struct {
	name, field string
	m           *machine
}

func (p fakeProbe) Name() string         { return p.name }
func (p fakeProbe) DefaultField() string { return p.field }

func (p fakeProbe) Collect(ctx context.Context, params probes.Params) (probes.Observation, error) {
	p.m.mu.RLock()
	defer p.m.mu.RUnlock()
	if p.m.delay > 0 {
		select {
		case <-time.After(p.m.delay):
		case <-ctx.Done():
			return probes.Observation{}, ctx.Err()
		}
	}
	key := obsKey(p.name, params)
	if why := p.m.na[key]; why != "" {
		return probes.Observation{}, probes.NotApplicable("%s", why)
	}
	if why := p.m.denied[key]; why != "" {
		return probes.Observation{}, probes.NeedsPrivilege("%s", why)
	}
	o, ok := p.m.obs[key]
	if !ok {
		o = probes.Observation{Source: source(p.name, params)}
	}
	return o, nil
}

var defaultFields = map[string]string{"sysctl": "value", "file": "mode", "sshd": "value", "kmod": "loaded", "systemd": "enabled",
	"mount": "options", "package": "installed", "sudoers": "grants", "accounts": "login", "apt_config": "value", "firewall": "input", "registry": "value", "secpol": "value", "auditpol": "value", "service": "start_type",
	"ps": "value", "file_content": "value", "file_regex": "count", "file_kv": "value"}

// install pone los probes del equipo ficticio en el lugar de todos los de
// verdad, también los de la plataforma en la que se ejecuta.
func (m *machine) install() error {
	for name := range probes.Known {
		if defaultFields[name] == "" {
			return fmt.Errorf("la demostración no conoce el probe %s", name)
		}
		probes.Register(fakeProbe{name, defaultFields[name], m})
	}
	return nil
}

func obsKey(probe string, params map[string]any) string {
	b, _ := json.Marshal(params) // las claves salen ordenadas
	return probe + string(b)
}

// source es de dónde dice el probe de verdad que ha leído el dato.
func source(probe string, p probes.Params) string {
	switch probe {
	case "sysctl":
		return "sysctl " + p.String("key")
	case "sshd":
		return "sshd -T → " + p.String("key")
	case "kmod":
		return "módulo " + p.String("name")
	case "systemd":
		return "systemctl " + p.String("unit")
	case "mount":
		return "mountinfo " + p.String("path")
	case "package":
		return "paquete " + strings.Join(p.Strings("name"), ", ")
	case "sudoers":
		return "/etc/sudoers, /etc/sudoers.d/90-deploy"
	case "accounts":
		return "/etc/passwd"
	case "apt_config":
		return "apt-config " + p.String("key")
	case "firewall":
		return "iptables"
	case "registry":
		return p.String("path") + `\` + p.String("name")
	case "secpol":
		return "secedit [" + p.String("section") + "] " + p.String("key")
	case "auditpol":
		return "auditpol {" + p.String("guid") + "}"
	case "service":
		return "servicio " + p.String("name")
	case "ps":
		return "PowerShell " + p.String("query")
	}
	return strings.Join(p.Strings("path"), ", ")
}

// set deja el equipo como dice el escenario: las reglas de fails incumplidas
// y el resto, cumplidas.
func (m *machine) set(sc *scenario, rules []*rule.Rule, fails map[string]bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.obs, m.denied, m.na = map[string]probes.Observation{}, map[string]string{}, map[string]string{}
	// Primero lo que se cumple: si dos reglas miran lo mismo, manda la que
	// falla.
	for _, pass := range []bool{true, false} {
		for _, r := range rules {
			if fails[r.ID] == pass {
				continue
			}
			given := sc.state[r.ID]
			if pass {
				given = sc.fine[r.ID]
			}
			for i, c := range leaves(r.Check, sc.host.Tags) {
				key := obsKey(c.Probe, c.Params)
				if why := sc.na[r.ID]; why != "" {
					m.na[key] = why
					continue
				}
				if sc.denied != nil {
					if why := sc.denied(r.ID, c); why != "" {
						m.denied[key] = why
						continue
					}
				}
				var v any
				switch {
				case i < len(given):
					v = given[i]
				case pass:
					v = good(c)
				default:
					v = bad(c)
				}
				m.put(key, c, v)
			}
		}
	}
}

func (m *machine) put(key string, c rule.Check, v any) {
	field := c.Field
	if field == "" {
		field = defaultFields[c.Probe]
	}
	o := m.obs[key]
	o.Source = source(c.Probe, c.Params)
	if _, none := v.(missing); none {
		if o.Fields == nil {
			m.obs[key] = o
		}
		return
	}
	o.Found = true
	if o.Fields == nil {
		o.Fields = map[string]any{}
	}
	fields := o.Fields
	parts := strings.Split(field, ".")
	for _, p := range parts[:len(parts)-1] {
		next, ok := fields[p].(map[string]any)
		if !ok {
			next = map[string]any{}
			fields[p] = next
		}
		fields = next
	}
	fields[parts[len(parts)-1]] = v
	m.obs[key] = o
}

// leaves son las comprobaciones sueltas que una regla hace en un equipo con
// esas etiquetas, en orden.
func leaves(c rule.Check, tags []string) []rule.Check {
	if rule.Unmet(c.When, tags) != "" {
		return nil
	}
	if len(c.All)+len(c.Any) == 0 {
		return []rule.Check{c}
	}
	var out []rule.Check
	for _, ch := range append(append([]rule.Check{}, c.All...), c.Any...) {
		out = append(out, leaves(ch, tags)...)
	}
	return out
}

func list(v any) []any {
	if l, ok := v.([]any); ok {
		return l
	}
	return []any{v}
}

func number(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case float64:
		return int(n)
	}
	n := 0
	_, _ = fmt.Sscan(fmt.Sprint(v), &n)
	return n
}

// good es un valor que cumple la comprobación.
func good(c rule.Check) any {
	switch c.Op {
	case "absent":
		return missing{}
	case "manual":
		return missing{}
	case "exists":
		return "presente"
	case "in":
		return list(c.Expected)[0]
	case "between":
		return list(c.Expected)[1]
	case "gt":
		return number(c.Expected) + 1
	case "lt":
		return number(c.Expected) - 1
	case "bits_clear":
		return 0
	case "ne", "not_in", "not_contains", "not_regex":
		if c.HasDefault || c.OnMissing != "" {
			return missing{}
		}
		return "ninguno"
	}
	if c.Each != "" {
		return []any{c.Expected}
	}
	return c.Expected
}

// bad es un valor que la incumple. Lo más habitual es que nadie lo haya
// configurado: si el valor por defecto no cumple, se usa ese.
func bad(c rule.Check) any {
	if c.HasDefault || c.OnMissing == "" && c.Op != "absent" && c.Op != "not_in" && c.Op != "not_regex" && c.Op != "ne" {
		return missing{}
	}
	switch c.Op {
	case "absent":
		return "presente"
	case "eq":
		if n := number(c.Expected); fmt.Sprint(n) == fmt.Sprint(c.Expected) {
			return 1 - min(n, 1)
		}
	case "mode_max":
		return "0644"
	case "ne", "not_in":
		return list(c.Expected)[0]
	}
	return missing{}
}
