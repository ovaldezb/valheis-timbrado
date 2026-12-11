package mongodb

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/ovaldezb/valheis-timbrado/internal/tenancy"
)

// testDB devuelve una base nueva en el mongo de MONGODB_TEST_URI, o salta la prueba si no existe.
func testDB(t *testing.T) *mongo.Database {
	t.Helper()
	uri := os.Getenv("MONGODB_TEST_URI")
	if uri == "" {
		t.Skip("MONGODB_TEST_URI no definida")
	}
	client, err := Connect(uri)
	if err != nil {
		t.Fatal(err)
	}
	db := client.Database(fmt.Sprintf("vt_test_%d", time.Now().UnixNano()))
	t.Cleanup(func() {
		_ = db.Drop(context.Background())
		_ = client.Disconnect(context.Background())
	})
	return db
}

func TestApplyIndexesIdempotent(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	first, err := Apply(ctx, db, Indexes)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Apply(ctx, db, Indexes)
	if err != nil || len(first) != len(Indexes) || len(second) != len(Indexes) {
		t.Fatalf("first=%v second=%v err=%v", first, second, err)
	}
	specs, _ := db.Collection("api_keys").Indexes().ListSpecifications(ctx)
	found := false
	for _, s := range specs {
		if s.Name == "api_keys_api_key_id_unique" && s.Unique != nil && *s.Unique {
			found = true
		}
	}
	if !found {
		t.Error("falta el índice único api_keys_api_key_id_unique")
	}
}

func TestApplyIndexesConflict(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	if _, err := Apply(ctx, db, []Index{{Name: "x", Collection: "c", Keys: []Key{{"a", 1}}}}); err != nil {
		t.Fatal(err)
	}
	_, err := Apply(ctx, db, []Index{{Name: "x", Collection: "c", Keys: []Key{{"a", 1}}, Unique: true}})
	var conflict *IndexConflictError
	if !errors.As(err, &conflict) || conflict.Name != "x" {
		t.Errorf("err = %v", err)
	}
	_, err = Apply(ctx, db, []Index{{Name: "x", Collection: "c", Keys: []Key{{"b", 1}}}})
	if !errors.As(err, &conflict) {
		t.Errorf("llaves distintas: err = %v", err)
	}
	// Disperso: un índice igual pero sin sparse también es conflicto (y al revés).
	if _, err := Apply(ctx, db, []Index{{Name: "y", Collection: "c", Keys: []Key{{"r", 1}}, Unique: true, Sparse: true}}); err != nil {
		t.Fatal(err)
	}
	if _, err := Apply(ctx, db, []Index{{Name: "y", Collection: "c", Keys: []Key{{"r", 1}}, Unique: true, Sparse: true}}); err != nil {
		t.Errorf("mismo índice disperso: %v", err)
	}
	_, err = Apply(ctx, db, []Index{{Name: "y", Collection: "c", Keys: []Key{{"r", 1}}, Unique: true}})
	if !errors.As(err, &conflict) || conflict.Name != "y" {
		t.Errorf("sin sparse: err = %v", err)
	}
}

func TestTenancyStore(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	store := TenancyStore{DB: func(context.Context) (*mongo.Database, error) { return db, nil }}
	_, _ = db.Collection("tenants").InsertOne(ctx, bson.M{"_id": "acme", "name": "Acme",
		"emisores": []string{"EKU9003173C9"}, "active": true})
	_, _ = db.Collection("api_keys").InsertOne(ctx, bson.M{"_id": "h1", "tenant_id": "acme",
		"last4": "AAAA", "active": true})

	k, err := store.APIKeyByHash(ctx, "h1")
	if err != nil || k.TenantID != "acme" || !k.Active {
		t.Fatalf("%+v %v", k, err)
	}
	tn, err := store.TenantByID(ctx, "acme")
	if err != nil || tn.Emisores[0] != "EKU9003173C9" {
		t.Fatalf("%+v %v", tn, err)
	}
	if _, err := store.APIKeyByHash(ctx, "nope"); !errors.Is(err, tenancy.ErrNotFound) {
		t.Errorf("err = %v", err)
	}
	if _, err := store.TenantByID(ctx, "nope"); !errors.Is(err, tenancy.ErrNotFound) {
		t.Errorf("err = %v", err)
	}
	broken := TenancyStore{DB: func(context.Context) (*mongo.Database, error) { return nil, ErrNotConfigured }}
	if _, err := broken.APIKeyByHash(ctx, "h1"); !errors.Is(err, ErrNotConfigured) {
		t.Errorf("err = %v", err)
	}
	if _, err := broken.TenantByID(ctx, "acme"); !errors.Is(err, ErrNotConfigured) {
		t.Errorf("err = %v", err)
	}
}
