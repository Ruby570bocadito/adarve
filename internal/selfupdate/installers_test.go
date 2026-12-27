package selfupdate

import (
	"archive/tar"
	"compress/gzip"
	"crypto/ecdsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// Pruebas de scripts/install.sh y scripts/install.ps1 que no instalan nada:
// cargan sus funciones y llaman a cada una. El recorrido completo lo hacen
// scripts/e2e/install-linux.sh e install-windows.ps1 en el CI.

func readScript(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("../../scripts", name))
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

// point es una clave pública como la lleva install.ps1: X e Y en base64.
func point(t *testing.T, k *ecdsa.PublicKey) string {
	t.Helper()
	b, err := k.Bytes() // 0x04 || X || Y
	if err != nil || len(b) != 65 {
		t.Fatalf("clave pública: %v", err)
	}
	return base64.StdEncoding.EncodeToString(b[1:])
}

func writeFile(t *testing.T, path string, content []byte) {
	t.Helper()
	if err := os.WriteFile(path, content, 0o755); err != nil {
		t.Fatal(err)
	}
}

// installSh ejecuta code con las funciones de install.sh: todo el script menos
// la última línea, que es la que instala.
func installSh(t *testing.T, code string, env ...string) (string, error) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("install.sh es para Linux")
	}
	lib, ok := strings.CutSuffix(strings.TrimSpace(readScript(t, "install.sh")), "\nmain \"$@\"")
	if !ok {
		t.Fatal("la última línea de install.sh ya no es la llamada a main")
	}
	cmd := exec.Command("bash", "-c", lib+"\nset -euo pipefail\nsetup_colors\n"+code)
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// Mientras se cambia de clave, vale la firma de cualquiera de las que lleva el
// instalador, y ninguna otra.
func TestInstallShSignature(t *testing.T) {
	if _, err := exec.LookPath("openssl"); err != nil {
		t.Skip("necesita openssl")
	}
	oldKey, key := newKey(t), newKey(t)
	dir := t.TempDir()
	sums := []byte("abc  adarve_linux_amd64.tar.gz\n")
	writeFile(t, filepath.Join(dir, "claves.pem"), append(pubPEM(t, oldKey), pubPEM(t, key)...))
	writeFile(t, filepath.Join(dir, "sums"), sums)
	for _, c := range []struct {
		what string
		key  *ecdsa.PrivateKey
		ok   bool
	}{{"la clave antigua", oldKey, true}, {"la nueva", key, true}, {"una ajena", newKey(t), false}} {
		writeFile(t, filepath.Join(dir, "sums.sig"), signSums(t, c.key, sums))
		out, err := installSh(t, `release_keys() { cat "$TMP/claves.pem"; }
INSECURE=0
check_signature "$TMP/sums" "$TMP/sums.sig"`, "TMP="+dir)
		if (err == nil) != c.ok || strings.Contains(out, "verificada") != c.ok {
			t.Errorf("firmado con %s: %v\n%s", c.what, err, out)
		}
	}
}

// Una versión antigua, aunque esté bien firmada, no se instala con la etiqueta
// de la nueva; tampoco un binario que no funciona aquí.
func TestInstallShVersion(t *testing.T) {
	for _, c := range []struct {
		what, binary, version, want string
	}{
		{"la pedida", "#!/bin/sh\necho 9.9.9\n", "v9.9.9", ""},
		{"un archivo local, sin pedir ninguna", "#!/bin/sh\necho 0.5.0\n", "latest", ""},
		{"otra", "#!/bin/sh\necho 0.5.0\n", "v9.9.9", "es de otra versión (0.5.0)"},
		{"un binario que falla", "#!/bin/sh\nexit 1\n", "v9.9.9", "no funciona en este equipo"},
	} {
		tmp, prefix := t.TempDir(), t.TempDir()
		installed := filepath.Join(prefix, "adarve")
		writeFile(t, installed, []byte("el instalado"))
		f, err := os.Create(filepath.Join(tmp, "a.tar.gz"))
		if err != nil {
			t.Fatal(err)
		}
		gz := gzip.NewWriter(f)
		tw := tar.NewWriter(gz)
		if err := tw.WriteHeader(&tar.Header{Name: "adarve", Mode: 0o755, Size: int64(len(c.binary)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		_, _ = tw.Write([]byte(c.binary))
		tw.Close()
		gz.Close()
		f.Close()

		out, err := installSh(t, `ASSET=a.tar.gz BIN="$PREFIX/adarve"
install_from_archive`, "TMP="+tmp, "PREFIX="+prefix, "VERSION="+c.version)
		got, _ := os.ReadFile(installed)
		entries, _ := os.ReadDir(prefix)
		if c.want == "" && (err != nil || string(got) != c.binary) {
			t.Errorf("%s: %v\n%s", c.what, err, out)
		}
		if c.want != "" && (err == nil || !strings.Contains(out, c.want) || string(got) != "el instalado") {
			t.Errorf("%s: %v, instalado %q\n%s", c.what, err, got, out)
		}
		if len(entries) != 1 {
			t.Errorf("%s: quedan restos en la carpeta: %v", c.what, entries)
		}
	}
}

// «curl … | bash -s -- --help»: el script llega por la entrada estándar y no hay
// fichero del que leer la ayuda.
func TestInstallShHelp(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("install.sh es para Linux")
	}
	cmd := exec.Command("bash", "-s", "--", "--help")
	cmd.Stdin = strings.NewReader(readScript(t, "install.sh"))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	// Todas las opciones que entiende, y ningún trozo de código.
	for _, m := range regexp.MustCompile(`(?m)^      (--[a-z-]+)\)`).FindAllStringSubmatch(readScript(t, "install.sh"), -1) {
		if !strings.Contains(string(out), m[1]) {
			t.Errorf("la ayuda no explica %s", m[1])
		}
	}
	if s := string(out); !strings.HasPrefix(s, "Adarve") || strings.Contains(s, "set -euo") {
		t.Errorf("ayuda:\n%s", s)
	}
}

// El workflow de release acepta la clave de firma si su pública es una de las
// que llevan los clientes, esté en el puesto que esté.
func TestReleaseWorkflowKey(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("el workflow de release se ejecuta en Linux")
	}
	if _, err := exec.LookPath("openssl"); err != nil {
		t.Skip("necesita openssl")
	}
	b, err := os.ReadFile("../../.github/workflows/release.yml")
	if err != nil {
		t.Fatal(err)
	}
	var wf struct {
		Jobs map[string]struct {
			Steps []struct{ Name, Run string }
		}
	}
	if err := yaml.Unmarshal(b, &wf); err != nil {
		t.Fatal(err)
	}
	steps := map[string]string{}
	for _, s := range wf.Jobs["release"].Steps {
		steps[s.Name] = s.Run
	}

	oldKey, key := newKey(t), newKey(t)
	repo, runner := t.TempDir(), t.TempDir()
	for _, d := range []string{"internal/selfupdate", "dist"} {
		if err := os.MkdirAll(filepath.Join(repo, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(repo, "internal/selfupdate/release-signing.pub"), append(pubPEM(t, oldKey), pubPEM(t, key)...))
	run := func(step, secret string) (string, error) {
		t.Helper()
		if steps[step] == "" {
			t.Fatalf("release.yml no tiene el paso «%s»", step)
		}
		cmd := exec.Command("bash", "-e", "-c", steps[step])
		cmd.Dir = repo
		cmd.Env = append(os.Environ(), "KEY="+secret, "RUNNER_TEMP="+runner, "GITHUB_ENV="+filepath.Join(runner, "env"))
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	secret := func(k *ecdsa.PrivateKey) string {
		der, err := x509.MarshalECPrivateKey(k)
		if err != nil {
			t.Fatal(err)
		}
		return string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der}))
	}
	sums := []byte("abc  adarve_linux_amd64.tar.gz\n")
	writeFile(t, filepath.Join(repo, "dist/checksums.txt"), sums)
	for what, k := range map[string]*ecdsa.PrivateKey{"la clave antigua": oldKey, "la nueva": key} {
		if out, err := run("Clave de firma de las releases", secret(k)); err != nil {
			t.Errorf("%s: %v\n%s", what, err, out)
		}
		writeFile(t, filepath.Join(repo, "dist/checksums.txt.sig"), signSums(t, k, sums))
		if out, err := run("Comprobar la firma publicada", ""); err != nil {
			t.Errorf("firma con %s: %v\n%s", what, err, out)
		}
	}
	for what, s := range map[string]string{"una clave ajena": secret(newKey(t)), "algo que no es una clave": "hola", "nada": ""} {
		if out, err := run("Clave de firma de las releases", s); err == nil || !strings.Contains(out, "::error::") {
			t.Errorf("%s: %v\n%s", what, err, out)
		}
	}
}

// install.ps1 se ve bien se ejecute como se ejecute porque solo lleva ASCII; las
// tildes las pone Es, así que ningún mensaje las puede llevar sin pasar por ella.
func TestInstallPs1ASCII(t *testing.T) {
	for i, line := range strings.Split(readScript(t, "install.ps1"), "\n") {
		if regexp.MustCompile(`[^\t -~]`).MatchString(line) {
			t.Errorf("línea %d: caracteres que no son ASCII: %s", i+1, line)
		}
		if regexp.MustCompile(`[aeioun?]~`).MatchString(line) && !strings.HasPrefix(line, "#") && !strings.Contains(line, "(Es ") {
			t.Errorf("línea %d: el texto no pasa por Es: %s", i+1, line)
		}
	}
}
