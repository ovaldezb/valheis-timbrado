// Package emisor es el modelo del emisor (dato del ambiente) y su regla de completitud por tipo de
// documento, compartida por la administración (spec 003) y el timbrado (spec 002, FR-011).
package emisor

import (
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/sat"
)

// TipoDoc es un tipo de documento soportado (constitución, Principio I).
type TipoDoc string

// Tipos de documento.
const (
	IngresoCartaPorte TipoDoc = "ingreso_carta_porte"
	Ingreso           TipoDoc = "ingreso"
	Pago              TipoDoc = "pago"
	Egreso            TipoDoc = "egreso"
	Nomina            TipoDoc = "nomina"
	// TrasladoCartaPorte es el CFDI tipo T de quien mueve su propia mercancía (spec 014).
	TrasladoCartaPorte TipoDoc = "traslado_carta_porte"
)

// Tipos lista los tipos en orden estable.
var Tipos = []TipoDoc{IngresoCartaPorte, Ingreso, Pago, Egreso, Nomina, TrasladoCartaPorte}

// AvisoVencimiento es la anticipación con que se advierte que el CSD vence.
const AvisoVencimiento = 30 * 24 * time.Hour

// Motivos de configuración incompleta.
const (
	MotivoInactivo          = "inactivo"
	MotivoSinRegimen        = "sin_regimen_fiscal"
	MotivoSinSerie          = "sin_serie"
	MotivoSinCSD            = "sin_csd"
	MotivoCSDVencido        = "csd_vencido"
	AdvertenciaCSDPorVencer = "csd_por_vencer"
)

// Series por tipo de documento; nil = sin serie.
type Series struct {
	IngresoCartaPorte  *string `json:"ingreso_carta_porte" bson:"ingreso_carta_porte"`
	Ingreso            *string `json:"ingreso" bson:"ingreso"`
	Pago               *string `json:"pago" bson:"pago"`
	Egreso             *string `json:"egreso" bson:"egreso"`
	Nomina             *string `json:"nomina" bson:"nomina"`
	TrasladoCartaPorte *string `json:"traslado_carta_porte" bson:"traslado_carta_porte"`
}

// Get devuelve la serie del tipo.
func (s Series) Get(t TipoDoc) *string {
	switch t {
	case IngresoCartaPorte:
		return s.IngresoCartaPorte
	case Ingreso:
		return s.Ingreso
	case Pago:
		return s.Pago
	case Egreso:
		return s.Egreso
	case Nomina:
		return s.Nomina
	case TrasladoCartaPorte:
		return s.TrasladoCartaPorte
	}
	return nil
}

// Certificado son los datos públicos de un CSD cargado en el PAC.
type Certificado struct {
	Numero      string    `json:"numero" bson:"numero"`
	ValidoDesde time.Time `json:"valido_desde" bson:"valido_desde"`
	ValidoHasta time.Time `json:"valido_hasta" bson:"valido_hasta"`
	CargadoAt   time.Time `json:"cargado_at" bson:"cargado_at"`
}

// Emisor es un contribuyente a nombre de quien se timbra.
type Emisor struct {
	RFC              string        `json:"rfc" bson:"_id"`
	Persona          sat.Persona   `json:"persona" bson:"persona"`
	Nombre           string        `json:"nombre" bson:"nombre"`
	RegimenFiscal    *string       `json:"regimen_fiscal" bson:"regimen_fiscal"`
	CodigoPostal     string        `json:"codigo_postal" bson:"codigo_postal"`
	Series           Series        `json:"series" bson:"series"`
	RegistroPatronal *string       `json:"registro_patronal" bson:"registro_patronal"`
	Active           bool          `json:"active" bson:"active"`
	Certificados     []Certificado `json:"certificados" bson:"certificados"`
	Version          int64         `json:"version" bson:"version"`
	CreatedAt        time.Time     `json:"created_at" bson:"created_at"`
	UpdatedAt        time.Time     `json:"updated_at" bson:"updated_at"`
}

// Completitud indica si el emisor puede timbrar un tipo y, si no, por qué.
type Completitud struct {
	Completo bool     `json:"completo"`
	Motivos  []string `json:"motivos"`
}

// CertificadoVigente devuelve el certificado vigente que vence más tarde.
func (e Emisor) CertificadoVigente(now time.Time) (Certificado, bool) {
	var best Certificado
	found := false
	for _, c := range e.Certificados {
		if !now.Before(c.ValidoDesde) && !now.After(c.ValidoHasta) && (!found || c.ValidoHasta.After(best.ValidoHasta)) {
			best, found = c, true
		}
	}
	return best, found
}

// Evaluar calcula la completitud por tipo y las advertencias en el instante now.
func (e Emisor) Evaluar(now time.Time) (map[TipoDoc]Completitud, []string) {
	var comunes []string
	if !e.Active {
		comunes = append(comunes, MotivoInactivo)
	}
	if e.RegimenFiscal == nil || *e.RegimenFiscal == "" {
		comunes = append(comunes, MotivoSinRegimen)
	}
	advertencias := []string{}
	cert, vigente := e.CertificadoVigente(now)
	switch {
	case vigente:
		if cert.ValidoHasta.Sub(now) < AvisoVencimiento {
			advertencias = append(advertencias, AdvertenciaCSDPorVencer)
		}
	case len(e.Certificados) > 0:
		comunes = append(comunes, MotivoCSDVencido)
	default:
		comunes = append(comunes, MotivoSinCSD)
	}
	out := map[TipoDoc]Completitud{}
	for _, t := range Tipos {
		motivos := append([]string{}, comunes...)
		if s := e.Series.Get(t); s == nil || *s == "" {
			motivos = append(motivos, MotivoSinSerie)
		}
		out[t] = Completitud{Completo: len(motivos) == 0, Motivos: motivos}
	}
	return out, advertencias
}
