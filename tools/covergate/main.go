// covergate falla si la cobertura de Go no alcanza el mínimo global o el de los paquetes fiscales
// (constitución, puertas de calidad: ≥ 80 % global y ≥ 90 % en validación y cálculo fiscal).
//
//	go run ./tools/covergate -profile coverage.out -min 80
package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"
)

// Paquetes de validación y cálculo fiscal: exigen ≥ 90 %.
var fiscal = []string{"internal/money", "internal/sat", "internal/cfdi"}

type counts struct{ total, covered int }

func (c counts) pct() float64 {
	if c.total == 0 {
		return 100
	}
	return 100 * float64(c.covered) / float64(c.total)
}

// parse lee un perfil de `go test -coverprofile` y agrupa por paquete. Un bloque que aparece
// varias veces (paquetes de prueba distintos) cuenta una sola vez, cubierto si alguno lo cubrió.
func parse(r io.Reader) (map[string]counts, error) {
	type block struct {
		stmts   int
		covered bool
	}
	blocks := map[string]block{}
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "mode:") || line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 3 {
			return nil, fmt.Errorf("línea inválida: %q", line)
		}
		stmts, err1 := strconv.Atoi(fields[1])
		hits, err2 := strconv.Atoi(fields[2])
		if err1 != nil || err2 != nil {
			return nil, fmt.Errorf("línea inválida: %q", line)
		}
		b := blocks[fields[0]]
		b.stmts = stmts
		b.covered = b.covered || hits > 0
		blocks[fields[0]] = b
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	pkgs := map[string]counts{}
	for id, b := range blocks {
		file, _, _ := strings.Cut(id, ":")
		pkg := path.Dir(file)
		c := pkgs[pkg]
		c.total += b.stmts
		if b.covered {
			c.covered += b.stmts
		}
		pkgs[pkg] = c
	}
	return pkgs, nil
}

func isFiscal(pkg string) bool {
	for _, f := range fiscal {
		if strings.HasSuffix(pkg, f) || strings.Contains(pkg, f+"/") {
			return true
		}
	}
	return false
}

// check devuelve los incumplimientos.
func check(pkgs map[string]counts, min float64) []string {
	var total counts
	var fails []string
	names := make([]string, 0, len(pkgs))
	for p := range pkgs {
		names = append(names, p)
	}
	sort.Strings(names)
	for _, p := range names {
		c := pkgs[p]
		total.total += c.total
		total.covered += c.covered
		if isFiscal(p) && c.pct() < 90 {
			fails = append(fails, fmt.Sprintf("%s: %.1f %% < 90 %% (paquete fiscal)", p, c.pct()))
		}
	}
	if total.pct() < min {
		fails = append(fails, fmt.Sprintf("global: %.1f %% < %.0f %%", total.pct(), min))
	}
	return fails
}

func main() {
	profile := flag.String("profile", "coverage.out", "perfil de cobertura")
	min := flag.Float64("min", 80, "cobertura global mínima")
	flag.Parse()
	f, err := os.Open(*profile)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	defer f.Close()
	pkgs, err := parse(f)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if fails := check(pkgs, *min); len(fails) > 0 {
		for _, m := range fails {
			fmt.Fprintln(os.Stderr, "cobertura insuficiente:", m)
		}
		os.Exit(1)
	}
	fmt.Println("cobertura OK")
}
