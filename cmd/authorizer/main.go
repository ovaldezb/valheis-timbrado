// Lambda autorizador REQUEST de API Gateway.
package main

import (
	"context"
	"time"

	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/ovaldezb/valheis-timbrado/internal/app"
	"github.com/ovaldezb/valheis-timbrado/internal/handler/authorizer"
	"github.com/ovaldezb/valheis-timbrado/internal/mongodb"
	"github.com/ovaldezb/valheis-timbrado/internal/secrets"
	"github.com/ovaldezb/valheis-timbrado/internal/tenancy"
)

const (
	entryTTL  = 60 * time.Second
	pepperTTL = 300 * time.Second
)

func main() {
	a := app.MustLoad()
	pepper := secrets.NewCached(secretsmanager.NewFromConfig(a.AWS), a.Settings.PepperSecretID(), pepperTTL, nil)
	store := mongodb.TenancyStore{DB: func(ctx context.Context) (*mongo.Database, error) { return a.Mongo.Database(ctx) }}
	registry := tenancy.NewRegistry(store, pepper, entryTTL, nil)
	lambda.Start(authorizer.Handler{Registry: registry, Log: a.Log}.Handle)
}
