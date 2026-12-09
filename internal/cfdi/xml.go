package cfdi

import (
	"bytes"
	"encoding/xml"
	"strings"
)

// XML genera el CFDI sin sellar que se envía al PAC: declara los namespaces y el schemaLocation de
// los complementos presentes y deja Sello, NoCertificado y Certificado vacíos para que el PAC los
// llene con el CSD del emisor. No modifica c.
func (c *Comprobante) XML() ([]byte, error) {
	out := *c
	out.XmlnsCfdi = NSCfdi
	out.XmlnsXsi = NSXsi
	out.Sello, out.NoCertificado, out.Certificado = "", "", ""
	loc := []string{NSCfdi, XSDCfdi}
	if c.Complemento != nil {
		comp := *c.Complemento
		if comp.CartaPorte != nil {
			cp := *comp.CartaPorte
			cp.Xmlns = NSCartaPorte
			comp.CartaPorte = &cp
			loc = append(loc, NSCartaPorte, XSDCartaPorte)
		}
		if comp.Pagos != nil {
			p := *comp.Pagos
			p.Xmlns = NSPagos
			comp.Pagos = &p
			loc = append(loc, NSPagos, XSDPagos)
		}
		if comp.Nomina != nil {
			n := *comp.Nomina
			n.Xmlns = NSNomina
			comp.Nomina = &n
			loc = append(loc, NSNomina, XSDNomina)
		}
		out.Complemento = &comp
	}
	out.SchemaLocation = strings.Join(loc, " ")

	var buf bytes.Buffer
	buf.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	if err := xml.NewEncoder(&buf).Encode(&out); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
