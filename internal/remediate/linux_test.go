//go:build linux

package remediate

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ruby570bocadito/adarve/internal/platform"
	"github.com/Ruby570bocadito/adarve/internal/probes"
	"github.com/Ruby570bocadito/adarve/pkg/rule"
)

// sandbox redirige las rutas de los remediadores a un directorio temporal.
func sandbox(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for path, file := range map[*string]string{
		&sysctlDropIn:       "etc/sysctl.d/99-zz-adarve.conf",
		&sysctlLegacyDropIn: "etc/sysctl.d/60-bastion.conf",
		&procSys:            "proc/sys",
		&modprobeDir:        "etc/modprobe.d",
		&sudoersDropIn:      "etc/sudoers.d/00-adarve",
		&sshdConfig:         "etc/ssh/sshd_config",
		&sshdDropIn:         "etc/ssh/sshd_config.d/00-adarve.conf",
		&ufwSysctl:          "etc/ufw/sysctl.conf",
		&systemdRunning:     "run/systemd/system",
	} {
		old := *path
		*path = filepath.Join(root, file)
		t.Cleanup(func() { *path = old })
	}
	oldSSHD, oldReload := sshdBinaries, sshdReload
	sshdBinaries = []string{filepath.Join(root, "usr/sbin/sshd")}
	t.Cleanup(func() { sshdBinaries, sshdReload = oldSSHD, oldReload })
	return root
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		return "<no existe>"
	}
	return string(b)
}

// roundTrip simula guardar el estado previo en el manifiesto (JSON) y leerlo
// después, como hace un rollback desde otro proceso.
func roundTrip(t *testing.T, s State) State {
	t.Helper()
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var out State
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func cycle(t *testing.T, r Remediator, p probes.Params) State {
	t.Helper()
	before, err := r.Capture(context.Background(), p)
	if err != nil {
		t.Fatalf("%s capture: %v", r.Type(), err)
	}
	if err := r.Apply(context.Background(), p); err != nil {
		t.Fatalf("%s apply: %v", r.Type(), err)
	}
	return roundTrip(t, before)
}

func TestSysctlSetCycle(t *testing.T) {
	root := sandbox(t)
	write(t, filepath.Join(root, "proc/sys/net/ipv4/conf/all/rp_filter"), "0\n")
	write(t, filepath.Join(root, "proc/sys/kernel/kptr_restrict"), "0\n")
	r := sysctlSet{}

	b1 := cycle(t, r, probes.Params{"key": "net.ipv4.conf.all.rp_filter", "value": 1})
	b2 := cycle(t, r, probes.Params{"key": "kernel.kptr_restrict", "value": 2})
	if got := read(t, filepath.Join(root, "proc/sys/kernel/kptr_restrict")); got != "2\n" {
		t.Errorf("runtime kptr_restrict = %q", got)
	}
	conf := read(t, sysctlDropIn)
	if !strings.Contains(conf, "net.ipv4.conf.all.rp_filter = 1") || !strings.Contains(conf, "kernel.kptr_restrict = 2") {
		t.Errorf("drop-in inesperado:\n%s", conf)
	}
	// Restaurar en orden inverso deja todo como estaba (y el drop-in no existía).
	if err := r.Restore(context.Background(), probes.Params{"key": "kernel.kptr_restrict"}, b2); err != nil {
		t.Fatal(err)
	}
	if err := r.Restore(context.Background(), probes.Params{"key": "net.ipv4.conf.all.rp_filter"}, b1); err != nil {
		t.Fatal(err)
	}
	if got := read(t, sysctlDropIn); got != "<no existe>" {
		t.Errorf("el drop-in debería eliminarse, contiene:\n%s", got)
	}
	if got := read(t, filepath.Join(root, "proc/sys/net/ipv4/conf/all/rp_filter")); got != "0\n" {
		t.Errorf("runtime rp_filter restaurado = %q", got)
	}
}

// Cambiar conf/all y conf/default no llega a las interfaces que ya están
// configuradas: con «*» se cambia cada una, y cada una recupera su valor.
func TestSysctlAllInterfaces(t *testing.T) {
	root := sandbox(t)
	conf := func(iface string) string {
		return filepath.Join(root, "proc/sys/net/ipv4/conf", iface, "rp_filter")
	}
	old := map[string]string{"all": "0", "default": "2", "eth0": "2", "eth0.100": "0", "lo": "1", "veth1": "2"}
	for iface, v := range old {
		write(t, conf(iface), v+"\n")
	}
	p := probes.Params{"key": "net.ipv4.conf.*.rp_filter", "value": 1}
	b := cycle(t, sysctlSet{}, p)
	for iface := range old {
		if got := read(t, conf(iface)); got != "1\n" {
			t.Errorf("%s queda en %q", iface, got)
		}
	}
	if got, want := read(t, sysctlDropIn), dropInHeader+"net.ipv4.conf.all.rp_filter = 1\nnet.ipv4.conf.default.rp_filter = 1\nnet.ipv4.conf.*.rp_filter = 1\n"; got != want {
		t.Errorf("drop-in:\n%s\nquiero:\n%s", got, want)
	}
	if got := (sysctlSet{}).Describe(p, b); !strings.Contains(got, ": all=0, default=2, eth0=2, eth0.100=0, veth1=2 → 1 ") {
		t.Errorf("el plan nombra lo que cambia: %s", got)
	}
	if err := os.RemoveAll(filepath.Dir(conf("veth1"))); err != nil { // se fue un contenedor
		t.Fatal(err)
	}
	if err := (sysctlSet{}).Restore(context.Background(), p, b); err != nil {
		t.Fatal(err)
	}
	for iface, v := range old {
		if got := read(t, conf(iface)); got != v+"\n" && iface != "veth1" {
			t.Errorf("%s vuelve a %q, quiero %s", iface, got, v)
		}
	}
	if got := read(t, sysctlDropIn); got != "<no existe>" {
		t.Errorf("el drop-in debería eliminarse:\n%s", got)
	}

	// Sin IPv6 no hay nada que hacer.
	p = probes.Params{"key": "net.ipv6.conf.*.accept_ra", "value": 0, "optional": true}
	if st, err := (sysctlSet{}).Capture(context.Background(), p); err != nil || !Skipped(st) {
		t.Errorf("sin IPv6: %v %v", st, err)
	}
	if err := (sysctlSet{}).Apply(context.Background(), p); err != nil || read(t, sysctlDropIn) != "<no existe>" {
		t.Errorf("sin IPv6 no se escribe: %v", err)
	}
}

func TestSysctlInterfacesValidation(t *testing.T) {
	action := func(key string) rule.Action {
		return rule.Action{Type: "sysctl.set", Params: map[string]any{"key": key, "value": 1}}
	}
	for key, ok := range map[string]bool{
		"net.ipv4.conf.*.rp_filter": true, "net.ipv6.conf.*.accept_ra": true, "net.ipv4.conf.eth0.rp_filter": true,
		"net.ipv4.*.eth0.rp_filter": false, "net.ipv4.conf.*": false, "kernel.*": false, "net.ipv4.conf.*.*": false, "net.ipv4.conf.veth*.rp_filter": false,
	} {
		if err := ValidateAction(action(key)); (err == nil) != ok {
			t.Errorf("%s: %v", key, err)
		}
	}
	for iface, ok := range map[string]bool{"eth0.100": true, "..": false, "../../kernel": false, "": false} {
		before := roundTrip(t, State{"interfaces": map[string]any{iface: "1"}, "file": map[string]any{"exists": false}})
		if err := ValidateBefore(action("net.ipv4.conf.*.rp_filter"), before); (err == nil) != ok {
			t.Errorf("interfaz %q en la instantánea: %v", iface, err)
		}
	}
}

// ufw aplica su propio sysctl.conf al arrancar, después de sysctl.d: si dice
// lo contrario, el cambio se perdería en el siguiente reinicio.
func TestSysctlUFW(t *testing.T) {
	root := sandbox(t)
	key := filepath.Join(root, "proc/sys/net/ipv4/conf/all/log_martians")
	const conf = "# ufw\nnet/ipv4/conf/all/log_martians=0\nnet/ipv4/conf/default/log_martians=0\nnet/ipv4/tcp_sack=1\n"
	write(t, ufwSysctl, conf)
	write(t, key, "0\n")
	p := probes.Params{"key": "net.ipv4.conf.all.log_martians", "value": 1}
	b := cycle(t, sysctlSet{}, p)
	if got, want := read(t, ufwSysctl), strings.Replace(conf, "all/log_martians=0", "all/log_martians=1", 1); got != want {
		t.Errorf("sysctl.conf de ufw:\n%s\nquiero:\n%s", got, want)
	}
	if got := (sysctlSet{}).Describe(p, b); !strings.Contains(got, "99-zz-adarve.conf y "+ufwSysctl) {
		t.Errorf("el plan debe nombrar los dos ficheros: %s", got)
	}
	if err := ValidateBefore(rule.Action{Type: "sysctl.set", Params: p}, b); err != nil {
		t.Error(err)
	}
	if err := (sysctlSet{}).Restore(context.Background(), p, b); err != nil {
		t.Fatal(err)
	}
	if got := read(t, ufwSysctl); got != conf {
		t.Errorf("tras restaurar:\n%s", got)
	}

	// Con «*», las líneas de todas las interfaces.
	for _, i := range []string{"default", "eth0"} {
		write(t, filepath.Join(root, "proc/sys/net/ipv4/conf", i, "log_martians"), "0\n")
	}
	p["key"] = "net.ipv4.conf.*.log_martians"
	b = cycle(t, sysctlSet{}, p)
	if got, want := read(t, ufwSysctl), strings.ReplaceAll(conf, "martians=0", "martians=1"); got != want {
		t.Errorf("con «*»:\n%s\nquiero:\n%s", got, want)
	}
	if err := (sysctlSet{}).Restore(context.Background(), p, b); err != nil || read(t, ufwSysctl) != conf {
		t.Errorf("tras restaurar «*»: %v\n%s", err, read(t, ufwSysctl))
	}
	// Si ufw ya dice lo mismo, no se toca.
	write(t, ufwSysctl, strings.ReplaceAll(conf, "martians=0", "martians=1"))
	if b := cycle(t, sysctlSet{}, p); b["ufw"] != nil {
		t.Error("sin contradicción no hay nada que guardar de ufw")
	}
}

func TestSysctlOptionalMissing(t *testing.T) {
	sandbox(t)
	st, err := sysctlSet{}.Capture(context.Background(), probes.Params{"key": "net.ipv6.conf.all.forwarding", "value": 0, "optional": true})
	if err != nil || !Skipped(st) {
		t.Fatalf("un parámetro opcional inexistente debe omitirse: %v %v", st, err)
	}
	if _, err := (sysctlSet{}).Capture(context.Background(), probes.Params{"key": "net.ipv6.conf.all.forwarding", "value": 0}); err == nil {
		t.Error("un parámetro obligatorio inexistente debe dar error")
	}
}

func TestFileKVSetCycle(t *testing.T) {
	root := sandbox(t)
	path := filepath.Join(root, "login.defs")
	orig := "# comentario\nPASS_MAX_DAYS\t99999\n#UMASK 077\nUMASK\t\t022\nPASS_MAX_DAYS 88\n"
	write(t, path, orig)
	r := fileKVSet{}
	p1 := probes.Params{"path": path, "key": "PASS_MAX_DAYS", "value": "365"}
	p2 := probes.Params{"path": path, "key": "UMASK", "value": "027"}
	b1, b2 := cycle(t, r, p1), cycle(t, r, p2)
	got := read(t, path)
	want := "# comentario\nPASS_MAX_DAYS\t365\n#UMASK 077\nUMASK\t027\n"
	if got != want {
		t.Errorf("contenido:\n%q\nquiero:\n%q", got, want)
	}
	_ = r.Restore(context.Background(), p2, b2)
	_ = r.Restore(context.Background(), p1, b1)
	if got := read(t, path); got != orig {
		t.Errorf("tras restaurar:\n%q\nquiero el original:\n%q", got, orig)
	}
}

func TestFileModeCycle(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("requiere root para chown")
	}
	root := sandbox(t)
	path := filepath.Join(root, "shadow")
	write(t, path, "x")
	os.Chmod(path, 0o666)
	r := fileMode{}
	b := cycle(t, r, probes.Params{"path": path, "mode": "0640", "owner": "root", "group": []any{"grupo-que-no-existe", "root"}})
	st, _ := os.Stat(path)
	if st.Mode().Perm() != 0o640 {
		t.Errorf("modo %o", st.Mode().Perm())
	}
	if err := r.Restore(context.Background(), probes.Params{"path": path}, b); err != nil {
		t.Fatal(err)
	}
	st, _ = os.Stat(path)
	if st.Mode().Perm() != 0o666 {
		t.Errorf("modo restaurado %o, quiero 666", st.Mode().Perm())
	}
}

func TestKmodBlockCycle(t *testing.T) {
	root := sandbox(t)
	r := kmodBlock{}
	b := cycle(t, r, probes.Params{"name": "modulo-de-prueba"})
	f := filepath.Join(root, "etc/modprobe.d/adarve-modulo-de-prueba.conf")
	if got := read(t, f); !strings.Contains(got, "install modulo-de-prueba /bin/false") || !strings.Contains(got, "blacklist modulo-de-prueba") {
		t.Errorf("fichero modprobe:\n%s", got)
	}
	if err := r.Restore(context.Background(), probes.Params{"name": "modulo-de-prueba"}, b); err != nil {
		t.Fatal(err)
	}
	if got := read(t, f); got != "<no existe>" {
		t.Error("el fichero debería eliminarse al restaurar")
	}
}

// Si al deshacer un cambio de sshd no se puede recargar, el que está en marcha
// sigue con el cambio puesto: tiene que constar como error, para que el
// dead-man switch no se desarme.
func TestSSHDRestoreReportsFailedReload(t *testing.T) {
	sandbox(t)
	write(t, sshdConfig, "Include /etc/ssh/sshd_config.d/*.conf\n")
	write(t, sshdBinaries[0], "#!/bin/sh\n")
	reloads, fail := 0, error(nil)
	sshdReload = func(context.Context) error { reloads++; return fail }
	r, p := sshdSet{}, probes.Params{"key": "PermitRootLogin", "value": "no"}
	before := roundTrip(t, State{"exists": false, "path": sshdDropIn})
	if err := r.Apply(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	if got := read(t, sshdDropIn); !strings.Contains(got, "PermitRootLogin no\n") {
		t.Fatalf("drop-in:\n%s", got)
	}
	fail = errors.New("systemctl no responde")
	if err := r.Restore(context.Background(), p, before); err == nil {
		t.Error("sin recargar sshd, el cambio no está deshecho: debe dar error")
	}
	fail = nil
	if err := r.Restore(context.Background(), p, before); err != nil {
		t.Errorf("al reintentarlo se deshace: %v", err)
	}
	if got := read(t, sshdDropIn); got != "<no existe>" || reloads != 3 {
		t.Errorf("drop-in %q, recargas %d", got, reloads)
	}
	// Desinstalado sshd, solo queda quitar el fichero.
	if err := os.Remove(sshdBinaries[0]); err != nil {
		t.Fatal(err)
	}
	fail = errors.New("no hay sshd")
	if err := r.Restore(context.Background(), p, before); err != nil {
		t.Errorf("sin sshd no hay nada que recargar: %v", err)
	}
}

// Con una configuración que sshd ya rechaza, no se podría recargar ni con el
// cambio ni al deshacerlo: se dice antes de tocar nada.
func TestSSHDCaptureRejectsBrokenConfig(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("solo root puede validar la configuración de sshd")
	}
	sandbox(t)
	write(t, sshdBinaries[0], "#!/bin/sh\necho 'Bad configuration option: X' >&2\nexit 255\n")
	if err := os.Chmod(sshdBinaries[0], 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := (sshdSet{}).Capture(context.Background(), probes.Params{"key": "PermitRootLogin", "value": "no"}); err == nil ||
		!strings.Contains(err.Error(), "Bad configuration option") {
		t.Errorf("err = %v", err)
	}
}

func TestSudoersDefaultsCycle(t *testing.T) {
	if _, err := exec.LookPath("visudo"); err != nil {
		t.Skip("visudo no disponible")
	}
	sandbox(t)
	r := sudoersDefaults{}
	// sudo-rs (Ubuntu 25.10+) no admite logfile: LNX-AUTH-007 exige sudo-classic.
	logfile := `logfile="/var/log/sudo.log"`
	if v, _ := exec.LookPath("visudo"); v != "" {
		if real, err := filepath.EvalSymlinks(v); err == nil && strings.Contains(real, "/cargo/") {
			logfile = "env_reset"
		}
	}
	b1 := cycle(t, r, probes.Params{"option": "use_pty"})
	b2 := cycle(t, r, probes.Params{"option": logfile})
	got := read(t, sudoersDropIn)
	if !strings.Contains(got, "Defaults use_pty\n") || !strings.Contains(got, "Defaults "+logfile+"\n") {
		t.Errorf("sudoers:\n%s", got)
	}
	if st, _ := os.Stat(sudoersDropIn); st.Mode().Perm() != 0o440 {
		t.Errorf("permisos de sudoers %o, quiero 440", st.Mode().Perm())
	}
	// Idempotente: aplicar otra vez no duplica la línea.
	_ = r.Apply(context.Background(), probes.Params{"option": "use_pty"})
	if n := strings.Count(read(t, sudoersDropIn), "Defaults use_pty"); n != 1 {
		t.Errorf("use_pty aparece %d veces", n)
	}
	_ = r.Restore(context.Background(), probes.Params{"option": logfile}, b2)
	_ = r.Restore(context.Background(), probes.Params{"option": "use_pty"}, b1)
	if got := read(t, sudoersDropIn); got != "<no existe>" {
		t.Errorf("el drop-in de sudoers debería eliminarse, contiene:\n%s", got)
	}
}

// Con sudo-rs no se escribe una opción que no admite, ni siquiera un momento
// para validarla: su documentación no dice qué hace con ella.
func TestSudoersDefaultsSudoRSGuard(t *testing.T) {
	sandbox(t)
	old := platform.SudoImplementation
	platform.SudoImplementation = func() string { return platform.TagSudoRS }
	t.Cleanup(func() { platform.SudoImplementation = old })
	err := sudoersDefaults{}.Apply(context.Background(), probes.Params{"option": `logfile="/var/log/sudo.log"`})
	if err == nil || !strings.Contains(err.Error(), "sudo-rs") {
		t.Errorf("logfile con sudo-rs debe rechazarse: %v", err)
	}
	if got := read(t, sudoersDropIn); got != "<no existe>" {
		t.Errorf("no debe escribirse nada, contiene:\n%s", got)
	}
	for in, want := range map[string]string{
		`logfile="/var/log/sudo.log"`: "logfile",
		"use_pty":                     "use_pty",
		"!use_pty":                    "use_pty",
		" timestamp_timeout = 5 ":     "timestamp_timeout",
	} {
		if got := sudoersOptionName(in); got != want {
			t.Errorf("sudoersOptionName(%q) = %q, quiero %q", in, got, want)
		}
	}
}

func TestSetLines(t *testing.T) {
	key := func(k string) func(string) bool { return func(l string) bool { return strings.Fields(l)[0] == k } }
	for _, c := range []struct {
		in    string
		lines []string
		key   string
		want  string
	}{
		{"a 1\n# b 2\nb 3\nb 4\nc 5", []string{"b 9"}, "b", "a 1\n# b 2\nb 9\nc 5\n"},
		{"", []string{"x 1"}, "x", "x 1\n"},
		{"a 1\n", []string{"b 1", "b 2"}, "b", "a 1\nb 1\nb 2\n"},
		{"a 1\nb 3\n", nil, "b", "a 1\n"},
		{"b 3\n", nil, "b", ""},
	} {
		if got := setLines(c.in, c.lines, key(c.key)); got != c.want {
			t.Errorf("setLines(%q, %q) = %q, quiero %q", c.in, c.lines, got, c.want)
		}
	}
}

// Varios controles escriben en el mismo fichero. Deshacer uno que no es el
// último no puede llevarse los posteriores, ni volver al deshacer estos.
func TestOutOfOrderRestore(t *testing.T) {
	root := sandbox(t)
	login := filepath.Join(root, "login.defs")
	const loginDefs = "# comentario\nPASS_MAX_DAYS\t99999\nUMASK\t\t022\n"
	write(t, login, loginDefs)
	for _, k := range []string{"kernel/kptr_restrict", "kernel/dmesg_restrict"} {
		write(t, filepath.Join(root, "proc/sys", k), "0\n")
	}
	for _, c := range []struct {
		r              Remediator
		file           string
		a, b           probes.Params
		onlyB, neither string
	}{
		{sysctlSet{}, sysctlDropIn, probes.Params{"key": "kernel.kptr_restrict", "value": 2}, probes.Params{"key": "kernel.dmesg_restrict", "value": 1},
			dropInHeader + "kernel.dmesg_restrict = 1\n", "<no existe>"},
		{fileKVSet{}, login, probes.Params{"path": login, "key": "PASS_MAX_DAYS", "value": "365"}, probes.Params{"path": login, "key": "UMASK", "value": "027"},
			"# comentario\nPASS_MAX_DAYS\t99999\nUMASK\t027\n", loginDefs},
		{sshdSet{}, sshdDropIn, probes.Params{"key": "X11Forwarding", "value": "no"}, probes.Params{"key": "PasswordAuthentication", "value": "no"},
			dropInHeader + "PasswordAuthentication no\n", "<no existe>"},
		{sudoersDefaults{}, sudoersDropIn, probes.Params{"option": "use_pty"}, probes.Params{"option": "env_reset"},
			dropInHeader + "Defaults env_reset\n", "<no existe>"},
	} {
		// Aplicar sshd y sudoers exige sshd y visudo: aquí se escribe a mano lo
		// mismo que escriben.
		change := func(p probes.Params) State {
			var settings []setting
			switch c.r.(type) {
			case sshdSet:
				settings = sshdSettings(p)
			case sudoersDefaults:
				settings = sudoersSettings(p)
			default:
				return cycle(t, c.r, p)
			}
			before, err := captureDropIn(c.file)
			if err != nil {
				t.Fatal(err)
			}
			content, err := readOr(c.file, dropInHeader)
			if err != nil {
				t.Fatal(err)
			}
			write(t, c.file, withSettings(content, settings))
			return roundTrip(t, before)
		}
		beforeA, beforeB := change(c.a), change(c.b)
		if err := c.r.Restore(context.Background(), c.a, beforeA); err != nil {
			t.Fatalf("%s: %v", c.r.Type(), err)
		}
		if got := read(t, c.file); got != c.onlyB {
			t.Errorf("%s: al deshacer el primero queda\n%s\nquiero\n%s", c.r.Type(), got, c.onlyB)
		}
		if err := c.r.Restore(context.Background(), c.b, beforeB); err != nil {
			t.Fatalf("%s: %v", c.r.Type(), err)
		}
		if got := read(t, c.file); got != c.neither {
			t.Errorf("%s: al deshacer los dos queda\n%s\nquiero\n%s", c.r.Type(), got, c.neither)
		}
	}
}

// Un equipo con los drop-ins de Bastion sigue con ellos: con otro nombre
// habría dos con los mismos ajustes.
func TestBastionDropIns(t *testing.T) {
	root := sandbox(t)
	write(t, filepath.Join(root, "proc/sys/kernel/kptr_restrict"), "0\n")
	p := probes.Params{"key": "kernel.kptr_restrict", "value": 2}
	bastion := filepath.Join(root, "etc/sysctl.d/99-zz-bastion.conf")
	const bastionHeader = "# Gestionado por Bastion (bastion harden). Para deshacer: bastion rollback\n"

	b := cycle(t, sysctlSet{}, p)
	if got := (sysctlSet{}).Describe(p, b); !strings.Contains(got, "/99-zz-adarve.conf)") {
		t.Errorf("un equipo nuevo usa el nombre de Adarve: %s", got)
	}
	if err := (sysctlSet{}).Restore(context.Background(), p, b); err != nil || read(t, sysctlDropIn) != "<no existe>" {
		t.Fatalf("restore: %v", err)
	}
	write(t, bastion, bastionHeader+"fs.suid_dumpable = 0\n")
	b = cycle(t, sysctlSet{}, p)
	if got := (sysctlSet{}).Describe(p, b); !strings.Contains(got, "/99-zz-bastion.conf)") {
		t.Errorf("con el de Bastion se sigue usando ese: %s", got)
	}
	if got := read(t, bastion); got != bastionHeader+"fs.suid_dumpable = 0\nkernel.kptr_restrict = 2\n" || read(t, sysctlDropIn) != "<no existe>" {
		t.Errorf("drop-in de Bastion:\n%s", got)
	}
	if err := (sysctlSet{}).Restore(context.Background(), p, b); err != nil || read(t, bastion) != bastionHeader+"fs.suid_dumpable = 0\n" {
		t.Errorf("restore: %v\n%s", err, read(t, bastion))
	}

	// Las instantáneas de entonces no guardan la ruta: era la de Bastion.
	for r, c := range map[Remediator]struct {
		p     probes.Params
		file  string
		state State
	}{
		sshdSet{}: {probes.Params{"key": "X11Forwarding", "value": "no"}, "etc/ssh/sshd_config.d/00-bastion.conf", State{"exists": false}},
		kmodBlock{}: {probes.Params{"name": "modulo-de-prueba"}, "etc/modprobe.d/bastion-modulo-de-prueba.conf",
			State{"file": map[string]any{"exists": false}}},
		sudoersDefaults{}: {probes.Params{"option": "use_pty"}, "etc/sudoers.d/00-bastion", State{"exists": false}},
	} {
		f := filepath.Join(root, c.file)
		write(t, f, bastionHeader+map[string]string{"sshd.set": "X11Forwarding no\n", "sudoers.defaults": "Defaults use_pty\n"}[r.Type()])
		if err := r.Restore(context.Background(), c.p, c.state); err != nil || read(t, f) != "<no existe>" {
			t.Errorf("%s: %v\n%s", r.Type(), err, read(t, f))
		}
		c.state["path"] = "/etc/passwd"
		if err := r.Restore(context.Background(), c.p, c.state); err == nil {
			t.Errorf("%s: una ruta ajena en la instantánea debe rechazarse", r.Type())
		}
	}
}

// kexec_load_disabled no se puede volver a poner a 0 hasta reiniciar: con el
// fichero como estaba, el cambio está deshecho. Un fallo lo dejaría pendiente
// para siempre y "adarve rollback" elegiría una y otra vez el mismo cambio.
func TestOneWaySysctl(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root puede escribir en un fichero de solo lectura")
	}
	root := sandbox(t)
	for key, wantErr := range map[string]bool{"kernel.kexec_load_disabled": false, "kernel.kptr_restrict": true} {
		p := probes.Params{"key": key, "value": 1}
		f := filepath.Join(root, "proc/sys", strings.ReplaceAll(key, ".", "/"))
		write(t, f, "0\n")
		b := cycle(t, sysctlSet{}, p)
		if err := os.Chmod(f, 0o444); err != nil { // el kernel rechaza la escritura
			t.Fatal(err)
		}
		if err := (sysctlSet{}).Restore(context.Background(), p, b); (err != nil) != wantErr {
			t.Errorf("%s: %v", key, err)
		}
		if got := read(t, sysctlDropIn); got != "<no existe>" {
			t.Errorf("%s: el drop-in debe quedar como estaba:\n%s", key, got)
		}
		if told := strings.Contains((sysctlSet{}).Describe(p, b), "al reiniciar"); told == wantErr {
			t.Errorf("%s: el plan debe avisar solo si no se puede deshacer en caliente", key)
		}
	}
}

// Sin systemd en marcha (un contenedor, WSL) no hay servicio que parar: el
// paso se omite y el resto del cambio sigue.
func TestDisableWithoutSystemd(t *testing.T) {
	sandbox(t)
	st, err := systemdDisable{}.Capture(context.Background(), probes.Params{"unit": "apport.service"})
	if err != nil || !Skipped(st) {
		t.Errorf("%v %v", st, err)
	}
}

// Una unidad que ya estaba enmascarada sigue así al deshacer el cambio.
func TestRestoreKeepsMaskedUnit(t *testing.T) {
	dir := t.TempDir()
	calls := filepath.Join(dir, "llamadas")
	write(t, filepath.Join(dir, "systemctl"), "#!/bin/sh\necho \"$@\" >> "+calls+"\n")
	if err := os.Chmod(filepath.Join(dir, "systemctl"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	p := probes.Params{"unit": "avahi-daemon.socket", "mask": true}
	for _, c := range []struct{ enabled, active, want string }{
		{"masked", "inactive", "<no existe>"},
		{"enabled", "active", "unmask -- avahi-daemon.socket\nenable -- avahi-daemon.socket\nstart -- avahi-daemon.socket\n"},
	} {
		_ = os.Remove(calls)
		if err := (systemdDisable{}).Restore(context.Background(), p, State{"enabled": c.enabled, "active": c.active}); err != nil {
			t.Fatal(err)
		}
		if got := read(t, calls); got != c.want {
			t.Errorf("%s: systemctl recibe\n%s\nquiero\n%s", c.enabled, got, c.want)
		}
	}
}

// Restaurar los permisos conserva setuid, setgid y sticky.
func TestRestoreSpecialModeBits(t *testing.T) {
	path := filepath.Join(t.TempDir(), "programa")
	write(t, path, "x")
	if err := os.Chmod(path, 0o755|os.ModeSetuid|os.ModeSticky); err != nil {
		t.Fatal(err)
	}
	p := probes.Params{"path": path, "mode": "2750"}
	b := cycle(t, fileMode{}, p)
	if st, _ := os.Stat(path); st.Mode() != 0o750|os.ModeSetgid {
		t.Errorf("al aplicar 2750 queda %v", st.Mode())
	}
	if got := (fileMode{}).Describe(p, b); !strings.Contains(got, "5755 → 2750") {
		t.Errorf("el plan debe enseñar todos los bits: %s", got)
	}
	if err := (fileMode{}).Restore(context.Background(), p, b); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(path); st.Mode() != 0o755|os.ModeSetuid|os.ModeSticky {
		t.Errorf("tras restaurar queda %v", st.Mode())
	}
	whole, err := captureFile(path)
	if err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(path)
	if err := restoreFile(path, roundTrip(t, whole)); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(path); st.Mode() != 0o755|os.ModeSetuid|os.ModeSticky {
		t.Errorf("tras restaurar el fichero entero queda %v", st.Mode())
	}
}

// Las instantáneas antiguas (sin "path") restauran el drop-in anterior,
// 60-bastion.conf; una ruta ajena se rechaza.
func TestSysctlLegacyDropInRestore(t *testing.T) {
	root := sandbox(t)
	write(t, filepath.Join(root, "proc/sys/kernel/kptr_restrict"), "2\n")
	write(t, sysctlLegacyDropIn, "kernel.kptr_restrict = 2\n")
	old := State{"runtime": "0", "file": map[string]any{"exists": false}}
	if err := (sysctlSet{}).Restore(context.Background(), probes.Params{"key": "kernel.kptr_restrict"}, old); err != nil {
		t.Fatal(err)
	}
	if got := read(t, sysctlLegacyDropIn); got != "<no existe>" {
		t.Errorf("el drop-in antiguo debería eliminarse:\n%s", got)
	}
	bad := State{"runtime": "0", "path": "/etc/passwd", "file": map[string]any{"exists": false}}
	if err := (sysctlSet{}).Restore(context.Background(), probes.Params{"key": "kernel.kptr_restrict"}, bad); err == nil {
		t.Error("una ruta ajena en la instantánea debe rechazarse")
	}
	if !strings.HasSuffix(sysctlDropIn, "99-zz-adarve.conf") {
		t.Errorf("el drop-in debe cargarse el último: %s", sysctlDropIn)
	}
}

// modprobe no puede bloquear lo que va compilado dentro del kernel: escribir
// el drop-in no cambiaría nada. El plan tiene que decir por qué no lo arregla,
// no que «ya está como se pide»: el control sigue fallando.
func TestKmodBuiltin(t *testing.T) {
	sandbox(t)
	rel, _ := os.ReadFile("/proc/sys/kernel/osrelease")
	b, err := os.ReadFile(filepath.Join("/lib/modules", strings.TrimSpace(string(rel)), "modules.builtin"))
	if err != nil {
		t.Skip("sin modules.builtin")
	}
	first, _, _ := strings.Cut(string(b), "\n")
	name := strings.TrimSuffix(filepath.Base(first), ".ko")
	if _, err := (kmodBlock{}).Capture(context.Background(), probes.Params{"name": name}); err == nil || !strings.Contains(err.Error(), "compilado dentro del kernel") {
		t.Errorf("%s: %v, quiero el motivo", name, err)
	}
	if _, err := (kmodBlock{}).Capture(context.Background(), probes.Params{"name": "no_existe"}); err != nil {
		t.Errorf("un módulo que no va compilado se bloquea: %v", err)
	}
}
