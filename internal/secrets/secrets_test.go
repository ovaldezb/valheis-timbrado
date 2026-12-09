package secrets

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
)

type fakeAPI struct {
	calls int
	value string
	err   error
}

func (f *fakeAPI) GetSecretValue(_ context.Context, in *secretsmanager.GetSecretValueInput,
	_ ...func(*secretsmanager.Options)) (*secretsmanager.GetSecretValueOutput, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return &secretsmanager.GetSecretValueOutput{SecretString: aws.String(f.value), Name: in.SecretId}, nil
}

func TestCachedRespectsTTL(t *testing.T) {
	api := &fakeAPI{value: "s3cr3t"}
	now := time.Unix(0, 0)
	c := NewCached(api, "id", 300*time.Second, func() time.Time { return now })
	for range 3 {
		if v, err := c.Value(context.Background()); err != nil || v != "s3cr3t" {
			t.Fatal(v, err)
		}
	}
	if api.calls != 1 {
		t.Errorf("calls = %d, want 1", api.calls)
	}
	now = now.Add(301 * time.Second)
	if _, err := c.Value(context.Background()); err != nil || api.calls != 2 {
		t.Errorf("debe releer al expirar: calls=%d err=%v", api.calls, err)
	}
}

func TestCachedErrors(t *testing.T) {
	c := NewCached(&fakeAPI{err: errors.New("AccessDenied")}, "id", time.Minute, nil)
	if _, err := c.Value(context.Background()); !errors.Is(err, ErrUnavailable) {
		t.Errorf("err = %v", err)
	}
	empty := NewCached(&fakeAPI{value: ""}, "id", time.Minute, nil)
	_, err := empty.Value(context.Background())
	if !errors.Is(err, ErrUnavailable) || strings.Contains(err.Error(), "s3cr3t") {
		t.Errorf("err = %v", err)
	}
}
