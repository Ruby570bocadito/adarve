package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// Kind indica qué se comprueba de una ruta con CheckAdminOnly.
type Kind int

const (
	// KindFile: nadie sin privilegios puede escribir, borrar ni cambiar los
	// permisos del fichero.
	KindFile Kind = iota
	// KindDir: además, nadie sin privilegios puede crear ficheros dentro.
	KindDir
	// KindAncestor: una carpeta por encima; basta con que nadie sin
	// privilegios pueda borrarla, renombrar su contenido o cambiar sus
	// permisos (crear subcarpetas, como en C:\, no permite sustituir nada).
	KindAncestor
)

// Problem es una ruta de Adarve que un usuario sin privilegios podría
// modificar.
type Problem struct {
	Path string
	Dir  bool
	Err  error
}

func (p Problem) Error() string { return p.Err.Error() }

// TrustProblems comprueba que la configuración de Adarve solo la pueden
// modificar los administradores (o root): el directorio de configuración y
// de datos, config.yaml, exceptions.yaml y rules.d. Las rutas que no existen
// no cuentan.
//
// Un config.yaml plantado por otro usuario podría apuntar las
// actualizaciones a un espejo suyo o esconder controles fallidos con
// excepciones: lo que devuelva esta función no debe usarse.
func TrustProblems() []Problem {
	out := check(nil, ConfigDir(), KindDir)
	if DataDir() != ConfigDir() {
		out = check(out, DataDir(), KindDir)
	}
	out = check(out, File(), KindFile)
	out = check(out, filepath.Join(ConfigDir(), "exceptions.yaml"), KindFile)
	return check(out, filepath.Join(ConfigDir(), "rules.d"), KindDir)
}

// DataProblems comprueba lo mismo de lo que Adarve guarda en la carpeta de
// datos. Lo más delicado son las instantáneas: rollback escribe, como
// administrador, los valores que digan.
func DataProblems() []Problem {
	out := check(nil, filepath.Join(DataDir(), "snapshots"), KindDir)
	out = check(out, filepath.Join(DataDir(), "reports"), KindDir)
	return check(out, filepath.Join(DataDir(), "schedule.log"), KindFile)
}

func check(out []Problem, path string, kind Kind) []Problem {
	if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
		return out
	}
	if err := CheckAdminOnly(path, kind); err != nil {
		out = append(out, Problem{Path: path, Dir: kind != KindFile, Err: err})
	}
	return out
}

// CheckTree comprueba que nadie sin privilegios pueda cambiar dir ni nada de
// lo que hay dentro.
func CheckTree(dir string) error {
	return filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
		case d.IsDir():
			err = CheckAdminOnly(p, KindDir)
		case d.Type().IsRegular():
			err = CheckAdminOnly(p, KindFile)
		default:
			_, err = checkChain(p, KindFile) // un enlace: cuenta adónde lleva
			return err
		}
		// Un fichero que ya no está (su carpeta se ha comprobado antes) lo ha
		// sustituido Adarve mientras tanto: el manifiesto de un cambio en curso.
		if p != dir && errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	})
}

// CheckRuleDir es CheckTree para una carpeta de reglas propias, que puede estar
// en cualquier sitio: comprueba también las que la contienen (quien pueda
// renombrar una pondría otra en su lugar).
func CheckRuleDir(dir string) error {
	dir, err := checkChain(dir, KindDir)
	if err != nil {
		return err
	}
	return CheckTree(dir)
}

// checkChain comprueba path y las carpetas que lo contienen, antes y después
// de seguir los enlaces. Devuelve la ruta sin enlaces.
func checkChain(path string, kind Kind) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", err
	}
	if err := CheckAdminOnly(real, kind); err != nil {
		return "", err
	}
	for _, p := range []string{abs, real} {
		for up := filepath.Dir(p); up != p; p, up = up, filepath.Dir(up) {
			if err := CheckAdminOnly(up, KindAncestor); err != nil {
				return "", err
			}
		}
	}
	return real, nil
}

// Quarantine aparta un fichero no fiable (lo renombra con el sufijo
// .no-confiable-<fecha>) para que Adarve no lo vuelva a leer. Devuelve el
// nuevo nombre.
func Quarantine(path string) (string, error) {
	dst := path + ".no-confiable-" + time.Now().Format("20060102-150405")
	if err := os.Rename(path, dst); err != nil {
		return "", fmt.Errorf("no se pudo apartar %s: %w", path, err)
	}
	return dst, nil
}
