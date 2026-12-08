package admin

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/base64"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"testing"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/emisor"
)

const numeroPrueba = "30001000000500003416"

func testCert(t *testing.T, serial, rfc string, usage x509.KeyUsage, from, to time.Time) string {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tpl := &x509.Certificate{
		SerialNumber: new(big.Int).SetBytes([]byte(serial)),
		Subject: pkix.Name{CommonName: "PRUEBA", ExtraNames: []pkix.AttributeTypeAndValue{
			{Type: asn1.ObjectIdentifier{2, 5, 4, 45}, Value: rfc + " / XIQB891116MGRMZR05"}}},
		NotBefore: from, NotAfter: to, KeyUsage: usage,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(der)
}

var csdUsage = x509.KeyUsageDigitalSignature | x509.KeyUsageContentCommitment

func validCSD(t *testing.T) UploadCSDInput {
	return UploadCSDInput{
		CerBase64: testCert(t, numeroPrueba, "EKU9003173C9", csdUsage, t0.AddDate(-1, 0, 0), t0.AddDate(3, 0, 0)),
		KeyBase64: base64.StdEncoding.EncodeToString([]byte("llave-cifrada")), Password: "12345678a",
	}
}

func TestUploadCSD(t *testing.T) {
	f := newFixture()
	f.seedEmisor()
	in := validCSD(t)
	c, err := f.UploadCSD(ctx, actor, "EKU9003173C9", in)
	if err != nil {
		t.Fatal(err)
	}
	if c.Numero != numeroPrueba || f.pac.Uploads != 1 || f.pac.Password != "12345678a" {
		t.Errorf("%+v", c)
	}
	v, _ := f.GetEmisor(ctx, "EKU9003173C9")
	if len(v.Certificados) != 1 || !v.Completitud[emisor.Ingreso].Completo || v.Version != 2 {
		t.Errorf("emisor: %+v", v)
	}
	// Recargar el mismo certificado no lo duplica.
	if _, err := f.UploadCSD(ctx, actor, "EKU9003173C9", in); err != nil {
		t.Fatal(err)
	}
	v, _ = f.GetEmisor(ctx, "EKU9003173C9")
	if len(v.Certificados) != 1 {
		t.Errorf("duplicado: %+v", v.Certificados)
	}
	everything := f.logs.String()
	for _, r := range f.audit.Records {
		s, _ := jsonString(r)
		everything += s
	}
	if contains(everything, "12345678a") || contains(everything, in.KeyBase64) {
		t.Error("la contraseña o la llave aparecen en logs o auditoría")
	}
	if fmt.Sprintf("%v %+v %#v", in, in, in) != "UploadCSDInput{…} UploadCSDInput{…} UploadCSDInput{…}" {
		t.Error("el input no debe imprimirse")
	}
}

func TestUploadCSDRejectsBeforePac(t *testing.T) {
	f := newFixture()
	f.seedEmisor()
	key := base64.StdEncoding.EncodeToString([]byte("k"))
	cases := map[string]UploadCSDInput{
		"otro rfc": {CerBase64: testCert(t, numeroPrueba, "XIQB891116QE4", csdUsage, t0, t0.AddDate(1, 0, 0)), KeyBase64: key, Password: "p"},
		"fiel":     {CerBase64: testCert(t, numeroPrueba, "EKU9003173C9", csdUsage|x509.KeyUsageKeyAgreement, t0, t0.AddDate(1, 0, 0)), KeyBase64: key, Password: "p"},
		"vencido":  {CerBase64: testCert(t, numeroPrueba, "EKU9003173C9", csdUsage, t0.AddDate(-4, 0, 0), t0.AddDate(0, 0, -1)), KeyBase64: key, Password: "p"},
		"no sat":   {CerBase64: testCert(t, "123", "EKU9003173C9", csdUsage, t0, t0.AddDate(1, 0, 0)), KeyBase64: key, Password: "p"},
		"basura":   {CerBase64: base64.StdEncoding.EncodeToString([]byte("x")), KeyBase64: key, Password: "p"},
		"no b64":   {CerBase64: "%%", KeyBase64: key, Password: "p"},
		"sin key":  {CerBase64: validCSD(t).CerBase64, KeyBase64: "", Password: "p"},
		"sin pwd":  {CerBase64: validCSD(t).CerBase64, KeyBase64: key},
	}
	for name, in := range cases {
		_, err := f.UploadCSD(ctx, actor, "EKU9003173C9", in)
		if apperr.As(err).Type != apperr.Validation {
			t.Errorf("%s: %v", name, err)
		}
	}
	if f.pac.Uploads != 0 {
		t.Error("ningún caso inválido debe llegar al PAC")
	}
	if _, err := f.UploadCSD(ctx, actor, "XIQB891116QE4", validCSD(t)); apperr.As(err).Type != apperr.NotFound {
		t.Error(err)
	}
	f.pac.Fail = apperr.New(apperr.Pac, "pac_error", "El PAC rechazó el certificado").WithDetail("CSD inválido")
	if _, err := f.UploadCSD(ctx, actor, "EKU9003173C9", validCSD(t)); apperr.As(err).Detail != "CSD inválido" {
		t.Error(err)
	}
}

func TestUploadCSDStorageFails(t *testing.T) {
	f := newFixture()
	f.seedEmisor()
	f.Emisores = &racingRepo{MemEmisores: f.emisores}
	if _, err := f.UploadCSD(ctx, actor, "EKU9003173C9", validCSD(t)); apperr.As(err).Code != "version_conflict" {
		t.Errorf("tras dos conflictos debe rendirse: %v", err)
	}
}

func TestListAndDisableCSD(t *testing.T) {
	f := newFixture()
	f.seedEmisor()
	if certs, err := f.ListCSD(ctx, "EKU9003173C9"); err != nil || certs == nil {
		t.Errorf("%v %v", certs, err)
	}
	f.pac.Certs = []PacCert{{Numero: numeroPrueba}}
	if certs, _ := f.ListCSD(ctx, "EKU9003173C9"); len(certs) != 1 {
		t.Error(certs)
	}
	if _, err := f.ListCSD(ctx, "XIQB891116QE4"); err == nil {
		t.Error("no existe")
	}
	if err := f.DisableCSD(ctx, actor, "EKU9003173C9", numeroPrueba); apperr.As(err).Type != apperr.NotFound {
		t.Errorf("sin ese certificado: %v", err)
	}
	f.UploadCSD(ctx, actor, "EKU9003173C9", validCSD(t))
	if err := f.DisableCSD(ctx, actor, "EKU9003173C9", "abc"); !slices.Equal(fieldPaths(err), []string{"numero"}) {
		t.Error(err)
	}
	if err := f.DisableCSD(ctx, actor, "XIQB891116QE4", numeroPrueba); apperr.As(err).Type != apperr.NotFound {
		t.Error(err)
	}
	f.pac.Fail = errors.New("pac")
	if err := f.DisableCSD(ctx, actor, "EKU9003173C9", numeroPrueba); err == nil {
		t.Error("pac")
	}
	f.pac.Fail = nil
	if err := f.DisableCSD(ctx, actor, "EKU9003173C9", numeroPrueba); err != nil {
		t.Fatal(err)
	}
	v, _ := f.GetEmisor(ctx, "EKU9003173C9")
	if len(v.Certificados) != 0 || f.audit.Last().Action != "csd.disable" || f.pac.Disabled[0] != numeroPrueba {
		t.Errorf("%+v", v.Certificados)
	}
	f.UploadCSD(ctx, actor, "EKU9003173C9", validCSD(t))
	f.Emisores = &racingRepo{MemEmisores: f.emisores}
	if err := f.DisableCSD(ctx, actor, "EKU9003173C9", numeroPrueba); err == nil {
		t.Error("conflicto persistente")
	}
}
