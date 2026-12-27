//go:build linux

package remediate

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Ruby570bocadito/adarve/internal/platform"
	"github.com/Ruby570bocadito/adarve/internal/probes"
)

func init() {
	Register(sysctlSet{})
	Register(sshdSet{})
	Register(kmodBlock{})
	Register(systemdDisable{})
	Register(fileMode{})
	Register(fileKVSet{})
	Register(sudoersDefaults{})
}

// Rutas de los ficheros drop-in que gestiona Adarve. Son variables para
// poder redirigirlas en los tests. Un equipo que ya tenga los de Bastion (el
// nombre anterior de Adarve) los sigue usando: ver inUse.
//
// El drop-in de sysctl se llama 99-zz-adarve.conf para cargarse el ÚLTIMO
// (systemd-sysctl y "sysctl --system" ordenan por nombre todos los
// directorios; /etc/sysctl.conf llega como 99-sysctl.conf): así un valor
// contrario en otro fichero no deshace el ajuste al reiniciar. Las primeras
// versiones usaban 60-bastion.conf y sus instantáneas no guardan la ruta.
var (
	sysctlDropIn       = "/etc/sysctl.d/99-zz-adarve.conf"
	sysctlLegacyDropIn = "/etc/sysctl.d/60-bastion.conf"
	procSys            = "/proc/sys"
	sshdConfig         = "/etc/ssh/sshd_config"
	sshdDropIn         = "/etc/ssh/sshd_config.d/00-adarve.conf"
	modprobeDir        = "/etc/modprobe.d"
	sudoersDropIn      = "/etc/sudoers.d/00-adarve"
	ufwSysctl          = "/etc/ufw/sysctl.conf"
	systemdRunning     = "/run/systemd/system" // solo existe con systemd en marcha
)

const dropInHeader = "# Gestionado por Adarve (adarve harden). Para deshacer: adarve rollback\n"

func run(ctx context.Context, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	probes.Isolate(cmd)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("%s %s: %v: %s", name, strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

// ---- nombre de los drop-ins ---------------------------------------------

// bastionPath es el nombre que tenía un drop-in con Bastion.
func bastionPath(path string) string {
	return filepath.Join(filepath.Dir(path), strings.Replace(filepath.Base(path), "adarve", "bastion", 1))
}

// inUse es el drop-in en el que hay que escribir: el de Bastion si el equipo
// lo tiene. Con los dos a la vez, sus ajustes competirían.
func inUse(path string) string {
	if old := firstExisting([]string{bastionPath(path)}); old != "" {
		return old
	}
	return path
}

// captureDropIn captura el drop-in en uso y guarda cuál es.
func captureDropIn(path string) (State, error) {
	path = inUse(path)
	s, err := captureFile(path)
	if err != nil {
		return nil, err
	}
	s["path"] = path
	return s, nil
}

// capturedPath es el drop-in que se capturó en before. Sin ruta, es una
// instantánea anterior al cambio de nombre. Solo admite esos dos: before se
// lee de disco y rollback escribe como root.
func capturedPath(before State, path string) (string, error) {
	p, _ := before["path"].(string)
	switch p {
	case "":
		return bastionPath(path), nil
	case path, bastionPath(path):
		return p, nil
	}
	return "", fmt.Errorf("fichero desconocido en la instantánea: %q", p)
}

// pathText es ese fichero, o por qué no vale, para describir el cambio.
func pathText(path string, err error) string {
	if err != nil {
		return err.Error()
	}
	return path
}

// ---- estado de ficheros -------------------------------------------------

// Go guarda setuid, setgid y sticky en bits distintos de los de chmod, y
// os.Chmod no hace caso de los de chmod.
var specialBits = map[uint32]fs.FileMode{0o4000: fs.ModeSetuid, 0o2000: fs.ModeSetgid, 0o1000: fs.ModeSticky}

// chmodBits son los permisos de m como los escribe chmod (4755, 1777…).
func chmodBits(m fs.FileMode) float64 {
	bits := uint32(m.Perm())
	for b, f := range specialBits {
		if m&f != 0 {
			bits |= b
		}
	}
	return float64(bits)
}

// goMode son esos permisos como los espera os.Chmod.
func goMode(chmod float64) fs.FileMode {
	m := fs.FileMode(chmod).Perm()
	for b, f := range specialBits {
		if uint32(chmod)&b != 0 {
			m |= f
		}
	}
	return m
}

func captureFile(path string) (State, error) {
	st, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return State{"exists": false}, nil
	}
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	s := State{"exists": true, "content": base64.StdEncoding.EncodeToString(b), "mode": chmodBits(st.Mode())}
	if sys, ok := st.Sys().(*syscall.Stat_t); ok {
		s["uid"], s["gid"] = float64(sys.Uid), float64(sys.Gid)
	}
	return s, nil
}

func restoreFile(path string, s State) error {
	if s == nil {
		return nil
	}
	if exists, _ := s["exists"].(bool); !exists {
		err := os.Remove(path)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	content, err := base64.StdEncoding.DecodeString(fmt.Sprint(s["content"]))
	if err != nil {
		return err
	}
	mode := goMode(num(s["mode"]))
	uid, gid := -1, -1
	if _, ok := s["uid"]; ok {
		uid, gid = int(num(s["uid"])), int(num(s["gid"]))
	}
	return writeAtomic(path, content, mode, uid, gid)
}

// writeAtomic escribe en un temporal del mismo directorio y lo renombra.
// El propietario solo se fija como root: sin privilegios chown fallaría
// siempre y el fichero queda de todos modos a nombre de quien lo escribe
// (es lo que pasa en las pruebas, que no se ejecutan como root).
func writeAtomic(path string, content []byte, mode fs.FileMode, uid, gid int) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".adarve-tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	_, err = f.Write(content)
	if err == nil {
		err = f.Sync() // a disco antes de renombrar: un corte no deja el fichero vacío
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	if uid >= 0 && os.Geteuid() == 0 {
		if err := os.Chown(tmp, uid, gid); err != nil {
			os.Remove(tmp)
			return err
		}
	}
	if err := os.Chmod(tmp, mode); err != nil { // después de chown, que quita setuid y setgid
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

// existingModeOwner devuelve permisos y propietario actuales (o los dados).
func existingModeOwner(path string, def fs.FileMode) (fs.FileMode, int, int) {
	st, err := os.Stat(path)
	if err != nil {
		return def, 0, 0
	}
	mode := goMode(chmodBits(st.Mode()))
	if sys, ok := st.Sys().(*syscall.Stat_t); ok {
		return mode, int(sys.Uid), int(sys.Gid)
	}
	return mode, -1, -1
}

// setting es un ajuste de una línea en un fichero que comparten varios
// controles: la línea que escribe Adarve y cómo reconocer las de esa clave.
type setting struct {
	line  string
	match func(line string) bool
}

// activeLines son las líneas de content (sin contar comentarios) que cumplen
// match.
func activeLines(content string, match func(string) bool) []string {
	var out []string
	for _, l := range strings.Split(content, "\n") {
		if t := strings.TrimSpace(l); t != "" && !strings.HasPrefix(t, "#") && match(t) {
			out = append(out, l)
		}
	}
	return out
}

// setLines sustituye las líneas activas que cumplen match (también las
// repetidas) por lines, o las añade al final si no había ninguna.
func setLines(content string, lines []string, match func(string) bool) string {
	var in, out []string
	if content = strings.TrimRight(content, "\n"); content != "" {
		in = strings.Split(content, "\n")
	}
	replaced := false
	for _, l := range in {
		if len(activeLines(l, match)) == 0 {
			out = append(out, l)
			continue
		}
		if !replaced {
			out = append(out, lines...)
			replaced = true
		}
	}
	if !replaced {
		out = append(out, lines...)
	}
	if len(out) == 0 {
		return ""
	}
	return strings.Join(out, "\n") + "\n"
}

// withSettings es content con los ajustes puestos.
func withSettings(content string, settings []setting) string {
	for _, s := range settings {
		content = setLines(content, []string{s.line}, s.match)
	}
	return content
}

// restoreSettings deshace unos ajustes en path. Si el fichero sigue como lo
// dejó el cambio, vuelve a quedar exactamente como estaba. Si después ha
// escrito alguien más, solo se devuelven las líneas de esas claves: con el
// fichero entero se perdería ese otro cambio y, al deshacer luego el otro,
// volvería este. newFile es lo que se escribe al crear el fichero.
func restoreSettings(path string, before State, newFile string, settings []setting) error {
	old := newFile
	if exists, _ := before["exists"].(bool); exists {
		b, err := base64.StdEncoding.DecodeString(fmt.Sprint(before["content"]))
		if err != nil {
			return err
		}
		old = string(b)
	}
	content, err := readOr(path, newFile)
	if err != nil {
		return err
	}
	if content == withSettings(old, settings) {
		return restoreFile(path, before)
	}
	for _, s := range settings {
		content = setLines(content, activeLines(old, s.match), s.match)
	}
	everything := func(string) bool { return true }
	if len(activeLines(content, everything)) == 0 && (content == "" || strings.HasPrefix(content, "# Gestionado por ")) {
		return restoreFile(path, State{"exists": false}) // solo queda la cabecera
	}
	mode, uid, gid := existingModeOwner(path, goMode(num(before["mode"])))
	return writeAtomic(path, []byte(content), mode, uid, gid)
}

// readOr lee path, o devuelve def si no existe.
func readOr(path, def string) (string, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return def, nil
	}
	return string(b), err
}

func num(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int:
		return float64(x)
	case uint32:
		return float64(x)
	case int64:
		return float64(x)
	}
	f, _ := strconv.ParseFloat(fmt.Sprint(v), 64)
	return f
}

// ---- sysctl.set -----------------------------------------------------------

type sysctlSet struct{}

func (sysctlSet) Type() string { return "sysctl.set" }

func sysctlPath(key string) string { return filepath.Join(procSys, strings.ReplaceAll(key, ".", "/")) }

func readSysctl(path string) (string, error) {
	b, err := os.ReadFile(path)
	return strings.Join(strings.Fields(string(b)), " "), err
}

// Una clave con «*» (net.ipv4.conf.*.rp_filter) es ese parámetro en todas las
// interfaces. Se lee y se escribe una a una: cambiar conf/default no llega a
// las que ya están configuradas.
func allInterfaces(key string) bool { return strings.Contains(key, ".conf.*.") }

func interfacePath(key, iface string) string {
	pattern := sysctlPath(key)
	return filepath.Join(filepath.Dir(filepath.Dir(pattern)), iface, filepath.Base(pattern))
}

// readInterfaces lee el valor de cada interfaz, incluidas all y default.
func readInterfaces(key string) (map[string]any, error) {
	if _, err := os.Stat(interfacePath(key, "all")); err != nil {
		return nil, err
	}
	dirs, err := os.ReadDir(filepath.Dir(filepath.Dir(sysctlPath(key))))
	if err != nil {
		return nil, err
	}
	values := map[string]any{}
	for _, d := range dirs {
		v, err := readSysctl(interfacePath(key, d.Name()))
		if errors.Is(err, fs.ErrNotExist) {
			continue // la interfaz acaba de desaparecer
		}
		if err != nil {
			return nil, err
		}
		values[d.Name()] = v
	}
	return values, nil
}

// writeInterfaces escribe el valor de cada interfaz. all y default van
// primero: escribir en default cambia también las que no están configuradas.
func writeInterfaces(key string, values map[string]any) error {
	names := []string{"all", "default"}
	for _, n := range slices.Sorted(maps.Keys(values)) {
		if n != "all" && n != "default" {
			names = append(names, n)
		}
	}
	for _, n := range names {
		v, ok := values[n].(string)
		if !ok {
			continue
		}
		if err := os.WriteFile(interfacePath(key, n), []byte(v+"\n"), 0o644); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

func (sysctlSet) Capture(_ context.Context, p probes.Params) (State, error) {
	key, s := p.String("key"), State{}
	var err error
	if allInterfaces(key) {
		s["interfaces"], err = readInterfaces(key)
	} else {
		s["runtime"], err = readSysctl(sysctlPath(key))
	}
	if errors.Is(err, fs.ErrNotExist) {
		if p.Bool("optional", false) {
			return skipState("el parámetro " + key + " no existe en este kernel"), nil
		}
		return nil, fmt.Errorf("el parámetro %s no existe", key)
	}
	if err != nil {
		return nil, err
	}
	file, err := captureDropIn(sysctlDropIn)
	if err != nil {
		return nil, err
	}
	s["file"], s["path"] = map[string]any(file), file["path"]
	ufw, err := readOr(ufwSysctl, "")
	if err != nil {
		return nil, err
	}
	if len(ufwSettings(ufw, p)) > 0 {
		before, err := captureFile(ufwSysctl)
		if err != nil {
			return nil, err
		}
		s["ufw"] = map[string]any(before)
	}
	return s, nil
}

// sysctlFileOf devuelve el drop-in que se capturó en before (las instantáneas
// más antiguas no lo guardan: era 60-bastion.conf).
func sysctlFileOf(before State) (string, error) {
	if p, _ := before["path"].(string); p == "" || p == sysctlLegacyDropIn {
		return sysctlLegacyDropIn, nil
	}
	return capturedPath(before, sysctlDropIn)
}

// oneWaySysctls son los parámetros que el kernel no deja volver atrás hasta
// reiniciar.
var oneWaySysctls = map[string]bool{"kernel.kexec_load_disabled": true}

func (sysctlSet) Describe(p probes.Params, before State) string {
	if Skipped(before) {
		return fmt.Sprintf("sysctl %s: %s (se omite)", p.String("key"), before["reason"])
	}
	old, files := textOf(before["runtime"]), pathText(sysctlFileOf(before))
	if values, ok := before["interfaces"].(map[string]any); ok {
		old = interfacesText(values, p.String("value"))
	}
	if before["ufw"] != nil {
		files += " y " + ufwSysctl
	}
	text := fmt.Sprintf("sysctl %s: %s → %s  (%s)", p.String("key"), old, p.String("value"), files)
	if oneWaySysctls[p.String("key")] {
		text += " · al deshacerlo, el valor anterior vuelve al reiniciar"
	}
	return text
}

// interfacesText nombra las interfaces que van a cambiar, con su valor.
func interfacesText(values map[string]any, target string) string {
	var out []string
	for _, n := range slices.Sorted(maps.Keys(values)) {
		if v := fmt.Sprint(values[n]); v != target {
			out = append(out, n+"="+v)
		}
	}
	if len(out) == 0 {
		return target
	}
	if len(out) > 5 {
		return fmt.Sprintf("%s y %d más", strings.Join(out[:4], ", "), len(out)-4)
	}
	return strings.Join(out, ", ")
}

// sysctlSettings son las líneas del drop-in. Con «*» van también all y
// default: solo systemd-sysctl entiende el asterisco, que aplica a cada
// interfaz al crearse (y así manda sobre el de otros ficheros, como el
// net.ipv4.conf.*.rp_filter = 2 de systemd).
func sysctlSettings(p probes.Params) []setting {
	keys := []string{p.String("key")}
	if allInterfaces(keys[0]) {
		keys = []string{strings.Replace(keys[0], "*", "all", 1), strings.Replace(keys[0], "*", "default", 1), keys[0]}
	}
	var out []setting
	for _, k := range keys {
		out = append(out, keySetting(k, " = ", p.String("value")))
	}
	return out
}

func keySetting(key, sep, value string) setting {
	return setting{key + sep + value, func(l string) bool {
		k, _, ok := strings.Cut(l, "=")
		return ok && strings.TrimSpace(k) == key
	}}
}

// ufwSettings son las líneas de /etc/ufw/sysctl.conf que contradicen un
// cambio. ufw las aplica al arrancar, después de sysctl.d: sin cambiarlas
// también, lo desharía en el siguiente reinicio.
func ufwSettings(content string, p probes.Params) []setting {
	pattern, value := strings.ReplaceAll(p.String("key"), ".", "/"), p.String("value")
	var out []setting
	for _, l := range activeLines(content, func(string) bool { return true }) {
		k, v, _ := strings.Cut(l, "=")
		k = strings.TrimSpace(k)
		if ok, _ := filepath.Match(pattern, strings.ReplaceAll(k, ".", "/")); ok && strings.TrimSpace(v) != value {
			out = append(out, keySetting(k, "=", value))
		}
	}
	return out
}

func (sysctlSet) Apply(_ context.Context, p probes.Params) error {
	key, value := p.String("key"), p.String("value")
	if _, err := os.Stat(sysctlPath(strings.Replace(key, "*", "all", 1))); errors.Is(err, fs.ErrNotExist) && p.Bool("optional", false) {
		return nil
	}
	file := inUse(sysctlDropIn)
	content, err := readOr(file, dropInHeader)
	if err != nil {
		return err
	}
	if err := writeAtomic(file, []byte(withSettings(content, sysctlSettings(p))), 0o644, 0, 0); err != nil {
		return err
	}
	ufw, err := readOr(ufwSysctl, "")
	if err != nil {
		return err
	}
	if s := ufwSettings(ufw, p); len(s) > 0 {
		mode, uid, gid := existingModeOwner(ufwSysctl, 0o644)
		if err := writeAtomic(ufwSysctl, []byte(withSettings(ufw, s)), mode, uid, gid); err != nil {
			return err
		}
	}
	if !allInterfaces(key) {
		return os.WriteFile(sysctlPath(key), []byte(value+"\n"), 0o644)
	}
	values, err := readInterfaces(key)
	if err != nil {
		return err
	}
	for n := range values {
		values[n] = value
	}
	return writeInterfaces(key, values)
}

func (sysctlSet) Restore(_ context.Context, p probes.Params, before State) error {
	if Skipped(before) {
		return nil
	}
	if f, ok := before["file"].(map[string]any); ok {
		path, err := sysctlFileOf(before)
		if err != nil {
			return err
		}
		if err := restoreSettings(path, State(f), dropInHeader, sysctlSettings(p)); err != nil {
			return err
		}
	}
	if f, ok := before["ufw"].(map[string]any); ok {
		old, err := base64.StdEncoding.DecodeString(fmt.Sprint(f["content"]))
		if err != nil {
			return err
		}
		if err := restoreSettings(ufwSysctl, State(f), "", ufwSettings(string(old), p)); err != nil {
			return err
		}
	}
	if values, ok := before["interfaces"].(map[string]any); ok {
		return writeInterfaces(p.String("key"), values)
	}
	rt, ok := before["runtime"].(string)
	if !ok {
		return nil
	}
	err := os.WriteFile(sysctlPath(p.String("key")), []byte(rt+"\n"), 0o644)
	if oneWaySysctls[p.String("key")] {
		return nil // el fichero ya está como antes: el valor volverá al reiniciar
	}
	return err
}

// ---- sshd.set ------------------------------------------------------------------

type sshdSet struct{}

func (sshdSet) Type() string { return "sshd.set" }

var reSSHDInclude = regexp.MustCompile(`(?mi)^\s*Include\s+.*sshd_config\.d`)

// sshdBinaries son las rutas de sshd (nunca el PATH). Variable para los tests.
var sshdBinaries = []string{"/usr/sbin/sshd", "/usr/bin/sshd", "/sbin/sshd"}

func sshdBinary() string { return firstExisting(sshdBinaries) }

func (sshdSet) Capture(ctx context.Context, p probes.Params) (State, error) {
	if sshdBinary() == "" {
		return nil, errors.New("el servidor OpenSSH no está instalado")
	}
	// Si sshd ya rechaza la configuración que tiene, no se podría recargar ni
	// con el cambio ni al deshacerlo: mejor no tocar nada. Solo root puede
	// comprobarlo (sshd -t lee las claves del equipo).
	if probes.Privileged() {
		if err := validateSSHD(ctx); err != nil {
			return nil, err
		}
	}
	return captureDropIn(sshdDropIn)
}

func (sshdSet) Describe(p probes.Params, before State) string {
	return fmt.Sprintf("sshd %s → %s  (%s)", p.String("key"), p.String("value"), pathText(capturedPath(before, sshdDropIn)))
}

func sshdSettings(p probes.Params) []setting {
	key := p.String("key")
	return []setting{{key + " " + p.String("value"), func(l string) bool {
		f := strings.Fields(l)
		return len(f) > 0 && strings.EqualFold(f[0], key)
	}}}
}

func (s sshdSet) Apply(ctx context.Context, p probes.Params) error {
	main, err := os.ReadFile(sshdConfig)
	if err != nil {
		return err
	}
	if !reSSHDInclude.Match(main) {
		return fmt.Errorf("%s no incluye sshd_config.d/*.conf: añade la directiva Include o aplica el cambio a mano", sshdConfig)
	}
	file := inUse(sshdDropIn)
	before, err := captureFile(file)
	if err != nil {
		return err
	}
	content, err := readOr(file, dropInHeader)
	if err != nil {
		return err
	}
	if err := writeAtomic(file, []byte(withSettings(content, sshdSettings(p))), 0o600, 0, 0); err != nil {
		return err
	}
	if err := sshdReload(ctx); err != nil {
		_ = restoreFile(file, before)
		return err
	}
	return nil
}

// Restore vuelve a dejar el drop-in como estaba y recarga sshd. Si no se
// puede recargar, el sshd en marcha sigue con el cambio puesto: es un error,
// para que el cambio quede pendiente de deshacer y el dead-man switch, armado.
func (sshdSet) Restore(ctx context.Context, p probes.Params, before State) error {
	file, err := capturedPath(before, sshdDropIn)
	if err != nil {
		return err
	}
	if err := restoreSettings(file, before, dropInHeader, sshdSettings(p)); err != nil {
		return err
	}
	if sshdBinary() == "" {
		return nil // lo han desinstalado: no hay nada que recargar
	}
	return sshdReload(ctx)
}

// sshdReload es reloadSSHD. Variable para los tests.
var sshdReload = reloadSSHD

// privSepDir es el directorio de separación de privilegios de sshd. Lo crea
// la unidad de systemd al arrancar (RuntimeDirectory=sshd): con el servicio
// parado o activado por socket (Ubuntu 22.10 en adelante) no existe y
// "sshd -t" falla aunque la configuración sea correcta.
const privSepDir = "/run/sshd"

// sshdTestScript monta un /run temporal y vacío, crea en él el directorio de
// separación de privilegios y ejecuta "sshd -t". Las rutas llegan como
// argumentos ($1 mount, $2 mkdir, $3 sshd), nunca dentro del script.
const sshdTestScript = `"$1" -t tmpfs -o mode=0755 tmpfs /run && "$2" -m 0755 /run/sshd && exec "$3" -t`

// validateSSHD comprueba la configuración con "sshd -t". Si falla solo
// porque falta privSepDir, la comprueba de nuevo en un espacio de montaje
// privado (unshare) con un /run temporal: sshd encuentra su directorio y el
// sistema no cambia (crearlo de verdad dejaría un cambio fuera de la
// instantánea y haría que los escaneos leyeran sshd de otra forma).
func validateSSHD(ctx context.Context) error {
	out, err := run(ctx, sshdBinary(), "-t")
	if err != nil && strings.Contains(out, "privilege separation directory") {
		if _, serr := os.Stat(privSepDir); errors.Is(serr, fs.ErrNotExist) {
			_, err = sshdTestIsolated(ctx)
		}
	}
	if err != nil {
		return fmt.Errorf("la configuración de sshd no es válida: %w", err)
	}
	return nil
}

// sshdTestIsolated ejecuta "sshd -t" con un /run temporal en un espacio de
// montaje privado: el montaje no se propaga al sistema.
func sshdTestIsolated(ctx context.Context) (string, error) {
	unshare := firstExisting([]string{"/usr/bin/unshare", "/bin/unshare"})
	sh := firstExisting([]string{"/bin/sh", "/usr/bin/sh"})
	mount := firstExisting([]string{"/usr/bin/mount", "/bin/mount"})
	mkdir := firstExisting([]string{"/usr/bin/mkdir", "/bin/mkdir"})
	if unshare == "" || sh == "" || mount == "" || mkdir == "" {
		return "", fmt.Errorf("falta %s y no se puede comprobar sin él (se necesitan unshare, sh, mount y mkdir)", privSepDir)
	}
	return run(ctx, unshare, "--mount", "--propagation", "private", sh, "-c", sshdTestScript, "sshd-t", mount, mkdir, sshdBinary())
}

// reloadSSHD valida la configuración y recarga sshd si está en marcha. Si
// está parado (o se activa por socket), no se arranca: la configuración se
// aplicará en su próximo inicio.
func reloadSSHD(ctx context.Context) error {
	if err := validateSSHD(ctx); err != nil {
		return err
	}
	if _, err := os.Stat(systemdRunning); err != nil {
		return nil // sin systemd: el cambio se aplicará al reiniciar sshd
	}
	var last error
	for _, unit := range []string{"ssh.service", "sshd.service"} {
		if _, err := run(ctx, "systemctl", "try-reload-or-restart", unit); err == nil {
			return nil
		} else {
			last = err
		}
	}
	return fmt.Errorf("no se pudo recargar sshd: %w", last)
}

// ---- kmod.block -------------------------------------------------------------

type kmodBlock struct{}

func (kmodBlock) Type() string { return "kmod.block" }

func kmodFile(name string) string { return filepath.Join(modprobeDir, "adarve-"+name+".conf") }

func moduleLoaded(name string) bool {
	b, err := os.ReadFile("/proc/modules")
	if err != nil {
		return false
	}
	want := strings.ReplaceAll(name, "-", "_")
	for _, l := range strings.Split(string(b), "\n") {
		if f := strings.Fields(l); len(f) > 0 && f[0] == want {
			return true
		}
	}
	return false
}

func (kmodBlock) Capture(_ context.Context, p probes.Params) (State, error) {
	if probes.BuiltinModule(p.String("name")) {
		return nil, fmt.Errorf("el módulo %s va compilado dentro del kernel y modprobe no lo puede bloquear", p.String("name"))
	}
	f, err := captureDropIn(kmodFile(p.String("name")))
	if err != nil {
		return nil, err
	}
	return State{"file": map[string]any(f), "path": f["path"], "loaded": moduleLoaded(p.String("name"))}, nil
}

func (kmodBlock) Describe(p probes.Params, before State) string {
	name := p.String("name")
	return fmt.Sprintf("módulo %s: bloquear carga  (%s)", name, pathText(capturedPath(before, kmodFile(name))))
}

func (kmodBlock) Apply(ctx context.Context, p probes.Params) error {
	name := p.String("name")
	content := fmt.Sprintf("%sinstall %s /bin/false\nblacklist %s\n", dropInHeader, name, name)
	if err := writeAtomic(inUse(kmodFile(name)), []byte(content), 0o644, 0, 0); err != nil {
		return err
	}
	if moduleLoaded(name) {
		_, _ = run(ctx, "modprobe", "-r", name) // si está en uso, quedará bloqueado tras reiniciar
	}
	return nil
}

func (kmodBlock) Restore(ctx context.Context, p probes.Params, before State) error {
	if f, ok := before["file"].(map[string]any); ok {
		file, err := capturedPath(before, kmodFile(p.String("name")))
		if err != nil {
			return err
		}
		if err := restoreFile(file, State(f)); err != nil {
			return err
		}
	}
	if loaded, _ := before["loaded"].(bool); loaded {
		_, _ = run(ctx, "modprobe", p.String("name"))
	}
	return nil
}

// ---- systemd.disable ------------------------------------------------------------

type systemdDisable struct{}

func (systemdDisable) Type() string { return "systemd.disable" }

func unitState(ctx context.Context, unit string) (map[string]string, error) {
	out, err := run(ctx, "systemctl", "show", "--property=LoadState,ActiveState,UnitFileState", "--", unit)
	if err != nil {
		return nil, err
	}
	m := map[string]string{}
	for _, l := range strings.Split(out, "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(l), "="); ok {
			m[k] = v
		}
	}
	return m, nil
}

func (systemdDisable) Capture(ctx context.Context, p probes.Params) (State, error) {
	if _, err := os.Stat(systemdRunning); err != nil {
		return skipState("systemd no está en ejecución: " + p.String("unit") + " no puede arrancar"), nil
	}
	m, err := unitState(ctx, p.String("unit"))
	if err != nil {
		return nil, err
	}
	if m["LoadState"] == "not-found" {
		return skipState("la unidad " + p.String("unit") + " no existe"), nil
	}
	return State{"enabled": m["UnitFileState"], "active": m["ActiveState"]}, nil
}

func (systemdDisable) Describe(p probes.Params, before State) string {
	if Skipped(before) {
		return fmt.Sprintf("%s (se omite)", before["reason"])
	}
	verb := "deshabilitar y detener"
	if p.Bool("mask", false) {
		verb = "enmascarar y detener"
	}
	return fmt.Sprintf("systemd %s: %s/%s → %s", p.String("unit"), textOf(before["enabled"]), textOf(before["active"]), verb)
}

func (systemdDisable) Apply(ctx context.Context, p probes.Params) error {
	m, err := unitState(ctx, p.String("unit"))
	if err != nil {
		return err
	}
	if m["LoadState"] == "not-found" {
		return nil
	}
	verb := "disable"
	if p.Bool("mask", false) {
		verb = "mask"
	}
	_, err = run(ctx, "systemctl", verb, "--now", "--", p.String("unit"))
	return err
}

func (systemdDisable) Restore(ctx context.Context, p probes.Params, before State) error {
	if Skipped(before) {
		return nil
	}
	unit := p.String("unit")
	if p.Bool("mask", false) && !strings.HasPrefix(fmt.Sprint(before["enabled"]), "masked") {
		if _, err := run(ctx, "systemctl", "unmask", "--", unit); err != nil {
			return err
		}
	}
	if before["enabled"] == "enabled" {
		if _, err := run(ctx, "systemctl", "enable", "--", unit); err != nil {
			return err
		}
	}
	if before["active"] == "active" {
		_, err := run(ctx, "systemctl", "start", "--", unit)
		return err
	}
	return nil
}

// ---- file.mode -------------------------------------------------------------------

type fileMode struct{}

func (fileMode) Type() string { return "file.mode" }

func firstExisting(paths []string) string {
	for _, p := range paths {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

func (fileMode) Capture(_ context.Context, p probes.Params) (State, error) {
	path := firstExisting(p.Strings("path"))
	if path == "" {
		return skipState("no existe " + strings.Join(p.Strings("path"), " ni ")), nil
	}
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	s := State{"path": path, "mode": chmodBits(st.Mode())}
	if sys, ok := st.Sys().(*syscall.Stat_t); ok {
		s["uid"], s["gid"] = float64(sys.Uid), float64(sys.Gid)
	}
	return s, nil
}

func (fileMode) Describe(p probes.Params, before State) string {
	if Skipped(before) {
		return fmt.Sprintf("%s (se omite)", before["reason"])
	}
	target := p.String("mode")
	if o := p.Strings("owner"); len(o) > 0 {
		target += " " + o[0]
		if g := p.Strings("group"); len(g) > 0 {
			target += ":" + g[0]
		}
	}
	return fmt.Sprintf("permisos %s: %04o → %s", before["path"], int(num(before["mode"])), target)
}

func lookupGroupFirst(names []string) (int, bool) {
	for _, n := range names {
		if g, err := user.LookupGroup(n); err == nil {
			id, _ := strconv.Atoi(g.Gid)
			return id, true
		}
	}
	return -1, false
}

func (fileMode) Apply(_ context.Context, p probes.Params) error {
	path := firstExisting(p.Strings("path"))
	if path == "" {
		return nil
	}
	mode, err := strconv.ParseUint(p.String("mode"), 8, 32)
	if err != nil {
		return err
	}
	uid, gid := -1, -1
	if owners := p.Strings("owner"); len(owners) > 0 {
		u, err := user.Lookup(owners[0])
		if err != nil {
			return err
		}
		uid, _ = strconv.Atoi(u.Uid)
	}
	if groups := p.Strings("group"); len(groups) > 0 {
		g, ok := lookupGroupFirst(groups)
		if !ok {
			return fmt.Errorf("no existe ninguno de los grupos %v", groups)
		}
		gid = g
	}
	if uid >= 0 || gid >= 0 {
		if err := os.Chown(path, uid, gid); err != nil {
			return err
		}
	}
	return os.Chmod(path, goMode(float64(mode)))
}

func (fileMode) Restore(_ context.Context, _ probes.Params, before State) error {
	if Skipped(before) {
		return nil
	}
	path := fmt.Sprint(before["path"])
	if _, ok := before["uid"]; ok {
		if err := os.Chown(path, int(num(before["uid"])), int(num(before["gid"]))); err != nil {
			return err
		}
	}
	return os.Chmod(path, goMode(num(before["mode"])))
}

// ---- file.kv_set ---------------------------------------------------------------------

type fileKVSet struct{}

func (fileKVSet) Type() string { return "file.kv_set" }

func (fileKVSet) Capture(_ context.Context, p probes.Params) (State, error) {
	return captureFile(p.String("path"))
}

func (fileKVSet) Describe(p probes.Params, before State) string {
	old := "(no definido)"
	if b, err := base64.StdEncoding.DecodeString(fmt.Sprint(before["content"])); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			if f := strings.Fields(l); len(f) >= 2 && f[0] == p.String("key") {
				old = strings.Join(f[1:], " ")
			}
		}
	}
	return fmt.Sprintf("%s: %s %s → %s", p.String("path"), p.String("key"), old, p.String("value"))
}

func kvSettings(p probes.Params) []setting {
	key, sep := p.String("key"), p.String("separator")
	if sep == "" {
		sep = "\t"
	}
	return []setting{{key + sep + p.String("value"), func(l string) bool {
		if strings.TrimSpace(sep) == "" {
			f := strings.Fields(l)
			return len(f) > 0 && f[0] == key
		}
		k, _, ok := strings.Cut(l, strings.TrimSpace(sep))
		return ok && strings.TrimSpace(k) == key
	}}}
}

func (fileKVSet) Apply(_ context.Context, p probes.Params) error {
	path := p.String("path")
	content, err := readOr(path, "")
	if err != nil {
		return err
	}
	mode, uid, gid := existingModeOwner(path, 0o644)
	return writeAtomic(path, []byte(withSettings(content, kvSettings(p))), mode, uid, gid)
}

func (fileKVSet) Restore(_ context.Context, p probes.Params, before State) error {
	return restoreSettings(p.String("path"), before, "", kvSettings(p))
}

// ---- sudoers.defaults --------------------------------------------------------------------

type sudoersDefaults struct{}

func (sudoersDefaults) Type() string { return "sudoers.defaults" }

func (sudoersDefaults) Capture(_ context.Context, _ probes.Params) (State, error) {
	if visudoBinary() == "" {
		return nil, errors.New("visudo no está disponible (¿sudo instalado?)")
	}
	return captureDropIn(sudoersDropIn)
}

func (sudoersDefaults) Describe(p probes.Params, before State) string {
	return fmt.Sprintf("sudoers: Defaults %s  (%s)", p.String("option"), pathText(capturedPath(before, sudoersDropIn)))
}

func sudoersSettings(p probes.Params) []setting {
	line := "Defaults " + p.String("option")
	return []setting{{line, func(l string) bool { return l == line }}}
}

// sudoRSUnsupported son las opciones Defaults que sudo-rs no admite (registra
// siempre en syslog). Su documentación no dice qué hace con ellas, y un
// sudoers que no entiende puede dejar el sistema sin sudo: no se escriben.
var sudoRSUnsupported = map[string]bool{"logfile": true}

// visudoBinary es la ruta absoluta de visudo (nunca el PATH); con sudo-rs,
// update-alternatives la enlaza a su propio visudo.
func visudoBinary() string {
	return firstExisting([]string{"/usr/sbin/visudo", "/usr/bin/visudo", "/sbin/visudo"})
}

// sudoersOptionName es el nombre de una opción Defaults (sin "!" ni valor).
func sudoersOptionName(option string) string {
	name, _, _ := strings.Cut(option, "=")
	return strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(name), "!"))
}

func (sudoersDefaults) Apply(ctx context.Context, p probes.Params) error {
	if platform.SudoImplementation() == platform.TagSudoRS && sudoRSUnsupported[sudoersOptionName(p.String("option"))] {
		return fmt.Errorf("sudo-rs no admite «Defaults %s»: no se escribe en sudoers", p.String("option"))
	}
	file := inUse(sudoersDropIn)
	before, err := captureFile(file)
	if err != nil {
		return err
	}
	content, err := readOr(file, dropInHeader)
	if err != nil {
		return err
	}
	if err := writeAtomic(file, []byte(withSettings(content, sudoersSettings(p))), 0o440, 0, 0); err != nil {
		return err
	}
	// Un sudoers inválido puede dejar el sistema sin sudo: se valida y,
	// si falla, se restaura de inmediato.
	if _, err := run(ctx, visudoBinary(), "-c", "-q", "-f", file); err != nil {
		_ = restoreFile(file, before)
		return fmt.Errorf("sudoers inválido, cambio deshecho: %w", err)
	}
	return nil
}

func (sudoersDefaults) Restore(_ context.Context, p probes.Params, before State) error {
	file, err := capturedPath(before, sudoersDropIn)
	if err != nil {
		return err
	}
	return restoreSettings(file, before, dropInHeader, sudoersSettings(p))
}
