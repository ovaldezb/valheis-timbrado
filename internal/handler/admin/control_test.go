package admin

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-lambda-go/events"

	core "github.com/ovaldezb/valheis-timbrado/internal/admin"
	"github.com/ovaldezb/valheis-timbrado/internal/stamping"
)

func timbreEv(tenant, serie, total string, at time.Time) stamping.Evento {
	return stamping.Evento{TenantID: tenant, RFCEmisor: "EKU9003173C9", Tipo: "ingreso", Evento: stamping.EvTimbrado,
		Estatus: stamping.EstatusExito, SolicitadaAt: at, TimbradaAt: &at, UUID: "U-" + at.Format("150405"), Serie: serie,
		Folio: 7, Total: total, Moneda: "MXN", TokenLast4: "x9Qa", CorrelationID: "c-" + at.Format("150405"),
		Llave: "k-" + at.Format("150405"), Referencia: "TK-" + serie}
}

func seedTenant(e env) {
	e.mem.Tenants.M["acme"] = core.Tenant{ID: "acme", Name: "ACME", Active: true, Version: 1}
}

func TestOperacionRutas(t *testing.T) {
	e := newEnv()
	at := now.Add(-time.Hour)
	caida := stamping.Evento{TenantID: "acme", Evento: stamping.EvFallaPlataforma, Estatus: stamping.EstatusError,
		SolicitadaAt: at, Responsable: "plataforma", CorrelationID: "c-caida", Error: &stamping.ErrorInfo{Codigo: "storage_unavailable"}}
	e.mem.Eventos.E = []stamping.Evento{timbreEv("acme", "F", "100.00", at), caida}

	q := map[string]string{"from": now.Add(-24 * time.Hour).Format(time.RFC3339), "to": now.Format(time.RFC3339)}
	code, out, _ := e.call(t, operator, "GET", "/v1/admin/operacion/resumen", "", q)
	if code != 200 || out["solicitudes"] != 2.0 || out["fallos"] != 1.0 || out["cancelaciones"].(map[string]any)["canceladas"] != 0.0 {
		t.Fatalf("%d %v", code, out)
	}
	if code, out, _ := e.call(t, operator, "GET", "/v1/admin/operacion/resumen", "", nil); code != 422 || errCode(out) != "invalid_field" {
		t.Fatalf("%d %v", code, out)
	}
	if code, _, _ := e.call(t, operator, "GET", "/v1/admin/operacion/resumen", "", map[string]string{"from": "ayer", "to": "hoy"}); code != 422 {
		t.Fatal(code)
	}

	code, out, _ = e.call(t, operator, "GET", "/v1/admin/operacion/eventos", "", map[string]string{"correlation_id": "c-caida"})
	items, _ := out["items"].([]any)
	if code != 200 || len(items) != 1 || items[0].(map[string]any)["responsable"] != "plataforma" {
		t.Fatalf("%d %v", code, out)
	}
	// Spec 008: por la llave o la referencia del cliente.
	for _, q := range []map[string]string{{"llave": "k-170000"}, {"referencia": "TK-F"}} {
		code, out, _ := e.call(t, operator, "GET", "/v1/admin/operacion/eventos", "", q)
		items, _ := out["items"].([]any)
		if code != 200 || len(items) != 1 || items[0].(map[string]any)["referencia"] != "TK-F" {
			t.Fatalf("%v: %d %v", q, code, out)
		}
	}
	if code, _, _ := e.call(t, operator, "GET", "/v1/admin/operacion/eventos", "", map[string]string{"responsable": "marte"}); code != 422 {
		t.Fatal(code)
	}
	// Spec 009: por operación.
	code, out, _ = e.call(t, operator, "GET", "/v1/admin/operacion/eventos", "", map[string]string{"operacion": "timbrado"})
	if items, _ := out["items"].([]any); code != 200 || len(items) != 2 {
		t.Fatalf("%d %v", code, out)
	}
	if code, _, _ := e.call(t, operator, "GET", "/v1/admin/operacion/eventos", "", map[string]string{"operacion": "marte"}); code != 422 {
		t.Fatal(code)
	}
	for _, p := range []string{"from", "to"} {
		if code, _, _ := e.call(t, operator, "GET", "/v1/admin/operacion/eventos", "", map[string]string{p: "x"}); code != 422 {
			t.Fatal(p, code)
		}
	}
	if code, _, _ := e.call(t, operator, "GET", "/v1/admin/operacion/eventos", "", map[string]string{"limit": "x"}); code != 422 {
		t.Fatal(code)
	}
	// Solo operadores.
	if code, _, _ := e.call(t, "arn:aws:sts::"+account+":assumed-role/otro/ana", "GET", "/v1/admin/operacion/eventos", "", nil); code != 403 {
		t.Fatal(code)
	}
}

func TestTarifasYFacturacionRutas(t *testing.T) {
	e := newEnv()
	seedTenant(e)
	code, out := e.op(t, "PUT", "/v1/admin/tenants/acme/tarifas", `{"vigente_desde":"2026-11","precio_unitario":"1.20"}`)
	if code != 200 || out["iva_tasa"] != "0.160000" || out["actor"] != operator {
		t.Fatalf("%d %v", code, out)
	}
	if code, out := e.op(t, "PUT", "/v1/admin/tenants/acme/tarifas", `{"vigente_desde":"2026-11","precio_unitario":1.2}`); code != 200 {
		t.Fatalf("número JSON aceptado como decimal: %d %v", code, out)
	}
	if code, _ := e.op(t, "PUT", "/v1/admin/tenants/acme/tarifas", `{"vigente_desde":"2026-11","precio":"1"}`); code != 422 {
		t.Fatal("campo desconocido", code)
	}
	code, out = e.op(t, "GET", "/v1/admin/tenants/acme/tarifas", "")
	if items, _ := out["items"].([]any); code != 200 || len(items) != 1 {
		t.Fatalf("%d %v", code, out)
	}
	if code, _ := e.op(t, "GET", "/v1/admin/tenants/nadie/tarifas", ""); code != 404 {
		t.Fatal(code)
	}

	nov := time.Date(2026, 11, 10, 18, 0, 0, 0, time.UTC)
	e.mem.Eventos.E = []stamping.Evento{timbreEv("acme", "F", "100.00", nov), timbreEv("acme", "=cmd", "-1+1", nov.Add(time.Minute))}
	code, out = e.op(t, "GET", "/v1/admin/facturacion/2026-11", "")
	if code != 200 || out["totales"].(map[string]any)["total"] != "2.78" || out["cierre"] != nil {
		t.Fatalf("%d %v", code, out)
	}
	if code, _ := e.op(t, "GET", "/v1/admin/facturacion/noviembre", ""); code != 422 {
		t.Fatal(code)
	}
	code, out = e.op(t, "POST", "/v1/admin/facturacion/2026-11/cierre", "")
	if code != 201 || len(out["sha256"].(string)) != 64 {
		t.Fatalf("%d %v", code, out)
	}
	if code, out := e.op(t, "POST", "/v1/admin/facturacion/2026-11/cierre", ""); code != 409 || errCode(out) != "periodo_cerrado" {
		t.Fatalf("%d %v", code, out)
	}
	if code, out = e.op(t, "GET", "/v1/admin/facturacion/2026-11", ""); code != 200 || out["cierre"] == nil {
		t.Fatalf("%d %v", code, out)
	}
}

func rawCall(t *testing.T, e env, path string) events.APIGatewayProxyResponse {
	t.Helper()
	ev := events.APIGatewayProxyRequest{HTTPMethod: "GET", Path: path, Headers: map[string]string{}}
	ev.RequestContext.AccountID = account
	ev.RequestContext.Identity.UserArn = operator
	resp, err := e.h.Handle(context.Background(), ev)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestDetalleCSV(t *testing.T) {
	e := newEnv()
	seedTenant(e)
	nov := time.Date(2026, 11, 10, 18, 0, 0, 0, time.UTC)
	e.mem.Eventos.E = []stamping.Evento{timbreEv("acme", "F", "100.00", nov), timbreEv("acme", "=cmd", "-1+1", nov.Add(time.Minute))}
	resp := rawCall(t, e, "/v1/admin/facturacion/2026-11/tenants/acme/detalle")
	if resp.StatusCode != 200 || !strings.HasPrefix(resp.Headers["Content-Type"], "text/csv") ||
		!strings.Contains(resp.Headers["Content-Disposition"], "timbres-acme-2026-11.csv") {
		t.Fatalf("%d %v", resp.StatusCode, resp.Headers)
	}
	if !strings.HasPrefix(resp.Body, "\xEF\xBB\xBFfecha_timbrado,uuid") {
		t.Fatalf("%q", resp.Body[:40])
	}
	lineas := strings.Split(strings.TrimSpace(resp.Body), "\n")
	if len(lineas) != 3 || !strings.HasPrefix(lineas[1], "2026-11-10 12:00:00,U-180000,EKU9003173C9,ingreso,F,7,") ||
		!strings.Contains(lineas[2], ",'=cmd,") || !strings.Contains(lineas[2], ",'-1+1,") ||
		!strings.HasSuffix(strings.TrimSpace(lineas[1]), ",x9Qa,c-180000,k-180000,TK-F") || !strings.HasSuffix(strings.TrimSpace(lineas[0]), "correlation_id,idempotency_key,referencia") {
		t.Fatalf("%q", lineas)
	}
	if r := rawCall(t, e, "/v1/admin/facturacion/2026-11/tenants/nadie/detalle"); r.StatusCode != 404 {
		t.Fatal(r.StatusCode)
	}
}

func TestDetalleCSVDemasiadoGrande(t *testing.T) {
	e := newEnv()
	seedTenant(e)
	nov := time.Date(2026, 11, 10, 18, 0, 0, 0, time.UTC)
	evs := make([]stamping.Evento, MaxFilasCSV+1)
	for i := range evs {
		evs[i] = timbreEv("acme", "F", "1.00", nov)
	}
	e.mem.Eventos.E = evs
	r := rawCall(t, e, "/v1/admin/facturacion/2026-11/tenants/acme/detalle")
	if r.StatusCode != 422 || !strings.Contains(r.Body, "detalle_muy_grande") {
		t.Fatalf("%d %s", r.StatusCode, r.Body)
	}
}

func TestCelda(t *testing.T) {
	for in, want := range map[string]string{"": "", "F": "F", "=1": "'=1", "+1": "'+1", "-1": "'-1", "@a": "'@a", "\tx": "'\tx"} {
		if got := celda(in); got != want {
			t.Errorf("%q → %q", in, got)
		}
	}
}

func TestTendenciaRuta(t *testing.T) {
	e := newEnv()
	e.mem.Eventos.E = []stamping.Evento{timbreEv("acme", "F", "100.00", now.Add(-time.Hour))}
	const ruta = "/v1/admin/operacion/tendencia"
	q := map[string]string{"from": now.Add(-48 * time.Hour).Format(time.RFC3339), "to": now.Format(time.RFC3339)}
	code, out, _ := e.call(t, operator, "GET", ruta, "", q)
	ps, _ := out["puntos"].([]any)
	if code != 200 || out["por"] != "dia" || len(ps) != 3 || ps[2].(map[string]any)["timbrados"] != 1.0 {
		t.Fatalf("%d %v", code, out)
	}
	q["por"] = "hora"
	if code, out, _ := e.call(t, operator, "GET", ruta, "", q); code != 200 || len(out["puntos"].([]any)) != 48 {
		t.Fatalf("%d %v", code, out)
	}
	q["por"] = "semana"
	if code, out, _ := e.call(t, operator, "GET", ruta, "", q); code != 422 || errCode(out) != "invalid_field" {
		t.Fatalf("%d %v", code, out)
	}
	for _, q := range []map[string]string{nil, {"from": "ayer"}, {"to": "hoy"}} {
		if code, _, _ := e.call(t, operator, "GET", ruta, "", q); code != 422 {
			t.Fatalf("%v: %d", q, code)
		}
	}
}
