// Lambda de la API de administración (/v1/admin/*), specs 003, 007 y 013.
package main

import (
	"context"
	"crypto/rand"
	"os"
	"time"

	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/service/apigateway"
	"github.com/aws/aws-sdk-go-v2/service/cloudformation"
	cognito "github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/ovaldezb/valheis-timbrado/internal/admin"
	"github.com/ovaldezb/valheis-timbrado/internal/apigw"
	"github.com/ovaldezb/valheis-timbrado/internal/app"
	"github.com/ovaldezb/valheis-timbrado/internal/catalog"
	"github.com/ovaldezb/valheis-timbrado/internal/directorio"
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
	console, err := handler.ConsoleFromEnv(os.Getenv, a.Settings.Stage)
	if err != nil {
		a.Log.Error("configuración de la consola inválida", "error", err.Error())
		os.Exit(1)
	}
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
		Pac:        sw.New(secrets.NewCached(sm, a.Settings.SWSecretID(), secretTTL, nil), a.Settings.SWTestMode()),
		Catalog:    catalog.NewCached(mongodb.CatalogStore{DB: db}, catalogTTL, nil),
		Eventos:    mongodb.EventosStore{DB: db},
		Tarifas:    mongodb.TarifaStore{DB: db},
		Cortes:     mongodb.CorteStore{DB: db},
		Saldos:     mongodb.SaldoStore{DB: db},
		Usuarios:   mongodb.UsuarioStore{DB: db},
		Directorio: directorio.Cognito{API: cognito.NewFromConfig(a.AWS), UserPoolID: console.UserPoolID()},
		Pepper:     secrets.NewCached(sm, a.Settings.PepperSecretID(), secretTTL, nil),
		Now:        time.Now,
		Rand:       rand.Reader,
		Log:        a.Log,
	}
	access := handler.Access{OperatorRole: a.Settings.OperatorRoleName(), Console: console}
	lambda.Start(handler.New(svc, access, a.Log).Handle)
}
