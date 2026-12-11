package stamping

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/emisor"
)

var acceso = Acceso{TenantID: "t1", Emisores: []string{rfcPrueba}}

func timbrado(t *testing.T, e *entorno, llave string) Resultado {
	t.Helper()
	r, err := e.svc.Timbrar(context.Background(), e.entrada(t, emisor.Ingreso, "ingreso.json", llave))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestConsultas(t *testing.T) {
	ctx := context.Background()
	e := nuevo(t)
	r := timbrado(t, e, "k-1")

	got, err := e.svc.PorUUID(ctx, acceso, r.UUID)
	// Las consultas devuelven el mismo XML que la respuesta de timbrado (spec 011, FR-007).
	if err != nil || got.UUID != r.UUID || r.XML == "" || got.XML != r.XML || got.Total != "5800.00" {
		t.Fatalf("%+v %v", got, err)
	}
	got, err = e.svc.PorSerieFolio(ctx, acceso, rfcPrueba, "F", 1)
	if err != nil || got.UUID != r.UUID || got.XML != r.XML {
		t.Fatalf("%+v %v", got, err)
	}
	got, err = e.svc.PorLlave(ctx, acceso, rfcPrueba, "k-1")
	if err != nil || got.UUID != r.UUID || len(got.Historial) != 4 || got.XML != r.XML {
		t.Fatalf("%+v %v", got, err)
	}

	// FR-024: un emisor no autorizado es "no encontrado", exista o no.
	otro := Acceso{TenantID: "t2", Emisores: []string{"OTRO"}}
	for name, f := range map[string]func() error{
		"uuid":        func() error { _, err := e.svc.PorUUID(ctx, otro, r.UUID); return err },
		"serie":       func() error { _, err := e.svc.PorSerieFolio(ctx, otro, rfcPrueba, "F", 1); return err },
		"llave":       func() error { _, err := e.svc.PorLlave(ctx, otro, rfcPrueba, "k-1"); return err },
		"uuid falso":  func() error { _, err := e.svc.PorUUID(ctx, acceso, "no-existe"); return err },
		"folio falso": func() error { _, err := e.svc.PorSerieFolio(ctx, acceso, rfcPrueba, "F", 99); return err },
		"llave falsa": func() error { _, err := e.svc.PorLlave(ctx, acceso, rfcPrueba, "zzz"); return err },
	} {
		if err := f(); apperr.As(err).Type != apperr.NotFound {
			t.Errorf("%s: %v", name, err)
		}
	}
	// La misma llave de otro tenant con acceso al emisor es otra operación.
	if _, err := e.svc.PorLlave(ctx, Acceso{TenantID: "t2", Emisores: []string{rfcPrueba}}, rfcPrueba, "k-1"); apperr.As(err).Type != apperr.NotFound {
		t.Fatal(err)
	}
}

func TestConsultaPorLlaveNoTimbrada(t *testing.T) {
	ctx := context.Background()
	e := nuevo(t)
	e.mem.PAC.Errores = []error{apperr.New(apperr.Pac, "pac_error", "rechazo")}
	_, _ = e.svc.Timbrar(ctx, e.entrada(t, emisor.Ingreso, "ingreso.json", "k-1"))
	got, err := e.svc.PorLlave(ctx, acceso, rfcPrueba, "k-1")
	if err != nil || got.Estado != Rechazada || got.Error == nil || got.Error.Codigo != "pac_error" || got.Folio != 1 || got.XML != "" {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestConsultasConFallas(t *testing.T) {
	ctx := context.Background()
	e := nuevo(t)
	r := timbrado(t, e, "k-1")
	e.mem.Comprobantes.FailLeer = errors.New("x")
	if _, err := e.svc.PorUUID(ctx, acceso, r.UUID); apperr.As(err).Type != apperr.Unavailable {
		t.Fatal(err)
	}
	if _, err := e.svc.PorSerieFolio(ctx, acceso, rfcPrueba, "F", 1); apperr.As(err).Type != apperr.Unavailable {
		t.Fatal(err)
	}
	if _, err := e.svc.PorLlave(ctx, acceso, rfcPrueba, "k-1"); apperr.As(err).Type != apperr.Unavailable {
		t.Fatal(err)
	}
	e.mem.Solicitudes.FailObtener = errors.New("x")
	if _, err := e.svc.PorLlave(ctx, acceso, rfcPrueba, "k-1"); apperr.As(err).Type != apperr.Unavailable {
		t.Fatal(err)
	}

}

func TestBitacoraDelTenant(t *testing.T) {
	ctx := context.Background()
	e := nuevo(t)
	timbrado(t, e, "k-1")
	e.mem.Bitacora.Eventos = append(e.mem.Bitacora.Eventos, Evento{TenantID: "t2", Evento: EvTimbrado})

	evs, _, err := e.svc.ConsultarBitacora(ctx, acceso, FiltroBitacora{TenantID: "t2", Limit: 1000})
	if err != nil || len(evs) != 1 || evs[0].TenantID != "t1" {
		t.Fatalf("%+v %v", evs, err)
	}
	if f := e.mem.Bitacora.UltimoFil; f.TenantID != "t1" || f.Limit != 50 {
		t.Fatalf("filtro = %+v", f)
	}
	_, _, err = e.svc.ConsultarBitacora(ctx, acceso, FiltroBitacora{Desde: ahora, Hasta: ahora.Add(-time.Hour)})
	tipoErr(t, err, apperr.Validation, "")

	e.mem.Bitacora.FailLeer = apperr.Invalid("cursor", "inválido", "")
	_, _, err = e.svc.ConsultarBitacora(ctx, acceso, FiltroBitacora{})
	tipoErr(t, err, apperr.Validation, "")
	e.mem.Bitacora.FailLeer = errors.New("mongo")
	_, _, err = e.svc.ConsultarBitacora(ctx, acceso, FiltroBitacora{})
	tipoErr(t, err, apperr.Unavailable, "")
}

func TestUso(t *testing.T) {
	ctx := context.Background()
	e := nuevo(t)
	timbrado(t, e, "k-1")
	timbrado(t, e, "k-2")
	in := e.entrada(t, emisor.Ingreso, "ingreso.json", "k-3")
	in.Body = []byte(`{"x":1}`)
	_, _ = e.svc.Timbrar(ctx, in)

	us, err := e.svc.Uso(ctx, acceso, ahora.Add(-time.Hour), ahora.Add(time.Hour), false)
	if err != nil || len(us) != 1 || us[0].Timbrados != 2 || us[0].Rechazos != 1 {
		t.Fatalf("%+v %v", us, err)
	}
	for _, c := range [][2]time.Time{{}, {ahora, ahora}, {ahora.AddDate(-2, 0, 0), ahora}} {
		if _, err := e.svc.Uso(ctx, acceso, c[0], c[1], true); apperr.As(err).Type != apperr.Validation {
			t.Fatalf("%v: %v", c, err)
		}
	}
	e.mem.Bitacora.FailLeer = errors.New("x")
	if _, err := e.svc.Uso(ctx, acceso, ahora.Add(-time.Hour), ahora, true); apperr.As(err).Type != apperr.Unavailable {
		t.Fatal(err)
	}
}

// Un comprobante timbrado antes de la spec 011 no tiene XML guardado: se consulta sin xml.
func TestConsultaDeComprobanteSinXML(t *testing.T) {
	e := nuevo(t)
	r := timbrado(t, e, "k-1")
	c := e.mem.Comprobantes.M[r.UUID]
	c.XML = nil
	e.mem.Comprobantes.M[r.UUID] = c
	got, err := e.svc.PorUUID(context.Background(), acceso, r.UUID)
	if err != nil || got.Estado != Timbrada || got.UUID != r.UUID || got.XML != "" {
		t.Fatalf("%+v %v", got, err)
	}
}
