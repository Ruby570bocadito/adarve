//go:build linux

package probes

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/Ruby570bocadito/adarve/internal/platform"
)

func init() {
	Register(sysctlProbe{})
	Register(fileProbe{})
	Register(sshdProbe{})
	Register(kmodProbe{})
	Register(systemdProbe{})
	Register(mountProbe{})
	Register(packageProbe{})
	Register(sudoersProbe{})
	Register(accountsProbe{})
	Register(aptConfigProbe{})
	fromHost = func(path string) bool { return strings.HasPrefix(path, "/sys/") && inContainer() }
}

// inContainer detecta si Adarve se ejecuta dentro de un contenedor. En ese
// caso los controles del kernel pertenecen al host y no aplican.
var inContainer = platform.InContainer

// sysTool devuelve la ruta absoluta de una herramienta del sistema. Nunca
// se busca en el PATH, para que no se pueda suplantar.
func sysTool(name string) (string, bool) {
	for _, d := range []string{"/usr/bin", "/bin", "/usr/sbin", "/sbin"} {
		p := filepath.Join(d, name)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, true
		}
	}
	return "", false
}

// --- sysctl: parámetros del kernel en ejecución ----------------------------

// procSys es /proc/sys. Variable para las pruebas.
var procSys = "/proc/sys"

type sysctlProbe struct{}

func (sysctlProbe) Name() string         { return "sysctl" }
func (sysctlProbe) DefaultField() string { return "value" }

func (sysctlProbe) Collect(_ context.Context, p Params) (Observation, error) {
	if err := p.Require("key"); err != nil {
		return Observation{}, err
	}
	key := p.String("key")
	// Los contenedores solo tienen red propia: el resto de parámetros es el
	// kernel del host.
	if inContainer() && !strings.HasPrefix(key, "net.ipv4.") && !strings.HasPrefix(key, "net.ipv6.") {
		return Observation{}, NotApplicable("el kernel lo configura el host, no el contenedor")
	}
	path, src := filepath.Join(procSys, strings.ReplaceAll(key, ".", "/")), "sysctl "+key
	if strings.Contains(key, ".conf.*.") {
		return sysctlInterfaces(path, src)
	}
	v, err := readSysctl(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Observation{Found: false, Source: src}, nil
	}
	if err != nil {
		return Observation{}, err
	}
	return Observation{Found: true, Source: src, Fields: map[string]any{"value": v}}, nil
}

func readSysctl(path string) (string, error) {
	b, err := os.ReadFile(path)
	return strings.Join(strings.Fields(string(b)), " "), err
}

// sysctlInterfaces lee un parámetro de red de todas las interfaces
// (net.ipv4.conf.*.rp_filter) y calcula el valor que aplica el kernel, que
// combina el de conf/all con el de cada una. El valor general es el de una
// interfaz nueva (conf/default). Las que ya hay van como variantes, porque
// conservan el suyo aunque cambie default.
func sysctlInterfaces(pattern, src string) (Observation, error) {
	dir, name := filepath.Dir(filepath.Dir(pattern)), filepath.Base(pattern)
	family := filepath.Base(filepath.Dir(dir))
	number := func(iface, name string) (int, error) {
		v, err := readSysctl(filepath.Join(dir, iface, name))
		if err != nil {
			return 0, err
		}
		return strconv.Atoi(v)
	}
	all, err := number("all", name)
	if errors.Is(err, fs.ErrNotExist) {
		return Observation{Found: false, Source: src}, nil
	}
	if err != nil {
		return Observation{}, err
	}
	ifaces, err := os.ReadDir(dir)
	if err != nil {
		return Observation{}, err
	}
	obs := Observation{Found: true, Source: src}
	for _, e := range ifaces {
		iface := e.Name()
		if iface == "all" || iface == "lo" { // a lo no llega nada de la red
			continue
		}
		own, err := number(iface, name)
		if errors.Is(err, fs.ErrNotExist) {
			continue // la interfaz acaba de desaparecer
		}
		if err != nil {
			return Observation{}, err
		}
		forwarding, err := number(iface, "forwarding")
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return Observation{}, err
		}
		v, ok := effectiveSysctl(family, name, all, own, forwarding != 0)
		if !ok {
			return Observation{}, fmt.Errorf("no se sabe cómo combina el kernel %s con conf/all", name)
		}
		if iface == "default" {
			obs.Fields = map[string]any{"value": v}
			obs.Source += fmt.Sprintf(" (all=%d, default=%d)", all, own)
			continue
		}
		obs.Variants = append(obs.Variants, Variant{Value: v, When: iface, Anyone: true})
	}
	return obs, nil
}

// --- file: existencia, permisos y propietario ------------------------------

type fileProbe struct{}

func (fileProbe) Name() string         { return "file" }
func (fileProbe) DefaultField() string { return "mode" }

func (fileProbe) Collect(_ context.Context, p Params) (Observation, error) {
	paths := p.Strings("path")
	if len(paths) == 0 {
		return Observation{}, errors.New("faltan parámetros: path")
	}
	// Con varias rutas se usa la primera que exista (p. ej. grub vs grub2).
	for _, path := range paths {
		st, err := os.Stat(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return Observation{}, err
		}
		fields := map[string]any{
			"exists": true,
			"mode":   fmt.Sprintf("%04o", unixMode(st.Mode())),
			"type":   fileType(st.Mode()),
			"size":   st.Size(),
		}
		if sys, ok := st.Sys().(*syscall.Stat_t); ok {
			fields["uid"] = int(sys.Uid)
			fields["gid"] = int(sys.Gid)
			fields["owner"] = lookupUser(sys.Uid)
			fields["group"] = lookupGroup(sys.Gid)
		}
		return Observation{Found: true, Source: path, Fields: fields}, nil
	}
	return Observation{Found: false, Source: strings.Join(paths, " | ")}, nil
}

func unixMode(m fs.FileMode) uint32 {
	v := uint32(m.Perm())
	if m&fs.ModeSetuid != 0 {
		v |= 0o4000
	}
	if m&fs.ModeSetgid != 0 {
		v |= 0o2000
	}
	if m&fs.ModeSticky != 0 {
		v |= 0o1000
	}
	return v
}

func fileType(m fs.FileMode) string {
	switch {
	case m.IsDir():
		return "dir"
	case m&fs.ModeSymlink != 0:
		return "symlink"
	case m.IsRegular():
		return "file"
	}
	return "other"
}

func lookupUser(uid uint32) string {
	if u, err := user.LookupId(strconv.Itoa(int(uid))); err == nil {
		return u.Username
	}
	return strconv.Itoa(int(uid))
}

func lookupGroup(gid uint32) string {
	if g, err := user.LookupGroupId(strconv.Itoa(int(gid))); err == nil {
		return g.Name
	}
	return strconv.Itoa(int(gid))
}

// --- sshd: configuración EFECTIVA del servidor OpenSSH --------------------

// Rutas de sshd. Variables para las pruebas.
var (
	sshdBinaries   = []string{"/usr/sbin/sshd", "/usr/bin/sshd", "/sbin/sshd"}
	sshdConfigPath = "/etc/ssh/sshd_config"
)

type sshdProbe struct{}

func (sshdProbe) Name() string         { return "sshd" }
func (sshdProbe) DefaultField() string { return "value" }

type sshdConfig struct {
	values  map[string]string
	matches []sshdBlock
	source  string
}

func (sshdProbe) Collect(ctx context.Context, p Params) (Observation, error) {
	if err := p.Require("key"); err != nil {
		return Observation{}, err
	}
	cfg, err := cached(ctx, "sshd", func() (sshdConfig, error) { return loadSSHD(ctx) })
	if err != nil {
		return Observation{}, err
	}
	key := strings.ToLower(p.String("key"))
	v, when, ok, variants := sshdLookup(cfg.values, cfg.matches, key)
	obs := Observation{Found: ok, Source: cfg.source + " → " + key, Variants: variants}
	if when != "" {
		obs.Source += " (" + when + ")"
	}
	if ok {
		obs.Fields = map[string]any{"value": v}
	}
	return obs, nil
}

func loadSSHD(ctx context.Context) (sshdConfig, error) {
	bin := ""
	for _, c := range sshdBinaries {
		if _, err := os.Stat(c); err == nil {
			bin = c
			break
		}
	}
	if bin == "" { // sshd_config puede quedar de un paquete desinstalado
		return sshdConfig{}, NotApplicable("el servidor OpenSSH no está instalado")
	}
	// Preferimos "sshd -T": es la configuración que sshd usa de verdad,
	// incluidos los valores por defecto y los ficheros Include. Los bloques
	// Match no los muestra: esos se leen siempre del fichero.
	blocks, err := parseSSHDConfig(sshdConfigPath, func(path string) (string, error) {
		b, err := readFileLimited(path)
		return string(b), err
	}, globReadable)
	res, testErr := runCmd(ctx, bin, "-T")
	if testErr == nil && res.ExitCode == 0 && strings.Contains(res.Stdout, "permitrootlogin") &&
		(err == nil || errors.Is(err, fs.ErrNotExist)) {
		cfg := sshdConfig{values: parseSSHDTest(res.Stdout), source: "sshd -T"}
		if err == nil {
			cfg.matches = blocks[1:]
		}
		return cfg, nil
	}
	if err != nil {
		return sshdConfig{}, permissionErr(err, "la configuración de sshd ("+err.Error()+")")
	}
	return sshdConfig{values: blocks[0].values, matches: blocks[1:], source: sshdConfigPath}, nil
}

// globReadable es filepath.Glob, pero da error si no puede leer la carpeta:
// Glob devuelve lo mismo que si estuviera vacía.
func globReadable(pattern string) ([]string, error) {
	if !strings.ContainsAny(pattern, "*?[") {
		return []string{pattern}, nil
	}
	if _, err := os.ReadDir(filepath.Dir(pattern)); errors.Is(err, fs.ErrPermission) {
		return nil, err
	}
	return filepath.Glob(pattern)
}

// --- kmod: módulos del kernel ----------------------------------------------

type kmodProbe struct{}

func (kmodProbe) Name() string         { return "kmod" }
func (kmodProbe) DefaultField() string { return "loaded" }

var modprobeDirs = []string{"/etc/modprobe.d", "/run/modprobe.d", "/usr/local/lib/modprobe.d", "/lib/modprobe.d", "/usr/lib/modprobe.d"}

func (kmodProbe) Collect(ctx context.Context, p Params) (Observation, error) {
	if err := p.Require("name"); err != nil {
		return Observation{}, err
	}
	if inContainer() {
		return Observation{}, NotApplicable("los módulos del kernel pertenecen al host (ejecución en contenedor)")
	}
	name := normModule(p.String("name"))

	loaded := false
	if b, err := os.ReadFile("/proc/modules"); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			if f := strings.Fields(line); len(f) > 0 && normModule(f[0]) == name {
				loaded = true
				break
			}
		}
	}

	available, err := cached(ctx, "kmod-index", buildModuleIndex)
	if err != nil {
		return Observation{}, err
	}

	var texts []string
	for _, d := range modprobeDirs {
		files, _ := filepath.Glob(filepath.Join(d, "*.conf"))
		for _, f := range files {
			if b, err := readFileLimited(f); err == nil {
				texts = append(texts, string(b))
			}
		}
	}
	installDisabled, blacklisted, installCmd := modprobeDirectives(texts, name)

	source, builtin := "módulo "+name, BuiltinModule(name)
	if builtin {
		source += " (compilado dentro del kernel)"
	}
	return Observation{Found: true, Source: source, Fields: map[string]any{
		"loaded":           loaded || builtin,
		"available":        available[name] || builtin,
		"install_disabled": installDisabled,
		"install_command":  installCmd,
		"blacklisted":      blacklisted,
	}}, nil
}

// modulesDir es la carpeta con los módulos del kernel en marcha. Variable para
// las pruebas.
var modulesDir = func() string {
	rel, err := os.ReadFile("/proc/sys/kernel/osrelease")
	if err != nil {
		return ""
	}
	return filepath.Join("/lib/modules", strings.TrimSpace(string(rel)))
}

// BuiltinModule indica si un módulo va compilado dentro del kernel: funciona
// siempre y modprobe no lo puede bloquear ni descargar.
func BuiltinModule(name string) bool {
	b, err := os.ReadFile(filepath.Join(modulesDir(), "modules.builtin"))
	if err != nil {
		return false
	}
	for _, l := range strings.Split(string(b), "\n") {
		if normModule(strings.TrimSuffix(filepath.Base(l), ".ko")) == normModule(name) {
			return true
		}
	}
	return false
}

// buildModuleIndex recorre la carpeta de módulos una vez por escaneo.
func buildModuleIndex() (map[string]bool, error) {
	idx := map[string]bool{}
	_ = filepath.WalkDir(modulesDir(), func(path string, d fs.DirEntry, err error) error { // #nosec G703 -- /lib/modules/<versión del kernel>, que da el propio kernel
		if err != nil || d.IsDir() {
			return nil
		}
		base := d.Name()
		if i := strings.Index(base, ".ko"); i > 0 {
			idx[normModule(base[:i])] = true
		}
		return nil
	})
	return idx, nil
}

// --- systemd: estado de unidades -------------------------------------------

type systemdProbe struct{}

func (systemdProbe) Name() string         { return "systemd" }
func (systemdProbe) DefaultField() string { return "enabled" }

func (systemdProbe) Collect(ctx context.Context, p Params) (Observation, error) {
	if err := p.Require("unit"); err != nil {
		return Observation{}, err
	}
	if _, err := os.Stat("/run/systemd/system"); err != nil {
		return Observation{}, NotApplicable("systemd no está en ejecución en este sistema")
	}
	unit := p.String("unit")
	systemctl, ok := sysTool("systemctl")
	if !ok {
		return Observation{}, NotApplicable("no se encontró systemctl")
	}
	res, err := runCmd(ctx, systemctl, "show", "--property=LoadState,ActiveState,UnitFileState", "--", unit)
	if err != nil {
		return Observation{}, err
	}
	props := map[string]string{}
	for _, line := range strings.Split(res.Stdout, "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(line), "="); ok {
			props[k] = v
		}
	}
	src := "systemctl " + unit
	if props["LoadState"] == "not-found" || props["LoadState"] == "" {
		return Observation{Found: false, Source: src}, nil
	}
	return Observation{Found: true, Source: src, Fields: map[string]any{
		"load_state": props["LoadState"],
		"active":     props["ActiveState"],
		"enabled":    props["UnitFileState"],
	}}, nil
}

// --- mount: opciones de montaje ----------------------------------------------

type mountProbe struct{}

func (mountProbe) Name() string         { return "mount" }
func (mountProbe) DefaultField() string { return "options" }

func (mountProbe) Collect(ctx context.Context, p Params) (Observation, error) {
	if err := p.Require("path"); err != nil {
		return Observation{}, err
	}
	entries, err := cached(ctx, "mountinfo", func() ([]mountEntry, error) {
		b, err := os.ReadFile("/proc/self/mountinfo")
		if err != nil {
			return nil, err
		}
		return parseMountinfo(string(b)), nil
	})
	if err != nil {
		return Observation{}, err
	}
	path := p.String("path")
	e, ok := findMount(entries, path)
	src := "mountinfo " + path
	if !ok {
		return Observation{Found: false, Source: src, Fields: map[string]any{"mounted": false}}, nil
	}
	opts := make([]any, len(e.Options))
	for i, o := range e.Options {
		opts[i] = o
	}
	return Observation{Found: true, Source: src, Fields: map[string]any{
		"mounted": true,
		"options": opts,
		"fstype":  e.FSType,
		"source":  e.Source,
	}}, nil
}

// --- package: paquetes instalados (dpkg / rpm) ------------------------------

type packageProbe struct{}

func (packageProbe) Name() string         { return "package" }
func (packageProbe) DefaultField() string { return "installed" }

func (packageProbe) Collect(ctx context.Context, p Params) (Observation, error) {
	if err := p.Require("name"); err != nil {
		return Observation{}, err
	}
	name, manager := p.String("name"), platform.PackageManager()
	if dpkg, ok := sysTool("dpkg-query"); ok && manager != "rpm" {
		res, err := runCmd(ctx, dpkg, "-W", "-f=${db:Status-Abbrev}|${Version}", "--", name)
		if err != nil {
			return Observation{}, err
		}
		status, ver, _ := strings.Cut(res.Stdout, "|")
		return pkgObs("dpkg "+name, res.ExitCode == 0 && dpkgInstalled(status), ver), nil
	}
	if rpm, ok := sysTool("rpm"); ok && manager != "dpkg" {
		res, err := runCmd(ctx, rpm, "-q", "--qf", "%{VERSION}-%{RELEASE}", "--", name)
		if err != nil {
			return Observation{}, err
		}
		return pkgObs("rpm "+name, res.ExitCode == 0, strings.TrimSpace(res.Stdout)), nil
	}
	return Observation{}, NotApplicable("no se encontró dpkg ni rpm")
}

func pkgObs(src string, installed bool, ver string) Observation {
	if !installed {
		return Observation{Found: false, Source: src, Fields: map[string]any{"installed": false}}
	}
	return Observation{Found: true, Source: src, Fields: map[string]any{"installed": true, "version": ver}}
}

// --- sudoers: quién puede usar sudo y cómo ----------------------------------

type sudoersProbe struct{}

func (sudoersProbe) Name() string         { return "sudoers" }
func (sudoersProbe) DefaultField() string { return "grants" }

func (sudoersProbe) Collect(context.Context, Params) (Observation, error) {
	impl, file := platform.SudoImplementation(), "/etc/sudoers"
	if impl == "" {
		return Observation{}, NotApplicable("sudo no está instalado")
	}
	if impl == platform.TagSudoRS {
		if _, err := os.Stat("/etc/sudoers-rs"); err == nil { // si existe, sudo-rs solo lee este
			file = "/etc/sudoers-rs"
		}
	}
	var files []string
	read := func(p string) (string, error) {
		b, err := readFileLimited(p)
		if errors.Is(err, fs.ErrNotExist) {
			return "", nil
		}
		files = append(files, p)
		return decodeText(b), permissionErr(err, p)
	}
	lines, err := parseSudoers(file, read, func(dir string) ([]string, error) {
		entries, err := os.ReadDir(dir)
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		var names []string
		for _, e := range entries {
			if !e.IsDir() {
				names = append(names, e.Name())
			}
		}
		return names, permissionErr(err, dir)
	})
	if err != nil {
		return Observation{}, err
	}
	group, err := readFileLimited("/etc/group")
	if err != nil {
		return Observation{}, err
	}
	pty := impl == platform.TagSudoRS || sudoUsesPTY(platform.SudoVersion())
	fields := sudoersFacts(lines, pty)
	fields["grants"] = append(adminGroups(string(group), lines), fields["grants"].([]string)...)
	return Observation{Found: true, Source: strings.Join(files, ", "), Fields: fields}, nil
}

// --- accounts: cuentas locales que pueden abrir sesión ------------------------

type accountsProbe struct{}

func (accountsProbe) Name() string         { return "accounts" }
func (accountsProbe) DefaultField() string { return "login" }

func (accountsProbe) Collect(context.Context, Params) (Observation, error) {
	b, err := readFileLimited("/etc/passwd")
	if err != nil {
		return Observation{}, err
	}
	return Observation{Found: true, Source: "/etc/passwd", Fields: map[string]any{"login": loginAccounts(decodeText(b))}}, nil
}

// --- apt_config: opciones de APT con su valor final ---------------------------

type aptConfigProbe struct{}

func (aptConfigProbe) Name() string         { return "apt_config" }
func (aptConfigProbe) DefaultField() string { return "value" }

func (aptConfigProbe) Collect(ctx context.Context, p Params) (Observation, error) {
	if err := p.Require("key"); err != nil {
		return Observation{}, err
	}
	bin, ok := sysTool("apt-config")
	if !ok {
		return Observation{}, NotApplicable("no se encontró apt-config")
	}
	dump, err := cached(ctx, "apt-config", func() (string, error) {
		res, err := runCmd(ctx, bin, "dump")
		if err == nil && res.ExitCode != 0 {
			err = fmt.Errorf("apt-config: %s", truncate(strings.TrimSpace(res.Stderr), 200))
		}
		return res.Stdout, err
	})
	if err != nil {
		return Observation{}, err
	}
	value, found := aptOption(dump, p.String("key"))
	return Observation{Found: found, Source: "apt-config " + p.String("key"), Fields: map[string]any{"value": value}}, nil
}
