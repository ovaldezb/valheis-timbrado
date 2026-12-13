package mongodb

import (
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/ovaldezb/valheis-timbrado/internal/admin"
	"github.com/ovaldezb/valheis-timbrado/internal/stamping"
)

func TestSerie(t *testing.T) {
	db := dbFunc(t)
	b, s := BitacoraStore{DB: db}, EventosStore{DB: db}
	dia := time.Date(2026, 11, 10, 6, 0, 0, 0, time.UTC) // medianoche en la Ciudad de México
	for _, e := range []stamping.Evento{
		evTimbre("acme", "EKU9003173C9", "ingreso", dia.Add(-time.Second), 300), // día anterior
		evTimbre("acme", "EKU9003173C9", "ingreso", dia, 400),
		evTimbre("beta", "IIA040805DZ4", "nomina", dia.Add(90*time.Minute), 900),
		{TenantID: "acme", Evento: stamping.EvRechazoValidacion, Estatus: stamping.EstatusError, SolicitadaAt: dia.Add(24 * time.Hour)}, // sin PAC
		evTimbre("acme", "EKU9003173C9", "ingreso", dia.Add(48*time.Hour), 1),                                                           // fuera del rango
	} {
		if err := b.Registrar(ictx, e); err != nil {
			t.Fatal(err)
		}
	}
	// Una cancelación (spec 009) no es una solicitud de timbrado.
	c, err := db.coll(ictx, "bitacora")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.InsertOne(ictx, bson.D{{Key: "solicitada_at", Value: dia}, {Key: "operacion", Value: "cancelacion"}, {Key: "estatus", Value: "error"}}); err != nil {
		t.Fatal(err)
	}

	ps, err := s.Serie(ictx, admin.Filtro{}, dia.Add(-24*time.Hour), dia.Add(48*time.Hour), admin.PorDia)
	if err != nil || len(ps) != 3 {
		t.Fatalf("%+v %v", ps, err)
	}
	if p := ps[1]; !p.Inicio.Equal(dia) || p.Solicitudes != 2 || p.Timbrados != 2 || p.Fallos != 0 || p.LatenciaP95 == nil || *p.LatenciaP95 != 900 {
		t.Fatalf("%+v", p)
	}
	if p := ps[2]; p.Fallos != 1 || p.Timbrados != 0 || p.LatenciaP95 != nil {
		t.Fatalf("%+v", p)
	}
	hs, err := s.Serie(ictx, admin.Filtro{}, dia, dia.Add(3*time.Hour), admin.PorHora)
	if err != nil || len(hs) != 2 || !hs[1].Inicio.Equal(dia.Add(time.Hour)) {
		t.Fatalf("%+v %v", hs, err)
	}
}
