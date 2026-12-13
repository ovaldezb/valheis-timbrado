package sw

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/stamping"
)

const uuidCanc = "3EAEABC9-EA41-4627-9609-C6856B78E2B1"

// Respuestas tomadas de la documentación de SW (Cancelación CFDI, 2026-11-26), con la firma
// omitida.
const acuseDoc = `<?xml version=\"1.0\" encoding=\"utf-8\"?><Acuse Fecha=\"2026-06-27T11:00:54.8788503\" RfcEmisor=\"EKU9003173C9\"><Folios xmlns=\"http://cancelacfd.sat.gob.mx\"><UUID>` + uuidCanc + `</UUID><EstatusUUID>202</EstatusUUID></Folios></Acuse>`

func TestCancelar(t *testing.T) {
	s := newServer(t)
	s.responde("POST", "/cfdi33/cancel/EKU9003173C9/"+strings.ToLower(uuidCanc)+"/02", 200,
		`{"data":{"acuse":"`+acuseDoc+`","uuid":{"`+uuidCanc+`":"202"}},"status":"success"}`)
	a, err := s.client(`{"token":"t"}`).Cancelar(ctx, "EKU9003173C9", uuidCanc, "02", "")
	if err != nil || a.Codigo != "202" || !strings.Contains(string(a.Acuse), "<EstatusUUID>202") {
		t.Fatalf("%+v %v", a, err)
	}
	if s.last.Header.Get("Authorization") != "Bearer t" {
		t.Error("sin token")
	}
}

func TestCancelarConSustitucionYRespuestaV2(t *testing.T) {
	s := newServer(t)
	sus := "FE4E71B0-8959-4FB9-8091-F5AC4FB0FEF8"
	s.responde("POST", "/cfdi33/cancel/EKU9003173C9/"+strings.ToLower(uuidCanc)+"/01/"+strings.ToLower(sus), 200,
		`{"data":{"acuse":"<Acuse/>","uuid":{"`+strings.ToLower(uuidCanc)+`":{"code":"201","message":"Solicitud de cancelación exitosa."}}},"status":"success"}`)
	a, err := s.client(`{"token":"t"}`).Cancelar(ctx, "EKU9003173C9", uuidCanc, "01", sus)
	if err != nil || a.Codigo != "201" {
		t.Fatalf("%+v %v", a, err)
	}
}

func TestCancelarCodigos(t *testing.T) {
	ruta := "/cfdi33/cancel/EKU9003173C9/" + strings.ToLower(uuidCanc) + "/02"
	for _, c := range []struct {
		nombre string
		status int
		body   string
		codigo string
		tipo   apperr.Type
	}{
		{"código solo en el acuse", 200, `{"data":{"acuse":"<Acuse><EstatusUUID>201</EstatusUUID></Acuse>","uuid":{}},"status":"success"}`, "201", ""},
		{"rechazo con código CA", 400, `{"message":"CA205 - UUID No existe","messageDetail":"espere 48 h","status":"error"}`, "205", ""},
		{"rechazo sin código", 400, `{"message":"CACFDI33 - Problemas con los CSD.","messageDetail":"Cannot Read PFX","status":"error"}`, "", apperr.Pac},
		{"5xx", 502, `{"message":"bad gateway","status":"error"}`, "", apperr.Unavailable},
		{"éxito sin código", 200, `{"data":{"acuse":"<Acuse/>","uuid":{}},"status":"success"}`, "", apperr.Unavailable},
		{"data inválida", 200, `{"data":"texto","status":"success"}`, "", apperr.Unavailable},
	} {
		t.Run(c.nombre, func(t *testing.T) {
			s := newServer(t)
			s.responde("POST", ruta, c.status, c.body)
			a, err := s.client(`{"token":"t"}`).Cancelar(ctx, "EKU9003173C9", uuidCanc, "02", "")
			if c.tipo != "" {
				if apperr.As(err).Type != c.tipo {
					t.Fatalf("%+v %v", a, err)
				}
				return
			}
			if err != nil || a.Codigo != c.codigo {
				t.Fatalf("%+v %v", a, err)
			}
			if c.status == 400 && !strings.Contains(a.Mensaje, "espere 48 h") {
				t.Fatalf("mensaje = %q", a.Mensaje)
			}
		})
	}
}

func TestRelacionados(t *testing.T) {
	s := newServer(t)
	s.responde("POST", "/relations/EKU9003173C9/d59fd3f1-2082-4759-a237-571ac15ccec2", 200,
		`{"codStatus":"2000","data":{"uuidConsultado":"d59fd3f1-2082-4759-a237-571ac15ccec2","resultado":"Se encontraron CFDI relacionados",`+
			`"uuidsRelacionadosPadres":[{"uuidsRelacionadosPadres":null,"uuid":"D59FD3F1-2082-4759-A237-571AC15CCEC2","rfcEmisor":"EKU9003173C9","rfcReceptor":"CACX7605101P8"}],`+
			`"uuidsRelacionadosHijos":[{"uuid":"5a407b0b-abf6-4222-bbb6-5176ae6ea67d","rfcEmisor":"EKU9003173C9","rfcReceptor":"URE180429TM6"},`+
			`{"uuid":"D59FD3F1-2082-4759-A237-571AC15CCEC2","rfcEmisor":"EKU9003173C9","rfcReceptor":"URE180429TM6"}]},"message":"Se encontraron CFDI relacionados. ","status":"success"}`)
	c := s.client(`{"token":"t"}`)
	rel, err := c.Relacionados(ctx, "EKU9003173C9", "D59FD3F1-2082-4759-A237-571AC15CCEC2")
	if err != nil || len(rel) != 1 || rel[0].UUID != "5A407B0B-ABF6-4222-BBB6-5176AE6EA67D" || rel[0].RFCReceptor != "URE180429TM6" {
		t.Fatalf("%+v %v", rel, err)
	}
	s.responde("POST", "/relations/EKU9003173C9/d59fd3f1-2082-4759-a237-571ac15ccec2", 200,
		`{"codStatus":"2001","data":null,"message":"No existen CFDI relacionados","status":"success"}`)
	if rel, err := c.Relacionados(ctx, "EKU9003173C9", "D59FD3F1-2082-4759-A237-571AC15CCEC2"); err != nil || rel != nil {
		t.Fatalf("%+v %v", rel, err)
	}
	s.responde("POST", "/relations/EKU9003173C9/d59fd3f1-2082-4759-a237-571ac15ccec2", 200, `{"data":"x","status":"success"}`)
	if _, err := c.Relacionados(ctx, "EKU9003173C9", "D59FD3F1-2082-4759-A237-571AC15CCEC2"); apperr.As(err).Type != apperr.Unavailable {
		t.Fatal(err)
	}
	s.responde("POST", "/relations/EKU9003173C9/d59fd3f1-2082-4759-a237-571ac15ccec2", 400, `{"message":"error","status":"error"}`)
	if _, err := c.Relacionados(ctx, "EKU9003173C9", "D59FD3F1-2082-4759-A237-571AC15CCEC2"); apperr.As(err).Type != apperr.Pac {
		t.Fatal(err)
	}
}

// soapSAT es la respuesta del servicio de consulta según la documentación de SW.
func soapSAT(codigo, cancelable, estado, proceso string) string {
	return `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><ConsultaResponse xmlns="http://tempuri.org/">` +
		`<ConsultaResult xmlns:a="http://schemas.datacontract.org/2004/07/Sat.Cfdi.Negocio.ConsultaCfdi.Servicio" xmlns:i="http://www.w3.org/2001/XMLSchema-instance">` +
		`<a:CodigoEstatus>` + codigo + `</a:CodigoEstatus><a:EsCancelable>` + cancelable + `</a:EsCancelable><a:Estado>` + estado + `</a:Estado>` +
		`<a:EstatusCancelacion>` + proceso + `</a:EstatusCancelacion><a:ValidacionEFOS>200</a:ValidacionEFOS></ConsultaResult></ConsultaResponse></s:Body></s:Envelope>`
}

func TestEstatusSAT(t *testing.T) {
	s := newServer(t)
	var body, action string
	respuesta := soapSAT("S - Comprobante obtenido satisfactoriamente.", "Cancelable con aceptación", "Vigente", "En proceso")
	s.handler = func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path != "/ConsultaCFDIService.svc" {
			return false
		}
		b, _ := io.ReadAll(r.Body)
		body, action = string(b), r.Header.Get("SOAPAction")
		io.WriteString(w, respuesta)
		return true
	}
	c := s.client(`{"token":"t"}`)
	c.SATURL = s.URL + "/ConsultaCFDIService.svc"
	c.Now = func() time.Time { return time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC) }
	st, err := c.EstatusSAT(ctx, stamping.ConsultaSAT{RFCEmisor: "EKU9003173C9", RFCReceptor: "AÑ&801231AB1", Total: "206.85",
		UUID: strings.ToLower(uuidCanc), Sello8: "uDu8/g=="})
	if err != nil || st.Estado != "Vigente" || st.EsCancelable != "Cancelable con aceptación" || st.EstatusCancelacion != "En proceso" ||
		st.ValidacionEFOS != "200" || st.ConsultadoAt.IsZero() {
		t.Fatalf("%+v %v", st, err)
	}
	want := `<![CDATA[?re=EKU9003173C9&rr=AÑ&amp;801231AB1&tt=206.85&id=` + uuidCanc + `&fe=uDu8/g==]]>`
	if !strings.Contains(body, want) || action != "http://tempuri.org/IConsultaCFDIService/Consulta" || s.last.Header.Get("Authorization") != "" {
		t.Fatalf("petición: %s %s", body, action)
	}
	// No encontrado (N - 602) es una respuesta, no un error.
	respuesta = soapSAT("N - 602: Comprobante no encontrado", "", "No Encontrado", "")
	if st, err := c.EstatusSAT(ctx, stamping.ConsultaSAT{}); err != nil || st.Estado != "No Encontrado" {
		t.Fatalf("%+v %v", st, err)
	}
	respuesta = soapSAT("N - 601: La expresión impresa proporcionada no es válida.", "", "No Encontrado", "")
	if _, err := c.EstatusSAT(ctx, stamping.ConsultaSAT{}); apperr.As(err).Code != "sat_expresion" {
		t.Fatal(err)
	}
	respuesta = "<html>mantenimiento</html>"
	if _, err := c.EstatusSAT(ctx, stamping.ConsultaSAT{}); apperr.As(err).Code != "sat_unavailable" {
		t.Fatal(err)
	}
	c.SATURL = s.URL + "/otra"
	if _, err := c.EstatusSAT(ctx, stamping.ConsultaSAT{}); apperr.As(err).Code != "sat_unavailable" {
		t.Fatal(err)
	}
	c.SATURL = "http://127.0.0.1:1/x"
	if _, err := c.EstatusSAT(ctx, stamping.ConsultaSAT{}); apperr.As(err).Code != "sat_unavailable" {
		t.Fatal(err)
	}
	c.SATURL = "://mal"
	if _, err := c.EstatusSAT(ctx, stamping.ConsultaSAT{}); apperr.As(err).Code != "sat_request" {
		t.Fatal(err)
	}
}

func TestHostsSAT(t *testing.T) {
	if New(secret{}, true).SATURL != SATConsultaTest || New(secret{}, false).SATURL != SATConsultaProd {
		t.Error("hosts de consulta")
	}
}
