# Consola de administración (spec 006)

Angular 22 (standalone, signals, Signal Forms, zoneless) sobre la API `/v1/admin/*`. Las decisiones
están en [`docs/decisiones.md`](../docs/decisiones.md) (D-026) y la operación en
[`docs/runbooks/consola.md`](../docs/runbooks/consola.md).

```bash
pnpm install
pnpm test              # Vitest
pnpm test:coverage     # umbral: 80 % de líneas
pnpm lint              # angular-eslint, incluye accesibilidad de templates
pnpm format:check
pnpm build             # dist/consola/browser
```

## Desarrollo local contra pruebas

La app lee `/config.json` al arrancar (el despliegue lo genera con los outputs del stack). Para
desarrollo, crea `public/config.json` (está en `.gitignore`) con los valores de pruebas:

```bash
aws cloudformation describe-stacks --stack-name valheis-timbrado-pruebas --region us-east-1 \
  --query 'Stacks[0].Outputs' > /tmp/outputs.json
../scripts/console-config.sh pruebas us-east-1 /tmp/outputs.json > public/config.json
pnpm start
```

`localhost:4200` no está en la CSP ni en CORS del ambiente, así que las llamadas a la API fallan desde
local; el inicio de sesión con Cognito sí funciona. Para probar la API, usa la consola desplegada.

## Estructura

- `core/config.ts`: lee y valida `config.json`.
- `core/auth/`: `AuthGateway` (puerto) + `AmplifyAuthGateway` (Cognito) + `AuthStore` (estado) + guards.
- `core/api/`: `SignedHttp` (puerto) + `Aws4SignedHttp` (SigV4) + `AdminApi` (una función por operación).
- `features/`: una carpeta por pantalla. `shared/`: errores, paginación y utilidades.
- Las implementaciones concretas solo se eligen en `app.config.ts`.
