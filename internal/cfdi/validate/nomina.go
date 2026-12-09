package validate

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/catalog"
	"github.com/ovaldezb/valheis-timbrado/internal/cfdi"
	"github.com/ovaldezb/valheis-timbrado/internal/money"
	"github.com/ovaldezb/valheis-timbrado/internal/sat"
)

// Reglas de la "Guía de llenado del comprobante del recibo de pago de nómina y su complemento"
// (SAT, CFDI 4.0 y nómina 1.2). El detalle y su fuente están en specs/004-nomina/plan.md.

const layoutDia = "2006-01-02"

var (
	reCurp = regexp.MustCompile(`^[A-Z][AEIOUX][A-Z]{2}[0-9]{2}(0[1-9]|1[0-2])(0[1-9]|[12][0-9]|3[01])[HM]` +
		`(AS|BC|BS|CC|CS|CH|CL|CM|DF|DG|GT|GR|HG|JC|MC|MN|MS|NT|NL|OC|PL|QT|QR|SP|SL|SR|TC|TS|TL|VZ|YN|ZS|NE)` +
		`[B-DF-HJ-NP-TV-Z]{3}[0-9A-Z][0-9]$`)
	reSemanas    = regexp.MustCompile(`^P([1-9][0-9]{0,3})W$`)
	reAMD        = regexp.MustCompile(`^P(?:([1-9][0-9]?)Y)?(?:([1-9]|1[0-2])M)?([0-9]|[12][0-9]|3[01])D$`)
	reCuenta     = regexp.MustCompile(`^([0-9]{10}|[0-9]{11}|[0-9]{15}|[0-9]{16}|[0-9]{18}|[A-Z0-9_]{10,50})$`)
	reClaveNom   = regexp.MustCompile(`^.{3,15}$`)
	reNumEmplead = regexp.MustCompile(`^.{1,15}$`)
	reEntero     = regexp.MustCompile(`^[0-9]+$`)

	// Percepciones que no son sueldos: separación e indemnización, y jubilación.
	percepSeparacion       = []string{"022", "023", "025"}
	percepJubilacion       = []string{"039", "044"}
	dosDecimales     int32 = 2
	maxDiasPagados         = money.MustParse("36160")
)

// nomina valida el comprobante tipo N y su complemento.
func (r *run) nomina(c *cfdi.Comprobante) {
	r.encabezadoNomina(c)
	if c.Complemento == nil || c.Complemento.Nomina == nil {
		return
	}
	n := c.Complemento.Nomina
	const p = "Complemento.Nomina"
	r.igual(p+".@Version", n.Version, "1.2")
	tipo, _ := r.claveReq(p+".@TipoNomina", catalog.TipoNomina, n.TipoNomina)
	r.dia(p+".@FechaPago", n.FechaPago)
	ini, okIni := r.dia(p+".@FechaInicialPago", n.FechaInicialPago)
	fin, okFin := r.dia(p+".@FechaFinalPago", n.FechaFinalPago)
	if okIni && okFin && ini.After(fin) {
		r.add(p+".@FechaInicialPago", "debe ser menor o igual que FechaFinalPago", n.FechaFinalPago)
	}
	if r.req(p+".@NumDiasPagados", n.NumDiasPagados) {
		if d, ok := r.positivo(p+".@NumDiasPagados", n.NumDiasPagados); ok && r.maxDec(p+".@NumDiasPagados", d, 3) && d.Cmp(maxDiasPagados) > 0 {
			r.add(p+".@NumDiasPagados", "no puede ser mayor que 36160", "")
		}
	}

	var finPtr *time.Time
	if okFin {
		finPtr = &fin
	}
	laboral := r.nominaReceptor(p+".Receptor", n.Receptor, tipo.Clave, finPtr)
	c014 := &cuadreIncapacidad{motivo: "TipoPercepcion 014", path: p + ".Percepciones"}
	c006 := &cuadreIncapacidad{motivo: "TipoDeduccion 006", path: p + ".Deducciones"}
	tPerc, hayPerc := r.percepciones(p+".Percepciones", n.Percepciones, c014)
	tDed, hayDed := r.deducciones(p+".Deducciones", n.Deducciones, c006)
	tOtros, hayOtros := r.otrosPagos(p+".OtrosPagos", n.OtrosPagos, n.Receptor, finPtr)
	r.incapacidades(p+".Incapacidades", n.Incapacidades, c014, c006)

	r.totalNodo(p+".@TotalPercepciones", n.TotalPercepciones, hayPerc, tPerc, "Percepciones")
	r.totalNodo(p+".@TotalDeducciones", n.TotalDeducciones, hayDed, tDed, "Deducciones")
	r.totalNodo(p+".@TotalOtrosPagos", n.TotalOtrosPagos, hayOtros, tOtros, "OtrosPagos")
	if !hayPerc && !hayOtros {
		r.add(p, "debe tener percepciones u otros pagos", "")
	}
	r.nominaEmisor(p+".Emisor", c, n, laboral, tPerc.Add(tOtros))
	r.importesNomina(c, tPerc.Add(tOtros), tDed, hayDed)
}

// encabezadoNomina: valores fijos del comprobante y del concepto (sección I de la guía).
func (r *run) encabezadoNomina(c *cfdi.Comprobante) {
	r.igual("@Moneda", c.Moneda, "MXN")
	r.igual("@MetodoPago", c.MetodoPago, "PUE")
	r.igual("@Exportacion", c.Exportacion, "01")
	for _, f := range [][2]string{
		{"@FormaPago", c.FormaPago}, {"@CondicionesDePago", c.CondicionesDePago}, {"@TipoCambio", c.TipoCambio},
	} {
		r.ausente(f[0], f[1], "recibo de nómina")
	}
	if c.InformacionGlobal != nil {
		r.add("InformacionGlobal", "no debe registrarse en el recibo de nómina", "")
	}
	if c.Impuestos != nil {
		r.add("Impuestos", "no debe registrarse en el recibo de nómina", "")
	}
	for i, g := range c.CfdiRelacionados {
		r.igual(at("CfdiRelacionados", i)+".@TipoRelacion", g.TipoRelacion, "04")
	}
	if rc := c.Receptor; rc != nil {
		r.igual("Receptor.@UsoCFDI", rc.UsoCFDI, "CN01")
		r.igual("Receptor.@RegimenFiscalReceptor", rc.RegimenFiscalReceptor, "605")
		if p, ok := sat.ValidRFC(rc.Rfc); ok && p != sat.Fisica {
			r.add("Receptor.@Rfc", "el receptor de nómina debe ser persona física", "")
		}
	}

	if c.Conceptos == nil || len(c.Conceptos.Concepto) != 1 {
		r.add("Conceptos.Concepto", "el recibo de nómina lleva exactamente un concepto", "")
		return
	}
	const p = "Conceptos.Concepto[0]"
	k := c.Conceptos.Concepto[0]
	r.igual(p+".@ClaveProdServ", k.ClaveProdServ, "84111505")
	r.igual(p+".@Cantidad", k.Cantidad, "1")
	r.igual(p+".@ClaveUnidad", k.ClaveUnidad, "ACT")
	r.igual(p+".@Descripcion", k.Descripcion, "Pago de nómina")
	r.igual(p+".@ObjetoImp", k.ObjetoImp, "01")
	r.ausente(p+".@NoIdentificacion", k.NoIdentificacion, "recibo de nómina")
	r.ausente(p+".@Unidad", k.Unidad, "recibo de nómina")
	if k.Impuestos != nil || k.ACuentaTerceros != nil || len(k.InformacionAduanera) > 0 || len(k.CuentaPredial) > 0 {
		r.add(p, "el concepto de nómina no lleva impuestos, terceros, información aduanera ni cuenta predial", "")
	}
}

// importesNomina: el concepto y el comprobante cuadran con los totales del complemento.
func (r *run) importesNomina(c *cfdi.Comprobante, valor, deducciones money.Decimal, hayDed bool) {
	importe := func(path, v string, want money.Decimal) {
		if r.req(path, v) {
			if d, ok := r.dec(path, v); ok && r.maxDec(path, d, dosDecimales) {
				r.mismo(path, d, want)
			}
		}
	}
	descuento := func(path, v string) {
		if !hayDed {
			r.ausente(path, v, "no hay deducciones")
			return
		}
		importe(path, v, deducciones)
	}
	if c.Conceptos != nil && len(c.Conceptos.Concepto) == 1 {
		k := c.Conceptos.Concepto[0]
		importe("Conceptos.Concepto[0].@ValorUnitario", k.ValorUnitario, valor)
		importe("Conceptos.Concepto[0].@Importe", k.Importe, valor)
		descuento("Conceptos.Concepto[0].@Descuento", k.Descuento)
	}
	importe("@SubTotal", c.SubTotal, valor)
	descuento("@Descuento", c.Descuento)
	total := valor.Sub(deducciones)
	if total.Sign() < 0 {
		r.add("@Total", "no puede ser negativo: las deducciones exceden percepciones y otros pagos", "")
		return
	}
	importe("@Total", c.Total, total)
}

// totalNodo: el total existe si y solo si existe el nodo, y coincide con su detalle.
func (r *run) totalNodo(path, v string, hay bool, want money.Decimal, nodo string) {
	if !hay {
		r.ausente(path, v, "no hay "+nodo)
		return
	}
	if !r.req(path, v) {
		return
	}
	if d, ok := r.dec(path, v); ok && r.maxDec(path, d, dosDecimales) {
		r.mismo(path, d, want)
	}
}

// totalOpcional: un subtotal que existe si y solo si hay renglones de su clase.
func (r *run) totalOpcional(path, v string, hay bool, want money.Decimal, motivo string) {
	if !hay {
		r.ausente(path, v, motivo)
		return
	}
	r.totalNodo(path, v, true, want, "")
}

func (r *run) dia(path, v string) (time.Time, bool) {
	if !r.req(path, v) {
		return time.Time{}, false
	}
	t, err := time.Parse(layoutDia, v)
	if err != nil {
		r.add(path, "formato de fecha inválido", "AAAA-MM-DD")
		return time.Time{}, false
	}
	return t, true
}

// importeNom: importe del complemento con hasta 2 decimales (vacío = no registrado).
func (r *run) importeNom(path, v string, requerido bool) (money.Decimal, bool) {
	if v == "" {
		if requerido {
			r.add(path, "obligatorio", "")
		}
		return money.Decimal{}, false
	}
	d, ok := r.dec(path, v)
	if !ok || !r.maxDec(path, d, dosDecimales) {
		return money.Decimal{}, false
	}
	return d, true
}

func (r *run) nominaEmisor(p string, c *cfdi.Comprobante, n *cfdi.Nomina, laboral bool, pagado money.Decimal) {
	e := n.Emisor
	if e == nil {
		e = &cfdi.NominaEmisor{}
	}
	persona := sat.Persona("")
	if c.Emisor != nil {
		persona, _ = sat.ValidRFC(c.Emisor.Rfc)
	}
	switch persona {
	case sat.Fisica:
		if r.req(p+".@Curp", e.Curp) && !reCurp.MatchString(e.Curp) {
			r.add(p+".@Curp", "CURP inválida", "")
		}
	case sat.Moral:
		r.ausente(p+".@Curp", e.Curp, "el emisor es persona moral")
	}
	if laboral && e.RegistroPatronal == "" {
		// Completar lo pone desde la configuración; si falta, el emisor no tiene registro.
		r.add(p+".@RegistroPatronal", "obligatorio con TipoContrato 01 a 08: configure el registro patronal del emisor", "")
	}
	if e.RfcPatronOrigen != "" {
		r.rfc(p+".@RfcPatronOrigen", e.RfcPatronOrigen)
	}
	if s := e.EntidadSNCF; s != nil {
		q := p + ".EntidadSNCF"
		org, _ := r.claveReq(q+".@OrigenRecurso", catalog.OrigenRecurso, s.OrigenRecurso)
		if org.Clave == "IM" {
			if m, ok := r.importeNom(q+".@MontoRecursoPropio", s.MontoRecursoPropio, true); ok && m.Cmp(pagado) >= 0 {
				r.add(q+".@MontoRecursoPropio", "debe ser menor que TotalPercepciones más TotalOtrosPagos", "")
			}
		} else if org.Clave != "" {
			r.ausente(q+".@MontoRecursoPropio", s.MontoRecursoPropio, "solo aplica con OrigenRecurso IM")
		}
	}
}

// nominaReceptor valida el receptor del complemento; devuelve si la relación es laboral.
func (r *run) nominaReceptor(p string, rc *cfdi.NominaReceptor, tipoNomina string, fin *time.Time) bool {
	if rc == nil {
		r.add(p, "obligatorio", "")
		return false
	}
	if r.req(p+".@Curp", rc.Curp) && !reCurp.MatchString(rc.Curp) {
		r.add(p+".@Curp", "CURP inválida", "")
	}
	contrato, okContrato := r.claveReq(p+".@TipoContrato", catalog.TipoContrato, rc.TipoContrato)
	regimen, okRegimen := r.claveReq(p+".@TipoRegimen", catalog.TipoRegimen, rc.TipoRegimen)
	laboral := cfdi.RelacionLaboral(contrato.Clave)
	if okContrato && okRegimen {
		if laboral && !slices.Contains([]string{"02", "03", "04"}, regimen.Clave) {
			r.add(p+".@TipoRegimen", "con TipoContrato 01 a 08 debe ser 02, 03 o 04", "")
		}
		if !laboral && regimen.Clave < "05" {
			r.add(p+".@TipoRegimen", "con TipoContrato 09 o mayor debe ser de 05 a 99", "")
		}
	}
	if rc.Sindicalizado != "" && rc.Sindicalizado != "Sí" && rc.Sindicalizado != "No" {
		r.add(p+".@Sindicalizado", "valor no permitido", "Sí o No")
	}
	r.clave(p+".@TipoJornada", catalog.TipoJornada, rc.TipoJornada)
	if r.req(p+".@NumEmpleado", rc.NumEmpleado) && !reNumEmplead.MatchString(rc.NumEmpleado) {
		r.add(p+".@NumEmpleado", "de 1 a 15 caracteres", "")
	}
	periodicidad, okPer := r.claveReq(p+".@PeriodicidadPago", catalog.PeriodicidadPago, rc.PeriodicidadPago)
	if okPer {
		switch {
		case tipoNomina == "O" && periodicidad.Clave == "99":
			r.add(p+".@PeriodicidadPago", "la nómina ordinaria no usa 99 (Otra periodicidad)", "")
		case tipoNomina == "E" && periodicidad.Clave != "99":
			r.add(p+".@PeriodicidadPago", "la nómina extraordinaria usa 99 (Otra periodicidad)", "99")
		}
	}
	if r.req(p+".@ClaveEntFed", rc.ClaveEntFed) {
		r.clave(p+".@ClaveEntFed", catalog.Estado, "MEX:"+rc.ClaveEntFed)
	}
	r.cuentaBancaria(p, rc)

	// Seguridad social: con registro patronal (relación laboral) estos datos van todos, sin él ninguno.
	seguridad := [][2]string{
		{"@NumSeguridadSocial", rc.NumSeguridadSocial}, {"@FechaInicioRelLaboral", rc.FechaInicioRelLaboral},
		{"@Antigüedad", rc.Antiguedad}, {"@RiesgoPuesto", rc.RiesgoPuesto}, {"@SalarioDiarioIntegrado", rc.SalarioDiarioIntegrado},
	}
	for _, f := range seguridad {
		if laboral {
			r.req(p+"."+f[0], f[1])
		} else {
			r.ausente(p+"."+f[0], f[1], "solo con registro patronal (TipoContrato 01 a 08)")
		}
	}
	if laboral {
		r.clave(p+".@RiesgoPuesto", catalog.RiesgoPuesto, rc.RiesgoPuesto)
		r.importeNom(p+".@SalarioDiarioIntegrado", rc.SalarioDiarioIntegrado, false)
		r.antiguedad(p, rc, fin)
	}
	r.importeNom(p+".@SalarioBaseCotApor", rc.SalarioBaseCotApor, false)

	if len(rc.SubContratacion) > 0 {
		suma := money.Decimal{}
		valido := true
		for i, s := range rc.SubContratacion {
			q := at(p+".SubContratacion", i)
			r.rfc(q+".@RfcLabora", s.RfcLabora)
			d, ok := r.positivo(q+".@PorcentajeTiempo", s.PorcentajeTiempo)
			if !r.req(q+".@PorcentajeTiempo", s.PorcentajeTiempo) || !ok || !r.maxDec(q+".@PorcentajeTiempo", d, 3) {
				valido = false
				continue
			}
			suma = suma.Add(d)
		}
		if valido && !suma.Equal(money.MustParse("100")) {
			r.add(p+".SubContratacion", "la suma de PorcentajeTiempo debe ser 100", "100")
		}
	}
	return laboral
}

// antiguedad: formato PnW o PnYnMnD, inicio ≤ fin de periodo y no mayor que la relación laboral.
func (r *run) antiguedad(p string, rc *cfdi.NominaReceptor, fin *time.Time) {
	// Si falta la fecha, el obligatorio ya lo reportó el ciclo de seguridad social.
	var inicio time.Time
	okInicio := false
	if rc.FechaInicioRelLaboral != "" {
		inicio, okInicio = r.dia(p+".@FechaInicioRelLaboral", rc.FechaInicioRelLaboral)
	}
	if okInicio && fin != nil && inicio.After(*fin) {
		r.add(p+".@FechaInicioRelLaboral", "debe ser menor o igual que FechaFinalPago", "")
		okInicio = false
	}
	if rc.Antiguedad == "" {
		return
	}
	var hasta time.Time
	if m := reSemanas.FindStringSubmatch(rc.Antiguedad); m != nil {
		w, _ := strconv.Atoi(m[1])
		hasta = inicio.AddDate(0, 0, 7*w)
	} else if m := reAMD.FindStringSubmatch(rc.Antiguedad); m != nil {
		y, _ := strconv.Atoi("0" + m[1])
		mo, _ := strconv.Atoi("0" + m[2])
		d, _ := strconv.Atoi(m[3])
		hasta = inicio.AddDate(y, mo, d)
	} else {
		r.add(p+".@Antigüedad", "formato inválido", "PnW (semanas) o PnYnMnD")
		return
	}
	// El periodo incluye el día final: la antigüedad puede llegar hasta el día siguiente.
	if okInicio && fin != nil && hasta.After(fin.AddDate(0, 0, 1)) {
		r.add(p+".@Antigüedad", "es mayor que el tiempo entre FechaInicioRelLaboral y FechaFinalPago", "")
	}
}

// cuentaBancaria: CLABE (18) con dígito verificador y sin banco; 10, 11 o 16 dígitos con banco;
// 15 dígitos sin más reglas. Otra longitud solo de dígitos se rechaza.
func (r *run) cuentaBancaria(p string, rc *cfdi.NominaReceptor) {
	r.clave(p+".@Banco", catalog.Banco, rc.Banco)
	cta := rc.CuentaBancaria
	if cta == "" {
		return
	}
	if !reCuenta.MatchString(cta) {
		r.add(p+".@CuentaBancaria", "formato inválido", "10, 11, 15, 16 o 18 dígitos (CLABE)")
		return
	}
	if !reEntero.MatchString(cta) {
		return // monedero electrónico
	}
	switch len(cta) {
	case 18:
		r.ausente(p+".@Banco", rc.Banco, "con CLABE el banco sale de la cuenta")
		if !ClabeValida(cta) {
			r.add(p+".@CuentaBancaria", "el dígito verificador de la CLABE no es correcto", "")
		}
	case 10, 11, 16:
		r.req(p+".@Banco", rc.Banco)
	case 15:
	default:
		r.add(p+".@CuentaBancaria", "formato inválido", "10, 11, 15, 16 o 18 dígitos (CLABE)")
	}
}

// ClabeValida verifica el dígito de control de una CLABE de 18 dígitos (pesos 3, 7, 1).
func ClabeValida(clabe string) bool {
	if len(clabe) != 18 || !reEntero.MatchString(clabe) {
		return false
	}
	pesos := [3]int{3, 7, 1}
	suma := 0
	for i := range 17 {
		suma += int(clabe[i]-'0') * pesos[i%3] % 10
	}
	return (10-suma%10)%10 == int(clabe[17]-'0')
}

// percepciones valida el nodo y devuelve TotalPercepciones calculado.
func (r *run) percepciones(p string, ps *cfdi.Percepciones, c014 *cuadreIncapacidad) (money.Decimal, bool) {
	if ps == nil {
		return money.Decimal{}, false
	}
	var sueldos, separacion, jubilacion, gravado, exento money.Decimal
	var haySueldos, haySep, hay039, hay044 bool
	if len(ps.Percepcion) == 0 {
		r.add(p+".Percepcion", "obligatorio", "")
	}
	for i, x := range ps.Percepcion {
		q := at(p+".Percepcion", i)
		tipo, _ := r.claveReq(q+".@TipoPercepcion", catalog.TipoPercepcion, x.TipoPercepcion)
		r.claveNomina(q, x.Clave, x.Concepto)
		g, okG := r.importeNom(q+".@ImporteGravado", x.ImporteGravado, true)
		e, okE := r.importeNom(q+".@ImporteExento", x.ImporteExento, true)
		if !okG || !okE {
			continue
		}
		monto := g.Add(e)
		if monto.Sign() == 0 {
			r.add(q, "ImporteGravado más ImporteExento debe ser mayor que cero", "")
		}
		gravado, exento = gravado.Add(g), exento.Add(e)
		switch {
		case slices.Contains(percepSeparacion, tipo.Clave):
			separacion, haySep = separacion.Add(monto), true
		case slices.Contains(percepJubilacion, tipo.Clave):
			jubilacion = jubilacion.Add(monto)
			hay039 = hay039 || tipo.Clave == "039"
			hay044 = hay044 || tipo.Clave == "044"
		default:
			sueldos, haySueldos = sueldos.Add(monto), true
		}
		r.percepcionCondicional(q, tipo.Clave, x)
		if tipo.Clave == "014" {
			c014.sumar(monto)
		}
	}
	if hay039 && hay044 {
		r.add(p+".Percepcion", "las percepciones 039 (una exhibición) y 044 (parcialidades) no se pueden combinar en el mismo recibo", "")
	}
	r.totalOpcional(p+".@TotalSueldos", ps.TotalSueldos, haySueldos, sueldos, "no hay percepciones de sueldos")
	r.totalOpcional(p+".@TotalSeparacionIndemnizacion", ps.TotalSeparacionIndemnizacion, haySep, separacion,
		"no hay percepciones 022, 023 ni 025")
	r.totalOpcional(p+".@TotalJubilacionPensionRetiro", ps.TotalJubilacionPensionRetiro, hay039 || hay044, jubilacion,
		"no hay percepciones 039 ni 044")
	r.totalNodo(p+".@TotalGravado", ps.TotalGravado, true, gravado, "")
	r.totalNodo(p+".@TotalExento", ps.TotalExento, true, exento, "")

	r.separacion(p+".SeparacionIndemnizacion", ps.SeparacionIndemnizacion, haySep)
	r.jubilacion(p+".JubilacionPensionRetiro", ps.JubilacionPensionRetiro, hay039, hay044)
	return sueldos.Add(separacion).Add(jubilacion), true
}

func (r *run) claveNomina(q, clave, concepto string) {
	if r.req(q+".@Clave", clave) && !reClaveNom.MatchString(clave) {
		r.add(q+".@Clave", "de 3 a 15 caracteres", "")
	}
	r.req(q+".@Concepto", concepto)
}

// percepcionCondicional: horas extra (019) y acciones (045). Las incapacidades (014) se cuadran
// en incapacidades(), contra la suma de todos los renglones.
func (r *run) percepcionCondicional(q, tipo string, x cfdi.Percepcion) {
	switch {
	case tipo == "019" && len(x.HorasExtra) == 0:
		r.add(q+".HorasExtra", "obligatorio con TipoPercepcion 019", "")
	case tipo != "019" && len(x.HorasExtra) > 0:
		r.add(q+".HorasExtra", "solo aplica con TipoPercepcion 019", "")
	}
	for j, h := range x.HorasExtra {
		hq := at(q+".HorasExtra", j)
		r.entero(hq+".@Dias", h.Dias)
		r.claveReq(hq+".@TipoHoras", catalog.TipoHoras, h.TipoHoras)
		r.entero(hq+".@HorasExtra", h.HorasExtra)
		r.importeNom(hq+".@ImportePagado", h.ImportePagado, true)
	}
	switch {
	case tipo == "045" && x.AccionesOTitulos == nil:
		r.add(q+".AccionesOTitulos", "obligatorio con TipoPercepcion 045", "")
	case tipo != "045" && x.AccionesOTitulos != nil:
		r.add(q+".AccionesOTitulos", "solo aplica con TipoPercepcion 045", "")
	case x.AccionesOTitulos != nil:
		r.importeNom(q+".AccionesOTitulos.@ValorMercado", x.AccionesOTitulos.ValorMercado, true)
		r.importeNom(q+".AccionesOTitulos.@PrecioAlOtorgarse", x.AccionesOTitulos.PrecioAlOtorgarse, true)
	}
}

// cuadreIncapacidad acumula los renglones (percepciones 014 o deducciones 006) cuya suma debe
// ser igual a la suma de ImporteMonetario de las incapacidades.
type cuadreIncapacidad struct {
	motivo string
	path   string // nodo donde se reporta el descuadre
	suma   money.Decimal
	hay    bool
}

func (c *cuadreIncapacidad) sumar(d money.Decimal) { c.suma, c.hay = c.suma.Add(d), true }

func (r *run) entero(path, v string) {
	if r.req(path, v) && (!reEntero.MatchString(v) || v == "0" || len(v) > 1 && v[0] == '0') {
		r.add(path, "debe ser un entero mayor que cero", "")
	}
}

func (r *run) separacion(p string, s *cfdi.SeparacionIndemnizacion, hay bool) {
	switch {
	case hay && s == nil:
		r.add(p, "obligatorio con percepciones 022, 023 o 025", "")
		return
	case !hay && s != nil:
		r.add(p, "solo aplica con percepciones 022, 023 o 025", "")
		return
	case s == nil:
		return
	}
	r.importeNom(p+".@TotalPagado", s.TotalPagado, true)
	if r.req(p+".@NumAñosServicio", s.NumAniosServicio) && !reEntero.MatchString(s.NumAniosServicio) {
		r.add(p+".@NumAñosServicio", "debe ser un entero", "")
	}
	r.importeNom(p+".@UltimoSueldoMensOrd", s.UltimoSueldoMensOrd, true)
	r.importeNom(p+".@IngresoAcumulable", s.IngresoAcumulable, true)
	r.importeNom(p+".@IngresoNoAcumulable", s.IngresoNoAcumulable, true)
}

func (r *run) jubilacion(p string, j *cfdi.JubilacionPensionRetiro, hay039, hay044 bool) {
	hay := hay039 || hay044
	switch {
	case hay && j == nil:
		r.add(p, "obligatorio con percepciones 039 o 044", "")
		return
	case !hay && j != nil:
		r.add(p, "solo aplica con percepciones 039 o 044", "")
		return
	case j == nil:
		return
	}
	if hay039 && hay044 {
		// El error de la combinación ya se reportó en Percepciones: no se agregan otros contradictorios.
		hay039, hay044 = false, false
	}
	if hay039 {
		r.importeNom(p+".@TotalUnaExhibicion", j.TotalUnaExhibicion, true)
		r.ausente(p+".@TotalParcialidad", j.TotalParcialidad, "pago en una exhibición (039)")
		r.ausente(p+".@MontoDiario", j.MontoDiario, "pago en una exhibición (039)")
	}
	if hay044 {
		r.importeNom(p+".@TotalParcialidad", j.TotalParcialidad, true)
		r.importeNom(p+".@MontoDiario", j.MontoDiario, true)
		r.ausente(p+".@TotalUnaExhibicion", j.TotalUnaExhibicion, "pago en parcialidades (044)")
	}
	r.importeNom(p+".@IngresoAcumulable", j.IngresoAcumulable, true)
	r.importeNom(p+".@IngresoNoAcumulable", j.IngresoNoAcumulable, true)
}

// deducciones valida el nodo y devuelve TotalDeducciones calculado.
func (r *run) deducciones(p string, ds *cfdi.Deducciones, c006 *cuadreIncapacidad) (money.Decimal, bool) {
	if ds == nil {
		return money.Decimal{}, false
	}
	var isr, otras money.Decimal
	var hayISR, hayOtras bool
	if len(ds.Deduccion) == 0 {
		r.add(p+".Deduccion", "obligatorio", "")
	}
	for i, x := range ds.Deduccion {
		q := at(p+".Deduccion", i)
		tipo, _ := r.claveReq(q+".@TipoDeduccion", catalog.TipoDeduccion, x.TipoDeduccion)
		r.claveNomina(q, x.Clave, x.Concepto)
		d, ok := r.importeNom(q+".@Importe", x.Importe, true)
		if !ok {
			continue
		}
		if d.Sign() == 0 {
			r.add(q+".@Importe", "debe ser mayor que cero", "")
		}
		if tipo.Clave == "002" {
			isr, hayISR = isr.Add(d), true
		} else {
			otras, hayOtras = otras.Add(d), true
		}
		if tipo.Clave == "006" {
			c006.sumar(d)
		}
	}
	r.totalOpcional(p+".@TotalImpuestosRetenidos", ds.TotalImpuestosRetenidos, hayISR, isr, "no hay deducciones 002 (ISR)")
	r.totalOpcional(p+".@TotalOtrasDeducciones", ds.TotalOtrasDeducciones, hayOtras, otras, "no hay deducciones distintas de 002")
	return isr.Add(otras), true
}

// otrosPagos valida el nodo y devuelve TotalOtrosPagos calculado.
func (r *run) otrosPagos(p string, os *cfdi.OtrosPagos, rc *cfdi.NominaReceptor, fin *time.Time) (money.Decimal, bool) {
	if os == nil {
		return money.Decimal{}, false
	}
	total := money.Decimal{}
	if len(os.OtroPago) == 0 {
		r.add(p+".OtroPago", "obligatorio", "")
	}
	for i, x := range os.OtroPago {
		q := at(p+".OtroPago", i)
		tipo, _ := r.claveReq(q+".@TipoOtroPago", catalog.TipoOtroPago, x.TipoOtroPago)
		r.claveNomina(q, x.Clave, x.Concepto)
		d, ok := r.importeNom(q+".@Importe", x.Importe, true)
		if ok {
			if d.Sign() == 0 {
				r.add(q+".@Importe", "debe ser mayor que cero", "")
			}
			total = total.Add(d)
		}
		// Guía de llenado: el subsidio para el empleo solo aplica a sueldos y salarios.
		if tipo.Clave == "002" && rc != nil && rc.TipoRegimen != "" && rc.TipoRegimen != "02" {
			r.add("Complemento.Nomina.Receptor.@TipoRegimen", "el subsidio para el empleo (TipoOtroPago 002) solo aplica con TipoRegimen 02 (sueldos)", "02")
		}
		switch {
		case tipo.Clave == "002" && x.SubsidioAlEmpleo == nil:
			r.add(q+".SubsidioAlEmpleo", "obligatorio con TipoOtroPago 002", "")
		case tipo.Clave != "002" && x.SubsidioAlEmpleo != nil:
			r.add(q+".SubsidioAlEmpleo", "solo aplica con TipoOtroPago 002", "")
		case x.SubsidioAlEmpleo != nil:
			if s, okS := r.importeNom(q+".SubsidioAlEmpleo.@SubsidioCausado", x.SubsidioAlEmpleo.SubsidioCausado, true); okS && ok && s.Cmp(d) < 0 {
				r.add(q+".SubsidioAlEmpleo.@SubsidioCausado", "debe ser mayor o igual que el Importe del otro pago", d.String())
			}
		}
		switch {
		case tipo.Clave == "004" && x.CompensacionSaldosAFavor == nil:
			r.add(q+".CompensacionSaldosAFavor", "obligatorio con TipoOtroPago 004", "")
		case tipo.Clave != "004" && x.CompensacionSaldosAFavor != nil:
			r.add(q+".CompensacionSaldosAFavor", "solo aplica con TipoOtroPago 004", "")
		case x.CompensacionSaldosAFavor != nil:
			r.compensacion(q+".CompensacionSaldosAFavor", x.CompensacionSaldosAFavor, fin)
		}
	}
	return total, true
}

func (r *run) compensacion(p string, c *cfdi.CompensacionSaldosAFavor, fin *time.Time) {
	saldo, okS := r.importeNom(p+".@SaldoAFavor", c.SaldoAFavor, true)
	rem, okR := r.importeNom(p+".@RemanenteSalFav", c.RemanenteSalFav, true)
	if okS && okR && saldo.Cmp(rem) < 0 {
		r.add(p+".@SaldoAFavor", "debe ser mayor o igual que RemanenteSalFav", "")
	}
	if !r.req(p+".@Año", c.Anio) || fin == nil {
		return
	}
	anio, err := strconv.Atoi(c.Anio)
	permitido := anio == fin.Year()-1 || anio == fin.Year() && fin.Month() == time.December
	if err != nil || !permitido {
		r.add(p+".@Año", "debe ser el ejercicio anterior (o el actual si el periodo termina en diciembre)", strconv.Itoa(fin.Year()-1))
	}
}

// incapacidades valida el nodo. Con percepciones 014 o deducciones 006 es obligatorio, cada
// incapacidad lleva ImporteMonetario y su suma iguala la de esos renglones (cada clase por separado).
func (r *run) incapacidades(p string, inc *cfdi.Incapacidades, cuadres ...*cuadreIncapacidad) {
	var motivos []string
	for _, c := range cuadres {
		if c.hay {
			motivos = append(motivos, c.motivo)
		}
	}
	exigidas := len(motivos) > 0
	if inc == nil {
		if exigidas {
			r.add(p, "obligatorio con "+strings.Join(motivos, " o "), "")
		}
		return
	}
	if len(inc.Incapacidad) == 0 {
		r.add(p+".Incapacidad", "obligatorio", "")
	}
	suma := money.Decimal{}
	completa := len(inc.Incapacidad) > 0
	for i, x := range inc.Incapacidad {
		q := at(p+".Incapacidad", i)
		r.entero(q+".@DiasIncapacidad", x.DiasIncapacidad)
		r.claveReq(q+".@TipoIncapacidad", catalog.TipoIncapacidad, x.TipoIncapacidad)
		d, ok := r.importeNom(q+".@ImporteMonetario", x.ImporteMonetario, exigidas)
		completa = completa && ok
		suma = suma.Add(d)
	}
	if !completa {
		return // el importe faltante o mal formado ya se reportó
	}
	for _, c := range cuadres {
		if c.hay && !suma.Equal(c.suma) {
			r.add(c.path, "la suma de los importes con "+c.motivo+" debe ser igual a la suma de ImporteMonetario de las incapacidades", suma.String())
		}
	}
}
