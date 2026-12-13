package admin

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/aws/aws-lambda-go/events"
)

// Access decide quién puede usar la administración y con qué nombre queda en la auditoría. Es la
// tercera barrera, después de la firma IAM y la política de recurso de la API (research R2, D-026).
type Access struct {
	// OperatorRole es el rol de las personas con la CLI (valheis-timbrado-<stage>-operator).
	OperatorRole string
	// Console habilita la consola web; nil si el ambiente no la tiene.
	Console *Console
}

// Console es la consola web: usuarios de Cognito (con MFA) que obtienen credenciales del identity
// pool con el rol valheis-timbrado-<stage>-console y firman cada petición.
type Console struct {
	Role             string
	IdentityPoolID   string
	UserPoolProvider string // cognito-idp.<región>.amazonaws.com/<user pool id>
	Origin           string // https://<distribución>.cloudfront.net
}

// actorConsola antecede al sub de Cognito en el actor de la auditoría.
const actorConsola = "console/"

var (
	reSub      = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	rePool     = regexp.MustCompile(`^[a-z0-9-]+:[0-9a-f-]{36}$`)
	reProvider = regexp.MustCompile(`^cognito-idp\.[a-z0-9-]+\.amazonaws\.com/[a-z0-9-]+_[A-Za-z0-9]+$`)
	reOrigin   = regexp.MustCompile(`^https://[a-z0-9.-]+$`)
)

// ConsoleFromEnv lee la consola de COGNITO_IDENTITY_POOL_ID, COGNITO_USER_POOL_PROVIDER y
// CONSOLE_ORIGIN. Sin ninguna, el ambiente no tiene consola; con algunas, es un error.
func ConsoleFromEnv(getenv func(string) string, stage string) (*Console, error) {
	c := Console{Role: "valheis-timbrado-" + stage + "-console", IdentityPoolID: getenv("COGNITO_IDENTITY_POOL_ID"),
		UserPoolProvider: getenv("COGNITO_USER_POOL_PROVIDER"), Origin: getenv("CONSOLE_ORIGIN")}
	if c.IdentityPoolID == "" && c.UserPoolProvider == "" && c.Origin == "" {
		return nil, nil
	}
	switch {
	case !rePool.MatchString(c.IdentityPoolID):
		return nil, fmt.Errorf("COGNITO_IDENTITY_POOL_ID no es válida: %q", c.IdentityPoolID)
	case !reProvider.MatchString(c.UserPoolProvider):
		return nil, fmt.Errorf("COGNITO_USER_POOL_PROVIDER no es válida: %q", c.UserPoolProvider)
	case !reOrigin.MatchString(c.Origin):
		return nil, fmt.Errorf("CONSOLE_ORIGIN no es válida: %q", c.Origin)
	}
	return &c, nil
}

// UserPoolID es el id del user pool, que va al final del proveedor.
func (c *Console) UserPoolID() string {
	if c == nil {
		return ""
	}
	return c.UserPoolProvider[strings.LastIndex(c.UserPoolProvider, "/")+1:]
}

// Authorize devuelve el actor de la auditoría y si la sesión puede usar la administración.
//   - Operador: el ARN de la sesión (arn:aws:sts::<cuenta>:assumed-role/<rol>/<sesión>).
//   - Consola: console/<sub>, el usuario de Cognito. La sesión del identity pool siempre se llama
//     CognitoIdentityCredentials, así que el ARN no distingue a las personas.
//
// API Gateway llena los campos cognito* a partir de las credenciales, no de los headers.
func (a Access) Authorize(ev events.APIGatewayProxyRequest) (string, bool) {
	id := ev.RequestContext.Identity
	rol, ok := sessionRole(id.UserArn, ev.RequestContext.AccountID)
	switch {
	case !ok:
		return "", false
	case rol == a.OperatorRole:
		return id.UserArn, true
	case a.Console == nil || rol != a.Console.Role:
		return "", false
	case id.CognitoAuthenticationType != "authenticated" || id.CognitoIdentityPoolID != a.Console.IdentityPoolID:
		return "", false
	}
	// "<proveedor>,<proveedor>:CognitoSignIn:<sub>"
	prefijo := a.Console.UserPoolProvider + ":CognitoSignIn:"
	for p := range strings.SplitSeq(id.CognitoAuthenticationProvider, ",") {
		if sub, ok := strings.CutPrefix(p, prefijo); ok && reSub.MatchString(sub) {
			return actorConsola + sub, true
		}
	}
	return "", false
}

// sessionRole extrae el rol de arn:aws:sts::<cuenta>:assumed-role/<rol>/<sesión> si la cuenta es la
// de la API y la sesión tiene nombre.
func sessionRole(arn, account string) (string, bool) {
	parts := strings.Split(arn, ":")
	if len(parts) != 6 || parts[0] != "arn" || parts[2] != "sts" || parts[4] == "" || parts[4] != account {
		return "", false
	}
	res := strings.Split(parts[5], "/")
	if len(res) != 3 || res[0] != "assumed-role" || res[1] == "" || res[2] == "" {
		return "", false
	}
	return res[1], true
}

// allowOrigin devuelve el origen de la consola si la petición viene de ella.
func (a Access) allowOrigin(ev events.APIGatewayProxyRequest) string {
	if a.Console == nil {
		return ""
	}
	for k, v := range ev.Headers {
		if strings.EqualFold(k, "origin") && v == a.Console.Origin {
			return v
		}
	}
	return ""
}
