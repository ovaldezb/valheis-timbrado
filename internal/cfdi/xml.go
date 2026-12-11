package cfdi

import (
	"bytes"
	"encoding/xml"
	"strings"
)

// XML genera el CFDI sin sellar que se envía al PAC: declara en cfdi:Comprobante los namespaces y
// el schemaLocation de los complementos presentes (SW exige los xmlns en el nodo raíz, CO1002) y deja Sello, NoCertificado y Certificado vacíos para que el PAC los
// llene con el CSD del emisor. No modifica c.
func (c *Comprobante) XML() ([]byte, error) {
	out := *c
	out.XmlnsCfdi = NSCfdi
	out.XmlnsXsi = NSXsi
	out.Sello, out.NoCertificado, out.Certificado = "", "", ""
	loc := []string{NSCfdi, XSDCfdi}
	out.XmlnsCartaPorte, out.XmlnsPagos, out.XmlnsNomina = "", "", ""
	if comp := c.Complemento; comp != nil {
		if comp.CartaPorte != nil {
			out.XmlnsCartaPorte = NSCartaPorte
			loc = append(loc, NSCartaPorte, XSDCartaPorte)
		}
		if comp.Pagos != nil {
			out.XmlnsPagos = NSPagos
			loc = append(loc, NSPagos, XSDPagos)
		}
		if comp.Nomina != nil {
			out.XmlnsNomina = NSNomina
			loc = append(loc, NSNomina, XSDNomina)
		}
	}
	out.SchemaLocation = strings.Join(loc, " ")

	var buf bytes.Buffer
	buf.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	if err := xml.NewEncoder(&buf).Encode(&out); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
