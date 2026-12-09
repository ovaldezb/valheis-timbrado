package apperr

import (
	"errors"
	"fmt"
	"net/http"
	"testing"
)

func TestStatus(t *testing.T) {
	cases := map[Type]int{
		Authentication: 401, Authorization: 403, Validation: 422, NotFound: 404,
		Conflict: 409, Pac: 502, Unavailable: 503, Internal: 500, Type("x"): 500,
	}
	for ty, want := range cases {
		if got := Status(ty); got != want {
			t.Errorf("Status(%s) = %d, want %d", ty, got, want)
		}
	}
	if Status(Validation) != http.StatusUnprocessableEntity {
		t.Error("422")
	}
}

func TestAsAndWrap(t *testing.T) {
	base := errors.New("socket")
	e := Wrap(Unavailable, "db", "Base no disponible", base)
	wrapped := fmt.Errorf("ctx: %w", e)
	got := As(wrapped)
	if got != e || !errors.Is(wrapped, base) || got.Error() != "Base no disponible: socket" {
		t.Errorf("%v", got)
	}
	generic := As(errors.New("boom"))
	if generic.Type != Internal || generic.Message != "Error interno" {
		t.Errorf("%+v", generic)
	}
	if New(Pac, "pac_error", "x").WithDetail("CFDI40108").Detail != "CFDI40108" {
		t.Error("WithDetail")
	}
	if New(NotFound, "nf", "No existe").Error() != "No existe" {
		t.Error("Error()")
	}
}

func TestFields(t *testing.T) {
	var f Fields
	if f.Err() != nil {
		t.Error("sin campos no hay error")
	}
	f.Add("rfc", "formato inválido", "RFC")
	f.Add("codigo_postal", "no existe", "")
	e := As(f.Err())
	if e.Type != Validation || len(e.Fields) != 2 || e.Fields[0].Path != "rfc" {
		t.Errorf("%+v", e)
	}
	if one := Invalid("x", "y", "z"); len(one.Fields) != 1 || one.Fields[0].Expected != "z" {
		t.Errorf("%+v", one)
	}
}
