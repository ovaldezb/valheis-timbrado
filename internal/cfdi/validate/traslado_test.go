package validate

import (
	"context"
	"testing"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/cfdi"
	"github.com/ovaldezb/valheis-timbrado/internal/emisor"
)

func relacion(tipo string) []cfdi.CfdiRelacionados {
	return []cfdi.CfdiRelacionados{{TipoRelacion: tipo,
		CfdiRelacionado: []cfdi.CfdiRelacionado{{UUID: "6F1C2B0E-3A4D-4E5F-8A9B-0C1D2E3F4A5B"}}}}
}

// estiba cambia la mercancía y el concepto a una clave que exige guías (CP177).
func estiba(c *cfdi.Comprobante) {
	concepto(c).ClaveProdServ, merc(c).BienesTransp = "24112700", "24112700"
}

func TestTraslado(t *testing.T) {
	const k = "Conceptos.Concepto[0]"
	guia := pcp + ".Mercancias.Mercancia[0].GuiasIdentificacion[0]"
	correr(t, []caso{
		{"tipo I", tra, func(c *cfdi.Comprobante) { c.TipoDeComprobante = "I" }, "@TipoDeComprobante", "no permitido"},
		{"subtotal", tra, func(c *cfdi.Comprobante) { c.SubTotal = "100" }, "@SubTotal", "no permitido"},
		{"total", tra, func(c *cfdi.Comprobante) { c.Total = "100" }, "@Total", "no permitido"},
		{"moneda", tra, func(c *cfdi.Comprobante) { c.Moneda = "MXN" }, "@Moneda", "no permitido"},
		{"tipo de cambio", tra, func(c *cfdi.Comprobante) { c.TipoCambio = "1" }, "@TipoCambio", "traslado"},
		{"forma de pago", tra, func(c *cfdi.Comprobante) { c.FormaPago = "99" }, "@FormaPago", "traslado"},
		{"metodo de pago", tra, func(c *cfdi.Comprobante) { c.MetodoPago = "PUE" }, "@MetodoPago", "traslado"},
		{"condiciones", tra, func(c *cfdi.Comprobante) { c.CondicionesDePago = "30 dias" }, "@CondicionesDePago", "traslado"},
		{"descuento", tra, func(c *cfdi.Comprobante) { c.Descuento = "0" }, "@Descuento", "traslado"},
		{"impuestos", tra, func(c *cfdi.Comprobante) { c.Impuestos = &cfdi.Impuestos{} }, "Impuestos", "traslado"},
		{"sin receptor", tra, func(c *cfdi.Comprobante) { c.Receptor = nil }, "Receptor", "obligatorio"},
		{"uso", tra, func(c *cfdi.Comprobante) { c.Receptor.UsoCFDI = "G03" }, "Receptor.@UsoCFDI", "no permitido"},
		{"otro receptor", tra, func(c *cfdi.Comprobante) { c.Receptor.Rfc = "URE180429TM6" }, "Receptor.@Rfc", "mismo RFC del emisor"},
		{"nombre del receptor", tra, func(c *cfdi.Comprobante) { c.Receptor.Nombre = "OTRO" }, "Receptor.@Nombre", "nombre del emisor"},

		{"sin conceptos", tra, func(c *cfdi.Comprobante) { c.Conceptos = nil }, "Conceptos.Concepto", "al menos un"},
		{"concepto clave", tra, func(c *cfdi.Comprobante) { concepto(c).ClaveProdServ = "99999999" }, k + ".@ClaveProdServ", "no existe"},
		{"concepto sin mercancia", tra, func(c *cfdi.Comprobante) { concepto(c).ClaveProdServ = "78101802" }, k + ".@ClaveProdServ", "BienesTransp"},
		{"concepto cantidad", tra, func(c *cfdi.Comprobante) { concepto(c).Cantidad = "0" }, k + ".@Cantidad", "mayor que cero"},
		{"concepto sin valor", tra, func(c *cfdi.Comprobante) { concepto(c).ValorUnitario = "" }, k + ".@ValorUnitario", "obligatorio"},
		{"concepto importe", tra, func(c *cfdi.Comprobante) { concepto(c).ValorUnitario = "5" }, k + ".@Importe", "límites"},
		{"concepto descuento", tra, func(c *cfdi.Comprobante) { concepto(c).Descuento = "0" }, k + ".@Descuento", "traslado"},
		{"concepto objeto", tra, func(c *cfdi.Comprobante) { concepto(c).ObjetoImp = "02" }, k + ".@ObjetoImp", "no lleva impuestos"},
		{"concepto impuestos", tra, func(c *cfdi.Comprobante) { concepto(c).Impuestos = &cfdi.ImpuestosConcepto{} }, k + ".Impuestos", "traslado"},

		{"sin carta porte", tra, func(c *cfdi.Comprobante) { c.Complemento = nil }, "Complemento.CartaPorte", "obligatorio"},
		{"con pagos", tra, func(c *cfdi.Comprobante) { c.Complemento.Pagos = &cfdi.Pagos{} }, "Complemento.Pagos", "no corresponde"},
		{"valida la carta porte", tra, func(c *cfdi.Comprobante) { cpOf(c).TotalDistRec = "1" }, pcp + ".@TotalDistRec", "calculado"},
		{"estibas sin guias", tra, estiba, pcp + ".Mercancias.Mercancia", "GuiasIdentificacion"},
		{"guia incompleta", tra, func(c *cfdi.Comprobante) {
			estiba(c)
			merc(c).GuiasIdentificacion = []cfdi.GuiasIdentificacion{{DescripGuiaIdentificacion: "Paquete", PesoGuiaIdentificacion: "1"}}
		}, guia + ".@NumeroGuiaIdentificacion", "obligatorio"},
		{"guia corta", tra, func(c *cfdi.Comprobante) {
			estiba(c)
			merc(c).GuiasIdentificacion = []cfdi.GuiasIdentificacion{{NumeroGuiaIdentificacion: "123", DescripGuiaIdentificacion: "Paquete", PesoGuiaIdentificacion: "1"}}
		}, guia + ".@NumeroGuiaIdentificacion", "10 a 30"},
		{"guia peso", tra, func(c *cfdi.Comprobante) {
			estiba(c)
			merc(c).GuiasIdentificacion = []cfdi.GuiasIdentificacion{{NumeroGuiaIdentificacion: "GUIA000001", DescripGuiaIdentificacion: "Paquete", PesoGuiaIdentificacion: "0"}}
		}, guia + ".@PesoGuiaIdentificacion", "mayor que cero"},

		{"relacion de nota de credito", tra, func(c *cfdi.Comprobante) { c.CfdiRelacionados = relacion("01") }, "CfdiRelacionados[0].@TipoRelacion", "no aplica"},
		{"relacion de factura", tra, func(c *cfdi.Comprobante) { c.CfdiRelacionados = relacion("06") }, "CfdiRelacionados[0].@TipoRelacion", "no aplica"},
	})
}

func TestTrasladoVariantesValidas(t *testing.T) {
	for n, mutar := range map[string]func(c *cfdi.Comprobante){
		"valor de la mercancia": func(c *cfdi.Comprobante) { // ValorUnitario puede ser mayor que cero; los totales siguen en 0
			concepto(c).ValorUnitario, concepto(c).Importe = "120.50", "1205.00"
		},
		"facturado previamente": func(c *cfdi.Comprobante) { c.CfdiRelacionados = relacion("05") },
		"sustitucion":           func(c *cfdi.Comprobante) { c.CfdiRelacionados = relacion("04") },
		"estibas con guias": func(c *cfdi.Comprobante) {
			estiba(c)
			merc(c).GuiasIdentificacion = []cfdi.GuiasIdentificacion{{NumeroGuiaIdentificacion: "GUIA000001",
				DescripGuiaIdentificacion: "Paquete", PesoGuiaIdentificacion: "1000.000"}}
		},
		// Con estibas o empaques el concepto resume los paquetes: la mercancía puede llevar otra clave.
		"estibas que resumen otra mercancia": func(c *cfdi.Comprobante) {
			concepto(c).ClaveProdServ = "24112700"
			merc(c).GuiasIdentificacion = []cfdi.GuiasIdentificacion{{NumeroGuiaIdentificacion: "GUIA000001",
				DescripGuiaIdentificacion: "Paquete", PesoGuiaIdentificacion: "1000.000"}}
		},
	} {
		t.Run(n, func(t *testing.T) {
			c := vector(t, tra)
			mutar(c)
			if err := validador().Validate(context.Background(), emisor.TrasladoCartaPorte, c); err != nil {
				t.Fatalf("%+v", apperr.As(err).Fields)
			}
		})
	}
}
