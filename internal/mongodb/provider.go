// Package mongodb conecta con MongoDB Atlas por identidad IAM (MONGODB-AWS) y contiene los
// adaptadores de los repositorios. El dominio no importa este paquete: depende de sus interfaces.
package mongodb

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	ssmtypes "github.com/aws/aws-sdk-go-v2/service/ssm/types"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// ErrNotConfigured indica que el ambiente todavía no tiene la URI de MongoDB en SSM.
var ErrNotConfigured = errors.New("MongoDB no configurado")

// ServerSelectionTimeout limita cuánto espera una operación a que haya un servidor disponible.
const ServerSelectionTimeout = 2 * time.Second

// ValidateURI exige una URI sin credenciales, con MONGODB-AWS, authSource=$external y TLS
// (constitución, Principio V y controles de la base de datos).
func ValidateURI(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("URI de MongoDB inválida")
	}
	if u.Scheme != "mongodb" && u.Scheme != "mongodb+srv" {
		return fmt.Errorf("URI de MongoDB con esquema %q", u.Scheme)
	}
	if u.User != nil {
		return fmt.Errorf("la URI de MongoDB no puede llevar usuario ni contraseña")
	}
	q := u.Query()
	if q.Get("authMechanism") != "MONGODB-AWS" {
		return fmt.Errorf("la URI de MongoDB debe usar authMechanism=MONGODB-AWS")
	}
	if q.Get("authSource") != "$external" {
		return fmt.Errorf("la URI de MongoDB debe usar authSource=$external")
	}
	tls := strings.ToLower(q.Get("tls"))
	if tls == "" {
		tls = strings.ToLower(q.Get("ssl"))
	}
	if tls == "false" || (u.Scheme == "mongodb" && tls != "true") {
		return fmt.Errorf("la URI de MongoDB debe usar TLS")
	}
	return nil
}

// ParamGetter es la parte de SSM que se usa.
type ParamGetter interface {
	GetParameter(ctx context.Context, in *ssm.GetParameterInput,
		opts ...func(*ssm.Options)) (*ssm.GetParameterOutput, error)
}

// Connect abre un cliente con los tiempos de espera del servicio. No valida la URI: eso lo hace
// Provider; las pruebas de integración lo usan contra un mongo local.
func Connect(uri string) (*mongo.Client, error) {
	return mongo.Connect(options.Client().ApplyURI(uri).SetServerSelectionTimeout(ServerSelectionTimeout))
}

// Provider crea un único cliente por contenedor de Lambda, la primera vez que se necesita, y lo
// reutiliza entre invocaciones.
type Provider struct {
	ssm     ParamGetter
	param   string
	dbName  string
	connect func(string) (*mongo.Client, error)

	mu sync.Mutex
	db *mongo.Database
}

// NewProvider crea el proveedor. connect puede ser nil (Connect).
func NewProvider(ssmAPI ParamGetter, param, dbName string, connect func(string) (*mongo.Client, error)) *Provider {
	if connect == nil {
		connect = Connect
	}
	return &Provider{ssm: ssmAPI, param: param, dbName: dbName, connect: connect}
}

// Database devuelve la base del ambiente, ErrNotConfigured si falta la URI, u otro error si la
// URI es inválida o el cliente no se pudo crear.
func (p *Provider) Database(ctx context.Context) (*mongo.Database, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.db != nil {
		return p.db, nil
	}
	out, err := p.ssm.GetParameter(ctx, &ssm.GetParameterInput{Name: aws.String(p.param)})
	var notFound *ssmtypes.ParameterNotFound
	if errors.As(err, &notFound) {
		return nil, ErrNotConfigured
	}
	if err != nil {
		return nil, fmt.Errorf("no se pudo leer %s: %w", p.param, err)
	}
	uri := aws.ToString(out.Parameter.Value)
	if err := ValidateURI(uri); err != nil {
		return nil, err
	}
	client, err := p.connect(uri)
	if err != nil {
		return nil, fmt.Errorf("no se pudo crear el cliente de MongoDB: %w", err)
	}
	p.db = client.Database(p.dbName)
	return p.db, nil
}
