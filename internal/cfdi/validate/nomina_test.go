package validate

import (
	"context"
	"testing"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/cfdi"
	"github.com/ovaldezb/valheis-timbrado/internal/emisor"
)

func nom12(c *cfdi.Comprobante) *cfdi.Nomina { return c.Complemento.Nomina }

func TestClabe(t *testing.T) {
	for v, want := range map[string]bool{
		"002215911558451274": true, "002215911558451272": false, "00221591155845127": false, "00221591155845127X": false,
		"012180001234567899": true,
	} {
		if ClabeValida(v) != want {
			t.Errorf("%s: %v", v, !want)
		}
	}
}

func TestNominaValidaVariantes(t *testing.T) {
	ok := func(nombre string, mutar func(c *cfdi.Comprobante)) {
		t.Run(nombre, func(t *testing.T) {
			c := vector(t, nom)
			mutar(c)
			if err := validador().Validate(context.Background(), emisor.Nomina, c); err != nil {
				t.Fatalf("%+v", apperr.As(err).Fields)
			}
		})
	}
	ok("antigüedad en años", func(c *cfdi.Comprobante) { nom12(c).Receptor.Antiguedad = "P6Y10M29D" })
	ok("asimilado sin registro patronal", func(c *cfdi.Comprobante) {
		n := nom12(c)
		r := n.Receptor
		r.TipoContrato, r.TipoRegimen = "09", "09"
		r.NumSeguridadSocial, r.FechaInicioRelLaboral, r.Antiguedad, r.RiesgoPuesto, r.SalarioDiarioIntegrado = "", "", "", "", ""
		r.TipoJornada, r.SalarioBaseCotApor = "", ""
		n.OtrosPagos, n.TotalOtrosPagos = nil, ""
		c.SubTotal, c.Total = "7600.00", "6700.00"
		k := &c.Conceptos.Concepto[0]
		k.ValorUnitario, k.Importe = "7600.00", "7600.00"
		n.Emisor.RegistroPatronal = ""
		c.Completar(cfdi.Datos{Rfc: "EKU9003173C9", RegistroPatronal: "B5510768108"})
	})
	ok("sin deducciones", func(c *cfdi.Comprobante) {
		n := nom12(c)
		n.Deducciones, n.TotalDeducciones = nil, ""
		c.Descuento, c.Conceptos.Concepto[0].Descuento, c.Total = "", "", "7650.00"
	})
	ok("solo otros pagos", func(c *cfdi.Comprobante) {
		n := nom12(c)
		n.Percepciones, n.TotalPercepciones, n.Deducciones, n.TotalDeducciones = nil, "", nil, ""
		c.Descuento, c.Conceptos.Concepto[0].Descuento = "", ""
		c.SubTotal, c.Total = "50.00", "50.00"
		k := &c.Conceptos.Concepto[0]
		k.ValorUnitario, k.Importe = "50.00", "50.00"
	})
	ok("extraordinaria con aguinaldo, separación y CLABE de monedero", func(c *cfdi.Comprobante) {
		n := nom12(c)
		n.TipoNomina = "E"
		n.Receptor.PeriodicidadPago = "99"
		n.Receptor.CuentaBancaria = "MONEDERO_12345"
		p := n.Percepciones
		p.Percepcion = append(p.Percepcion, cfdi.Percepcion{TipoPercepcion: "025", Clave: "025", Concepto: "Indemnización",
			ImporteGravado: "1000.00", ImporteExento: "0.00"})
		p.TotalSeparacionIndemnizacion, p.TotalGravado = "1000.00", "8300.00"
		p.SeparacionIndemnizacion = &cfdi.SeparacionIndemnizacion{TotalPagado: "1000.00", NumAniosServicio: "6",
			UltimoSueldoMensOrd: "15000.00", IngresoAcumulable: "1000.00", IngresoNoAcumulable: "0.00"}
		n.TotalPercepciones = "8600.00"
		c.SubTotal, c.Total = "8650.00", "7750.00"
		k := &c.Conceptos.Concepto[0]
		k.ValorUnitario, k.Importe = "8650.00", "8650.00"
	})
	ok("persona física con CURP, cuenta de 10 dígitos con banco y subcontratación", func(c *cfdi.Comprobante) {
		c.Emisor.Rfc = "XIQB891116QE4"
		n := nom12(c)
		n.Emisor.Curp = "XIQB891116MDFMZR02"
		n.Receptor.CuentaBancaria, n.Receptor.Banco = "1234567890", "002"
		n.Receptor.SubContratacion = []cfdi.SubContratacion{{RfcLabora: "URE180429TM6", PorcentajeTiempo: "60.5"},
			{RfcLabora: "EKU9003173C9", PorcentajeTiempo: "39.5"}}
	})
	ok("incapacidad con deducción 006 y entidad SNCF", func(c *cfdi.Comprobante) {
		n := nom12(c)
		d := n.Deducciones
		d.Deduccion = append(d.Deduccion, cfdi.Deduccion{TipoDeduccion: "006", Clave: "006", Concepto: "Incapacidad", Importe: "100.00"})
		d.TotalOtrasDeducciones = "300.00"
		n.TotalDeducciones = "1000.00"
		n.Incapacidades = &cfdi.Incapacidades{Incapacidad: []cfdi.Incapacidad{{DiasIncapacidad: "2", TipoIncapacidad: "02", ImporteMonetario: "100.00"}}}
		c.Descuento, c.Conceptos.Concepto[0].Descuento, c.Total = "1000.00", "1000.00", "6650.00"
		n.Emisor.EntidadSNCF = &cfdi.EntidadSNCF{OrigenRecurso: "IM", MontoRecursoPropio: "1000.00"}
	})
	ok("varias deducciones 006 contra la suma de incapacidades", func(c *cfdi.Comprobante) {
		n := nom12(c)
		d := n.Deducciones
		d.Deduccion = append(d.Deduccion,
			cfdi.Deduccion{TipoDeduccion: "006", Clave: "006", Concepto: "Incapacidad", Importe: "100.00"},
			cfdi.Deduccion{TipoDeduccion: "006", Clave: "006B", Concepto: "Incapacidad", Importe: "50.00"})
		d.TotalOtrasDeducciones = "350.00"
		n.TotalDeducciones = "1050.00"
		n.Incapacidades = &cfdi.Incapacidades{Incapacidad: []cfdi.Incapacidad{
			{DiasIncapacidad: "2", TipoIncapacidad: "02", ImporteMonetario: "120.00"},
			{DiasIncapacidad: "1", TipoIncapacidad: "02", ImporteMonetario: "30.00"}}}
		c.Descuento, c.Conceptos.Concepto[0].Descuento, c.Total = "1050.00", "1050.00", "6600.00"
	})
	ok("compensación de saldo a favor", func(c *cfdi.Comprobante) {
		n := nom12(c)
		n.OtrosPagos.OtroPago = append(n.OtrosPagos.OtroPago, cfdi.OtroPago{TipoOtroPago: "004", Clave: "004", Concepto: "Saldo a favor",
			Importe: "10.00", CompensacionSaldosAFavor: &cfdi.CompensacionSaldosAFavor{SaldoAFavor: "100.00", Anio: "2025", RemanenteSalFav: "90.00"}})
		n.TotalOtrosPagos = "60.00"
		c.SubTotal, c.Total = "7660.00", "6760.00"
		k := &c.Conceptos.Concepto[0]
		k.ValorUnitario, k.Importe = "7660.00", "7660.00"
	})
}

func TestNominaRechazos(t *testing.T) {
	const R = "Complemento.Nomina.Receptor"
	const P = "Complemento.Nomina.Percepciones"
	const D = "Complemento.Nomina.Deducciones"
	const O = "Complemento.Nomina.OtrosPagos.OtroPago[0]"
	correr(t, []caso{
		// Comprobante
		{"forma de pago", nom, func(c *cfdi.Comprobante) { c.FormaPago = "99" }, "@FormaPago", "no debe registrarse"},
		{"moneda", nom, func(c *cfdi.Comprobante) { c.Moneda = "USD" }, "@Moneda", "valor no permitido"},
		{"método", nom, func(c *cfdi.Comprobante) { c.MetodoPago = "PPD" }, "@MetodoPago", "valor no permitido"},
		{"impuestos", nom, func(c *cfdi.Comprobante) { c.Impuestos = &cfdi.Impuestos{} }, "Impuestos", "no debe registrarse"},
		{"información global", nom, func(c *cfdi.Comprobante) {
			c.InformacionGlobal = &cfdi.InformacionGlobal{Periodicidad: "01", Meses: "01", Anio: "2026"}
		}, "InformacionGlobal", "recibo de nómina"},
		{"relación 01", nom, func(c *cfdi.Comprobante) {
			c.CfdiRelacionados = []cfdi.CfdiRelacionados{{TipoRelacion: "01", CfdiRelacionado: []cfdi.CfdiRelacionado{{UUID: "6F1C2B0E-3A4D-4E5F-8A9B-0C1D2E3F4A5B"}}}}
		}, "CfdiRelacionados[0].@TipoRelacion", "valor no permitido"},
		{"uso", nom, func(c *cfdi.Comprobante) { c.Receptor.UsoCFDI = "G03" }, "Receptor.@UsoCFDI", "valor no permitido"},
		{"receptor moral", nom, func(c *cfdi.Comprobante) { c.Receptor.Rfc = "URE180429TM6" }, "Receptor.@Rfc", "persona física"},
		{"subtotal", nom, func(c *cfdi.Comprobante) { c.SubTotal = "7600.00" }, "@SubTotal", "calculado"},
		{"total", nom, func(c *cfdi.Comprobante) { c.Total = "6750.01" }, "@Total", "calculado"},
		{"descuento sin deducciones", nom, func(c *cfdi.Comprobante) {
			nom12(c).Deducciones, nom12(c).TotalDeducciones = nil, ""
		}, "@Descuento", "no hay deducciones"},
		{"total negativo", nom, func(c *cfdi.Comprobante) {
			n := nom12(c)
			n.Deducciones.Deduccion[1].Importe, n.Deducciones.TotalImpuestosRetenidos, n.TotalDeducciones = "9000.00", "9000.00", "9200.00"
		}, "@Total", "no puede ser negativo"},
		// Concepto
		{"dos conceptos", nom, func(c *cfdi.Comprobante) {
			c.Conceptos.Concepto = append(c.Conceptos.Concepto, c.Conceptos.Concepto[0])
		}, "Conceptos.Concepto", "exactamente un concepto"},
		{"clave", nom, func(c *cfdi.Comprobante) { c.Conceptos.Concepto[0].ClaveProdServ = "84111506" }, "Conceptos.Concepto[0].@ClaveProdServ", "valor no permitido"},
		{"descripción", nom, func(c *cfdi.Comprobante) { c.Conceptos.Concepto[0].Descripcion = "Nómina" }, "Conceptos.Concepto[0].@Descripcion", "valor no permitido"},
		{"unidad", nom, func(c *cfdi.Comprobante) { c.Conceptos.Concepto[0].Unidad = "Actividad" }, "Conceptos.Concepto[0].@Unidad", "no debe registrarse"},
		{"impuestos del concepto", nom, func(c *cfdi.Comprobante) {
			c.Conceptos.Concepto[0].Impuestos = &cfdi.ImpuestosConcepto{}
		}, "Conceptos.Concepto[0]", "no lleva impuestos"},
		{"valor unitario", nom, func(c *cfdi.Comprobante) { c.Conceptos.Concepto[0].ValorUnitario = "7600.00" }, "Conceptos.Concepto[0].@ValorUnitario", "calculado"},
		{"descuento del concepto", nom, func(c *cfdi.Comprobante) { c.Conceptos.Concepto[0].Descuento = "" }, "Conceptos.Concepto[0].@Descuento", "obligatorio"},
		// Nomina
		{"versión", nom, func(c *cfdi.Comprobante) { nom12(c).Version = "1.1" }, "Complemento.Nomina.@Version", "valor no permitido"},
		{"sin complemento", nom, func(c *cfdi.Comprobante) { c.Complemento.Nomina = nil }, "Complemento.Nomina", "recibo de nómina"},
		{"fechas", nom, func(c *cfdi.Comprobante) { nom12(c).FechaInicialPago = "2026-12-01" }, "Complemento.Nomina.@FechaInicialPago", "menor o igual"},
		{"fecha mal", nom, func(c *cfdi.Comprobante) { nom12(c).FechaPago = "30/11/2026" }, "Complemento.Nomina.@FechaPago", "formato"},
		{"días con 4 decimales", nom, func(c *cfdi.Comprobante) { nom12(c).NumDiasPagados = "15.0001" }, "Complemento.Nomina.@NumDiasPagados", "decimales"},
		{"días de más", nom, func(c *cfdi.Comprobante) { nom12(c).NumDiasPagados = "36161" }, "Complemento.Nomina.@NumDiasPagados", "36160"},
		{"días faltan", nom, func(c *cfdi.Comprobante) { nom12(c).NumDiasPagados = "" }, "Complemento.Nomina.@NumDiasPagados", "obligatorio"},
		{"total percepciones", nom, func(c *cfdi.Comprobante) { nom12(c).TotalPercepciones = "7000.00" }, "Complemento.Nomina.@TotalPercepciones", "calculado"},
		{"total otros pagos sin nodo", nom, func(c *cfdi.Comprobante) { nom12(c).OtrosPagos = nil }, "Complemento.Nomina.@TotalOtrosPagos", "no hay OtrosPagos"},
		{"sin percepciones ni otros pagos", nom, func(c *cfdi.Comprobante) {
			n := nom12(c)
			n.Percepciones, n.OtrosPagos, n.TotalPercepciones, n.TotalOtrosPagos = nil, nil, "", ""
		}, "Complemento.Nomina", "percepciones u otros pagos"},
		{"ordinaria con 99", nom, func(c *cfdi.Comprobante) { nom12(c).Receptor.PeriodicidadPago = "99" }, R + ".@PeriodicidadPago", "ordinaria"},
		{"extraordinaria sin 99", nom, func(c *cfdi.Comprobante) { nom12(c).TipoNomina = "E" }, R + ".@PeriodicidadPago", "extraordinaria"},
		// Emisor del complemento
		{"curp de persona moral", nom, func(c *cfdi.Comprobante) { nom12(c).Emisor.Curp = "XIQB891116MDFMZR02" }, "Complemento.Nomina.Emisor.@Curp", "persona moral"},
		{"falta curp persona física", nom, func(c *cfdi.Comprobante) { c.Emisor.Rfc = "XIQB891116QE4" }, "Complemento.Nomina.Emisor.@Curp", "obligatorio"},
		{"curp del emisor mal", nom, func(c *cfdi.Comprobante) {
			c.Emisor.Rfc = "XIQB891116QE4"
			nom12(c).Emisor.Curp = "XIQB891116"
		}, "Complemento.Nomina.Emisor.@Curp", "CURP inválida"},
		{"sin registro patronal", nom, func(c *cfdi.Comprobante) { nom12(c).Emisor.RegistroPatronal = "" }, "Complemento.Nomina.Emisor.@RegistroPatronal", "registro patronal"},
		{"rfc patrón origen", nom, func(c *cfdi.Comprobante) { nom12(c).Emisor.RfcPatronOrigen = "X" }, "Complemento.Nomina.Emisor.@RfcPatronOrigen", "RFC inválido"},
		{"SNCF mixto excede", nom, func(c *cfdi.Comprobante) {
			nom12(c).Emisor.EntidadSNCF = &cfdi.EntidadSNCF{OrigenRecurso: "IM", MontoRecursoPropio: "7650.00"}
		}, "Complemento.Nomina.Emisor.EntidadSNCF.@MontoRecursoPropio", "menor"},
		{"SNCF propio con monto", nom, func(c *cfdi.Comprobante) {
			nom12(c).Emisor.EntidadSNCF = &cfdi.EntidadSNCF{OrigenRecurso: "IP", MontoRecursoPropio: "1.00"}
		}, "Complemento.Nomina.Emisor.EntidadSNCF.@MontoRecursoPropio", "IM"},
		// Receptor del complemento
		{"sin receptor", nom, func(c *cfdi.Comprobante) { nom12(c).Receptor = nil }, R, "obligatorio"},
		{"curp", nom, func(c *cfdi.Comprobante) { nom12(c).Receptor.Curp = "XIQB891116MXXMZR02" }, R + ".@Curp", "CURP inválida"},
		{"régimen con contrato laboral", nom, func(c *cfdi.Comprobante) { nom12(c).Receptor.TipoRegimen = "09" }, R + ".@TipoRegimen", "02, 03 o 04"},
		{"régimen con contrato 09", nom, func(c *cfdi.Comprobante) {
			r := nom12(c).Receptor
			r.TipoContrato = "09"
			r.NumSeguridadSocial, r.FechaInicioRelLaboral, r.Antiguedad, r.RiesgoPuesto, r.SalarioDiarioIntegrado = "", "", "", "", ""
		}, R + ".@TipoRegimen", "05 a 99"},
		{"seguridad social sin registro", nom, func(c *cfdi.Comprobante) { nom12(c).Receptor.TipoContrato, nom12(c).Receptor.TipoRegimen = "99", "09" }, R + ".@NumSeguridadSocial", "registro patronal"},
		{"falta NSS", nom, func(c *cfdi.Comprobante) { nom12(c).Receptor.NumSeguridadSocial = "" }, R + ".@NumSeguridadSocial", "obligatorio"},
		{"sindicalizado", nom, func(c *cfdi.Comprobante) { nom12(c).Receptor.Sindicalizado = "Si" }, R + ".@Sindicalizado", "valor no permitido"},
		{"entidad", nom, func(c *cfdi.Comprobante) { nom12(c).Receptor.ClaveEntFed = "TX" }, R + ".@ClaveEntFed", "no existe"},
		{"num empleado largo", nom, func(c *cfdi.Comprobante) { nom12(c).Receptor.NumEmpleado = "1234567890123456" }, R + ".@NumEmpleado", "15"},
		{"inicio después del periodo", nom, func(c *cfdi.Comprobante) { nom12(c).Receptor.FechaInicioRelLaboral = "2026-12-01" }, R + ".@FechaInicioRelLaboral", "menor o igual"},
		{"antigüedad formato", nom, func(c *cfdi.Comprobante) { nom12(c).Receptor.Antiguedad = "360W" }, R + ".@Antigüedad", "formato"},
		{"antigüedad de más", nom, func(c *cfdi.Comprobante) { nom12(c).Receptor.Antiguedad = "P362W" }, R + ".@Antigüedad", "mayor"},
		{"antigüedad años de más", nom, func(c *cfdi.Comprobante) { nom12(c).Receptor.Antiguedad = "P7Y1D" }, R + ".@Antigüedad", "mayor"},
		{"clabe", nom, func(c *cfdi.Comprobante) { nom12(c).Receptor.CuentaBancaria = "002215911558451272" }, R + ".@CuentaBancaria", "dígito"},
		{"clabe con banco", nom, func(c *cfdi.Comprobante) { nom12(c).Receptor.Banco = "002" }, R + ".@Banco", "CLABE"},
		{"cuenta sin banco", nom, func(c *cfdi.Comprobante) { nom12(c).Receptor.CuentaBancaria = "12345678901" }, R + ".@Banco", "obligatorio"},
		{"cuenta de 17 dígitos", nom, func(c *cfdi.Comprobante) { nom12(c).Receptor.CuentaBancaria = "00221591155845127" }, R + ".@CuentaBancaria", "formato"},
		{"cuenta mal", nom, func(c *cfdi.Comprobante) { nom12(c).Receptor.CuentaBancaria = "123-45" }, R + ".@CuentaBancaria", "formato"},
		{"subcontratación ≠ 100", nom, func(c *cfdi.Comprobante) {
			nom12(c).Receptor.SubContratacion = []cfdi.SubContratacion{{RfcLabora: "URE180429TM6", PorcentajeTiempo: "90"}}
		}, R + ".SubContratacion", "100"},
		// Percepciones
		{"total sueldos", nom, func(c *cfdi.Comprobante) { nom12(c).Percepciones.TotalSueldos = "7000.00" }, P + ".@TotalSueldos", "calculado"},
		{"total gravado", nom, func(c *cfdi.Comprobante) { nom12(c).Percepciones.TotalGravado = "7000.00" }, P + ".@TotalGravado", "calculado"},
		{"total exento", nom, func(c *cfdi.Comprobante) { nom12(c).Percepciones.TotalExento = "0.00" }, P + ".@TotalExento", "calculado"},
		{"separación sin percepción", nom, func(c *cfdi.Comprobante) { nom12(c).Percepciones.TotalSeparacionIndemnizacion = "1.00" }, P + ".@TotalSeparacionIndemnizacion", "022"},
		{"percepción en cero", nom, func(c *cfdi.Comprobante) {
			nom12(c).Percepciones.Percepcion[0].ImporteGravado = "0.00"
		}, P + ".Percepcion[0]", "mayor que cero"},
		{"tres decimales", nom, func(c *cfdi.Comprobante) { nom12(c).Percepciones.Percepcion[0].ImporteGravado = "7000.001" }, P + ".Percepcion[0].@ImporteGravado", "decimales"},
		{"clave corta", nom, func(c *cfdi.Comprobante) { nom12(c).Percepciones.Percepcion[0].Clave = "01" }, P + ".Percepcion[0].@Clave", "3 a 15"},
		{"019 sin horas", nom, func(c *cfdi.Comprobante) { nom12(c).Percepciones.Percepcion[1].HorasExtra = nil }, P + ".Percepcion[1].HorasExtra", "019"},
		{"horas en sueldo", nom, func(c *cfdi.Comprobante) {
			nom12(c).Percepciones.Percepcion[0].HorasExtra = nom12(c).Percepciones.Percepcion[1].HorasExtra
		}, P + ".Percepcion[0].HorasExtra", "solo aplica"},
		{"horas cero", nom, func(c *cfdi.Comprobante) { nom12(c).Percepciones.Percepcion[1].HorasExtra[0].Dias = "0" }, P + ".Percepcion[1].HorasExtra[0].@Dias", "entero"},
		{"acciones sin 045", nom, func(c *cfdi.Comprobante) {
			nom12(c).Percepciones.Percepcion[0].AccionesOTitulos = &cfdi.AccionesOTitulos{ValorMercado: "1", PrecioAlOtorgarse: "1"}
		}, P + ".Percepcion[0].AccionesOTitulos", "045"},
		{"045 sin acciones", nom, func(c *cfdi.Comprobante) { nom12(c).Percepciones.Percepcion[0].TipoPercepcion = "045" }, P + ".Percepcion[0].AccionesOTitulos", "obligatorio"},
		{"014 sin incapacidades", nom, func(c *cfdi.Comprobante) { nom12(c).Percepciones.Percepcion[0].TipoPercepcion = "014" }, "Complemento.Nomina.Incapacidades", "014"},
		{"014 no cuadra", nom, func(c *cfdi.Comprobante) {
			nom12(c).Percepciones.Percepcion[0].TipoPercepcion = "014"
			nom12(c).Incapacidades = &cfdi.Incapacidades{Incapacidad: []cfdi.Incapacidad{{DiasIncapacidad: "1", TipoIncapacidad: "01", ImporteMonetario: "1.00"}}}
		}, P, "ImporteMonetario"},
		{"014 con incapacidad sin importe", nom, func(c *cfdi.Comprobante) {
			nom12(c).Percepciones.Percepcion[0].TipoPercepcion = "014"
			nom12(c).Incapacidades = &cfdi.Incapacidades{Incapacidad: []cfdi.Incapacidad{{DiasIncapacidad: "2", TipoIncapacidad: "01"}}}
		}, "Complemento.Nomina.Incapacidades.Incapacidad[0].@ImporteMonetario", "obligatorio"},
		{"006 no cuadra", nom, func(c *cfdi.Comprobante) {
			nom12(c).Deducciones.Deduccion[0].TipoDeduccion = "006"
			nom12(c).Incapacidades = &cfdi.Incapacidades{Incapacidad: []cfdi.Incapacidad{{DiasIncapacidad: "1", TipoIncapacidad: "01", ImporteMonetario: "1.00"}}}
		}, D, "ImporteMonetario"},
		{"039 y 044 juntas", nom, func(c *cfdi.Comprobante) {
			p := nom12(c).Percepciones
			p.Percepcion[0].TipoPercepcion = "039"
			p.Percepcion[1].TipoPercepcion = "044"
			p.JubilacionPensionRetiro = &cfdi.JubilacionPensionRetiro{TotalUnaExhibicion: "1.00", IngresoAcumulable: "0", IngresoNoAcumulable: "0"}
		}, P + ".Percepcion", "no se pueden combinar"},
		{"separación sin nodo", nom, func(c *cfdi.Comprobante) {
			p := nom12(c).Percepciones
			p.Percepcion[0].TipoPercepcion = "025"
		}, P + ".SeparacionIndemnizacion", "obligatorio"},
		{"nodo separación sobrante", nom, func(c *cfdi.Comprobante) {
			nom12(c).Percepciones.SeparacionIndemnizacion = &cfdi.SeparacionIndemnizacion{}
		}, P + ".SeparacionIndemnizacion", "solo aplica"},
		{"039 con parcialidad", nom, func(c *cfdi.Comprobante) {
			p := nom12(c).Percepciones
			p.Percepcion[0].TipoPercepcion = "039"
			p.JubilacionPensionRetiro = &cfdi.JubilacionPensionRetiro{TotalUnaExhibicion: "7000.00", TotalParcialidad: "1.00",
				IngresoAcumulable: "0", IngresoNoAcumulable: "0"}
		}, P + ".JubilacionPensionRetiro.@TotalParcialidad", "039"},
		{"044 sin monto diario", nom, func(c *cfdi.Comprobante) {
			p := nom12(c).Percepciones
			p.Percepcion[0].TipoPercepcion = "044"
			p.JubilacionPensionRetiro = &cfdi.JubilacionPensionRetiro{TotalParcialidad: "7000.00", IngresoAcumulable: "0", IngresoNoAcumulable: "0"}
		}, P + ".JubilacionPensionRetiro.@MontoDiario", "obligatorio"},
		{"jubilación sin nodo", nom, func(c *cfdi.Comprobante) { nom12(c).Percepciones.Percepcion[0].TipoPercepcion = "044" }, P + ".JubilacionPensionRetiro", "obligatorio"},
		{"nodo jubilación sobrante", nom, func(c *cfdi.Comprobante) {
			nom12(c).Percepciones.JubilacionPensionRetiro = &cfdi.JubilacionPensionRetiro{}
		}, P + ".JubilacionPensionRetiro", "solo aplica"},
		{"separación incompleta", nom, func(c *cfdi.Comprobante) {
			p := nom12(c).Percepciones
			p.Percepcion[0].TipoPercepcion = "023"
			p.SeparacionIndemnizacion = &cfdi.SeparacionIndemnizacion{TotalPagado: "7000.00", NumAniosServicio: "x"}
		}, P + ".SeparacionIndemnizacion.@NumAñosServicio", "entero"},
		{"sin percepción", nom, func(c *cfdi.Comprobante) { nom12(c).Percepciones.Percepcion = nil }, P + ".Percepcion", "obligatorio"},
		// Deducciones
		{"isr", nom, func(c *cfdi.Comprobante) { nom12(c).Deducciones.TotalImpuestosRetenidos = "600.00" }, D + ".@TotalImpuestosRetenidos", "calculado"},
		{"isr sin 002", nom, func(c *cfdi.Comprobante) { nom12(c).Deducciones.Deduccion[1].TipoDeduccion = "004" }, D + ".@TotalImpuestosRetenidos", "002"},
		{"otras deducciones", nom, func(c *cfdi.Comprobante) { nom12(c).Deducciones.TotalOtrasDeducciones = "" }, D + ".@TotalOtrasDeducciones", "obligatorio"},
		{"deducción en cero", nom, func(c *cfdi.Comprobante) { nom12(c).Deducciones.Deduccion[0].Importe = "0.00" }, D + ".Deduccion[0].@Importe", "mayor que cero"},
		{"006 sin incapacidad", nom, func(c *cfdi.Comprobante) { nom12(c).Deducciones.Deduccion[0].TipoDeduccion = "006" }, "Complemento.Nomina.Incapacidades", "006"},
		{"tipo deducción", nom, func(c *cfdi.Comprobante) { nom12(c).Deducciones.Deduccion[0].TipoDeduccion = "999" }, D + ".Deduccion[0].@TipoDeduccion", "no existe"},
		{"sin deducción", nom, func(c *cfdi.Comprobante) { nom12(c).Deducciones.Deduccion = nil }, D + ".Deduccion", "obligatorio"},
		// Otros pagos
		{"subsidio faltante", nom, func(c *cfdi.Comprobante) { nom12(c).OtrosPagos.OtroPago[0].SubsidioAlEmpleo = nil }, O + ".SubsidioAlEmpleo", "002"},
		{"subsidio menor", nom, func(c *cfdi.Comprobante) { nom12(c).OtrosPagos.OtroPago[0].SubsidioAlEmpleo.SubsidioCausado = "10.00" }, O + ".SubsidioAlEmpleo.@SubsidioCausado", "mayor o igual"},
		{"subsidio sin régimen de sueldos", nom, func(c *cfdi.Comprobante) { nom12(c).Receptor.TipoRegimen = "03" }, R + ".@TipoRegimen", "subsidio"},
		{"subsidio en otro tipo", nom, func(c *cfdi.Comprobante) { nom12(c).OtrosPagos.OtroPago[0].TipoOtroPago = "003" }, O + ".SubsidioAlEmpleo", "solo aplica"},
		{"otro pago en cero", nom, func(c *cfdi.Comprobante) { nom12(c).OtrosPagos.OtroPago[0].Importe = "0.00" }, O + ".@Importe", "mayor que cero"},
		{"004 sin compensación", nom, func(c *cfdi.Comprobante) {
			o := &nom12(c).OtrosPagos.OtroPago[0]
			o.TipoOtroPago, o.SubsidioAlEmpleo = "004", nil
		}, O + ".CompensacionSaldosAFavor", "obligatorio"},
		{"compensación sin 004", nom, func(c *cfdi.Comprobante) {
			nom12(c).OtrosPagos.OtroPago[0].CompensacionSaldosAFavor = &cfdi.CompensacionSaldosAFavor{}
		}, O + ".CompensacionSaldosAFavor", "solo aplica"},
		{"compensación año", nom, func(c *cfdi.Comprobante) {
			o := &nom12(c).OtrosPagos.OtroPago[0]
			o.TipoOtroPago, o.SubsidioAlEmpleo = "004", nil
			o.CompensacionSaldosAFavor = &cfdi.CompensacionSaldosAFavor{SaldoAFavor: "10.00", Anio: "2026", RemanenteSalFav: "20.00"}
		}, O + ".CompensacionSaldosAFavor.@Año", "ejercicio anterior"},
		{"compensación saldo", nom, func(c *cfdi.Comprobante) {
			o := &nom12(c).OtrosPagos.OtroPago[0]
			o.TipoOtroPago, o.SubsidioAlEmpleo = "004", nil
			o.CompensacionSaldosAFavor = &cfdi.CompensacionSaldosAFavor{SaldoAFavor: "10.00", Anio: "2025", RemanenteSalFav: "20.00"}
		}, O + ".CompensacionSaldosAFavor.@SaldoAFavor", "RemanenteSalFav"},
		{"sin otro pago", nom, func(c *cfdi.Comprobante) { nom12(c).OtrosPagos.OtroPago = nil }, "Complemento.Nomina.OtrosPagos.OtroPago", "obligatorio"},
		// Incapacidades
		{"incapacidad", nom, func(c *cfdi.Comprobante) {
			nom12(c).Incapacidades = &cfdi.Incapacidades{Incapacidad: []cfdi.Incapacidad{{DiasIncapacidad: "01", TipoIncapacidad: "09"}}}
		}, "Complemento.Nomina.Incapacidades.Incapacidad[0].@DiasIncapacidad", "entero"},
		{"incapacidades vacías", nom, func(c *cfdi.Comprobante) { nom12(c).Incapacidades = &cfdi.Incapacidades{} }, "Complemento.Nomina.Incapacidades.Incapacidad", "obligatorio"},
		// Complementos cruzados
		{"nómina en ingreso", ing, func(c *cfdi.Comprobante) { c.Complemento = &cfdi.Complemento{Nomina: &cfdi.Nomina{}} }, "Complemento.Nomina", "no corresponde"},
	})
}

// Un solo error por campo: sin duplicados ni reglas contradictorias.
func TestNominaSinErroresRepetidos(t *testing.T) {
	contar := func(t *testing.T, c *cfdi.Comprobante, path string) (n int, todos []apperr.Field) {
		t.Helper()
		err := validador().Validate(context.Background(), emisor.Nomina, c)
		if err == nil {
			t.Fatal("se esperaba error")
		}
		for _, f := range apperr.As(err).Fields {
			if f.Path == path {
				n++
			}
		}
		return n, apperr.As(err).Fields
	}
	t.Run("sin FechaInicioRelLaboral", func(t *testing.T) {
		c := vector(t, nom)
		nom12(c).Receptor.FechaInicioRelLaboral = ""
		if n, fs := contar(t, c, "Complemento.Nomina.Receptor.@FechaInicioRelLaboral"); n != 1 {
			t.Fatalf("%d errores: %+v", n, fs)
		}
	})
	t.Run("039 y 044 sin errores contradictorios", func(t *testing.T) {
		c := vector(t, nom)
		p := nom12(c).Percepciones
		p.Percepcion[0].TipoPercepcion = "039"
		p.Percepcion[1].TipoPercepcion = "044"
		p.JubilacionPensionRetiro = &cfdi.JubilacionPensionRetiro{TotalUnaExhibicion: "1.00", IngresoAcumulable: "0", IngresoNoAcumulable: "0"}
		const j = "Complemento.Nomina.Percepciones.JubilacionPensionRetiro"
		for _, campo := range []string{".@TotalUnaExhibicion", ".@TotalParcialidad", ".@MontoDiario"} {
			if n, fs := contar(t, c, j+campo); n != 0 {
				t.Fatalf("%s: %+v", campo, fs)
			}
		}
	})
}
