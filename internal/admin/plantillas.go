package admin

import (
	"context"
	"regexp"
	"strings"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/catalog"
	"github.com/ovaldezb/valheis-timbrado/internal/money"
)

var clavePlantilla = regexp.MustCompile(`^[a-z0-9-]{1,40}$`)

// Tipos de impuesto de una plantilla.
const (
	Traslado  = "traslado"
	Retencion = "retencion"
)

// CreatePlantillaInput es el cuerpo del alta de plantilla.
type CreatePlantillaInput struct {
	Clave         string     `json:"clave"`
	ClaveProdServ string     `json:"clave_prod_serv"`
	ClaveUnidad   string     `json:"clave_unidad"`
	Unidad        *string    `json:"unidad"`
	Descripcion   string     `json:"descripcion"`
	ObjetoImp     string     `json:"objeto_imp"`
	Impuestos     []Impuesto `json:"impuestos"`
}

// UpdatePlantillaInput es el cuerpo del cambio de plantilla.
type UpdatePlantillaInput struct {
	Version       *int64      `json:"version"`
	ClaveProdServ *string     `json:"clave_prod_serv"`
	ClaveUnidad   *string     `json:"clave_unidad"`
	Unidad        Opt[string] `json:"unidad"`
	Descripcion   *string     `json:"descripcion"`
	ObjetoImp     *string     `json:"objeto_imp"`
	Impuestos     *[]Impuesto `json:"impuestos"`
	Active        *bool       `json:"active"`
}

func (s *Service) inCatalog(ctx context.Context, f *apperr.Fields, cat, path, clave string) error {
	_, ok, err := catalog.Lookup(ctx, s.Catalog, cat, clave)
	if err != nil {
		return err
	}
	if !ok {
		f.Add(path, "no existe en el catálogo", cat)
	}
	return nil
}

var seis = int32(6)

// validatePlantilla valida claves contra catálogos y la consistencia objeto/impuestos; normaliza
// las tasas a 6 decimales.
func (s *Service) validatePlantilla(ctx context.Context, p *Plantilla) error {
	var f apperr.Fields
	if !clavePlantilla.MatchString(p.Clave) {
		f.Add("clave", "formato inválido", "1 a 40 caracteres a-z, 0-9 o guion")
	}
	checks := []struct{ cat, path, v string }{
		{catalog.ClaveProdServ, "clave_prod_serv", p.ClaveProdServ},
		{catalog.ClaveUnidad, "clave_unidad", p.ClaveUnidad},
		{catalog.ObjetoImp, "objeto_imp", p.ObjetoImp},
	}
	for _, c := range checks {
		if err := s.inCatalog(ctx, &f, c.cat, c.path, c.v); err != nil {
			return err
		}
	}
	if p.Unidad != nil && (runeLen(*p.Unidad) < 1 || runeLen(*p.Unidad) > 20) {
		f.Add("unidad", "longitud inválida", "1 a 20 caracteres")
	}
	if n := runeLen(strings.TrimSpace(p.Descripcion)); n < 1 || n > 1000 {
		f.Add("descripcion", "longitud inválida", "1 a 1000 caracteres")
	}
	switch p.ObjetoImp {
	case "02":
		if len(p.Impuestos) == 0 {
			f.Add("impuestos", "objeto_imp 02 requiere al menos un impuesto", "uno o más impuestos")
		}
	case "01", "03", "04":
		if len(p.Impuestos) > 0 {
			f.Add("impuestos", "objeto_imp "+p.ObjetoImp+" no lleva impuestos", "lista vacía")
		}
	}
	if p.Impuestos == nil {
		p.Impuestos = []Impuesto{}
	}
	for i := range p.Impuestos {
		if err := s.validateImpuesto(ctx, &f, "impuestos["+itoa(i)+"]", &p.Impuestos[i]); err != nil {
			return err
		}
	}
	return f.Err()
}

func (s *Service) validateImpuesto(ctx context.Context, f *apperr.Fields, path string, imp *Impuesto) error {
	if imp.Tipo != Traslado && imp.Tipo != Retencion {
		f.Add(path+".tipo", "valor inválido", "traslado o retencion")
		return nil
	}
	n := len(*f)
	if err := s.inCatalog(ctx, f, catalog.Impuesto, path+".impuesto", imp.Impuesto); err != nil {
		return err
	}
	if err := s.inCatalog(ctx, f, catalog.TipoFactor, path+".tipo_factor", imp.TipoFactor); err != nil {
		return err
	}
	if len(*f) > n {
		return nil
	}
	if imp.TipoFactor == "Exento" {
		if imp.Tipo == Retencion {
			f.Add(path+".tipo_factor", "una retención no puede ser Exento", "Tasa o Cuota")
		}
		if imp.TasaOCuota != nil {
			f.Add(path+".tasa_o_cuota", "un traslado Exento no lleva tasa", "null")
		}
		return nil
	}
	if imp.TasaOCuota == nil {
		f.Add(path+".tasa_o_cuota", "obligatorio", "tasa o cuota con 6 decimales")
		return nil
	}
	t := *imp.TasaOCuota
	if t.Sign() < 0 || !t.Round(seis).Equal(t) {
		f.Add(path+".tasa_o_cuota", "debe ser positiva y con 6 decimales como máximo", "p. ej. 0.160000")
		return nil
	}
	ok, err := catalog.TasaValida(ctx, s.Catalog, imp.Impuesto, imp.TipoFactor, imp.Tipo == Retencion, t)
	if err != nil {
		return err
	}
	if !ok {
		f.Add(path+".tasa_o_cuota", "no existe en el catálogo para ese impuesto y tipo", catalog.TasaOCuota)
		return nil
	}
	norm := money.MustParse(t.StringFixed(seis))
	imp.TasaOCuota = &norm
	return nil
}

// CreatePlantilla da de alta una plantilla de concepto del emisor (US4).
func (s *Service) CreatePlantilla(ctx context.Context, a Actor, rfc string, in CreatePlantillaInput) (Plantilla, error) {
	rfc = normalizeRFC(rfc)
	if _, err := s.Emisores.Get(ctx, rfc); err != nil {
		return Plantilla{}, repoErr(err, "El emisor "+rfc)
	}
	now := s.now()
	p := Plantilla{RFC: rfc, Clave: in.Clave, ClaveProdServ: in.ClaveProdServ, ClaveUnidad: in.ClaveUnidad,
		Unidad: in.Unidad, Descripcion: strings.TrimSpace(in.Descripcion), ObjetoImp: in.ObjetoImp,
		Impuestos: in.Impuestos, Active: true, Version: 1, CreatedAt: now, UpdatedAt: now}
	if err := s.validatePlantilla(ctx, &p); err != nil {
		return Plantilla{}, err
	}
	if err := s.Plantillas.Create(ctx, p); err != nil {
		return Plantilla{}, repoErr(err, "La plantilla "+p.Clave)
	}
	s.record(ctx, a, "plantilla.create", "plantilla/"+rfc+"/"+p.Clave, "ok", nil, p)
	return p, nil
}

// GetPlantilla consulta una plantilla.
func (s *Service) GetPlantilla(ctx context.Context, rfc, clave string) (Plantilla, error) {
	p, err := s.Plantillas.Get(ctx, normalizeRFC(rfc), clave)
	return p, repoErr(err, "La plantilla "+clave)
}

// ListPlantillas lista las plantillas del emisor.
func (s *Service) ListPlantillas(ctx context.Context, rfc string) ([]Plantilla, error) {
	rfc = normalizeRFC(rfc)
	if _, err := s.Emisores.Get(ctx, rfc); err != nil {
		return nil, repoErr(err, "El emisor "+rfc)
	}
	items, err := s.Plantillas.List(ctx, rfc)
	if items == nil {
		items = []Plantilla{}
	}
	return items, repoErr(err, "El listado")
}

// UpdatePlantilla cambia los campos enviados con control optimista (US4).
func (s *Service) UpdatePlantilla(ctx context.Context, a Actor, rfc, clave string, in UpdatePlantillaInput) (Plantilla, error) {
	if err := checkVersion(in.Version); err != nil {
		return Plantilla{}, err
	}
	rfc = normalizeRFC(rfc)
	before, err := s.Plantillas.Get(ctx, rfc, clave)
	if err != nil {
		return Plantilla{}, repoErr(err, "La plantilla "+clave)
	}
	if before.Version != *in.Version {
		return Plantilla{}, repoErr(ErrVersion, "La plantilla "+clave)
	}
	p := before
	if in.ClaveProdServ != nil {
		p.ClaveProdServ = *in.ClaveProdServ
	}
	if in.ClaveUnidad != nil {
		p.ClaveUnidad = *in.ClaveUnidad
	}
	if in.Unidad.Set {
		p.Unidad = in.Unidad.Value
	}
	if in.Descripcion != nil {
		p.Descripcion = strings.TrimSpace(*in.Descripcion)
	}
	if in.ObjetoImp != nil {
		p.ObjetoImp = *in.ObjetoImp
	}
	if in.Impuestos != nil {
		p.Impuestos = append([]Impuesto{}, *in.Impuestos...)
	}
	if in.Active != nil {
		p.Active = *in.Active
	}
	if err := s.validatePlantilla(ctx, &p); err != nil {
		return Plantilla{}, err
	}
	p.Version = before.Version + 1
	p.UpdatedAt = s.now()
	if err := s.Plantillas.Update(ctx, p, before.Version); err != nil {
		return Plantilla{}, repoErr(err, "La plantilla "+clave)
	}
	s.record(ctx, a, "plantilla.update", "plantilla/"+rfc+"/"+clave, "ok", before, p)
	return p, nil
}
