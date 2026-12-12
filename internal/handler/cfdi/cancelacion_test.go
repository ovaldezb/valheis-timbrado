package cfdi

import (
	"bytes"
	"strings"
	"testing"

	"github.com/ovaldezb/valheis-timbrado/internal/stamping"
)

// timbrar deja un CFDI de ingreso timbrado y con sello en el XML guardado.
func (e env) timbrar(t *testing.T) string {
	t.Helper()
	st, out, _ := e.call(t, req{method: "POST", path: "/v1/emisores/" + rfc + "/cfdi/ingreso", body: vector(t, "ingreso.json"), llave: "k-t"})
	if st != 201 {
		t.Fatalf("%d %v", st, out)
	}
	uuid := out["uuid"].(string)
	comp := e.mem.Comprobantes.M[uuid]
	comp.XML = bytes.Replace(comp.XML, []byte(`Sello=""`), []byte(`Sello="selloDePrueba1234"`), 1)
	e.mem.Comprobantes.M[uuid] = comp
	return uuid
}

func TestCancelarPorHTTP(t *testing.T) {
	e := newEnv(t)
	uuid := e.timbrar(t)
	path := "/v1/cfdi/" + strings.ToLower(uuid) + "/cancelacion"

	// Con aceptación: queda en proceso (202).
	e.mem.Cancelador.Estatus = []stamping.EstatusFake{
		{St: stamping.EstatusSAT{Estado: stamping.SATVigente, EsCancelable: "Cancelable con aceptación"}},
		{St: stamping.EstatusSAT{Estado: stamping.SATVigente, EsCancelable: "Cancelable con aceptación", EstatusCancelacion: stamping.SATEnProceso}},
	}
	st, out, resp := e.call(t, req{method: "POST", path: path, body: `{"motivo":"02"}`, llave: "c-1", userAgent: "erp/1.0"})
	if st != 202 || out["estado"] != "en_proceso" || out["codigo_sat"] != "201" || out["idempotency_key"] != "c-1" ||
		!strings.Contains(out["acuse"].(string), "EstatusUUID") || resp.Headers["Cache-Control"] != "no-store" {
		t.Fatalf("%d %v", st, out)
	}
	ev := e.mem.Bitacora.Eventos[len(e.mem.Bitacora.Eventos)-1]
	if ev.Evento != stamping.EvCancelacionSolicitada || ev.TokenLast4 != "x9Qa" || ev.Origen.UserAgent != "erp/1.0" || ev.CorrelationID != "cid-1" {
		t.Fatalf("evento = %+v", ev)
	}
	// La consulta del CFDI trae la cancelación.
	if st, out, _ := e.call(t, req{method: "GET", path: "/v1/cfdi/" + uuid}); st != 200 || out["cancelacion"].(map[string]any)["estado"] != "en_proceso" {
		t.Fatalf("%d %v", st, out)
	}
	// Otra llave mientras sigue en proceso: 409.
	if st, out, _ := e.call(t, req{method: "POST", path: path, body: `{"motivo":"02"}`, llave: "c-2"}); st != 409 || code(out) != "cancelacion_en_curso" {
		t.Fatalf("%d %v", st, out)
	}
}

func TestCancelarPorHTTPConfirmadaYErrores(t *testing.T) {
	e := newEnv(t)
	uuid := e.timbrar(t)
	path := "/v1/cfdi/" + uuid + "/cancelacion"
	e.mem.Cancelador.Respuestas = []stamping.RespuestaFake{{Codigo: "202"}}
	if st, out, _ := e.call(t, req{method: "POST", path: path, body: `{"motivo":"03"}`, llave: "c-1"}); st != 200 || out["estado"] != "cancelada" {
		t.Fatalf("%d %v", st, out)
	}
	for _, c := range []struct {
		nombre string
		r      req
		status int
		code   string
	}{
		{"sin llave", req{method: "POST", path: path, body: `{"motivo":"02"}`}, 422, "invalid_field"},
		{"cuerpo grande", req{method: "POST", path: path, body: `{"motivo":"02","x":"` + strings.Repeat("a", 5000) + `"}`, llave: "c"}, 422, "invalid_body"},
		{"ya cancelado", req{method: "POST", path: path, body: `{"motivo":"02"}`, llave: "c-9"}, 409, "ya_cancelado"},
		{"otro emisor", req{method: "POST", path: path, body: `{"motivo":"02"}`, llave: "c-9", tenant: "t1", emisores: "AAA010101AAA"}, 404, "not_found"},
		{"sin tenant", req{method: "POST", path: path, body: `{"motivo":"02"}`, llave: "c-9", tenant: "-"}, 401, "unauthenticated"},
	} {
		t.Run(c.nombre, func(t *testing.T) {
			if st, out, _ := e.call(t, c.r); st != c.status || code(out) != c.code {
				t.Fatalf("%d %v", st, out)
			}
		})
	}
}

func TestEstatusSATPorHTTP(t *testing.T) {
	e := newEnv(t)
	uuid := e.timbrar(t)
	st, out, _ := e.call(t, req{method: "GET", path: "/v1/cfdi/" + uuid + "/estatus-sat"})
	if st != 200 || out["estado"] != "Vigente" || out["es_cancelable"] != "Cancelable sin aceptación" {
		t.Fatalf("%d %v", st, out)
	}
	if q := e.mem.Cancelador.Consultas[0]; q.Sello8 != "ueba1234" || q.UUID != uuid {
		t.Fatalf("%+v", q)
	}
	if st, out, _ := e.call(t, req{method: "GET", path: "/v1/cfdi/" + uuid + "/estatus-sat", tenant: "t1", emisores: "OTRO"}); st != 404 {
		t.Fatalf("%d %v", st, out)
	}
}
