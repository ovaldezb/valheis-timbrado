package metricas

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/stamping"
)

var t0 = time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)

func lineas(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, l := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("%s: %v", l, err)
		}
		out = append(out, m)
	}
	return out
}

func directivas(m map[string]any) []any {
	return m["_aws"].(map[string]any)["CloudWatchMetrics"].([]any)
}

func TestTimbradoExitoso(t *testing.T) {
	buf := &bytes.Buffer{}
	e := &EMF{W: buf, Stage: "pruebas", Now: func() time.Time { return t0 }}
	e.Evento(stamping.Evento{Evento: stamping.EvTimbrado, Estatus: stamping.EstatusExito, LatenciaPACms: 840, TenantID: "t1"})
	m := lineas(t, buf)[0]
	if m["Stage"] != "pruebas" || m["Solicitudes"] != 1.0 || m["Timbrados"] != 1.0 || m["Fallos"] != 0.0 ||
		m["LatenciaPAC"] != 840.0 || m["Responsable"] != nil {
		t.Fatalf("%v", m)
	}
	if m["_aws"].(map[string]any)["Timestamp"] != float64(t0.UnixMilli()) || len(directivas(m)) != 1 {
		t.Fatalf("%v", m["_aws"])
	}
	d := directivas(m)[0].(map[string]any)
	if d["Namespace"] != Namespace || len(d["Metrics"].([]any)) != 4 {
		t.Fatalf("%v", d)
	}
}

func TestFalloPorResponsable(t *testing.T) {
	buf := &bytes.Buffer{}
	e := &EMF{W: buf, Stage: "produccion", Now: func() time.Time { return t0 }}
	e.Evento(stamping.Evento{Evento: stamping.EvFallaPlataforma, Estatus: stamping.EstatusError, Responsable: "plataforma"})
	m := lineas(t, buf)[0]
	if m["Fallos"] != 1.0 || m["Timbrados"] != 0.0 || m["Responsable"] != "plataforma" || m["LatenciaPAC"] != nil {
		t.Fatalf("%v", m)
	}
	ds := directivas(m)
	if len(ds) != 2 {
		t.Fatalf("%v", ds)
	}
	dims := ds[1].(map[string]any)["Dimensions"].([]any)[0].([]any)
	if dims[0] != "Stage" || dims[1] != "Responsable" {
		t.Fatalf("%v", dims)
	}
	// Las primeras directivas nunca llevan LatenciaPAC sin latencia (no ensucia el p95).
	if len(ds[0].(map[string]any)["Metrics"].([]any)) != 3 {
		t.Fatalf("%v", ds[0])
	}
}

func TestReintentoNoEsTimbrado(t *testing.T) {
	buf := &bytes.Buffer{}
	e := &EMF{W: buf, Stage: "pruebas", Now: func() time.Time { return t0 }}
	e.Evento(stamping.Evento{Evento: stamping.EvReintento, Estatus: stamping.EstatusExito})
	if m := lineas(t, buf)[0]; m["Timbrados"] != 0.0 || m["Solicitudes"] != 1.0 {
		t.Fatalf("%v", m)
	}
}

func TestSaldo(t *testing.T) {
	buf := &bytes.Buffer{}
	e := &EMF{W: buf, Stage: "pruebas", Now: func() time.Time { return t0 }}
	e.Saldo(1234)
	m := lineas(t, buf)[0]
	if m["TimbresDisponibles"] != 1234.0 || directivas(m)[0].(map[string]any)["Metrics"].([]any)[0].(map[string]any)["Name"] != "TimbresDisponibles" {
		t.Fatalf("%v", m)
	}
}
