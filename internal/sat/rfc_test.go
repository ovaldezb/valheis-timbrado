package sat

import "testing"

func TestValidRFC(t *testing.T) {
	cases := []struct {
		rfc  string
		want Persona
		ok   bool
	}{
		{"EKU9003173C9", Moral, true}, // RFC de prueba del SAT
		{"XIQB891116QE4", Fisica, true},
		{"XAXX010101000", Fisica, true},
		{"XEXX010101000", Fisica, true},
		{"ÑAB010101AB1", Moral, true},
		{"A&B010101AB1", Moral, true},
		{"EKU900317", "", false},
		{"EKU9013173C9", "", false}, // mes 13
		{"EKU9002303C9", "", false}, // 30 de febrero
		{"eku9003173C9", "", false},
		{"EKU9003173C9 ", "", false},
		{"EKUX9003173C9X", "", false},
	}
	for _, c := range cases {
		got, ok := ValidRFC(c.rfc)
		if ok != c.ok || got != c.want {
			t.Errorf("ValidRFC(%q) = %q, %v; want %q, %v", c.rfc, got, ok, c.want, c.ok)
		}
	}
}
