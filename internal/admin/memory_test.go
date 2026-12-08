package admin

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/catalog"
	"github.com/ovaldezb/valheis-timbrado/internal/emisor"
	"github.com/ovaldezb/valheis-timbrado/internal/obs"
)

// Dobles en memoria de cada puerto. Cada uno puede forzar un error con Fail.

type memEmisores struct {
	m    map[string]emisor.Emisor
	Fail error
}

func (r *memEmisores) Create(_ context.Context, e emisor.Emisor) error {
	if r.Fail != nil {
		return r.Fail
	}
	if _, ok := r.m[e.RFC]; ok {
		return ErrExists
	}
	r.m[e.RFC] = e
	return nil
}
func (r *memEmisores) Get(_ context.Context, rfc string) (emisor.Emisor, error) {
	if r.Fail != nil {
		return emisor.Emisor{}, r.Fail
	}
	e, ok := r.m[rfc]
	if !ok {
		return e, ErrNotFound
	}
	return e, nil
}
func (r *memEmisores) List(_ context.Context, f EmisorFilter, p Page) ([]emisor.Emisor, string, error) {
	if r.Fail != nil {
		return nil, "", r.Fail
	}
	var keys []string
	for k, e := range r.m {
		if k > p.Cursor && (f.Active == nil || e.Active == *f.Active) {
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
		out = append(out, r.m[k])
	}
	return out, next, nil
}
func (r *memEmisores) Update(_ context.Context, e emisor.Emisor, expected int64) error {
	if r.Fail != nil {
		return r.Fail
	}
	cur, ok := r.m[e.RFC]
	if !ok {
		return ErrNotFound
	}
	if cur.Version != expected {
		return ErrVersion
	}
	r.m[e.RFC] = e
	return nil
}
func (r *memEmisores) Exists(_ context.Context, rfcs []string) (map[string]bool, error) {
	if r.Fail != nil {
		return nil, r.Fail
	}
	out := map[string]bool{}
	for _, x := range rfcs {
		_, out[x] = r.m[x]
	}
	return out, nil
}

type memTenants struct {
	m    map[string]Tenant
	Fail error
}

func (r *memTenants) Create(_ context.Context, t Tenant) error {
	if r.Fail != nil {
		return r.Fail
	}
	if _, ok := r.m[t.ID]; ok {
		return ErrExists
	}
	r.m[t.ID] = t
	return nil
}
func (r *memTenants) Get(_ context.Context, id string) (Tenant, error) {
	if r.Fail != nil {
		return Tenant{}, r.Fail
	}
	t, ok := r.m[id]
	if !ok {
		return t, ErrNotFound
	}
	return t, nil
}
func (r *memTenants) List(_ context.Context, p Page) ([]Tenant, string, error) {
	if r.Fail != nil {
		return nil, "", r.Fail
	}
	out := []Tenant{}
	for _, t := range r.m {
		out = append(out, t)
	}
	return out, "", nil
}
func (r *memTenants) Update(_ context.Context, t Tenant, expected int64) error {
	if r.Fail != nil {
		return r.Fail
	}
	if r.m[t.ID].Version != expected {
		return ErrVersion
	}
	r.m[t.ID] = t
	return nil
}
func (r *memTenants) WithEmisor(_ context.Context, rfc string) ([]string, error) {
	var out []string
	for id, t := range r.m {
		if slices.Contains(t.Emisores, rfc) {
			out = append(out, id)
		}
	}
	return out, nil
}

type memKeys struct {
	m          map[string]APIKey
	FailInsert error
	FailList   error
	FailRevoke error
}

func (r *memKeys) Insert(_ context.Context, k APIKey) error {
	if r.FailInsert != nil {
		return r.FailInsert
	}
	r.m[k.Hash] = k
	return nil
}
func (r *memKeys) ListByTenant(_ context.Context, id string) ([]APIKey, error) {
	if r.FailList != nil {
		return nil, r.FailList
	}
	var out []APIKey
	for _, k := range r.m {
		if k.TenantID == id {
			out = append(out, k)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Hash < out[j].Hash })
	return out, nil
}
func (r *memKeys) Revoke(_ context.Context, hash string, at time.Time) error {
	if r.FailRevoke != nil {
		return r.FailRevoke
	}
	k := r.m[hash]
	k.Active, k.RevokedAt = false, &at
	r.m[hash] = k
	return nil
}

type memPlantillas struct {
	m    map[string]Plantilla
	Fail error
}

func (r *memPlantillas) Create(_ context.Context, p Plantilla) error {
	if r.Fail != nil {
		return r.Fail
	}
	if _, ok := r.m[p.RFC+":"+p.Clave]; ok {
		return ErrExists
	}
	r.m[p.RFC+":"+p.Clave] = p
	return nil
}
func (r *memPlantillas) Get(_ context.Context, rfc, clave string) (Plantilla, error) {
	p, ok := r.m[rfc+":"+clave]
	if !ok {
		return p, ErrNotFound
	}
	return p, nil
}
func (r *memPlantillas) List(_ context.Context, rfc string) ([]Plantilla, error) {
	var out []Plantilla
	for _, p := range r.m {
		if p.RFC == rfc {
			out = append(out, p)
		}
	}
	return out, r.Fail
}
func (r *memPlantillas) Update(_ context.Context, p Plantilla, expected int64) error {
	if r.m[p.RFC+":"+p.Clave].Version != expected {
		return ErrVersion
	}
	r.m[p.RFC+":"+p.Clave] = p
	return nil
}

type memFolios struct {
	m    map[string]Folio
	Fail error
}

func (r *memFolios) List(_ context.Context, rfc string) ([]Folio, error) {
	if r.Fail != nil {
		return nil, r.Fail
	}
	var out []Folio
	for _, f := range r.m {
		if f.RFC == rfc {
			out = append(out, f)
		}
	}
	return out, nil
}
func (r *memFolios) SetInicial(_ context.Context, rfc, serie string, folio int64) (Folio, error) {
	if r.Fail != nil {
		return Folio{}, r.Fail
	}
	f, ok := r.m[rfc+":"+serie]
	if ok && f.Asignados > 0 {
		return Folio{}, ErrFolioAsignado
	}
	f = Folio{RFC: rfc, Serie: serie, Siguiente: folio}
	r.m[rfc+":"+serie] = f
	return f, nil
}

type memAudit struct {
	mu      sync.Mutex
	records []AuditRecord
	fails   int // número de inserciones que fallan antes de funcionar
}

func (r *memAudit) Insert(_ context.Context, rec AuditRecord) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.fails > 0 {
		r.fails--
		return errors.New("audit caído")
	}
	r.records = append(r.records, rec)
	return nil
}
func (r *memAudit) Query(_ context.Context, q AuditQuery) ([]AuditRecord, string, error) {
	var out []AuditRecord
	for _, rec := range slices.Backward(r.records) {
		if q.Resource == "" || rec.Resource == q.Resource {
			out = append(out, rec)
		}
	}
	return out, "", nil
}
func (r *memAudit) last() AuditRecord { return r.records[len(r.records)-1] }

type fakeGateway struct {
	keys                                            map[string]string // id → valor
	disabled                                        map[string]bool
	attached                                        []string
	n                                               int
	FailCreate, FailAttach, FailDelete, FailDisable error
}

func (g *fakeGateway) CreateKey(_ context.Context, name, value string) (string, error) {
	if g.FailCreate != nil {
		return "", g.FailCreate
	}
	g.n++
	id := "key" + string(rune('0'+g.n))
	g.keys[id] = value
	return id, nil
}
func (g *fakeGateway) AttachToUsagePlan(_ context.Context, id string) error {
	if g.FailAttach != nil {
		return g.FailAttach
	}
	g.attached = append(g.attached, id)
	return nil
}
func (g *fakeGateway) DeleteKey(_ context.Context, id string) error {
	if g.FailDelete != nil {
		return g.FailDelete
	}
	delete(g.keys, id)
	return nil
}
func (g *fakeGateway) DisableKey(_ context.Context, id string) error {
	if g.FailDisable != nil {
		return g.FailDisable
	}
	g.disabled[id] = true
	return nil
}

type fakePac struct {
	uploads  int
	password string
	certs    []PacCert
	disabled []string
	balance  Balance
	Fail     error
}

func (p *fakePac) UploadCSD(_ context.Context, _, _ []byte, password string) error {
	if p.Fail != nil {
		return p.Fail
	}
	p.uploads++
	p.password = password
	return nil
}
func (p *fakePac) ListCSD(_ context.Context, _ string) ([]PacCert, error) { return p.certs, p.Fail }
func (p *fakePac) DisableCSD(_ context.Context, n string) error {
	if p.Fail != nil {
		return p.Fail
	}
	p.disabled = append(p.disabled, n)
	return nil
}
func (p *fakePac) Balance(context.Context) (Balance, error) { return p.balance, p.Fail }

type fixedSecret struct {
	v   string
	err error
}

func (s fixedSecret) Value(context.Context) (string, error) { return s.v, s.err }

var (
	ctx   = context.Background()
	t0    = time.Date(2026, 12, 7, 18, 0, 0, 0, time.UTC)
	actor = Actor{ARN: "arn:aws:sts::123456789012:assumed-role/valheis-timbrado-pruebas-operator/ana", CorrelationID: "c-1"}
)

type fixture struct {
	*Service
	emisores   *memEmisores
	tenants    *memTenants
	keys       *memKeys
	plantillas *memPlantillas
	folios     *memFolios
	audit      *memAudit
	gw         *fakeGateway
	pac        *fakePac
	cat        *catalog.Memory
	logs       *bytes.Buffer
}

func newFixture() *fixture {
	f := &fixture{
		emisores:   &memEmisores{m: map[string]emisor.Emisor{}},
		tenants:    &memTenants{m: map[string]Tenant{}},
		keys:       &memKeys{m: map[string]APIKey{}},
		plantillas: &memPlantillas{m: map[string]Plantilla{}},
		folios:     &memFolios{m: map[string]Folio{}},
		audit:      &memAudit{},
		gw:         &fakeGateway{keys: map[string]string{}, disabled: map[string]bool{}},
		pac:        &fakePac{},
		cat:        catalog.Basic(),
		logs:       &bytes.Buffer{},
	}
	f.Service = &Service{
		Emisores: f.emisores, Tenants: f.tenants, Keys: f.keys, Plantillas: f.plantillas,
		Folios: f.folios, Audit: f.audit, Gateway: f.gw, Pac: f.pac, Catalog: f.cat,
		Pepper: fixedSecret{v: "pepper-de-prueba"}, Now: func() time.Time { return t0 },
		Rand: bytes.NewReader(bytes.Repeat([]byte{7}, 4096)), Log: obs.NewLogger(f.logs, "pruebas"),
	}
	return f
}

func ptr[T any](v T) *T { return &v }

// seedEmisor da de alta el emisor de prueba del SAT con todo configurado menos el CSD.
func (f *fixture) seedEmisor() EmisorView {
	v, err := f.CreateEmisor(ctx, actor, CreateEmisorInput{
		RFC: "EKU9003173C9", Nombre: "ESCUELA KEMPER URGATE", RegimenFiscal: ptr("601"),
		CodigoPostal: "42501", Series: emisor.Series{Ingreso: ptr("FA"), IngresoCartaPorte: ptr("CP"), Pago: ptr("RP")},
	})
	if err != nil {
		panic(err)
	}
	return v
}

func contains(s, sub string) bool { return strings.Contains(s, sub) }
