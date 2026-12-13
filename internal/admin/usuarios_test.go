package admin

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/acceso"
	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/catalog"
	"github.com/ovaldezb/valheis-timbrado/internal/obs"
	"github.com/ovaldezb/valheis-timbrado/internal/stamping"
)

func codigo(err error) string {
	if e, ok := errors.AsType[*apperr.Error](err); ok {
		return e.Code
	}
	return ""
}

type fixtureM struct {
	*Service
	m *InMemory
}

func fixtureMem() fixtureM {
	svc, m := NewInMemory(catalog.Basic(), func() time.Time { return t0 }, bytes.NewReader(nil), obs.NewLogger(&bytes.Buffer{}, "pruebas"))
	return fixtureM{svc, m}
}

func TestCreateUsuario(t *testing.T) {
	f := fixtureMem()
	f.m.Tenants.M["acme"] = Tenant{ID: "acme", Active: true}
	a := Actor{ARN: "op"}
	for nombre, in := range map[string]CreateUsuarioInput{
		"correo":              {Email: "no es correo", Nombre: "N", Rol: acceso.SuperAdmin},
		"correo con nombre":   {Email: "Ana <ana@example.com>", Nombre: "N", Rol: acceso.SuperAdmin},
		"sin nombre":          {Email: "a@example.com", Rol: acceso.SuperAdmin},
		"sin rol":             {Email: "a@example.com", Nombre: "N"},
		"cliente sin tenant":  {Email: "a@example.com", Nombre: "N", Rol: acceso.Admin},
		"tenant inexistente":  {Email: "a@example.com", Nombre: "N", Rol: acceso.Admin, TenantID: "nadie"},
		"super con un tenant": {Email: "a@example.com", Nombre: "N", Rol: acceso.SuperAdmin, TenantID: "acme"},
	} {
		if _, _, err := f.CreateUsuario(ctx, a, in); codigo(err) != "invalid_field" {
			t.Errorf("%s: %v", nombre, err)
		}
	}
	if f.m.Directorio.Invitaciones != 0 {
		t.Fatal("no se invita a nadie con datos inválidos")
	}

	in := CreateUsuarioInput{Email: "a@example.com", Nombre: " Ana ", Rol: acceso.Admin, TenantID: "acme"}
	// La base falla después de crear la cuenta: repetir el alta la vincula sin otra invitación
	f.m.Usuarios.Fail = errors.New("caída")
	if _, _, err := f.CreateUsuario(ctx, a, in); codigo(err) != "storage_unavailable" {
		t.Fatal(err)
	}
	f.m.Usuarios.Fail = nil
	u, invitado, err := f.CreateUsuario(ctx, a, in)
	if err != nil || invitado || u.Nombre != "Ana" || f.m.Directorio.Invitaciones != 1 {
		t.Fatal(u, invitado, err)
	}
	if _, _, err := f.CreateUsuario(ctx, a, in); codigo(err) != "already_exists" {
		t.Error(err)
	}
	f.m.Directorio.Fail = errors.New("caído")
	if _, _, err := f.CreateUsuario(ctx, a, in); codigo(err) != "directorio_unavailable" {
		t.Error(err)
	}
	f.m.Tenants.Fail = errors.New("caída")
	if _, _, err := f.CreateUsuario(ctx, a, in); codigo(err) != "storage_unavailable" {
		t.Error(err)
	}
}

func TestUpdateUsuario(t *testing.T) {
	f := fixtureMem()
	f.m.Tenants.M["acme"] = Tenant{ID: "acme", Active: true}
	a := Actor{ARN: "op"}
	u, _, err := f.CreateUsuario(ctx, a, CreateUsuarioInput{Email: "a@example.com", Nombre: "Ana", Rol: acceso.Admin, TenantID: "acme"})
	if err != nil {
		t.Fatal(err)
	}
	v := func(n int64) *int64 { return &n }
	super, vacio, si, no, nombre := acceso.SuperAdmin, "", true, false, "Ana María"
	if _, err := f.UpdateUsuario(ctx, a, "otro", u.ID, UpdateUsuarioInput{}); codigo(err) != "invalid_field" {
		t.Error("sin versión", err)
	}
	if _, err := f.UpdateUsuario(ctx, a, "otro", "nadie", UpdateUsuarioInput{Version: v(1)}); codigo(err) != "not_found" {
		t.Error(err)
	}
	if _, err := f.UpdateUsuario(ctx, a, "otro", u.ID, UpdateUsuarioInput{Version: v(9)}); codigo(err) != "version_conflict" {
		t.Error(err)
	}
	// Subir de rol sin soltar el tenant no es válido
	if _, err := f.UpdateUsuario(ctx, a, "otro", u.ID, UpdateUsuarioInput{Version: v(1), Rol: &super}); codigo(err) != "invalid_field" {
		t.Error(err)
	}
	u, err = f.UpdateUsuario(ctx, a, "otro", u.ID, UpdateUsuarioInput{Version: v(1), Rol: &super, TenantID: &vacio, Nombre: &nombre})
	if err != nil || u.Rol != super || u.Version != 2 || u.Nombre != nombre {
		t.Fatal(u, err)
	}
	// Si Cognito falla al dar de baja, el acceso ya quedó cortado
	f.m.Directorio.Fail = errors.New("caído")
	if u, err = f.UpdateUsuario(ctx, a, "otro", u.ID, UpdateUsuarioInput{Version: v(2), Active: &no}); err != nil || u.Active {
		t.Fatal(u, err)
	}
	if _, err := f.SesionDe(ctx, u.ID); codigo(err) != "sin_acceso" {
		t.Error(err)
	}
	if err := f.Reinvitar(ctx, a, u.ID); codigo(err) != "usuario_inactive" {
		t.Error(err)
	}
	// Al activar, en cambio, sin Cognito no hay acceso que dar
	if _, err := f.UpdateUsuario(ctx, a, "otro", u.ID, UpdateUsuarioInput{Version: v(3), Active: &si}); codigo(err) != "directorio_unavailable" {
		t.Error(err)
	}
	f.m.Directorio.Fail = nil
	if u, err = f.UpdateUsuario(ctx, a, "otro", u.ID, UpdateUsuarioInput{Version: v(3), Active: &si}); err != nil || !u.Active {
		t.Error(u, err)
	}
	f.m.Directorio.Fail = ErrYaEntro
	if err := f.Reinvitar(ctx, a, u.ID); codigo(err) != "usuario_activo" {
		t.Error(err)
	}
	f.m.Directorio.Fail = errors.New("caído")
	if err := f.Reinvitar(ctx, a, u.ID); codigo(err) != "directorio_unavailable" {
		t.Error(err)
	}
}

func TestReporte(t *testing.T) {
	f := fixtureMem()
	ev := func(tenant, rfc, tipo string, dias int, ok bool) stamping.Evento {
		at := t0.Add(-time.Duration(dias)*24*time.Hour - time.Hour)
		e := stamping.Evento{TenantID: tenant, RFCEmisor: rfc, Tipo: tipo, SolicitadaAt: at, Evento: stamping.EvTimbrado, Estatus: stamping.EstatusExito, TimbradaAt: &at}
		if !ok {
			e.Evento, e.Estatus, e.TimbradaAt = stamping.EvRechazoValidacion, stamping.EstatusError, nil
			e.Error = &stamping.ErrorInfo{Codigo: "invalid_field", Mensaje: "m"}
		}
		return e
	}
	f.m.Eventos.E = []stamping.Evento{
		ev("a", "R1", "ingreso", 0, true), ev("a", "R1", "ingreso", 1, true), ev("a", "R1", "pago", 2, false),
		ev("b", "R2", "ingreso", 3, true),
		ev("a", "R1", "ingreso", 8, true), ev("c", "R3", "nomina", 9, true), // periodo anterior
		ev("a", "R1", "ingreso", 15, true), // fuera de los dos
	}
	// Una cancelación (spec 009) no es una solicitud de timbrado, ni en el reporte ni en la serie.
	canc := ev("a", "R1", "ingreso", 0, false)
	canc.Operacion = stamping.OperacionCancelacion
	f.m.Eventos.E = append(f.m.Eventos.E, canc)
	if s, err := f.m.Eventos.Serie(ctx, Filtro{}, t0.Add(-24*time.Hour), t0, PorDia); err != nil || len(s) != 1 || s[0].Solicitudes != 1 || s[0].Fallos != 0 {
		t.Errorf("serie = %+v %v", s, err)
	}
	r, err := f.Reporte(ctx, Filtro{}, t0.Add(-7*24*time.Hour), t0)
	if err != nil {
		t.Fatal(err)
	}
	if r.Actual != (Conteo{4, 3, 1}) || r.Anterior != (Conteo{2, 2, 0}) || !r.AnteriorDesde.Equal(t0.Add(-14*24*time.Hour)) {
		t.Errorf("%+v", r)
	}
	if len(r.PorTenant) != 3 || r.PorTenant[0].Clave != "a" || r.PorTenant[2].Clave != "c" || r.PorTenant[2].Anterior.Timbrados != 1 ||
		r.PorTipo[0].Clave != "ingreso" || r.PorTipo[0].Actual.Timbrados != 3 || len(r.Errores) != 1 {
		t.Errorf("%+v", r)
	}
	if r, err = f.Reporte(ctx, Filtro{TenantID: "b"}, t0.Add(-7*24*time.Hour), t0); err != nil || len(r.PorEmisor) != 1 || r.Actual.Solicitudes != 1 || r.Errores == nil {
		t.Errorf("%+v %v", r, err)
	}
	if _, err := f.Reporte(ctx, Filtro{}, t0, t0); codigo(err) != "invalid_field" {
		t.Error(err)
	}
	f.m.Eventos.Fail = errors.New("caída")
	if _, err := f.Reporte(ctx, Filtro{}, t0.Add(-time.Hour), t0); codigo(err) != "storage_unavailable" {
		t.Error(err)
	}
}
