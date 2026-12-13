package admin

// Usuarios del portal (spec 013, D-033): quién entra, con qué rol y a qué tenant. Cognito autentica
// (contraseña y TOTP); este registro autoriza.

import (
	"context"
	"errors"
	"net/mail"
	"strings"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/acceso"
	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
)

// Usuario es una persona con acceso al portal.
type Usuario struct {
	ID        string     `json:"id" bson:"_id"` // sub de Cognito
	Email     string     `json:"email" bson:"email"`
	Nombre    string     `json:"nombre" bson:"nombre"`
	Rol       acceso.Rol `json:"rol" bson:"rol"`
	TenantID  string     `json:"tenant_id,omitempty" bson:"tenant_id,omitempty"`
	Active    bool       `json:"active" bson:"active"`
	Version   int64      `json:"version" bson:"version"`
	CreatedAt time.Time  `json:"created_at" bson:"created_at"`
	UpdatedAt time.Time  `json:"updated_at" bson:"updated_at"`
}

// UsuarioRepo persiste los usuarios. El correo es único.
type UsuarioRepo interface {
	Create(ctx context.Context, u Usuario) error
	Get(ctx context.Context, id string) (Usuario, error)
	List(ctx context.Context, p Page) ([]Usuario, string, error)
	Update(ctx context.Context, u Usuario, expected int64) error
}

// Directorio es el proveedor de identidad (Cognito).
type Directorio interface {
	// Invitar crea la cuenta y le envía una contraseña temporal. Si el correo ya tiene cuenta, la
	// devuelve sin enviar nada (invitado = false).
	Invitar(ctx context.Context, email string) (id string, invitado bool, err error)
	// Reinvitar envía otra contraseña temporal a quien todavía no entra por primera vez.
	// ErrYaEntro si ya definió su contraseña.
	Reinvitar(ctx context.Context, email string) error
	Habilitar(ctx context.Context, id string) error
	// Deshabilitar impide entrar y cierra las sesiones abiertas.
	Deshabilitar(ctx context.Context, id string) error
}

// ErrYaEntro indica que la cuenta ya tiene contraseña propia.
var ErrYaEntro = errors.New("la cuenta ya está activa")

// usuarioAuditado es lo que queda en la auditoría: sin el correo ni el nombre (FR-007).
type usuarioAuditado struct {
	ID       string     `json:"id" bson:"id"`
	Rol      acceso.Rol `json:"rol" bson:"rol"`
	TenantID string     `json:"tenant_id" bson:"tenant_id"`
	Active   bool       `json:"active" bson:"active"`
}

func (u Usuario) auditado() usuarioAuditado {
	return usuarioAuditado{ID: u.ID, Rol: u.Rol, TenantID: u.TenantID, Active: u.Active}
}

func errSinAcceso() error {
	return apperr.New(apperr.Authorization, "sin_acceso",
		"Tu usuario no tiene acceso al portal. Pide a un super administrador que te dé de alta")
}

// SesionDe resuelve el rol y el alcance de un usuario de Cognito. Falla cerrado: sin registro,
// inactivo o con el tenant inactivo, no hay sesión.
func (s *Service) SesionDe(ctx context.Context, sub string) (acceso.Sesion, error) {
	u, err := s.Usuarios.Get(ctx, sub)
	switch {
	case errors.Is(err, ErrNotFound):
		return acceso.Sesion{}, errSinAcceso()
	case err != nil:
		return acceso.Sesion{}, repoErr(err, "El usuario")
	case !u.Active || !u.Rol.Valido():
		return acceso.Sesion{}, errSinAcceso()
	}
	ses := acceso.Sesion{UsuarioID: u.ID, Email: u.Email, Nombre: u.Nombre, Rol: u.Rol}
	if ses.Global() {
		return ses, nil
	}
	t, err := s.Tenants.Get(ctx, u.TenantID)
	switch {
	case errors.Is(err, ErrNotFound):
		return acceso.Sesion{}, errSinAcceso()
	case err != nil:
		return acceso.Sesion{}, repoErr(err, "El tenant")
	case !t.Active:
		return acceso.Sesion{}, apperr.New(apperr.Authorization, "tenant_inactive",
			"La cuenta de tu empresa está desactivada. Contacta a soporte")
	}
	ses.TenantID, ses.TenantNombre, ses.Emisores = t.ID, t.Name, t.Emisores
	return ses, nil
}

// CreateUsuarioInput es el cuerpo del alta de usuario.
type CreateUsuarioInput struct {
	Email    string     `json:"email"`
	Nombre   string     `json:"nombre"`
	Rol      acceso.Rol `json:"rol"`
	TenantID string     `json:"tenant_id"`
}

// UpdateUsuarioInput es el cuerpo del cambio de usuario. El correo no cambia: es su cuenta.
type UpdateUsuarioInput struct {
	Version  *int64      `json:"version"`
	Nombre   *string     `json:"nombre"`
	Rol      *acceso.Rol `json:"rol"`
	TenantID *string     `json:"tenant_id"`
	Active   *bool       `json:"active"`
}

// validarUsuario revisa nombre, rol y que el tenant corresponda al rol.
func (s *Service) validarUsuario(ctx context.Context, u Usuario) error {
	var f apperr.Fields
	if n := runeLen(u.Nombre); n < 1 || n > 100 {
		f.Add("nombre", "longitud inválida", "1 a 100 caracteres")
	}
	switch u.Rol {
	case acceso.SuperAdmin:
		if u.TenantID != "" {
			f.Add("tenant_id", "un super administrador no pertenece a un tenant", "vacío")
		}
	case acceso.Admin:
		if u.TenantID == "" {
			f.Add("tenant_id", "obligatorio para un administrador", "id del tenant")
			break
		}
		switch _, err := s.Tenants.Get(ctx, u.TenantID); {
		case errors.Is(err, ErrNotFound):
			f.Add("tenant_id", "no existe", "id de un tenant")
		case err != nil:
			return repoErr(err, "El tenant")
		}
	default:
		f.Add("rol", "valor desconocido", "super_admin o admin")
	}
	return f.Err()
}

// CreateUsuario da acceso a una persona. Es seguro repetirlo: si la cuenta de Cognito ya existe, solo
// la vincula. invitado indica si se envió la contraseña temporal.
func (s *Service) CreateUsuario(ctx context.Context, a Actor, in CreateUsuarioInput) (u Usuario, invitado bool, err error) {
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if d, err := mail.ParseAddress(email); err != nil || d.Address != email || len(email) > 254 {
		return Usuario{}, false, apperr.Invalid("email", "formato inválido", "correo@empresa.mx")
	}
	now := s.now()
	u = Usuario{Email: email, Nombre: strings.TrimSpace(in.Nombre), Rol: in.Rol, TenantID: in.TenantID,
		Active: true, Version: 1, CreatedAt: now, UpdatedAt: now}
	if err := s.validarUsuario(ctx, u); err != nil {
		return Usuario{}, false, err
	}
	if u.ID, invitado, err = s.Directorio.Invitar(ctx, email); err != nil {
		return Usuario{}, false, errDirectorio(err)
	}
	if err := s.Usuarios.Create(ctx, u); err != nil {
		// La cuenta de Cognito sin registro no puede ver nada; repetir el alta la vincula.
		return Usuario{}, false, repoErr(err, "El usuario")
	}
	if !invitado {
		// La cuenta ya existía y pudo quedar deshabilitada.
		if err := s.Directorio.Habilitar(ctx, u.ID); err != nil {
			return Usuario{}, false, errDirectorio(err)
		}
	}
	s.record(ctx, a, "usuario.create", "usuario/"+u.ID, "ok", nil, u.auditado())
	return u, invitado, nil
}

// ListUsuarios lista los usuarios paginados.
func (s *Service) ListUsuarios(ctx context.Context, p Page) ([]Usuario, string, error) {
	p, err := NormalizePage(p)
	if err != nil {
		return nil, "", err
	}
	items, next, err := s.Usuarios.List(ctx, p)
	return items, next, repoErr(err, "El listado")
}

// UpdateUsuario cambia nombre, rol, tenant o estado. Nadie se cambia a sí mismo: así siempre queda al
// menos un super administrador.
func (s *Service) UpdateUsuario(ctx context.Context, a Actor, propio, id string, in UpdateUsuarioInput) (Usuario, error) {
	if err := checkVersion(in.Version); err != nil {
		return Usuario{}, err
	}
	if propio != "" && propio == id {
		return Usuario{}, apperr.New(apperr.Conflict, "usuario_propio",
			"No puedes cambiar tu propio acceso; pídelo a otro super administrador")
	}
	before, err := s.Usuarios.Get(ctx, id)
	if err != nil {
		return Usuario{}, repoErr(err, "El usuario")
	}
	if before.Version != *in.Version {
		return Usuario{}, repoErr(ErrVersion, "El usuario")
	}
	u := before
	if in.Nombre != nil {
		u.Nombre = strings.TrimSpace(*in.Nombre)
	}
	if in.Rol != nil {
		u.Rol = *in.Rol
	}
	if in.TenantID != nil {
		u.TenantID = *in.TenantID
	}
	if in.Active != nil {
		u.Active = *in.Active
	}
	if err := s.validarUsuario(ctx, u); err != nil {
		return Usuario{}, err
	}
	if u.Active && !before.Active {
		if err := s.Directorio.Habilitar(ctx, id); err != nil {
			return Usuario{}, errDirectorio(err)
		}
	}
	u.Version, u.UpdatedAt = before.Version+1, s.now()
	if err := s.Usuarios.Update(ctx, u, before.Version); err != nil {
		return Usuario{}, repoErr(err, "El usuario")
	}
	s.record(ctx, a, "usuario.update", "usuario/"+id, "ok", before.auditado(), u.auditado())
	if before.Active && !u.Active {
		// El acceso ya se cortó con el registro; esto además cierra sus sesiones en Cognito.
		if err := s.Directorio.Deshabilitar(ctx, id); err != nil {
			s.Log.Error("el usuario quedó sin acceso, pero su cuenta de Cognito sigue habilitada",
				"event", "directorio_failed", "usuario_id", id, "correlation_id", a.CorrelationID, "error", err.Error())
		}
	}
	return u, nil
}

// Reinvitar vuelve a enviar la invitación; la contraseña temporal vence a los 3 días.
func (s *Service) Reinvitar(ctx context.Context, a Actor, id string) error {
	u, err := s.Usuarios.Get(ctx, id)
	if err != nil {
		return repoErr(err, "El usuario")
	}
	if !u.Active {
		return apperr.New(apperr.Conflict, "usuario_inactive", "El usuario está dado de baja; actívalo primero")
	}
	switch err := s.Directorio.Reinvitar(ctx, u.Email); {
	case errors.Is(err, ErrYaEntro):
		return apperr.New(apperr.Conflict, "usuario_activo", "Esta persona ya entró al portal; si olvidó su contraseña, puede pedir otra")
	case err != nil:
		return errDirectorio(err)
	}
	s.record(ctx, a, "usuario.reinvitar", "usuario/"+id, "ok", nil, nil)
	return nil
}

func errDirectorio(err error) error {
	return apperr.Wrap(apperr.Unavailable, "directorio_unavailable", "El servicio de usuarios no está disponible", err)
}
