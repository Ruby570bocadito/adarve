package platform

import (
	"reflect"
	"testing"
)

func TestLinuxTags(t *testing.T) {
	cases := []struct {
		id, like string
		want     []string
	}{
		{"ubuntu", "debian", []string{"linux-ubuntu", "linux-debian", "linux"}},
		{"debian", "", []string{"linux-debian", "linux"}},
		{"rocky", "rhel centos fedora", []string{"linux-rocky", "linux-rhel", "linux-fedora", "linux"}},
		{"rhel", "fedora", []string{"linux-rhel", "linux-fedora", "linux"}},
		{"almalinux", "rhel centos fedora", []string{"linux-almalinux", "linux-rhel", "linux-fedora", "linux"}},
	}
	for _, c := range cases {
		if got := linuxTags(c.id, c.like); !reflect.DeepEqual(got, c.want) {
			t.Errorf("linuxTags(%q, %q) = %v, quiero %v", c.id, c.like, got, c.want)
		}
	}
}

func TestParseOSRelease(t *testing.T) {
	m := ParseOSRelease("NAME=\"Rocky Linux\"\nID=\"rocky\"\nID_LIKE=\"rhel centos fedora\"\n# comentario\nVERSION_ID='9.4'\n")
	if m["ID"] != "rocky" || m["ID_LIKE"] != "rhel centos fedora" || m["VERSION_ID"] != "9.4" {
		t.Errorf("os-release: %v", m)
	}
}

func TestDisplayName(t *testing.T) {
	if n := (Info{Name: "Ubuntu 24.04.1 LTS", Version: "24.04"}).DisplayName(); n != "Ubuntu 24.04.1 LTS" {
		t.Errorf("no debe repetir la versión: %q", n)
	}
	if n := (Info{Name: "Windows 11 Pro", Version: "24H2"}).DisplayName(); n != "Windows 11 Pro 24H2" {
		t.Errorf("Windows: %q", n)
	}
}

func TestWindowsFeatureTags(t *testing.T) {
	const guard = "windows-credential-guard"
	b2022 := []string{"windows-build-17763", "windows-build-18362"}
	b25H2 := append(b2022[:2:2], "windows-build-22621", "windows-build-26100")
	for _, c := range []struct {
		build         int
		role, edition string
		want          []string
	}{
		{26200, "workstation", "Professional", b25H2},
		{26200, "workstation", "ProfessionalEducation", b25H2},
		{26200, "workstation", "Core", b25H2},
		{26200, "workstation", "Enterprise", append(b25H2[:4:4], guard)},
		{26200, "workstation", "EducationN", append(b25H2[:4:4], guard)},
		{26200, "workstation", "IoTEnterpriseS", append(b25H2[:4:4], guard)},
		{20348, "server", "ServerStandard", append(b2022[:2:2], guard)},
		{20348, "dc", "ServerDatacenter", append(b2022[:2:2], guard)},
		{14393, "server", "ServerStandard", []string{guard}},
	} {
		if got := windowsFeatureTags(c.build, c.role, c.edition); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%d %s %s: %v, quiero %v", c.build, c.role, c.edition, got, c.want)
		}
	}
}

func TestSudoImpl(t *testing.T) {
	for _, c := range []struct{ path, version, want string }{
		{"/usr/bin/sudo", "Sudo version 1.9.15p5", TagSudoClassic},
		{"/usr/bin/sudo.ws", "Sudo version 1.9.16p2", TagSudoClassic}, // el clásico en Ubuntu 25.10+
		{"/usr/lib/cargo/bin/sudo", "", TagSudoRS},                    // sudo-rs en Ubuntu 25.10+
		{"/usr/bin/sudo-rs", "", TagSudoRS},
		{"/usr/bin/sudo", "sudo-rs 0.2.8", TagSudoRS}, // sudo-rs instalado como /usr/bin/sudo
		{"/usr/bin/sudo", "", TagSudoClassic},
	} {
		if got := sudoImpl(c.path, c.version); got != c.want {
			t.Errorf("sudoImpl(%q, %q) = %s, quiero %s", c.path, c.version, got, c.want)
		}
	}
}
