// Package directorio implementa admin.Directorio con el user pool de Cognito de la consola.
package directorio

import (
	"context"
	"errors"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	cognito "github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider/types"

	"github.com/ovaldezb/valheis-timbrado/internal/admin"
)

// API son las llamadas de Cognito que se usan.
type API interface {
	AdminCreateUser(ctx context.Context, in *cognito.AdminCreateUserInput, opts ...func(*cognito.Options)) (*cognito.AdminCreateUserOutput, error)
	AdminGetUser(ctx context.Context, in *cognito.AdminGetUserInput, opts ...func(*cognito.Options)) (*cognito.AdminGetUserOutput, error)
	AdminEnableUser(ctx context.Context, in *cognito.AdminEnableUserInput, opts ...func(*cognito.Options)) (*cognito.AdminEnableUserOutput, error)
	AdminDisableUser(ctx context.Context, in *cognito.AdminDisableUserInput, opts ...func(*cognito.Options)) (*cognito.AdminDisableUserOutput, error)
	AdminUserGlobalSignOut(ctx context.Context, in *cognito.AdminUserGlobalSignOutInput, opts ...func(*cognito.Options)) (*cognito.AdminUserGlobalSignOutOutput, error)
}

// Cognito administra las cuentas del user pool.
type Cognito struct {
	API        API
	UserPoolID string
}

var _ admin.Directorio = Cognito{}

// Invitar implementa admin.Directorio.
func (c Cognito) Invitar(ctx context.Context, email string) (string, bool, error) {
	out, err := c.API.AdminCreateUser(ctx, &cognito.AdminCreateUserInput{
		UserPoolId: aws.String(c.UserPoolID), Username: aws.String(email),
		DesiredDeliveryMediums: []types.DeliveryMediumType{types.DeliveryMediumTypeEmail},
		UserAttributes: []types.AttributeType{
			{Name: aws.String("email"), Value: aws.String(email)},
			{Name: aws.String("email_verified"), Value: aws.String("true")},
		},
	})
	var existe *types.UsernameExistsException
	switch {
	case errors.As(err, &existe):
		u, err := c.API.AdminGetUser(ctx, &cognito.AdminGetUserInput{UserPoolId: aws.String(c.UserPoolID), Username: aws.String(email)})
		if err != nil {
			return "", false, fmt.Errorf("consultar la cuenta: %w", err)
		}
		id, err := sub(u.UserAttributes)
		return id, false, err
	case err != nil:
		return "", false, fmt.Errorf("crear la cuenta: %w", err)
	}
	id, err := sub(out.User.Attributes)
	return id, true, err
}

// Reinvitar implementa admin.Directorio.
func (c Cognito) Reinvitar(ctx context.Context, email string) error {
	_, err := c.API.AdminCreateUser(ctx, &cognito.AdminCreateUserInput{
		UserPoolId: aws.String(c.UserPoolID), Username: aws.String(email), MessageAction: types.MessageActionTypeResend,
		DesiredDeliveryMediums: []types.DeliveryMediumType{types.DeliveryMediumTypeEmail},
	})
	var estado *types.UnsupportedUserStateException
	if errors.As(err, &estado) {
		return admin.ErrYaEntro
	}
	return err
}

// sub es el identificador que API Gateway entrega en cada solicitud firmada.
func sub(attrs []types.AttributeType) (string, error) {
	for _, a := range attrs {
		if aws.ToString(a.Name) == "sub" && aws.ToString(a.Value) != "" {
			return aws.ToString(a.Value), nil
		}
	}
	return "", errors.New("la cuenta de Cognito no trae sub")
}

// Habilitar implementa admin.Directorio.
func (c Cognito) Habilitar(ctx context.Context, id string) error {
	_, err := c.API.AdminEnableUser(ctx, &cognito.AdminEnableUserInput{UserPoolId: aws.String(c.UserPoolID), Username: aws.String(id)})
	return err
}

// Deshabilitar implementa admin.Directorio: primero impide entrar y luego revoca las sesiones.
func (c Cognito) Deshabilitar(ctx context.Context, id string) error {
	if _, err := c.API.AdminDisableUser(ctx, &cognito.AdminDisableUserInput{UserPoolId: aws.String(c.UserPoolID), Username: aws.String(id)}); err != nil {
		return err
	}
	_, err := c.API.AdminUserGlobalSignOut(ctx, &cognito.AdminUserGlobalSignOutInput{UserPoolId: aws.String(c.UserPoolID), Username: aws.String(id)})
	return err
}
