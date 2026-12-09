package catalog

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/money"
	"github.com/ovaldezb/valheis-timbrado/internal/sat"
)

var ctx = context.Background()

func TestLookupFailsClosed(t *testing.T) {
	m := Basic()
	if e, ok, err := Lookup(ctx, m, RegimenFiscal, "601"); err != nil || !ok || e.Clave != "601" {
		t.Errorf("%+v %v %v", e, ok, err)
	}
	if _, ok, err := Lookup(ctx, m, RegimenFiscal, "999"); err != nil || ok {
		t.Errorf("clave inexistente: %v %v", ok, err)
	}
	if _, _, err := Lookup(ctx, m, "c_NoCargado", "x"); apperr.As(err).Code != "catalog_unavailable" {
		t.Errorf("no cargado: %v", err)
	}
	broken := &Memory{Err: errors.New("db")}
	if _, _, err := Lookup(ctx, broken, RegimenFiscal, "601"); apperr.As(err).Type != apperr.Unavailable {
		t.Errorf("error: %v", err)
	}
}

func TestRegimenAplica(t *testing.T) {
	m := Basic()
	e601, _, _ := m.Get(ctx, RegimenFiscal, "601")
	e612, _, _ := m.Get(ctx, RegimenFiscal, "612")
	e626, _, _ := m.Get(ctx, RegimenFiscal, "626")
	if !RegimenAplica(e601, sat.Moral) || RegimenAplica(e601, sat.Fisica) ||
		!RegimenAplica(e612, sat.Fisica) || RegimenAplica(e612, sat.Moral) ||
		!RegimenAplica(e626, sat.Fisica) || !RegimenAplica(e626, sat.Moral) {
		t.Error("RegimenAplica")
	}
}

func TestTasaValida(t *testing.T) {
	m := Basic()
	cases := []struct {
		imp, factor string
		ret         bool
		tasa        string
		want        bool
	}{
		{"002", "Tasa", false, "0.160000", true},
		{"002", "Tasa", false, "0.16", true},
		{"002", "Tasa", false, "0.150000", false},
		{"002", "Tasa", true, "0.040000", true},  // rango de retención de IVA
		{"002", "Tasa", true, "0.106667", true},  // 2/3 del IVA
		{"002", "Tasa", true, "0.170000", false}, // fuera de rango
		{"001", "Tasa", true, "0.100000", true},  // ISR retenido
		{"001", "Tasa", false, "0.100000", false},
		{"003", "Tasa", false, "0.080000", false},
		{"002", "Cuota", false, "0.160000", false},
	}
	for _, c := range cases {
		got, err := TasaValida(ctx, m, c.imp, c.factor, c.ret, money.MustParse(c.tasa))
		if err != nil || got != c.want {
			t.Errorf("%+v: %v %v", c, got, err)
		}
	}
	if _, err := TasaValida(ctx, &Memory{}, "002", "Tasa", false, money.Zero); err == nil {
		t.Error("catálogo no cargado debe fallar")
	}
	bad := (&Memory{}).Add(TasaOCuota,
		Entry{Attrs: map[string]string{"rango_o_fijo": "Fijo", "valor_maximo": "x", "impuesto": "IVA", "factor": "Tasa", "traslado": "Sí"}},
		Entry{Attrs: map[string]string{"rango_o_fijo": "Rango", "valor_minimo": "x", "valor_maximo": "1", "impuesto": "IVA", "factor": "Tasa", "traslado": "Sí"}})
	if ok, err := TasaValida(ctx, bad, "002", "Tasa", false, money.MustParse("0.5")); ok || err != nil {
		t.Errorf("renglones inválidos se ignoran: %v %v", ok, err)
	}
	failing := &Memory{Err: errors.New("db")}
	if _, err := TasaValida(ctx, failing, "002", "Tasa", false, money.Zero); err == nil {
		t.Error("error de base")
	}
}

type countingReader struct {
	*Memory
	loaded, gets, lists int
}

func (c *countingReader) Loaded(ctx context.Context, cat string) (bool, error) {
	c.loaded++
	return c.Memory.Loaded(ctx, cat)
}
func (c *countingReader) Get(ctx context.Context, cat, k string) (Entry, bool, error) {
	c.gets++
	return c.Memory.Get(ctx, cat, k)
}
func (c *countingReader) List(ctx context.Context, cat string) ([]Entry, error) {
	c.lists++
	return c.Memory.List(ctx, cat)
}

func TestCached(t *testing.T) {
	inner := &countingReader{Memory: Basic()}
	now := time.Unix(0, 0)
	c := NewCached(inner, time.Minute, func() time.Time { return now })
	for range 3 {
		c.Loaded(ctx, RegimenFiscal)
		c.Get(ctx, RegimenFiscal, "601")
		c.List(ctx, TasaOCuota)
		c.Loaded(ctx, "c_NoCargado")
	}
	if inner.gets != 1 || inner.lists != 1 || inner.loaded != 4 {
		t.Errorf("gets=%d lists=%d loaded=%d (el 'no cargado' no se cachea)", inner.gets, inner.lists, inner.loaded)
	}
	now = now.Add(2 * time.Minute)
	c.Get(ctx, RegimenFiscal, "601")
	if inner.gets != 2 {
		t.Error("debe expirar")
	}
	if ok, _ := c.Loaded(ctx, "c_NoCargado"); ok {
		t.Error("no cargado")
	}
	failing := NewCached(&Memory{Err: errors.New("db")}, time.Minute, nil)
	if _, err := failing.Loaded(ctx, RegimenFiscal); err == nil {
		t.Error("debe propagar el error")
	}
}
