package admin

// Rutas de usuarios y reportes (spec 013).

import (
	"net/http"

	"github.com/ovaldezb/valheis-timbrado/internal/acceso"
	core "github.com/ovaldezb/valheis-timbrado/internal/admin"
)

type tenantPropio struct {
	ID       string   `json:"id"`
	Nombre   string   `json:"nombre"`
	Emisores []string `json:"emisores"`
}

// yo es quién entró y qué puede hacer; con esto la consola arma su menú.
func (h *Handler) yo(w http.ResponseWriter, r *http.Request) error {
	s := sesion(r)
	var t *tenantPropio
	if !s.Global() {
		t = &tenantPropio{ID: s.TenantID, Nombre: s.TenantNombre, Emisores: append([]string{}, s.Emisores...)}
	}
	return ok(w, http.StatusOK, struct {
		ID       string           `json:"id"`
		Email    string           `json:"email"`
		Nombre   string           `json:"nombre"`
		Rol      acceso.Rol       `json:"rol"`
		Permisos []acceso.Permiso `json:"permisos"`
		Tenant   *tenantPropio    `json:"tenant"`
	}{s.UsuarioID, s.Email, s.Nombre, s.Rol, s.Permisos(), t})
}

func (h *Handler) listUsuarios(w http.ResponseWriter, r *http.Request) error {
	p, err := page(r)
	if err != nil {
		return err
	}
	items, next, err := h.Svc.ListUsuarios(r.Context(), p)
	if err != nil {
		return err
	}
	return ok(w, http.StatusOK, paged(items, next))
}

func (h *Handler) createUsuario(w http.ResponseWriter, r *http.Request) error {
	in, err := decode[core.CreateUsuarioInput](r)
	if err != nil {
		return err
	}
	u, invitado, err := h.Svc.CreateUsuario(r.Context(), actor(r), in)
	if err != nil {
		return err
	}
	return ok(w, http.StatusCreated, struct {
		core.Usuario
		Invitado bool `json:"invitado"`
	}{u, invitado})
}

func (h *Handler) updateUsuario(w http.ResponseWriter, r *http.Request) error {
	in, err := decode[core.UpdateUsuarioInput](r)
	if err != nil {
		return err
	}
	u, err := h.Svc.UpdateUsuario(r.Context(), actor(r), sesion(r).UsuarioID, r.PathValue("usuario"), in)
	if err != nil {
		return err
	}
	return ok(w, http.StatusOK, u)
}

func (h *Handler) reinvitar(w http.ResponseWriter, r *http.Request) error {
	if err := h.Svc.Reinvitar(r.Context(), actor(r), r.PathValue("usuario")); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *Handler) reporte(w http.ResponseWriter, r *http.Request) error {
	desde, hasta, err := rango(r)
	if err != nil {
		return err
	}
	rep, err := h.Svc.Reporte(r.Context(), filtro(r), desde, hasta)
	if err != nil {
		return err
	}
	return ok(w, http.StatusOK, rep)
}
