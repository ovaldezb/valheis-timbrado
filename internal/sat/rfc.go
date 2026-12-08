// Package sat agrupa reglas del SAT que no dependen de catálogos: formato de RFC, tipo de persona
// y lectura de certificados (CSD).
package sat

import (
	"regexp"
	"time"
)

// Persona es el tipo de contribuyente que se deduce del RFC.
type Persona string

const (
	// Moral: RFC de 12 caracteres.
	Moral Persona = "moral"
	// Fisica: RFC de 13 caracteres.
	Fisica Persona = "fisica"
)

var rfcPattern = regexp.MustCompile(`^([A-ZÑ&]{3,4})(\d{2})(\d{2})(\d{2})([A-Z0-9]{2}[0-9A])$`)

// Genéricos del Anexo 20 (público en general y extranjeros): válidos aunque 01-01-01 no sea una
// fecha de constitución real.
var genericRFCs = map[string]bool{"XAXX010101000": true, "XEXX010101000": true}

// ValidRFC valida el formato del RFC (incluida la fecha) y devuelve el tipo de persona.
func ValidRFC(rfc string) (Persona, bool) {
	if genericRFCs[rfc] {
		return Fisica, true
	}
	m := rfcPattern.FindStringSubmatch(rfc)
	if m == nil {
		return "", false
	}
	// La letra Ñ ocupa 2 bytes: la longitud se mide en runas.
	if n := len([]rune(m[1])); n != 3 && n != 4 {
		return "", false
	}
	date := "20" + m[2] + "-" + m[3] + "-" + m[4]
	if _, err := time.Parse("2006-01-02", date); err != nil {
		return "", false
	}
	if len([]rune(m[1])) == 3 {
		return Moral, true
	}
	return Fisica, true
}
