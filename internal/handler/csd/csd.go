// Package csd expone la carga del CSD por el cliente en la API de tenants (spec 010, D-030):
// POST /v1/emisores/{rfc}/csd con el token del tenant. Hace exactamente lo mismo que la carga del
// operador (admin.Service.UploadCSD); solo agrega que el RFC sea uno de los emisores del token.
package csd

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/aws/aws-lambda-go/events"

	"github.com/ovaldezb/valheis-timbrado/internal/admin"
	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/httpapi"
	"github.com/ovaldezb/valheis-timbrado/internal/obs"
)

// Handler atiende la carga del CSD por el cliente.
type Handler struct {
	Svc *admin.Service
	Log *slog.Logger

	mux *http.ServeMux
}

// tenant es la identidad que pone el autorizador; nunca sale de headers ni del cuerpo.
type tenant struct {
	ID       string
	Last4    string
	Emisores []string
}

// New arma el handler con su ruta.
func New(svc *admin.Service, log *slog.Logger) *Handler {
	h := &Handler{Svc: svc, Log: log, mux: http.NewServeMux()}
	h.mux.HandleFunc("POST /v1/emisores/{rfc}/csd", h.upload)
	return h
}

func identidad(ev events.APIGatewayProxyRequest) (tenant, bool) {
	id, _ := ev.RequestContext.Authorizer["tenantId"].(string)
	last4, _ := ev.RequestContext.Authorizer["last4"].(string)
	lista, _ := ev.RequestContext.Authorizer["emisores"].(string)
	if id == "" {
		return tenant{}, false
	}
	t := tenant{ID: id, Last4: last4}
	for _, e := range strings.Split(lista, ",") {
		if e = strings.TrimSpace(e); e != "" {
			t.Emisores = append(t.Emisores, e)
		}
	}
	return t, true
}

func (h *Handler) upload(w http.ResponseWriter, r *http.Request) {
	ev := httpapi.Event(r.Context())
	t, ok := identidad(ev)
	if !ok {
		// El autorizador siempre pone el tenant: su ausencia es un error de configuración (falla cerrado).
		httpapi.WriteError(w, nil, apperr.New(apperr.Authentication, "unauthenticated", "Falta la identidad del tenant"))
		return
	}
	log := h.Log.With("correlation_id", httpapi.CorrelationID(r.Context()), "tenant_id", t.ID, "last4", t.Last4)
	rfc := strings.ToUpper(strings.TrimSpace(r.PathValue("rfc")))
	if !slices.Contains(t.Emisores, rfc) {
		// El mismo error del timbrado; no se lee la base ni se llama al PAC (no revela si el RFC existe).
		httpapi.WriteError(w, nil, apperr.New(apperr.Authorization, "emisor_not_authorized", "El emisor no está autorizado para este token"))
		return
	}
	var in admin.UploadCSDInput
	if err := httpapi.DecodeStrict(r.Body, &in); err != nil {
		httpapi.WriteError(w, log, err)
		return
	}
	actor := admin.Actor{ARN: "tenant/" + t.ID + "/" + t.Last4, CorrelationID: httpapi.CorrelationID(r.Context())}
	c, err := h.Svc.UploadCSD(r.Context(), actor, rfc, in)
	if err != nil {
		httpapi.WriteError(w, log, err)
		return
	}
	log.Info("csd cargado por el cliente", "rfc", rfc, "numero", c.Numero)
	httpapi.WriteJSON(w, http.StatusCreated, c)
}

// Handle es el punto de entrada de la Lambda.
func (h *Handler) Handle(ctx context.Context, ev events.APIGatewayProxyRequest) (events.APIGatewayProxyResponse, error) {
	start := time.Now()
	var pattern string
	resp := httpapi.Serve(ctx, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if _, pattern = h.mux.Handler(r); pattern == "" {
			httpapi.WriteError(w, nil, apperr.New(apperr.NotFound, "route_not_found", "La ruta o el método no existen"))
			return
		}
		h.mux.ServeHTTP(w, r)
	}), ev)
	t, _ := identidad(ev)
	// Nunca el cuerpo: lleva la llave y la contraseña.
	h.Log.Info("solicitud de carga de csd", "correlation_id", resp.Headers[obs.CorrelationHeader], "tenant_id", t.ID,
		"last4", t.Last4, "rfc", strings.ToUpper(ev.PathParameters["rfc"]), "route", pattern, "status", resp.StatusCode,
		"duration_ms", time.Since(start).Milliseconds())
	return resp, nil
}
