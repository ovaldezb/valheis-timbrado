package stamping

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/emisor"
)

// Dobles en memoria de los puertos, para pruebas de este paquete y del handler.

// MemSolicitudes implementa SolicitudRepo.
type MemSolicitudes struct {
	mu                     sync.Mutex
	M                      map[string]Solicitud
	FailObtener, FailCrear error
	FailGuardar, FailTomar error
	CrearExiste            *Solicitud // simula una carrera: Crear falla con ErrExists y deja esta
}

func (m *MemSolicitudes) Crear(_ context.Context, s Solicitud) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.FailCrear != nil {
		return m.FailCrear
	}
	if m.M == nil {
		m.M = map[string]Solicitud{}
	}
	if m.CrearExiste != nil {
		m.M[s.ID] = *m.CrearExiste
		m.CrearExiste = nil
		return ErrExists
	}
	if _, ok := m.M[s.ID]; ok {
		return ErrExists
	}
	if s.RefUnica != "" {
		for _, o := range m.M {
			if o.RefUnica == s.RefUnica {
				return ErrReferenciaExiste
			}
		}
	}
	m.M[s.ID] = s
	return nil
}

func (m *MemSolicitudes) PorReferencia(_ context.Context, refUnica string) (Solicitud, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.FailObtener != nil {
		return Solicitud{}, m.FailObtener
	}
	for _, s := range m.M {
		if refUnica != "" && s.RefUnica == refUnica {
			return s, nil
		}
	}
	return Solicitud{}, ErrNotFound
}

func (m *MemSolicitudes) Obtener(_ context.Context, id string) (Solicitud, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.FailObtener != nil {
		return Solicitud{}, m.FailObtener
	}
	s, ok := m.M[id]
	if !ok {
		return Solicitud{}, ErrNotFound
	}
	return s, nil
}

func (m *MemSolicitudes) Tomar(_ context.Context, id string, now, hasta time.Time) (Solicitud, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.FailTomar != nil {
		return Solicitud{}, false, m.FailTomar
	}
	s, ok := m.M[id]
	if !ok || s.Estado == Timbrada || s.Estado == Rechazada || s.LeaseHasta.After(now) {
		return Solicitud{}, false, nil
	}
	s.Estado, s.LeaseHasta = Procesando, hasta
	m.M[id] = s
	return s, true, nil
}

func (m *MemSolicitudes) Guardar(_ context.Context, s Solicitud) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.FailGuardar != nil {
		return m.FailGuardar
	}
	m.M[s.ID] = s
	return nil
}

// Unica devuelve la única solicitud guardada (pruebas).
func (m *MemSolicitudes) Unica() Solicitud {
	for _, s := range m.M {
		return s
	}
	return Solicitud{}
}

// MemComprobantes implementa ComprobanteRepo.
type MemComprobantes struct {
	mu                    sync.Mutex
	M                     map[string]Comprobante
	FailGuardar, FailLeer error
}

func (m *MemComprobantes) Guardar(_ context.Context, c Comprobante) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.FailGuardar != nil {
		return m.FailGuardar
	}
	if m.M == nil {
		m.M = map[string]Comprobante{}
	}
	m.M[c.UUID] = c
	return nil
}

func (m *MemComprobantes) PorUUID(_ context.Context, uuid string) (Comprobante, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.FailLeer != nil {
		return Comprobante{}, m.FailLeer
	}
	c, ok := m.M[uuid]
	if !ok {
		return Comprobante{}, ErrNotFound
	}
	return c, nil
}

func (m *MemComprobantes) PorSerieFolio(_ context.Context, rfc, serie string, folio int64) (Comprobante, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.FailLeer != nil {
		return Comprobante{}, m.FailLeer
	}
	for _, c := range m.M {
		if c.RFC == rfc && c.Serie == serie && c.Folio == folio {
			return c, nil
		}
	}
	return Comprobante{}, ErrNotFound
}

func (m *MemComprobantes) ActualizarPDF(_ context.Context, uuid, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	c := m.M[uuid]
	c.PDFKey = key
	m.M[uuid] = c
	return nil
}

func (m *MemComprobantes) ActualizarCancelacion(_ context.Context, uuid string, r ResumenCancelacion) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.FailGuardar != nil {
		return m.FailGuardar
	}
	c, ok := m.M[uuid]
	if !ok {
		return ErrNotFound
	}
	c.Cancelacion = &r
	m.M[uuid] = c
	return nil
}

// MemFolios implementa FolioRepo.
type MemFolios struct {
	mu   sync.Mutex
	M    map[string]int64 // rfc:serie → siguiente
	Fail error
}

func (m *MemFolios) Siguiente(_ context.Context, rfc, serie string, _ time.Time) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Fail != nil {
		return 0, m.Fail
	}
	if m.M == nil {
		m.M = map[string]int64{}
	}
	k := rfc + ":" + serie
	if m.M[k] == 0 {
		m.M[k] = 1
	}
	f := m.M[k]
	m.M[k]++
	return f, nil
}

// MemEmisores implementa EmisorReader.
type MemEmisores struct {
	M    map[string]emisor.Emisor
	Fail error
}

func (m *MemEmisores) Get(_ context.Context, rfc string) (emisor.Emisor, error) {
	if m.Fail != nil {
		return emisor.Emisor{}, m.Fail
	}
	e, ok := m.M[rfc]
	if !ok {
		return e, ErrNotFound
	}
	return e, nil
}

// MemBitacora implementa BitacoraRepo.
type MemBitacora struct {
	mu        sync.Mutex
	Eventos   []Evento
	Fails     int // número de escrituras que fallan antes de aceptar
	FailLeer  error
	UltimoFil FiltroBitacora
}

func (m *MemBitacora) Registrar(_ context.Context, e Evento) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Fails > 0 {
		m.Fails--
		return errors.New("bitácora no disponible")
	}
	m.Eventos = append(m.Eventos, e)
	return nil
}

func (m *MemBitacora) Consultar(_ context.Context, f FiltroBitacora) ([]Evento, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.UltimoFil = f
	if m.FailLeer != nil {
		return nil, "", m.FailLeer
	}
	var out []Evento
	for _, e := range m.Eventos {
		if e.TenantID == f.TenantID && (f.Evento == "" || e.Evento == f.Evento) {
			out = append(out, e)
		}
	}
	return out, "", nil
}

func (m *MemBitacora) Uso(_ context.Context, tenantID string, _, _ time.Time, _ bool) ([]Uso, error) {
	if m.FailLeer != nil {
		return nil, m.FailLeer
	}
	cnt := map[string]*Uso{}
	for _, e := range m.Eventos {
		if e.TenantID != tenantID || (e.Operacion != "" && e.Evento != EvCancelado) {
			continue
		}
		k := e.RFCEmisor + "|" + e.Tipo
		if cnt[k] == nil {
			cnt[k] = &Uso{Periodo: "total", Emisor: e.RFCEmisor, Tipo: e.Tipo}
		}
		switch {
		case (e.Evento == EvTimbrado || e.Evento == EvPendienteResuelto) && e.Estatus == EstatusExito:
			cnt[k].Timbrados++
		case e.Evento == EvCancelado:
			cnt[k].Cancelados++
		case e.Estatus == EstatusError:
			cnt[k].Rechazos++
		}
	}
	var out []Uso
	for _, u := range cnt {
		out = append(out, *u)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Emisor+out[i].Tipo < out[j].Emisor+out[j].Tipo })
	return out, nil
}

// Ev devuelve los nombres de los eventos registrados (pruebas).
func (m *MemBitacora) Ev() []string {
	var out []string
	for _, e := range m.Eventos {
		out = append(out, e.Evento+"/"+e.Estatus)
	}
	return out
}

// FakePAC implementa Stamper. Cada llamada a Timbrar consume el siguiente error de Errores (nil =
// éxito). Un customid ya timbrado responde DuplicadoError, como SW.
type FakePAC struct {
	mu          sync.Mutex
	Errores     []error
	Timbrados   map[string]Timbre // customid → timbre
	XMLs        [][]byte
	Llamadas    int
	Disponibles map[string]bool // uuid → Recuperar lo encuentra (por omisión, sí)
	FailRecup   error
}

func (p *FakePAC) Timbrar(_ context.Context, customID string, xml []byte) (Timbre, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.Llamadas++
	p.XMLs = append(p.XMLs, xml)
	if p.Timbrados == nil {
		p.Timbrados = map[string]Timbre{}
	}
	if t, ok := p.Timbrados[customID]; ok {
		return Timbre{}, &DuplicadoError{UUID: t.UUID}
	}
	var err error
	if len(p.Errores) > 0 {
		err, p.Errores = p.Errores[0], p.Errores[1:]
	}
	if err != nil && !errors.Is(err, ErrTimbradoSinRespuesta) {
		return Timbre{}, err
	}
	n := len(p.Timbrados) + 1
	t := Timbre{
		UUID:          fmt.Sprintf("AAAAAAAA-BBBB-4CCC-8DDD-%012d", n),
		FechaTimbrado: "2026-12-07T10:00:" + fmt.Sprintf("%02d", n%60),
		XML:           bytes.ReplaceAll(xml, []byte("</cfdi:Comprobante>"), []byte("<tfd/></cfdi:Comprobante>")),
	}
	p.Timbrados[customID] = t
	if err != nil { // el PAC timbró pero la respuesta se perdió
		return Timbre{}, err
	}
	return t, nil
}

// ErrTimbradoSinRespuesta simula un timeout después de que el PAC sí timbró.
var ErrTimbradoSinRespuesta = errors.New("timeout después de timbrar")

func (p *FakePAC) Recuperar(_ context.Context, uuid string) (Timbre, bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.FailRecup != nil {
		return Timbre{}, false, p.FailRecup
	}
	if p.Disponibles != nil && !p.Disponibles[uuid] {
		return Timbre{}, false, nil
	}
	for _, t := range p.Timbrados {
		if t.UUID == uuid {
			return t, true, nil
		}
	}
	return Timbre{}, false, nil
}

// FakeImpresor implementa Impresor.
type FakeImpresor struct {
	Fail     error
	Llamadas int
}

func (f *FakeImpresor) PDF(_ context.Context, xml []byte, tipo emisor.TipoDoc) ([]byte, error) {
	f.Llamadas++
	if f.Fail != nil {
		return nil, f.Fail
	}
	return append([]byte("%PDF "+string(tipo)+" "), xml[:min(len(xml), 10)]...), nil
}

// MemArchivos implementa Archivos.
type MemArchivos struct {
	mu                   sync.Mutex
	M                    map[string][]byte
	FailGuardar, FailURL error
	FailLeer             error
	FailExt              string // si no está vacío, solo falla Guardar con esa extensión
}

func (m *MemArchivos) Guardar(_ context.Context, key string, data []byte, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.FailGuardar != nil && (m.FailExt == "" || bytes.HasSuffix([]byte(key), []byte(m.FailExt))) {
		return m.FailGuardar
	}
	if m.M == nil {
		m.M = map[string][]byte{}
	}
	m.M[key] = data
	return nil
}

func (m *MemArchivos) Leer(_ context.Context, key string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.FailLeer != nil {
		return nil, m.FailLeer
	}
	b, ok := m.M[key]
	if !ok {
		return nil, ErrNotFound
	}
	return b, nil
}

func (m *MemArchivos) URL(_ context.Context, key string, ttl time.Duration) (string, error) {
	if m.FailURL != nil {
		return "", m.FailURL
	}
	return "https://archivos.test/" + key + "?ttl=" + strconv.Itoa(int(ttl.Seconds())), nil
}

// MemCancelaciones implementa CancelacionRepo.
type MemCancelaciones struct {
	mu                     sync.Mutex
	M                      map[string]Cancelacion
	FailObtener, FailCrear error
	FailGuardar, FailTomar error
	FailSeguir             error
}

func (m *MemCancelaciones) Crear(_ context.Context, c Cancelacion) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.FailCrear != nil {
		return m.FailCrear
	}
	if m.M == nil {
		m.M = map[string]Cancelacion{}
	}
	if _, ok := m.M[c.ID]; ok {
		return ErrExists
	}
	for _, o := range m.M {
		if c.Activa != "" && o.Activa == c.Activa {
			return ErrCancelacionActiva
		}
	}
	m.M[c.ID] = c
	return nil
}

func (m *MemCancelaciones) Obtener(_ context.Context, id string) (Cancelacion, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.FailObtener != nil {
		return Cancelacion{}, m.FailObtener
	}
	c, ok := m.M[id]
	if !ok {
		return Cancelacion{}, ErrNotFound
	}
	return c, nil
}

func (m *MemCancelaciones) Activa(_ context.Context, uuid string) (Cancelacion, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, c := range m.M {
		if c.Activa == uuid {
			return c, nil
		}
	}
	return Cancelacion{}, ErrNotFound
}

func (m *MemCancelaciones) Tomar(_ context.Context, id string, now, hasta time.Time) (Cancelacion, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.FailTomar != nil {
		return Cancelacion{}, false, m.FailTomar
	}
	c, ok := m.M[id]
	if !ok || c.Estado == CancCancelada || c.Estado == CancRechazada || c.LeaseHasta.After(now) {
		return Cancelacion{}, false, nil
	}
	c.LeaseHasta = hasta
	m.M[id] = c
	return c, true, nil
}

func (m *MemCancelaciones) Guardar(_ context.Context, c Cancelacion) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.FailGuardar != nil {
		return m.FailGuardar
	}
	m.M[c.ID] = c
	return nil
}

func (m *MemCancelaciones) PorSeguir(_ context.Context, now time.Time, limit int) ([]Cancelacion, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.FailSeguir != nil {
		return nil, m.FailSeguir
	}
	var out []Cancelacion
	for _, c := range m.M {
		if (c.Estado == CancPendiente || c.Estado == CancEnProceso) && c.ProximaConsulta != nil && !c.ProximaConsulta.After(now) {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ProximaConsulta.Before(*out[j].ProximaConsulta) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// Unica devuelve la única cancelación guardada (pruebas).
func (m *MemCancelaciones) Unica() Cancelacion {
	for _, c := range m.M {
		return c
	}
	return Cancelacion{}
}

// FakeCancelador implementa Cancelador. Cada Cancelar consume la siguiente respuesta de
// Respuestas (por omisión, 201 con acuse); cada EstatusSAT, la siguiente de Estatus (por omisión,
// Vigente y cancelable sin aceptación).
type FakeCancelador struct {
	mu            sync.Mutex
	Respuestas    []RespuestaFake
	Estatus       []EstatusFake
	Rel           []RelacionadoSAT
	FailRel       error
	Cancelaciones []string // rfc/uuid/motivo/folio de cada llamada
	Consultas     []ConsultaSAT
}

// RespuestaFake es una respuesta de Cancelar.
type RespuestaFake struct {
	Codigo string
	Err    error
}

// EstatusFake es una respuesta de EstatusSAT.
type EstatusFake struct {
	St  EstatusSAT
	Err error
}

func (f *FakeCancelador) Cancelar(_ context.Context, rfc, uuid, motivo, folio string) (AcusePAC, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Cancelaciones = append(f.Cancelaciones, rfc+"/"+uuid+"/"+motivo+"/"+folio)
	r := RespuestaFake{Codigo: "201"}
	if len(f.Respuestas) > 0 {
		r, f.Respuestas = f.Respuestas[0], f.Respuestas[1:]
	}
	if r.Err != nil {
		return AcusePAC{}, r.Err
	}
	return AcusePAC{Codigo: r.Codigo, Acuse: []byte("<Acuse><EstatusUUID>" + r.Codigo + "</EstatusUUID></Acuse>")}, nil
}

func (f *FakeCancelador) EstatusSAT(_ context.Context, q ConsultaSAT) (EstatusSAT, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Consultas = append(f.Consultas, q)
	r := EstatusFake{St: EstatusSAT{CodigoEstatus: "S - Comprobante obtenido satisfactoriamente.", Estado: SATVigente,
		EsCancelable: "Cancelable sin aceptación"}}
	if len(f.Estatus) > 0 {
		r, f.Estatus = f.Estatus[0], f.Estatus[1:]
	}
	return r.St, r.Err
}

func (f *FakeCancelador) Relacionados(_ context.Context, _, _ string) ([]RelacionadoSAT, error) {
	return f.Rel, f.FailRel
}

// InMemory agrupa los dobles.
type InMemory struct {
	Solicitudes   *MemSolicitudes
	Comprobantes  *MemComprobantes
	Folios        *MemFolios
	Emisores      *MemEmisores
	Bitacora      *MemBitacora
	PAC           *FakePAC
	Impresor      *FakeImpresor
	Archivos      *MemArchivos
	Cancelaciones *MemCancelaciones
	Cancelador    *FakeCancelador
}

// NewInMemory crea un Service con dobles en memoria y el validador dado.
func NewInMemory(v Validador, now func() time.Time, log *slog.Logger) (*Service, *InMemory) {
	m := &InMemory{
		Solicitudes: &MemSolicitudes{M: map[string]Solicitud{}}, Comprobantes: &MemComprobantes{},
		Folios: &MemFolios{}, Emisores: &MemEmisores{M: map[string]emisor.Emisor{}}, Bitacora: &MemBitacora{},
		PAC: &FakePAC{}, Impresor: &FakeImpresor{}, Archivos: &MemArchivos{},
		Cancelaciones: &MemCancelaciones{M: map[string]Cancelacion{}}, Cancelador: &FakeCancelador{},
	}
	return &Service{Solicitudes: m.Solicitudes, Comprobantes: m.Comprobantes, Folios: m.Folios,
		Emisores: m.Emisores, Bitacora: m.Bitacora, Validador: v, PAC: m.PAC, Impresor: m.Impresor,
		Archivos: m.Archivos, Cancelaciones: m.Cancelaciones, Cancelador: m.Cancelador,
		Ambiente: "pruebas", Now: now, Log: log}, m
}
