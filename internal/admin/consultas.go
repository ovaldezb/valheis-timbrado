package admin

import (
	"context"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
)

// QueryAudit consulta la auditoría con filtros, del más reciente al más antiguo (US6).
func (s *Service) QueryAudit(ctx context.Context, q AuditQuery) ([]AuditRecord, string, error) {
	p, err := NormalizePage(q.Page)
	if err != nil {
		return nil, "", err
	}
	q.Page = p
	if q.From != nil && q.To != nil && q.From.After(*q.To) {
		return nil, "", apperr.Invalid("from", "posterior a 'to'", "from ≤ to")
	}
	items, next, err := s.Audit.Query(ctx, q)
	if items == nil {
		items = []AuditRecord{}
	}
	return items, next, repoErr(err, "La auditoría")
}

// SaldoView es el saldo del PAC con la hora de la consulta.
type SaldoView struct {
	Balance
	ConsultadoAt time.Time `json:"consultado_at"`
}

// Saldo consulta los timbres disponibles en la cuenta del PAC (US7).
func (s *Service) Saldo(ctx context.Context) (SaldoView, error) {
	b, err := s.Pac.Balance(ctx)
	if err != nil {
		return SaldoView{}, err
	}
	return SaldoView{Balance: b, ConsultadoAt: s.now()}, nil
}
