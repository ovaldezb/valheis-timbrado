package mongodb

import (
	"bytes"
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/ovaldezb/valheis-timbrado/internal/admin"
	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/emisor"
	"github.com/ovaldezb/valheis-timbrado/internal/stamping"
)

func TestSolicitudStore(t *testing.T) {
	s := SolicitudStore{DB: dbFunc(t)}
	sol := stamping.Solicitud{ID: "c1", TenantID: "t1", RFC: "EKU9003173C9", Llave: "k", Tipo: emisor.Ingreso,
		Huella: "h", Estado: stamping.Procesando, LeaseHasta: now.Add(time.Minute),
		Historial: []stamping.Paso{{Estado: "recibida", At: now}}, CreatedAt: now, UpdatedAt: now}
	if err := s.Crear(ictx, sol); err != nil {
		t.Fatal(err)
	}
	if err := s.Crear(ictx, sol); !errors.Is(err, stamping.ErrExists) {
		t.Fatalf("duplicado: %v", err)
	}
	got, err := s.Obtener(ictx, "c1")
	if err != nil || got.Huella != "h" || !got.LeaseHasta.Equal(sol.LeaseHasta) || len(got.Historial) != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := s.Obtener(ictx, "nada"); !errors.Is(err, stamping.ErrNotFound) {
		t.Fatal(err)
	}

	// Lease vigente: nadie la toma.
	if _, ok, err := s.Tomar(ictx, "c1", now, now.Add(time.Minute)); ok || err != nil {
		t.Fatal(ok, err)
	}
	// Lease vencido: solo una de varias invocaciones concurrentes la toma.
	later := now.Add(2 * time.Minute)
	var wg sync.WaitGroup
	var mu sync.Mutex
	tomadas := 0
	for range 8 {
		wg.Go(func() {
			if _, ok, err := s.Tomar(ictx, "c1", later, later.Add(time.Minute)); ok && err == nil {
				mu.Lock()
				tomadas++
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if tomadas != 1 {
		t.Fatalf("tomadas = %d", tomadas)
	}

	got.Estado, got.UUID = stamping.Timbrada, "U"
	if err := s.Guardar(ictx, got); err != nil {
		t.Fatal(err)
	}
	// Una solicitud timbrada no se vuelve a tomar.
	if _, ok, err := s.Tomar(ictx, "c1", later.Add(time.Hour), later.Add(2*time.Hour)); ok || err != nil {
		t.Fatal(ok, err)
	}
	got.ID = "otra"
	if err := s.Guardar(ictx, got); !errors.Is(err, stamping.ErrNotFound) {
		t.Fatal(err)
	}
}

func TestComprobanteStore(t *testing.T) {
	s := ComprobanteStore{DB: dbFunc(t)}
	c := stamping.Comprobante{UUID: "U1", TenantID: "t1", RFC: "EKU9003173C9", Tipo: emisor.Ingreso, Serie: "F", Folio: 1,
		Total: "5800.00", Moneda: "MXN", Relacionados: []stamping.Relacionado{{UUID: "X", TipoRelacion: "01"}},
		XML: []byte(xmlConAcentos), CreatedAt: now}
	if err := s.Guardar(ictx, c); err != nil {
		t.Fatal(err)
	}
	if err := s.Guardar(ictx, c); err != nil { // reintento idempotente
		t.Fatal(err)
	}
	// El XML se guarda y se lee byte a byte (spec 011, FR-005).
	got, err := s.PorUUID(ictx, "U1")
	if err != nil || !bytes.Equal(got.XML, []byte(xmlConAcentos)) || got.Relacionados[0].TipoRelacion != "01" {
		t.Fatalf("%+v %v", got, err)
	}
	if got, err := s.PorSerieFolio(ictx, "EKU9003173C9", "F", 1); err != nil || got.UUID != "U1" || !bytes.Equal(got.XML, []byte(xmlConAcentos)) {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := s.PorSerieFolio(ictx, "EKU9003173C9", "F", 2); !errors.Is(err, stamping.ErrNotFound) {
		t.Fatal(err)
	}
	// Otro UUID con la misma serie y folio viola el índice único.
	c.UUID = "U2"
	if err := s.Guardar(ictx, c); err == nil {
		t.Fatal("se esperaba violación del índice único")
	}

	// Un comprobante timbrado antes de la spec 011 tiene xml_key/pdf_key y no xml: se lee sin
	// error y sin XML (research R5).
	db, err := s.DB(ictx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection("comprobantes").InsertOne(ictx, bson.M{"_id": "U9", "tenant_id": "t1",
		"rfc": "EKU9003173C9", "serie": "F", "folio": int64(9), "xml_key": "cfdi/viejo.xml", "pdf_key": "cfdi/viejo.pdf"}); err != nil {
		t.Fatal(err)
	}
	if got, err := s.PorUUID(ictx, "U9"); err != nil || got.UUID != "U9" || got.XML != nil {
		t.Fatalf("%+v %v", got, err)
	}
}

// xmlConAcentos tiene acentos, ñ, entidades y comillas, que deben sobrevivir la ida y vuelta.
const xmlConAcentos = `<?xml version="1.0" encoding="utf-8"?><cfdi:Comprobante Nombre="PEÑA &amp; ASOCIADOS" ` +
	`Descripcion="Camión &quot;rápido&quot;"><tfd:TimbreFiscalDigital UUID="U1"/></cfdi:Comprobante>`

func TestFolioCounter(t *testing.T) {
	db := dbFunc(t)
	s := FolioCounter{DB: db}
	var wg sync.WaitGroup
	var mu sync.Mutex
	vistos := map[int64]bool{}
	for range 20 {
		wg.Go(func() {
			f, err := s.Siguiente(ictx, "EKU9003173C9", "F", now)
			if err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			vistos[f] = true
			mu.Unlock()
		})
	}
	wg.Wait()
	for i := int64(1); i <= 20; i++ {
		if !vistos[i] {
			t.Fatalf("falta el folio %d: %v", i, vistos)
		}
	}
	fs, err := FolioStore{DB: db}.List(ictx, "EKU9003173C9")
	if err != nil || len(fs) != 1 || fs[0].Siguiente != 21 || fs[0].Asignados != 20 || fs[0].UltimoUso == nil {
		t.Fatalf("%+v %v", fs, err)
	}

	// Folio inicial configurado por el administrador.
	if _, err := (FolioStore{DB: db}).SetInicial(ictx, "EKU9003173C9", "NC", 500); err != nil {
		t.Fatal(err)
	}
	if f, err := s.Siguiente(ictx, "EKU9003173C9", "NC", now); err != nil || f != 500 {
		t.Fatal(f, err)
	}
	// Serie agotada.
	if _, err := (FolioStore{DB: db}).SetInicial(ictx, "EKU9003173C9", "Z", admin.MaxFolio); err != nil {
		t.Fatal(err)
	}
	if f, err := s.Siguiente(ictx, "EKU9003173C9", "Z", now); err != nil || f != admin.MaxFolio {
		t.Fatal(f, err)
	}
	if _, err := s.Siguiente(ictx, "EKU9003173C9", "Z", now); apperr.As(err).Code != "folio_exhausted" {
		t.Fatal(err)
	}
}

func TestBitacoraStore(t *testing.T) {
	s := BitacoraStore{DB: dbFunc(t)}
	mx, _ := time.LoadLocation(ZonaUso)
	// 2026-12-01 01:00 hora de México es 2026-12-01 07:00 UTC; 2026-11-30 23:00 México es 12-01 05:00 UTC.
	base := time.Date(2026, 12, 1, 1, 0, 0, 0, mx)
	ev := func(at time.Time, evento, estatus, tipo string) stamping.Evento {
		return stamping.Evento{TenantID: "t1", Ambiente: "pruebas", Evento: evento, Estatus: estatus, SolicitadaAt: at.UTC(),
			RFCEmisor: "EKU9003173C9", Tipo: tipo, CorrelationID: "c"}
	}
	for _, e := range []stamping.Evento{
		ev(base, stamping.EvTimbrado, stamping.EstatusExito, "ingreso"),
		ev(base.Add(time.Minute), stamping.EvTimbrado, stamping.EstatusExito, "ingreso"),
		ev(base.Add(time.Minute), stamping.EvPendienteResuelto, stamping.EstatusExito, "ingreso"),
		ev(base.Add(2*time.Minute), stamping.EvRechazoValidacion, stamping.EstatusError, "ingreso"),
		ev(base.Add(3*time.Minute), stamping.EvReintento, stamping.EstatusExito, "ingreso"),
		ev(base.Add(-2*time.Hour), stamping.EvTimbrado, stamping.EstatusExito, "pago"), // 30 de noviembre en México
		{TenantID: "t2", Evento: stamping.EvTimbrado, Estatus: stamping.EstatusExito, SolicitadaAt: base, RFCEmisor: "OTRO"},
	} {
		if err := s.Registrar(ictx, e); err != nil {
			t.Fatal(err)
		}
	}

	// Paginación estable, incluso con dos eventos en el mismo instante.
	var todos []stamping.Evento
	cursor := ""
	for range 10 {
		page, next, err := s.Consultar(ictx, stamping.FiltroBitacora{TenantID: "t1", Limit: 2, Cursor: cursor})
		if err != nil {
			t.Fatal(err)
		}
		todos = append(todos, page...)
		if next == "" {
			break
		}
		cursor = next
	}
	if len(todos) != 6 || todos[0].Evento != stamping.EvReintento || todos[5].Tipo != "pago" {
		t.Fatalf("%d eventos: %+v", len(todos), todos)
	}
	for i := 1; i < len(todos); i++ {
		if todos[i].SolicitadaAt.After(todos[i-1].SolicitadaAt) {
			t.Fatal("orden")
		}
	}

	got, _, err := s.Consultar(ictx, stamping.FiltroBitacora{TenantID: "t1", Limit: 50, Estatus: stamping.EstatusError,
		Emisor: "EKU9003173C9", Desde: base, Hasta: base.Add(time.Hour)})
	if err != nil || len(got) != 1 || got[0].Evento != stamping.EvRechazoValidacion {
		t.Fatalf("%+v %v", got, err)
	}
	for _, bad := range []string{"%%", "eA", "YWJjLmRlZg"} { // no base64, sin punto, punto con basura
		if _, _, err := s.Consultar(ictx, stamping.FiltroBitacora{TenantID: "t1", Limit: 5, Cursor: bad}); apperr.As(err).Type != apperr.Validation {
			t.Errorf("%q: %v", bad, err)
		}
	}

	us, err := s.Uso(ictx, "t1", base.AddDate(0, 0, -5), base.AddDate(0, 0, 5), true)
	if err != nil || len(us) != 2 {
		t.Fatalf("%+v %v", us, err)
	}
	if us[0] != (stamping.Uso{Periodo: "2026-11-30", Emisor: "EKU9003173C9", Tipo: "pago", Timbrados: 1}) ||
		us[1] != (stamping.Uso{Periodo: "2026-12-01", Emisor: "EKU9003173C9", Tipo: "ingreso", Timbrados: 3, Rechazos: 1}) {
		t.Fatalf("%+v", us)
	}
	us, err = s.Uso(ictx, "t1", base.AddDate(0, 0, -5), base.AddDate(0, 0, 5), false)
	if err != nil || len(us) != 2 || us[0].Periodo != "2026-11" || us[1].Periodo != "2026-12" {
		t.Fatalf("%+v %v", us, err)
	}
}

func TestEventoSinID(t *testing.T) {
	// La bitácora deja que Mongo asigne el _id: el documento guardado no tiene campos extra.
	db := dbFunc(t)
	if err := (BitacoraStore{DB: db}).Registrar(ictx, stamping.Evento{TenantID: "t"}); err != nil {
		t.Fatal(err)
	}
	d, _ := db(ictx)
	var raw bson.M
	if err := d.Collection("bitacora").FindOne(ictx, bson.D{}).Decode(&raw); err != nil {
		t.Fatal(err)
	}
	if _, ok := raw["_id"].(bson.ObjectID); !ok {
		t.Fatalf("%v", raw)
	}
}

func TestStampingSinBase(t *testing.T) {
	fail := DBFunc(func(context.Context) (*mongo.Database, error) { return nil, errors.New("sin base") })
	sol, comp, fol, bit := SolicitudStore{fail}, ComprobanteStore{fail}, FolioCounter{fail}, BitacoraStore{fail}
	errs := []error{
		sol.Crear(ictx, stamping.Solicitud{}), sol.Guardar(ictx, stamping.Solicitud{}),
		comp.Guardar(ictx, stamping.Comprobante{}),
		bit.Registrar(ictx, stamping.Evento{}),
	}
	_, err := sol.Obtener(ictx, "x")
	errs = append(errs, err)
	_, _, err = sol.Tomar(ictx, "x", now, now)
	errs = append(errs, err)
	_, err = comp.PorUUID(ictx, "x")
	errs = append(errs, err)
	_, err = fol.Siguiente(ictx, "r", "s", now)
	errs = append(errs, err)
	_, _, err = bit.Consultar(ictx, stamping.FiltroBitacora{})
	errs = append(errs, err)
	_, err = bit.Uso(ictx, "t", now, now, false)
	errs = append(errs, err)
	for i, err := range errs {
		if err == nil || err.Error() != "sin base" {
			t.Errorf("%d: %v", i, err)
		}
	}
}
