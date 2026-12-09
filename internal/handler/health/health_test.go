package health

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-lambda-go/events"

	"github.com/ovaldezb/valheis-timbrado/internal/config"
	"github.com/ovaldezb/valheis-timbrado/internal/mongodb"
	"github.com/ovaldezb/valheis-timbrado/internal/obs"
)

var settings = config.Settings{Stage: "pruebas", Region: "us-east-1", Version: "main-abcdef1",
	Commit: strings.Repeat("a", 40)}

func run(t *testing.T, ping error) (events.APIGatewayProxyResponse, map[string]any, string) {
	t.Helper()
	var logs bytes.Buffer
	h := Handler{
		Settings: settings,
		Ping:     func(context.Context) error { return ping },
		Now:      func() time.Time { return time.Date(2026, 12, 7, 18, 0, 0, 123, time.FixedZone("x", -6*3600)) },
		Log:      obs.NewLogger(&logs, "pruebas"),
	}
	req := events.APIGatewayProxyRequest{Headers: map[string]string{"X-Correlation-Id": "c-1"}}
	req.RequestContext.RequestID = "req-1"
	resp, err := h.Handle(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(resp.Body), &body); err != nil {
		t.Fatal(err)
	}
	return resp, body, logs.String()
}

func TestHealthConnected(t *testing.T) {
	resp, body, _ := run(t, nil)
	keys := []string{}
	for k := range body {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	want := []string{"checked_at", "commit", "database", "environment", "region", "status", "version"}
	if !slices.Equal(keys, want) {
		t.Errorf("llaves = %v", keys)
	}
	if resp.StatusCode != 200 || body["status"] != "ok" || body["database"] != "connected" ||
		body["checked_at"] != "2026-12-08T00:00:00Z" || body["environment"] != "pruebas" {
		t.Errorf("%d %v", resp.StatusCode, body)
	}
	if resp.Headers["x-correlation-id"] != "c-1" || resp.Headers["Content-Type"] != "application/json" {
		t.Errorf("headers = %v", resp.Headers)
	}
}

func TestHealthNotConfigured(t *testing.T) {
	resp, body, _ := run(t, mongodb.ErrNotConfigured)
	if resp.StatusCode != 200 || body["database"] != "not_configured" || body["status"] != "ok" {
		t.Errorf("%d %v", resp.StatusCode, body)
	}
}

func TestHealthUnavailableHidesDetails(t *testing.T) {
	resp, body, logs := run(t, errors.New("server selection error: mongodb+srv://secreto"))
	if resp.StatusCode != 503 || body["status"] != "degraded" || body["database"] != "unavailable" {
		t.Errorf("%d %v", resp.StatusCode, body)
	}
	if strings.Contains(resp.Body, "secreto") {
		t.Error("el cuerpo no debe exponer el error")
	}
	if !strings.Contains(logs, "server selection error") {
		t.Error("el log debe tener el detalle")
	}
}
