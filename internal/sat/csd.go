package sat

import (
	"crypto/x509"
	"encoding/asn1"
	"encoding/pem"
	"errors"
	"strings"
	"time"
)

// oidUniqueIdentifier (x500UniqueIdentifier) es donde el SAT pone "RFC" o "RFC / CURP".
var oidUniqueIdentifier = asn1.ObjectIdentifier{2, 5, 4, 45}

// Errores al leer un certificado.
var (
	ErrCertInvalido = errors.New("el archivo no es un certificado X.509 válido")
	ErrCertNoSAT    = errors.New("el certificado no tiene el formato del SAT")
)

// Certificado son los datos públicos de un .cer del SAT. Nunca incluye la llave privada.
type Certificado struct {
	RFC         string
	Nombre      string
	Numero      string
	ValidoDesde time.Time
	ValidoHasta time.Time
	// EsFIEL indica una e.firma: su KeyUsage incluye keyAgreement o dataEncipherment, que el CSD
	// no tiene (el CSD solo firma: digitalSignature y nonRepudiation).
	EsFIEL bool
}

// Vigente indica si el certificado es válido en el instante t.
func (c Certificado) Vigente(t time.Time) bool {
	return !t.Before(c.ValidoDesde) && !t.After(c.ValidoHasta)
}

// LeerCertificado interpreta un .cer en DER (lo que entrega el SAT) o en PEM.
func LeerCertificado(raw []byte) (Certificado, error) {
	der := raw
	if block, _ := pem.Decode(raw); block != nil {
		der = block.Bytes
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return Certificado{}, ErrCertInvalido
	}
	numero, ok := numeroCertificado(cert.SerialNumber.Bytes())
	if !ok {
		return Certificado{}, ErrCertNoSAT
	}
	rfc := ""
	for _, n := range cert.Subject.Names {
		if n.Type.Equal(oidUniqueIdentifier) {
			if s, ok := n.Value.(string); ok {
				first, _, _ := strings.Cut(s, "/")
				rfc = strings.ToUpper(strings.TrimSpace(first))
			}
		}
	}
	if rfc == "" {
		return Certificado{}, ErrCertNoSAT
	}
	return Certificado{
		RFC:         rfc,
		Nombre:      cert.Subject.CommonName,
		Numero:      numero,
		ValidoDesde: cert.NotBefore.UTC(),
		ValidoHasta: cert.NotAfter.UTC(),
		EsFIEL:      cert.KeyUsage&(x509.KeyUsageKeyAgreement|x509.KeyUsageDataEncipherment) != 0,
	}, nil
}

// numeroCertificado: el serial de los certificados del SAT son los dígitos ASCII del número de
// certificado (20 dígitos), p. ej. 0x3330303031… → "30001…".
func numeroCertificado(serial []byte) (string, bool) {
	if len(serial) != 20 {
		return "", false
	}
	for _, b := range serial {
		if b < '0' || b > '9' {
			return "", false
		}
	}
	return string(serial), true
}
