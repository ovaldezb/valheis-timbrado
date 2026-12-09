package s3store

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

type fakeS3 struct {
	put  *s3.PutObjectInput
	body []byte
	objs map[string]string
	fail error
}

func (f *fakeS3) PutObject(_ context.Context, in *s3.PutObjectInput, _ ...func(*s3.Options)) (*s3.PutObjectOutput, error) {
	if f.fail != nil {
		return nil, f.fail
	}
	f.put = in
	f.body, _ = io.ReadAll(in.Body)
	return &s3.PutObjectOutput{}, nil
}

func (f *fakeS3) GetObject(_ context.Context, in *s3.GetObjectInput, _ ...func(*s3.Options)) (*s3.GetObjectOutput, error) {
	if f.fail != nil {
		return nil, f.fail
	}
	v, ok := f.objs[aws.ToString(in.Key)]
	if !ok {
		return nil, &types.NoSuchKey{}
	}
	return &s3.GetObjectOutput{Body: io.NopCloser(strings.NewReader(v))}, nil
}

var ctx = context.Background()

func TestGuardarYLeer(t *testing.T) {
	f := &fakeS3{objs: map[string]string{"cfdi/a.xml": "<x/>"}}
	s := Store{API: f, Bucket: "b"}
	if err := s.Guardar(ctx, "cfdi/a.xml", []byte("<x/>"), "application/xml"); err != nil {
		t.Fatal(err)
	}
	if aws.ToString(f.put.Bucket) != "b" || aws.ToString(f.put.ContentType) != "application/xml" ||
		f.put.ServerSideEncryption != types.ServerSideEncryptionAes256 || string(f.body) != "<x/>" {
		t.Fatalf("%+v", f.put)
	}
	b, err := s.Leer(ctx, "cfdi/a.xml")
	if err != nil || string(b) != "<x/>" {
		t.Fatal(string(b), err)
	}
	var nsk *types.NoSuchKey
	if _, err := s.Leer(ctx, "otro"); !errors.As(err, &nsk) {
		t.Fatal(err)
	}
	f.fail = errors.New("denied")
	if err := s.Guardar(ctx, "k", nil, "x"); err == nil || !strings.Contains(err.Error(), "s3 put k") {
		t.Fatal(err)
	}
}

func TestURLPrefirmada(t *testing.T) {
	client := s3.New(s3.Options{Region: "us-east-1",
		Credentials: credentials.NewStaticCredentialsProvider("AKIDEXAMPLE", "ejemplo", "")}) // ggignore
	s := New(client, "valheis-timbrado-pruebas-cfdi")
	u, err := s.URL(ctx, "cfdi/EKU9003173C9/2026/12/U.xml", 15*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"valheis-timbrado-pruebas-cfdi", "cfdi/EKU9003173C9/2026/12/U.xml", "X-Amz-Expires=900", "X-Amz-Signature="} {
		if !strings.Contains(u, want) {
			t.Errorf("URL sin %s: %s", want, u)
		}
	}
	// Sin credenciales no se puede firmar.
	sin := New(s3.New(s3.Options{Region: "us-east-1", Credentials: aws.CredentialsProviderFunc(
		func(context.Context) (aws.Credentials, error) {
			return aws.Credentials{}, errors.New("sin credenciales")
		})}), "b")
	if _, err := sin.URL(ctx, "k", time.Minute); err == nil {
		t.Error("se esperaba error sin credenciales")
	}
}
