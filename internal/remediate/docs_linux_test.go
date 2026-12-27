//go:build linux

package remediate

import (
	"os"
	"strings"
	"testing"
)

// La guía de remediación dice en qué ficheros escribe Adarve: tienen que ser
// los de verdad.
func TestDocsDropIns(t *testing.T) {
	b, err := os.ReadFile("../../docs/remediacion.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{sysctlDropIn, sshdDropIn, sudoersDropIn, kmodFile("<módulo>")} {
		if !strings.Contains(string(b), "`"+path+"`") {
			t.Errorf("docs/remediacion.md no nombra %s", path)
		}
	}
}
