package tenancy

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// ErrNotFound lo devuelve un Store cuando el documento no existe.
var ErrNotFound = errors.New("no encontrado")

// ErrUnavailable indica que la base de datos o el pepper no están disponibles. El autorizador
// falla cerrado ante este error, sin responder Deny (API Gateway lo cachearía).
var ErrUnavailable = errors.New("registro de tenants no disponible")

// Tenant es un cliente de la plataforma.
type Tenant struct {
	ID       string
	Name     string
	Emisores []string
	Active   bool
}

// APIKey es el registro de un token; nunca contiene el token.
type APIKey struct {
	Hash     string
	TenantID string
	Last4    string
	Active   bool
}

// Store lee las colecciones tenants y api_keys. Devuelve ErrNotFound si no existe el documento.
type Store interface {
	APIKeyByHash(ctx context.Context, hash string) (APIKey, error)
	TenantByID(ctx context.Context, id string) (Tenant, error)
}

// PepperSource entrega el pepper vigente.
type PepperSource interface {
	Value(ctx context.Context) (string, error)
}

type cached struct {
	tenant  Tenant
	expires time.Time
}

// Registry resuelve token → tenant. Solo guarda en memoria los resultados válidos.
type Registry struct {
	store    Store
	pepper   PepperSource
	entryTTL time.Duration
	clock    func() time.Time

	mu    sync.Mutex
	cache map[string]cached
}

// NewRegistry crea el registro. clock puede ser nil (time.Now).
func NewRegistry(store Store, pepper PepperSource, entryTTL time.Duration, clock func() time.Time) *Registry {
	if clock == nil {
		clock = time.Now
	}
	return &Registry{store: store, pepper: pepper, entryTTL: entryTTL, clock: clock,
		cache: map[string]cached{}}
}

// Lookup devuelve el tenant del token y true; false si el token no existe, está revocado o su
// tenant está inactivo; ErrUnavailable si no se pudo decidir.
func (r *Registry) Lookup(ctx context.Context, token string) (Tenant, bool, error) {
	if !TokenPattern.MatchString(token) {
		return Tenant{}, false, nil
	}
	pepper, err := r.pepper.Value(ctx)
	if err != nil {
		return Tenant{}, false, fmt.Errorf("%w: pepper: %v", ErrUnavailable, err)
	}
	hash := HMAC(pepper, token)
	now := r.clock()

	r.mu.Lock()
	if c, ok := r.cache[hash]; ok && now.Before(c.expires) {
		r.mu.Unlock()
		return c.tenant, true, nil
	}
	r.mu.Unlock()

	key, err := r.store.APIKeyByHash(ctx, hash)
	if errors.Is(err, ErrNotFound) {
		return Tenant{}, false, nil
	}
	if err != nil {
		return Tenant{}, false, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if !key.Active {
		return Tenant{}, false, nil
	}
	tenant, err := r.store.TenantByID(ctx, key.TenantID)
	if errors.Is(err, ErrNotFound) {
		return Tenant{}, false, nil
	}
	if err != nil {
		return Tenant{}, false, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if !tenant.Active {
		return Tenant{}, false, nil
	}
	r.mu.Lock()
	r.cache[hash] = cached{tenant: tenant, expires: now.Add(r.entryTTL)}
	r.mu.Unlock()
	return tenant, true, nil
}
