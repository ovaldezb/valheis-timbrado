package admin

// Dobles en memoria de los puertos de usuarios (spec 013).

import (
	"context"
	"fmt"
	"maps"
	"slices"
)

// MemUsuarios implementa UsuarioRepo en memoria.
type MemUsuarios struct {
	M    map[string]Usuario
	Fail error
}

func (r *MemUsuarios) Create(_ context.Context, u Usuario) error {
	if r.Fail != nil {
		return r.Fail
	}
	for _, x := range r.M {
		if x.ID == u.ID || x.Email == u.Email {
			return ErrExists
		}
	}
	r.M[u.ID] = u
	return nil
}

func (r *MemUsuarios) Get(_ context.Context, id string) (Usuario, error) {
	if r.Fail != nil {
		return Usuario{}, r.Fail
	}
	u, ok := r.M[id]
	if !ok {
		return Usuario{}, ErrNotFound
	}
	return u, nil
}

func (r *MemUsuarios) List(_ context.Context, p Page) ([]Usuario, string, error) {
	if r.Fail != nil {
		return nil, "", r.Fail
	}
	out := []Usuario{}
	for _, id := range slices.Sorted(maps.Keys(r.M)) {
		if id <= p.Cursor {
			continue
		}
		if len(out) == p.Limit {
			return out, out[len(out)-1].ID, nil
		}
		out = append(out, r.M[id])
	}
	return out, "", nil
}

func (r *MemUsuarios) Update(_ context.Context, u Usuario, expected int64) error {
	if r.Fail != nil {
		return r.Fail
	}
	if r.M[u.ID].Version != expected {
		return ErrVersion
	}
	r.M[u.ID] = u
	return nil
}

// FakeDirectorio implementa Directorio en memoria.
type FakeDirectorio struct {
	Cuentas        map[string]string // correo → id
	Deshabilitadas map[string]bool
	Invitaciones   int
	Fail           error
}

func (d *FakeDirectorio) Invitar(_ context.Context, email string) (string, bool, error) {
	if d.Fail != nil {
		return "", false, d.Fail
	}
	if id, ok := d.Cuentas[email]; ok {
		return id, false, nil
	}
	id := fmt.Sprintf("00000000-0000-0000-0000-%012d", len(d.Cuentas)+1)
	d.Cuentas[email] = id
	d.Invitaciones++
	return id, true, nil
}

func (d *FakeDirectorio) Reinvitar(_ context.Context, _ string) error {
	if d.Fail == nil {
		d.Invitaciones++
	}
	return d.Fail
}

func (d *FakeDirectorio) Habilitar(_ context.Context, id string) error {
	if d.Fail == nil {
		delete(d.Deshabilitadas, id)
	}
	return d.Fail
}

func (d *FakeDirectorio) Deshabilitar(_ context.Context, id string) error {
	if d.Fail == nil {
		d.Deshabilitadas[id] = true
	}
	return d.Fail
}
