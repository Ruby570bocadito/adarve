package ui

import (
	"bytes"
	"io/fs"
	"regexp"
	"slices"
)

// Look es el aspecto de la consola: uno de los diseños de web/designs y el
// tema ("light", "dark" o "auto", el del sistema). Vacío es el de entrada.
//
// Lo recuerda Adarve y no el navegador: lo que guarda el navegador es de una
// dirección y un puerto, y la consola abre casi siempre en otro.
type Look struct {
	Design string `json:"design,omitempty"`
	Theme  string `json:"theme,omitempty"`
}

var reDesign = regexp.MustCompile(`^[a-z]{1,20}$`)

// known deja de l solo lo que existe: acaba escrito en la página.
func (s *Server) known(l Look) Look {
	if !reDesign.MatchString(l.Design) {
		l.Design = ""
	} else if _, err := fs.Stat(s.web, "designs/"+l.Design+"/ui/shell.js"); err != nil {
		l.Design = ""
	}
	if !slices.Contains([]string{"auto", "light", "dark"}, l.Theme) {
		l.Theme = ""
	}
	return l
}

// SetLook pone el aspecto con el que se abre la página.
func (s *Server) SetLook(l Look) {
	l = s.known(l)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.look = l
}

// dressed escribe el aspecto en la página, para que theme.js lo tenga antes de
// pintar nada.
func (s *Server) dressed(page []byte) []byte {
	s.mu.Lock()
	l := s.look
	s.mu.Unlock()
	attrs := ""
	if l.Design != "" {
		attrs += ` data-design="` + l.Design + `"`
	}
	if l.Theme != "" {
		attrs += ` data-choice="` + l.Theme + `"`
	}
	return bytes.Replace(page, []byte(`<html lang="es"`), []byte(`<html lang="es"`+attrs), 1)
}
