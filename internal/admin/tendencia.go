package admin

// Serie de tiempo de la operación (spec 012): los mismos conteos del resumen, por día o por hora, para
// ver la tendencia y proyectar. La regresión la calcula quien consume la serie.

import (
	"context"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
)

// Granularidad es el tamaño de cada punto de la serie.
type Granularidad string

// Granularidades de la tendencia.
const (
	PorDia  Granularidad = "dia"
	PorHora Granularidad = "hora"
)

// MaxRangoHoras acota la serie por hora (máximo 168 puntos).
const MaxRangoHoras = 7 * 24 * time.Hour

func (g Granularidad) paso() time.Duration {
	if g == PorHora {
		return time.Hour
	}
	return 24 * time.Hour
}

// Trunca lleva t al inicio de su día u hora en la Ciudad de México. Es UTC-6 todo el año (sin
// horario de verano desde 2022), así que todos los días miden 24 h.
func (g Granularidad) Trunca(t time.Time) time.Time {
	l := t.In(ZonaFacturacion)
	h := 0
	if g == PorHora {
		h = l.Hour()
	}
	return time.Date(l.Year(), l.Month(), l.Day(), h, 0, 0, 0, ZonaFacturacion).UTC()
}

// PuntoTendencia son los conteos de un día o una hora. Las cancelaciones no cuentan.
type PuntoTendencia struct {
	Inicio      time.Time `json:"inicio"`
	Solicitudes int64     `json:"solicitudes"`
	Timbrados   int64     `json:"timbrados"`
	Fallos      int64     `json:"fallos"`
	// LatenciaP95 es nil si ninguna solicitud llegó al PAC.
	LatenciaP95 *int64 `json:"latencia_p95_ms"`
	// Completo es falso en el día o la hora en curso: no debe entrar en una regresión.
	Completo bool `json:"completo"`
}

// Tendencia es la serie del periodo, sin huecos: un día sin solicitudes es un punto en cero.
type Tendencia struct {
	Desde  time.Time        `json:"desde"`
	Hasta  time.Time        `json:"hasta"`
	Por    Granularidad     `json:"por"`
	Puntos []PuntoTendencia `json:"puntos"`
}

// Tendencia arma la serie de [desde, hasta). Desde se lleva al inicio de su día u hora, para que el
// primer punto también esté completo.
func (s *Service) Tendencia(ctx context.Context, f Filtro, desde, hasta time.Time, por Granularidad) (Tendencia, error) {
	limite := MaxRangoOperacion
	var fs apperr.Fields
	switch por {
	case PorDia:
	case PorHora:
		limite = MaxRangoHoras
	default:
		fs.Add("por", "valor desconocido", "dia u hora")
	}
	if desde.IsZero() || hasta.IsZero() || !hasta.After(desde) {
		fs.Add("from", "from y to son obligatorios y from < to", "")
	} else if hasta.Sub(desde) > limite {
		fs.Add("to", "el rango máximo es de 92 días, o de 7 días por hora", "")
	}
	if err := fs.Err(); err != nil {
		return Tendencia{}, err
	}
	desde = por.Trunca(desde)
	medidos, err := s.Eventos.Serie(ctx, f, desde, hasta, por)
	if err != nil {
		return Tendencia{}, repoErr(err, "La bitácora")
	}
	m := make(map[int64]PuntoTendencia, len(medidos))
	for _, p := range medidos {
		m[p.Inicio.Unix()] = p
	}
	t := Tendencia{Desde: desde, Hasta: hasta.UTC(), Por: por, Puntos: []PuntoTendencia{}}
	fin := hasta
	if now := s.now(); now.Before(fin) {
		fin = now
	}
	for i := desde; i.Before(hasta); i = i.Add(por.paso()) {
		p := m[i.Unix()]
		p.Inicio, p.Completo = i, !i.Add(por.paso()).After(fin)
		t.Puntos = append(t.Puntos, p)
	}
	return t, nil
}
