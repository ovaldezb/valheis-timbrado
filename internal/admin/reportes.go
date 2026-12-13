package admin

// Reportes del timbrado (spec 013): un periodo contra el anterior de la misma duración. La tendencia
// la calcula la consola con la serie (D-032).

import (
	"cmp"
	"context"
	"slices"
	"time"
)

// Filtro acota una consulta de la bitácora. Vacío = todo el ambiente.
type Filtro struct {
	TenantID string
	Emisor   string
}

// Conteo de solicitudes.
type Conteo struct {
	Solicitudes int64 `json:"solicitudes"`
	Timbrados   int64 `json:"timbrados"`
	Fallos      int64 `json:"fallos"`
}

func (c *Conteo) sumar(o Conteo) {
	c.Solicitudes += o.Solicitudes
	c.Timbrados += o.Timbrados
	c.Fallos += o.Fallos
}

// ConteoDetalle es el conteo de una combinación de tenant, emisor y tipo.
type ConteoDetalle struct {
	TenantID, Emisor, Tipo string
	Conteo
}

// Renglon de un desglose, con el periodo anterior para comparar.
type Renglon struct {
	Clave    string `json:"clave"`
	Actual   Conteo `json:"actual"`
	Anterior Conteo `json:"anterior"`
}

// Reporte de timbrado de [desde, hasta) contra [anterior_desde, desde).
type Reporte struct {
	Desde         time.Time        `json:"desde"`
	Hasta         time.Time        `json:"hasta"`
	AnteriorDesde time.Time        `json:"anterior_desde"`
	Actual        Conteo           `json:"actual"`
	Anterior      Conteo           `json:"anterior"`
	PorTenant     []Renglon        `json:"por_tenant"`
	PorEmisor     []Renglon        `json:"por_emisor"`
	PorTipo       []Renglon        `json:"por_tipo"`
	Errores       []ErrorFrecuente `json:"errores"`
}

// Reporte arma el reporte del periodo.
func (s *Service) Reporte(ctx context.Context, f Filtro, desde, hasta time.Time) (Reporte, error) {
	res, err := s.ResumenOperacion(ctx, f, desde, hasta) // valida el rango
	if err != nil {
		return Reporte{}, err
	}
	antes := desde.Add(-hasta.Sub(desde))
	actual, err := s.Eventos.Desglose(ctx, f, desde, hasta)
	if err != nil {
		return Reporte{}, repoErr(err, "La bitácora")
	}
	anterior, err := s.Eventos.Desglose(ctx, f, antes, desde)
	if err != nil {
		return Reporte{}, repoErr(err, "La bitácora")
	}
	r := Reporte{Desde: desde, Hasta: hasta, AnteriorDesde: antes, Errores: res.Errores,
		PorTenant: comparar(actual, anterior, func(c ConteoDetalle) string { return c.TenantID }),
		PorEmisor: comparar(actual, anterior, func(c ConteoDetalle) string { return c.Emisor }),
		PorTipo:   comparar(actual, anterior, func(c ConteoDetalle) string { return c.Tipo })}
	for _, c := range actual {
		r.Actual.sumar(c.Conteo)
	}
	for _, c := range anterior {
		r.Anterior.sumar(c.Conteo)
	}
	return r, nil
}

// comparar agrupa los dos periodos por clave, del que más timbra al que menos. Lo que dejó de timbrar
// también aparece: es lo que más interesa ver.
func comparar(actual, anterior []ConteoDetalle, clave func(ConteoDetalle) string) []Renglon {
	m := map[string]*Renglon{}
	de := func(c ConteoDetalle) *Renglon {
		k := clave(c)
		if m[k] == nil {
			m[k] = &Renglon{Clave: k}
		}
		return m[k]
	}
	for _, c := range actual {
		de(c).Actual.sumar(c.Conteo)
	}
	for _, c := range anterior {
		de(c).Anterior.sumar(c.Conteo)
	}
	out := make([]Renglon, 0, len(m))
	for _, r := range m {
		out = append(out, *r)
	}
	slices.SortFunc(out, func(a, b Renglon) int {
		return cmp.Or(cmp.Compare(b.Actual.Timbrados, a.Actual.Timbrados),
			cmp.Compare(b.Anterior.Timbrados, a.Anterior.Timbrados), cmp.Compare(a.Clave, b.Clave))
	})
	return out
}
