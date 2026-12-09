package seguimiento

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/aws/aws-lambda-go/events"
)

type fake struct {
	n   int
	err error
}

func (f fake) SeguirCancelaciones(context.Context) (int, error) { return f.n, f.err }

func TestSeguimiento(t *testing.T) {
	logs := &bytes.Buffer{}
	h := Handler{Svc: fake{n: 3}, Log: slog.New(slog.NewJSONHandler(logs, nil))}
	if err := h.Handle(context.Background(), events.EventBridgeEvent{}); err != nil || !strings.Contains(logs.String(), `"revisadas":3`) {
		t.Fatal(err, logs.String())
	}
	logs.Reset()
	h.Svc = fake{n: 1, err: errors.New("mongo caído")}
	if err := h.Handle(context.Background(), events.EventBridgeEvent{}); err == nil || !strings.Contains(logs.String(), `"event":"seguimiento_failed"`) {
		t.Fatal(err, logs.String())
	}
}
