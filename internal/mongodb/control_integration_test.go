package mongodb

import (
	"errors"
	"testing"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/admin"
	"github.com/ovaldezb/valheis-timbrado/internal/money"
	"github.com/ovaldezb/valheis-timbrado/internal/stamping"
)

func evTimbre(tenant, rfc, tipo string, at time.Time, lat int64) stamping.Evento {
	return stamping.Evento{TenantID: tenant, Ambiente: "pruebas", Evento: stamping.EvTimbrado, Estatus: stamping.EstatusExito,
		SolicitadaAt: at, TimbradaAt: &at, RFCEmisor: rfc, Tipo: tipo, UUID: "U-" + at.Format("150405"), CorrelationID: "c-" + at.Format("150405"),
		LatenciaPACms: lat, TokenLast4: "x9Qa", Origen: &stamping.Origen{IP: "203.0.113.7"}}
}

func TestEventosStore(t *testing.T) {
	db := dbFunc(t)
	b, s := BitacoraStore{DB: db}, EventosStore{DB: db}
	base := time.Date(2026, 11, 10, 18, 0, 0, 0, time.UTC)
	caida := stamping.Evento{TenantID: "acme", Evento: stamping.EvFallaPlataforma, Estatus: stamping.EstatusError,
		SolicitadaAt: base.Add(3 * time.Minute), RFCEmisor: "EKU9003173C9", Responsable: stamping.RespPlataforma, CorrelationID: "c-caida",
		Error: &stamping.ErrorInfo{Origen: "plataforma", Codigo: "storage_unavailable", Mensaje: "sin base"}}
	viejo := stamping.Evento{TenantID: "beta", Evento: stamping.EvRechazoValidacion, Estatus: stamping.EstatusError,
		SolicitadaAt: base.Add(4 * time.Minute), Error: &stamping.ErrorInfo{Codigo: "invalid_request", Mensaje: "x"}} // sin responsable (antes de la spec 007)
	pendiente := stamping.Evento{TenantID: "acme", Evento: stamping.EvErrorPAC, Estatus: stamping.EstatusPendiente,
		SolicitadaAt: base.Add(5 * time.Minute), Responsable: stamping.RespPAC, Error: &stamping.ErrorInfo{Codigo: "pac_pending"}}
	borde := evTimbre("acme", "EKU9003173C9", "pago", time.Date(2026, 12, 1, 5, 59, 0, 0, time.UTC), 0)
	diciembre := evTimbre("acme", "EKU9003173C9", "pago", time.Date(2026, 12, 1, 6, 0, 0, 0, time.UTC), 0)
	reintento := evTimbre("acme", "EKU9003173C9", "ingreso", base, 0)
	reintento.Evento = stamping.EvReintento
	for _, e := range []stamping.Evento{
		evTimbre("acme", "EKU9003173C9", "ingreso", base, 400),
		evTimbre("acme", "EKU9003173C9", "ingreso", base.Add(time.Minute), 600),
		evTimbre("beta", "IIA040805DZ4", "nomina", base.Add(2*time.Minute), 9000),
		caida, caida, viejo, pendiente, borde, diciembre, reintento,
		// Spec 009: no son solicitudes de timbrado
		{TenantID: "acme", Operacion: stamping.OperacionCancelacion, Evento: stamping.EvCancelado, Estatus: stamping.EstatusExito,
			SolicitadaAt: base.Add(5 * time.Minute), RFCEmisor: "EKU9003173C9", UUID: "U-C1"},
		{TenantID: "acme", Operacion: stamping.OperacionCancelacion, Evento: stamping.EvCancelacionRechazada, Estatus: stamping.EstatusError,
			SolicitadaAt: base.Add(6 * time.Minute), Responsable: stamping.RespCliente, LatenciaPACms: 99999,
			Error: &stamping.ErrorInfo{Codigo: "cancelacion_rechazada"}},
	} {
		if err := b.Registrar(ictx, e); err != nil {
			t.Fatal(err)
		}
	}

	desde, hasta, _ := admin.RangoPeriodo("2026-11")
	r, err := s.Resumen(ictx, admin.Filtro{}, desde, hasta)
	if err != nil {
		t.Fatal(err)
	}
	// 10 eventos; diciembre queda fuera por solicitada_at.
	if r.Solicitudes != 9 || r.Timbrados != 4 || r.Fallos != 4 ||
		r.PorResponsable["plataforma"] != 2 || r.PorResponsable["pac"] != 1 || r.PorResponsable["sin_clasificar"] != 1 {
		t.Fatalf("%+v", r)
	}
	if r.Errores[0].Codigo != "storage_unavailable" || r.Errores[0].Cantidad != 2 || r.Errores[0].Responsable != "plataforma" ||
		r.Errores[0].Mensaje != "sin base" || !r.Errores[0].UltimoAt.Equal(caida.SolicitadaAt) {
		t.Fatalf("errores = %+v", r.Errores)
	}
	if r.PorTenant[0].TenantID != "acme" || r.PorTenant[0].Timbrados != 3 || r.LatenciaPAC.P50 != 600 || r.LatenciaPAC.P95 != 9000 {
		t.Fatalf("tenants = %+v latencia = %+v", r.PorTenant, r.LatenciaPAC)
	}
	if r.Cancelaciones != (admin.ResumenCancelaciones{Canceladas: 1, Rechazadas: 1}) || r.PorResponsable["cliente"] != 0 || len(r.Errores) != 3 {
		t.Fatalf("cancelaciones = %+v responsables = %v errores = %+v", r.Cancelaciones, r.PorResponsable, r.Errores)
	}
	for op, n := range map[string]int{admin.OperacionTimbrado: 9, stamping.OperacionCancelacion: 2} {
		evs, _, err := s.Buscar(ictx, admin.FiltroEventos{Operacion: op, Desde: &desde, Hasta: &hasta, Page: admin.Page{Limit: 50}})
		if err != nil || len(evs) != n {
			t.Fatalf("%q: %d %v", op, len(evs), err)
		}
	}
	vacio, err := s.Resumen(ictx, admin.Filtro{}, desde.AddDate(-1, 0, 0), desde.AddDate(0, -11, 0))
	if err != nil || vacio.Solicitudes != 0 || vacio.Errores == nil {
		t.Fatalf("%+v %v", vacio, err)
	}

	cs, err := s.Facturables(ictx, desde, hasta)
	if err != nil {
		t.Fatal(err)
	}
	total := map[string]int64{}
	for _, c := range cs {
		total[c.TenantID+"/"+c.Tipo] += c.Cantidad
	}
	if total["acme/ingreso"] != 2 || total["acme/pago"] != 1 || total["beta/nomina"] != 1 || len(cs) != 3 {
		t.Fatalf("facturables = %+v", cs)
	}

	var uuids []string
	if err := s.DetalleFacturable(ictx, "acme", desde, hasta, func(e stamping.Evento) error {
		uuids = append(uuids, e.UUID)
		return nil
	}); err != nil || len(uuids) != 3 || uuids[2] != borde.UUID {
		t.Fatalf("%v %v", uuids, err)
	}
	alto := errors.New("alto")
	if err := s.DetalleFacturable(ictx, "acme", desde, hasta, func(stamping.Evento) error { return alto }); !errors.Is(err, alto) {
		t.Fatal(err)
	}

	evs, next, err := s.Buscar(ictx, admin.FiltroEventos{Responsable: "plataforma", Page: admin.Page{Limit: 1}})
	if err != nil || len(evs) != 1 || next == "" || evs[0].CorrelationID != "c-caida" {
		t.Fatalf("%+v %q %v", evs, next, err)
	}
	evs2, next2, err := s.Buscar(ictx, admin.FiltroEventos{Responsable: "plataforma", Page: admin.Page{Limit: 1, Cursor: next}})
	if err != nil || len(evs2) != 1 || next2 != "" {
		t.Fatalf("%+v %q %v", evs2, next2, err)
	}
	evs, _, _ = s.Buscar(ictx, admin.FiltroEventos{Codigo: "pac_pending", Page: admin.Page{Limit: 10}})
	if len(evs) != 1 || evs[0].Responsable != "pac" {
		t.Fatalf("%+v", evs)
	}
	evs, _, _ = s.Buscar(ictx, admin.FiltroEventos{TenantID: "acme", Emisor: "EKU9003173C9", Evento: stamping.EvTimbrado,
		UUID: borde.UUID, Desde: &desde, Hasta: &hasta, Page: admin.Page{Limit: 10}})
	if len(evs) != 1 || evs[0].TokenLast4 != "x9Qa" || evs[0].Origen.IP != "203.0.113.7" {
		t.Fatalf("%+v", evs)
	}
	if _, _, err := s.Buscar(ictx, admin.FiltroEventos{Page: admin.Page{Limit: 1, Cursor: "%%"}}); err == nil {
		t.Fatal("cursor inválido")
	}
}

func TestTarifaStore(t *testing.T) {
	s := TarifaStore{DB: dbFunc(t)}
	at := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	for _, tf := range []admin.Tarifa{
		{TenantID: "acme", VigenteDesde: "2026-10", PrecioUnitario: money.MustParse("1.20"), IVATasa: money.MustParse("0.160000"), Actor: "a", CreatedAt: at},
		{TenantID: "acme", VigenteDesde: "2026-12", PrecioUnitario: money.MustParse("1.10"), IVATasa: money.MustParse("0.16"), Actor: "a", CreatedAt: at},
		{TenantID: "acme", VigenteDesde: "2026-12", PrecioUnitario: money.MustParse("0.999999"), IVATasa: money.MustParse("0"), Actor: "b", CreatedAt: at},
		{TenantID: "beta", VigenteDesde: "2026-11", PrecioUnitario: money.MustParse("2"), IVATasa: money.MustParse("0.16"), Actor: "a", CreatedAt: at},
	} {
		if err := s.Guardar(ictx, tf); err != nil {
			t.Fatal(err)
		}
	}
	ts, err := s.Listar(ictx, "acme")
	if err != nil || len(ts) != 2 || ts[0].VigenteDesde != "2026-12" || ts[0].PrecioUnitario.String() != "0.999999" ||
		ts[0].Actor != "b" || !ts[0].CreatedAt.Equal(at) {
		t.Fatalf("%+v %v", ts, err)
	}
	todas, err := s.Todas(ictx)
	if err != nil || len(todas) != 3 {
		t.Fatalf("%+v %v", todas, err)
	}
}

func TestCorteStore(t *testing.T) {
	s := CorteStore{DB: dbFunc(t)}
	ec := admin.EstadoCuenta{Periodo: "2026-11", Moneda: "MXN", Tenants: []admin.CuentaTenant{{TenantID: "acme", Timbres: 4,
		Subtotal: "4.80", IVA: "0.77", Total: "5.57", Avisos: []string{}, Desglose: []admin.ConteoFacturable{{Emisor: "E", Tipo: "pago", Cantidad: 4}}}},
		Totales: admin.Totales{Timbres: 4, Subtotal: "4.80", IVA: "0.77", Total: "5.57"}}
	h, _ := admin.Huella(ec)
	k := admin.Corte{Periodo: "2026-11", Estado: ec, SHA256: h, Actor: "ana", CerradoAt: now}
	if err := s.Crear(ictx, k); err != nil {
		t.Fatal(err)
	}
	if err := s.Crear(ictx, k); !errors.Is(err, admin.ErrExists) {
		t.Fatalf("duplicado: %v", err)
	}
	got, err := s.Obtener(ictx, "2026-11")
	if err != nil {
		t.Fatal(err)
	}
	if h2, _ := admin.Huella(got.Estado); h2 != h || got.Actor != "ana" || got.Estado.Tenants[0].Desglose[0].Cantidad != 4 {
		t.Fatalf("la huella debe verificarse con lo guardado: %s %s %+v", h, h2, got)
	}
	if _, err := s.Obtener(ictx, "2026-10"); !errors.Is(err, admin.ErrNotFound) {
		t.Fatal(err)
	}
}

func TestSaldoStore(t *testing.T) {
	s := SaldoStore{DB: dbFunc(t)}
	desde, hasta, _ := admin.RangoPeriodo("2026-11")
	if p, u, err := s.Extremos(ictx, desde, hasta); p != nil || u != nil || err != nil {
		t.Fatal(p, u, err)
	}
	for i, usados := range []int64{100, 130, 160} {
		if err := s.Registrar(ictx, admin.LecturaSaldo{At: desde.Add(time.Duration(i) * 24 * time.Hour), Usados: usados, Disponibles: 1000 - usados}); err != nil {
			t.Fatal(err)
		}
	}
	_ = s.Registrar(ictx, admin.LecturaSaldo{At: hasta, Usados: 999})
	p, u, err := s.Extremos(ictx, desde, hasta)
	if err != nil || p.Usados != 100 || u.Usados != 160 || !p.At.Equal(desde) {
		t.Fatalf("%+v %+v %v", p, u, err)
	}
}
