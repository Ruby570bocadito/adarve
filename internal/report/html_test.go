package report

import (
	"bytes"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Ruby570bocadito/adarve/internal/engine"
	"github.com/Ruby570bocadito/adarve/internal/platform"
	"github.com/Ruby570bocadito/adarve/internal/surface"
	"github.com/Ruby570bocadito/adarve/pkg/rule"
)

// Un valor leído del sistema auditado (p. ej. una línea de sudoers) no debe
// poder romper la etiqueta <script> ni inyectar HTML en el informe.
func TestHTMLNeutralizesHostileData(t *testing.T) {
	hostile := `</script><script>alert(1)</script><img src=x onerror=alert(2)>` + "\u202efdp.exe"
	rep := &engine.Report{
		Schema: engine.SchemaVersion,
		Results: []engine.Result{{
			Rule: &rule.Rule{ID: hostile, Title: hostile, Severity: rule.SevHigh, Category: hostile, Description: hostile, Impact: hostile,
				Remediation: rule.Remediation{Summary: hostile, Commands: hostile, Actions: []rule.Action{{Type: "x"}}},
				References:  rule.References{MitreTechniques: []string{hostile}}},
			Eval: engine.Eval{Status: engine.Fail, Label: hostile, Actual: hostile, Expected: hostile, Source: hostile, Message: hostile},
		}},
		Host:    platform.Info{Hostname: hostile, Name: hostile},
		Changes: &engine.Changes{Regressions: []engine.RuleChange{{ID: hostile, Title: hostile}}},
	}
	var buf bytes.Buffer
	if err := HTML(&buf, rep); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if strings.ContainsRune(out, '\u202e') {
		t.Error("un nombre le da la vuelta al texto del informe")
	}
	if strings.Contains(out, "<script>alert") || strings.Contains(out, "<img src=x") {
		t.Fatal("el informe contiene HTML sin escapar procedente de los datos")
	}
	m := regexp.MustCompile(`script-src 'nonce-([A-Za-z0-9_-]{16,})'`).FindStringSubmatch(out)
	if m == nil || !strings.Contains(out, `<script nonce="`+m[1]+`">`) {
		t.Fatal("la CSP y el script no comparten un nonce válido")
	}
	var buf2 bytes.Buffer
	_ = HTML(&buf2, rep)
	if m2 := regexp.MustCompile(`'nonce-([^']+)'`).FindStringSubmatch(buf2.String()); m2 == nil || m2[1] == m[1] {
		t.Fatal("el nonce debe ser aleatorio en cada informe")
	}
}

// El informe se lee entero aunque un correo, un antivirus o el navegador
// bloqueen el script.
func TestHTMLReadsWithoutScript(t *testing.T) {
	rep := &engine.Report{Schema: engine.SchemaVersion, Host: platform.Info{Hostname: "web-01", Role: "server"},
		Profile: &rule.Profile{ID: "servidor", Name: "Servidor"}, Results: []engine.Result{
			{Rule: &rule.Rule{ID: "T-A-001", Title: "Con arreglo", Severity: rule.SevHigh, Category: "SSH", Rationale: "Importa por esto",
				Remediation: rule.Remediation{Summary: "Cambia el valor", Safety: "remote-access", BreakingRisk: "medium", Actions: []rule.Action{{Type: "x"}}}},
				Eval: engine.Eval{Status: engine.Fail, Actual: "yes", Expected: "no", Source: "sshd -T"}},
			{Rule: &rule.Rule{ID: "T-A-002", Title: "Sin arreglo", Severity: rule.SevCritical, Category: "SSH"}, Eval: engine.Eval{Status: engine.Fail}},
			{Rule: &rule.Rule{ID: "T-A-003", Title: "Cumple", Severity: rule.SevLow, Category: "SSH"}, Eval: engine.Eval{Status: engine.Pass}},
		}}
	rep.Score = engine.ComputeScore(rep.Results)
	var buf bytes.Buffer
	if err := HTML(&buf, rep); err != nil {
		t.Fatal(err)
	}
	out := regexp.MustCompile(`(?s)<(script|style).*?</(script|style)>|</?u>`).ReplaceAllString(buf.String(), "")
	for _, want := range []string{
		"Fallan 2 de los 3 controles evaluados: 1 crítico y 1 alto. Adarve puede reparar 1; 1 queda para hacer a mano.",
		"Una puede cortar el acceso remoto: solo se aplica si se añade <code>--include-remote</code>.",
		"Importa por esto", "Cambia el valor", "sshd -T", "adarve harden -p servidor --rule T-A-001 --wave 2 --include-remote --apply",
		`<details class="control" data-state="pass"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("sin script falta %q", want)
		}
	}
	if !strings.Contains(buf.String(), "<u>1 queda para hacer a mano</u>") {
		t.Error("lo que queda para una persona va subrayado")
	}
	if strings.Contains(buf.String(), "url(http") || strings.Count(buf.String(), "@font-face") != 3 {
		t.Error("las letras van dentro del informe")
	}
	if strings.Index(out, "Sin arreglo") > strings.Index(out, "Con arreglo") {
		t.Error("lo más grave va primero")
	}
}

func TestFocusLeaf(t *testing.T) {
	ev := engine.Eval{Status: engine.Fail, Children: []engine.Eval{
		{Status: engine.Pass, Label: "a"},
		{Status: engine.Fail, Children: []engine.Eval{{Status: engine.Fail, Label: "b", Actual: "1"}}},
	}}
	if l := FocusLeaf(ev); l.Label != "b" || l.Actual != "1" {
		t.Errorf("FocusLeaf = %+v", l)
	}
}

func TestSavedReports(t *testing.T) {
	dir := t.TempDir()
	base := time.Date(2026, 10, 15, 10, 0, 0, 0, time.UTC)
	for i, v := range []int{40, 65, 88} {
		rep := &engine.Report{Schema: engine.SchemaVersion, FinishedAt: base.Add(time.Duration(i) * time.Hour),
			Host: platform.Info{Hostname: "pc-01"}, Score: engine.Score{Value: v, Grade: "X"}}
		if _, _, err := Save(dir, rep, 30); err != nil {
			t.Fatal(err)
		}
	}
	other := &engine.Report{FinishedAt: base, Host: platform.Info{Hostname: "otro"}}
	if _, _, err := Save(dir, other, 30); err != nil {
		t.Fatal(err)
	}
	list, err := ListSaved(dir, "PC-01")
	if err != nil || len(list) != 3 {
		t.Fatalf("ListSaved: %v %d", err, len(list))
	}
	if list[0].Score.Value != 40 || list[2].Score.Value != 88 {
		t.Errorf("orden cronológico: %d → %d", list[0].Score.Value, list[2].Score.Value)
	}
	rep, err := LoadSaved(dir, list[2].ID)
	if err != nil || rep.Score.Value != 88 {
		t.Errorf("LoadSaved: %v %+v", err, rep)
	}
	for _, bad := range []string{"../etc/passwd", "adarve-x-20261015-100000/../../a", "x.json", ""} {
		if _, err := LoadSaved(dir, bad); err == nil {
			t.Errorf("%q debería rechazarse", bad)
		}
	}
}

func TestTableIgnoresColorCodes(t *testing.T) {
	red := func(s string) string { return "\x1b[31m" + s + "\x1b[0m" }
	var tb Table
	tb.Row(Styled("PUERTO", red), "PROCESO")
	tb.Row("22/tcp", Styled("sshd", red))
	tb.Row("27036/udp", "steam.exe")
	var b bytes.Buffer
	tb.Write(&b)
	plain := regexp.MustCompile("\x1b\\[[0-9;]*m").ReplaceAllString(b.String(), "")
	want := "PUERTO     PROCESO\n22/tcp     sshd\n27036/udp  steam.exe\n"
	if plain != want {
		t.Errorf("tabla:\n%q\nquiero:\n%q", plain, want)
	}
}

// El informe de superficie muestra nombres de procesos, reglas y recursos
// compartidos del equipo: tampoco pueden inyectar HTML.
func TestSurfaceHTMLNeutralizesHostileData(t *testing.T) {
	hostile := `</script><script>alert(1)</script><img src=x onerror=alert(2)>` + "\u202efdp.exe"
	rep := &surface.Report{Schema: surface.Schema, Score: 72, Grade: "C", Exposed: 1, Reachable: 1,
		Ports: []surface.Port{{Proto: "tcp", Port: 8080, Addresses: []string{"0.0.0.0"}, Scope: surface.ScopeNetwork, Process: hostile,
			Firewall: surface.FirewallOpen, FirewallWhy: "lo permite la regla «" + hostile + "»"}},
		Findings:  []surface.Finding{{ID: "SURF-APPS-OPEN", Severity: rule.SevLow, Title: hostile, Subject: "8080/tcp", FirewallRules: []string{hostile}}},
		Inventory: surface.Inventory{Shares: []surface.Share{{Kind: "smb", Name: hostile}}, Firewall: &surface.Firewall{Profiles: []surface.FirewallProfile{}}},
	}
	var buf bytes.Buffer
	if err := SurfaceHTML(&buf, rep); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if strings.ContainsRune(out, '\u202e') {
		t.Error("un nombre le da la vuelta al texto del informe")
	}
	if strings.Contains(out, "<script>alert") || strings.Contains(out, "<img src=x") {
		t.Fatal("el informe contiene HTML sin escapar procedente de los datos")
	}
	m := regexp.MustCompile(`script-src 'nonce-([A-Za-z0-9_-]{16,})'`).FindStringSubmatch(out)
	if m == nil || !strings.Contains(out, `<script nonce="`+m[1]+`">`) {
		t.Fatal("la CSP y el script no comparten un nonce válido")
	}
	if strings.Contains(out, "innerHTML") || strings.Contains(out, "insertAdjacentHTML") {
		t.Error("el informe no debe insertar HTML")
	}
	if !strings.Contains(out, "<code>adarve surface fix SURF-APPS-OPEN --apply</code>") {
		t.Error("falta la orden que lo repara")
	}
	rdp := surface.Finding{ID: "SURF-PORT-3389", FirewallRules: []string{"x"}}
	if got := fixCommand(rdp); got != "adarve surface fix SURF-PORT-3389 --include-remote --apply" {
		t.Errorf("la orden de RDP = %q", got)
	}
}

func TestSurfaceHistoryAndChanges(t *testing.T) {
	dir := t.TempDir()
	mk := func(ts time.Time, ports ...surface.Port) *surface.Report {
		return &surface.Report{Schema: surface.Schema, Host: platform.Info{Hostname: "PC-ANA"}, FinishedAt: ts, Score: 80, Grade: "B", Ports: ports}
	}
	p22 := surface.Port{Proto: "tcp", Port: 22, Addresses: []string{"0.0.0.0"}, Scope: surface.ScopeNetwork, Process: "sshd", Firewall: surface.FirewallOpen}
	p8766 := surface.Port{Proto: "tcp", Port: 8766, Addresses: []string{"0.0.0.0"}, Scope: surface.ScopeNetwork, Process: "Escaner.exe", Firewall: surface.FirewallOpen}
	t0 := time.Date(2026, 10, 15, 9, 0, 0, 0, time.Local)
	if prev, err := LatestSurface(dir, "PC-ANA"); prev != nil || err != nil {
		t.Fatalf("sin historial: %v %v", prev, err)
	}
	for i, r := range []*surface.Report{mk(t0, p22), mk(t0.Add(time.Hour), p22), mk(t0.Add(2*time.Hour), p22)} {
		if _, _, err := SaveSurface(dir, r, 2); err != nil {
			t.Fatalf("guardar %d: %v", i, err)
		}
	}
	files, _ := filepath.Glob(filepath.Join(dir, "surface-PC-ANA-*.json"))
	if len(files) != 2 {
		t.Errorf("se conservan 2 análisis, hay %d", len(files))
	}
	prev, err := LatestSurface(dir, "PC-ANA")
	if err != nil || prev == nil || !prev.FinishedAt.Equal(t0.Add(2*time.Hour)) {
		t.Fatalf("último análisis: %v %v", prev, err)
	}
	cur := mk(t0.Add(3*time.Hour), p22, p8766)
	cur.Changes = surface.Diff(prev, cur)
	var buf bytes.Buffer
	SurfaceConsole(&buf, cur, false, Style{})
	out := buf.String()
	if !strings.Contains(out, "CAMBIOS DESDE EL 15/10/2026 11:00") || !strings.Contains(out, "+ 8766/tcp (Escaner.exe) escucha en la red: abierto a cualquiera") {
		t.Errorf("la consola debe mostrar los cambios:\n%s", out)
	}
	cur.Changes = surface.Diff(cur, cur)
	buf.Reset()
	SurfaceConsole(&buf, cur, false, Style{})
	if !strings.Contains(buf.String(), "Sin cambios en la exposición desde el") {
		t.Errorf("sin cambios:\n%s", buf.String())
	}
}

func TestScanChangesConsole(t *testing.T) {
	rep := &engine.Report{Schema: engine.SchemaVersion, Score: engine.Score{Value: 70, Grade: "C", Scored: true},
		Changes: &engine.Changes{Since: time.Date(2026, 10, 15, 9, 0, 0, 0, time.Local), ScoreBefore: 80,
			Regressions: []engine.RuleChange{{ID: "WIN-NET-006", Title: "LLMNR deshabilitado", Severity: rule.SevHigh, Before: engine.Pass, After: engine.Fail}},
			Fixed:       []engine.RuleChange{{ID: "WIN-NET-003", Title: "Firma SMB obligatoria en el servidor", Severity: rule.SevHigh, Before: engine.Fail, After: engine.Pass}}}}
	var buf bytes.Buffer
	Console(&buf, rep, ConsoleOptions{})
	out := buf.String()
	for _, want := range []string{"CAMBIOS DESDE EL 15/10/2026 09:00", "· postura 80 → 70", "WIN-NET-006", "(antes superado)", "corregido", "WIN-NET-003"} {
		if !strings.Contains(out, want) {
			t.Errorf("falta %q en:\n%s", want, out)
		}
	}
	var html bytes.Buffer
	if err := HTML(&html, rep); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`Ha empeorado</b> <a href="#WIN-NET-006">LLMNR deshabilitado</a>`, "Corregido</b> Firma SMB obligatoria en el servidor", "10 puntos menos</b> que en la ronda del 15 oct 2026, 09:00"} {
		if !strings.Contains(html.String(), want) {
			t.Errorf("el informe HTML debe llevar los cambios: falta %q", want)
		}
	}

	// Si la otra vez no hubo puntuación, los cambios se enseñan sin ella.
	rep.Changes.ScoreBefore, rep.Changes.UnscoredBefore = 0, true
	buf.Reset()
	html.Reset()
	Console(&buf, rep, ConsoleOptions{})
	if err := HTML(&html, rep); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "postura 0") || strings.Contains(html.String(), "que en la ronda del") || !strings.Contains(html.String(), "Ha empeorado") {
		t.Errorf("compara con una ronda sin puntuación:\n%s", buf.String())
	}
}

// Los análisis de «pc» no deben mezclarse con los de «pc-a» (mismo prefijo).
func TestDuration(t *testing.T) {
	for d, want := range map[time.Duration]string{40 * time.Millisecond: "40 ms", 1840 * time.Millisecond: "1,8 s", 75 * time.Second: "75,0 s"} {
		if got := fmtDuration(d); got != want {
			t.Errorf("%v: %q, quiero %q", d, got, want)
		}
	}
}

// Una ronda de solo unos controles lo dice: su puntuación no es la del equipo.
func TestFilteredScanSaysSo(t *testing.T) {
	r := &rule.Rule{ID: "T-A-001", Title: "A", Severity: rule.SevHigh}
	results := []engine.Result{{Rule: r, Eval: engine.Eval{Status: engine.Pass}}}
	rep := &engine.Report{Profile: &rule.Profile{ID: "p", Name: "Servidor · Nivel 1"}, Results: results, Score: engine.ComputeScore(results)}
	for _, filtered := range []bool{true, false} {
		rep.Filtered = filtered
		var text, page bytes.Buffer
		Console(&text, rep, ConsoleOptions{})
		if err := HTML(&page, rep); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(text.String(), "Servidor · Nivel 1 (p) · solo 1 control\n") != filtered {
			t.Errorf("terminal, parcial=%v:\n%s", filtered, text.String())
		}
		if strings.Contains(page.String(), "la puntuación es la de ese control, no la del equipo") != filtered {
			t.Errorf("informe, parcial=%v", filtered)
		}
	}
}

// Lo que hace el firewall se dice igual en la terminal y en el informe.
func TestFirewallText(t *testing.T) {
	win := func(p ...surface.FirewallProfile) *surface.Firewall {
		for i := range p {
			p[i].Active = true
		}
		return &surface.Firewall{Profiles: p, InboundRules: 1}
	}
	linux := func(policy string) *surface.Firewall {
		return &surface.Firewall{Source: "nftables", InputPolicy: policy, InboundRules: 2}
	}
	on := surface.FirewallProfile{Name: "Privado", Enabled: true, BlockInbound: true}
	all := surface.FirewallProfile{Name: "Público", Enabled: true, BlockInbound: true, BlockAll: true}
	open := surface.FirewallProfile{Name: "Público", Enabled: true}
	s := Style{on: true}
	for want, c := range map[string]struct {
		fw    *surface.Firewall
		paint func(string) string
	}{
		"sin evaluar":                           {nil, s.Yellow},
		"sin reglas de entrada: no filtra nada": {linux(""), s.Red},
		"nftables, permite la entrada por defecto (2 reglas de entrada)":                                                      {linux("accept"), s.Yellow},
		"nftables, bloquea la entrada por defecto (2 reglas de entrada)":                                                      {linux("drop"), s.Green},
		"nftables, con condiciones que Adarve no evalúa (2 reglas de entrada)":                                                {linux("unknown"), s.Yellow},
		"no se ha podido leer el estado de sus perfiles":                                                                      {win(), s.Yellow},
		"perfil Privado, bloquea la entrada por defecto (1 regla de entrada)":                                                 {win(on), s.Green},
		"perfil Público, bloquea todas las conexiones entrantes (1 regla de entrada)":                                         {win(all), s.Green},
		"perfil Privado, bloquea la entrada por defecto; perfil Público, permite la entrada por defecto (1 regla de entrada)": {win(on, open), s.Yellow},
		"perfil Público, permite la entrada por defecto; perfil Dominio, desactivado (1 regla de entrada)":                    {win(open, surface.FirewallProfile{Name: "Dominio"}), s.Red},
	} {
		view := NewFirewall(c.fw)
		if view.Text != want {
			t.Errorf("%q, quiero %q", view.Text, want)
		}
		if got := view.paint(s)("x"); got != c.paint("x") {
			t.Errorf("%s: color %q, quiero %q", want, got, c.paint("x"))
		}
	}
}

func TestSurfaceHistoryPerHost(t *testing.T) {
	dir := t.TempDir()
	t0 := time.Date(2026, 10, 15, 9, 0, 0, 0, time.UTC)
	for _, r := range []*surface.Report{
		{Schema: surface.Schema, Host: platform.Info{Hostname: "pc"}, FinishedAt: t0, Score: 90},
		{Schema: surface.Schema, Host: platform.Info{Hostname: "pc-a"}, FinishedAt: t0.Add(time.Hour), Score: 50},
		{Schema: surface.Schema, Host: platform.Info{Hostname: "pc-a"}, FinishedAt: t0.Add(2 * time.Hour), Score: 40},
	} {
		if _, _, err := SaveSurface(dir, r, 1); err != nil {
			t.Fatal(err)
		}
	}
	prev, err := LatestSurface(dir, "pc")
	if err != nil || prev == nil || prev.Score != 90 {
		t.Fatalf("el último de «pc» es el suyo: %+v %v", prev, err)
	}
	if files := surfaceFiles(dir, "pc-a", ".json"); len(files) != 1 {
		t.Errorf("la retención de «pc-a» no toca los de «pc»: %v", files)
	}
	if files := surfaceFiles(dir, "pc", ".json"); len(files) != 1 {
		t.Errorf("guardar los de «pc-a» no borra los de «pc»: %v", files)
	}
}
