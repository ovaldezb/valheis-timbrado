package mongodb

import (
	"context"
	"errors"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/ovaldezb/valheis-timbrado/internal/tenancy"
)

// TenancyStore implementa tenancy.Store sobre las colecciones tenants y api_keys.
type TenancyStore struct {
	DB func(ctx context.Context) (*mongo.Database, error)
}

type tenantDoc struct {
	ID       string   `bson:"_id"`
	Name     string   `bson:"name"`
	Emisores []string `bson:"emisores"`
	Active   bool     `bson:"active"`
}

type apiKeyDoc struct {
	ID       string `bson:"_id"`
	TenantID string `bson:"tenant_id"`
	Last4    string `bson:"last4"`
	Active   bool   `bson:"active"`
}

func findOne[T any](ctx context.Context, db *mongo.Database, coll, id string) (T, error) {
	var doc T
	err := db.Collection(coll).FindOne(ctx, bson.D{{Key: "_id", Value: id}}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return doc, tenancy.ErrNotFound
	}
	return doc, err
}

// APIKeyByHash busca un token por su HMAC.
func (s TenancyStore) APIKeyByHash(ctx context.Context, hash string) (tenancy.APIKey, error) {
	db, err := s.DB(ctx)
	if err != nil {
		return tenancy.APIKey{}, err
	}
	d, err := findOne[apiKeyDoc](ctx, db, "api_keys", hash)
	if err != nil {
		return tenancy.APIKey{}, err
	}
	return tenancy.APIKey{Hash: d.ID, TenantID: d.TenantID, Last4: d.Last4, Active: d.Active}, nil
}

// TenantByID busca un tenant.
func (s TenancyStore) TenantByID(ctx context.Context, id string) (tenancy.Tenant, error) {
	db, err := s.DB(ctx)
	if err != nil {
		return tenancy.Tenant{}, err
	}
	d, err := findOne[tenantDoc](ctx, db, "tenants", id)
	if err != nil {
		return tenancy.Tenant{}, err
	}
	return tenancy.Tenant{ID: d.ID, Name: d.Name, Emisores: d.Emisores, Active: d.Active}, nil
}
