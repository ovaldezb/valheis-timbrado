// Package apperr define los errores de dominio con tipo estable, código, campos y detalle del PAC
// (formato de error común de las specs 002 y 003).
package apperr

import (
	"errors"
	"net/http"
)

// Type clasifica el error; determina el código HTTP.
type Type string

// Tipos de error.
const (
	Authentication Type = "authentication"
	Authorization  Type = "authorization"
	Validation     Type = "validation"
	NotFound       Type = "not_found"
	Conflict       Type = "conflict"
	Pac            Type = "pac"
	Unavailable    Type = "unavailable"
	Internal       Type = "internal"
)

// Field describe un campo con error.
type Field struct {
	Path     string `json:"path"`
	Reason   string `json:"reason"`
	Expected string `json:"expected,omitempty"`
}

// Error es un error de dominio.
type Error struct {
	Type    Type    `json:"type"`
	Code    string  `json:"code"`
	Message string  `json:"message"`
	Fields  []Field `json:"fields,omitempty"`
	// Detail conserva el código o mensaje original del PAC o del SAT.
	Detail string `json:"detail,omitempty"`
	cause  error
}

func (e *Error) Error() string {
	if e.cause != nil {
		return e.Message + ": " + e.cause.Error()
	}
	return e.Message
}

// Unwrap expone la causa (nunca se serializa).
func (e *Error) Unwrap() error { return e.cause }

// New crea un error de dominio.
func New(t Type, code, message string, fields ...Field) *Error {
	return &Error{Type: t, Code: code, Message: message, Fields: fields}
}

// Wrap crea un error de dominio con una causa interna (para logs; no se expone al cliente).
func Wrap(t Type, code, message string, cause error) *Error {
	return &Error{Type: t, Code: code, Message: message, cause: cause}
}

// WithDetail agrega el detalle original del PAC.
func (e *Error) WithDetail(detail string) *Error {
	e.Detail = detail
	return e
}

// Invalid es un error de validación de un solo campo.
func Invalid(path, reason, expected string) *Error {
	return New(Validation, "invalid_field", "La solicitud tiene campos inválidos",
		Field{Path: path, Reason: reason, Expected: expected})
}

// Fields acumula errores de validación y los convierte en un solo error.
type Fields []Field

// Add agrega un campo con error.
func (f *Fields) Add(path, reason, expected string) {
	*f = append(*f, Field{Path: path, Reason: reason, Expected: expected})
}

// Err devuelve nil si no hay campos con error.
func (f Fields) Err() error {
	if len(f) == 0 {
		return nil
	}
	return New(Validation, "invalid_field", "La solicitud tiene campos inválidos", f...)
}

// As extrae el error de dominio; si err no lo es, devuelve un error interno genérico.
func As(err error) *Error {
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return Wrap(Internal, "internal_error", "Error interno", err)
}

// Status devuelve el código HTTP del tipo.
func Status(t Type) int {
	switch t {
	case Authentication:
		return http.StatusUnauthorized
	case Authorization:
		return http.StatusForbidden
	case Validation:
		return http.StatusUnprocessableEntity
	case NotFound:
		return http.StatusNotFound
	case Conflict:
		return http.StatusConflict
	case Pac:
		return http.StatusBadGateway
	case Unavailable:
		return http.StatusServiceUnavailable
	}
	return http.StatusInternalServerError
}
