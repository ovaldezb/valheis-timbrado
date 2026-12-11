// Package cfdi modela el CFDI 4.0 y sus complementos (Carta Porte 3.1, Pagos 2.0 y Nómina 1.2).
//
// Un solo juego de structs sirve para las dos representaciones:
//   - XML del Anexo 20: el tag `xml` da el nombre con prefijo y el orden de los campos sigue la
//     secuencia de los XSD del SAT (el orden de los elementos es parte del esquema).
//   - JSON de entrada: se deriva del mismo tag. Un atributo `Total,attr` se lee de "@Total"; un
//     elemento `cfdi:Emisor` se lee de "Emisor" (el prefijo es opcional en la entrada, ver Decode).
//
// Todos los valores son cadenas: los importes se interpretan con money.Decimal al validar y nunca
// pasan por float.
package cfdi

import "encoding/xml"

// Namespaces y esquemas del SAT.
const (
	NSCfdi        = "http://www.sat.gob.mx/cfd/4"
	XSDCfdi       = "http://www.sat.gob.mx/sitio_internet/cfd/4/cfdv40.xsd"
	NSCartaPorte  = "http://www.sat.gob.mx/CartaPorte31"
	XSDCartaPorte = "http://www.sat.gob.mx/sitio_internet/cfd/CartaPorte/CartaPorte31.xsd"
	NSPagos       = "http://www.sat.gob.mx/Pagos20"
	XSDPagos      = "http://www.sat.gob.mx/sitio_internet/cfd/Pagos/Pagos20.xsd"
	NSNomina      = "http://www.sat.gob.mx/nomina12"
	XSDNomina     = "http://www.sat.gob.mx/sitio_internet/cfd/nomina/nomina12.xsd"
	NSXsi         = "http://www.w3.org/2001/XMLSchema-instance"
)

// NoSoportado marca un nodo del Anexo 20 que el servicio no acepta (p. ej. transporte marítimo).
// Su sola presencia en la entrada es un error de validación con un mensaje claro.
type NoSoportado struct{}

// Comprobante es el nodo raíz cfdi:Comprobante.
type Comprobante struct {
	XMLName   xml.Name `xml:"cfdi:Comprobante"`
	XmlnsCfdi string   `xml:"xmlns:cfdi,attr"`
	XmlnsXsi  string   `xml:"xmlns:xsi,attr"`
	// Los namespaces de los complementos van en el nodo raíz: SW rechaza con CO1002 los que se
	// declaran en el propio complemento.
	XmlnsCartaPorte string `xml:"xmlns:cartaporte31,attr,omitempty"`
	XmlnsPagos      string `xml:"xmlns:pago20,attr,omitempty"`
	XmlnsNomina     string `xml:"xmlns:nomina12,attr,omitempty"`
	SchemaLocation  string `xml:"xsi:schemaLocation,attr"`

	Version           string `xml:"Version,attr"`
	Serie             string `xml:"Serie,attr,omitempty"`
	Folio             string `xml:"Folio,attr,omitempty"`
	Fecha             string `xml:"Fecha,attr"`
	Sello             string `xml:"Sello,attr"`
	FormaPago         string `xml:"FormaPago,attr,omitempty"`
	NoCertificado     string `xml:"NoCertificado,attr"`
	Certificado       string `xml:"Certificado,attr"`
	CondicionesDePago string `xml:"CondicionesDePago,attr,omitempty"`
	SubTotal          string `xml:"SubTotal,attr"`
	Descuento         string `xml:"Descuento,attr,omitempty"`
	Moneda            string `xml:"Moneda,attr"`
	TipoCambio        string `xml:"TipoCambio,attr,omitempty"`
	Total             string `xml:"Total,attr"`
	TipoDeComprobante string `xml:"TipoDeComprobante,attr"`
	Exportacion       string `xml:"Exportacion,attr"`
	MetodoPago        string `xml:"MetodoPago,attr,omitempty"`
	LugarExpedicion   string `xml:"LugarExpedicion,attr"`
	Confirmacion      string `xml:"Confirmacion,attr,omitempty"`

	InformacionGlobal *InformacionGlobal `xml:"cfdi:InformacionGlobal"`
	CfdiRelacionados  []CfdiRelacionados `xml:"cfdi:CfdiRelacionados"`
	Emisor            *Emisor            `xml:"cfdi:Emisor"`
	Receptor          *Receptor          `xml:"cfdi:Receptor"`
	Conceptos         *Conceptos         `xml:"cfdi:Conceptos"`
	Impuestos         *Impuestos         `xml:"cfdi:Impuestos"`
	Complemento       *Complemento       `xml:"cfdi:Complemento"`
	Addenda           *NoSoportado       `xml:"cfdi:Addenda"`
}

type InformacionGlobal struct {
	Periodicidad string `xml:"Periodicidad,attr"`
	Meses        string `xml:"Meses,attr"`
	Anio         string `xml:"Año,attr"`
}

type CfdiRelacionados struct {
	TipoRelacion    string            `xml:"TipoRelacion,attr"`
	CfdiRelacionado []CfdiRelacionado `xml:"cfdi:CfdiRelacionado"`
}

type CfdiRelacionado struct {
	UUID string `xml:"UUID,attr"`
}

type Emisor struct {
	Rfc              string `xml:"Rfc,attr"`
	Nombre           string `xml:"Nombre,attr"`
	RegimenFiscal    string `xml:"RegimenFiscal,attr"`
	FacAtrAdquirente string `xml:"FacAtrAdquirente,attr,omitempty"`
}

type Receptor struct {
	Rfc                     string `xml:"Rfc,attr"`
	Nombre                  string `xml:"Nombre,attr"`
	DomicilioFiscalReceptor string `xml:"DomicilioFiscalReceptor,attr"`
	ResidenciaFiscal        string `xml:"ResidenciaFiscal,attr,omitempty"`
	NumRegIdTrib            string `xml:"NumRegIdTrib,attr,omitempty"`
	RegimenFiscalReceptor   string `xml:"RegimenFiscalReceptor,attr"`
	UsoCFDI                 string `xml:"UsoCFDI,attr"`
}

type Conceptos struct {
	Concepto []Concepto `xml:"cfdi:Concepto"`
}

type Concepto struct {
	ClaveProdServ    string `xml:"ClaveProdServ,attr"`
	NoIdentificacion string `xml:"NoIdentificacion,attr,omitempty"`
	Cantidad         string `xml:"Cantidad,attr"`
	ClaveUnidad      string `xml:"ClaveUnidad,attr"`
	Unidad           string `xml:"Unidad,attr,omitempty"`
	Descripcion      string `xml:"Descripcion,attr"`
	ValorUnitario    string `xml:"ValorUnitario,attr"`
	Importe          string `xml:"Importe,attr"`
	Descuento        string `xml:"Descuento,attr,omitempty"`
	ObjetoImp        string `xml:"ObjetoImp,attr"`

	Impuestos           *ImpuestosConcepto    `xml:"cfdi:Impuestos"`
	ACuentaTerceros     *ACuentaTerceros      `xml:"cfdi:ACuentaTerceros"`
	InformacionAduanera []InformacionAduanera `xml:"cfdi:InformacionAduanera"`
	CuentaPredial       []CuentaPredial       `xml:"cfdi:CuentaPredial"`
	ComplementoConcepto *NoSoportado          `xml:"cfdi:ComplementoConcepto"`
	Parte               *NoSoportado          `xml:"cfdi:Parte"`
}

// ImpuestosConcepto: en el concepto la secuencia es Traslados y luego Retenciones.
type ImpuestosConcepto struct {
	Traslados   *TrasladosConcepto   `xml:"cfdi:Traslados"`
	Retenciones *RetencionesConcepto `xml:"cfdi:Retenciones"`
}

type TrasladosConcepto struct {
	Traslado []ImpuestoConcepto `xml:"cfdi:Traslado"`
}

type RetencionesConcepto struct {
	Retencion []ImpuestoConcepto `xml:"cfdi:Retencion"`
}

// ImpuestoConcepto es un traslado o una retención de un concepto. TasaOCuota e Importe se omiten
// cuando TipoFactor es Exento.
type ImpuestoConcepto struct {
	Base       string `xml:"Base,attr"`
	Impuesto   string `xml:"Impuesto,attr"`
	TipoFactor string `xml:"TipoFactor,attr"`
	TasaOCuota string `xml:"TasaOCuota,attr,omitempty"`
	Importe    string `xml:"Importe,attr,omitempty"`
}

type ACuentaTerceros struct {
	RfcACuentaTerceros             string `xml:"RfcACuentaTerceros,attr"`
	NombreACuentaTerceros          string `xml:"NombreACuentaTerceros,attr"`
	RegimenFiscalACuentaTerceros   string `xml:"RegimenFiscalACuentaTerceros,attr"`
	DomicilioFiscalACuentaTerceros string `xml:"DomicilioFiscalACuentaTerceros,attr"`
}

type InformacionAduanera struct {
	NumeroPedimento string `xml:"NumeroPedimento,attr"`
}

type CuentaPredial struct {
	Numero string `xml:"Numero,attr"`
}

// Impuestos del comprobante: aquí la secuencia es Retenciones y luego Traslados.
type Impuestos struct {
	TotalImpuestosRetenidos   string       `xml:"TotalImpuestosRetenidos,attr,omitempty"`
	TotalImpuestosTrasladados string       `xml:"TotalImpuestosTrasladados,attr,omitempty"`
	Retenciones               *Retenciones `xml:"cfdi:Retenciones"`
	Traslados                 *Traslados   `xml:"cfdi:Traslados"`
}

type Retenciones struct {
	Retencion []Retencion `xml:"cfdi:Retencion"`
}

type Retencion struct {
	Impuesto string `xml:"Impuesto,attr"`
	Importe  string `xml:"Importe,attr"`
}

type Traslados struct {
	Traslado []Traslado `xml:"cfdi:Traslado"`
}

type Traslado struct {
	Base       string `xml:"Base,attr"`
	Impuesto   string `xml:"Impuesto,attr"`
	TipoFactor string `xml:"TipoFactor,attr"`
	TasaOCuota string `xml:"TasaOCuota,attr,omitempty"`
	Importe    string `xml:"Importe,attr,omitempty"`
}

type Complemento struct {
	CartaPorte *CartaPorte `xml:"cartaporte31:CartaPorte"`
	Pagos      *Pagos      `xml:"pago20:Pagos"`
	Nomina     *Nomina     `xml:"nomina12:Nomina"`
}
