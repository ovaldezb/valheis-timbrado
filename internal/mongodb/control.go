package mongodb

// Adaptadores del control de operación y facturación (spec 007).

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/ovaldezb/valheis-timbrado/internal/admin"
	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/money"
	"github.com/ovaldezb/valheis-timbrado/internal/stamping"
)

// EventosStore implementa admin.EventosRepo sobre `bitacora` (solo lectura, todos los tenants).
type EventosStore struct{ DB DBFunc }

var _ admin.EventosRepo = EventosStore{}

func exitoExpr() bson.D {
	return bson.D{{Key: "$and", Value: bson.A{
		bson.D{{Key: "$in", Value: bson.A{"$evento", bson.A{stamping.EvTimbrado, stamping.EvPendienteResuelto}}}},
		bson.D{{Key: "$eq", Value: bson.A{"$estatus", stamping.EstatusExito}}},
	}}}
}

func falloExpr() bson.D {
	return bson.D{{Key: "$in", Value: bson.A{"$estatus", bson.A{stamping.EstatusError, stamping.EstatusPendiente}}}}
}

func sumaSi(cond bson.D) bson.D {
	return bson.D{{Key: "$sum", Value: bson.D{{Key: "$cond", Value: bson.A{cond, 1, 0}}}}}
}

// enPeriodo filtra la bitácora por periodo y, si el filtro los trae, por tenant y emisor. El tenant va
// primero para usar bitacora_tenant_fecha.
func enPeriodo(f admin.Filtro, desde, hasta time.Time) bson.D {
	m := bson.D{}
	if f.TenantID != "" {
		m = append(m, bson.E{Key: "tenant_id", Value: f.TenantID})
	}
	if f.Emisor != "" {
		m = append(m, bson.E{Key: "rfc_emisor", Value: f.Emisor})
	}
	return append(m, bson.E{Key: "solicitada_at", Value: bson.D{{Key: "$gte", Value: desde}, {Key: "$lt", Value: hasta}}})
}

// Buscar implementa admin.EventosRepo: del más reciente al más antiguo, con el cursor de la bitácora.
func (s EventosStore) Buscar(ctx context.Context, f admin.FiltroEventos) ([]stamping.Evento, string, error) {
	filter := bson.D{}
	for k, v := range map[string]string{
		"tenant_id": f.TenantID, "rfc_emisor": f.Emisor, "evento": f.Evento, "responsable": f.Responsable,
		"error.codigo": f.Codigo, "uuid": f.UUID, "correlation_id": f.CorrelationID,
		"llave": f.Llave, "referencia": f.Referencia,
	} {
		if v != "" {
			filter = append(filter, bson.E{Key: k, Value: v})
		}
	}
	switch f.Operacion {
	case "":
	case admin.OperacionTimbrado:
		filter = append(filter, bson.E{Key: "operacion", Value: bson.D{{Key: "$exists", Value: false}}})
	default:
		filter = append(filter, bson.E{Key: "operacion", Value: f.Operacion})
	}
	rango := bson.D{}
	if f.Desde != nil {
		rango = append(rango, bson.E{Key: "$gte", Value: *f.Desde})
	}
	if f.Hasta != nil {
		rango = append(rango, bson.E{Key: "$lt", Value: *f.Hasta})
	}
	if len(rango) > 0 {
		filter = append(filter, bson.E{Key: "solicitada_at", Value: rango})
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

type resumenDoc struct {
	Cancelaciones []struct {
		ID string `bson:"_id"`
		N  int64  `bson:"n"`
	} `bson:"cancelaciones"`
	Totales []struct {
		Solicitudes int64 `bson:"solicitudes"`
		Timbrados   int64 `bson:"timbrados"`
		Fallos      int64 `bson:"fallos"`
	} `bson:"totales"`
	Responsables []struct {
		ID string `bson:"_id"`
		N  int64  `bson:"n"`
	} `bson:"responsables"`
	Latencia []struct {
		P []float64 `bson:"p"`
	} `bson:"latencia"`
	Errores []struct {
		ID struct {
			Codigo      string `bson:"c"`
			Responsable string `bson:"r"`
		} `bson:"_id"`
		Cantidad int64     `bson:"cantidad"`
		UltimoAt time.Time `bson:"ultimo_at"`
		Mensaje  string    `bson:"mensaje"`
	} `bson:"errores"`
	Tenants []struct {
		ID          string `bson:"_id"`
		Solicitudes int64  `bson:"solicitudes"`
		Timbrados   int64  `bson:"timbrados"`
		Fallos      int64  `bson:"fallos"`
	} `bson:"tenants"`
}

// Resumen implementa admin.EventosRepo con una sola agregación ($facet).
func (s EventosStore) Resumen(ctx context.Context, f admin.Filtro, desde, hasta time.Time) (admin.ResumenOperacion, error) {
	exito, fallo := exitoExpr(), falloExpr()
	// Las cancelaciones (spec 009) no son solicitudes de timbrado: se cuentan aparte.
	soloTimbrado := bson.D{{Key: "$match", Value: bson.D{{Key: "operacion", Value: bson.D{{Key: "$exists", Value: false}}}}}}
	pipeline := mongo.Pipeline{
		{{Key: "$match", Value: enPeriodo(f, desde, hasta)}},
		{{Key: "$facet", Value: bson.D{
			{Key: "cancelaciones", Value: bson.A{
				bson.D{{Key: "$match", Value: bson.D{{Key: "operacion", Value: stamping.OperacionCancelacion}}}},
				bson.D{{Key: "$group", Value: bson.D{{Key: "_id", Value: "$evento"}, {Key: "n", Value: bson.D{{Key: "$sum", Value: 1}}}}}},
			}},
			{Key: "totales", Value: bson.A{soloTimbrado, bson.D{{Key: "$group", Value: bson.D{
				{Key: "_id", Value: nil}, {Key: "solicitudes", Value: bson.D{{Key: "$sum", Value: 1}}},
				{Key: "timbrados", Value: sumaSi(exito)}, {Key: "fallos", Value: sumaSi(fallo)},
			}}}}},
			{Key: "responsables", Value: bson.A{
				soloTimbrado,
				bson.D{{Key: "$match", Value: bson.D{{Key: "estatus", Value: bson.D{{Key: "$in", Value: bson.A{stamping.EstatusError, stamping.EstatusPendiente}}}}}}},
				bson.D{{Key: "$group", Value: bson.D{
					{Key: "_id", Value: bson.D{{Key: "$ifNull", Value: bson.A{"$responsable", "sin_clasificar"}}}},
					{Key: "n", Value: bson.D{{Key: "$sum", Value: 1}}},
				}}},
			}},
			{Key: "latencia", Value: bson.A{
				soloTimbrado,
				bson.D{{Key: "$match", Value: bson.D{{Key: "latencia_pac_ms", Value: bson.D{{Key: "$gt", Value: 0}}}}}},
				bson.D{{Key: "$group", Value: bson.D{{Key: "_id", Value: nil}, {Key: "p", Value: bson.D{{Key: "$percentile", Value: bson.D{
					{Key: "input", Value: "$latencia_pac_ms"}, {Key: "p", Value: bson.A{0.5, 0.95}}, {Key: "method", Value: "approximate"},
				}}}}}}},
			}},
			{Key: "errores", Value: bson.A{
				soloTimbrado,
				bson.D{{Key: "$match", Value: bson.D{{Key: "error", Value: bson.D{{Key: "$exists", Value: true}}}}}},
				bson.D{{Key: "$sort", Value: bson.D{{Key: "solicitada_at", Value: 1}}}},
				bson.D{{Key: "$group", Value: bson.D{
					{Key: "_id", Value: bson.D{{Key: "c", Value: "$error.codigo"}, {Key: "r", Value: bson.D{{Key: "$ifNull", Value: bson.A{"$responsable", ""}}}}}},
					{Key: "cantidad", Value: bson.D{{Key: "$sum", Value: 1}}},
					{Key: "ultimo_at", Value: bson.D{{Key: "$max", Value: "$solicitada_at"}}},
					{Key: "mensaje", Value: bson.D{{Key: "$last", Value: "$error.mensaje"}}},
				}}},
				bson.D{{Key: "$sort", Value: bson.D{{Key: "cantidad", Value: -1}, {Key: "ultimo_at", Value: -1}}}},
				bson.D{{Key: "$limit", Value: 10}},
			}},
			{Key: "tenants", Value: bson.A{
				soloTimbrado,
				bson.D{{Key: "$group", Value: bson.D{
					{Key: "_id", Value: "$tenant_id"}, {Key: "solicitudes", Value: bson.D{{Key: "$sum", Value: 1}}},
					{Key: "timbrados", Value: sumaSi(exito)}, {Key: "fallos", Value: sumaSi(fallo)},
				}}},
				bson.D{{Key: "$sort", Value: bson.D{{Key: "solicitudes", Value: -1}, {Key: "_id", Value: 1}}}},
				bson.D{{Key: "$limit", Value: 50}},
			}},
		}}},
	}
	c, err := s.DB.coll(ctx, "bitacora")
	if err != nil {
		return admin.ResumenOperacion{}, err
	}
	cur, err := c.Aggregate(ctx, pipeline)
	docs, err := decodeAll[resumenDoc](ctx, cur, err)
	if err != nil || len(docs) == 0 {
		return admin.ResumenOperacion{}, err
	}
	d := docs[0]
	r := admin.ResumenOperacion{PorResponsable: map[string]int64{}, Errores: []admin.ErrorFrecuente{}, PorTenant: []admin.UsoTenant{}}
	if len(d.Totales) > 0 {
		r.Solicitudes, r.Timbrados, r.Fallos = d.Totales[0].Solicitudes, d.Totales[0].Timbrados, d.Totales[0].Fallos
	}
	for _, x := range d.Responsables {
		r.PorResponsable[x.ID] = x.N
	}
	if len(d.Latencia) > 0 && len(d.Latencia[0].P) == 2 {
		r.LatenciaPAC = admin.Latencia{P50: int64(math.Round(d.Latencia[0].P[0])), P95: int64(math.Round(d.Latencia[0].P[1]))}
	}
	for _, x := range d.Errores {
		r.Errores = append(r.Errores, admin.ErrorFrecuente{Codigo: x.ID.Codigo, Responsable: x.ID.Responsable,
			Mensaje: x.Mensaje, Cantidad: x.Cantidad, UltimoAt: x.UltimoAt.UTC()})
	}
	for _, x := range d.Cancelaciones {
		r.Cancelaciones.Sumar(x.ID, x.N)
	}
	for _, x := range d.Tenants {
		r.PorTenant = append(r.PorTenant, admin.UsoTenant{TenantID: x.ID, Solicitudes: x.Solicitudes, Timbrados: x.Timbrados, Fallos: x.Fallos})
	}
	return r, nil
}

func filtroFacturable(desde, hasta time.Time) bson.D {
	return bson.D{
		{Key: "estatus", Value: stamping.EstatusExito},
		{Key: "evento", Value: bson.D{{Key: "$in", Value: bson.A{stamping.EvTimbrado, stamping.EvPendienteResuelto}}}},
		{Key: "timbrada_at", Value: bson.D{{Key: "$gte", Value: desde}, {Key: "$lt", Value: hasta}}},
	}
}

// Desglose implementa admin.EventosRepo.
func (s EventosStore) Desglose(ctx context.Context, f admin.Filtro, desde, hasta time.Time) ([]admin.ConteoDetalle, error) {
	c, err := s.DB.coll(ctx, "bitacora")
	if err != nil {
		return nil, err
	}
	cur, err := c.Aggregate(ctx, mongo.Pipeline{
		// Las cancelaciones (spec 009) no son solicitudes de timbrado.
		{{Key: "$match", Value: append(enPeriodo(f, desde, hasta), bson.E{Key: "operacion", Value: bson.D{{Key: "$exists", Value: false}}})}},
		{{Key: "$group", Value: bson.D{
			{Key: "_id", Value: bson.D{{Key: "t", Value: "$tenant_id"},
				{Key: "e", Value: bson.D{{Key: "$ifNull", Value: bson.A{"$rfc_emisor", ""}}}},
				{Key: "tipo", Value: bson.D{{Key: "$ifNull", Value: bson.A{"$tipo", ""}}}}}},
			{Key: "solicitudes", Value: bson.D{{Key: "$sum", Value: 1}}},
			{Key: "timbrados", Value: sumaSi(exitoExpr())}, {Key: "fallos", Value: sumaSi(falloExpr())},
		}}},
	})
	type doc struct {
		ID struct {
			T    string `bson:"t"`
			E    string `bson:"e"`
			Tipo string `bson:"tipo"`
		} `bson:"_id"`
		Solicitudes int64 `bson:"solicitudes"`
		Timbrados   int64 `bson:"timbrados"`
		Fallos      int64 `bson:"fallos"`
	}
	docs, err := decodeAll[doc](ctx, cur, err)
	if err != nil {
		return nil, err
	}
	out := make([]admin.ConteoDetalle, len(docs))
	for i, d := range docs {
		out[i] = admin.ConteoDetalle{TenantID: d.ID.T, Emisor: d.ID.E, Tipo: d.ID.Tipo,
			Conteo: admin.Conteo{Solicitudes: d.Solicitudes, Timbrados: d.Timbrados, Fallos: d.Fallos}}
	}
	return out, nil
}

// Facturables implementa admin.EventosRepo.
func (s EventosStore) Facturables(ctx context.Context, desde, hasta time.Time) ([]admin.ConteoFacturable, error) {
	pipeline := mongo.Pipeline{
		{{Key: "$match", Value: filtroFacturable(desde, hasta)}},
		{{Key: "$group", Value: bson.D{
			{Key: "_id", Value: bson.D{{Key: "t", Value: "$tenant_id"}, {Key: "e", Value: "$rfc_emisor"},
				{Key: "tipo", Value: bson.D{{Key: "$ifNull", Value: bson.A{"$tipo", ""}}}}}},
			{Key: "n", Value: bson.D{{Key: "$sum", Value: 1}}},
		}}},
	}
	c, err := s.DB.coll(ctx, "bitacora")
	if err != nil {
		return nil, err
	}
	cur, err := c.Aggregate(ctx, pipeline)
	type doc struct {
		ID struct {
			T    string `bson:"t"`
			E    string `bson:"e"`
			Tipo string `bson:"tipo"`
		} `bson:"_id"`
		N int64 `bson:"n"`
	}
	docs, err := decodeAll[doc](ctx, cur, err)
	if err != nil {
		return nil, err
	}
	out := make([]admin.ConteoFacturable, len(docs))
	for i, d := range docs {
		out[i] = admin.ConteoFacturable{TenantID: d.ID.T, Emisor: d.ID.E, Tipo: d.ID.Tipo, Cantidad: d.N}
	}
	return out, nil
}

// DetalleFacturable implementa admin.EventosRepo: recorre con un cursor, sin cargar el mes en memoria.
func (s EventosStore) DetalleFacturable(ctx context.Context, tenantID string, desde, hasta time.Time, fn func(stamping.Evento) error) error {
	c, err := s.DB.coll(ctx, "bitacora")
	if err != nil {
		return err
	}
	filter := append(bson.D{{Key: "tenant_id", Value: tenantID}}, filtroFacturable(desde, hasta)...)
	cur, err := c.Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "timbrada_at", Value: 1}, {Key: "_id", Value: 1}}))
	if err != nil {
		return err
	}
	defer func() { _ = cur.Close(ctx) }()
	for cur.Next(ctx) {
		var d eventoDoc
		if err := cur.Decode(&d); err != nil {
			return err
		}
		if err := fn(d.Evento); err != nil {
			return err
		}
	}
	return cur.Err()
}

// TarifaStore implementa admin.TarifaRepo sobre `tarifas`. Los montos se guardan como texto.
type TarifaStore struct{ DB DBFunc }

var _ admin.TarifaRepo = TarifaStore{}

type tarifaDoc struct {
	ID             string    `bson:"_id"`
	TenantID       string    `bson:"tenant_id"`
	VigenteDesde   string    `bson:"vigente_desde"`
	PrecioUnitario string    `bson:"precio_unitario"`
	IVATasa        string    `bson:"iva_tasa"`
	Actor          string    `bson:"actor"`
	CreatedAt      time.Time `bson:"created_at"`
}

func (d tarifaDoc) tarifa() (admin.Tarifa, error) {
	p, err := money.Parse(d.PrecioUnitario)
	if err != nil {
		return admin.Tarifa{}, err
	}
	iva, err := money.Parse(d.IVATasa)
	if err != nil {
		return admin.Tarifa{}, err
	}
	return admin.Tarifa{TenantID: d.TenantID, VigenteDesde: d.VigenteDesde, PrecioUnitario: p, IVATasa: iva,
		Actor: d.Actor, CreatedAt: d.CreatedAt.UTC()}, nil
}

// Guardar implementa admin.TarifaRepo (un documento por tenant y mes).
func (s TarifaStore) Guardar(ctx context.Context, t admin.Tarifa) error {
	c, err := s.DB.coll(ctx, "tarifas")
	if err != nil {
		return err
	}
	d := tarifaDoc{ID: t.TenantID + ":" + t.VigenteDesde, TenantID: t.TenantID, VigenteDesde: t.VigenteDesde,
		PrecioUnitario: t.PrecioUnitario.String(), IVATasa: t.IVATasa.String(), Actor: t.Actor, CreatedAt: t.CreatedAt}
	_, err = c.ReplaceOne(ctx, byID(d.ID), d, options.Replace().SetUpsert(true))
	return err
}

func (s TarifaStore) buscar(ctx context.Context, filter bson.D) ([]admin.Tarifa, error) {
	c, err := s.DB.coll(ctx, "tarifas")
	if err != nil {
		return nil, err
	}
	cur, err := c.Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "tenant_id", Value: 1}, {Key: "vigente_desde", Value: -1}}))
	docs, err := decodeAll[tarifaDoc](ctx, cur, err)
	if err != nil {
		return nil, err
	}
	out := make([]admin.Tarifa, 0, len(docs))
	for _, d := range docs {
		t, err := d.tarifa()
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, nil
}

// Listar implementa admin.TarifaRepo.
func (s TarifaStore) Listar(ctx context.Context, tenantID string) ([]admin.Tarifa, error) {
	return s.buscar(ctx, bson.D{{Key: "tenant_id", Value: tenantID}})
}

// Todas implementa admin.TarifaRepo.
func (s TarifaStore) Todas(ctx context.Context) ([]admin.Tarifa, error) {
	return s.buscar(ctx, bson.D{})
}

// CorteStore implementa admin.CorteRepo sobre `cortes`. El estado de cuenta se guarda como el
// JSON exacto que se hasheó, para poder verificar la huella después.
type CorteStore struct{ DB DBFunc }

var _ admin.CorteRepo = CorteStore{}

type corteDoc struct {
	ID         string    `bson:"_id"`
	EstadoJSON string    `bson:"estado_json"`
	SHA256     string    `bson:"sha256"`
	Actor      string    `bson:"actor"`
	CerradoAt  time.Time `bson:"cerrado_at"`
}

// Crear implementa admin.CorteRepo.
func (s CorteStore) Crear(ctx context.Context, k admin.Corte) error {
	b, err := json.Marshal(k.Estado)
	if err != nil {
		return err
	}
	c, err := s.DB.coll(ctx, "cortes")
	if err != nil {
		return err
	}
	_, err = c.InsertOne(ctx, corteDoc{ID: k.Periodo, EstadoJSON: string(b), SHA256: k.SHA256, Actor: k.Actor, CerradoAt: k.CerradoAt})
	return insertErr(err)
}

// Obtener implementa admin.CorteRepo.
func (s CorteStore) Obtener(ctx context.Context, periodo string) (admin.Corte, error) {
	c, err := s.DB.coll(ctx, "cortes")
	if err != nil {
		return admin.Corte{}, err
	}
	var d corteDoc
	if err := c.FindOne(ctx, byID(periodo)).Decode(&d); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return admin.Corte{}, admin.ErrNotFound
		}
		return admin.Corte{}, err
	}
	k := admin.Corte{Periodo: d.ID, SHA256: d.SHA256, Actor: d.Actor, CerradoAt: d.CerradoAt.UTC()}
	if err := json.Unmarshal([]byte(d.EstadoJSON), &k.Estado); err != nil {
		return admin.Corte{}, err
	}
	return k, nil
}

// SaldoStore implementa admin.SaldoRepo sobre `saldos`.
type SaldoStore struct{ DB DBFunc }

var _ admin.SaldoRepo = SaldoStore{}

type saldoDoc struct {
	At          time.Time `bson:"at"`
	Disponibles int64     `bson:"disponibles"`
	Usados      int64     `bson:"usados"`
	Ilimitado   bool      `bson:"ilimitado"`
}

// Registrar implementa admin.SaldoRepo.
func (s SaldoStore) Registrar(ctx context.Context, l admin.LecturaSaldo) error {
	c, err := s.DB.coll(ctx, "saldos")
	if err != nil {
		return err
	}
	_, err = c.InsertOne(ctx, saldoDoc{At: l.At, Disponibles: l.Disponibles, Usados: l.Usados, Ilimitado: l.Ilimitado})
	return err
}

// Extremos implementa admin.SaldoRepo.
func (s SaldoStore) Extremos(ctx context.Context, desde, hasta time.Time) (*admin.LecturaSaldo, *admin.LecturaSaldo, error) {
	c, err := s.DB.coll(ctx, "saldos")
	if err != nil {
		return nil, nil, err
	}
	filter := bson.D{{Key: "at", Value: bson.D{{Key: "$gte", Value: desde}, {Key: "$lt", Value: hasta}}}}
	una := func(orden int) (*admin.LecturaSaldo, error) {
		var d saldoDoc
		err := c.FindOne(ctx, filter, options.FindOne().SetSort(bson.D{{Key: "at", Value: orden}})).Decode(&d)
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return &admin.LecturaSaldo{At: d.At.UTC(), Disponibles: d.Disponibles, Usados: d.Usados, Ilimitado: d.Ilimitado}, nil
	}
	primera, err := una(1)
	if err != nil {
		return nil, nil, err
	}
	ultima, err := una(-1)
	return primera, ultima, err
}
