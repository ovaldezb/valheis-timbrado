// Package config lee la configuración de la función desde variables de entorno. Es el equivalente
// en Go de src/valheis_timbrado/config.py y debe derivar los mismos nombres.
package config

import (
	"fmt"
	"regexp"
)

var patterns = map[string]*regexp.Regexp{
	"STAGE":       regexp.MustCompile(`^(pruebas|produccion)$`),
	"AWS_REGION":  regexp.MustCompile(`^[a-z0-9-]+$`),
	"APP_VERSION": regexp.MustCompile(`^(v\d+\.\d+\.\d+|main-[0-9a-f]{7})$`),
	"APP_COMMIT":  regexp.MustCompile(`^[0-9a-f]{40}$`),
}

// Settings es la configuración validada de un ambiente.
type Settings struct {
	Stage   string
	Region  string
	Version string
	Commit  string
}

// Getenv permite inyectar el entorno en pruebas (os.Getenv en producción).
type Getenv func(string) string

func read(getenv Getenv, name string) (string, error) {
	v := getenv(name)
	if !patterns[name].MatchString(v) {
		return "", fmt.Errorf("%s falta o no es válida: %q", name, v)
	}
	return v, nil
}

// FromEnv lee y valida STAGE, AWS_REGION, APP_VERSION y APP_COMMIT.
func FromEnv(getenv Getenv) (Settings, error) {
	var s Settings
	var err error
	if s.Stage, err = read(getenv, "STAGE"); err != nil {
		return Settings{}, err
	}
	if s.Region, err = read(getenv, "AWS_REGION"); err != nil {
		return Settings{}, err
	}
	if s.Version, err = read(getenv, "APP_VERSION"); err != nil {
		return Settings{}, err
	}
	if s.Commit, err = read(getenv, "APP_COMMIT"); err != nil {
		return Settings{}, err
	}
	return s, nil
}

// DatabaseName es la base de MongoDB del ambiente.
func (s Settings) DatabaseName() string { return "valheis_timbrado_" + s.Stage }

// MongoURIParam es el parámetro SSM con la URI de MongoDB (sin credenciales).
func (s Settings) MongoURIParam() string { return "/valheis-timbrado/" + s.Stage + "/mongodb/uri" }

// PepperSecretID es el secreto con el pepper de los tokens.
func (s Settings) PepperSecretID() string { return "valheis-timbrado/" + s.Stage + "/token-pepper" }

// SWSecretID es el secreto con las credenciales de la cuenta de SW del ambiente.
func (s Settings) SWSecretID() string { return "valheis-timbrado/" + s.Stage + "/sw" }

// UsagePlanName es el nombre del usage plan que crea Serverless para el stage.
func (s Settings) UsagePlanName() string { return "valheis-timbrado-" + s.Stage }

// StackName es el stack de CloudFormation que crea Serverless para el stage.
func (s Settings) StackName() string { return "valheis-timbrado-" + s.Stage }

// OperatorRoleName es el rol de IAM de las personas que administran el ambiente.
func (s Settings) OperatorRoleName() string { return "valheis-timbrado-" + s.Stage + "-operator" }

// SWTestMode indica si el ambiente usa los servicios de pruebas de SW.
func (s Settings) SWTestMode() bool { return s.Stage != "produccion" }
