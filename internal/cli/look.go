package cli

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/Ruby570bocadito/adarve/internal/config"
	"github.com/Ruby570bocadito/adarve/internal/probes"
	"github.com/Ruby570bocadito/adarve/internal/ui"
)

// lookPath es donde se recuerdan el diseño y el tema de la consola: con los
// datos de Adarve o, sin privilegios, en la carpeta del usuario.
func lookPath() (path string, user bool, err error) {
	const name = "consola.json"
	if probes.Privileged() || config.Env("HOME") != "" {
		return filepath.Join(config.DataDir(), name), false, nil
	}
	reports, err := config.UserReportsDir()
	return filepath.Join(filepath.Dir(reports), name), true, err
}

// loadLook lee el aspecto elegido. Si no hay o no se entiende, el de entrada:
// la consola descarta además lo que no conoce.
func loadLook() (l ui.Look) {
	path, _, err := lookPath()
	if err != nil {
		return l
	}
	if b, err := os.ReadFile(path); err == nil && json.Unmarshal(b, &l) != nil {
		return ui.Look{}
	}
	return l
}

func saveLook(l ui.Look) error {
	path, user, err := lookPath()
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if user {
		err = os.MkdirAll(dir, 0o750)
	} else {
		err = ensureDataDirs()
	}
	if err != nil {
		return err
	}
	b, err := json.Marshal(l)
	if err != nil {
		return err
	}
	// Aparte y luego en su sitio: nunca a través de un enlace ni a medias.
	f, err := os.CreateTemp(dir, ".consola-*.tmp")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	_, err = f.Write(append(b, '\n'))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
