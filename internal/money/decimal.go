// Package money implementa un decimal exacto sobre math/big para importes, tasas y cantidades
// fiscales (constitución, Principio IV). Nunca usa punto flotante.
package money

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"
)

// Decimal es un número decimal exacto e inmutable: valor = coef × 10^(-scale).
// El valor cero de Decimal es 0.
type Decimal struct {
	coef  *big.Int
	scale int32
}

// ErrInvalid se devuelve al leer un texto que no es un decimal válido.
var ErrInvalid = errors.New("decimal inválido")

var ten = big.NewInt(10)

// Zero es el decimal 0.
var Zero = Decimal{}

// Parse lee un decimal en notación simple: signo opcional, dígitos y punto decimal opcional.
// Rechaza exponentes, separadores de miles, espacios, "NaN" e "Inf".
func Parse(s string) (Decimal, error) {
	if s == "" {
		return Decimal{}, ErrInvalid
	}
	digits := s
	neg := false
	switch digits[0] {
	case '-':
		neg = true
		digits = digits[1:]
	case '+':
		digits = digits[1:]
	}
	intPart, fracPart, hasDot := strings.Cut(digits, ".")
	if intPart == "" && fracPart == "" {
		return Decimal{}, ErrInvalid
	}
	if hasDot && fracPart == "" {
		return Decimal{}, ErrInvalid
	}
	for _, part := range []string{intPart, fracPart} {
		for _, r := range part {
			if r < '0' || r > '9' {
				return Decimal{}, ErrInvalid
			}
		}
	}
	coef, ok := new(big.Int).SetString(intPart+fracPart, 10)
	if !ok {
		return Decimal{}, ErrInvalid
	}
	if neg {
		coef.Neg(coef)
	}
	return Decimal{coef: coef, scale: int32(len(fracPart))}, nil
}

// MustParse es Parse para constantes de código y pruebas; entra en pánico si el texto es inválido.
func MustParse(s string) Decimal {
	d, err := Parse(s)
	if err != nil {
		panic(fmt.Sprintf("money.MustParse(%q): %v", s, err))
	}
	return d
}

// FromInt crea un decimal entero.
func FromInt(n int64) Decimal { return Decimal{coef: big.NewInt(n)} }

func (d Decimal) c() *big.Int {
	if d.coef == nil {
		return new(big.Int)
	}
	return d.coef
}

// Scale devuelve el número de decimales con que está representado el valor.
func (d Decimal) Scale() int32 { return d.scale }

func pow10(n int32) *big.Int { return new(big.Int).Exp(ten, big.NewInt(int64(n)), nil) }

// rescaled devuelve el coeficiente expresado con una escala mayor o igual a la actual.
func (d Decimal) rescaled(scale int32) *big.Int {
	if scale == d.scale {
		return new(big.Int).Set(d.c())
	}
	return new(big.Int).Mul(d.c(), pow10(scale-d.scale))
}

func align(a, b Decimal) (*big.Int, *big.Int, int32) {
	s := max(a.scale, b.scale)
	return a.rescaled(s), b.rescaled(s), s
}

// Add devuelve d + o.
func (d Decimal) Add(o Decimal) Decimal {
	x, y, s := align(d, o)
	return Decimal{coef: x.Add(x, y), scale: s}
}

// Sub devuelve d - o.
func (d Decimal) Sub(o Decimal) Decimal {
	x, y, s := align(d, o)
	return Decimal{coef: x.Sub(x, y), scale: s}
}

// Mul devuelve d × o con escala exacta (suma de escalas).
func (d Decimal) Mul(o Decimal) Decimal {
	return Decimal{coef: new(big.Int).Mul(d.c(), o.c()), scale: d.scale + o.scale}
}

// Neg devuelve -d.
func (d Decimal) Neg() Decimal { return Decimal{coef: new(big.Int).Neg(d.c()), scale: d.scale} }

// Abs devuelve |d|.
func (d Decimal) Abs() Decimal { return Decimal{coef: new(big.Int).Abs(d.c()), scale: d.scale} }

// Cmp compara d con o: -1, 0 o 1.
func (d Decimal) Cmp(o Decimal) int {
	x, y, _ := align(d, o)
	return x.Cmp(y)
}

// Equal indica si d y o valen lo mismo, sin importar la escala (1.50 == 1.5).
func (d Decimal) Equal(o Decimal) bool { return d.Cmp(o) == 0 }

// Sign devuelve -1, 0 o 1.
func (d Decimal) Sign() int { return d.c().Sign() }

// IsZero indica si el valor es cero.
func (d Decimal) IsZero() bool { return d.Sign() == 0 }

// Round redondea a `places` decimales con ROUND_HALF_UP (el 5 se aleja del cero), la regla por
// omisión del Anexo 20. Si `places` es mayor que la escala actual, solo agrega ceros.
func (d Decimal) Round(places int32) Decimal {
	if places >= d.scale {
		return Decimal{coef: d.rescaled(places), scale: places}
	}
	div := pow10(d.scale - places)
	q, r := new(big.Int).QuoRem(d.c(), div, new(big.Int))
	// |r| * 2 >= div → se aleja del cero
	r2 := new(big.Int).Abs(r)
	r2.Lsh(r2, 1)
	if r2.Cmp(div) >= 0 {
		if d.c().Sign() < 0 {
			q.Sub(q, big.NewInt(1))
		} else {
			q.Add(q, big.NewInt(1))
		}
	}
	return Decimal{coef: q, scale: places}
}

// Quo divide entre o y redondea el resultado a `places` decimales (ROUND_HALF_UP). Dividir entre
// cero es un error de programación: el llamador valida antes que el divisor sea positivo.
func (d Decimal) Quo(o Decimal, places int32) Decimal {
	if o.Sign() == 0 {
		panic("money: división entre cero")
	}
	// d/o = (dc/10^ds) / (oc/10^os); se calcula con un decimal extra y se redondea.
	extra := places + 1
	num := new(big.Int).Mul(d.c(), pow10(extra+o.scale))
	den := new(big.Int).Mul(o.c(), pow10(d.scale))
	q := new(big.Int).Quo(num, den)
	return Decimal{coef: q, scale: extra}.Round(places)
}

// RoundUp redondea a `places` decimales alejándose del cero cuando hay residuo: el "redondeo
// hacia arriba" del límite superior en las validaciones del Anexo 20.
func (d Decimal) RoundUp(places int32) Decimal {
	if places >= d.scale {
		return Decimal{coef: d.rescaled(places), scale: places}
	}
	q, r := new(big.Int).QuoRem(d.c(), pow10(d.scale-places), new(big.Int))
	switch r.Sign() {
	case 1:
		q.Add(q, big.NewInt(1))
	case -1:
		q.Sub(q, big.NewInt(1))
	}
	return Decimal{coef: q, scale: places}
}

// Truncate corta a `places` decimales sin redondear (hacia el cero).
func (d Decimal) Truncate(places int32) Decimal {
	if places >= d.scale {
		return Decimal{coef: d.rescaled(places), scale: places}
	}
	q := new(big.Int).Quo(d.c(), pow10(d.scale-places))
	return Decimal{coef: q, scale: places}
}

// String devuelve el valor con exactamente Scale() decimales, sin exponentes.
func (d Decimal) String() string {
	c := d.c()
	neg := c.Sign() < 0
	digits := new(big.Int).Abs(c).String()
	if d.scale > 0 {
		if pad := int(d.scale) + 1 - len(digits); pad > 0 {
			digits = strings.Repeat("0", pad) + digits
		}
		cut := len(digits) - int(d.scale)
		digits = digits[:cut] + "." + digits[cut:]
	}
	if neg {
		return "-" + digits
	}
	return digits
}

// StringFixed devuelve el valor redondeado (ROUND_HALF_UP) a `places` decimales.
func (d Decimal) StringFixed(places int32) string { return d.Round(places).String() }

// MarshalJSON serializa como cadena, para no perder precisión en el cliente.
func (d Decimal) MarshalJSON() ([]byte, error) { return json.Marshal(d.String()) }

// UnmarshalJSON acepta una cadena ("12.50") o un número JSON (12.50), siempre sin pasar por
// float64.
func (d *Decimal) UnmarshalJSON(b []byte) error {
	s := string(b)
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		var str string
		if err := json.Unmarshal(b, &str); err != nil {
			return err
		}
		s = str
	}
	v, err := Parse(s)
	if err != nil {
		return fmt.Errorf("%w: %q", ErrInvalid, s)
	}
	*d = v
	return nil
}
