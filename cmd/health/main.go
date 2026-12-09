// Lambda GET /v1/health.
package main

import (
	"time"

	"github.com/aws/aws-lambda-go/lambda"

	"github.com/ovaldezb/valheis-timbrado/internal/app"
	"github.com/ovaldezb/valheis-timbrado/internal/handler/health"
)

func main() {
	a := app.MustLoad()
	lambda.Start(health.Handler{Settings: a.Settings, Ping: a.Ping, Now: time.Now, Log: a.Log}.Handle)
}
