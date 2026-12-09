package validate

import (
	"sort"

	"github.com/ovaldezb/valheis-timbrado/internal/catalog"
	"github.com/ovaldezb/valheis-timbrado/internal/cfdi"
	"github.com/ovaldezb/valheis-timbrado/internal/money"
)

// Decimales máximos de los importes por concepto (Anexo 20).
const decConcepto = 6

var cero = money.FromInt(0)

// grupo acumula un traslado o retención del comprobante.
type grupo struct {
	impuesto, factor, tasa string // tasa normalizada a 6 decimales; vacía si Exento
	base, importe          money.Decimal
	hayBase                bool
}

func (g grupo) llave() string { return g.impuesto + "|" + g.factor + "|" + g.tasa }

// totales es lo que se calcula a partir de los conceptos.
type totales struct {
	subtotal, descuento money.Decimal
	hayDescuento        bool
	traslados           map[string]*grupo
	retenciones         map[string]*grupo // por impuesto
	invalido            bool              // algún concepto no se pudo interpretar: no se comparan totales
}

func (r *run) conceptosYTotales(c *cfdi.Comprobante) {
	if c.Conceptos == nil || len(c.Conceptos.Concepto) == 0 {
		r.add("Conceptos.Concepto", "debe haber al menos un concepto", "")
		return
	}
	t := &totales{subtotal: cero, descuento: cero, traslados: map[string]*grupo{}, retenciones: map[string]*grupo{}}
	for i := range c.Conceptos.Concepto {
		r.concepto(at("Conceptos.Concepto", i), &c.Conceptos.Concepto[i], t)
	}
	if t.invalido || r.fatal != nil {
		return
	}
	r.totales(c, t)
}

func (r *run) concepto(p string, k *cfdi.Concepto, t *totales) {
	r.claveReq(p+".@ClaveProdServ", catalog.ClaveProdServ, k.ClaveProdServ)
	r.claveReq(p+".@ClaveUnidad", catalog.ClaveUnidad, k.ClaveUnidad)
	r.req(p+".@Descripcion", k.Descripcion)
	r.claveReq(p+".@ObjetoImp", catalog.ObjetoImp, k.ObjetoImp)
	for i, a := range k.InformacionAduanera {
		r.req(at(p+".InformacionAduanera", i)+".@NumeroPedimento", a.NumeroPedimento)
	}
	for i, cp := range k.CuentaPredial {
		r.req(at(p+".CuentaPredial", i)+".@Numero", cp.Numero)
	}
	if a := k.ACuentaTerceros; a != nil {
		q := p + ".ACuentaTerceros"
		r.rfc(q+".@RfcACuentaTerceros", a.RfcACuentaTerceros)
		r.req(q+".@NombreACuentaTerceros", a.NombreACuentaTerceros)
		r.claveReq(q+".@RegimenFiscalACuentaTerceros", catalog.RegimenFiscal, a.RegimenFiscalACuentaTerceros)
		r.claveReq(q+".@DomicilioFiscalACuentaTerceros", catalog.CodigoPostal, a.DomicilioFiscalACuentaTerceros)
	}

	r.req(p+".@Cantidad", k.Cantidad)
	r.req(p+".@ValorUnitario", k.ValorUnitario)
	r.req(p+".@Importe", k.Importe)
	cant, okC := r.positivo(p+".@Cantidad", k.Cantidad)
	vu, okV := r.dec(p+".@ValorUnitario", k.ValorUnitario)
	imp, okI := r.dec(p+".@Importe", k.Importe)
	if okI {
		okI = r.maxDec(p+".@Importe", imp, decConcepto)
	}
	if okC && okV && okI {
		inf, sup := LimitesImporte(cant, vu, imp.Scale())
		if !Dentro(imp, inf, sup) {
			r.add(p+".@Importe", "fuera de los límites de Cantidad × ValorUnitario",
				cant.Mul(vu).Round(imp.Scale()).String())
		}
	}
	desc := cero
	if k.Descuento != "" {
		d, ok := r.dec(p+".@Descuento", k.Descuento)
		if ok {
			ok = r.maxDec(p+".@Descuento", d, decConcepto)
		}
		if !ok {
			t.invalido = true
		} else {
			desc = d
			t.hayDescuento = true
			if okI && d.Cmp(imp) > 0 {
				r.add(p+".@Descuento", "no puede ser mayor que el importe", "")
			}
		}
	}
	if !okI {
		t.invalido = true
		return
	}
	t.subtotal = t.subtotal.Add(imp)
	t.descuento = t.descuento.Add(desc)

	switch k.ObjetoImp {
	case "02":
		if k.Impuestos == nil || (k.Impuestos.Traslados == nil && k.Impuestos.Retenciones == nil) {
			r.add(p+".Impuestos", "obligatorio con ObjetoImp 02", "")
			return
		}
	case "01", "03", "04":
		if k.Impuestos != nil {
			r.add(p+".Impuestos", "no debe registrarse con ObjetoImp "+k.ObjetoImp, "")
		}
		return
	}
	if k.Impuestos == nil {
		return
	}
	r.impuestosConcepto(p+".Impuestos", k.Impuestos, imp.Sub(desc), t)
}

// impuestosConcepto valida los traslados y retenciones de un concepto. La base de cada impuesto
// debe ser Importe − Descuento, salvo el IVA cuando el concepto traslada IEPS (la base del IVA
// incluye el IEPS).
func (r *run) impuestosConcepto(p string, im *cfdi.ImpuestosConcepto, baseConcepto money.Decimal, t *totales) {
	var tras, ret []cfdi.ImpuestoConcepto
	if im.Traslados != nil {
		tras = im.Traslados.Traslado
		if len(tras) == 0 {
			r.add(p+".Traslados.Traslado", "debe haber al menos un traslado", "")
		}
	}
	if im.Retenciones != nil {
		ret = im.Retenciones.Retencion
		if len(ret) == 0 {
			r.add(p+".Retenciones.Retencion", "debe haber al menos una retención", "")
		}
	}
	conIEPS := false
	for _, x := range tras {
		if x.Impuesto == "003" {
			conIEPS = true
		}
	}
	for i, x := range tras {
		r.impuestoConcepto(at(p+".Traslados.Traslado", i), x, false, baseConcepto, conIEPS, t)
	}
	for i, x := range ret {
		r.impuestoConcepto(at(p+".Retenciones.Retencion", i), x, true, baseConcepto, conIEPS, t)
	}
}

func (r *run) impuestoConcepto(p string, x cfdi.ImpuestoConcepto, retencion bool, baseConcepto money.Decimal, conIEPS bool, t *totales) {
	r.claveReq(p+".@Impuesto", catalog.Impuesto, x.Impuesto)
	r.claveReq(p+".@TipoFactor", catalog.TipoFactor, x.TipoFactor)
	r.req(p+".@Base", x.Base)
	base, okB := r.positivo(p+".@Base", x.Base)
	if okB {
		okB = r.maxDec(p+".@Base", base, decConcepto)
	}
	if okB && !(conIEPS && x.Impuesto == "002") && !base.Equal(baseConcepto) {
		r.add(p+".@Base", "debe ser Importe − Descuento del concepto", baseConcepto.String())
	}

	if x.TipoFactor == "Exento" {
		if retencion {
			r.add(p+".@TipoFactor", "una retención no puede ser Exento", "")
		}
		r.ausente(p+".@TasaOCuota", x.TasaOCuota, "TipoFactor Exento")
		r.ausente(p+".@Importe", x.Importe, "TipoFactor Exento")
		if !okB {
			t.invalido = true
		} else if !retencion {
			g := t.grupo(t.traslados, grupo{impuesto: x.Impuesto, factor: "Exento"})
			g.base, g.hayBase = g.base.Add(base), true
		}
		return
	}
	r.req(p+".@TasaOCuota", x.TasaOCuota)
	r.req(p+".@Importe", x.Importe)
	tasa, okT := r.dec(p+".@TasaOCuota", x.TasaOCuota)
	if okT && x.Impuesto != "" && x.TipoFactor != "" {
		valida, err := catalog.TasaValida(r.ctx, r.cat, x.Impuesto, x.TipoFactor, retencion, tasa)
		if err != nil {
			r.fatal = err
			return
		}
		if !valida {
			r.add(p+".@TasaOCuota", "no existe en c_TasaOCuota para el impuesto y tipo de factor", "")
			okT = false
		}
	}
	imp, okI := r.dec(p+".@Importe", x.Importe)
	if okI {
		okI = r.maxDec(p+".@Importe", imp, decConcepto)
	}
	if !okB || !okT || !okI {
		t.invalido = true
		return
	}
	inf, sup := LimitesImpuesto(base, tasa, imp.Scale())
	if !Dentro(imp, inf, sup) {
		r.add(p+".@Importe", "fuera de los límites de Base × TasaOCuota", base.Mul(tasa).Round(imp.Scale()).String())
	}
	if retencion {
		g := t.grupo(t.retenciones, grupo{impuesto: x.Impuesto})
		g.importe = g.importe.Add(imp)
		return
	}
	g := t.grupo(t.traslados, grupo{impuesto: x.Impuesto, factor: x.TipoFactor, tasa: tasa.Round(6).String()})
	g.base, g.hayBase = g.base.Add(base), true
	g.importe = g.importe.Add(imp)
}

func (t *totales) grupo(m map[string]*grupo, g grupo) *grupo {
	if x, ok := m[g.llave()]; ok {
		return x
	}
	g.base, g.importe = cero, cero
	m[g.llave()] = &g
	return &g
}

func ordenados(m map[string]*grupo) []*grupo {
	out := make([]*grupo, 0, len(m))
	for _, g := range m {
		out = append(out, g)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].llave() < out[j].llave() })
	return out
}

// totales compara SubTotal, Descuento, Impuestos y Total con lo calculado de los conceptos,
// redondeado a los decimales de la moneda.
func (r *run) totales(c *cfdi.Comprobante, t *totales) {
	dm := r.dm
	montos := map[string]money.Decimal{}
	leer := func(path, v string) {
		if d, ok := r.dec(path, v); ok && r.maxDec(path, d, dm) {
			montos[path] = d
		}
	}
	r.req("@SubTotal", c.SubTotal)
	r.req("@Total", c.Total)
	leer("@SubTotal", c.SubTotal)
	leer("@Total", c.Total)
	if st, ok := montos["@SubTotal"]; ok {
		r.mismo("@SubTotal", st, t.subtotal.Round(dm))
	}
	descuento := cero
	if t.hayDescuento && t.descuento.Sign() > 0 {
		if r.req("@Descuento", c.Descuento) {
			leer("@Descuento", c.Descuento)
			if d, ok := montos["@Descuento"]; ok {
				r.mismo("@Descuento", d, t.descuento.Round(dm))
				descuento = d
			}
		}
	} else if c.Descuento != "" {
		if d, ok := r.dec("@Descuento", c.Descuento); ok && d.Sign() != 0 {
			r.add("@Descuento", "no coincide con la suma de los descuentos de los conceptos", "0")
		}
	}

	trasladado, retenido := r.impuestosComprobante(c.Impuestos, t)
	if total, ok := montos["@Total"]; ok {
		if st, ok := montos["@SubTotal"]; ok {
			r.mismo("@Total", total, st.Sub(descuento).Add(trasladado).Sub(retenido).Round(dm))
		}
	}
}

// impuestosComprobante valida el nodo Impuestos del comprobante y devuelve los totales declarados
// (ya verificados) para calcular el Total.
func (r *run) impuestosComprobante(im *cfdi.Impuestos, t *totales) (trasladado, retenido money.Decimal) {
	const p = "Impuestos"
	dm := r.dm
	trasladado, retenido = cero, cero
	if len(t.traslados) == 0 && len(t.retenciones) == 0 {
		if im != nil {
			r.add(p, "no debe registrarse: ningún concepto tiene impuestos", "")
		}
		return
	}
	if im == nil {
		r.add(p, "obligatorio: hay conceptos con impuestos", "")
		return
	}

	// Traslados agrupados por impuesto, tipo de factor y tasa.
	var declarados []cfdi.Traslado
	if im.Traslados != nil {
		declarados = im.Traslados.Traslado
	}
	vistos := map[string]bool{}
	sumaTras, hayTasa := cero, false
	for i, x := range declarados {
		q := at(p+".Traslados.Traslado", i)
		k := grupo{impuesto: x.Impuesto, factor: x.TipoFactor}
		if x.TipoFactor != "Exento" {
			if tasa, err := money.Parse(x.TasaOCuota); err == nil {
				k.tasa = tasa.Round(6).String()
			}
		}
		g, ok := t.traslados[k.llave()]
		if !ok || vistos[k.llave()] {
			r.add(q, "no corresponde a los traslados de los conceptos (o está repetido)", "")
			continue
		}
		vistos[k.llave()] = true
		if b, ok := r.dec(q+".@Base", x.Base); ok && r.maxDec(q+".@Base", b, dm) {
			r.mismo(q+".@Base", b, g.base.Round(dm))
		} else if x.Base == "" {
			r.add(q+".@Base", "obligatorio", "")
		}
		if x.TipoFactor == "Exento" {
			r.ausente(q+".@TasaOCuota", x.TasaOCuota, "TipoFactor Exento")
			r.ausente(q+".@Importe", x.Importe, "TipoFactor Exento")
			continue
		}
		hayTasa = true
		want := g.importe.Round(dm)
		if r.req(q+".@Importe", x.Importe) {
			if v, ok := r.dec(q+".@Importe", x.Importe); ok && r.maxDec(q+".@Importe", v, dm) {
				r.mismo(q+".@Importe", v, want)
			}
		}
		sumaTras = sumaTras.Add(want)
	}
	for _, g := range ordenados(t.traslados) {
		if !vistos[g.llave()] {
			r.add(p+".Traslados", "falta el traslado "+g.impuesto+" "+g.factor+" "+g.tasa, "")
		}
	}

	var rets []cfdi.Retencion
	if im.Retenciones != nil {
		rets = im.Retenciones.Retencion
	}
	vistosR := map[string]bool{}
	sumaRet := cero
	for i, x := range rets {
		q := at(p+".Retenciones.Retencion", i)
		k := grupo{impuesto: x.Impuesto}.llave()
		g, ok := t.retenciones[k]
		if !ok || vistosR[k] {
			r.add(q, "no corresponde a las retenciones de los conceptos (o está repetida)", "")
			continue
		}
		vistosR[k] = true
		want := g.importe.Round(dm)
		if r.req(q+".@Importe", x.Importe) {
			if v, ok := r.dec(q+".@Importe", x.Importe); ok && r.maxDec(q+".@Importe", v, dm) {
				r.mismo(q+".@Importe", v, want)
			}
		}
		sumaRet = sumaRet.Add(want)
	}
	for _, g := range ordenados(t.retenciones) {
		if !vistosR[g.llave()] {
			r.add(p+".Retenciones", "falta la retención del impuesto "+g.impuesto, "")
		}
	}

	r.totalImpuesto(p+".@TotalImpuestosTrasladados", im.TotalImpuestosTrasladados, hayTasa, sumaTras.Round(dm))
	r.totalImpuesto(p+".@TotalImpuestosRetenidos", im.TotalImpuestosRetenidos, len(t.retenciones) > 0, sumaRet.Round(dm))
	return sumaTras, sumaRet
}

func (r *run) totalImpuesto(path, v string, requerido bool, want money.Decimal) {
	if !requerido {
		r.ausente(path, v, "no hay impuestos de este tipo con tasa o cuota")
		return
	}
	if !r.req(path, v) {
		return
	}
	if d, ok := r.dec(path, v); ok && r.maxDec(path, d, r.dm) {
		r.mismo(path, d, want)
	}
}
