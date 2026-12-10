package admin

import (
	"regexp"
	"time"
	_ "time/tzdata" // la zona de facturación no depende de la imagen de la Lambda

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
)

// ZonaFacturacion es la zona en la que se cortan los meses (la misma que el uso de la spec 002).
var ZonaFacturacion = mustZone("America/Mexico_City")

var rePeriodo = regexp.MustCompile(`^[0-9]{4}-(0[1-9]|1[0-2])$`)

func mustZone(name string) *time.Location {
	z, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return z
}

// RangoPeriodo convierte "AAAA-MM" en [desde, hasta) en UTC, con los bordes en la hora de la
// Ciudad de México.
func RangoPeriodo(p string) (time.Time, time.Time, error) {
	if !rePeriodo.MatchString(p) {
		return time.Time{}, time.Time{}, apperr.Invalid("periodo", "formato inválido", "AAAA-MM")
	}
	t, err := time.ParseInLocation("2006-01", p, ZonaFacturacion)
	if err != nil {
		return time.Time{}, time.Time{}, apperr.Invalid("periodo", "formato inválido", "AAAA-MM")
	}
	return t.UTC(), t.AddDate(0, 1, 0).UTC(), nil
}

// PeriodoDe es el mes (AAAA-MM) de un instante, en la hora de la Ciudad de México.
func PeriodoDe(t time.Time) string { return t.In(ZonaFacturacion).Format("2006-01") }
