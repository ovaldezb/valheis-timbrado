package catalog

import (
	"context"
	"testing"
)

func TestTimbradoFixture(t *testing.T) {
	m := Timbrado()
	for _, cat := range []string{Moneda, UsoCFDI, ClaveProdServCP, ConfigAutotransp, Estado, TasaOCuota, RegimenFiscal} {
		if ok, _ := m.Loaded(context.Background(), cat); !ok {
			t.Errorf("%s no cargado", cat)
		}
	}
	e, ok, _ := m.Get(context.Background(), Moneda, "MXN")
	if !ok || e.Attrs["decimales"] != "2" || e.Catalogo != Moneda {
		t.Fatalf("MXN = %+v", e)
	}
	if !Si("Sí") || Si("No") {
		t.Fatal("Si")
	}
}
