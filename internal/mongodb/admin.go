package mongodb

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/ovaldezb/valheis-timbrado/internal/admin"
	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/emisor"
	"github.com/ovaldezb/valheis-timbrado/internal/money"
)

// DBFunc entrega la base del ambiente (la conexión se crea una vez por contenedor).
type DBFunc func(ctx context.Context) (*mongo.Database, error)

func (f DBFunc) coll(ctx context.Context, name string) (*mongo.Collection, error) {
	db, err := f(ctx)
	if err != nil {
		return nil, err
	}
	return db.Collection(name), nil
}

func byID(id any) bson.D { return bson.D{{Key: "_id", Value: id}} }

func insertErr(err error) error {
	if mongo.IsDuplicateKeyError(err) {
		return admin.ErrExists
	}
	return err
}

func findErr(err error) error {
	if errors.Is(err, mongo.ErrNoDocuments) {
		return admin.ErrNotFound
	}
	return err
}

// replaceVersioned reemplaza el documento si su versión es expected; distingue "no existe" de
// "versión desactualizada".
func replaceVersioned(ctx context.Context, c *mongo.Collection, id any, expected int64, doc any) error {
	res, err := c.ReplaceOne(ctx, bson.D{{Key: "_id", Value: id}, {Key: "version", Value: expected}}, doc)
	if err != nil {
		return err
	}
	if res.MatchedCount == 1 {
		return nil
	}
	n, err := c.CountDocuments(ctx, byID(id))
	if err != nil {
		return err
	}
	if n == 0 {
		return admin.ErrNotFound
	}
	return admin.ErrVersion
}

func decodeAll[T any](ctx context.Context, cur *mongo.Cursor, err error) ([]T, error) {
	if err != nil {
		return nil, err
	}
	out := []T{}
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// page aplica el cursor por _id y devuelve limit+1 para saber si hay otra página.
func pageOpts(p admin.Page) *options.FindOptionsBuilder {
	return options.Find().SetSort(bson.D{{Key: "_id", Value: 1}}).SetLimit(int64(p.Limit) + 1)
}

func trim[T any](items []T, limit int, id func(T) string) ([]T, string) {
	if len(items) <= limit {
		return items, ""
	}
	items = items[:limit]
	return items, id(items[len(items)-1])
}

// EmisorStore implementa admin.EmisorRepo sobre `emisores`.
type EmisorStore struct{ DB DBFunc }

var _ admin.EmisorRepo = EmisorStore{}

// Create implementa admin.EmisorRepo.
func (s EmisorStore) Create(ctx context.Context, e emisor.Emisor) error {
	c, err := s.DB.coll(ctx, "emisores")
	if err != nil {
		return err
	}
	_, err = c.InsertOne(ctx, e)
	return insertErr(err)
}

// Get implementa admin.EmisorRepo.
func (s EmisorStore) Get(ctx context.Context, rfc string) (emisor.Emisor, error) {
	var e emisor.Emisor
	c, err := s.DB.coll(ctx, "emisores")
	if err != nil {
		return e, err
	}
	err = c.FindOne(ctx, byID(rfc)).Decode(&e)
	return e, findErr(err)
}

// List implementa admin.EmisorRepo.
func (s EmisorStore) List(ctx context.Context, f admin.EmisorFilter, p admin.Page) ([]emisor.Emisor, string, error) {
	c, err := s.DB.coll(ctx, "emisores")
	if err != nil {
		return nil, "", err
	}
	filter := bson.D{}
	if p.Cursor != "" {
		filter = append(filter, bson.E{Key: "_id", Value: bson.D{{Key: "$gt", Value: p.Cursor}}})
	}
	if f.Active != nil {
		filter = append(filter, bson.E{Key: "active", Value: *f.Active})
	}
	if f.RFCs != nil {
		filter = append(filter, bson.E{Key: "$and", Value: bson.A{byID(bson.D{{Key: "$in", Value: f.RFCs}})}})
	}
	cur, err := c.Find(ctx, filter, pageOpts(p))
	items, err := decodeAll[emisor.Emisor](ctx, cur, err)
	if err != nil {
		return nil, "", err
	}
	items, next := trim(items, p.Limit, func(e emisor.Emisor) string { return e.RFC })
	return items, next, nil
}

// Update implementa admin.EmisorRepo.
func (s EmisorStore) Update(ctx context.Context, e emisor.Emisor, expected int64) error {
	c, err := s.DB.coll(ctx, "emisores")
	if err != nil {
		return err
	}
	return replaceVersioned(ctx, c, e.RFC, expected, e)
}

// Exists implementa admin.EmisorRepo.
func (s EmisorStore) Exists(ctx context.Context, rfcs []string) (map[string]bool, error) {
	out := map[string]bool{}
	if len(rfcs) == 0 {
		return out, nil
	}
	c, err := s.DB.coll(ctx, "emisores")
	if err != nil {
		return nil, err
	}
	cur, err := c.Find(ctx, bson.D{{Key: "_id", Value: bson.D{{Key: "$in", Value: rfcs}}}},
		options.Find().SetProjection(bson.D{{Key: "_id", Value: 1}}))
	docs, err := decodeAll[struct {
		ID string `bson:"_id"`
	}](ctx, cur, err)
	if err != nil {
		return nil, err
	}
	for _, d := range docs {
		out[d.ID] = true
	}
	return out, nil
}

// TenantStore implementa admin.TenantRepo sobre `tenants`.
type TenantStore struct{ DB DBFunc }

var _ admin.TenantRepo = TenantStore{}

// Create implementa admin.TenantRepo.
func (s TenantStore) Create(ctx context.Context, t admin.Tenant) error {
	c, err := s.DB.coll(ctx, "tenants")
	if err != nil {
		return err
	}
	_, err = c.InsertOne(ctx, t)
	return insertErr(err)
}

// Get implementa admin.TenantRepo.
func (s TenantStore) Get(ctx context.Context, id string) (admin.Tenant, error) {
	var t admin.Tenant
	c, err := s.DB.coll(ctx, "tenants")
	if err != nil {
		return t, err
	}
	err = c.FindOne(ctx, byID(id)).Decode(&t)
	if t.Emisores == nil {
		t.Emisores = []string{}
	}
	return t, findErr(err)
}

// List implementa admin.TenantRepo.
func (s TenantStore) List(ctx context.Context, p admin.Page) ([]admin.Tenant, string, error) {
	c, err := s.DB.coll(ctx, "tenants")
	if err != nil {
		return nil, "", err
	}
	filter := bson.D{}
	if p.Cursor != "" {
		filter = bson.D{{Key: "_id", Value: bson.D{{Key: "$gt", Value: p.Cursor}}}}
	}
	cur, err := c.Find(ctx, filter, pageOpts(p))
	items, err := decodeAll[admin.Tenant](ctx, cur, err)
	if err != nil {
		return nil, "", err
	}
	items, next := trim(items, p.Limit, func(t admin.Tenant) string { return t.ID })
	return items, next, nil
}

// Update implementa admin.TenantRepo.
func (s TenantStore) Update(ctx context.Context, t admin.Tenant, expected int64) error {
	c, err := s.DB.coll(ctx, "tenants")
	if err != nil {
		return err
	}
	return replaceVersioned(ctx, c, t.ID, expected, t)
}

// WithEmisor implementa admin.TenantRepo.
func (s TenantStore) WithEmisor(ctx context.Context, rfc string) ([]string, error) {
	c, err := s.DB.coll(ctx, "tenants")
	if err != nil {
		return nil, err
	}
	cur, err := c.Find(ctx, bson.D{{Key: "emisores", Value: rfc}}, options.Find().SetProjection(bson.D{{Key: "_id", Value: 1}}))
	docs, err := decodeAll[struct {
		ID string `bson:"_id"`
	}](ctx, cur, err)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(docs))
	for _, d := range docs {
		out = append(out, d.ID)
	}
	return out, nil
}

// APIKeyStore implementa admin.APIKeyRepo sobre `api_keys`.
type APIKeyStore struct{ DB DBFunc }

var _ admin.APIKeyRepo = APIKeyStore{}

// Insert implementa admin.APIKeyRepo.
func (s APIKeyStore) Insert(ctx context.Context, k admin.APIKey) error {
	c, err := s.DB.coll(ctx, "api_keys")
	if err != nil {
		return err
	}
	_, err = c.InsertOne(ctx, k)
	return insertErr(err)
}

// ListByTenant implementa admin.APIKeyRepo.
func (s APIKeyStore) ListByTenant(ctx context.Context, tenantID string) ([]admin.APIKey, error) {
	c, err := s.DB.coll(ctx, "api_keys")
	if err != nil {
		return nil, err
	}
	cur, err := c.Find(ctx, bson.D{{Key: "tenant_id", Value: tenantID}}, options.Find().SetSort(bson.D{{Key: "created_at", Value: 1}}))
	return decodeAll[admin.APIKey](ctx, cur, err)
}

// Revoke implementa admin.APIKeyRepo.
func (s APIKeyStore) Revoke(ctx context.Context, hash string, at time.Time) error {
	c, err := s.DB.coll(ctx, "api_keys")
	if err != nil {
		return err
	}
	res, err := c.UpdateOne(ctx, byID(hash), bson.D{{Key: "$set", Value: bson.D{
		{Key: "active", Value: false}, {Key: "revoked_at", Value: at}}}})
	if err == nil && res.MatchedCount == 0 {
		return admin.ErrNotFound
	}
	return err
}

// plantillaDoc guarda las tasas como texto: el decimal nunca pasa por float (Principio IV).
type plantillaDoc struct {
	ID            string        `bson:"_id"`
	RFC           string        `bson:"rfc"`
	Clave         string        `bson:"clave"`
	ClaveProdServ string        `bson:"clave_prod_serv"`
	ClaveUnidad   string        `bson:"clave_unidad"`
	Unidad        *string       `bson:"unidad"`
	Descripcion   string        `bson:"descripcion"`
	ObjetoImp     string        `bson:"objeto_imp"`
	Impuestos     []impuestoDoc `bson:"impuestos"`
	Active        bool          `bson:"active"`
	Version       int64         `bson:"version"`
	CreatedAt     time.Time     `bson:"created_at"`
	UpdatedAt     time.Time     `bson:"updated_at"`
}

type impuestoDoc struct {
	Tipo       string  `bson:"tipo"`
	Impuesto   string  `bson:"impuesto"`
	TipoFactor string  `bson:"tipo_factor"`
	TasaOCuota *string `bson:"tasa_o_cuota"`
}

func plantillaID(rfc, clave string) string { return rfc + ":" + clave }

func toPlantillaDoc(p admin.Plantilla) plantillaDoc {
	d := plantillaDoc{ID: plantillaID(p.RFC, p.Clave), RFC: p.RFC, Clave: p.Clave, ClaveProdServ: p.ClaveProdServ,
		ClaveUnidad: p.ClaveUnidad, Unidad: p.Unidad, Descripcion: p.Descripcion, ObjetoImp: p.ObjetoImp,
		Impuestos: []impuestoDoc{}, Active: p.Active, Version: p.Version, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt}
	for _, i := range p.Impuestos {
		var tasa *string
		if i.TasaOCuota != nil {
			s := i.TasaOCuota.String()
			tasa = &s
		}
		d.Impuestos = append(d.Impuestos, impuestoDoc{Tipo: i.Tipo, Impuesto: i.Impuesto, TipoFactor: i.TipoFactor, TasaOCuota: tasa})
	}
	return d
}

func (d plantillaDoc) toDomain() (admin.Plantilla, error) {
	p := admin.Plantilla{RFC: d.RFC, Clave: d.Clave, ClaveProdServ: d.ClaveProdServ, ClaveUnidad: d.ClaveUnidad,
		Unidad: d.Unidad, Descripcion: d.Descripcion, ObjetoImp: d.ObjetoImp, Impuestos: []admin.Impuesto{},
		Active: d.Active, Version: d.Version, CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt}
	for _, i := range d.Impuestos {
		imp := admin.Impuesto{Tipo: i.Tipo, Impuesto: i.Impuesto, TipoFactor: i.TipoFactor}
		if i.TasaOCuota != nil {
			t, err := money.Parse(*i.TasaOCuota)
			if err != nil {
				return p, err
			}
			imp.TasaOCuota = &t
		}
		p.Impuestos = append(p.Impuestos, imp)
	}
	return p, nil
}

// PlantillaStore implementa admin.PlantillaRepo sobre `plantillas`.
type PlantillaStore struct{ DB DBFunc }

var _ admin.PlantillaRepo = PlantillaStore{}

// Create implementa admin.PlantillaRepo.
func (s PlantillaStore) Create(ctx context.Context, p admin.Plantilla) error {
	c, err := s.DB.coll(ctx, "plantillas")
	if err != nil {
		return err
	}
	_, err = c.InsertOne(ctx, toPlantillaDoc(p))
	return insertErr(err)
}

// Get implementa admin.PlantillaRepo.
func (s PlantillaStore) Get(ctx context.Context, rfc, clave string) (admin.Plantilla, error) {
	c, err := s.DB.coll(ctx, "plantillas")
	if err != nil {
		return admin.Plantilla{}, err
	}
	var d plantillaDoc
	if err := c.FindOne(ctx, byID(plantillaID(rfc, clave))).Decode(&d); err != nil {
		return admin.Plantilla{}, findErr(err)
	}
	return d.toDomain()
}

// List implementa admin.PlantillaRepo.
func (s PlantillaStore) List(ctx context.Context, rfc string) ([]admin.Plantilla, error) {
	c, err := s.DB.coll(ctx, "plantillas")
	if err != nil {
		return nil, err
	}
	cur, err := c.Find(ctx, bson.D{{Key: "rfc", Value: rfc}}, options.Find().SetSort(bson.D{{Key: "clave", Value: 1}}))
	docs, err := decodeAll[plantillaDoc](ctx, cur, err)
	if err != nil {
		return nil, err
	}
	out := make([]admin.Plantilla, 0, len(docs))
	for _, d := range docs {
		p, err := d.toDomain()
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

// Update implementa admin.PlantillaRepo.
func (s PlantillaStore) Update(ctx context.Context, p admin.Plantilla, expected int64) error {
	c, err := s.DB.coll(ctx, "plantillas")
	if err != nil {
		return err
	}
	return replaceVersioned(ctx, c, plantillaID(p.RFC, p.Clave), expected, toPlantillaDoc(p))
}

// FolioStore implementa admin.FolioRepo sobre `folios`.
type FolioStore struct{ DB DBFunc }

var _ admin.FolioRepo = FolioStore{}

// List implementa admin.FolioRepo.
func (s FolioStore) List(ctx context.Context, rfc string) ([]admin.Folio, error) {
	c, err := s.DB.coll(ctx, "folios")
	if err != nil {
		return nil, err
	}
	cur, err := c.Find(ctx, bson.D{{Key: "rfc", Value: rfc}}, options.Find().SetSort(bson.D{{Key: "serie", Value: 1}}))
	return decodeAll[admin.Folio](ctx, cur, err)
}

// SetInicial implementa admin.FolioRepo en una sola operación atómica: solo actualiza (o crea)
// el contador si no tiene folios asignados. Si existe con asignados > 0, el upsert choca con el
// _id existente y se informa ErrFolioAsignado.
func (s FolioStore) SetInicial(ctx context.Context, rfc, serie string, folio int64) (admin.Folio, error) {
	c, err := s.DB.coll(ctx, "folios")
	if err != nil {
		return admin.Folio{}, err
	}
	id := rfc + ":" + serie
	var f admin.Folio
	err = c.FindOneAndUpdate(ctx,
		bson.D{{Key: "_id", Value: id}, {Key: "asignados", Value: 0}},
		bson.D{
			{Key: "$set", Value: bson.D{{Key: "siguiente", Value: folio}}},
			{Key: "$setOnInsert", Value: bson.D{{Key: "rfc", Value: rfc}, {Key: "serie", Value: serie}, {Key: "ultimo_uso", Value: nil}}},
		},
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
	).Decode(&f)
	if mongo.IsDuplicateKeyError(err) {
		return admin.Folio{}, admin.ErrFolioAsignado
	}
	return f, err
}

// AuditStore implementa admin.AuditRepo sobre `admin_audit` (solo inserción).
type AuditStore struct{ DB DBFunc }

var _ admin.AuditRepo = AuditStore{}

type auditDoc struct {
	ID            bson.ObjectID `bson:"_id,omitempty"`
	At            time.Time     `bson:"at"`
	Actor         string        `bson:"actor"`
	Action        string        `bson:"action"`
	Resource      string        `bson:"resource"`
	Result        string        `bson:"result"`
	Before        bson.Raw      `bson:"before,omitempty"`
	After         bson.Raw      `bson:"after,omitempty"`
	CorrelationID string        `bson:"correlation_id"`
}

// snapshot guarda before/after con su forma JSON (la del contrato): así las tasas quedan como
// texto y lo que se ve en la auditoría es lo mismo que vio el operador.
func snapshot(v any) (bson.Raw, error) {
	if v == nil {
		return nil, nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	if b[0] != '{' {
		b = append(append([]byte(`{"value":`), b...), '}')
	}
	var doc bson.Raw
	err = bson.UnmarshalExtJSON(b, false, &doc)
	return doc, err
}

func unsnapshot(r bson.Raw) any {
	if len(r) == 0 {
		return nil
	}
	b, err := bson.MarshalExtJSON(r, false, false)
	if err != nil {
		return nil
	}
	return json.RawMessage(b)
}

// Insert implementa admin.AuditRepo.
func (s AuditStore) Insert(ctx context.Context, r admin.AuditRecord) error {
	c, err := s.DB.coll(ctx, "admin_audit")
	if err != nil {
		return err
	}
	before, err := snapshot(r.Before)
	if err != nil {
		return err
	}
	after, err := snapshot(r.After)
	if err != nil {
		return err
	}
	_, err = c.InsertOne(ctx, auditDoc{At: r.At, Actor: r.Actor, Action: r.Action, Resource: r.Resource,
		Result: r.Result, Before: before, After: after, CorrelationID: r.CorrelationID})
	return err
}

// Query implementa admin.AuditRepo: del más reciente al más antiguo, paginado por _id.
func (s AuditStore) Query(ctx context.Context, q admin.AuditQuery) ([]admin.AuditRecord, string, error) {
	c, err := s.DB.coll(ctx, "admin_audit")
	if err != nil {
		return nil, "", err
	}
	filter := bson.D{}
	for k, v := range map[string]string{"resource": q.Resource, "actor": q.Actor, "action": q.Action} {
		if v != "" {
			filter = append(filter, bson.E{Key: k, Value: v})
		}
	}
	at := bson.D{}
	if q.From != nil {
		at = append(at, bson.E{Key: "$gte", Value: *q.From})
	}
	if q.To != nil {
		at = append(at, bson.E{Key: "$lte", Value: *q.To})
	}
	if len(at) > 0 {
		filter = append(filter, bson.E{Key: "at", Value: at})
	}
	if q.Cursor != "" {
		oid, err := bson.ObjectIDFromHex(q.Cursor)
		if err != nil {
			return nil, "", apperr.Invalid("cursor", "inválido", "el next_cursor de la página anterior")
		}
		filter = append(filter, bson.E{Key: "_id", Value: bson.D{{Key: "$lt", Value: oid}}})
	}
	cur, err := c.Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "_id", Value: -1}}).SetLimit(int64(q.Limit)+1))
	docs, err := decodeAll[auditDoc](ctx, cur, err)
	if err != nil {
		return nil, "", err
	}
	docs, next := trim(docs, q.Limit, func(d auditDoc) string { return d.ID.Hex() })
	out := make([]admin.AuditRecord, 0, len(docs))
	for _, d := range docs {
		out = append(out, admin.AuditRecord{ID: d.ID.Hex(), At: d.At, Actor: d.Actor, Action: d.Action,
			Resource: d.Resource, Result: d.Result, Before: unsnapshot(d.Before), After: unsnapshot(d.After),
			CorrelationID: d.CorrelationID})
	}
	return out, next, nil
}
