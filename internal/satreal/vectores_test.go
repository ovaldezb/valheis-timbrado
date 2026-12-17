// Package satreal valida los vectores de testdata/cfdi contra los catálogos oficiales del SAT
// cargados en un mongo local (docs/runbooks/catalogos.md, "Local"). Se salta si no se define
// SAT_CATALOGOS_URI; sirve para revisar los vectores y el cargador cuando el SAT publica versiones.
package satreal

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/cfdi"
	"github.com/ovaldezb/valheis-timbrado/internal/cfdi/validate"
	"github.com/ovaldezb/valheis-timbrado/internal/emisor"
	"github.com/ovaldezb/valheis-timbrado/internal/mongodb"
)

func TestVectoresContraCatalogosReales(t *testing.T) {
	uri := os.Getenv("SAT_CATALOGOS_URI")
	if uri == "" {
		t.Skip("SAT_CATALOGOS_URI no está definida")
	}
	base := os.Getenv("SAT_CATALOGOS_DB")
	if base == "" {
		base = "valheis_timbrado_local"
	}
	cl, err := mongo.Connect(options.Client().ApplyURI(uri))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cl.Disconnect(context.Background()) })
	store := mongodb.CatalogStore{DB: func(context.Context) (*mongo.Database, error) { return cl.Database(base), nil }}
	loc, err := time.LoadLocation("America/Mexico_City")
	if err != nil {
		t.Fatal(err)
	}
	// Los vectores tienen fecha 2026-12-07 10:00 (hora del centro).
	v := &validate.Validator{Catalog: store, Now: func() time.Time { return time.Date(2026, 12, 7, 12, 0, 0, 0, loc) }}
	vectores := map[string]emisor.TipoDoc{
		"ingreso_carta_porte.json": emisor.IngresoCartaPorte, "ingreso.json": emisor.Ingreso,
		"pago.json": emisor.Pago, "egreso.json": emisor.Egreso, "nomina.json": emisor.Nomina,
		"traslado_carta_porte.json": emisor.TrasladoCartaPorte,
	}
	for n, tipo := range vectores {
		t.Run(n, func(t *testing.T) {
			b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "cfdi", n))
			if err != nil {
				t.Fatal(err)
			}
			c, err := cfdi.Decode(b)
			if err != nil {
				t.Fatal(err)
			}
			c.Completar(cfdi.Datos{Serie: "A", Folio: 1, Rfc: "EKU9003173C9", Nombre: "ESCUELA KEMPER URGATE",
				RegimenFiscal: "601", LugarExpedicion: "42501", RegistroPatronal: "B5510768108"})
			if err := v.Validate(context.Background(), tipo, c); err != nil {
				t.Fatalf("%v %+v", err, apperr.As(err).Fields)
			}
		})
	}
}
