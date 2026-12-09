package admin

import (
	"context"
	"encoding/base64"
	"errors"
	"slices"
	"strings"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/emisor"
	"github.com/ovaldezb/valheis-timbrado/internal/sat"
)

// UploadCSDInput es el cuerpo de la carga de CSD. La llave y la contraseña solo viajan al PAC.
type UploadCSDInput struct {
	CerBase64 string `json:"cer_base64"`
	KeyBase64 string `json:"key_base64"`
	Password  string `json:"password"`
}

// String evita que la contraseña o la llave lleguen a un log por accidente.
func (UploadCSDInput) String() string { return "UploadCSDInput{…}" }

// GoString hace lo mismo para %#v.
func (UploadCSDInput) GoString() string { return "UploadCSDInput{…}" }

// numeroPattern: el número de certificado del SAT son 20 dígitos.
func validNumero(n string) bool {
	if len(n) != 20 {
		return false
	}
	for _, c := range n {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func decodeB64(field, v string) ([]byte, error) {
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(v))
	if err != nil || len(b) == 0 {
		return nil, apperr.Invalid(field, "no es base64 válido o está vacío", "archivo en base64")
	}
	return b, nil
}

// UploadCSD valida el certificado y lo carga en el PAC (US3, FR-014, FR-015).
func (s *Service) UploadCSD(ctx context.Context, a Actor, rfc string, in UploadCSDInput) (emisor.Certificado, error) {
	rfc = normalizeRFC(rfc)
	if _, err := s.Emisores.Get(ctx, rfc); err != nil {
		return emisor.Certificado{}, repoErr(err, "El emisor "+rfc)
	}
	cer, err := decodeB64("cer_base64", in.CerBase64)
	if err != nil {
		return emisor.Certificado{}, err
	}
	key, err := decodeB64("key_base64", in.KeyBase64)
	if err != nil {
		return emisor.Certificado{}, err
	}
	if in.Password == "" {
		return emisor.Certificado{}, apperr.Invalid("password", "obligatorio", "contraseña de la llave")
	}
	c, err := sat.LeerCertificado(cer)
	switch {
	case errors.Is(err, sat.ErrCertNoSAT):
		return emisor.Certificado{}, apperr.Invalid("cer_base64", "no es un certificado emitido por el SAT", "CSD del SAT")
	case err != nil:
		return emisor.Certificado{}, apperr.Invalid("cer_base64", "no es un certificado válido", "archivo .cer")
	case c.RFC != rfc:
		return emisor.Certificado{}, apperr.Invalid("cer_base64", "el certificado pertenece a otro RFC", rfc)
	case c.EsFIEL:
		return emisor.Certificado{}, apperr.Invalid("cer_base64", "es una e.firma (FIEL), no un CSD", "certificado de sello digital")
	case !c.Vigente(s.now()):
		return emisor.Certificado{}, apperr.Invalid("cer_base64", "el certificado no está vigente",
			"vigente; vence "+c.ValidoHasta.Format("2006-01-02"))
	}
	if err := s.Pac.UploadCSD(ctx, cer, key, in.Password); err != nil {
		return emisor.Certificado{}, err
	}
	cert := emisor.Certificado{Numero: c.Numero, ValidoDesde: c.ValidoDesde, ValidoHasta: c.ValidoHasta, CargadoAt: s.now()}
	before, after, err := s.saveCertificados(ctx, rfc, func(list []emisor.Certificado) []emisor.Certificado {
		list = slices.DeleteFunc(list, func(x emisor.Certificado) bool { return x.Numero == cert.Numero })
		return append(list, cert)
	})
	if err != nil {
		// El CSD ya está en el PAC: repetir la carga es seguro y completa el registro.
		return emisor.Certificado{}, err
	}
	s.record(ctx, a, "csd.upload", "emisor/"+rfc, "ok", before.Certificados, after.Certificados)
	return cert, nil
}

// ListCSD lista los certificados del emisor registrados en el PAC.
func (s *Service) ListCSD(ctx context.Context, rfc string) ([]PacCert, error) {
	rfc = normalizeRFC(rfc)
	if _, err := s.Emisores.Get(ctx, rfc); err != nil {
		return nil, repoErr(err, "El emisor "+rfc)
	}
	certs, err := s.Pac.ListCSD(ctx, rfc)
	if err != nil {
		return nil, err
	}
	if certs == nil {
		certs = []PacCert{}
	}
	return certs, nil
}

// DisableCSD desactiva un certificado en el PAC y lo quita del emisor.
func (s *Service) DisableCSD(ctx context.Context, a Actor, rfc, numero string) error {
	rfc = normalizeRFC(rfc)
	if !validNumero(numero) {
		return apperr.Invalid("numero", "formato inválido", "20 dígitos")
	}
	e, err := s.Emisores.Get(ctx, rfc)
	if err != nil {
		return repoErr(err, "El emisor "+rfc)
	}
	if !slices.ContainsFunc(e.Certificados, func(c emisor.Certificado) bool { return c.Numero == numero }) {
		return apperr.New(apperr.NotFound, "not_found", "El emisor "+rfc+" no tiene el certificado "+numero)
	}
	if err := s.Pac.DisableCSD(ctx, numero); err != nil {
		return err
	}
	before, after, err := s.saveCertificados(ctx, rfc, func(list []emisor.Certificado) []emisor.Certificado {
		return slices.DeleteFunc(list, func(x emisor.Certificado) bool { return x.Numero == numero })
	})
	if err != nil {
		return err
	}
	s.record(ctx, a, "csd.disable", "emisor/"+rfc, "ok", before.Certificados, after.Certificados)
	return nil
}
