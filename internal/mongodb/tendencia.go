package mongodb

// Serie de tiempo de la bitácora (spec 012).

import (
	"context"
	"math"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/ovaldezb/valheis-timbrado/internal/admin"
)

// Serie implementa admin.EventosRepo: una agregación sobre el índice bitacora_fecha. Solo devuelve
// los días u horas con solicitudes; el servicio completa los demás en cero.
func (s EventosStore) Serie(ctx context.Context, desde, hasta time.Time, por admin.Granularidad) ([]admin.PuntoTendencia, error) {
	unidad := "day"
	if por == admin.PorHora {
		unidad = "hour"
	}
	pipeline := mongo.Pipeline{
		{{Key: "$match", Value: bson.D{
			{Key: "solicitada_at", Value: bson.D{{Key: "$gte", Value: desde}, {Key: "$lt", Value: hasta}}},
			// Las cancelaciones (spec 009) no son solicitudes de timbrado.
			{Key: "operacion", Value: bson.D{{Key: "$exists", Value: false}}},
		}}},
		{{Key: "$group", Value: bson.D{
			{Key: "_id", Value: bson.D{{Key: "$dateTrunc", Value: bson.D{
				{Key: "date", Value: "$solicitada_at"}, {Key: "unit", Value: unidad}, {Key: "timezone", Value: ZonaUso},
			}}}},
			{Key: "solicitudes", Value: bson.D{{Key: "$sum", Value: 1}}},
			{Key: "timbrados", Value: sumaSi(exitoExpr())},
			{Key: "fallos", Value: sumaSi(falloExpr())},
			// $percentile ignora los valores que no son números: las solicitudes sin PAC no cuentan.
			{Key: "p95", Value: bson.D{{Key: "$percentile", Value: bson.D{
				{Key: "input", Value: bson.D{{Key: "$cond", Value: bson.A{
					bson.D{{Key: "$gt", Value: bson.A{"$latencia_pac_ms", 0}}}, "$latencia_pac_ms", nil}}}},
				{Key: "p", Value: bson.A{0.95}}, {Key: "method", Value: "approximate"},
			}}}},
		}}},
		{{Key: "$sort", Value: bson.D{{Key: "_id", Value: 1}}}},
	}
	c, err := s.DB.coll(ctx, "bitacora")
	if err != nil {
		return nil, err
	}
	type doc struct {
		Inicio      time.Time  `bson:"_id"`
		Solicitudes int64      `bson:"solicitudes"`
		Timbrados   int64      `bson:"timbrados"`
		Fallos      int64      `bson:"fallos"`
		P95         []*float64 `bson:"p95"`
	}
	cur, err := c.Aggregate(ctx, pipeline)
	docs, err := decodeAll[doc](ctx, cur, err)
	if err != nil {
		return nil, err
	}
	out := make([]admin.PuntoTendencia, len(docs))
	for i, d := range docs {
		out[i] = admin.PuntoTendencia{Inicio: d.Inicio.UTC(), Solicitudes: d.Solicitudes, Timbrados: d.Timbrados, Fallos: d.Fallos}
		if len(d.P95) == 1 && d.P95[0] != nil {
			v := int64(math.Round(*d.P95[0]))
			out[i].LatenciaP95 = &v
		}
	}
	return out, nil
}
