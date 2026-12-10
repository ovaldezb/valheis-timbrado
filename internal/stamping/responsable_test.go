package stamping

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/emisor"
)

func TestResponsable(t *testing.T) {
	casos := []struct {
		nombre string
		err    *ErrorInfo
		quiero string
	}{
		{"éxito", nil, ""},
		{"datos inválidos", &ErrorInfo{Origen: "validacion", Tipo: apperr.Validation, Codigo: "invalid_request"}, RespCliente},
		{"conflicto de llave", &ErrorInfo{Origen: "validacion", Tipo: apperr.Conflict, Codigo: "idempotency_conflict"}, RespCliente},
		{"en proceso", &ErrorInfo{Origen: "validacion", Tipo: apperr.Conflict, Codigo: "in_progress"}, RespCliente},
		{"rechazo del SAT vía SW", &ErrorInfo{Origen: "pac", Tipo: apperr.Pac, Codigo: "pac_error"}, RespCliente},
		{"emisor incompleto", &ErrorInfo{Origen: "validacion", Tipo: apperr.Validation, Codigo: "emisor_incompleto"}, RespConfiguracion},
		{"emisor no autorizado", &ErrorInfo{Origen: "validacion", Tipo: apperr.Authorization, Codigo: "emisor_not_authorized"}, RespConfiguracion},
		{"credenciales del PAC", &ErrorInfo{Origen: "plataforma", Tipo: apperr.Unavailable, Codigo: "pac_credentials"}, RespConfiguracion},
		{"PAC sin respuesta", &ErrorInfo{Origen: "plataforma", Tipo: apperr.Unavailable, Codigo: "pac_unavailable"}, RespPAC},
		{"PAC sin confirmar", &ErrorInfo{Origen: "pac", Tipo: apperr.Unavailable, Codigo: "pac_pending"}, RespPAC},
		{"base de datos", &ErrorInfo{Origen: "plataforma", Tipo: apperr.Unavailable, Codigo: "storage_unavailable"}, RespPlataforma},
		{"catálogos", &ErrorInfo{Origen: "plataforma", Tipo: apperr.Unavailable, Codigo: "catalog_unavailable"}, RespPlataforma},
		{"error interno", &ErrorInfo{Origen: "plataforma", Tipo: apperr.Internal, Codigo: "internal_error"}, RespPlataforma},
	}
	for _, c := range casos {
		if got := Responsable(c.err); got != c.quiero {
			t.Errorf("%s: %q, quiero %q", c.nombre, got, c.quiero)
		}
	}
}

type metricasFalsas struct{ eventos []Evento }

func (m *metricasFalsas) Evento(ev Evento) { m.eventos = append(m.eventos, ev) }

func TestRastreoDelTimbrado(t *testing.T) {
	e := nuevo(t)
	m := &metricasFalsas{}
	e.svc.Metricas = m
	in := e.entrada(t, emisor.Ingreso, "ingreso.json", "k-1")
	in.TokenLast4 = "x9Qa"
	in.Origen = &Origen{IP: "203.0.113.7", UserAgent: "erp/2.1"}
	if _, err := e.svc.Timbrar(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	ev := e.mem.Bitacora.Eventos[0]
	if ev.Evento != EvTimbrado || ev.TokenLast4 != "x9Qa" || ev.Origen.IP != "203.0.113.7" ||
		ev.Origen.UserAgent != "erp/2.1" || ev.Responsable != "" {
		t.Fatalf("evento = %+v", ev)
	}
	if len(m.eventos) != 1 || m.eventos[0].Evento != EvTimbrado {
		t.Fatalf("métricas = %+v", m.eventos)
	}
}

func TestFallaDePlataformaQuedaEnBitacora(t *testing.T) {
	e := nuevo(t)
	e.mem.Emisores.Fail = errors.New("mongo")
	in := e.entrada(t, emisor.Ingreso, "ingreso.json", "k-1")
	in.TokenLast4 = "x9Qa"
	_, err := e.svc.Timbrar(context.Background(), in)
	tipoErr(t, err, apperr.Unavailable, "storage_unavailable")
	ev := e.mem.Bitacora.Eventos[0]
	if ev.Evento != EvFallaPlataforma || ev.Estatus != EstatusError || ev.Responsable != RespPlataforma ||
		ev.TokenLast4 != "x9Qa" || ev.Error.Origen != "plataforma" {
		t.Fatalf("evento = %+v", ev)
	}
}

func TestEnProcesoQuedaEnBitacora(t *testing.T) {
	e := nuevo(t)
	in := e.entrada(t, emisor.Ingreso, "ingreso.json", "k-1")
	c, _ := decodeVector(t, in.Body)
	id := CustomID("t1", rfcPrueba, "k-1")
	e.mem.Solicitudes.M[id] = Solicitud{ID: id, Huella: huella(c), Estado: Procesando, LeaseHasta: ahora.Add(30 * time.Second),
		RFC: rfcPrueba, Tipo: emisor.Ingreso, TenantID: "t1", Llave: "k-1", Serie: "F"}
	_, err := e.svc.Timbrar(context.Background(), in)
	tipoErr(t, err, apperr.Conflict, "in_progress")
	if n := len(e.mem.Bitacora.Eventos); n != 1 || e.mem.Bitacora.Eventos[0].Evento != EvEnProceso ||
		e.mem.Bitacora.Eventos[0].Responsable != RespCliente {
		t.Fatalf("eventos = %+v", e.mem.Bitacora.Eventos)
	}
}

func TestRechazoNoSeRegistraDosVeces(t *testing.T) {
	e := nuevo(t)
	in := e.entrada(t, emisor.Ingreso, "ingreso.json", "k-1")
	in.Emisores = []string{"OTRO"}
	_, err := e.svc.Timbrar(context.Background(), in)
	tipoErr(t, err, apperr.Authorization, "emisor_not_authorized")
	if n := len(e.mem.Bitacora.Eventos); n != 1 || e.mem.Bitacora.Eventos[0].Responsable != RespConfiguracion {
		t.Fatalf("eventos = %+v", e.mem.Bitacora.Eventos)
	}
}

func TestDuracionDelEvento(t *testing.T) {
	e := nuevo(t)
	e.svc.registrar(context.Background(), Evento{TenantID: "t1", SolicitadaAt: ahora.Add(-1250 * time.Millisecond)})
	if d := e.mem.Bitacora.Eventos[0].DuracionMs; d != 1250 {
		t.Fatalf("duración = %d", d)
	}
}
