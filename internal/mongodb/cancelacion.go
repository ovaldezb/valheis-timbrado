package mongodb

// Adaptador de las cancelaciones (spec 009).

import (
	"context"
	"errors"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/ovaldezb/valheis-timbrado/internal/stamping"
)

// IndiceCancelacionActiva es el índice único disperso que permite una sola cancelación viva por
// CFDI (el campo activa solo existe mientras la cancelación no está rechazada).
const IndiceCancelacionActiva = "cancelaciones_activa"

// CancelacionStore implementa stamping.CancelacionRepo sobre `cancelaciones`.
type CancelacionStore struct{ DB DBFunc }

var _ stamping.CancelacionRepo = CancelacionStore{}

// Crear implementa stamping.CancelacionRepo.
func (s CancelacionStore) Crear(ctx context.Context, c stamping.Cancelacion) error {
	coll, err := s.DB.coll(ctx, "cancelaciones")
	if err != nil {
		return err
	}
	_, err = coll.InsertOne(ctx, c)
	if mongo.IsDuplicateKeyError(err) {
		if strings.Contains(err.Error(), IndiceCancelacionActiva) {
			return stamping.ErrCancelacionActiva
		}
		return stamping.ErrExists
	}
	return err
}

func (s CancelacionStore) uno(ctx context.Context, filter bson.D) (stamping.Cancelacion, error) {
	var c stamping.Cancelacion
	coll, err := s.DB.coll(ctx, "cancelaciones")
	if err != nil {
		return c, err
	}
	return c, stampingFind(coll.FindOne(ctx, filter).Decode(&c))
}

// Obtener implementa stamping.CancelacionRepo.
func (s CancelacionStore) Obtener(ctx context.Context, id string) (stamping.Cancelacion, error) {
	return s.uno(ctx, byID(id))
}

// Activa implementa stamping.CancelacionRepo.
func (s CancelacionStore) Activa(ctx context.Context, uuid string) (stamping.Cancelacion, error) {
	if uuid == "" {
		return stamping.Cancelacion{}, stamping.ErrNotFound
	}
	return s.uno(ctx, bson.D{{Key: "activa", Value: uuid}})
}

// Tomar implementa stamping.CancelacionRepo con una sola operación atómica: solo una invocación
// (cliente o seguimiento) obtiene la cancelación cuando su lease venció.
func (s CancelacionStore) Tomar(ctx context.Context, id string, now, hasta time.Time) (stamping.Cancelacion, bool, error) {
	var c stamping.Cancelacion
	coll, err := s.DB.coll(ctx, "cancelaciones")
	if err != nil {
		return c, false, err
	}
	err = coll.FindOneAndUpdate(ctx,
		bson.D{
			{Key: "_id", Value: id},
			{Key: "estado", Value: bson.D{{Key: "$in", Value: bson.A{stamping.CancProcesando, stamping.CancPendiente, stamping.CancEnProceso}}}},
			{Key: "lease_hasta", Value: bson.D{{Key: "$lte", Value: now}}},
		},
		bson.D{{Key: "$set", Value: bson.D{{Key: "lease_hasta", Value: hasta}}}},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&c)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return c, false, nil
	}
	return c, err == nil, err
}

// Guardar implementa stamping.CancelacionRepo.
func (s CancelacionStore) Guardar(ctx context.Context, c stamping.Cancelacion) error {
	coll, err := s.DB.coll(ctx, "cancelaciones")
	if err != nil {
		return err
	}
	res, err := coll.ReplaceOne(ctx, byID(c.ID), c)
	if err == nil && res.MatchedCount == 0 {
		return stamping.ErrNotFound
	}
	return err
}

// PorSeguir implementa stamping.CancelacionRepo.
func (s CancelacionStore) PorSeguir(ctx context.Context, now time.Time, limit int) ([]stamping.Cancelacion, error) {
	coll, err := s.DB.coll(ctx, "cancelaciones")
	if err != nil {
		return nil, err
	}
	cur, err := coll.Find(ctx,
		bson.D{
			{Key: "estado", Value: bson.D{{Key: "$in", Value: bson.A{stamping.CancPendiente, stamping.CancEnProceso}}}},
			{Key: "proxima_consulta", Value: bson.D{{Key: "$lte", Value: now}}},
		},
		options.Find().SetSort(bson.D{{Key: "proxima_consulta", Value: 1}}).SetLimit(int64(limit)))
	return decodeAll[stamping.Cancelacion](ctx, cur, err)
}

// ActualizarCancelacion implementa stamping.ComprobanteRepo.
func (s ComprobanteStore) ActualizarCancelacion(ctx context.Context, uuid string, r stamping.ResumenCancelacion) error {
	c, err := s.DB.coll(ctx, "comprobantes")
	if err != nil {
		return err
	}
	res, err := c.UpdateOne(ctx, byID(uuid), bson.D{{Key: "$set", Value: bson.D{{Key: "cancelacion", Value: r}}}})
	if err == nil && res.MatchedCount == 0 {
		return stamping.ErrNotFound
	}
	return err
}
