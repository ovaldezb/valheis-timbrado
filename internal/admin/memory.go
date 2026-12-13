package admin

// Dobles en memoria de cada puerto, para pruebas de este paquete y de los handlers, y para
// desarrollo local. Cada uno puede forzar errores con sus campos Fail*. No se usan en producción.

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/catalog"
	"github.com/ovaldezb/valheis-timbrado/internal/emisor"
)

// MemEmisores implementa EmisorRepo en memoria.
type MemEmisores struct {
	M    map[string]emisor.Emisor
	Fail error
}

func (r *MemEmisores) Create(_ context.Context, e emisor.Emisor) error {
	if r.Fail != nil {
		return r.Fail
	}
	if _, ok := r.M[e.RFC]; ok {
		return ErrExists
	}
	r.M[e.RFC] = e
	return nil
}
func (r *MemEmisores) Get(_ context.Context, rfc string) (emisor.Emisor, error) {
	if r.Fail != nil {
		return emisor.Emisor{}, r.Fail
	}
	e, ok := r.M[rfc]
	if !ok {
		return e, ErrNotFound
	}
	return e, nil
}
func (r *MemEmisores) List(_ context.Context, f EmisorFilter, p Page) ([]emisor.Emisor, string, error) {
	if r.Fail != nil {
		return nil, "", r.Fail
	}
	var keys []string
	for k, e := range r.M {
		if k > p.Cursor && (f.Active == nil || e.Active == *f.Active) && (f.RFCs == nil || slices.Contains(f.RFCs, k)) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	next := ""
	if len(keys) > p.Limit {
		keys = keys[:p.Limit]
		next = keys[len(keys)-1]
	}
	out := []emisor.Emisor{}
	for _, k := range keys {
		out = append(out, r.M[k])
	}
	return out, next, nil
}
func (r *MemEmisores) Update(_ context.Context, e emisor.Emisor, expected int64) error {
	if r.Fail != nil {
		return r.Fail
	}
	cur, ok := r.M[e.RFC]
	if !ok {
		return ErrNotFound
	}
	if cur.Version != expected {
		return ErrVersion
	}
	r.M[e.RFC] = e
	return nil
}
func (r *MemEmisores) Exists(_ context.Context, rfcs []string) (map[string]bool, error) {
	if r.Fail != nil {
		return nil, r.Fail
	}
	out := map[string]bool{}
	for _, x := range rfcs {
		_, out[x] = r.M[x]
	}
	return out, nil
}

// MemTenants implementa TenantRepo en memoria.
type MemTenants struct {
	M    map[string]Tenant
	Fail error
}

func (r *MemTenants) Create(_ context.Context, t Tenant) error {
	if r.Fail != nil {
		return r.Fail
	}
	if _, ok := r.M[t.ID]; ok {
		return ErrExists
	}
	r.M[t.ID] = t
	return nil
}
func (r *MemTenants) Get(_ context.Context, id string) (Tenant, error) {
	if r.Fail != nil {
		return Tenant{}, r.Fail
	}
	t, ok := r.M[id]
	if !ok {
		return t, ErrNotFound
	}
	return t, nil
}
func (r *MemTenants) List(_ context.Context, p Page) ([]Tenant, string, error) {
	if r.Fail != nil {
		return nil, "", r.Fail
	}
	out := []Tenant{}
	for _, t := range r.M {
		out = append(out, t)
	}
	return out, "", nil
}
func (r *MemTenants) Update(_ context.Context, t Tenant, expected int64) error {
	if r.Fail != nil {
		return r.Fail
	}
	if r.M[t.ID].Version != expected {
		return ErrVersion
	}
	r.M[t.ID] = t
	return nil
}
func (r *MemTenants) WithEmisor(_ context.Context, rfc string) ([]string, error) {
	var out []string
	for id, t := range r.M {
		if slices.Contains(t.Emisores, rfc) {
			out = append(out, id)
		}
	}
	return out, nil
}

// MemKeys implementa APIKeyRepo en memoria.
type MemKeys struct {
	M          map[string]APIKey
	FailInsert error
	FailList   error
	FailRevoke error
}

func (r *MemKeys) Insert(_ context.Context, k APIKey) error {
	if r.FailInsert != nil {
		return r.FailInsert
	}
	r.M[k.Hash] = k
	return nil
}
func (r *MemKeys) ListByTenant(_ context.Context, id string) ([]APIKey, error) {
	if r.FailList != nil {
		return nil, r.FailList
	}
	var out []APIKey
	for _, k := range r.M {
		if k.TenantID == id {
			out = append(out, k)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Hash < out[j].Hash })
	return out, nil
}
func (r *MemKeys) Revoke(_ context.Context, hash string, at time.Time) error {
	if r.FailRevoke != nil {
		return r.FailRevoke
	}
	k := r.M[hash]
	k.Active, k.RevokedAt = false, &at
	r.M[hash] = k
	return nil
}

// MemPlantillas implementa PlantillaRepo en memoria.
type MemPlantillas struct {
	M    map[string]Plantilla
	Fail error
}

func (r *MemPlantillas) Create(_ context.Context, p Plantilla) error {
	if r.Fail != nil {
		return r.Fail
	}
	if _, ok := r.M[p.RFC+":"+p.Clave]; ok {
		return ErrExists
	}
	r.M[p.RFC+":"+p.Clave] = p
	return nil
}
func (r *MemPlantillas) Get(_ context.Context, rfc, clave string) (Plantilla, error) {
	p, ok := r.M[rfc+":"+clave]
	if !ok {
		return p, ErrNotFound
	}
	return p, nil
}
func (r *MemPlantillas) List(_ context.Context, rfc string) ([]Plantilla, error) {
	var out []Plantilla
	for _, p := range r.M {
		if p.RFC == rfc {
			out = append(out, p)
		}
	}
	return out, r.Fail
}
func (r *MemPlantillas) Update(_ context.Context, p Plantilla, expected int64) error {
	if r.M[p.RFC+":"+p.Clave].Version != expected {
		return ErrVersion
	}
	r.M[p.RFC+":"+p.Clave] = p
	return nil
}

// MemFolios implementa FolioRepo en memoria.
type MemFolios struct {
	M    map[string]Folio
	Fail error
}

func (r *MemFolios) List(_ context.Context, rfc string) ([]Folio, error) {
	if r.Fail != nil {
		return nil, r.Fail
	}
	var out []Folio
	for _, f := range r.M {
		if f.RFC == rfc {
			out = append(out, f)
		}
	}
	return out, nil
}
func (r *MemFolios) SetInicial(_ context.Context, rfc, serie string, folio int64) (Folio, error) {
	if r.Fail != nil {
		return Folio{}, r.Fail
	}
	f, ok := r.M[rfc+":"+serie]
	if ok && f.Asignados > 0 {
		return Folio{}, ErrFolioAsignado
	}
	f = Folio{RFC: rfc, Serie: serie, Siguiente: folio}
	r.M[rfc+":"+serie] = f
	return f, nil
}

// MemAudit implementa AuditRepo en memoria.
type MemAudit struct {
	mu      sync.Mutex
	Records []AuditRecord
	Fails   int // número de inserciones que fallan antes de funcionar
}

func (r *MemAudit) Insert(_ context.Context, rec AuditRecord) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Fails > 0 {
		r.Fails--
		return errors.New("audit caído")
	}
	r.Records = append(r.Records, rec)
	return nil
}
func (r *MemAudit) Query(_ context.Context, q AuditQuery) ([]AuditRecord, string, error) {
	var out []AuditRecord
	for _, rec := range slices.Backward(r.Records) {
		if q.Resource == "" || rec.Resource == q.Resource {
			out = append(out, rec)
		}
	}
	return out, "", nil
}

// Last devuelve el último registro.
func (r *MemAudit) Last() AuditRecord { return r.Records[len(r.Records)-1] }

// FakeGateway implementa Gateway en memoria.
type FakeGateway struct {
	Keys                                            map[string]string // id → valor
	Disabled                                        map[string]bool
	Attached                                        []string
	N                                               int
	FailCreate, FailAttach, FailDelete, FailDisable error
}

func (g *FakeGateway) CreateKey(_ context.Context, name, value string) (string, error) {
	if g.FailCreate != nil {
		return "", g.FailCreate
	}
	g.N++
	id := "key" + string(rune('0'+g.N))
	g.Keys[id] = value
	return id, nil
}
func (g *FakeGateway) AttachToUsagePlan(_ context.Context, id string) error {
	if g.FailAttach != nil {
		return g.FailAttach
	}
	g.Attached = append(g.Attached, id)
	return nil
}
func (g *FakeGateway) DeleteKey(_ context.Context, id string) error {
	if g.FailDelete != nil {
		return g.FailDelete
	}
	delete(g.Keys, id)
	return nil
}
func (g *FakeGateway) DisableKey(_ context.Context, id string) error {
	if g.FailDisable != nil {
		return g.FailDisable
	}
	g.Disabled[id] = true
	return nil
}

// FakePac implementa PacAdmin en memoria.
type FakePac struct {
	Uploads  int
	Password string
	Certs    []PacCert
	Disabled []string
	Saldo    Balance
	Fail     error
}

func (p *FakePac) UploadCSD(_ context.Context, _, _ []byte, password string) error {
	if p.Fail != nil {
		return p.Fail
	}
	p.Uploads++
	p.Password = password
	return nil
}
func (p *FakePac) ListCSD(_ context.Context, _ string) ([]PacCert, error) { return p.Certs, p.Fail }
func (p *FakePac) DisableCSD(_ context.Context, n string) error {
	if p.Fail != nil {
		return p.Fail
	}
	p.Disabled = append(p.Disabled, n)
	return nil
}
func (p *FakePac) Balance(context.Context) (Balance, error) { return p.Saldo, p.Fail }

// FixedSecret implementa Secret con un valor fijo.
type FixedSecret struct {
	V   string
	Err error
}

func (s FixedSecret) Value(context.Context) (string, error) { return s.V, s.Err }

// InMemory agrupa los dobles de un Service armado en memoria.
type InMemory struct {
	Emisores   *MemEmisores
	Tenants    *MemTenants
	Keys       *MemKeys
	Plantillas *MemPlantillas
	Folios     *MemFolios
	Audit      *MemAudit
	Gateway    *FakeGateway
	Pac        *FakePac
	// Spec 007
	Eventos       *MemEventos
	Tarifas       *MemTarifas
	Cortes        *MemCortes
	Saldos        *MemSaldos
	SaldoMetricas *FakeSaldoMetricas
	// Spec 013
	Usuarios   *MemUsuarios
	Directorio *FakeDirectorio
}

// NewInMemory arma un Service con todos sus puertos en memoria, salvo el catálogo, el reloj, la
// fuente de aleatoriedad y el logger, que recibe.
func NewInMemory(cat catalog.Reader, now func() time.Time, rand io.Reader, log *slog.Logger) (*Service, *InMemory) {
	m := &InMemory{
		Emisores:      &MemEmisores{M: map[string]emisor.Emisor{}},
		Tenants:       &MemTenants{M: map[string]Tenant{}},
		Keys:          &MemKeys{M: map[string]APIKey{}},
		Plantillas:    &MemPlantillas{M: map[string]Plantilla{}},
		Folios:        &MemFolios{M: map[string]Folio{}},
		Audit:         &MemAudit{},
		Gateway:       &FakeGateway{Keys: map[string]string{}, Disabled: map[string]bool{}},
		Pac:           &FakePac{},
		Eventos:       &MemEventos{},
		Tarifas:       &MemTarifas{},
		Cortes:        &MemCortes{M: map[string]Corte{}},
		Saldos:        &MemSaldos{},
		SaldoMetricas: &FakeSaldoMetricas{},
		Usuarios:      &MemUsuarios{M: map[string]Usuario{}},
		Directorio:    &FakeDirectorio{Cuentas: map[string]string{}, Deshabilitadas: map[string]bool{}},
	}
	s := &Service{Emisores: m.Emisores, Tenants: m.Tenants, Keys: m.Keys, Plantillas: m.Plantillas,
		Folios: m.Folios, Audit: m.Audit, Gateway: m.Gateway, Pac: m.Pac, Catalog: cat,
		Eventos: m.Eventos, Tarifas: m.Tarifas, Cortes: m.Cortes, Saldos: m.Saldos, SaldoMetricas: m.SaldoMetricas,
		Usuarios: m.Usuarios, Directorio: m.Directorio,
		Pepper: FixedSecret{V: "pepper-de-prueba"}, Now: now, Rand: rand, Log: log}
	return s, m
}
