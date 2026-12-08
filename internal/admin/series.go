package admin

import (
	"context"
	"errors"
	"slices"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/emisor"
)

// MaxFolio es el mayor folio inicial aceptado (10 dígitos).
const MaxFolio = 9_999_999_999

// SerieView es una serie del emisor con su contador.
type SerieView struct {
	Folio
	Tipos []emisor.TipoDoc `json:"tipos"`
}

// ListSeries lista las series configuradas en el emisor y las que tienen contador (US5).
func (s *Service) ListSeries(ctx context.Context, rfc string) ([]SerieView, error) {
	rfc = normalizeRFC(rfc)
	e, err := s.Emisores.Get(ctx, rfc)
	if err != nil {
		return nil, repoErr(err, "El emisor "+rfc)
	}
	folios, err := s.Folios.List(ctx, rfc)
	if err != nil {
		return nil, repoErr(err, "El listado")
	}
	byName := map[string]*SerieView{}
	var order []string
	add := func(name string) *SerieView {
		if v, ok := byName[name]; ok {
			return v
		}
		v := &SerieView{Folio: Folio{RFC: rfc, Serie: name, Siguiente: 1}, Tipos: []emisor.TipoDoc{}}
		byName[name] = v
		order = append(order, name)
		return v
	}
	for _, t := range emisor.Tipos {
		if s := e.Series.Get(t); s != nil {
			v := add(*s)
			v.Tipos = append(v.Tipos, t)
		}
	}
	for _, f := range folios {
		v := add(f.Serie)
		v.Folio = f
	}
	slices.Sort(order)
	out := make([]SerieView, 0, len(order))
	for _, n := range order {
		out = append(out, *byName[n])
	}
	return out, nil
}

// SetFolioInicial fija el siguiente folio de una serie sin folios asignados (US5, FR-019).
func (s *Service) SetFolioInicial(ctx context.Context, a Actor, rfc, serie string, folio int64) (Folio, error) {
	rfc = normalizeRFC(rfc)
	if folio < 1 || folio > MaxFolio {
		return Folio{}, apperr.Invalid("folio", "fuera de rango", "1 a 9999999999")
	}
	e, err := s.Emisores.Get(ctx, rfc)
	if err != nil {
		return Folio{}, repoErr(err, "El emisor "+rfc)
	}
	configured := false
	for _, t := range emisor.Tipos {
		if v := e.Series.Get(t); v != nil && *v == serie {
			configured = true
		}
	}
	if !configured {
		return Folio{}, apperr.New(apperr.NotFound, "not_found", "El emisor "+rfc+" no tiene configurada la serie "+serie)
	}
	f, err := s.Folios.SetInicial(ctx, rfc, serie, folio)
	if errors.Is(err, ErrFolioAsignado) {
		return Folio{}, apperr.New(apperr.Conflict, "folios_assigned",
			"La serie "+serie+" ya tiene folios asignados; el folio inicial solo se fija antes del primer timbrado")
	}
	if err != nil {
		return Folio{}, repoErr(err, "La serie "+serie)
	}
	s.record(ctx, a, "serie.set_folio", "serie/"+rfc+"/"+serie, "ok", nil, f)
	return f, nil
}
