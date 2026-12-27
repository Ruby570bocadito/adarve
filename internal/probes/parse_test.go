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

// sshdFiles es un sistema de ficheros de mentira para parseSSHDConfig.
func sshdFiles(files map[string]string) (sshdConfigReader, func(string) ([]string, error)) {
	read := func(p string) (string, error) {
		switch s, ok := files[p]; {
		case !ok:
			return "", fs.ErrNotExist
		case s == "denegado":
			return "", &fs.PathError{Op: "open", Path: p, Err: fs.ErrPermission}
		default:
			return s, nil
		}
	}
	glob := func(pattern string) ([]string, error) {
		var out []string
		for f := range files {
			if ok, _ := path.Match(pattern, f); ok {
				out = append(out, f)
			}
		}
		slices.Sort(out)
		return out, nil
	}
	return read, glob
}

func TestParseSSHDConfig(t *testing.T) {
	read, glob := sshdFiles(map[string]string{
		"/etc/ssh/sshd_config": `
# comentario
Include sshd_config.d/*.conf
Include /etc/ssh/no-existe
PermitRootLogin yes
LoginGraceTime 1m30s
MaxAuthTries=6
Banner "/etc/issue net"   # con comillas y comentario
AuthenticationMethods publickey,password publickey,keyboard-interactive
Match User backup
	PermitRootLogin no
	X11Forwarding yes
`,
		"/etc/ssh/sshd_config.d/00-adarve.conf": "PermitRootLogin no\nX11Forwarding no\nMatch Address 10.0.0.0/8\nMaxAuthTries 10\n",
	})
	blocks, err := parseSSHDConfig("/etc/ssh/sshd_config", read, glob)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{
		"permitrootlogin":       "no", // gana el Include (primera aparición)
		"x11forwarding":         "no", // el bloque Match no es la parte general
		"logingracetime":        "90",
		"maxauthtries":          "6", // el Match de un Include acaba con su fichero
		"banner":                "/etc/issue net",
		"authenticationmethods": "publickey,password publickey,keyboard-interactive",
	} {
		if got := blocks[0].values[k]; got != v {
			t.Errorf("%s = %q, quiero %q", k, got, v)
		}
	}
	if len(blocks) != 3 || blocks[1].when != "Address 10.0.0.0/8" || blocks[1].values["maxauthtries"] != "10" ||
		blocks[2].when != "User backup" || blocks[2].values["x11forwarding"] != "yes" {
		t.Errorf("bloques Match: %+v", blocks[1:])
	}
}

// Un fichero que no se puede leer no es un fichero vacío: puede decir lo
// contrario que el resto (en RHEL solo los lee root).
func TestParseSSHDConfigUnreadable(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"sshd_config": {"/c": "denegado"},
		"un Include":  {"/c": "Include /d/*.conf\nPermitRootLogin no\n", "/d/50-redhat.conf": "denegado"},
	} {
		read, glob := sshdFiles(files)
		if _, err := parseSSHDConfig("/c", read, glob); !errors.Is(err, fs.ErrPermission) {
			t.Errorf("%s sin permiso de lectura: %v", name, err)
		}
	}
	read, _ := sshdFiles(map[string]string{"/c": "Include /d/*.conf\n"})
	denied := func(string) ([]string, error) { return nil, fs.ErrPermission }
	if _, err := parseSSHDConfig("/c", read, denied); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("una carpeta de Include sin permiso de lectura: %v", err)
	}
}

func TestParseSSHDConfigAlgoPrefixes(t *testing.T) {
	macs := sshdDefaultAlgos["macs"]
	for line, want := range map[string]string{
		"MACs -umac-64@openssh.com,umac-64-etm@openssh.com\nMACs hmac-md5": strings.NewReplacer("umac-64-etm@openssh.com,", "", "umac-64@openssh.com,", "").Replace(macs),
		"MACs -*sha1*":           "umac-64-etm@openssh.com,umac-128-etm@openssh.com,hmac-sha2-256-etm@openssh.com,hmac-sha2-512-etm@openssh.com,umac-64@openssh.com,umac-128@openssh.com,hmac-sha2-256,hmac-sha2-512",
		"MACs +hmac-md5":         macs + ",hmac-md5",
		"MACs ^hmac-sha2-512":    "hmac-sha2-512," + strings.Replace(macs, "hmac-sha2-512,", "", 1),
		"MACs hmac-sha2-512":     "hmac-sha2-512",
		"HostKeyAlgorithms -rsa": "",
	} {
		read, glob := sshdFiles(map[string]string{"/c": line})
		blocks, err := parseSSHDConfig("/c", read, glob)
		if err != nil {
			t.Fatal(err)
		}
		if got := blocks[0].values["macs"] + blocks[0].values["hostkeyalgorithms"]; got != want {
			t.Errorf("%s\n da     %s\n quiero %s", line, got, want)
		}
	}
}

// Los bloques Match cambian una opción para algunas conexiones, o para todas.
func TestSSHDMatch(t *testing.T) {
	const pwd = "PasswordAuthentication"
	yes := func(when string, anyone bool) []Variant {
		return []Variant{{Value: "yes", When: "Match " + when, Anyone: anyone}}
	}
	for _, c := range []struct {
		key, match string
		value      string // el general, tras los bloques que valen para todos
		variants   []Variant
	}{
		{pwd, "User ana", "no", yes("User ana", false)},
		{pwd, "Address 10.0.0.0/8", "no", yes("Address 10.0.0.0/8", false)},
		{pwd, "Group *,!sftp", "no", yes("Group *,!sftp", true)},
		{pwd, "Address 0.0.0.0/0", "no", yes("Address 0.0.0.0/0", true)},
		{pwd, "LocalPort 2222", "no", yes("LocalPort 2222", true)},
		{pwd, "User ana LocalPort 2222", "no", yes("User ana LocalPort 2222", false)},
		{pwd, "localport=2222", "no", yes("localport=2222", true)},
		{pwd, "all", "yes", nil},
		{pwd, `User "*"`, "yes", nil},
		{pwd, "User !ana", "no", nil},
		{pwd, "invalid-user", "no", nil},
		{"ChallengeResponseAuthentication", "User ana", "no", yes("User ana", false)},
		// PermitRootLogin solo va con root.
		{"PermitRootLogin", "User ana", "no", nil},
		{"PermitRootLogin", "User ro*", "yes", nil},
		{"PermitRootLogin", "User root Address 10.0.0.0/8", "no", yes("User root Address 10.0.0.0/8", false)},
		{"PermitRootLogin", "Group wheel", "no", yes("Group wheel", false)},
	} {
		read, glob := sshdFiles(map[string]string{"/c": c.key + " no\nMatch " + c.match + "\n" + c.key + " yes\n"})
		blocks, err := parseSSHDConfig("/c", read, glob)
		if err != nil {
			t.Fatal(err)
		}
		key := strings.ToLower(c.key)
		if alias := sshdAliases[key]; alias != "" {
			key = alias
		}
		value, when, ok, variants := sshdLookup(blocks[0].values, blocks[1:], key)
		if !ok || value != c.value || !reflect.DeepEqual(variants, c.variants) || (when != "") != (value == "yes") {
			t.Errorf("%s en «Match %s»: %s (%s) %+v, quiero %s %+v", c.key, c.match, value, when, variants, c.value, c.variants)
		}
	}
	// Tras un bloque que vale para todos, a los siguientes no se llega; lo que
	// hay después de «Match all» es de nuevo para todos.
	read, glob := sshdFiles(map[string]string{"/c": "Match User ana\nX11Forwarding yes\nMatch all\nX11Forwarding no\nMatch LocalPort 2222\nX11Forwarding yes\n"})
	blocks, _ := parseSSHDConfig("/c", read, glob)
	if v, when, ok, variants := sshdLookup(blocks[0].values, blocks[1:], "x11forwarding"); !ok || v != "no" || when != "Match all" || len(variants) != 1 {
		t.Errorf("tras Match all: %s (%s) %v %+v", v, when, ok, variants)
	}
}

func TestParseSSHDTest(t *testing.T) {
	m := parseSSHDTest("port 22\npermitrootlogin without-password\nhostkey /a\nhostkey /b\n")
	if m["permitrootlogin"] != "without-password" || m["hostkey"] != "/a,/b" {
		t.Errorf("parse inesperado: %v", m)
	}
}

func TestParseSSHDTime(t *testing.T) {
	for in, want := range map[string]int{"60": 60, "1m": 60, "1m30s": 90, "2h": 7200, "1h1m1s": 3661} {
		got, ok := parseSSHDTime(in)
		if !ok || got != want {
			t.Errorf("parseSSHDTime(%q) = %d, %v", in, got, ok)
		}
	}
	if _, ok := parseSSHDTime("1x"); ok {
		t.Error("unidad inválida aceptada")
	}
}

func TestParseMountinfo(t *testing.T) {
	text := `22 1 8:1 / / rw,relatime shared:1 - ext4 /dev/sda1 rw
35 22 0:31 / /tmp rw,nosuid,nodev,noexec shared:15 - tmpfs tmpfs rw,size=1024k
36 22 0:32 / /mnt/my\040disk rw - ext4 /dev/sdb1 rw
37 22 0:33 / /tmp rw,nosuid shared:16 - tmpfs tmpfs rw
`
	es := parseMountinfo(text)
	if len(es) != 4 {
		t.Fatalf("entradas = %d", len(es))
	}
	e, ok := findMount(es, "/tmp")
	if !ok || !reflect.DeepEqual(e.Options, []string{"rw", "nosuid"}) {
		t.Errorf("/tmp debería ser el último montaje: %+v", e)
	}
	if _, ok := findMount(es, "/mnt/my disk"); !ok {
		t.Error("escape \\040 no decodificado")
	}
}

func TestModprobeDirectives(t *testing.T) {
	texts := []string{"# x\ninstall cramfs /bin/false\nblacklist cramfs\n", "install usb-storage /usr/bin/true\n"}
	dis, bl, _ := modprobeDirectives(texts, "cramfs")
	if !dis || !bl {
		t.Errorf("cramfs: disabled=%v blacklisted=%v", dis, bl)
	}
	dis, bl, _ = modprobeDirectives(texts, "usb_storage")
	if !dis || bl {
		t.Errorf("usb_storage: disabled=%v blacklisted=%v", dis, bl)
	}
}

func TestParseKV(t *testing.T) {
	v, ok := parseKV("PASS_MAX_DAYS\t99999\n#PASS_MAX_DAYS 1\nPASS_MAX_DAYS 365\n", "PASS_MAX_DAYS", "", false)
	if !ok || v != "365" {
		t.Errorf("login.defs: %q %v", v, ok)
	}
	v, ok = parseKV("[Journal]\nstorage = persistent\n", "Storage", "=", true)
	if !ok || v != "persistent" {
		t.Errorf("ini: %q %v", v, ok)
	}
}

func TestParseSecpolINF(t *testing.T) {
	text := "[Unicode]\r\nUnicode=yes\r\n[System Access]\r\nMinimumPasswordLength = 14\r\nNewGuestName = \"Invitado\"\r\n" +
		"[Privilege Rights]\r\nSeDebugPrivilege = *S-1-5-32-544\r\nSeBackupPrivilege = *S-1-5-32-544,*S-1-5-32-551\r\n" +
		"[Registry Values]\r\nMACHINE\\System\\CurrentControlSet\\Control\\Lsa\\NoLMHash=4,1\r\n"
	m := parseSecpolINF(text)
	if v := secpolValue("system access", m["system access"]["minimumpasswordlength"]); v != int64(14) {
		t.Errorf("MinimumPasswordLength = %#v", v)
	}
	if v := secpolValue("system access", m["system access"]["newguestname"]); v != "Invitado" {
		t.Errorf("NewGuestName = %#v", v)
	}
	if v := secpolValue("privilege rights", m["privilege rights"]["sebackupprivilege"]); !reflect.DeepEqual(v, []any{"S-1-5-32-544", "S-1-5-32-551"}) {
		t.Errorf("SeBackupPrivilege = %#v", v)
	}
	if v := secpolValue("registry values", m["registry values"][`machine\system\currentcontrolset\control\lsa\nolmhash`]); v != int64(1) {
		t.Errorf("NoLMHash = %#v", v)
	}
}

func TestParseAuditpolBackup(t *testing.T) {
	text := "Machine Name,Policy Target,Subcategory,Subcategory GUID,Inclusion Setting,Exclusion Setting,Setting Value\n" +
		"PC,System,Process Creation,{0CCE922B-69AE-11D9-BED3-505054503030},Success,,1\n" +
		"PC,System,Logon,{0CCE9215-69AE-11D9-BED3-505054503030},Success and Failure,,3\n" +
		"PC,System,Option:CrashOnAuditFail,,Disabled,,0\n" +
		// Directiva por usuario: no es la del equipo.
		"PC,PC\\ana,Process Creation,{0CCE922B-69AE-11D9-BED3-505054503030},Failure,,2\n" +
		"PC,S-1-5-21-1-2-3-1001,Logon,{0CCE9215-69AE-11D9-BED3-505054503030},,Success,4\n"
	m, err := parseAuditpolBackup(text)
	if err != nil {
		t.Fatal(err)
	}
	if m["0cce922b-69ae-11d9-bed3-505054503030"].Value != 1 || m["0cce9215-69ae-11d9-bed3-505054503030"].Value != 3 {
		t.Errorf("auditpol: %+v", m)
	}
	if len(m) != 2 {
		t.Errorf("filas = %d, quiero 2", len(m))
	}
}

func TestDecodeTextUTF16(t *testing.T) {
	b := []byte{0xFF, 0xFE, 'h', 0, 'o', 0, 'l', 0, 'a', 0}
	if s := decodeText(b); s != "hola" {
		t.Errorf("UTF-16LE = %q", s)
	}
	if s := decodeText([]byte("\xef\xbb\xbfhola")); s != "hola" {
		t.Errorf("UTF-8 BOM = %q", s)
	}
}

func TestSplitRegistryPath(t *testing.T) {
	root, sub, err := splitRegistryPath(`HKEY_LOCAL_MACHINE\SOFTWARE\Policies`)
	if err != nil || root != "HKLM" || sub != `SOFTWARE\Policies` {
		t.Errorf("%s %s %v", root, sub, err)
	}
	if _, _, err := splitRegistryPath(`HKCU\x`); err == nil {
		t.Error("HKCU debería rechazarse (Adarve audita el equipo, no un usuario)")
	}
}

func TestDecodeLegacy(t *testing.T) {
	// "Creación del proceso" en Windows-1252/Latin-1 (como lo escribe auditpol).
	if got := decodeText([]byte("Creaci\xf3n del proceso")); got != "Creación del proceso" {
		t.Errorf("legacy = %q", got)
	}
	if got := decodeText([]byte("\xef\xbb\xbfCreación")); got != "Creación" {
		t.Errorf("UTF-8 con BOM = %q", got)
	}
}

func TestDpkgInstalled(t *testing.T) {
	for abbrev, want := range map[string]bool{
		"ii ": true, "hi ": true, // hi: retenido con apt-mark hold
		"iF ": true, "iU ": true, "iHR": true, // a medio instalar o configurar
		"rc ": false, "un ": false, "": false,
	} {
		if got := dpkgInstalled(abbrev); got != want {
			t.Errorf("%q → %v, quiero %v", abbrev, got, want)
		}
	}
}

func TestEffectiveSysctl(t *testing.T) {
	for _, c := range []struct {
		key        string
		all, own   int
		forwarding bool
		want       int
	}{
		{"ipv4/rp_filter", 1, 2, false, 2}, // «laxo» gana a «estricto»
		{"ipv4/rp_filter", 1, 0, false, 1},
		{"ipv4/send_redirects", 0, 1, false, 1},
		{"ipv4/log_martians", 1, 0, false, 1},
		{"ipv4/accept_source_route", 0, 1, false, 0},
		{"ipv4/accept_redirects", 0, 1, false, 1},
		{"ipv4/accept_redirects", 0, 1, true, 0},
		{"ipv6/accept_redirects", 0, 1, false, 1},
		{"ipv6/accept_redirects", 1, 0, false, 0},
		{"ipv6/accept_redirects", 1, 1, true, 0},
		{"ipv6/accept_ra", 0, 1, false, 1},
		{"ipv6/accept_ra", 0, 1, true, 0},
		{"ipv6/accept_ra", 0, 2, true, 2},
	} {
		family, name, _ := strings.Cut(c.key, "/")
		if got, ok := effectiveSysctl(family, name, c.all, c.own, c.forwarding); !ok || got != c.want {
			t.Errorf("%s all=%d propio=%d forwarding=%v: %d, quiero %d", c.key, c.all, c.own, c.forwarding, got, c.want)
		}
	}
}

func TestAptOption(t *testing.T) {
	const dump = `APT "";
APT::Periodic "";
APT::Periodic::Update-Package-Lists "1";
APT::Periodic::Unattended-Upgrade "7";
apt::periodic::enable "0";
DPkg::Post-Invoke:: "rm -f /var/cache/apt/archives/*.deb || true";
`
	for key, want := range map[string]string{
		"APT::Periodic::Unattended-Upgrade": "7",
		"APT::Periodic::Enable":             "0",
		"APT::Periodic::Verbose":            "<no está>",
		"APT::Periodic::Unattended":         "<no está>",
	} {
		got, ok := aptOption(dump, key)
		if !ok {
			got = "<no está>"
		}
		if got != want {
			t.Errorf("%s: %q, quiero %q", key, got, want)
		}
	}
}
