// Package metricas publica métricas de CloudWatch con el formato EMF (Embedded Metric Format):
// una línea JSON en stdout que CloudWatch Logs convierte en métricas, sin llamadas a la API ni
// permisos extra (spec 007, FR-004).
package metricas

import (
	"encoding/json"
	"io"
	"sync"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/stamping"
)

// Namespace de las métricas de la plataforma.
const Namespace = "ValheisTimbrado"

type metrica struct {
	Name string `json:"Name"`
	Unit string `json:"Unit"`
}

type directiva struct {
	Namespace  string     `json:"Namespace"`
	Dimensions [][]string `json:"Dimensions"`
	Metrics    []metrica  `json:"Metrics"`
}

// EMF escribe las métricas en W (os.Stdout en la Lambda).
type EMF struct {
	W     io.Writer
	Stage string
	Now   func() time.Time
	mu    sync.Mutex
}

var _ stamping.Metricas = (*EMF)(nil)

func (m *EMF) emitir(dirs []directiva, valores map[string]any) {
	valores["_aws"] = map[string]any{"Timestamp": m.Now().UnixMilli(), "CloudWatchMetrics": dirs}
	valores["Stage"] = m.Stage
	b, err := json.Marshal(valores)
	if err != nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	_, _ = m.W.Write(append(b, '\n'))
}

// Evento publica Solicitudes, Timbrados, Fallos y LatenciaPAC por Stage, y Fallos por
// Stage+Responsable cuando el evento es un fallo.
func (m *EMF) Evento(ev stamping.Evento) {
	timbrado := ev.Estatus == stamping.EstatusExito &&
		(ev.Evento == stamping.EvTimbrado || ev.Evento == stamping.EvPendienteResuelto)
	fallo := ev.Responsable != ""
	metricas := []metrica{{"Solicitudes", "Count"}, {"Timbrados", "Count"}, {"Fallos", "Count"}}
	valores := map[string]any{
		"Solicitudes": 1, "Timbrados": uno(timbrado), "Fallos": uno(fallo),
		"evento": ev.Evento, "tenant_id": ev.TenantID, "correlation_id": ev.CorrelationID,
	}
	if ev.LatenciaPACms > 0 {
		metricas = append(metricas, metrica{"LatenciaPAC", "Milliseconds"})
		valores["LatenciaPAC"] = ev.LatenciaPACms
	}
	dirs := []directiva{{Namespace: Namespace, Dimensions: [][]string{{"Stage"}}, Metrics: metricas}}
	if fallo {
		valores["Responsable"] = ev.Responsable
		dirs = append(dirs, directiva{Namespace: Namespace, Dimensions: [][]string{{"Stage", "Responsable"}},
			Metrics: []metrica{{"Fallos", "Count"}}})
	}
	m.emitir(dirs, valores)
}

// Saldo publica los timbres disponibles en la cuenta del PAC.
func (m *EMF) Saldo(disponibles int64) {
	m.emitir([]directiva{{Namespace: Namespace, Dimensions: [][]string{{"Stage"}},
		Metrics: []metrica{{"TimbresDisponibles", "Count"}}}}, map[string]any{"TimbresDisponibles": disponibles})
}

func uno(b bool) int {
	if b {
		return 1
	}
	return 0
}
