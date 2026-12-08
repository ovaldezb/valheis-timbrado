package admin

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

	core "github.com/ovaldezb/valheis-timbrado/internal/admin"
	"github.com/ovaldezb/valheis-timbrado/internal/catalog"
	"github.com/ovaldezb/valheis-timbrado/internal/obs"
)

const (
	account  = "123456789012"
	role     = "valheis-timbrado-pruebas-operator"
	operator = "arn:aws:sts::" + account + ":assumed-role/" + role + "/ana"
)

var now = time.Date(2026, 12, 7, 18, 0, 0, 0, time.UTC)

type env struct {
	h    *Handler
	mem  *core.InMemory
	logs *bytes.Buffer
}

func newEnv() env {
	logs := &bytes.Buffer{}
	log := obs.NewLogger(logs, "pruebas")
	svc, mem := core.NewInMemory(catalog.Basic(), func() time.Time { return now },
		bytes.NewReader(bytes.Repeat([]byte{9}, 4096)), log)
	return env{h: New(svc, Access{OperatorRole: role}, log), mem: mem, logs: logs}
}

func (e env) call(t *testing.T, arn, method, path, body string, query map[string]string) (int, map[string]any, events.APIGatewayProxyResponse) {
	t.Helper()
	ev := events.APIGatewayProxyRequest{HTTPMethod: method, Path: path, Body: body, QueryStringParameters: query,
		Headers: map[string]string{"X-Correlation-Id": "cid-1"}}
	ev.RequestContext.AccountID = account
	ev.RequestContext.Identity.UserArn = arn
	resp, err := e.h.Handle(context.Background(), ev)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if resp.Body != "" {
		if err := json.Unmarshal([]byte(resp.Body), &out); err != nil {
			t.Fatalf("%s %s → %d %q", method, path, resp.StatusCode, resp.Body)
		}
	}
	return resp.StatusCode, out, resp
}

func (e env) op(t *testing.T, method, path, body string) (int, map[string]any) {
	t.Helper()
	code, out, _ := e.call(t, operator, method, path, body, nil)
	return code, out
}

func errCode(out map[string]any) string {
	e, _ := out["error"].(map[string]any)
	s, _ := e["code"].(string)
	return s
}

const emisorBody = `{"rfc":"EKU9003173C9","nombre":"ESCUELA KEMPER URGATE","regimen_fiscal":"601","codigo_postal":"42501",
 "series":{"ingreso":"FA","ingreso_carta_porte":"CP","pago":"RP","egreso":null,"nomina":null}}`

func TestOperatorCheck(t *testing.T) {
	e := newEnv()
	for _, arn := range []string{
		"",
		"arn:aws:sts::" + account + ":assumed-role/otro-rol/ana",
		"arn:aws:sts::999999999999:assumed-role/" + role + "/ana",
		"arn:aws:iam::" + account + ":user/ana",
		"arn:aws:sts::" + account + ":assumed-role/" + role + "/",
	} {
		code, out, resp := e.call(t, arn, "GET", "/v1/admin/emisores", "", nil)
		if code != 403 || errCode(out) != "forbidden" || resp.Headers["Cache-Control"] != "no-store" {
			t.Errorf("%q: %d %v", arn, code, out)
		}
	}
	last := e.mem.Audit.Last()
	if last.Action != "auth.denied" || last.Result != "denied" || last.Resource != "GET /v1/admin/emisores" {
		t.Errorf("auditoría: %+v", last)
	}
	if code, out := e.op(t, "GET", "/v1/admin/nada", ""); code != 404 || errCode(out) != "route_not_found" {
		t.Errorf("ruta: %d %v", code, out)
	}
	if code, _ := e.op(t, "DELETE", "/v1/admin/emisores", ""); code != 404 {
		t.Errorf("método: %d", code)
	}
	if !strings.Contains(e.logs.String(), `"route":"GET /v1/admin/emisores"`) && !strings.Contains(e.logs.String(), `"status":403`) {
		t.Errorf("log de acceso: %s", e.logs.String())
	}
}

func TestEmisoresFlow(t *testing.T) {
	e := newEnv()
	code, out := e.op(t, "POST", "/v1/admin/emisores", emisorBody)
	if code != 201 || out["rfc"] != "EKU9003173C9" || out["persona"] != "moral" {
		t.Fatalf("%d %v", code, out)
	}
	compl := out["completitud"].(map[string]any)["ingreso"].(map[string]any)
	if compl["completo"] != false || compl["motivos"].([]any)[0] != "sin_csd" {
		t.Errorf("completitud: %v", compl)
	}
	if code, out := e.op(t, "POST", "/v1/admin/emisores", `{"rfc":"EKU9003173C9","extra":1}`); code != 422 || !strings.Contains(fmtJSON(out), `"path":"extra"`) {
		t.Errorf("campo desconocido: %d %v", code, out)
	}
	if code, out := e.op(t, "POST", "/v1/admin/emisores", emisorBody); code != 409 || errCode(out) != "already_exists" {
		t.Errorf("duplicado: %d %v", code, out)
	}
	if code, _ := e.op(t, "GET", "/v1/admin/emisores/EKU9003173C9", ""); code != 200 {
		t.Error(code)
	}
	if code, out := e.op(t, "PATCH", "/v1/admin/emisores/EKU9003173C9", `{"version":1,"series":{"egreso":"NC"}}`); code != 200 || out["version"].(float64) != 2 {
		t.Errorf("patch: %d %v", code, out)
	}
	if code, _ := e.op(t, "PATCH", "/v1/admin/emisores/EKU9003173C9", `{"version":`); code != 422 {
		t.Error(code)
	}
	code, out, _ = e.call(t, operator, "GET", "/v1/admin/emisores", "", map[string]string{"limit": "1", "active": "true"})
	if code != 200 || len(out["items"].([]any)) != 1 || out["next_cursor"] != nil {
		t.Errorf("listado: %d %v", code, out)
	}
	for q, want := range map[string]string{"limit": "x", "active": "quizá"} {
		code, out, _ := e.call(t, operator, "GET", "/v1/admin/emisores", "", map[string]string{q: want})
		if code != 422 {
			t.Errorf("%s: %d %v", q, code, out)
		}
	}
	if code, _ := e.op(t, "GET", "/v1/admin/emisores/XIQB891116QE4", ""); code != 404 {
		t.Error(code)
	}
}

func testCer(t *testing.T) string {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tpl := &x509.Certificate{SerialNumber: new(big.Int).SetBytes([]byte("30001000000500003416")),
		Subject: pkix.Name{CommonName: "PRUEBA", ExtraNames: []pkix.AttributeTypeAndValue{
			{Type: asn1.ObjectIdentifier{2, 5, 4, 45}, Value: "EKU9003173C9"}}},
		NotBefore: now.AddDate(-1, 0, 0), NotAfter: now.AddDate(3, 0, 0),
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageContentCommitment}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(der)
}

func TestCSDPlantillasSeries(t *testing.T) {
	e := newEnv()
	e.op(t, "POST", "/v1/admin/emisores", emisorBody)
	body := `{"cer_base64":"` + testCer(t) + `","key_base64":"a2V5","password":"12345678a"}`
	if code, out := e.op(t, "POST", "/v1/admin/emisores/EKU9003173C9/csd", body); code != 201 || out["numero"] != "30001000000500003416" {
		t.Fatalf("csd: %d %v", code, out)
	}
	if strings.Contains(e.logs.String(), "12345678a") {
		t.Error("la contraseña llegó al log")
	}
	if code, _ := e.op(t, "POST", "/v1/admin/emisores/EKU9003173C9/csd", `{"cer_base64":"x"}`); code != 422 {
		t.Error(code)
	}
	e.mem.Pac.Certs = []core.PacCert{{Numero: "30001000000500003416", Activo: true}}
	if code, out := e.op(t, "GET", "/v1/admin/emisores/EKU9003173C9/csd", ""); code != 200 || len(out["items"].([]any)) != 1 {
		t.Errorf("%d %v", code, out)
	}
	if code, _ := e.op(t, "DELETE", "/v1/admin/emisores/EKU9003173C9/csd/30001000000500003416", ""); code != 204 {
		t.Error(code)
	}
	if code, _ := e.op(t, "DELETE", "/v1/admin/emisores/EKU9003173C9/csd/30001000000500003416", ""); code != 404 {
		t.Error(code)
	}

	pl := `{"clave":"flete","clave_prod_serv":"78101800","clave_unidad":"E48","unidad":"Servicio","descripcion":"Flete",
	  "objeto_imp":"02","impuestos":[{"tipo":"traslado","impuesto":"002","tipo_factor":"Tasa","tasa_o_cuota":"0.160000"}]}`
	if code, out := e.op(t, "POST", "/v1/admin/emisores/EKU9003173C9/plantillas", pl); code != 201 || !strings.Contains(fmtJSON(out), `"tasa_o_cuota":"0.160000"`) {
		t.Fatalf("plantilla: %d %v", code, out)
	}
	if code, _ := e.op(t, "POST", "/v1/admin/emisores/EKU9003173C9/plantillas", `[]`); code != 422 {
		t.Error(code)
	}
	if code, _ := e.op(t, "GET", "/v1/admin/emisores/EKU9003173C9/plantillas/flete", ""); code != 200 {
		t.Error(code)
	}
	if code, out := e.op(t, "GET", "/v1/admin/emisores/EKU9003173C9/plantillas", ""); code != 200 || len(out["items"].([]any)) != 1 {
		t.Error(code)
	}
	if code, out := e.op(t, "PATCH", "/v1/admin/emisores/EKU9003173C9/plantillas/flete", `{"version":1,"active":false}`); code != 200 || out["active"] != false {
		t.Errorf("%d %v", code, out)
	}
	if code, _ := e.op(t, "PATCH", "/v1/admin/emisores/EKU9003173C9/plantillas/flete", `{"x":1}`); code != 422 {
		t.Error(code)
	}
	if code, _ := e.op(t, "GET", "/v1/admin/emisores/EKU9003173C9/plantillas/nada", ""); code != 404 {
		t.Error(code)
	}
	if code, _ := e.op(t, "GET", "/v1/admin/emisores/XIQB891116QE4/plantillas", ""); code != 404 {
		t.Error(code)
	}

	if code, out := e.op(t, "PUT", "/v1/admin/emisores/EKU9003173C9/series/FA/folio-inicial", `{"folio":1500}`); code != 200 || out["siguiente"].(float64) != 1500 {
		t.Errorf("folio: %d %v", code, out)
	}
	if code, _ := e.op(t, "PUT", "/v1/admin/emisores/EKU9003173C9/series/FA/folio-inicial", `{}`); code != 422 {
		t.Error(code)
	}
	if code, _ := e.op(t, "PUT", "/v1/admin/emisores/EKU9003173C9/series/FA/folio-inicial", `{"folio":"x"}`); code != 422 {
		t.Error(code)
	}
	if code, _ := e.op(t, "PUT", "/v1/admin/emisores/EKU9003173C9/series/ZZ/folio-inicial", `{"folio":1}`); code != 404 {
		t.Error(code)
	}
	if code, out := e.op(t, "GET", "/v1/admin/emisores/EKU9003173C9/series", ""); code != 200 || len(out["items"].([]any)) != 3 {
		t.Errorf("%d %v", code, out)
	}
	if code, _ := e.op(t, "GET", "/v1/admin/emisores/XIQB891116QE4/series", ""); code != 404 {
		t.Error(code)
	}
	if code, _ := e.op(t, "GET", "/v1/admin/emisores/XIQB891116QE4/csd", ""); code != 404 {
		t.Error(code)
	}
}

func TestTenantsTokensAuditSaldo(t *testing.T) {
	e := newEnv()
	e.op(t, "POST", "/v1/admin/emisores", emisorBody)
	if code, out := e.op(t, "POST", "/v1/admin/tenants", `{"id":"acme","name":"Acme","emisores":["EKU9003173C9"]}`); code != 201 || out["version"].(float64) != 1 {
		t.Fatalf("%d %v", code, out)
	}
	if code, _ := e.op(t, "POST", "/v1/admin/tenants", `{"id":"x"}`); code != 422 {
		t.Error(code)
	}
	if code, _ := e.op(t, "GET", "/v1/admin/tenants/acme", ""); code != 200 {
		t.Error(code)
	}
	if code, _ := e.op(t, "GET", "/v1/admin/tenants/nada", ""); code != 404 {
		t.Error(code)
	}
	if code, out := e.op(t, "GET", "/v1/admin/tenants", ""); code != 200 || len(out["items"].([]any)) != 1 {
		t.Error(code)
	}
	code, _, _ := e.call(t, operator, "GET", "/v1/admin/tenants", "", map[string]string{"limit": "0x"})
	if code != 422 {
		t.Error(code)
	}
	if code, _ := e.op(t, "PATCH", "/v1/admin/tenants/acme", `{"version":1,"name":"Acme SA"}`); code != 200 {
		t.Error(code)
	}
	if code, _ := e.op(t, "PATCH", "/v1/admin/tenants/acme", `{"version":1}`); code != 409 {
		t.Error(code)
	}
	if code, _ := e.op(t, "PATCH", "/v1/admin/tenants/acme", `nope`); code != 422 {
		t.Error(code)
	}
	if code, _ := e.op(t, "POST", "/v1/admin/tenants", `{`); code != 422 {
		t.Error(code)
	}

	code, out, resp := e.call(t, operator, "POST", "/v1/admin/tenants/acme/tokens", "", nil)
	token, _ := out["token"].(string)
	if code != 201 || !strings.HasPrefix(token, "vht_") || out["last4"] != token[len(token)-4:] || resp.Headers["Cache-Control"] != "no-store" {
		t.Fatalf("token: %d %v %v", code, out, resp.Headers)
	}
	if strings.Contains(e.logs.String(), token) {
		t.Error("el token llegó al log")
	}
	if code, out := e.op(t, "GET", "/v1/admin/tenants/acme/tokens", ""); code != 200 || strings.Contains(fmtJSON(out), token) {
		t.Errorf("listado sin valor: %d %v", code, out)
	}
	if code, _ := e.op(t, "POST", "/v1/admin/tenants/nada/tokens", ""); code != 404 {
		t.Error(code)
	}
	if code, _ := e.op(t, "GET", "/v1/admin/tenants/nada/tokens", ""); code != 404 {
		t.Error(code)
	}
	if code, _ := e.op(t, "DELETE", "/v1/admin/tenants/acme/tokens/"+token[len(token)-4:], ""); code != 204 {
		t.Error(code)
	}
	if code, _ := e.op(t, "DELETE", "/v1/admin/tenants/acme/tokens/"+token[len(token)-4:], ""); code != 404 {
		t.Error(code)
	}

	code, out, _ = e.call(t, operator, "GET", "/v1/admin/auditoria", "", map[string]string{"resource": "tenant/acme", "limit": "50"})
	if code != 200 || len(out["items"].([]any)) != 4 {
		t.Errorf("auditoría: %d %v", code, out)
	}
	for _, q := range []map[string]string{{"from": "ayer"}, {"to": "mañana"}, {"limit": "x"}} {
		if code, _, _ := e.call(t, operator, "GET", "/v1/admin/auditoria", "", q); code != 422 {
			t.Errorf("%v: %d", q, code)
		}
	}
	code, _, _ = e.call(t, operator, "GET", "/v1/admin/auditoria", "", map[string]string{"from": "2026-12-08T00:00:00Z", "to": "2026-12-07T00:00:00Z"})
	if code != 422 {
		t.Error(code)
	}

	e.mem.Pac.Saldo = core.Balance{Disponibles: 9284, Usados: 549}
	if code, out := e.op(t, "GET", "/v1/admin/pac/saldo", ""); code != 200 || out["timbres_disponibles"].(float64) != 9284 || out["consultado_at"] == nil {
		t.Errorf("saldo: %d %v", code, out)
	}
	e.mem.Pac.Fail = context.DeadlineExceeded
	if code, _ := e.op(t, "GET", "/v1/admin/pac/saldo", ""); code != 500 {
		t.Errorf("un error no tipado del PAC es interno: %d", code)
	}
}

func fmtJSON(v any) string { b, _ := json.Marshal(v); return string(b) }
