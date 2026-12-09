package obs

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestCorrelationID(t *testing.T) {
	if got := CorrelationID(map[string]string{"X-Correlation-Id": "abc"}, "req"); got != "abc" {
		t.Errorf("header: %s", got)
	}
	long := strings.Repeat("x", 65)
	if got := CorrelationID(map[string]string{"x-correlation-id": long}, "req"); got != "req" {
		t.Errorf("header largo debe ignorarse: %s", got)
	}
	if got := CorrelationID(map[string]string{"x-correlation-id": ""}, "req"); got != "req" {
		t.Errorf("header vacío debe ignorarse: %s", got)
	}
	if got := CorrelationID(nil, "req"); got != "req" {
		t.Errorf("sin headers: %s", got)
	}
}

func TestHeader(t *testing.T) {
	v, ok := Header(map[string]string{"X-Api-Key": "k"}, "x-api-key")
	if !ok || v != "k" {
		t.Error("debe encontrar sin distinguir mayúsculas")
	}
	if _, ok := Header(nil, "x"); ok {
		t.Error("no debe encontrar en nil")
	}
}

func TestLoggerFormat(t *testing.T) {
	var buf bytes.Buffer
	NewLogger(&buf, "pruebas").With("correlation_id", "c1").Info("hola", "tenant_id", "t1")
	var rec map[string]any
	if err := json.Unmarshal(buf.Bytes(), &rec); err != nil {
		t.Fatal(err)
	}
	for k, want := range map[string]string{
		"service": Service, "environment": "pruebas", "correlation_id": "c1",
		"message": "hola", "level": "INFO", "tenant_id": "t1",
	} {
		if rec[k] != want {
			t.Errorf("%s = %v, want %s", k, rec[k], want)
		}
	}
	if _, ok := rec["timestamp"]; !ok {
		t.Error("falta timestamp")
	}
}
