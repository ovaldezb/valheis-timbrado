// Función programada que lee el saldo del PAC cada hora (spec 007). Usa el rol de la
// administración: necesita el mismo secreto de SW y el mismo usuario de Atlas.
package main

import (
	"context"
	"os"
	"time"

	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/ovaldezb/valheis-timbrado/internal/admin"
	"github.com/ovaldezb/valheis-timbrado/internal/app"
	handler "github.com/ovaldezb/valheis-timbrado/internal/handler/vigia"
	"github.com/ovaldezb/valheis-timbrado/internal/metricas"
	"github.com/ovaldezb/valheis-timbrado/internal/mongodb"
	"github.com/ovaldezb/valheis-timbrado/internal/pac/sw"
	"github.com/ovaldezb/valheis-timbrado/internal/secrets"
)

const secretTTL = 5 * time.Minute

func main() {
	a := app.MustLoad()
	db := mongodb.DBFunc(func(ctx context.Context) (*mongo.Database, error) { return a.Mongo.Database(ctx) })
	sm := secretsmanager.NewFromConfig(a.AWS)
	svc := &admin.Service{
		Pac:           sw.New(secrets.NewCached(sm, a.Settings.SWSecretID(), secretTTL, nil), a.Settings.SWTestMode()),
		Saldos:        mongodb.SaldoStore{DB: db},
		SaldoMetricas: &metricas.EMF{W: os.Stdout, Stage: a.Settings.Stage, Now: time.Now},
		Now:           time.Now,
		Log:           a.Log,
	}
	lambda.Start(handler.Handler{Svc: svc, Log: a.Log}.Handle)
}
