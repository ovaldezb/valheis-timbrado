package directorio

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	cognito "github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider/types"

	"github.com/ovaldezb/valheis-timbrado/internal/admin"
)

type fake struct {
	calls                  []string
	crear, consultar, baja error
	attrs                  []types.AttributeType
}

func (f *fake) AdminCreateUser(_ context.Context, in *cognito.AdminCreateUserInput, _ ...func(*cognito.Options)) (*cognito.AdminCreateUserOutput, error) {
	f.calls = append(f.calls, "crear "+aws.ToString(in.Username)+" "+string(in.DesiredDeliveryMediums[0]))
	if f.crear != nil {
		return nil, f.crear
	}
	return &cognito.AdminCreateUserOutput{User: &types.UserType{Attributes: f.attrs}}, nil
}
func (f *fake) AdminGetUser(_ context.Context, in *cognito.AdminGetUserInput, _ ...func(*cognito.Options)) (*cognito.AdminGetUserOutput, error) {
	f.calls = append(f.calls, "consultar "+aws.ToString(in.Username))
	if f.consultar != nil {
		return nil, f.consultar
	}
	return &cognito.AdminGetUserOutput{UserAttributes: f.attrs}, nil
}
func (f *fake) AdminEnableUser(_ context.Context, in *cognito.AdminEnableUserInput, _ ...func(*cognito.Options)) (*cognito.AdminEnableUserOutput, error) {
	f.calls = append(f.calls, "habilitar "+aws.ToString(in.Username))
	return nil, nil
}
func (f *fake) AdminDisableUser(_ context.Context, in *cognito.AdminDisableUserInput, _ ...func(*cognito.Options)) (*cognito.AdminDisableUserOutput, error) {
	f.calls = append(f.calls, "deshabilitar "+aws.ToString(in.Username))
	return nil, f.baja
}
func (f *fake) AdminUserGlobalSignOut(_ context.Context, in *cognito.AdminUserGlobalSignOutInput, _ ...func(*cognito.Options)) (*cognito.AdminUserGlobalSignOutOutput, error) {
	f.calls = append(f.calls, "cerrar "+aws.ToString(in.Username))
	return nil, nil
}

func attrs(sub string) []types.AttributeType {
	return []types.AttributeType{{Name: aws.String("email"), Value: aws.String("a@b.mx")}, {Name: aws.String("sub"), Value: aws.String(sub)}}
}

func TestInvitar(t *testing.T) {
	f := &fake{attrs: attrs("s-1")}
	c := Cognito{API: f, UserPoolID: "pool"}
	if id, invitado, err := c.Invitar(t.Context(), "a@b.mx"); id != "s-1" || !invitado || err != nil {
		t.Fatal(id, invitado, err)
	}
	if !slices.Equal(f.calls, []string{"crear a@b.mx EMAIL"}) {
		t.Error(f.calls)
	}
	// Ya tenía cuenta: se vincula
	f.crear = &types.UsernameExistsException{}
	if id, invitado, err := c.Invitar(t.Context(), "a@b.mx"); id != "s-1" || invitado || err != nil {
		t.Fatal(id, invitado, err)
	}
	f.consultar = errors.New("caído")
	if _, _, err := c.Invitar(t.Context(), "a@b.mx"); err == nil {
		t.Error("consulta fallida")
	}
	f.crear = errors.New("caído")
	if _, _, err := c.Invitar(t.Context(), "a@b.mx"); err == nil {
		t.Error("alta fallida")
	}
	f.crear, f.attrs = nil, nil
	if _, _, err := c.Invitar(t.Context(), "a@b.mx"); err == nil {
		t.Error("sin sub no hay usuario")
	}
}

func TestReinvitar(t *testing.T) {
	f := &fake{attrs: attrs("s-1")}
	c := Cognito{API: f, UserPoolID: "pool"}
	if err := c.Reinvitar(t.Context(), "a@b.mx"); err != nil {
		t.Fatal(err)
	}
	f.crear = &types.UnsupportedUserStateException{}
	if err := c.Reinvitar(t.Context(), "a@b.mx"); !errors.Is(err, admin.ErrYaEntro) {
		t.Error(err)
	}
}

func TestHabilitarYDeshabilitar(t *testing.T) {
	f := &fake{}
	c := Cognito{API: f, UserPoolID: "pool"}
	if err := errors.Join(c.Habilitar(t.Context(), "s"), c.Deshabilitar(t.Context(), "s")); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.calls, []string{"habilitar s", "deshabilitar s", "cerrar s"}) {
		t.Error(f.calls)
	}
	f.baja = errors.New("caído")
	if c.Deshabilitar(t.Context(), "s") == nil {
		t.Error("debe avisar")
	}
}
