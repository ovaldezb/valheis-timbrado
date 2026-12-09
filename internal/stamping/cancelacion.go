package stamping

// Cancelación de CFDI (spec 009, D-029): idempotente como el timbrado, con una sola cancelación
// viva por CFDI, consulta previa del estatus ante el SAT y seguimiento hasta que el SAT confirma.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/emisor"
)

// EstadoCancelacion es el estado de una solicitud de cancelación.
type EstadoCancelacion string

// Estados de una cancelación.
const (
	// CancProcesando: una invocación la tiene tomada (lease).
	CancProcesando EstadoCancelacion = "procesando"
	// CancPendiente: no se sabe si el PAC la recibió, o el SAT aún no registra el CFDI (205). El
	// seguimiento la reintenta sola; el cliente también puede reintentar con la misma llave.
	CancPendiente EstadoCancelacion = "pendiente"
	// CancEnProceso: el SAT recibió la solicitud (201) y espera la respuesta del receptor o el plazo.
	CancEnProceso EstadoCancelacion = "en_proceso"
	// CancCancelada: el SAT confirma el CFDI como cancelado.
	CancCancelada EstadoCancelacion = "cancelada"
	// CancRechazada: el PAC o el SAT rechazaron la solicitud, o el receptor no la aceptó.
	CancRechazada EstadoCancelacion = "rechazada"
)

// OperacionCancelacion marca los eventos de la bitácora de esta spec.
const OperacionCancelacion = "cancelacion"

// Pasos del historial de una cancelación (además de recibida, enviada_pac y pendiente).
const (
	PasoEnProceso = "en_proceso"
	PasoCancelada = "cancelada"
)

// Valores del servicio de consulta del SAT.
const (
	SATVigente        = "Vigente"
	SATCancelado      = "Cancelado"
	SATNoCancelable   = "No cancelable"
	SATEnProceso      = "En proceso"
	SATSolRechazada   = "Solicitud rechazada"
	SATNoEncontrado   = "No Encontrado"
	motivoSustitucion = "01"
)

// Motivos de cancelación del SAT. Solo el 01 lleva folio de sustitución.
var Motivos = map[string]string{
	"01": "Comprobante emitido con errores con relación",
	"02": "Comprobante emitido con errores sin relación",
	"03": "No se llevó a cabo la operación",
	"04": "Operación nominativa relacionada en una factura global",
}

// codigosCancelacion son los códigos de folio del SAT que devuelve el PAC al cancelar.
var codigosCancelacion = map[string]string{
	"201": "Solicitud de cancelación exitosa",
	"202": "Folio fiscal previamente cancelado",
	"203": "El folio fiscal no corresponde al emisor",
	"204": "El folio fiscal no es aplicable a cancelación",
	"205": "El SAT todavía no registra el folio fiscal",
	"206": "El UUID no corresponde a un CFDI del sector primario",
	"207": "No se especificó el motivo o el motivo no es válido",
	"208": "El folio de sustitución es inválido",
	"209": "El folio de sustitución no es requerido",
	"210": "La fecha de cancelación es mayor a la de declaración",
	"211": "Se excedió el límite de cancelación de la factura global",
	"212": "La relación no es válida o no existe",
	"300": "Usuario no válido ante el SAT",
	"301": "XML mal formado",
	"302": "Sello mal formado",
	"304": "Certificado revocado o caduco",
	"305": "Certificado inválido",
	"309": "Certificado inválido",
	"310": "CSD inválido",
	"311": "Motivo inválido",
	"312": "UUID no relacionado",
}

// MensajeCodigo describe un código de folio del SAT.
func MensajeCodigo(codigo string) string {
	if m, ok := codigosCancelacion[codigo]; ok {
		return m
	}
	return "Código del SAT " + codigo
}

// ErrCancelacionActiva: otra cancelación del mismo CFDI está viva (pendiente, en proceso o ya
// cancelada).
var ErrCancelacionActiva = errors.New("el CFDI ya tiene una cancelación activa")

// EstatusSAT es la respuesta del servicio de consulta de CFDI del SAT.
type EstatusSAT struct {
	CodigoEstatus      string    `bson:"codigo_estatus" json:"codigo_estatus"`
	Estado             string    `bson:"estado" json:"estado"`
	EsCancelable       string    `bson:"es_cancelable" json:"es_cancelable"`
	EstatusCancelacion string    `bson:"estatus_cancelacion,omitempty" json:"estatus_cancelacion,omitempty"`
	ValidacionEFOS     string    `bson:"validacion_efos,omitempty" json:"validacion_efos,omitempty"`
	ConsultadoAt       time.Time `bson:"consultado_at" json:"consultado_at"`
}

// ConsultaSAT son los datos de la expresión impresa que pide el SAT.
type ConsultaSAT struct {
	RFCEmisor, RFCReceptor, Total, UUID string
	// Sello8 son los últimos 8 caracteres del sello del emisor.
	Sello8 string
}

// AcusePAC es la respuesta del PAC a una solicitud de cancelación: el código de folio del SAT y
// el acuse firmado (vacío cuando el PAC rechazó sin acuse).
type AcusePAC struct {
	Codigo  string
	Mensaje string
	Acuse   []byte
}

// RelacionadoSAT es un CFDI que relaciona al que se quiere cancelar.
type RelacionadoSAT struct {
	UUID        string `json:"uuid"`
	RFCEmisor   string `json:"rfc_emisor"`
	RFCReceptor string `json:"rfc_receptor"`
}

// Cancelador cancela con el PAC y consulta al SAT. Cancelar devuelve error apperr Pac para un
// rechazo sin código de folio y cualquier otro error si la respuesta es ambigua.
type Cancelador interface {
	Cancelar(ctx context.Context, rfc, uuid, motivo, folioSustitucion string) (AcusePAC, error)
	EstatusSAT(ctx context.Context, q ConsultaSAT) (EstatusSAT, error)
	// Relacionados devuelve los CFDI que relacionan al dado (los que impiden cancelarlo).
	Relacionados(ctx context.Context, rfc, uuid string) ([]RelacionadoSAT, error)
}

// Cancelacion es una solicitud de cancelación (tenant + emisor + Idempotency-Key).
type Cancelacion struct {
	ID               string            `bson:"_id"`
	TenantID         string            `bson:"tenant_id"`
	RFC              string            `bson:"rfc"`
	UUID             string            `bson:"uuid"`
	Tipo             emisor.TipoDoc    `bson:"tipo"`
	Llave            string            `bson:"llave"`
	Motivo           string            `bson:"motivo"`
	FolioSustitucion string            `bson:"folio_sustitucion,omitempty"`
	Huella           string            `bson:"huella"`
	Estado           EstadoCancelacion `bson:"estado"`
	// Activa existe (con el UUID) mientras la cancelación no esté rechazada: un índice único
	// disperso impide dos cancelaciones vivas del mismo CFDI.
	Activa      string `bson:"activa,omitempty"`
	ReceptorRFC string `bson:"receptor_rfc"`
	Total       string `bson:"total"`
	Sello8      string `bson:"sello8,omitempty"`
	CodigoSAT   string `bson:"codigo_sat,omitempty"`
	// Estatus es la última consulta al SAT.
	Estatus  *EstatusSAT `bson:"estatus_sat,omitempty"`
	AcuseKey string      `bson:"acuse_key,omitempty"`
	// AcuseXML guarda el acuse solo si no se pudo escribir en S3, para no perderlo.
	AcuseXML string     `bson:"acuse_xml,omitempty"`
	Error    *ErrorInfo `bson:"error,omitempty"`
	// ProximaConsulta es cuándo la revisa el seguimiento; nil si ya no se sigue.
	ProximaConsulta *time.Time `bson:"proxima_consulta,omitempty"`
	Consultas       int        `bson:"consultas"`
	LeaseHasta      time.Time  `bson:"lease_hasta"`
	Historial       []Paso     `bson:"historial"`
	CorrelationID   string     `bson:"correlation_id"`
	TokenLast4      string     `bson:"token_last4,omitempty"`
	CreatedAt       time.Time  `bson:"created_at"`
	UpdatedAt       time.Time  `bson:"updated_at"`
	CanceladaAt     *time.Time `bson:"cancelada_at,omitempty"`
}

// CancelacionRepo guarda las cancelaciones.
type CancelacionRepo interface {
	// Crear inserta; ErrExists si la llave ya existe y ErrCancelacionActiva si el CFDI ya tiene
	// otra cancelación activa.
	Crear(ctx context.Context, c Cancelacion) error
	Obtener(ctx context.Context, id string) (Cancelacion, error)
	// Activa devuelve la cancelación activa del UUID; ErrNotFound si no hay.
	Activa(ctx context.Context, uuid string) (Cancelacion, error)
	// Tomar adquiere la cancelación (procesando, pendiente o en proceso) si su lease venció;
	// solo cambia el lease.
	Tomar(ctx context.Context, id string, now, hasta time.Time) (Cancelacion, bool, error)
	Guardar(ctx context.Context, c Cancelacion) error
	// PorSeguir devuelve hasta limit cancelaciones pendientes o en proceso con
	// proxima_consulta <= now, de la más atrasada a la más reciente.
	PorSeguir(ctx context.Context, now time.Time, limit int) ([]Cancelacion, error)
}

// ResumenCancelacion es lo que el comprobante guarda de su última cancelación.
type ResumenCancelacion struct {
	Estado           EstadoCancelacion `bson:"estado" json:"estado"`
	Motivo           string            `bson:"motivo" json:"motivo"`
	FolioSustitucion string            `bson:"folio_sustitucion,omitempty" json:"folio_sustitucion,omitempty"`
	Llave            string            `bson:"llave" json:"idempotency_key"`
	SolicitadaAt     time.Time         `bson:"solicitada_at" json:"solicitada_at"`
	CanceladaAt      *time.Time        `bson:"cancelada_at,omitempty" json:"cancelada_at,omitempty"`
	AcuseKey         string            `bson:"acuse_key,omitempty" json:"-"`
	AcuseURL         *string           `bson:"-" json:"acuse_url,omitempty"`
}

// EntradaCancelacion es una solicitud de cancelación ya autenticada.
type EntradaCancelacion struct {
	TenantID      string
	Emisores      []string
	UUID          string
	Llave         string
	Body          []byte
	CorrelationID string
	TokenLast4    string
	Origen        *Origen
}

// ResultadoCancelacion es la respuesta de la cancelación.
type ResultadoCancelacion struct {
	Estado           EstadoCancelacion `json:"estado"`
	UUID             string            `json:"uuid"`
	Emisor           string            `json:"emisor"`
	Tipo             string            `json:"tipo"`
	Motivo           string            `json:"motivo"`
	FolioSustitucion string            `json:"folio_sustitucion,omitempty"`
	Llave            string            `json:"idempotency_key"`
	CodigoSAT        string            `json:"codigo_sat,omitempty"`
	MensajeSAT       string            `json:"mensaje_sat,omitempty"`
	EstatusSAT       *EstatusSAT       `json:"estatus_sat,omitempty"`
	AcuseURL         *string           `json:"acuse_url"`
	SolicitadaAt     time.Time         `json:"solicitada_at"`
	CanceladaAt      *time.Time        `json:"cancelada_at,omitempty"`
	Historial        []Paso            `json:"historial"`
	Error            *ErrorInfo        `json:"error,omitempty"`
	// Reintento indica que se devolvió un resultado guardado.
	Reintento bool `json:"-"`
}

var (
	reUUID          = regexp.MustCompile(`^[0-9A-F]{8}-[0-9A-F]{4}-[0-9A-F]{4}-[0-9A-F]{4}-[0-9A-F]{12}$`)
	reInicioCFDI    = regexp.MustCompile(`<(?:[A-Za-z0-9_]+:)?Comprobante\b[^>]*>`)
	reSelloEmisor   = regexp.MustCompile(`\sSello="([^"]*)"`)
	errSinSello     = errors.New("el XML no tiene el sello del emisor")
	intervalosSAT   = []time.Duration{10 * time.Minute, 15 * time.Minute, 15 * time.Minute, 15 * time.Minute}
	plazoSeguir     = 7 * 24 * time.Hour
	esperaSinRegSAT = 6 * time.Hour
	esperaAmbigua   = 15 * time.Minute
)

// IDCancelacion es el _id de la cancelación: tenant + emisor + llave, separado del timbrado para
// que la misma llave pueda usarse en un timbrado y en una cancelación.
func IDCancelacion(tenantID, rfc, llave string) string {
	sum := sha256.Sum256([]byte("cancelacion|" + tenantID + "|" + rfc + "|" + llave))
	return hex.EncodeToString(sum[:])
}

func huellaCancelacion(uuid, motivo, folio string) string {
	sum := sha256.Sum256([]byte(uuid + "|" + motivo + "|" + folio))
	return hex.EncodeToString(sum[:])
}

type cuerpoCancelacion struct {
	Motivo           string `json:"motivo"`
	FolioSustitucion string `json:"folio_sustitucion"`
}

// decodeCancelacion valida el cuerpo: motivo del catálogo y folio de sustitución solo con 01.
func decodeCancelacion(body []byte, uuid string) (cuerpoCancelacion, error) {
	var c cuerpoCancelacion
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return c, apperr.New(apperr.Validation, "invalid_body",
			"El cuerpo debe ser un JSON con motivo y, si el motivo es 01, folio_sustitucion")
	}
	c.FolioSustitucion = strings.ToUpper(strings.TrimSpace(c.FolioSustitucion))
	var fs apperr.Fields
	if _, ok := Motivos[c.Motivo]; !ok {
		fs.Add("motivo", "obligatorio, del catálogo de motivos de cancelación del SAT", "01, 02, 03 o 04")
	}
	switch {
	case c.Motivo == motivoSustitucion && c.FolioSustitucion == "":
		fs.Add("folio_sustitucion", "obligatorio con el motivo 01", "UUID del CFDI que sustituye")
	case c.Motivo != motivoSustitucion && c.FolioSustitucion != "":
		fs.Add("folio_sustitucion", "solo se envía con el motivo 01", "")
	case c.FolioSustitucion != "" && !reUUID.MatchString(c.FolioSustitucion):
		fs.Add("folio_sustitucion", "no es un UUID", "8-4-4-4-12 caracteres hexadecimales")
	case c.FolioSustitucion != "" && c.FolioSustitucion == uuid:
		fs.Add("folio_sustitucion", "no puede ser el mismo CFDI que se cancela", "")
	}
	return c, fs.Err()
}

// Sello8 devuelve los últimos 8 caracteres del sello del emisor de un CFDI timbrado.
func Sello8(xml []byte) (string, error) {
	inicio := reInicioCFDI.Find(xml)
	if inicio == nil {
		return "", errSinSello
	}
	m := reSelloEmisor.FindSubmatch(inicio)
	if m == nil || len(m[1]) < 8 {
		return "", errSinSello
	}
	return string(m[1][len(m[1])-8:]), nil
}

func (s *Service) consultaSAT(ctx context.Context, comp Comprobante) (ConsultaSAT, error) {
	xml, err := s.Archivos.Leer(ctx, comp.XMLKey)
	if err != nil {
		return ConsultaSAT{}, err
	}
	sello, err := Sello8(xml)
	if err != nil {
		return ConsultaSAT{}, err
	}
	return ConsultaSAT{RFCEmisor: comp.RFC, RFCReceptor: comp.ReceptorRFC, Total: comp.Total, UUID: comp.UUID, Sello8: sello}, nil
}

// Cancelar solicita la cancelación de un CFDI timbrado por esta plataforma. Todo resultado queda
// en la bitácora con operacion=cancelacion.
func (s *Service) Cancelar(ctx context.Context, in EntradaCancelacion) (ResultadoCancelacion, error) {
	ev := Evento{TenantID: in.TenantID, Ambiente: s.Ambiente, SolicitadaAt: s.now(), UUID: strings.ToUpper(in.UUID),
		Llave: in.Llave, CorrelationID: in.CorrelationID, TokenLast4: in.TokenLast4, Origen: in.Origen,
		Operacion: OperacionCancelacion}
	r, err := s.cancelar(ctx, in, ev)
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

func (s *Service) cancelar(ctx context.Context, in EntradaCancelacion, ev Evento) (ResultadoCancelacion, error) {
	rechazo := func(err error) (ResultadoCancelacion, error) {
		s.registrarError(ctx, ev, EvCancelacionRechazada, "validacion", err)
		return ResultadoCancelacion{}, err
	}
	uuid := ev.UUID
	if !reUUID.MatchString(uuid) {
		return rechazo(apperr.Invalid("uuid", "no es un UUID", "8-4-4-4-12 caracteres hexadecimales"))
	}
	if !reLlave.MatchString(in.Llave) {
		return rechazo(apperr.Invalid("Idempotency-Key", "obligatoria: 1 a 64 caracteres [A-Za-z0-9_.:-]", ""))
	}
	req, err := decodeCancelacion(in.Body, uuid)
	if err != nil {
		return rechazo(err)
	}
	comp, err := s.Comprobantes.PorUUID(ctx, uuid)
	switch {
	case errors.Is(err, ErrNotFound):
		return rechazo(noEncontrado())
	case err != nil:
		return ResultadoCancelacion{}, unavailable(err)
	case !slices.Contains(in.Emisores, comp.RFC):
		return rechazo(noEncontrado()) // FR-024: no se revela que existe
	}
	ev.RFCEmisor, ev.RFCReceptor, ev.Tipo, ev.Serie, ev.Folio, ev.Moneda = comp.RFC, comp.ReceptorRFC,
		string(comp.Tipo), comp.Serie, comp.Folio, comp.Moneda
	if comp.Tipo != emisor.Nomina {
		ev.Total = comp.Total
	}

	id := IDCancelacion(in.TenantID, comp.RFC, in.Llave)
	h := huellaCancelacion(uuid, req.Motivo, req.FolioSustitucion)
	prev, err := s.Cancelaciones.Obtener(ctx, id)
	switch {
	case err == nil:
		return s.cancelacionExistente(ctx, prev, h, ev)
	case !errors.Is(err, ErrNotFound):
		return ResultadoCancelacion{}, unavailable(err)
	}
	if err := s.validarSustitucion(ctx, comp, req); err != nil {
		if apperr.As(err).Type == apperr.Validation {
			return rechazo(err)
		}
		return ResultadoCancelacion{}, err
	}

	now := s.now()
	c := Cancelacion{ID: id, TenantID: in.TenantID, RFC: comp.RFC, UUID: uuid, Tipo: comp.Tipo, Llave: in.Llave,
		Motivo: req.Motivo, FolioSustitucion: req.FolioSustitucion, Huella: h, Estado: CancProcesando, Activa: uuid,
		ReceptorRFC: comp.ReceptorRFC, Total: comp.Total, LeaseHasta: now.Add(Lease), Historial: []Paso{{PasoRecibida, now}},
		CorrelationID: in.CorrelationID, TokenLast4: in.TokenLast4, CreatedAt: now, UpdatedAt: now}

	// Consulta previa al SAT. No liga la llave: si el CFDI no se puede cancelar, el cliente cancela
	// primero los relacionados y reintenta con la misma llave.
	if q, err := s.consultaSAT(ctx, comp); err != nil {
		s.Log.Warn("sin consulta previa al SAT", "uuid", uuid, "error", err.Error())
	} else {
		c.Sello8 = q.Sello8
		st, err := s.Cancelador.EstatusSAT(ctx, q)
		switch {
		case err != nil:
			s.Log.Warn("el SAT no respondió la consulta previa", "uuid", uuid, "error", err.Error())
		case st.Estado == SATVigente && st.EsCancelable == SATNoCancelable:
			return rechazo(s.noCancelable(ctx, comp))
		default:
			c.Estatus = &st
		}
	}

	if err := s.Cancelaciones.Crear(ctx, c); err != nil {
		switch {
		case errors.Is(err, ErrCancelacionActiva):
			return ResultadoCancelacion{}, s.cancelacionActiva(ctx, uuid, ev)
		case errors.Is(err, ErrExists): // otra invocación creó la llave entre la lectura y la inserción
			prev, err := s.Cancelaciones.Obtener(ctx, id)
			if err != nil {
				return ResultadoCancelacion{}, unavailable(err)
			}
			return s.cancelacionExistente(ctx, prev, h, ev)
		}
		return ResultadoCancelacion{}, unavailable(err)
	}
	if c.Estatus != nil && c.Estatus.Estado == SATCancelado {
		// Ya estaba cancelado ante el SAT (p. ej. desde su portal): se registra sin llamar al PAC.
		return s.cancelada(ctx, c, ev), nil
	}
	return final(s.enviarCancelacion(ctx, c, ev))
}

// noCancelable explica por qué el SAT no deja cancelar: los CFDI que lo relacionan.
func (s *Service) noCancelable(ctx context.Context, comp Comprobante) error {
	detalle := "el SAT lo reporta como No cancelable"
	if rel, err := s.Cancelador.Relacionados(ctx, comp.RFC, comp.UUID); err != nil {
		s.Log.Warn("no se consultaron los CFDI relacionados", "uuid", comp.UUID, "error", err.Error())
	} else if len(rel) > 0 {
		uuids := make([]string, len(rel))
		for i, r := range rel {
			uuids[i] = r.UUID
		}
		detalle = "CFDI relacionados vigentes: " + strings.Join(uuids, ", ")
	}
	return apperr.New(apperr.Conflict, "no_cancelable",
		"El CFDI no se puede cancelar mientras tenga CFDI relacionados vigentes (pagos, notas de crédito, sustituciones); cancélalos primero").
		WithDetail(detalle)
}

// validarSustitucion revisa el folio de sustitución cuando lo emitió esta plataforma: mismo
// emisor, que relacione al original con TipoRelacion 04 y que no esté cancelado. Un UUID
// desconocido no se valida (pudo timbrarse con otro PAC); el SAT lo revisa (código 208).
func (s *Service) validarSustitucion(ctx context.Context, comp Comprobante, req cuerpoCancelacion) error {
	if req.FolioSustitucion == "" {
		return nil
	}
	sus, err := s.Comprobantes.PorUUID(ctx, req.FolioSustitucion)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return unavailable(err)
	}
	var fs apperr.Fields
	if sus.RFC != comp.RFC {
		fs.Add("folio_sustitucion", "el CFDI sustituto es de otro emisor", comp.RFC)
	}
	if !slices.Contains(sus.Relacionados, Relacionado{UUID: comp.UUID, TipoRelacion: "04"}) {
		fs.Add("folio_sustitucion", "el CFDI sustituto debe relacionar al que se cancela con TipoRelacion 04", comp.UUID)
	}
	if sus.Cancelacion != nil && sus.Cancelacion.Estado == CancCancelada {
		fs.Add("folio_sustitucion", "el CFDI sustituto está cancelado", "")
	}
	return fs.Err()
}

// cancelacionActiva rechaza una cancelación con otra llave cuando el CFDI ya tiene una viva.
func (s *Service) cancelacionActiva(ctx context.Context, uuid string, ev Evento) error {
	prev, err := s.Cancelaciones.Activa(ctx, uuid)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return unavailable(err)
	}
	var e *apperr.Error
	switch {
	case errors.Is(err, ErrNotFound): // se rechazó entre el insert y la lectura
		e = apperr.New(apperr.Conflict, "cancelacion_en_curso", "Otra cancelación de este CFDI acaba de terminar; reintenta")
	case prev.Estado == CancCancelada:
		e = apperr.New(apperr.Conflict, "ya_cancelado", "El CFDI ya está cancelado").
			WithDetail("idempotency_key: " + prev.Llave)
	default:
		e = apperr.New(apperr.Conflict, "cancelacion_en_curso", "El CFDI ya tiene una cancelación en curso").
			WithDetail("estado: " + string(prev.Estado) + "; idempotency_key: " + prev.Llave)
	}
	s.registrarError(ctx, ev, EvConflicto, "validacion", e)
	return e
}

// cancelacionExistente resuelve una llave ya registrada.
func (s *Service) cancelacionExistente(ctx context.Context, c Cancelacion, h string, ev Evento) (ResultadoCancelacion, error) {
	if c.Huella != h {
		err := apperr.New(apperr.Conflict, "idempotency_conflict",
			"La llave de idempotencia ya se usó con otra cancelación")
		s.registrarError(ctx, ev, EvConflicto, "validacion", err)
		return ResultadoCancelacion{}, err
	}
	now := s.now()
	switch c.Estado {
	case CancRechazada:
		ev.Evento, ev.Estatus, ev.Error = EvReintento, EstatusError, paraBitacora(ev.Tipo, c.Error)
		s.registrar(ctx, ev)
		return ResultadoCancelacion{}, c.Error.Err()
	case CancCancelada, CancEnProceso:
		ev.Evento, ev.Estatus = EvReintento, EstatusExito
		s.registrar(ctx, ev)
		r := s.resultadoCancelacion(ctx, c)
		r.Reintento = true
		return r, nil
	}
	if c.LeaseHasta.After(now) {
		return ResultadoCancelacion{}, enProceso()
	}
	tomada, ok, err := s.Cancelaciones.Tomar(ctx, c.ID, now, now.Add(Lease))
	if err != nil {
		return ResultadoCancelacion{}, unavailable(err)
	}
	if !ok {
		return ResultadoCancelacion{}, enProceso()
	}
	return final(s.reanudar(ctx, tomada, ev))
}

// reanudar retoma una cancelación pendiente: antes de reenviarla consulta al SAT, por si el PAC sí
// la recibió.
func (s *Service) reanudar(ctx context.Context, c Cancelacion, ev Evento) ResultadoCancelacion {
	if c.Sello8 != "" {
		st, err := s.Cancelador.EstatusSAT(ctx, s.consultaDe(c))
		if err == nil {
			c.Estatus = &st
			switch {
			case st.Estado == SATCancelado:
				return s.cancelada(ctx, c, ev)
			case st.EstatusCancelacion == SATEnProceso:
				return s.enProcesoSAT(ctx, c, ev)
			}
		}
	}
	return s.enviarCancelacion(ctx, c, ev)
}

func (s *Service) consultaDe(c Cancelacion) ConsultaSAT {
	return ConsultaSAT{RFCEmisor: c.RFC, RFCReceptor: c.ReceptorRFC, Total: c.Total, UUID: c.UUID, Sello8: c.Sello8}
}

// enviarCancelacion manda la solicitud al PAC e interpreta el código de folio del SAT.
func (s *Service) enviarCancelacion(ctx context.Context, c Cancelacion, ev Evento) ResultadoCancelacion {
	c.Historial = append(c.Historial, Paso{PasoEnviada, s.now()})
	t0 := time.Now()
	a, err := s.Cancelador.Cancelar(ctx, c.RFC, c.UUID, c.Motivo, c.FolioSustitucion)
	ev.LatenciaPACms = time.Since(t0).Milliseconds()
	if err != nil {
		if apperr.As(err).Type == apperr.Pac {
			return s.rechazarCancelacion(ctx, c, info("pac", err), ev)
		}
		s.Log.Warn("cancelación sin respuesta del PAC", "event", "cancel_pending", "uuid", c.UUID, "error", err.Error())
		return s.pendienteCancelacion(ctx, c, ev, esperaAmbigua, &ErrorInfo{Origen: "pac", Tipo: apperr.Unavailable,
			Codigo: "pac_pending", Mensaje: "El PAC no confirmó la solicitud de cancelación; se reintenta automáticamente"})
	}
	c.CodigoSAT = a.Codigo
	if len(a.Acuse) > 0 {
		s.guardarAcuse(ctx, &c, a.Acuse)
	}
	switch a.Codigo {
	case "201":
		if c.Sello8 != "" {
			if st, err := s.Cancelador.EstatusSAT(ctx, s.consultaDe(c)); err == nil {
				c.Estatus = &st
				if st.Estado == SATCancelado {
					return s.cancelada(ctx, c, ev)
				}
			}
		}
		return s.enProcesoSAT(ctx, c, ev)
	case "202":
		return s.cancelada(ctx, c, ev)
	case "205":
		return s.pendienteCancelacion(ctx, c, ev, esperaSinRegSAT, &ErrorInfo{Origen: "pac", Tipo: apperr.Unavailable,
			Codigo: "sat_sin_registro", Mensaje: "El SAT todavía no registra el CFDI (puede tardar hasta 72 h tras el timbrado); se reintenta automáticamente",
			Detalle: "SAT 205"})
	}
	codigo := "cancelacion_rechazada"
	if strings.HasPrefix(a.Codigo, "3") {
		codigo = "csd_cancelacion" // usuario o certificado ante el SAT: se corrige en la configuración
	}
	msg := MensajeCodigo(a.Codigo)
	detalle := "SAT " + a.Codigo
	if a.Mensaje != "" {
		detalle += ": " + a.Mensaje
	}
	return s.rechazarCancelacion(ctx, c, &ErrorInfo{Origen: "pac", Tipo: apperr.Pac, Codigo: codigo,
		Mensaje: "El SAT rechazó la cancelación: " + msg, Detalle: detalle}, ev)
}

// guardarAcuse escribe el acuse en S3 junto al XML; si falla, lo conserva en la base.
func (s *Service) guardarAcuse(ctx context.Context, c *Cancelacion, acuse []byte) {
	key := fmt.Sprintf("cfdi/%s/%s/%s-cancelacion-%s.xml", c.RFC, s.now().In(zonaMX).Format("2006/01"), c.UUID, c.ID[:12])
	if err := s.Archivos.Guardar(ctx, key, acuse, "application/xml"); err != nil {
		s.Log.Error("no se guardó el acuse en S3; queda en la base", "event", "acuse_write_failed", "uuid", c.UUID, "error", err.Error())
		c.AcuseXML = string(acuse)
		return
	}
	c.AcuseKey, c.AcuseXML = key, ""
}

func (s *Service) enProcesoSAT(ctx context.Context, c Cancelacion, ev Evento) ResultadoCancelacion {
	now := s.now()
	if c.Estado != CancEnProceso {
		c.Historial = append(c.Historial, Paso{PasoEnProceso, now})
	}
	c.Estado, c.Error = CancEnProceso, nil
	c.ProximaConsulta = ptrTime(now.Add(intervalo(c.Consultas)))
	s.guardarCancelacion(ctx, c)
	ev.Evento, ev.Estatus = EvCancelacionSolicitada, EstatusExito
	s.registrar(ctx, ev)
	return s.resultadoCancelacion(ctx, c)
}

func (s *Service) cancelada(ctx context.Context, c Cancelacion, ev Evento) ResultadoCancelacion {
	now := s.now()
	c.Estado, c.Error, c.ProximaConsulta, c.CanceladaAt, c.LeaseHasta = CancCancelada, nil, nil, &now, now
	c.Historial = append(c.Historial, Paso{PasoCancelada, now})
	s.guardarCancelacion(ctx, c)
	ev.Evento, ev.Estatus = EvCancelado, EstatusExito
	s.registrar(ctx, ev)
	return s.resultadoCancelacion(ctx, c)
}

func (s *Service) pendienteCancelacion(ctx context.Context, c Cancelacion, ev Evento, espera time.Duration, e *ErrorInfo) ResultadoCancelacion {
	now := s.now()
	c.Estado, c.Error, c.LeaseHasta = CancPendiente, e, now
	c.ProximaConsulta = ptrTime(now.Add(espera))
	c.Historial = append(c.Historial, Paso{PasoPendiente, now})
	s.guardarCancelacion(ctx, c)
	ev.Evento, ev.Estatus, ev.Error = EvCancelacionPendiente, EstatusPendiente, e
	s.registrar(ctx, ev)
	return s.resultadoCancelacion(ctx, c)
}

// rechazarCancelacion es definitivo para la llave y libera el CFDI para otra cancelación.
func (s *Service) rechazarCancelacion(ctx context.Context, c Cancelacion, e *ErrorInfo, ev Evento) ResultadoCancelacion {
	now := s.now()
	c.Estado, c.Error, c.Activa, c.ProximaConsulta, c.LeaseHasta = CancRechazada, e, "", nil, now
	c.Historial = append(c.Historial, Paso{PasoRechazada, now})
	s.guardarCancelacion(ctx, c)
	ev.Evento, ev.Estatus, ev.Error = EvCancelacionRechazada, EstatusError, paraBitacora(ev.Tipo, e)
	s.registrar(ctx, ev)
	return s.resultadoCancelacion(ctx, c)
}

// guardarCancelacion persiste la cancelación y el resumen del comprobante. Un fallo queda en el
// log (state_write_failed): el SAT ya respondió y el seguimiento o un reintento lo corrige.
func (s *Service) guardarCancelacion(ctx context.Context, c Cancelacion) {
	c.UpdatedAt = s.now()
	if err := s.Cancelaciones.Guardar(ctx, c); err != nil {
		s.Log.Error("no se guardó la cancelación", "event", "state_write_failed", "uuid", c.UUID, "estado", string(c.Estado), "error", err.Error())
	}
	r := ResumenCancelacion{Estado: c.Estado, Motivo: c.Motivo, FolioSustitucion: c.FolioSustitucion, Llave: c.Llave,
		SolicitadaAt: c.CreatedAt, CanceladaAt: c.CanceladaAt, AcuseKey: c.AcuseKey}
	if err := s.Comprobantes.ActualizarCancelacion(ctx, c.UUID, r); err != nil {
		s.Log.Error("no se actualizó la cancelación del comprobante", "event", "state_write_failed", "uuid", c.UUID, "error", err.Error())
	}
}

func (s *Service) acuseURL(ctx context.Context, key string) *string {
	if key == "" {
		return nil
	}
	u, err := s.Archivos.URL(ctx, key, URLTTL)
	if err != nil {
		s.Log.Error("no se firmó la URL del acuse", "key", key, "error", err.Error())
		return nil
	}
	return &u
}

func (s *Service) resultadoCancelacion(ctx context.Context, c Cancelacion) ResultadoCancelacion {
	r := ResultadoCancelacion{Estado: c.Estado, UUID: c.UUID, Emisor: c.RFC, Tipo: string(c.Tipo), Motivo: c.Motivo,
		FolioSustitucion: c.FolioSustitucion, Llave: c.Llave, CodigoSAT: c.CodigoSAT, EstatusSAT: c.Estatus,
		AcuseURL: s.acuseURL(ctx, c.AcuseKey), SolicitadaAt: c.CreatedAt, CanceladaAt: c.CanceladaAt,
		Historial: c.Historial, Error: c.Error}
	if c.CodigoSAT != "" {
		r.MensajeSAT = MensajeCodigo(c.CodigoSAT)
	}
	return r
}

// final convierte una cancelación rechazada en el error para el cliente.
func final(r ResultadoCancelacion) (ResultadoCancelacion, error) {
	if r.Estado == CancRechazada && r.Error != nil {
		return ResultadoCancelacion{}, r.Error.Err()
	}
	return r, nil
}

// EstatusSATDe consulta en línea el estatus de un CFDI de la plataforma ante el SAT.
func (s *Service) EstatusSATDe(ctx context.Context, a Acceso, uuid string) (EstatusSAT, error) {
	comp, err := s.comprobante(ctx, a, func() (Comprobante, error) { return s.Comprobantes.PorUUID(ctx, strings.ToUpper(uuid)) })
	if err != nil {
		return EstatusSAT{}, err
	}
	q, err := s.consultaSAT(ctx, comp)
	if err != nil {
		return EstatusSAT{}, apperr.Wrap(apperr.Unavailable, "storage_unavailable", "No se pudo leer el XML del comprobante", err)
	}
	st, err := s.Cancelador.EstatusSAT(ctx, q)
	if err != nil {
		if e := apperr.As(err); e.Type != apperr.Internal {
			return EstatusSAT{}, e
		}
		return EstatusSAT{}, apperr.Wrap(apperr.Unavailable, "sat_unavailable", "El servicio de consulta del SAT no respondió", err)
	}
	return st, nil
}

// MaxSeguimiento es cuántas cancelaciones revisa una ejecución del seguimiento.
const MaxSeguimiento = 50

// SeguirCancelaciones revisa las cancelaciones pendientes o en proceso que tocan: consulta al SAT
// y, si siguen pendientes, reintenta la solicitud. Devuelve cuántas revisó. Se detiene antes si
// el contexto está por vencer.
func (s *Service) SeguirCancelaciones(ctx context.Context) (int, error) {
	now := s.now()
	lista, err := s.Cancelaciones.PorSeguir(ctx, now, MaxSeguimiento)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, c := range lista {
		if dl, ok := ctx.Deadline(); ok && time.Until(dl) < 10*time.Second {
			break
		}
		tomada, ok, err := s.Cancelaciones.Tomar(ctx, c.ID, s.now(), s.now().Add(Lease))
		if err != nil {
			return n, err
		}
		if !ok {
			continue
		}
		s.seguir(ctx, tomada)
		n++
	}
	return n, nil
}

func (s *Service) seguir(ctx context.Context, c Cancelacion) {
	ev := Evento{TenantID: c.TenantID, Ambiente: s.Ambiente, SolicitadaAt: s.now(), RFCEmisor: c.RFC,
		RFCReceptor: c.ReceptorRFC, Tipo: string(c.Tipo), UUID: c.UUID, Llave: c.Llave,
		CorrelationID: c.CorrelationID, TokenLast4: c.TokenLast4, Operacion: OperacionCancelacion}
	if c.Tipo != emisor.Nomina {
		ev.Total = c.Total
	}
	if s.now().Sub(c.CreatedAt) > plazoSeguir {
		s.Log.Error("cancelación sin confirmar del SAT", "event", "cancelacion_sin_confirmar", "uuid", c.UUID,
			"estado", string(c.Estado), "desde", c.CreatedAt.Format(time.RFC3339))
	}
	if c.Estado == CancPendiente {
		s.reanudar(ctx, c, ev)
		return
	}
	c.Consultas++
	if c.Sello8 == "" {
		s.reprogramar(ctx, c)
		return
	}
	st, err := s.Cancelador.EstatusSAT(ctx, s.consultaDe(c))
	if err != nil {
		s.Log.Warn("el SAT no respondió el seguimiento", "uuid", c.UUID, "error", err.Error())
		s.reprogramar(ctx, c)
		return
	}
	c.Estatus = &st
	switch {
	case st.Estado == SATCancelado:
		s.cancelada(ctx, c, ev)
	case st.EstatusCancelacion == SATSolRechazada:
		s.rechazarCancelacion(ctx, c, &ErrorInfo{Origen: "pac", Tipo: apperr.Conflict, Codigo: "rechazada_por_receptor",
			Mensaje: "El receptor rechazó la cancelación; el CFDI sigue vigente"}, ev)
	default:
		s.reprogramar(ctx, c)
	}
}

// reprogramar deja la cancelación en proceso para la siguiente consulta.
func (s *Service) reprogramar(ctx context.Context, c Cancelacion) {
	now := s.now()
	c.LeaseHasta, c.ProximaConsulta = now, ptrTime(now.Add(intervalo(c.Consultas)))
	c.UpdatedAt = now
	if err := s.Cancelaciones.Guardar(ctx, c); err != nil {
		s.Log.Error("no se reprogramó la cancelación", "event", "state_write_failed", "uuid", c.UUID, "error", err.Error())
	}
}

// intervalo entre consultas al SAT: seguido la primera hora (las cancelaciones sin aceptación
// se reflejan en minutos), cada hora hasta pasar el plazo de 72 h del receptor y luego cada 6 h.
func intervalo(consultas int) time.Duration {
	switch {
	case consultas < len(intervalosSAT):
		return intervalosSAT[consultas]
	case consultas < 80:
		return time.Hour
	}
	return 6 * time.Hour
}

func ptrTime(t time.Time) *time.Time { return &t }

// zonaMX fecha los acuses en la hora del centro de México (UTC-6 todo el año desde 2022; no
// depende de tzdata en la Lambda).
var zonaMX = time.FixedZone("CST", -6*3600)
