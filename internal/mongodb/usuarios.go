package mongodb

// Usuarios del portal (spec 013).

import (
	"context"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/ovaldezb/valheis-timbrado/internal/admin"
)

// UsuarioStore implementa admin.UsuarioRepo sobre `usuarios`.
type UsuarioStore struct{ DB DBFunc }

var _ admin.UsuarioRepo = UsuarioStore{}

// Create implementa admin.UsuarioRepo. El índice usuarios_email hace único el correo.
func (s UsuarioStore) Create(ctx context.Context, u admin.Usuario) error {
	c, err := s.DB.coll(ctx, "usuarios")
	if err != nil {
		return err
	}
	_, err = c.InsertOne(ctx, u)
	return insertErr(err)
}

// Get implementa admin.UsuarioRepo.
func (s UsuarioStore) Get(ctx context.Context, id string) (admin.Usuario, error) {
	var u admin.Usuario
	c, err := s.DB.coll(ctx, "usuarios")
	if err != nil {
		return u, err
	}
	err = c.FindOne(ctx, byID(id)).Decode(&u)
	return u, findErr(err)
}

// List implementa admin.UsuarioRepo.
func (s UsuarioStore) List(ctx context.Context, p admin.Page) ([]admin.Usuario, string, error) {
	c, err := s.DB.coll(ctx, "usuarios")
	if err != nil {
		return nil, "", err
	}
	filter := bson.D{}
	if p.Cursor != "" {
		filter = byID(bson.D{{Key: "$gt", Value: p.Cursor}})
	}
	cur, err := c.Find(ctx, filter, pageOpts(p))
	items, err := decodeAll[admin.Usuario](ctx, cur, err)
	if err != nil {
		return nil, "", err
	}
	items, next := trim(items, p.Limit, func(u admin.Usuario) string { return u.ID })
	return items, next, nil
}

// Update implementa admin.UsuarioRepo.
func (s UsuarioStore) Update(ctx context.Context, u admin.Usuario, expected int64) error {
	c, err := s.DB.coll(ctx, "usuarios")
	if err != nil {
		return err
	}
	return replaceVersioned(ctx, c, u.ID, expected, u)
}
