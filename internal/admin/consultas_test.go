package admin

import (
	"errors"
	"testing"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
)

func TestAuditRetriesAndAlarmEvent(t *testing.T) {
	f := newFixture()
	f.audit.fails = 2
	f.seedEmisor()
	if len(f.audit.records) != 1 || contains(f.logs.String(), "audit_write_failed") {
		t.Error("dos fallas se recuperan con reintentos")
	}
	f.audit.fails = auditRetries
	f.RecordDenied(ctx, actor, "/v1/admin/emisores")
	if !contains(f.logs.String(), `"event":"audit_write_failed"`) || !contains(f.logs.String(), "auth.denied") {
		t.Errorf("log: %s", f.logs.String())
	}
}

func TestQueryAudit(t *testing.T) {
	f := newFixture()
	f.seedTenant()
	items, _, err := f.QueryAudit(ctx, AuditQuery{Resource: "tenant/acme"})
	if err != nil || len(items) != 1 || items[0].Action != "tenant.create" {
		t.Errorf("%+v %v", items, err)
	}
	from, to := time.Now(), time.Now().Add(-time.Hour)
	if _, _, err := f.QueryAudit(ctx, AuditQuery{From: &from, To: &to}); apperr.As(err).Type != apperr.Validation {
		t.Error(err)
	}
	if _, _, err := f.QueryAudit(ctx, AuditQuery{Page: Page{Limit: 201}}); err == nil {
		t.Error("limit")
	}
	if items, _, _ := f.QueryAudit(ctx, AuditQuery{Resource: "nada"}); items == nil {
		t.Error("lista vacía, no null")
	}
}

func TestSaldo(t *testing.T) {
	f := newFixture()
	f.pac.balance = Balance{Disponibles: 980, Usados: 20}
	s, err := f.Saldo(ctx)
	if err != nil || s.Disponibles != 980 || !s.ConsultadoAt.Equal(t0) {
		t.Errorf("%+v %v", s, err)
	}
	f.pac.Fail = errors.New("pac")
	if _, err := f.Saldo(ctx); err == nil {
		t.Error("pac")
	}
}
