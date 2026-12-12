package mongodb

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/ovaldezb/valheis-timbrado/internal/emisor"
	"github.com/ovaldezb/valheis-timbrado/internal/stamping"
)

const uuidCanc = "AAAAAAAA-BBBB-4CCC-8DDD-000000000001"

func cancelacionDe(id string, estado stamping.EstadoCancelacion) stamping.Cancelacion {
	activa := uuidCanc
	if estado == stamping.CancRechazada {
		activa = ""
	}
	return stamping.Cancelacion{ID: id, TenantID: "t1", RFC: "EKU9003173C9", UUID: uuidCanc, Tipo: emisor.Ingreso, Llave: id,
		Motivo: "02", Huella: "h", Estado: estado, Activa: activa, LeaseHasta: now, CreatedAt: now, UpdatedAt: now}
}

func TestCancelacionUnicaActivaEnMongo(t *testing.T) {
	db := dbFunc(t)
	if d, err := db(ictx); err != nil {
		t.Fatal(err)
	} else if _, err := Apply(ictx, d, Indexes); err != nil {
		t.Fatal(err)
	}
	s := CancelacionStore{DB: db}
	// Varias llaves a la vez para el mismo CFDI: solo una queda activa.
	var wg sync.WaitGroup
	var mu sync.Mutex
	creadas, activas := 0, 0
	for i := range 8 {
		wg.Go(func() {
			err := s.Crear(ictx, cancelacionDe(fmt.Sprintf("k-%d", i), stamping.CancProcesando))
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				creadas++
			case errors.Is(err, stamping.ErrCancelacionActiva):
				activas++
			default:
				t.Errorf("error inesperado: %v", err)
			}
		})
	}
	wg.Wait()
	if creadas != 1 || activas != 7 {
		t.Fatalf("creadas = %d, activas = %d", creadas, activas)
	}
	viva, err := s.Activa(ictx, uuidCanc)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Crear(ictx, viva); !errors.Is(err, stamping.ErrExists) {
		t.Fatalf("misma llave: %v", err)
	}
	// Rechazada: el campo desaparece y el CFDI queda libre para otra llave.
	viva.Estado, viva.Activa = stamping.CancRechazada, ""
	if err := s.Guardar(ictx, viva); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Activa(ictx, uuidCanc); !errors.Is(err, stamping.ErrNotFound) {
		t.Fatalf("activa tras rechazo: %v", err)
	}
	if _, err := s.Activa(ictx, ""); !errors.Is(err, stamping.ErrNotFound) {
		t.Fatal("UUID vacío")
	}
	if err := s.Crear(ictx, cancelacionDe("otra", stamping.CancProcesando)); err != nil {
		t.Fatalf("nueva llave tras el rechazo: %v", err)
	}
	if err := s.Guardar(ictx, cancelacionDe("no-existe", stamping.CancProcesando)); !errors.Is(err, stamping.ErrNotFound) {
		t.Fatalf("guardar inexistente: %v", err)
	}
}

func TestCancelacionTomarYSeguir(t *testing.T) {
	s := CancelacionStore{DB: dbFunc(t)}
	prox := func(d time.Duration) *time.Time { x := now.Add(d); return &x }
	docs := []stamping.Cancelacion{
		cancelacionDe("en-proceso-vencida", stamping.CancEnProceso),
		cancelacionDe("pendiente-mas-vieja", stamping.CancPendiente),
		cancelacionDe("en-proceso-futura", stamping.CancEnProceso),
		cancelacionDe("cancelada", stamping.CancCancelada),
		cancelacionDe("sin-consulta", stamping.CancEnProceso),
	}
	docs[0].ProximaConsulta = prox(-time.Minute)
	docs[1].ProximaConsulta = prox(-time.Hour)
	docs[2].ProximaConsulta = prox(time.Hour)
	docs[3].ProximaConsulta = prox(-time.Hour)
	for i, d := range docs {
		d.Activa = "" // el índice no está aplicado aquí; la prueba es del filtro
		d.UUID = fmt.Sprintf("U-%d", i)
		if err := s.Crear(ictx, d); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.PorSeguir(ictx, now, 10)
	if err != nil || len(got) != 2 || got[0].ID != "pendiente-mas-vieja" || got[1].ID != "en-proceso-vencida" {
		t.Fatalf("%+v %v", got, err)
	}
	if got, _ := s.PorSeguir(ictx, now, 1); len(got) != 1 {
		t.Fatal("límite")
	}
	tomada, ok, err := s.Tomar(ictx, "en-proceso-vencida", now, now.Add(time.Minute))
	if err != nil || !ok || !tomada.LeaseHasta.Equal(now.Add(time.Minute)) || tomada.Estado != stamping.CancEnProceso {
		t.Fatalf("%+v %v %v", tomada, ok, err)
	}
	if _, ok, err := s.Tomar(ictx, "en-proceso-vencida", now, now.Add(time.Minute)); ok || err != nil {
		t.Fatal("el lease vigente impide tomarla otra vez")
	}
	if _, ok, _ := s.Tomar(ictx, "cancelada", now, now.Add(time.Minute)); ok {
		t.Fatal("una cancelada no se toma")
	}
	got1, err := s.Obtener(ictx, "pendiente-mas-vieja")
	if err != nil || got1.ProximaConsulta == nil {
		t.Fatalf("%+v %v", got1, err)
	}
	if _, err := s.Obtener(ictx, "nada"); !errors.Is(err, stamping.ErrNotFound) {
		t.Fatal(err)
	}
}

func TestComprobanteActualizarCancelacion(t *testing.T) {
	s := ComprobanteStore{DB: dbFunc(t)}
	r := stamping.ResumenCancelacion{Estado: stamping.CancEnProceso, Motivo: "02", Llave: "c", SolicitadaAt: now, Acuse: "<Acuse/>"}
	if err := s.ActualizarCancelacion(ictx, uuidCanc, r); !errors.Is(err, stamping.ErrNotFound) {
		t.Fatalf("inexistente: %v", err)
	}
	if err := s.Guardar(ictx, stamping.Comprobante{UUID: uuidCanc, RFC: "EKU9003173C9", Serie: "F", Folio: 1}); err != nil {
		t.Fatal(err)
	}
	if err := s.ActualizarCancelacion(ictx, uuidCanc, r); err != nil {
		t.Fatal(err)
	}
	c, err := s.PorUUID(ictx, uuidCanc)
	if err != nil || c.Cancelacion == nil || c.Cancelacion.Estado != stamping.CancEnProceso || c.Cancelacion.Acuse != "<Acuse/>" {
		t.Fatalf("%+v %v", c.Cancelacion, err)
	}
}

func TestUsoConCancelaciones(t *testing.T) {
	s := BitacoraStore{DB: dbFunc(t)}
	for _, e := range []stamping.Evento{
		{Evento: stamping.EvTimbrado, Estatus: stamping.EstatusExito},
		{Evento: stamping.EvCancelado, Estatus: stamping.EstatusExito, Operacion: stamping.OperacionCancelacion},
		{Evento: stamping.EvCancelacionRechazada, Estatus: stamping.EstatusError, Operacion: stamping.OperacionCancelacion},
		{Evento: stamping.EvCancelacionSolicitada, Estatus: stamping.EstatusExito, Operacion: stamping.OperacionCancelacion},
	} {
		e.TenantID, e.RFCEmisor, e.Tipo, e.SolicitadaAt = "t1", "EKU9003173C9", "ingreso", now
		if err := s.Registrar(ictx, e); err != nil {
			t.Fatal(err)
		}
	}
	us, err := s.Uso(ictx, "t1", now.Add(-time.Hour), now.Add(time.Hour), false)
	if err != nil || len(us) != 1 || us[0].Timbrados != 1 || us[0].Cancelados != 1 || us[0].Rechazos != 0 {
		t.Fatalf("%+v %v", us, err)
	}
}

func TestCancelacionSinBase(t *testing.T) {
	fail := DBFunc(func(context.Context) (*mongo.Database, error) { return nil, errors.New("sin base") })
	s := CancelacionStore{fail}
	errs := []error{s.Crear(ictx, stamping.Cancelacion{}), s.Guardar(ictx, stamping.Cancelacion{}),
		ComprobanteStore{fail}.ActualizarCancelacion(ictx, "u", stamping.ResumenCancelacion{})}
	_, err := s.Obtener(ictx, "x")
	errs = append(errs, err)
	_, _, err = s.Tomar(ictx, "x", now, now)
	errs = append(errs, err)
	_, err = s.PorSeguir(ictx, now, 1)
	errs = append(errs, err)
	for i, err := range errs {
		if err == nil || err.Error() != "sin base" {
			t.Errorf("%d: %v", i, err)
		}
	}
}
