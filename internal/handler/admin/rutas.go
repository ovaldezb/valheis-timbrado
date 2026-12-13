package admin

// Tabla de rutas con su permiso y su alcance (spec 013, D-033). Es el único lugar donde se decide
// quién llega a un caso de uso.

import (
	"context"
	"net/http"
	"strings"

	"github.com/ovaldezb/valheis-timbrado/internal/acceso"
	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
)

type accion = func(http.ResponseWriter, *http.Request) error

// alcance revisa que lo pedido esté dentro de lo que la sesión alcanza.
type alcance func(acceso.Sesion, *http.Request) error

// ruta sin alcance se niega: olvidar declararlo no abre nada (FR-002).
type ruta struct {
	permiso acceso.Permiso
	alcance alcance
	fn      accion
}

func prohibido() error {
	return apperr.New(apperr.Authorization, "forbidden", "Tu rol no permite esta acción")
}

func noExiste(que string) error {
	return apperr.New(apperr.NotFound, "not_found", que+" no existe")
}

// plataforma: solo el super administrador.
func plataforma(s acceso.Sesion, _ *http.Request) error {
	if !s.Global() {
		return prohibido()
	}
	return nil
}

// porTenant: el {id} de la ruta. Lo ajeno responde igual que lo que no existe.
func porTenant(s acceso.Sesion, r *http.Request) error {
	if !s.AlcanzaTenant(r.PathValue("id")) {
		return noExiste("El tenant")
	}
	return nil
}

// porEmisor: el {rfc} de la ruta, normalizado como lo hacen los casos de uso.
func porEmisor(s acceso.Sesion, r *http.Request) error {
	if !s.AlcanzaEmisor(strings.ToUpper(strings.TrimSpace(r.PathValue("rfc")))) {
		return noExiste("El emisor")
	}
	return nil
}

// filtrada: la ruta no nombra un recurso; el handler acota la consulta con la sesión.
func filtrada(acceso.Sesion, *http.Request) error { return nil }

func (rt ruta) autorizada(h *Handler) accion {
	return func(w http.ResponseWriter, r *http.Request) error {
		ses := sesion(r)
		err := prohibido()
		if rt.alcance != nil && ses.Puede(rt.permiso) {
			err = rt.alcance(ses, r)
		}
		if err != nil {
			h.Svc.RecordDenied(r.Context(), actor(r), r.Method+" "+r.URL.Path)
			return err
		}
		return rt.fn(w, r)
	}
}

func (h *Handler) rutas() map[string]ruta {
	return map[string]ruta{
		"GET /v1/admin/yo": {acceso.VerPerfil, filtrada, h.yo},

		"GET /v1/admin/emisores":                                    {acceso.VerEmisores, filtrada, h.listEmisores},
		"POST /v1/admin/emisores":                                   {acceso.EditarEmisores, plataforma, h.createEmisor},
		"GET /v1/admin/emisores/{rfc}":                              {acceso.VerEmisores, porEmisor, h.getEmisor},
		"PATCH /v1/admin/emisores/{rfc}":                            {acceso.EditarEmisores, plataforma, h.updateEmisor},
		"GET /v1/admin/emisores/{rfc}/csd":                          {acceso.VerEmisores, porEmisor, h.listCSD},
		"POST /v1/admin/emisores/{rfc}/csd":                         {acceso.CargarCSD, porEmisor, h.uploadCSD},
		"DELETE /v1/admin/emisores/{rfc}/csd/{numero}":              {acceso.DesactivarCSD, plataforma, h.disableCSD},
		"GET /v1/admin/emisores/{rfc}/plantillas":                   {acceso.VerEmisores, porEmisor, h.listPlantillas},
		"POST /v1/admin/emisores/{rfc}/plantillas":                  {acceso.EditarEmisores, plataforma, h.createPlantilla},
		"GET /v1/admin/emisores/{rfc}/plantillas/{clave}":           {acceso.VerEmisores, porEmisor, h.getPlantilla},
		"PATCH /v1/admin/emisores/{rfc}/plantillas/{clave}":         {acceso.EditarEmisores, plataforma, h.updatePlantilla},
		"GET /v1/admin/emisores/{rfc}/series":                       {acceso.VerEmisores, porEmisor, h.listSeries},
		"PUT /v1/admin/emisores/{rfc}/series/{serie}/folio-inicial": {acceso.EditarEmisores, plataforma, h.setFolio},

		"GET /v1/admin/tenants":                        {acceso.ListarTenants, plataforma, h.listTenants},
		"POST /v1/admin/tenants":                       {acceso.EditarTenants, plataforma, h.createTenant},
		"GET /v1/admin/tenants/{id}":                   {acceso.VerTenant, porTenant, h.getTenant},
		"PATCH /v1/admin/tenants/{id}":                 {acceso.EditarTenants, plataforma, h.updateTenant},
		"GET /v1/admin/tenants/{id}/tokens":            {acceso.AdministrarTokens, porTenant, h.listTokens},
		"POST /v1/admin/tenants/{id}/tokens":           {acceso.AdministrarTokens, porTenant, h.issueToken},
		"DELETE /v1/admin/tenants/{id}/tokens/{last4}": {acceso.AdministrarTokens, porTenant, h.revokeToken},
		"GET /v1/admin/tenants/{id}/tarifas":           {acceso.AdministrarTarifas, plataforma, h.listarTarifas},
		"PUT /v1/admin/tenants/{id}/tarifas":           {acceso.AdministrarTarifas, plataforma, h.guardarTarifa},

		"GET /v1/admin/operacion/resumen":   {acceso.VerOperacion, filtrada, h.resumenOperacion},
		"GET /v1/admin/operacion/tendencia": {acceso.VerOperacion, filtrada, h.tendencia},
		"GET /v1/admin/operacion/eventos":   {acceso.VerOperacion, filtrada, h.buscarEventos},
		"GET /v1/admin/reportes/timbrado":   {acceso.VerReportes, filtrada, h.reporte},

		"GET /v1/admin/facturacion/{periodo}":                      {acceso.VerFacturacion, filtrada, h.facturacion},
		"GET /v1/admin/facturacion/{periodo}/tenants/{id}/detalle": {acceso.VerFacturacion, porTenant, h.detalleCSV},
		"POST /v1/admin/facturacion/{periodo}/cierre":              {acceso.CerrarFacturacion, plataforma, h.cerrarPeriodo},

		"GET /v1/admin/usuarios":                       {acceso.AdministrarUsuarios, plataforma, h.listUsuarios},
		"POST /v1/admin/usuarios":                      {acceso.AdministrarUsuarios, plataforma, h.createUsuario},
		"PATCH /v1/admin/usuarios/{usuario}":           {acceso.AdministrarUsuarios, plataforma, h.updateUsuario},
		"POST /v1/admin/usuarios/{usuario}/invitacion": {acceso.AdministrarUsuarios, plataforma, h.reinvitar},

		"GET /v1/admin/auditoria": {acceso.VerAuditoria, plataforma, h.audit},
		"GET /v1/admin/pac/saldo": {acceso.VerSaldo, plataforma, h.saldo},
	}
}

// sesionDe resuelve el rol de quien ya pasó Access.Authorize. El operador de la CLI es super
// administrador: es quien da de alta a los primeros usuarios (FR-004).
func (h *Handler) sesionDe(ctx context.Context, who string) (acceso.Sesion, error) {
	if sub, ok := strings.CutPrefix(who, actorConsola); ok {
		return h.Svc.SesionDe(ctx, sub)
	}
	return acceso.Sesion{Nombre: "Operador", Rol: acceso.SuperAdmin}, nil
}
