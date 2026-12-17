package cfdi

import (
	"bytes"
	"encoding/xml"
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
)

var update = flag.Bool("update", false, "reescribe los XML de referencia en testdata/cfdi")

func vector(t *testing.T, nombre string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "cfdi", nombre))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func decodificar(t *testing.T, nombre string) *Comprobante {
	t.Helper()
	c, err := Decode(vector(t, nombre))
	if err != nil {
		t.Fatalf("%s: %+v", nombre, apperr.As(err))
	}
	return c
}

func TestDecodeVectores(t *testing.T) {
	cp := decodificar(t, "ingreso_carta_porte.json")
	if cp.Complemento == nil || cp.Complemento.CartaPorte == nil {
		t.Fatal("falta Carta Porte")
	}
	if got := len(cp.Complemento.CartaPorte.Ubicaciones.Ubicacion); got != 2 {
		t.Fatalf("ubicaciones = %d", got)
	}
	if got := cp.Conceptos.Concepto[0].Impuestos.Retenciones.Retencion[0].TasaOCuota; got != "0.040000" {
		t.Fatalf("tasa retención = %q", got)
	}

	// Un elemento repetido enviado como objeto se acepta como lista de uno.
	in := decodificar(t, "ingreso.json")
	if len(in.Conceptos.Concepto) != 1 || in.Conceptos.Concepto[0].Impuestos.Traslados.Traslado[0].Importe != "800.00" {
		t.Fatalf("concepto = %+v", in.Conceptos)
	}
	if in.Emisor == nil || in.Emisor.Rfc != "EKU9003173C9" {
		t.Fatalf("emisor = %+v", in.Emisor)
	}

	// Prefijos cfdi: y pago20: en todos los niveles.
	p := decodificar(t, "pago.json")
	dr := p.Complemento.Pagos.Pago[0].DoctoRelacionado[0]
	if dr.ImpuestosDR.TrasladosDR.TrasladoDR[0].ImporteDR != "1600.00" || p.Complemento.Pagos.Totales.MontoTotalPagos != "11200.00" {
		t.Fatalf("pagos = %+v", p.Complemento.Pagos)
	}

	e := decodificar(t, "egreso.json")
	if len(e.CfdiRelacionados) != 1 || e.CfdiRelacionados[0].CfdiRelacionado[0].UUID == "" {
		t.Fatalf("relacionados = %+v", e.CfdiRelacionados)
	}
}

func campos422(t *testing.T, body string) []apperr.Field {
	t.Helper()
	_, err := Decode([]byte(body))
	if err == nil {
		t.Fatalf("se esperaba error: %s", body)
	}
	e := apperr.As(err)
	if e.Type != apperr.Validation {
		t.Fatalf("tipo = %s", e.Type)
	}
	return e.Fields
}

func TestDecodeErrores(t *testing.T) {
	casos := []struct {
		nombre, body, path, motivo string
	}{
		{"raiz desconocida", `{"Factura":{}}`, "Factura", "llave raíz"},
		{"dos raices", `{"cfdi_Comprobante":{},"x":1}`, "", "una sola llave"},
		{"raiz no objeto", `{"cfdi_Comprobante":[]}`, "", "objeto"},
		{"campo desconocido", `{"cfdi_Comprobante":{"@Totale":"1"}}`, "@Totale", "desconocido"},
		{"numero", `{"cfdi_Comprobante":{"@Total":116.5}}`, "@Total", "cadena"},
		{"elemento no objeto", `{"cfdi_Comprobante":{"Receptor":"x"}}`, "Receptor", "objeto"},
		{"item no objeto", `{"cfdi_Comprobante":{"Conceptos":{"Concepto":["x"]}}}`, "Conceptos.Concepto[0]", "objeto"},
		{"anidado", `{"cfdi_Comprobante":{"Conceptos":{"Concepto":[{},{"@Importe":"1","@Foo":"x"}]}}}`, "Conceptos.Concepto[1].@Foo", "desconocido"},
		{"duplicado", `{"cfdi_Comprobante":{"Receptor":{},"cfdi:Receptor":{}}}`, "Receptor", "duplicada"},
		{"addenda", `{"cfdi_Comprobante":{"Addenda":{}}}`, "Addenda", "no soportado"},
		{"maritimo", `{"cfdi_Comprobante":{"Complemento":{"cartaporte31_CartaPorte":{"Mercancias":{"TransporteMaritimo":{}}}}}}`,
			"Complemento.CartaPorte.Mercancias.TransporteMaritimo", "no soportado"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			fs := campos422(t, c.body)
			if fs[0].Path != c.path || !strings.Contains(fs[0].Reason, c.motivo) {
				t.Fatalf("campos = %+v", fs)
			}
		})
	}

	// Todos los errores se informan, en orden estable.
	fs := campos422(t, `{"cfdi_Comprobante":{"@Z":"1","@A":"2","@Total":3}}`)
	if len(fs) != 3 || fs[0].Path != "@A" || fs[1].Path != "@Total" || fs[2].Path != "@Z" {
		t.Fatalf("campos = %+v", fs)
	}
}

func TestDecodeCuerpo(t *testing.T) {
	for _, body := range []string{``, `{`, `{"a":1} {}`, `[]`} {
		if _, err := Decode([]byte(body)); err == nil || apperr.As(err).Type != apperr.Validation {
			t.Fatalf("%q: %v", body, err)
		}
	}
	grande := append([]byte(`{"cfdi_Comprobante":{"@Version":"`), bytes.Repeat([]byte("x"), MaxBody)...)
	if _, err := Decode(grande); apperr.As(err).Code != "body_too_large" {
		t.Fatalf("err = %v", err)
	}
	// Las declaraciones de namespace de la entrada se ignoran.
	c, err := Decode([]byte(`{"cfdi:Comprobante":{"@xmlns:cfdi":"x","@xsi:schemaLocation":"y","@Version":"4.0"}}`))
	if err != nil || c.Version != "4.0" {
		t.Fatalf("%+v %v", c, err)
	}
}

func TestNormalizar(t *testing.T) {
	for in, want := range map[string]string{
		"cfdi_Comprobante": "Comprobante", "cfdi:Emisor": "Emisor", "pago20:Pago": "Pago",
		"cartaporte31_CartaPorte": "CartaPorte", "Receptor": "Receptor", "cfdi:": "cfdi:", "otro:X": "otro:X",
	} {
		if got := normalizar(in); got != want {
			t.Errorf("normalizar(%q) = %q, quiero %q", in, got, want)
		}
	}
}

// TestXMLReferencia compara el XML generado con los archivos de referencia. Para regenerarlos
// después de un cambio intencional: go test ./internal/cfdi -run TestXMLReferencia -update
// y revisar el diff contra el Anexo 20.
func TestXMLReferencia(t *testing.T) {
	for _, n := range []string{"ingreso_carta_porte", "ingreso", "pago", "egreso", "nomina", "traslado_carta_porte"} {
		t.Run(n, func(t *testing.T) {
			c := decodificar(t, n+".json")
			c.Completar(datosPrueba)
			got, err := c.XML()
			if err != nil {
				t.Fatal(err)
			}
			ruta := filepath.Join("..", "..", "testdata", "cfdi", n+".xml")
			if *update {
				if err := os.WriteFile(ruta, got, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(ruta)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				t.Fatalf("XML distinto de %s:\n%s", ruta, got)
			}
			if err := xml.Unmarshal(got, new(any)); err != nil {
				t.Fatalf("XML mal formado: %v", err)
			}
		})
	}
}

var datosPrueba = Datos{
	Serie: "A", Folio: 1, Rfc: "EKU9003173C9", Nombre: "ESCUELA KEMPER URGATE",
	RegimenFiscal: "601", LugarExpedicion: "42501", Semilla: "semilla-de-prueba", RegistroPatronal: "B5510768108",
}

func TestCompletar(t *testing.T) {
	c := decodificar(t, "ingreso.json") // trae un Emisor que debe reemplazarse
	c.Emisor.Nombre, c.Emisor.FacAtrAdquirente = "OTRO NOMBRE S.A. DE C.V.", "0123456789"
	c.Completar(Datos{Serie: "F", Folio: 9999999999, Rfc: "EKU9003173C9", Nombre: "ESCUELA KEMPER URGATE",
		RegimenFiscal: "601", LugarExpedicion: "42501"})
	if c.Serie != "F" || c.Folio != "9999999999" || c.LugarExpedicion != "42501" ||
		c.Emisor.Nombre != "ESCUELA KEMPER URGATE" || c.Emisor.FacAtrAdquirente != "0123456789" {
		t.Fatalf("completado = %+v %+v", c, c.Emisor)
	}

	cp := decodificar(t, "ingreso_carta_porte.json")
	cp.Completar(datosPrueba)
	id := cp.Complemento.CartaPorte.IdCCP
	if !regexp.MustCompile(`^CCC[0-9a-f]{5}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`).MatchString(id) {
		t.Fatalf("IdCCP = %q", id)
	}
	if IdCCP("semilla-de-prueba") != id || IdCCP("otra") == id {
		t.Fatal("IdCCP debe depender solo de la semilla")
	}
	// Un IdCCP enviado por el cliente se respeta.
	cp.Complemento.CartaPorte.IdCCP = "CCC12345-1234-1234-1234-123456789012"
	cp.Completar(datosPrueba)
	if cp.Complemento.CartaPorte.IdCCP != "CCC12345-1234-1234-1234-123456789012" {
		t.Fatal("se reemplazó el IdCCP del cliente")
	}
}

func TestXMLEstructura(t *testing.T) {
	c := decodificar(t, "ingreso_carta_porte.json")
	c.Sello, c.NoCertificado = "no-debe-salir", "123"
	x, err := c.XML()
	if err != nil {
		t.Fatal(err)
	}
	s := string(x)
	for _, want := range []string{
		// SW exige los xmlns de los complementos en cfdi:Comprobante (CO1002).
		`<cfdi:Comprobante xmlns:cfdi="http://www.sat.gob.mx/cfd/4" xmlns:xsi="` + NSXsi + `" xmlns:cartaporte31="` + NSCartaPorte + `"`,
		`xsi:schemaLocation="` + NSCfdi + " " + XSDCfdi + " " + NSCartaPorte + " " + XSDCartaPorte + `"`,
		`Sello="" `, `NoCertificado="" `, `Certificado="" `,
		`<cartaporte31:CartaPorte Version="3.1"`,
		`Nombre="UNIVERSIDAD ROBOTICA ESPAÑOLA"`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("falta %s", want)
		}
	}
	// Orden de los XSD: en el concepto Traslados antes que Retenciones; en el comprobante al revés.
	concepto := s[strings.Index(s, "<cfdi:Concepto "):strings.Index(s, "</cfdi:Concepto>")]
	if strings.Index(concepto, "<cfdi:Traslados>") > strings.Index(concepto, "<cfdi:Retenciones>") {
		t.Error("concepto: Traslados debe ir antes que Retenciones")
	}
	resto := s[strings.Index(s, "</cfdi:Conceptos>"):]
	if strings.Index(resto, "<cfdi:Retenciones>") > strings.Index(resto, "<cfdi:Traslados>") {
		t.Error("comprobante: Retenciones debe ir antes que Traslados")
	}
	// XML no modifica el comprobante original.
	if c.Sello != "no-debe-salir" || c.XmlnsCfdi != "" || c.XmlnsCartaPorte != "" {
		t.Error("XML modificó el comprobante")
	}
}

func TestXMLPagosNamespace(t *testing.T) {
	x, err := decodificar(t, "pago.json").XML()
	if err != nil {
		t.Fatal(err)
	}
	s := string(x)
	if !strings.Contains(s, `xmlns:xsi="`+NSXsi+`" xmlns:pago20="`+NSPagos+`" xsi:schemaLocation=`) ||
		!strings.Contains(s, `<pago20:Pagos Version="2.0">`) ||
		!strings.Contains(s, NSPagos+" "+XSDPagos) || strings.Contains(s, "cartaporte31") || strings.Contains(s, "nomina12") {
		t.Fatalf("namespaces de pagos:\n%s", s)
	}
}

func TestXMLNominaNamespace(t *testing.T) {
	x, err := decodificar(t, "nomina.json").XML()
	if err != nil {
		t.Fatal(err)
	}
	s := string(x)
	if !strings.Contains(s, `xmlns:xsi="`+NSXsi+`" xmlns:nomina12="`+NSNomina+`" xsi:schemaLocation=`) ||
		!strings.Contains(s, `<nomina12:Nomina Version="1.2"`) ||
		!strings.Contains(s, NSNomina+" "+XSDNomina) || strings.Contains(s, "pago20") {
		t.Fatalf("namespaces de nómina:\n%s", s)
	}
}

func TestCompletarRegistroPatronal(t *testing.T) {
	c := decodificar(t, "nomina.json")
	c.Complemento.Nomina.Emisor = &NominaEmisor{RegistroPatronal: "DEL-CLIENTE"}
	c.Completar(datosPrueba)
	if c.Complemento.Nomina.Emisor.RegistroPatronal != "B5510768108" {
		t.Fatalf("%+v", c.Complemento.Nomina.Emisor)
	}
	// Asimilado (contrato 09): el registro patronal no aplica y el nodo vacío desaparece.
	c.Complemento.Nomina.Receptor.TipoContrato = "09"
	c.Completar(datosPrueba)
	if c.Complemento.Nomina.Emisor != nil {
		t.Fatalf("%+v", c.Complemento.Nomina.Emisor)
	}
	// Con otros datos del emisor, el nodo se queda sin registro.
	c.Complemento.Nomina.Emisor = &NominaEmisor{Curp: "XIQB891116MDFMZR02", RegistroPatronal: "X"}
	c.Completar(datosPrueba)
	if e := c.Complemento.Nomina.Emisor; e == nil || e.RegistroPatronal != "" || e.Curp == "" {
		t.Fatalf("%+v", e)
	}
	// Sin registro configurado no se inventa uno.
	c.Complemento.Nomina.Receptor.TipoContrato = "01"
	c.Complemento.Nomina.Emisor = nil
	d := datosPrueba
	d.RegistroPatronal = ""
	c.Completar(d)
	if c.Complemento.Nomina.Emisor != nil {
		t.Fatalf("%+v", c.Complemento.Nomina.Emisor)
	}
	if !RelacionLaboral("08") || RelacionLaboral("09") || RelacionLaboral("1") {
		t.Fatal("RelacionLaboral")
	}
}
