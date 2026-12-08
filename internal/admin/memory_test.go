package admin

import (
	"bytes"
	"context"
	"strings"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/catalog"
	"github.com/ovaldezb/valheis-timbrado/internal/emisor"
	"github.com/ovaldezb/valheis-timbrado/internal/obs"
)

var (
	ctx   = context.Background()
	t0    = time.Date(2026, 12, 7, 18, 0, 0, 0, time.UTC)
	actor = Actor{ARN: "arn:aws:sts::123456789012:assumed-role/valheis-timbrado-pruebas-operator/ana", CorrelationID: "c-1"}
)

type fixture struct {
	*Service
	emisores   *MemEmisores
	tenants    *MemTenants
	keys       *MemKeys
	plantillas *MemPlantillas
	folios     *MemFolios
	audit      *MemAudit
	gw         *FakeGateway
	pac        *FakePac
	cat        *catalog.Memory
	logs       *bytes.Buffer
}

func newFixture() *fixture {
	logs := &bytes.Buffer{}
	cat := catalog.Basic()
	svc, m := NewInMemory(cat, func() time.Time { return t0 }, bytes.NewReader(bytes.Repeat([]byte{7}, 4096)),
		obs.NewLogger(logs, "pruebas"))
	return &fixture{Service: svc, emisores: m.Emisores, tenants: m.Tenants, keys: m.Keys, plantillas: m.Plantillas,
		folios: m.Folios, audit: m.Audit, gw: m.Gateway, pac: m.Pac, cat: cat, logs: logs}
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
