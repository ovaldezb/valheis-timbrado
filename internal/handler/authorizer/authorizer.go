// Package authorizer implementa el autorizador REQUEST de API Gateway
// (specs/001-infra-cicd/contracts/authorizer.md): token → tenant, falla cerrado.
package authorizer

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/aws/aws-lambda-go/events"

	"github.com/ovaldezb/valheis-timbrado/internal/obs"
	"github.com/ovaldezb/valheis-timbrado/internal/tenancy"
)

// ErrUnauthorized hace que API Gateway responda 401. El texto exacto lo exige API Gateway.
var ErrUnauthorized = errors.New("Unauthorized") //nolint:staticcheck // texto exigido por API Gateway

// ErrUnavailable hace que API Gateway responda AUTHORIZER_FAILURE (503), que no se cachea.
var ErrUnavailable = errors.New("autorizador no disponible")

// Lookup resuelve el tenant de un token.
type Lookup interface {
	Lookup(ctx context.Context, token string) (tenancy.Tenant, bool, error)
}

// Handler es el autorizador.
type Handler struct {
	Registry Lookup
	Log      *slog.Logger
}

// resource devuelve arn:…:<apiId>/<stage>/*/v1/* a partir del methodArn de la solicitud.
func resource(methodArn string) string {
	parts := strings.SplitN(methodArn, "/", 3)
	if len(parts) < 2 {
		return methodArn
	}
	return parts[0] + "/" + parts[1] + "/*/v1/*"
}

func policy(principal, effect, res string, ctx map[string]any) events.APIGatewayCustomAuthorizerResponse {
	return events.APIGatewayCustomAuthorizerResponse{
		PrincipalID: principal,
		PolicyDocument: events.APIGatewayCustomAuthorizerPolicy{
			Version: "2012-10-17",
			Statement: []events.IAMPolicyStatement{
				{Action: []string{"execute-api:Invoke"}, Effect: effect, Resource: []string{res}},
			},
		},
		Context: ctx,
	}
}

// Handle decide Allow o Deny. Nunca registra el token, su HMAC ni el pepper.
func (h Handler) Handle(ctx context.Context, req events.APIGatewayCustomAuthorizerRequestTypeRequest) (
	events.APIGatewayCustomAuthorizerResponse, error) {
	log := h.Log.With("correlation_id", req.RequestContext.RequestID)
	token, ok := obs.Header(req.Headers, "x-api-key")
	if !ok || token == "" {
		log.Info("autorización", "decision", "unauthorized")
		return events.APIGatewayCustomAuthorizerResponse{}, ErrUnauthorized
	}
	res := resource(req.MethodArn)
	last4 := tenancy.Last4(token)
	if !tenancy.TokenPattern.MatchString(token) {
		log.Info("autorización", "decision", "deny", "reason", "formato")
		return policy("anonymous", "Deny", res, nil), nil
	}
	tenant, found, err := h.Registry.Lookup(ctx, token)
	if err != nil {
		// Ni Allow ni Deny: un Deny se cachearía 300 s por una falla de segundos.
		log.Error("registro de tenants no disponible", "error", err.Error(), "last4", last4)
		return events.APIGatewayCustomAuthorizerResponse{}, ErrUnavailable
	}
	if !found {
		log.Info("autorización", "decision", "deny", "last4", last4)
		return policy("anonymous", "Deny", res, nil), nil
	}
	log.Info("autorización", "decision", "allow", "tenant_id", tenant.ID, "last4", last4)
	return policy(tenant.ID, "Allow", res, map[string]any{
		"tenantId": tenant.ID,
		"emisores": strings.Join(tenant.Emisores, ","),
		// Qué token hizo la solicitud: bitácora del timbrado (spec 007) y auditoría de la carga de
		// CSD por el cliente (D-030). No es secreto: ya va en los logs.
		"last4": last4,
	}), nil
}
