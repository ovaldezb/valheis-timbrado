package admin

// Puertos y tipos del control de operación y facturación (spec 007).

import (
	"context"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/money"
	"github.com/ovaldezb/valheis-timbrado/internal/stamping"
)

// FiltroEventos busca en la bitácora de todos los tenants.
type FiltroEventos struct {
	TenantID      string
	Emisor        string
	Evento        string
	Responsable   string
	Codigo        string
	UUID          string
	CorrelationID string
	Llave         string // Idempotency-Key del cliente (spec 008)
	Referencia    string // X-Referencia del cliente: ticket o pedido (spec 008)
	Operacion     string // "timbrado" o "cancelacion" (spec 009); vacío = todas
	Desde, Hasta  *time.Time
	Page
}

// ErrorFrecuente es un código de error con su frecuencia en el periodo.
type ErrorFrecuente struct {
	Codigo      string    `json:"codigo"`
	Responsable string    `json:"responsable"`
	Mensaje     string    `json:"mensaje"`
	Cantidad    int64     `json:"cantidad"`
	UltimoAt    time.Time `json:"ultimo_at"`
}

// UsoTenant resume la actividad de un tenant en el periodo.
type UsoTenant struct {
	TenantID    string `json:"tenant_id"`
	Solicitudes int64  `json:"solicitudes"`
	Timbrados   int64  `json:"timbrados"`
	Fallos      int64  `json:"fallos"`
}

// Latencia del PAC en milisegundos (p50 y p95 aproximados).
type Latencia struct {
	P50 int64 `json:"p50_ms"`
	P95 int64 `json:"p95_ms"`
}

// ResumenOperacion son los totales del tablero de operación.
type ResumenOperacion struct {
	Desde          time.Time        `json:"desde"`
	Hasta          time.Time        `json:"hasta"`
	Solicitudes    int64            `json:"solicitudes"`
	Timbrados      int64            `json:"timbrados"`
	Fallos         int64            `json:"fallos"`
	PorResponsable map[string]int64 `json:"por_responsable"`
	LatenciaPAC    Latencia         `json:"latencia_pac"`
	Errores        []ErrorFrecuente `json:"errores"`
	PorTenant      []UsoTenant      `json:"por_tenant"`
	// Cancelaciones (spec 009) van aparte: no son solicitudes de timbrado ni sus fallos.
	Cancelaciones ResumenCancelaciones `json:"cancelaciones"`
}

// OperacionTimbrado filtra los eventos de timbrado (los que no traen operacion) en FiltroEventos.
const OperacionTimbrado = "timbrado"

// ResumenCancelaciones cuenta los eventos de cancelación del periodo (spec 009).
type ResumenCancelaciones struct {
	Solicitadas int64 `json:"solicitadas"`
	Canceladas  int64 `json:"canceladas"`
	Rechazadas  int64 `json:"rechazadas"`
	Pendientes  int64 `json:"pendientes"`
}

// Sumar agrega n eventos de cancelación a su contador; los demás (conflictos, reintentos) no
// cuentan.
func (c *ResumenCancelaciones) Sumar(evento string, n int64) {
	switch evento {
	case stamping.EvCancelacionSolicitada:
		c.Solicitadas += n
	case stamping.EvCancelado:
		c.Canceladas += n
	case stamping.EvCancelacionRechazada:
		c.Rechazadas += n
	case stamping.EvCancelacionPendiente:
		c.Pendientes += n
	}
}

// ConteoFacturable son los timbres facturables de un tenant por emisor y tipo.
type ConteoFacturable struct {
	TenantID string `json:"-"`
	Emisor   string `json:"emisor"`
	Tipo     string `json:"tipo"`
	Cantidad int64  `json:"cantidad"`
}

// EventosRepo consulta la bitácora de timbrado de todos los tenants (solo lectura).
type EventosRepo interface {
	Buscar(ctx context.Context, f FiltroEventos) ([]stamping.Evento, string, error)
	Resumen(ctx context.Context, f Filtro, desde, hasta time.Time) (ResumenOperacion, error)
	// Serie devuelve los conteos por día u hora (spec 012), solo de los que tienen solicitudes.
	Serie(ctx context.Context, f Filtro, desde, hasta time.Time, por Granularidad) ([]PuntoTendencia, error)
	// Desglose cuenta por tenant, emisor y tipo (spec 013). Sin cancelaciones.
	Desglose(ctx context.Context, f Filtro, desde, hasta time.Time) ([]ConteoDetalle, error)
	// Facturables cuenta los timbres facturables (FR-006) con timbrada_at en [desde, hasta).
	Facturables(ctx context.Context, desde, hasta time.Time) ([]ConteoFacturable, error)
	// DetalleFacturable recorre los timbres facturables de un tenant, del más antiguo al más reciente.
	DetalleFacturable(ctx context.Context, tenantID string, desde, hasta time.Time, fn func(stamping.Evento) error) error
}

// Tarifa es el precio por timbre de un tenant a partir de un mes.
type Tarifa struct {
	TenantID       string        `json:"tenant_id"`
	VigenteDesde   string        `json:"vigente_desde"`
	PrecioUnitario money.Decimal `json:"precio_unitario"`
	IVATasa        money.Decimal `json:"iva_tasa"`
	Actor          string        `json:"actor"`
	CreatedAt      time.Time     `json:"created_at"`
}

// TarifaRepo persiste las tarifas.
type TarifaRepo interface {
	// Guardar inserta o reemplaza la tarifa del tenant para ese mes.
	Guardar(ctx context.Context, t Tarifa) error
	// Listar devuelve las tarifas de un tenant, de la más reciente a la más antigua.
	Listar(ctx context.Context, tenantID string) ([]Tarifa, error)
	// Todas devuelve las tarifas de todos los tenants.
	Todas(ctx context.Context) ([]Tarifa, error)
}

// Corte es un mes cerrado: el estado de cuenta tal como se cerró, con su huella.
type Corte struct {
	Periodo   string       `json:"periodo"`
	Estado    EstadoCuenta `json:"estado"`
	SHA256    string       `json:"sha256"`
	Actor     string       `json:"actor"`
	CerradoAt time.Time    `json:"cerrado_at"`
}

// CorteRepo persiste los cierres. Solo inserción.
type CorteRepo interface {
	Crear(ctx context.Context, c Corte) error // ErrExists si el mes ya se cerró
	Obtener(ctx context.Context, periodo string) (Corte, error)
}

// LecturaSaldo es una lectura del saldo del PAC.
type LecturaSaldo struct {
	At          time.Time `json:"at"`
	Disponibles int64     `json:"timbres_disponibles"`
	Usados      int64     `json:"timbres_usados"`
	Ilimitado   bool      `json:"ilimitado"`
}

// SaldoRepo guarda las lecturas del saldo del PAC.
type SaldoRepo interface {
	Registrar(ctx context.Context, l LecturaSaldo) error
	// Extremos devuelve la primera y la última lectura en [desde, hasta); nil si no hay.
	Extremos(ctx context.Context, desde, hasta time.Time) (*LecturaSaldo, *LecturaSaldo, error)
}

// SaldoMetricas publica el saldo como métrica (EMF en producción).
type SaldoMetricas interface {
	Saldo(disponibles int64)
}
