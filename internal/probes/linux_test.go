//go:build linux

package probes

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Ruby570bocadito/adarve/internal/platform"
)

// Un dpkg instalado en Fedora no conoce ningún paquete: allí no se le pregunta.
func TestPackageProbeFollowsDistro(t *testing.T) {
	if _, ok := sysTool("dpkg-query"); !ok {
		t.Skip("sin dpkg")
	}
	old := platform.PackageManager
	t.Cleanup(func() { platform.PackageManager = old })
	platform.PackageManager = func() string { return "dpkg" }
	if obs, err := (packageProbe{}).Collect(context.Background(), Params{"name": "dpkg"}); err != nil || !obs.Found {
		t.Fatalf("dpkg en Debian: %+v %v", obs, err)
	}
	platform.PackageManager = func() string { return "rpm" }
	obs, err := packageProbe{}.Collect(context.Background(), Params{"name": "dpkg"})
	if _, na := AsNotApplicable(err); !na && obs.Source != "rpm dpkg" {
		t.Errorf("en una distribución de RPM no se pregunta a dpkg: %+v %v", obs, err)
	}
}

// sshdHost pone un sshd de mentira, que falla sin root como el de verdad, y
// su configuración.
func sshdHost(t *testing.T, config string) (confDir string) {
	t.Helper()
	oldBin, oldConf := sshdBinaries, sshdConfigPath
	t.Cleanup(func() { sshdBinaries, sshdConfigPath = oldBin, oldConf })
	dir := t.TempDir()
	sshdBinaries, sshdConfigPath = []string{filepath.Join(dir, "sshd")}, filepath.Join(dir, "sshd_config")
	for f, content := range map[string]string{sshdBinaries[0]: "#!/bin/sh\nexit 1\n", sshdConfigPath: config} {
		if err := os.WriteFile(f, []byte(content), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// Tras «apt remove» queda sshd_config, pero no hay servidor que proteger.
func TestSSHDNotInstalled(t *testing.T) {
	sshdHost(t, "PermitRootLogin yes\n")
	if err := os.Remove(sshdBinaries[0]); err != nil {
		t.Fatal(err)
	}
	_, err := sshdProbe{}.Collect(context.Background(), Params{"key": "PermitRootLogin"})
	if _, na := AsNotApplicable(err); !na {
		t.Errorf("sin sshd instalado: %v, quiero «no aplica»", err)
	}
}

// Lo que no se puede leer deja el control sin evaluar. Antes contaba como un
// fichero vacío y se juzgaban los valores por defecto.
func TestSSHDUnreadableConfig(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root lo lee todo")
	}
	collect := func() error {
		_, err := sshdProbe{}.Collect(context.Background(), Params{"key": "PermitRootLogin"})
		return err
	}
	dir := sshdHost(t, "PermitRootLogin yes\n")
	if err := collect(); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(sshdConfigPath, 0); err != nil {
		t.Fatal(err)
	}
	if _, denied := AsPrivilege(collect()); !denied {
		t.Errorf("sshd_config solo para root: %v", collect())
	}
	drop := filepath.Join(dir, "sshd_config.d")
	sshdHost(t, "Include "+drop+"/*.conf\nPermitRootLogin no\n")
	if err := os.Mkdir(drop, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(drop, 0o700) })
	if _, denied := AsPrivilege(collect()); !denied {
		t.Errorf("sshd_config.d solo para root: %v", collect())
	}
}

// netConf crea un /proc/sys de mentira: cada fichero, con su valor.
func netConf(t *testing.T, files map[string]string) {
	t.Helper()
	old := procSys
	procSys = t.TempDir()
	t.Cleanup(func() { procSys = old })
	for f, v := range files {
		f = filepath.Join(procSys, f)
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte(v+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// Lo que vale es lo que aplica el kernel en cada interfaz: con conf/all y
// conf/default bien, eth0 puede seguir aceptando redirecciones.
func TestSysctlPerInterface(t *testing.T) {
	netConf(t, map[string]string{
		"net/ipv4/conf/all/accept_redirects":      "0",
		"net/ipv4/conf/default/accept_redirects":  "0",
		"net/ipv4/conf/eth0.100/accept_redirects": "1", // el nombre lleva un punto
		"net/ipv4/conf/tun0/accept_redirects":     "1",
		"net/ipv4/conf/tun0/forwarding":           "1", // router: hace falta que lo digan los dos
		"net/ipv4/conf/lo/accept_redirects":       "1",
		"net/ipv4/conf/all/arp_ignore":            "0",
		"net/ipv4/conf/default/arp_ignore":        "0",
	})
	collect := func(key string) (Observation, error) {
		return sysctlProbe{}.Collect(context.Background(), Params{"key": key})
	}
	obs, err := collect("net.ipv4.conf.*.accept_redirects")
	if err != nil {
		t.Fatal(err)
	}
	want := []Variant{{Value: 1, When: "eth0.100", Anyone: true}, {Value: 0, When: "tun0", Anyone: true}}
	if obs.Fields["value"] != 0 || !reflect.DeepEqual(obs.Variants, want) {
		t.Errorf("general %v, interfaces %+v, quiero 0 y %+v", obs.Fields["value"], obs.Variants, want)
	}
	if obs.Source != "sysctl net.ipv4.conf.*.accept_redirects (all=0, default=0)" {
		t.Errorf("fuente: %s", obs.Source)
	}
	if obs, err := collect("net.ipv6.conf.*.accept_ra"); err != nil || obs.Found {
		t.Errorf("sin IPv6 no hay valor: %+v %v", obs, err)
	}
	if _, err := collect("net.ipv4.conf.*.arp_ignore"); err == nil {
		t.Error("un parámetro que no se sabe combinar debe dar error, no un valor")
	}
}

// Dentro de un contenedor, el kernel es del host: allí ni se comprueba ni se
// puede arreglar. La red sí es suya.
func TestKernelParametersInContainer(t *testing.T) {
	netConf(t, map[string]string{"kernel/kptr_restrict": "0", "net/ipv4/tcp_syncookies": "1"})
	old := inContainer
	t.Cleanup(func() { inContainer = old })
	for _, container := range []bool{false, true} {
		inContainer = func() bool { return container }
		_, err := sysctlProbe{}.Collect(context.Background(), Params{"key": "kernel.kptr_restrict"})
		if _, na := AsNotApplicable(err); na != container {
			t.Errorf("kernel.kptr_restrict, contenedor=%v: %v", container, err)
		}
		if obs, err := (sysctlProbe{}).Collect(context.Background(), Params{"key": "net.ipv4.tcp_syncookies"}); err != nil || obs.Fields["value"] != "1" {
			t.Errorf("net.ipv4.tcp_syncookies, contenedor=%v: %+v %v", container, obs, err)
		}
		_, err = fileContentProbe{}.Collect(context.Background(), Params{"path": "/sys/module/apparmor/parameters/enabled"})
		if _, na := AsNotApplicable(err); na != container {
			t.Errorf("AppArmor, contenedor=%v: %v", container, err)
		}
	}
}

// Sin sudo no hay nada que revisar, y sin permiso para leer sudoers no se
// puede juzgar: nunca «no hay reglas».
func TestSudoersProbe(t *testing.T) {
	old := platform.SudoImplementation
	t.Cleanup(func() { platform.SudoImplementation = old })
	platform.SudoImplementation = func() string { return "" }
	if _, na := AsNotApplicable(collectErr(sudoersProbe{})); !na {
		t.Error("sin sudo no aplica")
	}
	platform.SudoImplementation = func() string { return platform.TagSudoClassic }
	if f, err := os.Open("/etc/sudoers"); err == nil {
		f.Close()
		t.Skip("sudoers se puede leer")
	} else if !os.IsPermission(err) {
		t.Skip("sin sudoers")
	}
	if _, denied := AsPrivilege(collectErr(sudoersProbe{})); !denied {
		t.Errorf("sin permiso: %v", collectErr(sudoersProbe{}))
	}
}

func collectErr(p Probe) error {
	_, err := p.Collect(context.Background(), Params{})
	return err
}

// Un módulo compilado dentro del kernel no tiene .ko: antes salía como «no
// disponible» y el control se daba por cumplido.
func TestBuiltinModule(t *testing.T) {
	root, oldDir, oldContainer := t.TempDir(), modulesDir, inContainer
	t.Cleanup(func() { modulesDir, inContainer = oldDir, oldContainer })
	modulesDir, inContainer = func() string { return root }, func() bool { return false }
	if err := os.MkdirAll(filepath.Join(root, "kernel/fs/cramfs"), 0o750); err != nil {
		t.Fatal(err)
	}
	for f, text := range map[string]string{"kernel/fs/cramfs/cramfs.ko.zst": "", "modules.builtin": "kernel/fs/ext4/ext4.ko\nkernel/drivers/usb/storage/usb-storage.ko\n"} {
		if err := os.WriteFile(filepath.Join(root, f), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for name, want := range map[string][2]bool{"usb-storage": {true, true}, "cramfs": {true, false}, "storage": {false, false}} {
		obs, err := kmodProbe{}.Collect(context.Background(), Params{"name": name})
		if err != nil {
			t.Fatal(err)
		}
		if obs.Fields["available"] != want[0] || strings.Contains(obs.Source, "dentro del kernel") != want[1] {
			t.Errorf("%s: %+v, quiero disponible=%v y compilado=%v", name, obs, want[0], want[1])
		}
		if want[1] && obs.Fields["loaded"] != true {
			t.Errorf("%s: compilado en el kernel siempre está cargado", name)
		}
	}
}
