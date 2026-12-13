package admin

import (
	"testing"

	"github.com/aws/aws-lambda-go/events"

	"github.com/ovaldezb/valheis-timbrado/internal/acceso"
	core "github.com/ovaldezb/valheis-timbrado/internal/admin"
)

const (
	consoleRole = "valheis-timbrado-pruebas-console"
	poolID      = "us-east-1:11111111-2222-3333-4444-555555555555"
	provider    = "cognito-idp.us-east-1.amazonaws.com/us-east-1_AbCdEf123"
	sub         = "0a1b2c3d-4e5f-6789-abcd-ef0123456789"
	origin      = "https://d1234abcd.cloudfront.net"
)

var consola = &Console{Role: consoleRole, IdentityPoolID: poolID, UserPoolProvider: provider, Origin: origin}

func identidad(arn, tipo, pool, prov string) events.APIGatewayProxyRequest {
	var ev events.APIGatewayProxyRequest
	ev.RequestContext.AccountID = account
	ev.RequestContext.Identity.UserArn = arn
	ev.RequestContext.Identity.CognitoAuthenticationType = tipo
	ev.RequestContext.Identity.CognitoIdentityPoolID = pool
	ev.RequestContext.Identity.CognitoAuthenticationProvider = prov
	return ev
}

func TestAccessOperador(t *testing.T) {
	a := Access{OperatorRole: role}
	act, ok := a.Authorize(identidad(operator, "", "", ""))
	if !ok || act != operator {
		t.Fatalf("%q %v", act, ok)
	}
}

func TestAccessConsola(t *testing.T) {
	sesion := "arn:aws:sts::" + account + ":assumed-role/" + consoleRole + "/CognitoIdentityCredentials"
	bueno := provider + "," + provider + ":CognitoSignIn:" + sub
	a := Access{OperatorRole: role, Console: consola}

	act, ok := a.Authorize(identidad(sesion, "authenticated", poolID, bueno))
	if !ok || act != "console/"+sub {
		t.Fatalf("válida: %q %v", act, ok)
	}

	casos := map[string]events.APIGatewayProxyRequest{
		"sin consola configurada": identidad(sesion, "authenticated", poolID, bueno),
		"no autenticada":          identidad(sesion, "unauthenticated", poolID, bueno),
		"otro identity pool":      identidad(sesion, "authenticated", "us-east-1:otro", bueno),
		"otro user pool": identidad(sesion, "authenticated", poolID,
			"cognito-idp.us-east-1.amazonaws.com/us-east-1_Otro,cognito-idp.us-east-1.amazonaws.com/us-east-1_Otro:CognitoSignIn:"+sub),
		"sin proveedor":   identidad(sesion, "authenticated", poolID, ""),
		"sub inválido":    identidad(sesion, "authenticated", poolID, provider+":CognitoSignIn:../x"),
		"prefijo parcial": identidad(sesion, "authenticated", poolID, provider+"X:CognitoSignIn:"+sub),
		"otro rol": identidad("arn:aws:sts::"+account+":assumed-role/otro/CognitoIdentityCredentials",
			"authenticated", poolID, bueno),
		"otra cuenta": identidad("arn:aws:sts::999999999999:assumed-role/"+consoleRole+"/CognitoIdentityCredentials",
			"authenticated", poolID, bueno),
		// El rol de operador nunca pasa por la rama de Cognito, ni el de consola por la de operador
		"operador con datos de cognito": identidad(operator, "authenticated", poolID, bueno),
	}
	for nombre, ev := range casos {
		acc := a
		if nombre == "sin consola configurada" {
			acc.Console = nil
		}
		act, ok := acc.Authorize(ev)
		if nombre == "operador con datos de cognito" {
			if !ok || act != operator {
				t.Errorf("%s: %q %v", nombre, act, ok)
			}
			continue
		}
		if ok {
			t.Errorf("%s: aceptada como %q", nombre, act)
		}
	}
}

func TestConsoleFromEnv(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	completo := map[string]string{
		"COGNITO_IDENTITY_POOL_ID": poolID, "COGNITO_USER_POOL_PROVIDER": provider, "CONSOLE_ORIGIN": origin,
	}
	c, err := ConsoleFromEnv(env(completo), "pruebas")
	if err != nil || *c != *consola {
		t.Fatalf("%+v %v", c, err)
	}
	if c, err := ConsoleFromEnv(env(nil), "pruebas"); c != nil || err != nil {
		t.Errorf("sin consola: %+v %v", c, err)
	}
	for k, malo := range map[string]string{
		"COGNITO_IDENTITY_POOL_ID":   "",
		"COGNITO_USER_POOL_PROVIDER": "https://evil",
		"CONSOLE_ORIGIN":             "http://d1234abcd.cloudfront.net",
	} {
		m := map[string]string{}
		for kk, v := range completo {
			m[kk] = v
		}
		m[k] = malo
		if _, err := ConsoleFromEnv(env(m), "pruebas"); err == nil {
			t.Errorf("%s=%q debió fallar", k, malo)
		}
	}
}

func TestCORS(t *testing.T) {
	e := newEnv()
	e.h.Access.Console = consola
	llamar := func(o string) events.APIGatewayProxyResponse {
		ev := events.APIGatewayProxyRequest{HTTPMethod: "GET", Path: "/v1/admin/tenants",
			Headers: map[string]string{"origin": o}}
		ev.RequestContext.AccountID = account
		ev.RequestContext.Identity.UserArn = operator
		resp, err := e.h.Handle(t.Context(), ev)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	r := llamar(origin)
	if r.Headers["Access-Control-Allow-Origin"] != origin || r.Headers["Vary"] != "Origin" {
		t.Errorf("origen de la consola: %v", r.Headers)
	}
	if r := llamar("https://evil.example"); r.Headers["Access-Control-Allow-Origin"] != "" {
		t.Errorf("origen ajeno: %v", r.Headers)
	}
	// También en las respuestas de rechazo, para que el navegador muestre el error
	ev := events.APIGatewayProxyRequest{HTTPMethod: "GET", Path: "/v1/admin/tenants", Headers: map[string]string{"Origin": origin}}
	ev.RequestContext.AccountID = account
	resp, _ := e.h.Handle(t.Context(), ev)
	if resp.StatusCode != 403 || resp.Headers["Access-Control-Allow-Origin"] != origin {
		t.Errorf("rechazo: %d %v", resp.StatusCode, resp.Headers)
	}
}

func TestAuditoriaConActorDeConsola(t *testing.T) {
	e := newEnv()
	e.h.Access.Console = consola
	e.mem.Usuarios.M[sub] = core.Usuario{ID: sub, Nombre: "S", Rol: acceso.SuperAdmin, Active: true}
	ev := identidad("arn:aws:sts::"+account+":assumed-role/"+consoleRole+"/CognitoIdentityCredentials",
		"authenticated", poolID, provider+":CognitoSignIn:"+sub)
	ev.HTTPMethod, ev.Path = "POST", "/v1/admin/tenants"
	ev.Body = `{"id":"cliente-erp","name":"Cliente ERP","emisores":[]}`
	resp, err := e.h.Handle(t.Context(), ev)
	if err != nil || resp.StatusCode != 201 {
		t.Fatalf("%v %d %s", err, resp.StatusCode, resp.Body)
	}
	if last := e.mem.Audit.Last(); last.Actor != "console/"+sub {
		t.Errorf("actor: %+v", last)
	}
}
