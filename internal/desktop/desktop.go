// Package desktop enseña un fichero en el navegador de quien está delante del
// equipo. Con sudo tiene su miga: un navegador no funciona como root, y el de
// quien ejecutó sudo no puede leer los ficheros de root.
package desktop

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Write crea un fichero que solo puede leer quien usa el escritorio, en un
// sitio donde su navegador lo alcanza, y devuelve su ruta: name con unas letras
// al azar. Quien lo pide lo borra.
func Write(name string, content []byte) (string, error) {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	ext := filepath.Ext(name)
	return write(strings.TrimSuffix(name, ext)+"-"+hex.EncodeToString(b)+ext, content)
}

// start lanza la orden que abre el navegador. Suele acabar enseguida, y si
// falla se sabe; si no acaba, es que el navegador es ella misma.
func start(cmd *exec.Cmd) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	ended := make(chan error, 1)
	go func() { ended <- cmd.Wait() }()
	select {
	case err := <-ended:
		return err
	case <-time.After(3 * time.Second):
		return nil
	}
}

// writeIn crea dir/name solo para su dueño, que es owner. No pasa por enlaces
// ni pisa nada: dir puede ser de alguien sin privilegios.
func writeIn(dir, name string, content []byte, owner func(*os.File) error) (string, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	f, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	if _, err = f.Write(content); err == nil {
		err = owner(f)
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = root.Remove(name)
		return "", err
	}
	return filepath.Join(dir, name), nil
}
