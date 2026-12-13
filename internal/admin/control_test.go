package admin

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/money"
	"github.com/ovaldezb/valheis-timbrado/internal/stamping"
)

func mustErr(t *testing.T, err error, typ apperr.Type, code string) *apperr.Error {
	t.Helper()
	if err == nil {
		t.Fatalf("se esperaba %s/%s", typ, code)
	}
	e := apperr.As(err)
	if e.Type != typ || (code != "" && e.Code != code) {
		t.Fatalf("error = %s/%s %s %+v", e.Type, e.Code, e.Message, e.Fields)
	}
	return e
}

// timbre arma un evento facturable con timbrada_at en t.
func timbre(tenant, rfc, tipo string, t time.Time) stamping.Evento {
	return stamping.Evento{TenantID: tenant, RFCEmisor: rfc, Tipo: tipo, Evento: stamping.EvTimbrado,
		Estatus: stamping.EstatusExito, SolicitadaAt: t, TimbradaAt: &t, UUID: "U-" + t.Format("150405.000")}
}

func controlFixture(t *testing.T) (*fixture, *InMemory) {
	t.Helper()
	f := newFixture()
	m := &InMemory{Eventos: f.Eventos.(*MemEventos), Tarifas: f.Tarifas.(*MemTarifas), Cortes: f.Cortes.(*MemCortes),
		Saldos: f.Saldos.(*MemSaldos), SaldoMetricas: f.SaldoMetricas.(*FakeSaldoMetricas)}
	for _, id := range []string{"acme", "beta"} {
		f.tenants.M[id] = Tenant{ID: id, Name: strings.ToUpper(id), Active: true, Version: 1}
	}
	return f, m
}

func TestRangoPeriodo(t *testing.T) {
	d, h, err := RangoPeriodo("2026-12")
	if err != nil || !d.Equal(time.Date(2026, 12, 1, 6, 0, 0, 0, time.UTC)) || !h.Equal(time.Date(2027, 1, 1, 6, 0, 0, 0, time.UTC)) {
		t.Fatalf("%v %v %v", d, h, err)
	}
	for _, p := range []string{"2026-13", "2026-00", "26-01", "2026-1", "", "2026-12-01"} {
		if _, _, err := RangoPeriodo(p); err == nil {
			t.Errorf("%q debió rechazarse", p)
		}
	}
	if p := PeriodoDe(time.Date(2026, 12, 1, 5, 59, 0, 0, time.UTC)); p != "2026-11" {
		t.Fatalf("el borde del mes es en hora de México: %s", p)
	}
}

func TestImporte(t *testing.T) {
	casos := []struct {
		n                          int64
		precio, iva, sub, imp, tot string
	}{
		{3, "1.20", "0.16", "3.60", "0.58", "4.18"},
		{3, "0.333333", "0.160000", "1.00", "0.16", "1.16"},
		{1000, "0.85", "0", "850.00", "0.00", "850.00"},
		{0, "1.20", "0.16", "0.00", "0.00", "0.00"},
	}
	for _, c := range casos {
		s, i, to := Importe(c.n, money.MustParse(c.precio), money.MustParse(c.iva))
		if s.StringFixed(2) != c.sub || i.StringFixed(2) != c.imp || to.StringFixed(2) != c.tot {
			t.Errorf("%d × %s: %s %s %s", c.n, c.precio, s.StringFixed(2), i.StringFixed(2), to.StringFixed(2))
		}
	}
}

func TestGuardarTarifa(t *testing.T) {
	f, m := controlFixture(t)
	tf, err := f.GuardarTarifa(ctx, actor, "acme", TarifaInput{VigenteDesde: "2026-12", PrecioUnitario: dec("1.20")})
	if err != nil || tf.IVATasa.StringFixed(6) != "0.160000" || tf.Actor != actor.ARN {
		t.Fatalf("%+v %v", tf, err)
	}
	if a := f.audit.Records[len(f.audit.Records)-1]; a.Action != "tarifa.set" || a.Resource != "tenant/acme/tarifa/2026-12" {
		t.Fatalf("auditoría = %+v", a)
	}
	// Reemplazo del mismo mes: queda una sola, y la auditoría guarda la anterior.
	if _, err := f.GuardarTarifa(ctx, actor, "acme", TarifaInput{VigenteDesde: "2026-12", PrecioUnitario: dec("1.10"), IVATasa: dec("0")}); err != nil {
		t.Fatal(err)
	}
	if len(m.Tarifas.T) != 1 || f.audit.Records[len(f.audit.Records)-1].Before == nil {
		t.Fatalf("%+v", m.Tarifas.T)
	}

	e := mustErr(t, func() error {
		_, err := f.GuardarTarifa(ctx, actor, "acme", TarifaInput{VigenteDesde: "2026-1", PrecioUnitario: dec("0"), IVATasa: dec("1.5")})
		return err
	}(), apperr.Validation, "")
	if len(e.Fields) != 3 {
		t.Fatalf("%+v", e.Fields)
	}
	_, err = f.GuardarTarifa(ctx, actor, "acme", TarifaInput{VigenteDesde: "2026-12", PrecioUnitario: dec("1.1234567")})
	mustErr(t, err, apperr.Validation, "")
	_, err = f.GuardarTarifa(ctx, actor, "nadie", TarifaInput{VigenteDesde: "2026-12", PrecioUnitario: dec("1")})
	mustErr(t, err, apperr.NotFound, "not_found")
	_, err = f.GuardarTarifa(ctx, actor, "../x", TarifaInput{VigenteDesde: "2026-12", PrecioUnitario: dec("1")})
	mustErr(t, err, apperr.NotFound, "not_found")

	m.Cortes.M["2026-11"] = Corte{Periodo: "2026-11"}
	_, err = f.GuardarTarifa(ctx, actor, "acme", TarifaInput{VigenteDesde: "2026-11", PrecioUnitario: dec("1")})
	mustErr(t, err, apperr.Conflict, "periodo_cerrado")

	ts, err := f.ListarTarifas(ctx, "acme")
	if err != nil || len(ts) != 1 {
		t.Fatalf("%+v %v", ts, err)
	}
	if ts, _ := f.ListarTarifas(ctx, "beta"); ts == nil {
		t.Fatal("lista vacía, no nil")
	}
	m.Tarifas.Fail = errors.New("mongo")
	_, err = f.ListarTarifas(ctx, "acme")
	mustErr(t, err, apperr.Unavailable, "storage_unavailable")
}

func TestTarifaVigente(t *testing.T) {
	ts := []Tarifa{{VigenteDesde: "2026-10"}, {VigenteDesde: "2027-01"}, {VigenteDesde: "2026-12"}}
	if v := tarifaVigente(ts, "2026-11"); v.VigenteDesde != "2026-10" {
		t.Fatal(v)
	}
	if v := tarifaVigente(ts, "2027-03"); v.VigenteDesde != "2027-01" {
		t.Fatal(v)
	}
	if v := tarifaVigente(ts, "2026-09"); v != nil {
		t.Fatal(v)
	}
}

func sembrarNoviembre(m *InMemory) {
	nov := time.Date(2026, 11, 10, 18, 0, 0, 0, time.UTC)
	m.Eventos.E = []stamping.Evento{
		timbre("acme", "EKU9003173C9", "ingreso", nov),
		timbre("acme", "EKU9003173C9", "ingreso", nov.Add(time.Minute)),
		timbre("acme", "EKU9003173C9", "pago", nov.Add(2*time.Minute)),
		timbre("beta", "IIA040805DZ4", "nomina", nov),
		// Borde: 1 de diciembre a las 05:30 UTC sigue siendo noviembre en México.
		timbre("acme", "EKU9003173C9", "pago", time.Date(2026, 12, 1, 5, 30, 0, 0, time.UTC)),
		// Borde: 1 de diciembre a las 06:00 UTC ya es diciembre.
		timbre("acme", "EKU9003173C9", "pago", time.Date(2026, 12, 1, 6, 0, 0, 0, time.UTC)),
		// No facturables.
		{TenantID: "acme", Evento: stamping.EvReintento, Estatus: stamping.EstatusExito, SolicitadaAt: nov, TimbradaAt: &nov},
		{TenantID: "acme", Evento: stamping.EvRechazoValidacion, Estatus: stamping.EstatusError, SolicitadaAt: nov},
		{TenantID: "acme", Evento: stamping.EvErrorPAC, Estatus: stamping.EstatusPendiente, SolicitadaAt: nov},
	}
}

func TestEstadoDeCuenta(t *testing.T) {
	f, m := controlFixture(t)
	sembrarNoviembre(m)
	m.Tarifas.T = []Tarifa{
		{TenantID: "acme", VigenteDesde: "2026-10", PrecioUnitario: money.MustParse("1.20"), IVATasa: money.MustParse("0.16")},
		{TenantID: "acme", VigenteDesde: "2026-12", PrecioUnitario: money.MustParse("9.99"), IVATasa: money.MustParse("0.16")},
	}
	v, err := f.Facturacion(ctx, "2026-11")
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Tenants) != 2 || v.Cierre != nil || len(v.Diferencias) != 0 || v.Moneda != "MXN" {
		t.Fatalf("%+v", v)
	}
	acme, beta := v.Tenants[0], v.Tenants[1]
	if acme.TenantID != "acme" || acme.Nombre != "ACME" || acme.Timbres != 4 || acme.Tarifa.VigenteDesde != "2026-10" ||
		acme.Subtotal != "4.80" || acme.IVA != "0.77" || acme.Total != "5.57" || len(acme.Desglose) != 2 {
		t.Fatalf("acme = %+v", acme)
	}
	if acme.Desglose[0].Tipo != "ingreso" || acme.Desglose[0].Cantidad != 2 || acme.Desglose[1].Cantidad != 2 {
		t.Fatalf("desglose = %+v", acme.Desglose)
	}
	if beta.Timbres != 1 || beta.Tarifa != nil || beta.Total != "0.00" || len(beta.Avisos) != 1 || beta.Avisos[0] != "sin_tarifa" {
		t.Fatalf("beta = %+v", beta)
	}
	if v.Totales.Timbres != 5 || v.Totales.Total != "5.57" || v.Conciliacion == nil || v.Conciliacion.ConsumidosPAC != nil {
		t.Fatalf("totales = %+v %+v", v.Totales, v.Conciliacion)
	}
	if _, err := f.Facturacion(ctx, "noviembre"); err == nil {
		t.Fatal("periodo inválido")
	}
	m.Eventos.Fail = errors.New("mongo")
	_, err = f.Facturacion(ctx, "2026-11")
	mustErr(t, err, apperr.Unavailable, "storage_unavailable")
}

func TestCierreDelPeriodo(t *testing.T) {
	f, m := controlFixture(t)
	sembrarNoviembre(m)
	m.Tarifas.T = []Tarifa{{TenantID: "acme", VigenteDesde: "2026-11", PrecioUnitario: money.MustParse("1.20"), IVATasa: money.MustParse("0.16")}}

	_, err := f.CerrarPeriodo(ctx, actor, "2026-12") // t0 es 7 de diciembre: el mes no ha terminado
	mustErr(t, err, apperr.Validation, "periodo_abierto")
	_, err = f.CerrarPeriodo(ctx, actor, "2026-13")
	mustErr(t, err, apperr.Validation, "")

	c, err := f.CerrarPeriodo(ctx, actor, "2026-11")
	if err != nil {
		t.Fatal(err)
	}
	h, _ := Huella(c.Estado)
	if c.SHA256 != h || len(c.SHA256) != 64 || c.Actor != actor.ARN || c.Estado.Conciliacion != nil {
		t.Fatalf("%+v", c)
	}
	if a := f.audit.Records[len(f.audit.Records)-1]; a.Action != "facturacion.cierre" || a.Resource != "facturacion/2026-11" {
		t.Fatalf("auditoría = %+v", a)
	}
	_, err = f.CerrarPeriodo(ctx, actor, "2026-11")
	mustErr(t, err, apperr.Conflict, "periodo_cerrado")

	// Después del cierre: cambia la tarifa y llega un pendiente resuelto tarde.
	m.Tarifas.T[0].PrecioUnitario = money.MustParse("5")
	tarde := timbre("acme", "EKU9003173C9", "pago", time.Date(2026, 11, 30, 23, 0, 0, 0, time.UTC))
	tarde.Evento = stamping.EvPendienteResuelto
	m.Eventos.E = append(m.Eventos.E, tarde, timbre("gamma", "EKU9003173C9", "pago", time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)))

	v, err := f.Facturacion(ctx, "2026-11")
	if err != nil {
		t.Fatal(err)
	}
	if v.Cierre == nil || v.Cierre.SHA256 != c.SHA256 || v.Totales.Total != c.Estado.Totales.Total || v.Tenants[0].Timbres != 4 {
		t.Fatalf("el cierre no debe cambiar: %+v", v)
	}
	if len(v.Diferencias) != 2 || !strings.Contains(v.Diferencias[0], "acme: 4 timbres al cerrar, 5 hoy") ||
		!strings.Contains(v.Diferencias[1], "gamma: no estaba en el cierre") {
		t.Fatalf("diferencias = %v", v.Diferencias)
	}
	m.Cortes.Fail = errors.New("mongo")
	_, err = f.Facturacion(ctx, "2026-11")
	mustErr(t, err, apperr.Unavailable, "storage_unavailable")
}

func TestDiferenciasTenantQueDesaparece(t *testing.T) {
	d := diferencias(EstadoCuenta{Tenants: []CuentaTenant{{TenantID: "acme", Timbres: 3}}}, EstadoCuenta{})
	if len(d) != 1 || !strings.Contains(d[0], "acme: tenía 3 timbres") {
		t.Fatal(d)
	}
}

func TestConciliacion(t *testing.T) {
	f, m := controlFixture(t)
	sembrarNoviembre(m)
	nov := time.Date(2026, 11, 1, 7, 0, 0, 0, time.UTC)
	m.Saldos.L = []LecturaSaldo{
		{At: nov.Add(48 * time.Hour), Usados: 150, Disponibles: 850},
		{At: nov, Usados: 100, Disponibles: 900},
		{At: nov.Add(29 * 24 * time.Hour), Usados: 107, Disponibles: 893},
		{At: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC), Usados: 999}, // fuera del mes
	}
	v, err := f.Facturacion(ctx, "2026-11")
	if err != nil {
		t.Fatal(err)
	}
	c := v.Conciliacion
	if c.Facturables != 5 || c.ConsumidosPAC == nil || *c.ConsumidosPAC != 7 || *c.Diferencia != 2 || c.Lecturas == "" {
		t.Fatalf("%+v", c)
	}
	m.Saldos.L = []LecturaSaldo{{At: nov, Ilimitado: true}, {At: nov.Add(time.Hour), Ilimitado: true}}
	if v, _ := f.Facturacion(ctx, "2026-11"); v.Conciliacion.ConsumidosPAC != nil || !strings.Contains(v.Conciliacion.Nota, "ilimitada") {
		t.Fatalf("%+v", v.Conciliacion)
	}
	m.Saldos.L = []LecturaSaldo{{At: nov, Usados: 50}, {At: nov.Add(time.Hour), Usados: 10}}
	if v, _ := f.Facturacion(ctx, "2026-11"); v.Conciliacion.ConsumidosPAC != nil || !strings.Contains(v.Conciliacion.Nota, "no reporta") {
		t.Fatalf("%+v", v.Conciliacion)
	}
	m.Saldos.Fail = errors.New("mongo")
	_, err = f.Facturacion(ctx, "2026-11")
	mustErr(t, err, apperr.Unavailable, "storage_unavailable")
}

func TestRegistrarSaldo(t *testing.T) {
	f, m := controlFixture(t)
	f.pac.Saldo = Balance{Disponibles: 420, Usados: 80}
	l, err := f.RegistrarSaldo(ctx)
	if err != nil || l.Disponibles != 420 || !l.At.Equal(t0) || len(m.Saldos.L) != 1 || len(m.SaldoMetricas.V) != 1 || m.SaldoMetricas.V[0] != 420 {
		t.Fatalf("%+v %v %+v", l, err, m.SaldoMetricas.V)
	}
	f.pac.Saldo = Balance{Ilimitado: true}
	if _, err := f.RegistrarSaldo(ctx); err != nil || len(m.SaldoMetricas.V) != 1 {
		t.Fatal("una cuenta ilimitada no publica métrica")
	}
	m.Saldos.Fail = errors.New("mongo")
	_, err = f.RegistrarSaldo(ctx)
	mustErr(t, err, apperr.Unavailable, "storage_unavailable")
	f.pac.Fail = apperr.New(apperr.Unavailable, "pac_unavailable", "x")
	_, err = f.RegistrarSaldo(ctx)
	mustErr(t, err, apperr.Unavailable, "pac_unavailable")
}

func TestOperacion(t *testing.T) {
	f, m := controlFixture(t)
	base := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	ok := timbre("acme", "EKU9003173C9", "ingreso", base)
	ok.LatenciaPACms, ok.CorrelationID = 800, "c-ok"
	lento := timbre("beta", "IIA040805DZ4", "pago", base.Add(time.Minute))
	lento.LatenciaPACms = 9000
	caida := stamping.Evento{TenantID: "acme", Evento: stamping.EvFallaPlataforma, Estatus: stamping.EstatusError,
		Responsable: stamping.RespPlataforma, SolicitadaAt: base.Add(2 * time.Minute),
		Error: &stamping.ErrorInfo{Codigo: "storage_unavailable", Mensaje: "El almacenamiento no está disponible"}}
	// Spec 009: las cancelaciones se cuentan aparte y no son solicitudes ni fallos de timbrado.
	canc := func(ev, est string) stamping.Evento {
		return stamping.Evento{TenantID: "acme", Operacion: stamping.OperacionCancelacion, Evento: ev, Estatus: est,
			Responsable: stamping.RespCliente, SolicitadaAt: base.Add(3 * time.Minute), Error: &stamping.ErrorInfo{Codigo: "cancelacion_rechazada"}}
	}
	m.Eventos.E = []stamping.Evento{ok, lento, caida, caida,
		canc(stamping.EvCancelacionSolicitada, stamping.EstatusPendiente), canc(stamping.EvCancelado, stamping.EstatusExito),
		canc(stamping.EvCancelacionRechazada, stamping.EstatusError), canc(stamping.EvCancelacionPendiente, stamping.EstatusPendiente),
		canc(stamping.EvConflicto, stamping.EstatusError)}

	r, err := f.ResumenOperacion(ctx, Filtro{}, base.Add(-time.Hour), base.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if r.Solicitudes != 4 || r.Timbrados != 2 || r.Fallos != 2 || r.PorResponsable["plataforma"] != 2 || r.PorResponsable["cliente"] != 0 ||
		len(r.Errores) != 1 || r.Errores[0].Cantidad != 2 || r.PorTenant[0].TenantID != "acme" || r.LatenciaPAC.P95 != 800 {
		t.Fatalf("%+v", r)
	}
	if r.Cancelaciones != (ResumenCancelaciones{Solicitadas: 1, Canceladas: 1, Rechazadas: 1, Pendientes: 1}) {
		t.Fatalf("cancelaciones = %+v", r.Cancelaciones)
	}
	for op, n := range map[string]int{OperacionTimbrado: 4, stamping.OperacionCancelacion: 5, "": 9} {
		evs, _, err := f.BuscarEventos(ctx, FiltroEventos{Operacion: op})
		if err != nil || len(evs) != n {
			t.Fatalf("%q: %d %v", op, len(evs), err)
		}
	}
	_, _, err = f.BuscarEventos(ctx, FiltroEventos{Operacion: "marte"})
	mustErr(t, err, apperr.Validation, "")
	_, err = f.ResumenOperacion(ctx, Filtro{}, base, base)
	mustErr(t, err, apperr.Validation, "")
	_, err = f.ResumenOperacion(ctx, Filtro{}, base, base.Add(100*24*time.Hour))
	mustErr(t, err, apperr.Validation, "")

	evs, _, err := f.BuscarEventos(ctx, FiltroEventos{CorrelationID: "c-ok"})
	if err != nil || len(evs) != 1 || evs[0].TenantID != "acme" {
		t.Fatalf("%+v %v", evs, err)
	}
	evs, _, _ = f.BuscarEventos(ctx, FiltroEventos{Responsable: "plataforma", TenantID: "acme"})
	if len(evs) != 2 {
		t.Fatalf("%+v", evs)
	}
	_, _, err = f.BuscarEventos(ctx, FiltroEventos{Responsable: "marte"})
	mustErr(t, err, apperr.Validation, "")
	d, h := base, base.Add(-time.Hour)
	_, _, err = f.BuscarEventos(ctx, FiltroEventos{Desde: &d, Hasta: &h})
	mustErr(t, err, apperr.Validation, "")

	m.Eventos.Fail = errors.New("mongo")
	_, err = f.ResumenOperacion(ctx, Filtro{}, base.Add(-time.Hour), base)
	mustErr(t, err, apperr.Unavailable, "storage_unavailable")
	_, _, err = f.BuscarEventos(ctx, FiltroEventos{})
	mustErr(t, err, apperr.Unavailable, "storage_unavailable")
}

func TestResumenVacioSinNulos(t *testing.T) {
	f, _ := controlFixture(t)
	r, err := f.ResumenOperacion(ctx, Filtro{}, t0.Add(-time.Hour), t0)
	if err != nil || r.PorResponsable == nil || r.Errores == nil || r.PorTenant == nil {
		t.Fatalf("%+v %v", r, err)
	}
	evs, _, _ := f.BuscarEventos(ctx, FiltroEventos{})
	if evs == nil {
		t.Fatal("lista vacía, no nil")
	}
}

func TestDetalleFacturable(t *testing.T) {
	f, m := controlFixture(t)
	sembrarNoviembre(m)
	var uuids []string
	err := f.DetalleFacturable(ctx, "2026-11", "acme", func(e stamping.Evento) error {
		uuids = append(uuids, e.UUID)
		return nil
	})
	if err != nil || len(uuids) != 4 {
		t.Fatalf("%v %v", uuids, err)
	}
	mustErr(t, f.DetalleFacturable(ctx, "2026-11", "nadie", func(stamping.Evento) error { return nil }), apperr.NotFound, "not_found")
	mustErr(t, f.DetalleFacturable(ctx, "xx", "acme", func(stamping.Evento) error { return nil }), apperr.Validation, "")
	corte := errors.New("cliente desconectado")
	if err := f.DetalleFacturable(ctx, "2026-11", "acme", func(stamping.Evento) error { return corte }); !errors.Is(err, corte) &&
		apperr.As(err).Type != apperr.Unavailable {
		t.Fatal(err)
	}
	_ = context.Background()
}
