package sw

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
)

type secret struct {
	v   string
	err error
}

func (s secret) Value(context.Context) (string, error) { return s.v, s.err }

var ctx = context.Background()

// server simula SW con respuestas copiadas de su documentación.
type server struct {
	*httptest.Server
	auths    atomic.Int32
	last     *http.Request
	lastBody map[string]string
	handler  func(w http.ResponseWriter, r *http.Request) bool // true = atendida
}

// Credenciales de ejemplo de la documentación de SW, no reales. ggignore
const userPass = `{"user":"usuario@pruebas.com","password":"contraseña1234"}` // ggignore

func newServer(t *testing.T) *server {
	s := &server{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewReader(b))
		s.lastBody = map[string]string{}
		json.Unmarshal(b, &s.lastBody)
		if r.URL.Path == "/v2/security/authenticate" {
			s.auths.Add(1)
			if s.lastBody["password"] != "contraseña1234" {
				w.WriteHeader(400)
				io.WriteString(w, `{"message":"AU4101 - El usuario o contraseña son inválidos","messageDetail":"x","status":"error"}`)
				return
			}
			io.WriteString(w, `{"data":{"token":"T2lYQ0t4","expires_in":`+itoa(time.Now().Add(2*time.Hour).Unix())+`,"tokeny_type":"Bearer"},"status":"success"}`)
			return
		}
		s.last = r
		if s.handler != nil && s.handler(w, r) {
			return
		}
		switch {
		case r.Method == "POST" && r.URL.Path == "/certificates/save":
			io.WriteString(w, `{"data":"Certificado Guardado","status":"success"}`)
		case r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/certificates/rfc/"):
			io.WriteString(w, `{"data":[{"issuer_rfc":"EKU9003173C9","certificate_number":"30001000000400002434","csd_certificate":"x","is_active":true,"issuer_business_name":"ESCUELA KEMPER URGATE SA DE CV","valid_from":"2019-06-17T14:44:14","valid_to":"2023-06-17T14:44:14","certificate_type":"stamp"},{"certificate_number":"1","certificate_type":"fiel"}],"status":"success"}`)
		case r.Method == "DELETE" && strings.HasPrefix(r.URL.Path, "/certificates/"):
			io.WriteString(w, `{"data":"Certificado Eliminado","status":"success"}`)
		case r.URL.Path == "/management/v2/api/users/balance":
			io.WriteString(w, `{"data":{"idUserBalance":"x","stampsBalance":9284,"stampsUsed":549,"stampsAssigned":10000,"isUnlimited":false,"expirationDate":null},"meta":null,"links":null,"status":"success"}`)
		default:
			w.WriteHeader(404)
			io.WriteString(w, `{"message":"no","status":"error"}`)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func itoa(n int64) string { b, _ := json.Marshal(n); return string(b) }

func (s *server) client(creds string) *Client {
	c := New(secret{v: creds}, true)
	c.ServicesURL, c.APIURL = s.URL, s.URL
	return c
}

func TestHosts(t *testing.T) {
	if c := New(secret{}, true); c.ServicesURL != ServicesTest || c.APIURL != APITest {
		t.Error("pruebas")
	}
	if c := New(secret{}, false); c.ServicesURL != ServicesProd || c.APIURL != APIProd {
		t.Error("productivo")
	}
}

func TestUploadCSDWithUserPassword(t *testing.T) {
	s := newServer(t)
	c := s.client(userPass)
	if err := c.UploadCSD(ctx, []byte("cer"), []byte("key"), "12345678a"); err != nil {
		t.Fatal(err)
	}
	if s.last.Header.Get("Authorization") != "Bearer T2lYQ0t4" || s.lastBody["type"] != "stamp" ||
		s.lastBody["b64Cer"] != "Y2Vy" || s.lastBody["b64Key"] != "a2V5" || s.lastBody["password"] != "12345678a" {
		t.Errorf("%v %v", s.last.Header, s.lastBody)
	}
	c.UploadCSD(ctx, []byte("cer"), []byte("key"), "x")
	if s.auths.Load() != 1 {
		t.Errorf("el token de sesión debe cachearse: %d autenticaciones", s.auths.Load())
	}
}

func TestInfiniteTokenSkipsAuth(t *testing.T) {
	s := newServer(t)
	c := s.client(`{"token":"infinito"}`)
	b, err := c.Balance(ctx)
	if err != nil || b.Disponibles != 9284 || b.Usados != 549 || b.Ilimitado {
		t.Errorf("%+v %v", b, err)
	}
	if s.auths.Load() != 0 || s.last.Header.Get("Authorization") != "Bearer infinito" {
		t.Error("no debe autenticarse con token infinito")
	}
}

func TestListAndDisableCSD(t *testing.T) {
	s := newServer(t)
	c := s.client(`{"token":"t"}`)
	certs, err := c.ListCSD(ctx, "EKU9003173C9")
	if err != nil || len(certs) != 1 {
		t.Fatalf("%+v %v", certs, err)
	}
	want := time.Date(2019, 6, 17, 20, 44, 14, 0, time.UTC)
	if certs[0].Numero != "30001000000400002434" || !certs[0].Activo || !certs[0].ValidoDesde.Equal(want) {
		t.Errorf("%+v", certs[0])
	}
	if err := c.DisableCSD(ctx, "30001000000400002434"); err != nil || s.last.Method != "DELETE" {
		t.Error(err)
	}
	s.handler = func(w http.ResponseWriter, r *http.Request) bool {
		io.WriteString(w, `{"data":[],"status":"success"}`)
		return true
	}
	if certs, err := c.ListCSD(ctx, "XIQB891116QE4"); err != nil || certs == nil || len(certs) != 0 {
		t.Errorf("%v %v", certs, err)
	}
	s.handler = func(w http.ResponseWriter, r *http.Request) bool {
		io.WriteString(w, `{"data":{"no":"lista"},"status":"success"}`)
		return true
	}
	if _, err := c.ListCSD(ctx, "X"); apperr.As(err).Type != apperr.Unavailable {
		t.Error(err)
	}
	if _, err := c.Balance(ctx); err != nil {
		t.Errorf("objeto sin campos es saldo cero: %v", err)
	}
	s.handler = func(w http.ResponseWriter, r *http.Request) bool {
		io.WriteString(w, `{"data":[1],"status":"success"}`)
		return true
	}
	if _, err := c.Balance(ctx); apperr.As(err).Type != apperr.Unavailable {
		t.Error(err)
	}
}

func TestPacRejection(t *testing.T) {
	s := newServer(t)
	s.handler = func(w http.ResponseWriter, r *http.Request) bool {
		w.WriteHeader(400)
		io.WriteString(w, `{"message":"Certificados","messageDetail":"El certificado no corresponde a la llave","data":null,"status":"error"}`)
		return true
	}
	err := s.client(`{"token":"t"}`).UploadCSD(ctx, nil, nil, "p")
	e := apperr.As(err)
	if e.Type != apperr.Pac || e.Detail != "El certificado no corresponde a la llave" || !strings.Contains(e.Message, "Certificados") {
		t.Errorf("%+v", e)
	}
	s.handler = func(w http.ResponseWriter, r *http.Request) bool {
		io.WriteString(w, `{"status":"error"}`)
		return true
	}
	if e := apperr.As(s.client(`{"token":"t"}`).DisableCSD(ctx, "1")); e.Type != apperr.Pac || !strings.Contains(e.Message, "sin mensaje") {
		t.Errorf("status error con 200: %+v", e)
	}
}

func TestUnavailable(t *testing.T) {
	s := newServer(t)
	for name, h := range map[string]func(w http.ResponseWriter){
		"500 json": func(w http.ResponseWriter) { w.WriteHeader(502); io.WriteString(w, `{"message":"x"}`) },
		"500 html": func(w http.ResponseWriter) { w.WriteHeader(503); io.WriteString(w, `<html>`) },
		"200 html": func(w http.ResponseWriter) { io.WriteString(w, `<html>`) },
	} {
		s.handler = func(w http.ResponseWriter, r *http.Request) bool { h(w); return true }
		if e := apperr.As(s.client(`{"token":"t"}`).DisableCSD(ctx, "1")); e.Type != apperr.Unavailable || e.Code != "pac_unavailable" {
			t.Errorf("%s: %+v", name, e)
		}
	}
	c := s.client(`{"token":"t"}`)
	c.ServicesURL = "http://127.0.0.1:1"
	if e := apperr.As(c.DisableCSD(ctx, "1")); e.Code != "pac_unavailable" {
		t.Errorf("sin red: %+v", e)
	}
	c.ServicesURL = "://mal"
	if e := apperr.As(c.DisableCSD(ctx, "1")); e.Code != "pac_request" {
		t.Errorf("url: %+v", e)
	}
	if _, err := c.do(ctx, "POST", s.URL, func() {}, true); apperr.As(err).Code != "pac_request" {
		t.Error("cuerpo no serializable")
	}
}

func TestCredentials(t *testing.T) {
	s := newServer(t)
	for _, bad := range []string{`no json`, `{}`, `{"user":"u"}`} {
		if e := apperr.As(s.client(bad).DisableCSD(ctx, "1")); e.Code != "pac_credentials" {
			t.Errorf("%s: %+v", bad, e)
		}
	}
	c := New(secret{err: errors.New("sm")}, true)
	if e := apperr.As(c.DisableCSD(ctx, "1")); e.Code != "pac_credentials" || e.Type != apperr.Unavailable {
		t.Errorf("%+v", e)
	}
	wrong := s.client(`{"user":"u","password":"mala"}`)
	if e := apperr.As(wrong.DisableCSD(ctx, "1")); e.Code != "pac_credentials" || !strings.Contains(e.Message, "rechazó") {
		t.Errorf("credenciales inválidas: %+v", e)
	}
	if strings.Contains(apperr.As(wrong.DisableCSD(ctx, "1")).Error(), "mala") {
		t.Error("la contraseña no debe aparecer en el error")
	}
}

func TestTokenRenewal(t *testing.T) {
	s := newServer(t)
	var calls atomic.Int32
	s.handler = func(w http.ResponseWriter, r *http.Request) bool {
		if calls.Add(1) == 1 {
			w.WriteHeader(401)
			io.WriteString(w, `{"message":"token expirado","status":"error"}`)
			return true
		}
		return false
	}
	c := s.client(userPass)
	if err := c.DisableCSD(ctx, "1"); err != nil {
		t.Fatal(err)
	}
	if s.auths.Load() != 2 {
		t.Errorf("un 401 renueva el token una vez: %d", s.auths.Load())
	}
	// Expiración por reloj.
	c.Now = func() time.Time { return time.Now().Add(3 * time.Hour) }
	c.DisableCSD(ctx, "1")
	if s.auths.Load() != 3 {
		t.Errorf("token vencido: %d", s.auths.Load())
	}
	// Con token infinito un 401 no se reintenta.
	calls.Store(0)
	if e := apperr.As(s.client(`{"token":"t"}`).DisableCSD(ctx, "1")); e.Type != apperr.Pac {
		t.Errorf("%+v", e)
	}
}

func TestAuthWithoutTokenOrExpiry(t *testing.T) {
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v2/security/authenticate" {
			io.WriteString(w, body)
			return
		}
		io.WriteString(w, `{"data":"ok","status":"success"}`)
	}))
	defer srv.Close()
	c := New(secret{v: userPass}, true)
	c.ServicesURL = srv.URL
	body = `{"data":{},"status":"success"}`
	if e := apperr.As(c.DisableCSD(ctx, "1")); e.Code != "pac_unavailable" {
		t.Errorf("sin token: %+v", e)
	}
	body = `{"data":{"token":"x"},"status":"success"}`
	if err := c.DisableCSD(ctx, "1"); err != nil || c.expires.IsZero() {
		t.Errorf("sin expires_in usa el TTL por omisión: %v", err)
	}
	c.invalidate()
	srv.Close()
	if e := apperr.As(c.DisableCSD(ctx, "1")); e.Code != "pac_unavailable" {
		t.Errorf("auth sin red: %+v", e)
	}
}

func TestParseTime(t *testing.T) {
	if !parseTime("2023-06-17T14:44:14Z").Equal(time.Date(2023, 6, 17, 14, 44, 14, 0, time.UTC)) {
		t.Error("RFC3339")
	}
	if !parseTime("basura").IsZero() {
		t.Error("inválida")
	}
}
