package main

import (
	"strings"
	"testing"
)

const profile = `mode: atomic
m/internal/money/d.go:1.1,2.2 8 1
m/internal/money/d.go:3.1,4.2 2 0
m/internal/money/d.go:3.1,4.2 2 1
m/internal/obs/o.go:1.1,2.2 5 0
m/internal/obs/o.go:3.1,4.2 5 1
`

func TestParseMergesDuplicateBlocks(t *testing.T) {
	pkgs, err := parse(strings.NewReader(profile))
	if err != nil {
		t.Fatal(err)
	}
	if c := pkgs["m/internal/money"]; c.total != 10 || c.covered != 10 {
		t.Errorf("money = %+v", c)
	}
	if c := pkgs["m/internal/obs"]; c.pct() != 50 {
		t.Errorf("obs = %+v", c)
	}
}

func TestCheck(t *testing.T) {
	pkgs, _ := parse(strings.NewReader(profile))
	if f := check(pkgs, 70); len(f) != 0 {
		t.Errorf("75 %% global con mínimo 70: %v", f)
	}
	if f := check(pkgs, 80); len(f) != 1 || !strings.HasPrefix(f[0], "global") {
		t.Errorf("mínimo 80: %v", f)
	}
	low := map[string]counts{"m/internal/money": {total: 10, covered: 8}}
	if f := check(low, 0); len(f) != 1 || !strings.Contains(f[0], "fiscal") {
		t.Errorf("fiscal: %v", f)
	}
	if (counts{}).pct() != 100 {
		t.Error("sin sentencias = 100 %")
	}
}

func TestParseRejectsGarbage(t *testing.T) {
	if _, err := parse(strings.NewReader("x y\n")); err == nil {
		t.Error("debe fallar")
	}
	if _, err := parse(strings.NewReader("a b c\n")); err == nil {
		t.Error("debe fallar con números inválidos")
	}
}
