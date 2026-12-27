package probes

import (
	"fmt"
	"path"
	"regexp"
	"strings"
)

// sudoersLine es una línea de sudoers sin el comentario del final y con las
// que la continúan («\») unidas.
type sudoersLine struct {
	where string // fichero:línea
	text  string
}

var (
	reSudoersInclude = regexp.MustCompile(`^\s*[@#]include(dir)?\s+("([^"]+)"|\S+)`)
	reSudoersUID     = regexp.MustCompile(`^#-?[0-9]`)
	reSudoersDefault = regexp.MustCompile(`^(!*)\s*([a-z_]+)\s*(?:=\s*(.*))?`)
	// Lo que no es una regla: Defaults (también los de un usuario, un equipo o
	// una orden: Defaults:ana) y los alias.
	reSudoersNotRule = regexp.MustCompile(`^(Defaults([\s@:!>]|$)|(User|Runas|Host|Cmnd|Cmd)_Alias\s)`)
	reSudoersNoPass  = regexp.MustCompile(`NOPASSWD\s*:`)
	reSudoersGroup   = regexp.MustCompile(`%((?:[^\s,:=\\]|\\.)+)`)
	reSudoVersion    = regexp.MustCompile(`\d+\.\d+\.\d+`)
)

// parseSudoers lee sudoers y lo que incluye, en el orden en que lo lee sudo:
// si dos líneas dicen cosas distintas, vale la última. read lee un fichero y
// readDir da los nombres de los de una carpeta, ordenados.
func parseSudoers(file string, read func(string) (string, error), readDir func(string) ([]string, error)) ([]sudoersLine, error) {
	return readSudoers(file, read, readDir, 0)
}

func readSudoers(file string, read func(string) (string, error), readDir func(string) ([]string, error), depth int) ([]sudoersLine, error) {
	if depth > 128 { // el mismo límite que sudo
		return nil, fmt.Errorf("%s: demasiados @include anidados", file)
	}
	text, err := read(file)
	if err != nil {
		return nil, err
	}
	var out []sudoersLine
	lines := strings.Split(text, "\n")
	for i := 0; i < len(lines); i++ {
		where := fmt.Sprintf("%s:%d", file, i+1)
		if m := reSudoersInclude.FindStringSubmatch(lines[i]); m != nil {
			target := m[2]
			if m[3] != "" {
				target = m[3]
			}
			if strings.ContainsAny(target, `%\`) {
				return nil, fmt.Errorf("%s: no se sabe leer «%s»", where, strings.TrimSpace(m[0]))
			}
			if !path.IsAbs(target) {
				target = path.Join(path.Dir(file), target)
			}
			files := []string{target}
			if m[1] != "" {
				names, err := readDir(target)
				if err != nil {
					return nil, err
				}
				files = nil
				for _, n := range names {
					// Así no lee las copias de los editores ni de dpkg.
					if !strings.HasSuffix(n, "~") && !strings.Contains(n, ".") {
						files = append(files, path.Join(target, n))
					}
				}
			}
			for _, f := range files {
				more, err := readSudoers(f, read, readDir, depth+1)
				if err != nil {
					return nil, err
				}
				out = append(out, more...)
			}
			continue
		}
		l, comment := cutSudoersComment(lines[i])
		for !comment && strings.HasSuffix(l, `\`) && i+1 < len(lines) {
			i++
			var next string
			next, comment = cutSudoersComment(lines[i])
			l = strings.TrimSuffix(l, `\`) + " " + strings.TrimSpace(next)
		}
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, sudoersLine{where, l})
		}
	}
	return out, nil
}

// cutSudoersComment quita el comentario del final de una línea. «#1000» no es
// un comentario: es el usuario con ese UID.
func cutSudoersComment(l string) (text string, comment bool) {
	quoted := false
	for i := 0; i < len(l); i++ {
		switch {
		case l[i] == '\\':
			i++ // el carácter siguiente va escapado
		case l[i] == '"':
			quoted = !quoted
		case l[i] == '#' && !quoted && !reSudoersUID.MatchString(l[i:]):
			return l[:i], true
		}
	}
	return l, false
}

// sudoersFacts resume lo que comprueban las reglas: las opciones generales de
// Defaults que valen al final (no las de un usuario, un equipo o una orden) y
// las reglas que dan permisos. ptyDefault es si este sudo usa un
// pseudo-terminal cuando sudoers no lo dice.
func sudoersFacts(lines []sudoersLine, ptyDefault bool) map[string]any {
	pty, authenticate, logfile, noPassword := ptyDefault, true, "", 0
	grants := []string{}
	for _, l := range lines {
		if !reSudoersNotRule.MatchString(l.text) {
			grants = append(grants, l.where+": "+truncate(l.text, 160))
			if reSudoersNoPass.MatchString(l.text) {
				noPassword++
			}
			continue
		}
		options, ok := strings.CutPrefix(strings.ReplaceAll(l.text, "\t", " "), "Defaults ")
		if !ok {
			continue
		}
		for _, o := range splitUnquoted(options) {
			m := reSudoersDefault.FindStringSubmatch(strings.TrimSpace(o))
			if m == nil {
				continue
			}
			on := len(m[1])%2 == 0
			switch m[2] {
			case "use_pty":
				pty = on
			case "authenticate":
				authenticate = on
			case "logfile":
				logfile = ""
				if on {
					logfile = strings.Trim(strings.TrimSpace(m[3]), `"`)
				}
			}
		}
	}
	if !authenticate {
		noPassword++
	}
	facts := map[string]any{"use_pty": pty, "nopasswd": noPassword, "grants": grants}
	if logfile != "" {
		facts["logfile"] = logfile
	}
	return facts
}

// splitUnquoted parte s por las comas que no van entre comillas.
func splitUnquoted(s string) []string {
	var out []string
	quoted, start := false, 0
	for i, r := range s {
		switch {
		case r == '"':
			quoted = !quoted
		case r == ',' && !quoted:
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return append(out, s[start:])
}

// adminGroups son las líneas de /etc/group de los grupos que dan permisos de
// administración: los habituales y los que nombra sudoers.
func adminGroups(group string, lines []sudoersLine) []string {
	admin := map[string]bool{"sudo": true, "wheel": true, "admin": true}
	for _, l := range lines {
		if reSudoersNotRule.MatchString(l.text) {
			continue
		}
		who, _, _ := strings.Cut(l.text, "=")
		for _, g := range reSudoersGroup.FindAllStringSubmatch(who, -1) {
			admin[strings.ReplaceAll(g[1], `\`, "")] = true
		}
	}
	var out []string
	for i, l := range strings.Split(group, "\n") {
		name, rest, ok := strings.Cut(l, ":")
		gid := strings.Split(rest+"::", ":")[1]
		if ok && (admin[name] || admin["#"+gid]) {
			out = append(out, fmt.Sprintf("/etc/group:%d: %s", i+1, strings.TrimSpace(l)))
		}
	}
	return out
}

// sudoUsesPTY indica si el sudo clásico usa un pseudo-terminal aunque sudoers
// no lo diga: desde la 1.9.14. version es la primera línea de «sudo
// --version».
func sudoUsesPTY(version string) bool {
	var major, minor, patch int
	if _, err := fmt.Sscanf(reSudoVersion.FindString(version), "%d.%d.%d", &major, &minor, &patch); err != nil {
		return false
	}
	return major > 1 || major == 1 && (minor > 9 || minor == 9 && patch >= 14)
}

// loginAccounts son las líneas de /etc/passwd de las cuentas que pueden abrir
// sesión: todas menos las que tienen un programa que solo rechaza la entrada o
// apaga el equipo. Sin intérprete, el sistema usa /bin/sh.
func loginAccounts(passwd string) []string {
	out := []string{}
	for i, l := range strings.Split(passwd, "\n") {
		f := strings.Split(strings.TrimSpace(l), ":")
		if len(f) != 7 || strings.HasPrefix(l, "#") {
			continue
		}
		switch path.Base(f[6]) {
		case "nologin", "false", "sync", "shutdown", "halt":
			continue
		}
		out = append(out, fmt.Sprintf("/etc/passwd:%d: %s", i+1, strings.TrimSpace(l)))
	}
	return out
}
