package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"regexp"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/catalog"
)

// Límites de paginación (research R9).
const (
	DefaultLimit = 50
	MaxLimit     = 200
)

// auditRetries es el número de intentos de escribir un registro de auditoría.
const auditRetries = 3

// Service implementa los casos de uso de administración. Cada campo es un puerto; cmd/admin
// inyecta los adaptadores reales y las pruebas usan dobles en memoria.
type Service struct {
	Emisores   EmisorRepo
	Tenants    TenantRepo
	Keys       APIKeyRepo
	Plantillas PlantillaRepo
	Folios     FolioRepo
	Audit      AuditRepo
	Gateway    Gateway
	Pac        PacAdmin
	Catalog    catalog.Reader
	// Spec 007: control de operación y facturación.
	Eventos       EventosRepo
	Tarifas       TarifaRepo
	Cortes        CorteRepo
	Saldos        SaldoRepo
	SaldoMetricas SaldoMetricas // opcional
	// Spec 013: acceso al portal.
	Usuarios   UsuarioRepo
	Directorio Directorio
	Pepper     Secret
	Now        func() time.Time
	Rand       io.Reader
	Log        *slog.Logger
}

func (s *Service) now() time.Time { return s.Now().UTC().Truncate(time.Millisecond) }

// record escribe la auditoría. Su falla no cambia el resultado de la operación (research R8):
// se reintenta y, si no se logra, queda en el log con event=audit_write_failed para la alarma.
func (s *Service) record(ctx context.Context, a Actor, action, resource, result string, before, after any) {
	r := AuditRecord{At: s.now(), Actor: a.ARN, Action: action, Resource: resource, Result: result,
		Before: before, After: after, CorrelationID: a.CorrelationID}
	var err error
	for range auditRetries {
		if err = s.Audit.Insert(ctx, r); err == nil {
			return
		}
	}
	s.Log.Error("no se pudo escribir la auditoría", "event", "audit_write_failed", "error", err.Error(),
		"actor", r.Actor, "action", r.Action, "resource", r.Resource, "result", r.Result,
		"before", r.Before, "after", r.After, "correlation_id", r.CorrelationID)
}

// RecordDenied registra un intento de acceso rechazado por el código (FR-022).
func (s *Service) RecordDenied(ctx context.Context, a Actor, resource string) {
	s.record(ctx, a, "auth.denied", resource, "denied", nil, nil)
}

// repoErr traduce errores de repositorio a errores de dominio.
func repoErr(err error, what string) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrNotFound):
		return apperr.New(apperr.NotFound, "not_found", what+" no existe")
	case errors.Is(err, ErrExists):
		return apperr.New(apperr.Conflict, "already_exists", what+" ya existe")
	case errors.Is(err, ErrVersion):
		return apperr.New(apperr.Conflict, "version_conflict",
			what+" cambió desde que se leyó; vuelva a consultarlo y reintente con la versión actual")
	}
	var e *apperr.Error
	if errors.As(err, &e) {
		return e
	}
	return apperr.Wrap(apperr.Unavailable, "storage_unavailable", "El almacenamiento no está disponible", err)
}

// NormalizePage valida el límite y aplica el valor por omisión.
func NormalizePage(p Page) (Page, error) {
	if p.Limit == 0 {
		p.Limit = DefaultLimit
	}
	if p.Limit < 1 || p.Limit > MaxLimit {
		return p, apperr.Invalid("limit", "fuera de rango", "1 a 200")
	}
	return p, nil
}

func checkVersion(v *int64) error {
	if v == nil {
		return apperr.Invalid("version", "obligatorio", "la versión actual del recurso")
	}
	return nil
}

// Opt distingue en un PATCH un campo ausente (Set=false) de uno enviado como null (Value=nil).
type Opt[T any] struct {
	Set   bool
	Value *T
}

// UnmarshalJSON implementa json.Unmarshaler (también se llama para null).
func (o *Opt[T]) UnmarshalJSON(b []byte) error {
	o.Set = true
	if bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
		o.Value = nil
		return nil
	}
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	o.Value = &v
	return nil
}

var seriePattern = regexp.MustCompile(`^[A-Za-z0-9]{1,25}$`)

func runeLen(s string) int { return len([]rune(s)) }
