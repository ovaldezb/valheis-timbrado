package apigw

import (
	"context"
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/apigateway"
	"github.com/aws/aws-sdk-go-v2/service/apigateway/types"
	"github.com/aws/aws-sdk-go-v2/service/cloudformation"
	cftypes "github.com/aws/aws-sdk-go-v2/service/cloudformation/types"
)

type fakeAPI struct {
	create  *apigateway.CreateApiKeyInput
	plan    *apigateway.CreateUsagePlanKeyInput
	deleted string
	update  *apigateway.UpdateApiKeyInput
	err     error
}

func (f *fakeAPI) CreateApiKey(_ context.Context, in *apigateway.CreateApiKeyInput, _ ...func(*apigateway.Options)) (*apigateway.CreateApiKeyOutput, error) {
	f.create = in
	return &apigateway.CreateApiKeyOutput{Id: aws.String("abc123")}, f.err
}
func (f *fakeAPI) CreateUsagePlanKey(_ context.Context, in *apigateway.CreateUsagePlanKeyInput, _ ...func(*apigateway.Options)) (*apigateway.CreateUsagePlanKeyOutput, error) {
	f.plan = in
	return &apigateway.CreateUsagePlanKeyOutput{}, f.err
}
func (f *fakeAPI) DeleteApiKey(_ context.Context, in *apigateway.DeleteApiKeyInput, _ ...func(*apigateway.Options)) (*apigateway.DeleteApiKeyOutput, error) {
	f.deleted = aws.ToString(in.ApiKey)
	return &apigateway.DeleteApiKeyOutput{}, f.err
}
func (f *fakeAPI) UpdateApiKey(_ context.Context, in *apigateway.UpdateApiKeyInput, _ ...func(*apigateway.Options)) (*apigateway.UpdateApiKeyOutput, error) {
	f.update = in
	return &apigateway.UpdateApiKeyOutput{}, f.err
}

type fakeStacks struct {
	calls   int
	outputs []cftypes.Output
	err     error
}

func (f *fakeStacks) DescribeStacks(_ context.Context, in *cloudformation.DescribeStacksInput, _ ...func(*cloudformation.Options)) (*cloudformation.DescribeStacksOutput, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return &cloudformation.DescribeStacksOutput{Stacks: []cftypes.Stack{{StackName: in.StackName, Outputs: f.outputs}}}, nil
}

var ctx = context.Background()

func newKeys() (*Keys, *fakeAPI, *fakeStacks) {
	api := &fakeAPI{}
	st := &fakeStacks{outputs: []cftypes.Output{
		{OutputKey: aws.String("Otro"), OutputValue: aws.String("x")},
		{OutputKey: aws.String(UsagePlanOutput), OutputValue: aws.String("plan9")},
	}}
	return &Keys{API: api, Stacks: st, StackName: "valheis-timbrado-pruebas"}, api, st
}

func TestCreateAttach(t *testing.T) {
	k, api, st := newKeys()
	id, err := k.CreateKey(ctx, "acme-AAAA", "vht_x")
	if err != nil || id != "abc123" || !api.create.Enabled || aws.ToString(api.create.Value) != "vht_x" {
		t.Errorf("%v %+v", err, api.create)
	}
	for range 2 {
		if err := k.AttachToUsagePlan(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	if aws.ToString(api.plan.UsagePlanId) != "plan9" || aws.ToString(api.plan.KeyType) != "API_KEY" || st.calls != 1 {
		t.Errorf("%+v calls=%d", api.plan, st.calls)
	}
}

func TestErrors(t *testing.T) {
	k, api, st := newKeys()
	st.err = errors.New("denied")
	if err := k.AttachToUsagePlan(ctx, "x"); err == nil {
		t.Error("stack")
	}
	st.err, st.outputs = nil, nil
	if err := k.AttachToUsagePlan(ctx, "x"); err == nil {
		t.Error("sin output")
	}
	api.err = errors.New("throttled")
	if _, err := k.CreateKey(ctx, "a", "b"); err == nil {
		t.Error("create")
	}
	k.planID = "p"
	if err := k.AttachToUsagePlan(ctx, "x"); err == nil {
		t.Error("attach")
	}
	if err := k.DeleteKey(ctx, "x"); err == nil {
		t.Error("delete")
	}
	if err := k.DisableKey(ctx, "x"); err == nil {
		t.Error("disable")
	}
}

func TestDeleteDisableIdempotent(t *testing.T) {
	k, api, _ := newKeys()
	if err := k.DisableKey(ctx, "abc"); err != nil {
		t.Fatal(err)
	}
	op := api.update.PatchOperations[0]
	if op.Op != types.OpReplace || aws.ToString(op.Path) != "/enabled" || aws.ToString(op.Value) != "false" {
		t.Errorf("%+v", op)
	}
	api.err = &types.NotFoundException{}
	if k.DeleteKey(ctx, "abc") != nil || k.DisableKey(ctx, "abc") != nil || api.deleted != "abc" {
		t.Error("NotFound debe ignorarse")
	}
}
