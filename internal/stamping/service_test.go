package stamping

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/catalog"
	"github.com/ovaldezb/valheis-timbrado/internal/cfdi"
	"github.com/ovaldezb/valheis-timbrado/internal/cfdi/validate"
	"github.com/ovaldezb/valheis-timbrado/internal/emisor"
	"github.com/ovaldezb/valheis-timbrado/internal/sat"
)

const rfcPrueba = "EKU9003173C9"

// ahora: 2026-12-07 12:00 en el centro de México (18:00 UTC); los vectores tienen fecha 10:00.
var ahora = time.Date(2026, 12, 7, 18, 0, 0, 0, time.UTC)

type reloj struct{ t time.Time }

func (r *reloj) Now() time.Time          { return r.t }
func (r *reloj) avanzar(d time.Duration) { r.t = r.t.Add(d) }

func ptr(s string) *string { return &s }

func emisorPrueba() emisor.Emisor {
	return emisor.Emisor{
		RFC: rfcPrueba, Persona: sat.Moral, Nombre: "ESCUELA KEMPER URGATE", RegimenFiscal: ptr("601"),
		CodigoPostal: "42501", Active: true,
		Series: emisor.Series{IngresoCartaPorte: ptr("CP"), Ingreso: ptr("F"), Pago: ptr("P"), Egreso: ptr("NC"),
			TrasladoCartaPorte: ptr("T")},
		Certificados: []emisor.Certificado{{Numero: "30001000000500003416",
			ValidoDesde: ahora.AddDate(-1, 0, 0), ValidoHasta: ahora.AddDate(2, 0, 0)}},
	}
}

type entorno struct {
	svc  *Service
	mem  *InMemory
	clk  *reloj
	logs *bytes.Buffer
}

func nuevo(t *testing.T) *entorno {
	t.Helper()
	clk := &reloj{t: ahora}
	logs := &bytes.Buffer{}
	v := &validate.Validator{Catalog: catalog.Timbrado(), Now: clk.Now}
	svc, mem := NewInMemory(v, clk.Now, slog.New(slog.NewJSONHandler(logs, nil)))
	mem.Emisores.M[rfcPrueba] = emisorPrueba()
	return &entorno{svc: svc, mem: mem, clk: clk, logs: logs}
}

func cuerpo(t *testing.T, nombre string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "cfdi", nombre))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func (e *entorno) entrada(t *testing.T, tipo emisor.TipoDoc, vector, llave string) Entrada {
	return Entrada{TenantID: "t1", Emisores: []string{rfcPrueba}, RFC: rfcPrueba, Tipo: tipo,
		Llave: llave, Body: cuerpo(t, vector), CorrelationID: "corr-1"}
}

func tipoErr(t *testing.T, err error, typ apperr.Type, code string) *apperr.Error {
	t.Helper()
	if err == nil {
		t.Fatalf("se esperaba %s/%s", typ, code)
	}
	e := apperr.As(err)
	if e.Type != typ || (code != "" && e.Code != code) {
		t.Fatalf("error = %s/%s %s %+v, quiero %s/%s", e.Type, e.Code, e.Message, e.Fields, typ, code)
	}
	return e
}

func TestTimbrarFlujoCompleto(t *testing.T) {
	for _, c := range []struct {
		tipo   emisor.TipoDoc
		vector string
		serie  string
	}{
		{emisor.IngresoCartaPorte, "ingreso_carta_porte.json", "CP"},
		{emisor.Ingreso, "ingreso.json", "F"},
		{emisor.Pago, "pago.json", "P"},
		{emisor.Egreso, "egreso.json", "NC"},
		{emisor.Nomina, "nomina.json", "N"},
		{emisor.TrasladoCartaPorte, "traslado_carta_porte.json", "T"},
	} {
		t.Run(string(c.tipo), func(t *testing.T) {
			e := nuevo(t)
			if c.tipo == emisor.Nomina {
				e = nuevoNomina(t, ptr("B5510768108"))
			}
			r, err := e.svc.Timbrar(context.Background(), e.entrada(t, c.tipo, c.vector, "k-1"))
			if err != nil {
				t.Fatalf("%+v", apperr.As(err))
			}
			if r.Estado != Timbrada || r.Serie != c.serie || r.Folio != 1 || r.UUID == "" || r.Reintento ||
				r.Emisor != rfcPrueba {
				t.Fatalf("resultado = %+v", r)
			}
			// La respuesta trae el XML timbrado tal como lo devolvió el PAC (spec 011, FR-001).
			timbre := e.mem.PAC.Timbrados[CustomID("t1", rfcPrueba, "k-1")]
			if len(timbre.XML) == 0 || r.XML != string(timbre.XML) {
				t.Fatalf("xml = %q, quiero %q", r.XML, timbre.XML)
			}
			xml := string(e.mem.PAC.XMLs[0])
			for _, want := range []string{`Serie="` + c.serie + `"`, `Folio="1"`, `Rfc="EKU9003173C9"`,
				`Nombre="ESCUELA KEMPER URGATE"`, `LugarExpedicion="42501"`, `Sello=""`} {
				if !strings.Contains(xml, want) {
					t.Errorf("XML sin %s", want)
				}
			}
			if (c.tipo == emisor.IngresoCartaPorte || c.tipo == emisor.TrasladoCartaPorte) && !strings.Contains(xml, `IdCCP="CCC`) {
				t.Error("falta IdCCP")
			}
			sol := e.mem.Solicitudes.Unica()
			if sol.Estado != Timbrada || sol.UUID != r.UUID || sol.ID != CustomID("t1", rfcPrueba, "k-1") {
				t.Fatalf("solicitud = %+v", sol)
			}
			var pasos []string
			for _, p := range sol.Historial {
				pasos = append(pasos, p.Estado)
			}
			if strings.Join(pasos, ",") != "recibida,validada,enviada_pac,timbrada" {
				t.Fatalf("historial = %v", pasos)
			}
			comp := e.mem.Comprobantes.M[r.UUID]
			if comp.ReceptorRFC == "" || !bytes.Equal(comp.XML, timbre.XML) || comp.TenantID != "t1" || comp.Llave != "k-1" {
				t.Fatalf("comprobante = %+v", comp)
			}
			if c.tipo == emisor.Egreso && (len(comp.Relacionados) != 1 || comp.Relacionados[0].TipoRelacion != "01") {
				t.Fatalf("relacionados = %+v", comp.Relacionados)
			}
			ev := e.mem.Bitacora.Eventos
			if len(ev) != 1 || ev[0].Evento != EvTimbrado || ev[0].Estatus != EstatusExito || ev[0].UUID != r.UUID ||
				ev[0].Folio != 1 || ev[0].TimbradaAt == nil || ev[0].RFCReceptor != comp.ReceptorRFC || ev[0].Ambiente != "pruebas" {
				t.Fatalf("bitácora = %+v", ev)
			}
		})
	}
}

func TestFoliosConsecutivos(t *testing.T) {
	e := nuevo(t)
	for i, k := range []string{"a", "b", "c"} {
		r, err := e.svc.Timbrar(context.Background(), e.entrada(t, emisor.Ingreso, "ingreso.json", k))
		if err != nil || r.Folio != int64(i+1) {
			t.Fatalf("%s: %+v %v", k, r, err)
		}
	}
}

func TestReintentoIdempotente(t *testing.T) {
	e := nuevo(t)
	in := e.entrada(t, emisor.Ingreso, "ingreso.json", "k-1")
	r1, err := e.svc.Timbrar(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	// Mismo contenido con otra forma (prefijos y lista como objeto): misma huella.
	in.Body = bytes.Replace(in.Body, []byte(`"Comprobante"`), []byte(`"cfdi:Comprobante"`), 1)
	r2, err := e.svc.Timbrar(context.Background(), in)
	if err != nil {
		t.Fatalf("%+v", apperr.As(err))
	}
	if !r2.Reintento || r2.UUID != r1.UUID || r2.Folio != 1 || e.mem.PAC.Llamadas != 1 || r1.XML == "" || r2.XML != r1.XML {
		t.Fatalf("reintento = %+v, llamadas = %d", r2, e.mem.PAC.Llamadas)
	}
	if got := e.mem.Bitacora.Ev(); !slices.Equal(got, []string{"timbrado/exito", "reintento_idempotente/exito"}) {
		t.Fatalf("bitácora = %v", got)
	}
}

func TestLlaveConOtroComprobante(t *testing.T) {
	e := nuevo(t)
	in := e.entrada(t, emisor.Ingreso, "ingreso.json", "k-1")
	if _, err := e.svc.Timbrar(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	in.Body = bytes.Replace(in.Body, []byte("Renta de semirremolque"), []byte("Otra renta"), 1)
	_, err := e.svc.Timbrar(context.Background(), in)
	tipoErr(t, err, apperr.Conflict, "idempotency_conflict")
	if e.mem.Bitacora.Eventos[1].Evento != EvConflicto {
		t.Fatal(e.mem.Bitacora.Ev())
	}
}

func TestMismaLlaveOtroTenantEsOtraOperacion(t *testing.T) {
	e := nuevo(t)
	in := e.entrada(t, emisor.Ingreso, "ingreso.json", "k-1")
	r1, _ := e.svc.Timbrar(context.Background(), in)
	in.TenantID = "t2"
	r2, err := e.svc.Timbrar(context.Background(), in)
	if err != nil || r2.UUID == r1.UUID || r2.Folio != 2 {
		t.Fatalf("%+v %v", r2, err)
	}
}

func TestRechazosAntesDeLaLlave(t *testing.T) {
	e := nuevo(t)
	ctx := context.Background()

	in := e.entrada(t, emisor.Ingreso, "ingreso.json", "k-1")
	in.Emisores = []string{"OTRO"}
	_, err := e.svc.Timbrar(ctx, in)
	tipoErr(t, err, apperr.Authorization, "emisor_not_authorized")

	in = e.entrada(t, emisor.Ingreso, "ingreso.json", "")
	_, err = e.svc.Timbrar(ctx, in)
	tipoErr(t, err, apperr.Validation, "invalid_field")

	in = e.entrada(t, emisor.Ingreso, "ingreso.json", "k 1")
	_, err = e.svc.Timbrar(ctx, in)
	tipoErr(t, err, apperr.Validation, "")

	in = e.entrada(t, emisor.Ingreso, "ingreso.json", "k-1")
	in.Body = []byte(`{"x":1}`)
	_, err = e.svc.Timbrar(ctx, in)
	tipoErr(t, err, apperr.Validation, "")

	if len(e.mem.Solicitudes.M) != 0 || e.mem.PAC.Llamadas != 0 {
		t.Fatal("no debía crearse la llave ni llamar al PAC")
	}
	want := []string{"emisor_no_autorizado/error", "solicitud_incompleta/error", "solicitud_incompleta/error", "rechazo_validacion/error"}
	if got := e.mem.Bitacora.Ev(); !slices.Equal(got, want) {
		t.Fatalf("bitácora = %v", got)
	}
}

// Un rechazo de validación no liga la llave ni consume folio (D-022): el cliente corrige y
// reintenta con la misma llave.
func TestValidacionNoLigaLaLlave(t *testing.T) {
	e := nuevo(t)
	in := e.entrada(t, emisor.Ingreso, "ingreso.json", "k-1")
	bueno := in.Body
	in.Body = bytes.Replace(bueno, []byte(`"@Total": "5800.00"`), []byte(`"@Total": "5800.01"`), 1)
	_, err := e.svc.Timbrar(context.Background(), in)
	f := tipoErr(t, err, apperr.Validation, "invalid_field")
	if f.Fields[0].Path != "@Total" || f.Fields[0].Expected != "5800.00" {
		t.Fatalf("%+v", f.Fields)
	}
	if len(e.mem.Solicitudes.M) != 0 || len(e.mem.Folios.M) != 0 {
		t.Fatal("la validación no debe crear la llave ni consumir folio")
	}
	in.Body = bueno
	r, err := e.svc.Timbrar(context.Background(), in)
	if err != nil || r.Folio != 1 {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestEmisorIncompleto(t *testing.T) {
	e := nuevo(t)
	em := emisorPrueba()
	em.Series.Ingreso = nil
	e.mem.Emisores.M[rfcPrueba] = em
	_, err := e.svc.Timbrar(context.Background(), e.entrada(t, emisor.Ingreso, "ingreso.json", "k-1"))
	f := tipoErr(t, err, apperr.Validation, "emisor_incompleto")
	if f.Fields[0].Reason != emisor.MotivoSinSerie {
		t.Fatalf("%+v", f.Fields)
	}

	delete(e.mem.Emisores.M, rfcPrueba)
	_, err = e.svc.Timbrar(context.Background(), e.entrada(t, emisor.Ingreso, "ingreso.json", "k-1"))
	tipoErr(t, err, apperr.Validation, "emisor_incompleto")

	e.mem.Emisores.Fail = errors.New("mongo")
	_, err = e.svc.Timbrar(context.Background(), e.entrada(t, emisor.Ingreso, "ingreso.json", "k-1"))
	tipoErr(t, err, apperr.Unavailable, "storage_unavailable")
}

func TestCatalogoNoDisponible(t *testing.T) {
	e := nuevo(t)
	cat := catalog.Timbrado()
	cat.Err = errors.New("mongo")
	e.svc.Validador = &validate.Validator{Catalog: cat, Now: e.clk.Now}
	_, err := e.svc.Timbrar(context.Background(), e.entrada(t, emisor.Ingreso, "ingreso.json", "k-1"))
	tipoErr(t, err, apperr.Unavailable, "catalog_unavailable")
	// Spec 007: queda en la bitácora, atribuida a la plataforma y no al cliente.
	if n := len(e.mem.Bitacora.Eventos); n != 1 {
		t.Fatalf("eventos = %d", n)
	}
	ev := e.mem.Bitacora.Eventos[0]
	if ev.Evento != EvFallaPlataforma || ev.Responsable != RespPlataforma || ev.Error.Codigo != "catalog_unavailable" {
		t.Fatalf("evento = %+v", ev)
	}
}

func TestRechazoDelPAC(t *testing.T) {
	e := nuevo(t)
	rechazo := apperr.New(apperr.Pac, "pac_error", "Rechazado por el PAC").WithDetail("CFDI40108 - SubTotal")
	e.mem.PAC.Errores = []error{rechazo}
	in := e.entrada(t, emisor.Ingreso, "ingreso.json", "k-1")
	_, err := e.svc.Timbrar(context.Background(), in)
	tipoErr(t, err, apperr.Pac, "pac_error")
	sol := e.mem.Solicitudes.Unica()
	if sol.Estado != Rechazada || sol.Error.Detalle != "CFDI40108 - SubTotal" || sol.Folio != 1 {
		t.Fatalf("%+v", sol)
	}
	// El reintento devuelve el mismo rechazo sin llamar al PAC (FR-007).
	_, err = e.svc.Timbrar(context.Background(), in)
	if f := tipoErr(t, err, apperr.Pac, "pac_error"); f.Detail != "CFDI40108 - SubTotal" {
		t.Fatalf("%+v", f)
	}
	if e.mem.PAC.Llamadas != 1 {
		t.Fatalf("llamadas = %d", e.mem.PAC.Llamadas)
	}
	want := []string{"error_pac/error", "reintento_idempotente/error"}
	if got := e.mem.Bitacora.Ev(); !slices.Equal(got, want) {
		t.Fatalf("bitácora = %v", got)
	}
}

func TestAmbiguoSeReintentaUnaVez(t *testing.T) {
	e := nuevo(t)
	e.mem.PAC.Errores = []error{apperr.New(apperr.Unavailable, "pac_unavailable", "timeout")}
	r, err := e.svc.Timbrar(context.Background(), e.entrada(t, emisor.Ingreso, "ingreso.json", "k-1"))
	if err != nil || r.Estado != Timbrada || e.mem.PAC.Llamadas != 2 {
		t.Fatalf("%+v %v llamadas=%d", r, err, e.mem.PAC.Llamadas)
	}
	if !bytes.Equal(e.mem.PAC.XMLs[0], e.mem.PAC.XMLs[1]) {
		t.Fatal("el reintento debe enviar exactamente el mismo XML")
	}
}

// El PAC timbró pero la respuesta se perdió: el reintento con el mismo customid recibe
// CFDI3307 y se recupera el CFDI, sin segundo timbrado (FR-018, SC-001).
func TestTimbradoSinRespuestaSeRecupera(t *testing.T) {
	e := nuevo(t)
	e.mem.PAC.Errores = []error{ErrTimbradoSinRespuesta}
	r, err := e.svc.Timbrar(context.Background(), e.entrada(t, emisor.Ingreso, "ingreso.json", "k-1"))
	if err != nil || r.Estado != Timbrada || len(e.mem.PAC.Timbrados) != 1 {
		t.Fatalf("%+v %v", r, err)
	}
	if got := e.mem.Bitacora.Ev(); !slices.Equal(got, []string{"pendiente_resuelto/exito"}) {
		t.Fatalf("bitácora = %v", got)
	}
}

func TestPendienteYResolucion(t *testing.T) {
	e := nuevo(t)
	amb := apperr.New(apperr.Unavailable, "pac_unavailable", "timeout")
	e.mem.PAC.Errores = []error{amb, amb}
	in := e.entrada(t, emisor.Ingreso, "ingreso.json", "k-1")
	r, err := e.svc.Timbrar(context.Background(), in)
	if err != nil || r.Estado != Pendiente || r.Folio != 1 || r.UUID != "" {
		t.Fatalf("%+v %v", r, err)
	}
	if !strings.Contains(e.logs.String(), "timbrado pendiente") {
		t.Fatal("falta el log del pendiente")
	}
	// El reintento reenvía el mismo XML con el mismo folio y se timbra.
	r, err = e.svc.Timbrar(context.Background(), in)
	if err != nil || r.Estado != Timbrada || r.Folio != 1 || e.mem.PAC.Llamadas != 3 {
		t.Fatalf("%+v %v", r, err)
	}
	if len(e.mem.Folios.M) != 1 || e.mem.Folios.M["EKU9003173C9:F"] != 2 {
		t.Fatalf("folios = %v", e.mem.Folios.M)
	}
	want := []string{"error_pac/pendiente", "timbrado/exito"}
	if got := e.mem.Bitacora.Ev(); !slices.Equal(got, want) {
		t.Fatalf("bitácora = %v", got)
	}
}

func TestDuplicadoSinXMLDisponible(t *testing.T) {
	e := nuevo(t)
	e.mem.PAC.Errores = []error{ErrTimbradoSinRespuesta}
	e.mem.PAC.Disponibles = map[string]bool{}
	in := e.entrada(t, emisor.Ingreso, "ingreso.json", "k-1")
	r, err := e.svc.Timbrar(context.Background(), in)
	if err != nil || r.Estado != Pendiente || r.UUID == "" {
		t.Fatalf("%+v %v", r, err)
	}
	uuid := r.UUID
	// Sigue sin estar disponible: pendiente otra vez, sin volver a timbrar.
	r, err = e.svc.Timbrar(context.Background(), in)
	if err != nil || r.Estado != Pendiente || e.mem.PAC.Llamadas != 2 {
		t.Fatalf("%+v %v llamadas=%d", r, err, e.mem.PAC.Llamadas)
	}
	e.mem.PAC.Disponibles[uuid] = true
	r, err = e.svc.Timbrar(context.Background(), in)
	if err != nil || r.Estado != Timbrada || r.UUID != uuid || e.mem.PAC.Llamadas != 2 {
		t.Fatalf("%+v %v", r, err)
	}
}

// El PAC timbró pero no se pudo guardar el comprobante con su XML: queda pendiente y el reintento
// lo recupera del PAC, sin volver a timbrar, y entrega ese XML desde entonces (FR-006, FR-014).
func TestFallaAlGuardarElComprobanteQuedaPendiente(t *testing.T) {
	e := nuevo(t)
	e.mem.Comprobantes.FailGuardar = errors.New("mongo")
	in := e.entrada(t, emisor.Ingreso, "ingreso.json", "k-1")
	r, err := e.svc.Timbrar(context.Background(), in)
	if err != nil || r.Estado != Pendiente || r.UUID == "" || r.XML != "" {
		t.Fatalf("%+v %v", r, err)
	}
	e.mem.Comprobantes.FailGuardar = nil
	r2, err := e.svc.Timbrar(context.Background(), in)
	want := string(e.mem.PAC.Timbrados[CustomID("t1", rfcPrueba, "k-1")].XML)
	if err != nil || r2.Estado != Timbrada || r2.UUID != r.UUID || e.mem.PAC.Llamadas != 1 || want == "" || r2.XML != want {
		t.Fatalf("%+v %v", r2, err)
	}
	if got := string(e.mem.Comprobantes.M[r.UUID].XML); got != want {
		t.Fatalf("comprobante guardado sin el XML recuperado: %q", got)
	}
	r3, err := e.svc.Timbrar(context.Background(), in)
	if err != nil || !r3.Reintento || r3.XML != want {
		t.Fatalf("%+v %v", r3, err)
	}
}

// El XML timbrado nunca se copia a logs ni a la bitácora (FR-011, Principio V).
func TestXMLNoSaleALogsNiBitacora(t *testing.T) {
	// El XML del PAC falso es el comprobante con un <tfd/>; JSON escapa "<", así que se busca el
	// nombre del elemento raíz y el atributo del sello, que no aparecen en ningún otro campo.
	marcas := []string{"cfdi:Comprobante", "tfd/", `Sello=`}
	for _, c := range []struct {
		nombre  string
		errores []error
	}{
		{"timbrado", nil},
		{"pendiente resuelto", []error{ErrTimbradoSinRespuesta}},
	} {
		t.Run(c.nombre, func(t *testing.T) {
			e := nuevo(t)
			e.mem.PAC.Errores = c.errores
			in := e.entrada(t, emisor.Ingreso, "ingreso.json", "k-1")
			r, err := e.svc.Timbrar(context.Background(), in)
			if err != nil || !strings.Contains(r.XML, "<tfd/>") {
				t.Fatalf("%+v %v", r, err)
			}
			if _, err := e.svc.Timbrar(context.Background(), in); err != nil { // reintento
				t.Fatal(err)
			}
			for _, m := range marcas {
				if strings.Contains(e.logs.String(), m) {
					t.Fatalf("XML en los logs (%s): %s", m, e.logs.String())
				}
				for _, ev := range e.mem.Bitacora.Eventos {
					if b, _ := json.Marshal(ev); strings.Contains(string(b), m) {
						t.Fatalf("XML en la bitácora (%s): %s", m, b)
					}
				}
			}
		})
	}
}

func TestLlaveEnProceso(t *testing.T) {
	e := nuevo(t)
	in := e.entrada(t, emisor.Ingreso, "ingreso.json", "k-1")
	// Otra invocación tomó la llave hace un momento.
	c, _ := decodeVector(t, in.Body)
	id := CustomID("t1", rfcPrueba, "k-1")
	e.mem.Solicitudes.M[id] = Solicitud{ID: id, Huella: huella(c), Estado: Procesando, LeaseHasta: ahora.Add(30 * time.Second),
		RFC: rfcPrueba, Tipo: emisor.Ingreso, TenantID: "t1", Llave: "k-1", Serie: "F"}
	_, err := e.svc.Timbrar(context.Background(), in)
	tipoErr(t, err, apperr.Conflict, "in_progress")

	// La invocación murió: al vencer el lease, el reintento la toma y termina.
	e.clk.avanzar(31 * time.Second)
	r, err := e.svc.Timbrar(context.Background(), in)
	if err != nil || r.Estado != Timbrada || r.Folio != 1 {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestCarreraAlCrearLaLlave(t *testing.T) {
	e := nuevo(t)
	in := e.entrada(t, emisor.Ingreso, "ingreso.json", "k-1")
	c, _ := decodeVector(t, in.Body)
	id := CustomID("t1", rfcPrueba, "k-1")
	e.mem.Solicitudes.CrearExiste = &Solicitud{ID: id, Huella: huella(c), Estado: Procesando, LeaseHasta: ahora.Add(Lease)}
	_, err := e.svc.Timbrar(context.Background(), in)
	tipoErr(t, err, apperr.Conflict, "in_progress")
}

func TestTomarPerdida(t *testing.T) {
	e := nuevo(t)
	in := e.entrada(t, emisor.Ingreso, "ingreso.json", "k-1")
	c, _ := decodeVector(t, in.Body)
	id := CustomID("t1", rfcPrueba, "k-1")
	e.mem.Solicitudes.M[id] = Solicitud{ID: id, Huella: huella(c), Estado: Pendiente, LeaseHasta: ahora.Add(-time.Second)}
	e.mem.Solicitudes.FailTomar = errors.New("mongo")
	_, err := e.svc.Timbrar(context.Background(), in)
	tipoErr(t, err, apperr.Unavailable, "")

	e.mem.Solicitudes.FailTomar = nil
	s := e.mem.Solicitudes.M[id]
	s.Estado = Timbrada // otro proceso terminó entre la lectura y Tomar
	e.mem.Solicitudes.M[id] = s
	_, err = e.svc.existente(context.Background(), Solicitud{ID: id, Huella: huella(c), Estado: Pendiente}, huella(c), c, in, Evento{})
	tipoErr(t, err, apperr.Conflict, "in_progress")
}

func TestReintentoConEmisorQueYaNoValida(t *testing.T) {
	e := nuevo(t)
	in := e.entrada(t, emisor.Ingreso, "ingreso.json", "k-1")
	amb := apperr.New(apperr.Unavailable, "pac_unavailable", "timeout")
	e.mem.PAC.Errores = []error{amb, amb}
	if r, _ := e.svc.Timbrar(context.Background(), in); r.Estado != Pendiente {
		t.Fatal(r)
	}
	em := emisorPrueba()
	em.Active = false
	e.mem.Emisores.M[rfcPrueba] = em
	_, err := e.svc.Timbrar(context.Background(), in)
	tipoErr(t, err, apperr.Validation, "emisor_incompleto")
	if s := e.mem.Solicitudes.Unica(); s.LeaseHasta.After(e.clk.Now()) {
		t.Fatal("la solicitud debe quedar libre")
	}
}

func TestFallasDeAlmacenamiento(t *testing.T) {
	ctx := context.Background()
	casos := map[string]func(m *InMemory){
		"obtener": func(m *InMemory) { m.Solicitudes.FailObtener = errors.New("x") },
		"crear":   func(m *InMemory) { m.Solicitudes.FailCrear = errors.New("x") },
		"folio":   func(m *InMemory) { m.Folios.Fail = errors.New("x") },
		"guardar": func(m *InMemory) { m.Solicitudes.FailGuardar = errors.New("x") },
	}
	for n, f := range casos {
		t.Run(n, func(t *testing.T) {
			e := nuevo(t)
			f(e.mem)
			_, err := e.svc.Timbrar(ctx, e.entrada(t, emisor.Ingreso, "ingreso.json", "k-1"))
			tipoErr(t, err, apperr.Unavailable, "storage_unavailable")
			if e.mem.PAC.Llamadas != 0 {
				t.Fatal("no debe llamar al PAC")
			}
		})
	}

	// La carrera de Crear y luego Obtener falla.
	e := nuevo(t)
	e.mem.Solicitudes.CrearExiste = &Solicitud{}
	in := e.entrada(t, emisor.Ingreso, "ingreso.json", "k-1")
	orig := e.mem.Solicitudes
	e.svc.Solicitudes = &obtenerFallaTrasCrear{MemSolicitudes: orig}
	_, err := e.svc.Timbrar(ctx, in)
	tipoErr(t, err, apperr.Unavailable, "")

	// Reintento de una timbrada sin comprobante legible.
	e = nuevo(t)
	if _, err := e.svc.Timbrar(ctx, in); err != nil {
		t.Fatal(err)
	}
	e.mem.Comprobantes.FailLeer = errors.New("x")
	_, err = e.svc.Timbrar(ctx, in)
	tipoErr(t, err, apperr.Unavailable, "")
}

type obtenerFallaTrasCrear struct {
	*MemSolicitudes
	creado bool
}

func (o *obtenerFallaTrasCrear) Crear(ctx context.Context, s Solicitud) error {
	o.creado = true
	return o.MemSolicitudes.Crear(ctx, s)
}

func (o *obtenerFallaTrasCrear) Obtener(ctx context.Context, id string) (Solicitud, error) {
	if o.creado {
		return Solicitud{}, errors.New("x")
	}
	return o.MemSolicitudes.Obtener(ctx, id)
}

func TestGuardadosQueFallanTrasTimbrar(t *testing.T) {
	// Si no se puede marcar la solicitud como timbrada, el comprobante ya está guardado y se
	// informa éxito; queda un log para investigar.
	e := nuevo(t)
	e.svc.Solicitudes = &guardarFallaTrasN{MemSolicitudes: e.mem.Solicitudes, n: 1}
	r, err := e.svc.Timbrar(context.Background(), e.entrada(t, emisor.Ingreso, "ingreso.json", "k-1"))
	if err != nil || r.Estado != Timbrada || !strings.Contains(e.logs.String(), "no se marcó la solicitud") {
		t.Fatalf("%+v %v", r, err)
	}

	// Rechazo del PAC que no se puede guardar: igual se informa el rechazo.
	e = nuevo(t)
	e.svc.Solicitudes = &guardarFallaTrasN{MemSolicitudes: e.mem.Solicitudes, n: 1}
	e.mem.PAC.Errores = []error{apperr.New(apperr.Pac, "pac_error", "rechazo")}
	_, err = e.svc.Timbrar(context.Background(), e.entrada(t, emisor.Ingreso, "ingreso.json", "k-1"))
	tipoErr(t, err, apperr.Pac, "pac_error")

	// Pendiente que no se puede guardar.
	e = nuevo(t)
	e.svc.Solicitudes = &guardarFallaTrasN{MemSolicitudes: e.mem.Solicitudes, n: 1}
	amb := apperr.New(apperr.Unavailable, "pac_unavailable", "timeout")
	e.mem.PAC.Errores = []error{amb, amb}
	if r, err := e.svc.Timbrar(context.Background(), e.entrada(t, emisor.Ingreso, "ingreso.json", "k-1")); err != nil || r.Estado != Pendiente {
		t.Fatalf("%+v %v", r, err)
	}
}

// guardarFallaTrasN deja pasar n llamadas a Guardar y después falla.
type guardarFallaTrasN struct {
	*MemSolicitudes
	n int
}

func (g *guardarFallaTrasN) Guardar(ctx context.Context, s Solicitud) error {
	if g.n == 0 {
		return errors.New("mongo")
	}
	g.n--
	return g.MemSolicitudes.Guardar(ctx, s)
}

func TestBitacoraQueFallaNoBloquea(t *testing.T) {
	e := nuevo(t)
	e.mem.Bitacora.Fails = 3
	r, err := e.svc.Timbrar(context.Background(), e.entrada(t, emisor.Ingreso, "ingreso.json", "k-1"))
	if err != nil || r.Estado != Timbrada {
		t.Fatal(err)
	}
	if !strings.Contains(e.logs.String(), `"event":"bitacora_write_failed"`) || len(e.mem.Bitacora.Eventos) != 0 {
		t.Fatal(e.logs.String())
	}
	// Dos fallas y luego éxito: se escribe sin log.
	e = nuevo(t)
	e.mem.Bitacora.Fails = 2
	_, _ = e.svc.Timbrar(context.Background(), e.entrada(t, emisor.Ingreso, "ingreso.json", "k-1"))
	if len(e.mem.Bitacora.Eventos) != 1 || strings.Contains(e.logs.String(), "bitacora_write_failed") {
		t.Fatal(e.logs.String())
	}
}

func TestNowPorOmision(t *testing.T) {
	s := &Service{}
	if time.Since(s.now()) > time.Minute {
		t.Fatal("now")
	}
}

func decodeVector(t *testing.T, body []byte) (*cfdi.Comprobante, error) {
	t.Helper()
	c, err := cfdi.Decode(body)
	if err != nil {
		t.Fatal(err)
	}
	return c, nil
}

// nuevoNomina es el entorno con los catálogos de nómina.
func nuevoNomina(t *testing.T, registro *string) *entorno {
	t.Helper()
	e := nuevo(t)
	e.svc.Validador = &validate.Validator{Catalog: catalog.Nomina(), Now: e.clk.Now}
	e.mem.Emisores.M[rfcPrueba] = emisorNomina(registro)
	return e
}

func emisorNomina(registro *string) emisor.Emisor {
	em := emisorPrueba()
	em.Series.Nomina = ptr("N")
	em.RegistroPatronal = registro
	return em
}

func TestNominaSinRegistroPatronal(t *testing.T) {
	// Sin registro configurado el emisor no queda incompleto (los asimilados no lo usan): un recibo
	// con relación laboral lo rechaza el validador, no la completitud del emisor.
	e := nuevoNomina(t, nil)
	_, err := e.svc.Timbrar(context.Background(), e.entrada(t, emisor.Nomina, "nomina.json", "k-1"))
	f := tipoErr(t, err, apperr.Validation, "invalid_field")
	if !slices.ContainsFunc(f.Fields, func(x apperr.Field) bool { return x.Path == "Complemento.Nomina.Emisor.@RegistroPatronal" }) {
		t.Fatalf("%+v", f.Fields)
	}

	e.mem.Emisores.M[rfcPrueba] = emisorNomina(ptr("B5510768108"))
	r, err := e.svc.Timbrar(context.Background(), e.entrada(t, emisor.Nomina, "nomina.json", "k-1"))
	if err != nil || r.Serie != "N" {
		t.Fatalf("%+v %v", r, apperr.As(err))
	}
	if ev := e.mem.Bitacora.Eventos; ev[len(ev)-1].Total != "" {
		t.Fatalf("la bitácora de nómina no lleva el total: %+v", ev[len(ev)-1])
	}
}

func TestBitacoraDeNominaSinImportes(t *testing.T) {
	e := nuevoNomina(t, ptr("B5510768108"))
	in := e.entrada(t, emisor.Nomina, "nomina.json", "k-1")
	in.Body = bytes.Replace(in.Body, []byte(`"@Total": "6750.00"`), []byte(`"@Total": "6750.01"`), 1)
	_, err := e.svc.Timbrar(context.Background(), in)
	f := tipoErr(t, err, apperr.Validation, "invalid_field")
	if f.Fields[0].Expected != "6750.00" {
		t.Fatalf("la respuesta al cliente conserva el valor esperado: %+v", f.Fields)
	}
	ev := e.mem.Bitacora.Eventos
	if len(ev) != 1 || ev[0].Error == nil || len(ev[0].Error.Campos) == 0 {
		t.Fatalf("bitácora = %+v", ev)
	}
	for _, c := range ev[0].Error.Campos {
		if c.Expected != "" {
			t.Fatalf("importe en la bitácora: %+v", c)
		}
	}

	// Un error de ingreso sí guarda el valor esperado.
	if got := paraBitacora(string(emisor.Ingreso), &ErrorInfo{Detalle: "d", Campos: []apperr.Field{{Expected: "1"}}}); got.Detalle != "d" || got.Campos[0].Expected != "1" {
		t.Fatalf("%+v", got)
	}
	if got := paraBitacora(string(emisor.Nomina), &ErrorInfo{Detalle: "CURP X"}); got.Detalle != "" {
		t.Fatalf("%+v", got)
	}
	if paraBitacora(string(emisor.Nomina), nil) != nil {
		t.Fatal("nil")
	}
}

func TestReintentoDeNominaRechazadaSinDetalleEnBitacora(t *testing.T) {
	e := nuevoNomina(t, ptr("B5510768108"))
	e.mem.PAC.Errores = []error{apperr.New(apperr.Pac, "pac_error", "Rechazado por el PAC").WithDetail("NOM123 - CURP X")}
	in := e.entrada(t, emisor.Nomina, "nomina.json", "k-1")
	for range 2 { // rechazo y reintento con la misma llave
		_, err := e.svc.Timbrar(context.Background(), in)
		if f := tipoErr(t, err, apperr.Pac, "pac_error"); f.Detail != "NOM123 - CURP X" {
			t.Fatalf("el cliente recibe el detalle completo: %+v", f)
		}
	}
	if got := e.mem.Bitacora.Ev(); !slices.Equal(got, []string{"error_pac/error", "reintento_idempotente/error"}) {
		t.Fatalf("bitácora = %v", got)
	}
	for _, ev := range e.mem.Bitacora.Eventos {
		if ev.Error == nil || ev.Error.Detalle != "" || ev.Error.Codigo != "pac_error" {
			t.Fatalf("bitácora con detalle: %+v", ev.Error)
		}
	}
	if e.mem.Solicitudes.Unica().Error.Detalle != "NOM123 - CURP X" {
		t.Fatal("la solicitud conserva el detalle")
	}
}
