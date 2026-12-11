package vigia

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/aws/aws-lambda-go/events"

	"github.com/ovaldezb/valheis-timbrado/internal/admin"
)

type fake struct {
	l   admin.LecturaSaldo
	err error
}

func (f fake) RegistrarSaldo(context.Context) (admin.LecturaSaldo, error) { return f.l, f.err }

func TestVigia(t *testing.T) {
	logs := &bytes.Buffer{}
	h := Handler{Svc: fake{l: admin.LecturaSaldo{Disponibles: 420, Usados: 80}}, Log: slog.New(slog.NewJSONHandler(logs, nil))}
	if err := h.Handle(context.Background(), events.EventBridgeEvent{}); err != nil || !strings.Contains(logs.String(), `"disponibles":420`) {
		t.Fatal(err, logs.String())
	}
	logs.Reset()
	h.Svc = fake{err: errors.New("pac caído")}
	if err := h.Handle(context.Background(), events.EventBridgeEvent{}); err == nil || !strings.Contains(logs.String(), `"event":"saldo_failed"`) {
		t.Fatal(err, logs.String())
	}
}
