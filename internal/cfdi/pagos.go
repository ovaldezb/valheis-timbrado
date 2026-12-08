package cfdi

// Pagos es el complemento de recepción de pagos 2.0 (REP).
type Pagos struct {
	Xmlns string `xml:"xmlns:pago20,attr"`

	Version string `xml:"Version,attr"`

	Totales *Totales `xml:"pago20:Totales"`
	Pago    []Pago   `xml:"pago20:Pago"`
}

type Totales struct {
	TotalRetencionesIVA         string `xml:"TotalRetencionesIVA,attr,omitempty"`
	TotalRetencionesISR         string `xml:"TotalRetencionesISR,attr,omitempty"`
	TotalRetencionesIEPS        string `xml:"TotalRetencionesIEPS,attr,omitempty"`
	TotalTrasladosBaseIVA16     string `xml:"TotalTrasladosBaseIVA16,attr,omitempty"`
	TotalTrasladosImpuestoIVA16 string `xml:"TotalTrasladosImpuestoIVA16,attr,omitempty"`
	TotalTrasladosBaseIVA8      string `xml:"TotalTrasladosBaseIVA8,attr,omitempty"`
	TotalTrasladosImpuestoIVA8  string `xml:"TotalTrasladosImpuestoIVA8,attr,omitempty"`
	TotalTrasladosBaseIVA0      string `xml:"TotalTrasladosBaseIVA0,attr,omitempty"`
	TotalTrasladosImpuestoIVA0  string `xml:"TotalTrasladosImpuestoIVA0,attr,omitempty"`
	TotalTrasladosBaseIVAExento string `xml:"TotalTrasladosBaseIVAExento,attr,omitempty"`
	MontoTotalPagos             string `xml:"MontoTotalPagos,attr"`
}

type Pago struct {
	FechaPago       string `xml:"FechaPago,attr"`
	FormaDePagoP    string `xml:"FormaDePagoP,attr"`
	MonedaP         string `xml:"MonedaP,attr"`
	TipoCambioP     string `xml:"TipoCambioP,attr,omitempty"`
	Monto           string `xml:"Monto,attr"`
	NumOperacion    string `xml:"NumOperacion,attr,omitempty"`
	RfcEmisorCtaOrd string `xml:"RfcEmisorCtaOrd,attr,omitempty"`
	NomBancoOrdExt  string `xml:"NomBancoOrdExt,attr,omitempty"`
	CtaOrdenante    string `xml:"CtaOrdenante,attr,omitempty"`
	RfcEmisorCtaBen string `xml:"RfcEmisorCtaBen,attr,omitempty"`
	CtaBeneficiario string `xml:"CtaBeneficiario,attr,omitempty"`
	TipoCadPago     string `xml:"TipoCadPago,attr,omitempty"`
	CertPago        string `xml:"CertPago,attr,omitempty"`
	CadPago         string `xml:"CadPago,attr,omitempty"`
	SelloPago       string `xml:"SelloPago,attr,omitempty"`

	DoctoRelacionado []DoctoRelacionado `xml:"pago20:DoctoRelacionado"`
	ImpuestosP       *ImpuestosP        `xml:"pago20:ImpuestosP"`
}

type DoctoRelacionado struct {
	IdDocumento      string `xml:"IdDocumento,attr"`
	Serie            string `xml:"Serie,attr,omitempty"`
	Folio            string `xml:"Folio,attr,omitempty"`
	MonedaDR         string `xml:"MonedaDR,attr"`
	EquivalenciaDR   string `xml:"EquivalenciaDR,attr,omitempty"`
	NumParcialidad   string `xml:"NumParcialidad,attr"`
	ImpSaldoAnt      string `xml:"ImpSaldoAnt,attr"`
	ImpPagado        string `xml:"ImpPagado,attr"`
	ImpSaldoInsoluto string `xml:"ImpSaldoInsoluto,attr"`
	ObjetoImpDR      string `xml:"ObjetoImpDR,attr"`

	ImpuestosDR *ImpuestosDR `xml:"pago20:ImpuestosDR"`
}

// ImpuestosDR: Retenciones antes que Traslados, como en el XSD.
type ImpuestosDR struct {
	RetencionesDR *RetencionesDR `xml:"pago20:RetencionesDR"`
	TrasladosDR   *TrasladosDR   `xml:"pago20:TrasladosDR"`
}

type RetencionesDR struct {
	RetencionDR []ImpuestoDR `xml:"pago20:RetencionDR"`
}

type TrasladosDR struct {
	TrasladoDR []ImpuestoDR `xml:"pago20:TrasladoDR"`
}

type ImpuestoDR struct {
	BaseDR       string `xml:"BaseDR,attr"`
	ImpuestoDR   string `xml:"ImpuestoDR,attr"`
	TipoFactorDR string `xml:"TipoFactorDR,attr"`
	TasaOCuotaDR string `xml:"TasaOCuotaDR,attr,omitempty"`
	ImporteDR    string `xml:"ImporteDR,attr,omitempty"`
}

type ImpuestosP struct {
	RetencionesP *RetencionesP `xml:"pago20:RetencionesP"`
	TrasladosP   *TrasladosP   `xml:"pago20:TrasladosP"`
}

type RetencionesP struct {
	RetencionP []RetencionP `xml:"pago20:RetencionP"`
}

type RetencionP struct {
	ImpuestoP string `xml:"ImpuestoP,attr"`
	ImporteP  string `xml:"ImporteP,attr"`
}

type TrasladosP struct {
	TrasladoP []TrasladoP `xml:"pago20:TrasladoP"`
}

type TrasladoP struct {
	BaseP       string `xml:"BaseP,attr"`
	ImpuestoP   string `xml:"ImpuestoP,attr"`
	TipoFactorP string `xml:"TipoFactorP,attr"`
	TasaOCuotaP string `xml:"TasaOCuotaP,attr,omitempty"`
	ImporteP    string `xml:"ImporteP,attr,omitempty"`
}
