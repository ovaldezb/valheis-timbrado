package sw

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"time"

	"github.com/ovaldezb/valheis-timbrado/internal/admin"
)

var _ admin.PacAdmin = (*Client)(nil)

// mexico es la zona de las fechas sin zona que devuelve SW (centro de México, UTC-6 sin horario
// de verano desde 2022).
var mexico = time.FixedZone("CST", -6*60*60)

// UploadCSD carga el CSD en la cuenta (POST /certificates/save, type=stamp).
func (c *Client) UploadCSD(ctx context.Context, cer, key []byte, password string) error {
	_, err := c.do(ctx, http.MethodPost, c.ServicesURL+"/certificates/save", map[string]string{
		"type":     "stamp",
		"b64Cer":   base64.StdEncoding.EncodeToString(cer),
		"b64Key":   base64.StdEncoding.EncodeToString(key),
		"password": password,
	}, true)
	return err
}

type certDTO struct {
	IssuerRFC         string `json:"issuer_rfc"`
	CertificateNumber string `json:"certificate_number"`
	IsActive          bool   `json:"is_active"`
	ValidFrom         string `json:"valid_from"`
	ValidTo           string `json:"valid_to"`
	CertificateType   string `json:"certificate_type"`
}

func parseTime(s string) time.Time {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999999", "2006-01-02T15:04:05"} {
		if t, err := time.ParseInLocation(layout, s, mexico); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

// ListCSD lista los CSD de sello del RFC (GET /certificates/rfc/{rfc}).
func (c *Client) ListCSD(ctx context.Context, rfc string) ([]admin.PacCert, error) {
	env, err := c.do(ctx, http.MethodGet, c.ServicesURL+"/certificates/rfc/"+url.PathEscape(rfc), nil, true)
	if err != nil {
		return nil, err
	}
	var data []certDTO
	if len(env.Data) > 0 && string(env.Data) != "null" {
		if err := json.Unmarshal(env.Data, &data); err != nil {
			return nil, unavailable(err)
		}
	}
	out := []admin.PacCert{}
	for _, d := range data {
		if d.CertificateType != "" && d.CertificateType != "stamp" {
			continue
		}
		out = append(out, admin.PacCert{Numero: d.CertificateNumber, RFC: d.IssuerRFC, Activo: d.IsActive,
			ValidoDesde: parseTime(d.ValidFrom), ValidoHasta: parseTime(d.ValidTo)})
	}
	return out, nil
}

// DisableCSD da de baja el CSD de la cuenta (DELETE /certificates/{numero}).
func (c *Client) DisableCSD(ctx context.Context, numero string) error {
	_, err := c.do(ctx, http.MethodDelete, c.ServicesURL+"/certificates/"+url.PathEscape(numero), nil, true)
	return err
}

// Balance consulta el saldo de timbres (GET /management/v2/api/users/balance).
func (c *Client) Balance(ctx context.Context) (admin.Balance, error) {
	env, err := c.do(ctx, http.MethodGet, c.APIURL+"/management/v2/api/users/balance", nil, true)
	if err != nil {
		return admin.Balance{}, err
	}
	var d struct {
		StampsBalance int64 `json:"stampsBalance"`
		StampsUsed    int64 `json:"stampsUsed"`
		IsUnlimited   bool  `json:"isUnlimited"`
	}
	if err := json.Unmarshal(env.Data, &d); err != nil {
		return admin.Balance{}, unavailable(err)
	}
	return admin.Balance{Disponibles: d.StampsBalance, Usados: d.StampsUsed, Ilimitado: d.IsUnlimited}, nil
}
