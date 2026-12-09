// Package migrate aplica los índices versionados (specs/001-infra-cicd/contracts/migrate.md).
package migrate

import (
	"context"
	"errors"
	"log/slog"

	"github.com/ovaldezb/valheis-timbrado/internal/mongodb"
)

// Error es el detalle de un status "error".
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Result es la salida del contrato.
type Result struct {
	Status         string   `json:"status"`
	Environment    string   `json:"environment"`
	Database       string   `json:"database,omitempty"`
	IndexesApplied []string `json:"indexes_applied,omitempty"`
	Error          *Error   `json:"error,omitempty"`
}

// Handler aplica los índices. Apply devuelve mongodb.ErrNotConfigured si falta la URI.
type Handler struct {
	Environment string
	Database    string
	Apply       func(ctx context.Context) ([]string, error)
	Log         *slog.Logger
}

// Handle ignora el evento.
func (h Handler) Handle(ctx context.Context, _ any) (Result, error) {
	applied, err := h.Apply(ctx)
	var conflict *mongodb.IndexConflictError
	switch {
	case errors.Is(err, mongodb.ErrNotConfigured):
		h.Log.Warn("migrate omitido: MongoDB no configurado")
		return Result{Status: "skipped", Environment: h.Environment}, nil
	case errors.As(err, &conflict):
		h.Log.Error("conflicto de índice", "index", conflict.Name)
		return Result{Status: "error", Environment: h.Environment, Database: h.Database,
			Error: &Error{Code: "index_conflict", Message: conflict.Error()}}, nil
	case err != nil:
		return Result{}, err
	}
	h.Log.Info("índices aplicados", "indexes", applied)
	return Result{Status: "ok", Environment: h.Environment, Database: h.Database, IndexesApplied: applied}, nil
}
