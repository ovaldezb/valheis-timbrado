package stamping

import "github.com/ovaldezb/valheis-timbrado/internal/apperr"

// Responsables de un fallo (spec 007, FR-003). Sirven para el triage: a quién le toca actuar.
const (
	RespCliente       = "cliente"       // datos de la solicitud o rechazo del SAT/SW por el contenido
	RespConfiguracion = "configuracion" // emisor, tenant o credenciales del PAC sin configurar
	RespPAC           = "pac"           // el PAC no respondió o no confirmó
	RespPlataforma    = "plataforma"    // nuestra infraestructura
)

// codigosConfiguracion son errores que se corrigen en la administración, no en la solicitud.
var codigosConfiguracion = map[string]bool{
	"emisor_incompleto":     true,
	"emisor_not_authorized": true,
	"pac_credentials":       true,
	"csd_cancelacion":       true, // spec 009: usuario o certificado rechazado por el SAT al cancelar
}

// Responsable clasifica un error registrado. nil (éxito) no tiene responsable.
func Responsable(e *ErrorInfo) string {
	if e == nil {
		return ""
	}
	if codigosConfiguracion[e.Codigo] {
		return RespConfiguracion
	}
	switch e.Tipo {
	case apperr.Validation, apperr.Conflict, apperr.Authorization, apperr.Authentication, apperr.NotFound:
		return RespCliente
	case apperr.Pac:
		return RespCliente // el SAT o SW rechazaron el contenido; el motivo está en el mensaje
	case apperr.Unavailable:
		if e.Origen == "pac" || e.Codigo == "pac_unavailable" || e.Codigo == "pac_pending" {
			return RespPAC
		}
	}
	return RespPlataforma
}
