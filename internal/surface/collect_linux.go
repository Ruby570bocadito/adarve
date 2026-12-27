//go:build linux

package surface

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Ruby570bocadito/adarve/internal/platform"
	"github.com/Ruby570bocadito/adarve/internal/probes"
)

// Collect recoge el inventario en Linux leyendo /proc y /etc; con root,
// también el firewall (nft e iptables-save, de solo lectura).
func Collect(ctx context.Context) (Inventory, error) {
	var inv Inventory
	var socks []procSocket
	for _, src := range []struct {
		file, proto string
		v6          bool
	}{{"tcp", "tcp", false}, {"tcp6", "tcp", true}, {"udp", "udp", false}, {"udp6", "udp", true}} {
		b, err := os.ReadFile("/proc/net/" + src.file)
		if err != nil {
			continue // sin IPv6, p. ej.
		}
		socks = append(socks, parseProcNet(string(b), src.proto, src.v6)...)
	}
	lo, hi := ephemeralRange()
	owners, complete := socketOwners()
	if !complete {
		inv.Notes = append(inv.Notes, "Sin root no se ven los procesos de otros usuarios: ejecuta con sudo para saber qué proceso abre cada puerto.")
	}
	kernel, _ := os.ReadFile("/proc/sys/kernel/osrelease")
	local := wslLocal(string(kernel), loopbackAddrs())
	units := sync.OnceValue(func() map[string]string {
		out, err := runTool(ctx, "systemctl", "show", "*.socket", "--property=Id,Listen,Triggers")
		if err != nil {
			return nil
		}
		return parseSocketUnits(string(out))
	})
	for _, s := range socks {
		l := s.Listener
		l.Ephemeral = l.Proto == "udp" && ephemeralUDP(l.Port, lo, hi)
		if local[l.Address] {
			l.Scope = ScopeLoopback
		}
		if pid, ok := owners[s.inode]; ok {
			l.PID = pid
			l.Process = processName(pid)
			if pid == 1 {
				// systemd guarda el puerto de un servicio que aún no ha arrancado:
				// quien atenderá, y lo que hay que comprobar, es ese servicio.
				if bin := serviceBinary(ctx, units()[l.Proto+"/"+strconv.Itoa(l.Port)]); bin != "" {
					l.Path, l.Process = bin, filepath.Base(bin)
				}
			}
		}
		inv.Listeners = append(inv.Listeners, l)
	}
	collectPackages(ctx, &inv)

	if b, err := os.ReadFile("/etc/exports"); err == nil {
		inv.Shares = append(inv.Shares, parseExports(string(b))...)
	}
	extra, _ := filepath.Glob("/etc/exports.d/*.exports")
	for _, f := range extra {
		if b, err := os.ReadFile(f); err == nil {
			inv.Shares = append(inv.Shares, parseExports(string(b))...)
		}
	}
	if b, err := os.ReadFile("/etc/samba/smb.conf"); err == nil {
		inv.Shares = append(inv.Shares, parseSmbConf(string(b))...)
	}

	passwd, err1 := os.ReadFile("/etc/passwd")
	group, err2 := os.ReadFile("/etc/group")
	if err1 == nil && err2 == nil {
		inv.Admins = parseLinuxAdmins(string(passwd), string(group))
	}

	if os.Geteuid() != 0 {
		inv.Notes = append(inv.Notes, "Sin root no se puede leer el firewall (nftables, iptables): ejecuta con sudo para saber qué puertos filtra.")
	} else if fw, err := collectNetfilter(ctx); err != nil {
		inv.Notes = append(inv.Notes, "No se pudo leer el firewall: los puertos se muestran sin filtrar. "+err.Error())
	} else {
		inv.Firewall = fw
		if u := fw.Uncovered(); len(u) > 0 {
			inv.Notes = append(inv.Notes, "Hay reglas que descartan tráfico antes de la cadena de entrada y no se evalúan ("+
				strings.Join(u, ", ")+"): algún puerto puede aparecer accesible sin estarlo.")
		}
	}
	return inv, nil
}

// loopbackAddrs son las direcciones de la interfaz de bucle.
func loopbackAddrs() []net.Addr {
	lo, err := net.InterfaceByName("lo")
	if err != nil {
		return nil
	}
	addrs, _ := lo.Addrs()
	return addrs
}

// serviceBinary es el ejecutable que arranca una unidad de systemd.
func serviceBinary(ctx context.Context, unit string) string {
	if unit == "" {
		return ""
	}
	out, err := runTool(ctx, "systemctl", "show", "--property=ExecStart", "--", unit)
	if err != nil {
		return ""
	}
	return parseExecStart(string(out))
}

// collectNetfilter lee el firewall del kernel. ufw y firewalld no tienen
// reglas propias: generan las de nftables o iptables, que son las que se
// aplican. iptables-save da más detalle de las tablas de iptables-nft
// (multiport, conntrack…) que nft, que las muestra opacas.
func collectNetfilter(ctx context.Context) (*Firewall, error) {
	nft, nftErr := runTool(ctx, "nft", "-j", "list", "ruleset")
	save4, err4 := runTool(ctx, "iptables-save")
	save6, _ := runTool(ctx, "ip6tables-save")
	if nftErr != nil && err4 != nil {
		return nil, errors.New("no se encontró nft ni iptables-save, o no respondieron: " + nftErr.Error())
	}
	fw, err := newLinuxFirewall(nft, string(save4), string(save6))
	if err == nil {
		fw.setPolicy(network())
	}
	return fw, err
}

// network dice si el equipo tiene IPv6 en la red y por qué interfaces sale.
func network() (v6 bool, wan []string) {
	routes, _ := os.ReadFile("/proc/net/route")
	addrs, _ := net.InterfaceAddrs()
	return hasIPv6(addrs), defaultInterfaces(string(routes))
}

// toolPath busca una herramienta del sistema primero en los directorios
// del sistema (sudo puede no tener /usr/sbin en el PATH, y un PATH ajeno
// podría suplantarla) y solo después en el PATH.
func toolPath(name string) (string, error) {
	for _, dir := range []string{"/usr/sbin", "/usr/bin", "/sbin", "/bin"} {
		if fi, e := os.Stat(filepath.Join(dir, name)); e == nil && !fi.IsDir() {
			return filepath.Join(dir, name), nil
		}
	}
	return exec.LookPath(name)
}

// runTool ejecuta una herramienta del sistema y falla si termina con error.
func runTool(ctx context.Context, name string, args ...string) ([]byte, error) {
	out, code, err := runToolCode(ctx, name, args...)
	if err == nil && code != 0 {
		err = fmt.Errorf("%s terminó con el código %d", name, code)
	}
	if err != nil {
		return nil, err
	}
	return out, nil
}

// runToolCode ejecuta una herramienta del sistema y devuelve su salida y su
// código de salida (dpkg-query y rpm terminan con 1 si algún fichero no es
// de ningún paquete, pero la salida de los demás vale).
func runToolCode(ctx context.Context, name string, args ...string) ([]byte, int, error) {
	path, err := toolPath(name)
	if err != nil {
		return nil, 0, err
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	var out bytes.Buffer
	cmd := exec.CommandContext(ctx, path, args...)
	probes.Isolate(cmd)
	cmd.Env = append(os.Environ(), "LC_ALL=C", "LANG=C")
	cmd.Stdout = &out
	err = cmd.Run()
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && ctx.Err() == nil {
		return out.Bytes(), exitErr.ExitCode(), nil
	}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		err = fmt.Errorf("%s no respondió a tiempo", name)
	}
	return out.Bytes(), 0, err
}

// collectPackages anota la ruta del ejecutable de cada proceso que escucha
// en la red y el paquete que lo instala. Lo que no es de ningún paquete no
// recibe actualizaciones de seguridad con el sistema.
func collectPackages(ctx context.Context, inv *Inventory) {
	type exe struct {
		path    string
		deleted bool
	}
	exes := map[int]exe{}
	var list, stale []string
	seen := map[string]bool{}
	for i := range inv.Listeners {
		l := &inv.Listeners[i]
		if l.Scope != ScopeNetwork || l.Ephemeral || l.PID <= 0 {
			continue
		}
		if l.Path == "" {
			e, ok := exes[l.PID]
			if !ok {
				e.path, e.deleted = exePath(l.PID)
				exes[l.PID] = e
			}
			l.Path = e.path
			if e.deleted {
				stale = appendOnce(stale, fmt.Sprintf("%s (%d/%s)", l.Process, l.Port, l.Proto))
			}
		}
		if l.Path != "" && !seen[l.Path] {
			seen[l.Path] = true
			list = append(list, l.Path)
		}
	}
	if len(stale) > 0 {
		inv.Notes = append(inv.Notes, "Se está ejecutando un fichero que ya no está en el disco: "+shortList(stale, 4)+
			". O se actualizó y falta reiniciar el servicio, o se borró después de arrancarlo. Lo que se dice de su paquete es del fichero que hay ahora.")
	}
	if len(list) == 0 {
		return
	}
	owners := packageOwners(ctx, list)
	if owners == nil {
		return // sin gestor de paquetes conocido
	}
	modified, err := modifiedFiles(ctx, owners)
	if err != nil {
		inv.Notes = append(inv.Notes, "No se ha podido comprobar si los programas a la escucha siguen siendo los que instaló su paquete: "+
			err.Error()+". Uno sustituido no se notaría.")
	}
	for i := range inv.Listeners {
		l := &inv.Listeners[i]
		if l.Path == "" {
			continue
		}
		switch pkg, ok := owners[l.Path]; {
		case ok && modified[l.Path]:
			l.Signature, l.Signer = SigModified, pkg
		case ok:
			l.Signature, l.Signer = SigPackage, pkg
		default:
			l.Signature = SigNoPackage
		}
	}
}

// modifiedFiles devuelve las rutas de owners cuyo contenido ya no coincide
// con la suma que registró su paquete (dpkg --verify o rpm -V). Ser de un
// paquete no basta: un binario sustituido sigue «perteneciendo» a él. Da error
// si la comprobación no se ha hecho.
func modifiedFiles(ctx context.Context, owners map[string]string) (map[string]bool, error) {
	var pkgs []string
	seen := map[string]bool{}
	for _, pkg := range owners {
		if !seen[pkg] && !strings.HasPrefix(pkg, "snap ") {
			seen[pkg] = true
			pkgs = append(pkgs, pkg)
		}
	}
	if len(pkgs) == 0 {
		return nil, nil
	}
	var out []byte
	var err error
	switch {
	case usesDpkg():
		var code int
		out, code, err = runToolCode(ctx, "dpkg", append([]string{"--verify", "--"}, pkgs...)...)
		if err == nil && code > 1 { // 1 es que algo no coincide; 2, que no se ha podido mirar
			err = fmt.Errorf("dpkg --verify terminó con el código %d", code)
		}
	case usesRPM():
		out, _, err = runToolCode(ctx, "rpm", append([]string{"-V", "--"}, pkgs...)...)
	default:
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	changed := parseVerify(string(out))
	modified := map[string]bool{}
	for p := range owners {
		// dpkg puede tener el fichero como /bin/x con /usr fusionado.
		if changed[p] || changed[usrMergeAlt(p)] {
			modified[p] = true
		}
	}
	return modified, nil
}

// exePath es la ruta del ejecutable de un proceso; deleted indica que ese
// fichero ya no está en el disco. Vacía si no se puede leer (sin root, los de
// otros usuarios) o si el proceso está en un contenedor o un chroot: su ruta
// no es la del sistema y sus paquetes no son los del equipo. Se nota en que su
// raíz es otra carpeta; el espacio de montaje no sirve para distinguirlos,
// porque systemd da uno propio a los servicios con PrivateTmp o ProtectSystem.
func exePath(pid int) (path string, deleted bool) {
	proc := "/proc/" + strconv.Itoa(pid)
	var ours, theirs syscall.Stat_t
	if syscall.Stat("/", &ours) != nil || syscall.Stat(proc+"/root/.", &theirs) != nil || ours.Dev != theirs.Dev || ours.Ino != theirs.Ino {
		return "", false
	}
	p, err := os.Readlink(proc + "/exe")
	if err != nil {
		return "", false
	}
	return strings.CutSuffix(p, " (deleted)")
}

// packageOwners devuelve el paquete de cada ruta que pertenece a alguno, o
// nil si el sistema no tiene un gestor de paquetes conocido.
func packageOwners(ctx context.Context, paths []string) map[string]string {
	owners := map[string]string{}
	var rest []string
	for _, p := range paths {
		if s := snapName(p); s != "" {
			owners[p] = "snap " + s
		} else {
			rest = append(rest, p)
		}
	}
	if len(rest) == 0 {
		return owners
	}
	switch {
	case usesDpkg():
		out, _, err := runToolCode(ctx, "dpkg-query", append([]string{"-S", "--"}, rest...)...)
		if err != nil {
			return nil
		}
		found := parseDpkgSearch(string(out))
		// Con /usr fusionado, dpkg puede tener el fichero como /bin/x.
		alt := map[string]string{}
		var alts []string
		for _, p := range rest {
			if a := usrMergeAlt(p); a != "" && found[p] == "" {
				alt[a] = p
				alts = append(alts, a)
			}
		}
		if len(alts) > 0 {
			if out, _, err := runToolCode(ctx, "dpkg-query", append([]string{"-S", "--"}, alts...)...); err == nil {
				for a, pkg := range parseDpkgSearch(string(out)) {
					if p, ok := alt[a]; ok {
						found[p] = pkg
					}
				}
			}
		}
		for _, p := range rest {
			if pkg := found[p]; pkg != "" {
				owners[p] = pkg
			}
		}
	case usesRPM():
		for _, p := range rest {
			out, code, err := runToolCode(ctx, "rpm", "-qf", "--qf", "%{NAME}\n", "--", p)
			if err != nil {
				return nil
			}
			if pkgs := parseRpmQuery([]string{p}, strings.SplitN(string(out), "\n", 2)[0]); code == 0 && pkgs[p] != "" {
				owners[p] = pkgs[p]
			}
		}
	case hasTool("pacman"):
		for _, p := range rest {
			out, code, err := runToolCode(ctx, "pacman", "-Qqo", "--", p)
			if err != nil {
				return nil
			}
			if name := strings.TrimSpace(string(out)); code == 0 && name != "" && !strings.Contains(name, " ") {
				owners[p] = name
			}
		}
	default:
		return nil
	}
	return owners
}

// usesDpkg y usesRPM eligen la base de datos de paquetes de la distribución y,
// si no es conocida, la de la herramienta que haya.
func usesDpkg() bool { return platform.PackageManager() != "rpm" && hasTool("dpkg-query") }
func usesRPM() bool  { return platform.PackageManager() != "dpkg" && hasTool("rpm") }

func hasTool(name string) bool {
	_, err := toolPath(name)
	return err == nil
}

// socketOwners asocia el inodo de cada socket con el PID que lo tiene
// abierto. complete es false si algún proceso no se pudo inspeccionar.
func socketOwners() (map[string]int, bool) {
	owners := map[string]int{}
	complete := true
	procs, err := os.ReadDir("/proc")
	if err != nil {
		return owners, false
	}
	for _, p := range procs {
		pid, err := strconv.Atoi(p.Name())
		if err != nil {
			continue
		}
		fdDir := filepath.Join("/proc", p.Name(), "fd")
		fds, err := os.ReadDir(fdDir)
		if err != nil {
			if errors.Is(err, fs.ErrPermission) {
				complete = false
			}
			continue
		}
		for _, fd := range fds {
			target, err := os.Readlink(filepath.Join(fdDir, fd.Name()))
			if err != nil || !strings.HasPrefix(target, "socket:[") {
				continue
			}
			addOwner(owners, strings.TrimSuffix(strings.TrimPrefix(target, "socket:["), "]"), pid)
		}
	}
	return owners, complete
}

// addOwner apunta un proceso como dueño de un socket. PID 1 solo cuenta si no
// lo tiene nadie más: con la activación por socket, systemd lo sigue teniendo
// abierto cuando quien atiende es ya el servicio.
func addOwner(owners map[string]int, inode string, pid int) {
	if old, ok := owners[inode]; !ok || old == 1 {
		owners[inode] = pid
	}
}

// ephemeralRange es el rango de puertos locales que el kernel asigna a los
// clientes (net.ipv4.ip_local_port_range; por defecto 32768-60999).
func ephemeralRange() (int, int) {
	b, err := os.ReadFile("/proc/sys/net/ipv4/ip_local_port_range")
	if err == nil {
		if f := strings.Fields(string(b)); len(f) == 2 {
			lo, err1 := strconv.Atoi(f[0])
			hi, err2 := strconv.Atoi(f[1])
			if err1 == nil && err2 == nil && lo > 0 && hi >= lo {
				return lo, hi
			}
		}
	}
	return 32768, 60999
}

func processName(pid int) string {
	b, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "comm"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}
