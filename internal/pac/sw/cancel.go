package sw

// Cancelación (spec 009): "Cancelación CFDI" por UUID con los CSD ya cargados en SW, "Consulta CFDI
// relacionados" por UUID y el servicio SOAP de consulta de estatus del SAT (en pruebas lo emula
// SW; en producción es del SAT).

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/stamping"
)

// Servicio de consulta de estatus de CFDI por ambiente.
const (
	SATConsultaTest = APITest + "/ConsultaCFDIService.svc"
	SATConsultaProd = "https://consultaqr.facturaelectronica.sat.gob.mx/ConsultaCFDIService.svc"
)

// TimeoutCancelacion es el límite de la solicitud de cancelación (el PAC la reenvía al SAT).
// TimeoutSAT es el de cada consulta de estatus: la Lambda hace hasta dos y una cancelación en 29 s.
const (
	TimeoutCancelacion = 12 * time.Second
	TimeoutSAT         = 5 * time.Second
)

var (
	_ stamping.Cancelador = (*Client)(nil)

	// reCodigoCA toma el código de folio de un rechazo de SW ("CA205 - ...", "CA305 - ...").
	reCodigoCA = regexp.MustCompile(`^CA(\d{3,4})\b`)
	// reEstatusUUID toma el código de un acuse cuando la respuesta no trae el mapa por UUID.
	reEstatusUUID = regexp.MustCompile(`<EstatusUUID>(\d{3,4})</EstatusUUID>`)
)

// Cancelar envía la solicitud de cancelación por UUID. Devuelve el código de folio del SAT (201,
// 202, 205…) y el acuse; también cuando SW responde un error con código "CAnnn". Un rechazo sin
// código es apperr Pac; un 5xx o un problema de red, ambiguo.
func (c *Client) Cancelar(ctx context.Context, rfc, uuid, motivo, folioSustitucion string) (stamping.AcusePAC, error) {
	p := "/cfdi33/cancel/" + url.PathEscape(rfc) + "/" + url.PathEscape(strings.ToLower(uuid)) + "/" + url.PathEscape(motivo)
	if folioSustitucion != "" {
		p += "/" + url.PathEscape(strings.ToLower(folioSustitucion))
	}
	env, err := c.doRequest(ctx, request{method: http.MethodPost, url: c.ServicesURL + p, auth: true, timeout: TimeoutCancelacion})
	if err != nil {
		if m := reCodigoCA.FindStringSubmatch(strings.TrimSpace(env.Message)); m != nil {
			return stamping.AcusePAC{Codigo: m[1], Mensaje: mensaje(env)}, nil
		}
		return stamping.AcusePAC{}, err
	}
	var data struct {
		Acuse string                     `json:"acuse"`
		UUID  map[string]json.RawMessage `json:"uuid"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil {
		return stamping.AcusePAC{}, unavailable(fmt.Errorf("respuesta de cancelación inválida: %w", err))
	}
	codigo := ""
	for k, v := range data.UUID {
		if strings.EqualFold(k, uuid) {
			codigo = codigoFolio(v)
		}
	}
	if codigo == "" {
		if m := reEstatusUUID.FindStringSubmatch(data.Acuse); m != nil {
			codigo = m[1]
		}
	}
	if codigo == "" {
		// "success" sin código: no se sabe qué respondió el SAT; el seguimiento lo consulta.
		return stamping.AcusePAC{}, unavailable(errors.New("respuesta de cancelación sin código de folio"))
	}
	return stamping.AcusePAC{Codigo: codigo, Acuse: []byte(data.Acuse)}, nil
}

// codigoFolio lee el código de la V1 ("202") o de la V2 ({"code":"202",...}).
func codigoFolio(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var o struct {
		Code string `json:"code"`
	}
	if json.Unmarshal(raw, &o) == nil {
		return o.Code
	}
	return ""
}

func mensaje(env envelope) string {
	m := strings.TrimSpace(env.Message)
	if d := strings.TrimSpace(env.MessageDetail); d != "" {
		m += " (" + d + ")"
	}
	return m
}

// Relacionados consulta los CFDI que relacionan al dado (los "hijos"), con el CSD del emisor
// cargado en SW.
func (c *Client) Relacionados(ctx context.Context, rfc, uuid string) ([]stamping.RelacionadoSAT, error) {
	env, err := c.do(ctx, http.MethodPost, c.ServicesURL+"/relations/"+url.PathEscape(rfc)+"/"+url.PathEscape(strings.ToLower(uuid)), nil, true)
	if err != nil {
		return nil, err
	}
	var data struct {
		Hijos []struct {
			UUID        string `json:"uuid"`
			RFCEmisor   string `json:"rfcEmisor"`
			RFCReceptor string `json:"rfcReceptor"`
		} `json:"uuidsRelacionadosHijos"`
	}
	if len(env.Data) == 0 || string(env.Data) == "null" {
		return nil, nil
	}
	if err := json.Unmarshal(env.Data, &data); err != nil {
		return nil, unavailable(fmt.Errorf("respuesta de relacionados inválida: %w", err))
	}
	var out []stamping.RelacionadoSAT
	for _, h := range data.Hijos {
		if !strings.EqualFold(h.UUID, uuid) {
			out = append(out, stamping.RelacionadoSAT{UUID: strings.ToUpper(h.UUID), RFCEmisor: h.RFCEmisor, RFCReceptor: h.RFCReceptor})
		}
	}
	return out, nil
}

// consultaResult es la respuesta SOAP del SAT; los campos se leen por nombre local.
type consultaResult struct {
	CodigoEstatus      string `xml:"Body>ConsultaResponse>ConsultaResult>CodigoEstatus"`
	EsCancelable       string `xml:"Body>ConsultaResponse>ConsultaResult>EsCancelable"`
	Estado             string `xml:"Body>ConsultaResponse>ConsultaResult>Estado"`
	EstatusCancelacion string `xml:"Body>ConsultaResponse>ConsultaResult>EstatusCancelacion"`
	ValidacionEFOS     string `xml:"Body>ConsultaResponse>ConsultaResult>ValidacionEFOS"`
}

// expresionImpresa arma ?re=…&rr=…&tt=…&id=…&fe=…; el & de un RFC se escribe &amp;, como en el QR.
func expresionImpresa(q stamping.ConsultaSAT) string {
	amp := strings.NewReplacer("&", "&amp;")
	return "?re=" + amp.Replace(q.RFCEmisor) + "&rr=" + amp.Replace(q.RFCReceptor) + "&tt=" + q.Total +
		"&id=" + strings.ToUpper(q.UUID) + "&fe=" + q.Sello8
}

// EstatusSAT consulta el estatus del CFDI. El servicio siempre responde 200: un dato incorrecto
// llega como CodigoEstatus "N - 601"; un CFDI que el SAT no conoce, "N - 602" con Estado "No
// Encontrado".
func (c *Client) EstatusSAT(ctx context.Context, q stamping.ConsultaSAT) (stamping.EstatusSAT, error) {
	var body bytes.Buffer
	body.WriteString(`<soapenv:Envelope xmlns:soapenv="http://schemas.xmlsoap.org/soap/envelope/" xmlns:tem="http://tempuri.org/">` +
		`<soapenv:Header/><soapenv:Body><tem:Consulta><tem:expresionImpresa><![CDATA[`)
	body.WriteString(strings.ReplaceAll(expresionImpresa(q), "]]>", ""))
	body.WriteString(`]]></tem:expresionImpresa></tem:Consulta></soapenv:Body></soapenv:Envelope>`)

	ctx, cancel := context.WithTimeout(ctx, TimeoutSAT)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.SATURL, &body)
	if err != nil {
		return stamping.EstatusSAT{}, apperr.Wrap(apperr.Internal, "sat_request", "No se pudo armar la consulta al SAT", err)
	}
	req.Header.Set("Content-Type", `text/xml;charset="utf-8"`)
	req.Header.Set("Accept", "text/xml")
	req.Header.Set("SOAPAction", "http://tempuri.org/IConsultaCFDIService/Consulta")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return stamping.EstatusSAT{}, satNoDisponible(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return stamping.EstatusSAT{}, satNoDisponible(err)
	}
	if resp.StatusCode != http.StatusOK {
		return stamping.EstatusSAT{}, satNoDisponible(fmt.Errorf("HTTP %d", resp.StatusCode))
	}
	var r consultaResult
	if err := xml.Unmarshal(raw, &r); err != nil || r.CodigoEstatus == "" {
		return stamping.EstatusSAT{}, satNoDisponible(fmt.Errorf("respuesta SOAP inválida: %v", err))
	}
	if strings.Contains(r.CodigoEstatus, "601") {
		return stamping.EstatusSAT{}, apperr.Wrap(apperr.Internal, "sat_expresion", "El SAT rechazó los datos de la consulta",
			errors.New(r.CodigoEstatus))
	}
	return stamping.EstatusSAT{CodigoEstatus: strings.TrimSpace(r.CodigoEstatus), Estado: strings.TrimSpace(r.Estado),
		EsCancelable: strings.TrimSpace(r.EsCancelable), EstatusCancelacion: strings.TrimSpace(r.EstatusCancelacion),
		ValidacionEFOS: strings.TrimSpace(r.ValidacionEFOS), ConsultadoAt: c.Now().UTC()}, nil
}

func satNoDisponible(err error) error {
	return apperr.Wrap(apperr.Unavailable, "sat_unavailable", "El servicio de consulta del SAT no respondió", err)
}
