// Package acceso define quién puede hacer qué en el portal (spec 013, D-033): roles, permisos y la
// sesión ya resuelta. No conoce HTTP, AWS ni la base.
package acceso

import "slices"

// Rol de una persona en el portal.
type Rol string

// Roles del portal.
const (
	// SuperAdmin opera la plataforma completa.
	SuperAdmin Rol = "super_admin"
	// Admin es la persona de un cliente: solo su tenant.
	Admin Rol = "admin"
)

// Valido indica si el rol existe.
func (r Rol) Valido() bool { _, ok := permisos[r]; return ok }

// Permiso es una acción del portal. La consola recibe la lista y con ella arma el menú.
type Permiso string

// Permisos del portal.
const (
	VerPerfil           Permiso = "perfil.ver"
	VerOperacion        Permiso = "operacion.ver"
	VerReportes         Permiso = "reportes.ver"
	VerFacturacion      Permiso = "facturacion.ver"
	CerrarFacturacion   Permiso = "facturacion.cerrar"
	VerTenant           Permiso = "tenant.ver"
	ListarTenants       Permiso = "tenant.listar"
	EditarTenants       Permiso = "tenant.editar"
	AdministrarTarifas  Permiso = "tarifa.administrar"
	AdministrarTokens   Permiso = "token.administrar"
	VerEmisores         Permiso = "emisor.ver"
	EditarEmisores      Permiso = "emisor.editar"
	CargarCSD           Permiso = "csd.cargar"
	DesactivarCSD       Permiso = "csd.desactivar"
	VerSaldo            Permiso = "saldo.ver"
	VerAuditoria        Permiso = "auditoria.ver"
	AdministrarUsuarios Permiso = "usuario.administrar"
)

var delCliente = []Permiso{VerPerfil, VerOperacion, VerReportes, VerFacturacion, VerTenant, AdministrarTokens,
	VerEmisores, CargarCSD}

var permisos = map[Rol][]Permiso{
	Admin: delCliente,
	SuperAdmin: append(slices.Clone(delCliente), CerrarFacturacion, ListarTenants, EditarTenants,
		AdministrarTarifas, EditarEmisores, DesactivarCSD, VerSaldo, VerAuditoria, AdministrarUsuarios),
}

// Sesion es una persona ya autenticada y con su rol resuelto. El valor cero no puede nada.
type Sesion struct {
	UsuarioID string // sub de Cognito; vacío para el operador de la CLI
	Email     string
	Nombre    string
	Rol       Rol
	// TenantID y Emisores acotan a un Admin. En un SuperAdmin van vacíos y no significan nada.
	TenantID     string
	TenantNombre string
	Emisores     []string
}

// Global indica que la sesión no está acotada a un tenant.
func (s Sesion) Global() bool { return s.Rol == SuperAdmin }

// Puede indica si el rol tiene el permiso.
func (s Sesion) Puede(p Permiso) bool { return slices.Contains(permisos[s.Rol], p) }

// Permisos lista los del rol.
func (s Sesion) Permisos() []Permiso { return slices.Clone(permisos[s.Rol]) }

// AlcanzaTenant indica si la sesión puede tocar ese tenant.
func (s Sesion) AlcanzaTenant(id string) bool {
	return s.Global() || (s.Rol == Admin && s.TenantID != "" && s.TenantID == id)
}

// AlcanzaEmisor indica si la sesión puede tocar ese RFC.
func (s Sesion) AlcanzaEmisor(rfc string) bool {
	return s.Global() || (s.Rol == Admin && s.TenantID != "" && slices.Contains(s.Emisores, rfc))
}
