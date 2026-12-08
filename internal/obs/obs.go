// Package obs da logs estructurados en JSON con el mismo formato que Powertools en Python
// (service, environment, correlation_id, level, message, timestamp). Nunca registra headers.
package obs

import (
	"io"
	"log/slog"
	"strings"
)

// Service es el nombre del servicio en todos los logs.
const Service = "valheis-timbrado"

// CorrelationHeader es el header con el que el cliente propaga su id de correlación.
const CorrelationHeader = "x-correlation-id"

const maxCorrelationIDLength = 64

// NewLogger crea un logger JSON con las llaves persistentes del servicio.
func NewLogger(w io.Writer, environment string) *slog.Logger {
	h := slog.NewJSONHandler(w, &slog.HandlerOptions{
		Level: slog.LevelInfo,
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if len(groups) > 0 {
				return a
			}
			switch a.Key {
			case slog.MessageKey:
				a.Key = "message"
			case slog.TimeKey:
				a.Key = "timestamp"
			case slog.LevelKey:
				a.Key = "level"
			}
			return a
		},
	})
	return slog.New(h).With("service", Service, "environment", environment)
}

// CorrelationID devuelve el header x-correlation-id (sin distinguir mayúsculas) si mide entre 1 y
// 64 caracteres; si no, el request id de API Gateway.
func CorrelationID(headers map[string]string, requestID string) string {
	for name, value := range headers {
		if strings.EqualFold(name, CorrelationHeader) && len(value) > 0 &&
			len(value) <= maxCorrelationIDLength {
			return value
		}
	}
	return requestID
}

// Header busca un header sin distinguir mayúsculas.
func Header(headers map[string]string, name string) (string, bool) {
	for k, v := range headers {
		if strings.EqualFold(k, name) {
			return v, true
		}
	}
	return "", false
}
