package mongodb

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/ovaldezb/valheis-timbrado/internal/admin"
	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/emisor"
	"github.com/ovaldezb/valheis-timbrado/internal/money"
)

func dbFunc(t *testing.T) DBFunc {
	db := testDB(t)
	if _, err := Apply(context.Background(), db, Indexes); err != nil {
		t.Fatal(err)
	}
	return func(context.Context) (*mongo.Database, error) { return db, nil }
}

var (
	ictx = context.Background()
	now  = time.Date(2026, 12, 7, 18, 0, 0, 0, time.UTC)
)

func sp(s string) *string { return &s }

func TestEmisorStore(t *testing.T) {
	s := EmisorStore{DB: dbFunc(t)}
	e := emisor.Emisor{RFC: "EKU9003173C9", Persona: "moral", Nombre: "ESCUELA", RegimenFiscal: sp("601"),
		CodigoPostal: "42501", Series: emisor.Series{Ingreso: sp("FA")}, Active: true,
		Certificados: []emisor.Certificado{{Numero: "30001000000500003416", ValidoDesde: now, ValidoHasta: now.AddDate(4, 0, 0)}},
		Version:      1, CreatedAt: now, UpdatedAt: now}
	if err := s.Create(ictx, e); err != nil {
		t.Fatal(err)
	}
	if err := s.Create(ictx, e); !errors.Is(err, admin.ErrExists) {
		t.Errorf("duplicado: %v", err)
	}
	got, err := s.Get(ictx, e.RFC)
	if err != nil || *got.Series.Ingreso != "FA" || got.Series.Pago != nil || !got.Certificados[0].ValidoHasta.Equal(e.Certificados[0].ValidoHasta) {
		t.Errorf("%+v %v", got, err)
	}
	if _, err := s.Get(ictx, "XIQB891116QE4"); !errors.Is(err, admin.ErrNotFound) {
		t.Error(err)
	}
	e2 := e
	e2.Nombre, e2.Version = "OTRO", 2
	if err := s.Update(ictx, e2, 1); err != nil {
		t.Fatal(err)
	}
	if err := s.Update(ictx, e2, 1); !errors.Is(err, admin.ErrVersion) {
		t.Errorf("versión: %v", err)
	}
	e2.RFC = "XIQB891116QE4"
	if err := s.Update(ictx, e2, 1); !errors.Is(err, admin.ErrNotFound) {
		t.Errorf("no existe: %v", err)
	}
	for _, rfc := range []string{"AAA010101AAA", "BBB010101BBB"} {
		x := e
		x.RFC, x.Active = rfc, rfc == "AAA010101AAA"
		s.Create(ictx, x)
	}
	page, next, err := s.List(ictx, admin.EmisorFilter{}, admin.Page{Limit: 2})
	if err != nil || len(page) != 2 || next != "BBB010101BBB" {
		t.Errorf("%d %q %v", len(page), next, err)
	}
	page, next, _ = s.List(ictx, admin.EmisorFilter{}, admin.Page{Limit: 2, Cursor: next})
	if len(page) != 1 || page[0].RFC != "EKU9003173C9" || next != "" {
		t.Errorf("segunda página: %+v %q", page, next)
	}
	active := false
	page, _, _ = s.List(ictx, admin.EmisorFilter{Active: &active}, admin.Page{Limit: 10})
	if len(page) != 1 || page[0].RFC != "BBB010101BBB" {
		t.Errorf("filtro: %+v", page)
	}
	ex, err := s.Exists(ictx, []string{"EKU9003173C9", "XIQB891116QE4"})
	if err != nil || !ex["EKU9003173C9"] || ex["XIQB891116QE4"] {
		t.Errorf("%v %v", ex, err)
	}
	if ex, _ := s.Exists(ictx, nil); len(ex) != 0 {
		t.Error("vacío")
	}
}

func TestTenantAndKeyStores(t *testing.T) {
	db := dbFunc(t)
	ts := TenantStore{DB: db}
	tn := admin.Tenant{ID: "acme", Name: "Acme", Emisores: []string{"EKU9003173C9"}, Active: true, Version: 1, CreatedAt: now, UpdatedAt: now}
	if err := ts.Create(ictx, tn); err != nil {
		t.Fatal(err)
	}
	if err := ts.Create(ictx, tn); !errors.Is(err, admin.ErrExists) {
		t.Error(err)
	}
	ts.Create(ictx, admin.Tenant{ID: "beta", Name: "B", Version: 1})
	got, err := ts.Get(ictx, "beta")
	if err != nil || got.Emisores == nil {
		t.Errorf("emisores vacíos, no nil: %+v %v", got, err)
	}
	if _, err := ts.Get(ictx, "nada"); !errors.Is(err, admin.ErrNotFound) {
		t.Error(err)
	}
	items, next, _ := ts.List(ictx, admin.Page{Limit: 1})
	if len(items) != 1 || next != "acme" {
		t.Errorf("%+v %q", items, next)
	}
	items, _, _ = ts.List(ictx, admin.Page{Limit: 1, Cursor: next})
	if items[0].ID != "beta" {
		t.Error(items)
	}
	tn.Version = 2
	if err := ts.Update(ictx, tn, 1); err != nil {
		t.Fatal(err)
	}
	ids, err := ts.WithEmisor(ictx, "EKU9003173C9")
	if err != nil || len(ids) != 1 || ids[0] != "acme" {
		t.Errorf("%v %v", ids, err)
	}
	// El TenancyStore del autorizador lee lo que escribe la administración.
	tt, err := (TenancyStore{DB: db}).TenantByID(ictx, "acme")
	if err != nil || !tt.Active || tt.Emisores[0] != "EKU9003173C9" {
		t.Errorf("%+v %v", tt, err)
	}

	ks := APIKeyStore{DB: db}
	k := admin.APIKey{Hash: "h1", TenantID: "acme", Last4: "AAAA", APIKeyID: "k1", Active: true, CreatedAt: now}
	if err := ks.Insert(ictx, k); err != nil {
		t.Fatal(err)
	}
	k2 := k
	k2.Hash = "h2"
	if err := ks.Insert(ictx, k2); !errors.Is(err, admin.ErrExists) {
		t.Errorf("api_key_id único: %v", err)
	}
	if err := ks.Revoke(ictx, "h1", now); err != nil {
		t.Fatal(err)
	}
	if err := ks.Revoke(ictx, "nada", now); !errors.Is(err, admin.ErrNotFound) {
		t.Error(err)
	}
	keys, err := ks.ListByTenant(ictx, "acme")
	if err != nil || len(keys) != 1 || keys[0].Active || !keys[0].RevokedAt.Equal(now) {
		t.Errorf("%+v %v", keys, err)
	}
	ak, err := (TenancyStore{DB: db}).APIKeyByHash(ictx, "h1")
	if err != nil || ak.Active {
		t.Errorf("el autorizador debe ver el token revocado: %+v %v", ak, err)
	}
}

func TestPlantillaStore(t *testing.T) {
	s := PlantillaStore{DB: dbFunc(t)}
	tasa := money.MustParse("0.160000")
	p := admin.Plantilla{RFC: "EKU9003173C9", Clave: "flete", ClaveProdServ: "78101800", ClaveUnidad: "E48",
		Descripcion: "Flete", ObjetoImp: "02", Active: true, Version: 1, CreatedAt: now, UpdatedAt: now,
		Impuestos: []admin.Impuesto{{Tipo: "traslado", Impuesto: "002", TipoFactor: "Tasa", TasaOCuota: &tasa},
			{Tipo: "traslado", Impuesto: "002", TipoFactor: "Exento"}}}
	if err := s.Create(ictx, p); err != nil {
		t.Fatal(err)
	}
	if err := s.Create(ictx, p); !errors.Is(err, admin.ErrExists) {
		t.Error(err)
	}
	got, err := s.Get(ictx, "EKU9003173C9", "flete")
	if err != nil || got.Impuestos[0].TasaOCuota.String() != "0.160000" || got.Impuestos[1].TasaOCuota != nil {
		t.Errorf("%+v %v", got, err)
	}
	if _, err := s.Get(ictx, "EKU9003173C9", "nada"); !errors.Is(err, admin.ErrNotFound) {
		t.Error(err)
	}
	p.Version, p.Descripcion = 2, "Flete foráneo"
	if err := s.Update(ictx, p, 1); err != nil {
		t.Fatal(err)
	}
	list, err := s.List(ictx, "EKU9003173C9")
	if err != nil || len(list) != 1 || list[0].Descripcion != "Flete foráneo" {
		t.Errorf("%+v %v", list, err)
	}
	// Una tasa corrupta en la base se informa, no se convierte en cero.
	db, _ := s.DB(ictx)
	db.Collection("plantillas").InsertOne(ictx, plantillaDoc{ID: "X:y", RFC: "X", Clave: "y",
		Impuestos: []impuestoDoc{{TasaOCuota: sp("abc")}}})
	if _, err := s.Get(ictx, "X", "y"); err == nil {
		t.Error("tasa corrupta")
	}
	if _, err := s.List(ictx, "X"); err == nil {
		t.Error("tasa corrupta en listado")
	}
}

func TestFolioStore(t *testing.T) {
	db := dbFunc(t)
	s := FolioStore{DB: db}
	f, err := s.SetInicial(ictx, "EKU9003173C9", "FA", 1500)
	if err != nil || f.Siguiente != 1500 || f.Asignados != 0 || f.Serie != "FA" {
		t.Fatalf("%+v %v", f, err)
	}
	if f, err = s.SetInicial(ictx, "EKU9003173C9", "FA", 2000); err != nil || f.Siguiente != 2000 {
		t.Errorf("sin asignados se puede cambiar: %+v %v", f, err)
	}
	d, _ := db(ictx)
	d.Collection("folios").UpdateOne(ictx, byID("EKU9003173C9:FA"), map[string]any{"$set": map[string]any{"asignados": 1}})
	if _, err := s.SetInicial(ictx, "EKU9003173C9", "FA", 1); !errors.Is(err, admin.ErrFolioAsignado) {
		t.Errorf("con asignados: %v", err)
	}
	list, err := s.List(ictx, "EKU9003173C9")
	if err != nil || len(list) != 1 || list[0].Siguiente != 2000 {
		t.Errorf("%+v %v", list, err)
	}
}

func TestAuditStore(t *testing.T) {
	s := AuditStore{DB: dbFunc(t)}
	tasa := money.MustParse("0.160000")
	for i, action := range []string{"emisor.create", "tenant.create", "plantilla.create"} {
		err := s.Insert(ictx, admin.AuditRecord{At: now.Add(time.Duration(i) * time.Minute), Actor: "arn:op", Action: action,
			Resource: "r/" + action, Result: "ok", Before: nil,
			After: admin.Impuesto{Tipo: "traslado", TasaOCuota: &tasa}, CorrelationID: "c"})
		if err != nil {
			t.Fatal(err)
		}
	}
	s.Insert(ictx, admin.AuditRecord{At: now, Action: "csd.upload", Before: []string{}, After: "texto"})
	if err := s.Insert(ictx, admin.AuditRecord{After: func() {}}); err == nil {
		t.Error("after no serializable")
	}
	if err := s.Insert(ictx, admin.AuditRecord{Before: func() {}}); err == nil {
		t.Error("before no serializable")
	}
	items, next, err := s.Query(ictx, admin.AuditQuery{Page: admin.Page{Limit: 2}})
	if err != nil || len(items) != 2 || next == "" || items[0].Action != "csd.upload" {
		t.Fatalf("%+v %q %v", items, next, err)
	}
	b, _ := json.Marshal(items[0])
	if !contains(string(b), `"before":{"value":[]}`) || !contains(string(b), `"after":{"value":"texto"}`) {
		t.Errorf("snapshot no objeto: %s", b)
	}
	items, next, _ = s.Query(ictx, admin.AuditQuery{Page: admin.Page{Limit: 2, Cursor: next}})
	if len(items) != 2 || next != "" || items[1].Action != "emisor.create" {
		t.Errorf("segunda página: %+v %q", items, next)
	}
	b, _ = json.Marshal(items[1])
	if !contains(string(b), `"tasa_o_cuota":"0.160000"`) || !contains(string(b), `"before":null`) {
		t.Errorf("la tasa se audita como texto: %s", b)
	}
	from, to := now.Add(30*time.Second), now.Add(90*time.Second)
	items, _, _ = s.Query(ictx, admin.AuditQuery{From: &from, To: &to, Actor: "arn:op", Page: admin.Page{Limit: 10}})
	if len(items) != 1 || items[0].Action != "tenant.create" {
		t.Errorf("rango: %+v", items)
	}
	items, _, _ = s.Query(ictx, admin.AuditQuery{Resource: "r/plantilla.create", Action: "plantilla.create", Page: admin.Page{Limit: 10}})
	if len(items) != 1 {
		t.Errorf("filtro: %+v", items)
	}
	if _, _, err := s.Query(ictx, admin.AuditQuery{Page: admin.Page{Limit: 1, Cursor: "zz"}}); apperr.As(err).Type != apperr.Validation {
		t.Errorf("cursor: %v", err)
	}
}

func TestStoresPropagateDBError(t *testing.T) {
	fail := DBFunc(func(context.Context) (*mongo.Database, error) { return nil, errors.New("sin base") })
	es, ts, ks, ps, fs, as := EmisorStore{fail}, TenantStore{fail}, APIKeyStore{fail}, PlantillaStore{fail}, FolioStore{fail}, AuditStore{fail}
	errs := []error{
		es.Create(ictx, emisor.Emisor{}), es.Update(ictx, emisor.Emisor{}, 1),
		second(es.Get(ictx, "x")), third(es.List(ictx, admin.EmisorFilter{}, admin.Page{})), second(es.Exists(ictx, []string{"x"})),
		ts.Create(ictx, admin.Tenant{}), ts.Update(ictx, admin.Tenant{}, 1), second(ts.Get(ictx, "x")),
		third(ts.List(ictx, admin.Page{})), second(ts.WithEmisor(ictx, "x")),
		ks.Insert(ictx, admin.APIKey{}), ks.Revoke(ictx, "x", now), second(ks.ListByTenant(ictx, "x")),
		ps.Create(ictx, admin.Plantilla{}), ps.Update(ictx, admin.Plantilla{}, 1), second(ps.Get(ictx, "x", "y")), second(ps.List(ictx, "x")),
		second(fs.List(ictx, "x")), second(fs.SetInicial(ictx, "x", "y", 1)),
		as.Insert(ictx, admin.AuditRecord{}), third(as.Query(ictx, admin.AuditQuery{})),
	}
	for i, err := range errs {
		if err == nil || err.Error() != "sin base" {
			t.Errorf("%d: %v", i, err)
		}
	}
}

func second[T any](_ T, err error) error        { return err }
func third[T, U any](_ T, _ U, err error) error { return err }

func TestCatalogStore(t *testing.T) {
	db := dbFunc(t)
	s := CatalogStore{DB: db}
	if ok, err := s.Loaded(ictx, "c_RegimenFiscal"); ok || err != nil {
		t.Errorf("no cargado: %v %v", ok, err)
	}
	d, _ := db(ictx)
	d.Collection("catalogos").InsertOne(ictx, map[string]any{"_id": "c_RegimenFiscal:601", "catalogo": "c_RegimenFiscal",
		"clave": "601", "descripcion": "General de Ley Personas Morales", "attrs": map[string]string{"fisica": "No", "moral": "Sí"}})
	d.Collection("catalogos_meta").InsertOne(ictx, map[string]any{"_id": "c_RegimenFiscal"})
	if ok, err := s.Loaded(ictx, "c_RegimenFiscal"); !ok || err != nil {
		t.Errorf("cargado: %v %v", ok, err)
	}
	e, ok, err := s.Get(ictx, "c_RegimenFiscal", "601")
	if !ok || err != nil || e.Attrs["moral"] != "Sí" || e.Clave != "601" {
		t.Errorf("%+v %v %v", e, ok, err)
	}
	if _, ok, err := s.Get(ictx, "c_RegimenFiscal", "999"); ok || err != nil {
		t.Errorf("inexistente: %v %v", ok, err)
	}
	list, err := s.List(ictx, "c_RegimenFiscal")
	if err != nil || len(list) != 1 {
		t.Errorf("%v %v", list, err)
	}
	fail := CatalogStore{DB: func(context.Context) (*mongo.Database, error) { return nil, errors.New("sin base") }}
	if _, err := fail.Loaded(ictx, "x"); err == nil {
		t.Error("loaded")
	}
	if _, _, err := fail.Get(ictx, "x", "y"); err == nil {
		t.Error("get")
	}
	if _, err := fail.List(ictx, "x"); err == nil {
		t.Error("list")
	}
}
