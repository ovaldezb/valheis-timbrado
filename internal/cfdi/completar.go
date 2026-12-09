package cfdi

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
)

// Datos que el servicio impone al comprobante, sin importar lo que haya enviado el cliente
// (FR-009 y FR-010).
type Datos struct {
	Serie           string
	Folio           int64
	Rfc             string
	Nombre          string // sin régimen societario, como en la constancia
	RegimenFiscal   string
	LugarExpedicion string
	// RegistroPatronal del emisor (nómina). Se pone solo si la relación es laboral (TipoContrato
	// 01 a 08), como pide la guía de llenado; en otro caso se omite.
	RegistroPatronal string
	// Semilla determinista de la solicitud (el customid). Con ella se genera el IdCCP de la Carta
	// Porte cuando el cliente no lo envía, de modo que cada reintento produce el mismo XML.
	Semilla string
}

// Completar asigna serie, folio, emisor y lugar de expedición, y el IdCCP si falta.
func (c *Comprobante) Completar(d Datos) {
	c.Serie = d.Serie
	c.Folio = strconv.FormatInt(d.Folio, 10)
	c.LugarExpedicion = d.LugarExpedicion
	fac := ""
	if c.Emisor != nil {
		fac = c.Emisor.FacAtrAdquirente // dato de la operación, no del emisor
	}
	c.Emisor = &Emisor{Rfc: d.Rfc, Nombre: d.Nombre, RegimenFiscal: d.RegimenFiscal, FacAtrAdquirente: fac}
	if c.Complemento != nil && c.Complemento.CartaPorte != nil && c.Complemento.CartaPorte.IdCCP == "" {
		c.Complemento.CartaPorte.IdCCP = IdCCP(d.Semilla)
	}
	if c.Complemento != nil && c.Complemento.Nomina != nil {
		c.Complemento.Nomina.completarEmisor(d.RegistroPatronal)
	}
}

// RelacionLaboral indica si el TipoContrato es de relación laboral (01 a 08).
func RelacionLaboral(tipoContrato string) bool {
	return len(tipoContrato) == 2 && tipoContrato >= "01" && tipoContrato <= "08"
}

// completarEmisor impone el registro patronal de la configuración: lo pone con relación laboral y
// lo quita en cualquier otro caso. El resto del nodo Emisor (CURP del patrón persona física, RFC del
// patrón origen, entidad SNCF) son datos de la operación.
func (n *Nomina) completarEmisor(registro string) {
	laboral := n.Receptor != nil && RelacionLaboral(n.Receptor.TipoContrato) && registro != ""
	if n.Emisor == nil {
		if !laboral {
			return
		}
		n.Emisor = &NominaEmisor{}
	}
	n.Emisor.RegistroPatronal = ""
	if laboral {
		n.Emisor.RegistroPatronal = registro
	}
	if *n.Emisor == (NominaEmisor{}) {
		n.Emisor = nil
	}
}

// IdCCP genera el identificador de la Carta Porte con el formato del SAT: "CCC" seguido de
// 5-4-4-4-12 caracteres hexadecimales (36 en total), derivado de la semilla.
func IdCCP(semilla string) string {
	sum := sha256.Sum256([]byte("idccp|" + semilla))
	h := hex.EncodeToString(sum[:])
	return "CCC" + h[0:5] + "-" + h[5:9] + "-" + h[9:13] + "-" + h[13:17] + "-" + h[17:29]
}
