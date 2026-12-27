package cli

import (
	"fmt"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/Ruby570bocadito/adarve/internal/remediate"
)

func runtimeGOOS() string   { return runtime.GOOS }
func runtimeGOARCH() string { return runtime.GOARCH }

// plainArg es un argumento que no necesita comillas en ninguna terminal.
var plainArg = regexp.MustCompile(`^[\pL\pN_./:=+,-]+$`)

// quoteArg escribe un argumento de una orden que el usuario va a copiar en su
// terminal: vale igual en PowerShell que en bash. Con comillas dobles, que
// además entiende cmd, salvo que dentro haya algo que ahí significa otra cosa.
func quoteArg(s string) string {
	if plainArg.MatchString(s) {
		return s
	}
	special, single := "\"$`!\\", `'\''`
	if runtime.GOOS == "windows" {
		special, single = "\"$`!", "''" // ahí la barra es la de las rutas
	}
	if !strings.ContainsAny(s, special) {
		return `"` + s + `"`
	}
	return "'" + strings.ReplaceAll(s, "'", single) + "'"
}

// checkConfirmTimeout valida --confirm-timeout: el dead-man switch revierte
// remediate.DeadmanMargin después del fin del plazo de confirmación, así que
// un plazo menor no dejaría tiempo para confirmar.
func checkConfirmTimeout(d time.Duration) error {
	if d <= remediate.DeadmanMargin {
		return fmt.Errorf("--confirm-timeout debe ser mayor que %s (p. ej. 2m): es el tiempo para comprobar que sigues pudiendo entrar", remediate.DeadmanMargin)
	}
	return nil
}
