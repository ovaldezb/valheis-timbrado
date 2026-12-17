package admin

import (
	"context"
	"strings"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/catalog"
	"github.com/ovaldezb/valheis-timbrado/internal/emisor"
	"github.com/ovaldezb/valheis-timbrado/internal/sat"
)

// EmisorView es el emisor con su completitud por tipo de documento.
type EmisorView struct {
	emisor.Emisor
	Completitud  map[emisor.TipoDoc]emisor.Completitud `json:"completitud"`
	Advertencias []string                              `json:"advertencias"`
}

func (s *Service) view(e emisor.Emisor) EmisorView {
	c, adv := e.Evaluar(s.now())
	if e.Certificados == nil {
		e.Certificados = []emisor.Certificado{}
	}
	return EmisorView{Emisor: e, Completitud: c, Advertencias: adv}
}

// CreateEmisorInput es el cuerpo del alta de emisor.
type CreateEmisorInput struct {
	RFC              string        `json:"rfc"`
	Nombre           string        `json:"nombre"`
	RegimenFiscal    *string       `json:"regimen_fiscal"`
	CodigoPostal     string        `json:"codigo_postal"`
	Series           emisor.Series `json:"series"`
	RegistroPatronal *string       `json:"registro_patronal"`
}

// SeriesPatch cambia solo las series enviadas.
type SeriesPatch struct {
	IngresoCartaPorte  Opt[string] `json:"ingreso_carta_porte"`
	Ingreso            Opt[string] `json:"ingreso"`
	Pago               Opt[string] `json:"pago"`
	Egreso             Opt[string] `json:"egreso"`
	Nomina             Opt[string] `json:"nomina"`
	TrasladoCartaPorte Opt[string] `json:"traslado_carta_porte"`
}

// UpdateEmisorInput es el cuerpo del cambio de emisor.
type UpdateEmisorInput struct {
	Version          *int64       `json:"version"`
	Nombre           *string      `json:"nombre"`
	RegimenFiscal    Opt[string]  `json:"regimen_fiscal"`
	CodigoPostal     *string      `json:"codigo_postal"`
	Series           *SeriesPatch `json:"series"`
	RegistroPatronal Opt[string]  `json:"registro_patronal"`
	Active           *bool        `json:"active"`
}

func normalizeRFC(rfc string) string { return strings.ToUpper(strings.TrimSpace(rfc)) }

// validateEmisor valida los campos editables contra el formato y los catálogos.
func (s *Service) validateEmisor(ctx context.Context, e emisor.Emisor) error {
	var f apperr.Fields
	if n := runeLen(strings.TrimSpace(e.Nombre)); n < 1 || n > 254 {
		f.Add("nombre", "longitud inválida", "1 a 254 caracteres")
	}
	if e.RegimenFiscal != nil {
		entry, ok, err := catalog.Lookup(ctx, s.Catalog, catalog.RegimenFiscal, *e.RegimenFiscal)
		if err != nil {
			return err
		}
		switch {
		case !ok:
			f.Add("regimen_fiscal", "no existe en el catálogo", catalog.RegimenFiscal)
		case !catalog.RegimenAplica(entry, e.Persona):
			f.Add("regimen_fiscal", "no aplica a persona "+string(e.Persona), "régimen para persona "+string(e.Persona))
		}
	}
	if len(e.CodigoPostal) != 5 {
		f.Add("codigo_postal", "formato inválido", "5 dígitos")
	} else {
		_, ok, err := catalog.Lookup(ctx, s.Catalog, catalog.CodigoPostal, e.CodigoPostal)
		if err != nil {
			return err
		}
		if !ok {
			f.Add("codigo_postal", "no existe en el catálogo", catalog.CodigoPostal)
		}
	}
	for _, t := range emisor.Tipos {
		if v := e.Series.Get(t); v != nil && !seriePattern.MatchString(*v) {
			f.Add("series."+string(t), "formato inválido", "1 a 25 letras o dígitos")
		}
	}
	if r := e.RegistroPatronal; r != nil && (runeLen(*r) < 1 || runeLen(*r) > 20) {
		f.Add("registro_patronal", "longitud inválida", "1 a 20 caracteres")
	}
	return f.Err()
}

// CreateEmisor da de alta un emisor (US1).
func (s *Service) CreateEmisor(ctx context.Context, a Actor, in CreateEmisorInput) (EmisorView, error) {
	rfc := normalizeRFC(in.RFC)
	persona, ok := sat.ValidRFC(rfc)
	if !ok {
		return EmisorView{}, apperr.Invalid("rfc", "formato inválido", "RFC de 12 (moral) o 13 (física) caracteres")
	}
	now := s.now()
	e := emisor.Emisor{
		RFC: rfc, Persona: persona, Nombre: strings.TrimSpace(in.Nombre), RegimenFiscal: in.RegimenFiscal,
		CodigoPostal: in.CodigoPostal, Series: in.Series, RegistroPatronal: in.RegistroPatronal,
		Active: true, Certificados: []emisor.Certificado{}, Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	if err := s.validateEmisor(ctx, e); err != nil {
		return EmisorView{}, err
	}
	if err := s.Emisores.Create(ctx, e); err != nil {
		return EmisorView{}, repoErr(err, "El emisor "+rfc)
	}
	s.record(ctx, a, "emisor.create", "emisor/"+rfc, "ok", nil, e)
	return s.view(e), nil
}

// GetEmisor consulta un emisor con su completitud.
func (s *Service) GetEmisor(ctx context.Context, rfc string) (EmisorView, error) {
	e, err := s.Emisores.Get(ctx, normalizeRFC(rfc))
	if err != nil {
		return EmisorView{}, repoErr(err, "El emisor "+rfc)
	}
	return s.view(e), nil
}

// ListEmisores lista emisores paginados.
func (s *Service) ListEmisores(ctx context.Context, f EmisorFilter, p Page) ([]EmisorView, string, error) {
	p, err := NormalizePage(p)
	if err != nil {
		return nil, "", err
	}
	items, next, err := s.Emisores.List(ctx, f, p)
	if err != nil {
		return nil, "", repoErr(err, "El listado")
	}
	out := make([]EmisorView, 0, len(items))
	for _, e := range items {
		out = append(out, s.view(e))
	}
	return out, next, nil
}

func applySeries(dst *emisor.Series, p *SeriesPatch) {
	if p == nil {
		return
	}
	set := func(o Opt[string], field **string) {
		if o.Set {
			*field = o.Value
		}
	}
	set(p.IngresoCartaPorte, &dst.IngresoCartaPorte)
	set(p.Ingreso, &dst.Ingreso)
	set(p.Pago, &dst.Pago)
	set(p.Egreso, &dst.Egreso)
	set(p.Nomina, &dst.Nomina)
	set(p.TrasladoCartaPorte, &dst.TrasladoCartaPorte)
}

// UpdateEmisor cambia los campos enviados con control optimista (US1).
func (s *Service) UpdateEmisor(ctx context.Context, a Actor, rfc string, in UpdateEmisorInput) (EmisorView, error) {
	if err := checkVersion(in.Version); err != nil {
		return EmisorView{}, err
	}
	rfc = normalizeRFC(rfc)
	before, err := s.Emisores.Get(ctx, rfc)
	if err != nil {
		return EmisorView{}, repoErr(err, "El emisor "+rfc)
	}
	if before.Version != *in.Version {
		return EmisorView{}, repoErr(ErrVersion, "El emisor "+rfc)
	}
	e := before
	if in.Nombre != nil {
		e.Nombre = strings.TrimSpace(*in.Nombre)
	}
	if in.RegimenFiscal.Set {
		e.RegimenFiscal = in.RegimenFiscal.Value
	}
	if in.CodigoPostal != nil {
		e.CodigoPostal = *in.CodigoPostal
	}
	applySeries(&e.Series, in.Series)
	if in.RegistroPatronal.Set {
		e.RegistroPatronal = in.RegistroPatronal.Value
	}
	if in.Active != nil {
		e.Active = *in.Active
	}
	if err := s.validateEmisor(ctx, e); err != nil {
		return EmisorView{}, err
	}
	e.Version = before.Version + 1
	e.UpdatedAt = s.now()
	if err := s.Emisores.Update(ctx, e, before.Version); err != nil {
		return EmisorView{}, repoErr(err, "El emisor "+rfc)
	}
	s.record(ctx, a, "emisor.update", "emisor/"+rfc, "ok", before, e)
	return s.view(e), nil
}

// saveCertificados guarda la lista de certificados con un reintento ante cambio concurrente.
func (s *Service) saveCertificados(ctx context.Context, rfc string, change func([]emisor.Certificado) []emisor.Certificado) (emisor.Emisor, emisor.Emisor, error) {
	var err error
	for range 2 {
		var before emisor.Emisor
		if before, err = s.Emisores.Get(ctx, rfc); err != nil {
			return emisor.Emisor{}, emisor.Emisor{}, repoErr(err, "El emisor "+rfc)
		}
		e := before
		e.Certificados = change(append([]emisor.Certificado{}, before.Certificados...))
		e.Version = before.Version + 1
		e.UpdatedAt = s.now()
		if err = s.Emisores.Update(ctx, e, before.Version); err == nil {
			return before, e, nil
		}
	}
	return emisor.Emisor{}, emisor.Emisor{}, repoErr(err, "El emisor "+rfc)
}
