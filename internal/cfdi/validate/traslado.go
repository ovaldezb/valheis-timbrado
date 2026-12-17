package validate

import (
	"regexp"
	"slices"

	"github.com/ovaldezb/valheis-timbrado/internal/cfdi"
)

var reGuia = regexp.MustCompile(`^[^|]{10,30}$`)

// Claves de ClaveProdServ que resumen paquetes (empaques y estibas). Con ellas la Carta Porte exige
// GuiasIdentificacion (CP177) y el concepto no repite la clave de cada mercancía.
var clavesPaquete = []string{"31181701", "24112700"}

// Relaciones que el Anexo 20 reserva a otros tipos de comprobante: notas de crédito y débito (01 y
// 02), y la factura o el egreso que nacen de traslados previos o de un anticipo (06 y 07).
var relacionesAjenasTraslado = []string{"01", "02", "06", "07"}

// sinImportes valida el encabezado de los comprobantes que no llevan importes (traslado y pago):
// totales en cero, moneda XXX y ningún dato de cobro ni de impuestos. doc completa el mensaje.
func (r *run) sinImportes(c *cfdi.Comprobante, doc, uso string) {
	r.igual("@SubTotal", c.SubTotal, "0")
	r.igual("@Total", c.Total, "0")
	r.igual("@Moneda", c.Moneda, "XXX")
	for _, f := range [][2]string{
		{"@FormaPago", c.FormaPago}, {"@MetodoPago", c.MetodoPago}, {"@CondicionesDePago", c.CondicionesDePago},
		{"@Descuento", c.Descuento}, {"@TipoCambio", c.TipoCambio},
	} {
		r.ausente(f[0], f[1], doc)
	}
	if c.Impuestos != nil {
		r.add("Impuestos", "no debe registrarse en el "+doc, "")
	}
	if c.Receptor != nil {
		r.igual("Receptor.@UsoCFDI", c.Receptor.UsoCFDI, uso)
	}
}

const docTraslado = "comprobante de traslado"

// traslado valida el CFDI tipo T con Carta Porte (spec 014): lo emite el dueño de la mercancía que la
// mueve con sus propios medios. El complemento lo valida cartaPorte, igual que en el ingreso.
func (r *run) traslado(c *cfdi.Comprobante) {
	r.sinImportes(c, docTraslado, "S01")
	if c.Receptor != nil && c.Emisor != nil {
		if c.Receptor.Rfc != c.Emisor.Rfc {
			r.add("Receptor.@Rfc", "en un traslado debe ser el mismo RFC del emisor", c.Emisor.Rfc)
		} else if c.Receptor.Nombre != c.Emisor.Nombre {
			r.add("Receptor.@Nombre", "en un traslado debe ser el nombre del emisor", c.Emisor.Nombre)
		}
	}
	for i, g := range c.CfdiRelacionados {
		if slices.Contains(relacionesAjenasTraslado, g.TipoRelacion) {
			r.add(at("CfdiRelacionados", i)+".@TipoRelacion", "no aplica a un comprobante de traslado", "03 | 04 | 05")
		}
	}
	r.conceptosTraslado(c)
}

// conceptosTraslado: los conceptos son la mercancía transportada. Pueden llevar valor, pero nunca
// descuento ni impuestos.
func (r *run) conceptosTraslado(c *cfdi.Comprobante) {
	if c.Conceptos == nil || len(c.Conceptos.Concepto) == 0 {
		r.add("Conceptos.Concepto", "debe haber al menos un concepto", "")
		return
	}
	var mercancias []cfdi.Mercancia
	if c.Complemento != nil && c.Complemento.CartaPorte != nil && c.Complemento.CartaPorte.Mercancias != nil {
		mercancias = c.Complemento.CartaPorte.Mercancias.Mercancia
	}
	paquetes := false
	for i, k := range c.Conceptos.Concepto { // k es copia: se puede limpiar sin tocar el comprobante
		p := at("Conceptos.Concepto", i)
		r.ausente(p+".@Descuento", k.Descuento, docTraslado)
		if k.Impuestos != nil {
			r.add(p+".Impuestos", "no debe registrarse en el "+docTraslado, "")
		}
		if k.ObjetoImp == "02" {
			r.add(p+".@ObjetoImp", "un traslado no lleva impuestos", "01")
			k.ObjetoImp = "01"
		}
		// Lo demás (claves, cantidad, valor e importe) se valida como en cualquier concepto. Los
		// totales acumulados no se usan: los del comprobante son siempre cero.
		k.Descuento, k.Impuestos = "", nil
		r.concepto(p, &k, &totales{subtotal: cero, descuento: cero})

		switch {
		case slices.Contains(clavesPaquete, k.ClaveProdServ):
			paquetes = true
		case len(mercancias) > 0 && k.ClaveProdServ != "" &&
			!slices.ContainsFunc(mercancias, func(m cfdi.Mercancia) bool { return m.BienesTransp == k.ClaveProdServ }):
			r.add(p+".@ClaveProdServ", "debe ser la clave BienesTransp de una mercancía de la Carta Porte", "")
		}
	}
	if paquetes && len(mercancias) > 0 &&
		!slices.ContainsFunc(mercancias, func(m cfdi.Mercancia) bool { return len(m.GuiasIdentificacion) > 0 }) {
		r.add("Complemento.CartaPorte.Mercancias.Mercancia",
			"falta GuiasIdentificacion: es obligatorio cuando el concepto es 31181701 (empaques) o 24112700 (estibas)", "")
	}
}

// guias valida las guías de los paquetes de una mercancía.
func (r *run) guias(q string, gs []cfdi.GuiasIdentificacion) {
	for i, g := range gs {
		p := at(q+".GuiasIdentificacion", i)
		if r.req(p+".@NumeroGuiaIdentificacion", g.NumeroGuiaIdentificacion) && !reGuia.MatchString(g.NumeroGuiaIdentificacion) {
			r.add(p+".@NumeroGuiaIdentificacion", "debe tener de 10 a 30 caracteres", "")
		}
		r.req(p+".@DescripGuiaIdentificacion", g.DescripGuiaIdentificacion)
		r.req(p+".@PesoGuiaIdentificacion", g.PesoGuiaIdentificacion)
		if w, ok := r.positivo(p+".@PesoGuiaIdentificacion", g.PesoGuiaIdentificacion); ok {
			r.maxDec(p+".@PesoGuiaIdentificacion", w, 3)
		}
	}
}
