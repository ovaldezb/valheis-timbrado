// Package app arma las dependencias reales (AWS, MongoDB, logs) de cada Lambda. Es el único lugar
// donde se crean clientes concretos; los handlers reciben interfaces (inversión de dependencias).
package app

import (
	"context"
	"log/slog"
	"os"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/ovaldezb/valheis-timbrado/internal/config"
	"github.com/ovaldezb/valheis-timbrado/internal/mongodb"
	"github.com/ovaldezb/valheis-timbrado/internal/obs"
)

// App contiene lo que comparten todas las Lambdas.
type App struct {
	Settings config.Settings
	AWS      aws.Config
	Mongo    *mongodb.Provider
	Log      *slog.Logger
}

// MustLoad lee la configuración y crea los clientes; termina el proceso si algo falta, para que
// el error aparezca en el arranque (INIT) y no en cada invocación.
func MustLoad() App {
	settings, err := config.FromEnv(os.Getenv)
	if err != nil {
		slog.Error("configuración inválida", "error", err.Error())
		os.Exit(1)
	}
	log := obs.NewLogger(os.Stdout, settings.Stage)
	cfg, err := awsconfig.LoadDefaultConfig(context.Background(), awsconfig.WithRegion(settings.Region))
	if err != nil {
		log.Error("no se pudo cargar la configuración de AWS", "error", err.Error())
		os.Exit(1)
	}
	provider := mongodb.NewProvider(ssm.NewFromConfig(cfg), settings.MongoURIParam(), settings.DatabaseName(), nil)
	return App{Settings: settings, AWS: cfg, Mongo: provider, Log: log}
}

// Ping ejecuta el comando ping en la base del ambiente.
func (a App) Ping(ctx context.Context) error {
	db, err := a.Mongo.Database(ctx)
	if err != nil {
		return err
	}
	return db.RunCommand(ctx, bson.D{{Key: "ping", Value: 1}}).Err()
}
