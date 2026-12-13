package mongodb

import (
	"errors"
	"testing"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/acceso"
	"github.com/ovaldezb/valheis-timbrado/internal/admin"
	"github.com/ovaldezb/valheis-timbrado/internal/emisor"
	"github.com/ovaldezb/valheis-timbrado/internal/stamping"
)

func TestUsuarioStore(t *testing.T) {
	db := dbFunc(t)
	d, err := db(ictx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Apply(ictx, d, Indexes); err != nil {
		t.Fatal(err)
	}
	s := UsuarioStore{DB: db}
	u := admin.Usuario{ID: "u1", Email: "a@example.com", Nombre: "Ana", Rol: acceso.Admin, TenantID: "acme", Active: true, Version: 1,
		CreatedAt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)}
	if err := s.Create(ictx, u); err != nil {
		t.Fatal(err)
	}
	mismoCorreo := u
	mismoCorreo.ID = "u2"
	if err := s.Create(ictx, mismoCorreo); !errors.Is(err, admin.ErrExists) {
		t.Errorf("correo repetido: %v", err)
	}
	mismoCorreo.Email = "b@example.com"
	if err := s.Create(ictx, mismoCorreo); err != nil {
		t.Fatal(err)
	}
	got, err := s.Get(ictx, "u1")
	if err != nil || got.Rol != acceso.Admin || got.TenantID != "acme" || !got.Active {
		t.Errorf("%+v %v", got, err)
	}
	if _, err := s.Get(ictx, "nadie"); !errors.Is(err, admin.ErrNotFound) {
		t.Error(err)
	}
	p1, next, err := s.List(ictx, admin.Page{Limit: 1})
	if err != nil || len(p1) != 1 || next != "u1" {
		t.Fatal(p1, next, err)
	}
	if p2, next, err := s.List(ictx, admin.Page{Limit: 1, Cursor: next}); err != nil || len(p2) != 1 || p2[0].ID != "u2" || next != "" {
		t.Error(p2, next, err)
	}
	got.Active, got.Version = false, 2
	if err := s.Update(ictx, got, 1); err != nil {
		t.Fatal(err)
	}
	if err := s.Update(ictx, got, 1); !errors.Is(err, admin.ErrVersion) {
		t.Error(err)
	}
}

func TestFiltrosPorTenant(t *testing.T) {
	db := dbFunc(t)
	b, s := BitacoraStore{DB: db}, EventosStore{DB: db}
	base := time.Date(2026, 11, 10, 18, 0, 0, 0, time.UTC)
	fallo := stamping.Evento{TenantID: "acme", RFCEmisor: "EKU9003173C9", Evento: stamping.EvRechazoValidacion, Estatus: stamping.EstatusError,
		SolicitadaAt: base.Add(time.Minute), Error: &stamping.ErrorInfo{Codigo: "invalid_field"}}
	sinRFC := fallo
	sinRFC.TenantID, sinRFC.RFCEmisor = "beta", ""
	canc := fallo // spec 009: se cuenta aparte
	canc.Operacion, canc.Evento = stamping.OperacionCancelacion, stamping.EvCancelacionRechazada
	for _, e := range []stamping.Evento{
		canc,
		evTimbre("acme", "EKU9003173C9", "ingreso", base, 400), fallo, sinRFC,
		evTimbre("beta", "EKU9003173C9", "ingreso", base.Add(2*time.Minute), 900), // mismo RFC, otro tenant
		evTimbre("beta", "IIA040805DZ4", "nomina", base.Add(3*time.Minute), 900),
	} {
		if err := b.Registrar(ictx, e); err != nil {
			t.Fatal(err)
		}
	}
	desde, hasta := base.Add(-time.Hour), base.Add(time.Hour)
	for _, c := range []struct {
		f                     admin.Filtro
		sol, tim, fallos, det int64
		canc                  bool
	}{
		{admin.Filtro{}, 5, 3, 2, 5, true},
		{admin.Filtro{TenantID: "acme"}, 2, 1, 1, 2, true},
		{admin.Filtro{TenantID: "beta"}, 3, 2, 1, 3, false},
		{admin.Filtro{TenantID: "acme", Emisor: "IIA040805DZ4"}, 0, 0, 0, 0, false},
		{admin.Filtro{Emisor: "EKU9003173C9"}, 3, 2, 1, 3, true},
	} {
		r, err := s.Resumen(ictx, c.f, desde, hasta)
		if err != nil || r.Solicitudes != c.sol || r.Timbrados != c.tim || r.Fallos != c.fallos {
			t.Errorf("resumen %+v: %+v %v", c.f, r, err)
		}
		// El filtro también acota las cancelaciones: otro tenant no ve las de acme
		var rech int64
		if c.canc {
			rech = 1
		}
		if r.Cancelaciones != (admin.ResumenCancelaciones{Rechazadas: rech}) {
			t.Errorf("cancelaciones %+v: %+v", c.f, r.Cancelaciones)
		}
		ps, err := s.Serie(ictx, c.f, desde, hasta, admin.PorDia)
		var sol int64
		for _, p := range ps {
			sol += p.Solicitudes
		}
		if err != nil || sol != c.sol {
			t.Errorf("serie %+v: %+v %v", c.f, ps, err)
		}
		ds, err := s.Desglose(ictx, c.f, desde, hasta)
		var tot admin.Conteo
		for _, d := range ds {
			tot.Solicitudes, tot.Timbrados, tot.Fallos = tot.Solicitudes+d.Solicitudes, tot.Timbrados+d.Timbrados, tot.Fallos+d.Fallos
		}
		if err != nil || tot != (admin.Conteo{Solicitudes: c.sol, Timbrados: c.tim, Fallos: c.fallos}) || int64(len(ds)) != c.det {
			t.Errorf("desglose %+v: %+v %v", c.f, ds, err)
		}
	}
}

func TestEmisoresPorRFC(t *testing.T) {
	s := EmisorStore{DB: dbFunc(t)}
	for _, r := range []string{"AAA", "BBB", "CCC"} {
		if err := s.Create(ictx, emisor.Emisor{RFC: r, Active: true, Version: 1}); err != nil {
			t.Fatal(err)
		}
	}
	lista := func(f admin.EmisorFilter, cursor string) string {
		es, _, err := s.List(ictx, f, admin.Page{Limit: 10, Cursor: cursor})
		if err != nil {
			t.Fatal(err)
		}
		out := ""
		for _, e := range es {
			out += e.RFC
		}
		return out
	}
	if g := lista(admin.EmisorFilter{}, ""); g != "AAABBBCCC" {
		t.Error(g)
	}
	if g := lista(admin.EmisorFilter{RFCs: []string{"AAA", "CCC", "ZZZ"}}, ""); g != "AAACCC" {
		t.Error(g)
	}
	if g := lista(admin.EmisorFilter{RFCs: []string{"AAA", "CCC"}}, "AAA"); g != "CCC" {
		t.Error("con cursor", g)
	}
	if g := lista(admin.EmisorFilter{RFCs: []string{}}, ""); g != "" {
		t.Error("vacío es ninguno", g)
	}
}
