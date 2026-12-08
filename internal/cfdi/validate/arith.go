// Package validate aplica las reglas del Anexo 20 (CFDI 4.0), Carta Porte 3.1 y Pagos 2.0 antes de
// enviar un comprobante al PAC. Nunca corrige valores: informa el campo, el motivo y el valor
// esperado (FR-013, FR-016).
package validate

import "github.com/ovaldezb/valheis-timbrado/internal/money"

// medio es ½·10^-dec: la mitad de la unidad del último decimal registrado.
func medio(dec int32) money.Decimal {
	if dec <= 0 {
		return money.MustParse("0.5")
	}
	return money.FromInt(5).Quo(money.FromInt(10), dec+1).Quo(pow10(dec), dec+1)
}

func pow10(n int32) money.Decimal {
	d := money.FromInt(1)
	for range n {
		d = d.Mul(money.FromInt(10))
	}
	return d
}

// LimitesImporte devuelve los límites del Anexo 20 para el Importe de un concepto:
//
//	inferior = (Cantidad − ½·10^−dc)·(ValorUnitario − ½·10^−dv), truncado
//	superior = (Cantidad + ½·10^−dc)·(ValorUnitario + ½·10^−dv), redondeado hacia arriba
//
// donde dc y dv son los decimales registrados en Cantidad y ValorUnitario, y el resultado se
// expresa con los decimales del Importe (dImp).
func LimitesImporte(cantidad, valorUnitario money.Decimal, dImp int32) (inf, sup money.Decimal) {
	mc, mv := medio(cantidad.Scale()), medio(valorUnitario.Scale())
	inf = cantidad.Sub(mc).Mul(valorUnitario.Sub(mv)).Truncate(dImp)
	sup = cantidad.Add(mc).Mul(valorUnitario.Add(mv)).RoundUp(dImp)
	if inf.Sign() < 0 {
		inf = money.FromInt(0).Round(dImp)
	}
	return inf, sup
}

// LimitesImpuesto devuelve los límites para el Importe de un traslado o retención:
//
//	inferior = (Base − ½·10^−db)·TasaOCuota, truncado
//	superior = (Base + ½·10^−db)·TasaOCuota, redondeado hacia arriba
func LimitesImpuesto(base, tasa money.Decimal, dImp int32) (inf, sup money.Decimal) {
	mb := medio(base.Scale())
	inf = base.Sub(mb).Mul(tasa).Truncate(dImp)
	sup = base.Add(mb).Mul(tasa).RoundUp(dImp)
	if inf.Sign() < 0 {
		inf = money.FromInt(0).Round(dImp)
	}
	return inf, sup
}

// Dentro indica si inf ≤ v ≤ sup.
func Dentro(v, inf, sup money.Decimal) bool { return v.Cmp(inf) >= 0 && v.Cmp(sup) <= 0 }
