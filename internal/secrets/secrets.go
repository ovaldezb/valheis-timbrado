// Package secrets lee secretos de AWS Secrets Manager con una caché en memoria por tiempo.
package secrets

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
)

// ErrUnavailable indica que el secreto no se pudo leer (no existe, sin permisos o vacío).
var ErrUnavailable = errors.New("secreto no disponible")

// API es la parte de Secrets Manager que se usa; permite dobles en pruebas.
type API interface {
	GetSecretValue(ctx context.Context, in *secretsmanager.GetSecretValueInput,
		opts ...func(*secretsmanager.Options)) (*secretsmanager.GetSecretValueOutput, error)
}

// Cached guarda el valor de un secreto durante TTL. Es seguro para uso concurrente.
type Cached struct {
	api   API
	id    string
	ttl   time.Duration
	clock func() time.Time

	mu      sync.Mutex
	value   string
	expires time.Time
}

// NewCached crea la caché de un secreto. clock puede ser nil (time.Now).
func NewCached(api API, id string, ttl time.Duration, clock func() time.Time) *Cached {
	if clock == nil {
		clock = time.Now
	}
	return &Cached{api: api, id: id, ttl: ttl, clock: clock}
}

// Value devuelve el secreto, leyéndolo de Secrets Manager si la caché expiró. Nunca incluye el
// valor en el error.
func (c *Cached) Value(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.clock()
	if c.value != "" && now.Before(c.expires) {
		return c.value, nil
	}
	out, err := c.api.GetSecretValue(ctx, &secretsmanager.GetSecretValueInput{SecretId: aws.String(c.id)})
	if err != nil {
		return "", fmt.Errorf("%w: %s: %v", ErrUnavailable, c.id, err)
	}
	v := aws.ToString(out.SecretString)
	if v == "" {
		return "", fmt.Errorf("%w: %s está vacío", ErrUnavailable, c.id)
	}
	c.value, c.expires = v, now.Add(c.ttl)
	return v, nil
}
