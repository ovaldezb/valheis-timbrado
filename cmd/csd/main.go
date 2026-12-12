// Lambda de la carga de CSD por el cliente (POST /v1/emisores/{rfc}/csd), spec 010, D-030. Usa la
// misma carga del operador (admin.Service.UploadCSD) con solo los puertos que esa carga necesita.
package main

import (
	"context"
	"time"

	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/ovaldezb/valheis-timbrado/internal/admin"
	"github.com/ovaldezb/valheis-timbrado/internal/app"
	handler "github.com/ovaldezb/valheis-timbrado/internal/handler/csd"
	"github.com/ovaldezb/valheis-timbrado/internal/mongodb"
	"github.com/ovaldezb/valheis-timbrado/internal/pac/sw"
	"github.com/ovaldezb/valheis-timbrado/internal/secrets"
)

const secretTTL = 5 * time.Minute

func main() {
	a := app.MustLoad()
	db := mongodb.DBFunc(func(ctx context.Context) (*mongo.Database, error) { return a.Mongo.Database(ctx) })
	svc := &admin.Service{
		Emisores: mongodb.EmisorStore{DB: db},
		Audit:    mongodb.AuditStore{DB: db},
		Pac: sw.New(secrets.NewCached(secretsmanager.NewFromConfig(a.AWS), a.Settings.SWSecretID(), secretTTL, nil),
			a.Settings.SWTestMode()),
		Now: time.Now,
		Log: a.Log,
	}
	lambda.Start(handler.New(svc, a.Log).Handle)
}
