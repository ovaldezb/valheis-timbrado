package tenancy

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"
)

type vectors struct {
	HMAC []struct {
		Pepper string `json:"pepper"`
		Token  string `json:"token"`
		Hex    string `json:"hmac_sha256_hex"`
	} `json:"hmac"`
	Base62 []struct {
		BytesHex string `json:"bytes_hex"`
		Token    string `json:"token"`
	} `json:"base62"`
}

func loadVectors(t *testing.T) vectors {
	t.Helper()
	raw, err := os.ReadFile("../../testdata/token_vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var v vectors
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestSharedVectors(t *testing.T) {
	v := loadVectors(t)
	for _, h := range v.HMAC {
		if got := HMAC(h.Pepper, h.Token); got != h.Hex {
			t.Errorf("HMAC = %s, want %s", got, h.Hex)
		}
	}
	for _, b := range v.Base62 {
		raw, _ := hex.DecodeString(b.BytesHex)
		got, err := NewToken(bytes.NewReader(raw))
		if err != nil || got != b.Token {
			t.Errorf("NewToken(%s) = %s, %v; want %s", b.BytesHex, got, err, b.Token)
		}
		if !TokenPattern.MatchString(got) {
			t.Errorf("%s no cumple el patrón", got)
		}
	}
}

func TestNewTokenShortRead(t *testing.T) {
	if _, err := NewToken(bytes.NewReader([]byte{1, 2})); err == nil {
		t.Error("debe fallar si no hay suficientes bytes")
	}
}

func TestLast4AndPatterns(t *testing.T) {
	if Last4("vht_abcd1234") != "1234" || Last4("ab") != "" {
		t.Error("Last4")
	}
	for _, bad := range []string{"", "vht_", "VHT_" + string(bytes.Repeat([]byte("a"), 43)), "vht_" + string(bytes.Repeat([]byte("a"), 42))} {
		if TokenPattern.MatchString(bad) {
			t.Errorf("%q no debe cumplir el patrón", bad)
		}
	}
	if !TenantIDPattern.MatchString("acme-01") || TenantIDPattern.MatchString("AC") {
		t.Error("TenantIDPattern")
	}
}

// --- Registry ---

type fakeStore struct {
	keys     map[string]APIKey
	tenants  map[string]Tenant
	err      error
	keyCalls int
}

func (f *fakeStore) APIKeyByHash(_ context.Context, h string) (APIKey, error) {
	f.keyCalls++
	if f.err != nil {
		return APIKey{}, f.err
	}
	k, ok := f.keys[h]
	if !ok {
		return APIKey{}, ErrNotFound
	}
	return k, nil
}

func (f *fakeStore) TenantByID(_ context.Context, id string) (Tenant, error) {
	t, ok := f.tenants[id]
	if !ok {
		return Tenant{}, ErrNotFound
	}
	return t, nil
}

type fakePepper struct{ err error }

func (f fakePepper) Value(context.Context) (string, error) { return "pepper", f.err }

const tokA = "vht_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
const tokB = "vht_BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB"
const tokC = "vht_CCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCC"

func newStore() *fakeStore {
	return &fakeStore{
		keys: map[string]APIKey{
			HMAC("pepper", tokA): {TenantID: "acme", Active: true, Last4: "AAAA"},
			HMAC("pepper", tokB): {TenantID: "acme", Active: false, Last4: "BBBB"},
			HMAC("pepper", tokC): {TenantID: "inactivo", Active: true, Last4: "CCCC"},
		},
		tenants: map[string]Tenant{
			"acme":     {ID: "acme", Name: "Acme", Emisores: []string{"EKU9003173C9"}, Active: true},
			"inactivo": {ID: "inactivo", Active: false},
		},
	}
}

func TestLookup(t *testing.T) {
	store := newStore()
	r := NewRegistry(store, fakePepper{}, time.Minute, nil)
	ctx := context.Background()

	tn, ok, err := r.Lookup(ctx, tokA)
	if err != nil || !ok || tn.ID != "acme" || tn.Emisores[0] != "EKU9003173C9" {
		t.Fatalf("token válido: %+v %v %v", tn, ok, err)
	}
	for _, tok := range []string{tokB, tokC, "vht_DDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDD"} {
		if _, ok, err := r.Lookup(ctx, tok); ok || err != nil {
			t.Errorf("%s: ok=%v err=%v", Last4(tok), ok, err)
		}
	}
	calls := store.keyCalls
	if _, ok, _ := r.Lookup(ctx, "no-es-token"); ok || store.keyCalls != calls {
		t.Error("un formato inválido no debe consultar la base")
	}
}

func TestLookupCachesOnlyValid(t *testing.T) {
	store := newStore()
	now := time.Unix(0, 0)
	r := NewRegistry(store, fakePepper{}, 60*time.Second, func() time.Time { return now })
	ctx := context.Background()
	r.Lookup(ctx, tokA)
	r.Lookup(ctx, tokA)
	r.Lookup(ctx, tokB)
	r.Lookup(ctx, tokB)
	if store.keyCalls != 3 {
		t.Errorf("keyCalls = %d, want 3 (válido cacheado, revocado no)", store.keyCalls)
	}
	now = now.Add(61 * time.Second)
	r.Lookup(ctx, tokA)
	if store.keyCalls != 4 {
		t.Errorf("la caché debe expirar a los 60 s")
	}
}

func TestLookupUnavailable(t *testing.T) {
	ctx := context.Background()
	r := NewRegistry(newStore(), fakePepper{err: errors.New("x")}, time.Minute, nil)
	if _, _, err := r.Lookup(ctx, tokA); !errors.Is(err, ErrUnavailable) {
		t.Errorf("pepper: %v", err)
	}
	s := newStore()
	s.err = errors.New("server selection timeout")
	r = NewRegistry(s, fakePepper{}, time.Minute, nil)
	if _, ok, err := r.Lookup(ctx, tokA); ok || !errors.Is(err, ErrUnavailable) {
		t.Errorf("base: %v %v", ok, err)
	}
}
