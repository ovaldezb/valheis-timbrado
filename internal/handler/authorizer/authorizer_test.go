package authorizer

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/aws/aws-lambda-go/events"

	"github.com/ovaldezb/valheis-timbrado/internal/obs"
	"github.com/ovaldezb/valheis-timbrado/internal/tenancy"
)

const valid = "vht_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
const methodArn = "arn:aws:execute-api:us-east-1:123456789012:abc123/pruebas/GET/v1/health"

type fakeLookup struct {
	tenant tenancy.Tenant
	found  bool
	err    error
	calls  int
}

func (f *fakeLookup) Lookup(context.Context, string) (tenancy.Tenant, bool, error) {
	f.calls++
	return f.tenant, f.found, f.err
}

func call(t *testing.T, l *fakeLookup, headers map[string]string) (events.APIGatewayCustomAuthorizerResponse, string, error) {
	t.Helper()
	var logs bytes.Buffer
	h := Handler{Registry: l, Log: obs.NewLogger(&logs, "pruebas")}
	req := events.APIGatewayCustomAuthorizerRequestTypeRequest{MethodArn: methodArn, Headers: headers}
	req.RequestContext.RequestID = "r1"
	resp, err := h.Handle(context.Background(), req)
	return resp, logs.String(), err
}

func TestMissingKeyIsUnauthorized(t *testing.T) {
	_, _, err := call(t, &fakeLookup{}, map[string]string{})
	if err == nil || err.Error() != "Unauthorized" {
		t.Errorf("err = %v", err)
	}
}

func TestBadFormatDeniesWithoutLookup(t *testing.T) {
	l := &fakeLookup{}
	resp, _, err := call(t, l, map[string]string{"x-api-key": "otra-cosa"})
	if err != nil || resp.PolicyDocument.Statement[0].Effect != "Deny" || l.calls != 0 {
		t.Errorf("%+v %v calls=%d", resp, err, l.calls)
	}
}

func TestUnknownOrRevokedDenies(t *testing.T) {
	resp, logs, err := call(t, &fakeLookup{found: false}, map[string]string{"X-API-Key": valid})
	if err != nil || resp.PolicyDocument.Statement[0].Effect != "Deny" {
		t.Errorf("%+v %v", resp, err)
	}
	if strings.Contains(logs, valid) {
		t.Error("el log no debe contener el token")
	}
}

func TestRegistryErrorFailsClosedWithoutDeny(t *testing.T) {
	resp, logs, err := call(t, &fakeLookup{err: tenancy.ErrUnavailable}, map[string]string{"x-api-key": valid})
	if !errors.Is(err, ErrUnavailable) || err.Error() == "Unauthorized" || len(resp.PolicyDocument.Statement) != 0 {
		t.Errorf("%+v %v", resp, err)
	}
	if !strings.Contains(logs, `"level":"ERROR"`) || strings.Contains(logs, valid) {
		t.Errorf("logs = %s", logs)
	}
}

func TestAllow(t *testing.T) {
	l := &fakeLookup{found: true, tenant: tenancy.Tenant{ID: "acme", Emisores: []string{"EKU9003173C9", "IIA040805DZ4"}}}
	resp, logs, err := call(t, l, map[string]string{"x-api-key": valid, "x-tenant-id": "otro"})
	if err != nil {
		t.Fatal(err)
	}
	st := resp.PolicyDocument.Statement[0]
	if resp.PrincipalID != "acme" || st.Effect != "Allow" ||
		st.Resource[0] != "arn:aws:execute-api:us-east-1:123456789012:abc123/pruebas/*/v1/*" {
		t.Errorf("%+v", resp)
	}
	if resp.Context["tenantId"] != "acme" || resp.Context["emisores"] != "EKU9003173C9,IIA040805DZ4" ||
		resp.Context["tokenLast4"] != tenancy.Last4(valid) {
		t.Errorf("context = %v", resp.Context)
	}
	if strings.Contains(logs, valid) || !strings.Contains(logs, `"last4":"AAAA"`) {
		t.Errorf("logs = %s", logs)
	}
}

func TestResourceFallback(t *testing.T) {
	if resource("sin-diagonales") != "sin-diagonales" {
		t.Error("resource")
	}
}
