package admin

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/acceso"
	core "github.com/ovaldezb/valheis-timbrado/internal/admin"
	"github.com/ovaldezb/valheis-timbrado/internal/emisor"
	"github.com/ovaldezb/valheis-timbrado/internal/stamping"
)

const (
	subSuper   = "11111111-1111-1111-1111-111111111111"
	subCliente = "22222222-2222-2222-2222-222222222222"
)

// portal arma dos tenants con un RFC cada uno, un super administrador y el administrador de acme.
func portal(t *testing.T) env {
	t.Helper()
	e := newEnv()
	e.h.Access.Console = consola
	for id, rfc := range map[string]string{"acme": "EKU9003173C9", "beta": "IIA040805DZ4"} {
		e.mem.Emisores.M[rfc] = emisor.Emisor{RFC: rfc, Nombre: id, Active: true, Version: 1}
		e.mem.Tenants.M[id] = core.Tenant{ID: id, Name: strings.ToUpper(id), Emisores: []string{rfc}, Active: true, Version: 1}
	}
	e.mem.Usuarios.M[subSuper] = core.Usuario{ID: subSuper, Email: "s@example.com", Nombre: "S", Rol: acceso.SuperAdmin, Active: true, Version: 1}
	e.mem.Usuarios.M[subCliente] = core.Usuario{ID: subCliente, Email: "c@example.com", Nombre: "C", Rol: acceso.Admin, TenantID: "acme", Active: true, Version: 1}
	return e
}

func (e env) como(t *testing.T, usuario, method, ruta, body string) (int, map[string]any) {
	t.Helper()
	ev := identidad("arn:aws:sts::"+account+":assumed-role/"+consoleRole+"/CognitoIdentityCredentials",
		"authenticated", poolID, provider+":CognitoSignIn:"+usuario)
	path, q, _ := strings.Cut(ruta, "?")
	ev.HTTPMethod, ev.Path, ev.Body = method, path, body
	ev.QueryStringParameters = map[string]string{}
	for kv := range strings.SplitSeq(q, "&") {
		if k, v, ok := strings.Cut(kv, "="); ok {
			ev.QueryStringParameters[k] = v
		}
	}
	resp, err := e.h.Handle(t.Context(), ev)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	_ = json.Unmarshal([]byte(resp.Body), &out)
	return resp.StatusCode, out
}

var parametro = regexp.MustCompile(`\{(\w+)\}`)

// Recorre TODAS las rutas: ninguna puede darle al administrador de un cliente algo de otro tenant ni
// de la plataforma. Una ruta nueva entra sola en esta prueba.
func TestNingunaRutaSaleDelTenant(t *testing.T) {
	delCliente := map[string]bool{} // rutas con recurso que sí puede usar con lo suyo
	for patron := range newEnv().h.rutas() {
		method, path, _ := strings.Cut(patron, " ")
		e := portal(t)
		rt := e.h.rutas()[patron]
		llenar := func(id, rfc string) string {
			return parametro.ReplaceAllStringFunc(path, func(p string) string {
				return map[string]string{"{id}": id, "{rfc}": rfc, "{periodo}": "2026-11", "{last4}": "abcd",
					"{usuario}": subSuper, "{numero}": strings.Repeat("1", 20), "{clave}": "X", "{serie}": "F"}[p]
			})
		}
		code, out := e.como(t, subCliente, method, llenar("beta", "IIA040805DZ4"), "{}")
		conRecurso := strings.Contains(path, "{id}") || strings.Contains(path, "{rfc}")
		switch {
		case !(acceso.Sesion{Rol: acceso.Admin}).Puede(rt.permiso):
			if code != 403 || errCode(out) != "forbidden" || e.mem.Audit.Last().Action != "auth.denied" {
				t.Errorf("%s: %d %v", patron, code, out)
			}
		case conRecurso:
			delCliente[patron] = true
			if code != 404 || e.mem.Audit.Last().Action != "auth.denied" {
				t.Errorf("%s con lo ajeno: %d %v", patron, code, out)
			}
			// Mayúsculas y espacios no burlan el alcance
			if code, _ := e.como(t, subCliente, method, llenar("BETA", " iia040805dz4"), "{}"); code != 404 {
				t.Errorf("%s con lo ajeno en otra forma: %d", patron, code)
			}
			// Con lo suyo no lo detiene la autorización
			if code, out := e.como(t, subCliente, method, llenar("acme", "eku9003173c9"), "{}"); code == 403 {
				t.Errorf("%s con lo propio: %d %v", patron, code, out)
			}
		}
	}
	if len(delCliente) != 11 {
		t.Errorf("rutas del cliente: %d %v", len(delCliente), delCliente)
	}
}

func TestLasConsultasDelClienteSeAcotan(t *testing.T) {
	e := portal(t)
	at := now.Add(-time.Hour)
	otro := timbreEv("beta", "B", "1.00", at.Add(time.Minute))
	otro.RFCEmisor = "IIA040805DZ4"
	compartido := timbreEv("beta", "C", "1.00", at.Add(2*time.Minute)) // beta timbra con un RFC de acme
	e.mem.Eventos.E = []stamping.Evento{timbreEv("acme", "F", "1.00", at), otro, compartido}
	q := "from=" + now.Add(-24*time.Hour).Format(time.RFC3339) + "&to=" + now.Format(time.RFC3339)

	for _, extra := range []string{"", "&tenant=beta", "&emisor=eku9003173c9"} {
		_, res := e.como(t, subCliente, "GET", "/v1/admin/operacion/resumen?"+q+extra, "")
		_, evs := e.como(t, subCliente, "GET", "/v1/admin/operacion/eventos?"+q+extra, "")
		_, rep := e.como(t, subCliente, "GET", "/v1/admin/reportes/timbrado?"+q+extra, "")
		_, ten := e.como(t, subCliente, "GET", "/v1/admin/operacion/tendencia?"+q+extra, "")
		total := 0.0
		for _, p := range ten["puntos"].([]any) {
			total += p.(map[string]any)["solicitudes"].(float64)
		}
		if res["solicitudes"] != 1.0 || len(evs["items"].([]any)) != 1 || total != 1 ||
			rep["actual"].(map[string]any)["timbrados"] != 1.0 || len(rep["por_tenant"].([]any)) != 1 {
			t.Errorf("%q: %v %v %v %v", extra, res["solicitudes"], evs, total, rep)
		}
	}
	// El RFC ajeno no trae nada
	if _, res := e.como(t, subCliente, "GET", "/v1/admin/operacion/resumen?"+q+"&emisor=IIA040805DZ4", ""); res["solicitudes"] != 0.0 {
		t.Error(res)
	}
	// El super administrador ve todo y puede acotar
	if _, res := e.como(t, subSuper, "GET", "/v1/admin/operacion/resumen?"+q, ""); res["solicitudes"] != 3.0 {
		t.Error(res)
	}
	if _, res := e.como(t, subSuper, "GET", "/v1/admin/operacion/resumen?"+q+"&tenant=beta", ""); res["solicitudes"] != 2.0 {
		t.Error(res)
	}

	_, ems := e.como(t, subCliente, "GET", "/v1/admin/emisores", "")
	if items := ems["items"].([]any); len(items) != 1 || items[0].(map[string]any)["rfc"] != "EKU9003173C9" {
		t.Error(ems)
	}
	// Sin emisores no ve ninguno, en lugar de todos
	ten := e.mem.Tenants.M["acme"]
	ten.Emisores = nil
	e.mem.Tenants.M["acme"] = ten
	if _, ems := e.como(t, subCliente, "GET", "/v1/admin/emisores", ""); len(ems["items"].([]any)) != 0 {
		t.Error(ems)
	}
	if code, _ := e.como(t, subCliente, "GET", "/v1/admin/reportes/timbrado", ""); code != 422 {
		t.Error("rango obligatorio", code)
	}
}

func TestFacturacionDelCliente(t *testing.T) {
	e := portal(t)
	nov := time.Date(2026, 11, 10, 18, 0, 0, 0, time.UTC)
	e.mem.Eventos.E = []stamping.Evento{timbreEv("acme", "F", "1.00", nov), timbreEv("beta", "B", "1.00", nov.Add(time.Minute)), timbreEv("beta", "B", "1.00", nov.Add(2*time.Minute))}
	if code, out := e.como(t, subSuper, "POST", "/v1/admin/facturacion/2026-11/cierre", ""); code != 201 {
		t.Fatal(code, out)
	}
	_, v := e.como(t, subCliente, "GET", "/v1/admin/facturacion/2026-11", "")
	cierre := v["cierre"].(map[string]any)
	if ts := v["tenants"].([]any); len(ts) != 1 || ts[0].(map[string]any)["tenant_id"] != "acme" ||
		v["totales"].(map[string]any)["timbres"] != 1.0 || v["conciliacion"] != nil || cierre["actor"] != nil || cierre["sha256"] != nil {
		t.Errorf("%v", v)
	}
	_, v = e.como(t, subSuper, "GET", "/v1/admin/facturacion/2026-11", "")
	if len(v["tenants"].([]any)) != 2 || v["conciliacion"] == nil || v["cierre"].(map[string]any)["actor"] != "console/"+subSuper {
		t.Errorf("%v", v)
	}
}

func TestSesionFallaCerrado(t *testing.T) {
	casos := map[string]struct {
		preparar func(env)
		code     int
		err      string
	}{
		"sin registro":    {func(e env) { delete(e.mem.Usuarios.M, subCliente) }, 403, "sin_acceso"},
		"dado de baja":    {func(e env) { u := e.mem.Usuarios.M[subCliente]; u.Active = false; e.mem.Usuarios.M[subCliente] = u }, 403, "sin_acceso"},
		"rol desconocido": {func(e env) { u := e.mem.Usuarios.M[subCliente]; u.Rol = "root"; e.mem.Usuarios.M[subCliente] = u }, 403, "sin_acceso"},
		"tenant borrado":  {func(e env) { delete(e.mem.Tenants.M, "acme") }, 403, "sin_acceso"},
		"tenant inactivo": {func(e env) { x := e.mem.Tenants.M["acme"]; x.Active = false; e.mem.Tenants.M["acme"] = x }, 403, "tenant_inactive"},
		"base sin acceso": {func(e env) { e.mem.Usuarios.Fail = errors.New("caída") }, 503, "storage_unavailable"},
		"tenants caídos":  {func(e env) { e.mem.Tenants.Fail = errors.New("caída") }, 503, "storage_unavailable"},
	}
	for nombre, c := range casos {
		e := portal(t)
		c.preparar(e)
		if code, out := e.como(t, subCliente, "GET", "/v1/admin/yo", ""); code != c.code || errCode(out) != c.err {
			t.Errorf("%s: %d %v", nombre, code, out)
		}
	}
	// Una ruta sin alcance declarado se niega hasta al super administrador
	e := portal(t)
	r := httptest.NewRequest("GET", "/", nil)
	llamada := false
	rt := ruta{permiso: acceso.VerPerfil, fn: func(http.ResponseWriter, *http.Request) error { llamada = true; return nil }}
	if err := rt.autorizada(e.h)(httptest.NewRecorder(), r); err == nil || llamada {
		t.Error("sin sesión ni alcance")
	}
}

func TestYo(t *testing.T) {
	e := portal(t)
	_, c := e.como(t, subCliente, "GET", "/v1/admin/yo", "")
	ten, _ := c["tenant"].(map[string]any)
	if c["rol"] != "admin" || c["id"] != subCliente || ten["id"] != "acme" || ten["nombre"] != "ACME" || len(ten["emisores"].([]any)) != 1 {
		t.Error(c)
	}
	if _, s := e.como(t, subSuper, "GET", "/v1/admin/yo", ""); s["rol"] != "super_admin" || s["tenant"] != nil || len(s["permisos"].([]any)) != 17 {
		t.Error(s)
	}
	if code, o := e.op(t, "GET", "/v1/admin/yo", ""); code != 200 || o["rol"] != "super_admin" {
		t.Error(o)
	}
}

func TestUsuariosRutas(t *testing.T) {
	e := portal(t)
	// El operador de la CLI da de alta al primer super administrador
	code, u := e.op(t, "POST", "/v1/admin/usuarios", `{"email":"Ana@Example.com","nombre":"Ana","rol":"super_admin"}`)
	if code != 201 || u["invitado"] != true || u["email"] != "ana@example.com" {
		t.Fatal(code, u)
	}
	id := u["id"].(string)
	if b, _ := json.Marshal(e.mem.Audit.Last()); strings.Contains(string(b), "example.com") || strings.Contains(string(b), "Ana") {
		t.Errorf("la auditoría no lleva datos de la persona: %s", b)
	}
	if strings.Contains(e.logs.String(), "example.com") {
		t.Error("el log no lleva el correo")
	}
	if code, l := e.como(t, subSuper, "GET", "/v1/admin/usuarios?limit=2", ""); code != 200 || len(l["items"].([]any)) != 2 || l["next_cursor"] == nil {
		t.Error(code, l)
	}
	if code, _ := e.como(t, subSuper, "POST", "/v1/admin/usuarios/"+id+"/invitacion", ""); code != 204 || e.mem.Directorio.Invitaciones != 2 {
		t.Error(code, e.mem.Directorio.Invitaciones)
	}
	if code, o := e.como(t, subSuper, "PATCH", "/v1/admin/usuarios/"+id, `{"version":1,"active":false}`); code != 200 || o["active"] != false || !e.mem.Directorio.Deshabilitadas[id] {
		t.Error(code, o)
	}
	if code, o := e.como(t, subSuper, "PATCH", "/v1/admin/usuarios/"+subSuper, `{"version":1,"active":false}`); code != 409 || errCode(o) != "usuario_propio" {
		t.Error(code, o)
	}
	for _, r := range []string{"GET /v1/admin/usuarios?limit=x", "POST /v1/admin/usuarios", "PATCH /v1/admin/usuarios/" + id} {
		m, p, _ := strings.Cut(r, " ")
		if code, _ := e.como(t, subSuper, m, p, `{"x":1}`); code != 422 {
			t.Error(r, code)
		}
	}
	if code, _ := e.como(t, subSuper, "POST", "/v1/admin/usuarios/nadie/invitacion", ""); code != 404 {
		t.Error(code)
	}
}

func TestTokensDelClienteConLimite(t *testing.T) {
	e := portal(t)
	e.h.Svc.Rand = rand.Reader
	for range core.MaxTokensCliente {
		if code, o := e.como(t, subCliente, "POST", "/v1/admin/tenants/acme/tokens", ""); code != 201 || o["last4"] != o["token"].(string)[len(o["token"].(string))-4:] {
			t.Fatal(code, o)
		}
	}
	if code, o := e.como(t, subCliente, "POST", "/v1/admin/tenants/acme/tokens", ""); code != 409 || errCode(o) != "token_limit" {
		t.Error(code, o)
	}
	if code, _ := e.como(t, subSuper, "POST", "/v1/admin/tenants/acme/tokens", ""); code != 201 {
		t.Error("el super administrador no tiene límite", code)
	}
}
