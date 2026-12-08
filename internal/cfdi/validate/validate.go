package validate

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"time"
	_ "time/tzdata" // la Lambda (provided.al2023) no trae la base de zonas horarias

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/catalog"
	"github.com/ovaldezb/valheis-timbrado/internal/cfdi"
	"github.com/ovaldezb/valheis-timbrado/internal/emisor"
	"github.com/ovaldezb/valheis-timbrado/internal/money"
	"github.com/ovaldezb/valheis-timbrado/internal/sat"
)

// Formato de fecha y hora del Anexo 20 (sin zona: hora local del lugar de expedición).
const LayoutFecha = "2006-01-02T15:04:05"

// Ventana de la fecha de emisión respecto a la hora del centro de México. El margen hacia el
// futuro cubre las zonas del país adelantadas al centro (Quintana Roo, +1 h); el SAT hace la
// validación exacta con la zona del código postal.
const (
	VentanaPasado = 72 * time.Hour
	VentanaFuturo = 65 * time.Minute
)

var (
	zonaMexico = mustZona("America/Mexico_City")
	reUUID     = regexp.MustCompile(`^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$`)
)

func mustZona(n string) *time.Location {
	l, err := time.LoadLocation(n)
	if err != nil {
		panic(err)
	}
	return l
}

// Validator valida comprobantes contra el Anexo 20 y los catálogos del SAT.
type Validator struct {
	Catalog catalog.Reader
	Now     func() time.Time
}

// Validate devuelve nil, un error de validación con todos los campos incorrectos, o un error
// Unavailable si un catálogo necesario no está cargado (falla cerrado).
func (v *Validator) Validate(ctx context.Context, tipo emisor.TipoDoc, c *cfdi.Comprobante) error {
	now := time.Now
	if v.Now != nil {
		now = v.Now
	}
	r := &run{ctx: ctx, cat: v.Catalog, now: now().In(zonaMexico)}
	r.comprobante(tipo, c)
	if r.fatal != nil {
		return r.fatal
	}
	return r.errs.Err()
}

// run acumula los errores de una validación.
type run struct {
	ctx   context.Context
	cat   catalog.Reader
	now   time.Time
	errs  apperr.Fields
	fatal error
	dm    int32 // decimales de la moneda del comprobante
}

func (r *run) add(path, reason, expected string) { r.errs.Add(path, reason, expected) }

func at(path string, i int) string { return fmt.Sprintf("%s[%d]", path, i) }

// req exige un valor.
func (r *run) req(path, v string) bool {
	if v == "" {
		r.add(path, "obligatorio", "")
		return false
	}
	return true
}

// ausente exige que el valor no venga.
func (r *run) ausente(path, v, motivo string) {
	if v != "" {
		r.add(path, "no debe registrarse: "+motivo, "")
	}
}

// igual exige un valor fijo.
func (r *run) igual(path, v, want string) {
	if v != want {
		r.add(path, "valor no permitido", want)
	}
}

// dec interpreta un importe no negativo. Si v está vacío no agrega error (eso lo decide req).
func (r *run) dec(path, v string) (money.Decimal, bool) {
	if v == "" {
		return money.Decimal{}, false
	}
	d, err := money.Parse(v)
	if err != nil || d.Sign() < 0 {
		r.add(path, "debe ser un decimal no negativo", "")
		return money.Decimal{}, false
	}
	return d, true
}

// positivo interpreta un valor que debe ser mayor que cero.
func (r *run) positivo(path, v string) (money.Decimal, bool) {
	d, ok := r.dec(path, v)
	if ok && d.Sign() == 0 {
		r.add(path, "debe ser mayor que cero", "")
		return d, false
	}
	return d, ok
}

// maxDec exige como máximo n decimales.
func (r *run) maxDec(path string, d money.Decimal, n int32) bool {
	if d.Scale() > n {
		r.add(path, fmt.Sprintf("tiene más de %d decimales", n), "")
		return false
	}
	return true
}

// mismo compara un valor recibido con el calculado.
func (r *run) mismo(path string, got, want money.Decimal) {
	if !got.Equal(want) {
		r.add(path, "no coincide con el valor calculado", want.String())
	}
}

// clave busca v en el catálogo. Vacío no es error (eso lo decide req).
func (r *run) clave(path, cat, v string) (catalog.Entry, bool) {
	if v == "" || r.fatal != nil {
		return catalog.Entry{}, false
	}
	e, ok, err := catalog.Lookup(r.ctx, r.cat, cat, v)
	if err != nil {
		r.fatal = err
		return catalog.Entry{}, false
	}
	if !ok {
		r.add(path, "la clave no existe en "+cat, "")
	}
	return e, ok
}

// claveReq combina req y clave.
func (r *run) claveReq(path, cat, v string) (catalog.Entry, bool) {
	if !r.req(path, v) {
		return catalog.Entry{}, false
	}
	return r.clave(path, cat, v)
}

func (r *run) fecha(path, v string) (time.Time, bool) {
	if !r.req(path, v) {
		return time.Time{}, false
	}
	t, err := time.ParseInLocation(LayoutFecha, v, zonaMexico)
	if err != nil {
		r.add(path, "formato de fecha inválido", "AAAA-MM-DDThh:mm:ss")
		return time.Time{}, false
	}
	return t, true
}

func (r *run) rfc(path, v string) (sat.Persona, bool) {
	if !r.req(path, v) {
		return "", false
	}
	p, ok := sat.ValidRFC(v)
	if !ok {
		r.add(path, "RFC inválido", "")
	}
	return p, ok
}

func (r *run) uuid(path, v string) {
	if r.req(path, v) && !reUUID.MatchString(v) {
		r.add(path, "UUID inválido", "")
	}
}

// decimalesMoneda lee los decimales de la moneda en c_Moneda (atributo "decimales").
func (r *run) decimalesMoneda(path, moneda string) (int32, bool) {
	e, ok := r.claveReq(path, catalog.Moneda, moneda)
	if !ok {
		return 0, false
	}
	n, err := strconv.Atoi(e.Attrs["decimales"])
	if err != nil || n < 0 || n > 6 {
		r.fatal = apperr.New(apperr.Unavailable, "catalog_unavailable",
			"El catálogo c_Moneda no tiene los decimales de "+moneda)
		return 0, false
	}
	return int32(n), true
}
