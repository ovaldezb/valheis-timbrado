// Package httpapi adapta los eventos de API Gateway (REST, proxy) a net/http, para que las rutas
// se escriban con http.ServeMux y se prueben con httptest, sin AWS.
package httpapi

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/aws/aws-lambda-go/events"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/obs"
)

type ctxKey int

const (
	keyEvent ctxKey = iota
	keyCorrelation
)

// MaxBody limita el tamaño del cuerpo aceptado (un CSD en base64 mide unos pocos KB).
const MaxBody = 1 << 20

// Event devuelve el evento original de API Gateway asociado a la solicitud.
func Event(ctx context.Context) events.APIGatewayProxyRequest {
	ev, _ := ctx.Value(keyEvent).(events.APIGatewayProxyRequest)
	return ev
}

// CorrelationID devuelve el id de correlación de la solicitud.
func CorrelationID(ctx context.Context) string {
	id, _ := ctx.Value(keyCorrelation).(string)
	return id
}

// ToRequest convierte el evento en una solicitud HTTP.
func ToRequest(ctx context.Context, ev events.APIGatewayProxyRequest) (*http.Request, error) {
	body := []byte(ev.Body)
	if ev.IsBase64Encoded {
		var err error
		if body, err = base64.StdEncoding.DecodeString(ev.Body); err != nil {
			return nil, fmt.Errorf("cuerpo base64 inválido: %w", err)
		}
	}
	q := url.Values{}
	for k, vs := range ev.MultiValueQueryStringParameters {
		for _, v := range vs {
			q.Add(k, v)
		}
	}
	for k, v := range ev.QueryStringParameters {
		if !q.Has(k) {
			q.Set(k, v)
		}
	}
	u := &url.URL{Path: ev.Path, RawQuery: q.Encode()}
	cid := obs.CorrelationID(ev.Headers, ev.RequestContext.RequestID)
	ctx = context.WithValue(ctx, keyEvent, ev)
	ctx = context.WithValue(ctx, keyCorrelation, cid)
	req, err := http.NewRequestWithContext(ctx, ev.HTTPMethod, u.String(), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	for k, v := range ev.Headers {
		req.Header.Set(k, v)
	}
	return req, nil
}

type writer struct {
	status int
	header http.Header
	body   bytes.Buffer
}

func (w *writer) Header() http.Header { return w.header }
func (w *writer) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.body.Write(b)
}
func (w *writer) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
}

// Serve atiende el evento con el handler y devuelve la respuesta para API Gateway.
func Serve(ctx context.Context, h http.Handler, ev events.APIGatewayProxyRequest) events.APIGatewayProxyResponse {
	req, err := ToRequest(ctx, ev)
	w := &writer{header: http.Header{}}
	if err != nil {
		WriteError(w, nil, apperr.New(apperr.Validation, "invalid_body", "El cuerpo de la solicitud es inválido"))
	} else {
		h.ServeHTTP(w, req)
	}
	if w.status == 0 {
		w.status = http.StatusOK
	}
	headers := map[string]string{}
	for k := range w.header {
		headers[k] = w.header.Get(k)
	}
	if req != nil {
		headers[obs.CorrelationHeader] = CorrelationID(req.Context())
	}
	return events.APIGatewayProxyResponse{StatusCode: w.status, Headers: headers, Body: w.body.String()}
}

// DecodeStrict lee JSON rechazando campos desconocidos, cuerpos de más de MaxBody y basura al
// final. Los errores son de validación, con la ruta del campo cuando se conoce.
func DecodeStrict(r io.Reader, v any) error {
	dec := json.NewDecoder(io.LimitReader(r, MaxBody+1))
	dec.DisallowUnknownFields()
	dec.UseNumber()
	if err := dec.Decode(v); err != nil {
		return decodeError(err)
	}
	if dec.More() {
		return apperr.New(apperr.Validation, "invalid_body", "El cuerpo tiene contenido después del JSON")
	}
	return nil
}

func decodeError(err error) error {
	var typeErr *json.UnmarshalTypeError
	var syntaxErr *json.SyntaxError
	var appErr *apperr.Error
	switch {
	case errors.As(err, &appErr):
		return appErr
	case errors.As(err, &typeErr):
		return apperr.Invalid(typeErr.Field, "tipo inválido", typeErr.Type.String())
	case errors.As(err, &syntaxErr), errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, io.EOF):
		return apperr.New(apperr.Validation, "invalid_body", "El cuerpo no es JSON válido")
	case strings.HasPrefix(err.Error(), "json: unknown field "):
		field := strings.Trim(strings.TrimPrefix(err.Error(), "json: unknown field "), `"`)
		return apperr.Invalid(field, "campo desconocido", "")
	}
	return apperr.Invalid("", err.Error(), "")
}

// WriteJSON responde con JSON.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// WriteError responde con el formato de error común. Los errores internos se registran completos
// en el log y al cliente solo le llega un mensaje genérico.
func WriteError(w http.ResponseWriter, log *slog.Logger, err error) {
	e := apperr.As(err)
	if log != nil && (e.Type == apperr.Internal || e.Type == apperr.Unavailable || e.Type == apperr.Pac) {
		log.Error("error en la solicitud", "type", string(e.Type), "code", e.Code, "error", e.Error())
	}
	WriteJSON(w, apperr.Status(e.Type), map[string]any{"error": e})
}
