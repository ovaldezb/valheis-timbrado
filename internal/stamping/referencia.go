package stamping

import (
	"errors"
	"regexp"

	"github.com/ovaldezb/valheis-timbrado/internal/emisor"
)

// HeaderReferencia es el header con la referencia del cliente (spec 008).
const HeaderReferencia = "X-Referencia"

// ErrReferenciaExiste indica que otra solicitud activa ya usa la referencia.
var ErrReferenciaExiste = errors.New("la referencia ya existe")

var reReferencia = regexp.MustCompile(`^[A-Za-z0-9_.:/#-]{1,64}$`)

// RefUnica es la llave de unicidad de una referencia: por tenant, emisor y tipo de documento,
// así el mismo ticket puede tener su factura y, después, su complemento de pago. Vacía si no
// hay referencia.
func RefUnica(tenantID, rfc string, tipo emisor.TipoDoc, referencia string) string {
	if referencia == "" {
		return ""
	}
	return tenantID + "|" + rfc + "|" + string(tipo) + "|" + referencia
}
