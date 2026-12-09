// Package stamping es el caso de uso de timbrado (spec 002): idempotencia, folio, validación,
// emisión con el PAC, almacenamiento, bitácora y consultas. Depende solo de puertos; los
// adaptadores (MongoDB, SW, S3) viven en otros paquetes.
package stamping

import (
	"context"
	"errors"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/cfdi"
	"github.com/ovaldezb/valheis-timbrado/internal/emisor"
)

// Errores de los repositorios.
var (
	ErrNotFound = errors.New("no encontrado")
	ErrExists   = errors.New("ya existe")
)

// Estado de una solicitud.
type Estado string

const (
	Procesando Estado = "procesando"
	Rechazada  Estado = "rechazada"
	Timbrada   Estado = "timbrada"
	Pendiente  Estado = "pendiente"
)

// Pasos del historial (FR-021).
const (
	PasoRecibida  = "recibida"
	PasoValidada  = "validada"
	PasoEnviada   = "enviada_pac"
	PasoTimbrada  = "timbrada"
	PasoRechazada = "rechazada"
	PasoPendiente = "pendiente"
)

// Paso es una entrada del historial de la solicitud.
type Paso struct {
	Estado string    `bson:"estado" json:"estado"`
	At     time.Time `bson:"at" json:"at"`
}

// ErrorInfo es un rechazo guardado para devolverlo igual en los reintentos.
type ErrorInfo struct {
	Origen  string         `bson:"origen" json:"origen"` // validacion | pac
	Tipo    apperr.Type    `bson:"tipo" json:"tipo"`
	Codigo  string         `bson:"codigo" json:"codigo"`
	Mensaje string         `bson:"mensaje" json:"mensaje"`
	Detalle string         `bson:"detalle,omitempty" json:"detalle,omitempty"`
	Campos  []apperr.Field `bson:"campos,omitempty" json:"campos,omitempty"`
}

// Err reconstruye el error de dominio.
func (e ErrorInfo) Err() *apperr.Error {
	return apperr.New(e.Tipo, e.Codigo, e.Mensaje, e.Campos...).WithDetail(e.Detalle)
}

// Solicitud es el estado de una llave de idempotencia (tenant + emisor + llave).
type Solicitud struct {
	ID       string         `bson:"_id"` // customid
	TenantID string         `bson:"tenant_id"`
	RFC      string         `bson:"rfc"`
	Llave    string         `bson:"llave"`
	Tipo     emisor.TipoDoc `bson:"tipo"`
	// Referencia es el identificador del cliente para el documento (ticket, pedido); opcional.
	Referencia string `bson:"referencia,omitempty"`
	// RefUnica existe solo mientras la solicitud no está rechazada: un índice único disperso la
	// usa para que la misma referencia no se timbre dos veces con llaves distintas (spec 008).
	RefUnica   string     `bson:"ref_unica,omitempty"`
	Huella     string     `bson:"huella"`
	Estado     Estado     `bson:"estado"`
	LeaseHasta time.Time  `bson:"lease_hasta"`
	Historial  []Paso     `bson:"historial"`
	Serie      string     `bson:"serie,omitempty"`
	Folio      int64      `bson:"folio,omitempty"`
	XMLEnviado string     `bson:"xml_enviado,omitempty"`
	UUID       string     `bson:"uuid,omitempty"`
	Error      *ErrorInfo `bson:"error,omitempty"`
	CreatedAt  time.Time  `bson:"created_at"`
	UpdatedAt  time.Time  `bson:"updated_at"`
}

// SolicitudRepo guarda el estado de idempotencia.
type SolicitudRepo interface {
	// Crear inserta la solicitud; ErrExists si la llave ya existe y ErrReferenciaExiste si otra
	// solicitud activa tiene la misma RefUnica.
	Crear(ctx context.Context, s Solicitud) error
	Obtener(ctx context.Context, id string) (Solicitud, error)
	// PorReferencia devuelve la solicitud activa con esa RefUnica; ErrNotFound si no hay.
	PorReferencia(ctx context.Context, refUnica string) (Solicitud, error)
	// Tomar adquiere la solicitud para procesarla si no está timbrada ni rechazada y su lease
	// venció; devuelve false si otro proceso la tiene.
	Tomar(ctx context.Context, id string, now, hasta time.Time) (Solicitud, bool, error)
	// Guardar reemplaza la solicitud.
	Guardar(ctx context.Context, s Solicitud) error
}

// Relacionado es un CFDI relacionado por el comprobante.
type Relacionado struct {
	UUID         string `bson:"uuid" json:"uuid"`
	TipoRelacion string `bson:"tipo_relacion" json:"tipo_relacion"`
}

// Comprobante es un CFDI timbrado.
type Comprobante struct {
	UUID           string         `bson:"_id"`
	TenantID       string         `bson:"tenant_id"`
	RFC            string         `bson:"rfc"`
	Tipo           emisor.TipoDoc `bson:"tipo"`
	Serie          string         `bson:"serie"`
	Folio          int64          `bson:"folio"`
	ReceptorRFC    string         `bson:"receptor_rfc"`
	ReceptorNombre string         `bson:"receptor_nombre"`
	Fecha          string         `bson:"fecha"`
	FechaTimbrado  string         `bson:"fecha_timbrado"`
	Moneda         string         `bson:"moneda"`
	Total          string         `bson:"total"`
	MetodoPago     string         `bson:"metodo_pago,omitempty"`
	Relacionados   []Relacionado  `bson:"relacionados,omitempty"`
	XMLKey         string         `bson:"xml_key"`
	PDFKey         string         `bson:"pdf_key,omitempty"`
	SolicitudID    string         `bson:"solicitud_id"`
	Llave          string         `bson:"llave"`
	Referencia     string         `bson:"referencia,omitempty"`
	// Cancelacion resume la última solicitud de cancelación (spec 009); nil si nunca se pidió.
	Cancelacion *ResumenCancelacion `bson:"cancelacion,omitempty"`
	CreatedAt   time.Time           `bson:"created_at"`
}

// ComprobanteRepo guarda los comprobantes timbrados.
type ComprobanteRepo interface {
	// Guardar inserta o reemplaza por UUID (idempotente).
	Guardar(ctx context.Context, c Comprobante) error
	PorUUID(ctx context.Context, uuid string) (Comprobante, error)
	PorSerieFolio(ctx context.Context, rfc, serie string, folio int64) (Comprobante, error)
	// ActualizarPDF registra el PDF generado después.
	ActualizarPDF(ctx context.Context, uuid, key string) error
	// ActualizarCancelacion guarda el resumen de la última cancelación (spec 009).
	ActualizarCancelacion(ctx context.Context, uuid string, r ResumenCancelacion) error
}

// FolioRepo asigna folios consecutivos.
type FolioRepo interface {
	// Siguiente devuelve el siguiente folio de rfc+serie de forma atómica (empieza en 1).
	Siguiente(ctx context.Context, rfc, serie string, now time.Time) (int64, error)
}

// EmisorReader lee la configuración de un emisor.
type EmisorReader interface {
	Get(ctx context.Context, rfc string) (emisor.Emisor, error)
}

// Validador aplica las reglas fiscales (implementado por validate.Validator).
type Validador interface {
	Validate(ctx context.Context, tipo emisor.TipoDoc, c *cfdi.Comprobante) error
}

// Timbre es el resultado del PAC.
type Timbre struct {
	UUID          string
	FechaTimbrado string
	XML           []byte
}

// DuplicadoError indica que el PAC ya timbró ese customid (SW CFDI3307).
type DuplicadoError struct{ UUID string }

func (e *DuplicadoError) Error() string { return "customid ya timbrado: " + e.UUID }

// Stamper timbra con el PAC. Errores: *DuplicadoError; apperr Pac para un rechazo definitivo;
// cualquier otro error es ambiguo (no se sabe si se timbró).
type Stamper interface {
	Timbrar(ctx context.Context, customID string, xml []byte) (Timbre, error)
	// Recuperar obtiene un CFDI timbrado por UUID; false si aún no está disponible.
	Recuperar(ctx context.Context, uuid string) (Timbre, bool, error)
}

// Impresor genera la representación impresa.
type Impresor interface {
	PDF(ctx context.Context, xml []byte, tipo emisor.TipoDoc) ([]byte, error)
}

// Archivos guarda XML y PDF y da acceso temporal.
type Archivos interface {
	Guardar(ctx context.Context, key string, data []byte, contentType string) error
	Leer(ctx context.Context, key string) ([]byte, error)
	URL(ctx context.Context, key string, ttl time.Duration) (string, error)
}

// Evento es un registro de la bitácora (FR-029). Nunca contiene el comprobante completo.
type Evento struct {
	TenantID      string     `bson:"tenant_id" json:"tenant_id"`
	Ambiente      string     `bson:"ambiente" json:"ambiente"`
	Evento        string     `bson:"evento" json:"evento"`
	Estatus       string     `bson:"estatus" json:"estatus"`
	SolicitadaAt  time.Time  `bson:"solicitada_at" json:"solicitada_at"`
	TimbradaAt    *time.Time `bson:"timbrada_at,omitempty" json:"timbrada_at,omitempty"`
	RFCEmisor     string     `bson:"rfc_emisor" json:"rfc_emisor"`
	RFCReceptor   string     `bson:"rfc_receptor,omitempty" json:"rfc_receptor,omitempty"`
	Tipo          string     `bson:"tipo,omitempty" json:"tipo,omitempty"`
	Serie         string     `bson:"serie,omitempty" json:"serie,omitempty"`
	Folio         int64      `bson:"folio,omitempty" json:"folio,omitempty"`
	UUID          string     `bson:"uuid,omitempty" json:"uuid,omitempty"`
	Total         string     `bson:"total,omitempty" json:"total,omitempty"`
	Moneda        string     `bson:"moneda,omitempty" json:"moneda,omitempty"`
	Llave         string     `bson:"llave,omitempty" json:"llave,omitempty"`
	Referencia    string     `bson:"referencia,omitempty" json:"referencia,omitempty"`
	CorrelationID string     `bson:"correlation_id" json:"correlation_id"`
	LatenciaPACms int64      `bson:"latencia_pac_ms,omitempty" json:"latencia_pac_ms,omitempty"`
	Error         *ErrorInfo `bson:"error,omitempty" json:"error,omitempty"`
	// Spec 007: quién, dónde, cómo y por qué.
	TokenLast4  string  `bson:"token_last4,omitempty" json:"token_last4,omitempty"`
	Origen      *Origen `bson:"origen,omitempty" json:"origen,omitempty"`
	DuracionMs  int64   `bson:"duracion_ms" json:"duracion_ms"`
	Responsable string  `bson:"responsable,omitempty" json:"responsable,omitempty"`
	// Operacion distingue las cancelaciones (spec 009); vacía en el timbrado.
	Operacion string `bson:"operacion,omitempty" json:"operacion,omitempty"`
}

// Origen es de dónde llegó la solicitud.
type Origen struct {
	IP        string `bson:"ip,omitempty" json:"ip,omitempty"`
	UserAgent string `bson:"user_agent,omitempty" json:"user_agent,omitempty"`
}

// Eventos de la bitácora.
const (
	EvTimbrado            = "timbrado"
	EvReintento           = "reintento_idempotente"
	EvRechazoValidacion   = "rechazo_validacion"
	EvErrorPAC            = "error_pac"
	EvConflicto           = "conflicto_idempotencia"
	EvSolicitudIncompleta = "solicitud_incompleta"
	EvEmisorNoAutorizado  = "emisor_no_autorizado"
	EvPendienteResuelto   = "pendiente_resuelto"
	EvFallaPlataforma     = "falla_plataforma"
	EvEnProceso           = "en_proceso"
	// Spec 009: cancelación.
	EvCancelacionSolicitada = "cancelacion_solicitada"
	EvCancelado             = "cancelado"
	EvCancelacionRechazada  = "cancelacion_rechazada"
	EvCancelacionPendiente  = "cancelacion_pendiente"
	EstatusExito            = "exito"
	EstatusError            = "error"
	EstatusPendiente        = "pendiente"
)

// FiltroBitacora para consultar la bitácora de un tenant.
type FiltroBitacora struct {
	TenantID string
	Desde    time.Time
	Hasta    time.Time
	Emisor   string
	Estatus  string
	Evento   string
	Limit    int
	Cursor   string
}

// Uso es un renglón del conteo de uso por periodo (FR-028).
type Uso struct {
	Periodo   string `bson:"periodo" json:"periodo"`
	Emisor    string `bson:"emisor" json:"emisor"`
	Tipo      string `bson:"tipo" json:"tipo"`
	Timbrados int64  `bson:"timbrados" json:"timbrados"`
	Rechazos  int64  `bson:"rechazos" json:"rechazos"`
	// Cancelados cuenta los CFDI que el SAT confirmó como cancelados en el periodo (spec 009).
	Cancelados int64 `bson:"cancelados" json:"cancelados"`
}

// BitacoraRepo escribe y consulta la bitácora.
type BitacoraRepo interface {
	Registrar(ctx context.Context, e Evento) error
	Consultar(ctx context.Context, f FiltroBitacora) ([]Evento, string, error)
	Uso(ctx context.Context, tenantID string, desde, hasta time.Time, porDia bool) ([]Uso, error)
}
