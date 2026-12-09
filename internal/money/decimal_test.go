package money

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestParseAndString(t *testing.T) {
	cases := []struct{ in, want string }{
		{"0", "0"},
		{"12", "12"},
		{"12.50", "12.50"},
		{"-0.005", "-0.005"},
		{"+3.1", "3.1"},
		{".5", "0.5"},
		{"0001.000", "1.000"},
		{"123456789012345678901234567890.123456", "123456789012345678901234567890.123456"},
	}
	for _, c := range cases {
		d, err := Parse(c.in)
		if err != nil {
			t.Fatalf("Parse(%q): %v", c.in, err)
		}
		if got := d.String(); got != c.want {
			t.Errorf("Parse(%q).String() = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestParseRejectsInvalid(t *testing.T) {
	for _, in := range []string{"", "-", ".", "1.", "1e3", "1,000.00", " 1", "NaN", "Inf", "1.2.3", "--1", "0x10"} {
		if _, err := Parse(in); !errors.Is(err, ErrInvalid) {
			t.Errorf("Parse(%q) err = %v, want ErrInvalid", in, err)
		}
	}
}

func TestArithmetic(t *testing.T) {
	a, b := MustParse("100.10"), MustParse("0.016")
	if got := a.Add(b).String(); got != "100.116" {
		t.Errorf("Add = %s", got)
	}
	if got := a.Sub(b).String(); got != "100.084" {
		t.Errorf("Sub = %s", got)
	}
	if got := a.Mul(b).String(); got != "1.60160" {
		t.Errorf("Mul = %s", got)
	}
	if got := a.Neg().String(); got != "-100.10" {
		t.Errorf("Neg = %s", got)
	}
	if got := MustParse("-2.5").Abs().String(); got != "2.5" {
		t.Errorf("Abs = %s", got)
	}
	if !Zero.IsZero() || Zero.String() != "0" || Zero.Add(FromInt(2)).String() != "2" {
		t.Error("el valor cero debe comportarse como 0")
	}
}

func TestCompare(t *testing.T) {
	if !MustParse("1.50").Equal(MustParse("1.5")) {
		t.Error("1.50 debe ser igual a 1.5")
	}
	if MustParse("1.49").Cmp(MustParse("1.5")) != -1 || MustParse("-1").Cmp(Zero) != -1 {
		t.Error("Cmp incorrecto")
	}
	if MustParse("-0.01").Sign() != -1 || MustParse("0.00").Sign() != 0 {
		t.Error("Sign incorrecto")
	}
}

func TestRoundHalfUp(t *testing.T) {
	cases := []struct {
		in     string
		places int32
		want   string
	}{
		{"2.345", 2, "2.35"},
		{"2.344", 2, "2.34"},
		{"-2.345", 2, "-2.35"},
		{"-2.344", 2, "-2.34"},
		{"0.005", 2, "0.01"},
		{"25.44827586", 2, "25.45"},
		{"1.5", 0, "2"},
		{"-1.5", 0, "-2"},
		{"1.2", 4, "1.2000"},
		{"0.16", 6, "0.160000"},
	}
	for _, c := range cases {
		if got := MustParse(c.in).Round(c.places).String(); got != c.want {
			t.Errorf("Round(%s, %d) = %s, want %s", c.in, c.places, got, c.want)
		}
	}
}

func TestTruncate(t *testing.T) {
	if got := MustParse("2.349").Truncate(2).String(); got != "2.34" {
		t.Errorf("Truncate = %s", got)
	}
	if got := MustParse("-2.349").Truncate(2).String(); got != "-2.34" {
		t.Errorf("Truncate negativo = %s", got)
	}
	if got := MustParse("2.3").Truncate(3).String(); got != "2.300" {
		t.Errorf("Truncate amplía = %s", got)
	}
}

func TestStringFixedPadsSmallValues(t *testing.T) {
	if got := MustParse("0.0001").String(); got != "0.0001" {
		t.Errorf("got %s", got)
	}
	if got := MustParse("-0.0001").StringFixed(6); got != "-0.000100" {
		t.Errorf("got %s", got)
	}
}

func TestJSONRoundTripWithoutFloat(t *testing.T) {
	var v struct {
		A Decimal `json:"a"`
		B Decimal `json:"b"`
	}
	// 0.1 + 0.2 en flotante sería 0.30000000000000004
	if err := json.Unmarshal([]byte(`{"a":"0.1","b":0.2}`), &v); err != nil {
		t.Fatal(err)
	}
	if got := v.A.Add(v.B).String(); got != "0.3" {
		t.Errorf("0.1+0.2 = %s", got)
	}
	out, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != `{"a":"0.1","b":"0.2"}` {
		t.Errorf("Marshal = %s", out)
	}
	if err := json.Unmarshal([]byte(`{"a":"1e2"}`), &v); err == nil {
		t.Error("debe rechazar exponentes")
	}
	if err := json.Unmarshal([]byte(`{"a":true}`), &v); err == nil {
		t.Error("debe rechazar booleanos")
	}
}

func TestMustParsePanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("MustParse debe entrar en pánico")
		}
	}()
	MustParse("x")
}

func TestRoundUp(t *testing.T) {
	cases := []struct {
		in     string
		places int32
		want   string
	}{
		{"1.001", 2, "1.01"},
		{"1.000", 2, "1.00"},
		{"1.009", 2, "1.01"},
		{"-1.001", 2, "-1.01"},
		{"0.0000001", 6, "0.000001"},
		{"5", 2, "5.00"},
		{"159.9999", 2, "160.00"},
	}
	for _, c := range cases {
		if got := MustParse(c.in).RoundUp(c.places).String(); got != c.want {
			t.Errorf("RoundUp(%s, %d) = %s, quiero %s", c.in, c.places, got, c.want)
		}
	}
}

func TestQuo(t *testing.T) {
	cases := []struct {
		a, b   string
		places int32
		want   string
	}{
		{"100.00", "1", 2, "100.00"},
		{"1000.00", "20.5", 2, "48.78"},
		{"1", "3", 6, "0.333333"},
		{"2", "3", 2, "0.67"},
		{"-2", "3", 2, "-0.67"},
		{"0.005", "1", 2, "0.01"},
	}
	for _, c := range cases {
		if got := MustParse(c.a).Quo(MustParse(c.b), c.places).String(); got != c.want {
			t.Errorf("%s/%s = %s, quiero %s", c.a, c.b, got, c.want)
		}
	}
	defer func() {
		if recover() == nil {
			t.Fatal("se esperaba panic")
		}
	}()
	MustParse("1").Quo(MustParse("0"), 2)
}
