package csd

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-lambda-go/events"

	"github.com/ovaldezb/valheis-timbrado/internal/admin"
	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/catalog"
	"github.com/ovaldezb/valheis-timbrado/internal/emisor"
	"github.com/ovaldezb/valheis-timbrado/internal/obs"
)

const (
	rfc         = "EKU9003173C9"
	numero      = "30001000000500003416"
	password    = "12345678a"
	csdUsage    = x509.KeyUsageDigitalSignature | x509.KeyUsageContentCommitment
	fielUsage   = csdUsage | x509.KeyUsageKeyAgreement
	tenantID    = "acme"
	tokenLast4  = "AAAA"
	actorTenant = "tenant/" + tenantID + "/" + tokenLast4
)

var now = time.Date(2026, 12, 10, 18, 0, 0, 0, time.UTC)

// keyBase64 es una llave falsa; se arma en tiempo de ejecución para que gitleaks no la confunda con un
// secreto.
var keyBase64 = base64.StdEncoding.EncodeToString([]byte("llave-cifrada-de-prueba-para-el-handler-del-cliente"))

type env struct {
	h    *Handler
	mem  *admin.InMemory
	logs *bytes.Buffer
}

func newEnv() env {
	logs := &bytes.Buffer{}
	log := obs.NewLogger(logs, "pruebas")
	svc, mem := admin.NewInMemory(catalog.Basic(), func() time.Time { return now },
		bytes.NewReader(bytes.Repeat([]byte{9}, 4096)), log)
	regimen := "601"
	mem.Emisores.M[rfc] = emisor.Emisor{RFC: rfc, Nombre: "ESCUELA KEMPER URGATE", RegimenFiscal: &regimen,
		CodigoPostal: "42501", Active: true, Version: 1}
	return env{h: New(svc, log), mem: mem, logs: logs}
}

// cer arma un certificado con el formato del SAT (número en el serial, RFC en el x500UniqueIdentifier).
func cer(t *testing.T, serial, rfc string, usage x509.KeyUsage, from, to time.Time) string {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tpl := &x509.Certificate{SerialNumber: new(big.Int).SetBytes([]byte(serial)),
		Subject: pkix.Name{CommonName: "PRUEBA", ExtraNames: []pkix.AttributeTypeAndValue{
			{Type: asn1.ObjectIdentifier{2, 5, 4, 45}, Value: rfc + " / XIQB891116MGRMZR05"}}},
		NotBefore: from, NotAfter: to, KeyUsage: usage}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(der)
}

func body(cerB64, key, pass string) string {
	b, _ := json.Marshal(map[string]string{"cer_base64": cerB64, "key_base64": key, "password": pass})
	return string(b)
}

func validBody(t *testing.T) string {
	return body(cer(t, numero, rfc, csdUsage, now.AddDate(-1, 0, 0), now.AddDate(3, 0, 0)), keyBase64, password)
}

// call simula la solicitud que entrega API Gateway después del autorizador de tenants.
func (e env) call(t *testing.T, auth map[string]any, pathRFC, reqBody string) (int, map[string]any) {
	t.Helper()
	ev := events.APIGatewayProxyRequest{HTTPMethod: "POST", Path: "/v1/emisores/" + pathRFC + "/csd",
		PathParameters: map[string]string{"rfc": pathRFC}, Body: reqBody,
		Headers: map[string]string{"Content-Type": "application/json", "X-Correlation-Id": "cid-1"}}
	ev.RequestContext.Authorizer = auth
	resp, err := e.h.Handle(context.Background(), ev)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Headers["Cache-Control"] != "no-store" {
		t.Errorf("Cache-Control = %q", resp.Headers["Cache-Control"])
	}
	if strings.Contains(resp.Body, password) || strings.Contains(resp.Body, keyBase64[:40]) {
		t.Errorf("la respuesta contiene la contraseña o la llave: %s", resp.Body)
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(resp.Body), &out); err != nil {
		t.Fatalf("%d %q", resp.StatusCode, resp.Body)
	}
	return resp.StatusCode, out
}

func (e env) tenant(t *testing.T, pathRFC, reqBody string) (int, map[string]any) {
	t.Helper()
	return e.call(t, map[string]any{"tenantId": tenantID, "emisores": rfc + ",IIA040805DZ4", "last4": tokenLast4},
		pathRFC, reqBody)
}

func errInfo(out map[string]any) (code, path string) {
	e, _ := out["error"].(map[string]any)
	code, _ = e["code"].(string)
	if f, ok := e["fields"].([]any); ok && len(f) > 0 {
		path, _ = f[0].(map[string]any)["path"].(string)
	}
	return code, path
}

// sinSecretos verifica que ni los logs ni la auditoría tengan la contraseña o la llave (SC-002).
func (e env) sinSecretos(t *testing.T) {
	t.Helper()
	todo := e.logs.String()
	for _, r := range e.mem.Audit.Records {
		b, _ := json.Marshal(r)
		todo += string(b)
	}
	if strings.Contains(todo, password) || strings.Contains(todo, keyBase64[:40]) {
		t.Error("la contraseña o la llave aparecen en logs o auditoría")
	}
}

// US1: el cliente carga el CSD de su RFC, igual que el operador.
func TestCargaDelCliente(t *testing.T) {
	e := newEnv()
	code, out := e.tenant(t, rfc, validBody(t))
	if code != 201 || out["numero"] != numero || out["valido_desde"] == nil || out["valido_hasta"] == nil || out["cargado_at"] == nil {
		t.Fatalf("%d %v", code, out)
	}
	if e.mem.Pac.Uploads != 1 || e.mem.Pac.Password != password {
		t.Errorf("PAC: %+v", e.mem.Pac)
	}
	em := e.mem.Emisores.M[rfc]
	if len(em.Certificados) != 1 || em.Certificados[0].Numero != numero || em.Version != 2 {
		t.Errorf("emisor: %+v", em)
	}
	last := e.mem.Audit.Last()
	if last.Action != "csd.upload" || last.Result != "ok" || last.Resource != "emisor/"+rfc ||
		last.Actor != actorTenant || last.CorrelationID != "cid-1" {
		t.Errorf("auditoría: %+v", last)
	}
	for _, s := range []string{`"tenant_id":"acme"`, `"last4":"AAAA"`, `"rfc":"EKU9003173C9"`, `"status":201`, `"numero":"` + numero + `"`} {
		if !strings.Contains(e.logs.String(), s) {
			t.Errorf("log sin %s: %s", s, e.logs.String())
		}
	}

	// Repetir la carga es seguro y no duplica el certificado (FR-006).
	if code, out := e.tenant(t, rfc, validBody(t)); code != 201 {
		t.Fatalf("repetida: %d %v", code, out)
	}
	if n := len(e.mem.Emisores.M[rfc].Certificados); n != 1 {
		t.Errorf("certificados = %d", n)
	}
	e.sinSecretos(t)
}

// El RFC de la ruta se normaliza igual que en la carga del operador.
func TestRFCEnMinusculas(t *testing.T) {
	e := newEnv()
	if code, out := e.tenant(t, strings.ToLower(rfc), validBody(t)); code != 201 {
		t.Fatalf("%d %v", code, out)
	}
}

// US2: un CSD nuevo convive con el anterior y el timbrado usa el que vence más tarde.
func TestRenovacion(t *testing.T) {
	e := newEnv()
	em := e.mem.Emisores.M[rfc]
	em.Certificados = []emisor.Certificado{{Numero: "30001000000500000001", ValidoDesde: now.AddDate(-3, 0, 0),
		ValidoHasta: now.AddDate(0, 0, 20), CargadoAt: now.AddDate(-3, 0, 0)}}
	e.mem.Emisores.M[rfc] = em

	if code, out := e.tenant(t, rfc, validBody(t)); code != 201 {
		t.Fatalf("%d %v", code, out)
	}
	em = e.mem.Emisores.M[rfc]
	if len(em.Certificados) != 2 {
		t.Fatalf("certificados: %+v", em.Certificados)
	}
	if c, ok := em.CertificadoVigente(now); !ok || c.Numero != numero {
		t.Errorf("vigente = %+v %v", c, ok)
	}
}

// US3: los mismos rechazos que el operador, más el RFC que no es del token.
func TestRechazos(t *testing.T) {
	vigente := func(t *testing.T, serial, r string, usage x509.KeyUsage) string {
		return cer(t, serial, r, usage, now.AddDate(-1, 0, 0), now.AddDate(3, 0, 0))
	}
	casos := []struct {
		nombre, rfc, body string
		status            int
		code, path        string
	}{
		{"rfc no autorizado", "XAXX010101000", validBody(t), 403, "emisor_not_authorized", ""},
		{"otro rfc", rfc, body(vigente(t, numero, "IIA040805DZ4", csdUsage), keyBase64, password), 422, "invalid_field", "cer_base64"},
		{"e.firma", rfc, body(vigente(t, numero, rfc, fielUsage), keyBase64, password), 422, "invalid_field", "cer_base64"},
		{"vencido", rfc, body(cer(t, numero, rfc, csdUsage, now.AddDate(-5, 0, 0), now.AddDate(-1, 0, 0)), keyBase64, password), 422, "invalid_field", "cer_base64"},
		{"cer no base64", rfc, body("%%%", keyBase64, password), 422, "invalid_field", "cer_base64"},
		{"key vacía", rfc, body(vigente(t, numero, rfc, csdUsage), "", password), 422, "invalid_field", "key_base64"},
		{"sin contraseña", rfc, body(vigente(t, numero, rfc, csdUsage), keyBase64, ""), 422, "invalid_field", "password"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			e := newEnv()
			code, out := e.tenant(t, c.rfc, c.body)
			gotCode, gotPath := errInfo(out)
			if code != c.status || gotCode != c.code || gotPath != c.path {
				t.Fatalf("%d %s %s: %v", code, gotCode, gotPath, out)
			}
			if e.mem.Pac.Uploads != 0 || len(e.mem.Audit.Records) != 0 || len(e.mem.Emisores.M[rfc].Certificados) != 0 {
				t.Errorf("efectos: pac=%d auditoría=%d", e.mem.Pac.Uploads, len(e.mem.Audit.Records))
			}
			e.sinSecretos(t)
		})
	}
}

func TestRFCNoAutorizadoMismoMensajeQueElTimbrado(t *testing.T) {
	e := newEnv()
	_, out := e.tenant(t, "XAXX010101000", validBody(t))
	if msg := out["error"].(map[string]any)["message"]; msg != "El emisor no está autorizado para este token" {
		t.Errorf("mensaje = %v", msg)
	}
}

func TestCampoDesconocido(t *testing.T) {
	e := newEnv()
	b := strings.TrimSuffix(validBody(t), "}") + `,"extra":"x"}`
	if code, _ := e.tenant(t, rfc, b); code != 422 {
		t.Errorf("status = %d", code)
	}
}

func TestSinTenant(t *testing.T) {
	e := newEnv()
	code, out := e.call(t, nil, rfc, validBody(t))
	if c, _ := errInfo(out); code != 401 || c != "unauthenticated" {
		t.Errorf("%d %v", code, out)
	}
}

func TestErroresDelPAC(t *testing.T) {
	for _, c := range []struct {
		fail   error
		status int
		code   string
	}{
		{apperr.New(apperr.Pac, "pac_error", "El PAC rechazó la operación: contraseña incorrecta"), 502, "pac_error"},
		{apperr.New(apperr.Unavailable, "pac_unavailable", "El PAC no respondió; reintente más tarde"), 503, "pac_unavailable"},
	} {
		e := newEnv()
		e.mem.Pac.Fail = c.fail
		code, out := e.tenant(t, rfc, validBody(t))
		if got, _ := errInfo(out); code != c.status || got != c.code {
			t.Errorf("%d %v", code, out)
		}
		if len(e.mem.Emisores.M[rfc].Certificados) != 0 || len(e.mem.Audit.Records) != 0 {
			t.Errorf("no debió registrar nada: %+v", e.mem.Emisores.M[rfc])
		}
		e.sinSecretos(t)
	}
}

func TestRutaInexistente(t *testing.T) {
	e := newEnv()
	ev := events.APIGatewayProxyRequest{HTTPMethod: "GET", Path: "/v1/emisores/" + rfc + "/csd"}
	ev.RequestContext.Authorizer = map[string]any{"tenantId": tenantID, "emisores": rfc, "last4": tokenLast4}
	resp, _ := e.h.Handle(context.Background(), ev)
	if resp.StatusCode != 404 {
		t.Errorf("status = %d", resp.StatusCode)
	}
}
