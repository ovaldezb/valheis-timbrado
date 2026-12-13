package admin

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/sat"
	"github.com/ovaldezb/valheis-timbrado/internal/tenancy"
)

// CreateTenantInput es el cuerpo del alta de tenant.
type CreateTenantInput struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Emisores []string `json:"emisores"`
}

// UpdateTenantInput es el cuerpo del cambio de tenant.
type UpdateTenantInput struct {
	Version  *int64    `json:"version"`
	Name     *string   `json:"name"`
	Emisores *[]string `json:"emisores"`
	Active   *bool     `json:"active"`
}

// validateEmisores normaliza la lista y verifica que cada RFC exista (FR-006).
func (s *Service) validateEmisores(ctx context.Context, rfcs []string) ([]string, error) {
	var f apperr.Fields
	out := make([]string, 0, len(rfcs))
	for i, r := range rfcs {
		r = normalizeRFC(r)
		if _, ok := sat.ValidRFC(r); !ok {
			f.Add("emisores["+itoa(i)+"]", "formato inválido", "RFC")
			continue
		}
		if !slices.Contains(out, r) {
			out = append(out, r)
		}
	}
	if err := f.Err(); err != nil {
		return nil, err
	}
	exists, err := s.Emisores.Exists(ctx, out)
	if err != nil {
		return nil, repoErr(err, "El emisor")
	}
	for i, r := range out {
		if !exists[r] {
			f.Add("emisores["+itoa(i)+"]", "el emisor "+r+" no existe", "un emisor dado de alta")
		}
	}
	slices.Sort(out)
	return out, f.Err()
}

func validName(name string) error {
	if n := runeLen(strings.TrimSpace(name)); n < 1 || n > 100 {
		return apperr.Invalid("name", "longitud inválida", "1 a 100 caracteres")
	}
	return nil
}

// CreateTenant da de alta un tenant sin tokens (US2).
func (s *Service) CreateTenant(ctx context.Context, a Actor, in CreateTenantInput) (Tenant, error) {
	if !tenancy.TenantIDPattern.MatchString(in.ID) {
		return Tenant{}, apperr.Invalid("id", "formato inválido", "3 a 40 caracteres a-z, 0-9 o guion")
	}
	if err := validName(in.Name); err != nil {
		return Tenant{}, err
	}
	emisores, err := s.validateEmisores(ctx, in.Emisores)
	if err != nil {
		return Tenant{}, err
	}
	now := s.now()
	t := Tenant{ID: in.ID, Name: strings.TrimSpace(in.Name), Emisores: emisores, Active: true,
		Version: 1, CreatedAt: now, UpdatedAt: now}
	if err := s.Tenants.Create(ctx, t); err != nil {
		return Tenant{}, repoErr(err, "El tenant "+in.ID)
	}
	s.record(ctx, a, "tenant.create", "tenant/"+t.ID, "ok", nil, t)
	return t, nil
}

// GetTenant consulta un tenant.
func (s *Service) GetTenant(ctx context.Context, id string) (Tenant, error) {
	t, err := s.Tenants.Get(ctx, id)
	return t, repoErr(err, "El tenant "+id)
}

// ListTenants lista tenants paginados.
func (s *Service) ListTenants(ctx context.Context, p Page) ([]Tenant, string, error) {
	p, err := NormalizePage(p)
	if err != nil {
		return nil, "", err
	}
	items, next, err := s.Tenants.List(ctx, p)
	return items, next, repoErr(err, "El listado")
}

// UpdateTenant cambia nombre, emisores o estado con control optimista (US2).
func (s *Service) UpdateTenant(ctx context.Context, a Actor, id string, in UpdateTenantInput) (Tenant, error) {
	if err := checkVersion(in.Version); err != nil {
		return Tenant{}, err
	}
	before, err := s.Tenants.Get(ctx, id)
	if err != nil {
		return Tenant{}, repoErr(err, "El tenant "+id)
	}
	if before.Version != *in.Version {
		return Tenant{}, repoErr(ErrVersion, "El tenant "+id)
	}
	t := before
	if in.Name != nil {
		if err := validName(*in.Name); err != nil {
			return Tenant{}, err
		}
		t.Name = strings.TrimSpace(*in.Name)
	}
	if in.Emisores != nil {
		if t.Emisores, err = s.validateEmisores(ctx, *in.Emisores); err != nil {
			return Tenant{}, err
		}
	}
	if in.Active != nil {
		t.Active = *in.Active
	}
	t.Version = before.Version + 1
	t.UpdatedAt = s.now()
	if err := s.Tenants.Update(ctx, t, before.Version); err != nil {
		return Tenant{}, repoErr(err, "El tenant "+id)
	}
	s.record(ctx, a, "tenant.update", "tenant/"+id, "ok", before, t)
	return t, nil
}

// TokenView describe un token sin su valor.
type TokenView struct {
	Last4     string  `json:"last4"`
	Active    bool    `json:"active"`
	CreatedAt string  `json:"created_at"`
	RevokedAt *string `json:"revoked_at"`
}

const timeFormat = "2006-01-02T15:04:05.000Z07:00"

func tokenView(k APIKey) TokenView {
	v := TokenView{Last4: k.Last4, Active: k.Active, CreatedAt: k.CreatedAt.UTC().Format(timeFormat)}
	if k.RevokedAt != nil {
		r := k.RevokedAt.UTC().Format(timeFormat)
		v.RevokedAt = &r
	}
	return v
}

// IssueToken emite un token para un tenant activo (FR-007, FR-013). El valor se devuelve solo
// aquí; se guarda únicamente su HMAC. Si un paso falla, se deshace la API key creada.
func (s *Service) IssueToken(ctx context.Context, a Actor, tenantID string) (TokenView, string, error) {
	t, err := s.Tenants.Get(ctx, tenantID)
	if err != nil {
		return TokenView{}, "", repoErr(err, "El tenant "+tenantID)
	}
	if !t.Active {
		return TokenView{}, "", apperr.New(apperr.Conflict, "tenant_inactive", "El tenant "+tenantID+" está desactivado")
	}
	pepper, err := s.Pepper.Value(ctx)
	if err != nil {
		return TokenView{}, "", apperr.Wrap(apperr.Unavailable, "secret_unavailable", "El secreto de tokens no está disponible", err)
	}
	token, err := tenancy.NewToken(s.Rand)
	if err != nil {
		return TokenView{}, "", apperr.Wrap(apperr.Internal, "token_generation", "No se pudo generar el token", err)
	}
	last4 := tenancy.Last4(token)
	keyID, err := s.Gateway.CreateKey(ctx, tenantID+"-"+last4, token)
	if err != nil {
		return TokenView{}, "", apperr.Wrap(apperr.Unavailable, "gateway_unavailable", "No se pudo crear la API key", err)
	}
	k := APIKey{Hash: tenancy.HMAC(pepper, token), TenantID: tenantID, Last4: last4, APIKeyID: keyID,
		Active: true, CreatedAt: s.now()}
	if err = s.Gateway.AttachToUsagePlan(ctx, keyID); err == nil {
		err = s.Keys.Insert(ctx, k)
	}
	if err != nil {
		if derr := s.Gateway.DeleteKey(ctx, keyID); derr != nil {
			s.Log.Error("no se pudo borrar la API key tras una emisión fallida", "event", "orphan_api_key",
				"api_key_id", keyID, "tenant_id", tenantID, "error", derr.Error())
		}
		return TokenView{}, "", apperr.Wrap(apperr.Unavailable, "token_issue_failed",
			"No se pudo emitir el token; no quedó ningún token a medias", err)
	}
	view := tokenView(k)
	s.record(ctx, a, "token.issue", "tenant/"+tenantID, "ok", nil, view)
	return view, token, nil
}

// MaxTokensCliente es cuántos tokens activos puede tener un tenant cuando los emite su administrador:
// alcanza para rotar sin corte y acota las API keys de la cuenta.
const MaxTokensCliente = 3

// IssueTokenCliente emite un token a petición del administrador del tenant.
func (s *Service) IssueTokenCliente(ctx context.Context, a Actor, tenantID string) (TokenView, string, error) {
	keys, err := s.Keys.ListByTenant(ctx, tenantID)
	if err != nil {
		return TokenView{}, "", repoErr(err, "El listado")
	}
	activos := 0
	for _, k := range keys {
		if k.Active {
			activos++
		}
	}
	if activos >= MaxTokensCliente {
		return TokenView{}, "", apperr.New(apperr.Conflict, "token_limit",
			"Ya tienes "+itoa(MaxTokensCliente)+" tokens activos; revoca uno antes de emitir otro")
	}
	return s.IssueToken(ctx, a, tenantID)
}

// ListTokens lista los tokens del tenant sin su valor.
func (s *Service) ListTokens(ctx context.Context, tenantID string) ([]TokenView, error) {
	if _, err := s.Tenants.Get(ctx, tenantID); err != nil {
		return nil, repoErr(err, "El tenant "+tenantID)
	}
	keys, err := s.Keys.ListByTenant(ctx, tenantID)
	if err != nil {
		return nil, repoErr(err, "El listado")
	}
	out := make([]TokenView, 0, len(keys))
	for _, k := range keys {
		out = append(out, tokenView(k))
	}
	return out, nil
}

// RevokeToken revoca el token activo del tenant con esos últimos 4 caracteres (FR-008).
// Primero deshabilita la API key (idempotente) y luego marca el registro; un reintento tras una
// falla intermedia termina el trabajo.
func (s *Service) RevokeToken(ctx context.Context, a Actor, tenantID, last4 string) error {
	keys, err := s.Keys.ListByTenant(ctx, tenantID)
	if err != nil {
		return repoErr(err, "El listado")
	}
	var match []APIKey
	for _, k := range keys {
		if k.Active && k.Last4 == last4 {
			match = append(match, k)
		}
	}
	switch len(match) {
	case 0:
		return apperr.New(apperr.NotFound, "not_found", "El tenant "+tenantID+" no tiene un token activo terminado en "+last4)
	case 1:
	default:
		return apperr.New(apperr.Conflict, "ambiguous_token",
			"Hay más de un token activo terminado en "+last4+"; revóquelos desde soporte")
	}
	k := match[0]
	if err := s.Gateway.DisableKey(ctx, k.APIKeyID); err != nil {
		return apperr.Wrap(apperr.Unavailable, "gateway_unavailable", "No se pudo deshabilitar la API key", err)
	}
	now := s.now()
	if err := s.Keys.Revoke(ctx, k.Hash, now); err != nil {
		return repoErr(err, "El token")
	}
	before := tokenView(k)
	k.Active, k.RevokedAt = false, &now
	s.record(ctx, a, "token.revoke", "tenant/"+tenantID, "ok", before, tokenView(k))
	return nil
}

func itoa(i int) string { return strconv.Itoa(i) }
