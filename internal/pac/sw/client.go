// Package sw es el adaptador del PAC SW (Software Sapien). Es el único paquete que conoce sus URL,
// formatos y códigos (constitución, Principio III). Implementa admin.PacAdmin y, en la spec 002,
// la emisión.
package sw

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
)

// Hosts de SW por ambiente.
const (
	ServicesTest = "https://services.test.sw.com.mx"
	ServicesProd = "https://services.sw.com.mx"
	APITest      = "https://api.test.sw.com.mx"
	APIProd      = "https://api.sw.com.mx"
)

// Timeout de cada llamada administrativa.
const Timeout = 8 * time.Second

// tokenMargin renueva el token antes de que expire.
const tokenMargin = 5 * time.Minute

// defaultTokenTTL se usa si la autenticación no informa la expiración.
const defaultTokenTTL = 2 * time.Hour

// Secret entrega el JSON del secreto valheis-timbrado/<stage>/sw.
type Secret interface {
	Value(ctx context.Context) (string, error)
}

// Credentials es el contenido del secreto: un token infinito (recomendado por SW) o usuario y
// contraseña.
type Credentials struct {
	Token    string `json:"token"`
	User     string `json:"user"`
	Password string `json:"password"`
}

// Client llama a SW. Es seguro para uso concurrente.
type Client struct {
	HTTP        *http.Client
	ServicesURL string
	APIURL      string
	// SATURL es el servicio de consulta de estatus de CFDI (spec 009).
	SATURL string
	Secret Secret
	Now    func() time.Time

	mu      sync.Mutex
	token   string
	expires time.Time
}

// New crea un cliente para el ambiente de pruebas de SW (test=true) o el productivo.
func New(secret Secret, test bool) *Client {
	c := &Client{HTTP: &http.Client{Timeout: Timeout}, Secret: secret, Now: time.Now,
		ServicesURL: ServicesProd, APIURL: APIProd, SATURL: SATConsultaProd}
	if test {
		c.ServicesURL, c.APIURL, c.SATURL = ServicesTest, APITest, SATConsultaTest
	}
	return c
}

// envelope es la forma común de las respuestas de SW.
type envelope struct {
	Data          json.RawMessage `json:"data"`
	Status        string          `json:"status"`
	Message       string          `json:"message"`
	MessageDetail string          `json:"messageDetail"`
}

func unavailable(err error) error {
	return apperr.Wrap(apperr.Unavailable, "pac_unavailable", "El PAC no respondió; reintente más tarde", err)
}

func rejected(env envelope) error {
	msg := strings.TrimSpace(env.Message)
	if msg == "" {
		msg = "sin mensaje"
	}
	return apperr.New(apperr.Pac, "pac_error", "El PAC rechazó la operación: "+msg).WithDetail(env.MessageDetail)
}

// request describe una llamada. body se construye en cada intento (un reader solo se lee una vez).
type request struct {
	method, url string
	body        func() (io.Reader, string, error) // cuerpo y Content-Type; nil = sin cuerpo
	headers     map[string]string
	auth        bool
	timeout     time.Duration
}

// do envía un cuerpo JSON y decodifica el sobre. auth=false solo para la autenticación.
func (c *Client) do(ctx context.Context, method, url string, body any, auth bool) (envelope, error) {
	r := request{method: method, url: url, auth: auth, timeout: Timeout}
	if body != nil {
		r.body = func() (io.Reader, string, error) {
			b, err := json.Marshal(body)
			return bytes.NewReader(b), "application/json", err
		}
	}
	return c.doRequest(ctx, r)
}

// doRequest envía la solicitud, renueva el token una vez ante un 401 y traduce los errores:
// 5xx o red → pac_unavailable (ambiguo); 4xx o status != success → pac_error con el sobre.
func (c *Client) doRequest(ctx context.Context, rq request) (envelope, error) {
	auth := rq.auth
	for attempt := 0; ; attempt++ {
		var token string
		if auth {
			var err error
			if token, err = c.authToken(ctx); err != nil {
				return envelope{}, err
			}
		}
		env, status, err := c.send(ctx, rq, token)
		if err != nil {
			return envelope{}, err
		}
		if status == http.StatusUnauthorized && auth && attempt == 0 && c.renewable(ctx) {
			c.invalidate()
			continue
		}
		if status >= 500 {
			return envelope{}, unavailable(fmt.Errorf("HTTP %d: %s", status, env.Message))
		}
		if status >= 400 || env.Status != "success" {
			return env, rejected(env)
		}
		return env, nil
	}
}

func (c *Client) send(ctx context.Context, rq request, token string) (envelope, int, error) {
	var r io.Reader
	contentType := ""
	if rq.body != nil {
		var err error
		if r, contentType, err = rq.body(); err != nil {
			return envelope{}, 0, apperr.Wrap(apperr.Internal, "pac_request", "No se pudo armar la solicitud al PAC", err)
		}
	}
	ctx, cancel := context.WithTimeout(ctx, rq.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, rq.method, rq.url, r)
	if err != nil {
		return envelope{}, 0, apperr.Wrap(apperr.Internal, "pac_request", "No se pudo armar la solicitud al PAC", err)
	}
	req.Header.Set("Accept", "application/json")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	for k, v := range rq.headers {
		req.Header.Set(k, v)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return envelope{}, 0, unavailable(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return envelope{}, 0, unavailable(err)
	}
	var env envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		if resp.StatusCode >= 500 {
			return envelope{}, resp.StatusCode, nil
		}
		return envelope{}, 0, unavailable(fmt.Errorf("respuesta no JSON (HTTP %d)", resp.StatusCode))
	}
	return env, resp.StatusCode, nil
}

func (c *Client) credentials(ctx context.Context) (Credentials, error) {
	raw, err := c.Secret.Value(ctx)
	if err != nil {
		return Credentials{}, apperr.Wrap(apperr.Unavailable, "pac_credentials", "Las credenciales del PAC no están disponibles", err)
	}
	var cr Credentials
	if err := json.Unmarshal([]byte(raw), &cr); err != nil || (cr.Token == "" && (cr.User == "" || cr.Password == "")) {
		return Credentials{}, apperr.New(apperr.Unavailable, "pac_credentials",
			"El secreto del PAC no está configurado: debe tener 'token' o 'user' y 'password'")
	}
	return cr, nil
}

// renewable indica si el token se obtiene con usuario y contraseña (y por tanto puede renovarse).
func (c *Client) renewable(ctx context.Context) bool {
	cr, err := c.credentials(ctx)
	return err == nil && cr.Token == ""
}

func (c *Client) invalidate() {
	c.mu.Lock()
	c.token = ""
	c.mu.Unlock()
}

// authToken devuelve el token infinito del secreto o uno de sesión cacheado.
func (c *Client) authToken(ctx context.Context) (string, error) {
	cr, err := c.credentials(ctx)
	if err != nil {
		return "", err
	}
	if cr.Token != "" {
		return cr.Token, nil
	}
	now := c.Now()
	c.mu.Lock()
	if c.token != "" && now.Before(c.expires) {
		t := c.token
		c.mu.Unlock()
		return t, nil
	}
	c.mu.Unlock()
	env, err := c.do(ctx, http.MethodPost, c.ServicesURL+"/v2/security/authenticate",
		map[string]string{"user": cr.User, "password": cr.Password}, false)
	if err != nil {
		var e *apperr.Error
		if errors.As(err, &e) && e.Type == apperr.Pac {
			return "", apperr.New(apperr.Unavailable, "pac_credentials", "El PAC rechazó las credenciales configuradas").WithDetail(e.Detail)
		}
		return "", err
	}
	var data struct {
		Token     string `json:"token"`
		ExpiresIn int64  `json:"expires_in"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil || data.Token == "" {
		return "", unavailable(errors.New("autenticación sin token"))
	}
	expires := now.Add(defaultTokenTTL)
	if data.ExpiresIn > 0 {
		expires = time.Unix(data.ExpiresIn, 0)
	}
	c.mu.Lock()
	c.token, c.expires = data.Token, expires.Add(-tokenMargin)
	c.mu.Unlock()
	return data.Token, nil
}
