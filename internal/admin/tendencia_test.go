package admin

import (
	"errors"
	"testing"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/stamping"
)

func TestTendenciaPorDia(t *testing.T) {
	f, m := controlFixture(t)
	hoy := PorDia.Trunca(t0)
	// 05:59 UTC todavía es el día anterior en la Ciudad de México.
	borde := timbre("acme", "EKU9003173C9", "ingreso", hoy.Add(-time.Minute))
	borde.LatenciaPACms = 700
	fallo := stamping.Evento{TenantID: "beta", Evento: stamping.EvRechazoValidacion, Estatus: stamping.EstatusError, SolicitadaAt: hoy.Add(time.Minute)}
	m.Eventos.E = []stamping.Evento{borde, fallo, timbre("acme", "EKU9003173C9", "ingreso", hoy.Add(-80*time.Hour))}

	// `from` a media mañana: la serie empieza al inicio de ese día.
	r, err := f.Tendencia(ctx, Filtro{}, hoy.Add(-72*time.Hour+10*time.Hour), t0, PorDia)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Puntos) != 4 || !r.Desde.Equal(hoy.Add(-72*time.Hour)) || r.Por != PorDia {
		t.Fatalf("%+v", r)
	}
	ayer, actual := r.Puntos[2], r.Puntos[3]
	if ayer.Timbrados != 1 || ayer.Solicitudes != 1 || *ayer.LatenciaP95 != 700 || !ayer.Completo {
		t.Fatalf("ayer = %+v", ayer)
	}
	if actual.Fallos != 1 || actual.LatenciaP95 != nil || actual.Completo {
		t.Fatalf("hoy = %+v", actual)
	}
	if p := r.Puntos[0]; p.Solicitudes != 0 || !p.Completo || !p.Inicio.Equal(r.Desde) {
		t.Fatalf("un día sin solicitudes va en cero: %+v", p)
	}
}

func TestTendenciaPorHora(t *testing.T) {
	f, m := controlFixture(t)
	h := PorHora.Trunca(t0)
	m.Eventos.E = []stamping.Evento{timbre("acme", "EKU9003173C9", "ingreso", h.Add(-time.Minute))}
	r, err := f.Tendencia(ctx, Filtro{}, h.Add(-23*time.Hour), h.Add(30*time.Minute), PorHora)
	if err != nil || len(r.Puntos) != 24 || r.Puntos[22].Timbrados != 1 || r.Puntos[23].Completo {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestTendenciaErrores(t *testing.T) {
	f, m := controlFixture(t)
	for _, c := range []struct {
		desde, hasta time.Time
		por          Granularidad
	}{
		{t0.Add(-time.Hour), t0, "semana"},
		{t0, t0, PorDia},
		{time.Time{}, t0, PorDia},
		{t0.Add(-93 * 24 * time.Hour), t0, PorDia},
		{t0.Add(-8 * 24 * time.Hour), t0, PorHora},
	} {
		_, err := f.Tendencia(ctx, Filtro{}, c.desde, c.hasta, c.por)
		mustErr(t, err, apperr.Validation, "invalid_field")
	}
	m.Eventos.Fail = errors.New("mongo caído")
	_, err := f.Tendencia(ctx, Filtro{}, t0.Add(-time.Hour), t0, PorDia)
	mustErr(t, err, apperr.Unavailable, "")
}
