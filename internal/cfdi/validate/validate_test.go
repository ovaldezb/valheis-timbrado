package validate

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/catalog"
	"github.com/ovaldezb/valheis-timbrado/internal/cfdi"
	"github.com/ovaldezb/valheis-timbrado/internal/emisor"
)

// ahora: 2026-12-07 12:00 en el centro de México; los vectores tienen fecha 10:00 del mismo día.
var ahora = time.Date(2026, 12, 7, 12, 0, 0, 0, zonaMexico)

func validador() *Validator {
	return &Validator{Catalog: catalog.Nomina(), Now: func() time.Time { return ahora }}
}

func vector(t *testing.T, nombre string) *cfdi.Comprobante {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "cfdi", nombre))
	if err != nil {
		t.Fatal(err)
	}
	c, err := cfdi.Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	if nombre == nom || nombre == tra {
		// En el servicio, Completar pone los datos del emisor antes de validar.
		c.Completar(cfdi.Datos{Serie: "N", Folio: 1, Rfc: "EKU9003173C9", Nombre: "ESCUELA KEMPER URGATE",
			RegimenFiscal: "601", LugarExpedicion: "42501", RegistroPatronal: "B5510768108"})
	}
	return c
}

var tipoVector = map[string]emisor.TipoDoc{
	"ingreso_carta_porte.json":  emisor.IngresoCartaPorte,
	"ingreso.json":              emisor.Ingreso,
	"pago.json":                 emisor.Pago,
	"egreso.json":               emisor.Egreso,
	"nomina.json":               emisor.Nomina,
	"traslado_carta_porte.json": emisor.TrasladoCartaPorte,
}

func TestVectoresValidos(t *testing.T) {
	for n, tipo := range tipoVector {
		t.Run(n, func(t *testing.T) {
			if err := validador().Validate(context.Background(), tipo, vector(t, n)); err != nil {
				t.Fatalf("%+v", apperr.As(err).Fields)
			}
		})
	}
}

type caso struct {
	nombre string
	vector string
	mutar  func(c *cfdi.Comprobante)
	path   string // ruta esperada en algún campo con error
	motivo string // subcadena del motivo
}

func correr(t *testing.T, casos []caso) {
	t.Helper()
	for _, cs := range casos {
		t.Run(cs.nombre, func(t *testing.T) {
			c := vector(t, cs.vector)
			cs.mutar(c)
			err := validador().Validate(context.Background(), tipoVector[cs.vector], c)
			if err == nil {
				t.Fatalf("se esperaba error en %s", cs.path)
			}
			e := apperr.As(err)
			if e.Type != apperr.Validation {
				t.Fatalf("tipo = %s (%v)", e.Type, err)
			}
			for _, f := range e.Fields {
				if f.Path == cs.path && strings.Contains(f.Reason, cs.motivo) {
					return
				}
			}
			t.Fatalf("no se encontró %s %q en %+v", cs.path, cs.motivo, e.Fields)
		})
	}
}

const (
	ing = "ingreso.json"
	cpv = "ingreso_carta_porte.json"
	pag = "pago.json"
	egr = "egreso.json"
	nom = "nomina.json"
	tra = "traslado_carta_porte.json"
)

func concepto(c *cfdi.Comprobante) *cfdi.Concepto { return &c.Conceptos.Concepto[0] }

func TestComun(t *testing.T) {
	correr(t, []caso{
		{"version", ing, func(c *cfdi.Comprobante) { c.Version = "3.3" }, "@Version", "no permitido"},
		{"tipo comprobante", ing, func(c *cfdi.Comprobante) { c.TipoDeComprobante = "E" }, "@TipoDeComprobante", "no permitido"},
		{"fecha formato", ing, func(c *cfdi.Comprobante) { c.Fecha = "07/12/2026" }, "@Fecha", "formato"},
		{"fecha vieja", ing, func(c *cfdi.Comprobante) { c.Fecha = "2026-12-04T11:59:59" }, "@Fecha", "72 horas"},
		{"fecha futura", ing, func(c *cfdi.Comprobante) { c.Fecha = "2026-12-07T13:10:00" }, "@Fecha", "posterior"},
		{"exportacion", ing, func(c *cfdi.Comprobante) { c.Exportacion = "09" }, "@Exportacion", "no existe"},
		{"confirmacion", ing, func(c *cfdi.Comprobante) { c.Confirmacion = "ABC12" }, "@Confirmacion", "no debe"},
		{"moneda", ing, func(c *cfdi.Comprobante) { c.Moneda = "ZZZ" }, "@Moneda", "no existe"},
		{"tc mxn", ing, func(c *cfdi.Comprobante) { c.TipoCambio = "17.5" }, "@TipoCambio", "MXN"},
		{"tc usd falta", ing, func(c *cfdi.Comprobante) { c.Moneda = "USD" }, "@TipoCambio", "obligatorio"},
		{"tc usd decimales", ing, func(c *cfdi.Comprobante) { c.Moneda, c.TipoCambio = "USD", "17.1234567" }, "@TipoCambio", "decimales"},
		{"ppd sin 99", cpv, func(c *cfdi.Comprobante) { c.FormaPago = "03" }, "@FormaPago", "PPD"},
		{"metodo", ing, func(c *cfdi.Comprobante) { c.MetodoPago = "" }, "@MetodoPago", "obligatorio"},
		{"sin receptor", ing, func(c *cfdi.Comprobante) { c.Receptor = nil }, "Receptor", "obligatorio"},
		{"rfc receptor", ing, func(c *cfdi.Comprobante) { c.Receptor.Rfc = "URE18042" }, "Receptor.@Rfc", "inválido"},
		{"cp receptor", ing, func(c *cfdi.Comprobante) { c.Receptor.DomicilioFiscalReceptor = "99999" }, "Receptor.@DomicilioFiscalReceptor", "no existe"},
		{"regimen persona", ing, func(c *cfdi.Comprobante) { c.Receptor.RegimenFiscalReceptor = "612" }, "Receptor.@RegimenFiscalReceptor", "tipo de persona"},
		{"uso inexistente", ing, func(c *cfdi.Comprobante) { c.Receptor.UsoCFDI = "Z99" }, "Receptor.@UsoCFDI", "no existe"},
		{"residencia nacional", ing, func(c *cfdi.Comprobante) { c.Receptor.ResidenciaFiscal = "USA" }, "Receptor.@ResidenciaFiscal", "extranjeros"},
		{"extranjero sin datos", ing, func(c *cfdi.Comprobante) { c.Receptor.Rfc = "XEXX010101000"; c.Receptor.RegimenFiscalReceptor = "626" }, "Receptor.@NumRegIdTrib", "obligatorio"},
		{"global sin informacion", ing, func(c *cfdi.Comprobante) {
			c.Receptor.Rfc, c.Receptor.Nombre, c.Receptor.RegimenFiscalReceptor = "XAXX010101000", "PUBLICO EN GENERAL", "626"
		}, "InformacionGlobal", "obligatorio"},
		{"informacion no global", ing, func(c *cfdi.Comprobante) {
			c.InformacionGlobal = &cfdi.InformacionGlobal{Periodicidad: "01", Meses: "12", Anio: "2026"}
		}, "InformacionGlobal", "solo aplica"},
		{"relacionado uuid", ing, func(c *cfdi.Comprobante) {
			c.CfdiRelacionados = []cfdi.CfdiRelacionados{{TipoRelacion: "04", CfdiRelacionado: []cfdi.CfdiRelacionado{{UUID: "x"}}}}
		}, "CfdiRelacionados[0].CfdiRelacionado[0].@UUID", "inválido"},
		{"relacionado vacio", ing, func(c *cfdi.Comprobante) {
			c.CfdiRelacionados = []cfdi.CfdiRelacionados{{TipoRelacion: "04"}}
		}, "CfdiRelacionados[0].CfdiRelacionado", "obligatorio"},
	})
}

func TestUsoCFDIRegimenYPersona(t *testing.T) {
	cat := catalog.Timbrado()
	cat.Entries[catalog.UsoCFDI] = nil
	cat.Add(catalog.UsoCFDI,
		catalog.Entry{Clave: "G03", Attrs: map[string]string{"fisica": "Sí", "moral": "Sí", "regimen_receptor": "612"}},
		catalog.Entry{Clave: "D01", Attrs: map[string]string{"fisica": "Sí", "moral": "No"}},
	)
	v := &Validator{Catalog: cat, Now: func() time.Time { return ahora }}
	for uso, motivo := range map[string]string{"G03": "régimen fiscal", "D01": "tipo de persona"} {
		c := vector(t, ing)
		c.Receptor.UsoCFDI = uso
		err := v.Validate(context.Background(), emisor.Ingreso, c)
		if err == nil || !strings.Contains(apperr.As(err).Fields[0].Reason, motivo) {
			t.Fatalf("%s: %v", uso, err)
		}
	}
}

func TestInformacionGlobal(t *testing.T) {
	c := vector(t, ing)
	c.Receptor.Rfc, c.Receptor.Nombre, c.Receptor.RegimenFiscalReceptor, c.Receptor.UsoCFDI = "XAXX010101000", "PUBLICO EN GENERAL", "616", "S01"
	cat := catalog.Timbrado()
	cat.Add(catalog.RegimenFiscal, catalog.Entry{Clave: "616", Attrs: map[string]string{"fisica": "Sí", "moral": "No"}})
	v := &Validator{Catalog: cat, Now: func() time.Time { return ahora }}
	c.InformacionGlobal = &cfdi.InformacionGlobal{Periodicidad: "01", Meses: "12", Anio: "2026"}
	if err := v.Validate(context.Background(), emisor.Ingreso, c); err != nil {
		t.Fatalf("%+v", apperr.As(err).Fields)
	}
	c.InformacionGlobal.Anio = "2020"
	if err := v.Validate(context.Background(), emisor.Ingreso, c); err == nil || apperr.As(err).Fields[0].Path != "InformacionGlobal.@Año" {
		t.Fatalf("%v", err)
	}
}

func TestConceptos(t *testing.T) {
	correr(t, []caso{
		{"sin conceptos", ing, func(c *cfdi.Comprobante) { c.Conceptos = nil }, "Conceptos.Concepto", "al menos"},
		{"clave prodserv", ing, func(c *cfdi.Comprobante) { concepto(c).ClaveProdServ = "99999999" }, "Conceptos.Concepto[0].@ClaveProdServ", "no existe"},
		{"descripcion", ing, func(c *cfdi.Comprobante) { concepto(c).Descripcion = "" }, "Conceptos.Concepto[0].@Descripcion", "obligatorio"},
		{"cantidad cero", ing, func(c *cfdi.Comprobante) { concepto(c).Cantidad = "0" }, "Conceptos.Concepto[0].@Cantidad", "mayor que cero"},
		{"importe texto", ing, func(c *cfdi.Comprobante) { concepto(c).Importe = "abc" }, "Conceptos.Concepto[0].@Importe", "decimal"},
		{"importe fuera de limites", ing, func(c *cfdi.Comprobante) {
			k := concepto(c)
			k.Cantidad = "2.00"
		}, "Conceptos.Concepto[0].@Importe", "límites"},
		{"importe 7 decimales", ing, func(c *cfdi.Comprobante) { concepto(c).Importe = "5000.0000001" }, "Conceptos.Concepto[0].@Importe", "decimales"},
		{"descuento mayor", ing, func(c *cfdi.Comprobante) { concepto(c).Descuento = "6000.00" }, "Conceptos.Concepto[0].@Descuento", "mayor"},
		{"objeto 02 sin impuestos", ing, func(c *cfdi.Comprobante) { concepto(c).Impuestos = nil }, "Conceptos.Concepto[0].Impuestos", "ObjetoImp 02"},
		{"objeto 01 con impuestos", ing, func(c *cfdi.Comprobante) { concepto(c).ObjetoImp = "01" }, "Conceptos.Concepto[0].Impuestos", "no debe"},
		{"base", ing, func(c *cfdi.Comprobante) { concepto(c).Impuestos.Traslados.Traslado[0].Base = "4000.00" }, "Conceptos.Concepto[0].Impuestos.Traslados.Traslado[0].@Base", "Importe − Descuento"},
		{"tasa", ing, func(c *cfdi.Comprobante) { concepto(c).Impuestos.Traslados.Traslado[0].TasaOCuota = "0.150000" }, "Conceptos.Concepto[0].Impuestos.Traslados.Traslado[0].@TasaOCuota", "c_TasaOCuota"},
		{"importe impuesto", ing, func(c *cfdi.Comprobante) { concepto(c).Impuestos.Traslados.Traslado[0].Importe = "800.02" }, "Conceptos.Concepto[0].Impuestos.Traslados.Traslado[0].@Importe", "límites"},
		{"exento con tasa", ing, func(c *cfdi.Comprobante) { concepto(c).Impuestos.Traslados.Traslado[0].TipoFactor = "Exento" }, "Conceptos.Concepto[0].Impuestos.Traslados.Traslado[0].@TasaOCuota", "Exento"},
		{"retencion exenta", cpv, func(c *cfdi.Comprobante) {
			x := &concepto(c).Impuestos.Retenciones.Retencion[0]
			x.TipoFactor, x.TasaOCuota, x.Importe = "Exento", "", ""
		}, "Conceptos.Concepto[0].Impuestos.Retenciones.Retencion[0].@TipoFactor", "no puede ser Exento"},
		{"traslados vacios", ing, func(c *cfdi.Comprobante) { concepto(c).Impuestos.Traslados.Traslado = nil }, "Conceptos.Concepto[0].Impuestos.Traslados.Traslado", "al menos"},
		{"tasa falta", ing, func(c *cfdi.Comprobante) { concepto(c).Impuestos.Traslados.Traslado[0].TasaOCuota = "" }, "Conceptos.Concepto[0].Impuestos.Traslados.Traslado[0].@TasaOCuota", "obligatorio"},
		{"terceros", ing, func(c *cfdi.Comprobante) {
			concepto(c).ACuentaTerceros = &cfdi.ACuentaTerceros{RfcACuentaTerceros: "X", NombreACuentaTerceros: "A", RegimenFiscalACuentaTerceros: "601", DomicilioFiscalACuentaTerceros: "42501"}
		}, "Conceptos.Concepto[0].ACuentaTerceros.@RfcACuentaTerceros", "inválido"},
		{"pedimento", ing, func(c *cfdi.Comprobante) { concepto(c).InformacionAduanera = []cfdi.InformacionAduanera{{}} }, "Conceptos.Concepto[0].InformacionAduanera[0].@NumeroPedimento", "obligatorio"},
		{"predial", ing, func(c *cfdi.Comprobante) { concepto(c).CuentaPredial = []cfdi.CuentaPredial{{}} }, "Conceptos.Concepto[0].CuentaPredial[0].@Numero", "obligatorio"},
	})
}

func TestTotales(t *testing.T) {
	correr(t, []caso{
		{"subtotal", ing, func(c *cfdi.Comprobante) { c.SubTotal = "5000.01" }, "@SubTotal", "calculado"},
		{"subtotal decimales", ing, func(c *cfdi.Comprobante) { c.SubTotal = "5000.001" }, "@SubTotal", "decimales"},
		{"total", ing, func(c *cfdi.Comprobante) { c.Total = "5800.01" }, "@Total", "calculado"},
		{"descuento falta", ing, func(c *cfdi.Comprobante) {
			k := concepto(c)
			k.Descuento = "100.00"
			k.Impuestos.Traslados.Traslado[0].Base = "4900.00"
			k.Impuestos.Traslados.Traslado[0].Importe = "784.00"
		}, "@Descuento", "obligatorio"},
		{"descuento sin conceptos", ing, func(c *cfdi.Comprobante) { c.Descuento = "1.00" }, "@Descuento", "suma de los descuentos"},
		{"impuestos faltan", ing, func(c *cfdi.Comprobante) { c.Impuestos = nil }, "Impuestos", "obligatorio"},
		{"impuestos sobran", ing, func(c *cfdi.Comprobante) { concepto(c).ObjetoImp, concepto(c).Impuestos = "01", nil }, "Impuestos", "no debe"},
		{"traslado importe", ing, func(c *cfdi.Comprobante) { c.Impuestos.Traslados.Traslado[0].Importe = "800.01" }, "Impuestos.Traslados.Traslado[0].@Importe", "calculado"},
		{"traslado base", ing, func(c *cfdi.Comprobante) { c.Impuestos.Traslados.Traslado[0].Base = "1.00" }, "Impuestos.Traslados.Traslado[0].@Base", "calculado"},
		{"traslado ajeno", ing, func(c *cfdi.Comprobante) { c.Impuestos.Traslados.Traslado[0].TasaOCuota = "0.080000" }, "Impuestos.Traslados.Traslado[0]", "no corresponde"},
		{"traslado falta", ing, func(c *cfdi.Comprobante) { c.Impuestos.Traslados.Traslado = nil }, "Impuestos.Traslados", "falta el traslado 002 Tasa 0.160000"},
		{"total trasladados", ing, func(c *cfdi.Comprobante) { c.Impuestos.TotalImpuestosTrasladados = "801.00" }, "Impuestos.@TotalImpuestosTrasladados", "calculado"},
		{"total retenidos sobra", ing, func(c *cfdi.Comprobante) { c.Impuestos.TotalImpuestosRetenidos = "0.00" }, "Impuestos.@TotalImpuestosRetenidos", "no debe"},
		{"retencion falta", cpv, func(c *cfdi.Comprobante) { c.Impuestos.Retenciones = nil }, "Impuestos.Retenciones", "falta la retención del impuesto 002"},
		{"retencion importe", cpv, func(c *cfdi.Comprobante) { c.Impuestos.Retenciones.Retencion[0].Importe = "399.00" }, "Impuestos.Retenciones.Retencion[0].@Importe", "calculado"},
		{"retencion ajena", cpv, func(c *cfdi.Comprobante) {
			c.Impuestos.Retenciones.Retencion = append(c.Impuestos.Retenciones.Retencion, cfdi.Retencion{Impuesto: "001", Importe: "1.00"})
		}, "Impuestos.Retenciones.Retencion[1]", "no corresponde"},
	})
}

func TestDescuentoValido(t *testing.T) {
	c := vector(t, ing)
	k := concepto(c)
	k.Descuento = "100.00"
	k.Impuestos.Traslados.Traslado[0].Base = "4900.00"
	k.Impuestos.Traslados.Traslado[0].Importe = "784.00"
	c.Descuento = "100.00"
	c.Impuestos.Traslados.Traslado[0].Base = "4900.00"
	c.Impuestos.Traslados.Traslado[0].Importe = "784.00"
	c.Impuestos.TotalImpuestosTrasladados = "784.00"
	c.Total = "5684.00"
	if err := validador().Validate(context.Background(), emisor.Ingreso, c); err != nil {
		t.Fatalf("%+v", apperr.As(err).Fields)
	}
}

func TestExento(t *testing.T) {
	c := vector(t, ing)
	x := &concepto(c).Impuestos.Traslados.Traslado[0]
	x.TipoFactor, x.TasaOCuota, x.Importe = "Exento", "", ""
	c.Impuestos = &cfdi.Impuestos{Traslados: &cfdi.Traslados{Traslado: []cfdi.Traslado{{Base: "5000.00", Impuesto: "002", TipoFactor: "Exento"}}}}
	c.Total = "5000.00"
	if err := validador().Validate(context.Background(), emisor.Ingreso, c); err != nil {
		t.Fatalf("%+v", apperr.As(err).Fields)
	}
	c.Impuestos.TotalImpuestosTrasladados = "0.00"
	correrUno(t, c, emisor.Ingreso, "Impuestos.@TotalImpuestosTrasladados", "no debe")
}

func correrUno(t *testing.T, c *cfdi.Comprobante, tipo emisor.TipoDoc, path, motivo string) {
	t.Helper()
	err := validador().Validate(context.Background(), tipo, c)
	if err == nil {
		t.Fatal("se esperaba error")
	}
	for _, f := range apperr.As(err).Fields {
		if f.Path == path && strings.Contains(f.Reason, motivo) {
			return
		}
	}
	t.Fatalf("no se encontró %s %q en %+v", path, motivo, apperr.As(err).Fields)
}

func TestTipos(t *testing.T) {
	correr(t, []caso{
		{"ingreso con carta porte", ing, func(c *cfdi.Comprobante) {
			c.Complemento = &cfdi.Complemento{CartaPorte: &cfdi.CartaPorte{}}
		}, "Complemento.CartaPorte", "no corresponde"},
		{"ingreso complemento vacio", ing, func(c *cfdi.Comprobante) { c.Complemento = &cfdi.Complemento{} }, "Complemento", "vacío"},
		{"carta porte falta", cpv, func(c *cfdi.Comprobante) { c.Complemento = nil }, "Complemento.CartaPorte", "obligatorio"},
		{"carta porte con pagos", cpv, func(c *cfdi.Comprobante) { c.Complemento.Pagos = &cfdi.Pagos{} }, "Complemento.Pagos", "no corresponde"},
		{"egreso sin 01", egr, func(c *cfdi.Comprobante) { c.CfdiRelacionados[0].TipoRelacion = "03" }, "CfdiRelacionados", "TipoRelacion 01"},
		{"egreso sin relacionados", egr, func(c *cfdi.Comprobante) { c.CfdiRelacionados = nil }, "CfdiRelacionados", "TipoRelacion 01"},
	})
}

func TestTipoNoSoportado(t *testing.T) {
	err := validador().Validate(context.Background(), emisor.TipoDoc("otro"), vector(t, ing))
	if err == nil || apperr.As(err).Fields[0].Path != "tipo" {
		t.Fatalf("%v", err)
	}
}

func TestCatalogoNoCargado(t *testing.T) {
	cat := catalog.Timbrado()
	delete(cat.Entries, catalog.UsoCFDI)
	v := &Validator{Catalog: cat, Now: func() time.Time { return ahora }}
	err := v.Validate(context.Background(), emisor.Ingreso, vector(t, ing))
	if e := apperr.As(err); e.Type != apperr.Unavailable || !strings.Contains(e.Message, "c_UsoCFDI") {
		t.Fatalf("%v", err)
	}

	cat = catalog.Timbrado()
	cat.Err = errors.New("mongo caído")
	v.Catalog = cat
	if e := apperr.As(v.Validate(context.Background(), emisor.Ingreso, vector(t, ing))); e.Type != apperr.Unavailable {
		t.Fatalf("%v", e)
	}

	// Moneda sin el atributo "decimales": el catálogo está incompleto, falla cerrado.
	cat = catalog.Timbrado()
	cat.Entries[catalog.Moneda][0].Attrs = nil
	v.Catalog = cat
	if e := apperr.As(v.Validate(context.Background(), emisor.Ingreso, vector(t, ing))); e.Type != apperr.Unavailable {
		t.Fatalf("%v", e)
	}

	// c_TasaOCuota no cargado.
	cat = catalog.Timbrado()
	delete(cat.Entries, catalog.TasaOCuota)
	v.Catalog = cat
	if e := apperr.As(v.Validate(context.Background(), emisor.Ingreso, vector(t, ing))); e.Type != apperr.Unavailable {
		t.Fatalf("%v", e)
	}
	if e := apperr.As(v.Validate(context.Background(), emisor.Pago, vector(t, pag))); e.Type != apperr.Unavailable {
		t.Fatalf("%v", e)
	}
}

func TestNowPorOmision(t *testing.T) {
	v := &Validator{Catalog: catalog.Timbrado()}
	c := vector(t, ing)
	c.Fecha = time.Now().In(zonaMexico).Add(-time.Hour).Format(LayoutFecha)
	if err := v.Validate(context.Background(), emisor.Ingreso, c); err != nil {
		t.Fatalf("%+v", apperr.As(err).Fields)
	}
}
