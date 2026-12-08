// Package s3store guarda el XML y el PDF de los comprobantes en S3 y da URLs prefirmadas
// (implementa stamping.Archivos).
package s3store

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"

	"github.com/ovaldezb/valheis-timbrado/internal/stamping"
)

// MaxObjeto limita lo que se lee de un objeto (un CFDI con Carta Porte grande cabe con holgura).
const MaxObjeto = 20 << 20

// API es la parte de S3 que se usa; permite dobles en pruebas.
type API interface {
	PutObject(ctx context.Context, in *s3.PutObjectInput, opts ...func(*s3.Options)) (*s3.PutObjectOutput, error)
	GetObject(ctx context.Context, in *s3.GetObjectInput, opts ...func(*s3.Options)) (*s3.GetObjectOutput, error)
}

// Store implementa stamping.Archivos sobre un bucket privado cifrado con SSE-S3.
type Store struct {
	API    API
	Bucket string
	// Firmar firma la descarga de key por ttl (s3.PresignClient.PresignGetObject).
	Firmar func(ctx context.Context, bucket, key string, ttl time.Duration) (string, error)
}

var _ stamping.Archivos = Store{}

// New crea el store con un cliente de S3.
func New(client *s3.Client, bucket string) Store {
	pc := s3.NewPresignClient(client)
	return Store{API: client, Bucket: bucket, Firmar: func(ctx context.Context, bucket, key string, ttl time.Duration) (string, error) {
		req, err := pc.PresignGetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(bucket), Key: aws.String(key)},
			func(o *s3.PresignOptions) { o.Expires = ttl })
		if err != nil {
			return "", err
		}
		return req.URL, nil
	}}
}

// Guardar implementa stamping.Archivos.
func (s Store) Guardar(ctx context.Context, key string, data []byte, contentType string) error {
	_, err := s.API.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(s.Bucket), Key: aws.String(key), Body: bytes.NewReader(data),
		ContentType: aws.String(contentType), ServerSideEncryption: types.ServerSideEncryptionAes256,
	})
	if err != nil {
		return fmt.Errorf("s3 put %s: %w", key, err)
	}
	return nil
}

// Leer implementa stamping.Archivos.
func (s Store) Leer(ctx context.Context, key string) ([]byte, error) {
	out, err := s.API.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(s.Bucket), Key: aws.String(key)})
	if err != nil {
		return nil, fmt.Errorf("s3 get %s: %w", key, err)
	}
	defer out.Body.Close()
	return io.ReadAll(io.LimitReader(out.Body, MaxObjeto))
}

// URL implementa stamping.Archivos con una URL prefirmada de descarga.
func (s Store) URL(ctx context.Context, key string, ttl time.Duration) (string, error) {
	return s.Firmar(ctx, s.Bucket, key, ttl)
}
