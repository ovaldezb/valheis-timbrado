// Package vigia es la función programada que lee el saldo del PAC cada hora, lo guarda para la
// conciliación y lo publica como métrica para la alarma de saldo bajo (spec 007, FR-010).
package vigia

import (
	"context"
	"log/slog"

	"github.com/aws/aws-lambda-go/events"

	"github.com/ovaldezb/valheis-timbrado/internal/admin"
)

// Saldos es lo que la función necesita del servicio de administración.
type Saldos interface {
	RegistrarSaldo(ctx context.Context) (admin.LecturaSaldo, error)
}

// Handler atiende el evento programado de EventBridge.
type Handler struct {
	Svc Saldos
	Log *slog.Logger
}

// Handle lee y guarda el saldo. Un error hace fallar la invocación: la alarma de errores de la
// función avisa si el PAC o la base no responden varias horas seguidas.
func (h Handler) Handle(ctx context.Context, _ events.EventBridgeEvent) error {
	l, err := h.Svc.RegistrarSaldo(ctx)
	if err != nil {
		h.Log.Error("no se pudo registrar el saldo del PAC", "event", "saldo_failed", "error", err.Error())
		return err
	}
	h.Log.Info("saldo del PAC", "event", "saldo", "disponibles", l.Disponibles, "usados", l.Usados, "ilimitado", l.Ilimitado)
	return nil
}
