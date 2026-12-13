package stamping

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/emisor"
)

var ctx = context.Background()

// timbradoConSello deja timbrado un CFDI de ingreso, con sello en el XML guardado (el FakePAC no sella), y
// limpia la bitácora.
func timbradoConSello(t *testing.T, e *entorno) Comprobante {
	t.Helper()
	r, err := e.svc.Timbrar(ctx, e.entrada(t, emisor.Ingreso, "ingreso.json", "k-timbre"))
	if err != nil {
		t.Fatalf("%+v", apperr.As(err))
	}
	comp := e.mem.Comprobantes.M[r.UUID]
	comp.XML = bytes.Replace(comp.XML, []byte(`Sello=""`), []byte(`Sello="AAAAselloFINAL123"`), 1)
	e.mem.Comprobantes.M[r.UUID] = comp
	e.mem.Bitacora.Eventos = nil
	return comp
}

func (e *entorno) cancelacion(uuid, llave, body string) EntradaCancelacion {
	return EntradaCancelacion{TenantID: "t1", Emisores: []string{rfcPrueba}, UUID: strings.ToLower(uuid), Llave: llave,
		Body: []byte(body), CorrelationID: "corr-c", TokenLast4: "abcd"}
}

func estatus(estado, cancelable, proceso string) EstatusFake {
	return EstatusFake{St: EstatusSAT{CodigoEstatus: "S - Comprobante obtenido satisfactoriamente.", Estado: estado,
		EsCancelable: cancelable, EstatusCancelacion: proceso}}
}

const motivo02 = `{"motivo":"02"}`

func TestCancelarSinAceptacion(t *testing.T) {
	e := nuevo(t)
	comp := timbradoConSello(t, e)
	e.mem.Cancelador.Estatus = []EstatusFake{
		estatus(SATVigente, "Cancelable sin aceptación", ""),
		estatus(SATCancelado, "Cancelable sin aceptación", "Cancelado sin aceptación"),
	}
	r, err := e.svc.Cancelar(ctx, e.cancelacion(comp.UUID, "c-1", motivo02))
	if err != nil {
		t.Fatalf("%+v", apperr.As(err))
	}
	if r.Estado != CancCancelada || r.CodigoSAT != "201" || r.CanceladaAt == nil || !strings.Contains(r.Acuse, "<EstatusUUID>201") ||
		r.Motivo != "02" || r.Llave != "c-1" || r.UUID != comp.UUID || r.Reintento {
		t.Fatalf("resultado = %+v", r)
	}
	if got := e.mem.Cancelador.Cancelaciones; len(got) != 1 || got[0] != rfcPrueba+"/"+comp.UUID+"/02/" {
		t.Fatalf("llamadas = %v", got)
	}
	q := e.mem.Cancelador.Consultas[0]
	if q.Sello8 != "FINAL123" || q.RFCReceptor != "URE180429TM6" || q.Total != comp.Total || q.UUID != comp.UUID {
		t.Fatalf("consulta = %+v", q)
	}
	c := e.mem.Cancelaciones.Unica()
	if c.ID != IDCancelacion("t1", rfcPrueba, "c-1") || c.Activa != comp.UUID || c.ProximaConsulta != nil ||
		c.Acuse != r.Acuse {
		t.Fatalf("cancelación = %+v", c)
	}
	if rc := e.mem.Comprobantes.M[comp.UUID].Cancelacion; rc == nil || rc.Estado != CancCancelada || rc.Acuse != c.Acuse {
		t.Fatalf("resumen = %+v", rc)
	}
	ev := e.mem.Bitacora.Eventos
	if len(ev) != 1 || ev[0].Evento != EvCancelado || ev[0].Operacion != OperacionCancelacion || ev[0].Tipo != "ingreso" ||
		ev[0].UUID != comp.UUID || ev[0].TokenLast4 != "abcd" || ev[0].RFCReceptor != "URE180429TM6" {
		t.Fatalf("bitácora = %+v", ev)
	}
	// La consulta del comprobante trae la cancelación con su acuse.
	res, err := e.svc.PorUUID(ctx, Acceso{TenantID: "t1", Emisores: []string{rfcPrueba}}, comp.UUID)
	if err != nil || res.Cancelacion == nil || res.Cancelacion.Estado != CancCancelada || res.Cancelacion.Acuse != r.Acuse {
		t.Fatalf("consulta = %+v %v", res.Cancelacion, err)
	}
	// Reintento con la misma llave: el mismo resultado, sin llamar al PAC.
	r2, err := e.svc.Cancelar(ctx, e.cancelacion(comp.UUID, "c-1", motivo02))
	if err != nil || !r2.Reintento || r2.Estado != CancCancelada || len(e.mem.Cancelador.Cancelaciones) != 1 {
		t.Fatalf("reintento = %+v %v", r2, err)
	}
	// Otra llave: el CFDI ya está cancelado.
	_, err = e.svc.Cancelar(ctx, e.cancelacion(comp.UUID, "c-2", motivo02))
	tipoErr(t, err, apperr.Conflict, "ya_cancelado")
}

func TestCancelarConAceptacionYSeguimiento(t *testing.T) {
	e := nuevo(t)
	comp := timbradoConSello(t, e)
	e.mem.Cancelador.Estatus = []EstatusFake{
		estatus(SATVigente, "Cancelable con aceptación", ""),
		estatus(SATVigente, "Cancelable con aceptación", SATEnProceso),
	}
	r, err := e.svc.Cancelar(ctx, e.cancelacion(comp.UUID, "c-1", motivo02))
	if err != nil || r.Estado != CancEnProceso || r.CanceladaAt != nil || r.EstatusSAT.EstatusCancelacion != SATEnProceso {
		t.Fatalf("%+v %v", r, err)
	}
	if ev := e.mem.Bitacora.Ev(); strings.Join(ev, ",") != "cancelacion_solicitada/exito" {
		t.Fatalf("bitácora = %v", ev)
	}
	// Aún no toca revisarla.
	if n, err := e.svc.SeguirCancelaciones(ctx); err != nil || n != 0 {
		t.Fatalf("n = %d %v", n, err)
	}
	e.clk.avanzar(11 * time.Minute)
	e.mem.Cancelador.Estatus = []EstatusFake{estatus(SATVigente, "Cancelable con aceptación", SATEnProceso)}
	if n, err := e.svc.SeguirCancelaciones(ctx); err != nil || n != 1 {
		t.Fatalf("n = %d %v", n, err)
	}
	c := e.mem.Cancelaciones.Unica()
	if c.Estado != CancEnProceso || c.Consultas != 1 || !c.ProximaConsulta.Equal(e.clk.t.Add(15*time.Minute)) {
		t.Fatalf("reprogramada = %+v", c)
	}
	e.clk.avanzar(16 * time.Minute)
	e.mem.Cancelador.Estatus = []EstatusFake{estatus(SATCancelado, "Cancelable con aceptación", "Cancelado con aceptación")}
	if n, err := e.svc.SeguirCancelaciones(ctx); err != nil || n != 1 {
		t.Fatalf("n = %d %v", n, err)
	}
	c = e.mem.Cancelaciones.Unica()
	if c.Estado != CancCancelada || c.CanceladaAt == nil || c.ProximaConsulta != nil {
		t.Fatalf("cancelada = %+v", c)
	}
	if len(e.mem.Cancelador.Cancelaciones) != 1 {
		t.Fatal("el seguimiento no debe reenviar una cancelación en proceso")
	}
	ev := e.mem.Bitacora.Eventos[len(e.mem.Bitacora.Eventos)-1]
	if ev.Evento != EvCancelado || ev.CorrelationID != "corr-c" || ev.Operacion != OperacionCancelacion {
		t.Fatalf("evento = %+v", ev)
	}
}

func TestRechazoDelReceptorLiberaElCFDI(t *testing.T) {
	e := nuevo(t)
	comp := timbradoConSello(t, e)
	e.mem.Cancelador.Estatus = []EstatusFake{
		estatus(SATVigente, "Cancelable con aceptación", ""),
		estatus(SATVigente, "Cancelable con aceptación", SATEnProceso),
	}
	if _, err := e.svc.Cancelar(ctx, e.cancelacion(comp.UUID, "c-1", motivo02)); err != nil {
		t.Fatal(err)
	}
	e.clk.avanzar(time.Hour)
	e.mem.Cancelador.Estatus = []EstatusFake{estatus(SATVigente, "Cancelable con aceptación", SATSolRechazada)}
	if _, err := e.svc.SeguirCancelaciones(ctx); err != nil {
		t.Fatal(err)
	}
	c := e.mem.Cancelaciones.Unica()
	if c.Estado != CancRechazada || c.Activa != "" || c.Error.Codigo != "rechazada_por_receptor" {
		t.Fatalf("%+v", c)
	}
	if ev := e.mem.Bitacora.Eventos[len(e.mem.Bitacora.Eventos)-1]; ev.Evento != EvCancelacionRechazada || ev.Responsable != RespCliente {
		t.Fatalf("evento = %+v", ev)
	}
	// La misma llave devuelve el rechazo; otra llave puede volver a intentarlo.
	_, err := e.svc.Cancelar(ctx, e.cancelacion(comp.UUID, "c-1", motivo02))
	tipoErr(t, err, apperr.Conflict, "rechazada_por_receptor")
	if _, err := e.svc.Cancelar(ctx, e.cancelacion(comp.UUID, "c-2", motivo02)); err != nil {
		t.Fatalf("nueva solicitud: %v", err)
	}
}

func TestNoCancelableNoLigaLaLlave(t *testing.T) {
	e := nuevo(t)
	comp := timbradoConSello(t, e)
	e.mem.Cancelador.Estatus = []EstatusFake{estatus(SATVigente, SATNoCancelable, "")}
	e.mem.Cancelador.Rel = []RelacionadoSAT{{UUID: "5A407B0B-ABF6-4222-BBB6-5176AE6EA67D", RFCEmisor: rfcPrueba}}
	_, err := e.svc.Cancelar(ctx, e.cancelacion(comp.UUID, "c-1", motivo02))
	ae := tipoErr(t, err, apperr.Conflict, "no_cancelable")
	if !strings.Contains(ae.Detail, "5A407B0B-ABF6-4222-BBB6-5176AE6EA67D") {
		t.Fatalf("detalle = %q", ae.Detail)
	}
	if len(e.mem.Cancelador.Cancelaciones) != 0 || len(e.mem.Cancelaciones.M) != 0 {
		t.Fatal("no debe llamar al PAC ni guardar la solicitud")
	}
	if ev := e.mem.Bitacora.Ev(); strings.Join(ev, ",") != "cancelacion_rechazada/error" {
		t.Fatalf("bitácora = %v", ev)
	}
	// Sin el detalle de relacionados el error sigue siendo claro.
	e.mem.Cancelador.Estatus = []EstatusFake{estatus(SATVigente, SATNoCancelable, "")}
	e.mem.Cancelador.Rel, e.mem.Cancelador.FailRel = nil, errors.New("caído")
	_, err = e.svc.Cancelar(ctx, e.cancelacion(comp.UUID, "c-1", motivo02))
	if ae := tipoErr(t, err, apperr.Conflict, "no_cancelable"); !strings.Contains(ae.Detail, "No cancelable") {
		t.Fatalf("detalle = %q", ae.Detail)
	}
	// Cuando el SAT ya lo deja cancelar, la misma llave funciona.
	if r, err := e.svc.Cancelar(ctx, e.cancelacion(comp.UUID, "c-1", motivo02)); err != nil || r.Estado != CancEnProceso {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestValidacionesDeCancelacion(t *testing.T) {
	e := nuevo(t)
	comp := timbradoConSello(t, e)
	otro := "5A407B0B-ABF6-4222-BBB6-5176AE6EA67D"
	for _, c := range []struct {
		nombre, uuid, llave, body string
		typ                       apperr.Type
		code, campo               string
	}{
		{"uuid", "no-es-uuid", "c", motivo02, apperr.Validation, "invalid_field", "uuid"},
		{"llave", comp.UUID, "", motivo02, apperr.Validation, "invalid_field", "Idempotency-Key"},
		{"json", comp.UUID, "c", `{"motivo":`, apperr.Validation, "invalid_body", ""},
		{"campo extra", comp.UUID, "c", `{"motivo":"02","x":1}`, apperr.Validation, "invalid_body", ""},
		{"motivo", comp.UUID, "c", `{"motivo":"05"}`, apperr.Validation, "invalid_field", "motivo"},
		{"01 sin folio", comp.UUID, "c", `{"motivo":"01"}`, apperr.Validation, "invalid_field", "folio_sustitucion"},
		{"02 con folio", comp.UUID, "c", `{"motivo":"02","folio_sustitucion":"` + otro + `"}`, apperr.Validation, "invalid_field", "folio_sustitucion"},
		{"folio no uuid", comp.UUID, "c", `{"motivo":"01","folio_sustitucion":"abc"}`, apperr.Validation, "invalid_field", "folio_sustitucion"},
		{"folio mismo", comp.UUID, "c", `{"motivo":"01","folio_sustitucion":"` + comp.UUID + `"}`, apperr.Validation, "invalid_field", "folio_sustitucion"},
		{"desconocido", otro, "c", motivo02, apperr.NotFound, "not_found", ""},
	} {
		t.Run(c.nombre, func(t *testing.T) {
			_, err := e.svc.Cancelar(ctx, e.cancelacion(c.uuid, c.llave, c.body))
			ae := tipoErr(t, err, c.typ, c.code)
			if c.campo != "" && (len(ae.Fields) != 1 || ae.Fields[0].Path != c.campo) {
				t.Fatalf("campos = %+v", ae.Fields)
			}
		})
	}
	// Emisor no autorizado para el token: no se revela que existe.
	in := e.cancelacion(comp.UUID, "c", motivo02)
	in.Emisores = []string{"AAA010101AAA"}
	_, err := e.svc.Cancelar(ctx, in)
	tipoErr(t, err, apperr.NotFound, "not_found")
	if len(e.mem.Cancelador.Cancelaciones) != 0 || len(e.mem.Cancelaciones.M) != 0 {
		t.Fatal("ningún rechazo previo llama al PAC ni guarda la solicitud")
	}
	for _, ev := range e.mem.Bitacora.Eventos {
		if ev.Evento != EvCancelacionRechazada || ev.Operacion != OperacionCancelacion || ev.Responsable != RespCliente {
			t.Fatalf("evento = %+v", ev)
		}
	}
}

func TestFolioDeSustitucion(t *testing.T) {
	e := nuevo(t)
	comp := timbradoConSello(t, e)
	sus := "5A407B0B-ABF6-4222-BBB6-5176AE6EA67D"
	body := `{"motivo":"01","folio_sustitucion":"` + strings.ToLower(sus) + `"}`
	poner := func(c Comprobante) { e.mem.Comprobantes.M[sus] = c }

	poner(Comprobante{UUID: sus, RFC: "AAA010101AAA", Relacionados: []Relacionado{{UUID: comp.UUID, TipoRelacion: "01"}}})
	_, err := e.svc.Cancelar(ctx, e.cancelacion(comp.UUID, "c-1", body))
	if ae := tipoErr(t, err, apperr.Validation, "invalid_field"); len(ae.Fields) != 2 {
		t.Fatalf("campos = %+v", ae.Fields)
	}
	poner(Comprobante{UUID: sus, RFC: rfcPrueba, Relacionados: []Relacionado{{UUID: comp.UUID, TipoRelacion: "04"}},
		Cancelacion: &ResumenCancelacion{Estado: CancCancelada}})
	_, err = e.svc.Cancelar(ctx, e.cancelacion(comp.UUID, "c-1", body))
	if ae := tipoErr(t, err, apperr.Validation, "invalid_field"); !strings.Contains(ae.Fields[0].Reason, "cancelado") {
		t.Fatalf("campos = %+v", ae.Fields)
	}
	poner(Comprobante{UUID: sus, RFC: rfcPrueba, Relacionados: []Relacionado{{UUID: comp.UUID, TipoRelacion: "04"}}})
	r, err := e.svc.Cancelar(ctx, e.cancelacion(comp.UUID, "c-1", body))
	if err != nil || r.FolioSustitucion != sus {
		t.Fatalf("%+v %v", r, err)
	}
	if got := e.mem.Cancelador.Cancelaciones[0]; got != rfcPrueba+"/"+comp.UUID+"/01/"+sus {
		t.Fatalf("llamada = %s", got)
	}
	// Un sustituto de otro PAC (desconocido) no se valida aquí.
	e2 := nuevo(t)
	c2 := timbradoConSello(t, e2)
	if _, err := e2.svc.Cancelar(ctx, e2.cancelacion(c2.UUID, "c-1", body)); err != nil {
		t.Fatal(err)
	}
}

func TestIdempotenciaDeCancelacion(t *testing.T) {
	e := nuevo(t)
	comp := timbradoConSello(t, e)
	if _, err := e.svc.Cancelar(ctx, e.cancelacion(comp.UUID, "c-1", motivo02)); err != nil {
		t.Fatal(err)
	}
	_, err := e.svc.Cancelar(ctx, e.cancelacion(comp.UUID, "c-1", `{"motivo":"03"}`))
	tipoErr(t, err, apperr.Conflict, "idempotency_conflict")
	_, err = e.svc.Cancelar(ctx, e.cancelacion(comp.UUID, "c-2", `{"motivo":"03"}`))
	if ae := tipoErr(t, err, apperr.Conflict, "cancelacion_en_curso"); !strings.Contains(ae.Detail, "c-1") {
		t.Fatalf("detalle = %q", ae.Detail)
	}
	r, err := e.svc.Cancelar(ctx, e.cancelacion(comp.UUID, "c-1", motivo02))
	if err != nil || !r.Reintento || r.Estado != CancEnProceso {
		t.Fatalf("%+v %v", r, err)
	}
	if len(e.mem.Cancelador.Cancelaciones) != 1 {
		t.Fatal("solo una llamada al PAC")
	}
}

func TestCodigosDelSAT(t *testing.T) {
	for _, c := range []struct {
		codigo string
		estado EstadoCancelacion
		typ    apperr.Type
		err    string
		resp   string
	}{
		{"202", CancCancelada, "", "", ""},
		{"205", CancPendiente, "", "", ""},
		{"203", CancRechazada, apperr.Pac, "cancelacion_rechazada", RespCliente},
		{"305", CancRechazada, apperr.Pac, "csd_cancelacion", RespConfiguracion},
	} {
		t.Run(c.codigo, func(t *testing.T) {
			e := nuevo(t)
			comp := timbradoConSello(t, e)
			e.mem.Cancelador.Respuestas = []RespuestaFake{{Codigo: c.codigo}}
			r, err := e.svc.Cancelar(ctx, e.cancelacion(comp.UUID, "c-1", motivo02))
			if c.err != "" {
				ae := tipoErr(t, err, c.typ, c.err)
				if !strings.Contains(ae.Detail, "SAT "+c.codigo) {
					t.Fatalf("detalle = %q", ae.Detail)
				}
				if ev := e.mem.Bitacora.Eventos[0]; ev.Responsable != c.resp {
					t.Fatalf("responsable = %s", ev.Responsable)
				}
			} else if err != nil || r.Estado != c.estado {
				t.Fatalf("%+v %v", r, err)
			}
			got := e.mem.Cancelaciones.Unica()
			if got.Estado != c.estado || got.CodigoSAT != c.codigo {
				t.Fatalf("cancelación = %+v", got)
			}
			if c.codigo == "205" && (!got.ProximaConsulta.Equal(ahora.Add(6*time.Hour)) || got.Error.Codigo != "sat_sin_registro") {
				t.Fatalf("pendiente = %+v", got)
			}
			if c.estado == CancRechazada && got.Activa != "" {
				t.Fatal("un rechazo libera el CFDI")
			}
		})
	}
}

func TestRechazoDelPACSinCodigo(t *testing.T) {
	e := nuevo(t)
	comp := timbradoConSello(t, e)
	e.mem.Cancelador.Respuestas = []RespuestaFake{{Err: apperr.New(apperr.Pac, "pac_error", "El PAC rechazó la operación: CACFDI33")}}
	_, err := e.svc.Cancelar(ctx, e.cancelacion(comp.UUID, "c-1", motivo02))
	tipoErr(t, err, apperr.Pac, "pac_error")
	if c := e.mem.Cancelaciones.Unica(); c.Estado != CancRechazada || c.Activa != "" {
		t.Fatalf("%+v", c)
	}
}

func TestAmbiguoQuedaPendienteYSeResuelveSolo(t *testing.T) {
	e := nuevo(t)
	comp := timbradoConSello(t, e)
	e.mem.Cancelador.Respuestas = []RespuestaFake{{Err: apperr.New(apperr.Unavailable, "pac_unavailable", "sin respuesta")}}
	r, err := e.svc.Cancelar(ctx, e.cancelacion(comp.UUID, "c-1", motivo02))
	if err != nil || r.Estado != CancPendiente || r.Error.Codigo != "pac_pending" {
		t.Fatalf("%+v %v", r, err)
	}
	if ev := e.mem.Bitacora.Eventos[0]; ev.Evento != EvCancelacionPendiente || ev.Estatus != EstatusPendiente || ev.Responsable != RespPAC {
		t.Fatalf("evento = %+v", ev)
	}
	// El PAC sí la había recibido: el seguimiento lo ve en el SAT y no la reenvía.
	e.clk.avanzar(16 * time.Minute)
	e.mem.Cancelador.Estatus = []EstatusFake{estatus(SATVigente, "Cancelable con aceptación", SATEnProceso)}
	if n, err := e.svc.SeguirCancelaciones(ctx); err != nil || n != 1 {
		t.Fatalf("n = %d %v", n, err)
	}
	if c := e.mem.Cancelaciones.Unica(); c.Estado != CancEnProceso || len(e.mem.Cancelador.Cancelaciones) != 1 {
		t.Fatalf("%+v, llamadas %d", c, len(e.mem.Cancelador.Cancelaciones))
	}
}

func TestPendienteSeReenvia(t *testing.T) {
	e := nuevo(t)
	comp := timbradoConSello(t, e)
	e.mem.Cancelador.Respuestas = []RespuestaFake{{Codigo: "205"}, {Codigo: "202"}}
	if r, err := e.svc.Cancelar(ctx, e.cancelacion(comp.UUID, "c-1", motivo02)); err != nil || r.Estado != CancPendiente {
		t.Fatalf("%+v %v", r, err)
	}
	// El cliente reintenta con la misma llave antes de las 6 h: se reenvía (el SAT ya lo ve).
	r, err := e.svc.Cancelar(ctx, e.cancelacion(comp.UUID, "c-1", motivo02))
	if err != nil || r.Estado != CancCancelada || len(e.mem.Cancelador.Cancelaciones) != 2 {
		t.Fatalf("%+v %v", r, err)
	}
	// Seguimiento: un pendiente de 205 se reenvía solo cuando toca.
	e2 := nuevo(t)
	c2 := timbradoConSello(t, e2)
	e2.mem.Cancelador.Respuestas = []RespuestaFake{{Codigo: "205"}, {Codigo: "201"}}
	if _, err := e2.svc.Cancelar(ctx, e2.cancelacion(c2.UUID, "c-1", motivo02)); err != nil {
		t.Fatal(err)
	}
	e2.clk.avanzar(5 * time.Hour)
	if n, _ := e2.svc.SeguirCancelaciones(ctx); n != 0 {
		t.Fatal("aún no toca")
	}
	e2.clk.avanzar(2 * time.Hour)
	if n, err := e2.svc.SeguirCancelaciones(ctx); err != nil || n != 1 {
		t.Fatalf("n = %d %v", n, err)
	}
	if c := e2.mem.Cancelaciones.Unica(); c.Estado != CancEnProceso || len(e2.mem.Cancelador.Cancelaciones) != 2 {
		t.Fatalf("%+v", c)
	}
}

func TestYaCanceladoAnteElSAT(t *testing.T) {
	e := nuevo(t)
	comp := timbradoConSello(t, e)
	e.mem.Cancelador.Estatus = []EstatusFake{estatus(SATCancelado, "Cancelable sin aceptación", "Cancelado sin aceptación")}
	r, err := e.svc.Cancelar(ctx, e.cancelacion(comp.UUID, "c-1", motivo02))
	if err != nil || r.Estado != CancCancelada || r.Acuse != "" {
		t.Fatalf("%+v %v", r, err)
	}
	if len(e.mem.Cancelador.Cancelaciones) != 0 {
		t.Fatal("no debe llamar al PAC")
	}
}

func TestSinConsultaPreviaSigueCancelando(t *testing.T) {
	e := nuevo(t)
	comp := timbradoConSello(t, e)
	// XML sin sello: no hay consulta al SAT, pero sí cancelación; el seguimiento no puede consultar.
	comp.XML = []byte(`<cfdi:Comprobante Sello=""></cfdi:Comprobante>`)
	e.mem.Comprobantes.M[comp.UUID] = comp
	r, err := e.svc.Cancelar(ctx, e.cancelacion(comp.UUID, "c-1", motivo02))
	if err != nil || r.Estado != CancEnProceso || len(e.mem.Cancelador.Consultas) != 0 {
		t.Fatalf("%+v %v", r, err)
	}
	e.clk.avanzar(8 * 24 * time.Hour)
	if n, err := e.svc.SeguirCancelaciones(ctx); err != nil || n != 1 {
		t.Fatalf("n = %d %v", n, err)
	}
	if !strings.Contains(e.logs.String(), "cancelacion_sin_confirmar") {
		t.Fatal("falta el aviso de cancelación sin confirmar")
	}
	// El SAT caído en la consulta previa tampoco la impide.
	e2 := nuevo(t)
	c2 := timbradoConSello(t, e2)
	e2.mem.Cancelador.Estatus = []EstatusFake{{Err: errors.New("timeout")}, {Err: errors.New("timeout")}}
	if r, err := e2.svc.Cancelar(ctx, e2.cancelacion(c2.UUID, "c-1", motivo02)); err != nil || r.Estado != CancEnProceso {
		t.Fatalf("%+v %v", r, err)
	}
	e2.clk.avanzar(time.Hour)
	e2.mem.Cancelador.Estatus = []EstatusFake{{Err: errors.New("timeout")}}
	if _, err := e2.svc.SeguirCancelaciones(ctx); err != nil {
		t.Fatal(err)
	}
	if c := e2.mem.Cancelaciones.Unica(); c.Estado != CancEnProceso || c.Consultas != 1 {
		t.Fatalf("%+v", c)
	}
}

// D-029: dos tenants pueden tener autorizado el mismo emisor. Los dos consultan el CFDI, pero solo lo
// cancela el que lo timbró.
func TestSoloCancelaElTenantQueTimbro(t *testing.T) {
	e := nuevo(t)
	comp := timbradoConSello(t, e)
	in := e.cancelacion(comp.UUID, "c-1", motivo02)
	in.TenantID = "t2"
	_, err := e.svc.Cancelar(ctx, in)
	tipoErr(t, err, apperr.NotFound, "not_found")
	if len(e.mem.Cancelaciones.M) != 0 || len(e.mem.Cancelador.Cancelaciones) != 0 || len(e.mem.Cancelador.Consultas) != 0 {
		t.Fatal("no debe guardar nada ni llamar al PAC o al SAT")
	}
	if ev := e.mem.Bitacora.Eventos[0]; ev.TenantID != "t2" || ev.Evento != EvCancelacionRechazada || ev.RFCReceptor != "" {
		t.Fatalf("evento = %+v", ev)
	}
	if !strings.Contains(e.logs.String(), "cancelacion_otro_tenant") {
		t.Fatal("falta el aviso en el log")
	}
	if _, err := e.svc.PorUUID(ctx, Acceso{TenantID: "t2", Emisores: []string{rfcPrueba}}, comp.UUID); err != nil {
		t.Fatalf("la consulta sigue siendo por emisor: %v", err)
	}
	if r, err := e.svc.Cancelar(ctx, e.cancelacion(comp.UUID, "c-1", motivo02)); err != nil || r.Estado != CancEnProceso {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestFallasDeLaPlataformaEnCancelacion(t *testing.T) {
	e := nuevo(t)
	comp := timbradoConSello(t, e)
	e.mem.Cancelaciones.FailObtener = errors.New("mongo caído")
	_, err := e.svc.Cancelar(ctx, e.cancelacion(comp.UUID, "c-1", motivo02))
	tipoErr(t, err, apperr.Unavailable, "storage_unavailable")
	if ev := e.mem.Bitacora.Eventos[0]; ev.Evento != EvFallaPlataforma || ev.Operacion != OperacionCancelacion {
		t.Fatalf("evento = %+v", ev)
	}
	e.mem.Cancelaciones.FailObtener = nil
	e.mem.Cancelaciones.FailCrear = errors.New("mongo caído")
	_, err = e.svc.Cancelar(ctx, e.cancelacion(comp.UUID, "c-1", motivo02))
	tipoErr(t, err, apperr.Unavailable, "storage_unavailable")
	e.mem.Cancelaciones.FailCrear = nil
	e.mem.Comprobantes.FailLeer = errors.New("mongo caído")
	_, err = e.svc.Cancelar(ctx, e.cancelacion(comp.UUID, "c-1", motivo02))
	tipoErr(t, err, apperr.Unavailable, "storage_unavailable")
	e.mem.Comprobantes.FailLeer = nil
	// Seguimiento con la base caída.
	e.mem.Cancelaciones.FailSeguir = errors.New("mongo caído")
	if _, err := e.svc.SeguirCancelaciones(ctx); err == nil {
		t.Fatal("se esperaba error")
	}
}

func TestLlaveDeCancelacionEnProceso(t *testing.T) {
	e := nuevo(t)
	comp := timbradoConSello(t, e)
	e.mem.Cancelador.Respuestas = []RespuestaFake{{Err: apperr.New(apperr.Unavailable, "pac_unavailable", "x")}}
	if _, err := e.svc.Cancelar(ctx, e.cancelacion(comp.UUID, "c-1", motivo02)); err != nil {
		t.Fatal(err)
	}
	// Otra invocación la tiene tomada.
	c := e.mem.Cancelaciones.Unica()
	c.LeaseHasta = ahora.Add(time.Minute)
	e.mem.Cancelaciones.M[c.ID] = c
	_, err := e.svc.Cancelar(ctx, e.cancelacion(comp.UUID, "c-1", motivo02))
	tipoErr(t, err, apperr.Conflict, "in_progress")
	// Tomar falla en la base.
	c.LeaseHasta = ahora
	e.mem.Cancelaciones.M[c.ID] = c
	e.mem.Cancelaciones.FailTomar = errors.New("mongo caído")
	_, err = e.svc.Cancelar(ctx, e.cancelacion(comp.UUID, "c-1", motivo02))
	tipoErr(t, err, apperr.Unavailable, "storage_unavailable")
}

func TestEstatusSATDe(t *testing.T) {
	e := nuevo(t)
	comp := timbradoConSello(t, e)
	a := Acceso{TenantID: "t1", Emisores: []string{rfcPrueba}}
	st, err := e.svc.EstatusSATDe(ctx, a, strings.ToLower(comp.UUID))
	if err != nil || st.Estado != SATVigente {
		t.Fatalf("%+v %v", st, err)
	}
	_, err = e.svc.EstatusSATDe(ctx, Acceso{TenantID: "t1", Emisores: []string{"AAA010101AAA"}}, comp.UUID)
	tipoErr(t, err, apperr.NotFound, "not_found")
	e.mem.Cancelador.Estatus = []EstatusFake{{Err: errors.New("timeout")}}
	_, err = e.svc.EstatusSATDe(ctx, a, comp.UUID)
	tipoErr(t, err, apperr.Unavailable, "sat_unavailable")
	// Comprobante anterior a la spec 011: sin XML en la base no hay sello con qué consultar.
	comp.XML = nil
	e.mem.Comprobantes.M[comp.UUID] = comp
	_, err = e.svc.EstatusSATDe(ctx, a, comp.UUID)
	tipoErr(t, err, apperr.Conflict, "sin_sello")
}

func TestSello8(t *testing.T) {
	for xml, want := range map[string]string{
		`<?xml version="1.0"?><cfdi:Comprobante Version="4.0" Sello="abc/defGHIJ+==" NoCertificado="1">`: "fGHIJ+==",
		`<Comprobante Sello="12345678">`: "12345678",
	} {
		if got, err := Sello8([]byte(xml)); err != nil || got != want {
			t.Errorf("%s: %q %v", xml, got, err)
		}
	}
	for _, xml := range []string{`<cfdi:Comprobante Sello="">`, `<x/>`, `<cfdi:Comprobante SelloCFD="12345678">`} {
		if _, err := Sello8([]byte(xml)); err == nil {
			t.Errorf("%s: se esperaba error", xml)
		}
	}
}

func TestUsoCuentaCancelados(t *testing.T) {
	e := nuevo(t)
	comp := timbradoConSello(t, e)
	e.mem.Cancelador.Respuestas = []RespuestaFake{{Codigo: "202"}}
	if _, err := e.svc.Cancelar(ctx, e.cancelacion(comp.UUID, "c-1", motivo02)); err != nil {
		t.Fatal(err)
	}
	_, _ = e.svc.Cancelar(ctx, e.cancelacion(comp.UUID, "c-2", `{"motivo":"9"}`)) // rechazo de cancelación
	us, err := e.svc.Uso(ctx, Acceso{TenantID: "t1"}, ahora.Add(-time.Hour), ahora.Add(time.Hour), false)
	if err != nil || len(us) != 1 || us[0].Cancelados != 1 || us[0].Rechazos != 0 {
		t.Fatalf("%+v %v", us, err)
	}
}

func TestIntervalos(t *testing.T) {
	for n, want := range map[int]time.Duration{0: 10 * time.Minute, 3: 15 * time.Minute, 4: time.Hour, 79: time.Hour, 80: 6 * time.Hour} {
		if got := intervalo(n); got != want {
			t.Errorf("intervalo(%d) = %v", n, got)
		}
	}
	if MensajeCodigo("999") != "Código del SAT 999" || MensajeCodigo("201") == "" {
		t.Error("mensajes")
	}
}
