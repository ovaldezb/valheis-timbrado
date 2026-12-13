// Package admin contiene los casos de uso de la API de administración (spec 003). No conoce AWS,
// MongoDB ni el PAC: depende de las interfaces de este archivo, que se inyectan en cmd/admin.
package admin

import (
	"context"
	"errors"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/emisor"
	"github.com/ovaldezb/valheis-timbrado/internal/money"
)

// Errores que devuelven los repositorios; el servicio los traduce a errores de dominio.
var (
	ErrNotFound      = errors.New("no encontrado")
	ErrExists        = errors.New("ya existe")
	ErrVersion       = errors.New("versión desactualizada")
	ErrFolioAsignado = errors.New("la serie ya tiene folios asignados")
)

// Page es un listado paginado por _id.
type Page struct {
	Limit  int
	Cursor string
}

// EmisorFilter filtra el listado de emisores.
type EmisorFilter struct {
	Active *bool
	// RFCs acota el listado; nil = todos, vacío = ninguno.
	RFCs []string
}

// EmisorRepo persiste emisores.
type EmisorRepo interface {
	Create(ctx context.Context, e emisor.Emisor) error
	Get(ctx context.Context, rfc string) (emisor.Emisor, error)
	List(ctx context.Context, f EmisorFilter, p Page) ([]emisor.Emisor, string, error)
	// Update reemplaza el documento si su versión guardada es expected; la nueva versión es
	// e.Version (expected + 1).
	Update(ctx context.Context, e emisor.Emisor, expected int64) error
	// Exists indica cuáles RFC existen.
	Exists(ctx context.Context, rfcs []string) (map[string]bool, error)
}

// Tenant es un tenant con sus datos de administración.
type Tenant struct {
	ID        string    `json:"id" bson:"_id"`
	Name      string    `json:"name" bson:"name"`
	Emisores  []string  `json:"emisores" bson:"emisores"`
	Active    bool      `json:"active" bson:"active"`
	Version   int64     `json:"version" bson:"version"`
	CreatedAt time.Time `json:"created_at" bson:"created_at"`
	UpdatedAt time.Time `json:"updated_at" bson:"updated_at"`
}

// TenantRepo persiste tenants.
type TenantRepo interface {
	Create(ctx context.Context, t Tenant) error
	Get(ctx context.Context, id string) (Tenant, error)
	List(ctx context.Context, p Page) ([]Tenant, string, error)
	Update(ctx context.Context, t Tenant, expected int64) error
	// WithEmisor lista los tenants que tienen autorizado el RFC.
	WithEmisor(ctx context.Context, rfc string) ([]string, error)
}

// APIKey es el registro de un token. Nunca contiene el token.
type APIKey struct {
	Hash      string     `bson:"_id"`
	TenantID  string     `bson:"tenant_id"`
	Last4     string     `bson:"last4"`
	APIKeyID  string     `bson:"api_key_id"`
	Active    bool       `bson:"active"`
	CreatedAt time.Time  `bson:"created_at"`
	RevokedAt *time.Time `bson:"revoked_at,omitempty"`
}

// APIKeyRepo persiste los registros de tokens.
type APIKeyRepo interface {
	Insert(ctx context.Context, k APIKey) error
	ListByTenant(ctx context.Context, tenantID string) ([]APIKey, error)
	Revoke(ctx context.Context, hash string, at time.Time) error
}

// Impuesto de una plantilla de concepto.
type Impuesto struct {
	Tipo       string         `json:"tipo" bson:"tipo"` // traslado | retencion
	Impuesto   string         `json:"impuesto" bson:"impuesto"`
	TipoFactor string         `json:"tipo_factor" bson:"tipo_factor"`
	TasaOCuota *money.Decimal `json:"tasa_o_cuota" bson:"tasa_o_cuota"`
}

// Plantilla de concepto de un emisor.
type Plantilla struct {
	RFC           string     `json:"rfc" bson:"rfc"`
	Clave         string     `json:"clave" bson:"clave"`
	ClaveProdServ string     `json:"clave_prod_serv" bson:"clave_prod_serv"`
	ClaveUnidad   string     `json:"clave_unidad" bson:"clave_unidad"`
	Unidad        *string    `json:"unidad" bson:"unidad"`
	Descripcion   string     `json:"descripcion" bson:"descripcion"`
	ObjetoImp     string     `json:"objeto_imp" bson:"objeto_imp"`
	Impuestos     []Impuesto `json:"impuestos" bson:"impuestos"`
	Active        bool       `json:"active" bson:"active"`
	Version       int64      `json:"version" bson:"version"`
	CreatedAt     time.Time  `json:"created_at" bson:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at" bson:"updated_at"`
}

// PlantillaRepo persiste plantillas.
type PlantillaRepo interface {
	Create(ctx context.Context, p Plantilla) error
	Get(ctx context.Context, rfc, clave string) (Plantilla, error)
	List(ctx context.Context, rfc string) ([]Plantilla, error)
	Update(ctx context.Context, p Plantilla, expected int64) error
}

// Folio es el contador de una serie.
type Folio struct {
	RFC       string     `json:"-" bson:"rfc"`
	Serie     string     `json:"serie" bson:"serie"`
	Siguiente int64      `json:"siguiente" bson:"siguiente"`
	Asignados int64      `json:"asignados" bson:"asignados"`
	UltimoUso *time.Time `json:"ultimo_uso" bson:"ultimo_uso"`
}

// FolioRepo lee y ajusta contadores de folio.
type FolioRepo interface {
	List(ctx context.Context, rfc string) ([]Folio, error)
	// SetInicial fija `siguiente` solo si la serie no tiene folios asignados (ErrFolioAsignado).
	SetInicial(ctx context.Context, rfc, serie string, folio int64) (Folio, error)
}

// AuditRecord es un registro inmutable de auditoría.
type AuditRecord struct {
	ID            string    `json:"id" bson:"-"`
	At            time.Time `json:"at" bson:"at"`
	Actor         string    `json:"actor" bson:"actor"`
	Action        string    `json:"action" bson:"action"`
	Resource      string    `json:"resource" bson:"resource"`
	Result        string    `json:"result" bson:"result"`
	Before        any       `json:"before" bson:"before"`
	After         any       `json:"after" bson:"after"`
	CorrelationID string    `json:"correlation_id" bson:"correlation_id"`
}

// AuditQuery filtra la auditoría.
type AuditQuery struct {
	Resource, Actor, Action string
	From, To                *time.Time
	Page
}

// AuditRepo inserta y consulta la auditoría. Solo inserción: nunca modifica ni borra.
type AuditRepo interface {
	Insert(ctx context.Context, r AuditRecord) error
	Query(ctx context.Context, q AuditQuery) ([]AuditRecord, string, error)
}

// Gateway administra las API keys de API Gateway del stage.
type Gateway interface {
	CreateKey(ctx context.Context, name, value string) (id string, err error)
	AttachToUsagePlan(ctx context.Context, keyID string) error
	DeleteKey(ctx context.Context, keyID string) error
	DisableKey(ctx context.Context, keyID string) error
}

// PacCert es un certificado registrado en la cuenta del PAC.
type PacCert struct {
	Numero      string    `json:"numero"`
	RFC         string    `json:"-"`
	ValidoDesde time.Time `json:"valido_desde"`
	ValidoHasta time.Time `json:"valido_hasta"`
	Activo      bool      `json:"activo"`
}

// Balance es el saldo de timbres de la cuenta del PAC.
type Balance struct {
	Disponibles int64 `json:"timbres_disponibles"`
	Usados      int64 `json:"timbres_usados"`
	Ilimitado   bool  `json:"ilimitado"`
}

// PacAdmin son las operaciones administrativas del PAC.
type PacAdmin interface {
	UploadCSD(ctx context.Context, cer, key []byte, password string) error
	ListCSD(ctx context.Context, rfc string) ([]PacCert, error)
	DisableCSD(ctx context.Context, numero string) error
	Balance(ctx context.Context) (Balance, error)
}

// Secret entrega un secreto (el pepper de los tokens).
type Secret interface {
	Value(ctx context.Context) (string, error)
}

// Actor es quien hace la operación.
type Actor struct {
	ARN           string
	CorrelationID string
}
