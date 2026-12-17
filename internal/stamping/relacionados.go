package stamping

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/cfdi"
	"github.com/ovaldezb/valheis-timbrado/internal/emisor"
	"github.com/ovaldezb/valheis-timbrado/internal/money"
)

// relacionadosPropios aplica FR-026 a los CFDI relacionados que emitió este servicio: deben ser
// del mismo emisor y receptor; en el REP, emitidos con PPD; en la nota de crédito, el total no
// puede exceder el del CFDI original; en el traslado, el original debe ser del tipo que pide la
// relación, y el receptor no se compara porque es el propio emisor. Los UUID que el servicio no conoce no se validan (pueden ser
// de otro PAC). No se validan saldos ni parcialidades contra pagos previos.
func (s *Service) relacionadosPropios(ctx context.Context, tipo emisor.TipoDoc, c *cfdi.Comprobante) error {
	var fs apperr.Fields
	receptor := ""
	if c.Receptor != nil {
		receptor = c.Receptor.Rfc
	}
	revisar := func(path, uuid string) (Comprobante, bool, error) {
		orig, err := s.Comprobantes.PorUUID(ctx, strings.ToUpper(uuid))
		if errors.Is(err, ErrNotFound) {
			return orig, false, nil
		}
		if err != nil {
			return orig, false, unavailable(err)
		}
		if orig.RFC != c.Emisor.Rfc {
			fs.Add(path, "el CFDI relacionado es de otro emisor", orig.RFC)
		}
		if tipo != emisor.TrasladoCartaPorte && orig.ReceptorRFC != receptor {
			fs.Add(path, "el CFDI relacionado es de otro receptor", orig.ReceptorRFC)
		}
		return orig, true, nil
	}

	switch tipo {
	case emisor.Pago:
		if c.Complemento == nil || c.Complemento.Pagos == nil {
			return nil
		}
		for i, p := range c.Complemento.Pagos.Pago {
			for j, d := range p.DoctoRelacionado {
				path := fmt.Sprintf("Complemento.Pagos.Pago[%d].DoctoRelacionado[%d].@IdDocumento", i, j)
				orig, ok, err := revisar(path, d.IdDocumento)
				if err != nil {
					return err
				}
				if ok && orig.MetodoPago != "PPD" {
					fs.Add(path, "el CFDI pagado no se emitió con método de pago PPD", "PPD")
				}
			}
		}
	case emisor.Egreso:
		total, err := money.Parse(c.Total)
		for i, g := range c.CfdiRelacionados {
			for j, r := range g.CfdiRelacionado {
				path := fmt.Sprintf("CfdiRelacionados[%d].CfdiRelacionado[%d].@UUID", i, j)
				orig, ok, rerr := revisar(path, r.UUID)
				if rerr != nil {
					return rerr
				}
				if !ok || g.TipoRelacion != "01" || err != nil {
					continue
				}
				if ot, perr := money.Parse(orig.Total); perr == nil && orig.Moneda == c.Moneda && total.Cmp(ot) > 0 {
					fs.Add("@Total", "la nota de crédito excede el total del CFDI relacionado", orig.Total)
				}
			}
		}
	case emisor.TrasladoCartaPorte:
		for i, g := range c.CfdiRelacionados {
			for j, r := range g.CfdiRelacionado {
				path := fmt.Sprintf("CfdiRelacionados[%d].CfdiRelacionado[%d].@UUID", i, j)
				orig, ok, err := revisar(path, r.UUID)
				if err != nil {
					return err
				}
				if !ok {
					continue
				}
				factura := orig.Tipo == emisor.Ingreso || orig.Tipo == emisor.IngresoCartaPorte || orig.Tipo == emisor.Egreso
				switch {
				case g.TipoRelacion == "05" && !factura:
					fs.Add(path, "con TipoRelacion 05 el CFDI relacionado debe ser de ingreso o egreso", "")
				case g.TipoRelacion == "04" && orig.Tipo != emisor.TrasladoCartaPorte:
					fs.Add(path, "con TipoRelacion 04 un traslado solo sustituye a otro traslado", "")
				}
			}
		}
	}
	return fs.Err()
}
