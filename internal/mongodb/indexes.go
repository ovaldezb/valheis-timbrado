package mongodb

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// Key es una llave de índice en orden.
type Key struct {
	Field string
	Order int32
}

// Index es la definición versionada de un índice. Cambiar uno existente exige una migración
// explícita: Apply nunca borra ni modifica índices.
type Index struct {
	Name       string
	Collection string
	Keys       []Key
	Unique     bool
	// Sparse omite los documentos sin el campo (índices de un solo campo).
	Sparse bool
}

// IndiceReferencia es el índice único disperso de las referencias del cliente (spec 008).
const IndiceReferencia = "solicitudes_referencia"

// Indexes es la lista versionada de índices de la plataforma.
var Indexes = []Index{
	// spec 001: tokens
	{Name: "api_keys_tenant", Collection: "api_keys", Keys: []Key{{"tenant_id", 1}, {"last4", 1}}},
	{Name: "api_keys_api_key_id_unique", Collection: "api_keys", Keys: []Key{{"api_key_id", 1}}, Unique: true},
	// spec 003: administración
	{Name: "plantillas_rfc", Collection: "plantillas", Keys: []Key{{"rfc", 1}, {"clave", 1}}, Unique: true},
	{Name: "folios_rfc", Collection: "folios", Keys: []Key{{"rfc", 1}, {"serie", 1}}, Unique: true},
	{Name: "admin_audit_at", Collection: "admin_audit", Keys: []Key{{"at", -1}}},
	{Name: "admin_audit_resource", Collection: "admin_audit", Keys: []Key{{"resource", 1}, {"at", -1}}},
	{Name: "admin_audit_actor", Collection: "admin_audit", Keys: []Key{{"actor", 1}, {"at", -1}}},
	// spec 002: timbrado
	{Name: "solicitudes_tenant_llave", Collection: "solicitudes", Keys: []Key{{"tenant_id", 1}, {"rfc", 1}, {"llave", 1}}},
	// spec 008: una referencia activa por tenant, emisor y tipo (ref_unica solo existe si no se rechazó)
	{Name: IndiceReferencia, Collection: "solicitudes", Keys: []Key{{"ref_unica", 1}}, Unique: true, Sparse: true},
	{Name: "comprobantes_emisor_serie_folio", Collection: "comprobantes", Keys: []Key{{"rfc", 1}, {"serie", 1}, {"folio", 1}}, Unique: true},
	{Name: "comprobantes_tenant_fecha", Collection: "comprobantes", Keys: []Key{{"tenant_id", 1}, {"created_at", -1}}},
	{Name: "bitacora_tenant_fecha", Collection: "bitacora", Keys: []Key{{"tenant_id", 1}, {"solicitada_at", -1}, {"_id", -1}}},
	{Name: "bitacora_rfc_fecha", Collection: "bitacora", Keys: []Key{{"rfc_emisor", 1}, {"solicitada_at", -1}}},
	// spec 007: operación y facturación
	// spec 008: buscar en la bitácora por la llave o la referencia del cliente
	{Name: "bitacora_llave", Collection: "bitacora", Keys: []Key{{"llave", 1}, {"solicitada_at", -1}}},
	{Name: "bitacora_referencia", Collection: "bitacora", Keys: []Key{{"referencia", 1}, {"solicitada_at", -1}}},
	{Name: "bitacora_fecha", Collection: "bitacora", Keys: []Key{{"solicitada_at", -1}, {"_id", -1}}},
	{Name: "bitacora_timbrada", Collection: "bitacora", Keys: []Key{{"timbrada_at", 1}, {"tenant_id", 1}}},
	{Name: "bitacora_correlation", Collection: "bitacora", Keys: []Key{{"correlation_id", 1}}},
	{Name: "bitacora_uuid", Collection: "bitacora", Keys: []Key{{"uuid", 1}}},
	{Name: "tarifas_tenant", Collection: "tarifas", Keys: []Key{{"tenant_id", 1}, {"vigente_desde", -1}}, Unique: true},
	{Name: "saldos_at", Collection: "saldos", Keys: []Key{{"at", 1}}},
	// spec 013: usuarios del portal
	{Name: "usuarios_email", Collection: "usuarios", Keys: []Key{{"email", 1}}, Unique: true},
	// spec 009: una cancelación viva por CFDI (activa solo existe si no se rechazó) y el seguimiento
	{Name: IndiceCancelacionActiva, Collection: "cancelaciones", Keys: []Key{{"activa", 1}}, Unique: true, Sparse: true},
	{Name: "cancelaciones_seguimiento", Collection: "cancelaciones", Keys: []Key{{"estado", 1}, {"proxima_consulta", 1}}},
	{Name: "cancelaciones_uuid", Collection: "cancelaciones", Keys: []Key{{"uuid", 1}, {"created_at", -1}}},
	// spec 005: catálogos del SAT
	{Name: "catalogos_catalogo", Collection: "catalogos", Keys: []Key{{"catalogo", 1}}},
}

// IndexConflictError indica que ya existe un índice con el mismo nombre y otra definición.
type IndexConflictError struct{ Name string }

func (e *IndexConflictError) Error() string {
	return fmt.Sprintf("el índice %s existe con otra definición; requiere una migración explícita", e.Name)
}

func (ix Index) keysDoc() bson.D {
	d := bson.D{}
	for _, k := range ix.Keys {
		d = append(d, bson.E{Key: k.Field, Value: k.Order})
	}
	return d
}

func sameKeys(spec mongo.IndexSpecification, ix Index) bool {
	var got bson.D
	if err := bson.Unmarshal(spec.KeysDocument, &got); err != nil || len(got) != len(ix.Keys) {
		return false
	}
	for i, e := range got {
		order, ok := asInt(e.Value)
		if !ok || e.Key != ix.Keys[i].Field || order != ix.Keys[i].Order {
			return false
		}
	}
	return true
}

func asInt(v any) (int32, bool) {
	switch n := v.(type) {
	case int32:
		return n, true
	case int64:
		return int32(n), true
	case float64:
		return int32(n), true
	}
	return 0, false
}

// Apply crea los índices que falten. Es idempotente y devuelve los nombres aplicados (creados o ya
// presentes con la misma definición).
func Apply(ctx context.Context, db *mongo.Database, indexes []Index) ([]string, error) {
	applied := []string{}
	for _, ix := range indexes {
		view := db.Collection(ix.Collection).Indexes()
		specs, err := view.ListSpecifications(ctx)
		if err != nil {
			var cmdErr mongo.CommandError
			// La colección todavía no existe: no hay índices que comparar.
			if !errors.As(err, &cmdErr) || cmdErr.Code != 26 {
				return applied, err
			}
		}
		idx := slices.IndexFunc(specs, func(s mongo.IndexSpecification) bool { return s.Name == ix.Name })
		if idx >= 0 {
			s := specs[idx]
			unique := s.Unique != nil && *s.Unique
			sparse := s.Sparse != nil && *s.Sparse
			if !sameKeys(s, ix) || unique != ix.Unique || sparse != ix.Sparse {
				return applied, &IndexConflictError{Name: ix.Name}
			}
			applied = append(applied, ix.Name)
			continue
		}
		opts := options.Index().SetName(ix.Name)
		if ix.Unique {
			opts.SetUnique(true)
		}
		if ix.Sparse {
			opts.SetSparse(true)
		}
		if _, err := view.CreateOne(ctx, mongo.IndexModel{Keys: ix.keysDoc(), Options: opts}); err != nil {
			return applied, err
		}
		applied = append(applied, ix.Name)
	}
	return applied, nil
}
