package validate

import (
	"testing"

	"github.com/ovaldezb/valheis-timbrado/internal/money"
)

var d = money.MustParse

func TestMedio(t *testing.T) {
	for dec, want := range map[int32]string{0: "0.5", 1: "0.05", 2: "0.005", 6: "0.0000005"} {
		if got := medio(dec); !got.Equal(d(want)) {
			t.Errorf("medio(%d) = %s, quiero %s", dec, got, want)
		}
	}
}

func TestLimitesImporte(t *testing.T) {
	cases := []struct {
		cant, vu  string
		dImp      int32
		inf, sup  string
		ok, fuera []string
	}{
		// 1 × 10000.00: inf = 0.5×9999.995 = 4999.99; sup = 1.5×10000.005 = 15000.01 (cantidad sin
		// decimales da un margen amplio, como en el Anexo 20).
		{"1", "10000.00", 2, "4999.99", "15000.01", []string{"10000.00"}, []string{"15000.02"}},
		// 3.000 × 33.333333: inf = 2.9995×33.3333325 = 99.98… ; sup = 3.0005×33.3333335 = 100.0167…
		{"3.000", "33.333333", 2, "99.98", "100.02", []string{"99.99", "100.00", "100.01"}, []string{"99.97", "100.03"}},
		// Sin decimales en ValorUnitario el margen es ½: sup = 0.55×0.5 = 0.275 → 0.28.
		{"0.5", "0", 2, "0.00", "0.28", []string{"0.00"}, []string{"0.29"}},
	}
	for _, c := range cases {
		inf, sup := LimitesImporte(d(c.cant), d(c.vu), c.dImp)
		if inf.String() != c.inf || sup.String() != c.sup {
			t.Errorf("%s×%s: [%s, %s], quiero [%s, %s]", c.cant, c.vu, inf, sup, c.inf, c.sup)
		}
		for _, v := range c.ok {
			if !Dentro(d(v), inf, sup) {
				t.Errorf("%s×%s: %s debería estar dentro", c.cant, c.vu, v)
			}
		}
		for _, v := range c.fuera {
			if Dentro(d(v), inf, sup) {
				t.Errorf("%s×%s: %s debería estar fuera", c.cant, c.vu, v)
			}
		}
	}
}

func TestLimitesImpuesto(t *testing.T) {
	cases := []struct {
		base, tasa string
		dImp       int32
		inf, sup   string
	}{
		{"10000.00", "0.160000", 2, "1599.99", "1600.01"},
		{"10000.00", "0.040000", 2, "399.99", "400.01"},
		{"1000.00", "0.160000", 2, "159.99", "160.01"},
		{"333.33", "0.160000", 2, "53.33", "53.34"},
		{"0.01", "0.160000", 6, "0.000800", "0.002400"},
		{"0.000001", "0.160000", 2, "0.00", "0.01"},
	}
	for _, c := range cases {
		inf, sup := LimitesImpuesto(d(c.base), d(c.tasa), c.dImp)
		if inf.String() != c.inf || sup.String() != c.sup {
			t.Errorf("%s×%s: [%s, %s], quiero [%s, %s]", c.base, c.tasa, inf, sup, c.inf, c.sup)
		}
	}
}
