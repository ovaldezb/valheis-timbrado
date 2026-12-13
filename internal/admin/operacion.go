package admin

import (
	"context"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/stamping"
)

// MaxRangoOperacion acota el periodo del tablero para que la agregación sea razonable.
const MaxRangoOperacion = 92 * 24 * time.Hour

var responsables = map[string]bool{
	stamping.RespCliente: true, stamping.RespConfiguracion: true, stamping.RespPAC: true, stamping.RespPlataforma: true,
}

// ResumenOperacion calcula el tablero del periodo [desde, hasta) (spec 007, historia 1).
func (s *Service) ResumenOperacion(ctx context.Context, f Filtro, desde, hasta time.Time) (ResumenOperacion, error) {
	if desde.IsZero() || hasta.IsZero() || !hasta.After(desde) {
		return ResumenOperacion{}, apperr.Invalid("from", "from y to son obligatorios y from < to", "")
	}
	if hasta.Sub(desde) > MaxRangoOperacion {
		return ResumenOperacion{}, apperr.Invalid("to", "el rango máximo es de 92 días", "")
	}
	r, err := s.Eventos.Resumen(ctx, f, desde, hasta)
	if err != nil {
		return ResumenOperacion{}, repoErr(err, "La bitácora")
	}
	r.Desde, r.Hasta = desde, hasta
	if r.PorResponsable == nil {
		r.PorResponsable = map[string]int64{}
	}
	if r.Errores == nil {
		r.Errores = []ErrorFrecuente{}
	}
	if r.PorTenant == nil {
		r.PorTenant = []UsoTenant{}
	}
	return r, nil
}

// BuscarEventos busca solicitudes de todos los tenants (spec 007, historia 2).
func (s *Service) BuscarEventos(ctx context.Context, f FiltroEventos) ([]stamping.Evento, string, error) {
	var fs apperr.Fields
	if f.Responsable != "" && !responsables[f.Responsable] {
		fs.Add("responsable", "valor desconocido", "cliente, configuracion, pac o plataforma")
	}
	if f.Desde != nil && f.Hasta != nil && !f.Hasta.After(*f.Desde) {
		fs.Add("to", "debe ser posterior a from", "")
	}
	if o := f.Operacion; o != "" && o != OperacionTimbrado && o != stamping.OperacionCancelacion {
		fs.Add("operacion", "valor desconocido", "timbrado o cancelacion")
	}
	if err := fs.Err(); err != nil {
		return nil, "", err
	}
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 50
	}
	evs, next, err := s.Eventos.Buscar(ctx, f)
	if err != nil {
		return nil, "", repoErr(err, "La bitácora")
	}
	if evs == nil {
		evs = []stamping.Evento{}
	}
	return evs, next, nil
}
