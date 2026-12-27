package rule

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const base = `
id: TST-LINT-001
title: Regla de prueba
description: d
category: c
severity: low
platforms: [linux]
profiles: [p]
remediation:
  summary: s
  breaking_risk: none
`

func lint(t *testing.T, extra string) []error {
	t.Helper()
	var r Rule
	if err := yaml.Unmarshal([]byte(base+extra), &r); err != nil {
		t.Fatal(err)
	}
	return r.Validate(map[string]bool{"sysctl": true, "file": true}, nil, nil)
}

func TestValidateCheckLint(t *testing.T) {
	if errs := lint(t, "check: {probe: sysctl, key: a.b, op: eq, expected: 1, on_missing: na}\n"); len(errs) != 0 {
		t.Fatalf("regla válida rechazada: %v", errs)
	}
	bad := map[string]string{
		"errata en clave común": "check: {probe: sysctl, key: a.b, op: eq, expected: 1, on_mising: na}\n",
		"regex inválida":        "check: {probe: sysctl, key: a.b, op: regex, expected: '('}\n",
		"between mal formado":   "check: {probe: sysctl, key: a.b, op: between, expected: 5}\n",
		"mode_max no octal":     "check: {probe: file, path: /x, op: mode_max, expected: '0999'}\n",
		"compuesta con op":      "check: {all: [{probe: sysctl, key: a.b, op: eq, expected: 1}], op: eq, expected: 1}\n",
		"when desconocido":      "check: {probe: sysctl, key: a.b, op: eq, expected: 1, when: [windows-bild-22621]}\n",
		"when negado y mal":     "check: {all: [{probe: sysctl, key: a.b, op: eq, expected: 1}], when: ['!sudo-rust']}\n",
		// Sin comillas, YAML lee «!sudo-rs» como un tipo y deja el texto vacío.
		"when negado sin comillas": "check: {probe: sysctl, key: a.b, op: eq, expected: 1, when: [!sudo-rs ]}\n",
	}
	for name, y := range bad {
		if errs := lint(t, y); len(errs) == 0 {
			t.Errorf("%s: debería rechazarse", name)
		}
	}
}

// op manual: sin expected, y solo como comprobación principal.
func TestValidateManual(t *testing.T) {
	if errs := lint(t, "check: {probe: file, path: /etc/group, field: matches, op: manual}\n"); len(errs) != 0 {
		t.Fatalf("revisión manual válida rechazada: %v", errs)
	}
	bad := map[string]string{
		"con expected":  "check: {probe: file, path: /x, op: manual, expected: 1}\n",
		"con each":      "check: {probe: file, path: /x, op: manual, each: all}\n",
		"dentro de all": "check: {all: [{probe: file, path: /x, op: manual}, {probe: sysctl, key: a.b, op: eq, expected: 1}]}\n",
		"dentro de any": "check: {any: [{probe: file, path: /x, op: manual}]}\n",
	}
	for name, y := range bad {
		if errs := lint(t, y); len(errs) == 0 {
			t.Errorf("%s: debería rechazarse", name)
		}
	}
}

// when: etiquetas conocidas, con «!» o sin él, en comprobaciones y acciones.
func TestValidateWhen(t *testing.T) {
	withAction := func(when string) string {
		return strings.Replace(base, "  breaking_risk: none\n", "  breaking_risk: none\n  actions:\n    - {type: sysctl.set, key: a.b, value: 1, when: "+when+"}\n", 1)
	}
	const check = "check: {when: [linux], all: [{probe: sysctl, key: a.b, op: eq, expected: 1, when: [linux, '!sudo-rs']}]}\n"
	read := func(y string) (Rule, error) {
		var r Rule
		err := yaml.Unmarshal([]byte(y+check), &r)
		return r, err
	}
	r, err := read(withAction("[linux, '!sudo-rs']"))
	if err != nil {
		t.Fatal(err)
	}
	if errs := r.Validate(nil, nil, nil); len(errs) != 0 {
		t.Errorf("when válido rechazado: %v", errs)
	}
	a, c := r.Remediation.Actions[0], r.Check
	want := []string{"linux", "!sudo-rs"}
	if !reflect.DeepEqual(a.When, want) || !reflect.DeepEqual(c.All[0].When, want) || len(c.When) != 1 || len(a.Params) != 2 || len(c.All[0].Params) != 1 {
		t.Errorf("when mal leído: acción %+v, comprobación %+v", a, c)
	}
	// En JSON (informes, manifiestos) va aplanado como el resto y se recupera.
	b, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	var back Action
	if err := json.Unmarshal(b, &back); err != nil || !reflect.DeepEqual(back.When, want) || len(back.Params) != 2 {
		t.Errorf("%s → %+v, %v", b, back, err)
	}
	if b, _ := json.Marshal(Action{Type: "sysctl.set"}); strings.Contains(string(b), "when") {
		t.Errorf("sin when no debe aparecer: %s", b)
	}
	if r, err = read(withAction("[linux, windows-bild-22621]")); err != nil {
		t.Fatal(err)
	}
	if errs := r.Validate(nil, nil, nil); len(errs) != 1 || !strings.Contains(errs[0].Error(), "windows-bild-22621") {
		t.Errorf("etiqueta desconocida en una acción: %v", errs)
	}
	if _, err := read(withAction("linux")); err == nil {
		t.Error("when debe ser una lista")
	}
}

func TestUnmet(t *testing.T) {
	host := []string{"windows-client", "windows", "windows-build-17763"}
	for _, c := range []struct {
		tags      []string
		tag, text string
	}{
		{nil, "", ""},
		{[]string{"windows-client", "!windows-build-22621"}, "", ""},
		{[]string{"windows-client", "windows-build-22621"}, "windows-build-22621", "solo aplica a Windows 11 22H2, Windows Server 2025 o posteriores"},
		{[]string{"!windows-build-17763"}, "!windows-build-17763", "no aplica a Windows 10 1809, Windows Server 2019 o posteriores"},
		{[]string{"windows-credential-guard"}, "windows-credential-guard", RequirementMessages["windows-credential-guard"]},
		{[]string{"windows-dc"}, "windows-dc", "requiere la plataforma windows-dc"},
		{[]string{"!windows-client"}, "!windows-client", "no aplica a la plataforma windows-client"},
	} {
		tag := Unmet(c.tags, host)
		if tag != c.tag || tag != "" && UnmetReason(tag) != c.text {
			t.Errorf("%v: %q %q, quiero %q %q", c.tags, tag, UnmetReason(tag), c.tag, c.text)
		}
	}
	// La aclaración de sudo-classic es para quien usa sudo-rs: negada, sobra.
	if s := UnmetReason("!sudo-classic"); s != "no aplica al sudo clásico" {
		t.Errorf("negada: %q", s)
	}
	if s := UnmetReason("!container"); s != "no aplica dentro de un contenedor" {
		t.Errorf("negada: %q", s)
	}
}

func TestBuildTags(t *testing.T) {
	for build, want := range map[int][]string{
		0:     nil,
		14393: nil, // Server 2016
		17763: {"windows-build-17763"},
		20348: {"windows-build-17763", "windows-build-18362"}, // Server 2022
		26100: {"windows-build-17763", "windows-build-18362", "windows-build-22621", "windows-build-26100"},
	} {
		if got := BuildTags(build); !reflect.DeepEqual(got, want) {
			t.Errorf("%d: %v, quiero %v", build, got, want)
		}
	}
}

func TestValidateActionOS(t *testing.T) {
	old := ActionOS
	ActionOS = func(typ string) string {
		return map[string]string{"registry.set": "windows", "sysctl.set": "linux"}[typ]
	}
	defer func() { ActionOS = old }()
	errs := lint(t, "check: {probe: sysctl, key: a.b, op: eq, expected: 1}\n")
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	var r Rule
	y := strings.Replace(base, "  breaking_risk: none\n", "  breaking_risk: none\n  actions:\n    - {type: registry.set, path: 'HKLM/X', name: Y, value: 1}\n", 1)
	if err := yaml.Unmarshal([]byte(y+"check: {probe: sysctl, key: a.b, op: eq, expected: 1}\n"), &r); err != nil {
		t.Fatal(err)
	}
	if errs := r.Validate(nil, nil, nil); len(errs) == 0 {
		t.Error("un registry.set en una regla de Linux debe rechazarse")
	}
}

func TestValidID(t *testing.T) {
	for _, id := range []string{"LNX-SSH-001", "ACME-WIN-NET-0001"} {
		if !ValidID(id) {
			t.Errorf("%s debería ser válido", id)
		}
	}
	for _, id := range []string{"lnx-ssh-001", "LNX-001", "LNX--001"} {
		if ValidID(id) {
			t.Errorf("%s debería ser inválido", id)
		}
	}
}
