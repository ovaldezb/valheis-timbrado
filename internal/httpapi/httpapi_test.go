package httpapi

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/aws/aws-lambda-go/events"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/obs"
)

func TestServeRoutesAndCorrelation(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/admin/x/{id}", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		WriteJSON(w, 201, map[string]string{
			"id": r.PathValue("id"), "q": r.URL.Query().Get("a"), "body": string(body),
			"cid": CorrelationID(r.Context()), "path": Event(r.Context()).Path,
		})
	})
	ev := events.APIGatewayProxyRequest{
		HTTPMethod: "POST", Path: "/v1/admin/x/42",
		QueryStringParameters: map[string]string{"a": "1"},
		Headers:               map[string]string{"X-Correlation-Id": "c-9"},
		Body:                  base64.StdEncoding.EncodeToString([]byte(`{"k":1}`)), IsBase64Encoded: true,
	}
	resp := Serve(context.Background(), mux, ev)
	var got map[string]string
	_ = json.Unmarshal([]byte(resp.Body), &got)
	if resp.StatusCode != 201 || got["id"] != "42" || got["q"] != "1" || got["body"] != `{"k":1}` ||
		got["cid"] != "c-9" || got["path"] != "/v1/admin/x/42" {
		t.Errorf("%d %v", resp.StatusCode, got)
	}
	if resp.Headers[obs.CorrelationHeader] != "c-9" || resp.Headers["Content-Type"] != "application/json" {
		t.Errorf("headers %v", resp.Headers)
	}
	nf := Serve(context.Background(), mux, events.APIGatewayProxyRequest{HTTPMethod: "GET", Path: "/nada"})
	if nf.StatusCode != 404 {
		t.Errorf("404: %d", nf.StatusCode)
	}
}

func TestServeBadBase64AndDefaultStatus(t *testing.T) {
	resp := Serve(context.Background(), http.NotFoundHandler(),
		events.APIGatewayProxyRequest{HTTPMethod: "POST", Path: "/", Body: "%%%", IsBase64Encoded: true})
	if resp.StatusCode != 422 || !strings.Contains(resp.Body, "invalid_body") {
		t.Errorf("%d %s", resp.StatusCode, resp.Body)
	}
	empty := Serve(context.Background(), http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}),
		events.APIGatewayProxyRequest{HTTPMethod: "GET", Path: "/",
			MultiValueQueryStringParameters: map[string][]string{"a": {"1", "2"}}})
	if empty.StatusCode != 200 {
		t.Errorf("%d", empty.StatusCode)
	}
}

type target struct {
	Name string `json:"name"`
	N    int    `json:"n"`
}

func TestDecodeStrict(t *testing.T) {
	var v target
	if err := DecodeStrict(strings.NewReader(`{"name":"a","n":1}`), &v); err != nil || v.N != 1 {
		t.Fatal(err)
	}
	cases := map[string]string{
		`{"name":"a","otro":1}`: "otro",
		`{"n":"x"}`:             "n",
		`{"name":`:              "invalid_body",
		``:                      "invalid_body",
		`{"name":"a"} {}`:       "invalid_body",
		`[1]`:                   "",
	}
	for in, want := range cases {
		err := DecodeStrict(strings.NewReader(in), &v)
		e := apperr.As(err)
		if e.Type != apperr.Validation {
			t.Errorf("%q: %+v", in, e)
			continue
		}
		if want != "" && e.Code != want && (len(e.Fields) == 0 || e.Fields[0].Path != want) {
			t.Errorf("%q: %+v", in, e)
		}
	}
	big := `{"name":"` + strings.Repeat("a", MaxBody) + `"}`
	if err := DecodeStrict(strings.NewReader(big), &v); err == nil {
		t.Error("debe rechazar cuerpos grandes")
	}
}

type failingUnmarshal struct{}

func (failingUnmarshal) UnmarshalJSON([]byte) error { return apperr.Invalid("x", "malo", "") }

func TestDecodeKeepsDomainErrors(t *testing.T) {
	var v struct {
		F failingUnmarshal `json:"f"`
	}
	e := apperr.As(DecodeStrict(strings.NewReader(`{"f":1}`), &v))
	if len(e.Fields) != 1 || e.Fields[0].Path != "x" {
		t.Errorf("%+v", e)
	}
}

func TestWriteErrorHidesInternal(t *testing.T) {
	var logs bytes.Buffer
	w := &writer{header: http.Header{}}
	WriteError(w, obs.NewLogger(&logs, "pruebas"), errors.New("mongodb://secreto"))
	if w.status != 500 || strings.Contains(w.body.String(), "secreto") || !strings.Contains(logs.String(), "secreto") {
		t.Errorf("%d %s / %s", w.status, w.body.String(), logs.String())
	}
	w = &writer{header: http.Header{}}
	WriteError(w, nil, apperr.Invalid("rfc", "formato", "RFC"))
	if w.status != 422 || !strings.Contains(w.body.String(), `"path":"rfc"`) {
		t.Errorf("%d %s", w.status, w.body.String())
	}
}
