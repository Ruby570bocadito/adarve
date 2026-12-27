//go:build linux

package surface

import (
	"context"

	"github.com/Ruby570bocadito/adarve/internal/platform"
	"github.com/Ruby570bocadito/adarve/internal/probes"
)

func init() { probes.Register(firewallProbe{}) }

// firewallProbe dice qué hace el firewall del kernel con lo que ninguna regla
// menciona. Está aquí, y no en probes, porque evalúa las reglas con el mismo
// código que el análisis de superficie. Que ufw o firewalld estén activos no
// basta: pueden aceptar por defecto o filtrar solo IPv4.
type firewallProbe struct{}

func (firewallProbe) Name() string         { return "firewall" }
func (firewallProbe) DefaultField() string { return "input" }

func (firewallProbe) Collect(ctx context.Context, _ probes.Params) (probes.Observation, error) {
	if platform.InContainer() {
		return probes.Observation{}, probes.NotApplicable("dentro de un contenedor filtra el firewall del equipo anfitrión")
	}
	if !probes.Privileged() {
		return probes.Observation{}, probes.NeedsPrivilege("hace falta root para leer las reglas del firewall (nftables, iptables)")
	}
	fw, err := collectNetfilter(ctx)
	if err != nil {
		return probes.Observation{}, err
	}
	input, why, err := fw.inputDefault(network())
	if err != nil {
		return probes.Observation{}, err
	}
	return probes.Observation{Found: true, Fields: map[string]any{"input": input}, Source: fw.Source + ", un puerto cualquiera: " + why}, nil
}
