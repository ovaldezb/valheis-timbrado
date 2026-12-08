package validate

import (
	"regexp"

	"github.com/ovaldezb/valheis-timbrado/internal/catalog"
	"github.com/ovaldezb/valheis-timbrado/internal/cfdi"
	"github.com/ovaldezb/valheis-timbrado/internal/money"
)

// Precisión interna de las conversiones ImporteDR / EquivalenciaDR antes de comparar.
const precisionConversion = 10

var reParcialidad = regexp.MustCompile(`^[1-9][0-9]{0,2}$`)

// encabezadoPago: en el REP el comprobante va en cero, moneda XXX y sin forma ni método de pago.
func (r *run) encabezadoPago(c *cfdi.Comprobante) {
	r.igual("@SubTotal", c.SubTotal, "0")
	r.igual("@Total", c.Total, "0")
	r.igual("@Moneda", c.Moneda, "XXX")
	for _, f := range [][2]string{
		{"@FormaPago", c.FormaPago}, {"@MetodoPago", c.MetodoPago}, {"@CondicionesDePago", c.CondicionesDePago},
		{"@Descuento", c.Descuento}, {"@TipoCambio", c.TipoCambio},
	} {
		r.ausente(f[0], f[1], "comprobante de pago")
	}
	if c.Impuestos != nil {
		r.add("Impuestos", "no debe registrarse en el comprobante de pago", "")
	}
	if c.Receptor != nil {
		r.igual("Receptor.@UsoCFDI", c.Receptor.UsoCFDI, "CP01")
	}
}

// conceptosPago: un solo concepto con los valores fijos del Anexo 20 para el REP.
func (r *run) conceptosPago(c *cfdi.Comprobante) {
	if c.Conceptos == nil || len(c.Conceptos.Concepto) != 1 {
		r.add("Conceptos.Concepto", "el comprobante de pago lleva exactamente un concepto", "")
		return
	}
	const p = "Conceptos.Concepto[0]"
	k := c.Conceptos.Concepto[0]
	r.igual(p+".@ClaveProdServ", k.ClaveProdServ, "84111506")
	r.igual(p+".@Cantidad", k.Cantidad, "1")
	r.igual(p+".@ClaveUnidad", k.ClaveUnidad, "ACT")
	r.igual(p+".@Descripcion", k.Descripcion, "Pago")
	r.igual(p+".@ValorUnitario", k.ValorUnitario, "0")
	r.igual(p+".@Importe", k.Importe, "0")
	r.igual(p+".@ObjetoImp", k.ObjetoImp, "01")
	r.ausente(p+".@NoIdentificacion", k.NoIdentificacion, "comprobante de pago")
	r.ausente(p+".@Unidad", k.Unidad, "comprobante de pago")
	r.ausente(p+".@Descuento", k.Descuento, "comprobante de pago")
	if k.Impuestos != nil {
		r.add(p+".Impuestos", "no debe registrarse en el comprobante de pago", "")
	}
}

// acumPago acumula, por pago, los impuestos de sus documentos convertidos a la moneda del pago.
type acumPago struct {
	traslados   map[string]*grupo
	retenciones map[string]*grupo
	docs        int
	invalido    bool
}

// totalesMXN acumula los Totales del complemento en pesos.
type totalesMXN struct {
	monto, retIVA, retISR, retIEPS    money.Decimal
	base16, imp16, base8, imp8, base0 money.Decimal
	imp0, baseExento                  money.Decimal
	hay                               map[string]bool
	pagos                             int
	invalido                          bool
}

func (r *run) pagos(c *cfdi.Comprobante) {
	if c.Complemento == nil || c.Complemento.Pagos == nil {
		return
	}
	pg := c.Complemento.Pagos
	const p = "Complemento.Pagos"
	r.igual(p+".@Version", pg.Version, "2.0")
	if len(pg.Pago) == 0 {
		r.add(p+".Pago", "debe haber al menos un pago", "")
		return
	}
	tot := &totalesMXN{hay: map[string]bool{}, pagos: len(pg.Pago)}
	for _, x := range []*money.Decimal{&tot.monto, &tot.retIVA, &tot.retISR, &tot.retIEPS, &tot.base16,
		&tot.imp16, &tot.base8, &tot.imp8, &tot.base0, &tot.imp0, &tot.baseExento} {
		*x = cero
	}
	for i := range pg.Pago {
		r.pago(at(p+".Pago", i), &pg.Pago[i], tot)
	}
	if pg.Totales == nil {
		r.add(p+".Totales", "obligatorio", "")
		return
	}
	if tot.invalido || r.fatal != nil {
		return
	}
	r.totalesPagos(p+".Totales", pg.Totales, tot)
}

func (r *run) pago(p string, x *cfdi.Pago, tot *totalesMXN) {
	r.fecha(p+".@FechaPago", x.FechaPago)
	if _, ok := r.claveReq(p+".@FormaDePagoP", catalog.FormaPago, x.FormaDePagoP); ok && x.FormaDePagoP == "99" {
		r.add(p+".@FormaDePagoP", "el pago no puede tener forma 99 (Por definir)", "")
	}
	if x.MonedaP == "XXX" {
		r.add(p+".@MonedaP", "el pago no puede ser en moneda XXX", "")
		tot.invalido = true
		return
	}
	dmP, okM := r.decimalesMoneda(p+".@MonedaP", x.MonedaP)
	tc := money.FromInt(1)
	okTC := true
	if x.MonedaP == "MXN" {
		if x.TipoCambioP != "" && x.TipoCambioP != "1" {
			r.add(p+".@TipoCambioP", "con MonedaP MXN debe ser 1", "1")
		}
	} else if r.req(p+".@TipoCambioP", x.TipoCambioP) {
		tc, okTC = r.positivo(p+".@TipoCambioP", x.TipoCambioP)
		okTC = okTC && r.maxDec(p+".@TipoCambioP", tc, 6)
	} else {
		okTC = false
	}
	r.req(p+".@Monto", x.Monto)
	monto, okMonto := r.positivo(p+".@Monto", x.Monto)
	if okMonto && okM {
		okMonto = r.maxDec(p+".@Monto", monto, dmP)
	}
	if !okM || !okTC || !okMonto {
		tot.invalido = true
		return
	}
	tot.monto = tot.monto.Add(monto.Mul(tc))

	if len(x.DoctoRelacionado) == 0 {
		r.add(p+".DoctoRelacionado", "debe haber al menos un documento relacionado", "")
	}
	ac := &acumPago{traslados: map[string]*grupo{}, retenciones: map[string]*grupo{}}
	pagado := cero
	for j := range x.DoctoRelacionado {
		if v, ok := r.docto(at(p+".DoctoRelacionado", j), &x.DoctoRelacionado[j], x.MonedaP, ac); ok {
			pagado = pagado.Add(v)
		}
	}
	if !ac.invalido && pagado.Round(dmP).Cmp(monto) > 0 {
		r.add(p+".@Monto", "es menor que la suma de ImpPagado de los documentos (convertida a MonedaP)",
			pagado.Round(dmP).String())
	}
	if ac.invalido {
		tot.invalido = true
		return
	}
	r.impuestosP(p, x.ImpuestosP, ac, dmP, tc, tot)
}

// docto valida un documento relacionado y devuelve ImpPagado convertido a la moneda del pago.
func (r *run) docto(p string, d *cfdi.DoctoRelacionado, monedaP string, ac *acumPago) (money.Decimal, bool) {
	ac.docs++
	r.uuid(p+".@IdDocumento", d.IdDocumento)
	dmDR, okM := r.decimalesMoneda(p+".@MonedaDR", d.MonedaDR)
	if d.MonedaDR == "XXX" {
		r.add(p+".@MonedaDR", "el documento no puede ser en moneda XXX", "")
		okM = false
	}
	eq, okEq := money.FromInt(1), true
	if d.MonedaDR == monedaP {
		if d.EquivalenciaDR != "" && d.EquivalenciaDR != "1" {
			r.add(p+".@EquivalenciaDR", "con la misma moneda del pago debe ser 1", "1")
		}
	} else if r.req(p+".@EquivalenciaDR", d.EquivalenciaDR) {
		eq, okEq = r.positivo(p+".@EquivalenciaDR", d.EquivalenciaDR)
		okEq = okEq && r.maxDec(p+".@EquivalenciaDR", eq, 10)
	} else {
		okEq = false
	}
	if r.req(p+".@NumParcialidad", d.NumParcialidad) && !reParcialidad.MatchString(d.NumParcialidad) {
		r.add(p+".@NumParcialidad", "debe ser un entero entre 1 y 999", "")
	}
	r.req(p+".@ImpSaldoAnt", d.ImpSaldoAnt)
	r.req(p+".@ImpPagado", d.ImpPagado)
	r.req(p+".@ImpSaldoInsoluto", d.ImpSaldoInsoluto)
	ant, ok1 := r.positivo(p+".@ImpSaldoAnt", d.ImpSaldoAnt)
	pag, ok2 := r.positivo(p+".@ImpPagado", d.ImpPagado)
	ins, ok3 := r.dec(p+".@ImpSaldoInsoluto", d.ImpSaldoInsoluto)
	if okM {
		ok1 = ok1 && r.maxDec(p+".@ImpSaldoAnt", ant, dmDR)
		ok2 = ok2 && r.maxDec(p+".@ImpPagado", pag, dmDR)
		ok3 = ok3 && r.maxDec(p+".@ImpSaldoInsoluto", ins, dmDR)
	}
	if ok1 && ok2 && ok3 {
		r.mismo(p+".@ImpSaldoInsoluto", ins, ant.Sub(pag))
		if pag.Cmp(ant) > 0 {
			r.add(p+".@ImpPagado", "no puede ser mayor que ImpSaldoAnt", "")
		}
	}

	r.claveReq(p+".@ObjetoImpDR", catalog.ObjetoImp, d.ObjetoImpDR)
	switch {
	case d.ObjetoImpDR == "02" && d.ImpuestosDR == nil:
		r.add(p+".ImpuestosDR", "obligatorio con ObjetoImpDR 02", "")
	case d.ObjetoImpDR != "02" && d.ImpuestosDR != nil:
		r.add(p+".ImpuestosDR", "solo se registra con ObjetoImpDR 02", "")
	}
	if !okEq || !ok2 {
		ac.invalido = true
		return cero, false
	}
	if d.ImpuestosDR != nil {
		r.impuestosDR(p+".ImpuestosDR", d.ImpuestosDR, eq, ac)
	}
	return pag.Quo(eq, precisionConversion), true
}

func (r *run) impuestosDR(p string, im *cfdi.ImpuestosDR, eq money.Decimal, ac *acumPago) {
	if im.TrasladosDR == nil && im.RetencionesDR == nil {
		r.add(p, "debe tener traslados o retenciones", "")
	}
	if im.RetencionesDR != nil {
		for i, x := range im.RetencionesDR.RetencionDR {
			r.impuestoDR(at(p+".RetencionesDR.RetencionDR", i), x, true, eq, ac)
		}
	}
	if im.TrasladosDR != nil {
		for i, x := range im.TrasladosDR.TrasladoDR {
			r.impuestoDR(at(p+".TrasladosDR.TrasladoDR", i), x, false, eq, ac)
		}
	}
}

func (r *run) impuestoDR(p string, x cfdi.ImpuestoDR, retencion bool, eq money.Decimal, ac *acumPago) {
	r.claveReq(p+".@ImpuestoDR", catalog.Impuesto, x.ImpuestoDR)
	r.claveReq(p+".@TipoFactorDR", catalog.TipoFactor, x.TipoFactorDR)
	r.req(p+".@BaseDR", x.BaseDR)
	base, okB := r.positivo(p+".@BaseDR", x.BaseDR)
	okB = okB && r.maxDec(p+".@BaseDR", base, decConcepto)
	if !okB {
		ac.invalido = true
		return
	}
	if x.TipoFactorDR == "Exento" {
		if retencion {
			r.add(p+".@TipoFactorDR", "una retención no puede ser Exento", "")
		}
		r.ausente(p+".@TasaOCuotaDR", x.TasaOCuotaDR, "TipoFactorDR Exento")
		r.ausente(p+".@ImporteDR", x.ImporteDR, "TipoFactorDR Exento")
		g := grupoDe(ac.traslados, grupo{impuesto: x.ImpuestoDR, factor: "Exento"})
		g.base, g.hayBase = g.base.Add(base.Quo(eq, precisionConversion)), true
		return
	}
	r.req(p+".@TasaOCuotaDR", x.TasaOCuotaDR)
	r.req(p+".@ImporteDR", x.ImporteDR)
	tasa, okT := r.dec(p+".@TasaOCuotaDR", x.TasaOCuotaDR)
	if okT && x.ImpuestoDR != "" && x.TipoFactorDR != "" {
		valida, err := catalog.TasaValida(r.ctx, r.cat, x.ImpuestoDR, x.TipoFactorDR, retencion, tasa)
		if err != nil {
			r.fatal = err
			return
		}
		if !valida {
			r.add(p+".@TasaOCuotaDR", "no existe en c_TasaOCuota para el impuesto y tipo de factor", "")
			okT = false
		}
	}
	imp, okI := r.dec(p+".@ImporteDR", x.ImporteDR)
	okI = okI && r.maxDec(p+".@ImporteDR", imp, decConcepto)
	if !okT || !okI {
		ac.invalido = true
		return
	}
	inf, sup := LimitesImpuesto(base, tasa, imp.Scale())
	if !Dentro(imp, inf, sup) {
		r.add(p+".@ImporteDR", "fuera de los límites de BaseDR × TasaOCuotaDR", base.Mul(tasa).Round(imp.Scale()).String())
	}
	if retencion {
		g := grupoDe(ac.retenciones, grupo{impuesto: x.ImpuestoDR})
		g.importe = g.importe.Add(imp.Quo(eq, precisionConversion))
		return
	}
	g := grupoDe(ac.traslados, grupo{impuesto: x.ImpuestoDR, factor: x.TipoFactorDR, tasa: tasa.Round(6).String()})
	g.base, g.hayBase = g.base.Add(base.Quo(eq, precisionConversion)), true
	g.importe = g.importe.Add(imp.Quo(eq, precisionConversion))
}

func grupoDe(m map[string]*grupo, g grupo) *grupo {
	return (&totales{}).grupo(m, g)
}

// cerca compara con tolerancia: las conversiones entre monedas y los redondeos por documento
// pueden diferir en una unidad del último decimal por documento.
func (r *run) cerca(path string, got, want, tol money.Decimal) {
	if got.Sub(want).Abs().Cmp(tol) > 0 {
		r.add(path, "no coincide con la suma de los documentos relacionados", want.String())
	}
}

func unidad(dec int32, n int) money.Decimal {
	return money.FromInt(int64(n)).Quo(pow10(dec), dec)
}

// impuestosP compara los impuestos del pago con la suma de los de sus documentos y acumula los
// Totales en pesos.
func (r *run) impuestosP(p string, im *cfdi.ImpuestosP, ac *acumPago, dmP int32, tc money.Decimal, tot *totalesMXN) {
	q := p + ".ImpuestosP"
	if len(ac.traslados) == 0 && len(ac.retenciones) == 0 {
		if im != nil {
			r.add(q, "no debe registrarse: ningún documento tiene impuestos", "")
		}
		return
	}
	if im == nil {
		r.add(q, "obligatorio: hay documentos con impuestos", "")
		return
	}
	tol := unidad(dmP, ac.docs)
	vistos := map[string]bool{}
	if im.TrasladosP != nil {
		for i, x := range im.TrasladosP.TrasladoP {
			qi := at(q+".TrasladosP.TrasladoP", i)
			k := grupo{impuesto: x.ImpuestoP, factor: x.TipoFactorP}
			if x.TipoFactorP != "Exento" {
				if t, err := money.Parse(x.TasaOCuotaP); err == nil {
					k.tasa = t.Round(6).String()
				}
			}
			g, ok := ac.traslados[k.llave()]
			if !ok || vistos[k.llave()] {
				r.add(qi, "no corresponde a los traslados de los documentos (o está repetido)", "")
				continue
			}
			vistos[k.llave()] = true
			base, okB := r.dec(qi+".@BaseP", x.BaseP)
			if okB {
				r.cerca(qi+".@BaseP", base, g.base.Round(dmP), tol)
			} else if x.BaseP == "" {
				r.add(qi+".@BaseP", "obligatorio", "")
			}
			if x.TipoFactorP == "Exento" {
				r.ausente(qi+".@TasaOCuotaP", x.TasaOCuotaP, "TipoFactorP Exento")
				r.ausente(qi+".@ImporteP", x.ImporteP, "TipoFactorP Exento")
				if okB && x.ImpuestoP == "002" {
					tot.baseExento = tot.baseExento.Add(base.Mul(tc))
					tot.hay["exento"] = true
				}
				continue
			}
			imp, okI := cero, false
			if r.req(qi+".@ImporteP", x.ImporteP) {
				if imp, okI = r.dec(qi+".@ImporteP", x.ImporteP); okI {
					r.cerca(qi+".@ImporteP", imp, g.importe.Round(dmP), tol)
				}
			}
			if okB && okI && x.ImpuestoP == "002" && x.TipoFactorP == "Tasa" {
				switch k.tasa {
				case "0.160000":
					tot.base16, tot.imp16 = tot.base16.Add(base.Mul(tc)), tot.imp16.Add(imp.Mul(tc))
					tot.hay["iva16"] = true
				case "0.080000":
					tot.base8, tot.imp8 = tot.base8.Add(base.Mul(tc)), tot.imp8.Add(imp.Mul(tc))
					tot.hay["iva8"] = true
				case "0.000000":
					tot.base0, tot.imp0 = tot.base0.Add(base.Mul(tc)), tot.imp0.Add(imp.Mul(tc))
					tot.hay["iva0"] = true
				}
			}
		}
	}
	for _, g := range ordenados(ac.traslados) {
		if !vistos[g.llave()] {
			r.add(q+".TrasladosP", "falta el traslado "+g.impuesto+" "+g.factor+" "+g.tasa, "")
		}
	}
	vistosR := map[string]bool{}
	if im.RetencionesP != nil {
		for i, x := range im.RetencionesP.RetencionP {
			qi := at(q+".RetencionesP.RetencionP", i)
			k := grupo{impuesto: x.ImpuestoP}.llave()
			g, ok := ac.retenciones[k]
			if !ok || vistosR[k] {
				r.add(qi, "no corresponde a las retenciones de los documentos (o está repetida)", "")
				continue
			}
			vistosR[k] = true
			if !r.req(qi+".@ImporteP", x.ImporteP) {
				continue
			}
			imp, ok := r.dec(qi+".@ImporteP", x.ImporteP)
			if !ok {
				continue
			}
			r.cerca(qi+".@ImporteP", imp, g.importe.Round(dmP), tol)
			v := imp.Mul(tc)
			switch x.ImpuestoP {
			case "002":
				tot.retIVA, tot.hay["retIVA"] = tot.retIVA.Add(v), true
			case "001":
				tot.retISR, tot.hay["retISR"] = tot.retISR.Add(v), true
			case "003":
				tot.retIEPS, tot.hay["retIEPS"] = tot.retIEPS.Add(v), true
			}
		}
	}
	for _, g := range ordenados(ac.retenciones) {
		if !vistosR[g.llave()] {
			r.add(q+".RetencionesP", "falta la retención del impuesto "+g.impuesto, "")
		}
	}
}

// totalesPagos compara los Totales (en pesos, 2 decimales) con lo acumulado de los pagos.
func (r *run) totalesPagos(p string, t *cfdi.Totales, tot *totalesMXN) {
	tol := unidad(2, tot.pagos)
	campos := []struct {
		attr, v string
		hay     bool
		want    money.Decimal
	}{
		{"@MontoTotalPagos", t.MontoTotalPagos, true, tot.monto},
		{"@TotalRetencionesIVA", t.TotalRetencionesIVA, tot.hay["retIVA"], tot.retIVA},
		{"@TotalRetencionesISR", t.TotalRetencionesISR, tot.hay["retISR"], tot.retISR},
		{"@TotalRetencionesIEPS", t.TotalRetencionesIEPS, tot.hay["retIEPS"], tot.retIEPS},
		{"@TotalTrasladosBaseIVA16", t.TotalTrasladosBaseIVA16, tot.hay["iva16"], tot.base16},
		{"@TotalTrasladosImpuestoIVA16", t.TotalTrasladosImpuestoIVA16, tot.hay["iva16"], tot.imp16},
		{"@TotalTrasladosBaseIVA8", t.TotalTrasladosBaseIVA8, tot.hay["iva8"], tot.base8},
		{"@TotalTrasladosImpuestoIVA8", t.TotalTrasladosImpuestoIVA8, tot.hay["iva8"], tot.imp8},
		{"@TotalTrasladosBaseIVA0", t.TotalTrasladosBaseIVA0, tot.hay["iva0"], tot.base0},
		{"@TotalTrasladosImpuestoIVA0", t.TotalTrasladosImpuestoIVA0, tot.hay["iva0"], tot.imp0},
		{"@TotalTrasladosBaseIVAExento", t.TotalTrasladosBaseIVAExento, tot.hay["exento"], tot.baseExento},
	}
	for _, c := range campos {
		path := p + "." + c.attr
		if !c.hay {
			r.ausente(path, c.v, "no hay pagos con ese impuesto")
			continue
		}
		if !r.req(path, c.v) {
			continue
		}
		if d, ok := r.dec(path, c.v); ok && r.maxDec(path, d, 2) {
			r.cerca(path, d, c.want.Round(2), tol)
		}
	}
}
