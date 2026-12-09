// Package apigw administra las API keys del stage en API Gateway (implementa admin.Gateway).
package apigw

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/apigateway"
	"github.com/aws/aws-sdk-go-v2/service/apigateway/types"
	"github.com/aws/aws-sdk-go-v2/service/cloudformation"

	"github.com/ovaldezb/valheis-timbrado/internal/admin"
)

// UsagePlanOutput es el output del stack con el id del usage plan.
const UsagePlanOutput = "UsagePlanId"

// API son las llamadas de API Gateway que se usan.
type API interface {
	CreateApiKey(ctx context.Context, in *apigateway.CreateApiKeyInput, opts ...func(*apigateway.Options)) (*apigateway.CreateApiKeyOutput, error)
	CreateUsagePlanKey(ctx context.Context, in *apigateway.CreateUsagePlanKeyInput, opts ...func(*apigateway.Options)) (*apigateway.CreateUsagePlanKeyOutput, error)
	DeleteApiKey(ctx context.Context, in *apigateway.DeleteApiKeyInput, opts ...func(*apigateway.Options)) (*apigateway.DeleteApiKeyOutput, error)
	UpdateApiKey(ctx context.Context, in *apigateway.UpdateApiKeyInput, opts ...func(*apigateway.Options)) (*apigateway.UpdateApiKeyOutput, error)
}

// Stacks lee outputs de CloudFormation.
type Stacks interface {
	DescribeStacks(ctx context.Context, in *cloudformation.DescribeStacksInput, opts ...func(*cloudformation.Options)) (*cloudformation.DescribeStacksOutput, error)
}

// Keys implementa admin.Gateway. El id del usage plan se lee una vez del output del stack: pasarlo
// como variable de entorno crearía una dependencia circular en CloudFormation (D-010).
type Keys struct {
	API       API
	Stacks    Stacks
	StackName string

	mu     sync.Mutex
	planID string
}

var _ admin.Gateway = (*Keys)(nil)

// CreateKey crea la API key habilitada con el valor del token.
func (k *Keys) CreateKey(ctx context.Context, name, value string) (string, error) {
	out, err := k.API.CreateApiKey(ctx, &apigateway.CreateApiKeyInput{
		Name: aws.String(name), Value: aws.String(value), Enabled: true,
		Description: aws.String("Token de tenant (valheis-timbrado)"),
	})
	if err != nil {
		return "", fmt.Errorf("crear API key: %w", err)
	}
	return aws.ToString(out.Id), nil
}

func (k *Keys) usagePlan(ctx context.Context) (string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.planID != "" {
		return k.planID, nil
	}
	out, err := k.Stacks.DescribeStacks(ctx, &cloudformation.DescribeStacksInput{StackName: aws.String(k.StackName)})
	if err != nil {
		return "", fmt.Errorf("leer el stack %s: %w", k.StackName, err)
	}
	for _, s := range out.Stacks {
		for _, o := range s.Outputs {
			if aws.ToString(o.OutputKey) == UsagePlanOutput && aws.ToString(o.OutputValue) != "" {
				k.planID = aws.ToString(o.OutputValue)
				return k.planID, nil
			}
		}
	}
	return "", fmt.Errorf("el stack %s no tiene el output %s", k.StackName, UsagePlanOutput)
}

// AttachToUsagePlan asocia la API key al usage plan del stage.
func (k *Keys) AttachToUsagePlan(ctx context.Context, keyID string) error {
	plan, err := k.usagePlan(ctx)
	if err != nil {
		return err
	}
	_, err = k.API.CreateUsagePlanKey(ctx, &apigateway.CreateUsagePlanKeyInput{
		UsagePlanId: aws.String(plan), KeyId: aws.String(keyID), KeyType: aws.String("API_KEY"),
	})
	if err != nil {
		return fmt.Errorf("asociar la API key al usage plan: %w", err)
	}
	return nil
}

func ignoreNotFound(err error) error {
	var nf *types.NotFoundException
	if errors.As(err, &nf) {
		return nil
	}
	return err
}

// DeleteKey borra la API key (idempotente).
func (k *Keys) DeleteKey(ctx context.Context, keyID string) error {
	_, err := k.API.DeleteApiKey(ctx, &apigateway.DeleteApiKeyInput{ApiKey: aws.String(keyID)})
	return ignoreNotFound(err)
}

// DisableKey deshabilita la API key (idempotente; si ya no existe, no hay nada que deshabilitar).
func (k *Keys) DisableKey(ctx context.Context, keyID string) error {
	_, err := k.API.UpdateApiKey(ctx, &apigateway.UpdateApiKeyInput{
		ApiKey:          aws.String(keyID),
		PatchOperations: []types.PatchOperation{{Op: types.OpReplace, Path: aws.String("/enabled"), Value: aws.String("false")}},
	})
	return ignoreNotFound(err)
}
