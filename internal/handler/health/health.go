// Package health implementa GET /v1/health (contrato specs/001-infra-cicd/contracts/health.openapi.yaml).
package health

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/aws/aws-lambda-go/events"

	"github.com/ovaldezb/valheis-timbrado/internal/config"
	"github.com/ovaldezb/valheis-timbrado/internal/mongodb"
	"github.com/ovaldezb/valheis-timbrado/internal/obs"
)

// PingTimeout es el máximo que espera el health a la base de datos.
const PingTimeout = 2 * time.Second

// Body es el esquema Health del contrato.
type Body struct {
	Status      string `json:"status"`
	Environment string `json:"environment"`
	Region      string `json:"region"`
	Version     string `json:"version"`
	Commit      string `json:"commit"`
	Database    string `json:"database"`
	CheckedAt   string `json:"checked_at"`
}

// Handler responde el estado del ambiente. Ping devuelve mongodb.ErrNotConfigured si el
// ambiente aún no tiene base de datos.
type Handler struct {
	Settings config.Settings
	Ping     func(ctx context.Context) error
	Now      func() time.Time
	Log      *slog.Logger
}

// Handle atiende el evento de API Gateway.
func (h Handler) Handle(ctx context.Context, req events.APIGatewayProxyRequest) (events.APIGatewayProxyResponse, error) {
	cid := obs.CorrelationID(req.Headers, req.RequestContext.RequestID)
	log := h.Log.With("correlation_id", cid)

	status, code, database := "ok", http.StatusOK, "connected"
	pctx, cancel := context.WithTimeout(ctx, PingTimeout)
	defer cancel()
	switch err := h.Ping(pctx); {
	case err == nil:
	case errors.Is(err, mongodb.ErrNotConfigured):
		database = "not_configured"
	default:
		// El detalle solo va al log: el cuerpo no expone trazas ni la URI.
		log.Error("la base de datos no responde", "error", err.Error())
		status, code, database = "degraded", http.StatusServiceUnavailable, "unavailable"
	}
	body, _ := json.Marshal(Body{
		Status:      status,
		Environment: h.Settings.Stage,
		Region:      h.Settings.Region,
		Version:     h.Settings.Version,
		Commit:      h.Settings.Commit,
		Database:    database,
		CheckedAt:   h.Now().UTC().Format("2006-01-02T15:04:05Z"),
	})
	log.Info("health", "status", status, "database", database)
	return events.APIGatewayProxyResponse{
		StatusCode: code,
		Headers:    map[string]string{"Content-Type": "application/json", obs.CorrelationHeader: cid},
		Body:       string(body),
	}, nil
}
