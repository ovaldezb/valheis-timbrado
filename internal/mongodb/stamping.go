package mongodb

import (
	"context"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/ovaldezb/valheis-timbrado/internal/admin"
	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/stamping"
)

// ZonaUso es la zona horaria en la que se agrupa el uso por día o mes.
const ZonaUso = "America/Mexico_City"

func stampingFind(err error) error {
	if errors.Is(err, mongo.ErrNoDocuments) {
		return stamping.ErrNotFound
	}
	return err
}

// SolicitudStore implementa stamping.SolicitudRepo sobre `solicitudes`.
type SolicitudStore struct{ DB DBFunc }

var _ stamping.SolicitudRepo = SolicitudStore{}

// Crear implementa stamping.SolicitudRepo.
func (s SolicitudStore) Crear(ctx context.Context, sol stamping.Solicitud) error {
	c, err := s.DB.coll(ctx, "solicitudes")
	if err != nil {
		return err
	}
	_, err = c.InsertOne(ctx, sol)
	if mongo.IsDuplicateKeyError(err) {
		if strings.Contains(err.Error(), IndiceReferencia) {
			return stamping.ErrReferenciaExiste
		}
		return stamping.ErrExists
	}
	return err
}

// PorReferencia implementa stamping.SolicitudRepo.
func (s SolicitudStore) PorReferencia(ctx context.Context, refUnica string) (stamping.Solicitud, error) {
	var sol stamping.Solicitud
	if refUnica == "" {
		return sol, stamping.ErrNotFound
	}
	c, err := s.DB.coll(ctx, "solicitudes")
	if err != nil {
		return sol, err
	}
	return sol, stampingFind(c.FindOne(ctx, bson.D{{Key: "ref_unica", Value: refUnica}}).Decode(&sol))
}

// Obtener implementa stamping.SolicitudRepo.
func (s SolicitudStore) Obtener(ctx context.Context, id string) (stamping.Solicitud, error) {
	var sol stamping.Solicitud
	c, err := s.DB.coll(ctx, "solicitudes")
	if err != nil {
		return sol, err
	}
	return sol, stampingFind(c.FindOne(ctx, byID(id)).Decode(&sol))
}

// Tomar implementa stamping.SolicitudRepo con una sola operación atómica: solo una invocación
// obtiene la solicitud cuando su lease venció.
func (s SolicitudStore) Tomar(ctx context.Context, id string, now, hasta time.Time) (stamping.Solicitud, bool, error) {
	var sol stamping.Solicitud
	c, err := s.DB.coll(ctx, "solicitudes")
	if err != nil {
		return sol, false, err
	}
	err = c.FindOneAndUpdate(ctx,
		bson.D{
			{Key: "_id", Value: id},
			{Key: "estado", Value: bson.D{{Key: "$in", Value: bson.A{stamping.Procesando, stamping.Pendiente}}}},
			{Key: "lease_hasta", Value: bson.D{{Key: "$lte", Value: now}}},
		},
		bson.D{{Key: "$set", Value: bson.D{{Key: "estado", Value: stamping.Procesando}, {Key: "lease_hasta", Value: hasta}}}},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&sol)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return sol, false, nil
	}
	return sol, err == nil, err
}

// Guardar implementa stamping.SolicitudRepo.
func (s SolicitudStore) Guardar(ctx context.Context, sol stamping.Solicitud) error {
	c, err := s.DB.coll(ctx, "solicitudes")
	if err != nil {
		return err
	}
	res, err := c.ReplaceOne(ctx, byID(sol.ID), sol)
	if err == nil && res.MatchedCount == 0 {
		return stamping.ErrNotFound
	}
	return err
}

// ComprobanteStore implementa stamping.ComprobanteRepo sobre `comprobantes`.
type ComprobanteStore struct{ DB DBFunc }

var _ stamping.ComprobanteRepo = ComprobanteStore{}

// Guardar implementa stamping.ComprobanteRepo (upsert por UUID: reintentos idempotentes).
func (s ComprobanteStore) Guardar(ctx context.Context, comp stamping.Comprobante) error {
	c, err := s.DB.coll(ctx, "comprobantes")
	if err != nil {
		return err
	}
	_, err = c.ReplaceOne(ctx, byID(comp.UUID), comp, options.Replace().SetUpsert(true))
	return err
}

// PorUUID implementa stamping.ComprobanteRepo.
func (s ComprobanteStore) PorUUID(ctx context.Context, uuid string) (stamping.Comprobante, error) {
	return s.uno(ctx, byID(uuid))
}

// PorSerieFolio implementa stamping.ComprobanteRepo.
func (s ComprobanteStore) PorSerieFolio(ctx context.Context, rfc, serie string, folio int64) (stamping.Comprobante, error) {
	return s.uno(ctx, bson.D{{Key: "rfc", Value: rfc}, {Key: "serie", Value: serie}, {Key: "folio", Value: folio}})
}

func (s ComprobanteStore) uno(ctx context.Context, filter bson.D) (stamping.Comprobante, error) {
	var comp stamping.Comprobante
	c, err := s.DB.coll(ctx, "comprobantes")
	if err != nil {
		return comp, err
	}
	return comp, stampingFind(c.FindOne(ctx, filter).Decode(&comp))
}

// ActualizarPDF implementa stamping.ComprobanteRepo.
func (s ComprobanteStore) ActualizarPDF(ctx context.Context, uuid, key string) error {
	c, err := s.DB.coll(ctx, "comprobantes")
	if err != nil {
		return err
	}
	_, err = c.UpdateOne(ctx, byID(uuid), bson.D{{Key: "$set", Value: bson.D{{Key: "pdf_key", Value: key}}}})
	return err
}

// FolioCounter implementa stamping.FolioRepo sobre `folios` (el mismo contador que administra
// admin.FolioRepo).
type FolioCounter struct{ DB DBFunc }

var _ stamping.FolioRepo = FolioCounter{}

// Siguiente asigna el folio en dos pasos atómicos: crea el contador en 1 si no existe y luego lo
// incrementa devolviendo el valor previo. Dos invocaciones concurrentes nunca obtienen el mismo
// folio.
func (s FolioCounter) Siguiente(ctx context.Context, rfc, serie string, now time.Time) (int64, error) {
	c, err := s.DB.coll(ctx, "folios")
	if err != nil {
		return 0, err
	}
	id := rfc + ":" + serie
	_, err = c.UpdateOne(ctx, byID(id), bson.D{{Key: "$setOnInsert", Value: bson.D{
		{Key: "rfc", Value: rfc}, {Key: "serie", Value: serie}, {Key: "siguiente", Value: int64(1)}, {Key: "asignados", Value: int64(0)},
	}}}, options.UpdateOne().SetUpsert(true))
	if err != nil && !mongo.IsDuplicateKeyError(err) { // carrera del upsert: el otro lo creó
		return 0, err
	}
	var antes struct {
		Siguiente int64 `bson:"siguiente"`
	}
	err = c.FindOneAndUpdate(ctx,
		bson.D{{Key: "_id", Value: id}, {Key: "siguiente", Value: bson.D{{Key: "$lte", Value: admin.MaxFolio}}}},
		bson.D{
			{Key: "$inc", Value: bson.D{{Key: "siguiente", Value: int64(1)}, {Key: "asignados", Value: int64(1)}}},
			{Key: "$set", Value: bson.D{{Key: "ultimo_uso", Value: now}}},
		},
		options.FindOneAndUpdate().SetReturnDocument(options.Before),
	).Decode(&antes)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return 0, apperr.New(apperr.Conflict, "folio_exhausted",
			"La serie "+serie+" agotó sus folios; configure otra serie para el tipo de documento")
	}
	return antes.Siguiente, err
}

// BitacoraStore implementa stamping.BitacoraRepo sobre `bitacora` (solo inserción).
type BitacoraStore struct{ DB DBFunc }

var _ stamping.BitacoraRepo = BitacoraStore{}

// Registrar implementa stamping.BitacoraRepo.
func (s BitacoraStore) Registrar(ctx context.Context, e stamping.Evento) error {
	c, err := s.DB.coll(ctx, "bitacora")
	if err != nil {
		return err
	}
	_, err = c.InsertOne(ctx, e)
	return err
}

type eventoDoc struct {
	ID              bson.ObjectID `bson:"_id"`
	stamping.Evento `bson:",inline"`
}

// cursorBitacora codifica la posición (solicitada_at, _id) del último evento devuelto.
func cursorBitacora(e eventoDoc) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(e.SolicitadaAt.UnixMilli(), 10) + "." + e.ID.Hex()))
}

func leerCursor(s string) (time.Time, bson.ObjectID, error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	ms, hex, ok := strings.Cut(string(raw), ".")
	if err != nil || !ok {
		return time.Time{}, bson.ObjectID{}, errors.New("cursor")
	}
	n, err := strconv.ParseInt(ms, 10, 64)
	if err != nil {
		return time.Time{}, bson.ObjectID{}, err
	}
	id, err := bson.ObjectIDFromHex(hex)
	return time.UnixMilli(n).UTC(), id, err
}

// Consultar implementa stamping.BitacoraRepo: del más reciente al más antiguo, paginado con
// cursor opaco.
func (s BitacoraStore) Consultar(ctx context.Context, f stamping.FiltroBitacora) ([]stamping.Evento, string, error) {
	filter := bson.D{{Key: "tenant_id", Value: f.TenantID}}
	rango := bson.D{}
	if !f.Desde.IsZero() {
		rango = append(rango, bson.E{Key: "$gte", Value: f.Desde})
	}
	if !f.Hasta.IsZero() {
		rango = append(rango, bson.E{Key: "$lt", Value: f.Hasta})
	}
	if len(rango) > 0 {
		filter = append(filter, bson.E{Key: "solicitada_at", Value: rango})
	}
	for k, v := range map[string]string{"rfc_emisor": f.Emisor, "estatus": f.Estatus, "evento": f.Evento} {
		if v != "" {
			filter = append(filter, bson.E{Key: k, Value: v})
		}
	}
	if f.Cursor != "" {
		at, id, err := leerCursor(f.Cursor)
		if err != nil {
			return nil, "", apperr.Invalid("cursor", "cursor inválido", "el valor next_cursor de la respuesta anterior")
		}
		filter = append(filter, bson.E{Key: "$or", Value: bson.A{
			bson.D{{Key: "solicitada_at", Value: bson.D{{Key: "$lt", Value: at}}}},
			bson.D{{Key: "solicitada_at", Value: at}, {Key: "_id", Value: bson.D{{Key: "$lt", Value: id}}}},
		}})
	}
	c, err := s.DB.coll(ctx, "bitacora")
	if err != nil {
		return nil, "", err
	}
	cur, err := c.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "solicitada_at", Value: -1}, {Key: "_id", Value: -1}}).
		SetLimit(int64(f.Limit)+1))
	docs, err := decodeAll[eventoDoc](ctx, cur, err)
	if err != nil {
		return nil, "", err
	}
	next := ""
	if len(docs) > f.Limit {
		docs = docs[:f.Limit]
		next = cursorBitacora(docs[len(docs)-1])
	}
	out := make([]stamping.Evento, len(docs))
	for i, d := range docs {
		out[i] = d.Evento
	}
	return out, next, nil
}

// Uso implementa stamping.BitacoraRepo: cuenta timbrados y rechazos por periodo (mes o día en
// hora del centro de México), emisor y tipo.
func (s BitacoraStore) Uso(ctx context.Context, tenantID string, desde, hasta time.Time, porDia bool) ([]stamping.Uso, error) {
	formato := "%Y-%m"
	if porDia {
		formato = "%Y-%m-%d"
	}
	exito := bson.D{{Key: "$and", Value: bson.A{
		bson.D{{Key: "$in", Value: bson.A{"$evento", bson.A{stamping.EvTimbrado, stamping.EvPendienteResuelto}}}},
		bson.D{{Key: "$eq", Value: bson.A{"$estatus", stamping.EstatusExito}}},
	}}}
	rechazo := bson.D{{Key: "$eq", Value: bson.A{"$estatus", stamping.EstatusError}}}
	cancelado := bson.D{{Key: "$eq", Value: bson.A{"$evento", stamping.EvCancelado}}}
	pipeline := mongo.Pipeline{
		{{Key: "$match", Value: bson.D{
			{Key: "tenant_id", Value: tenantID},
			{Key: "solicitada_at", Value: bson.D{{Key: "$gte", Value: desde}, {Key: "$lt", Value: hasta}}},
			// De las cancelaciones (spec 009) solo cuentan las confirmadas; sus rechazos no son
			// rechazos de timbrado.
			{Key: "$or", Value: bson.A{
				bson.D{{Key: "operacion", Value: bson.D{{Key: "$exists", Value: false}}}},
				bson.D{{Key: "evento", Value: stamping.EvCancelado}},
			}},
		}}},
		{{Key: "$group", Value: bson.D{
			{Key: "_id", Value: bson.D{
				{Key: "periodo", Value: bson.D{{Key: "$dateToString", Value: bson.D{
					{Key: "date", Value: "$solicitada_at"}, {Key: "format", Value: formato}, {Key: "timezone", Value: ZonaUso}}}}},
				{Key: "emisor", Value: "$rfc_emisor"},
				{Key: "tipo", Value: bson.D{{Key: "$ifNull", Value: bson.A{"$tipo", ""}}}},
			}},
			{Key: "timbrados", Value: bson.D{{Key: "$sum", Value: bson.D{{Key: "$cond", Value: bson.A{exito, 1, 0}}}}}},
			{Key: "rechazos", Value: bson.D{{Key: "$sum", Value: bson.D{{Key: "$cond", Value: bson.A{rechazo, 1, 0}}}}}},
			{Key: "cancelados", Value: bson.D{{Key: "$sum", Value: bson.D{{Key: "$cond", Value: bson.A{cancelado, 1, 0}}}}}},
		}}},
		{{Key: "$project", Value: bson.D{
			{Key: "_id", Value: 0}, {Key: "periodo", Value: "$_id.periodo"}, {Key: "emisor", Value: "$_id.emisor"},
			{Key: "tipo", Value: "$_id.tipo"}, {Key: "timbrados", Value: 1}, {Key: "rechazos", Value: 1}, {Key: "cancelados", Value: 1},
		}}},
		{{Key: "$sort", Value: bson.D{{Key: "periodo", Value: 1}, {Key: "emisor", Value: 1}, {Key: "tipo", Value: 1}}}},
	}
	c, err := s.DB.coll(ctx, "bitacora")
	if err != nil {
		return nil, err
	}
	cur, err := c.Aggregate(ctx, pipeline)
	return decodeAll[stamping.Uso](ctx, cur, err)
}
