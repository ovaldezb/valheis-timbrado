package validate

import (
	"slices"
	"strconv"
	"strings"

	"github.com/ovaldezb/valheis-timbrado/internal/catalog"
	"github.com/ovaldezb/valheis-timbrado/internal/cfdi"
	"github.com/ovaldezb/valheis-timbrado/internal/emisor"
)

const (
	rfcPublicoGeneral = "XAXX010101000"
	rfcExtranjero     = "XEXX010101000"
)

// tipoComprobante es el TipoDeComprobante que corresponde a cada tipo de documento.
var tipoComprobante = map[emisor.TipoDoc]string{
	emisor.IngresoCartaPorte:  "I",
	emisor.Ingreso:            "I",
	emisor.Egreso:             "E",
	emisor.Pago:               "P",
	emisor.Nomina:             "N",
	emisor.TrasladoCartaPorte: "T",
}

func (r *run) comprobante(tipo emisor.TipoDoc, c *cfdi.Comprobante) {
	want, ok := tipoComprobante[tipo]
	if !ok {
		r.add("tipo", "tipo de documento no soportado por este endpoint", "")
		return
	}
	r.igual("@Version", c.Version, "4.0")
	r.igual("@TipoDeComprobante", c.TipoDeComprobante, want)
	r.fechaEmision(c.Fecha)
	r.claveReq("@Exportacion", catalog.Exportacion, c.Exportacion)
	r.ausente("@Confirmacion", c.Confirmacion, "el servicio no usa claves de confirmación")

	dm, monedaOK := r.decimalesMoneda("@Moneda", c.Moneda)
	r.dm = dm
	r.relacionados(c.CfdiRelacionados)
	r.receptor(c.Receptor)
	r.informacionGlobal(c)

	switch tipo {
	case emisor.Pago:
		r.encabezadoPago(c)
		r.conceptosPago(c)
		r.complementos(c, compPagos)
		r.pagos(c)
		return
	case emisor.Nomina:
		r.complementos(c, compNomina)
		r.nomina(c)
		return
	case emisor.TrasladoCartaPorte:
		r.traslado(c)
		r.complementos(c, compCartaPorte)
		r.cartaPorte(c)
		return
	}
	r.tipoCambio(c.Moneda, c.TipoCambio)
	r.metodoYForma(c)
	if monedaOK {
		r.conceptosYTotales(c)
	}
	switch tipo {
	case emisor.IngresoCartaPorte:
		r.complementos(c, compCartaPorte)
		r.cartaPorte(c)
	case emisor.Ingreso:
		r.complementos(c, "")
	case emisor.Egreso:
		r.complementos(c, "")
		r.egreso(c)
	}
}

// Complementos soportados y el mensaje cuando faltan.
const (
	compCartaPorte = "CartaPorte"
	compPagos      = "Pagos"
	compNomina     = "Nomina"
)

var faltaComplemento = map[string]string{
	compCartaPorte: "obligatorio para ingreso o traslado con Carta Porte",
	compPagos:      "obligatorio para el REP",
	compNomina:     "obligatorio para el recibo de nómina",
}

// complementos exige exactamente el complemento del tipo de documento ("" = ninguno).
func (r *run) complementos(c *cfdi.Comprobante, quiero string) {
	hay := map[string]bool{}
	if c.Complemento != nil {
		hay[compCartaPorte] = c.Complemento.CartaPorte != nil
		hay[compPagos] = c.Complemento.Pagos != nil
		hay[compNomina] = c.Complemento.Nomina != nil
	}
	alguno := false
	for _, n := range []string{compCartaPorte, compPagos, compNomina} {
		alguno = alguno || hay[n]
		switch {
		case n == quiero && !hay[n]:
			r.add("Complemento."+n, faltaComplemento[n], "")
		case n != quiero && hay[n]:
			r.add("Complemento."+n, "no corresponde a este tipo de documento", "")
		}
	}
	if c.Complemento != nil && !alguno {
		r.add("Complemento", "está vacío", "")
	}
}

func (r *run) fechaEmision(v string) {
	t, ok := r.fecha("@Fecha", v)
	if !ok {
		return
	}
	if t.Before(r.now.Add(-VentanaPasado)) {
		r.add("@Fecha", "tiene más de 72 horas de antigüedad", "")
	}
	if t.After(r.now.Add(VentanaFuturo)) {
		r.add("@Fecha", "es posterior a la hora actual", "")
	}
}

func (r *run) tipoCambio(moneda, tc string) {
	switch moneda {
	case "":
	case "MXN":
		if tc != "" && tc != "1" {
			r.add("@TipoCambio", "con moneda MXN debe omitirse o ser 1", "1")
		}
	case "XXX":
		r.ausente("@TipoCambio", tc, "moneda XXX")
	default:
		if !r.req("@TipoCambio", tc) {
			return
		}
		if d, ok := r.positivo("@TipoCambio", tc); ok {
			r.maxDec("@TipoCambio", d, 6)
		}
	}
}

func (r *run) metodoYForma(c *cfdi.Comprobante) {
	r.claveReq("@MetodoPago", catalog.MetodoPago, c.MetodoPago)
	r.claveReq("@FormaPago", catalog.FormaPago, c.FormaPago)
	if c.MetodoPago == "PPD" && c.FormaPago != "" && c.FormaPago != "99" {
		r.add("@FormaPago", "con método de pago PPD debe ser 99 (Por definir)", "99")
	}
}

func (r *run) relacionados(rs []cfdi.CfdiRelacionados) {
	for i, g := range rs {
		p := at("CfdiRelacionados", i)
		r.claveReq(p+".@TipoRelacion", catalog.TipoRelacion, g.TipoRelacion)
		if len(g.CfdiRelacionado) == 0 {
			r.add(p+".CfdiRelacionado", "obligatorio", "")
		}
		for j, u := range g.CfdiRelacionado {
			r.uuid(at(p+".CfdiRelacionado", j)+".@UUID", u.UUID)
		}
	}
}

func (r *run) receptor(rc *cfdi.Receptor) {
	const p = "Receptor"
	if rc == nil {
		r.add(p, "obligatorio", "")
		return
	}
	persona, rfcOK := r.rfc(p+".@Rfc", rc.Rfc)
	r.req(p+".@Nombre", rc.Nombre)
	r.claveReq(p+".@DomicilioFiscalReceptor", catalog.CodigoPostal, rc.DomicilioFiscalReceptor)

	if rc.Rfc == rfcExtranjero {
		r.claveReq(p+".@ResidenciaFiscal", catalog.Pais, rc.ResidenciaFiscal)
		r.req(p+".@NumRegIdTrib", rc.NumRegIdTrib)
	} else {
		r.ausente(p+".@ResidenciaFiscal", rc.ResidenciaFiscal, "solo aplica a receptores extranjeros")
		r.ausente(p+".@NumRegIdTrib", rc.NumRegIdTrib, "solo aplica a receptores extranjeros")
	}

	reg, regOK := r.claveReq(p+".@RegimenFiscalReceptor", catalog.RegimenFiscal, rc.RegimenFiscalReceptor)
	if regOK && rfcOK && !catalog.RegimenAplica(reg, persona) {
		r.add(p+".@RegimenFiscalReceptor", "no aplica al tipo de persona del RFC", "")
	}
	uso, usoOK := r.claveReq(p+".@UsoCFDI", catalog.UsoCFDI, rc.UsoCFDI)
	if !usoOK || !rfcOK {
		return
	}
	if !catalog.RegimenAplica(uso, persona) {
		r.add(p+".@UsoCFDI", "no aplica al tipo de persona del RFC", "")
	}
	// "regimen_receptor": regímenes permitidos para el uso, separados por coma (vacío = todos).
	if lista := uso.Attrs["regimen_receptor"]; lista != "" && rc.RegimenFiscalReceptor != "" {
		permitidos := strings.Split(strings.ReplaceAll(lista, " ", ""), ",")
		if !slices.Contains(permitidos, rc.RegimenFiscalReceptor) {
			r.add(p+".@UsoCFDI", "no aplica al régimen fiscal del receptor", "")
		}
	}
}

// informacionGlobal: obligatoria solo en el comprobante global a público en general.
func (r *run) informacionGlobal(c *cfdi.Comprobante) {
	const p = "InformacionGlobal"
	global := c.Receptor != nil && c.Receptor.Rfc == rfcPublicoGeneral &&
		strings.EqualFold(c.Receptor.Nombre, "PUBLICO EN GENERAL")
	ig := c.InformacionGlobal
	switch {
	case global && ig == nil:
		r.add(p, "obligatorio para el comprobante global a público en general", "")
	case !global && ig != nil:
		r.add(p, "solo aplica al comprobante global a público en general", "")
	case ig != nil:
		r.claveReq(p+".@Periodicidad", catalog.Periodicidad, ig.Periodicidad)
		r.claveReq(p+".@Meses", catalog.Meses, ig.Meses)
		if r.req(p+".@Año", ig.Anio) {
			y, err := strconv.Atoi(ig.Anio)
			if err != nil || y < r.now.Year()-1 || y > r.now.Year() {
				r.add(p+".@Año", "debe ser el año en curso o el anterior", strconv.Itoa(r.now.Year()))
			}
		}
	}
}

// egreso: la nota de crédito relaciona al menos un CFDI con tipo de relación 01 (FR-014).
func (r *run) egreso(c *cfdi.Comprobante) {
	for _, g := range c.CfdiRelacionados {
		if g.TipoRelacion == "01" && len(g.CfdiRelacionado) > 0 {
			return
		}
	}
	r.add("CfdiRelacionados", "la nota de crédito debe relacionar al menos un CFDI con TipoRelacion 01", "01")
}
