package mongodb

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/admin"
	"github.com/ovaldezb/valheis-timbrado/internal/emisor"
	"github.com/ovaldezb/valheis-timbrado/internal/stamping"
)

func TestReferenciaUnicaEnMongo(t *testing.T) {
	s := SolicitudStore{DB: dbFunc(t)}
	ref := stamping.RefUnica("t1", "EKU9003173C9", emisor.Ingreso, "TK-1")
	sol := func(id string, refUnica string) stamping.Solicitud {
		return stamping.Solicitud{ID: id, TenantID: "t1", RFC: "EKU9003173C9", Llave: id, Tipo: emisor.Ingreso,
			Referencia: "TK-1", RefUnica: refUnica, Estado: stamping.Procesando, LeaseHasta: now, CreatedAt: now, UpdatedAt: now}
	}
	// Sin referencia: muchas solicitudes conviven (el índice disperso no las incluye).
	for _, id := range []string{"sin-1", "sin-2"} {
		x := sol(id, "")
		x.Referencia = ""
		if err := s.Crear(ictx, x); err != nil {
			t.Fatal(err)
		}
	}
	// Varias llaves distintas con la misma referencia, al mismo tiempo: solo una entra.
	var wg sync.WaitGroup
	var mu sync.Mutex
	creadas, duplicadas := 0, 0
	for i := range 8 {
		wg.Go(func() {
			err := s.Crear(ictx, sol("k-"+string(rune('a'+i)), ref))
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				creadas++
			case errors.Is(err, stamping.ErrReferenciaExiste):
				duplicadas++
			default:
				t.Errorf("error inesperado: %v", err)
			}
		})
	}
	wg.Wait()
	if creadas != 1 || duplicadas != 7 {
		t.Fatalf("creadas = %d, duplicadas = %d", creadas, duplicadas)
	}
	activa, err := s.PorReferencia(ictx, ref)
	if err != nil || activa.Referencia != "TK-1" {
		t.Fatalf("%+v %v", activa, err)
	}
	// La misma llave sigue siendo ErrExists (la llave se revisa antes que la referencia).
	if err := s.Crear(ictx, activa); !errors.Is(err, stamping.ErrExists) {
		t.Fatalf("misma llave: %v", err)
	}

	// Rechazada: Guardar sin RefUnica quita el campo y la referencia queda libre.
	activa.Estado, activa.RefUnica = stamping.Rechazada, ""
	if err := s.Guardar(ictx, activa); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PorReferencia(ictx, ref); !errors.Is(err, stamping.ErrNotFound) {
		t.Fatalf("rechazada sigue activa: %v", err)
	}
	if err := s.Crear(ictx, sol("k-nueva", ref)); err != nil {
		t.Fatalf("referencia liberada: %v", err)
	}
	if _, err := s.PorReferencia(ictx, ""); !errors.Is(err, stamping.ErrNotFound) {
		t.Fatal(err)
	}
}

func TestBuscarPorLlaveYReferencia(t *testing.T) {
	db := dbFunc(t)
	b, s := BitacoraStore{DB: db}, EventosStore{DB: db}
	base := time.Date(2026, 12, 8, 18, 0, 0, 0, time.UTC)
	uno := evTimbre("pos", "EKU9003173C9", "ingreso", base, 400)
	uno.Llave, uno.Referencia = "k-1", "TK-100"
	otro := evTimbre("pos", "EKU9003173C9", "ingreso", base.Add(time.Minute), 400)
	otro.Llave, otro.Referencia = "k-2", "TK-101"
	for _, e := range []stamping.Evento{uno, otro} {
		if err := b.Registrar(ictx, e); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []admin.FiltroEventos{{Llave: "k-1"}, {Referencia: "TK-100"}, {TenantID: "pos", Referencia: "TK-100", Llave: "k-1"}} {
		f.Limit = 10
		evs, _, err := s.Buscar(ictx, f)
		if err != nil || len(evs) != 1 || evs[0].Referencia != "TK-100" || evs[0].Llave != "k-1" {
			t.Fatalf("%+v: %+v %v", f, evs, err)
		}
	}
}
