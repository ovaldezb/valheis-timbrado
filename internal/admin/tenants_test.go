package admin

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/tenancy"
)

func (f *fixture) seedTenant() Tenant {
	f.seedEmisor()
	t, err := f.CreateTenant(ctx, actor, CreateTenantInput{ID: "acme", Name: "Acme", Emisores: []string{"eku9003173c9", "EKU9003173C9"}})
	if err != nil {
		panic(err)
	}
	return t
}

func TestCreateTenant(t *testing.T) {
	f := newFixture()
	tn := f.seedTenant()
	if !slices.Equal(tn.Emisores, []string{"EKU9003173C9"}) || !tn.Active || tn.Version != 1 {
		t.Errorf("%+v", tn)
	}
	if f.audit.last().Action != "tenant.create" {
		t.Error("auditoría")
	}
	cases := []struct {
		in   CreateTenantInput
		path string
	}{
		{CreateTenantInput{ID: "A", Name: "x"}, "id"},
		{CreateTenantInput{ID: "otro", Name: ""}, "name"},
		{CreateTenantInput{ID: "otro", Name: "x", Emisores: []string{"MAL"}}, "emisores[0]"},
		{CreateTenantInput{ID: "otro", Name: "x", Emisores: []string{"XIQB891116QE4"}}, "emisores[0]"},
	}
	for _, c := range cases {
		_, err := f.CreateTenant(ctx, actor, c.in)
		if p := fieldPaths(err); len(p) != 1 || p[0] != c.path {
			t.Errorf("%+v: %v", c.in, err)
		}
	}
	if _, err := f.CreateTenant(ctx, actor, CreateTenantInput{ID: "acme", Name: "x"}); apperr.As(err).Type != apperr.Conflict {
		t.Errorf("duplicado: %v", err)
	}
	f.emisores.Fail = errors.New("db")
	if _, err := f.CreateTenant(ctx, actor, CreateTenantInput{ID: "otro", Name: "x", Emisores: []string{"EKU9003173C9"}}); apperr.As(err).Type != apperr.Unavailable {
		t.Errorf("db: %v", err)
	}
}

func TestGetListUpdateTenant(t *testing.T) {
	f := newFixture()
	f.seedTenant()
	if _, err := f.GetTenant(ctx, "nada"); apperr.As(err).Type != apperr.NotFound {
		t.Error(err)
	}
	if items, _, err := f.ListTenants(ctx, Page{}); err != nil || len(items) != 1 {
		t.Error(err)
	}
	if _, _, err := f.ListTenants(ctx, Page{Limit: -1}); err == nil {
		t.Error("limit")
	}
	tn, err := f.UpdateTenant(ctx, actor, "acme", UpdateTenantInput{Version: ptr(int64(1)), Name: ptr("Acme SA"), Emisores: &[]string{}, Active: ptr(false)})
	if err != nil || tn.Name != "Acme SA" || len(tn.Emisores) != 0 || tn.Active || tn.Version != 2 {
		t.Errorf("%+v %v", tn, err)
	}
	if _, err := f.UpdateTenant(ctx, actor, "acme", UpdateTenantInput{Version: ptr(int64(1))}); apperr.As(err).Code != "version_conflict" {
		t.Errorf("versión: %v", err)
	}
	if _, err := f.UpdateTenant(ctx, actor, "acme", UpdateTenantInput{}); err == nil {
		t.Error("sin versión")
	}
	if _, err := f.UpdateTenant(ctx, actor, "acme", UpdateTenantInput{Version: ptr(int64(2)), Name: ptr("")}); err == nil {
		t.Error("nombre vacío")
	}
	if _, err := f.UpdateTenant(ctx, actor, "acme", UpdateTenantInput{Version: ptr(int64(2)), Emisores: &[]string{"XIQB891116QE4"}}); err == nil {
		t.Error("emisor inexistente")
	}
	if _, err := f.UpdateTenant(ctx, actor, "nada", UpdateTenantInput{Version: ptr(int64(1))}); apperr.As(err).Type != apperr.NotFound {
		t.Error(err)
	}
}

func TestIssueToken(t *testing.T) {
	f := newFixture()
	f.seedTenant()
	view, token, err := f.IssueToken(ctx, actor, "acme")
	if err != nil {
		t.Fatal(err)
	}
	if !tenancy.TokenPattern.MatchString(token) || view.Last4 != tenancy.Last4(token) || !view.Active {
		t.Errorf("%q %+v", token, view)
	}
	k := f.keys.m[tenancy.HMAC("pepper-de-prueba", token)]
	if k.TenantID != "acme" || k.APIKeyID != "key1" || f.gw.keys["key1"] != token || !slices.Equal(f.gw.attached, []string{"key1"}) {
		t.Errorf("registro: %+v gw=%v", k, f.gw.keys)
	}
	rec := f.audit.last()
	if rec.Action != "token.issue" || contains(f.logs.String(), token) {
		t.Errorf("auditoría o log con token: %+v", rec)
	}
	if b, _ := jsonString(rec.After); contains(b, token) {
		t.Error("el token no puede quedar en la auditoría")
	}
}

func TestIssueTokenCompensates(t *testing.T) {
	for name, setup := range map[string]func(*fixture){
		"attach": func(f *fixture) { f.gw.FailAttach = errors.New("x") },
		"insert": func(f *fixture) { f.keys.FailInsert = errors.New("x") },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture()
			f.seedTenant()
			setup(f)
			_, token, err := f.IssueToken(ctx, actor, "acme")
			if apperr.As(err).Code != "token_issue_failed" || token != "" || len(f.gw.keys) != 0 || len(f.keys.m) != 0 {
				t.Errorf("%v token=%q gw=%v", err, token, f.gw.keys)
			}
		})
	}
	f := newFixture()
	f.seedTenant()
	f.gw.FailAttach, f.gw.FailDelete = errors.New("x"), errors.New("y")
	f.IssueToken(ctx, actor, "acme")
	if !contains(f.logs.String(), "orphan_api_key") {
		t.Error("una API key huérfana debe quedar en el log para la alarma")
	}
}

func TestIssueTokenRejects(t *testing.T) {
	f := newFixture()
	f.seedTenant()
	if _, _, err := f.IssueToken(ctx, actor, "nada"); apperr.As(err).Type != apperr.NotFound {
		t.Error(err)
	}
	f.gw.FailCreate = errors.New("x")
	if _, _, err := f.IssueToken(ctx, actor, "acme"); apperr.As(err).Code != "gateway_unavailable" {
		t.Error(err)
	}
	f.gw.FailCreate = nil
	f.Rand = failingReader{}
	if _, _, err := f.IssueToken(ctx, actor, "acme"); apperr.As(err).Code != "token_generation" {
		t.Error(err)
	}
	f.Pepper = fixedSecret{err: errors.New("x")}
	if _, _, err := f.IssueToken(ctx, actor, "acme"); apperr.As(err).Code != "secret_unavailable" {
		t.Error(err)
	}
	f.UpdateTenant(ctx, actor, "acme", UpdateTenantInput{Version: ptr(int64(1)), Active: ptr(false)})
	if _, _, err := f.IssueToken(ctx, actor, "acme"); apperr.As(err).Code != "tenant_inactive" {
		t.Error(err)
	}
}

func TestListAndRevokeTokens(t *testing.T) {
	f := newFixture()
	f.seedTenant()
	v, _, _ := f.IssueToken(ctx, actor, "acme")
	list, err := f.ListTokens(ctx, "acme")
	if err != nil || len(list) != 1 || list[0].Last4 != v.Last4 {
		t.Fatalf("%+v %v", list, err)
	}
	if err := f.RevokeToken(ctx, actor, "acme", v.Last4); err != nil {
		t.Fatal(err)
	}
	list, _ = f.ListTokens(ctx, "acme")
	if list[0].Active || list[0].RevokedAt == nil || !f.gw.disabled["key1"] || f.audit.last().Action != "token.revoke" {
		t.Errorf("%+v", list[0])
	}
	if err := f.RevokeToken(ctx, actor, "acme", v.Last4); apperr.As(err).Type != apperr.NotFound {
		t.Errorf("ya revocado: %v", err)
	}
	if _, err := f.ListTokens(ctx, "nada"); apperr.As(err).Type != apperr.NotFound {
		t.Error(err)
	}
}

func TestRevokeTokenErrors(t *testing.T) {
	f := newFixture()
	f.seedTenant()
	f.keys.m["a"] = APIKey{Hash: "a", TenantID: "acme", Last4: "AAAA", Active: true, APIKeyID: "k1"}
	f.keys.m["b"] = APIKey{Hash: "b", TenantID: "acme", Last4: "AAAA", Active: true, APIKeyID: "k2"}
	if err := f.RevokeToken(ctx, actor, "acme", "AAAA"); apperr.As(err).Code != "ambiguous_token" {
		t.Error(err)
	}
	delete(f.keys.m, "b")
	f.gw.FailDisable = errors.New("x")
	if err := f.RevokeToken(ctx, actor, "acme", "AAAA"); apperr.As(err).Code != "gateway_unavailable" || !f.keys.m["a"].Active {
		t.Error(err)
	}
	f.gw.FailDisable = nil
	f.keys.FailRevoke = errors.New("x")
	if err := f.RevokeToken(ctx, actor, "acme", "AAAA"); apperr.As(err).Type != apperr.Unavailable {
		t.Error(err)
	}
	f.keys.FailList = errors.New("x")
	if err := f.RevokeToken(ctx, actor, "acme", "AAAA"); err == nil {
		t.Error("list")
	}
	if _, err := f.ListTokens(ctx, "acme"); err == nil {
		t.Error("list")
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("sin entropía") }

func jsonString(v any) (string, error) {
	b, err := json.Marshal(v)
	return string(b), err
}
