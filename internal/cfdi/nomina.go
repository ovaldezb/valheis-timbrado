package cfdi

// Nomina es el complemento de recibo de nómina 1.2. El orden de los campos sigue nomina12.xsd.
type Nomina struct {
	Xmlns string `xml:"xmlns:nomina12,attr"`

	Version           string `xml:"Version,attr"`
	TipoNomina        string `xml:"TipoNomina,attr"`
	FechaPago         string `xml:"FechaPago,attr"`
	FechaInicialPago  string `xml:"FechaInicialPago,attr"`
	FechaFinalPago    string `xml:"FechaFinalPago,attr"`
	NumDiasPagados    string `xml:"NumDiasPagados,attr"`
	TotalPercepciones string `xml:"TotalPercepciones,attr,omitempty"`
	TotalDeducciones  string `xml:"TotalDeducciones,attr,omitempty"`
	TotalOtrosPagos   string `xml:"TotalOtrosPagos,attr,omitempty"`

	Emisor        *NominaEmisor   `xml:"nomina12:Emisor"`
	Receptor      *NominaReceptor `xml:"nomina12:Receptor"`
	Percepciones  *Percepciones   `xml:"nomina12:Percepciones"`
	Deducciones   *Deducciones    `xml:"nomina12:Deducciones"`
	OtrosPagos    *OtrosPagos     `xml:"nomina12:OtrosPagos"`
	Incapacidades *Incapacidades  `xml:"nomina12:Incapacidades"`
}

type NominaEmisor struct {
	Curp             string `xml:"Curp,attr,omitempty"`
	RegistroPatronal string `xml:"RegistroPatronal,attr,omitempty"`
	RfcPatronOrigen  string `xml:"RfcPatronOrigen,attr,omitempty"`

	EntidadSNCF *EntidadSNCF `xml:"nomina12:EntidadSNCF"`
}

type EntidadSNCF struct {
	OrigenRecurso      string `xml:"OrigenRecurso,attr"`
	MontoRecursoPropio string `xml:"MontoRecursoPropio,attr,omitempty"`
}

type NominaReceptor struct {
	Curp                   string `xml:"Curp,attr"`
	NumSeguridadSocial     string `xml:"NumSeguridadSocial,attr,omitempty"`
	FechaInicioRelLaboral  string `xml:"FechaInicioRelLaboral,attr,omitempty"`
	Antiguedad             string `xml:"Antigüedad,attr,omitempty"`
	TipoContrato           string `xml:"TipoContrato,attr"`
	Sindicalizado          string `xml:"Sindicalizado,attr,omitempty"`
	TipoJornada            string `xml:"TipoJornada,attr,omitempty"`
	TipoRegimen            string `xml:"TipoRegimen,attr"`
	NumEmpleado            string `xml:"NumEmpleado,attr"`
	Departamento           string `xml:"Departamento,attr,omitempty"`
	Puesto                 string `xml:"Puesto,attr,omitempty"`
	RiesgoPuesto           string `xml:"RiesgoPuesto,attr,omitempty"`
	PeriodicidadPago       string `xml:"PeriodicidadPago,attr"`
	Banco                  string `xml:"Banco,attr,omitempty"`
	CuentaBancaria         string `xml:"CuentaBancaria,attr,omitempty"`
	SalarioBaseCotApor     string `xml:"SalarioBaseCotApor,attr,omitempty"`
	SalarioDiarioIntegrado string `xml:"SalarioDiarioIntegrado,attr,omitempty"`
	ClaveEntFed            string `xml:"ClaveEntFed,attr"`

	SubContratacion []SubContratacion `xml:"nomina12:SubContratacion"`
}

type SubContratacion struct {
	RfcLabora        string `xml:"RfcLabora,attr"`
	PorcentajeTiempo string `xml:"PorcentajeTiempo,attr"`
}

type Percepciones struct {
	TotalSueldos                 string `xml:"TotalSueldos,attr,omitempty"`
	TotalSeparacionIndemnizacion string `xml:"TotalSeparacionIndemnizacion,attr,omitempty"`
	TotalJubilacionPensionRetiro string `xml:"TotalJubilacionPensionRetiro,attr,omitempty"`
	TotalGravado                 string `xml:"TotalGravado,attr"`
	TotalExento                  string `xml:"TotalExento,attr"`

	Percepcion              []Percepcion             `xml:"nomina12:Percepcion"`
	JubilacionPensionRetiro *JubilacionPensionRetiro `xml:"nomina12:JubilacionPensionRetiro"`
	SeparacionIndemnizacion *SeparacionIndemnizacion `xml:"nomina12:SeparacionIndemnizacion"`
}

type Percepcion struct {
	TipoPercepcion string `xml:"TipoPercepcion,attr"`
	Clave          string `xml:"Clave,attr"`
	Concepto       string `xml:"Concepto,attr"`
	ImporteGravado string `xml:"ImporteGravado,attr"`
	ImporteExento  string `xml:"ImporteExento,attr"`

	AccionesOTitulos *AccionesOTitulos `xml:"nomina12:AccionesOTitulos"`
	HorasExtra       []HorasExtra      `xml:"nomina12:HorasExtra"`
}

type AccionesOTitulos struct {
	ValorMercado      string `xml:"ValorMercado,attr"`
	PrecioAlOtorgarse string `xml:"PrecioAlOtorgarse,attr"`
}

type HorasExtra struct {
	Dias          string `xml:"Dias,attr"`
	TipoHoras     string `xml:"TipoHoras,attr"`
	HorasExtra    string `xml:"HorasExtra,attr"`
	ImportePagado string `xml:"ImportePagado,attr"`
}

type JubilacionPensionRetiro struct {
	TotalUnaExhibicion  string `xml:"TotalUnaExhibicion,attr,omitempty"`
	TotalParcialidad    string `xml:"TotalParcialidad,attr,omitempty"`
	MontoDiario         string `xml:"MontoDiario,attr,omitempty"`
	IngresoAcumulable   string `xml:"IngresoAcumulable,attr"`
	IngresoNoAcumulable string `xml:"IngresoNoAcumulable,attr"`
}

type SeparacionIndemnizacion struct {
	TotalPagado         string `xml:"TotalPagado,attr"`
	NumAniosServicio    string `xml:"NumAñosServicio,attr"`
	UltimoSueldoMensOrd string `xml:"UltimoSueldoMensOrd,attr"`
	IngresoAcumulable   string `xml:"IngresoAcumulable,attr"`
	IngresoNoAcumulable string `xml:"IngresoNoAcumulable,attr"`
}

type Deducciones struct {
	TotalOtrasDeducciones   string `xml:"TotalOtrasDeducciones,attr,omitempty"`
	TotalImpuestosRetenidos string `xml:"TotalImpuestosRetenidos,attr,omitempty"`

	Deduccion []Deduccion `xml:"nomina12:Deduccion"`
}

type Deduccion struct {
	TipoDeduccion string `xml:"TipoDeduccion,attr"`
	Clave         string `xml:"Clave,attr"`
	Concepto      string `xml:"Concepto,attr"`
	Importe       string `xml:"Importe,attr"`
}

type OtrosPagos struct {
	OtroPago []OtroPago `xml:"nomina12:OtroPago"`
}

type OtroPago struct {
	TipoOtroPago string `xml:"TipoOtroPago,attr"`
	Clave        string `xml:"Clave,attr"`
	Concepto     string `xml:"Concepto,attr"`
	Importe      string `xml:"Importe,attr"`

	SubsidioAlEmpleo         *SubsidioAlEmpleo         `xml:"nomina12:SubsidioAlEmpleo"`
	CompensacionSaldosAFavor *CompensacionSaldosAFavor `xml:"nomina12:CompensacionSaldosAFavor"`
}

type SubsidioAlEmpleo struct {
	SubsidioCausado string `xml:"SubsidioCausado,attr"`
}

type CompensacionSaldosAFavor struct {
	SaldoAFavor     string `xml:"SaldoAFavor,attr"`
	Anio            string `xml:"Año,attr"`
	RemanenteSalFav string `xml:"RemanenteSalFav,attr"`
}

type Incapacidades struct {
	Incapacidad []Incapacidad `xml:"nomina12:Incapacidad"`
}

type Incapacidad struct {
	DiasIncapacidad  string `xml:"DiasIncapacidad,attr"`
	TipoIncapacidad  string `xml:"TipoIncapacidad,attr"`
	ImporteMonetario string `xml:"ImporteMonetario,attr,omitempty"`
}
