package validate

import (
	"context"
	"testing"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/cfdi"
	"github.com/ovaldezb/valheis-timbrado/internal/emisor"
)

func pgOf(c *cfdi.Comprobante) *cfdi.Pagos           { return c.Complemento.Pagos }
func pago0(c *cfdi.Comprobante) *cfdi.Pago           { return &pgOf(c).Pago[0] }
func dr0(c *cfdi.Comprobante) *cfdi.DoctoRelacionado { return &pago0(c).DoctoRelacionado[0] }

const pp = "Complemento.Pagos"
const pp0 = pp + ".Pago[0]"
const pdr = pp0 + ".DoctoRelacionado[0]"

func TestPagosEncabezado(t *testing.T) {
	correr(t, []caso{
		{"subtotal", pag, func(c *cfdi.Comprobante) { c.SubTotal = "1" }, "@SubTotal", "no permitido"},
		{"moneda", pag, func(c *cfdi.Comprobante) { c.Moneda = "MXN" }, "@Moneda", "no permitido"},
		{"forma pago", pag, func(c *cfdi.Comprobante) { c.FormaPago = "03" }, "@FormaPago", "comprobante de pago"},
		{"impuestos", pag, func(c *cfdi.Comprobante) { c.Impuestos = &cfdi.Impuestos{} }, "Impuestos", "no debe"},
		{"uso", pag, func(c *cfdi.Comprobante) { c.Receptor.UsoCFDI = "G03" }, "Receptor.@UsoCFDI", "no permitido"},
		{"dos conceptos", pag, func(c *cfdi.Comprobante) {
			c.Conceptos.Concepto = append(c.Conceptos.Concepto, c.Conceptos.Concepto[0])
		}, "Conceptos.Concepto", "exactamente un concepto"},
		{"concepto clave", pag, func(c *cfdi.Comprobante) { concepto(c).ClaveProdServ = "01010101" }, "Conceptos.Concepto[0].@ClaveProdServ", "no permitido"},
		{"concepto unidad", pag, func(c *cfdi.Comprobante) { concepto(c).Unidad = "Pieza" }, "Conceptos.Concepto[0].@Unidad", "comprobante de pago"},
		{"concepto impuestos", pag, func(c *cfdi.Comprobante) { concepto(c).Impuestos = &cfdi.ImpuestosConcepto{} }, "Conceptos.Concepto[0].Impuestos", "no debe"},
		{"sin pagos", pag, func(c *cfdi.Comprobante) { c.Complemento = nil }, "Complemento.Pagos", "obligatorio"},
		{"pago con carta porte", pag, func(c *cfdi.Comprobante) { c.Complemento.CartaPorte = &cfdi.CartaPorte{} }, "Complemento.CartaPorte", "no corresponde"},
	})
}

func TestPagos(t *testing.T) {
	correr(t, []caso{
		{"version", pag, func(c *cfdi.Comprobante) { pgOf(c).Version = "1.0" }, pp + ".@Version", "no permitido"},
		{"sin pago", pag, func(c *cfdi.Comprobante) { pgOf(c).Pago = nil }, pp + ".Pago", "al menos"},
		{"sin totales", pag, func(c *cfdi.Comprobante) { pgOf(c).Totales = nil }, pp + ".Totales", "obligatorio"},
		{"fecha pago", pag, func(c *cfdi.Comprobante) { pago0(c).FechaPago = "ayer" }, pp0 + ".@FechaPago", "formato"},
		{"forma 99", pag, func(c *cfdi.Comprobante) { pago0(c).FormaDePagoP = "99" }, pp0 + ".@FormaDePagoP", "99"},
		{"moneda xxx", pag, func(c *cfdi.Comprobante) { pago0(c).MonedaP = "XXX" }, pp0 + ".@MonedaP", "XXX"},
		{"tc mxn", pag, func(c *cfdi.Comprobante) { pago0(c).TipoCambioP = "2" }, pp0 + ".@TipoCambioP", "MXN"},
		{"tc usd falta", pag, func(c *cfdi.Comprobante) { pago0(c).MonedaP, pago0(c).TipoCambioP = "USD", "" }, pp0 + ".@TipoCambioP", "obligatorio"},
		{"monto decimales", pag, func(c *cfdi.Comprobante) { pago0(c).Monto = "11200.001" }, pp0 + ".@Monto", "decimales"},
		{"monto menor", pag, func(c *cfdi.Comprobante) { pago0(c).Monto = "11000.00" }, pp0 + ".@Monto", "menor que la suma"},
		{"sin documentos", pag, func(c *cfdi.Comprobante) { pago0(c).DoctoRelacionado = nil }, pp0 + ".DoctoRelacionado", "al menos"},
		{"uuid", pag, func(c *cfdi.Comprobante) { dr0(c).IdDocumento = "x" }, pdr + ".@IdDocumento", "inválido"},
		{"moneda dr xxx", pag, func(c *cfdi.Comprobante) { dr0(c).MonedaDR = "XXX" }, pdr + ".@MonedaDR", "XXX"},
		{"equivalencia misma moneda", pag, func(c *cfdi.Comprobante) { dr0(c).EquivalenciaDR = "2" }, pdr + ".@EquivalenciaDR", "debe ser 1"},
		{"equivalencia falta", pag, func(c *cfdi.Comprobante) { dr0(c).MonedaDR, dr0(c).EquivalenciaDR = "USD", "" }, pdr + ".@EquivalenciaDR", "obligatorio"},
		{"parcialidad", pag, func(c *cfdi.Comprobante) { dr0(c).NumParcialidad = "0" }, pdr + ".@NumParcialidad", "entero"},
		{"insoluto", pag, func(c *cfdi.Comprobante) { dr0(c).ImpSaldoInsoluto = "1.00" }, pdr + ".@ImpSaldoInsoluto", "calculado"},
		{"pagado mayor", pag, func(c *cfdi.Comprobante) {
			dr0(c).ImpSaldoAnt, dr0(c).ImpSaldoInsoluto = "100.00", "0.00"
		}, pdr + ".@ImpPagado", "mayor que ImpSaldoAnt"},
		{"objeto 02 sin impuestos", pag, func(c *cfdi.Comprobante) { dr0(c).ImpuestosDR = nil }, pdr + ".ImpuestosDR", "obligatorio"},
		{"objeto 01 con impuestos", pag, func(c *cfdi.Comprobante) { dr0(c).ObjetoImpDR = "01" }, pdr + ".ImpuestosDR", "solo se registra"},
		{"impuestos dr vacios", pag, func(c *cfdi.Comprobante) { dr0(c).ImpuestosDR = &cfdi.ImpuestosDR{} }, pdr + ".ImpuestosDR", "traslados o retenciones"},
		{"importe dr", pag, func(c *cfdi.Comprobante) {
			dr0(c).ImpuestosDR.TrasladosDR.TrasladoDR[0].ImporteDR = "1700.00"
		}, pdr + ".ImpuestosDR.TrasladosDR.TrasladoDR[0].@ImporteDR", "límites"},
		{"tasa dr", pag, func(c *cfdi.Comprobante) {
			dr0(c).ImpuestosDR.TrasladosDR.TrasladoDR[0].TasaOCuotaDR = "0.150000"
		}, pdr + ".ImpuestosDR.TrasladosDR.TrasladoDR[0].@TasaOCuotaDR", "c_TasaOCuota"},
		{"base dr", pag, func(c *cfdi.Comprobante) {
			dr0(c).ImpuestosDR.TrasladosDR.TrasladoDR[0].BaseDR = "0"
		}, pdr + ".ImpuestosDR.TrasladosDR.TrasladoDR[0].@BaseDR", "mayor que cero"},
		{"retencion dr exenta", pag, func(c *cfdi.Comprobante) {
			x := &dr0(c).ImpuestosDR.RetencionesDR.RetencionDR[0]
			x.TipoFactorDR, x.TasaOCuotaDR, x.ImporteDR = "Exento", "", ""
		}, pdr + ".ImpuestosDR.RetencionesDR.RetencionDR[0].@TipoFactorDR", "no puede ser Exento"},
		{"impuestos p faltan", pag, func(c *cfdi.Comprobante) { pago0(c).ImpuestosP = nil }, pp0 + ".ImpuestosP", "obligatorio"},
		{"impuestos p sobran", pag, func(c *cfdi.Comprobante) {
			dr0(c).ObjetoImpDR, dr0(c).ImpuestosDR = "01", nil
			pgOf(c).Totales = &cfdi.Totales{MontoTotalPagos: "11200.00"}
		}, pp0 + ".ImpuestosP", "no debe"},
		{"traslado p importe", pag, func(c *cfdi.Comprobante) {
			pago0(c).ImpuestosP.TrasladosP.TrasladoP[0].ImporteP = "1600.02"
		}, pp0 + ".ImpuestosP.TrasladosP.TrasladoP[0].@ImporteP", "suma de los documentos"},
		{"traslado p base", pag, func(c *cfdi.Comprobante) {
			pago0(c).ImpuestosP.TrasladosP.TrasladoP[0].BaseP = "9000.00"
		}, pp0 + ".ImpuestosP.TrasladosP.TrasladoP[0].@BaseP", "suma de los documentos"},
		{"traslado p ajeno", pag, func(c *cfdi.Comprobante) {
			pago0(c).ImpuestosP.TrasladosP.TrasladoP[0].TasaOCuotaP = "0.080000"
		}, pp0 + ".ImpuestosP.TrasladosP.TrasladoP[0]", "no corresponde"},
		{"traslado p falta", pag, func(c *cfdi.Comprobante) { pago0(c).ImpuestosP.TrasladosP = nil }, pp0 + ".ImpuestosP.TrasladosP", "falta el traslado"},
		{"retencion p importe", pag, func(c *cfdi.Comprobante) {
			pago0(c).ImpuestosP.RetencionesP.RetencionP[0].ImporteP = "300.00"
		}, pp0 + ".ImpuestosP.RetencionesP.RetencionP[0].@ImporteP", "suma de los documentos"},
		{"retencion p falta", pag, func(c *cfdi.Comprobante) { pago0(c).ImpuestosP.RetencionesP = nil }, pp0 + ".ImpuestosP.RetencionesP", "falta la retención"},
		{"retencion p ajena", pag, func(c *cfdi.Comprobante) {
			pago0(c).ImpuestosP.RetencionesP.RetencionP[0].ImpuestoP = "001"
		}, pp0 + ".ImpuestosP.RetencionesP.RetencionP[0]", "no corresponde"},
		{"total monto", pag, func(c *cfdi.Comprobante) { pgOf(c).Totales.MontoTotalPagos = "11300.00" }, pp + ".Totales.@MontoTotalPagos", "suma"},
		{"total iva16", pag, func(c *cfdi.Comprobante) { pgOf(c).Totales.TotalTrasladosImpuestoIVA16 = "1500.00" }, pp + ".Totales.@TotalTrasladosImpuestoIVA16", "suma"},
		{"total iva16 falta", pag, func(c *cfdi.Comprobante) { pgOf(c).Totales.TotalTrasladosBaseIVA16 = "" }, pp + ".Totales.@TotalTrasladosBaseIVA16", "obligatorio"},
		{"total iva8 sobra", pag, func(c *cfdi.Comprobante) { pgOf(c).Totales.TotalTrasladosBaseIVA8 = "1.00" }, pp + ".Totales.@TotalTrasladosBaseIVA8", "no debe"},
		{"total ret decimales", pag, func(c *cfdi.Comprobante) { pgOf(c).Totales.TotalRetencionesIVA = "400.001" }, pp + ".Totales.@TotalRetencionesIVA", "decimales"},
	})
}

// TestPagoEnDolares: factura en USD pagada en MXN. Equivalencia 0.05 (1 USD = 20 MXN):
// ImpPagado 560.00 USD / 0.05 = 11200.00 MXN.
func TestPagoEnDolares(t *testing.T) {
	c := vector(t, pag)
	d := dr0(c)
	d.MonedaDR, d.EquivalenciaDR = "USD", "0.05"
	d.ImpSaldoAnt, d.ImpPagado, d.ImpSaldoInsoluto = "560.00", "560.00", "0.00"
	d.ImpuestosDR.TrasladosDR.TrasladoDR[0].BaseDR = "500.00"
	d.ImpuestosDR.TrasladosDR.TrasladoDR[0].ImporteDR = "80.00"
	d.ImpuestosDR.RetencionesDR.RetencionDR[0].BaseDR = "500.00"
	d.ImpuestosDR.RetencionesDR.RetencionDR[0].ImporteDR = "20.00"
	if err := validador().Validate(context.Background(), emisor.Pago, c); err != nil {
		t.Fatalf("%+v", apperr.As(err).Fields)
	}

	// Pago en USD con tipo de cambio 20: los Totales van en pesos.
	c = vector(t, pag)
	p := pago0(c)
	p.MonedaP, p.TipoCambioP, p.Monto = "USD", "20", "560.00"
	d = dr0(c)
	d.MonedaDR, d.EquivalenciaDR = "USD", ""
	d.ImpSaldoAnt, d.ImpPagado, d.ImpSaldoInsoluto = "560.00", "560.00", "0.00"
	d.ImpuestosDR.TrasladosDR.TrasladoDR[0].BaseDR, d.ImpuestosDR.TrasladosDR.TrasladoDR[0].ImporteDR = "500.00", "80.00"
	d.ImpuestosDR.RetencionesDR.RetencionDR[0].BaseDR, d.ImpuestosDR.RetencionesDR.RetencionDR[0].ImporteDR = "500.00", "20.00"
	p.ImpuestosP.TrasladosP.TrasladoP[0].BaseP, p.ImpuestosP.TrasladosP.TrasladoP[0].ImporteP = "500.00", "80.00"
	p.ImpuestosP.RetencionesP.RetencionP[0].ImporteP = "20.00"
	if err := validador().Validate(context.Background(), emisor.Pago, c); err != nil {
		t.Fatalf("%+v", apperr.As(err).Fields)
	}
}

func TestPagoExentoYOtrasTasas(t *testing.T) {
	c := vector(t, pag)
	d := dr0(c)
	d.ImpuestosDR = &cfdi.ImpuestosDR{TrasladosDR: &cfdi.TrasladosDR{TrasladoDR: []cfdi.ImpuestoDR{
		{BaseDR: "5000.00", ImpuestoDR: "002", TipoFactorDR: "Exento"},
		{BaseDR: "3000.00", ImpuestoDR: "002", TipoFactorDR: "Tasa", TasaOCuotaDR: "0.080000", ImporteDR: "240.00"},
		{BaseDR: "2960.00", ImpuestoDR: "002", TipoFactorDR: "Tasa", TasaOCuotaDR: "0.000000", ImporteDR: "0.00"},
	}}}
	pago0(c).ImpuestosP = &cfdi.ImpuestosP{TrasladosP: &cfdi.TrasladosP{TrasladoP: []cfdi.TrasladoP{
		{BaseP: "5000.00", ImpuestoP: "002", TipoFactorP: "Exento"},
		{BaseP: "3000.00", ImpuestoP: "002", TipoFactorP: "Tasa", TasaOCuotaP: "0.080000", ImporteP: "240.00"},
		{BaseP: "2960.00", ImpuestoP: "002", TipoFactorP: "Tasa", TasaOCuotaP: "0.000000", ImporteP: "0.00"},
	}}}
	pgOf(c).Totales = &cfdi.Totales{
		MontoTotalPagos: "11200.00", TotalTrasladosBaseIVAExento: "5000.00",
		TotalTrasladosBaseIVA8: "3000.00", TotalTrasladosImpuestoIVA8: "240.00",
		TotalTrasladosBaseIVA0: "2960.00", TotalTrasladosImpuestoIVA0: "0.00",
	}
	if err := validador().Validate(context.Background(), emisor.Pago, c); err != nil {
		t.Fatalf("%+v", apperr.As(err).Fields)
	}
	pago0(c).ImpuestosP.TrasladosP.TrasladoP[0].ImporteP = "1.00"
	correrUno(t, c, emisor.Pago, pp0+".ImpuestosP.TrasladosP.TrasladoP[0].@ImporteP", "Exento")
}
