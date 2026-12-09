package stamping

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/cfdi"
	"github.com/ovaldezb/valheis-timbrado/internal/emisor"
)

const (
	// Lease es cuánto tiempo una solicitud queda tomada por un proceso. Es mayor que el timeout de
	// la Lambda (28 s) para que dos invocaciones nunca procesen la misma llave a la vez.
	Lease = 60 * time.Second
	// URLTTL es la vigencia de los enlaces de XML y PDF (FR-025).
	URLTTL = 15 * time.Minute
	// RetryAfter es la espera sugerida al cliente cuando la llave está en proceso (segundos).
	RetryAfter = 5
)

var reLlave = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,64}$`)

// Service es el caso de uso de timbrado.
type Service struct {
	Solicitudes  SolicitudRepo
	Comprobantes ComprobanteRepo
	Folios       FolioRepo
	Emisores     EmisorReader
	Bitacora     BitacoraRepo
	Validador    Validador
	PAC          Stamper
	Impresor     Impresor
	Archivos     Archivos
	// Spec 009: cancelación y estatus ante el SAT.
	Cancelaciones CancelacionRepo
	Cancelador    Cancelador
	Metricas      Metricas // opcional: métricas por evento (spec 007)
	Ambiente      string
	Now           func() time.Time
	Log           *slog.Logger
}

// Metricas publica una métrica por evento registrado (EMF en producción).
type Metricas interface {
	Evento(ev Evento)
}

// Entrada es una solicitud de timbrado ya autenticada.
type Entrada struct {
	TenantID      string
	Emisores      []string // emisores autorizados del tenant (del autorizador)
	RFC           string
	Tipo          emisor.TipoDoc
	Llave         string
	Referencia    string // X-Referencia: ticket o pedido del cliente; opcional (spec 008)
	Body          []byte
	CorrelationID string
	TokenLast4    string  // del autorizador; nunca el token
	Origen        *Origen // IP y cliente HTTP de la solicitud
}

// Resultado es la respuesta de timbrado y de consulta.
type Resultado struct {
	Estado        Estado     `json:"estado"`
	UUID          string     `json:"uuid,omitempty"`
	Emisor        string     `json:"emisor"`
	Tipo          string     `json:"tipo,omitempty"`
	Serie         string     `json:"serie,omitempty"`
	Folio         int64      `json:"folio,omitempty"`
	FechaTimbrado string     `json:"fecha_timbrado,omitempty"`
	Total         string     `json:"total,omitempty"`
	Moneda        string     `json:"moneda,omitempty"`
	Llave         string     `json:"idempotency_key,omitempty"`
	Referencia    string     `json:"referencia,omitempty"`
	XMLURL        string     `json:"xml_url,omitempty"`
	PDFURL        *string    `json:"pdf_url"`
	Historial     []Paso     `json:"historial,omitempty"`
	Error         *ErrorInfo `json:"error,omitempty"`
	// Cancelacion es la última solicitud de cancelación del CFDI (spec 009).
	Cancelacion *ResumenCancelacion `json:"cancelacion,omitempty"`
	// Reintento indica que se devolvió un resultado guardado (HTTP 200 en vez de 201).
	Reintento bool `json:"-"`
}

// CustomID es la llave de idempotencia global: se usa como _id de la solicitud y como customid
// en el PAC (D-003).
func CustomID(tenantID, rfc, llave string) string {
	sum := sha256.Sum256([]byte(tenantID + "|" + rfc + "|" + llave))
	return hex.EncodeToString(sum[:])
}

// huella identifica el contenido: el comprobante ya normalizado (prefijos y forma de las listas
// no la cambian).
func huella(c *cfdi.Comprobante) string {
	b, _ := json.Marshal(c) // structs de cadenas: no puede fallar
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func unavailable(cause error) error {
	if e := apperr.As(cause); e.Type != apperr.Internal {
		return e
	}
	return apperr.Wrap(apperr.Unavailable, "storage_unavailable", "Servicio no disponible, reintenta con la misma llave", cause)
}

func info(origen string, err error) *ErrorInfo {
	e := apperr.As(err)
	return &ErrorInfo{Origen: origen, Tipo: e.Type, Codigo: e.Code, Mensaje: e.Message, Detalle: e.Detail, Campos: e.Fields}
}

// Timbrar valida, asigna folio y timbra el comprobante, respetando la idempotencia. Todo
// resultado queda en la bitácora (spec 007, FR-001): los caminos de validación y del PAC
// registran el suyo; las fallas de la plataforma y las solicitudes en curso se registran aquí.
func (s *Service) Timbrar(ctx context.Context, in Entrada) (Resultado, error) {
	ev := Evento{TenantID: in.TenantID, Ambiente: s.Ambiente, SolicitadaAt: s.now(), RFCEmisor: in.RFC,
		Tipo: string(in.Tipo), Llave: in.Llave, Referencia: in.Referencia, CorrelationID: in.CorrelationID,
		TokenLast4: in.TokenLast4, Origen: in.Origen}
	r, err := s.timbrar(ctx, in, ev)
	if err != nil {
		e := apperr.As(err)
		switch {
		case e.Code == "in_progress":
			s.registrarError(ctx, ev, EvEnProceso, "validacion", err)
		case e.Type == apperr.Unavailable || e.Type == apperr.Internal:
			s.registrarError(ctx, ev, EvFallaPlataforma, "plataforma", err)
		}
	}
	return r, err
}

func (s *Service) timbrar(ctx context.Context, in Entrada, ev Evento) (Resultado, error) {
	now := ev.SolicitadaAt

	if !slices.Contains(in.Emisores, in.RFC) {
		err := apperr.New(apperr.Authorization, "emisor_not_authorized", "El emisor no está autorizado para este token")
		s.registrarError(ctx, ev, EvEmisorNoAutorizado, "validacion", err)
		return Resultado{}, err
	}
	if !reLlave.MatchString(in.Llave) {
		err := apperr.Invalid("Idempotency-Key", "obligatoria: 1 a 64 caracteres [A-Za-z0-9_.:-]", "")
		s.registrarError(ctx, ev, EvSolicitudIncompleta, "validacion", err)
		return Resultado{}, err
	}
	if in.Referencia != "" && !reReferencia.MatchString(in.Referencia) {
		err := apperr.Invalid(HeaderReferencia, "opcional: 1 a 64 caracteres [A-Za-z0-9_.:/#-]", "")
		s.registrarError(ctx, ev, EvSolicitudIncompleta, "validacion", err)
		return Resultado{}, err
	}
	c, err := cfdi.Decode(in.Body)
	if err != nil {
		s.registrarError(ctx, ev, EvRechazoValidacion, "validacion", err)
		return Resultado{}, err
	}
	h := huella(c)
	if c.Receptor != nil {
		ev.RFCReceptor = c.Receptor.Rfc
	}
	ev.Moneda = c.Moneda
	if in.Tipo != emisor.Nomina { // la bitácora de nómina no lleva importes del empleado
		ev.Total = c.Total
	}
	id := CustomID(in.TenantID, in.RFC, in.Llave)

	sol, err := s.Solicitudes.Obtener(ctx, id)
	switch {
	case err == nil:
		return s.existente(ctx, sol, h, c, in, ev)
	case !errors.Is(err, ErrNotFound):
		return Resultado{}, unavailable(err)
	}

	serie, err := s.preparar(ctx, c, in, ev)
	if err != nil {
		return Resultado{}, err
	}
	sol = Solicitud{
		ID: id, TenantID: in.TenantID, RFC: in.RFC, Llave: in.Llave, Tipo: in.Tipo, Huella: h,
		Referencia: in.Referencia, RefUnica: RefUnica(in.TenantID, in.RFC, in.Tipo, in.Referencia),
		Estado: Procesando, LeaseHasta: now.Add(Lease), Serie: serie, CreatedAt: now, UpdatedAt: now,
		Historial: []Paso{{PasoRecibida, now}, {PasoValidada, now}},
	}
	if err := s.Solicitudes.Crear(ctx, sol); err != nil {
		if errors.Is(err, ErrReferenciaExiste) {
			return Resultado{}, s.referenciaDuplicada(ctx, sol.RefUnica, in, ev)
		}
		if !errors.Is(err, ErrExists) {
			return Resultado{}, unavailable(err)
		}
		// Otra invocación creó la llave entre la lectura y la inserción.
		prev, err := s.Solicitudes.Obtener(ctx, id)
		if err != nil {
			return Resultado{}, unavailable(err)
		}
		return s.existente(ctx, prev, h, c, in, ev)
	}
	return s.procesar(ctx, sol, c, ev)
}

// referenciaDuplicada rechaza un documento cuya referencia ya tiene otra solicitud activa
// (timbrada, pendiente o en proceso) con otra llave: es el caso de un ticket que el cliente
// reenvía con una llave nueva. Nada se timbra ni se consume folio (spec 008).
func (s *Service) referenciaDuplicada(ctx context.Context, refUnica string, in Entrada, ev Evento) error {
	prev, err := s.Solicitudes.PorReferencia(ctx, refUnica)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return unavailable(err)
	}
	msg := "La referencia " + in.Referencia + " ya se usó en otro " + string(in.Tipo) + " de este emisor"
	detalle := "estado: " + string(prev.Estado) + "; idempotency_key: " + prev.Llave
	if prev.UUID != "" {
		msg += " (UUID " + prev.UUID + ")"
		detalle += "; uuid: " + prev.UUID
		ev.UUID = prev.UUID
	}
	if errors.Is(err, ErrNotFound) {
		// La otra solicitud se rechazó entre el insert y la lectura: el cliente puede reintentar.
		detalle = "la solicitud anterior ya no está activa; reintenta"
	}
	e := apperr.New(apperr.Conflict, "referencia_duplicada", msg).WithDetail(detalle)
	s.registrarError(ctx, ev, EvConflicto, "validacion", e)
	return e
}

// preparar carga el emisor, completa el comprobante (sin folio) y lo valida. Un rechazo aquí no
// se liga a la llave: el cliente puede corregir y reintentar con la misma (D-022).
func (s *Service) preparar(ctx context.Context, c *cfdi.Comprobante, in Entrada, ev Evento) (string, error) {
	em, err := s.Emisores.Get(ctx, in.RFC)
	if errors.Is(err, ErrNotFound) {
		err = apperr.New(apperr.Validation, "emisor_incompleto", "El emisor no está dado de alta")
		s.registrarError(ctx, ev, EvSolicitudIncompleta, "validacion", err)
		return "", err
	}
	if err != nil {
		return "", unavailable(err)
	}
	comp, _ := em.Evaluar(s.now())
	if st := comp[in.Tipo]; !st.Completo {
		fs := apperr.Fields{}
		for _, m := range st.Motivos {
			fs.Add("emisor", m, "")
		}
		err := apperr.New(apperr.Validation, "emisor_incompleto",
			"La configuración del emisor está incompleta para este tipo de documento", fs...)
		s.registrarError(ctx, ev, EvSolicitudIncompleta, "validacion", err)
		return "", err
	}
	serie := *em.Series.Get(in.Tipo)
	c.Completar(cfdi.Datos{Serie: serie, Rfc: em.RFC, Nombre: em.Nombre, RegimenFiscal: *em.RegimenFiscal,
		LugarExpedicion: em.CodigoPostal, Semilla: CustomID(in.TenantID, in.RFC, in.Llave), RegistroPatronal: registro(em)})
	err = s.Validador.Validate(ctx, in.Tipo, c)
	if err == nil {
		err = s.relacionadosPropios(ctx, in.Tipo, c)
	}
	if err != nil {
		if apperr.As(err).Type == apperr.Validation {
			s.registrarError(ctx, ev, EvRechazoValidacion, "validacion", err)
		}
		return "", err
	}
	return serie, nil
}

// existente resuelve una llave ya registrada (FR-007, FR-008).
func (s *Service) existente(ctx context.Context, sol Solicitud, h string, c *cfdi.Comprobante, in Entrada, ev Evento) (Resultado, error) {
	ev.Serie, ev.Folio, ev.UUID = sol.Serie, sol.Folio, sol.UUID
	if sol.Huella != h {
		err := apperr.New(apperr.Conflict, "idempotency_conflict",
			"La llave de idempotencia ya se usó con un comprobante distinto")
		s.registrarError(ctx, ev, EvConflicto, "validacion", err)
		return Resultado{}, err
	}
	now := s.now()
	switch sol.Estado {
	case Timbrada:
		comp, err := s.Comprobantes.PorUUID(ctx, sol.UUID)
		if err != nil {
			return Resultado{}, unavailable(err)
		}
		ev.Evento, ev.Estatus = EvReintento, EstatusExito
		s.registrar(ctx, ev)
		r := s.resultado(ctx, comp, sol)
		r.Reintento = true
		return r, nil
	case Rechazada:
		ev.Evento, ev.Estatus, ev.Error = EvReintento, EstatusError, paraBitacora(ev.Tipo, sol.Error)
		s.registrar(ctx, ev)
		return Resultado{}, sol.Error.Err()
	}
	if sol.LeaseHasta.After(now) {
		return Resultado{}, enProceso()
	}
	tomada, ok, err := s.Solicitudes.Tomar(ctx, sol.ID, now, now.Add(Lease))
	if err != nil {
		return Resultado{}, unavailable(err)
	}
	if !ok {
		return Resultado{}, enProceso()
	}
	_, err = s.preparar(ctx, c, in, ev)
	if err != nil {
		// La validación pasó cuando se creó la llave; si ahora falla (p. ej. cambió el emisor o un
		// catálogo) la solicitud se libera para el siguiente reintento.
		tomada.LeaseHasta = now
		_ = s.Solicitudes.Guardar(ctx, tomada)
		return Resultado{}, err
	}
	return s.procesar(ctx, tomada, c, ev)
}

func enProceso() error {
	return apperr.New(apperr.Conflict, "in_progress",
		fmt.Sprintf("La solicitud con esta llave está en proceso; reintenta en %d segundos", RetryAfter))
}

// procesar asigna folio (una sola vez), timbra y guarda.
func (s *Service) procesar(ctx context.Context, sol Solicitud, c *cfdi.Comprobante, ev Evento) (Resultado, error) {
	if sol.UUID != "" { // pendiente con UUID conocido: solo falta recuperarlo
		ev.Serie, ev.Folio, ev.UUID = sol.Serie, sol.Folio, sol.UUID
		t, ok, err := s.PAC.Recuperar(ctx, sol.UUID)
		if err != nil || !ok {
			return s.pendiente(ctx, sol, sol.UUID, ev, err)
		}
		ev.Evento = EvPendienteResuelto
		return s.finalizar(ctx, sol, c, t, ev)
	}
	if sol.XMLEnviado == "" {
		folio, err := s.Folios.Siguiente(ctx, sol.RFC, sol.Serie, s.now())
		if err != nil {
			return Resultado{}, unavailable(err)
		}
		c.Folio = strconv.FormatInt(folio, 10)
		x, err := c.XML()
		if err != nil {
			return Resultado{}, apperr.Wrap(apperr.Internal, "internal_error", "Error interno", err)
		}
		sol.Folio, sol.XMLEnviado = folio, string(x)
		sol.UpdatedAt = s.now()
		if err := s.Solicitudes.Guardar(ctx, sol); err != nil {
			// El folio queda sin usar; la bitácora lo registra al reintentar con otro folio.
			return Resultado{}, unavailable(err)
		}
	}
	c.Folio = strconv.FormatInt(sol.Folio, 10)
	ev.Serie, ev.Folio = sol.Serie, sol.Folio

	sol.Historial = append(sol.Historial, Paso{PasoEnviada, s.now()})
	t0 := time.Now()
	t, err := s.PAC.Timbrar(ctx, sol.ID, []byte(sol.XMLEnviado))
	if ambiguo(err) {
		// Reintento con el mismo customid: el PAC no puede timbrarlo dos veces (FR-018).
		s.Log.Warn("respuesta ambigua del PAC, reintentando", "customid", sol.ID, "error", err.Error())
		t, err = s.PAC.Timbrar(ctx, sol.ID, []byte(sol.XMLEnviado))
	}
	ev.LatenciaPACms = time.Since(t0).Milliseconds()

	var dup *DuplicadoError
	switch {
	case err == nil:
		ev.Evento = EvTimbrado
	case errors.As(err, &dup):
		dup.UUID = strings.ToUpper(dup.UUID)
		ev.UUID = dup.UUID
		rec, ok, rerr := s.PAC.Recuperar(ctx, dup.UUID)
		if rerr != nil || !ok {
			return s.pendiente(ctx, sol, dup.UUID, ev, rerr)
		}
		t, ev.Evento = rec, EvPendienteResuelto
	case apperr.As(err).Type == apperr.Pac:
		e := info("pac", err)
		sol.Estado, sol.Error, sol.LeaseHasta, sol.UpdatedAt = Rechazada, e, s.now(), s.now()
		sol.Historial = append(sol.Historial, Paso{PasoRechazada, s.now()})
		sol.RefUnica = "" // rechazada: la referencia queda libre para el comprobante corregido
		if gerr := s.Solicitudes.Guardar(ctx, sol); gerr != nil {
			s.Log.Error("no se guardó el rechazo del PAC", "event", "state_write_failed", "customid", sol.ID, "error", gerr.Error())
		}
		ev.Evento, ev.Estatus, ev.Error = EvErrorPAC, EstatusError, paraBitacora(ev.Tipo, e)
		s.registrar(ctx, ev)
		return Resultado{}, err
	default:
		return s.pendiente(ctx, sol, "", ev, err)
	}
	return s.finalizar(ctx, sol, c, t, ev)
}

// ambiguo: no se sabe si el PAC timbró (timeout, 5xx, red).
func ambiguo(err error) bool {
	if err == nil {
		return false
	}
	var dup *DuplicadoError
	return !errors.As(err, &dup) && apperr.As(err).Type != apperr.Pac
}

// pendiente deja la solicitud libre para que el siguiente reintento con la misma llave la
// resuelva. uuid es el del PAC si ya se conoce.
func (s *Service) pendiente(ctx context.Context, sol Solicitud, uuid string, ev Evento, cause error) (Resultado, error) {
	now := s.now()
	sol.Estado, sol.UUID, sol.LeaseHasta, sol.UpdatedAt = Pendiente, uuid, now, now
	sol.Historial = append(sol.Historial, Paso{PasoPendiente, now})
	if err := s.Solicitudes.Guardar(ctx, sol); err != nil {
		s.Log.Error("no se guardó la solicitud pendiente", "event", "state_write_failed", "customid", sol.ID, "error", err.Error())
	}
	msg := ""
	if cause != nil {
		msg = cause.Error()
	}
	s.Log.Warn("timbrado pendiente de confirmar", "event", "pac_pending", "customid", sol.ID, "uuid", uuid, "error", msg)
	ev.Evento, ev.Estatus, ev.UUID = EvErrorPAC, EstatusPendiente, uuid
	ev.Error = &ErrorInfo{Origen: "pac", Tipo: apperr.Unavailable, Codigo: "pac_pending",
		Mensaje: "El PAC no confirmó el timbrado"}
	s.registrar(ctx, ev)
	return Resultado{Estado: Pendiente, UUID: uuid, Emisor: sol.RFC, Tipo: string(sol.Tipo), Serie: sol.Serie,
		Folio: sol.Folio, Llave: sol.Llave, Historial: sol.Historial}, nil
}

// llaveArchivo: cfdi/<rfc>/<aaaa>/<mm>/<uuid>.<ext>, con el mes del timbrado.
func llaveArchivo(rfc, fechaTimbrado, uuid, ext string) string {
	anio, mes := "0000", "00"
	if t, err := time.Parse("2006-01-02T15:04:05", fechaTimbrado); err == nil {
		anio, mes = t.Format("2006"), t.Format("01")
	}
	return fmt.Sprintf("cfdi/%s/%s/%s/%s.%s", rfc, anio, mes, uuid, ext)
}

// finalizar guarda XML, PDF y comprobante, y marca la solicitud como timbrada.
func (s *Service) finalizar(ctx context.Context, sol Solicitud, c *cfdi.Comprobante, t Timbre, ev Evento) (Resultado, error) {
	t.UUID = strings.ToUpper(t.UUID)
	ev.UUID = t.UUID
	xmlKey := llaveArchivo(sol.RFC, t.FechaTimbrado, t.UUID, "xml")
	if err := s.Archivos.Guardar(ctx, xmlKey, t.XML, "application/xml"); err != nil {
		return s.pendiente(ctx, sol, t.UUID, ev, err)
	}
	pdfKey := s.generarPDF(ctx, sol.RFC, sol.Tipo, t)

	comp := Comprobante{
		UUID: t.UUID, TenantID: sol.TenantID, RFC: sol.RFC, Tipo: sol.Tipo, Serie: sol.Serie, Folio: sol.Folio,
		Fecha: c.Fecha, FechaTimbrado: t.FechaTimbrado, Moneda: c.Moneda, Total: c.Total, MetodoPago: c.MetodoPago,
		XMLKey: xmlKey, PDFKey: pdfKey, SolicitudID: sol.ID, Llave: sol.Llave, Referencia: sol.Referencia,
		CreatedAt: s.now(),
	}
	if c.Receptor != nil {
		comp.ReceptorRFC, comp.ReceptorNombre = c.Receptor.Rfc, c.Receptor.Nombre
	}
	for _, g := range c.CfdiRelacionados {
		for _, r := range g.CfdiRelacionado {
			comp.Relacionados = append(comp.Relacionados, Relacionado{UUID: r.UUID, TipoRelacion: g.TipoRelacion})
		}
	}
	if err := s.Comprobantes.Guardar(ctx, comp); err != nil {
		return s.pendiente(ctx, sol, t.UUID, ev, err)
	}

	now := s.now()
	sol.Estado, sol.UUID, sol.Error, sol.LeaseHasta, sol.UpdatedAt = Timbrada, t.UUID, nil, now, now
	sol.Historial = append(sol.Historial, Paso{PasoTimbrada, now})
	if err := s.Solicitudes.Guardar(ctx, sol); err != nil {
		// El comprobante ya está guardado: un reintento lo recupera con el customid.
		s.Log.Error("no se marcó la solicitud como timbrada", "event", "state_write_failed", "customid", sol.ID, "uuid", t.UUID, "error", err.Error())
	}
	ev.Estatus, ev.TimbradaAt = EstatusExito, &now
	s.registrar(ctx, ev)
	return s.resultado(ctx, comp, sol), nil
}

// generarPDF guarda el PDF; si falla, el timbrado sigue siendo exitoso y la consulta lo reintenta.
func (s *Service) generarPDF(ctx context.Context, rfc string, tipo emisor.TipoDoc, t Timbre) string {
	pdf, err := s.Impresor.PDF(ctx, t.XML, tipo)
	if err == nil {
		key := llaveArchivo(rfc, t.FechaTimbrado, t.UUID, "pdf")
		if err = s.Archivos.Guardar(ctx, key, pdf, "application/pdf"); err == nil {
			return key
		}
	}
	s.Log.Warn("PDF pendiente", "uuid", t.UUID, "error", err.Error())
	return ""
}

// resultado arma la respuesta con enlaces temporales.
func (s *Service) resultado(ctx context.Context, comp Comprobante, sol Solicitud) Resultado {
	r := Resultado{Estado: Timbrada, UUID: comp.UUID, Emisor: comp.RFC, Tipo: string(comp.Tipo), Serie: comp.Serie,
		Folio: comp.Folio, FechaTimbrado: comp.FechaTimbrado, Total: comp.Total, Moneda: comp.Moneda,
		Llave: comp.Llave, Referencia: comp.Referencia, Historial: sol.Historial}
	if u, err := s.Archivos.URL(ctx, comp.XMLKey, URLTTL); err == nil {
		r.XMLURL = u
	} else {
		s.Log.Error("no se firmó la URL del XML", "uuid", comp.UUID, "error", err.Error())
	}
	if comp.PDFKey != "" {
		if u, err := s.Archivos.URL(ctx, comp.PDFKey, URLTTL); err == nil {
			r.PDFURL = &u
		}
	}
	if comp.Cancelacion != nil {
		c := *comp.Cancelacion
		c.AcuseURL = s.acuseURL(ctx, c.AcuseKey)
		r.Cancelacion = &c
	}
	return r
}

// registrar escribe en la bitácora con 3 intentos; si fallan, el evento queda en el log con
// event=bitacora_write_failed y la alarma avisa (FR-034, como D-016).
func (s *Service) registrar(ctx context.Context, ev Evento) {
	ev.DuracionMs = s.now().Sub(ev.SolicitadaAt).Milliseconds()
	ev.Responsable = Responsable(ev.Error)
	if s.Metricas != nil {
		s.Metricas.Evento(ev)
	}
	var err error
	for range 3 {
		if err = s.Bitacora.Registrar(ctx, ev); err == nil {
			return
		}
	}
	b, _ := json.Marshal(ev)
	s.Log.Error("no se escribió la bitácora", "event", "bitacora_write_failed", "registro", string(b), "error", err.Error())
}

func (s *Service) registrarError(ctx context.Context, ev Evento, evento, origen string, err error) {
	ev.Evento, ev.Estatus, ev.Error = evento, EstatusError, paraBitacora(ev.Tipo, info(origen, err))
	s.registrar(ctx, ev)
}

// paraBitacora quita de un error de nómina lo que puede traer datos del empleado (constitución:
// la bitácora de nómina no lleva CURP, NSS, cuenta ni importes). El validador pone importes
// calculados en Expected y el PAC puede citar valores del XML en el detalle. La respuesta al
// cliente y la solicitud conservan el error completo.
func paraBitacora(tipo string, e *ErrorInfo) *ErrorInfo {
	if e == nil || tipo != string(emisor.Nomina) {
		return e
	}
	c := *e
	c.Detalle = ""
	if len(e.Campos) > 0 {
		c.Campos = make([]apperr.Field, len(e.Campos))
		for i, f := range e.Campos {
			c.Campos[i] = apperr.Field{Path: f.Path, Reason: f.Reason}
		}
	}
	return &c
}

// registro es el registro patronal configurado del emisor (vacío si no tiene).
func registro(em emisor.Emisor) string {
	if em.RegistroPatronal == nil {
		return ""
	}
	return *em.RegistroPatronal
}
