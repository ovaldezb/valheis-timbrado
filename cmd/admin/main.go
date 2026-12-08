// Lambda de la API de administración (/v1/admin/*), spec 003.
package main

import (
	"context"
	"crypto/rand"
	"time"

	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/service/apigateway"
	"github.com/aws/aws-sdk-go-v2/service/cloudformation"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/ovaldezb/valheis-timbrado/internal/admin"
	"github.com/ovaldezb/valheis-timbrado/internal/apigw"
	"github.com/ovaldezb/valheis-timbrado/internal/app"
	"github.com/ovaldezb/valheis-timbrado/internal/catalog"
	handler "github.com/ovaldezb/valheis-timbrado/internal/handler/admin"
	"github.com/ovaldezb/valheis-timbrado/internal/mongodb"
	"github.com/ovaldezb/valheis-timbrado/internal/pac/sw"
	"github.com/ovaldezb/valheis-timbrado/internal/secrets"
)

const (
	secretTTL  = 5 * time.Minute
	catalogTTL = 10 * time.Minute
)

func main() {
	a := app.MustLoad()
	sm := secretsmanager.NewFromConfig(a.AWS)
	db := mongodb.DBFunc(func(ctx context.Context) (*mongo.Database, error) { return a.Mongo.Database(ctx) })
	svc := &admin.Service{
		Emisores:   mongodb.EmisorStore{DB: db},
		Tenants:    mongodb.TenantStore{DB: db},
		Keys:       mongodb.APIKeyStore{DB: db},
		Plantillas: mongodb.PlantillaStore{DB: db},
		Folios:     mongodb.FolioStore{DB: db},
		Audit:      mongodb.AuditStore{DB: db},
		Gateway: &apigw.Keys{API: apigateway.NewFromConfig(a.AWS), Stacks: cloudformation.NewFromConfig(a.AWS),
			StackName: a.Settings.StackName()},
		Pac:     sw.New(secrets.NewCached(sm, a.Settings.SWSecretID(), secretTTL, nil), a.Settings.SWTestMode()),
		Catalog: catalog.NewCached(mongodb.CatalogStore{DB: db}, catalogTTL, nil),
		Pepper:  secrets.NewCached(sm, a.Settings.PepperSecretID(), secretTTL, nil),
		Now:     time.Now,
		Rand:    rand.Reader,
		Log:     a.Log,
	}
	lambda.Start(handler.New(svc, a.Settings.OperatorRoleName(), a.Log).Handle)
}
