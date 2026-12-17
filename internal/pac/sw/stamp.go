package sw

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/apperr"
	"github.com/ovaldezb/valheis-timbrado/internal/emisor"
	"github.com/ovaldezb/valheis-timbrado/internal/stamping"
)

// TimeoutTimbrado es el límite de cada llamada de emisión (la Lambda tiene 28 s y se puede
// reintentar una vez).
const TimeoutTimbrado = 10 * time.Second

// Plantillas genéricas de PDF de SW por tipo de documento, con los templateId de
// https://developers.sw.com.mx/knowledge-base/plantillas-pdf/ (consultada el 2026-12-08).
var PlantillasPDF = map[emisor.TipoDoc]string{
	emisor.IngresoCartaPorte:  "billoflading40cp31",
	emisor.Ingreso:            "cfdi40",
	emisor.Egreso:             "cfdi40",
	emisor.Pago:               "payment20",
	emisor.Nomina:             "payroll40",
	emisor.TrasladoCartaPorte: "billoflading40cp31",
}

var (
	_ stamping.Stamper = (*Client)(nil)

	reTFDUUID = regexp.MustCompile(`\bUUID="([0-9A-Fa-f]{8}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{12})"`)
)

// Timbrar envía el XML sin sellar a "Emisión Timbrado V4 con CustomId": SW lo sella con el CSD del
// emisor y lo timbra. Un customid ya timbrado responde CFDI3307 con el TFD: se devuelve
// *stamping.DuplicadoError con su UUID.
func (c *Client) Timbrar(ctx context.Context, customID string, xml []byte) (stamping.Timbre, error) {
	rq := request{
		method: http.MethodPost, url: c.ServicesURL + "/v4/cfdi33/issue/v4", auth: true, timeout: TimeoutTimbrado,
		headers: map[string]string{"customid": customID},
		body: func() (io.Reader, string, error) {
			var buf bytes.Buffer
			w := multipart.NewWriter(&buf)
			fw, err := w.CreateFormFile("xml", "cfdi.xml")
			if err == nil {
				_, err = fw.Write(xml)
			}
			if err == nil {
				err = w.Close()
			}
			return &buf, w.FormDataContentType(), err
		},
	}
	env, err := c.doRequest(ctx, rq)
	if err != nil {
		if strings.HasPrefix(strings.TrimSpace(env.Message), "CFDI3307") {
			if uuid := tfdUUID(env.Data); uuid != "" {
				return stamping.Timbre{}, &stamping.DuplicadoError{UUID: uuid}
			}
			return stamping.Timbre{}, unavailable(errors.New("CFDI3307 sin TFD"))
		}
		return stamping.Timbre{}, err
	}
	var data struct {
		UUID          string `json:"uuid"`
		FechaTimbrado string `json:"fechaTimbrado"`
		CFDI          string `json:"cfdi"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil || data.UUID == "" || data.CFDI == "" {
		// SW respondió éxito sin el CFDI: es ambiguo; el reintento con el mismo customid lo recupera.
		return stamping.Timbre{}, unavailable(errors.New("respuesta de timbrado incompleta"))
	}
	return stamping.Timbre{UUID: data.UUID, FechaTimbrado: data.FechaTimbrado, XML: []byte(data.CFDI)}, nil
}

// tfdUUID extrae el UUID del TFD que SW devuelve con CFDI3307.
func tfdUUID(raw json.RawMessage) string {
	var d struct {
		TFD string `json:"tfd"`
	}
	if json.Unmarshal(raw, &d) != nil {
		return ""
	}
	if m := reTFDUUID.FindStringSubmatch(d.TFD); m != nil {
		return m[1]
	}
	return ""
}

// Recuperar busca un CFDI timbrado por UUID en el almacenamiento de SW y descarga su XML. Devuelve
// false si todavía no aparece (SW responde "success" con records vacío).
func (c *Client) Recuperar(ctx context.Context, uuid string) (stamping.Timbre, bool, error) {
	env, err := c.do(ctx, http.MethodGet, c.APIURL+"/datawarehouse/v1/live/"+url.PathEscape(strings.ToLower(uuid)), nil, true)
	if err != nil {
		return stamping.Timbre{}, false, err
	}
	var data struct {
		Records []struct {
			UUID          string `json:"uuid"`
			FechaTimbrado string `json:"fechaTimbrado"`
			URLXML        string `json:"urlXml"`
		} `json:"records"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil {
		return stamping.Timbre{}, false, unavailable(fmt.Errorf("respuesta de consulta inválida: %w", err))
	}
	if len(data.Records) == 0 || data.Records[0].URLXML == "" {
		return stamping.Timbre{}, false, nil
	}
	rec := data.Records[0]
	xml, err := c.descargar(ctx, rec.URLXML)
	if err != nil {
		return stamping.Timbre{}, false, err
	}
	return stamping.Timbre{UUID: rec.UUID, FechaTimbrado: rec.FechaTimbrado, XML: xml}, true, nil
}

// descargar baja el XML de la URL firmada que da SW. No envía el token: la URL ya está firmada.
func (c *Client) descargar(ctx context.Context, raw string) ([]byte, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return nil, unavailable(errors.New("URL del XML inválida"))
	}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, unavailable(err)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, unavailable(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, unavailable(fmt.Errorf("descarga del XML: HTTP %d", resp.StatusCode))
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return nil, unavailable(err)
	}
	return b, nil
}

// PDF genera la representación impresa con la plantilla del tipo de documento.
func (c *Client) PDF(ctx context.Context, xml []byte, tipo emisor.TipoDoc) ([]byte, error) {
	plantilla, ok := PlantillasPDF[tipo]
	if !ok {
		return nil, apperr.New(apperr.Internal, "pdf_template", "No hay plantilla de PDF para "+string(tipo))
	}
	env, err := c.do(ctx, http.MethodPost, c.APIURL+"/pdf/v1/api/GeneratePdf",
		map[string]string{"xmlContent": string(xml), "templateId": plantilla}, true)
	if err != nil {
		return nil, err
	}
	var data struct {
		ContentB64 string `json:"contentB64"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil || data.ContentB64 == "" {
		return nil, unavailable(errors.New("respuesta de PDF sin contenido"))
	}
	pdf, err := base64.StdEncoding.DecodeString(data.ContentB64)
	if err != nil {
		return nil, unavailable(fmt.Errorf("PDF en base64 inválido: %w", err))
	}
	return pdf, nil
}
