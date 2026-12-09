// Package tenancy resuelve la relación entre un token y su tenant (constitución, Principio V):
// formato del token, HMAC con pepper y búsqueda con caché.
package tenancy

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"math/big"
	"regexp"
	"strings"
)

// TokenPrefix permite a gitleaks y al escaneo de secretos de GitHub detectar filtraciones.
const TokenPrefix = "vht_"

const (
	tokenBytes   = 32
	tokenChars   = 43 // ceil(256 / log2(62))
	base62Digits = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
)

// TokenPattern es el formato de un token de tenant.
var TokenPattern = regexp.MustCompile(`^vht_[0-9A-Za-z]{43}$`)

// TenantIDPattern es el formato del identificador de tenant.
var TenantIDPattern = regexp.MustCompile(`^[a-z0-9-]{3,40}$`)

// NewToken genera un token: "vht_" + 32 bytes aleatorios en base62, rellenado a 43 caracteres.
// rand debe ser crypto/rand.Reader fuera de las pruebas.
func NewToken(rand io.Reader) (string, error) {
	buf := make([]byte, tokenBytes)
	if _, err := io.ReadFull(rand, buf); err != nil {
		return "", fmt.Errorf("no se pudo generar el token: %w", err)
	}
	n := new(big.Int).SetBytes(buf)
	base := big.NewInt(62)
	mod := new(big.Int)
	var sb strings.Builder
	for n.Sign() > 0 {
		n.QuoRem(n, base, mod)
		sb.WriteByte(base62Digits[mod.Int64()])
	}
	digits := []byte(sb.String())
	for i, j := 0, len(digits)-1; i < j; i, j = i+1, j-1 {
		digits[i], digits[j] = digits[j], digits[i]
	}
	return TokenPrefix + strings.Repeat("0", tokenChars-len(digits)) + string(digits), nil
}

// HMAC devuelve hex(HMAC-SHA256(pepper, token)) en minúsculas. Es lo único que se guarda del token.
func HMAC(pepper, token string) string {
	m := hmac.New(sha256.New, []byte(pepper))
	m.Write([]byte(token))
	return hex.EncodeToString(m.Sum(nil))
}

// Last4 devuelve los últimos 4 caracteres del token, para soporte y logs.
func Last4(token string) string {
	if len(token) < 4 {
		return ""
	}
	return token[len(token)-4:]
}
