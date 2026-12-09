// Package seguimiento es la función programada que sigue las cancelaciones hasta que el SAT las
// confirma o las rechaza, y reintenta las pendientes (spec 009).
package seguimiento

import (
	"context"
	"log/slog"

	"github.com/aws/aws-lambda-go/events"
)

// Cancelaciones es lo que la función necesita del servicio de timbrado.
type Cancelaciones interface {
	SeguirCancelaciones(ctx context.Context) (int, error)
}

// Handler atiende el evento programado de EventBridge.
type Handler struct {
	Svc Cancelaciones
	Log *slog.Logger
}

// Handle revisa las cancelaciones que tocan. Un error (la base no responde) hace fallar la
// invocación para que la alarma de errores de la función avise.
func (h Handler) Handle(ctx context.Context, _ events.EventBridgeEvent) error {
	n, err := h.Svc.SeguirCancelaciones(ctx)
	if err != nil {
		h.Log.Error("no se pudo seguir las cancelaciones", "event", "seguimiento_failed", "revisadas", n, "error", err.Error())
		return err
	}
	h.Log.Info("seguimiento de cancelaciones", "event", "seguimiento", "revisadas", n)
	return nil
}
