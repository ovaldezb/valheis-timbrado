package stamping

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/emisor"
)

func (e *entorno) conRef(t *testing.T, tipo emisor.TipoDoc, vector, llave, ref string) Entrada {
	in := e.entrada(t, tipo, vector, llave)
	in.Referencia = ref
	return in
}

func TestReferenciaEvitaDuplicadosConOtraLlave(t *testing.T) {
	ctx := context.Background()
	e := nuevo(t)
	r, err := e.svc.Timbrar(ctx, e.conRef(t, emisor.Ingreso, "ingreso.json", "k-1", "T-100"))
	if err != nil || r.Referencia != "T-100" {
		t.Fatalf("%+v %v", r, err)
	}
	sol := e.mem.Solicitudes.Unica()
	if sol.Referencia != "T-100" || sol.RefUnica != RefUnica("t1", rfcPrueba, emisor.Ingreso, "T-100") {
		t.Fatalf("solicitud = %+v", sol)
	}
	if c := e.mem.Comprobantes.M[r.UUID]; c.Referencia != "T-100" {
		t.Fatalf("comprobante = %+v", c)
	}
	if ev := e.mem.Bitacora.Eventos[0]; ev.Referencia != "T-100" || ev.Llave != "k-1" {
		t.Fatalf("evento = %+v", ev)
	}

	// El mismo ticket con otra llave: no se timbra, no consume folio y dice cuál fue el original.
	_, err = e.svc.Timbrar(ctx, e.conRef(t, emisor.Ingreso, "ingreso.json", "k-2", "T-100"))
	f := tipoErr(t, err, apperr.Conflict, "referencia_duplicada")
	if !strings.Contains(f.Message, r.UUID) || !strings.Contains(f.Detail, "idempotency_key: k-1") ||
		!strings.Contains(f.Detail, "estado: timbrada") {
		t.Fatalf("error = %+v", f)
	}
	if e.mem.PAC.Llamadas != 1 || len(e.mem.Solicitudes.M) != 1 {
		t.Fatalf("llamadas al PAC = %d, solicitudes = %d", e.mem.PAC.Llamadas, len(e.mem.Solicitudes.M))
	}
	ev := e.mem.Bitacora.Eventos[len(e.mem.Bitacora.Eventos)-1]
	if ev.Evento != EvConflicto || ev.Responsable != RespCliente || ev.UUID != r.UUID || ev.Referencia != "T-100" {
		t.Fatalf("evento = %+v", ev)
	}
	r3, err := e.svc.Timbrar(ctx, e.conRef(t, emisor.Ingreso, "ingreso.json", "k-3", "T-101"))
	if err != nil || r3.Folio != 2 {
		t.Fatalf("el rechazo no debe consumir folio: %+v %v", r3, err)
	}

	// Mismo ticket, otro tipo de documento (su complemento de pago): sí se timbra.
	if _, err := e.svc.Timbrar(ctx, e.conRef(t, emisor.Pago, "pago.json", "p-1", "T-100")); err != nil {
		t.Fatalf("%+v", apperr.As(err))
	}

	// Reintento con la llave original, con o sin referencia: devuelve el mismo comprobante.
	for _, ref := range []string{"T-100", ""} {
		rr, err := e.svc.Timbrar(ctx, e.conRef(t, emisor.Ingreso, "ingreso.json", "k-1", ref))
		if err != nil || !rr.Reintento || rr.UUID != r.UUID {
			t.Fatalf("reintento con referencia %q: %+v %v", ref, rr, err)
		}
	}
}

func TestReferenciaOtroTenantNoChoca(t *testing.T) {
	ctx := context.Background()
	e := nuevo(t)
	if _, err := e.svc.Timbrar(ctx, e.conRef(t, emisor.Ingreso, "ingreso.json", "k-1", "T-1")); err != nil {
		t.Fatal(err)
	}
	in := e.conRef(t, emisor.Ingreso, "ingreso.json", "k-1", "T-1")
	in.TenantID = "t2"
	if _, err := e.svc.Timbrar(ctx, in); err != nil {
		t.Fatalf("%+v", apperr.As(err))
	}
}

func TestReferenciaLibreTrasRechazoDelPAC(t *testing.T) {
	ctx := context.Background()
	e := nuevo(t)
	e.mem.PAC.Errores = []error{apperr.New(apperr.Pac, "pac_error", "Rechazado por el PAC")}
	_, err := e.svc.Timbrar(ctx, e.conRef(t, emisor.Ingreso, "ingreso.json", "k-1", "T-7"))
	tipoErr(t, err, apperr.Pac, "pac_error")
	if sol := e.mem.Solicitudes.Unica(); sol.Estado != Rechazada || sol.RefUnica != "" || sol.Referencia != "T-7" {
		t.Fatalf("solicitud = %+v", sol)
	}
	// El cliente corrige y manda el mismo ticket con una llave nueva.
	if r, err := e.svc.Timbrar(ctx, e.conRef(t, emisor.Ingreso, "ingreso.json", "k-2", "T-7")); err != nil || r.Estado != Timbrada {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestReferenciaPendienteBloquea(t *testing.T) {
	ctx := context.Background()
	e := nuevo(t)
	amb := apperr.New(apperr.Unavailable, "pac_unavailable", "timeout")
	e.mem.PAC.Errores = []error{amb, amb}
	r, err := e.svc.Timbrar(ctx, e.conRef(t, emisor.Ingreso, "ingreso.json", "k-1", "T-9"))
	if err != nil || r.Estado != Pendiente {
		t.Fatalf("%+v %v", r, err)
	}
	// Mientras está pendiente, SW pudo haberlo timbrado: otra llave con el mismo ticket se rechaza.
	_, err = e.svc.Timbrar(ctx, e.conRef(t, emisor.Ingreso, "ingreso.json", "k-2", "T-9"))
	if f := tipoErr(t, err, apperr.Conflict, "referencia_duplicada"); !strings.Contains(f.Detail, "estado: pendiente") {
		t.Fatalf("error = %+v", f)
	}
}

func TestReferenciaInvalida(t *testing.T) {
	e := nuevo(t)
	for _, ref := range []string{"T 100", strings.Repeat("x", 65), "=cmd()", "ñ"} {
		_, err := e.svc.Timbrar(context.Background(), e.conRef(t, emisor.Ingreso, "ingreso.json", "k-1", ref))
		f := tipoErr(t, err, apperr.Validation, "")
		if len(f.Fields) != 1 || f.Fields[0].Path != HeaderReferencia {
			t.Fatalf("%q: %+v", ref, f)
		}
	}
	for _, ref := range []string{"T-100", "pos/2026#12", "A.B:C_1"} {
		e := nuevo(t)
		if _, err := e.svc.Timbrar(context.Background(), e.conRef(t, emisor.Ingreso, "ingreso.json", "k-1", ref)); err != nil {
			t.Fatalf("%q: %+v", ref, apperr.As(err))
		}
	}
}

func TestReferenciaCarreraSinLectura(t *testing.T) {
	// La otra solicitud se rechazó entre el insert y la lectura: se pide reintentar.
	e := nuevo(t)
	e.mem.Solicitudes.M = map[string]Solicitud{"otra": {ID: "otra", RefUnica: RefUnica("t1", rfcPrueba, emisor.Ingreso, "T-1")}}
	err := e.svc.referenciaDuplicada(context.Background(), "inexistente", Entrada{Referencia: "T-1", Tipo: emisor.Ingreso}, Evento{})
	if f := tipoErr(t, err, apperr.Conflict, "referencia_duplicada"); !strings.Contains(f.Detail, "reintenta") {
		t.Fatalf("%+v", f)
	}
	e.mem.Solicitudes.FailObtener = errors.New("mongo caído")
	err = e.svc.referenciaDuplicada(context.Background(), "x", Entrada{Referencia: "T-1"}, Evento{})
	tipoErr(t, err, apperr.Unavailable, "storage_unavailable")
}

func TestConsultaPorReferencia(t *testing.T) {
	ctx := context.Background()
	e := nuevo(t)
	r, err := e.svc.Timbrar(ctx, e.conRef(t, emisor.Ingreso, "ingreso.json", "k-1", "T-100"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := e.svc.PorReferencia(ctx, acceso, rfcPrueba, emisor.Ingreso, "T-100")
	if err != nil || got.UUID != r.UUID || got.Referencia != "T-100" || got.Llave != "k-1" || r.XML == "" || got.XML != r.XML {
		t.Fatalf("%+v %v", got, err)
	}
	for nombre, f := range map[string]func() error{
		"otro tipo": func() error { _, err := e.svc.PorReferencia(ctx, acceso, rfcPrueba, emisor.Pago, "T-100"); return err },
		"otra referencia": func() error {
			_, err := e.svc.PorReferencia(ctx, acceso, rfcPrueba, emisor.Ingreso, "T-999")
			return err
		},
		"emisor ajeno": func() error {
			_, err := e.svc.PorReferencia(ctx, acceso, "XIA190128J61", emisor.Ingreso, "T-100")
			return err
		},
	} {
		if apperr.As(f()).Type != apperr.NotFound {
			t.Errorf("%s: se esperaba no encontrado", nombre)
		}
	}
	e.mem.Solicitudes.FailObtener = errors.New("mongo caído")
	_, err = e.svc.PorReferencia(ctx, acceso, rfcPrueba, emisor.Ingreso, "T-100")
	tipoErr(t, err, apperr.Unavailable, "")

	// Pendiente: el estado de la solicitud, con su referencia.
	e2 := nuevo(t)
	amb := apperr.New(apperr.Unavailable, "pac_unavailable", "timeout")
	e2.mem.PAC.Errores = []error{amb, amb}
	if _, err := e2.svc.Timbrar(ctx, e2.conRef(t, emisor.Ingreso, "ingreso.json", "k-1", "T-5")); err != nil {
		t.Fatal(err)
	}
	got, err = e2.svc.PorReferencia(ctx, acceso, rfcPrueba, emisor.Ingreso, "T-5")
	if err != nil || got.Estado != Pendiente || got.Referencia != "T-5" {
		t.Fatalf("%+v %v", got, err)
	}
}
