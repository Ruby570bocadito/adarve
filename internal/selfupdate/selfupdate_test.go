package selfupdate

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// Con ADARVE_TEST_VERSION, este ejecutable hace de Adarve recién descargado:
// dice esa versión, con algún aviso en stderr, y termina.
func TestMain(m *testing.M) {
	if v := os.Getenv("ADARVE_TEST_VERSION"); v != "" {
		fmt.Fprintln(os.Stderr, "aviso: esto no es la versión")
		fmt.Println(v)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// fakeInstall prepara una carpeta con un Adarve instalado, que se sustituye
// por una copia de este ejecutable.
func fakeInstall(t *testing.T) (exe, newBin string) {
	t.Helper()
	exe = filepath.Join(t.TempDir(), "adarve")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	if err := os.WriteFile(exe, []byte("el instalado"), 0o755); err != nil {
		t.Fatal(err)
	}
	newBin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return exe, newBin
}

func installed(t *testing.T, exe string) (size int64, others []string) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Dir(exe))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() != filepath.Base(exe) {
			others = append(others, e.Name())
		}
	}
	fi, err := os.Stat(exe)
	if err != nil {
		t.Fatal(err)
	}
	return fi.Size(), others
}

// Una versión antigua, aunque esté bien firmada, no se instala con la etiqueta
// de la nueva; tampoco algo que no se puede ejecutar aquí.
func TestReplaceChecksVersion(t *testing.T) {
	exe, newBin := fakeInstall(t)
	before, _ := installed(t, exe)
	t.Setenv("ADARVE_TEST_VERSION", "0.5.0")
	err := replace(exe, newBin, "v9.9.9")
	if err == nil || !strings.Contains(err.Error(), "v9.9.9") || !strings.Contains(err.Error(), "0.5.0") {
		t.Errorf("versión antigua servida como la nueva: %v", err)
	}
	broken := filepath.Join(t.TempDir(), "roto")
	if err := os.WriteFile(broken, []byte("no es un programa"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := replace(exe, broken, "v9.9.9"); err == nil || !strings.Contains(err.Error(), "no funciona") {
		t.Errorf("descarga que no se puede ejecutar: %v", err)
	}
	if size, others := installed(t, exe); size != before || len(others) != 0 {
		t.Errorf("la instalación ha cambiado: %d bytes, junto a %v", size, others)
	}

	t.Setenv("ADARVE_TEST_VERSION", "9.9.9") // GoReleaser la pone sin la v
	if err := replace(exe, newBin, "v9.9.9"); err != nil {
		t.Fatal(err)
	}
	if size, _ := installed(t, exe); size == before {
		t.Error("no se ha instalado la versión nueva")
	}
}

// En Windows, el ejecutable de hace dos versiones puede seguir abierto (una
// consola que nadie ha cerrado): se aparta el actual con otro nombre, y se
// limpian todos cuando ya no se usan.
func TestReplaceWithOldInUse(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("en Linux no se aparta el ejecutable: se sustituye")
	}
	exe, newBin := fakeInstall(t)
	if err := os.WriteFile(exe+".old", []byte("el de antes"), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(exe + ".old") // abierto: Windows no deja borrarlo
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("ADARVE_TEST_VERSION", "9.9.9")
	err = replace(exe, newBin, "v9.9.9")
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	if _, others := installed(t, exe); len(others) != 2 {
		t.Errorf("ejecutables apartados: %v", others)
	}
	cleanupOld(exe)
	if _, others := installed(t, exe); len(others) != 0 {
		t.Errorf("sin borrar: %v", others)
	}
}

func TestParseChecksums(t *testing.T) {
	sum := strings.Repeat("a", 64)
	m := ParseChecksums(sum + "  adarve_linux_amd64.tar.gz\nbasura\n")
	if m["adarve_linux_amd64.tar.gz"] != sum || len(m) != 1 {
		t.Errorf("checksums: %v", m)
	}
}

// TestDownloadVerifiesChecksum simula un espejo de releases.
func TestDownloadVerifiesChecksum(t *testing.T) {
	var buf bytes.Buffer
	payload := []byte("#!/bin/sh\necho adarve\n")
	if runtime.GOOS == "windows" {
		zw := zip.NewWriter(&buf)
		f, _ := zw.Create("adarve.exe")
		f.Write(payload)
		zw.Close()
	} else {
		gz := gzip.NewWriter(&buf)
		tw := tar.NewWriter(gz)
		tw.WriteHeader(&tar.Header{Name: "adarve", Mode: 0o755, Size: int64(len(payload)), Typeflag: tar.TypeReg})
		tw.Write(payload)
		tw.Close()
		gz.Close()
	}
	archive := buf.Bytes()
	sum := sha256.Sum256(archive)
	asset := AssetName(runtime.GOOS, runtime.GOARCH)
	sums := []byte(fmt.Sprintf("%s  %s\n", hex.EncodeToString(sum[:]), asset))
	key := useTestKey(t)
	sig := signSums(t, key, sums)

	corrupt, unsigned, badSig := false, false, false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest/download/version.txt":
			fmt.Fprintln(w, "v9.9.9")
		case "/download/v9.9.9/checksums.txt":
			w.Write(sums)
		case "/download/v9.9.9/checksums.txt.sig":
			switch {
			case unsigned:
				http.NotFound(w, r)
			case badSig:
				w.Write(signSums(t, key, []byte("otras sumas")))
			default:
				w.Write(sig)
			}
		case "/download/v9.9.9/" + asset:
			if corrupt {
				w.Write(append([]byte{0}, archive...))
				return
			}
			w.Write(archive)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	// Lo que se rechaza no puede quedarse en la carpeta temporal.
	temp := t.TempDir()
	for _, k := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(k, temp)
	}
	rejected := func() {
		t.Helper()
		if left, _ := os.ReadDir(temp); len(left) != 1 { // la de la descarga buena
			t.Errorf("quedan %d carpetas", len(left))
		}
	}

	s := Source{BaseURL: srv.URL}
	tag, err := s.Latest(context.Background())
	if err != nil || tag != "v9.9.9" {
		t.Fatalf("Latest = %q, %v", tag, err)
	}
	bin, dir, signed, err := s.Download(context.Background(), tag)
	if err != nil || !signed {
		t.Fatalf("Download: %v (firmada: %v)", err, signed)
	}
	defer os.RemoveAll(dir)
	got, _ := os.ReadFile(bin)
	if !bytes.Equal(got, payload) {
		t.Error("binario extraído distinto")
	}

	corrupt = true
	if _, _, _, err := s.Download(context.Background(), tag); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Errorf("un archivo manipulado debe rechazarse, err = %v", err)
	}
	rejected()
	corrupt = false

	// Sin firma: se rechaza salvo con Unsigned (--insecure).
	unsigned = true
	if _, _, _, err := s.Download(context.Background(), tag); !errors.Is(err, ErrUnsigned) {
		t.Errorf("una release sin firma debe rechazarse, err = %v", err)
	}
	rejected()
	insecure := Source{BaseURL: srv.URL, Unsigned: true}
	if _, dir, signed, err := insecure.Download(context.Background(), tag); err != nil || signed {
		t.Errorf("con Unsigned, una release sin firma se acepta como no firmada: %v %v", signed, err)
	} else {
		os.RemoveAll(dir)
	}
	unsigned = false

	// Una firma inválida se rechaza siempre, también con Unsigned.
	badSig = true
	if _, _, _, err := insecure.Download(context.Background(), tag); err == nil || !strings.Contains(err.Error(), "firma") {
		t.Errorf("una firma inválida debe rechazarse, err = %v", err)
	}
	rejected()
	badSig = false

	if err := s.Published(context.Background(), "v9.9.9"); err != nil {
		t.Errorf("v9.9.9 está publicada: %v", err)
	}
	if err := s.Published(context.Background(), "v9.9.10"); !IsNotFound(err) {
		t.Errorf("una versión sin publicar debe dar 404: %v", err)
	}
}

func TestSourceValidate(t *testing.T) {
	for _, s := range []Source{
		{Repo: "Ruby570bocadito/adarve"},
		{BaseURL: "https://mirror.interno/adarve/releases"},
		{BaseURL: "http://127.0.0.1:8765"},
		{BaseURL: "http://localhost:8765/"},
	} {
		if err := s.Validate(); err != nil {
			t.Errorf("%+v: %v", s, err)
		}
	}
	for _, s := range []Source{
		{Repo: "nada"},
		{Repo: "a/b/c"},
		{BaseURL: "http://mirror.interno/releases"},
		{BaseURL: "http://192.168.1.5/releases"},
		{BaseURL: "ftp://mirror/releases"},
		{BaseURL: "mirror/releases"},
	} {
		if err := s.Validate(); err == nil {
			t.Errorf("%+v debería rechazarse", s)
		}
	}
	if err := get(context.Background(), "http://example.com/x", &bytes.Buffer{}, 10); err == nil {
		t.Error("get no debe descargar por HTTP fuera del propio equipo")
	}
}

func TestTagsAndCompare(t *testing.T) {
	for _, tag := range []string{"v1.2.3", "1.2.3", "v1.2.3-rc.1"} {
		if !ValidTag(tag) {
			t.Errorf("%s es válida", tag)
		}
	}
	for _, tag := range []string{"", "v1.2", "../v1.2.3", "v1.2.3?x", "v1.2.3/../x", "latest"} {
		if ValidTag(tag) {
			t.Errorf("%q no es válida", tag)
		}
	}
	for v, want := range map[string]bool{
		"v0.3.1": true, "0.3.1": true, "v1.0.0-rc.1": true,
		// make build pone lo que diga git describe.
		"dev": false, "021bf5c": false, "v0.4.3-57-g021bf5c": false, "v1.0.0-dirty": false, "v1.0.0-rc.1-3-gabcdef0-dirty": false,
	} {
		if IsRelease(v) != want {
			t.Errorf("IsRelease(%s) = %v", v, !want)
		}
	}
	for _, c := range []struct {
		a, b string
		want int
		ok   bool
	}{
		{"v0.3.2", "v0.3.1", 1, true},
		{"v0.3.0", "v0.3.1", -1, true},
		{"0.3.1", "v0.3.1", 0, true},
		{"v0.3.1", "dev", 0, false},
		{"v0.10.0", "v0.9.9", 1, true},
		{"v1.0.0", "v1.0.0-rc.1", 1, true},
		{"v1.0.0-rc.1", "v1.0.0", -1, true},
		{"v1.0.0-rc.2", "v1.0.0-rc.1", 1, true},
		{"v1.0.0-rc.10", "v1.0.0-rc.9", 1, true},
		{"v1.0.0-rc.1", "v1.0.0-beta.2", 1, true},
		{"v1.0.0-rc.1", "v1.0.0-rc", 1, true},
		{"v1.0.0-1", "v1.0.0-rc", -1, true},
		{"v0.4.3", "v0.4.3-57-g021bf5c", 0, false},
	} {
		if got, ok := Compare(c.a, c.b); got != c.want || ok != c.ok {
			t.Errorf("Compare(%s, %s) = %d, %v", c.a, c.b, got, ok)
		}
	}
}

// newKey genera una clave de prueba; pubPEM es su clave pública, como en
// release-signing.pub.
func newKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func pubPEM(t *testing.T, k *ecdsa.PrivateKey) []byte {
	t.Helper()
	der, err := x509.MarshalPKIXPublicKey(&k.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
}

// useTestKey sustituye la clave de las releases por una de prueba.
func useTestKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	k := newKey(t)
	old := releaseKeysPEM
	releaseKeysPEM = pubPEM(t, k)
	t.Cleanup(func() { releaseKeysPEM = old })
	return k
}

// signSums firma como lo hace el workflow de release
// (openssl dgst -sha256 -sign: ECDSA sobre SHA-256, DER).
func signSums(t *testing.T, k *ecdsa.PrivateKey, sums []byte) []byte {
	t.Helper()
	h := sha256.Sum256(sums)
	sig, err := ecdsa.SignASN1(rand.Reader, k, h[:])
	if err != nil {
		t.Fatal(err)
	}
	return sig
}

func TestVerifyChecksums(t *testing.T) {
	k := useTestKey(t)
	sums := []byte("abc  adarve_linux_amd64.tar.gz\n")
	if err := VerifyChecksums(sums, signSums(t, k, sums)); err != nil {
		t.Errorf("firma válida rechazada: %v", err)
	}
	if err := VerifyChecksums(append(sums, ' '), signSums(t, k, sums)); err == nil {
		t.Error("sumas manipuladas aceptadas")
	}
	other, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err := VerifyChecksums(sums, signSums(t, other, sums)); err == nil {
		t.Error("firma de otra clave aceptada")
	}
}

// Las claves incrustadas son válidas y son las mismas que llevan los
// instaladores: ni una menos ni una de más.
func TestReleaseKeyEverywhere(t *testing.T) {
	keys, err := releaseKeys()
	if err != nil || len(keys) == 0 {
		t.Fatalf("clave incrustada: %v", err)
	}
	pems := strings.Join(regexp.MustCompile(`(?s)-----BEGIN.*?-----END PUBLIC KEY-----`).FindAllString(readScript(t, "install.sh"), -1), "\n")
	if pems != strings.TrimSpace(string(releaseKeysPEM)) {
		t.Errorf("install.sh no lleva las claves públicas de internal/selfupdate/release-signing.pub:\n%s", pems)
	}
	var want, got []string
	for _, k := range keys {
		want = append(want, point(t, k))
	}
	list := regexp.MustCompile(`(?s)\$ReleaseKeys = @\((.*?)\)`).FindString(readScript(t, "install.ps1"))
	for _, m := range regexp.MustCompile(`'([^']+)'`).FindAllStringSubmatch(list, -1) {
		got = append(got, m[1])
	}
	if !slices.Equal(got, want) {
		t.Errorf("install.ps1 lleva %q, y las claves públicas son %q", got, want)
	}
}

// Una firma hecha por openssl con la clave real de las releases (la que usa
// el workflow) se verifica con la clave incrustada.
func TestOpenSSLSignature(t *testing.T) {
	sums, err := os.ReadFile("testdata/checksums.txt")
	if err != nil {
		t.Fatal(err)
	}
	sig, err := os.ReadFile("testdata/checksums.txt.sig")
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyChecksums(sums, sig); err != nil {
		t.Errorf("firma de openssl rechazada: %v", err)
	}
	if err := VerifyChecksums(bytes.Replace(sums, []byte("abc123"), []byte("abc124"), 1), sig); err == nil {
		t.Error("sumas manipuladas aceptadas")
	}
}
