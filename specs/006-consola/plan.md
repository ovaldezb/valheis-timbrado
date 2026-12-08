# Plan: spec 006

## Arquitectura

```
navegador ──SRP + TOTP──▶ Cognito user pool ──id token──▶ identity pool ──▶ credenciales del rol -console
    │                                                                                │
    └── GET /  ──▶ CloudFront (CSP, HSTS) ──OAC──▶ S3 (privado)                       │
    └── /v1/admin/* firmado con SigV4 ──▶ API Gateway (aws_iam + política de recurso) ─▶ Lambda admin
                                                                                    (Access: operador | consola)
```

## Piezas

| Pieza | Dónde | Notas |
|---|---|---|
| Control de acceso | `internal/handler/admin/access.go` | `Access.Authorize` (operador o consola), `ConsoleFromEnv`, CORS por origen exacto |
| Infra | `serverless.yml` | Cognito (user pool, cliente, identity pool, roles), rol `-console`, política de recurso, CORS, gateway responses, S3 + CloudFront + headers |
| Permisos del pipeline | `infra/bootstrap/github-oidc.yml` | CfnExec: Cognito, CloudFront, bucket web, `PassRole` del rol de consola; deploy: publicar e invalidar; boundary: usuarios de Cognito para el operador |
| App | `web/` | Angular 22 (standalone, signals, Signal Forms, zoneless) + Tailwind 4 + daisyUI 5 (tema `cisco`) + Remix Icon; Vitest, angular-eslint |
| Configuración | `scripts/console-config.sh` | outputs del stack → `config.json` |
| Despliegue | `.github/workflows/deploy.yml` | build, publicar con cache-control, invalidar, humo |

## Diseño de la app (SOLID)

- **Puertos**: `AuthGateway` (Cognito) y `SignedHttp` (HTTP firmado). Las pantallas y servicios
  dependen de ellos; las implementaciones (`AmplifyAuthGateway`, `Aws4SignedHttp`) solo se eligen en
  `app.config.ts`. Las pruebas usan dobles (`src/testing/fakes.ts`).
- **Responsabilidad única**: `AuthStore` (máquina de estados del inicio de sesión), `AdminApi` (una
  función por operación del contrato), `ErrorReporter` (mensaje + sesión vencida), `Pager` (cursor).
- **Formularios**: Signal Forms con el esquema junto al modelo (`emisor-form.ts`,
  `plantilla-form.ts`): la validación del navegador repite las reglas baratas del contrato; la
  autoridad sigue siendo la API.

## Riesgos

- **Primer despliegue**: crea CloudFront (5–15 min) y los gateway responses quedan en el stage hasta
  el siguiente despliegue (API Gateway los toma con un deployment nuevo); el siguiente merge lo
  resuelve.
- **Bootstrap**: el pipeline no puede crear Cognito ni CloudFront hasta que un administrador
  actualice el stack de arranque (D-010).
- **No probado contra AWS** desde aquí: CloudFormation validado con cfn-lint, IAM con la prueba de
  lista blanca, la app con pruebas de componentes; la validación real es T008.
