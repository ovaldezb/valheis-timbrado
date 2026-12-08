package stamping

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/emisor"
)

// Acceso identifica al tenant que consulta y sus emisores autorizados.
type Acceso struct {
	TenantID string
	Emisores []string
}

func noEncontrado() error {
	return apperr.New(apperr.NotFound, "not_found", "Comprobante no encontrado")
}

// comprobante devuelve el comprobante si existe y su emisor está autorizado (FR-024: si no,
// "no encontrado", sin revelar que existe).
func (s *Service) comprobante(ctx context.Context, a Acceso, buscar func() (Comprobante, error)) (Comprobante, error) {
	c, err := buscar()
	if errors.Is(err, ErrNotFound) {
		return c, noEncontrado()
	}
	if err != nil {
		return c, unavailable(err)
	}
	if !slices.Contains(a.Emisores, c.RFC) {
		return Comprobante{}, noEncontrado()
	}
	return c, nil
}

// PorUUID consulta un comprobante por UUID.
func (s *Service) PorUUID(ctx context.Context, a Acceso, uuid string) (Resultado, error) {
	c, err := s.comprobante(ctx, a, func() (Comprobante, error) { return s.Comprobantes.PorUUID(ctx, strings.ToUpper(uuid)) })
	if err != nil {
		return Resultado{}, err
	}
	return s.conPDF(ctx, c), nil
}

// PorSerieFolio consulta por emisor, serie y folio.
func (s *Service) PorSerieFolio(ctx context.Context, a Acceso, rfc, serie string, folio int64) (Resultado, error) {
	if !slices.Contains(a.Emisores, rfc) {
		return Resultado{}, noEncontrado()
	}
	c, err := s.comprobante(ctx, a, func() (Comprobante, error) { return s.Comprobantes.PorSerieFolio(ctx, rfc, serie, folio) })
	if err != nil {
		return Resultado{}, err
	}
	return s.conPDF(ctx, c), nil
}

// PorLlave consulta el estado de una solicitud por su llave de idempotencia (aunque no se haya
// timbrado: rechazada, pendiente o en proceso).
func (s *Service) PorLlave(ctx context.Context, a Acceso, rfc, llave string) (Resultado, error) {
	if !slices.Contains(a.Emisores, rfc) {
		return Resultado{}, noEncontrado()
	}
	sol, err := s.Solicitudes.Obtener(ctx, CustomID(a.TenantID, rfc, llave))
	if errors.Is(err, ErrNotFound) {
		return Resultado{}, noEncontrado()
	}
	if err != nil {
		return Resultado{}, unavailable(err)
	}
	if sol.Estado == Timbrada {
		c, err := s.Comprobantes.PorUUID(ctx, sol.UUID)
		if err != nil {
			return Resultado{}, unavailable(err)
		}
		r := s.conPDF(ctx, c)
		r.Historial = sol.Historial
		return r, nil
	}
	return estadoSolicitud(sol), nil
}

func estadoSolicitud(sol Solicitud) Resultado {
	return Resultado{Estado: sol.Estado, UUID: sol.UUID, Emisor: sol.RFC, Tipo: string(sol.Tipo), Serie: sol.Serie,
		Folio: sol.Folio, Llave: sol.Llave, Referencia: sol.Referencia, Historial: sol.Historial, Error: sol.Error}
}

// PorReferencia consulta la solicitud activa (timbrada, pendiente o en proceso) del emisor y
// tipo con esa referencia del cliente (spec 008). Las rechazadas no cuentan: su referencia
// quedó libre.
func (s *Service) PorReferencia(ctx context.Context, a Acceso, rfc string, tipo emisor.TipoDoc, referencia string) (Resultado, error) {
	if !slices.Contains(a.Emisores, rfc) {
		return Resultado{}, noEncontrado()
	}
	sol, err := s.Solicitudes.PorReferencia(ctx, RefUnica(a.TenantID, rfc, tipo, referencia))
	if errors.Is(err, ErrNotFound) {
		return Resultado{}, noEncontrado()
	}
	if err != nil {
		return Resultado{}, unavailable(err)
	}
	return s.PorLlave(ctx, a, rfc, sol.Llave)
}

// conPDF arma el resultado y, si el PDF quedó pendiente al timbrar, intenta generarlo ahora.
func (s *Service) conPDF(ctx context.Context, c Comprobante) Resultado {
	if c.PDFKey == "" {
		if xml, err := s.Archivos.Leer(ctx, c.XMLKey); err == nil {
			if key := s.generarPDF(ctx, c.RFC, c.Tipo, Timbre{UUID: c.UUID, FechaTimbrado: c.FechaTimbrado, XML: xml}); key != "" {
				if err := s.Comprobantes.ActualizarPDF(ctx, c.UUID, key); err == nil {
					c.PDFKey = key
				}
			}
		}
	}
	return s.resultado(ctx, c, Solicitud{})
}

// ConsultarBitacora consulta la bitácora del tenant (FR-030). El tenant sale del acceso, nunca
// del filtro: solo se ven registros propios.
func (s *Service) ConsultarBitacora(ctx context.Context, a Acceso, f FiltroBitacora) ([]Evento, string, error) {
	f.TenantID = a.TenantID
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 50
	}
	if !f.Hasta.IsZero() && f.Hasta.Before(f.Desde) {
		return nil, "", apperr.Invalid("to", "debe ser posterior a from", "")
	}
	evs, next, err := s.Bitacora.Consultar(ctx, f)
	if err != nil {
		if e := apperr.As(err); e.Type == apperr.Validation {
			return nil, "", e
		}
		return nil, "", unavailable(err)
	}
	return evs, next, nil
}

// MaxRangoUso limita la consulta de uso para acotar la agregación.
const MaxRangoUso = 366 * 24 * time.Hour

// Uso cuenta timbrados y rechazos por periodo, emisor y tipo (FR-028).
func (s *Service) Uso(ctx context.Context, a Acceso, desde, hasta time.Time, porDia bool) ([]Uso, error) {
	if desde.IsZero() || hasta.IsZero() || !hasta.After(desde) {
		return nil, apperr.Invalid("from", "from y to son obligatorios y from < to", "")
	}
	if hasta.Sub(desde) > MaxRangoUso {
		return nil, apperr.Invalid("to", "el rango máximo es de un año", "")
	}
	us, err := s.Bitacora.Uso(ctx, a.TenantID, desde, hasta, porDia)
	if err != nil {
		return nil, unavailable(err)
	}
	return us, nil
}
