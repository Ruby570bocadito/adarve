package probes

import "testing"

// Los parsers leen la salida de herramientas del sistema auditado (sshd -T,
// /proc/self/mountinfo, secedit, auditpol…): ninguna entrada debe hacer
// caer a Adarve. Ver también internal/surface/fuzz_test.go.

func FuzzParseSSHD(f *testing.F) {
	f.Add("permitrootlogin no\nmaxauthtries 4\nlogingracetime 60\nciphers aes256-gcm@openssh.com,chacha20-poly1305@openssh.com\n")
	f.Add("ClientAliveInterval 1h30m\n")
	f.Add("Include /d\nMACs -umac*\nMatch User=root,!x Address \"*\"\nPermitRootLogin yes\nMatch all\n")
	f.Fuzz(func(t *testing.T, s string) {
		parseSSHDTest(s)
		k, v := splitSSHDLine(s)
		_, _ = k, v
		parseSSHDTime(s)
		read := func(p string) (string, error) {
			if p == "/c" {
				return s, nil
			}
			return "Match User x\nPermitRootLogin yes\n", nil
		}
		blocks, _ := parseSSHDConfig("/c", read, func(string) ([]string, error) { return []string{"/d"}, nil })
		if len(blocks) > 0 {
			sshdLookup(blocks[0].values, blocks[1:], "permitrootlogin")
		}
	})
}

func FuzzParseSudoers(f *testing.F) {
	f.Add("Defaults use_pty, !logfile\n#1000 ALL=(ALL) NOPASSWD: ALL\n@includedir /etc/sudoers.d\nana ALL = \\\n ALL # fin\n", "root:x:0:0::/root:/bin/sh")
	f.Add("@include \"a b\"\n%domain\\ admins ALL=ALL\nDefaults:ana logfile=\"x,y\"\\", "sudo:x:27:ana")
	f.Fuzz(func(t *testing.T, text, db string) {
		lines, err := parseSudoers("/etc/sudoers", func(p string) (string, error) {
			if p == "/etc/sudoers" {
				return text, nil
			}
			return "Defaults use_pty", nil
		}, func(string) ([]string, error) { return []string{"00-adarve", "copia.bak"}, nil })
		if err != nil {
			return
		}
		for _, l := range lines {
			if l.text == "" || l.where == "" {
				t.Errorf("línea vacía: %+v", l)
			}
		}
		facts := sudoersFacts(lines, false)
		if n := len(facts["grants"].([]string)); n > len(lines) {
			t.Errorf("%d reglas en %d líneas", n, len(lines))
		}
		adminGroups(db, lines)
		loginAccounts(db)
	})
}

func FuzzParseMountinfo(f *testing.F) {
	f.Add("36 35 98:0 /mnt1 /mnt\\040con\\040espacio rw,noatime master:1 - ext3 /dev/root rw,errors=continue\n")
	f.Fuzz(func(t *testing.T, s string) {
		entries := parseMountinfo(s)
		findMount(entries, "/tmp")
		unescapeMount(s)
	})
}

func FuzzModprobe(f *testing.F) {
	f.Add("install cramfs /bin/false\nblacklist cramfs\n# comentario\n", "cramfs")
	f.Fuzz(func(t *testing.T, text, module string) {
		modprobeDirectives([]string{text, text}, module)
	})
}

func FuzzParseSecpol(f *testing.F) {
	f.Add("[Unicode]\r\nUnicode=yes\r\n[System Access]\r\nMinimumPasswordLength = 14\r\nNewAdministratorName = \"Admin\"\r\n[Privilege Rights]\r\nSeDebugPrivilege = *S-1-5-32-544\r\n")
	f.Fuzz(func(t *testing.T, s string) {
		for section, kv := range parseSecpolINF(s) {
			for _, v := range kv {
				secpolValue(section, v)
			}
		}
	})
}

func FuzzParseAuditpol(f *testing.F) {
	f.Add("Machine Name,Policy Target,Subcategory,Subcategory GUID,Inclusion Setting,Exclusion Setting,Setting Value\r\nPC,System,Logon,{0CCE9215-69AE-11D9-BED3-505054503030},Success and Failure,,3\r\n")
	f.Fuzz(func(t *testing.T, s string) { _, _ = parseAuditpolBackup(s) })
}

func FuzzSplitRegistryPath(f *testing.F) {
	f.Add(`HKLM\SYSTEM\CurrentControlSet\Control\Lsa`)
	f.Add(`HKEY_CURRENT_USER\Software`)
	f.Fuzz(func(t *testing.T, s string) { _, _, _ = splitRegistryPath(s) })
}

// Texto de herramientas en UTF-16, UTF-8 o la página de códigos del sistema.
func FuzzDecodeText(f *testing.F) {
	f.Add([]byte{0xff, 0xfe, 'a', 0, 'b', 0})
	f.Add([]byte("año"))
	f.Fuzz(func(t *testing.T, b []byte) { decodeText(b) })
}
