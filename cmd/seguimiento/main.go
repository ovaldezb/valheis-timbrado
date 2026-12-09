// Función programada que sigue las cancelaciones hasta que el SAT las confirma (spec 009). Usa el
// rol de la API de timbrado: la misma base, el mismo secreto de SW y el mismo prefijo del bucket.
package main

import (
	"context"
	"os"
	"time"

	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/ovaldezb/valheis-timbrado/internal/app"
	handler "github.com/ovaldezb/valheis-timbrado/internal/handler/seguimiento"
	"github.com/ovaldezb/valheis-timbrado/internal/metricas"
	"github.com/ovaldezb/valheis-timbrado/internal/mongodb"
	"github.com/ovaldezb/valheis-timbrado/internal/pac/sw"
	"github.com/ovaldezb/valheis-timbrado/internal/s3store"
	"github.com/ovaldezb/valheis-timbrado/internal/secrets"
	"github.com/ovaldezb/valheis-timbrado/internal/stamping"
)

const secretTTL = 5 * time.Minute

func main() {
	a := app.MustLoad()
	bucket := os.Getenv("CFDI_BUCKET")
	if bucket == "" {
		a.Log.Error("CFDI_BUCKET no está definida")
		os.Exit(1)
	}
	db := mongodb.DBFunc(func(ctx context.Context) (*mongo.Database, error) { return a.Mongo.Database(ctx) })
	pac := sw.New(secrets.NewCached(secretsmanager.NewFromConfig(a.AWS), a.Settings.SWSecretID(), secretTTL, nil), a.Settings.SWTestMode())
	svc := &stamping.Service{
		Comprobantes:  mongodb.ComprobanteStore{DB: db},
		Bitacora:      mongodb.BitacoraStore{DB: db},
		Archivos:      s3store.New(s3.NewFromConfig(a.AWS), bucket),
		Cancelaciones: mongodb.CancelacionStore{DB: db},
		Cancelador:    pac,
		Metricas:      &metricas.EMF{W: os.Stdout, Stage: a.Settings.Stage, Now: time.Now},
		Ambiente:      a.Settings.Stage,
		Now:           time.Now,
		Log:           a.Log,
	}
	lambda.Start(handler.Handler{Svc: svc, Log: a.Log}.Handle)
}
