// Package admin expone los casos de uso de administración como la API /v1/admin/* (contrato en
// specs/003-admin-api/contracts/admin.openapi.yaml).
package admin

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/aws/aws-lambda-go/events"

	core "github.com/ovaldezb/valheis-timbrado/internal/admin"
	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/httpapi"
)

// Handler atiende la API de administración.
type Handler struct {
	Svc    *core.Service
	Access Access
	Log    *slog.Logger

	mux *http.ServeMux
}

// New arma el handler con sus rutas.
func New(svc *core.Service, access Access, log *slog.Logger) *Handler {
	h := &Handler{Svc: svc, Access: access, Log: log, mux: http.NewServeMux()}
	routes := map[string]func(http.ResponseWriter, *http.Request) error{
		"GET /v1/admin/emisores":                                    h.listEmisores,
		"POST /v1/admin/emisores":                                   h.createEmisor,
		"GET /v1/admin/emisores/{rfc}":                              h.getEmisor,
		"PATCH /v1/admin/emisores/{rfc}":                            h.updateEmisor,
		"GET /v1/admin/emisores/{rfc}/csd":                          h.listCSD,
		"POST /v1/admin/emisores/{rfc}/csd":                         h.uploadCSD,
		"DELETE /v1/admin/emisores/{rfc}/csd/{numero}":              h.disableCSD,
		"GET /v1/admin/emisores/{rfc}/plantillas":                   h.listPlantillas,
		"POST /v1/admin/emisores/{rfc}/plantillas":                  h.createPlantilla,
		"GET /v1/admin/emisores/{rfc}/plantillas/{clave}":           h.getPlantilla,
		"PATCH /v1/admin/emisores/{rfc}/plantillas/{clave}":         h.updatePlantilla,
		"GET /v1/admin/emisores/{rfc}/series":                       h.listSeries,
		"PUT /v1/admin/emisores/{rfc}/series/{serie}/folio-inicial": h.setFolio,
		"GET /v1/admin/tenants":                                     h.listTenants,
		"POST /v1/admin/tenants":                                    h.createTenant,
		"GET /v1/admin/tenants/{id}":                                h.getTenant,
		"PATCH /v1/admin/tenants/{id}":                              h.updateTenant,
		"GET /v1/admin/tenants/{id}/tokens":                         h.listTokens,
		"POST /v1/admin/tenants/{id}/tokens":                        h.issueToken,
		"DELETE /v1/admin/tenants/{id}/tokens/{last4}":              h.revokeToken,
		"GET /v1/admin/auditoria":                                   h.audit,
		"GET /v1/admin/pac/saldo":                                   h.saldo,
		// spec 007
		"GET /v1/admin/operacion/resumen":                          h.resumenOperacion,
		"GET /v1/admin/operacion/tendencia":                        h.tendencia, // spec 012
		"GET /v1/admin/operacion/eventos":                          h.buscarEventos,
		"GET /v1/admin/tenants/{id}/tarifas":                       h.listarTarifas,
		"PUT /v1/admin/tenants/{id}/tarifas":                       h.guardarTarifa,
		"GET /v1/admin/facturacion/{periodo}":                      h.facturacion,
		"GET /v1/admin/facturacion/{periodo}/tenants/{id}/detalle": h.detalleCSV,
		"POST /v1/admin/facturacion/{periodo}/cierre":              h.cerrarPeriodo,
	}
	for pattern, fn := range routes {
		h.mux.Handle(pattern, h.wrap(fn))
	}
	return h
}

type ctxKey struct{}

func actor(r *http.Request) core.Actor { a, _ := r.Context().Value(ctxKey{}).(core.Actor); return a }

func (h *Handler) wrap(fn func(http.ResponseWriter, *http.Request) error) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := fn(w, r); err != nil {
			httpapi.WriteError(w, h.logger(r), err)
		}
	})
}

func (h *Handler) logger(r *http.Request) *slog.Logger {
	return h.Log.With("correlation_id", httpapi.CorrelationID(r.Context()), "actor", actor(r).ARN)
}

// Handle es el punto de entrada de la Lambda.
func (h *Handler) Handle(ctx context.Context, ev events.APIGatewayProxyRequest) (events.APIGatewayProxyResponse, error) {
	who, allowed := h.Access.Authorize(ev)
	a := core.Actor{ARN: who}
	if !allowed {
		a.ARN = ev.RequestContext.Identity.UserArn
	}
	origin := h.Access.allowOrigin(ev)
	start := time.Now()
	var pattern string
	resp := httpapi.Serve(ctx, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.CorrelationID = httpapi.CorrelationID(r.Context())
		r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, a))
		w.Header().Set("Cache-Control", "no-store")
		if origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Expose-Headers", "X-Correlation-Id")
			w.Header().Set("Vary", "Origin")
		}
		if !allowed {
			h.Svc.RecordDenied(r.Context(), a, r.Method+" "+r.URL.Path)
			httpapi.WriteError(w, nil, apperr.New(apperr.Authorization, "forbidden", "Solo los operadores del ambiente pueden usar la administración"))
			return
		}
		// mux.Handler solo informa la ruta; ServeHTTP es quien llena r.PathValue.
		if _, pattern = h.mux.Handler(r); pattern == "" {
			httpapi.WriteError(w, nil, apperr.New(apperr.NotFound, "route_not_found", "La ruta o el método no existen"))
			return
		}
		h.mux.ServeHTTP(w, r)
	}), ev)
	h.Log.Info("solicitud de administración", "correlation_id", a.CorrelationID, "actor", a.ARN,
		"method", ev.HTTPMethod, "route", pattern, "status", resp.StatusCode, "duration_ms", time.Since(start).Milliseconds())
	return resp, nil
}

// --- Parámetros ---

func page(r *http.Request) (core.Page, error) {
	p := core.Page{Cursor: r.URL.Query().Get("cursor")}
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return p, apperr.Invalid("limit", "no es un entero", "1 a 200")
		}
		p.Limit = n
	}
	return p, nil
}

func timeParam(r *http.Request, name string) (*time.Time, error) {
	v := r.URL.Query().Get(name)
	if v == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return nil, apperr.Invalid(name, "fecha inválida", "RFC 3339, p. ej. 2026-12-07T00:00:00Z")
	}
	return &t, nil
}

type list[T any] struct {
	Items      []T     `json:"items"`
	NextCursor *string `json:"next_cursor,omitempty"`
}

func paged[T any](items []T, next string) list[T] {
	l := list[T]{Items: items}
	if next != "" {
		l.NextCursor = &next
	}
	return l
}

func ok(w http.ResponseWriter, status int, v any) error {
	httpapi.WriteJSON(w, status, v)
	return nil
}

func decode[T any](r *http.Request) (T, error) {
	var v T
	err := httpapi.DecodeStrict(r.Body, &v)
	return v, err
}

// --- Emisores ---

func (h *Handler) listEmisores(w http.ResponseWriter, r *http.Request) error {
	p, err := page(r)
	if err != nil {
		return err
	}
	var f core.EmisorFilter
	if v := r.URL.Query().Get("active"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return apperr.Invalid("active", "no es booleano", "true o false")
		}
		f.Active = &b
	}
	items, next, err := h.Svc.ListEmisores(r.Context(), f, p)
	if err != nil {
		return err
	}
	return ok(w, http.StatusOK, paged(items, next))
}

func (h *Handler) createEmisor(w http.ResponseWriter, r *http.Request) error {
	in, err := decode[core.CreateEmisorInput](r)
	if err != nil {
		return err
	}
	v, err := h.Svc.CreateEmisor(r.Context(), actor(r), in)
	if err != nil {
		return err
	}
	return ok(w, http.StatusCreated, v)
}

func (h *Handler) getEmisor(w http.ResponseWriter, r *http.Request) error {
	v, err := h.Svc.GetEmisor(r.Context(), r.PathValue("rfc"))
	if err != nil {
		return err
	}
	return ok(w, http.StatusOK, v)
}

func (h *Handler) updateEmisor(w http.ResponseWriter, r *http.Request) error {
	in, err := decode[core.UpdateEmisorInput](r)
	if err != nil {
		return err
	}
	v, err := h.Svc.UpdateEmisor(r.Context(), actor(r), r.PathValue("rfc"), in)
	if err != nil {
		return err
	}
	return ok(w, http.StatusOK, v)
}

// --- CSD ---

func (h *Handler) listCSD(w http.ResponseWriter, r *http.Request) error {
	items, err := h.Svc.ListCSD(r.Context(), r.PathValue("rfc"))
	if err != nil {
		return err
	}
	return ok(w, http.StatusOK, paged(items, ""))
}

func (h *Handler) uploadCSD(w http.ResponseWriter, r *http.Request) error {
	in, err := decode[core.UploadCSDInput](r)
	if err != nil {
		return err
	}
	c, err := h.Svc.UploadCSD(r.Context(), actor(r), r.PathValue("rfc"), in)
	if err != nil {
		return err
	}
	return ok(w, http.StatusCreated, c)
}

func (h *Handler) disableCSD(w http.ResponseWriter, r *http.Request) error {
	if err := h.Svc.DisableCSD(r.Context(), actor(r), r.PathValue("rfc"), r.PathValue("numero")); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// --- Plantillas ---

func (h *Handler) listPlantillas(w http.ResponseWriter, r *http.Request) error {
	items, err := h.Svc.ListPlantillas(r.Context(), r.PathValue("rfc"))
	if err != nil {
		return err
	}
	return ok(w, http.StatusOK, paged(items, ""))
}

func (h *Handler) createPlantilla(w http.ResponseWriter, r *http.Request) error {
	in, err := decode[core.CreatePlantillaInput](r)
	if err != nil {
		return err
	}
	p, err := h.Svc.CreatePlantilla(r.Context(), actor(r), r.PathValue("rfc"), in)
	if err != nil {
		return err
	}
	return ok(w, http.StatusCreated, p)
}

func (h *Handler) getPlantilla(w http.ResponseWriter, r *http.Request) error {
	p, err := h.Svc.GetPlantilla(r.Context(), r.PathValue("rfc"), r.PathValue("clave"))
	if err != nil {
		return err
	}
	return ok(w, http.StatusOK, p)
}

func (h *Handler) updatePlantilla(w http.ResponseWriter, r *http.Request) error {
	in, err := decode[core.UpdatePlantillaInput](r)
	if err != nil {
		return err
	}
	p, err := h.Svc.UpdatePlantilla(r.Context(), actor(r), r.PathValue("rfc"), r.PathValue("clave"), in)
	if err != nil {
		return err
	}
	return ok(w, http.StatusOK, p)
}

// --- Series ---

func (h *Handler) listSeries(w http.ResponseWriter, r *http.Request) error {
	items, err := h.Svc.ListSeries(r.Context(), r.PathValue("rfc"))
	if err != nil {
		return err
	}
	return ok(w, http.StatusOK, paged(items, ""))
}

func (h *Handler) setFolio(w http.ResponseWriter, r *http.Request) error {
	in, err := decode[struct {
		Folio *int64 `json:"folio"`
	}](r)
	if err != nil {
		return err
	}
	if in.Folio == nil {
		return apperr.Invalid("folio", "obligatorio", "1 a 9999999999")
	}
	f, err := h.Svc.SetFolioInicial(r.Context(), actor(r), r.PathValue("rfc"), r.PathValue("serie"), *in.Folio)
	if err != nil {
		return err
	}
	return ok(w, http.StatusOK, f)
}

// --- Tenants y tokens ---

func (h *Handler) listTenants(w http.ResponseWriter, r *http.Request) error {
	p, err := page(r)
	if err != nil {
		return err
	}
	items, next, err := h.Svc.ListTenants(r.Context(), p)
	if err != nil {
		return err
	}
	return ok(w, http.StatusOK, paged(items, next))
}

func (h *Handler) createTenant(w http.ResponseWriter, r *http.Request) error {
	in, err := decode[core.CreateTenantInput](r)
	if err != nil {
		return err
	}
	t, err := h.Svc.CreateTenant(r.Context(), actor(r), in)
	if err != nil {
		return err
	}
	return ok(w, http.StatusCreated, t)
}

func (h *Handler) getTenant(w http.ResponseWriter, r *http.Request) error {
	t, err := h.Svc.GetTenant(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	return ok(w, http.StatusOK, t)
}

func (h *Handler) updateTenant(w http.ResponseWriter, r *http.Request) error {
	in, err := decode[core.UpdateTenantInput](r)
	if err != nil {
		return err
	}
	t, err := h.Svc.UpdateTenant(r.Context(), actor(r), r.PathValue("id"), in)
	if err != nil {
		return err
	}
	return ok(w, http.StatusOK, t)
}

func (h *Handler) listTokens(w http.ResponseWriter, r *http.Request) error {
	items, err := h.Svc.ListTokens(r.Context(), r.PathValue("id"))
	if err != nil {
		return err
	}
	return ok(w, http.StatusOK, paged(items, ""))
}

func (h *Handler) issueToken(w http.ResponseWriter, r *http.Request) error {
	v, token, err := h.Svc.IssueToken(r.Context(), actor(r), r.PathValue("id"))
	if err != nil {
		return err
	}
	return ok(w, http.StatusCreated, struct {
		core.TokenView
		Token string `json:"token"`
	}{v, token})
}

func (h *Handler) revokeToken(w http.ResponseWriter, r *http.Request) error {
	if err := h.Svc.RevokeToken(r.Context(), actor(r), r.PathValue("id"), r.PathValue("last4")); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// --- Consultas ---

func (h *Handler) audit(w http.ResponseWriter, r *http.Request) error {
	p, err := page(r)
	if err != nil {
		return err
	}
	q := core.AuditQuery{Resource: r.URL.Query().Get("resource"), Actor: r.URL.Query().Get("actor"),
		Action: r.URL.Query().Get("action"), Page: p}
	if q.From, err = timeParam(r, "from"); err != nil {
		return err
	}
	if q.To, err = timeParam(r, "to"); err != nil {
		return err
	}
	items, next, err := h.Svc.QueryAudit(r.Context(), q)
	if err != nil {
		return err
	}
	return ok(w, http.StatusOK, paged(items, next))
}

func (h *Handler) saldo(w http.ResponseWriter, r *http.Request) error {
	s, err := h.Svc.Saldo(r.Context())
	if err != nil {
		return err
	}
	return ok(w, http.StatusOK, s)
}
