package mongodb

import (
	"context"
	"errors"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/ovaldezb/valheis-timbrado/internal/catalog"
)

// CatalogStore implementa catalog.Reader sobre `catalogos` (un documento por clave, _id
// "<catálogo>:<clave>") y `catalogos_meta` (un documento por catálogo, _id = nombre). La carga de
// catálogos (spec 005) escribe el documento de `catalogos_meta` solo después de cargar el catálogo
// completo: su existencia es lo que significa "cargado".
type CatalogStore struct{ DB DBFunc }

var _ catalog.Reader = CatalogStore{}

// Loaded implementa catalog.Reader.
func (s CatalogStore) Loaded(ctx context.Context, name string) (bool, error) {
	c, err := s.DB.coll(ctx, "catalogos_meta")
	if err != nil {
		return false, err
	}
	n, err := c.CountDocuments(ctx, byID(name), options.Count().SetLimit(1))
	return n > 0, err
}

// Get implementa catalog.Reader.
func (s CatalogStore) Get(ctx context.Context, name, clave string) (catalog.Entry, bool, error) {
	var e catalog.Entry
	c, err := s.DB.coll(ctx, "catalogos")
	if err != nil {
		return e, false, err
	}
	err = c.FindOne(ctx, byID(name+":"+clave)).Decode(&e)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return e, false, nil
	}
	return e, err == nil, err
}

// List implementa catalog.Reader.
func (s CatalogStore) List(ctx context.Context, name string) ([]catalog.Entry, error) {
	c, err := s.DB.coll(ctx, "catalogos")
	if err != nil {
		return nil, err
	}
	cur, err := c.Find(ctx, bson.D{{Key: "catalogo", Value: name}})
	return decodeAll[catalog.Entry](ctx, cur, err)
}
