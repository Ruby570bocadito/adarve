//go:build !windows

package desktop

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
)

// person es de quien es el escritorio.
type person struct {
	home string
	// sudo: Adarve es root y hay que abrir el navegador como esta persona.
	sudo bool
	name string
	cred syscall.Credential
}

// who es quien ha abierto la terminal: con sudo, quien lo ejecutó.
func who() (person, error) {
	id := os.Getenv("SUDO_UID")
	if os.Geteuid() != 0 || id == "" || id == "0" {
		home, err := os.UserHomeDir()
		return person{home: home}, err
	}
	u, err := user.LookupId(id)
	if err != nil {
		return person{}, err
	}
	p := person{home: u.HomeDir, sudo: true, name: u.Username}
	ids := []string{u.Uid, u.Gid}
	if groups, err := u.GroupIds(); err == nil {
		ids = append(ids, groups...)
	}
	for i, s := range ids {
		n, err := strconv.ParseUint(s, 10, 32)
		if err != nil {
			return person{}, err
		}
		switch i {
		case 0:
			p.cred.Uid = uint32(n)
		case 1:
			p.cred.Gid = uint32(n)
		default:
			p.cred.Groups = append(p.cred.Groups, uint32(n))
		}
	}
	return p, nil
}

// write lo deja en la carpeta personal: el Firefox de Ubuntu (snap) no ve /tmp
// ni las carpetas ocultas.
func write(name string, content []byte) (string, error) {
	p, err := who()
	if err != nil {
		return "", err
	}
	return writeIn(p.home, name, content, func(f *os.File) error {
		if !p.sudo {
			return nil
		}
		return f.Chown(int(p.cred.Uid), int(p.cred.Gid))
	})
}

// Open abre path en el navegador. Devuelve el fichero que ha abierto: con sudo,
// si path es de root, una copia para quien usa el escritorio.
func Open(path string) (string, error) {
	p, err := who()
	if err != nil {
		return "", err
	}
	env := os.Environ()
	if p.sudo {
		env = p.env(env)
	}
	opener := "open"
	if runtime.GOOS != "darwin" {
		opener = "xdg-open"
		if lookup(env, "DISPLAY") == "" && lookup(env, "WAYLAND_DISPLAY") == "" {
			return "", errors.New("no hay entorno gráfico")
		}
	}
	if p.sudo && !p.owns(path) {
		b, err := readReport(path)
		if err != nil {
			return "", err
		}
		if path, err = Write(filepath.Base(path), b); err != nil {
			return "", err
		}
	}
	cmd := exec.Command(opener, path)
	// Fuera de la terminal: Ctrl+C no debe cerrar el navegador.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Env = env
	if p.sudo {
		cmd.SysProcAttr.Credential = &p.cred
		cmd.Dir = "/"
	}
	return path, start(cmd)
}

// readReport lee, como root, el informe que se acaba de escribir. Puede estar en
// una carpeta de alguien sin privilegios: si lo ha cambiado por un enlace a un
// fichero que solo lee root, la copia se lo daría.
func readReport(path string) ([]byte, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0) // #nosec G304 -- el informe que se ha pedido abrir
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if st, ok := fi.Sys().(*syscall.Stat_t); !ok || !fi.Mode().IsRegular() || st.Nlink > 1 {
		return nil, fmt.Errorf("%s no es un fichero normal", path)
	}
	return io.ReadAll(f)
}

func (p person) owns(path string) bool {
	fi, err := os.Stat(path)
	if err != nil {
		return false
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	return ok && st.Uid == p.cred.Uid
}

// env es el entorno de la sesión gráfica de p. sudo quita casi todo lo que el
// navegador necesita para encontrarla, y lo de root no le sirve.
func (p person) env(from []string) []string {
	run := fmt.Sprintf("/run/user/%d", p.cred.Uid)
	out := []string{"HOME=" + p.home, "USER=" + p.name, "LOGNAME=" + p.name,
		"PATH=/usr/local/bin:/usr/bin:/bin:/snap/bin", "XDG_RUNTIME_DIR=" + run, "DBUS_SESSION_BUS_ADDRESS=unix:path=" + run + "/bus"}
	for _, k := range []string{"DISPLAY", "XAUTHORITY", "WAYLAND_DISPLAY", "LANG", "LANGUAGE", "XDG_CURRENT_DESKTOP", "XDG_SESSION_TYPE"} {
		if v := lookup(from, k); v != "" {
			out = append(out, k+"="+v)
		}
	}
	if lookup(from, "WAYLAND_DISPLAY") == "" {
		if s, _ := filepath.Glob(run + "/wayland-[0-9]"); len(s) > 0 {
			out = append(out, "WAYLAND_DISPLAY="+filepath.Base(s[0]))
		}
	}
	return out
}

func lookup(env []string, key string) string {
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, key+"="); ok {
			return v
		}
	}
	return ""
}
