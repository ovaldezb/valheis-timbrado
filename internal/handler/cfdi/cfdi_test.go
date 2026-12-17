package cfdi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-lambda-go/events"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/catalog"
	"github.com/ovaldezb/valheis-timbrado/internal/cfdi/validate"
	"github.com/ovaldezb/valheis-timbrado/internal/emisor"
	"github.com/ovaldezb/valheis-timbrado/internal/obs"
	"github.com/ovaldezb/valheis-timbrado/internal/sat"
	"github.com/ovaldezb/valheis-timbrado/internal/stamping"
)

const rfc = "EKU9003173C9"

var now = time.Date(2026, 12, 7, 18, 0, 0, 0, time.UTC)

func sp(s string) *string { return &s }

type env struct {
	h    *Handler
	mem  *stamping.InMemory
	logs *bytes.Buffer
}

func newEnv(t *testing.T) env {
	logs := &bytes.Buffer{}
	log := obs.NewLogger(logs, "pruebas")
	clk := func() time.Time { return now }
	svc, mem := stamping.NewInMemory(&validate.Validator{Catalog: catalog.Timbrado(), Now: clk}, clk, log)
	mem.Emisores.M[rfc] = emisor.Emisor{RFC: rfc, Persona: sat.Moral, Nombre: "ESCUELA KEMPER URGATE", RegimenFiscal: sp("601"),
		CodigoPostal: "42501", Active: true,
		Series:       emisor.Series{IngresoCartaPorte: sp("CP"), Ingreso: sp("F"), Pago: sp("P"), Egreso: sp("NC"), TrasladoCartaPorte: sp("T")},
		Certificados: []emisor.Certificado{{Numero: "30001000000500003416", ValidoDesde: now.AddDate(-1, 0, 0), ValidoHasta: now.AddDate(1, 0, 0)}}}
	return env{h: New(svc, log), mem: mem, logs: logs}
}

type req struct {
	method, path, body, llave string
	query                     map[string]string
	tenant                    string
	emisores                  string
	userAgent                 string
	referencia                string
}

func (e env) call(t *testing.T, r req) (int, map[string]any, events.APIGatewayProxyResponse) {
	t.Helper()
	ev := events.APIGatewayProxyRequest{HTTPMethod: r.method, Path: r.path, Body: r.body, QueryStringParameters: r.query,
		Headers: map[string]string{"X-Correlation-Id": "cid-1"}}
	if r.llave != "" {
		ev.Headers["Idempotency-Key"] = r.llave
	}
	if r.referencia != "" {
		ev.Headers[stamping.HeaderReferencia] = r.referencia
	}
	if r.tenant == "" {
		r.tenant, r.emisores = "t1", rfc
	}
	if r.tenant != "-" {
		ev.RequestContext.Authorizer = map[string]any{"tenantId": r.tenant, "emisores": r.emisores, "last4": "x9Qa"}
	}
	ev.RequestContext.Identity.SourceIP = "203.0.113.7"
	ev.RequestContext.Identity.UserAgent = r.userAgent
	resp, err := e.h.Handle(context.Background(), ev)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(resp.Body), &out); err != nil {
		t.Fatalf("%s: %v", resp.Body, err)
	}
	return resp.StatusCode, out, resp
}

func vector(t *testing.T, name string) string {
	b, err := os.ReadFile("../../../testdata/cfdi/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func code(out map[string]any) string {
	e, _ := out["error"].(map[string]any)
	c, _ := e["code"].(string)
	return c
}

func TestTimbrarYReintentar(t *testing.T) {
	e := newEnv(t)
	for _, c := range []struct{ tipo, vector, serie string }{
		{"ingreso-carta-porte", "ingreso_carta_porte.json", "CP"},
		{"ingreso", "ingreso.json", "F"},
		{"pago", "pago.json", "P"},
		{"egreso", "egreso.json", "NC"},
		{"traslado-carta-porte", "traslado_carta_porte.json", "T"},
	} {
		r := req{method: "POST", path: "/v1/emisores/eku9003173c9/cfdi/" + c.tipo, body: vector(t, c.vector), llave: "k-" + c.tipo}
		st, out, resp := e.call(t, r)
		if st != 201 || out["estado"] != "timbrada" || out["serie"] != c.serie || out["folio"] != 1.0 ||
			out["idempotency_key"] != "k-"+c.tipo || resp.Headers["Cache-Control"] != "no-store" {
			t.Fatalf("%s: %d %v", c.tipo, st, out)
		}
		// El XML timbrado va en "xml"; ya no hay enlaces (spec 011).
		xml, _ := out["xml"].(string)
		_, conXMLURL := out["xml_url"]
		_, conPDFURL := out["pdf_url"]
		if !strings.Contains(xml, "<tfd/>") || conXMLURL || conPDFURL {
			t.Fatalf("%s: %v", c.tipo, out)
		}
		st, again, _ := e.call(t, r)
		if st != 200 || again["uuid"] != out["uuid"] || again["xml"] != xml {
			t.Fatalf("%s reintento: %d %v", c.tipo, st, again)
		}
	}
	if !strings.Contains(e.logs.String(), `"route":"POST /v1/emisores/{rfc}/cfdi/{tipo}"`) ||
		!strings.Contains(e.logs.String(), `"tenant_id":"t1"`) {
		t.Fatal(e.logs.String())
	}
}

func TestTimbrarErrores(t *testing.T) {
	e := newEnv(t)
	path := "/v1/emisores/" + rfc + "/cfdi/ingreso"
	body := vector(t, "ingreso.json")

	if st, out, _ := e.call(t, req{method: "POST", path: path, body: body, llave: "k", tenant: "-"}); st != 401 {
		t.Fatalf("%d %v", st, out)
	}
	if st, out, _ := e.call(t, req{method: "POST", path: path, body: body, llave: "k", tenant: "t1", emisores: " , OTRO"}); st != 403 || code(out) != "emisor_not_authorized" {
		t.Fatalf("%d %v", st, out)
	}
	if st, out, _ := e.call(t, req{method: "POST", path: "/v1/emisores/" + rfc + "/cfdi/retenciones", body: body, llave: "k"}); st != 404 {
		t.Fatalf("%d %v", st, out)
	}
	if st, out, _ := e.call(t, req{method: "POST", path: path, body: body}); st != 422 {
		t.Fatalf("sin llave: %d %v", st, out)
	}
	if st, out, _ := e.call(t, req{method: "POST", path: path, body: `{"cfdi_Comprobante":{}}`, llave: "k"}); st != 422 {
		t.Fatalf("%d %v", st, out)
	}
	if st, out, _ := e.call(t, req{method: "DELETE", path: path}); st != 404 || code(out) != "route_not_found" {
		t.Fatalf("%d %v", st, out)
	}

	// Rechazo del PAC: 502 con el detalle.
	e.mem.PAC.Errores = []error{apperr.New(apperr.Pac, "pac_error", "rechazo").WithDetail("CFDI40108")}
	if st, out, _ := e.call(t, req{method: "POST", path: path, body: body, llave: "pac"}); st != 502 || code(out) != "pac_error" {
		t.Fatalf("%d %v", st, out)
	}

	// Ambiguo dos veces: 202 pendiente.
	amb := apperr.New(apperr.Unavailable, "pac_unavailable", "timeout")
	e.mem.PAC.Errores = []error{amb, amb}
	if st, out, _ := e.call(t, req{method: "POST", path: path, body: body, llave: "amb"}); st != 202 || out["estado"] != "pendiente" {
		t.Fatalf("%d %v", st, out)
	}

	// Otro comprobante con la misma llave: 409.
	otro := strings.Replace(body, "Renta de semirremolque", "Otra renta", 1)
	if st, out, _ := e.call(t, req{method: "POST", path: path, body: otro, llave: "amb"}); st != 409 || code(out) != "idempotency_conflict" {
		t.Fatalf("%d %v", st, out)
	}
}

func TestEnProcesoConRetryAfter(t *testing.T) {
	e := newEnv(t)
	path := "/v1/emisores/" + rfc + "/cfdi/ingreso"
	body := vector(t, "ingreso.json")
	amb := apperr.New(apperr.Unavailable, "pac_unavailable", "timeout")
	e.mem.PAC.Errores = []error{amb, amb}
	e.call(t, req{method: "POST", path: path, body: body, llave: "k"})
	// Otra invocación tiene la llave.
	s := e.mem.Solicitudes.Unica()
	s.LeaseHasta = now.Add(time.Minute)
	e.mem.Solicitudes.M[s.ID] = s
	st, out, resp := e.call(t, req{method: "POST", path: path, body: body, llave: "k"})
	if st != 409 || code(out) != "in_progress" || resp.Headers["Retry-After"] != "5" {
		t.Fatalf("%d %v %v", st, out, resp.Headers)
	}
}

func TestConsultas(t *testing.T) {
	e := newEnv(t)
	_, out, _ := e.call(t, req{method: "POST", path: "/v1/emisores/" + rfc + "/cfdi/ingreso", body: vector(t, "ingreso.json"), llave: "k-1"})
	uuid := out["uuid"].(string)
	xml := out["xml"].(string)

	for name, r := range map[string]req{
		"uuid":  {method: "GET", path: "/v1/cfdi/" + strings.ToLower(uuid)},
		"llave": {method: "GET", path: "/v1/emisores/" + rfc + "/cfdi", query: map[string]string{"idempotency_key": "k-1"}},
		"folio": {method: "GET", path: "/v1/emisores/" + rfc + "/cfdi", query: map[string]string{"serie": "F", "folio": "1"}},
	} {
		st, got, _ := e.call(t, r)
		_, conXMLURL := got["xml_url"]
		_, conPDFURL := got["pdf_url"]
		if st != 200 || got["uuid"] != uuid || got["xml"] != xml || conXMLURL || conPDFURL {
			t.Errorf("%s: %d %v", name, st, got)
		}
	}
	for name, r := range map[string]req{
		"otro tenant": {method: "GET", path: "/v1/cfdi/" + uuid, tenant: "t2", emisores: "OTRO"},
		"folio 9":     {method: "GET", path: "/v1/emisores/" + rfc + "/cfdi", query: map[string]string{"serie": "F", "folio": "9"}},
	} {
		if st, got, _ := e.call(t, r); st != 404 {
			t.Errorf("%s: %d %v", name, st, got)
		}
	}
	for name, q := range map[string]map[string]string{
		"nada":         {},
		"ambos":        {"idempotency_key": "k", "serie": "F", "folio": "1"},
		"folio malo":   {"serie": "F", "folio": "x"},
		"folio cero":   {"serie": "F", "folio": "0"},
		"sin serie":    {"folio": "1"},
		"serie sin fo": {"serie": "F"},
	} {
		if st, got, _ := e.call(t, req{method: "GET", path: "/v1/emisores/" + rfc + "/cfdi", query: q}); st != 422 {
			t.Errorf("%s: %d %v", name, st, got)
		}
	}
	// Serie vacía (comprobantes sin serie) se acepta como parámetro presente.
	if st, _, _ := e.call(t, req{method: "GET", path: "/v1/emisores/" + rfc + "/cfdi", query: map[string]string{"serie": "", "folio": "1"}}); st != 404 {
		t.Errorf("serie vacía: %d", st)
	}
}

func TestBitacoraYUso(t *testing.T) {
	e := newEnv(t)
	e.call(t, req{method: "POST", path: "/v1/emisores/" + rfc + "/cfdi/ingreso", body: vector(t, "ingreso.json"), llave: "k-1"})

	st, out, _ := e.call(t, req{method: "GET", path: "/v1/bitacora", query: map[string]string{
		"limit": "10", "estatus": "exito", "emisor": strings.ToLower(rfc), "from": "2026-12-01T00:00:00-06:00", "to": "2026-12-31T00:00:00-06:00"}})
	if st != 200 || len(out["items"].([]any)) != 1 || out["next_cursor"] != nil {
		t.Fatalf("%d %v", st, out)
	}
	if f := e.mem.Bitacora.UltimoFil; f.TenantID != "t1" || f.Emisor != rfc || f.Limit != 10 || f.Desde.IsZero() {
		t.Fatalf("%+v", f)
	}
	for name, q := range map[string]map[string]string{
		"limit":   {"limit": "500"},
		"limit x": {"limit": "x"},
		"estatus": {"estatus": "raro"},
		"from":    {"from": "ayer"},
		"to":      {"to": "mañana"},
	} {
		if st, got, _ := e.call(t, req{method: "GET", path: "/v1/bitacora", query: q}); st != 422 {
			t.Errorf("%s: %d %v", name, st, got)
		}
	}
	e.mem.Bitacora.FailLeer = errors.New("x")
	if st, _, _ := e.call(t, req{method: "GET", path: "/v1/bitacora"}); st != 503 {
		t.Errorf("bitácora caída: %d", st)
	}
	e.mem.Bitacora.FailLeer = nil
	e.mem.Bitacora.Eventos = nil
	if st, got, _ := e.call(t, req{method: "GET", path: "/v1/bitacora"}); st != 200 || len(got["items"].([]any)) != 0 {
		t.Errorf("vacía: %d %v", st, got)
	}

	e.call(t, req{method: "POST", path: "/v1/emisores/" + rfc + "/cfdi/ingreso", body: vector(t, "ingreso.json"), llave: "k-2"})
	rango := map[string]string{"from": "2026-12-01T00:00:00Z", "to": "2026-12-31T00:00:00Z"}
	for _, periodo := range []string{"", "mes", "dia"} {
		q := map[string]string{"periodo": periodo}
		for k, v := range rango {
			q[k] = v
		}
		if st, got, _ := e.call(t, req{method: "GET", path: "/v1/uso", query: q}); st != 200 || len(got["items"].([]any)) != 1 {
			t.Errorf("%q: %d %v", periodo, st, got)
		}
	}
	for name, q := range map[string]map[string]string{
		"periodo": {"periodo": "año", "from": rango["from"], "to": rango["to"]},
		"from":    {"from": "x", "to": rango["to"]},
		"to":      {"from": rango["from"], "to": "x"},
		"falta":   {},
	} {
		if st, got, _ := e.call(t, req{method: "GET", path: "/v1/uso", query: q}); st != 422 {
			t.Errorf("%s: %d %v", name, st, got)
		}
	}
	e.mem.Bitacora.Eventos = nil
	if st, got, _ := e.call(t, req{method: "GET", path: "/v1/uso", query: rango}); st != 200 || len(got["items"].([]any)) != 0 {
		t.Errorf("uso vacío: %d %v", st, got)
	}
}

func TestRastreoDeLaSolicitud(t *testing.T) {
	e := newEnv(t)
	largo := strings.Repeat("a", 300) + "\xff"
	r := req{method: "POST", path: "/v1/emisores/EKU9003173C9/cfdi/ingreso", body: vector(t, "ingreso.json"), llave: "k-1",
		userAgent: largo}
	if st, out, _ := e.call(t, r); st != 201 {
		t.Fatalf("%d %v", st, out)
	}
	ev := e.mem.Bitacora.Eventos[0]
	if ev.TokenLast4 != "x9Qa" || ev.Origen == nil || ev.Origen.IP != "203.0.113.7" ||
		len(ev.Origen.UserAgent) != maxUserAgent || ev.CorrelationID != "cid-1" {
		t.Fatalf("evento = %+v %+v", ev, ev.Origen)
	}
}

func TestOrigenVacio(t *testing.T) {
	if o := origen(events.APIGatewayProxyRequest{}); o != nil {
		t.Fatalf("%+v", o)
	}
}

func TestReferenciaDelCliente(t *testing.T) {
	e := newEnv(t)
	timbrar := func(llave, ref string) (int, map[string]any) {
		st, out, _ := e.call(t, req{method: "POST", path: "/v1/emisores/" + rfc + "/cfdi/ingreso", body: vector(t, "ingreso.json"),
			llave: llave, referencia: ref})
		return st, out
	}
	st, out := timbrar("k-1", "TK-12345")
	if st != 201 || out["referencia"] != "TK-12345" || out["idempotency_key"] != "k-1" {
		t.Fatalf("%d %v", st, out)
	}
	uuid := out["uuid"].(string)
	// El mismo ticket con otra llave: 409 con el UUID original, nada se timbra.
	if st, out := timbrar("k-2", "TK-12345"); st != 409 || code(out) != "referencia_duplicada" ||
		!strings.Contains(out["error"].(map[string]any)["message"].(string), uuid) {
		t.Fatalf("%d %v", st, out)
	}
	if st, out := timbrar("k-3", "TK 12345"); st != 422 {
		t.Fatalf("referencia inválida: %d %v", st, out)
	}

	consulta := func(q map[string]string) (int, map[string]any) {
		st, out, _ := e.call(t, req{method: "GET", path: "/v1/emisores/" + rfc + "/cfdi", query: q})
		return st, out
	}
	if st, out := consulta(map[string]string{"referencia": "TK-12345", "tipo": "ingreso"}); st != 200 || out["uuid"] != uuid {
		t.Fatalf("%d %v", st, out)
	}
	if st, _ := consulta(map[string]string{"referencia": "TK-12345", "tipo": "pago"}); st != 404 {
		t.Fatalf("otro tipo: %d", st)
	}
	for name, q := range map[string]map[string]string{
		"sin tipo":  {"referencia": "TK-12345"},
		"tipo malo": {"referencia": "TK-12345", "tipo": "factura"},
		"con llave": {"referencia": "TK-12345", "tipo": "ingreso", "idempotency_key": "k-1"},
		"con folio": {"referencia": "TK-12345", "tipo": "ingreso", "folio": "1"},
		"con serie": {"referencia": "TK-12345", "tipo": "ingreso", "serie": "F"},
	} {
		if st, out := consulta(q); st != 422 {
			t.Errorf("%s: %d %v", name, st, out)
		}
	}
}
