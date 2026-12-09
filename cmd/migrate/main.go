// Lambda migrate: aplica los índices versionados. Se invoca desde el pipeline después del deploy.
package main

import (
	"context"

	"github.com/aws/aws-lambda-go/lambda"

	"github.com/ovaldezb/valheis-timbrado/internal/app"
	"github.com/ovaldezb/valheis-timbrado/internal/handler/migrate"
	"github.com/ovaldezb/valheis-timbrado/internal/mongodb"
)

func main() {
	a := app.MustLoad()
	apply := func(ctx context.Context) ([]string, error) {
		db, err := a.Mongo.Database(ctx)
		if err != nil {
			return nil, err
		}
		return mongodb.Apply(ctx, db, mongodb.Indexes)
	}
	lambda.Start(migrate.Handler{Environment: a.Settings.Stage, Database: a.Settings.DatabaseName(),
		Apply: apply, Log: a.Log}.Handle)
}
