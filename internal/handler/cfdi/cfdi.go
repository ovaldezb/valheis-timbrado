// Package cfdi expone el timbrado y sus consultas como la API de tenants (contrato en
// specs/002-cfdi-stamping-api/contracts/cfdi.openapi.yaml).
package cfdi

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-lambda-go/events"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/cfdi"
	"github.com/ovaldezb/valheis-timbrado/internal/emisor"
	"github.com/ovaldezb/valheis-timbrado/internal/httpapi"
	"github.com/ovaldezb/valheis-timbrado/internal/obs"
	"github.com/ovaldezb/valheis-timbrado/internal/stamping"
)

// tipos son los documentos de esta API.
var tipos = map[string]emisor.TipoDoc{
	"ingreso-carta-porte":  emisor.IngresoCartaPorte,
	"ingreso":              emisor.Ingreso,
	"pago":                 emisor.Pago,
	"egreso":               emisor.Egreso,
	"nomina":               emisor.Nomina,
	"traslado-carta-porte": emisor.TrasladoCartaPorte,
}

// Handler atiende la API de timbrado.
type Handler struct {
	Svc *stamping.Service
	Log *slog.Logger

	mux *http.ServeMux
}

// New arma el handler con sus rutas.
func New(svc *stamping.Service, log *slog.Logger) *Handler {
	h := &Handler{Svc: svc, Log: log, mux: http.NewServeMux()}
	routes := map[string]func(http.ResponseWriter, *http.Request, stamping.Acceso) error{
		"POST /v1/emisores/{rfc}/cfdi/{tipo}": h.timbrar,
		"GET /v1/cfdi/{uuid}":                 h.porUUID,
		"POST /v1/cfdi/{uuid}/cancelacion":    h.cancelar,
		"GET /v1/cfdi/{uuid}/estatus-sat":     h.estatusSAT,
		"GET /v1/emisores/{rfc}/cfdi":         h.consultar,
		"GET /v1/bitacora":                    h.bitacora,
		"GET /v1/uso":                         h.uso,
	}
	for pattern, fn := range routes {
		h.mux.Handle(pattern, h.wrap(fn))
	}
	return h
}

// acceso lee el tenant y sus emisores del contexto del authorizer. Sin tenant no hay acceso: el
// authorizer siempre lo pone, así que su ausencia es un error de configuración (fail closed).
func acceso(ev events.APIGatewayProxyRequest) (stamping.Acceso, bool) {
	tenant, _ := ev.RequestContext.Authorizer["tenantId"].(string)
	lista, _ := ev.RequestContext.Authorizer["emisores"].(string)
	if tenant == "" {
		return stamping.Acceso{}, false
	}
	var emisores []string
	for _, e := range strings.Split(lista, ",") {
		if e = strings.TrimSpace(e); e != "" {
			emisores = append(emisores, e)
		}
	}
	return stamping.Acceso{TenantID: tenant, Emisores: emisores}, true
}

// maxUserAgent acota lo que se guarda del cliente HTTP en la bitácora.
const maxUserAgent = 256

// tokenLast4 es el token que usó la solicitud, según el authorizer (spec 007).
func tokenLast4(ev events.APIGatewayProxyRequest) string {
	s, _ := ev.RequestContext.Authorizer["last4"].(string)
	return s
}

// origen es la IP y el cliente HTTP que ve API Gateway (no los headers del cliente, que se
// pueden falsear).
func origen(ev events.APIGatewayProxyRequest) *stamping.Origen {
	id := ev.RequestContext.Identity
	ua := strings.ToValidUTF8(id.UserAgent, "")
	if len(ua) > maxUserAgent {
		ua = strings.ToValidUTF8(ua[:maxUserAgent], "")
	}
	if id.SourceIP == "" && ua == "" {
		return nil
	}
	return &stamping.Origen{IP: id.SourceIP, UserAgent: ua}
}

func (h *Handler) wrap(fn func(http.ResponseWriter, *http.Request, stamping.Acceso) error) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a, ok := acceso(httpapi.Event(r.Context()))
		if !ok {
			httpapi.WriteError(w, nil, apperr.New(apperr.Authentication, "unauthenticated", "Falta la identidad del tenant"))
			return
		}
		if err := fn(w, r, a); err != nil {
			e := apperr.As(err)
			if e.Code == "in_progress" {
				w.Header().Set("Retry-After", strconv.Itoa(stamping.RetryAfter))
			}
			httpapi.WriteError(w, h.Log.With("correlation_id", httpapi.CorrelationID(r.Context()), "tenant_id", a.TenantID), e)
		}
	})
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
	a, _ := acceso(ev)
	h.Log.Info("solicitud de timbrado", "correlation_id", resp.Headers[obs.CorrelationHeader], "tenant_id", a.TenantID,
		"method", ev.HTTPMethod, "route", pattern, "status", resp.StatusCode, "duration_ms", time.Since(start).Milliseconds())
	return resp, nil
}

func (h *Handler) timbrar(w http.ResponseWriter, r *http.Request, a stamping.Acceso) error {
	tipo, ok := tipos[r.PathValue("tipo")]
	if !ok {
		return apperr.New(apperr.NotFound, "route_not_found", "Tipo de documento no soportado: "+r.PathValue("tipo"))
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, cfdi.MaxBody+1))
	if err != nil {
		return apperr.New(apperr.Validation, "invalid_body", "No se pudo leer el cuerpo")
	}
	res, err := h.Svc.Timbrar(r.Context(), stamping.Entrada{
		TenantID: a.TenantID, Emisores: a.Emisores, RFC: strings.ToUpper(r.PathValue("rfc")), Tipo: tipo,
		Llave: r.Header.Get("Idempotency-Key"), Referencia: r.Header.Get(stamping.HeaderReferencia), Body: body, CorrelationID: httpapi.CorrelationID(r.Context()),
		TokenLast4: tokenLast4(httpapi.Event(r.Context())), Origen: origen(httpapi.Event(r.Context())),
	})
	if err != nil {
		return err
	}
	status := http.StatusCreated
	switch {
	case res.Estado == stamping.Pendiente:
		status = http.StatusAccepted
	case res.Reintento:
		status = http.StatusOK
	}
	httpapi.WriteJSON(w, status, res)
	return nil
}

// cancelar atiende POST /v1/cfdi/{uuid}/cancelacion (spec 009): 200 si el SAT ya lo confirma
// cancelado; 202 si queda en proceso (aceptación del receptor) o pendiente (reintento automático).
func (h *Handler) cancelar(w http.ResponseWriter, r *http.Request, a stamping.Acceso) error {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxCuerpoCancelacion+1))
	if err != nil || len(body) > maxCuerpoCancelacion {
		return apperr.New(apperr.Validation, "invalid_body", "El cuerpo de la cancelación excede 4 KiB o no se pudo leer")
	}
	ev := httpapi.Event(r.Context())
	res, err := h.Svc.Cancelar(r.Context(), stamping.EntradaCancelacion{
		TenantID: a.TenantID, Emisores: a.Emisores, UUID: r.PathValue("uuid"), Llave: r.Header.Get("Idempotency-Key"),
		Body: body, CorrelationID: httpapi.CorrelationID(r.Context()), TokenLast4: tokenLast4(ev), Origen: origen(ev),
	})
	if err != nil {
		return err
	}
	status := http.StatusAccepted
	if res.Estado == stamping.CancCancelada {
		status = http.StatusOK
	}
	httpapi.WriteJSON(w, status, res)
	return nil
}

// maxCuerpoCancelacion acota el JSON de la cancelación (motivo y folio de sustitución).
const maxCuerpoCancelacion = 4 << 10

func (h *Handler) estatusSAT(w http.ResponseWriter, r *http.Request, a stamping.Acceso) error {
	st, err := h.Svc.EstatusSATDe(r.Context(), a, r.PathValue("uuid"))
	if err != nil {
		return err
	}
	httpapi.WriteJSON(w, http.StatusOK, st)
	return nil
}

func (h *Handler) porUUID(w http.ResponseWriter, r *http.Request, a stamping.Acceso) error {
	res, err := h.Svc.PorUUID(r.Context(), a, r.PathValue("uuid"))
	if err != nil {
		return err
	}
	httpapi.WriteJSON(w, http.StatusOK, res)
	return nil
}

func (h *Handler) consultar(w http.ResponseWriter, r *http.Request, a stamping.Acceso) error {
	q := r.URL.Query()
	rfc := strings.ToUpper(r.PathValue("rfc"))
	var (
		res stamping.Resultado
		err error
	)
	switch {
	case q.Get("referencia") != "":
		if q.Get("idempotency_key") != "" || q.Has("serie") || q.Get("folio") != "" {
			return apperr.Invalid("referencia", "con referencia no se envían idempotency_key, serie ni folio", "")
		}
		tipo, ok := tipos[q.Get("tipo")]
		if !ok {
			return apperr.Invalid("tipo", "obligatorio con referencia: la referencia es única por tipo de documento",
				"ingreso-carta-porte, traslado-carta-porte, ingreso, pago, egreso o nomina")
		}
		res, err = h.Svc.PorReferencia(r.Context(), a, rfc, tipo, q.Get("referencia"))
	case q.Get("idempotency_key") != "" && q.Get("serie") == "" && q.Get("folio") == "":
		res, err = h.Svc.PorLlave(r.Context(), a, rfc, q.Get("idempotency_key"))
	case q.Get("idempotency_key") == "" && q.Has("serie") && q.Get("folio") != "":
		folio, perr := strconv.ParseInt(q.Get("folio"), 10, 64)
		if perr != nil || folio < 1 {
			return apperr.Invalid("folio", "no es un entero positivo", "1 o mayor")
		}
		res, err = h.Svc.PorSerieFolio(r.Context(), a, rfc, q.Get("serie"), folio)
	default:
		return apperr.Invalid("idempotency_key", "indique idempotency_key, referencia y tipo, o serie y folio", "")
	}
	if err != nil {
		return err
	}
	httpapi.WriteJSON(w, http.StatusOK, res)
	return nil
}

func timeParam(r *http.Request, name string) (time.Time, error) {
	v := r.URL.Query().Get(name)
	if v == "" {
		return time.Time{}, nil
	}
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return time.Time{}, apperr.Invalid(name, "fecha inválida", "RFC 3339, p. ej. 2026-12-07T00:00:00-06:00")
	}
	return t, nil
}

func (h *Handler) bitacora(w http.ResponseWriter, r *http.Request, a stamping.Acceso) error {
	q := r.URL.Query()
	f := stamping.FiltroBitacora{Emisor: strings.ToUpper(q.Get("emisor")), Estatus: q.Get("estatus"),
		Evento: q.Get("evento"), Cursor: q.Get("cursor")}
	var err error
	if f.Desde, err = timeParam(r, "from"); err != nil {
		return err
	}
	if f.Hasta, err = timeParam(r, "to"); err != nil {
		return err
	}
	if v := q.Get("limit"); v != "" {
		if f.Limit, err = strconv.Atoi(v); err != nil || f.Limit < 1 || f.Limit > 200 {
			return apperr.Invalid("limit", "fuera de rango", "1 a 200")
		}
	}
	switch f.Estatus {
	case "", stamping.EstatusExito, stamping.EstatusError, stamping.EstatusPendiente:
	default:
		return apperr.Invalid("estatus", "valor desconocido", "exito, error o pendiente")
	}
	items, next, err := h.Svc.ConsultarBitacora(r.Context(), a, f)
	if err != nil {
		return err
	}
	if items == nil {
		items = []stamping.Evento{}
	}
	var cursor *string
	if next != "" {
		cursor = &next
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": cursor})
	return nil
}

func (h *Handler) uso(w http.ResponseWriter, r *http.Request, a stamping.Acceso) error {
	desde, err := timeParam(r, "from")
	if err != nil {
		return err
	}
	hasta, err := timeParam(r, "to")
	if err != nil {
		return err
	}
	var porDia bool
	switch r.URL.Query().Get("periodo") {
	case "", "mes":
	case "dia":
		porDia = true
	default:
		return apperr.Invalid("periodo", "valor desconocido", "dia o mes")
	}
	items, err := h.Svc.Uso(r.Context(), a, desde, hasta, porDia)
	if err != nil {
		return err
	}
	if items == nil {
		items = []stamping.Uso{}
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
	return nil
}
