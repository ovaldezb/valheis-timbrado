package sw

import (
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/emisor"
	"github.com/ovaldezb/valheis-timbrado/internal/stamping"
)

const (
	uuidPrueba = "6f1c2b0e-3a4d-4e5f-8a9b-0c1d2e3f4a5b"
	tfdPrueba  = `<tfd:TimbreFiscalDigital xmlns:tfd="http://www.sat.gob.mx/TimbreFiscalDigital" Version="1.1" UUID="` + uuidPrueba + `" FechaTimbrado="2026-12-07T10:00:05"/>`
)

// responde instala un handler para una ruta exacta.
func (s *server) responde(method, path string, status int, body string) {
	s.handler = func(w http.ResponseWriter, r *http.Request) bool {
		if r.Method != method || r.URL.Path != path {
			return false
		}
		w.WriteHeader(status)
		io.WriteString(w, body)
		return true
	}
}

func TestTimbrar(t *testing.T) {
	s := newServer(t)
	var parte string
	s.handler = func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path != "/v4/cfdi33/issue/v4" {
			return false
		}
		if err := r.ParseMultipartForm(1 << 20); err == nil {
			f, _, _ := r.FormFile("xml")
			b, _ := io.ReadAll(f)
			parte = string(b)
		}
		io.WriteString(w, `{"data":{"cadenaOriginalSAT":"||1.1|x||","noCertificadoSAT":"30001000000500003456","noCertificadoCFDI":"30001000000500003416","uuid":"`+uuidPrueba+`","selloSAT":"x","selloCFDI":"y","fechaTimbrado":"2026-12-07T10:00:05","qrCode":"q","cfdi":"<cfdi:Comprobante/>"},"status":"success"}`)
		return true
	}
	tb, err := s.client(`{"token":"t"}`).Timbrar(ctx, "abc123", []byte("<cfdi:Comprobante Sello=\"\"/>"))
	if err != nil {
		t.Fatal(err)
	}
	if tb.UUID != uuidPrueba || tb.FechaTimbrado != "2026-12-07T10:00:05" || string(tb.XML) != "<cfdi:Comprobante/>" {
		t.Fatalf("%+v", tb)
	}
	if s.last.Header.Get("customid") != "abc123" || s.last.Header.Get("Authorization") != "Bearer t" ||
		!strings.HasPrefix(s.last.Header.Get("Content-Type"), "multipart/form-data") || parte != `<cfdi:Comprobante Sello=""/>` {
		t.Fatalf("headers = %v, parte = %q", s.last.Header, parte)
	}
}

func TestTimbrarDuplicado(t *testing.T) {
	s := newServer(t)
	body := `{"data":{"tfd":` + jsonString(tfdPrueba) + `},"message":"CFDI3307 - Timbre duplicado. El customId proporcionado está duplicado.","messageDetail":"","status":"error"}`
	s.responde("POST", "/v4/cfdi33/issue/v4", 400, body)
	_, err := s.client(`{"token":"t"}`).Timbrar(ctx, "abc", []byte("x"))
	var dup *stamping.DuplicadoError
	if !errors.As(err, &dup) || dup.UUID != uuidPrueba {
		t.Fatalf("%v", err)
	}
	// CFDI3307 sin TFD: no se puede saber qué UUID es; ambiguo.
	s.responde("POST", "/v4/cfdi33/issue/v4", 400, `{"message":"CFDI3307 - Timbre duplicado","status":"error"}`)
	if _, err := s.client(`{"token":"t"}`).Timbrar(ctx, "abc", []byte("x")); apperr.As(err).Code != "pac_unavailable" {
		t.Fatal(err)
	}
	s.responde("POST", "/v4/cfdi33/issue/v4", 400, `{"data":{"tfd":"sin uuid"},"message":"CFDI3307","status":"error"}`)
	if _, err := s.client(`{"token":"t"}`).Timbrar(ctx, "abc", []byte("x")); apperr.As(err).Code != "pac_unavailable" {
		t.Fatal(err)
	}
}

func jsonString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		if r == '"' {
			b.WriteString(`\"`)
			continue
		}
		b.WriteRune(r)
	}
	b.WriteByte('"')
	return b.String()
}

func TestTimbrarErrores(t *testing.T) {
	s := newServer(t)
	s.responde("POST", "/v4/cfdi33/issue/v4", 400, `{"message":"CFDI40108 - El TipoDeComprobante no es válido","messageDetail":"detalle","status":"error"}`)
	_, err := s.client(`{"token":"t"}`).Timbrar(ctx, "abc", []byte("x"))
	if e := apperr.As(err); e.Type != apperr.Pac || e.Detail != "detalle" || !strings.Contains(e.Message, "CFDI40108") {
		t.Fatalf("%+v", e)
	}
	s.responde("POST", "/v4/cfdi33/issue/v4", 502, `bad gateway`)
	if _, err := s.client(`{"token":"t"}`).Timbrar(ctx, "abc", []byte("x")); apperr.As(err).Code != "pac_unavailable" {
		t.Fatal(err)
	}
	// Éxito sin CFDI: ambiguo.
	s.responde("POST", "/v4/cfdi33/issue/v4", 200, `{"data":{"uuid":"x"},"status":"success"}`)
	if _, err := s.client(`{"token":"t"}`).Timbrar(ctx, "abc", []byte("x")); apperr.As(err).Code != "pac_unavailable" {
		t.Fatal(err)
	}
}

func TestRecuperar(t *testing.T) {
	files := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("no debe enviar el token a la URL firmada")
		}
		switch r.URL.Path {
		case "/ok.xml":
			io.WriteString(w, "<cfdi:Comprobante/>")
		default:
			w.WriteHeader(403)
		}
	}))
	defer files.Close()

	s := newServer(t)
	c := s.client(`{"token":"t"}`)
	c.HTTP = files.Client()
	path := "/datawarehouse/v1/live/" + uuidPrueba
	registro := func(url string) string {
		return `{"data":{"metaData":{"page":1,"perPage":10,"pageCount":1,"totalCount":1},"records":[{"uuid":"` + uuidPrueba +
			`","fechaTimbrado":"2026-12-07T10:00:05","urlXml":"` + url + `"}]},"status":"success"}`
	}

	s.responde("GET", path, 200, registro(files.URL+"/ok.xml"))
	tb, ok, err := c.Recuperar(ctx, strings.ToUpper(uuidPrueba))
	if err != nil || !ok || tb.UUID != uuidPrueba || string(tb.XML) != "<cfdi:Comprobante/>" {
		t.Fatalf("%+v %v %v", tb, ok, err)
	}

	s.responde("GET", path, 200, `{"data":{"metaData":{"totalCount":0},"records":[]},"status":"success"}`)
	if _, ok, err := c.Recuperar(ctx, uuidPrueba); ok || err != nil {
		t.Fatal(ok, err)
	}

	for name, body := range map[string]string{
		"url no https":  registro("http://x/ok.xml"),
		"url rota":      registro("https://"),
		"descarga 403":  registro(files.URL + "/otro.xml"),
		"sin red":       registro("https://127.0.0.1:1/x.xml"),
		"data inválida": `{"data":"x","status":"success"}`,
	} {
		s.responde("GET", path, 200, body)
		if _, _, err := c.Recuperar(ctx, uuidPrueba); apperr.As(err).Code != "pac_unavailable" {
			t.Errorf("%s: %v", name, err)
		}
	}
	s.responde("GET", path, 401, `{"message":"no autorizado","status":"error"}`)
	if _, _, err := c.Recuperar(ctx, uuidPrueba); apperr.As(err).Type != apperr.Pac {
		t.Fatal(err)
	}
}

func TestPDF(t *testing.T) {
	s := newServer(t)
	c := s.client(`{"token":"t"}`)
	pdf := base64.StdEncoding.EncodeToString([]byte("%PDF-1.4"))
	s.responde("POST", "/pdf/v1/api/GeneratePdf", 200, `{"data":{"contentB64":"`+pdf+`","contentSizeBytes":8,"uuid":"`+uuidPrueba+`"},"status":"success","responseCode":200}`)
	b, err := c.PDF(ctx, []byte("<x/>"), emisor.IngresoCartaPorte)
	if err != nil || string(b) != "%PDF-1.4" || s.lastBody["templateId"] != "billoflading40cp31" || s.lastBody["xmlContent"] != "<x/>" {
		t.Fatalf("%q %v %v", b, err, s.lastBody)
	}
	if _, err := c.PDF(ctx, nil, "otro"); apperr.As(err).Code != "pdf_template" {
		t.Fatal(err)
	}
	for _, body := range []string{`{"data":{},"status":"success"}`, `{"data":{"contentB64":"%%%"},"status":"success"}`} {
		s.responde("POST", "/pdf/v1/api/GeneratePdf", 200, body)
		if _, err := c.PDF(ctx, []byte("x"), emisor.Ingreso); apperr.As(err).Code != "pac_unavailable" {
			t.Fatal(body, err)
		}
	}
	// Los 400 de este servicio son texto plano.
	s.responde("POST", "/pdf/v1/api/GeneratePdf", 400, `XML inválido`)
	if _, err := c.PDF(ctx, []byte("x"), emisor.Ingreso); err == nil {
		t.Fatal("se esperaba error")
	}
}
