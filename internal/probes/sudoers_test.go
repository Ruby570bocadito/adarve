package probes

import (
	"errors"
	"io/fs"
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// sudoersIn lee un sudoers formado por esos ficheros. Los que no existen
// cuentan como vacíos, igual que en el probe.
func sudoersIn(files map[string]string) ([]sudoersLine, error) {
	return parseSudoers("/etc/sudoers", func(p string) (string, error) {
		if files[p] == "denegado" {
			return "", fs.ErrPermission
		}
		return files[p], nil
	}, func(dir string) ([]string, error) {
		var out []string
		for f := range files {
			if path.Dir(f) == dir {
				out = append(out, path.Base(f))
			}
		}
		slices.Sort(out)
		return out, nil
	})
}

func TestSudoersOptions(t *testing.T) {
	const dir = "@includedir /etc/sudoers.d\n"
	for name, c := range map[string]struct {
		sudoers string
		dropIns map[string]string
		pty     bool // con un sudo que no lo activa por defecto
		log     string
	}{
		"nada":                         {sudoers: "Defaults env_reset, timestamp_timeout=5"},
		"activado":                     {sudoers: "Defaults use_pty", pty: true},
		"entre otras":                  {sudoers: "Defaults\tenv_reset, use_pty  # en 2024", pty: true},
		"desactivado":                  {sudoers: "Defaults use_pty\nDefaults env_reset,!use_pty"},
		"desactivado con espacio":      {sudoers: "Defaults use_pty\nDefaults ! use_pty"},
		"gana la última":               {sudoers: "Defaults !use_pty\nDefaults use_pty", pty: true},
		"desactivado en un drop-in":    {sudoers: "Defaults use_pty\n" + dir, dropIns: map[string]string{"90-x": "Defaults !use_pty"}},
		"sudo no lee copias":           {sudoers: "Defaults use_pty\n" + dir, dropIns: map[string]string{"90-x.bak": "Defaults !use_pty", "y~": "Defaults !use_pty"}, pty: true},
		"sintaxis antigua":             {sudoers: "#includedir /etc/sudoers.d", dropIns: map[string]string{"00-adarve": "Defaults use_pty"}, pty: true},
		"include comentado":            {sudoers: "# includedir /etc/sudoers.d", dropIns: map[string]string{"00-adarve": "Defaults use_pty"}},
		"include relativo":             {sudoers: "@include \"sudoers.d/x.conf\"", dropIns: map[string]string{"x.conf": "Defaults use_pty"}, pty: true},
		"sin include no se lee":        {sudoers: "Defaults env_reset", dropIns: map[string]string{"00-adarve": "Defaults use_pty"}},
		"comentado":                    {sudoers: "#Defaults use_pty\n# Defaults use_pty"},
		"solo para un usuario":         {sudoers: "Defaults:ana use_pty\nDefaults!/bin/ls use_pty"},
		"otra opción parecida":         {sudoers: "Defaults use_ptyx"},
		"en varias líneas":             {sudoers: "Defaults env_reset, \\\n  use_pty", pty: true},
		"fichero de registro":          {sudoers: `Defaults logfile="/var/log/sudo, todo.log",env_reset`, log: "/var/log/sudo, todo.log"},
		"fichero de registro, quitado": {sudoers: "Defaults logfile=/var/log/sudo.log\nDefaults !logfile"},
	} {
		files := map[string]string{"/etc/sudoers": c.sudoers}
		for f, text := range c.dropIns {
			files["/etc/sudoers.d/"+f] = text
		}
		lines, err := sudoersIn(files)
		if err != nil {
			t.Fatal(err)
		}
		facts := sudoersFacts(lines, false)
		log, _ := facts["logfile"].(string)
		if facts["use_pty"] != c.pty || log != c.log {
			t.Errorf("%s: use_pty=%v logfile=%q, quiero %v y %q", name, facts["use_pty"], log, c.pty, c.log)
		}
	}
	for version, want := range map[string]bool{
		"Sudo version 1.9.13p3": false, "Sudo version 1.9.14": true, "Sudo version 1.9.15p5": true, "Sudo version 1.10.0": true,
		"Sudo version 1.8.29": false, "": false,
	} {
		if sudoUsesPTY(version) != want {
			t.Errorf("%q: por defecto debería ser %v", version, want)
		}
	}
}

// Toda línea que no es Defaults, un alias o un include da permisos a alguien.
func TestSudoersGrants(t *testing.T) {
	lines, err := sudoersIn(map[string]string{
		"/etc/sudoers": `Defaults env_reset
User_Alias ADMINS = ana, luis
root ALL=(ALL:ALL) ALL
%devops,%ops web01=(ALL) ALL
#1000 ALL=(ALL) NOPASSWD: ALL
# pepe ALL=(ALL) NOPASSWD: ALL
ana, luis ALL=(ALL) ALL # sin NOPASSWD: a propósito
%domain\ admins ALL=(ALL) ALL
maria web01=(ALL) \
    NOPASSWD: /usr/bin/id
@includedir /etc/sudoers.d
`,
		"/etc/sudoers.d/90-deploy":     "deploy ALL=(root) NOPASSWD: /bin/systemctl",
		"/etc/sudoers.d/90-deploy.bak": "viejo ALL=(ALL) NOPASSWD: ALL",
	})
	if err != nil {
		t.Fatal(err)
	}
	facts := sudoersFacts(lines, false)
	want := []string{
		"/etc/sudoers:3: root ALL=(ALL:ALL) ALL",
		"/etc/sudoers:4: %devops,%ops web01=(ALL) ALL",
		"/etc/sudoers:5: #1000 ALL=(ALL) NOPASSWD: ALL",
		"/etc/sudoers:7: ana, luis ALL=(ALL) ALL",
		`/etc/sudoers:8: %domain\ admins ALL=(ALL) ALL`,
		"/etc/sudoers:9: maria web01=(ALL)  NOPASSWD: /usr/bin/id",
		"/etc/sudoers.d/90-deploy:1: deploy ALL=(root) NOPASSWD: /bin/systemctl",
	}
	if !reflect.DeepEqual(facts["grants"], want) {
		t.Errorf("reglas:\n%s\nquiero:\n%s", strings.Join(facts["grants"].([]string), "\n"), strings.Join(want, "\n"))
	}
	if facts["nopasswd"] != 3 {
		t.Errorf("NOPASSWD: %v, quiero 3", facts["nopasswd"])
	}
	group := "root:x:0:\nsudo:x:27:ana\nusers:x:100:pepe\ndevops:x:1001:eva\nops:x:1002:\n"
	if got := adminGroups(group, lines); !reflect.DeepEqual(got, []string{"/etc/group:2: sudo:x:27:ana", "/etc/group:4: devops:x:1001:eva", "/etc/group:5: ops:x:1002:"}) {
		t.Errorf("grupos: %q", got)
	}
	if lines, _ := sudoersIn(map[string]string{"/etc/sudoers": "%#100 ALL=(ALL) ALL\nDefaults !authenticate"}); sudoersFacts(lines, false)["nopasswd"] != 1 ||
		len(adminGroups(group, lines)) != 2 {
		t.Errorf("un grupo por GID, y sin contraseña para nadie: %v %q", sudoersFacts(lines, false), adminGroups(group, lines))
	}
}

func TestSudoersErrors(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"sin permiso":        {"/etc/sudoers": "@includedir /etc/sudoers.d", "/etc/sudoers.d/x": "denegado"},
		"include en bucle":   {"/etc/sudoers": "@include sudoers"},
		"include por equipo": {"/etc/sudoers": "@include /etc/sudoers.%h"},
	} {
		if _, err := sudoersIn(files); err == nil {
			t.Errorf("%s: debe dar error", name)
		} else if name == "sin permiso" && !errors.Is(err, fs.ErrPermission) {
			t.Error(err)
		}
	}
}

func TestLoginAccounts(t *testing.T) {
	passwd := `root:x:0:0:root:/root:/bin/bash
daemon:x:1:1:daemon:/usr/sbin:/usr/sbin/nologin
bin:x:2:2:bin:/bin:/sbin/nologin
sync:x:4:65534:sync:/bin:/bin/sync
halt:x:7:0:halt:/sbin:/sbin/halt
shutdown:x:6:0:shutdown:/sbin:/sbin/shutdown
ftp:x:14:50:FTP:/var/ftp:/usr/bin/false
sin:x:1001:1001::/home/sin:
eva:x:1002:1002::/home/eva:/usr/local/bin/fish
limitada:x:1003:1003::/home/limitada:/bin/rbash
`
	want := []string{"/etc/passwd:1: root:x:0:0:root:/root:/bin/bash", "/etc/passwd:8: sin:x:1001:1001::/home/sin:",
		"/etc/passwd:9: eva:x:1002:1002::/home/eva:/usr/local/bin/fish", "/etc/passwd:10: limitada:x:1003:1003::/home/limitada:/bin/rbash"}
	if got := loginAccounts(passwd); !reflect.DeepEqual(got, want) {
		t.Errorf("cuentas:\n%s\nquiero:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
