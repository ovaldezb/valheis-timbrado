package mongodb

import (
	"context"
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	ssmtypes "github.com/aws/aws-sdk-go-v2/service/ssm/types"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

const goodURI = "mongodb+srv://cluster0.example.mongodb.net/?authMechanism=MONGODB-AWS&authSource=$external"

func TestValidateURI(t *testing.T) {
	ok := []string{
		goodURI,
		"mongodb://h1:27017,h2:27017/?authMechanism=MONGODB-AWS&authSource=$external&tls=true",
		"mongodb://h1/?authMechanism=MONGODB-AWS&authSource=$external&ssl=true",
	}
	for _, u := range ok {
		if err := ValidateURI(u); err != nil {
			t.Errorf("%s: %v", u, err)
		}
	}
	bad := []string{
		"mongodb+srv://user:pass@cluster0.example.mongodb.net/?authMechanism=MONGODB-AWS&authSource=$external",
		"mongodb+srv://user@cluster0.example.mongodb.net/?authMechanism=MONGODB-AWS&authSource=$external",
		"mongodb+srv://cluster0.example.mongodb.net/?authSource=$external",
		"mongodb+srv://cluster0.example.mongodb.net/?authMechanism=MONGODB-AWS",
		"mongodb+srv://cluster0.example.mongodb.net/?authMechanism=MONGODB-AWS&authSource=$external&tls=false",
		"mongodb://h1/?authMechanism=MONGODB-AWS&authSource=$external",
		"http://h1/?authMechanism=MONGODB-AWS&authSource=$external&tls=true",
		"::no-es-uri",
	}
	for _, u := range bad {
		if err := ValidateURI(u); err == nil {
			t.Errorf("%s debió rechazarse", u)
		}
	}
}

type fakeSSM struct {
	value string
	err   error
	calls int
}

func (f *fakeSSM) GetParameter(_ context.Context, _ *ssm.GetParameterInput,
	_ ...func(*ssm.Options)) (*ssm.GetParameterOutput, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return &ssm.GetParameterOutput{Parameter: &ssmtypes.Parameter{Value: aws.String(f.value)}}, nil
}

func TestProviderNotConfigured(t *testing.T) {
	p := NewProvider(&fakeSSM{err: &ssmtypes.ParameterNotFound{}}, "/x", "db", nil)
	if _, err := p.Database(context.Background()); !errors.Is(err, ErrNotConfigured) {
		t.Errorf("err = %v", err)
	}
}

func TestProviderErrors(t *testing.T) {
	p := NewProvider(&fakeSSM{err: errors.New("AccessDenied")}, "/x", "db", nil)
	if _, err := p.Database(context.Background()); err == nil || errors.Is(err, ErrNotConfigured) {
		t.Errorf("err = %v", err)
	}
	p = NewProvider(&fakeSSM{value: "mongodb://u:p@h/?tls=true"}, "/x", "db", nil)
	if _, err := p.Database(context.Background()); err == nil {
		t.Error("debe rechazar una URI con credenciales")
	}
	p = NewProvider(&fakeSSM{value: goodURI}, "/x", "db", func(string) (*mongo.Client, error) {
		return nil, errors.New("boom")
	})
	if _, err := p.Database(context.Background()); err == nil {
		t.Error("debe propagar el error de conexión")
	}
}

func TestProviderReusesClient(t *testing.T) {
	s := &fakeSSM{value: goodURI}
	connects := 0
	p := NewProvider(s, "/x", "valheis_timbrado_pruebas", func(string) (*mongo.Client, error) {
		connects++
		// mongo.Connect no abre sockets hasta la primera operación.
		return Connect("mongodb://localhost:1")
	})
	for range 3 {
		db, err := p.Database(context.Background())
		if err != nil || db.Name() != "valheis_timbrado_pruebas" {
			t.Fatal(err)
		}
	}
	if connects != 1 || s.calls != 1 {
		t.Errorf("connects=%d ssm=%d, want 1 y 1", connects, s.calls)
	}
}
