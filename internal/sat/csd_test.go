package sat

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"testing"
	"time"
)

type certOpts struct {
	serial   string
	unique   string
	usage    x509.KeyUsage
	from, to time.Time
}

func makeCert(t *testing.T, o certOpts) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	subject := pkix.Name{CommonName: "ESCUELA KEMPER URGATE SA DE CV"}
	if o.unique != "" {
		subject.ExtraNames = []pkix.AttributeTypeAndValue{{Type: oidUniqueIdentifier, Value: o.unique}}
	}
	tpl := &x509.Certificate{
		SerialNumber: new(big.Int).SetBytes([]byte(o.serial)),
		Subject:      subject,
		NotBefore:    o.from,
		NotAfter:     o.to,
		KeyUsage:     o.usage,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return der
}

var (
	now      = time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	csdUsage = x509.KeyUsageDigitalSignature | x509.KeyUsageContentCommitment
)

func TestLeerCSD(t *testing.T) {
	der := makeCert(t, certOpts{serial: "30001000000500003416", unique: "EKU9003173C9 / XIQB891116MGRMZR05",
		usage: csdUsage, from: now.AddDate(-1, 0, 0), to: now.AddDate(3, 0, 0)})
	for _, raw := range [][]byte{der, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})} {
		c, err := LeerCertificado(raw)
		if err != nil {
			t.Fatal(err)
		}
		if c.RFC != "EKU9003173C9" || c.Numero != "30001000000500003416" || c.EsFIEL ||
			!c.Vigente(now) || c.Vigente(now.AddDate(4, 0, 0)) || c.Nombre == "" {
			t.Errorf("%+v", c)
		}
	}
}

func TestLeerFIEL(t *testing.T) {
	der := makeCert(t, certOpts{serial: "00001000000500000001", unique: "EKU9003173C9",
		usage: csdUsage | x509.KeyUsageKeyAgreement | x509.KeyUsageDataEncipherment,
		from:  now, to: now.AddDate(4, 0, 0)})
	c, err := LeerCertificado(der)
	if err != nil || !c.EsFIEL {
		t.Errorf("%+v %v", c, err)
	}
}

func TestLeerCertificadoRechaza(t *testing.T) {
	if _, err := LeerCertificado([]byte("no soy un certificado")); !errors.Is(err, ErrCertInvalido) {
		t.Errorf("basura: %v", err)
	}
	sinRFC := makeCert(t, certOpts{serial: "30001000000500003416", usage: csdUsage, from: now, to: now.AddDate(1, 0, 0)})
	if _, err := LeerCertificado(sinRFC); !errors.Is(err, ErrCertNoSAT) {
		t.Errorf("sin RFC: %v", err)
	}
	serialRaro := makeCert(t, certOpts{serial: "ABC", unique: "EKU9003173C9", usage: csdUsage, from: now, to: now.AddDate(1, 0, 0)})
	if _, err := LeerCertificado(serialRaro); !errors.Is(err, ErrCertNoSAT) {
		t.Errorf("serial: %v", err)
	}
	serialLetras := makeCert(t, certOpts{serial: "3000100000050000341X", unique: "EKU9003173C9", usage: csdUsage, from: now, to: now.AddDate(1, 0, 0)})
	if _, err := LeerCertificado(serialLetras); !errors.Is(err, ErrCertNoSAT) {
		t.Errorf("serial con letras: %v", err)
	}
}
